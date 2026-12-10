package models

import (
	"time"

	"gorm.io/gorm"
)

type Class struct {
	UUIDPrimaryKey
	Name              string        `json:"name" gorm:"index:idx_class_name_school,unique,where:deleted_at IS NULL;not null"`
	SchoolID          *string       `json:"school_id,omitempty" gorm:"type:uuid;index:idx_class_name_school,unique,where:deleted_at IS NULL;index:idx_classes_school_ay_grade"`
	School            *School       `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	Level             string        `json:"level" gorm:"type:varchar(20);not null"`
	GradeLevel        *int16        `json:"grade_level,omitempty" gorm:"type:smallint;index:idx_classes_school_ay_grade"`
	Fase              *string       `json:"fase,omitempty" gorm:"type:varchar(10)"`
	Jurusan           string        `json:"jurusan,omitempty" gorm:"type:varchar(50)"`
	AcademicYearID    *string       `json:"academic_year_id,omitempty" gorm:"type:uuid;index:idx_classes_school_ay_grade"`
	AcademicYear      *AcademicYear `json:"academic_year,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:AcademicYearID;references:ID"`
	Capacity          *int16        `json:"capacity,omitempty" gorm:"type:smallint"`
	HomeroomTeacherID *string       `json:"homeroom_teacher_id,omitempty" gorm:"type:uuid;index"`
	HomeroomTeacher   *User         `json:"homeroom_teacher,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:HomeroomTeacherID;references:ID"`
	CoverWatermarkID  *string       `json:"cover_watermark_id,omitempty" gorm:"type:uuid;index"`

	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

func (c *Class) BeforeCreate(_ *gorm.DB) error { c.ID = ensureUUID(c.ID); return nil }

type CreateClass struct {
	Name              string   `json:"name" binding:"required"`
	Level             string   `json:"level"`
	GradeLevel        *int16   `json:"grade_level"`
	Fase              *string  `json:"fase"`
	Jurusan           string   `json:"jurusan"`
	AcademicYearID    *string  `json:"academic_year_id"`
	Capacity          *int16   `json:"capacity"`
	HomeroomTeacherID *string  `json:"homeroom_teacher_id"`
	SchoolID          *string  `json:"school_id"`
	StudentIDs        []string `json:"student_ids"`
}

type UpdateClass struct {
	Name              string   `json:"name"`
	Level             string   `json:"level"`
	GradeLevel        *int16   `json:"grade_level"`
	Fase              *string  `json:"fase"`
	Jurusan           string   `json:"jurusan"`
	AcademicYearID    *string  `json:"academic_year_id"`
	Capacity          *int16   `json:"capacity"`
	HomeroomTeacherID *string  `json:"homeroom_teacher_id"`
	SchoolID          *string  `json:"school_id"`
	StudentIDs        []string `json:"student_ids"`
}
