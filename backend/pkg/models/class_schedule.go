package models

import (
	"time"

	"gorm.io/gorm"
)

type ClassSchedule struct {
	UUIDPrimaryKey
	SchoolID             string              `json:"school_id" gorm:"type:uuid;not null;index:idx_class_schedules_class_day;index:idx_class_schedules_teacher_day"`
	AcademicYearID       string              `json:"academic_year_id" gorm:"type:uuid;not null;index:idx_class_schedules_class_day;index:idx_class_schedules_teacher_day"`
	SemesterID           string              `json:"semester_id" gorm:"type:uuid;not null;index:idx_class_schedules_class_day;index:idx_class_schedules_teacher_day"`
	TeachingAssignmentID string              `json:"teaching_assignment_id" gorm:"type:uuid;not null;index"`
	TeachingAssignment   *TeachingAssignment `json:"teaching_assignment,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:TeachingAssignmentID;references:ID"`
	ClassID              string              `json:"class_id" gorm:"type:uuid;not null;index:idx_class_schedules_class_day"`
	Class                *Class              `json:"class,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:ClassID;references:ID"`
	TeacherID            string              `json:"teacher_id" gorm:"type:uuid;not null;index:idx_class_schedules_teacher_day"`
	Teacher              *User               `json:"teacher,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:RESTRICT;foreignKey:TeacherID;references:ID"`
	DayOfWeek            int16               `json:"day_of_week" gorm:"type:smallint;not null;index:idx_class_schedules_class_day;index:idx_class_schedules_teacher_day"`
	StartTime            string              `json:"start_time" gorm:"type:time without time zone;not null"`
	EndTime              string              `json:"end_time" gorm:"type:time without time zone;not null"`
	Room                 string              `json:"room,omitempty" gorm:"type:varchar(60)"`
	CreatedAt            time.Time           `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time           `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt      `json:"-" gorm:"index"`
}

func (s *ClassSchedule) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	return nil
}

type CreateClassSchedule struct {
	SchoolID             *string `json:"school_id"`
	TeachingAssignmentID string  `json:"teaching_assignment_id" binding:"required"`
	DayOfWeek            int16   `json:"day_of_week" binding:"required,min=1,max=7"`
	StartTime            string  `json:"start_time" binding:"required"`
	EndTime              string  `json:"end_time" binding:"required"`
	Room                 string  `json:"room"`
}

type UpdateClassSchedule struct {
	SchoolID             *string `json:"school_id"`
	TeachingAssignmentID string  `json:"teaching_assignment_id"`
	DayOfWeek            *int16  `json:"day_of_week"`
	StartTime            string  `json:"start_time"`
	EndTime              string  `json:"end_time"`
	Room                 *string `json:"room"`
}
