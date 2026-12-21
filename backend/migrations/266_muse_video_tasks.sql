CREATE TABLE muse_video_tasks (
    id TEXT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    api_key_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    account_id BIGINT NOT NULL,
    subscription_id BIGINT,
    upstream_id TEXT NOT NULL DEFAULT '',
    upstream_base_url TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('submitting', 'queued', 'processing', 'completed', 'failed')),
    response JSONB NOT NULL DEFAULT '{}',
    requested_seconds INTEGER NOT NULL CHECK (requested_seconds BETWEEN 4 AND 30),
    resolution TEXT NOT NULL,
    price_per_second NUMERIC(20,8) NOT NULL,
    rate_multiplier NUMERIC(20,8) NOT NULL,
    reserved_cost NUMERIC(20,8) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    next_poll_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT NOW() + INTERVAL '30 days',
    poll_attempts INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX muse_video_tasks_poll_idx ON muse_video_tasks (next_poll_at)
    WHERE status IN ('submitting', 'queued', 'processing');
CREATE INDEX muse_video_tasks_reservation_idx ON muse_video_tasks (user_id)
    WHERE status IN ('submitting', 'queued', 'processing');
CREATE INDEX muse_video_tasks_account_pending_idx ON muse_video_tasks (account_id)
    WHERE status IN ('submitting', 'queued', 'processing');
CREATE INDEX muse_video_tasks_expires_idx ON muse_video_tasks (expires_at)
    WHERE status IN ('completed', 'failed');
