package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	JobTypeReportZipExport  = "report_zip_export"
	JobTypeLegerExcelExport = "leger_excel_export"

	JobStatusQueued    = "queued"
	JobStatusRunning   = "running"
	JobStatusCompleted = "completed"
	JobStatusFailed    = "failed"
	JobStatusCanceled  = "canceled"
)

type BackgroundJob struct {
	UUIDPrimaryKey
	SchoolID        string     `json:"school_id" gorm:"type:uuid;not null;index:idx_bg_jobs_school_creator;index:idx_bg_jobs_school_type"`
	CreatedByUserID string     `json:"created_by_user_id" gorm:"type:uuid;not null;index:idx_bg_jobs_school_creator"`
	JobType         string     `json:"job_type" gorm:"type:varchar(40);not null;index:idx_bg_jobs_school_type"`
	Status          string     `json:"status" gorm:"type:varchar(20);not null;default:'queued'"`
	Progress        int16      `json:"progress" gorm:"type:smallint;not null;default:0"`
	PayloadJSON     string     `json:"payload_json" gorm:"type:jsonb;not null"`
	ResultMediaID   *string    `json:"result_media_id,omitempty" gorm:"type:uuid"`
	ResultMetaJSON  *string    `json:"result_meta_json,omitempty" gorm:"type:jsonb"`
	ErrorMessage    string     `json:"error_message,omitempty" gorm:"type:text;not null;default:''"`
	Attempts        int16      `json:"attempts" gorm:"type:smallint;not null;default:0"`
	MaxAttempts     int16      `json:"max_attempts" gorm:"type:smallint;not null;default:2"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	FinishedAt      *time.Time `json:"finished_at,omitempty"`
	ExpiresAt       *time.Time `json:"expires_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt       time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (j *BackgroundJob) TableName() string { return "background_jobs" }

func (j *BackgroundJob) BeforeCreate(_ *gorm.DB) error {
	j.ID = ensureUUID(j.ID)
	if j.Status == "" {
		j.Status = JobStatusQueued
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = 2
	}
	return nil
}
