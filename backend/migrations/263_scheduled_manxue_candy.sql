ALTER TABLE scheduled_test_plans
    ADD COLUMN IF NOT EXISTS manxue_candy BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE scheduled_test_results
    ADD COLUMN IF NOT EXISTS provider TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS manxue_task_id TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS manxue_next_poll_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_scheduled_test_manxue_pending
    ON scheduled_test_results (manxue_next_poll_at, id)
    WHERE provider = 'manxue' AND status = 'running';

CREATE UNIQUE INDEX IF NOT EXISTS idx_scheduled_test_manxue_active_plan
    ON scheduled_test_results (plan_id)
    WHERE provider = 'manxue' AND status = 'running';
