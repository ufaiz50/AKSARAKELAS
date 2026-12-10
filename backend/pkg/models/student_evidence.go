package models

import (
	"time"

	"gorm.io/gorm"
)

type StudentEvidence struct {
	UUIDPrimaryKey
	SchoolID     *string        `json:"school_id,omitempty" gorm:"type:uuid;index:idx_student_evidence_scope;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	EnrollmentID *string        `json:"enrollment_id,omitempty" gorm:"type:uuid;index"`
	StudentID    string         `json:"student_id" gorm:"type:uuid;not null;index:idx_student_evidence_scope;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	BookID       string         `json:"book_id" gorm:"type:uuid;not null;index:idx_student_evidence_scope;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	Book         *Book          `json:"book,omitempty" gorm:"foreignKey:BookID;references:ID"`
	Semester     int            `json:"semester" gorm:"not null;index:idx_student_evidence_scope;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	AcademicYear string         `json:"academic_year" gorm:"type:varchar(20);not null;index:idx_student_evidence_scope;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	FilePath     string         `json:"-" gorm:"type:text;not null"`
	FileURL      string         `json:"file_url" gorm:"type:text;not null"`
	OriginalName string         `json:"original_name" gorm:"type:varchar(255)"`
	MimeType     string         `json:"mime_type" gorm:"type:varchar(80);not null"`
	FileSize     int64          `json:"file_size"`
	Caption      string         `json:"caption" gorm:"type:text"`
	ActivityDate *time.Time     `json:"activity_date" gorm:"type:date"`
	DisplayOrder int            `json:"display_order" gorm:"not null;default:1;uniqueIndex:uq_student_evidence_slot,where:deleted_at IS NULL"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *StudentEvidence) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type UpdateStudentEvidence struct {
	SchoolID     *string    `json:"school_id"`
	Caption      string     `json:"caption"`
	ActivityDate *time.Time `json:"activity_date"`
	DisplayOrder int        `json:"display_order" binding:"min=1,max=3"`
}
