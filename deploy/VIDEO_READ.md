# Video read backport

This dev backport implements direct ChatGPT OAuth video_read and an explicit local sampled mode for OpenAI API-key accounts using GPT-6.3-Astra. Sampled mode does not require an upstream Files API or hosted video tool. It decodes the uploaded MP4 locally, then sends ordinary image/audio inputs through the existing Responses gateway.

## API-key sampled mode

Enable Video read in the account or channel editor, or set the existing global gateway switch. Upload the MP4 with the Files API below, then use:

```json
{
  "model": "gpt-6.3-astra",
  "stream": false,
  "tools": [{"type": "video_read", "execution": "server", "mode": "sampled", "include_audio": true}],
  "input": [{"role": "user", "content": [
    {"type": "input_text", "text": "Describe the video and transcribe any speech."},
    {"type": "input_video_reference", "execution": "server", "file_id": "file-..."}
  ]}]
}
```

`include_audio` defaults to false. Set it to true to send the video audio track as 16 kHz mono PCM in a Responses `input_audio.audio_url`. Silent videos do not receive fabricated audio. The response uses the ordinary Responses format and reports `X-Video-Processing: sampled`, `X-Video-Frames` and `X-Video-Audio`. Token usage and billing use the normal model route.

Current limits: MP4 up to 128 MiB, duration up to 1200 seconds (20 minutes), at most 120 uniformly sampled frames (approximately one per ten seconds for long clips; short clips retain up to 12 frames and at most 1 per second), scaled to fit 512×512. Sampling can miss brief events and does not establish continuous motion; the model receives this limitation and approximate frame timestamps. H.264, HEVC, VP9, AV1 and MPEG-4 video codecs are accepted within dimension limits. Processing uses ffmpeg/ffprobe, a 180-second extraction timeout, one concurrent decoder slot, private temporary files removed after extraction, and the existing shared working-memory lease. Video external references and network protocols are disabled. Docker runtime images include ffmpeg; native deployments must install ffmpeg and ffprobe.

Only `gpt-6.3-astra` aliases and account mappings retaining that model are accepted in sampled mode for now. The upstream must accept Responses image inputs and, when requested, audio inputs. Existing non-sampled requests retain their direct OAuth requirement.

## Enable

Use the OpenAI OAuth account editor or its channel editor to enable Video read. The account setting (extra.codex_video_read_bridge) overrides the channel (features_config.codex_video_read_bridge.openai), which overrides gateway.codex_video_read_bridge_enabled (default false). Direct OAuth with a ChatGPT account ID is required; PAT, agent identities, shadow accounts and plugin or passthrough transports are excluded.

## Request

Upload one MP4 as multipart file with purpose=user_data to POST /v1/files. Use the returned file ID in a non-streaming request to POST /v1/responses:

    {
      "model": "gpt-6.3-astra",
      "stream": false,
      "tools": [{"type": "video_read", "execution": "server"}],
      "input": [{"role": "user", "content": [
        {"type": "input_text", "text": "Describe the visible actions in this video."},
        {"type": "input_video_reference", "execution": "server", "file_id": "file-..."}
      ]}]
    }

Delete staging data with DELETE /v1/files/{file_id}. Files are scoped to the uploading API key, expire after 15 minutes, and disappear when the process restarts. Maximum file size is 128 MiB; aggregate upload storage is 128 MiB; working-memory budget is 384 MiB; at most eight inspection loops execute concurrently. A request runs at most five inference turns. Existing moderation and reasoning policies apply to extracted frames and inference requests. Usage is summed and priced per turn, including completed work before a disconnect.

## Validation scope

Automated tests cover upload ownership and expiry, limits, redirects, frame moderation, cancellation, partial SSE usage, tier billing, reservation, account selection and account/channel controls. Real recognition also requires a configured upstream credential with access to the selected model and hosted video tool. A healthy deployment or a local simulated upstream is not proof of live recognition.

Long sampled requests reserve the entire 384 MiB video working budget through forwarding, so only one sampled request executes at a time. The 128 MiB aggregate upload budget is unchanged. This bounds memory on the staging instance; callers should delete uploaded files promptly. When audio is requested for clips over two minutes, frames fit within 256×256 to stay within the tested combined-media budget; other frames fit within 512×512. Twenty-minute PCM audio and 120 small frames have been accepted by the configured upstream with start/middle/end speech markers. This verifies transport coverage, not recall of every event between sampled frames.
