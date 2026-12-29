ALTER TABLE subscription_plans
    ADD COLUMN IF NOT EXISTS category VARCHAR(100) NOT NULL DEFAULT '';

UPDATE subscription_plans p
SET category = CASE g.platform
    WHEN 'openai' THEN 'GPT'
    WHEN 'anthropic' THEN 'Claude'
    WHEN 'deepseek' THEN 'DeepSeek'
    WHEN 'zhipu' THEN 'GLM'
    ELSE ''
END
FROM groups g
WHERE p.group_id = g.id
  AND COALESCE(p.category, '') = '';
