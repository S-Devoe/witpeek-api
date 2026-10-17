-- Duplicate tokens are allowed while this migration is applied, so keep only
-- the most recently used row per token before restoring uniqueness.
DELETE FROM user_devices a
USING user_devices b
WHERE a.device_token = b.device_token
  AND (a.last_used_at, a.id) < (b.last_used_at, b.id);

-- Re-add the unique constraint on device_token
ALTER TABLE user_devices ADD CONSTRAINT user_devices_device_token_key UNIQUE (device_token);
