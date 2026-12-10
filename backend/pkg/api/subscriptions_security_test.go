package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// dryRunConnPool is a no-op gorm.ConnPool so gorm.Open(postgres.New(...), DryRun: true)
// initializes the real PostgreSQL GORM v1.31.1 dialector & statement builder without TCP.
type dryRunConnPool struct{}

func (dryRunConnPool) PrepareContext(context.Context, string) (*sql.Stmt, error) { return nil, nil }
func (dryRunConnPool) ExecContext(context.Context, string, ...interface{}) (sql.Result, error) {
	return nil, nil
}
func (dryRunConnPool) QueryContext(context.Context, string, ...interface{}) (*sql.Rows, error) {
	return nil, nil
}
func (dryRunConnPool) QueryRowContext(context.Context, string, ...interface{}) *sql.Row { return nil }

func openRealPostgresDryRunGorm(t *testing.T) *database.GormDatabase {
	t.Helper()
	gdb, err := gorm.Open(
		postgres.New(postgres.Config{
			Conn:                 dryRunConnPool{},
			PreferSimpleProtocol: true,
		}),
		&gorm.Config{
			DryRun:               true,
			DisableAutomaticPing: true,
		},
	)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return &database.GormDatabase{DB: gdb}
}

// TestSEC01_RealGormDryRun_UpdatesHaveExplicitTableNames proves that all 5 map-based
// UPDATE operations (plus FOR UPDATE row lock in Renew) compile into valid PostgreSQL
// UPDATE statements with explicit table names and ZERO "Table not set" errors in GORM v1.31.1.
func TestSEC01_RealGormDryRun_UpdatesHaveExplicitTableNames(t *testing.T) {
	gdb := openRealPostgresDryRunGorm(t)
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	schoolID := "11111111-1111-1111-1111-111111111111"
	planID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	invID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"

	// 1. subscription_guard.go: syncSchoolSubscriptionStatus optimistic UPDATE on schools
	resSync := updateModelWhere(
		gdb,
		&models.School{},
		"id = ? AND subscription_status = ? AND subscription_status <> ? AND subscription_expires_at = ?",
		[]interface{}{schoolID, models.SubscriptionStatusActive, models.SubscriptionStatusExpired, now},
		map[string]interface{}{"subscription_status": models.SubscriptionStatusGrace},
	)
	assert.NoError(t, resSync.Error)
	sqlSync := resSync.Statement.SQL.String()
	assert.Contains(t, sqlSync, `UPDATE "schools" SET`)
	assert.Contains(t, sqlSync, `"subscription_status"=$1`)
	assert.Contains(t, sqlSync, `subscription_expires_at =`)

	// 2. schools.go: RenewSchoolSubscription UPDATE on schools + SELECT FOR UPDATE
	resRenew := updateModelWhere(
		gdb,
		&models.School{},
		"id = ?",
		[]interface{}{schoolID},
		map[string]interface{}{
			"subscription_status":      models.SubscriptionStatusActive,
			"subscription_expires_at":  now.AddDate(1, 0, 0),
			"subscription_grace_until": now.AddDate(1, 0, 30),
			"subscription_plan":        models.DefaultSubscriptionPlan,
			"subscription_plan_id":     planID,
		},
	)
	assert.NoError(t, resRenew.Error)
	assert.Contains(t, resRenew.Statement.SQL.String(), `UPDATE "schools" SET`)

	var lockTarget models.School
	resLock := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", schoolID).First(&lockTarget)
	assert.NoError(t, resLock.Error)
	assert.Contains(t, resLock.Statement.SQL.String(), `FROM "schools"`)
	assert.Contains(t, resLock.Statement.SQL.String(), `FOR UPDATE`)

	// 3. subscriptions.go: UpdatePlan UPDATE on subscription_plans
	resPlan := updateModelWhere(
		gdb,
		&models.SubscriptionPlan{},
		"id = ?",
		[]interface{}{planID},
		map[string]interface{}{
			"price_idr": int64(450000),
			"is_active": false,
		},
	)
	assert.NoError(t, resPlan.Error)
	assert.Contains(t, resPlan.Statement.SQL.String(), `UPDATE "subscription_plans" SET`)

	// 4. subscriptions.go: MarkInvoicePaid UPDATE on subscription_invoices
	resPaid := updateModelWhere(
		gdb,
		&models.SubscriptionInvoice{},
		"id = ? AND status = ?",
		[]interface{}{invID, models.SubscriptionInvoiceStatusUnpaid},
		map[string]interface{}{
			"status":  models.SubscriptionInvoiceStatusPaid,
			"paid_at": now,
			"paid_by": "superadmin",
		},
	)
	assert.NoError(t, resPaid.Error)
	assert.Contains(t, resPaid.Statement.SQL.String(), `UPDATE "subscription_invoices" SET`)

	// 5. subscriptions.go: VoidInvoice UPDATE on subscription_invoices
	resVoid := updateModelWhere(
		gdb,
		&models.SubscriptionInvoice{},
		"id = ? AND status = ?",
		[]interface{}{invID, models.SubscriptionInvoiceStatusUnpaid},
		map[string]interface{}{
			"status":      models.SubscriptionInvoiceStatusVoid,
			"void_reason": "Duplikat",
		},
	)
	assert.NoError(t, resVoid.Error)
	assert.Contains(t, resVoid.Statement.SQL.String(), `UPDATE "subscription_invoices" SET`)
}

// TestSEC02_SyncSchoolSubscriptionStatus_RaceConditions verifies that concurrent renewals
// and concurrent manual Super Admin locks are never overwritten by syncSchoolSubscriptionStatus.
func TestSEC02_SyncSchoolSubscriptionStatus_RaceConditions(t *testing.T) {
	schoolID := "11111111-1111-1111-1111-111111111111"
	oldExpiry := time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC)

	t.Run("concurrent_renew_not_overwritten_to_expired", func(t *testing.T) {
		// Stale snapshot read by guard before renew happened
		staleSchool := models.School{
			UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
			Name:                  "TK Race Renew",
			SubscriptionStatus:    models.SubscriptionStatusActive,
			SubscriptionExpiresAt: oldExpiry,
		}

		// Meanwhile DB already received a concurrent renewal (+1 year)
		renewedExpiry := oldExpiry.AddDate(1, 0, 0)
		renewedGrace := models.ComputeSubscriptionGraceUntil(renewedExpiry)
		store := &fakeSubStore{
			schools: []models.School{
				{
					UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: schoolID},
					Name:                   "TK Race Renew",
					SubscriptionStatus:     models.SubscriptionStatusActive,
					SubscriptionExpiresAt:  renewedExpiry,
					SubscriptionGraceUntil: &renewedGrace,
				},
			},
		}
		db := newFakeSubDB(store)

		// Now is 35 days past oldExpiry (would mark staleSchool expired if unguarded)
		now := oldExpiry.AddDate(0, 0, 35)
		eff := syncSchoolSubscriptionStatus(db, &staleSchool, now)

		// DB MUST remain active with renewedExpiry, and returned effective status must reflect reloaded active state
		assert.Equal(t, models.SubscriptionStatusActive, store.schools[0].SubscriptionStatus)
		assert.True(t, renewedExpiry.Equal(store.schools[0].SubscriptionExpiresAt))
		assert.Equal(t, models.SubscriptionStatusActive, eff)
		assert.Equal(t, models.SubscriptionStatusActive, staleSchool.SubscriptionStatus)
	})

	t.Run("concurrent_manual_lock_expired_not_unlocked_to_grace", func(t *testing.T) {
		// Stale snapshot read as active
		staleSchool := models.School{
			UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
			Name:                  "TK Race Manual Lock",
			SubscriptionStatus:    models.SubscriptionStatusActive,
			SubscriptionExpiresAt: oldExpiry,
		}

		// Meanwhile Super Admin manually locked school to "expired"
		store := &fakeSubStore{
			schools: []models.School{
				{
					UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
					Name:                  "TK Race Manual Lock",
					SubscriptionStatus:    models.SubscriptionStatusExpired,
					SubscriptionExpiresAt: oldExpiry,
				},
			},
		}
		db := newFakeSubDB(store)

		// Now is day 10 after expiry (grace window for active, but manual expired lock must win)
		now := oldExpiry.AddDate(0, 0, 10)
		eff := syncSchoolSubscriptionStatus(db, &staleSchool, now)

		assert.Equal(t, models.SubscriptionStatusExpired, store.schools[0].SubscriptionStatus)
		assert.Equal(t, models.SubscriptionStatusExpired, eff)
		assert.Equal(t, models.SubscriptionStatusExpired, staleSchool.SubscriptionStatus)
	})
}

// raceHookSubDB wraps fakeSubDB and fires onBeginTx right before Transaction runs
// to simulate a concurrent request winning the TOCTOU race between First() and UPDATE.
type raceHookSubDB struct {
	*fakeSubDB
	onBeginTx func()
}

func (r *raceHookSubDB) Where(query interface{}, args ...interface{}) database.Database {
	return &raceHookSubDB{
		fakeSubDB: r.fakeSubDB.Where(query, args...).(*fakeSubDB),
		onBeginTx: r.onBeginTx,
	}
}

func (r *raceHookSubDB) Transaction(fn func(database.Database) error) error {
	if r.onBeginTx != nil {
		r.onBeginTx()
	}
	return r.fakeSubDB.Transaction(fn)
}

// TestSEC03_InvoiceTOCTOU_RowsAffectedZeroReturns409AndNoAuditLog proves that if a concurrent
// request changes an invoice's status between initial read and conditional UPDATE, both
// MarkInvoicePaid and VoidInvoice detect RowsAffected == 0, return 409 Conflict, and write 0 audit logs.
func TestSEC03_InvoiceTOCTOU_RowsAffectedZeroReturns409AndNoAuditLog(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	invID := "dddddddd-dddd-dddd-dddd-dddddddddddd"
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	t.Run("mark_paid_race_returns_409_and_writes_zero_audit_logs", func(t *testing.T) {
		store := &fakeSubStore{
			invoices: []models.SubscriptionInvoice{
				{
					UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: invID},
					InvoiceNumber:    "INV-ERAPOR-20261201-RACE1",
					SchoolID:         schoolID,
					PlanNameSnapshot: models.DefaultSubscriptionPlan,
					PriceIDRSnapshot: 400000,
					YearsSnapshot:    1,
					AmountIDR:        400000,
					Status:           models.SubscriptionInvoiceStatusUnpaid,
					PeriodStart:      now,
					PeriodEnd:        now.AddDate(1, 0, 0),
					IssuedAt:         now,
				},
			},
		}
		raceDB := &raceHookSubDB{
			fakeSubDB: newFakeSubDB(store),
			onBeginTx: func() {
				// Simulate concurrent worker already marking invoice paid
				store.invoices[0].Status = models.SubscriptionInvoiceStatusPaid
			},
		}
		repo := NewSubscriptionRepository(raceDB)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: invID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/subscription-invoices/"+invID+"/paid", strings.NewReader(`{"payment_method":"Transfer"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin2")
		c.Set("role", "super_admin")

		repo.MarkInvoicePaid(c)

		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "already changed")
		assert.Empty(t, store.auditLogs, "must write ZERO audit logs on conflict")
	})

	t.Run("void_race_returns_409_and_writes_zero_audit_logs", func(t *testing.T) {
		store := &fakeSubStore{
			invoices: []models.SubscriptionInvoice{
				{
					UUIDPrimaryKey:   models.UUIDPrimaryKey{ID: invID},
					InvoiceNumber:    "INV-ERAPOR-20261201-RACE2",
					SchoolID:         schoolID,
					PlanNameSnapshot: models.DefaultSubscriptionPlan,
					PriceIDRSnapshot: 400000,
					YearsSnapshot:    1,
					AmountIDR:        400000,
					Status:           models.SubscriptionInvoiceStatusUnpaid,
					PeriodStart:      now,
					PeriodEnd:        now.AddDate(1, 0, 0),
					IssuedAt:         now,
				},
			},
		}
		raceDB := &raceHookSubDB{
			fakeSubDB: newFakeSubDB(store),
			onBeginTx: func() {
				// Simulate concurrent worker already marking invoice paid before void runs
				store.invoices[0].Status = models.SubscriptionInvoiceStatusPaid
			},
		}
		repo := NewSubscriptionRepository(raceDB)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: invID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/subscription-invoices/"+invID+"/void", strings.NewReader(`{"reason":"Batal"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin2")
		c.Set("role", "super_admin")

		repo.VoidInvoice(c)

		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "already changed")
		assert.Empty(t, store.auditLogs, "must write ZERO audit logs on conflict")
		assert.Equal(t, models.SubscriptionInvoiceStatusPaid, store.invoices[0].Status)
	})
}

// TestSEC04_Validation_UUID_YearsRange_Lengths_AndPDFSanitization tests all SEC-04 input hardening.
func TestSEC04_Validation_UUID_YearsRange_Lengths_AndPDFSanitization(t *testing.T) {
	router, store, apiKey, superToken, _, _, defaultPlanID := setupSubscriptionRouterFixture(t)
	schoolAID := store.schools[0].ID

	// 1. Non-UUID school IDs rejected with 400
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodPut, "/api/v1/schools/not-a-uuid", apiKey, superToken, map[string]string{"name": "X"}).Code)
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodPost, "/api/v1/schools/not-a-uuid/renew", apiKey, superToken, nil).Code)
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodDelete, "/api/v1/schools/not-a-uuid", apiKey, superToken, nil).Code)
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodGet, "/api/v1/schools/not-a-uuid/invoice-pdf", apiKey, superToken, nil).Code)

	// 2. duration_years & years bounded to 1..10
	wPlanTooLong := doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, superToken, map[string]interface{}{
		"code": "abad", "name": "Paket Seabad", "duration_years": 11, "price_idr": 400000,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wPlanTooLong.Code)

	wPlanUpdTooLong := doSubReq(router, http.MethodPut, "/api/v1/subscription-plans/"+defaultPlanID, apiKey, superToken, map[string]interface{}{
		"duration_years": 25,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wPlanUpdTooLong.Code)

	wRenewTooLong := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"years": 11,
	})
	assert.Equal(t, http.StatusBadRequest, wRenewTooLong.Code)

	// 3. String length bounds: plan.Name <= 100, payment_method <= 80
	name101 := strings.Repeat("A", 101)
	pm81 := strings.Repeat("B", 81)
	assert.Equal(t, http.StatusUnprocessableEntity, doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, superToken, map[string]interface{}{
		"code": "panjang", "name": name101, "price_idr": 400000,
	}).Code)
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"plan": name101,
	}).Code)
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"payment_method": pm81,
	}).Code)

	// Create one valid invoice to test MarkInvoicePaid payment_method > 80
	wRenewOK := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, wRenewOK.Code)
	invID := store.invoices[0].ID
	assert.Equal(t, http.StatusBadRequest, doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+invID+"/paid", apiKey, superToken, map[string]interface{}{
		"payment_method": pm81,
	}).Code)

	// 4. PrintSubscriptionInvoicePDF sanitizes query parameters and produces valid PDF
	wPdf := doSubReq(
		router,
		http.MethodGet,
		"/api/v1/schools/"+schoolAID+"/invoice-pdf?invoice_number=INV-1&plan=<b>Paket</b>&issuer=<script>x</script>Admin&description=<i>Ket</i>",
		apiKey,
		superToken,
		nil,
	)
	assert.Equal(t, http.StatusOK, wPdf.Code)
	assert.Equal(t, "application/pdf", wPdf.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(wPdf.Body.Bytes(), []byte("%PDF-")))
}

// TestSEC06_FailClosed401_AndInvoiceLimitClamp verifies fail-closed guard on missing school_id
// for non-super_admin and maximum limit clamping (200) on ListAllInvoices.
func TestSEC06_FailClosed401_AndInvoiceLimitClamp(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 1. Non-super_admin without school_id in context MUST fail closed with 401
	for _, role := range []string{"admin", "guru", ""} {
		t.Run("missing_school_id_role_"+role, func(t *testing.T) {
			called := false
			r := gin.New()
			r.POST("/write", func(c *gin.Context) {
				if role != "" {
					c.Set("role", role)
				}
				c.Set("school_id", (*string)(nil))
				c.Next()
			}, RequireActiveSubscription(newFakeSubDB(&fakeSubStore{})), func(c *gin.Context) {
				called = true
				c.JSON(http.StatusOK, gin.H{"ok": true})
			})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/write", nil))
			assert.False(t, called)
			assert.Equal(t, http.StatusUnauthorized, w.Code)
			assert.Contains(t, w.Body.String(), "missing school context")
		})
	}

	// 2. ListAllInvoices clamps limit > 200 to 200
	router, _, apiKey, superToken, _, _, _ := setupSubscriptionRouterFixture(t)
	w := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices?limit=9999", apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, w.Code)
	var resp struct {
		Meta struct {
			Limit int `json:"limit"`
		} `json:"meta"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, maxInvoiceListLimit, resp.Meta.Limit)
}
