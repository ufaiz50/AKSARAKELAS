package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	RelationshipAyah = "ayah"
	RelationshipIbu  = "ibu"
	RelationshipWali = "wali"
)

func IsValidParentRelationship(rel string) bool {
	switch rel {
	case RelationshipAyah, RelationshipIbu, RelationshipWali:
		return true
	default:
		return false
	}
}

type ParentStudentLink struct {
	UUIDPrimaryKey
	SchoolID     string         `json:"school_id" gorm:"type:uuid;not null;uniqueIndex:uq_parent_student_link,where:deleted_at IS NULL;index:idx_parent_student_links_parent;index:idx_parent_student_links_student"`
	ParentUserID string         `json:"parent_user_id" gorm:"type:uuid;not null;uniqueIndex:uq_parent_student_link,where:deleted_at IS NULL;index:idx_parent_student_links_parent"`
	ParentUser   *User          `json:"parent_user,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:ParentUserID;references:ID"`
	StudentID    string         `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_parent_student_link,where:deleted_at IS NULL;index:idx_parent_student_links_student"`
	Student      *Student       `json:"student,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:CASCADE;foreignKey:StudentID;references:ID"`
	Relationship string         `json:"relationship" gorm:"type:varchar(20);not null"`
	IsPrimary    bool           `json:"is_primary" gorm:"not null;default:false"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (p *ParentStudentLink) BeforeCreate(_ *gorm.DB) error {
	p.ID = ensureUUID(p.ID)
	return nil
}

type CreateParentStudentLink struct {
	SchoolID     *string `json:"school_id"`
	ParentUserID string  `json:"parent_user_id" binding:"required"`
	StudentID    string  `json:"student_id" binding:"required"`
	Relationship string  `json:"relationship" binding:"required"`
	IsPrimary    bool    `json:"is_primary"`
}
