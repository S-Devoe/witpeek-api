-- Drop triggers
DROP TRIGGER IF EXISTS trigger_update_peak_viewer_count ON live_streams;
DROP TRIGGER IF EXISTS trigger_live_streams_updated_at ON live_streams;

-- Drop functions
DROP FUNCTION IF EXISTS update_peak_viewer_count();
DROP FUNCTION IF EXISTS update_live_streams_updated_at();

-- Drop tables (in reverse order of dependencies)
DROP TABLE IF EXISTS live_stream_likes;
DROP TABLE IF EXISTS live_stream_comments;
DROP TABLE IF EXISTS live_stream_viewers;
DROP TABLE IF EXISTS live_streams;

-- Drop enum types
DROP TYPE IF EXISTS live_stream_status;
