ALTER TABLE chat_messages
ADD COLUMN api_key_id text REFERENCES api_keys(id) ON DELETE SET NULL;

ALTER TABLE chat_queued_messages
ADD COLUMN api_key_id text REFERENCES api_keys(id) ON DELETE SET NULL;

CREATE INDEX idx_chat_messages_api_key_id ON chat_messages(api_key_id) WHERE api_key_id IS NOT NULL;

CREATE INDEX idx_chat_queued_messages_api_key_id ON chat_queued_messages(api_key_id) WHERE api_key_id IS NOT NULL;
