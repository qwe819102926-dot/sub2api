ALTER TABLE subscription_plans
    ADD COLUMN IF NOT EXISTS balance_price DECIMAL(20,2) NOT NULL DEFAULT 0
    CHECK (balance_price >= 0 AND balance_price < 1000000000000);
