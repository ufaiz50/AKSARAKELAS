package models

import (
	"time"

	"gorm.io/gorm"
)

type ReportCardStatus string

const (
	ReportCardDraft     ReportCardStatus = "draft"
	ReportCardFinalized ReportCardStatus = "finalized"
)

type ReportCard struct {
	UUIDPrimaryKey
	SchoolID        *string          `json:"school_id,omitempty" gorm:"type:uuid;index:idx_report_term_student_school,unique"`
	School          *School          `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	StudentID       string           `json:"student_id" gorm:"type:uuid;index:idx_report_term_student_school,unique"`
	Semester        int              `json:"semester" gorm:"index:idx_report_term_student_school,unique"`
	AcademicYear    string           `json:"academic_year" gorm:"type:varchar(20);index:idx_report_term_student_school,unique"`
	Status          ReportCardStatus `json:"status" gorm:"type:varchar(20);not null;default:draft"`
	FinalizedAt     *time.Time       `json:"finalized_at"`
	Snapshot        []byte           `json:"-" gorm:"type:jsonb"`
	SnapshotHash    string           `json:"snapshot_hash,omitempty" gorm:"type:varchar(64)"`
	SnapshotVersion int              `json:"snapshot_version" gorm:"not null;default:1"`
	CreatedAt       time.Time        `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time        `json:"updated_at" gorm:"autoUpdateTime"`
}

func (r *ReportCard) BeforeCreate(_ *gorm.DB) error { r.ID = ensureUUID(r.ID); return nil }
