package openaivideo

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const sampledRequest = "{\"model\":\"gpt-6.3-astra\",\"stream\":false,\"service_tier\":\"priority\",\"reasoning\":{\"effort\":\"high\"},\"tools\":[{\"type\":\"video_read\",\"execution\":\"server\",\"mode\":\"sampled\",\"include_audio\":true}],\"input\":[{\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"What happens?\"},{\"type\":\"input_video_reference\",\"execution\":\"server\",\"file_id\":\"file-test\"}]}]}"

func TestSampledReferenceValidation(t *testing.T) {
	opts, err := SampledReference([]byte(sampledRequest))
	require.NoError(t, err)
	require.Equal(t, "file-test", opts.FileID)
	require.True(t, opts.IncludeAudio)
	for _, body := range []string{
		strings.Replace(sampledRequest, "\"stream\":false", "\"stream\":true", 1),
		strings.Replace(sampledRequest, "\"include_audio\":true", "\"include_audio\":\"yes\"", 1),
		strings.Replace(sampledRequest, "\"mode\":\"sampled\"", "\"mode\":\"sampled\",\"url\":\"https://invalid\"", 1),
		strings.Replace(sampledRequest, "\"file_id\":\"file-test\"", "\"file_id\":\"\"", 1),
	} {
		_, err = SampledReference([]byte(body))
		require.Error(t, err)
	}
	require.False(t, IsSampledRequest([]byte("{\"tools\":[{\"type\":\"function\",\"name\":\"video_read\"}]}")))
	_, err = SampledReference([]byte(strings.Replace(sampledRequest, ",\"mode\":\"sampled\"", "", 1)))
	require.Error(t, err)
}

func TestExpandSampledPreservesPayloadAndAudioFormat(t *testing.T) {
	media := &SampledMedia{Duration: 2, Frames: []string{"data:image/jpeg;base64,YQ==", "data:image/jpeg;base64,Yg=="}, Times: []float64{0, 1}, HasAudio: true, IncludeAudio: true, Audio: "data:audio/pcm;base64,YQ=="}
	out, err := ExpandSampled([]byte(sampledRequest), media)
	require.NoError(t, err)
	require.Equal(t, "priority", gjson.GetBytes(out, "service_tier").String())
	require.Equal(t, "high", gjson.GetBytes(out, "reasoning.effort").String())
	require.False(t, gjson.GetBytes(out, "tools").Exists())
	require.NotContains(t, string(out), "file-test")
	require.Equal(t, "What happens?", gjson.GetBytes(out, "input.0.content.0.text").String())
	require.Contains(t, string(out), "Only these sampled moments")
	require.Equal(t, "input_image", gjson.GetBytes(out, "input.0.content.3.type").String())
	audio := gjson.GetBytes(out, "input.0.content.6")
	require.Equal(t, "input_audio", audio.Get("type").String())
	require.Equal(t, int64(16000), audio.Get("format.sample_rate").Int())
	require.False(t, audio.Get("input_audio").Exists())
	media.Audio = ""
	media.IncludeAudio = false
	out, err = ExpandSampled([]byte(sampledRequest), media)
	require.NoError(t, err)
	require.Contains(t, string(out), "Audio was not requested")
	require.NotContains(t, string(out), "input_audio")
}

func requireMediaTools(t *testing.T) {
	t.Helper()
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("SUB2_REQUIRE_FFMPEG") == "1" {
				t.Fatal(err)
			}
			t.Skip(tool + " unavailable")
		}
	}
}

func TestSampleVideoRealExtractionAndCleanup(t *testing.T) {
	requireMediaTools(t)
	dir := t.TempDir()
	source := filepath.Join(dir, "source.mp4")
	// Generated test pattern and non-musical tone exercise both tracks.
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-f", "lavfi", "-i", "testsrc=size=128x96:rate=10:duration=2", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "mpeg4", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest", source)
	output, err := cmd.CombinedOutput()
	require.NoError(t, err, string(output))
	data, err := os.ReadFile(source)
	require.NoError(t, err)
	scratch := filepath.Join(dir, "scratch")
	require.NoError(t, os.Mkdir(scratch, 0700))
	t.Setenv("TMPDIR", scratch)
	t.Setenv("TEMP", scratch)
	t.Setenv("TMP", scratch)
	media, err := SampleVideo(t.Context(), data, true)
	require.NoError(t, err)
	require.InDelta(t, 2, media.Duration, 0.1)
	require.Len(t, media.Frames, 2)
	require.True(t, media.HasAudio)
	require.True(t, strings.HasPrefix(media.Audio, "data:audio/pcm;base64,"))
	pcm, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(media.Audio, "data:audio/pcm;base64,"))
	require.NoError(t, err)
	require.InDelta(t, 64000, len(pcm), 4096)
	files, err := os.ReadDir(scratch)
	require.NoError(t, err)
	require.Empty(t, files)
	_, err = SampleVideo(t.Context(), []byte("invalid MP4"), false)
	require.Error(t, err)
	files, err = os.ReadDir(scratch)
	require.NoError(t, err)
	require.Empty(t, files)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = SampleVideo(ctx, data, true)
	require.ErrorIs(t, err, context.Canceled)
	files, err = os.ReadDir(scratch)
	require.NoError(t, err)
	require.Empty(t, files)
}

func TestSampleVideoSilentFrameLimit(t *testing.T) {
	requireMediaTools(t)
	path := filepath.Join(t.TempDir(), "silent.mp4")
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:r=2:d=20", "-c:v", "mpeg4", path).CombinedOutput()
	require.NoError(t, err, string(out))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	media, err := SampleVideo(t.Context(), data, true)
	require.NoError(t, err)
	require.Len(t, media.Frames, 12)
	require.False(t, media.HasAudio)
	require.Empty(t, media.Audio)
	require.Less(t, media.Times[len(media.Times)-1], media.Duration)
}

func TestSampleVideoRejectsDurationAndDimensions(t *testing.T) {
	requireMediaTools(t)
	for _, tc := range []struct{ name, source, message string }{
		{"duration", "color=c=blue:s=32x32:r=1:d=1201", "1200 seconds"},
		{"dimensions", "color=c=blue:s=5000x32:r=1:d=1", "dimensions"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "clip.mp4")
			out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", tc.source, "-c:v", "mpeg4", path).CombinedOutput()
			require.NoError(t, err, string(out))
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			_, err = SampleVideo(t.Context(), data, false)
			require.ErrorContains(t, err, tc.message)
		})
	}
}

func TestSampleVideoTwentyMinuteExtraction(t *testing.T) {
	requireMediaTools(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "long.mp4")
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:r=1:d=1200", "-f", "lavfi", "-i", "sine=frequency=440:sample_rate=16000:duration=1200", "-c:v", "mpeg4", "-c:a", "aac", "-shortest", path).CombinedOutput()
	require.NoError(t, err, string(out))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	media, err := SampleVideo(t.Context(), data, true)
	require.NoError(t, err)
	require.InDelta(t, 1200, media.Duration, 0.1)
	require.Len(t, media.Frames, 120)
	require.InDelta(t, 1190, media.Times[119], 0.1)
	pcm, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(media.Audio, "data:audio/pcm;base64,"))
	require.NoError(t, err)
	require.InDelta(t, 1200*16000*2, len(pcm), 4096)
}
