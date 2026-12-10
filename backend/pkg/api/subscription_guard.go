package api

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

const (
	DefaultSubscriptionGraceDays = models.DefaultSubscriptionGraceDays
	subscriptionExpiredMessage   = "Masa aktif langganan sekolah telah berakhir. Aplikasi dalam mode baca-saja (Read-Only). Hubungi Admin untuk perpanjangan."
)

var subscriptionNow = time.Now

// updateModelWhere executes a map-based UPDATE with an explicit GORM Model so GORM
// always knows the target table ("schools", "subscription_plans", "subscription_invoices")
// while remaining compatible with mock/fake Database implementations in unit tests.
func updateModelWhere(db database.Database, model interface{}, query string, args []interface{}, updates map[string]interface{}) *gorm.DB {
	if gdb, ok := db.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		return gdb.DB.Model(model).Where(query, args...).Updates(updates)
	}
	return db.Where(query, args...).Updates(updates)
}

func extractSchoolIDFromContext(c *gin.Context) string {
	val, exists := c.Get("school_id")
	if !exists || val == nil {
		return ""
	}
	switch v := val.(type) {
	case *string:
		if v == nil {
			return ""
		}
		return strings.TrimSpace(*v)
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

// EffectiveSubscriptionGraceUntil returns the school's grace deadline.
// When subscription_grace_until is NULL (legacy rows before backfill), it falls back
// to subscription_expires_at + 30 days.
func EffectiveSubscriptionGraceUntil(school models.School) time.Time {
	if school.SubscriptionGraceUntil != nil && !school.SubscriptionGraceUntil.IsZero() {
		return *school.SubscriptionGraceUntil
	}
	if !school.SubscriptionExpiresAt.IsZero() {
		return models.ComputeSubscriptionGraceUntil(school.SubscriptionExpiresAt)
	}
	return time.Time{}
}

// ComputeEffectiveSubscriptionStatus evaluates a school's effective subscription status at now:
//   - Explicit "expired" status is always respected (manual lock by Super Admin -> read-only 402).
//   - now <= subscription_expires_at: keeps current status (trial/active/grace), writes allowed.
//   - subscription_expires_at < now <= graceUntil: effective status is "grace", writes still allowed.
//   - now > graceUntil: effective status is "expired", writes blocked with HTTP 402.
func ComputeEffectiveSubscriptionStatus(school models.School, now time.Time) string {
	cur := strings.ToLower(strings.TrimSpace(school.SubscriptionStatus))
	if cur == models.SubscriptionStatusExpired {
		return models.SubscriptionStatusExpired
	}
	if school.SubscriptionExpiresAt.IsZero() {
		if cur == "" {
			return models.SubscriptionStatusActive
		}
		return cur
	}
	if !now.After(school.SubscriptionExpiresAt) {
		if cur == "" {
			return models.SubscriptionStatusActive
		}
		return cur
	}
	graceUntil := EffectiveSubscriptionGraceUntil(school)
	if !graceUntil.IsZero() && !now.After(graceUntil) {
		return models.SubscriptionStatusGrace
	}
	return models.SubscriptionStatusExpired
}

func isSubscriptionExpired(school models.School, now time.Time) bool {
	return ComputeEffectiveSubscriptionStatus(school, now) == models.SubscriptionStatusExpired
}

// syncSchoolSubscriptionStatus computes the effective status for school at now and
// persists an optimistic conditional UPDATE when the status transitions to "grace" or "expired".
// The WHERE clause pins both previous status, non-expired status, and subscription_expires_at
// so a concurrent renewal or manual Super Admin lock is never overwritten.
func syncSchoolSubscriptionStatus(db database.Database, school *models.School, now time.Time) string {
	if school == nil {
		return ""
	}
	if (school.SubscriptionGraceUntil == nil || school.SubscriptionGraceUntil.IsZero()) && !school.SubscriptionExpiresAt.IsZero() {
		g := models.ComputeSubscriptionGraceUntil(school.SubscriptionExpiresAt)
		school.SubscriptionGraceUntil = &g
	}
	cur := strings.ToLower(strings.TrimSpace(school.SubscriptionStatus))
	eff := ComputeEffectiveSubscriptionStatus(*school, now)
	if eff != cur && (eff == models.SubscriptionStatusGrace || eff == models.SubscriptionStatusExpired) {
		if db != nil && strings.TrimSpace(school.ID) != "" {
			res := updateModelWhere(
				db,
				&models.School{},
				"id = ? AND subscription_status = ? AND subscription_status <> ? AND subscription_expires_at = ?",
				[]interface{}{school.ID, cur, models.SubscriptionStatusExpired, school.SubscriptionExpiresAt},
				map[string]interface{}{"subscription_status": eff},
			)
			if res != nil && res.Error != nil {
				log.Printf("syncSchoolSubscriptionStatus: failed to sync school=%s from=%s to=%s: %v", school.ID, cur, eff, res.Error)
				school.SubscriptionStatus = eff
				return eff
			}
			if res != nil && res.RowsAffected == 0 {
				// Another transaction concurrently modified this school (e.g., renewed or manually locked).
				// Reload fresh state instead of overwriting or returning stale status.
				var fresh models.School
				if err := db.Where("id = ?", school.ID).First(&fresh).Error(); err == nil {
					*school = fresh
					if (school.SubscriptionGraceUntil == nil || school.SubscriptionGraceUntil.IsZero()) && !school.SubscriptionExpiresAt.IsZero() {
						g := models.ComputeSubscriptionGraceUntil(school.SubscriptionExpiresAt)
						school.SubscriptionGraceUntil = &g
					}
					return ComputeEffectiveSubscriptionStatus(*school, now)
				}
			}
		}
		school.SubscriptionStatus = eff
	}
	return eff
}

// RequireActiveSubscription blocks write requests with HTTP 402 Payment Required
// when a school's annual subscription has expired (past the 30-day grace period or manually locked),
// enforcing Read-Only Mode. Automatically synchronizes status transitions to "grace" or "expired" in DB.
// Unimpersonated super_admin requests always bypass this guard; non-super_admin without school_id fails closed (401).
func RequireActiveSubscription(db database.Database) gin.HandlerFunc {
	return func(c *gin.Context) {
		roleVal, _ := c.Get("role")
		roleStr, _ := roleVal.(string)
		impVal, _ := c.Get("impersonated_by")
		impStr, _ := impVal.(string)

		if roleStr == "super_admin" && strings.TrimSpace(impStr) == "" {
			c.Next()
			return
		}

		schoolID := extractSchoolIDFromContext(c)
		if schoolID == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing school context"})
			return
		}
		if db == nil {
			c.Next()
			return
		}

		var school models.School
		if err := db.Where("id = ?", schoolID).First(&school).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				c.AbortWithStatusJSON(http.StatusNotFound, gin.H{"error": "school not found"})
				return
			}
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to verify school subscription"})
			return
		}

		now := subscriptionNow()
		effStatus := syncSchoolSubscriptionStatus(db, &school, now)
		if effStatus == models.SubscriptionStatusExpired {
			payload := gin.H{
				"error":                   "subscription_expired",
				"message":                 subscriptionExpiredMessage,
				"subscription_status":     models.SubscriptionStatusExpired,
				"subscription_expires_at": school.SubscriptionExpiresAt,
			}
			if school.SubscriptionGraceUntil != nil {
				payload["subscription_grace_until"] = school.SubscriptionGraceUntil
			}
			c.AbortWithStatusJSON(http.StatusPaymentRequired, payload)
			return
		}

		c.Next()
	}
}
