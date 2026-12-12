package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	LMSAssignmentStatusDraft     = "draft"
	LMSAssignmentStatusPublished = "published"
	LMSAssignmentStatusClosed    = "closed"

	LMSAssignmentCategoryFormatif = "formatif"
	LMSAssignmentCategorySumatif  = "sumatif"

	LMSSubmissionStatusDraft             = "draft"
	LMSSubmissionStatusSubmitted         = "submitted"
	LMSSubmissionStatusLate              = "late"
	LMSSubmissionStatusGraded            = "graded"
	LMSSubmissionStatusRevisionRequested = "revision_requested"
)

type LMSAssignment struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_assignments_school_ta_status;index:idx_lms_assignments_school_ta_cat"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_lms_assignments_school_ta_status;index:idx_lms_assignments_school_ta_cat"`
	ModuleID             *string        `json:"module_id,omitempty" gorm:"type:uuid"`
	Title                string         `json:"title" gorm:"type:varchar(255);not null"`
	InstructionsHTML     string         `json:"instructions_html,omitempty" gorm:"type:text"`
	AssessmentCategory   string         `json:"assessment_category" gorm:"type:varchar(16);not null;default:'formatif';index:idx_lms_assignments_school_ta_cat"`
	LearningObjectiveID  *string        `json:"learning_objective_id,omitempty" gorm:"type:uuid"`
	MaxScore             float64        `json:"max_score" gorm:"type:numeric(6,2);not null;default:100"`
	DueAt                *time.Time     `json:"due_at,omitempty"`
	AllowLate            bool           `json:"allow_late" gorm:"not null;default:false"`
	RubricJSON           *string        `json:"rubric_json,omitempty" gorm:"type:jsonb"`
	Status               string         `json:"status" gorm:"type:varchar(20);not null;default:'draft';index:idx_lms_assignments_school_ta_status"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (a *LMSAssignment) TableName() string { return "lms_assignments" }

func (a *LMSAssignment) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	return nil
}

type LMSAssignmentSubmission struct {
	UUIDPrimaryKey
	SchoolID     string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_submissions_school_assignment;index:idx_lms_submissions_school_student"`
	AssignmentID string         `json:"assignment_id" gorm:"type:uuid;not null;index:idx_lms_submissions_school_assignment"`
	StudentID    string         `json:"student_id" gorm:"type:uuid;not null;index:idx_lms_submissions_school_student"`
	TextAnswer   string         `json:"text_answer,omitempty" gorm:"type:text"`
	Status       string         `json:"status" gorm:"type:varchar(24);not null;default:'submitted';index:idx_lms_submissions_school_assignment"`
	SubmittedAt  *time.Time     `json:"submitted_at,omitempty"`
	IsLate       bool           `json:"is_late" gorm:"not null;default:false"`
	Score        *float64       `json:"score,omitempty" gorm:"type:numeric(6,2)"`
	Feedback     string         `json:"feedback,omitempty" gorm:"type:text"`
	GradedBy     *string        `json:"graded_by,omitempty" gorm:"type:uuid"`
	GradedAt     *time.Time     `json:"graded_at,omitempty"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (s *LMSAssignmentSubmission) TableName() string { return "lms_assignment_submissions" }

func (s *LMSAssignmentSubmission) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	return nil
}

type LMSSubmissionAttachment struct {
	UUIDPrimaryKey
	SchoolID      string    `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_submission_attachments_school_sub"`
	SubmissionID  string    `json:"submission_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_submission_attachment;index:idx_lms_submission_attachments_school_sub"`
	MediaObjectID string    `json:"media_object_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_submission_attachment"`
	SortOrder     int       `json:"sort_order" gorm:"not null;default:0"`
	CreatedAt     time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (a *LMSSubmissionAttachment) TableName() string { return "lms_submission_attachments" }

func (a *LMSSubmissionAttachment) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	return nil
}
