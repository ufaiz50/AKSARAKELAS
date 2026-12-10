package models

import (
	"time"

	"gorm.io/gorm"
)

type ReportWatermark struct {
	UUIDPrimaryKey
	SchoolID  *string   `json:"school_id,omitempty" gorm:"type:uuid;index;not null"`
	School    *School   `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:SchoolID;references:ID"`
	Name      string    `json:"name" gorm:"type:varchar(150);not null"`
	ImageData string    `json:"image_data" gorm:"type:text;not null"` // data:image/png;base64,...
	Classes   []Class   `json:"classes,omitempty" gorm:"foreignKey:CoverWatermarkID;references:ID"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

func (w *ReportWatermark) BeforeCreate(_ *gorm.DB) error { w.ID = ensureUUID(w.ID); return nil }
