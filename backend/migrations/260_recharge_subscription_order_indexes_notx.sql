CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_payment_orders_recharge_campaign_user
    ON payment_orders(user_id,paid_at) WHERE order_type='balance' AND completed_at IS NOT NULL;
CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_payment_orders_recharge_campaign_time
    ON payment_orders(paid_at,user_id) WHERE order_type='balance' AND completed_at IS NOT NULL;
