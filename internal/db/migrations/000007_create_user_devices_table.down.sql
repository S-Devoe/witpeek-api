
-- Drop all notification-related tables and indexes
DROP TABLE IF EXISTS notification_delivery_log;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS user_devices;

-- Drop custom types
DROP TYPE IF EXISTS device_type;
DROP TYPE IF EXISTS notification_type;
DROP TYPE IF EXISTS notification_delivery_status;

