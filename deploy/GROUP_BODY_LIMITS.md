# Per-group request body limits

`GATEWAY_GROUP_BODY_LIMITS` sets authenticated gateway request body limits by
group ID, in bytes. Empty (the default) preserves existing gateway limits.

For production group **72 — Qwen系列**, set this application environment value:

```dotenv
GATEWAY_GROUP_BODY_LIMITS=72=31457280
```

This permits up to **30 MiB (31,457,280 bytes)**. A larger body returns HTTP 413
before model routing or upstream forwarding. Unknown-length uploads are bounded
while reading, and decompressed data and JSON normalization obey the same limit.
Groups not listed keep their existing limits. Invalid, duplicate or oversized
overrides fail application startup instead of silently disabling protection.

Multiple overrides are comma separated, e.g. `72=31457280,73=10485760`.
An override may only lower the global `GATEWAY_MAX_BODY_SIZE` limit. Existing
stricter route limits still apply. This setting controls HTTP request bodies,
not WebSocket frames or upstream response sizes.

Compose passes this value to the application. The blue/green release script
copies an explicitly configured value from the host environment file into the
new container while preserving all other active application settings. An
already running container only adopts a change after the application update.

Apply the tested image and environment setting through the normal staging and
production release flow. Verify the exact limit, one byte above, unknown-length
and compressed uploads; confirm a non-target group retains its previous limit.
Rollback removes this one override and restores the previously verified image.
