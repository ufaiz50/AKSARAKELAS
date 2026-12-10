package models

import (
	"time"

	"gorm.io/gorm"
)

type StudentHealthExamination struct {
	UUIDPrimaryKey
	SchoolID          *string        `json:"school_id,omitempty" gorm:"type:uuid;index:idx_health_scope,unique,where:deleted_at IS NULL"`
	EnrollmentID      *string        `json:"enrollment_id,omitempty" gorm:"type:uuid;index"`
	StudentID         string         `json:"student_id" gorm:"type:uuid;not null;index:idx_health_scope,unique,where:deleted_at IS NULL"`
	Semester          int            `json:"semester" gorm:"not null;index:idx_health_scope,unique,where:deleted_at IS NULL"`
	AcademicYear      string         `json:"academic_year" gorm:"type:varchar(20);not null;index:idx_health_scope,unique,where:deleted_at IS NULL"`
	Period            int            `json:"period" gorm:"not null;index:idx_health_scope,unique,where:deleted_at IS NULL"`
	ExaminationDate   *time.Time `json:"examination_date" gorm:"type:date"`
	NutritionStatus   int        `json:"nutrition_status" gorm:"not null;default:0"`
	HairHead          int        `json:"hair_head" gorm:"not null;default:0"`
	VisionEyes        int        `json:"vision_eyes" gorm:"not null;default:0"`
	HearingEars       int        `json:"hearing_ears" gorm:"not null;default:0"`
	Nose              int        `json:"nose" gorm:"not null;default:0"`
	MouthTeeth        int        `json:"mouth_teeth" gorm:"not null;default:0"`
	Skin              int        `json:"skin" gorm:"not null;default:0"`
	Nails             int        `json:"nails" gorm:"not null;default:0"`
	BodyHygiene       int        `json:"body_hygiene" gorm:"not null;default:0"`
	ClothingHygiene   int        `json:"clothing_hygiene" gorm:"not null;default:0"`
	WeightKg          *float64   `json:"weight_kg" gorm:"type:decimal(6,2)"`
	HeightCm          *float64   `json:"height_cm" gorm:"type:decimal(6,2)"`
	HeadCircumference *float64   `json:"head_circumference_cm" gorm:"type:decimal(6,2)"`
	Notes             string     `json:"notes" gorm:"type:text"`
	CreatedAt         time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt         gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *StudentHealthExamination) BeforeCreate(_ *gorm.DB) error {
	m.ID = ensureUUID(m.ID)
	return nil
}

type UpsertStudentHealthExamination struct {
	SchoolID          *string    `json:"school_id"`
	EnrollmentID      *string    `json:"enrollment_id"`
	StudentID         string     `json:"student_id" binding:"required"`
	Semester          int        `json:"semester" binding:"required,min=1,max=2"`
	AcademicYear      string     `json:"academic_year" binding:"required"`
	Period            int        `json:"period" binding:"required,min=1,max=4"`
	ExaminationDate   *time.Time `json:"examination_date"`
	NutritionStatus   int        `json:"nutrition_status" binding:"min=0,max=3"`
	HairHead          int        `json:"hair_head" binding:"min=0,max=3"`
	VisionEyes        int        `json:"vision_eyes" binding:"min=0,max=3"`
	HearingEars       int        `json:"hearing_ears" binding:"min=0,max=3"`
	Nose              int        `json:"nose" binding:"min=0,max=3"`
	MouthTeeth        int        `json:"mouth_teeth" binding:"min=0,max=3"`
	Skin              int        `json:"skin" binding:"min=0,max=3"`
	Nails             int        `json:"nails" binding:"min=0,max=3"`
	BodyHygiene       int        `json:"body_hygiene" binding:"min=0,max=3"`
	ClothingHygiene   int        `json:"clothing_hygiene" binding:"min=0,max=3"`
	WeightKg          *float64   `json:"weight_kg" binding:"omitempty,gte=0,lte=300"`
	HeightCm          *float64   `json:"height_cm" binding:"omitempty,gte=0,lte=250"`
	HeadCircumference *float64   `json:"head_circumference_cm" binding:"omitempty,gte=0,lte=100"`
	Notes             string     `json:"notes"`
}

type BulkUpsertStudentHealth struct {
	SchoolID *string                          `json:"school_id"`
	Items    []UpsertStudentHealthExamination `json:"items" binding:"required,min=1,max=500,dive"`
}
