-- Enum for incident source type (post or livestream)
CREATE TYPE incident_source_type AS ENUM ('post', 'livestream');

-- Enum for response status
CREATE TYPE response_status AS ENUM ('active', 'completed', 'cancelled');

-- Table to track incident response settings on posts/livestreams
CREATE TABLE incident_response_settings (
    id VARCHAR(26) PRIMARY KEY,
    source_type incident_source_type NOT NULL,
    source_id VARCHAR(26) NOT NULL,  -- post_id or livestream_id
    author_id VARCHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    is_response_active BOOLEAN NOT NULL DEFAULT TRUE,  -- whether new responses are allowed
    deactivated_at TIMESTAMPTZ,  -- when the author deactivated responses
    deactivation_reason TEXT,  -- optional reason for deactivation
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    
    UNIQUE(source_type, source_id)
);

-- Table to track individual responders to incidents
CREATE TABLE incident_responders (
    id VARCHAR(26) PRIMARY KEY,
    incident_id VARCHAR(26) NOT NULL REFERENCES incident_response_settings(id) ON DELETE CASCADE,
    responder_id VARCHAR(26) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    status response_status NOT NULL DEFAULT 'active',
    response_message TEXT,  -- optional message when responding
    responded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,  -- when responder marks as completed
    cancelled_at TIMESTAMPTZ,  -- if responder cancels their response
    
    UNIQUE(incident_id, responder_id)  -- one user can only respond once per incident
);

-- Indexes for efficient queries
CREATE INDEX idx_incident_response_settings_source ON incident_response_settings(source_type, source_id);
CREATE INDEX idx_incident_response_settings_author ON incident_response_settings(author_id);
CREATE INDEX idx_incident_response_settings_active ON incident_response_settings(is_response_active) WHERE is_response_active = TRUE;

CREATE INDEX idx_incident_responders_incident ON incident_responders(incident_id);
CREATE INDEX idx_incident_responders_user ON incident_responders(responder_id);
CREATE INDEX idx_incident_responders_status ON incident_responders(status);

-- Trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_incident_response_settings_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_update_incident_response_settings_updated_at
    BEFORE UPDATE ON incident_response_settings
    FOR EACH ROW
    EXECUTE FUNCTION update_incident_response_settings_updated_at();
