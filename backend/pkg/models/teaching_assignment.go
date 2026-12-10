package models

import (
	"time"

	"gorm.io/gorm"
)

type TeachingAssignment struct {
	UUIDPrimaryKey
	SchoolID       string         `json:"school_id" gorm:"type:uuid;not null;uniqueIndex:uq_teaching_assignment_slot,where:deleted_at IS NULL;index:idx_teaching_assignments_teacher;index:idx_teaching_assignments_class"`
	AcademicYearID string         `json:"academic_year_id" gorm:"type:uuid;not null;uniqueIndex:uq_teaching_assignment_slot,where:deleted_at IS NULL"`
	AcademicYear   *AcademicYear  `json:"academic_year,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;foreignKey:AcademicYearID;references:ID"`
	SemesterID     string         `json:"semester_id" gorm:"type:uuid;not null;uniqueIndex:uq_teaching_assignment_slot,where:deleted_at IS NULL"`
	Semester       *Semester      `json:"semester,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;foreignKey:SemesterID;references:ID"`
	ClassID        string         `json:"class_id" gorm:"type:uuid;not null;uniqueIndex:uq_teaching_assignment_slot,where:deleted_at IS NULL;index:idx_teaching_assignments_class"`
	Class          *Class         `json:"class,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:ClassID;references:ID"`
	SubjectID      string         `json:"subject_id" gorm:"type:uuid;not null;uniqueIndex:uq_teaching_assignment_slot,where:deleted_at IS NULL"`
	Subject        *Book          `json:"subject,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:SubjectID;references:ID"`
	TeacherID      string         `json:"teacher_id" gorm:"type:uuid;not null;index:idx_teaching_assignments_teacher"`
	Teacher        *User          `json:"teacher,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;foreignKey:TeacherID;references:ID"`
	IsActive       bool           `json:"is_active" gorm:"not null;default:true;index:idx_teaching_assignments_teacher;index:idx_teaching_assignments_class"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

func (t *TeachingAssignment) BeforeCreate(_ *gorm.DB) error {
	t.ID = ensureUUID(t.ID)
	return nil
}

type CreateTeachingAssignment struct {
	SchoolID       *string `json:"school_id"`
	AcademicYearID string  `json:"academic_year_id" binding:"required"`
	SemesterID     string  `json:"semester_id" binding:"required"`
	ClassID        string  `json:"class_id" binding:"required"`
	SubjectID      string  `json:"subject_id" binding:"required"`
	TeacherID      string  `json:"teacher_id" binding:"required"`
	IsActive       *bool   `json:"is_active"`
}

type UpdateTeachingAssignment struct {
	SchoolID  *string `json:"school_id"`
	TeacherID string  `json:"teacher_id"`
	IsActive  *bool   `json:"is_active"`
}
