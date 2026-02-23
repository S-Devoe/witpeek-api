-- Remove the unique constraint on device_token since device_id is the real unique identifier.
-- The existing index idx_user_devices_device_token is kept for fast lookups.
ALTER TABLE user_devices DROP CONSTRAINT user_devices_device_token_key;
