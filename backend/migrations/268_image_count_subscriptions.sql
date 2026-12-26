-- Total image allowance belongs to the purchased subscription, never a rolling window.
ALTER TABLE subscription_plans ADD COLUMN IF NOT EXISTS image_limit BIGINT NOT NULL DEFAULT 0 CHECK (image_limit >= 0);
ALTER TABLE payment_orders ADD COLUMN IF NOT EXISTS subscription_image_limit BIGINT NOT NULL DEFAULT 0 CHECK (subscription_image_limit >= 0);
ALTER TABLE user_subscriptions ADD COLUMN IF NOT EXISTS image_limit BIGINT NOT NULL DEFAULT 0 CHECK (image_limit >= 0);
ALTER TABLE user_subscriptions ADD COLUMN IF NOT EXISTS image_usage BIGINT NOT NULL DEFAULT 0 CHECK (image_usage >= 0);
CREATE TABLE IF NOT EXISTS subscription_image_reservations (
    id UUID PRIMARY KEY,
    subscription_id BIGINT NOT NULL REFERENCES user_subscriptions(id) ON DELETE CASCADE,
    image_count BIGINT NOT NULL CHECK (image_count > 0),
    term_starts_at TIMESTAMPTZ NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_subscription_image_reservations_sub ON subscription_image_reservations(subscription_id, expires_at);
