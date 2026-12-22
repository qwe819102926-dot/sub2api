CREATE TABLE video_projects (
    id UUID PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    name TEXT NOT NULL,
    revision INTEGER NOT NULL DEFAULT 1,
    shots JSONB NOT NULL DEFAULT '[]',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX video_projects_owner_idx ON video_projects(user_id, updated_at DESC);

CREATE TABLE video_assets (
    id UUID PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    name TEXT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes INTEGER NOT NULL,
    content BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX video_assets_owner_idx ON video_assets(user_id, created_at DESC);

ALTER TABLE muse_video_tasks ADD COLUMN project_id UUID;
ALTER TABLE muse_video_tasks ADD COLUMN shot_id UUID;
ALTER TABLE muse_video_tasks ADD COLUMN request_snapshot JSONB NOT NULL DEFAULT '{}';
ALTER TABLE muse_video_tasks ADD COLUMN billed_cost NUMERIC(20,8);
UPDATE muse_video_tasks AS task SET billed_cost=usage.actual_cost
    FROM usage_logs AS usage WHERE usage.request_id='muse-video:' || task.id AND task.status='completed';
CREATE INDEX muse_video_tasks_owner_history_idx ON muse_video_tasks(user_id, created_at DESC);
CREATE UNIQUE INDEX muse_video_tasks_pending_shot_idx ON muse_video_tasks(user_id, shot_id)
    WHERE shot_id IS NOT NULL AND status IN ('submitting', 'queued', 'processing');
