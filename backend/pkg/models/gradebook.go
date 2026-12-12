package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	GradebookComponentFormatif = "formatif"
	GradebookComponentSumatif  = "sumatif"
	GradebookComponentSASSAT   = "sas_sat"

	GradebookSourceManual        = "manual"
	GradebookSourceLMSAssignment = "lms_assignment"
	GradebookSourceCBTExam       = "cbt_exam"

	GradebookRoundingHalfUpInt = "half_up_int"
	GradebookRoundingHalfUp2DP = "half_up_2dp"

	DefaultFormatifWeight = 30
	DefaultSumatifWeight  = 40
	DefaultSASSATWeight   = 30
	DefaultKKTPThreshold  = 75.0
)

type GradebookWeightConfig struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null"`
	AcademicYearID       string         `json:"academic_year_id" gorm:"type:uuid;not null"`
	SemesterID           string         `json:"semester_id" gorm:"type:uuid;not null"`
	TeachingAssignmentID *string        `json:"teaching_assignment_id,omitempty" gorm:"type:uuid"`
	FormatifWeight       int            `json:"formatif_weight" gorm:"type:smallint;not null;default:30"`
	SumatifWeight        int            `json:"sumatif_weight" gorm:"type:smallint;not null;default:40"`
	SasSatWeight         int            `json:"sas_sat_weight" gorm:"type:smallint;not null;default:30"`
	RoundingMode         string         `json:"rounding_mode" gorm:"type:varchar(16);not null;default:'half_up_int'"`
	KKTPThreshold        float64        `json:"kktp_threshold" gorm:"column:kktp_threshold;type:numeric(5,2);not null;default:75"`
	UpdatedBy            *string        `json:"updated_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (g *GradebookWeightConfig) TableName() string { return "gradebook_weight_configs" }

func (g *GradebookWeightConfig) BeforeCreate(_ *gorm.DB) error {
	g.ID = ensureUUID(g.ID)
	return nil
}

type GradebookColumn struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_gb_columns_school_ta;index:idx_gb_columns_school_lo"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_gb_columns_school_ta"`
	Title                string         `json:"title" gorm:"type:varchar(255);not null"`
	Component            string         `json:"component" gorm:"type:varchar(16);not null;index:idx_gb_columns_school_ta"`
	LearningObjectiveID  *string        `json:"learning_objective_id,omitempty" gorm:"type:uuid;index:idx_gb_columns_school_lo"`
	SourceType           string         `json:"source_type" gorm:"type:varchar(24);not null;default:'manual'"`
	SourceID             *string        `json:"source_id,omitempty" gorm:"type:uuid"`
	MaxScore             float64        `json:"max_score" gorm:"type:numeric(6,2);not null;default:100"`
	ColumnWeight         float64        `json:"column_weight" gorm:"type:numeric(6,2);not null;default:1"`
	SortOrder            int            `json:"sort_order" gorm:"not null;default:0;index:idx_gb_columns_school_ta"`
	IsIncludedInFinal    bool           `json:"is_included_in_final" gorm:"not null;default:true"`
	LastSyncedAt         *time.Time     `json:"last_synced_at,omitempty"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (c *GradebookColumn) TableName() string { return "gradebook_columns" }

func (c *GradebookColumn) BeforeCreate(_ *gorm.DB) error {
	c.ID = ensureUUID(c.ID)
	return nil
}

type GradebookScore struct {
	UUIDPrimaryKey
	SchoolID         string     `json:"school_id" gorm:"type:uuid;not null;index:idx_gb_scores_school_column;index:idx_gb_scores_school_student"`
	ColumnID         string     `json:"column_id" gorm:"type:uuid;not null;uniqueIndex:uq_gb_scores_column_student;index:idx_gb_scores_school_column"`
	StudentID        string     `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_gb_scores_column_student;index:idx_gb_scores_school_student"`
	RawScore         *float64   `json:"raw_score,omitempty" gorm:"type:numeric(6,2)"`
	NormalizedScore  *float64   `json:"normalized_score,omitempty" gorm:"type:numeric(6,2)"`
	IsManualOverride bool       `json:"is_manual_override" gorm:"not null;default:false"`
	Notes            string     `json:"notes,omitempty" gorm:"type:text"`
	GradedBy         *string    `json:"graded_by,omitempty" gorm:"type:uuid"`
	GradedAt         *time.Time `json:"graded_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (s *GradebookScore) TableName() string { return "gradebook_scores" }

func (s *GradebookScore) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	return nil
}

type SubjectFinalGrade struct {
	UUIDPrimaryKey
	SchoolID                  string         `json:"school_id" gorm:"type:uuid;not null;index:idx_sfg_school_ta;index:idx_sfg_school_student_term"`
	TeachingAssignmentID      string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_sfg_school_ta"`
	ClassID                   string         `json:"class_id" gorm:"type:uuid;not null"`
	SubjectID                 string         `json:"subject_id" gorm:"type:uuid;not null"`
	StudentID                 string         `json:"student_id" gorm:"type:uuid;not null;index:idx_sfg_school_student_term"`
	EnrollmentID              *string        `json:"enrollment_id,omitempty" gorm:"type:uuid"`
	AcademicYear              string         `json:"academic_year" gorm:"type:varchar(20);not null;index:idx_sfg_school_student_term"`
	Semester                  int            `json:"semester" gorm:"type:smallint;not null;index:idx_sfg_school_student_term"`
	FormatifAvg               *float64       `json:"formatif_avg,omitempty" gorm:"type:numeric(6,2)"`
	SumatifAvg                *float64       `json:"sumatif_avg,omitempty" gorm:"type:numeric(6,2)"`
	SasSatAvg                 *float64       `json:"sas_sat_avg,omitempty" gorm:"type:numeric(6,2)"`
	FinalScore                *float64       `json:"final_score,omitempty" gorm:"type:numeric(6,2)"`
	FinalScoreRounded         *int           `json:"final_score_rounded,omitempty" gorm:"type:smallint"`
	Predicate                 *string        `json:"predicate,omitempty" gorm:"type:varchar(4)"`
	HighestTPID               *string        `json:"highest_tp_id,omitempty" gorm:"type:uuid"`
	LowestTPID                *string        `json:"lowest_tp_id,omitempty" gorm:"type:uuid"`
	GeneratedDescription      string         `json:"generated_description,omitempty" gorm:"type:text"`
	FinalDescription          string         `json:"final_description,omitempty" gorm:"type:text"`
	ManuallyEditedDescription bool           `json:"manually_edited_description" gorm:"not null;default:false"`
	AIAssisted                bool           `json:"ai_assisted" gorm:"not null;default:false"`
	WeightSnapshotJSON        *string        `json:"weight_snapshot_json,omitempty" gorm:"type:jsonb"`
	ComputedAt                time.Time      `json:"computed_at" gorm:"not null"`
	UpdatedBy                 *string        `json:"updated_by,omitempty" gorm:"type:uuid"`
	CreatedAt                 time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt                 time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt                 gorm.DeletedAt `json:"-" gorm:"index"`
}

func (g *SubjectFinalGrade) TableName() string { return "subject_final_grades" }

func (g *SubjectFinalGrade) BeforeCreate(_ *gorm.DB) error {
	g.ID = ensureUUID(g.ID)
	return nil
}
