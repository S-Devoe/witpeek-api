-- Trusted contacts table
CREATE TABLE trusted_contacts (
    id CHAR(26) PRIMARY KEY NOT NULL,
    user_id CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    contact_id CHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    -- A user can only add the same person once
    UNIQUE(user_id, contact_id),
    -- A user cannot add themselves
    CHECK(user_id != contact_id)
);

CREATE INDEX idx_trusted_contacts_user_id ON trusted_contacts(user_id);
CREATE INDEX idx_trusted_contacts_contact_id ON trusted_contacts(contact_id);
