BEGIN;
-- The old API always sends history to OpenAI. Don't relabel private chats.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM ai_conversations WHERE provider <> 'openai') THEN
        RAISE EXCEPTION 'Cannot downgrade with non-OpenAI conversations';
    END IF;
END $$;
UPDATE users SET assistant_enabled=false WHERE assistant_provider <> 'openai';
ALTER TABLE users DROP COLUMN assistant_provider, DROP COLUMN assistant_model;
ALTER TABLE ai_usage DROP COLUMN provider;
ALTER TABLE ai_conversations DROP COLUMN provider;
COMMIT;
