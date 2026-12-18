-- The label records which report informed an answer. Don't persist the full snapshot.
ALTER TABLE ai_messages ADD COLUMN source text NOT NULL DEFAULT '';
