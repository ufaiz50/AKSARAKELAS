package models

import (
	"time"

	"gorm.io/gorm"
)

type DevelopmentNarrative struct {
	UUIDPrimaryKey
	SchoolID       *string        `json:"school_id,omitempty" gorm:"type:uuid;index:idx_narrative_scope,unique,where:deleted_at IS NULL"`
	EnrollmentID   *string        `json:"enrollment_id,omitempty" gorm:"type:uuid;index"`
	StudentID      string         `json:"student_id" gorm:"type:uuid;index:idx_narrative_scope,unique,where:deleted_at IS NULL"`
	BookID         string         `json:"book_id" gorm:"type:uuid;index:idx_narrative_scope,unique,where:deleted_at IS NULL"`
	Book           *Book          `json:"book,omitempty" gorm:"foreignKey:BookID;references:ID"`
	Semester       int            `json:"semester" gorm:"index:idx_narrative_scope,unique,where:deleted_at IS NULL"`
	AcademicYear   string         `json:"academic_year" gorm:"type:varchar(20);index:idx_narrative_scope,unique,where:deleted_at IS NULL"`
	GeneratedText  string         `json:"generated_text" gorm:"type:text"`
	FinalText      string         `json:"final_text" gorm:"type:text"`
	ManuallyEdited bool           `json:"manually_edited" gorm:"not null;default:false"`
	SourceHash     string         `json:"source_hash" gorm:"type:varchar(64)"`
	Status         string         `json:"status" gorm:"type:varchar(30);not null;default:generated;index"` // generated | needs_narrative | manual
	UnmappedItems  []string       `json:"unmapped_items,omitempty" gorm:"-"`
	GeneratedAt    *time.Time     `json:"generated_at"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

const (
	NarrativeStatusGenerated      = "generated"
	NarrativeStatusNeedsNarrative = "needs_narrative"
	NarrativeStatusManual         = "manual"
)

func (m *DevelopmentNarrative) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type GenerateNarrativeInput struct {
	SchoolID     *string `json:"school_id"`
	EnrollmentID *string `json:"enrollment_id"`
	StudentID    string  `json:"student_id" binding:"required"`
	AcademicYear string  `json:"academic_year" binding:"required"`
	Semester     int     `json:"semester" binding:"required,min=1,max=2"`
	UseAI        bool    `json:"use_ai,omitempty"`
	TeacherNotes string  `json:"teacher_notes,omitempty"`
	Tone         string  `json:"tone,omitempty"`
}

type UpdateNarrativeInput struct {
	SchoolID *string `json:"school_id"`
	// FinalText may be empty: empty text (or ResetToDefault) reverts the narrative to its automatic default.
	FinalText      string `json:"final_text"`
	ResetToDefault bool   `json:"reset_to_default,omitempty"`
}

// ResetNarrativeInput is the optional body of POST /development-narratives/:id/reset.
type ResetNarrativeInput struct {
	SchoolID *string `json:"school_id"`
}

// UpsertManualNarrativeInput is the body of PUT /development-narratives/manual
// for direct manual narrative entry per active element (even before grading
// or calling Narasi Standar).
type UpsertManualNarrativeInput struct {
	SchoolID     *string `json:"school_id"`
	EnrollmentID *string `json:"enrollment_id"`
	StudentID    string  `json:"student_id" binding:"required"`
	BookID       string  `json:"book_id" binding:"required"`
	AcademicYear string  `json:"academic_year" binding:"required"`
	Semester     int     `json:"semester" binding:"required,min=1,max=2"`
	FinalText    string  `json:"final_text"`
}
