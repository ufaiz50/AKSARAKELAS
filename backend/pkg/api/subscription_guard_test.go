package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

func mockSchoolLookup(ctrl *gomock.Controller, mockDB *database.MockDatabase, schoolID string, school models.School) {
	mockWhere := database.NewMockDatabase(ctrl)
	mockFirst := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().Where("id = ?", schoolID).Return(mockWhere)
	mockWhere.EXPECT().First(gomock.Any()).DoAndReturn(func(dest interface{}, _ ...interface{}) database.Database {
		if target, ok := dest.(*models.School); ok {
			*target = school
		}
		return mockFirst
	})
	mockFirst.EXPECT().Error().Return(nil)
}

func mockSchoolStatusSyncUpdate(ctrl *gomock.Controller, mockDB *database.MockDatabase, schoolID, prevStatus string, expiresAt time.Time, targetStatus string) {
	mockSyncWhere := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().Where(
		"id = ? AND subscription_status = ? AND subscription_status <> ? AND subscription_expires_at = ?",
		schoolID,
		prevStatus,
		models.SubscriptionStatusExpired,
		expiresAt,
	).Return(mockSyncWhere)
	mockSyncWhere.EXPECT().Updates(map[string]interface{}{"subscription_status": targetStatus}).Return(&gorm.DB{RowsAffected: 1})
}

func TestRequireActiveSubscription_ActiveAllowsWrite(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	fixedNow := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "11111111-1111-1111-1111-111111111111"
	for _, status := range []string{models.SubscriptionStatusActive, models.SubscriptionStatusTrial, models.SubscriptionStatusGrace} {
		t.Run("status_"+status, func(t *testing.T) {
			mockDB := database.NewMockDatabase(ctrl)
			mockSchoolLookup(ctrl, mockDB, schoolID, models.School{
				UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
				Name:                  "TK Muslimat NU 02",
				SubscriptionStatus:    status,
				SubscriptionExpiresAt: fixedNow.AddDate(0, 6, 0),
				SubscriptionPlan:      models.DefaultSubscriptionPlan,
			})

			r := gin.New()
			r.POST("/write", func(c *gin.Context) {
				c.Set("role", "guru")
				c.Set("school_id", &schoolID)
				c.Next()
			}, RequireActiveSubscription(mockDB), func(c *gin.Context) {
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})

			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/write", nil)
			r.ServeHTTP(w, req)

			assert.Equal(t, http.StatusOK, w.Code)
		})
	}
}

func TestRequireActiveSubscription_GracePeriod30DaysAllowsWriteAndSyncsDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	pastExpiry := time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC)
	// Day 15 after expiry (within 30-day grace window)
	fixedNow := pastExpiry.AddDate(0, 0, 15)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "11111111-1111-1111-1111-111111111111"

	t.Run("active_past_expiry_within_30d_allows_write_and_syncs_to_grace", func(t *testing.T) {
		mockDB := database.NewMockDatabase(ctrl)
		mockSchoolLookup(ctrl, mockDB, schoolID, models.School{
			UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
			Name:                  "TK Masa Tenggang",
			SubscriptionStatus:    models.SubscriptionStatusActive,
			SubscriptionExpiresAt: pastExpiry,
			// Nil SubscriptionGraceUntil verifies legacy fallback (expires_at + 30d)
			SubscriptionGraceUntil: nil,
			SubscriptionPlan:       models.DefaultSubscriptionPlan,
		})
		mockSchoolStatusSyncUpdate(ctrl, mockDB, schoolID, models.SubscriptionStatusActive, pastExpiry, models.SubscriptionStatusGrace)

		handlerCalled := false
		r := gin.New()
		r.PUT("/write", func(c *gin.Context) {
			c.Set("role", "guru")
			c.Set("school_id", &schoolID)
			c.Next()
		}, RequireActiveSubscription(mockDB), func(c *gin.Context) {
			handlerCalled = true
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/write", nil))

		assert.True(t, handlerCalled)
		assert.Equal(t, http.StatusOK, w.Code)
	})

	t.Run("exact_day_30_boundary_still_grace_and_allows_write", func(t *testing.T) {
		graceEnd := pastExpiry.AddDate(0, 0, 30)
		subscriptionNow = func() time.Time { return graceEnd }
		defer func() { subscriptionNow = func() time.Time { return fixedNow } }()

		mockDB := database.NewMockDatabase(ctrl)
		mockSchoolLookup(ctrl, mockDB, schoolID, models.School{
			UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: schoolID},
			Name:                   "TK Batas Hari 30",
			SubscriptionStatus:     models.SubscriptionStatusGrace,
			SubscriptionExpiresAt:  pastExpiry,
			SubscriptionGraceUntil: &graceEnd,
			SubscriptionPlan:       models.DefaultSubscriptionPlan,
		})
		// Already grace -> no redundant DB update

		r := gin.New()
		r.POST("/write", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			c.Next()
		}, RequireActiveSubscription(mockDB), func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{"ok": true})
		})

		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/write", nil))
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestRequireActiveSubscription_ExpiredByStatusBlocksWith402(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	fixedNow := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "11111111-1111-1111-1111-111111111111"
	expiresAt := fixedNow.AddDate(0, 3, 0)

	mockDB := database.NewMockDatabase(ctrl)
	mockSchoolLookup(ctrl, mockDB, schoolID, models.School{
		UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
		Name:                  "TK Expired Status",
		SubscriptionStatus:    models.SubscriptionStatusExpired,
		SubscriptionExpiresAt: expiresAt,
		SubscriptionPlan:      models.DefaultSubscriptionPlan,
	})

	handlerCalled := false
	r := gin.New()
	r.POST("/write", func(c *gin.Context) {
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)
		c.Next()
	}, RequireActiveSubscription(mockDB), func(c *gin.Context) {
		handlerCalled = true
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/write", nil))

	assert.False(t, handlerCalled)
	assert.Equal(t, http.StatusPaymentRequired, w.Code)

	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}
	assert.Equal(t, "subscription_expired", body["error"])
	assert.Equal(t, subscriptionExpiredMessage, body["message"])
	assert.Equal(t, "expired", body["subscription_status"])
	assert.NotEmpty(t, body["subscription_expires_at"])
}

func TestRequireActiveSubscription_ExpiredPastGraceBlocksWith402AndSyncsDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	pastExpiry := time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC)
	// Day 31 after expiry -> past 30-day grace window
	fixedNow := pastExpiry.AddDate(0, 0, 31)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "11111111-1111-1111-1111-111111111111"

	mockDB := database.NewMockDatabase(ctrl)
	mockSchoolLookup(ctrl, mockDB, schoolID, models.School{
		UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
		Name:                  "TK Past Grace",
		SubscriptionStatus:    models.SubscriptionStatusActive,
		SubscriptionExpiresAt: pastExpiry,
		SubscriptionPlan:      models.DefaultSubscriptionPlan,
	})
	mockSchoolStatusSyncUpdate(ctrl, mockDB, schoolID, models.SubscriptionStatusActive, pastExpiry, models.SubscriptionStatusExpired)

	r := gin.New()
	r.PUT("/write", func(c *gin.Context) {
		c.Set("role", "guru")
		c.Set("school_id", &schoolID)
		c.Next()
	}, RequireActiveSubscription(mockDB), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodPut, "/write", nil))

	assert.Equal(t, http.StatusPaymentRequired, w.Code)
	assert.Contains(t, w.Body.String(), `"error":"subscription_expired"`)
	assert.Contains(t, w.Body.String(), `"subscription_grace_until"`)
}

func TestRequireActiveSubscription_SuperAdminBypassesUnlessImpersonating(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	fixedNow := time.Date(2027, 8, 1, 0, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "11111111-1111-1111-1111-111111111111"

	// 1. Direct super_admin bypasses without touching DB.
	mockDB1 := database.NewMockDatabase(ctrl)
	r1 := gin.New()
	r1.POST("/write", func(c *gin.Context) {
		c.Set("role", "super_admin")
		c.Set("school_id", (*string)(nil))
		c.Set("impersonated_by", "")
		c.Next()
	}, RequireActiveSubscription(mockDB1), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	w1 := httptest.NewRecorder()
	r1.ServeHTTP(w1, httptest.NewRequest(http.MethodPost, "/write", nil))
	assert.Equal(t, http.StatusOK, w1.Code)

	// 2. Super admin impersonating a school guru is blocked if school is expired.
	mockDB2 := database.NewMockDatabase(ctrl)
	mockSchoolLookup(ctrl, mockDB2, schoolID, models.School{
		UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
		SubscriptionStatus:    models.SubscriptionStatusExpired,
		SubscriptionExpiresAt: fixedNow.AddDate(0, -2, 0),
	})
	r2 := gin.New()
	r2.POST("/write", func(c *gin.Context) {
		c.Set("role", "guru")
		c.Set("school_id", &schoolID)
		c.Set("impersonated_by", "superadmin")
		c.Next()
	}, RequireActiveSubscription(mockDB2), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})
	w2 := httptest.NewRecorder()
	r2.ServeHTTP(w2, httptest.NewRequest(http.MethodPost, "/write", nil))
	assert.Equal(t, http.StatusPaymentRequired, w2.Code)
}

func TestRouter_ExpiredSchool_GetAccessibleAndWritesReturn402(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	const apiKey = "test-subscription-api-key"
	os.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-subscription-jwt-secret-32-chars")

	fixedNow := time.Date(2027, 8, 15, 10, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "4a4c17b8-e85e-5b83-a390-664ae0509d1f"
	expiredSchool := models.School{
		UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
		Name:                  "TK MUSLIMAT NU 02",
		Code:                  "TKMNU02",
		NPSN:                  "20358521",
		SubscriptionStatus:    models.SubscriptionStatusExpired,
		SubscriptionExpiresAt: time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC),
		SubscriptionPlan:      models.DefaultSubscriptionPlan,
	}

	adminToken, err := auth.GenerateAccessToken("admin_tk", "admin", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	mockDB := database.NewMockDatabase(ctrl)
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), mockDB, &ctx)

	// 1. GET /api/v1/schools/profile remains 200 OK even when expired (Read-Only Mode).
	mockSchoolLookup(ctrl, mockDB, schoolID, expiredSchool)
	reqGet := httptest.NewRequest(http.MethodGet, "/api/v1/schools/profile", nil)
	reqGet.Header.Set("X-API-Key", apiKey)
	reqGet.Header.Set("Authorization", "Bearer "+adminToken)
	wGet := httptest.NewRecorder()
	router.ServeHTTP(wGet, reqGet)
	assert.Equal(t, http.StatusOK, wGet.Code)
	assert.Contains(t, wGet.Body.String(), `"subscription_status":"expired"`)
	assert.Contains(t, wGet.Body.String(), `"subscription_plan":"Paket Tahunan"`)
	assert.Contains(t, wGet.Body.String(), `"subscription_grace_until"`)

	// 2. Protected write routes return 402 Payment Required when expired.
	writeRoutes := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/grades"},
		{http.MethodPut, "/api/v1/grades/bulk"},
		{http.MethodPost, "/api/v1/enrollments"},
		{http.MethodPut, "/api/v1/attendances"},
		{http.MethodPut, "/api/v1/student-health"},
		{http.MethodPut, "/api/v1/student-health/bulk"},
		{http.MethodPost, "/api/v1/development-narratives/generate"},
		{http.MethodPut, "/api/v1/development-narratives/manual"},
		{http.MethodPost, "/api/v1/reports/classes/class-1/finalize-ready"},
		{http.MethodPost, "/api/v1/curriculum-templates/tpl-1/apply"},
	}

	for _, rt := range writeRoutes {
		t.Run(rt.method+"_"+rt.path, func(t *testing.T) {
			mockSchoolLookup(ctrl, mockDB, schoolID, expiredSchool)
			req := httptest.NewRequest(rt.method, rt.path, nil)
			req.Header.Set("X-API-Key", apiKey)
			req.Header.Set("Authorization", "Bearer "+adminToken)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusPaymentRequired, w.Code, "expected 402 on %s %s, got %d: %s", rt.method, rt.path, w.Code, w.Body.String())
			assert.Contains(t, w.Body.String(), `"error":"subscription_expired"`)
		})
	}
}
