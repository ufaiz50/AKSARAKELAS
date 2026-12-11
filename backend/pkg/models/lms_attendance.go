package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	LMSAttendanceScopeHomeroomDaily  = "homeroom_daily"
	LMSAttendanceScopeSubjectSession = "subject_session"

	LMSAttendanceStatusHadir = "hadir"
	LMSAttendanceStatusSakit = "sakit"
	LMSAttendanceStatusIzin  = "izin"
	LMSAttendanceStatusAlfa  = "alfa"
)

type LMSAttendanceSession struct {
	UUIDPrimaryKey
	SchoolID             string         `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_att_sessions_school_class_date;index:idx_lms_att_sessions_school_ta_date"`
	AcademicYearID       string         `json:"academic_year_id" gorm:"type:uuid;not null"`
	SemesterID           string         `json:"semester_id" gorm:"type:uuid;not null"`
	ClassID              string         `json:"class_id" gorm:"type:uuid;not null;index:idx_lms_att_sessions_school_class_date"`
	TeachingAssignmentID *string        `json:"teaching_assignment_id,omitempty" gorm:"type:uuid;index:idx_lms_att_sessions_school_ta_date"`
	Scope                string         `json:"scope" gorm:"type:varchar(24);not null;index:idx_lms_att_sessions_school_class_date"`
	SessionDate          string         `json:"session_date" gorm:"type:date;not null;index:idx_lms_att_sessions_school_class_date;index:idx_lms_att_sessions_school_ta_date"`
	MeetingNo            int            `json:"meeting_no" gorm:"not null;default:1"`
	Topic                string         `json:"topic,omitempty" gorm:"type:varchar(255)"`
	RecordedBy           *string        `json:"recorded_by,omitempty" gorm:"type:uuid"`
	CreatedAt            time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt            time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt            gorm.DeletedAt `json:"-" gorm:"index"`
}

func (s *LMSAttendanceSession) TableName() string { return "lms_attendance_sessions" }

func (s *LMSAttendanceSession) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	if s.MeetingNo <= 0 {
		s.MeetingNo = 1
	}
	return nil
}

func (s *LMSAttendanceSession) AfterFind(_ *gorm.DB) error {
	if len(s.SessionDate) > 10 && s.SessionDate[10] == 'T' {
		s.SessionDate = s.SessionDate[:10]
	}
	return nil
}

type LMSAttendanceRecord struct {
	UUIDPrimaryKey
	SchoolID            string    `json:"school_id" gorm:"type:uuid;not null;index:idx_lms_att_records_school_student"`
	AttendanceSessionID string    `json:"attendance_session_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_att_record_session_student"`
	StudentID           string    `json:"student_id" gorm:"type:uuid;not null;uniqueIndex:uq_lms_att_record_session_student;index:idx_lms_att_records_school_student"`
	Status              string    `json:"status" gorm:"type:varchar(16);not null"`
	Notes               string    `json:"notes,omitempty" gorm:"type:text"`
	RecordedBy          *string   `json:"recorded_by,omitempty" gorm:"type:uuid"`
	CreatedAt           time.Time `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt           time.Time `json:"updated_at" gorm:"autoUpdateTime"`
}

func (r *LMSAttendanceRecord) TableName() string { return "lms_attendance_records" }

func (r *LMSAttendanceRecord) BeforeCreate(_ *gorm.DB) error {
	r.ID = ensureUUID(r.ID)
	return nil
}
