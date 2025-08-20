
BEGIN;

-- 1) Drop triggers (must go before dropping trigger functions)
DROP TRIGGER IF EXISTS trg_cp_enforce_personal ON chat_participants;
DROP TRIGGER IF EXISTS trg_cp_updated_at       ON chat_participants;
DROP TRIGGER IF EXISTS trg_messages_updated_at ON messages;
DROP TRIGGER IF EXISTS trg_chats_updated_at    ON chats;

-- 2) Drop trigger functions
DROP FUNCTION IF EXISTS enforce_personal_chat_invariants();
DROP FUNCTION IF EXISTS set_updated_at();

-- 3) Drop tables in dependency order (children first)
DROP TABLE IF EXISTS message_status;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS chat_participants;
DROP TABLE IF EXISTS chats;

-- 4) Drop enum types (after tables that use them are gone)
DROP TYPE IF EXISTS message_state;
DROP TYPE IF EXISTS message_type;

-- 5) Drop helper functions last
DROP FUNCTION IF EXISTS is_ulid(TEXT);

-- 6) (Optional) Extensions created in .up
DROP EXTENSION IF EXISTS pg_trgm;

COMMIT;
