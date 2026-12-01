-- The create-stream handler checks for an existing live stream before
-- inserting, but two concurrent requests could both pass the check. Enforce
-- "one live stream per host" in the database.

-- End all but the newest live stream of any host that already has several.
UPDATE live_streams ls
SET status = 'ended', end_time = COALESCE(ls.end_time, NOW())
WHERE ls.status = 'live'
  AND ls.deleted_at IS NULL
  AND EXISTS (
      SELECT 1 FROM live_streams newer
      WHERE newer.host_id = ls.host_id
        AND newer.status = 'live'
        AND newer.deleted_at IS NULL
        AND (newer.created_at, newer.id) > (ls.created_at, ls.id)
  );

CREATE UNIQUE INDEX ux_live_streams_one_live_per_host
  ON live_streams(host_id)
  WHERE status = 'live' AND deleted_at IS NULL;
