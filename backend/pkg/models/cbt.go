package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	CBTQuestionTypeMCQSingle   = "mcq_single"
	CBTQuestionTypeMCQMulti    = "mcq_multi"
	CBTQuestionTypeTrueFalse   = "true_false"
	CBTQuestionTypeShortAnswer = "short_answer"
	CBTQuestionTypeEssay       = "essay"

	CBTDifficultyEasy   = "easy"
	CBTDifficultyMedium = "medium"
	CBTDifficultyHard   = "hard"

	CBTCategoryFormatif = "formatif"
	CBTCategorySumatif  = "sumatif"
	CBTCategorySASSAT   = "sas_sat"

	CBTShowResultNever       = "never"
	CBTShowResultAfterSubmit = "after_submit"
	CBTShowResultAfterClose  = "after_close"

	CBTExamStatusDraft     = "draft"
	CBTExamStatusPublished = "published"
	CBTExamStatusClosed    = "closed"

	CBTAttemptStatusInProgress    = "in_progress"
	CBTAttemptStatusSubmitted     = "submitted"
	CBTAttemptStatusAutoSubmitted = "auto_submitted"
	CBTAttemptStatusGraded        = "graded"
)

type CBTQuestion struct {
	UUIDPrimaryKey
	SchoolID            string         `json:"school_id" gorm:"type:uuid;not null;index:idx_cbt_questions_school_subject;index:idx_cbt_questions_school_lo;index:idx_cbt_questions_school_author"`
	SubjectID           string         `json:"subject_id" gorm:"type:uuid;not null;index:idx_cbt_questions_school_subject"`
	LearningObjectiveID *string        `json:"learning_objective_id,omitempty" gorm:"type:uuid;index:idx_cbt_questions_school_lo"`
	AuthorUserID        *string        `json:"author_user_id,omitempty" gorm:"type:uuid;index:idx_cbt_questions_school_author"`
	QuestionType        string         `json:"question_type" gorm:"type:varchar(24);not null;index:idx_cbt_questions_school_subject"`
	StemHTML            string         `json:"stem_html" gorm:"type:text;not null"`
	MediaObjectID       *string        `json:"media_object_id,omitempty" gorm:"type:uuid"`
	OptionsJSON         *string        `json:"options_json,omitempty" gorm:"type:jsonb"`
	AnswerKeyJSON       *string        `json:"answer_key_json,omitempty" gorm:"type:jsonb"`
	ExplanationHTML     string         `json:"explanation_html,omitempty" gorm:"type:text"`
	Difficulty          string         `json:"difficulty" gorm:"type:varchar(16);not null;default:'medium'"`
	DefaultPoints       float64        `json:"default_points" gorm:"type:numeric(6,2);not null;default:1"`
	IsSharedSchool      bool           `json:"is_shared_school" gorm:"not null;default:false"`
	CreatedAt           time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt           gorm.DeletedAt `json:"-" gorm:"index"`
}

func (q *CBTQuestion) TableName() string { return "cbt_questions" }

func (q *CBTQuestion) BeforeCreate(_ *gorm.DB) error {
	q.ID = ensureUUID(q.ID)
	return nil
}

type CBTExam struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_cbt_exams_school_ta_status"`
	TeachingAssignmentID string         `json:"teaching_assignment_id" gorm:"type:uuid;not null;index:idx_cbt_exams_school_ta_status"`
	Title                string         `json:"title" gorm:"type:varchar(255);not null"`
	InstructionsHTML     string         `json:"instructions_html,omitempty" gorm:"type:text"`
	AssessmentCategory   string         `json:"assessment_category" gorm:"type:varchar(24);not null;default:'formatif'"`
	DurationMinutes      int            `json:"duration_minutes" gorm:"not null;default:60"`
	OpensAt              time.Time      `json:"opens_at" gorm:"not null;index:idx_cbt_exams_school_ta_status"`
	ClosesAt             time.Time      `json:"closes_at" gorm:"not null"`
	GraceSeconds         int            `json:"grace_seconds" gorm:"not null;default:15"`
	ShuffleQuestions     bool           `json:"shuffle_questions" gorm:"not null;default:true"`
	ShuffleOptions       bool           `json:"shuffle_options" gorm:"not null;default:true"`
	MaxAttempts          int            `json:"max_attempts" gorm:"not null;default:1"`
	RequireSessionToken  bool           `json:"require_session_token" gorm:"not null;default:false"`
	ShowResultMode       string         `json:"show_result_mode" gorm:"type:varchar(24);not null;default:'after_close'"`
	ShowCorrectAnswers   bool           `json:"show_correct_answers" gorm:"not null;default:false"`
	Status               string         `json:"status" gorm:"type:varchar(20);not null;default:'draft';index:idx_cbt_exams_school_ta_status"`
	CreatedBy            *string        `json:"created_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (e *CBTExam) TableName() string { return "cbt_exams" }

func (e *CBTExam) BeforeCreate(_ *gorm.DB) error {
	e.ID = ensureUUID(e.ID)
	return nil
}

type CBTExamQuestion struct {
	UUIDPrimaryKey
	SchoolID            string    `json:"school_id" gorm:"type:uuid;not null;index:idx_cbt_exam_questions_school_exam;index:idx_cbt_exam_questions_school_question"`
	ExamID              string    `json:"exam_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_exam_questions_item;index:idx_cbt_exam_questions_school_exam"`
	QuestionID          string    `json:"question_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_exam_questions_item;index:idx_cbt_exam_questions_school_question"`
	LearningObjectiveID *string   `json:"learning_objective_id,omitempty" gorm:"type:uuid"`
	SortOrder           int       `json:"sort_order" gorm:"not null;default:0;index:idx_cbt_exam_questions_school_exam"`
	Points              float64   `json:"points" gorm:"type:numeric(6,2);not null;default:1"`
	CreatedAt           time.Time `json:"created_at" gorm:"autoCreateTime"`
}

func (eq *CBTExamQuestion) TableName() string { return "cbt_exam_questions" }

func (eq *CBTExamQuestion) BeforeCreate(_ *gorm.DB) error {
	eq.ID = ensureUUID(eq.ID)
	return nil
}

type CBTAttempt struct {
	UUIDPrimaryKey
	SchoolID          string     `json:"school_id" gorm:"type:uuid;not null;index:idx_cbt_attempts_school_exam_status;index:idx_cbt_attempts_school_student"`
	ExamID            string     `json:"exam_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_attempts_exam_student_no;index:idx_cbt_attempts_school_exam_status"`
	StudentID         string     `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_attempts_exam_student_no;index:idx_cbt_attempts_school_student"`
	SessionID         *string    `json:"session_id,omitempty" gorm:"type:uuid"`
	AttemptNo         int        `json:"attempt_no" gorm:"not null;default:1;uniqueIndex:uq_cbt_attempts_exam_student_no"`
	Seed              int64      `json:"seed" gorm:"not null"`
	QuestionOrderJSON *string    `json:"question_order_json" gorm:"type:jsonb;not null"`
	Status            string     `json:"status" gorm:"type:varchar(24);not null;default:'in_progress';index:idx_cbt_attempts_school_exam_status"`
	StartedAt         time.Time  `json:"started_at" gorm:"not null"`
	ExpiresAt         time.Time  `json:"expires_at" gorm:"not null"`
	SubmittedAt       *time.Time `json:"submitted_at,omitempty"`
	AutoScore         float64    `json:"auto_score" gorm:"type:numeric(8,2);not null;default:0"`
	ManualScore       float64    `json:"manual_score" gorm:"type:numeric(8,2);not null;default:0"`
	MaxScore          float64    `json:"max_score" gorm:"type:numeric(8,2);not null;default:0"`
	FinalScore        *float64   `json:"final_score,omitempty" gorm:"type:numeric(6,2)"`
	NeedsEssayGrading bool       `json:"needs_essay_grading" gorm:"not null;default:false"`
	CreatedAt         time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (a *CBTAttempt) TableName() string { return "cbt_attempts" }

func (a *CBTAttempt) BeforeCreate(_ *gorm.DB) error {
	a.ID = ensureUUID(a.ID)
	return nil
}

type CBTAttemptAnswer struct {
	UUIDPrimaryKey
	SchoolID       string     `json:"school_id" gorm:"type:uuid;not null;index:idx_cbt_attempt_answers_school_attempt"`
	AttemptID      string     `json:"attempt_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_attempt_answers_item;index:idx_cbt_attempt_answers_school_attempt"`
	ExamQuestionID string     `json:"exam_question_id" gorm:"type:uuid;not null;uniqueIndex:uq_cbt_attempt_answers_item"`
	QuestionID     string     `json:"question_id" gorm:"type:uuid;not null"`
	AnswerJSON     *string    `json:"answer_json,omitempty" gorm:"type:jsonb"`
	ClientSeq      int64      `json:"client_seq" gorm:"not null;default:0"`
	IsFlagged      bool       `json:"is_flagged" gorm:"not null;default:false"`
	IsCorrect      *bool      `json:"is_correct,omitempty"`
	PointsAwarded  *float64   `json:"points_awarded,omitempty" gorm:"type:numeric(6,2)"`
	GraderFeedback string     `json:"grader_feedback,omitempty" gorm:"type:text"`
	GradedBy       *string    `json:"graded_by,omitempty" gorm:"type:uuid"`
	GradedAt       *time.Time `json:"graded_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt      time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (aa *CBTAttemptAnswer) TableName() string { return "cbt_attempt_answers" }

func (aa *CBTAttemptAnswer) BeforeCreate(_ *gorm.DB) error {
	aa.ID = ensureUUID(aa.ID)
	return nil
}
