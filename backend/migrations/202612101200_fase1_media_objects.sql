-- Fase 1.4: Unified Private Storage Service (media_objects)
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS media_objects (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    uploader_user_id UUID REFERENCES users(id) ON DELETE SET NULL,
    scope VARCHAR(40) NOT NULL,
    owner_entity_type VARCHAR(40),
    owner_entity_id UUID,
    storage_driver VARCHAR(20) NOT NULL,
    object_key TEXT NOT NULL,
    original_name VARCHAR(255) NOT NULL,
    mime_type VARCHAR(100) NOT NULL,
    size_bytes BIGINT NOT NULL,
    sha256 VARCHAR(64) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_media_objects_size_positive CHECK (size_bytes > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_media_objects_key
    ON media_objects (object_key)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_media_objects_school_owner
    ON media_objects (school_id, owner_entity_type, owner_entity_id);

CREATE INDEX IF NOT EXISTS idx_media_objects_school_scope
    ON media_objects (school_id, scope);

CREATE INDEX IF NOT EXISTS idx_media_objects_deleted_at
    ON media_objects (deleted_at);
