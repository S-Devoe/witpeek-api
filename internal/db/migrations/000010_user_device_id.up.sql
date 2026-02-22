
ALTER TABLE user_devices
ADD COLUMN device_id TEXT;


CREATE INDEX IF NOT EXISTS idx_user_devices_device_id_not_null
ON user_devices(device_id)
WHERE device_id IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS ux_user_devices_user_device_id
ON user_devices(user_id, device_id)
WHERE device_id IS NOT NULL;