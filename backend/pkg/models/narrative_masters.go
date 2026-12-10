package models

import (
	"time"

	"gorm.io/gorm"
)

type StructureType struct {
	UUIDPrimaryKey
	SchoolID  string         `json:"school_id" gorm:"type:uuid;not null;uniqueIndex:uq_structure_types_school_code,where:deleted_at IS NULL;index"`
	Code      string         `json:"code" gorm:"type:varchar(80);not null;uniqueIndex:uq_structure_types_school_code,where:deleted_at IS NULL"`
	Name      string         `json:"name" gorm:"type:varchar(255);not null"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *StructureType) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type ReportCategory struct {
	UUIDPrimaryKey
	SchoolID  string         `json:"school_id" gorm:"type:uuid;not null;uniqueIndex:uq_report_categories_school_code,where:deleted_at IS NULL;index"`
	Code      string         `json:"code" gorm:"type:varchar(80);not null;uniqueIndex:uq_report_categories_school_code,where:deleted_at IS NULL"`
	Name      string         `json:"name" gorm:"type:varchar(255);not null"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *ReportCategory) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type BookNarrativeMapping struct {
	UUIDPrimaryKey
	SchoolID         string         `json:"school_id" gorm:"type:uuid;not null;index:idx_book_narrative_mappings_scope,priority:1;uniqueIndex:uq_book_narrative_mapping_option,priority:1,where:deleted_at IS NULL"`
	SubjectID        string         `json:"subject_id" gorm:"type:uuid;not null;index:idx_book_narrative_mappings_scope,priority:2;uniqueIndex:uq_book_narrative_mapping_option,priority:2,where:deleted_at IS NULL"`
	AssessmentTypeID string         `json:"assessment_type_id" gorm:"type:uuid;not null;index:idx_book_narrative_mappings_scope,priority:3;uniqueIndex:uq_book_narrative_mapping_option,priority:3,where:deleted_at IS NULL"`
	InputType        string         `json:"input_type" gorm:"type:varchar(20);not null"`
	MinValue         *float64       `json:"min_value,omitempty" gorm:"type:numeric"`
	MaxValue         *float64       `json:"max_value,omitempty" gorm:"type:numeric"`
	OptionValue      *string        `json:"option_value,omitempty" gorm:"type:text;uniqueIndex:uq_book_narrative_mapping_option,priority:4,where:deleted_at IS NULL"`
	Narrative        string         `json:"narrative" gorm:"type:text;not null"`
	CreatedAt        time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt        gorm.DeletedAt `json:"-" gorm:"index"`
}

func (m *BookNarrativeMapping) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }
