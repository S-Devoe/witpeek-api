-- Account deletion: soft delete first, hard delete after the retention period.
ALTER TABLE users ADD COLUMN deleted_at TIMESTAMPTZ;

-- Uniqueness only applies to live accounts, so a user whose account is
-- soft-deleted can register again with the same phone number, email or username.
DROP INDEX IF EXISTS users_phone_number_country_dial_code_key;
CREATE UNIQUE INDEX users_phone_number_country_dial_code_key
  ON users (phone_number, country_dial_code)
  WHERE deleted_at IS NULL;

DROP INDEX IF EXISTS idx_users_email_not_null;
CREATE UNIQUE INDEX idx_users_email_not_null
  ON users (email)
  WHERE email IS NOT NULL AND deleted_at IS NULL;

DROP INDEX IF EXISTS idx_usernames;
CREATE UNIQUE INDEX idx_usernames
  ON users (username)
  WHERE username IS NOT NULL AND deleted_at IS NULL;

-- Used by the hard-delete job to find accounts past the retention period.
CREATE INDEX idx_users_deleted_at ON users (deleted_at) WHERE deleted_at IS NOT NULL;
