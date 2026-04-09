-- Alert type enum
CREATE TYPE alert_type AS ENUM ('public', 'private');

-- Alert settings table (one per user)
CREATE TABLE alert_settings (
    id CHAR(26) PRIMARY KEY NOT NULL,
    user_id CHAR(26) NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    alert_type alert_type NOT NULL DEFAULT 'public',
    alert_radius FLOAT8 NOT NULL DEFAULT 10000, -- radius in meters (ST_Distance uses meters for geography)
    location GEOGRAPHY(POINT, 4326),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_alert_settings_user_id ON alert_settings(user_id);
CREATE INDEX idx_alert_settings_location ON alert_settings USING GIST(location);

-- Trigger to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_alert_settings_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trigger_alert_settings_updated_at
    BEFORE UPDATE ON alert_settings
    FOR EACH ROW
    EXECUTE FUNCTION update_alert_settings_updated_at();
