ALTER TABLE chat_messages
ADD COLUMN api_key_id text REFERENCES api_keys(id) ON DELETE SET NULL;

ALTER TABLE chat_queued_messages
ADD COLUMN api_key_id text REFERENCES api_keys(id) ON DELETE SET NULL;
