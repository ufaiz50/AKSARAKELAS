package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	NotificationCategoryMaterialPublished   = "material_published"
	NotificationCategoryAnnouncementPosted  = "announcement_posted"
	NotificationCategoryAssignmentPublished = "assignment_published"
	NotificationCategoryAssignmentGraded    = "assignment_graded"
	NotificationCategoryCBTPublished        = "cbt_published"
	NotificationCategoryReportFinalized     = "report_finalized"
	NotificationCategorySubscriptionBilling = "subscription_billing"
	NotificationCategorySystem              = "system"

	DevicePlatformAndroid = "android"
	DevicePlatformIOS     = "ios"
	DevicePlatformWeb     = "web"
)

// Notification stores tenant-scoped in-app notifications for Aksara Kelas users.
// MetadataJSON MUST remain *string so omitted metadata persists as SQL NULL (never ''::jsonb).
type Notification struct {
	UUIDPrimaryKey
	SchoolID        string     `json:"school_id" gorm:"type:uuid;not null;index:idx_notifications_recipient_feed"`
	RecipientUserID string     `json:"recipient_user_id" gorm:"type:uuid;not null;index:idx_notifications_recipient_feed"`
	RecipientRole   string     `json:"recipient_role" gorm:"type:varchar(30);not null"`
	Category        string     `json:"category" gorm:"type:varchar(40);not null"`
	Title           string     `json:"title" gorm:"type:varchar(180);not null"`
	Body            string     `json:"body" gorm:"type:text;not null;default:''"`
	EntityType      *string    `json:"entity_type,omitempty" gorm:"type:varchar(50)"`
	EntityID        *string    `json:"entity_id,omitempty" gorm:"type:uuid"`
	ActionURL       string     `json:"action_url" gorm:"type:varchar(255);not null;default:''"`
	MetadataJSON    *string    `json:"metadata_json,omitempty" gorm:"type:jsonb"`
	IsRead          bool       `json:"is_read" gorm:"not null;default:false;index:idx_notifications_recipient_feed"`
	ReadAt          *time.Time `json:"read_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at" gorm:"autoCreateTime;index:idx_notifications_created_at;index:idx_notifications_recipient_feed"`
}

func (n *Notification) TableName() string { return "notifications" }

func (n *Notification) BeforeCreate(_ *gorm.DB) error {
	n.ID = ensureUUID(n.ID)
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now().UTC()
	}
	return nil
}

// UserDeviceToken stores optional FCM push device tokens per user (soft-revoked via revoked_at).
type UserDeviceToken struct {
	UUIDPrimaryKey
	SchoolID    string     `json:"school_id" gorm:"type:uuid;not null"`
	UserID      string     `json:"user_id" gorm:"type:uuid;not null"`
	Platform    string     `json:"platform" gorm:"type:varchar(16);not null"`
	FCMToken    string     `json:"fcm_token" gorm:"column:fcm_token;type:varchar(512);not null"`
	DeviceLabel string     `json:"device_label" gorm:"type:varchar(120);not null;default:''"`
	LastSeenAt  time.Time  `json:"last_seen_at" gorm:"not null"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (d *UserDeviceToken) TableName() string { return "user_device_tokens" }

func (d *UserDeviceToken) BeforeCreate(_ *gorm.DB) error {
	d.ID = ensureUUID(d.ID)
	now := time.Now().UTC()
	if d.LastSeenAt.IsZero() {
		d.LastSeenAt = now
	}
	return nil
}

func IsValidNotificationCategory(cat string) bool {
	switch cat {
	case NotificationCategoryMaterialPublished,
		NotificationCategoryAnnouncementPosted,
		NotificationCategoryAssignmentPublished,
		NotificationCategoryAssignmentGraded,
		NotificationCategoryCBTPublished,
		NotificationCategoryReportFinalized,
		NotificationCategorySubscriptionBilling,
		NotificationCategorySystem:
		return true
	default:
		return false
	}
}

func IsValidDevicePlatform(p string) bool {
	switch p {
	case DevicePlatformAndroid, DevicePlatformIOS, DevicePlatformWeb:
		return true
	default:
		return false
	}
}
