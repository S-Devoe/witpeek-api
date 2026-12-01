-- Restoring the full unique indexes fails if a deleted account and a live one
-- share details; hard-delete (or rename) those rows before rolling back.
DROP INDEX IF EXISTS idx_users_deleted_at;

DROP INDEX IF EXISTS idx_usernames;
CREATE UNIQUE INDEX idx_usernames ON users (username) WHERE username IS NOT NULL;

DROP INDEX IF EXISTS idx_users_email_not_null;
CREATE UNIQUE INDEX idx_users_email_not_null ON users (email) WHERE email IS NOT NULL;

DROP INDEX IF EXISTS users_phone_number_country_dial_code_key;
CREATE UNIQUE INDEX users_phone_number_country_dial_code_key ON users (phone_number, country_dial_code);

ALTER TABLE users DROP COLUMN deleted_at;
