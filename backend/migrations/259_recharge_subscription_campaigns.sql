CREATE TABLE IF NOT EXISTS recharge_subscription_campaigns (
    id BIGSERIAL PRIMARY KEY,
    title TEXT NOT NULL,
    enabled BOOLEAN NOT NULL DEFAULT FALSE,
    rules_locked BOOLEAN NOT NULL DEFAULT FALSE,
    starts_at TIMESTAMPTZ NOT NULL,
    ends_at TIMESTAMPTZ NOT NULL CHECK (ends_at > starts_at),
    threshold NUMERIC(20,3) NOT NULL CHECK (threshold > 0),
    currency TEXT NOT NULL,
    reward_group_id BIGINT NOT NULL,
    reward_days INTEGER NOT NULL CHECK (reward_days > 0 AND reward_days <= 36500),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE TABLE IF NOT EXISTS recharge_subscription_grants (
    id BIGSERIAL PRIMARY KEY,
    campaign_id BIGINT NOT NULL REFERENCES recharge_subscription_campaigns(id),
    user_id BIGINT NOT NULL,
    subscription_id BIGINT NOT NULL,
    group_id BIGINT NOT NULL,
    validity_days INTEGER NOT NULL,
    currency TEXT NOT NULL,
    qualifying_amount NUMERIC(24,12) NOT NULL CHECK (qualifying_amount > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(campaign_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_recharge_subscription_grants_user ON recharge_subscription_grants(user_id,campaign_id);

-- Prevent a dedicated reward group from later being sold as a paid plan.
CREATE OR REPLACE FUNCTION guard_recharge_subscription_group() RETURNS TRIGGER LANGUAGE plpgsql AS $$
DECLARE target BIGINT;
BEGIN
    IF TG_TABLE_NAME='subscription_plans' THEN target:=NEW.group_id;
    ELSE target:=NEW.reward_group_id; END IF;
    PERFORM id FROM groups WHERE id=target FOR UPDATE;
    IF TG_TABLE_NAME='subscription_plans' THEN
        IF EXISTS(SELECT 1 FROM recharge_subscription_campaigns WHERE reward_group_id=target)
        OR EXISTS(SELECT 1 FROM recharge_subscription_grants WHERE group_id=target) THEN
            RAISE EXCEPTION 'Recharge reward groups cannot be assigned to paid plans';
        END IF;
    ELSE
        IF EXISTS(SELECT 1 FROM subscription_plans WHERE group_id=target) THEN
            RAISE EXCEPTION 'Recharge rewards require a dedicated subscription group';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;
DROP TRIGGER IF EXISTS guard_recharge_subscription_paid_plan ON subscription_plans;
CREATE TRIGGER guard_recharge_subscription_paid_plan BEFORE INSERT OR UPDATE OF group_id ON subscription_plans
    FOR EACH ROW EXECUTE FUNCTION guard_recharge_subscription_group();
DROP TRIGGER IF EXISTS guard_recharge_subscription_campaign_group ON recharge_subscription_campaigns;
CREATE TRIGGER guard_recharge_subscription_campaign_group BEFORE INSERT OR UPDATE OF reward_group_id ON recharge_subscription_campaigns
    FOR EACH ROW EXECUTE FUNCTION guard_recharge_subscription_group();
