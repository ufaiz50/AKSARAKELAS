package models

import (
	"time"

	"gorm.io/gorm"
)

type AuditLog struct {
	UUIDPrimaryKey
	SchoolID     *string   `json:"school_id,omitempty" gorm:"type:uuid;index"`
	Actor        string    `json:"actor" gorm:"type:varchar(120);index"`
	Action       string    `json:"action" gorm:"type:varchar(80);not null;index"`
	EntityType   string    `json:"entity_type" gorm:"type:varchar(80);not null;index"`
	EntityID     string    `json:"entity_id" gorm:"type:uuid;index"`
	StudentID    *string   `json:"student_id,omitempty" gorm:"type:uuid;index"`
	Semester     int       `json:"semester" gorm:"index"`
	AcademicYear string    `json:"academic_year" gorm:"type:varchar(20);index"`
	Reason       string    `json:"reason" gorm:"type:text"`
	BeforeJSON   string    `json:"before_json" gorm:"type:text"`
	AfterJSON    string    `json:"after_json" gorm:"type:text"`
	IPAddress    string    `json:"ip_address,omitempty" gorm:"type:varchar(64);index"`
	CreatedAt    time.Time `json:"created_at" gorm:"autoCreateTime;index"`
}

func (a *AuditLog) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	return nil
}
