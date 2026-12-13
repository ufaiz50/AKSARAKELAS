-- Rollback Fase 4.1: In-App Notifications & FCM Device Token Registry

DROP TABLE IF EXISTS user_device_tokens;
DROP TABLE IF EXISTS notifications;
