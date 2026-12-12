package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	P5RatingBB  = "BB"  // Belum Berkembang
	P5RatingMB  = "MB"  // Mulai Berkembang
	P5RatingBSH = "BSH" // Berkembang Sesuai Harapan
	P5RatingSAB = "SAB" // Sangat Berkembang

	EkskulPredicateSangatBaik = "Sangat Baik"
	EkskulPredicateBaik       = "Baik"
	EkskulPredicateCukup      = "Cukup"
	EkskulPredicateKurang     = "Kurang"

	PromotionNaikKelas    = "naik_kelas"
	PromotionTinggalKelas = "tinggal_kelas"
	PromotionLulus        = "lulus"
	PromotionTidakLulus   = "tidak_lulus"
)

func IsValidP5Rating(rating string) bool {
	switch strings.ToUpper(strings.TrimSpace(rating)) {
	case P5RatingBB, P5RatingMB, P5RatingBSH, P5RatingSAB:
		return true
	default:
		return false
	}
}

func NormalizeP5Rating(rating string) string {
	return strings.ToUpper(strings.TrimSpace(rating))
}

func P5RatingLabel(rating string) string {
	switch NormalizeP5Rating(rating) {
	case P5RatingBB:
		return "Belum Berkembang"
	case P5RatingMB:
		return "Mulai Berkembang"
	case P5RatingBSH:
		return "Berkembang Sesuai Harapan"
	case P5RatingSAB:
		return "Sangat Berkembang"
	default:
		return strings.TrimSpace(rating)
	}
}

func IsValidEkskulPredicate(pred string) bool {
	switch strings.TrimSpace(pred) {
	case EkskulPredicateSangatBaik, EkskulPredicateBaik, EkskulPredicateCukup, EkskulPredicateKurang:
		return true
	default:
		return false
	}
}

func IsValidPromotionDecision(decision string) bool {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case PromotionNaikKelas, PromotionTinggalKelas, PromotionLulus, PromotionTidakLulus:
		return true
	default:
		return false
	}
}

func IsTerminalGradeLevel(gradeLevel int) bool {
	return gradeLevel == 6 || gradeLevel == 9 || gradeLevel == 12
}

func IsPromotionDecisionAllowedForGrade(gradeLevel int, decision string) bool {
	d := strings.ToLower(strings.TrimSpace(decision))
	if !IsValidPromotionDecision(d) {
		return false
	}
	if gradeLevel < 1 || gradeLevel > 12 {
		return true
	}
	if IsTerminalGradeLevel(gradeLevel) {
		return d == PromotionLulus || d == PromotionTidakLulus
	}
	return d == PromotionNaikKelas || d == PromotionTinggalKelas
}

func PromotionDecisionLabel(decision string, targetGrade *int16) string {
	switch strings.ToLower(strings.TrimSpace(decision)) {
	case PromotionNaikKelas:
		if targetGrade != nil && *targetGrade >= 1 && *targetGrade <= 12 {
			return "Naik ke Kelas " + formatRomanOrGrade(*targetGrade)
		}
		return "Naik Kelas"
	case PromotionTinggalKelas:
		return "Tinggal Kelas"
	case PromotionLulus:
		return "Lulus"
	case PromotionTidakLulus:
		return "Tidak Lulus"
	default:
		return strings.TrimSpace(decision)
	}
}

func formatRomanOrGrade(grade int16) string {
	switch grade {
	case 1:
		return "I (1)"
	case 2:
		return "II (2)"
	case 3:
		return "III (3)"
	case 4:
		return "IV (4)"
	case 5:
		return "V (5)"
	case 6:
		return "VI (6)"
	case 7:
		return "VII (7)"
	case 8:
		return "VIII (8)"
	case 9:
		return "IX (9)"
	case 10:
		return "X (10)"
	case 11:
		return "XI (11)"
	case 12:
		return "XII (12)"
	default:
		return ""
	}
}

type P5Project struct {
	UUIDPrimaryKey
	SchoolID       string         `json:"school_id" gorm:"type:uuid;not null;index:idx_p5_projects_school_class_term"`
	ClassID        string         `json:"class_id" gorm:"type:uuid;not null;index:idx_p5_projects_school_class_term"`
	AcademicYear   string         `json:"academic_year" gorm:"type:varchar(20);not null;index:idx_p5_projects_school_class_term"`
	Semester       int            `json:"semester" gorm:"type:smallint;not null;index:idx_p5_projects_school_class_term"`
	Theme          string         `json:"theme" gorm:"type:varchar(150);not null"`
	Title          string         `json:"title" gorm:"type:varchar(255);not null"`
	Description    string         `json:"description,omitempty" gorm:"type:text"`
	DimensionsJSON *string        `json:"dimensions_json" gorm:"type:jsonb;not null;default:'[]'"`
	SortOrder      int            `json:"sort_order" gorm:"not null;default:0;index:idx_p5_projects_school_class_term"`
	CreatedBy      *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt      time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt      gorm.DeletedAt `json:"-" gorm:"index"`
}

func (p *P5Project) TableName() string { return "p5_projects" }

func (p *P5Project) BeforeCreate(_ *gorm.DB) error {
	p.ID = ensureUUID(p.ID)
	if p.DimensionsJSON == nil || strings.TrimSpace(*p.DimensionsJSON) == "" {
		empty := "[]"
		p.DimensionsJSON = &empty
	}
	return nil
}

type P5StudentAssessment struct {
	UUIDPrimaryKey
	SchoolID             string    `json:"school_id" gorm:"type:uuid;not null;index:idx_p5_assessments_school_student"`
	ProjectID            string    `json:"project_id" gorm:"type:uuid;not null;uniqueIndex:uq_p5_assessments_project_student"`
	StudentID            string    `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_p5_assessments_project_student;index:idx_p5_assessments_school_student"`
	DimensionRatingsJSON *string   `json:"dimension_ratings_json" gorm:"type:jsonb;not null;default:'[]'"`
	ProcessNotes         string    `json:"process_notes,omitempty" gorm:"type:text"`
	UpdatedBy            *string   `json:"updated_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (a *P5StudentAssessment) TableName() string { return "p5_student_assessments" }

func (a *P5StudentAssessment) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	if a.DimensionRatingsJSON == nil || strings.TrimSpace(*a.DimensionRatingsJSON) == "" {
		empty := "[]"
		a.DimensionRatingsJSON = &empty
	}
	return nil
}

type StudentExtracurricular struct {
	UUIDPrimaryKey
	SchoolID     string         `json:"school_id" gorm:"type:uuid;not null;index:idx_student_ekskul_school_term_student"`
	StudentID    string         `json:"student_id" gorm:"type:uuid;not null;index:idx_student_ekskul_school_term_student"`
	ClassID      string         `json:"class_id" gorm:"type:uuid;not null"`
	AcademicYear string         `json:"academic_year" gorm:"type:varchar(20);not null;index:idx_student_ekskul_school_term_student"`
	Semester     int            `json:"semester" gorm:"type:smallint;not null;index:idx_student_ekskul_school_term_student"`
	ActivityName string         `json:"activity_name" gorm:"type:varchar(150);not null"`
	Predicate    string         `json:"predicate" gorm:"type:varchar(20);not null"`
	Description  string         `json:"description,omitempty" gorm:"type:text"`
	SortOrder    int            `json:"sort_order" gorm:"not null;default:0;index:idx_student_ekskul_school_term_student"`
	UpdatedBy    *string        `json:"updated_by,omitempty" gorm:"type:uuid"`
	CreatedAt    time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt    time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt    gorm.DeletedAt `json:"-" gorm:"index"`
}

func (e *StudentExtracurricular) TableName() string { return "student_extracurriculars" }

func (e *StudentExtracurricular) BeforeCreate(_ *gorm.DB) error {
	e.ID = ensureUUID(e.ID)
	return nil
}

type StudentPromotionDecision struct {
	UUIDPrimaryKey
	SchoolID         string    `json:"school_id" gorm:"type:uuid;not null;uniqueIndex:uq_student_promotion_term;index:idx_student_promotion_school_class_term"`
	StudentID        string    `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_student_promotion_term"`
	ClassID          string    `json:"class_id" gorm:"type:uuid;not null;index:idx_student_promotion_school_class_term"`
	AcademicYear     string    `json:"academic_year" gorm:"type:varchar(20);not null;uniqueIndex:uq_student_promotion_term;index:idx_student_promotion_school_class_term"`
	Semester         int       `json:"semester" gorm:"type:smallint;not null;uniqueIndex:uq_student_promotion_term;index:idx_student_promotion_school_class_term"`
	Decision         string    `json:"decision" gorm:"type:varchar(24);not null"`
	TargetGradeLevel *int16    `json:"target_grade_level,omitempty" gorm:"type:smallint"`
	DecisionNote     string    `json:"decision_note,omitempty" gorm:"type:text"`
	DecidedBy        *string   `json:"decided_by,omitempty" gorm:"type:uuid"`
	DecidedAt        time.Time `json:"decided_at" gorm:"not null"`
	CreatedAt        time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (d *StudentPromotionDecision) TableName() string { return "student_promotion_decisions" }

func (d *StudentPromotionDecision) BeforeCreate(_ *gorm.DB) error {
	d.ID = ensureUUID(d.ID)
	if d.DecidedAt.IsZero() {
		d.DecidedAt = time.Now().UTC()
	}
	return nil
}
