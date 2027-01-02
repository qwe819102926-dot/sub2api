-- Per-group candy and model-fingerprint probes.
CREATE TABLE IF NOT EXISTS group_probe_configs (
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    probe_type VARCHAR(24) NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    interval_seconds INTEGER NOT NULL DEFAULT 1800,
    model_id TEXT NOT NULL DEFAULT '',
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ,
    last_status VARCHAR(24) NOT NULL DEFAULT '',
    last_account_id BIGINT,
    last_account_name TEXT NOT NULL DEFAULT '',
    last_summary TEXT NOT NULL DEFAULT '',
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (group_id, probe_type),
    CONSTRAINT group_probe_configs_type_check CHECK (probe_type IN ('candy', 'fingerprint')),
    CONSTRAINT group_probe_configs_interval_check CHECK (interval_seconds BETWEEN 60 AND 86400)
);

CREATE INDEX IF NOT EXISTS idx_group_probe_configs_due
    ON group_probe_configs (enabled, next_run_at);

CREATE TABLE IF NOT EXISTS group_probe_results (
    id BIGSERIAL PRIMARY KEY,
    group_id BIGINT NOT NULL REFERENCES groups(id) ON DELETE CASCADE,
    probe_type VARCHAR(24) NOT NULL,
    account_id BIGINT,
    account_name TEXT NOT NULL DEFAULT '',
    model_id TEXT NOT NULL DEFAULT '',
    status VARCHAR(24) NOT NULL,
    summary TEXT NOT NULL DEFAULT '',
    prediction TEXT NOT NULL DEFAULT '',
    probability DOUBLE PRECISION,
    response_text TEXT NOT NULL DEFAULT '',
    error_message TEXT NOT NULL DEFAULT '',
    latency_ms BIGINT NOT NULL DEFAULT 0,
    started_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT group_probe_results_type_check CHECK (probe_type IN ('candy', 'fingerprint'))
);

CREATE INDEX IF NOT EXISTS idx_group_probe_results_lookup
    ON group_probe_results (group_id, probe_type, created_at DESC);
