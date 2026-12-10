package models

import (
	"time"

	"gorm.io/gorm"
)

type Book struct {
	UUIDPrimaryKey
	Title             string          `json:"title"`
	Author            string          `json:"author"`
	SchoolID          *string         `json:"school_id,omitempty" gorm:"type:uuid;index"`
	School            *School         `json:"school,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:SchoolID;references:ID"`
	ParentID          *string         `json:"parent_id,omitempty" gorm:"type:uuid;index"`
	Parent            *Book           `json:"parent,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:ParentID;references:ID"`
	Children          []Book          `json:"children,omitempty" gorm:"foreignKey:ParentID;references:ID"`
	ReferenceID       *string         `json:"reference_id,omitempty" gorm:"type:uuid;index"`
	Reference         *Book           `json:"reference,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:ReferenceID;references:ID"`
	TeacherID         *string         `json:"teacher_id,omitempty" gorm:"type:uuid;index"`
	Teacher           *User           `json:"teacher,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:TeacherID;references:ID"`
	StudentID         *string         `json:"student_id,omitempty" gorm:"type:uuid"`
	Student           *Student        `json:"student,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:StudentID;references:ID"`
	AssessmentTypeID  *string         `json:"assessment_type_id,omitempty" gorm:"type:uuid"`
	AssessmentType    *AssessmentType `json:"assessment_type,omitempty" gorm:"constraint:OnUpdate:CASCADE,OnDelete:SET NULL;foreignKey:AssessmentTypeID;references:ID"`
	Code              string          `json:"code" gorm:"type:varchar(50);index"`
	Category          string          `json:"category" gorm:"type:varchar(40);not null;default:foundation_element;index"`
	NodeType          string          `json:"node_type" gorm:"type:varchar(30);not null;default:subject;index"`
	OrderNo           int             `json:"order_no" gorm:"not null;default:0;index"`
	Semester          int             `json:"semester" gorm:"not null;default:0;index"` // 0 applies to every semester
	Phase             string          `json:"phase" gorm:"type:varchar(30);not null;default:pondasi;index:idx_books_school_group_phase"`
	SubjectGroup      string          `json:"subject_group" gorm:"type:varchar(20);not null;default:wajib;index:idx_books_school_group_phase"`
	Jenjang           *string         `json:"jenjang,omitempty" gorm:"type:varchar(10)"`
	ReportVisible     bool            `json:"report_visible" gorm:"not null;default:true"`
	NarrativeTemplate string          `json:"narrative_template" gorm:"type:text"`
	ClassID           *string         `json:"class_id,omitempty" gorm:"type:uuid;index"`
	TemplateNodeID    *string         `json:"template_node_id,omitempty" gorm:"type:uuid;index"`
	ApplicationID     *string         `json:"application_id,omitempty" gorm:"type:uuid;index"`
	CreatedAt         time.Time       `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time       `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt         gorm.DeletedAt  `json:"-" gorm:"index"`
}

func (b *Book) BeforeCreate(_ *gorm.DB) error { b.ID = ensureUUID(b.ID); return nil }

type CreateBook struct {
	Title             string  `json:"title" binding:"required"`
	Author            string  `json:"author" binding:"required"`
	SchoolID          *string `json:"school_id"`
	ParentID          *string `json:"parent_id"`
	ReferenceID       *string `json:"reference_id"`
	TeacherID         *string `json:"teacher_id"`
	StudentID         *string `json:"student_id"`
	AssessmentTypeID  *string `json:"assessment_type_id"`
	Code              string  `json:"code"`
	Category          string  `json:"category"`
	NodeType          string  `json:"node_type"`
	OrderNo           int     `json:"order_no"`
	Semester          int     `json:"semester" binding:"min=0,max=2"`
	Phase             string  `json:"phase"`
	SubjectGroup      string  `json:"subject_group"`
	Jenjang           *string `json:"jenjang"`
	ReportVisible     *bool   `json:"report_visible"`
	NarrativeTemplate string  `json:"narrative_template"`
}

type UpdateBook struct {
	Title             string  `json:"title"`
	Author            string  `json:"author"`
	SchoolID          *string `json:"school_id"`
	ParentID          *string `json:"parent_id"`
	ReferenceID       *string `json:"reference_id"`
	TeacherID         *string `json:"teacher_id"`
	StudentID         *string `json:"student_id"`
	AssessmentTypeID  *string `json:"assessment_type_id"`
	Code              string  `json:"code"`
	Category          string  `json:"category"`
	NodeType          string  `json:"node_type"`
	OrderNo           int     `json:"order_no"`
	Semester          int     `json:"semester" binding:"min=0,max=2"`
	Phase             string  `json:"phase"`
	SubjectGroup      string  `json:"subject_group"`
	Jenjang           *string `json:"jenjang"`
	ReportVisible     *bool   `json:"report_visible"`
	NarrativeTemplate string  `json:"narrative_template"`
}
