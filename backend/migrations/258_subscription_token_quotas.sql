ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS daily_token_limit bigint CHECK (daily_token_limit >= 0),
    ADD COLUMN IF NOT EXISTS weekly_token_limit bigint CHECK (weekly_token_limit >= 0),
    ADD COLUMN IF NOT EXISTS monthly_token_limit bigint CHECK (monthly_token_limit >= 0);

ALTER TABLE user_subscriptions
    ADD COLUMN IF NOT EXISTS daily_token_usage bigint NOT NULL DEFAULT 0 CHECK (daily_token_usage >= 0),
    ADD COLUMN IF NOT EXISTS weekly_token_usage bigint NOT NULL DEFAULT 0 CHECK (weekly_token_usage >= 0),
    ADD COLUMN IF NOT EXISTS monthly_token_usage bigint NOT NULL DEFAULT 0 CHECK (monthly_token_usage >= 0);

CREATE OR REPLACE FUNCTION enqueue_group_auth_cache_invalidation()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
DECLARE
    target_group_id BIGINT;
BEGIN
    target_group_id := OLD.id;
    IF TG_OP = 'UPDATE'
       AND OLD.status IS NOT DISTINCT FROM NEW.status
       AND OLD.is_exclusive IS NOT DISTINCT FROM NEW.is_exclusive
       AND OLD.allow_image_generation IS NOT DISTINCT FROM NEW.allow_image_generation
       AND OLD.platform IS NOT DISTINCT FROM NEW.platform
       AND OLD.subscription_type IS NOT DISTINCT FROM NEW.subscription_type
       AND OLD.rate_multiplier IS NOT DISTINCT FROM NEW.rate_multiplier
       AND OLD.peak_rate_enabled IS NOT DISTINCT FROM NEW.peak_rate_enabled
       AND OLD.peak_start IS NOT DISTINCT FROM NEW.peak_start
       AND OLD.peak_end IS NOT DISTINCT FROM NEW.peak_end
       AND OLD.peak_rate_multiplier IS NOT DISTINCT FROM NEW.peak_rate_multiplier
       AND OLD.profit_control_enabled IS NOT DISTINCT FROM NEW.profit_control_enabled
       AND OLD.profit_min_margin IS NOT DISTINCT FROM NEW.profit_min_margin
       AND OLD.profit_safety_buffer IS NOT DISTINCT FROM NEW.profit_safety_buffer
       AND OLD.daily_token_limit IS NOT DISTINCT FROM NEW.daily_token_limit
       AND OLD.weekly_token_limit IS NOT DISTINCT FROM NEW.weekly_token_limit
       AND OLD.monthly_token_limit IS NOT DISTINCT FROM NEW.monthly_token_limit
       AND OLD.deleted_at IS NOT DISTINCT FROM NEW.deleted_at THEN
        RETURN NEW;
    END IF;

    INSERT INTO auth_cache_invalidation_outbox (cache_key)
    SELECT encode(sha256(convert_to(k.key, 'UTF8')), 'hex')
    FROM api_keys AS k
    WHERE k.group_id = target_group_id
      AND k.deleted_at IS NULL
      AND k.key <> '';
    IF TG_OP = 'DELETE' THEN
        RETURN OLD;
    END IF;
    RETURN NEW;
END;
$$;
