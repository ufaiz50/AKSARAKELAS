package models

import (
	"time"

	"gorm.io/gorm"
)

type AssessmentGroup struct {
	UUIDPrimaryKey
	SchoolID  *string   `json:"school_id,omitempty" gorm:"type:uuid;index"`
	School    *School   `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	ClassID   string    `json:"class_id" gorm:"type:uuid;not null;index"`
	Class     *Class    `json:"class,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:ClassID;references:ID"`
	Name      string    `json:"name" gorm:"type:varchar(100);not null"`
	CreatedAt time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt gorm.DeletedAt `json:"-" gorm:"index"`

	Subjects []AssessmentGroupSubject `json:"subjects,omitempty" gorm:"foreignKey:AssessmentGroupID;references:ID"`
}

func (a *AssessmentGroup) BeforeCreate(_ *gorm.DB) error { a.ID = ensureUUID(a.ID); return nil }

type AssessmentGroupSubject struct {
	UUIDPrimaryKey
	AssessmentGroupID string           `json:"assessment_group_id" gorm:"type:uuid;not null;index:idx_assessment_group_subject,unique,where:deleted_at IS NULL"`
	AssessmentGroup   *AssessmentGroup `json:"assessment_group,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:AssessmentGroupID;references:ID"`
	BookID            string           `json:"book_id" gorm:"type:uuid;not null;index:idx_assessment_group_subject,unique,where:deleted_at IS NULL"`
	Book              *Book            `json:"book,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:BookID;references:ID"`
	CreatedAt         time.Time        `json:"created_at" gorm:"autoCreateTime"`
	DeletedAt         gorm.DeletedAt   `json:"-" gorm:"index"`
}

func (s *AssessmentGroupSubject) BeforeCreate(_ *gorm.DB) error { s.ID = ensureUUID(s.ID); return nil }

type CreateAssessmentGroup struct {
	Name     string  `json:"name" binding:"required"`
	ClassID  string  `json:"class_id" binding:"required"`
	SchoolID *string `json:"school_id"`
}

type UpdateAssessmentGroup struct {
	Name     string  `json:"name" binding:"required"`
	SchoolID *string `json:"school_id"`
}

type AssignAssessmentGroupSubject struct {
	BookIDs []string `json:"book_ids" binding:"required"`
}

type CopyAssessmentGroup struct {
	Name    string `json:"name" binding:"required"`
	ClassID string `json:"class_id" binding:"required"`
}
