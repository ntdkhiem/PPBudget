BEGIN;
DROP TABLE ai_usage, ai_messages, ai_conversations;
ALTER TABLE users DROP COLUMN assistant_enabled;
COMMIT;
