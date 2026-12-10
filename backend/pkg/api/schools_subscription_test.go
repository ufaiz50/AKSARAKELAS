package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

func TestCreateSchool_SubscriptionValidationAndAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	// Invalid enum rejected with 400
	t.Run("invalid_status_rejected", func(t *testing.T) {
		mockDB := database.NewMockDatabase(ctrl)
		repo := NewSchoolRepository(mockDB)

		body := `{"name":"TK Uji","code":"TKUJI","subscription_status":"suspended"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.CreateSchool(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "invalid subscription_status")
	})

	// Valid create applies defaults (including default plan link + grace_until) and writes audit log
	t.Run("valid_create_defaults_and_audit", func(t *testing.T) {
		planID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
		store := &fakeSubStore{
			plans: []models.SubscriptionPlan{
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: planID},
					Code:           models.DefaultSubscriptionPlanCode,
					Name:           models.DefaultSubscriptionPlan,
					DurationYears:  1,
					PriceIDR:       400000,
					IsActive:       true,
				},
			},
		}
		repo := NewSchoolRepository(newFakeSubDB(store))

		body := `{"name":"TK Baru","code":"TKBARU","npsn":"20399999"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.CreateSchool(c)
		assert.Equal(t, http.StatusCreated, w.Code)
		if !assert.Len(t, store.schools, 1) {
			return
		}
		createdSchool := store.schools[0]
		assert.Equal(t, models.SubscriptionStatusActive, createdSchool.SubscriptionStatus)
		assert.Equal(t, models.DefaultSubscriptionPlan, createdSchool.SubscriptionPlan)
		assert.False(t, createdSchool.SubscriptionExpiresAt.IsZero())
		if assert.NotNil(t, createdSchool.SubscriptionGraceUntil) {
			assert.True(t, createdSchool.SubscriptionExpiresAt.AddDate(0, 0, 30).Equal(*createdSchool.SubscriptionGraceUntil))
		}
		if assert.NotNil(t, createdSchool.SubscriptionPlanID) {
			assert.Equal(t, planID, *createdSchool.SubscriptionPlanID)
		}

		if !assert.Len(t, store.auditLogs, 1) {
			return
		}
		auditEntry := store.auditLogs[0]
		assert.Equal(t, "school_created", auditEntry.Action)
		assert.Equal(t, "superadmin", auditEntry.Actor)
		assert.Equal(t, "school", auditEntry.EntityType)
	})
}

func TestUpdateSchool_SubscriptionValidationAndAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	schoolID := "44444444-4444-4444-4444-444444444444"
	existing := models.School{
		UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
		Name:                  "TK Lama",
		Code:                  "TKLAMA",
		SubscriptionStatus:    models.SubscriptionStatusActive,
		SubscriptionExpiresAt: time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC),
		SubscriptionPlan:      models.DefaultSubscriptionPlan,
	}

	t.Run("invalid_status_returns_400", func(t *testing.T) {
		mockDB := database.NewMockDatabase(ctrl)
		repo := NewSchoolRepository(mockDB)
		mockSchoolLookup(ctrl, mockDB, schoolID, existing)

		body := `{"subscription_status":"invalid_state"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: schoolID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolID, strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.UpdateSchool(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Contains(t, w.Body.String(), "invalid subscription_status")
	})

	t.Run("valid_update_writes_audit", func(t *testing.T) {
		mockDB := database.NewMockDatabase(ctrl)
		repo := NewSchoolRepository(mockDB)
		mockSchoolLookup(ctrl, mockDB, schoolID, existing)

		mockUpdateWhere := database.NewMockDatabase(ctrl)
		var capturedUpdates map[string]interface{}
		mockDB.EXPECT().Where("id = ?", schoolID).Return(mockUpdateWhere)
		mockUpdateWhere.EXPECT().Updates(gomock.Any()).DoAndReturn(func(v interface{}) *gorm.DB {
			capturedUpdates = v.(map[string]interface{})
			return &gorm.DB{}
		})

		var auditEntry *models.AuditLog
		mockDB.EXPECT().Create(gomock.Any()).DoAndReturn(func(v interface{}) *gorm.DB {
			auditEntry = v.(*models.AuditLog)
			return &gorm.DB{}
		})

		body := `{"subscription_status":"grace","subscription_plan":"Paket Tahunan Plus"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: schoolID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolID, strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.UpdateSchool(c)
		assert.Equal(t, http.StatusOK, w.Code)
		if !assert.NotNil(t, capturedUpdates) {
			return
		}
		assert.Equal(t, models.SubscriptionStatusGrace, capturedUpdates["subscription_status"])
		assert.Equal(t, "Paket Tahunan Plus", capturedUpdates["subscription_plan"])
		if !assert.NotNil(t, auditEntry) {
			return
		}
		assert.Equal(t, "school_updated", auditEntry.Action)
		assert.Contains(t, auditEntry.AfterJSON, `"subscription_status":"grace"`)
	})
}

func TestRenewSchoolSubscription_ActiveAndExpired(t *testing.T) {
	gin.SetMode(gin.TestMode)

	fixedNow := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	schoolID := "4a4c17b8-e85e-5b83-a390-664ae0509d1f"
	planID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"

	t.Run("active_future_expiry_adds_1_year_from_existing_expiry_with_db_plan_price_400k", func(t *testing.T) {
		existingExpiry := time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC)
		store := &fakeSubStore{
			plans: []models.SubscriptionPlan{
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: planID},
					Code:           models.DefaultSubscriptionPlanCode,
					Name:           models.DefaultSubscriptionPlan,
					DurationYears:  1,
					PriceIDR:       400000,
					IsActive:       true,
				},
			},
			schools: []models.School{
				{
					UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
					Name:                  "TK MUSLIMAT NU 02",
					Code:                  "TKMNU02",
					NPSN:                  "20358521",
					SubscriptionStatus:    models.SubscriptionStatusActive,
					SubscriptionExpiresAt: existingExpiry,
					SubscriptionPlan:      models.DefaultSubscriptionPlan,
					SubscriptionPlanID:    &planID,
				},
			},
		}
		repo := NewSchoolRepository(newFakeSubDB(store))

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: schoolID}}
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools/"+schoolID+"/renew", nil)
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.RenewSchoolSubscription(c)
		assert.Equal(t, http.StatusOK, w.Code)

		expectedExpiry := existingExpiry.AddDate(1, 0, 0)
		expectedGrace := expectedExpiry.AddDate(0, 0, 30)
		assert.Equal(t, models.SubscriptionStatusActive, store.schools[0].SubscriptionStatus)
		assert.True(t, expectedExpiry.Equal(store.schools[0].SubscriptionExpiresAt), "expected %v, got %v", expectedExpiry, store.schools[0].SubscriptionExpiresAt)
		if assert.NotNil(t, store.schools[0].SubscriptionGraceUntil) {
			assert.True(t, expectedGrace.Equal(*store.schools[0].SubscriptionGraceUntil))
		}

		if assert.Len(t, store.invoices, 1) {
			assert.Equal(t, models.SubscriptionInvoiceStatusUnpaid, store.invoices[0].Status)
			assert.Equal(t, int64(400000), store.invoices[0].AmountIDR)
			assert.Equal(t, int64(400000), store.invoices[0].PriceIDRSnapshot)
		}
		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "subscription_renew", store.auditLogs[0].Action)
			assert.Equal(t, "superadmin", store.auditLogs[0].Actor)
		}

		var resp struct {
			Data    models.School          `json:"data"`
			Invoice map[string]interface{} `json:"invoice"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("failed to unmarshal response: %v", err)
		}
		assert.Equal(t, models.SubscriptionStatusActive, resp.Data.SubscriptionStatus)
		assert.True(t, expectedExpiry.Equal(resp.Data.SubscriptionExpiresAt))
		assert.True(t, strings.HasPrefix(resp.Invoice["invoice_number"].(string), "INV-ERAPOR-20261130-20358521"))
		assert.Equal(t, "Empat Ratus Ribu Rupiah", resp.Invoice["terbilang"])
	})

	t.Run("expired_school_adds_1_year_from_today_and_reactivates", func(t *testing.T) {
		pastExpiry := time.Date(2026, 6, 30, 16, 59, 59, 0, time.UTC)
		store := &fakeSubStore{
			plans: []models.SubscriptionPlan{
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: planID},
					Code:           models.DefaultSubscriptionPlanCode,
					Name:           models.DefaultSubscriptionPlan,
					DurationYears:  1,
					PriceIDR:       400000,
					IsActive:       true,
				},
			},
			schools: []models.School{
				{
					UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
					Name:                  "TK MUSLIMAT NU 02",
					Code:                  "TKMNU02",
					NPSN:                  "20358521",
					SubscriptionStatus:    models.SubscriptionStatusExpired,
					SubscriptionExpiresAt: pastExpiry,
					SubscriptionPlan:      models.DefaultSubscriptionPlan,
					SubscriptionPlanID:    &planID,
				},
			},
		}
		repo := NewSchoolRepository(newFakeSubDB(store))

		payload := bytes.NewBufferString(`{"amount":750000,"plan":"Paket Tahunan Pro"}`)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: schoolID}}
		c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools/"+schoolID+"/renew", payload)
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")

		repo.RenewSchoolSubscription(c)
		assert.Equal(t, http.StatusOK, w.Code)

		expectedExpiry := fixedNow.AddDate(1, 0, 0)
		assert.Equal(t, models.SubscriptionStatusActive, store.schools[0].SubscriptionStatus)
		assert.Equal(t, "Paket Tahunan Pro", store.schools[0].SubscriptionPlan)
		assert.True(t, expectedExpiry.Equal(store.schools[0].SubscriptionExpiresAt), "expected %v, got %v", expectedExpiry, store.schools[0].SubscriptionExpiresAt)

		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "subscription_renew", store.auditLogs[0].Action)
		}
		assert.Contains(t, w.Body.String(), `"terbilang":"Tujuh Ratus Lima Puluh Ribu Rupiah"`)
	})
}

func TestSuperAdminOnlyRBAC_RenewAndInvoicePDF(t *testing.T) {
	gin.SetMode(gin.TestMode)

	const apiKey = "test-rbac-api-key"
	os.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-rbac-jwt-secret-key-32-chars")

	schoolID := "4a4c17b8-e85e-5b83-a390-664ae0509d1f"
	planID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	adminToken, err := auth.GenerateAccessToken("admin1", "admin", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate admin token: %v", err)
	}
	superToken, err := auth.GenerateAccessToken("superadmin", "super_admin", nil)
	if err != nil {
		t.Fatalf("failed to generate super token: %v", err)
	}

	store := &fakeSubStore{
		plans: []models.SubscriptionPlan{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: planID},
				Code:           models.DefaultSubscriptionPlanCode,
				Name:           models.DefaultSubscriptionPlan,
				DurationYears:  1,
				PriceIDR:       400000,
				IsActive:       true,
			},
		},
		schools: []models.School{
			{
				UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
				Name:                  "TK MUSLIMAT NU 02",
				Code:                  "TKMNU02",
				NPSN:                  "20358521",
				Address:               "Jl. Masjid No. 2",
				Kabupaten:             "Kendal",
				SubscriptionStatus:    models.SubscriptionStatusActive,
				SubscriptionExpiresAt: time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC),
				SubscriptionPlan:      models.DefaultSubscriptionPlan,
				SubscriptionPlanID:    &planID,
			},
		},
	}

	ctx := context.Background()
	router := NewRouter(zap.NewNop(), newFakeSubDB(store), &ctx)

	// Admin cannot renew or download legacy super-admin invoice PDF -> 403 Forbidden
	reqRenewForbidden := httptest.NewRequest(http.MethodPost, "/api/v1/schools/"+schoolID+"/renew", nil)
	reqRenewForbidden.Header.Set("X-API-Key", apiKey)
	reqRenewForbidden.Header.Set("Authorization", "Bearer "+adminToken)
	wRenewForbidden := httptest.NewRecorder()
	router.ServeHTTP(wRenewForbidden, reqRenewForbidden)
	assert.Equal(t, http.StatusForbidden, wRenewForbidden.Code)

	reqPdfForbidden := httptest.NewRequest(http.MethodGet, "/api/v1/schools/"+schoolID+"/invoice-pdf", nil)
	reqPdfForbidden.Header.Set("X-API-Key", apiKey)
	reqPdfForbidden.Header.Set("Authorization", "Bearer "+adminToken)
	wPdfForbidden := httptest.NewRecorder()
	router.ServeHTTP(wPdfForbidden, reqPdfForbidden)
	assert.Equal(t, http.StatusForbidden, wPdfForbidden.Code)

	// Super Admin can download formal A4 SPJ invoice PDF (backward-compatible) -> 200 application/pdf
	reqPdf := httptest.NewRequest(http.MethodGet, "/api/v1/schools/"+schoolID+"/invoice-pdf", nil)
	reqPdf.Header.Set("X-API-Key", apiKey)
	reqPdf.Header.Set("Authorization", "Bearer "+superToken)
	wPdf := httptest.NewRecorder()
	router.ServeHTTP(wPdf, reqPdf)

	assert.Equal(t, http.StatusOK, wPdf.Code)
	assert.Equal(t, "application/pdf", wPdf.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(wPdf.Body.Bytes(), []byte("%PDF-")), "response body must be a valid PDF")
	assert.Greater(t, wPdf.Body.Len(), 1000)
}

func TestTerbilangAndFormatRupiah(t *testing.T) {
	assert.Equal(t, "Rp 400.000,-", formatRupiah(400000))
	assert.Equal(t, "Rp 1.250.000,-", formatRupiah(1250000))
	assert.Equal(t, "Rp 0,-", formatRupiah(0))

	assert.Equal(t, "Nol Rupiah", terbilangRupiah(0))
	assert.Equal(t, "Sebelas Rupiah", terbilangRupiah(11))
	assert.Equal(t, "Seratus Lima Puluh Ribu Rupiah", terbilangRupiah(150000))
	assert.Equal(t, "Empat Ratus Ribu Rupiah", terbilangRupiah(400000))
	assert.Equal(t, "Satu Juta Dua Ratus Lima Puluh Ribu Rupiah", terbilangRupiah(1250000))
	assert.Equal(t, "Seribu Rupiah", terbilangRupiah(1000))
}
