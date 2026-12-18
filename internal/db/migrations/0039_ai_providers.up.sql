BEGIN;
ALTER TABLE users
    ADD COLUMN assistant_provider text NOT NULL DEFAULT '' CHECK (assistant_provider IN ('', 'openai', 'groq', 'ollama')),
    ADD COLUMN assistant_model text NOT NULL DEFAULT '';
UPDATE users SET assistant_provider='openai', assistant_model='gpt-5.4-mini' WHERE assistant_enabled;

ALTER TABLE ai_conversations ADD COLUMN provider text NOT NULL DEFAULT 'openai';
ALTER TABLE ai_usage ADD COLUMN provider text NOT NULL DEFAULT 'openai';
ALTER TABLE ai_conversations ALTER COLUMN provider DROP DEFAULT;
ALTER TABLE ai_usage ALTER COLUMN provider DROP DEFAULT;
COMMIT;
