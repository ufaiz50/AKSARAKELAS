package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	SubscriptionStatusTrial   = "trial"
	SubscriptionStatusActive  = "active"
	SubscriptionStatusGrace   = "grace"
	SubscriptionStatusExpired = "expired"

	DefaultSubscriptionPlan              = "Paket Tahunan"
	DefaultSubscriptionPlanCode          = "tahunan_standar"
	DefaultSubscriptionPlanPriceIDR      = int64(400000)
	DefaultSubscriptionPlanDurationYears = 1
	MaxSubscriptionYears                 = 10
	DefaultSubscriptionGraceDays         = 30
)

func DefaultSubscriptionExpiresAt() time.Time {
	wib := time.FixedZone("WIB", 7*3600)
	return time.Date(2027, 6, 30, 23, 59, 59, 0, wib)
}

func ComputeSubscriptionGraceUntil(expiresAt time.Time) time.Time {
	return expiresAt.AddDate(0, 0, DefaultSubscriptionGraceDays)
}

func IsValidSubscriptionStatus(status string) bool {
	switch status {
	case SubscriptionStatusTrial, SubscriptionStatusActive, SubscriptionStatusGrace, SubscriptionStatusExpired:
		return true
	default:
		return false
	}
}

type School struct {
	UUIDPrimaryKey
	Name                  string    `json:"name" gorm:"uniqueIndex:idx_schools_name,where:deleted_at IS NULL;not null"`
	Code                  string    `json:"code" gorm:"uniqueIndex:idx_schools_code,where:deleted_at IS NULL;not null"`
	Address               string    `json:"address"`
	NPSN                  string    `json:"npsn" gorm:"column:npsn"`
	NSM                   string    `json:"nsm" gorm:"column:nsm"`
	UnitType              string    `json:"unit_type"`
	Jenjang               *string   `json:"jenjang,omitempty" gorm:"type:varchar(10);index:idx_schools_jenjang"`
	Phone                 string    `json:"phone"`
	Province              string    `json:"province"`
	PostalCode            string    `json:"postal_code"`
	Foundation            string    `json:"foundation"`
	ReportPlace           string    `json:"report_place"`
	ReportDate            string    `json:"report_date"`
	PrincipalName         string    `json:"principal_name"`
	PrincipalNIP          string    `json:"principal_nip" gorm:"column:principal_nip"`
	PrincipalUserID       *string   `json:"principal_user_id" gorm:"type:uuid;index:idx_schools_principal_user_id"`
	HeadmasterSign        string    `json:"headmaster_sign"`
	SchoolStamp           string    `json:"school_stamp"`
	Desa                  string    `json:"desa"`
	Kecamatan             string    `json:"kecamatan"`
	Kabupaten             string    `json:"kabupaten"`
	Logo                   string     `json:"logo" gorm:"type:text"`
	ReportWatermarkEnabled bool       `json:"report_watermark_enabled" gorm:"not null;default:false"`
	CoverHTML              string     `json:"cover_html" gorm:"type:text"`
	CoverDocx             string    `json:"-" gorm:"type:text"`
	CoverDocxName         string    `json:"cover_docx_name"`
	SubscriptionStatus     string     `json:"subscription_status" gorm:"type:varchar(20);not null;default:'active';index:idx_schools_subscription_status_expires_at"`
	SubscriptionExpiresAt  time.Time  `json:"subscription_expires_at" gorm:"type:timestamptz;not null;default:'2027-06-30 23:59:59+07';index:idx_schools_subscription_status_expires_at"`
	SubscriptionGraceUntil *time.Time `json:"subscription_grace_until,omitempty" gorm:"type:timestamptz;index:idx_schools_subscription_grace_until"`
	SubscriptionPlan       string     `json:"subscription_plan" gorm:"type:varchar(100);not null;default:'Paket Tahunan'"`
	SubscriptionPlanID     *string    `json:"subscription_plan_id,omitempty" gorm:"type:uuid;index:idx_schools_subscription_plan_id"`
	CreatedAt              time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt              time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt              gorm.DeletedAt `json:"-" gorm:"index"`
}

func (s *School) BeforeCreate(_ *gorm.DB) error {
	s.ID = ensureUUID(s.ID)
	if s.SubscriptionStatus == "" {
		s.SubscriptionStatus = SubscriptionStatusActive
	}
	if s.SubscriptionExpiresAt.IsZero() {
		s.SubscriptionExpiresAt = DefaultSubscriptionExpiresAt()
	}
	if s.SubscriptionGraceUntil == nil || s.SubscriptionGraceUntil.IsZero() {
		grace := ComputeSubscriptionGraceUntil(s.SubscriptionExpiresAt)
		s.SubscriptionGraceUntil = &grace
	}
	if s.SubscriptionPlan == "" {
		s.SubscriptionPlan = DefaultSubscriptionPlan
	}
	return nil
}
