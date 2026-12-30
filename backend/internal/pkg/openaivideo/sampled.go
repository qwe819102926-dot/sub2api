package openaivideo

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/tidwall/gjson"
)

const (
	SampledMaxDuration = 1200.0
	SampledMaxFrames   = 120
	// Covers the encoded media, JSON expansion and forwarding copies.
	SampledWorkingBytes  int64 = 384 << 20
	sampledMaxFrameBytes       = 128 << 10
	sampledMaxAudioBytes       = int(SampledMaxDuration) * 16000 * 2
)

var sampledSlots = make(chan struct{}, 1)

type SampledOptions struct {
	FileID       string
	IncludeAudio bool
}

// IsSampledRequest is separate from the hosted OAuth path. The explicit mode
// prevents silently changing the semantics of existing video_read requests.
func IsSampledRequest(body []byte) bool {
	if !MayContainVideoReference(body) {
		return false
	}
	for _, tool := range gjson.GetBytes(body, "tools").Array() {
		if tool.Get("type").String() == "video_read" && tool.Get("mode").String() == "sampled" {
			return true
		}
	}
	return false
}

func SampledReference(body []byte) (SampledOptions, error) {
	id, matched, err := Reference(body)
	if err != nil {
		return SampledOptions{}, err
	}
	if !matched || !IsSampledRequest(body) {
		return SampledOptions{}, errors.New("expected video_read with mode sampled")
	}
	tool := gjson.GetBytes(body, "tools.0")
	audio := tool.Get("include_audio")
	if audio.Exists() && audio.Type != gjson.True && audio.Type != gjson.False {
		return SampledOptions{}, errors.New("include_audio must be a boolean")
	}
	allowed := map[string]bool{"type": true, "execution": true, "mode": true, "include_audio": true}
	valid := true
	tool.ForEach(func(k, _ gjson.Result) bool {
		if !allowed[k.String()] {
			valid = false
		}
		return true
	})
	if !valid {
		return SampledOptions{}, errors.New("unsupported sampled video option")
	}
	return SampledOptions{FileID: id, IncludeAudio: audio.Bool()}, nil
}

type SampledMedia struct {
	Duration     float64
	Frames       []string
	Times        []float64
	Audio        string
	HasAudio     bool
	IncludeAudio bool
}

// boundedOutput never retains arbitrary ffmpeg output or echoes it in errors.
type boundedOutput struct {
	bytes.Buffer
	limit int
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, errors.New("media output limit exceeded")
	}
	return b.Buffer.Write(p)
}

func runMedia(ctx context.Context, name string, args ...string) ([]byte, error) {
	var cmd *exec.Cmd
	switch name {
	case "ffmpeg":
		cmd = exec.CommandContext(ctx, "ffmpeg", args...)
	case "ffprobe":
		cmd = exec.CommandContext(ctx, "ffprobe", args...)
	default:
		return nil, errors.New("unsupported media processor")
	}
	for _, key := range []string{"PATH", "SystemRoot", "TEMP", "TMP", "TMPDIR"} {
		if value, ok := os.LookupEnv(key); ok {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	stdout := &boundedOutput{limit: 64 << 10}
	cmd.Stdout = stdout
	cmd.Stderr = io.Discard
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var missing *exec.Error
		if errors.As(err, &missing) {
			return nil, errors.New("video processing requires ffmpeg and ffprobe on the server")
		}
		return nil, errors.New("video decoding failed or media exceeds processing limits")
	}
	return stdout.Bytes(), nil
}

// Only an uploaded local MP4 is decoded. Network protocols and external MOV
// data references are disabled; subprocesses receive no API credentials.
func localMediaArgs(path string) []string {
	return []string{"-v", "error", "-max_alloc", "67108864", "-protocol_whitelist", "file,pipe",
		"-f", "mov", "-enable_drefs", "0", "-use_absolute_path", "0", "-threads", "1", "-i", path}
}

// SampleVideo extracts bounded, uniformly sampled frames and optional mono PCM
// audio. Temporary files are private and removed on every return path.
func SampleVideo(ctx context.Context, data []byte, includeAudio bool) (*SampledMedia, error) {
	if len(data) == 0 || int64(len(data)) > DefaultMaxFileBytes {
		return nil, errors.New("invalid video size")
	}
	select {
	case sampledSlots <- struct{}{}:
		defer func() { <-sampledSlots }()
	default:
		return nil, NewMemoryLimitError()
	}
	ctx, cancel := context.WithTimeout(ctx, 180*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "sub2-video-")
	if err != nil {
		return nil, errors.New("cannot create video processing directory")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	path := filepath.Join(dir, "input.mp4")
	if err := os.WriteFile(path, data, 0600); err != nil { //nolint:gosec // G703: path is a constant filename inside an OS-created private directory; uploaded bytes never select a path.
		return nil, errors.New("cannot stage video for processing")
	}
	args := localMediaArgs(path)
	args = append(args, "-show_entries", "format=duration:stream=codec_type,codec_name,width,height", "-of", "json")
	raw, err := runMedia(ctx, "ffprobe", args...)
	if err != nil {
		return nil, err
	}
	var probe struct {
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
		Streams []struct {
			Type   string `json:"codec_type"`
			Codec  string `json:"codec_name"`
			Width  int    `json:"width"`
			Height int    `json:"height"`
		} `json:"streams"`
	}
	if json.Unmarshal(raw, &probe) != nil {
		return nil, errors.New("invalid video metadata")
	}
	duration, err := strconv.ParseFloat(probe.Format.Duration, 64)
	if err != nil || math.IsNaN(duration) || math.IsInf(duration, 0) || duration <= 0 || duration > SampledMaxDuration {
		return nil, errors.New("sampled video must be between 0 and 1200 seconds (20 minutes)")
	}
	media := &SampledMedia{Duration: duration, IncludeAudio: includeAudio}
	video := false
	for _, s := range probe.Streams {
		if s.Type == "video" && !video {
			if s.Width <= 0 || s.Height <= 0 || s.Width > 4096 || s.Height > 4096 || int64(s.Width)*int64(s.Height) > 8847360 {
				return nil, errors.New("video dimensions exceed processing limits")
			}
			switch s.Codec {
			case "h264", "hevc", "vp9", "av1", "mpeg4":
			default:
				return nil, errors.New("unsupported video codec; use H.264 MP4")
			}
			video = true
		}
		if s.Type == "audio" {
			media.HasAudio = true
		}
	}
	if !video {
		return nil, errors.New("MP4 contains no video stream")
	}
	// Preserve short-clip sampling; long clips use approximately one frame every ten seconds.
	frameLimit := min(SampledMaxFrames, max(12, int(math.Ceil(duration/10))))
	rate := math.Min(1, float64(frameLimit)/duration)
	frameSize := 512
	// Keep long audio+image requests within the tested upstream media budget.
	if includeAudio && duration > 120 {
		frameSize = 256
	}
	args = append([]string{"-nostdin", "-y"}, localMediaArgs(path)...)
	args = append(args, "-filter_threads", "1", "-map", "0:v:0", "-an", "-sn", "-dn", "-t", strconv.FormatFloat(SampledMaxDuration, 'f', 0, 64),
		"-vf", fmt.Sprintf("fps=fps=%.9f:start_time=0:round=up,scale=%d:%d:force_original_aspect_ratio=decrease", rate, frameSize, frameSize),
		"-frames:v", strconv.Itoa(frameLimit), "-threads", "1", "-q:v", "5", filepath.Join(dir, "frame-%02d.jpg"))
	if _, err := runMedia(ctx, "ffmpeg", args...); err != nil {
		return nil, err
	}
	for i := 1; i <= frameLimit; i++ {
		frame, err := readMediaFile(filepath.Join(dir, fmt.Sprintf("frame-%02d.jpg", i)), sampledMaxFrameBytes)
		if errors.Is(err, os.ErrNotExist) {
			break
		}
		if err != nil {
			return nil, err
		}
		media.Frames = append(media.Frames, "data:image/jpeg;base64,"+base64.StdEncoding.EncodeToString(frame))
		media.Times = append(media.Times, float64(i-1)/rate)
	}
	if len(media.Frames) == 0 {
		return nil, errors.New("video yielded no frames")
	}
	if includeAudio && media.HasAudio {
		audioPath := filepath.Join(dir, "audio.pcm")
		args = append([]string{"-nostdin", "-y"}, localMediaArgs(path)...)
		args = append(args, "-map", "0:a:0", "-vn", "-sn", "-dn", "-t", strconv.FormatFloat(SampledMaxDuration, 'f', 0, 64), "-ac", "1", "-ar", "16000", "-threads", "1", "-f", "s16le", "-fs", strconv.Itoa(sampledMaxAudioBytes+1), audioPath)
		if _, err := runMedia(ctx, "ffmpeg", args...); err != nil {
			return nil, err
		}
		audio, err := readMediaFile(audioPath, sampledMaxAudioBytes)
		if err != nil {
			return nil, err
		}
		if len(audio) == 0 {
			return nil, errors.New("video audio stream yielded no samples")
		}
		media.Audio = "data:audio/pcm;base64," + base64.StdEncoding.EncodeToString(audio)
	}
	return media, nil
}

func readMediaFile(path string, limit int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, int64(limit)+1))
	if err != nil {
		return nil, errors.New("cannot read decoded media")
	}
	if len(data) > limit {
		return nil, errors.New("decoded media exceeds processing limits")
	}
	return data, nil
}

// ExpandSampled replaces the reference in place, preserving user text and all
// ordinary model options. No file ID or private tool reaches the API upstream.
func ExpandSampled(body []byte, media *SampledMedia) ([]byte, error) {
	if _, err := SampledReference(body); err != nil {
		return nil, err
	}
	if media == nil || len(media.Frames) == 0 || len(media.Frames) != len(media.Times) {
		return nil, errors.New("missing sampled video frames")
	}
	var root map[string]json.RawMessage
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}
	var input []map[string]json.RawMessage
	if err := json.Unmarshal(root["input"], &input); err != nil {
		return nil, err
	}
	for _, message := range input {
		var content []map[string]any
		if err := json.Unmarshal(message["content"], &content); err != nil {
			return nil, err
		}
		expanded := make([]map[string]any, 0, len(content)+2*len(media.Frames)+2)
		for _, part := range content {
			if part["type"] != "input_video_reference" {
				expanded = append(expanded, part)
				continue
			}
			note := fmt.Sprintf("[Video duration %.3f seconds. %d sampled frames follow with approximate timestamps. Only these sampled moments were inspected; do not assume unseen actions or continuous motion.]", media.Duration, len(media.Frames))
			if !media.IncludeAudio {
				note += " [Audio was not requested and has not been heard.]"
			} else if !media.HasAudio {
				note += " [This video has no audio stream.]"
			}
			expanded = append(expanded, map[string]any{"type": "input_text", "text": note})
			for i, frame := range media.Frames {
				expanded = append(expanded, map[string]any{"type": "input_text", "text": fmt.Sprintf("[Frame near %.3f seconds]", media.Times[i])}, map[string]any{"type": "input_image", "image_url": frame, "detail": "low"})
			}
			if media.Audio != "" {
				expanded = append(expanded, map[string]any{"type": "input_audio", "audio_url": media.Audio, "format": map[string]any{"type": "audio/pcm", "sample_rate": 16000}})
			}
		}
		encoded, err := json.Marshal(expanded)
		if err != nil {
			return nil, err
		}
		message["content"] = encoded
	}
	encoded, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	root["input"] = encoded
	delete(root, "tools")
	return json.Marshal(root)
}
