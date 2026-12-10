package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	RefreshClientWeb    = "web"
	RefreshClientMobile = "mobile"

	RefreshRevokeLogout          = "logout"
	RefreshRevokeLogoutAll       = "logout_all"
	RefreshRevokeReuseDetected   = "reuse_detected"
	RefreshRevokePasswordChanged = "password_changed"
	RefreshRevokeAdminReset      = "admin_password_reset"
	RefreshRevokeRoleChanged     = "role_changed"
	RefreshRevokeUserDeleted     = "user_deleted"
	RefreshRevokeUserNotFound    = "user_not_found"
)

type RefreshToken struct {
	UUIDPrimaryKey
	UserID            string     `json:"user_id" gorm:"type:uuid;not null;index:idx_refresh_tokens_user_active,priority:1"`
	SchoolID          *string    `json:"school_id,omitempty" gorm:"type:uuid"`
	FamilyID          string     `json:"family_id" gorm:"type:uuid;not null;index:idx_refresh_tokens_family_id"`
	ParentID          *string    `json:"parent_id,omitempty" gorm:"type:uuid"`
	TokenHash         string     `json:"-" gorm:"type:varchar(64);not null;uniqueIndex:uq_refresh_tokens_token_hash"`
	ClientType        string     `json:"client_type" gorm:"type:varchar(16);not null;default:'web'"`
	RememberMe        bool       `json:"remember_me" gorm:"not null;default:true"`
	ExpiresAt         time.Time  `json:"expires_at" gorm:"not null;index:idx_refresh_tokens_user_active,priority:3;index:idx_refresh_tokens_prune,priority:2"`
	AbsoluteExpiresAt time.Time  `json:"absolute_expires_at" gorm:"not null"`
	UsedAt            *time.Time `json:"used_at,omitempty"`
	ReplacedByID      *string    `json:"replaced_by_id,omitempty" gorm:"type:uuid"`
	RevokedAt         *time.Time `json:"revoked_at,omitempty" gorm:"index:idx_refresh_tokens_user_active,priority:2;index:idx_refresh_tokens_prune,priority:1"`
	RevokeReason      *string    `json:"revoke_reason,omitempty" gorm:"type:varchar(64)"`
	CreatedIP         *string    `json:"created_ip,omitempty" gorm:"type:varchar(64)"`
	UserAgent         *string    `json:"user_agent,omitempty" gorm:"type:varchar(255)"`
	CreatedAt         time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt         time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (r *RefreshToken) BeforeCreate(_ *gorm.DB) error {
	r.ID = ensureUUID(r.ID)
	return nil
}
