ALTER TABLE subscription_plans
    ALTER COLUMN balance_price DROP NOT NULL,
    ALTER COLUMN balance_price DROP DEFAULT;

UPDATE subscription_plans SET balance_price = NULL WHERE balance_price = 0;
