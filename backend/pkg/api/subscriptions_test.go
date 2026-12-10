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
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

type fakeSubStore struct {
	schools   []models.School
	plans     []models.SubscriptionPlan
	invoices  []models.SubscriptionInvoice
	auditLogs []models.AuditLog
}

func (s *fakeSubStore) clone() *fakeSubStore {
	return &fakeSubStore{
		schools:   append([]models.School(nil), s.schools...),
		plans:     append([]models.SubscriptionPlan(nil), s.plans...),
		invoices:  append([]models.SubscriptionInvoice(nil), s.invoices...),
		auditLogs: append([]models.AuditLog(nil), s.auditLogs...),
	}
}

type fakeSubDB struct {
	store  *fakeSubStore
	wheres []fakeWhereClause
	err    error
}

func newFakeSubDB(store *fakeSubStore) *fakeSubDB {
	return &fakeSubDB{store: store}
}

func (f *fakeSubDB) Offset(int) *gorm.DB                        { return &gorm.DB{} }
func (f *fakeSubDB) Limit(int) *gorm.DB                         { return &gorm.DB{} }
func (f *fakeSubDB) Delete(interface{}, ...interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakeSubDB) Model(interface{}) *gorm.DB                 { return &gorm.DB{} }
func (f *fakeSubDB) Order(interface{}) *gorm.DB                 { return &gorm.DB{} }
func (f *fakeSubDB) Preload(string, ...interface{}) database.Database {
	return f
}
func (f *fakeSubDB) Error() error { return f.err }

func (f *fakeSubDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	next := make([]fakeWhereClause, len(f.wheres), len(f.wheres)+1)
	copy(next, f.wheres)
	next = append(next, fakeWhereClause{query: q, args: args})
	return &fakeSubDB{store: f.store, wheres: next}
}

func (f *fakeSubDB) Transaction(fn func(database.Database) error) error {
	snapshot := f.store.clone()
	tx := newFakeSubDB(f.store)
	if err := fn(tx); err != nil {
		*f.store = *snapshot
		return err
	}
	return nil
}

func (f *fakeSubDB) Create(value interface{}) *gorm.DB {
	switch v := value.(type) {
	case *models.School:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.schools = append(f.store.schools, *v)
	case *models.SubscriptionPlan:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.plans = append(f.store.plans, *v)
	case *models.SubscriptionInvoice:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.invoices = append(f.store.invoices, *v)
	case *models.AuditLog:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.auditLogs = append(f.store.auditLogs, *v)
	}
	return &gorm.DB{}
}

func matchSchoolWheres(s models.School, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if s.ID != w.args[0].(string) {
				return false
			}
		case "id = ? AND subscription_status <> ?":
			if s.ID != w.args[0].(string) || s.SubscriptionStatus == w.args[1].(string) {
				return false
			}
		case "id = ? AND subscription_status = ? AND subscription_status <> ? AND subscription_expires_at = ?":
			expArg, ok := w.args[3].(time.Time)
			if !ok {
				return false
			}
			if s.ID != w.args[0].(string) ||
				s.SubscriptionStatus != w.args[1].(string) ||
				s.SubscriptionStatus == w.args[2].(string) ||
				!s.SubscriptionExpiresAt.Equal(expArg) {
				return false
			}
		case "id IN ?":
			ids := w.args[0].([]string)
			found := false
			for _, id := range ids {
				if s.ID == id {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

func matchPlanWheres(p models.SubscriptionPlan, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if p.ID != w.args[0].(string) {
				return false
			}
		case "code = ?":
			if p.Code != w.args[0].(string) {
				return false
			}
		case "code = ? AND id <> ?":
			if p.Code != w.args[0].(string) || p.ID == w.args[1].(string) {
				return false
			}
		case "is_active = ?":
			if p.IsActive != w.args[0].(bool) {
				return false
			}
		}
	}
	return true
}

func matchInvoiceWheres(inv models.SubscriptionInvoice, wheres []fakeWhereClause) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if inv.ID != w.args[0].(string) {
				return false
			}
		case "id = ? AND school_id = ?":
			if inv.ID != w.args[0].(string) || inv.SchoolID != w.args[1].(string) {
				return false
			}
		case "id = ? AND status = ?":
			if inv.ID != w.args[0].(string) || inv.Status != w.args[1].(string) {
				return false
			}
		case "school_id = ?":
			if inv.SchoolID != w.args[0].(string) {
				return false
			}
		case "school_id = ? AND status <> ?":
			if inv.SchoolID != w.args[0].(string) || inv.Status == w.args[1].(string) {
				return false
			}
		case "status = ?":
			if inv.Status != w.args[0].(string) {
				return false
			}
		case "invoice_number = ?":
			if inv.InvoiceNumber != w.args[0].(string) {
				return false
			}
		}
	}
	return true
}

func (f *fakeSubDB) First(dest interface{}, _ ...interface{}) database.Database {
	switch out := dest.(type) {
	case *models.School:
		for _, s := range f.store.schools {
			if matchSchoolWheres(s, f.wheres) {
				*out = s
				return &fakeSubDB{store: f.store, err: nil}
			}
		}
		return &fakeSubDB{store: f.store, err: gorm.ErrRecordNotFound}
	case *models.SubscriptionPlan:
		for _, p := range f.store.plans {
			if matchPlanWheres(p, f.wheres) {
				*out = p
				return &fakeSubDB{store: f.store, err: nil}
			}
		}
		return &fakeSubDB{store: f.store, err: gorm.ErrRecordNotFound}
	case *models.SubscriptionInvoice:
		for _, inv := range f.store.invoices {
			if matchInvoiceWheres(inv, f.wheres) {
				*out = inv
				return &fakeSubDB{store: f.store, err: nil}
			}
		}
		return &fakeSubDB{store: f.store, err: gorm.ErrRecordNotFound}
	default:
		return &fakeSubDB{store: f.store, err: gorm.ErrRecordNotFound}
	}
}

func (f *fakeSubDB) Find(dest interface{}, _ ...interface{}) *gorm.DB {
	switch out := dest.(type) {
	case *[]models.School:
		var matched []models.School
		for _, s := range f.store.schools {
			if matchSchoolWheres(s, f.wheres) {
				matched = append(matched, s)
			}
		}
		*out = matched
	case *[]models.SubscriptionPlan:
		var matched []models.SubscriptionPlan
		for _, p := range f.store.plans {
			if matchPlanWheres(p, f.wheres) {
				matched = append(matched, p)
			}
		}
		*out = matched
	case *[]models.SubscriptionInvoice:
		var matched []models.SubscriptionInvoice
		for _, inv := range f.store.invoices {
			if matchInvoiceWheres(inv, f.wheres) {
				matched = append(matched, inv)
			}
		}
		*out = matched
	}
	return &gorm.DB{}
}

func (f *fakeSubDB) Updates(val interface{}) *gorm.DB {
	var affected int64
	switch u := val.(type) {
	case *models.School:
		for i := range f.store.schools {
			if matchSchoolWheres(f.store.schools[i], f.wheres) {
				affected++
				if u.Name != "" {
					f.store.schools[i].Name = u.Name
				}
				if u.Code != "" {
					f.store.schools[i].Code = u.Code
				}
				if u.Address != "" {
					f.store.schools[i].Address = u.Address
				}
				if u.SubscriptionStatus != "" {
					f.store.schools[i].SubscriptionStatus = u.SubscriptionStatus
				}
				if !u.SubscriptionExpiresAt.IsZero() {
					f.store.schools[i].SubscriptionExpiresAt = u.SubscriptionExpiresAt
				}
				if u.SubscriptionGraceUntil != nil {
					g := *u.SubscriptionGraceUntil
					f.store.schools[i].SubscriptionGraceUntil = &g
				}
				if u.SubscriptionPlan != "" {
					f.store.schools[i].SubscriptionPlan = u.SubscriptionPlan
				}
				if u.SubscriptionPlanID != nil {
					pid := *u.SubscriptionPlanID
					f.store.schools[i].SubscriptionPlanID = &pid
				}
			}
		}
	case map[string]interface{}:
		// Determine target table by fields in map
		_, isPlan := u["price_idr"]
		_, isPlanActive := u["is_active"]
		_, isPlanCode := u["code"]
		_, isPlanDur := u["duration_years"]
		_, isPlanName := u["name"]
		_, isPlanDesc := u["description"]

		_, isInvPaid := u["paid_at"]
		_, isInvVoid := u["void_reason"]

		_, isSchoolSub := u["subscription_status"]
		_, isSchoolPrincipal := u["principal_name"]
		_, isSchoolPrincipalID := u["principal_user_id"]
		_, isSchoolNPSN := u["npsn"]
		schoolMatched := false
		for _, s := range f.store.schools {
			if matchSchoolWheres(s, f.wheres) {
				schoolMatched = true
				break
			}
		}

		if isSchoolSub || isSchoolPrincipal || isSchoolPrincipalID || isSchoolNPSN || (isPlanName && schoolMatched && !isPlan && !isPlanActive && !isPlanCode && !isPlanDur && !isPlanDesc) {
			for i := range f.store.schools {
				if matchSchoolWheres(f.store.schools[i], f.wheres) {
					affected++
					applySchoolMapToModel(&f.store.schools[i], u)
					if v, ok := u["subscription_status"].(string); ok {
						f.store.schools[i].SubscriptionStatus = v
					}
					if v, ok := u["subscription_expires_at"].(time.Time); ok {
						f.store.schools[i].SubscriptionExpiresAt = v
					}
					if v, ok := u["subscription_grace_until"].(time.Time); ok {
						g := v
						f.store.schools[i].SubscriptionGraceUntil = &g
					}
					if v, ok := u["subscription_plan"].(string); ok {
						f.store.schools[i].SubscriptionPlan = v
					}
					if v, ok := u["subscription_plan_id"].(string); ok {
						pid := v
						f.store.schools[i].SubscriptionPlanID = &pid
					}
				}
			}
			return &gorm.DB{RowsAffected: affected}
		}

		if isInvPaid || isInvVoid {
			for i := range f.store.invoices {
				if matchInvoiceWheres(f.store.invoices[i], f.wheres) {
					affected++
					if v, ok := u["status"].(string); ok {
						f.store.invoices[i].Status = v
					}
					if v, ok := u["paid_at"].(time.Time); ok {
						t := v
						f.store.invoices[i].PaidAt = &t
					}
					if v, ok := u["paid_by"].(string); ok {
						f.store.invoices[i].PaidBy = v
					}
					if v, ok := u["payment_method"].(string); ok {
						f.store.invoices[i].PaymentMethod = v
					}
					if v, ok := u["notes"].(string); ok {
						f.store.invoices[i].Notes = v
					}
					if v, ok := u["void_reason"].(string); ok {
						f.store.invoices[i].VoidReason = v
					}
				}
			}
			return &gorm.DB{RowsAffected: affected}
		}

		if isPlan || isPlanActive || isPlanCode || isPlanDur || isPlanName || isPlanDesc {
			for i := range f.store.plans {
				if matchPlanWheres(f.store.plans[i], f.wheres) {
					affected++
					if v, ok := u["code"].(string); ok {
						f.store.plans[i].Code = v
					}
					if v, ok := u["name"].(string); ok {
						f.store.plans[i].Name = v
					}
					if v, ok := u["duration_years"].(int); ok {
						f.store.plans[i].DurationYears = v
					}
					if v, ok := u["price_idr"].(int64); ok {
						f.store.plans[i].PriceIDR = v
					}
					if v, ok := u["is_active"].(bool); ok {
						f.store.plans[i].IsActive = v
					}
					if v, ok := u["description"].(string); ok {
						f.store.plans[i].Description = v
					}
				}
			}
		}
	}
	return &gorm.DB{RowsAffected: affected}
}

func setupSubscriptionRouterFixture(t *testing.T) (*gin.Engine, *fakeSubStore, string, string, string, string, string) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	const apiKey = "test-sub-suite-api-key"
	os.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-sub-suite-jwt-secret-key-32")

	defaultPlanID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	schoolAID := "11111111-1111-1111-1111-111111111111"
	schoolBID := "22222222-2222-2222-2222-222222222222"

	expiryA := time.Date(2027, 6, 30, 16, 59, 59, 0, time.UTC)
	graceA := models.ComputeSubscriptionGraceUntil(expiryA)

	store := &fakeSubStore{
		plans: []models.SubscriptionPlan{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: defaultPlanID},
				Code:           models.DefaultSubscriptionPlanCode,
				Name:           models.DefaultSubscriptionPlan,
				DurationYears:  1,
				PriceIDR:       400000,
				IsActive:       true,
				Description:    "Paket langganan tahunan standar E-Rapor TK per sekolah.",
			},
		},
		schools: []models.School{
			{
				UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: schoolAID},
				Name:                   "TK Muslimat NU 01",
				Code:                   "TKMNU01",
				NPSN:                   "20358520",
				Address:                "Jl. Melati No. 1",
				Kabupaten:              "Kendal",
				SubscriptionStatus:     models.SubscriptionStatusActive,
				SubscriptionExpiresAt:  expiryA,
				SubscriptionGraceUntil: &graceA,
				SubscriptionPlan:       models.DefaultSubscriptionPlan,
				SubscriptionPlanID:     &defaultPlanID,
			},
			{
				UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: schoolBID},
				Name:                   "TK Muslimat NU 02",
				Code:                   "TKMNU02",
				NPSN:                   "20358521",
				Address:                "Jl. Masjid No. 2",
				Kabupaten:              "Kendal",
				SubscriptionStatus:     models.SubscriptionStatusActive,
				SubscriptionExpiresAt:  expiryA,
				SubscriptionGraceUntil: &graceA,
				SubscriptionPlan:       models.DefaultSubscriptionPlan,
				SubscriptionPlanID:     &defaultPlanID,
			},
		},
	}

	db := newFakeSubDB(store)
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), db, &ctx)

	superToken, err := auth.GenerateAccessToken("superadmin", "super_admin", nil)
	assert.NoError(t, err)
	adminAToken, err := auth.GenerateAccessToken("admin_a", "admin", &schoolAID)
	assert.NoError(t, err)
	guruAToken, err := auth.GenerateAccessToken("guru_a", "guru", &schoolAID)
	assert.NoError(t, err)

	return router, store, apiKey, superToken, adminAToken, guruAToken, defaultPlanID
}

func doSubReq(router *gin.Engine, method, path, apiKey, token string, body interface{}) *httptest.ResponseRecorder {
	var reader *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-API-Key", apiKey)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestSubscriptionPlans_CRUD_SeedAndRBAC(t *testing.T) {
	router, store, apiKey, superToken, adminAToken, guruAToken, defaultPlanID := setupSubscriptionRouterFixture(t)

	// 1. Default seeded plan Rp 400.000 visible to all authenticated roles
	for _, tok := range []string{superToken, adminAToken, guruAToken} {
		w := doSubReq(router, http.MethodGet, "/api/v1/subscription-plans", apiKey, tok, nil)
		assert.Equal(t, http.StatusOK, w.Code)
		var resp struct {
			Data []models.SubscriptionPlan `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		assert.Len(t, resp.Data, 1)
		assert.Equal(t, "tahunan_standar", resp.Data[0].Code)
		assert.Equal(t, "Paket Tahunan", resp.Data[0].Name)
		assert.Equal(t, int64(400000), resp.Data[0].PriceIDR)
	}

	// 2. Admin and Guru cannot create or update plans -> 403
	for _, tok := range []string{adminAToken, guruAToken} {
		wCreate := doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, tok, map[string]interface{}{
			"code": "pro", "name": "Pro", "price_idr": 600000,
		})
		assert.Equal(t, http.StatusForbidden, wCreate.Code)

		wUpdate := doSubReq(router, http.MethodPut, "/api/v1/subscription-plans/"+defaultPlanID, apiKey, tok, map[string]interface{}{
			"price_idr": 100000,
		})
		assert.Equal(t, http.StatusForbidden, wUpdate.Code)
	}

	// 3. Super Admin creates a new 2-year plan + audit log
	wCreate := doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, superToken, map[string]interface{}{
		"code":           "hemat_2tahun",
		"name":           "Paket Hemat 2 Tahun",
		"duration_years": 2,
		"price_idr":      750000,
		"description":    "Diskon untuk perpanjangan langsung 2 tahun",
	})
	assert.Equal(t, http.StatusCreated, wCreate.Code, wCreate.Body.String())
	var createResp struct {
		Data models.SubscriptionPlan `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &createResp))
	assert.Equal(t, "hemat_2tahun", createResp.Data.Code)
	assert.Equal(t, 2, createResp.Data.DurationYears)
	assert.Equal(t, int64(750000), createResp.Data.PriceIDR)
	assert.True(t, createResp.Data.IsActive)
	assert.NotEmpty(t, store.auditLogs)
	assert.Equal(t, "subscription_plan_created", store.auditLogs[len(store.auditLogs)-1].Action)

	// 4. Duplicate code -> 409 Conflict
	wDup := doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, superToken, map[string]interface{}{
		"code": "hemat_2tahun", "name": "Duplikat", "price_idr": 500000,
	})
	assert.Equal(t, http.StatusConflict, wDup.Code)

	// 5. Invalid price -> 422
	wBadPrice := doSubReq(router, http.MethodPost, "/api/v1/subscription-plans", apiKey, superToken, map[string]interface{}{
		"code": "gratis", "name": "Gratis", "price_idr": 0,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadPrice.Code)

	// 6. Super Admin updates price and deactivates second plan
	wUpd := doSubReq(router, http.MethodPut, "/api/v1/subscription-plans/"+createResp.Data.ID, apiKey, superToken, map[string]interface{}{
		"price_idr": 700000,
		"is_active": false,
	})
	assert.Equal(t, http.StatusOK, wUpd.Code, wUpd.Body.String())
	assert.Equal(t, "subscription_plan_updated", store.auditLogs[len(store.auditLogs)-1].Action)

	// 7. Admin requesting ?include_inactive=true still sees ONLY active plans
	wAdminList := doSubReq(router, http.MethodGet, "/api/v1/subscription-plans?include_inactive=true", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusOK, wAdminList.Code)
	var adminListResp struct {
		Data []models.SubscriptionPlan `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wAdminList.Body.Bytes(), &adminListResp))
	assert.Len(t, adminListResp.Data, 1)

	// 8. Super Admin requesting ?include_inactive=true sees both active and inactive plans
	wSuperList := doSubReq(router, http.MethodGet, "/api/v1/subscription-plans?include_inactive=true", apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, wSuperList.Code)
	var superListResp struct {
		Data []models.SubscriptionPlan `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSuperList.Body.Bytes(), &superListResp))
	assert.Len(t, superListResp.Data, 2)
}

func TestSubscriptionRenew_PlanPricing_InvoiceCreation_AndLifecycle(t *testing.T) {
	fixedNow := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	router, store, apiKey, superToken, adminAToken, guruAToken, defaultPlanID := setupSubscriptionRouterFixture(t)
	schoolAID := store.schools[0].ID
	schoolBID := store.schools[1].ID

	// 1. Renew School A with default plan (Rp 400.000 x 1 year) -> unpaid invoice + grace_until = newExpiry + 30d
	wRenew1 := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"payment_method": "Transfer Bank BRI",
		"notes":          "Tagihan TA 2027/2028",
	})
	assert.Equal(t, http.StatusOK, wRenew1.Code, wRenew1.Body.String())

	var r1 struct {
		Data    models.School          `json:"data"`
		Invoice map[string]interface{} `json:"invoice"`
	}
	assert.NoError(t, json.Unmarshal(wRenew1.Body.Bytes(), &r1))
	expectedExpiry1 := time.Date(2028, 6, 30, 16, 59, 59, 0, time.UTC)
	expectedGrace1 := expectedExpiry1.AddDate(0, 0, 30)
	assert.Equal(t, models.SubscriptionStatusActive, r1.Data.SubscriptionStatus)
	assert.True(t, expectedExpiry1.Equal(r1.Data.SubscriptionExpiresAt))
	assert.NotNil(t, r1.Data.SubscriptionGraceUntil)
	assert.True(t, expectedGrace1.Equal(*r1.Data.SubscriptionGraceUntil))
	assert.Equal(t, "unpaid", r1.Invoice["status"])
	assert.Equal(t, float64(400000), r1.Invoice["amount_idr"])
	assert.Equal(t, float64(400000), r1.Invoice["price_idr_snapshot"])
	assert.Equal(t, "Empat Ratus Ribu Rupiah", r1.Invoice["terbilang"])
	assert.Equal(t, defaultPlanID, r1.Invoice["plan_id"])

	inv1ID := r1.Invoice["id"].(string)
	assert.Len(t, store.invoices, 1)
	assert.Equal(t, models.SubscriptionInvoiceStatusUnpaid, store.invoices[0].Status)
	assert.Equal(t, "subscription_renew", store.auditLogs[len(store.auditLogs)-1].Action)

	// 2. Second renewal same day with years=2 -> unique invoice number (-02), 800.000
	wRenew2 := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"years": 2,
	})
	assert.Equal(t, http.StatusOK, wRenew2.Code, wRenew2.Body.String())
	var r2 struct {
		Invoice map[string]interface{} `json:"invoice"`
	}
	assert.NoError(t, json.Unmarshal(wRenew2.Body.Bytes(), &r2))
	assert.Equal(t, float64(800000), r2.Invoice["amount_idr"])
	assert.True(t, strings.HasSuffix(r2.Invoice["invoice_number"].(string), "-02"))
	inv2ID := r2.Invoice["id"].(string)

	// 3. Renew School B with custom override amount and mark_paid=true
	wRenewB := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolBID+"/renew", apiKey, superToken, map[string]interface{}{
		"amount":         350000,
		"payment_method": "Tunai",
		"mark_paid":      true,
	})
	assert.Equal(t, http.StatusOK, wRenewB.Code, wRenewB.Body.String())
	var rB struct {
		Invoice map[string]interface{} `json:"invoice"`
	}
	assert.NoError(t, json.Unmarshal(wRenewB.Body.Bytes(), &rB))
	assert.Equal(t, "paid", rB.Invoice["status"])
	assert.Equal(t, float64(350000), rB.Invoice["amount_idr"])
	invBID := rB.Invoice["id"].(string)

	// 4. Mark inv1 as paid -> 200 + audit log
	wPaid := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv1ID+"/paid", apiKey, superToken, map[string]interface{}{
		"payment_method": "QRIS",
		"notes":          "Lunas via QRIS",
	})
	assert.Equal(t, http.StatusOK, wPaid.Code, wPaid.Body.String())
	assert.Contains(t, wPaid.Body.String(), `"status":"paid"`)
	assert.Contains(t, wPaid.Body.String(), `"paid_by":"superadmin"`)
	assert.Equal(t, "subscription_invoice_paid", store.auditLogs[len(store.auditLogs)-1].Action)

	// Double-paid -> 409 Conflict
	wDoublePaid := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv1ID+"/paid", apiKey, superToken, nil)
	assert.Equal(t, http.StatusConflict, wDoublePaid.Code)

	// Void already-paid invoice -> 409 Conflict
	wVoidPaid := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv1ID+"/void", apiKey, superToken, map[string]interface{}{
		"reason": "Salah klik",
	})
	assert.Equal(t, http.StatusConflict, wVoidPaid.Code)

	// 5. Void inv2 without reason -> 400 Bad Request
	wVoidNoReason := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv2ID+"/void", apiKey, superToken, map[string]interface{}{
		"reason": "   ",
	})
	assert.Equal(t, http.StatusBadRequest, wVoidNoReason.Code)

	// Void inv2 with reason -> 200 + audit log
	wVoidOK := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv2ID+"/void", apiKey, superToken, map[string]interface{}{
		"reason": "Duplikat penerbitan tagihan",
	})
	assert.Equal(t, http.StatusOK, wVoidOK.Code, wVoidOK.Body.String())
	assert.Contains(t, wVoidOK.Body.String(), `"status":"void"`)
	assert.Equal(t, "subscription_invoice_voided", store.auditLogs[len(store.auditLogs)-1].Action)

	// Mark voided invoice as paid -> 409 Conflict
	wPaidVoid := doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv2ID+"/paid", apiKey, superToken, nil)
	assert.Equal(t, http.StatusConflict, wPaidVoid.Code)

	// 6. Tenant isolation on GET /schools/:id/invoices & GET /subscription-invoices/:id/pdf (SEC-01 uniform 404)
	wAdminOwn := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolAID+"/invoices", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusOK, wAdminOwn.Code)
	var ownList struct {
		Data []models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wAdminOwn.Body.Bytes(), &ownList))
	assert.Len(t, ownList.Data, 2)

	wAdminForeign := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolBID+"/invoices", apiKey, adminAToken, nil)
	wAdminMissing := doSubReq(router, http.MethodGet, "/api/v1/schools/99999999-9999-9999-9999-999999999999/invoices", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusNotFound, wAdminForeign.Code)
	assert.Equal(t, http.StatusNotFound, wAdminMissing.Code)
	assert.Equal(t, wAdminMissing.Body.String(), wAdminForeign.Body.String(), "SEC-01: uniform 404 required")

	// Guru forbidden on invoice endpoints
	wGuruInv := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolAID+"/invoices", apiKey, guruAToken, nil)
	assert.Equal(t, http.StatusForbidden, wGuruInv.Code)
	wGuruPdf := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices/"+inv1ID+"/pdf", apiKey, guruAToken, nil)
	assert.Equal(t, http.StatusForbidden, wGuruPdf.Code)

	// Admin A can print own invoice PDF
	wAdminOwnPdf := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices/"+inv1ID+"/pdf", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusOK, wAdminOwnPdf.Code)
	assert.Equal(t, "application/pdf", wAdminOwnPdf.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(wAdminOwnPdf.Body.Bytes(), []byte("%PDF-")))

	// Admin A CANNOT print School B's invoice PDF -> uniform 404
	wAdminForeignPdf := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices/"+invBID+"/pdf", apiKey, adminAToken, nil)
	wAdminMissingPdf := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices/99999999-9999-9999-9999-999999999999/pdf", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusNotFound, wAdminForeignPdf.Code)
	assert.Equal(t, http.StatusNotFound, wAdminMissingPdf.Code)
	assert.Equal(t, wAdminMissingPdf.Body.String(), wAdminForeignPdf.Body.String(), "SEC-01: uniform 404 required")

	// 7. Super Admin cross-school recap with status filter
	wRecap := doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices?status=paid", apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, wRecap.Code)
	var recap struct {
		Data []models.SubscriptionInvoice `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRecap.Body.Bytes(), &recap))
	assert.Len(t, recap.Data, 2)
	assert.NotEmpty(t, recap.Data[0].SchoolName)

	// Admin forbidden on cross-school recap & paid/void endpoints
	assert.Equal(t, http.StatusForbidden, doSubReq(router, http.MethodGet, "/api/v1/subscription-invoices", apiKey, adminAToken, nil).Code)
	assert.Equal(t, http.StatusForbidden, doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv1ID+"/paid", apiKey, adminAToken, nil).Code)
	assert.Equal(t, http.StatusForbidden, doSubReq(router, http.MethodPut, "/api/v1/subscription-invoices/"+inv1ID+"/void", apiKey, adminAToken, map[string]string{"reason": "x"}).Code)
}

func TestSubscriptionStatusAutoSync_OnReadAndUpdateSchool(t *testing.T) {
	router, store, apiKey, superToken, adminAToken, _, _ := setupSubscriptionRouterFixture(t)
	schoolAID := store.schools[0].ID

	// Fast-forward to day 10 after expiry -> GET /schools/:id & GET /schools/profile auto-sync active -> grace
	expiryA := store.schools[0].SubscriptionExpiresAt
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return expiryA.AddDate(0, 0, 10) }
	defer func() { subscriptionNow = prevNow }()

	wProfile := doSubReq(router, http.MethodGet, "/api/v1/schools/profile", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusOK, wProfile.Code)
	assert.Contains(t, wProfile.Body.String(), `"subscription_status":"grace"`)
	assert.Equal(t, models.SubscriptionStatusGrace, store.schools[0].SubscriptionStatus, "DB status must be auto-synced to grace")

	// Fast-forward to day 35 after expiry -> GET /schools/:id auto-syncs grace -> expired
	subscriptionNow = func() time.Time { return expiryA.AddDate(0, 0, 35) }
	wGetSchool := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolAID, apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, wGetSchool.Code)
	assert.Contains(t, wGetSchool.Body.String(), `"subscription_status":"expired"`)
	assert.Equal(t, models.SubscriptionStatusExpired, store.schools[0].SubscriptionStatus, "DB status must be auto-synced to expired")

	// Super Admin updates subscription_expires_at via PUT /schools/:id without grace_until -> auto-recomputes grace_until = newExpiry + 30d
	newExp := time.Date(2029, 6, 30, 16, 59, 59, 0, time.UTC)
	wUpdate := doSubReq(router, http.MethodPut, "/api/v1/schools/"+schoolAID, apiKey, superToken, map[string]interface{}{
		"subscription_status":     "active",
		"subscription_expires_at": newExp,
	})
	assert.Equal(t, http.StatusOK, wUpdate.Code, wUpdate.Body.String())
	assert.NotNil(t, store.schools[0].SubscriptionGraceUntil)
	assert.True(t, newExp.AddDate(0, 0, 30).Equal(*store.schools[0].SubscriptionGraceUntil))
}

func TestSchoolProfileUpsert_IgnoresAllSubscriptionFields(t *testing.T) {
	router, store, apiKey, _, adminAToken, _, defaultPlanID := setupSubscriptionRouterFixture(t)

	// Set School A to active near-term expiry
	origExpiry := store.schools[0].SubscriptionExpiresAt
	origGrace := *store.schools[0].SubscriptionGraceUntil
	origStatus := store.schools[0].SubscriptionStatus
	origPlan := store.schools[0].SubscriptionPlan

	foreignPlanID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	w := doSubReq(router, http.MethodPut, "/api/v1/schools/profile", apiKey, adminAToken, map[string]interface{}{
		"school_name":              "TK Muslimat NU 01 Updated",
		"subscription_status":      "trial",
		"subscription_expires_at":  "2099-12-31T23:59:59Z",
		"subscription_grace_until": "2100-01-30T23:59:59Z",
		"subscription_plan":        "Hacked Free Plan",
		"subscription_plan_id":     foreignPlanID,
	})
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

	// Name updated, ALL subscription fields untouched!
	assert.Equal(t, "TK Muslimat NU 01 Updated", store.schools[0].Name)
	assert.Equal(t, origStatus, store.schools[0].SubscriptionStatus)
	assert.True(t, origExpiry.Equal(store.schools[0].SubscriptionExpiresAt))
	assert.NotNil(t, store.schools[0].SubscriptionGraceUntil)
	assert.True(t, origGrace.Equal(*store.schools[0].SubscriptionGraceUntil))
	assert.Equal(t, origPlan, store.schools[0].SubscriptionPlan)
	assert.NotNil(t, store.schools[0].SubscriptionPlanID)
	assert.Equal(t, defaultPlanID, *store.schools[0].SubscriptionPlanID)
}

func TestSubscriptionEdgeCases_CustomPlan_InactivePlan_LegacyPDFSnapshot_AndGetSchoolTenant(t *testing.T) {
	fixedNow := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return fixedNow }
	defer func() { subscriptionNow = prevNow }()

	router, store, apiKey, superToken, adminAToken, _, _ := setupSubscriptionRouterFixture(t)
	schoolAID := store.schools[0].ID
	schoolBID := store.schools[1].ID

	// Add an active 2-year bundle plan and an inactive plan
	bundleID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	inactiveID := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	store.plans = append(store.plans,
		models.SubscriptionPlan{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: bundleID},
			Code:           "paket_2tahun",
			Name:           "Paket Hemat 2 Tahun",
			DurationYears:  2,
			PriceIDR:       700000,
			IsActive:       true,
		},
		models.SubscriptionPlan{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: inactiveID},
			Code:           "paket_lama",
			Name:           "Paket Lama Nonaktif",
			DurationYears:  1,
			PriceIDR:       300000,
			IsActive:       false,
		},
	)

	// 1. Renew with inactive plan_id -> 422 Unprocessable Entity
	wInactive := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"plan_id": inactiveID,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wInactive.Code)
	assert.Empty(t, store.invoices)

	// 2. Renew with active 2-year bundle plan_id -> 700.000, +2 years, links plan_id
	wBundle := doSubReq(router, http.MethodPost, "/api/v1/schools/"+schoolAID+"/renew", apiKey, superToken, map[string]interface{}{
		"plan_id": bundleID,
	})
	assert.Equal(t, http.StatusOK, wBundle.Code, wBundle.Body.String())
	if assert.Len(t, store.invoices, 1) {
		assert.Equal(t, int64(700000), store.invoices[0].AmountIDR)
		assert.Equal(t, 2, store.invoices[0].YearsSnapshot)
		assert.Equal(t, "Paket Hemat 2 Tahun", store.invoices[0].PlanNameSnapshot)
	}
	if assert.NotNil(t, store.schools[0].SubscriptionPlanID) {
		assert.Equal(t, bundleID, *store.schools[0].SubscriptionPlanID)
	}

	// 3. Backward-compatible GET /schools/:id/invoice-pdf uses latest non-void invoice snapshot -> 200 PDF
	wLegacyPDF := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolAID+"/invoice-pdf", apiKey, superToken, nil)
	assert.Equal(t, http.StatusOK, wLegacyPDF.Code)
	assert.Equal(t, "application/pdf", wLegacyPDF.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(wLegacyPDF.Body.Bytes(), []byte("%PDF-")))

	// 4. GET /schools/:id tenant isolation -> admin A gets uniform 404 for school B vs missing UUID
	wOwn := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolAID, apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusOK, wOwn.Code)

	wForeign := doSubReq(router, http.MethodGet, "/api/v1/schools/"+schoolBID, apiKey, adminAToken, nil)
	wMissing := doSubReq(router, http.MethodGet, "/api/v1/schools/99999999-9999-9999-9999-999999999999", apiKey, adminAToken, nil)
	assert.Equal(t, http.StatusNotFound, wForeign.Code)
	assert.Equal(t, http.StatusNotFound, wMissing.Code)
	assert.Equal(t, wMissing.Body.String(), wForeign.Body.String())
}
