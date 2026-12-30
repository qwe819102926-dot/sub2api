package routes

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGatewaySampledVideoAPIKey(t *testing.T) {
	for _, tool := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(tool); err != nil {
			if os.Getenv("SUB2_REQUIRE_FFMPEG") == "1" {
				t.Fatal(err)
			}
			t.Skip(tool + " unavailable")
		}
	}
	path := filepath.Join(t.TempDir(), "clip.mp4")
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=64x64:r=2:d=2", "-f", "lavfi", "-i", "sine=frequency=440:duration=2", "-c:v", "mpeg4", "-c:a", "aac", "-shortest", path).CombinedOutput()
	require.NoError(t, err, string(out))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	account := service.Account{ID: 100, Name: "sampled-apikey", Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 4, Priority: 1, Credentials: map[string]any{"api_key": "sk-upstream", "base_url": "https://upstream.test", "model_mapping": map[string]any{"gpt-6.3-astra": "gpt-6.3-astra"}}, Extra: map[string]any{"openai_responses_supported": true}, GroupIDs: []int64{7100}, AccountGroups: []service.AccountGroup{{AccountID: 100, GroupID: 7100, Priority: 1}}}
	h := newVideoRouteHarness(t, true, service.PlatformOpenAI, []service.Account{account})
	h.upstream.customReply = func(_ int64, req *http.Request, body []byte) *http.Response {
		if req.URL.Path != "/v1/responses" {
			return nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader("{\"id\":\"resp_sampled\",\"object\":\"response\",\"status\":\"completed\",\"model\":\"gpt-6.3-astra\",\"output\":[{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"blue frames\"}]}],\"usage\":{\"input_tokens\":100,\"output_tokens\":5}}"))}
	}
	upload := httptest.NewRecorder()
	h.router.ServeHTTP(upload, buildMultipartMP4Request(t, "/v1/files", "sk-video-alice", data))
	require.Equal(t, 200, upload.Code, upload.Body.String())
	id := gjson.GetBytes(upload.Body.Bytes(), "id").String()
	payload := "{\"model\":\"gpt-6.3-astra\",\"stream\":false,\"tools\":[{\"type\":\"video_read\",\"execution\":\"server\",\"mode\":\"sampled\",\"include_audio\":true}],\"input\":[{\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"Describe the video\"},{\"type\":\"input_video_reference\",\"execution\":\"server\",\"file_id\":\"" + id + "\"}]}]}"
	request := func(key, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", "/v1/responses", strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+key)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.router.ServeHTTP(w, r)
		return w
	}
	forbidden := request("sk-video-bob", payload)
	require.Equal(t, 404, forbidden.Code)
	require.Empty(t, h.upstream.snapshot())
	response := request("sk-video-alice", payload)
	require.Equal(t, 200, response.Code, response.Body.String())
	require.Equal(t, "sampled", response.Header().Get("X-Video-Processing"))
	require.Equal(t, "true", response.Header().Get("X-Video-Audio"))
	calls := h.upstream.snapshot()
	require.Len(t, calls, 1)
	require.Equal(t, int64(100), calls[0].accountID)
	require.Contains(t, calls[0].url, "/v1/responses")
	require.NotContains(t, string(calls[0].body), "input_video_reference")
	require.False(t, gjson.GetBytes(calls[0].body, "tools").Exists())
	require.Contains(t, string(calls[0].body), "input_image")
	require.Contains(t, string(calls[0].body), "input_audio")
	require.Contains(t, string(calls[0].body), "audio/pcm")
	require.Zero(t, h.openAIGateway.VideoStore().WorkingUsed())
	// Existing hosted mode still rejects an API-key-only pool.
	hosted := request("sk-video-alice", strings.Replace(payload, ",\"mode\":\"sampled\"", "", 1))
	require.Equal(t, 422, hosted.Code, hosted.Body.String())
	require.Len(t, h.upstream.snapshot(), 1)
}
