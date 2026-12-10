package models

import (
	"time"

	"gorm.io/gorm"
)

type CurriculumTemplate struct {
	UUIDPrimaryKey
	SchoolID    *string                  `json:"school_id,omitempty" gorm:"type:uuid;index"`
	Code        string                   `json:"code" gorm:"type:varchar(80);not null"`
	Name        string                   `json:"name" gorm:"type:varchar(255);not null"`
	Version     string                   `json:"version" gorm:"type:varchar(40);not null"`
	Phase       string                   `json:"phase" gorm:"type:varchar(30);not null"`
	Source      string                   `json:"source" gorm:"type:varchar(255)"`
	IsActive    bool                     `json:"is_active" gorm:"not null;default:true"`
	PublishedAt *time.Time               `json:"published_at"`
	Nodes       []CurriculumTemplateNode `json:"nodes,omitempty" gorm:"foreignKey:TemplateID;references:ID"`
	CreatedAt   time.Time                `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time                `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt   gorm.DeletedAt           `json:"-" gorm:"index"`
}

func (m *CurriculumTemplate) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type CurriculumTemplateNode struct {
	UUIDPrimaryKey
	TemplateID        string                   `json:"template_id" gorm:"type:uuid;not null;index"`
	ParentID          *string                  `json:"parent_id,omitempty" gorm:"type:uuid;index"`
	Parent            *CurriculumTemplateNode  `json:"-" gorm:"foreignKey:ParentID;references:ID;constraint:OnDelete:CASCADE"`
	Children          []CurriculumTemplateNode `json:"children,omitempty" gorm:"foreignKey:ParentID;references:ID"`
	Code              string                   `json:"code" gorm:"type:varchar(80);not null;index"`
	Title             string                   `json:"title" gorm:"type:text;not null"`
	Category          string                   `json:"category" gorm:"type:varchar(40);not null;index"`
	NodeType          string                   `json:"node_type" gorm:"type:varchar(30);not null;index"`
	OrderNo           int                      `json:"order_no" gorm:"not null;default:0"`
	Semester          int                      `json:"semester" gorm:"not null;default:0"`
	Phase             string                   `json:"phase" gorm:"type:varchar(30);not null"`
	ReportVisible     bool                     `json:"report_visible" gorm:"not null;default:true"`
	NarrativeTemplate string                   `json:"narrative_template" gorm:"type:text"`
	SourceSheet       string                   `json:"source_sheet" gorm:"type:varchar(100)"`
	CreatedAt         time.Time                `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time                `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt         gorm.DeletedAt           `json:"-" gorm:"index"`
}

func (m *CurriculumTemplateNode) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type CurriculumApplication struct {
	UUIDPrimaryKey
	TemplateID   string              `json:"template_id" gorm:"type:uuid;not null;index"`
	Template     *CurriculumTemplate `json:"template,omitempty" gorm:"foreignKey:TemplateID;references:ID"`
	SchoolID     string              `json:"school_id" gorm:"type:uuid;not null;index"`
	ClassID      *string             `json:"class_id,omitempty" gorm:"type:uuid;index"`
	AcademicYear string              `json:"academic_year" gorm:"type:varchar(20);not null;index"`
	Semester     int                 `json:"semester" gorm:"not null;index"`
	CreatedAt    time.Time           `json:"created_at" gorm:"autoCreateTime"`
	DeletedAt    gorm.DeletedAt      `json:"-" gorm:"index"`
}

func (m *CurriculumApplication) BeforeCreate(_ *gorm.DB) error { m.ID = ensureUUID(m.ID); return nil }

type ApplyCurriculumTemplate struct {
	SchoolID     *string `json:"school_id"`
	ClassID      *string `json:"class_id"`
	AcademicYear string  `json:"academic_year" binding:"required"`
	Semester     int     `json:"semester" binding:"required,min=1,max=2"`
}
