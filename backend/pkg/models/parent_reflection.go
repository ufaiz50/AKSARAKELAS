package models

import (
	"time"

	"gorm.io/gorm"
)

type ParentReflectionStatus string

const (
	ParentReflectionDraft     ParentReflectionStatus = "draft"
	ParentReflectionConfirmed ParentReflectionStatus = "confirmed"
)

type ParentReflection struct {
	UUIDPrimaryKey
	SchoolID     *string                `json:"school_id,omitempty" gorm:"type:uuid;index:idx_parent_reflection_term_student_school,unique,where:deleted_at IS NULL"`
	School       *School                `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	EnrollmentID *string                `json:"enrollment_id,omitempty" gorm:"type:uuid;index"`
	Enrollment   *StudentEnrollment     `json:"enrollment,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:EnrollmentID;references:ID"`
	StudentID    string                 `json:"student_id" gorm:"type:uuid;index:idx_parent_reflection_term_student_school,unique,where:deleted_at IS NULL"`
	Student      *Student               `json:"student,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:StudentID;references:ID"`
	Semester     int                    `json:"semester" gorm:"index:idx_parent_reflection_term_student_school,unique,where:deleted_at IS NULL"`
	AcademicYear string                 `json:"academic_year" gorm:"type:varchar(20);index:idx_parent_reflection_term_student_school,unique,where:deleted_at IS NULL"`
	Reflection   string                 `json:"reflection" gorm:"type:text"`
	Status       ParentReflectionStatus `json:"status" gorm:"type:varchar(20);not null;default:draft;index"`
	ConfirmedAt  *time.Time             `json:"confirmed_at,omitempty"`
	HistoryJSON  string                 `json:"history_json" gorm:"type:text"`
	CreatedAt    time.Time              `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time              `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt         `json:"-" gorm:"index"`
}

func (p *ParentReflection) BeforeCreate(_ *gorm.DB) error { p.ID = ensureUUID(p.ID); return nil }

type UpsertParentReflection struct {
	SchoolID     *string `json:"school_id"`
	EnrollmentID *string `json:"enrollment_id"`
	StudentID    string  `json:"student_id" binding:"required"`
	Semester     int     `json:"semester" binding:"required,min=1,max=2"`
	AcademicYear string  `json:"academic_year" binding:"required"`
	Reflection   string  `json:"reflection"`
}
