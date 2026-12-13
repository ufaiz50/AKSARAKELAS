package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	MediaScopeSchoolLogo     = "school_logo"
	MediaScopeSchoolStamp    = "school_stamp"
	MediaScopeHeadmasterSign = "headmaster_sign"
	MediaScopeCoverDocx      = "cover_docx"
	MediaScopeStudentPhoto   = "student_photo"
	MediaScopeUserAvatar     = "user_avatar"
	MediaScopeEvidence       = "evidence"
	MediaScopeLMSMaterial    = "lms_material"
	MediaScopeAssignment     = "assignment_submission"
	MediaScopeCBTQuestion    = "cbt_question_media"
	MediaScopeReportExport   = "report_export"
	MediaScopeLegerExport    = "leger_export"
)

type MediaObject struct {
	UUIDPrimaryKey
	SchoolID        string         `json:"school_id" gorm:"type:uuid;not null;index:idx_media_objects_school_owner;index:idx_media_objects_school_scope"`
	UploaderUserID  *string        `json:"uploader_user_id,omitempty" gorm:"type:uuid;index"`
	Scope           string         `json:"scope" gorm:"type:varchar(40);not null;index:idx_media_objects_school_scope"`
	OwnerEntityType string         `json:"owner_entity_type,omitempty" gorm:"type:varchar(40);index:idx_media_objects_school_owner"`
	OwnerEntityID   *string        `json:"owner_entity_id,omitempty" gorm:"type:uuid;index:idx_media_objects_school_owner"`
	StorageDriver   string         `json:"storage_driver" gorm:"type:varchar(20);not null"`
	ObjectKey       string         `json:"object_key" gorm:"type:text;not null;uniqueIndex:uq_media_objects_key,where:deleted_at IS NULL"`
	OriginalName    string         `json:"original_name" gorm:"type:varchar(255);not null"`
	MimeType        string         `json:"mime_type" gorm:"type:varchar(100);not null"`
	SizeBytes       int64          `json:"size_bytes" gorm:"not null"`
	SHA256          string         `json:"sha256" gorm:"column:sha256;type:varchar(64);not null"`
	CreatedAt       time.Time      `json:"created_at" gorm:"autoCreateTime"`
	DeletedAt       gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *MediaObject) BeforeCreate(_ *gorm.DB) error {
	m.ID = ensureUUID(m.ID)
	return nil
}
