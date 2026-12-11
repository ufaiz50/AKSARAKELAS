package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	LMSMaterialTypeRichText   = "rich_text"
	LMSMaterialTypeFile       = "file"
	LMSMaterialTypeLink       = "link"
	LMSMaterialTypeVideoEmbed = "video_embed"

	LMSMaterialStatusDraft     = "draft"
	LMSMaterialStatusScheduled = "scheduled"
	LMSMaterialStatusPublished = "published"
	LMSMaterialStatusArchived  = "archived"

	LMSProgressViewed    = "viewed"
	LMSProgressCompleted = "completed"
)

type LMSModule struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_modules_school_ta_sort"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_lms_modules_school_ta_sort"`
	Title                string         `json:"title" gorm:"type:varchar(200);not null"`
	Description          string         `json:"description,omitempty" gorm:"type:text"`
	SortOrder            int            `json:"sort_order" gorm:"not null;default:0;index:idx_lms_modules_school_ta_sort"`
	IsPublished          bool           `json:"is_published" gorm:"not null;default:true"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *LMSModule) TableName() string { return "lms_modules" }

func (m *LMSModule) BeforeCreate(_ *gorm.DB) error {
	m.ID = ensureUUID(m.ID)
	return nil
}

type LMSMaterial struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_materials_school_ta_status;index:idx_lms_materials_school_module"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_lms_materials_school_ta_status"`
	ModuleID             *string        `json:"module_id,omitempty" gorm:"type:uuid;index:idx_lms_materials_school_module"`
	Title                string         `json:"title" gorm:"type:varchar(255);not null"`
	ContentType          string         `json:"content_type" gorm:"type:varchar(30);not null;default:'rich_text'"`
	BodyHTML             string         `json:"body_html,omitempty" gorm:"type:text"`
	ExternalURL          string         `json:"external_url,omitempty" gorm:"type:text"`
	MediaObjectID        *string        `json:"media_object_id,omitempty" gorm:"type:uuid"`
	Status               string         `json:"status" gorm:"type:varchar(20);not null;default:'draft';index:idx_lms_materials_school_ta_status"`
	PublishAt            *time.Time     `json:"publish_at,omitempty"`
	SortOrder            int            `json:"sort_order" gorm:"not null;default:0;index:idx_lms_materials_school_ta_status"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *LMSMaterial) TableName() string { return "lms_materials" }

func (m *LMSMaterial) BeforeCreate(_ *gorm.DB) error {
	m.ID = ensureUUID(m.ID)
	return nil
}

// IsVisibleToLearners returns true iff the material is published OR scheduled with publish_at <= now.
func (m LMSMaterial) IsVisibleToLearners(now time.Time) bool {
	switch m.Status {
	case LMSMaterialStatusPublished:
		return true
	case LMSMaterialStatusScheduled:
		return m.PublishAt != nil && !m.PublishAt.After(now)
	default:
		return false
	}
}

type LMSMaterialProgress struct {
	UUIDPrimaryKey
	SchoolID    string     `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_material_progress_school_student"`
	MaterialID  string     `json:"material_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_material_progress_student"`
	StudentID   string     `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_material_progress_student;index:idx_lms_material_progress_school_student"`
	Status      string     `json:"status" gorm:"type:varchar(20);not null;default:'viewed'"`
	ViewedAt    time.Time  `json:"viewed_at" gorm:"not null"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (p *LMSMaterialProgress) TableName() string { return "lms_material_progress" }

func (p *LMSMaterialProgress) BeforeCreate(_ *gorm.DB) error {
	p.ID = ensureUUID(p.ID)
	return nil
}

type LMSAnnouncement struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_announcements_school_ta"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_lms_announcements_school_ta"`
	Title                string         `json:"title" gorm:"type:varchar(255);not null"`
	BodyHTML             string         `json:"body_html" gorm:"type:text;not null"`
	IsPinned             bool           `json:"is_pinned" gorm:"not null;default:false"`
	MediaObjectID        *string        `json:"media_object_id,omitempty" gorm:"type:uuid"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (a *LMSAnnouncement) TableName() string { return "lms_announcements" }

func (a *LMSAnnouncement) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	return nil
}
