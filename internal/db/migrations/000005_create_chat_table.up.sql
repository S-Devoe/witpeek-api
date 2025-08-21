-- Extensions & helpers
CREATE EXTENSION IF NOT EXISTS citext;
CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- ULID validator
CREATE OR REPLACE FUNCTION is_ulid(u TEXT) RETURNS BOOLEAN AS $$
  SELECT u ~ '^[0-9A-HJKMNP-TV-Z]{26}$';
$$ LANGUAGE sql IMMUTABLE;

-- generic updated_at trigger
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
  NEW.updated_at = now();
  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Chats: personal or group
CREATE TABLE chats (
  id           CHAR(26) PRIMARY KEY NOT NULL,
  type         VARCHAR(20) NOT NULL CHECK (type IN ('personal','group')),
  name         VARCHAR(255), -- required for group
  description  TEXT,
  image_url    TEXT,
  created_by   CHAR(26) REFERENCES users(id) ON DELETE SET NULL,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT chats_id_ulid_chk CHECK (is_ulid(id)),
  -- Consistency: groups need a name; personals must not carry group-only fields
  CONSTRAINT chats_group_requires_name_chk CHECK (
    (type = 'group'    AND name IS NOT NULL)
    OR
    (type = 'personal' AND name IS NULL AND description IS NULL AND image_url IS NULL)
  )
);

CREATE INDEX idx_chats_type        ON chats(type);
CREATE INDEX idx_chats_created_by  ON chats(created_by);
CREATE INDEX idx_chats_updated_at  ON chats(updated_at DESC);
CREATE TRIGGER trg_chats_updated_at
BEFORE UPDATE ON chats
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Chat participants: composite PK, lifecycle checks
CREATE TABLE chat_participants (
  chat_id    CHAR(26) NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  user_id    CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  role       VARCHAR(20) NOT NULL DEFAULT 'member' CHECK (role IN ('admin','member')),
  joined_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
  left_at    TIMESTAMPTZ,
  is_active  BOOLEAN NOT NULL DEFAULT TRUE,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (chat_id, user_id),
  CONSTRAINT chat_participants_chat_ulid_chk CHECK (is_ulid(chat_id)),
  CONSTRAINT chat_participants_user_ulid_chk CHECK (is_ulid(user_id)),
  -- Lifecycle: if active, must not have left_at; if not active, must have left_at
  CONSTRAINT chat_participants_active_left_chk CHECK (
    (is_active AND left_at IS NULL) OR (NOT is_active AND left_at IS NOT NULL)
  )
);

-- Only one active row per (chat,user)
CREATE UNIQUE INDEX idx_cp_chat_user_active
  ON chat_participants(chat_id, user_id)
  WHERE is_active = TRUE;
CREATE INDEX idx_cp_user_id           ON chat_participants(user_id);
CREATE INDEX idx_cp_chat_id_active    ON chat_participants(chat_id) WHERE is_active = TRUE;
CREATE TRIGGER trg_cp_updated_at
BEFORE UPDATE ON chat_participants
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Messages
CREATE TYPE m_type AS ENUM ('text','file','image','video','audio');

CREATE TABLE messages (
  id           CHAR(26) PRIMARY KEY NOT NULL,
  chat_id      CHAR(26) NOT NULL REFERENCES chats(id) ON DELETE CASCADE,
  sender_id    CHAR(26) NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  content      TEXT, -- may be NULL for non-text messages
  message_type        m_type NOT NULL DEFAULT 'text',
  file_data    JSONB, -- details for non-text messages
  reply_to_message_id CHAR(26) REFERENCES messages(id) ON DELETE SET NULL,
  is_edited    BOOLEAN NOT NULL DEFAULT FALSE,
  edited_at    TIMESTAMPTZ,
  created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT messages_id_ulid_chk CHECK (is_ulid(id)),
  CONSTRAINT messages_chat_ulid_chk CHECK (is_ulid(chat_id)),
  CONSTRAINT messages_sender_ulid_chk CHECK (is_ulid(sender_id)),
  -- Consistency between content/file_data and message_type
  CONSTRAINT messages_payload_chk CHECK (
    (message_type = 'text'  AND content IS NOT NULL AND file_data IS NULL)
    OR
    (message_type <> 'text' AND file_data IS NOT NULL)
  )
);
CREATE INDEX idx_messages_chat_time   ON messages(chat_id, created_at DESC);
CREATE INDEX idx_messages_sender_id   ON messages(sender_id);
CREATE INDEX idx_messages_reply_to    ON messages(reply_to_message_id);
-- JSONB GIN for structured queries on file_data
CREATE INDEX idx_messages_file_data   ON messages USING GIN (file_data jsonb_path_ops);
CREATE TRIGGER trg_messages_updated_at
BEFORE UPDATE ON messages
FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Message status (delivery/read), composite PK + upsert-friendly
CREATE TYPE message_state AS ENUM ('sent','delivered','read');

CREATE TABLE message_status (
  message_id CHAR(26) NOT NULL REFERENCES messages(id) ON DELETE CASCADE,
  user_id    CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  state      message_state NOT NULL,
  at         TIMESTAMPTZ NOT NULL DEFAULT now(), -- when it reached this state
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (message_id, user_id),
  CONSTRAINT msg_status_msg_ulid_chk CHECK (is_ulid(message_id)),
  CONSTRAINT msg_status_user_ulid_chk CHECK (is_ulid(user_id))
);
CREATE INDEX idx_msg_status_user_state ON message_status(user_id, state);

-- === Personal chat invariants ===
-- 1) personal chats must have exactly two active participants
-- 2) no duplicate personal chat for the same pair of users (order-insensitive)
CREATE OR REPLACE FUNCTION enforce_personal_chat_invariants() RETURNS trigger AS $$
DECLARE
  chat_kind TEXT;
  active_count INT;
  u1 CHAR(26);
  u2 CHAR(26);
  dup_count INT;
BEGIN
  SELECT type INTO chat_kind FROM chats WHERE id = NEW.chat_id;

  IF chat_kind = 'personal' THEN
    -- After any insert/update on participants, ensure <= 2 active
    SELECT count(*) INTO active_count
    FROM chat_participants
    WHERE chat_id = NEW.chat_id AND is_active = TRUE;

    IF active_count > 2 THEN
      RAISE EXCEPTION 'personal chat % cannot have more than two active participants', NEW.chat_id;
    END IF;

    -- If exactly two, ensure this pair doesn't exist in another personal chat
    IF active_count = 2 THEN
      SELECT p1.user_id, p2.user_id INTO u1, u2
      FROM (
        SELECT user_id FROM chat_participants WHERE chat_id = NEW.chat_id AND is_active = TRUE ORDER BY user_id ASC LIMIT 1
      ) p1,
      (
        SELECT user_id FROM chat_participants WHERE chat_id = NEW.chat_id AND is_active = TRUE ORDER BY user_id DESC LIMIT 1
      ) p2;

      -- Count other personal chats with the same ordered pair
      SELECT count(*) INTO dup_count
      FROM chats c
      JOIN chat_participants a ON a.chat_id = c.id AND a.is_active = TRUE
      JOIN chat_participants b ON b.chat_id = c.id AND b.is_active = TRUE AND b.user_id <> a.user_id
      WHERE c.type = 'personal'
        AND LEAST(a.user_id, b.user_id) = LEAST(u1, u2)
        AND GREATEST(a.user_id, b.user_id) = GREATEST(u1, u2)
        AND c.id <> NEW.chat_id;

      IF dup_count > 0 THEN
        RAISE EXCEPTION 'a personal chat already exists for users % and %', u1, u2;
      END IF;
    END IF;
  END IF;

  RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Fire on insert/update of participants; ensure invariants consistently
CREATE TRIGGER trg_cp_enforce_personal
AFTER INSERT OR UPDATE OF is_active, left_at ON chat_participants
FOR EACH ROW EXECUTE FUNCTION enforce_personal_chat_invariants();
