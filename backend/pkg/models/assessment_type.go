package models

import (
	"time"

	"gorm.io/gorm"
)

type AssessmentType struct {
	UUIDPrimaryKey
	SchoolID     *string   `json:"school_id,omitempty" gorm:"type:uuid;index"`
	Name         string    `json:"name" gorm:"type:varchar(100);not null"`
	InputType    string    `json:"input_type" gorm:"type:varchar(20);not null"` // "number" or "select"
	Options      string    `json:"options" gorm:"type:text"`                    // JSON string array
	Category     string    `json:"category" gorm:"type:varchar(40);index"`
	ReportLayout string    `json:"report_layout" gorm:"type:varchar(30);default:'auto'"`
	MinScore     *float64  `json:"min_score,omitempty" gorm:"type:numeric"`
	MaxScore     *float64  `json:"max_score,omitempty" gorm:"type:numeric"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (a *AssessmentType) BeforeCreate(_ *gorm.DB) error { a.ID = ensureUUID(a.ID); return nil }
