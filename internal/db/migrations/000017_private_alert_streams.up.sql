-- live_streams.is_public already exists but was never set from the host's
-- alert settings. It is now set when a stream starts (private alert = false)
-- and drives who can see the stream on the map. Backfill streams that are
-- currently live so private alerts don't stay visible to everyone.
UPDATE live_streams ls
SET is_public = false
FROM alert_settings a
WHERE a.user_id = ls.host_id
  AND a.alert_type = 'private'
  AND ls.status = 'live';

CREATE INDEX IF NOT EXISTS idx_live_streams_live_visibility
  ON live_streams(is_public, created_at DESC)
  WHERE status = 'live' AND deleted_at IS NULL;
