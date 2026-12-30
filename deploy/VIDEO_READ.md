# Video read backport

This dev backport implements the direct ChatGPT OAuth video_read bridge and GPT-6.3-Astra audio input metadata. It does not enable API-key video relay or imply that all upstream subscriptions expose video_understanding.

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

Delete staging data with DELETE /v1/files/{file_id}. Files are scoped to the uploading API key, expire after 15 minutes, and disappear when the process restarts. Maximum file size is 32 MiB; aggregate upload storage is 128 MiB; working-memory budget is 128 MiB; at most eight inspection loops execute concurrently. A request runs at most five inference turns. Existing moderation and reasoning policies apply to extracted frames and inference requests. Usage is summed and priced per turn, including completed work before a disconnect.

## Validation scope

Automated tests cover upload ownership and expiry, limits, redirects, frame moderation, cancellation, partial SSE usage, tier billing, reservation, account selection and account/channel controls. Real recognition also requires a configured upstream credential with access to the selected model and hosted video tool. A healthy deployment or a local simulated upstream is not proof of live recognition.
