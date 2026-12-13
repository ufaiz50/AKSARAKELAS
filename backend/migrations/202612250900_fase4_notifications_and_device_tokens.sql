-- Fase 4.1: In-App Notifications & Optional FCM Device Token Registry
-- Idempotent PostgreSQL 16 migration.

-- 1. Tenant-scoped In-App Notifications
CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    recipient_user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    recipient_role VARCHAR(30) NOT NULL,
    category VARCHAR(40) NOT NULL,
    title VARCHAR(180) NOT NULL,
    body TEXT NOT NULL DEFAULT '',
    entity_type VARCHAR(50),
    entity_id UUID,
    action_url VARCHAR(255) NOT NULL DEFAULT '',
    metadata_json JSONB NULL,
    is_read BOOLEAN NOT NULL DEFAULT FALSE,
    read_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_notifications_category CHECK (
        category IN (
            'material_published',
            'announcement_posted',
            'assignment_published',
            'assignment_graded',
            'cbt_published',
            'report_finalized',
            'subscription_billing',
            'system'
        )
    )
);

CREATE INDEX IF NOT EXISTS idx_notifications_recipient_feed
    ON notifications (school_id, recipient_user_id, is_read, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_notifications_created_at
    ON notifications (created_at);

-- 2. User FCM Device Token Registry (soft-revoked via revoked_at)
CREATE TABLE IF NOT EXISTS user_device_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    platform VARCHAR(16) NOT NULL,
    fcm_token VARCHAR(512) NOT NULL,
    device_label VARCHAR(120) NOT NULL DEFAULT '',
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_user_device_tokens_platform CHECK (platform IN ('android', 'ios', 'web'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_user_device_tokens_active
    ON user_device_tokens (user_id, fcm_token)
    WHERE revoked_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_user_device_tokens_school_user
    ON user_device_tokens (school_id, user_id)
    WHERE revoked_at IS NULL;
