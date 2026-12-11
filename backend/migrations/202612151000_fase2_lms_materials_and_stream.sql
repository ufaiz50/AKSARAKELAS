-- Fase 2.2: Virtual Classrooms, Modules, Materials, Progress & Announcements
-- Idempotent PostgreSQL migration.

CREATE TABLE IF NOT EXISTS lms_modules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    title VARCHAR(200) NOT NULL,
    description TEXT,
    sort_order INT NOT NULL DEFAULT 0,
    is_published BOOLEAN NOT NULL DEFAULT TRUE,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_lms_modules_school_ta_sort
    ON lms_modules (school_id, teaching_assignment_id, sort_order);

CREATE INDEX IF NOT EXISTS idx_lms_modules_deleted_at
    ON lms_modules (deleted_at);

CREATE TABLE IF NOT EXISTS lms_materials (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    module_id UUID REFERENCES lms_modules(id) ON DELETE SET NULL,
    title VARCHAR(255) NOT NULL,
    content_type VARCHAR(30) NOT NULL DEFAULT 'rich_text',
    body_html TEXT,
    external_url TEXT,
    media_object_id UUID REFERENCES media_objects(id) ON DELETE SET NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'draft',
    publish_at TIMESTAMPTZ,
    sort_order INT NOT NULL DEFAULT 0,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ,
    CONSTRAINT chk_lms_materials_content_type CHECK (content_type IN ('rich_text', 'file', 'link', 'video_embed')),
    CONSTRAINT chk_lms_materials_status CHECK (status IN ('draft', 'scheduled', 'published', 'archived')),
    CONSTRAINT chk_lms_materials_scheduled_publish_at CHECK (status <> 'scheduled' OR publish_at IS NOT NULL)
);

CREATE INDEX IF NOT EXISTS idx_lms_materials_school_ta_status
    ON lms_materials (school_id, teaching_assignment_id, status, sort_order);

CREATE INDEX IF NOT EXISTS idx_lms_materials_school_module
    ON lms_materials (school_id, module_id);

CREATE INDEX IF NOT EXISTS idx_lms_materials_deleted_at
    ON lms_materials (deleted_at);

CREATE TABLE IF NOT EXISTS lms_material_progress (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    material_id UUID NOT NULL REFERENCES lms_materials(id) ON DELETE CASCADE,
    student_id UUID NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    status VARCHAR(20) NOT NULL DEFAULT 'viewed',
    viewed_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT chk_lms_material_progress_status CHECK (status IN ('viewed', 'completed'))
);

CREATE UNIQUE INDEX IF NOT EXISTS uq_lms_material_progress_student
    ON lms_material_progress (material_id, student_id);

CREATE INDEX IF NOT EXISTS idx_lms_material_progress_school_student
    ON lms_material_progress (school_id, student_id);

CREATE TABLE IF NOT EXISTS lms_announcements (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    school_id UUID NOT NULL REFERENCES schools(id) ON DELETE CASCADE,
    teaching_assignment_id UUID NOT NULL REFERENCES teaching_assignments(id) ON DELETE CASCADE,
    title VARCHAR(255) NOT NULL,
    body_html TEXT NOT NULL,
    is_pinned BOOLEAN NOT NULL DEFAULT FALSE,
    media_object_id UUID REFERENCES media_objects(id) ON DELETE SET NULL,
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMPTZ
);

CREATE INDEX IF NOT EXISTS idx_lms_announcements_school_ta
    ON lms_announcements (school_id, teaching_assignment_id, is_pinned DESC, created_at DESC);

CREATE INDEX IF NOT EXISTS idx_lms_announcements_deleted_at
    ON lms_announcements (deleted_at);
