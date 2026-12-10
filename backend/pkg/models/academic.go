package models

import (
	"time"

	"gorm.io/gorm"
)

type AcademicYear struct {
	UUIDPrimaryKey
	SchoolID  *string   `json:"school_id,omitempty" gorm:"type:uuid;index"`
	School    *School   `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	Year      string    `json:"year" gorm:"type:varchar(20);not null"`
	IsActive  bool      `json:"is_active" gorm:"default:false"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

type Semester struct {
	UUIDPrimaryKey
	SchoolID       *string       `json:"school_id,omitempty" gorm:"type:uuid;index"`
	School         *School       `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	AcademicYearID string        `json:"academic_year_id" gorm:"type:uuid;index;not null"`
	AcademicYear   *AcademicYear `json:"academic_year,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:AcademicYearID;references:ID"`
	Name           string        `json:"name" gorm:"type:varchar(20);not null"`
	OrderNo        int           `json:"order_no" gorm:"not null"`
	IsActive       bool          `json:"is_active" gorm:"default:false"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *AcademicYear) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }
func (m *Semester) BeforeCreate(_ *gorm.DB) error     { m.ID = ensureUUID(m.ID); return nil }
