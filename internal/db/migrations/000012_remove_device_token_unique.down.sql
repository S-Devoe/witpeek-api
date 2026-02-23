-- Re-add the unique constraint on device_token
ALTER TABLE user_devices ADD CONSTRAINT user_devices_device_token_key UNIQUE (device_token);
