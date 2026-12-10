package models

import "time"

type UpsertSchoolProfile struct {
	SchoolID              *string    `json:"school_id"`
	SchoolName            string     `json:"school_name" binding:"required"`
	NPSN                  string     `json:"npsn"`
	NSM                   string     `json:"nsm"`
	UnitType              string     `json:"unit_type"`
	Jenjang               *string    `json:"jenjang,omitempty"`
	SupportedGradeLevels  []int      `json:"supported_grade_levels,omitempty"`
	SupportedFases        []string   `json:"supported_fases,omitempty"`
	Phone                 string     `json:"phone"`
	Address               string     `json:"address"`
	Province              string     `json:"province"`
	PostalCode            string     `json:"postal_code"`
	Foundation            string     `json:"foundation"`
	ReportPlace           string     `json:"report_place"`
	ReportDate            string     `json:"report_date"`
	PrincipalName         string     `json:"principal_name"`
	PrincipalNIP          string     `json:"principal_nip"`
	PrincipalUserID       *string    `json:"principal_user_id"`
	HeadmasterSign        string     `json:"headmaster_sign"`
	SchoolStamp           string     `json:"school_stamp"`
	Desa                  string     `json:"desa"`
	Kecamatan             string     `json:"kecamatan"`
	Kabupaten             string     `json:"kabupaten"`
	Logo                   string     `json:"logo"`
	ReportWatermarkEnabled *bool      `json:"report_watermark_enabled"`
	CoverHTML              string     `json:"cover_html"`
	CoverDocx             string     `json:"cover_docx"`
	CoverDocxName         string     `json:"cover_docx_name"`
	CoverDocxPlaceholders []string   `json:"cover_docx_placeholders,omitempty"`
	SubscriptionStatus     string     `json:"subscription_status,omitempty"`
	SubscriptionExpiresAt  *time.Time `json:"subscription_expires_at,omitempty"`
	SubscriptionGraceUntil *time.Time `json:"subscription_grace_until,omitempty"`
	SubscriptionPlan       string     `json:"subscription_plan,omitempty"`
	SubscriptionPlanID     *string    `json:"subscription_plan_id,omitempty"`
}
