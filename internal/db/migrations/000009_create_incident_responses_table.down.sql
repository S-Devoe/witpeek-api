-- Drop triggers first
DROP TRIGGER IF EXISTS trigger_update_incident_response_settings_updated_at ON incident_response_settings;
DROP FUNCTION IF EXISTS update_incident_response_settings_updated_at();

-- Drop tables
DROP TABLE IF EXISTS incident_responders;
DROP TABLE IF EXISTS incident_response_settings;

-- Drop enums
DROP TYPE IF EXISTS response_status;
DROP TYPE IF EXISTS incident_source_type;
