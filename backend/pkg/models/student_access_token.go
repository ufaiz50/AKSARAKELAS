package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	SessionTypeLMSClass      = "lms_class"
	SessionTypeLMSAssignment = "lms_assignment"
	SessionTypeCBTExam       = "cbt_exam"

	StudentSessionStatusActive  = "active"
	StudentSessionStatusClosed  = "closed"
	StudentSessionStatusRevoked = "revoked"
)

type StudentAccessSession struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_sas_school_class_status;index:idx_sas_school_ta"`
	AcademicYearID       string         `json:"academic_year_id" gorm:"type:uuid;not null"`
	SemesterID           string         `json:"semester_id" gorm:"type:uuid;not null"`
	ClassID              string         `json:"class_id" gorm:"type:uuid;not null;index:idx_sas_school_class_status"`
	TeachingAssignmentID *string        `json:"teaching_assignment_id,omitempty" gorm:"type:uuid;index:idx_sas_school_ta"`
	SessionType          string         `json:"session_type" gorm:"type:varchar(30);not null;default:'lms_class'"`
	TargetEntityType     string         `json:"target_entity_type,omitempty" gorm:"type:varchar(40)"`
	TargetEntityID       *string        `json:"target_entity_id,omitempty" gorm:"type:uuid"`
	Title                string         `json:"title" gorm:"type:varchar(200);not null"`
	StartsAt             time.Time      `json:"starts_at" gorm:"not null"`
	ExpiresAt            time.Time      `json:"expires_at" gorm:"not null"`
	Status               string         `json:"status" gorm:"type:varchar(20);not null;default:'active';index:idx_sas_school_class_status"`
	AllowMultiRedeem     bool           `json:"allow_multi_redeem" gorm:"not null;default:true"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	ClosedAt             *time.Time     `json:"closed_at,omitempty"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (s *StudentAccessSession) TableName() string { return "student_access_sessions" }

func (s *StudentAccessSession) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	return nil
}

type StudentSessionToken struct {
	UUIDPrimaryKey
	SchoolID     string     `json:"school_id" gorm:"type:uuid;not null;index:idx_sst_school_session;index:idx_sst_school_student"`
	SessionID    string     `json:"session_id" gorm:"type:uuid;not null;index:idx_sst_school_session"`
	StudentID    string     `json:"student_id" gorm:"type:uuid;not null;index:idx_sst_school_student"`
	TokenHash    string     `json:"-" gorm:"type:char(64);not null;uniqueIndex"`
	TokenHint    string     `json:"token_hint" gorm:"type:varchar(12);not null"`
	ExpiresAt    time.Time  `json:"expires_at" gorm:"not null"`
	RedeemedAt   *time.Time `json:"redeemed_at,omitempty"`
	LastUsedAt   *time.Time `json:"last_used_at,omitempty"`
	RedeemCount  int        `json:"redeem_count" gorm:"not null;default:0"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	RevokedBy    *string    `json:"revoked_by,omitempty" gorm:"type:uuid"`
	RevokeReason string     `json:"revoke_reason,omitempty" gorm:"type:varchar(120)"`
	CreatedAt    time.Time  `json:"created_at" gorm:"autoCreateTime"`
}

func (t *StudentSessionToken) TableName() string { return "student_session_tokens" }

func (t *StudentSessionToken) BeforeCreate(_ *gorm.DB) error {
	t.ID = ensureUUID(t.ID)
	return nil
}
