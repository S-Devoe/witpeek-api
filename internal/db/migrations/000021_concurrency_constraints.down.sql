DROP INDEX IF EXISTS ux_chats_personal_key;
ALTER TABLE chats DROP COLUMN IF EXISTS personal_key;
DROP INDEX IF EXISTS ux_follows_pair;
