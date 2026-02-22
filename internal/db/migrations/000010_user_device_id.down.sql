DROP INDEX IF EXISTS ux_user_devices_user_device_id;

-- Drop lookup index on device_id
DROP INDEX IF EXISTS idx_user_devices_device_id_not_null;

-- Drop column
ALTER TABLE user_devices
DROP COLUMN IF EXISTS device_id;