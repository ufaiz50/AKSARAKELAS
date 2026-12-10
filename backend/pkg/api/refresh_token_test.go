package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type fakeRefreshStore struct {
	mu            sync.Mutex
	txMu          sync.Mutex
	users         []models.User
	schools       []models.School
	refreshTokens []models.RefreshToken
	auditLogs     []models.AuditLog
}

func (s *fakeRefreshStore) cloneLocked() ([]models.User, []models.School, []models.RefreshToken, []models.AuditLog) {
	return append([]models.User(nil), s.users...),
		append([]models.School(nil), s.schools...),
		append([]models.RefreshToken(nil), s.refreshTokens...),
		append([]models.AuditLog(nil), s.auditLogs...)
}

type fakeRefreshWhere struct {
	query string
	args  []interface{}
}

type fakeRefreshDB struct {
	store  *fakeRefreshStore
	wheres []fakeRefreshWhere
	err    error
	inTx   bool
}

func newFakeRefreshDB(store *fakeRefreshStore) *fakeRefreshDB {
	return &fakeRefreshDB{store: store}
}

func (f *fakeRefreshDB) Offset(int) *gorm.DB                  { return &gorm.DB{} }
func (f *fakeRefreshDB) Limit(int) *gorm.DB                   { return &gorm.DB{} }
func (f *fakeRefreshDB) Find(interface{}, ...interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakeRefreshDB) Model(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakeRefreshDB) Order(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakeRefreshDB) Preload(string, ...interface{}) database.Database {
	return f
}
func (f *fakeRefreshDB) Error() error { return f.err }

func (f *fakeRefreshDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	next := make([]fakeRefreshWhere, len(f.wheres), len(f.wheres)+1)
	copy(next, f.wheres)
	next = append(next, fakeRefreshWhere{query: q, args: args})
	return &fakeRefreshDB{store: f.store, wheres: next, inTx: f.inTx}
}

func (f *fakeRefreshDB) Transaction(fn func(database.Database) error) error {
	f.store.txMu.Lock()
	defer f.store.txMu.Unlock()

	f.store.mu.Lock()
	uSnap, sSnap, rtSnap, alSnap := f.store.cloneLocked()
	f.store.mu.Unlock()

	tx := &fakeRefreshDB{store: f.store, inTx: true}
	if err := fn(tx); err != nil {
		f.store.mu.Lock()
		f.store.users = uSnap
		f.store.schools = sSnap
		f.store.refreshTokens = rtSnap
		f.store.auditLogs = alSnap
		f.store.mu.Unlock()
		return err
	}
	return nil
}

func (f *fakeRefreshDB) Create(value interface{}) *gorm.DB {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	switch v := value.(type) {
	case *models.RefreshToken:
		for _, existing := range f.store.refreshTokens {
			if existing.TokenHash == v.TokenHash {
				return &gorm.DB{Error: gorm.ErrDuplicatedKey}
			}
		}
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.refreshTokens = append(f.store.refreshTokens, *v)
	case *models.AuditLog:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.auditLogs = append(f.store.auditLogs, *v)
	case *models.User:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.users = append(f.store.users, *v)
	}
	return &gorm.DB{}
}

func matchRefreshUser(u models.User, wheres []fakeRefreshWhere) bool {
	for _, w := range wheres {
		switch strings.TrimSpace(w.query) {
		case "id = ?":
			if u.ID != w.args[0].(string) {
				return false
			}
		case "id = ? AND school_id = ?":
			if u.ID != w.args[0].(string) || u.SchoolID == nil || *u.SchoolID != w.args[1].(string) {
				return false
			}
		case "username = ?":
			if u.Username != w.args[0].(string) {
				return false
			}
		case "LOWER(username) = LOWER(?)":
			if !strings.EqualFold(u.Username, w.args[0].(string)) {
				return false
			}
		case "school_id = ?":
			if u.SchoolID == nil || *u.SchoolID != w.args[0].(string) {
				return false
			}
		case "school_id IS NULL":
			if u.SchoolID != nil {
				return false
			}
		}
	}
	return true
}

func matchRefreshTokenRow(rt models.RefreshToken, wheres []fakeRefreshWhere) bool {
	for _, w := range wheres {
		switch strings.TrimSpace(w.query) {
		case "token_hash = ?":
			if rt.TokenHash != w.args[0].(string) {
				return false
			}
		case "user_id = ? AND school_id = ? AND revoked_at IS NULL":
			if rt.UserID != w.args[0].(string) || rt.SchoolID == nil || *rt.SchoolID != w.args[1].(string) || rt.RevokedAt != nil {
				return false
			}
		case "user_id = ? AND school_id IS NULL AND revoked_at IS NULL":
			if rt.UserID != w.args[0].(string) || rt.SchoolID != nil || rt.RevokedAt != nil {
				return false
			}
		case "user_id = ? AND revoked_at IS NULL":
			if rt.UserID != w.args[0].(string) || rt.RevokedAt != nil {
				return false
			}
		case "family_id = ? AND revoked_at IS NULL":
			if rt.FamilyID != w.args[0].(string) || rt.RevokedAt != nil {
				return false
			}
		case "id = ? AND used_at IS NULL AND revoked_at IS NULL":
			if rt.ID != w.args[0].(string) || rt.UsedAt != nil || rt.RevokedAt != nil {
				return false
			}
		}
	}
	return true
}

func (f *fakeRefreshDB) First(dest interface{}, _ ...interface{}) database.Database {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	switch out := dest.(type) {
	case *models.User:
		for _, u := range f.store.users {
			if matchRefreshUser(u, f.wheres) {
				*out = u
				return &fakeRefreshDB{store: f.store}
			}
		}
	case *models.RefreshToken:
		for _, rt := range f.store.refreshTokens {
			if matchRefreshTokenRow(rt, f.wheres) {
				*out = rt
				return &fakeRefreshDB{store: f.store}
			}
		}
	case *models.School:
		for _, s := range f.store.schools {
			matched := true
			for _, w := range f.wheres {
				switch strings.TrimSpace(w.query) {
				case "id = ?":
					if s.ID != w.args[0].(string) {
						matched = false
					}
				case "principal_user_id = ?":
					if s.PrincipalUserID == nil || *s.PrincipalUserID != w.args[0].(string) {
						matched = false
					}
				}
			}
			if matched {
				*out = s
				return &fakeRefreshDB{store: f.store}
			}
		}
	}
	return &fakeRefreshDB{store: f.store, err: gorm.ErrRecordNotFound}
}

func (f *fakeRefreshDB) Updates(val interface{}) *gorm.DB {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	u, ok := val.(map[string]interface{})
	if !ok {
		return &gorm.DB{}
	}

	var affected int64
	if _, hasRevoked := u["revoked_at"]; hasRevoked {
		for i := range f.store.refreshTokens {
			if matchRefreshTokenRow(f.store.refreshTokens[i], f.wheres) {
				affected++
				if t, ok := u["revoked_at"].(time.Time); ok {
					tCopy := t
					f.store.refreshTokens[i].RevokedAt = &tCopy
				}
				if reason, ok := u["revoke_reason"].(string); ok {
					rCopy := reason
					f.store.refreshTokens[i].RevokeReason = &rCopy
				}
			}
		}
		return &gorm.DB{RowsAffected: affected}
	}
	if _, hasUsed := u["used_at"]; hasUsed {
		for i := range f.store.refreshTokens {
			if matchRefreshTokenRow(f.store.refreshTokens[i], f.wheres) {
				affected++
				if t, ok := u["used_at"].(time.Time); ok {
					tCopy := t
					f.store.refreshTokens[i].UsedAt = &tCopy
				}
				if rep, ok := u["replaced_by_id"].(string); ok {
					repCopy := rep
					f.store.refreshTokens[i].ReplacedByID = &repCopy
				}
			}
		}
		return &gorm.DB{RowsAffected: affected}
	}

	for i := range f.store.users {
		if matchRefreshUser(f.store.users[i], f.wheres) {
			affected++
			if v, ok := u["password"].(string); ok {
				f.store.users[i].Password = v
			}
			if v, ok := u["role"].(string); ok {
				f.store.users[i].Role = v
			}
			if v, ok := u["nama_lengkap"].(string); ok {
				f.store.users[i].NamaLengkap = v
			}
		}
	}
	return &gorm.DB{RowsAffected: affected}
}

func (f *fakeRefreshDB) Delete(val interface{}, _ ...interface{}) *gorm.DB {
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	if target, ok := val.(*models.User); ok {
		kept := make([]models.User, 0, len(f.store.users))
		var affected int64
		for _, u := range f.store.users {
			if u.ID == target.ID {
				affected++
				continue
			}
			kept = append(kept, u)
		}
		f.store.users = kept
		return &gorm.DB{RowsAffected: affected}
	}
	return &gorm.DB{}
}

func (f *fakeRefreshDB) PruneRefreshTokensBatch(ctx context.Context, cutoff time.Time, batchSize int) (int64, error) {
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	f.store.mu.Lock()
	defer f.store.mu.Unlock()

	kept := make([]models.RefreshToken, 0, len(f.store.refreshTokens))
	var deleted int64
	for _, rt := range f.store.refreshTokens {
		stale := (rt.RevokedAt != nil && rt.RevokedAt.Before(cutoff)) || rt.ExpiresAt.Before(cutoff)
		if stale && deleted < int64(batchSize) {
			deleted++
			continue
		}
		kept = append(kept, rt)
	}
	f.store.refreshTokens = kept
	return deleted, nil
}

func setupRefreshTestEnv(t *testing.T) (*fakeRefreshStore, *gin.Engine, models.User, models.User) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	origNow := refreshNow
	t.Cleanup(func() {
		auth.JwtKey = origKey
		refreshNow = origNow
	})
	auth.JwtKey = []byte("refresh-token-test-secret-32-chars!!")
	t.Setenv("API_SECRET_KEY", "test-api-key")

	schoolID := "11111111-1111-1111-1111-111111111111"
	hashedPwd, err := auth.HashPassword("Password123!")
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	userA := models.User{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"},
		Username:       "guru.satu",
		Password:       hashedPwd,
		Role:           "guru",
		SchoolID:       &schoolID,
		NamaLengkap:    "Guru Satu",
	}
	adminUser := models.User{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"},
		Username:       "admin.satu",
		Password:       hashedPwd,
		Role:           "admin",
		SchoolID:       &schoolID,
		NamaLengkap:    "Admin Satu",
	}

	store := &fakeRefreshStore{
		users: []models.User{userA, adminUser},
		schools: []models.School{
			{
				UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolID},
				Name:                  "TK Aktif",
				Code:                  "TKAKTIF",
				SubscriptionStatus:    models.SubscriptionStatusActive,
				SubscriptionExpiresAt: time.Now().Add(365 * 24 * time.Hour),
			},
		},
	}

	ctx := context.Background()
	router := NewRouter(zap.NewNop(), newFakeRefreshDB(store), &ctx)
	return store, router, userA, adminUser
}

func findCookie(cookies []*http.Cookie, name string) *http.Cookie {
	for _, ck := range cookies {
		if ck.Name == name {
			return ck
		}
	}
	return nil
}

type authRespPayload struct {
	Token            string    `json:"token"`
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	ExpiresIn        int       `json:"expires_in"`
	RememberMe       bool      `json:"remember_me"`
	ClientType       string    `json:"client_type"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
}

func TestRefreshToken_LoginPoliciesAndCookies(t *testing.T) {
	baseNow := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	t.Run("defaults_remember_me_true_and_web_7d_14d", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		refreshNow = func() time.Time { return baseNow }

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", "test-api-key")
		req.Header.Set("User-Agent", "Mozilla/5.0 Test")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var rawMap map[string]interface{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawMap))
		_, hasRefreshInJSON := rawMap["refresh_token"]
		assert.False(t, hasRefreshInJSON, "web login must omit refresh_token from JSON body")

		var body authRespPayload
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.NotEmpty(t, body.AccessToken)
		assert.Equal(t, body.AccessToken, body.Token)
		assert.Empty(t, body.RefreshToken)
		assert.Equal(t, 900, body.ExpiresIn)
		assert.True(t, body.RememberMe)
		assert.Equal(t, "web", body.ClientType)
		assert.Equal(t, baseNow.Add(7*24*time.Hour), body.RefreshExpiresAt.UTC())

		ck := findCookie(w.Result().Cookies(), "refresh_token")
		if !assert.NotNil(t, ck) {
			t.FailNow()
		}
		assert.True(t, strings.HasPrefix(ck.Value, auth.RefreshTokenPrefix))
		assert.True(t, ck.HttpOnly)
		assert.Equal(t, 7*86400, ck.MaxAge)

		if assert.Len(t, store.refreshTokens, 1) {
			row := store.refreshTokens[0]
			assert.Equal(t, auth.HashRefreshToken(ck.Value), row.TokenHash)
			assert.NotEqual(t, ck.Value, row.TokenHash)
			assert.True(t, row.RememberMe)
			assert.Equal(t, "web", row.ClientType)
			assert.Equal(t, baseNow.Add(7*24*time.Hour), row.ExpiresAt)
			assert.Equal(t, baseNow.Add(14*24*time.Hour), row.AbsoluteExpiresAt)
		}
	})

	t.Run("remember_me_false_web_24h_persistent_cookie_MaxAge_86400", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		refreshNow = func() time.Time { return baseNow }

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","remember_me":false,"client_type":"web"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		var rawMap map[string]interface{}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawMap))
		_, hasRefreshInJSON := rawMap["refresh_token"]
		assert.False(t, hasRefreshInJSON, "web login must omit refresh_token from JSON body")

		var body authRespPayload
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.False(t, body.RememberMe)
		assert.Equal(t, "web", body.ClientType)
		assert.Equal(t, baseNow.Add(24*time.Hour), body.RefreshExpiresAt.UTC())

		ck := findCookie(w.Result().Cookies(), "refresh_token")
		if assert.NotNil(t, ck) {
			assert.Equal(t, 86400, ck.MaxAge)
		}
		if assert.Len(t, store.refreshTokens, 1) {
			assert.Equal(t, baseNow.Add(24*time.Hour), store.refreshTokens[0].ExpiresAt)
			assert.Equal(t, baseNow.Add(24*time.Hour), store.refreshTokens[0].AbsoluteExpiresAt)
		}
	})

	t.Run("mobile_remember_me_true_7d_30d_and_returns_refresh_token_in_json_no_cookie", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		refreshNow = func() time.Time { return baseNow }

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","remember_me":true,"client_type":"mobile"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusOK, w.Code)
		var body authRespPayload
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		assert.Equal(t, "mobile", body.ClientType)
		assert.True(t, strings.HasPrefix(body.RefreshToken, auth.RefreshTokenPrefix))
		assert.Nil(t, findCookie(w.Result().Cookies(), "refresh_token"))
		if assert.Len(t, store.refreshTokens, 1) {
			assert.Equal(t, baseNow.Add(7*24*time.Hour), store.refreshTokens[0].ExpiresAt)
			assert.Equal(t, baseNow.Add(30*24*time.Hour), store.refreshTokens[0].AbsoluteExpiresAt)
		}
	})

	t.Run("invalid_client_type_returns_400", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","client_type":"desktop"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w, req)

		assert.Equal(t, http.StatusBadRequest, w.Code)
		assert.Empty(t, store.refreshTokens)
	})
}

func TestRefreshToken_Rotation_GraceWindow_And_ReuseDetection(t *testing.T) {
	baseNow := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	t.Run("sliding_rotation_capped_at_14d_web_and_cookie_omits_json_refresh_token", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		curNow := baseNow
		refreshNow = func() time.Time { return curNow }

		// Day 0 login (web -> token in Set-Cookie, omitted from JSON)
		wLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!"}`))
		reqLogin.Header.Set("Content-Type", "application/json")
		reqLogin.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wLogin, reqLogin)
		assert.Equal(t, http.StatusOK, wLogin.Code)
		ckLogin := findCookie(wLogin.Result().Cookies(), "refresh_token")
		if !assert.NotNil(t, ckLogin) {
			t.FailNow()
		}

		// Day 5 refresh via cookie only (no JSON body)
		curNow = baseNow.Add(5 * 24 * time.Hour)
		wRef1 := httptest.NewRecorder()
		reqRef1 := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", nil)
		reqRef1.Header.Set("X-API-Key", "test-api-key")
		reqRef1.AddCookie(&http.Cookie{Name: "refresh_token", Value: ckLogin.Value})
		router.ServeHTTP(wRef1, reqRef1)
		assert.Equal(t, http.StatusOK, wRef1.Code, wRef1.Body.String())

		var rawRef1 map[string]interface{}
		assert.NoError(t, json.Unmarshal(wRef1.Body.Bytes(), &rawRef1))
		_, hasRef1InJSON := rawRef1["refresh_token"]
		assert.False(t, hasRef1InJSON, "web refresh must omit refresh_token from JSON body")

		var ref1Body authRespPayload
		assert.NoError(t, json.Unmarshal(wRef1.Body.Bytes(), &ref1Body))
		assert.Equal(t, baseNow.Add(12*24*time.Hour), ref1Body.RefreshExpiresAt.UTC())
		ck1 := findCookie(wRef1.Result().Cookies(), "refresh_token")
		if !assert.NotNil(t, ck1) {
			t.FailNow()
		}
		assert.NotEqual(t, ckLogin.Value, ck1.Value)
		assert.Equal(t, 7*86400, ck1.MaxAge)

		// Day 10 refresh -> expires_at capped at Day 14 (4 days remaining); even if sent in body for web token, JSON still omits refresh_token
		curNow = baseNow.Add(10 * 24 * time.Hour)
		wRef2 := httptest.NewRecorder()
		reqRef2 := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+ck1.Value+`"}`))
		reqRef2.Header.Set("Content-Type", "application/json")
		reqRef2.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wRef2, reqRef2)
		assert.Equal(t, http.StatusOK, wRef2.Code)

		var rawRef2 map[string]interface{}
		assert.NoError(t, json.Unmarshal(wRef2.Body.Bytes(), &rawRef2))
		_, hasRef2InJSON := rawRef2["refresh_token"]
		assert.False(t, hasRef2InJSON, "web refresh must omit refresh_token from JSON body even when body token used")

		var ref2Body authRespPayload
		assert.NoError(t, json.Unmarshal(wRef2.Body.Bytes(), &ref2Body))
		assert.Equal(t, baseNow.Add(14*24*time.Hour), ref2Body.RefreshExpiresAt.UTC())
		ck2 := findCookie(wRef2.Result().Cookies(), "refresh_token")
		if !assert.NotNil(t, ck2) {
			t.FailNow()
		}
		assert.Equal(t, 4*86400, ck2.MaxAge)
		assert.Len(t, store.refreshTokens, 3)

		// Day 14 (exactly at absolute_expires_at -> !now.Before(abs)) -> 401 & cookie cleared
		curNow = baseNow.Add(14 * 24 * time.Hour)
		wExp := httptest.NewRecorder()
		reqExp := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", nil)
		reqExp.Header.Set("X-API-Key", "test-api-key")
		reqExp.AddCookie(&http.Cookie{Name: "refresh_token", Value: ck2.Value})
		router.ServeHTTP(wExp, reqExp)
		assert.Equal(t, http.StatusUnauthorized, wExp.Code)
		ckExp := findCookie(wExp.Result().Cookies(), "refresh_token")
		if assert.NotNil(t, ckExp) {
			assert.Equal(t, -1, ckExp.MaxAge)
		}
	})

	t.Run("mobile_refresh_returns_refresh_token_in_json_unless_sent_via_cookie", func(t *testing.T) {
		_, router, _, _ := setupRefreshTestEnv(t)
		curNow := baseNow
		refreshNow = func() time.Time { return curNow }

		wLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","client_type":"mobile"}`))
		reqLogin.Header.Set("Content-Type", "application/json")
		reqLogin.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wLogin, reqLogin)
		assert.Equal(t, http.StatusOK, wLogin.Code)
		var loginBody authRespPayload
		assert.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginBody))
		assert.True(t, strings.HasPrefix(loginBody.RefreshToken, auth.RefreshTokenPrefix))

		// Refresh via JSON body -> returns rotated refresh_token in JSON, no cookie
		curNow = baseNow.Add(24 * time.Hour)
		wRef := httptest.NewRecorder()
		reqRef := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
		reqRef.Header.Set("Content-Type", "application/json")
		reqRef.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wRef, reqRef)
		assert.Equal(t, http.StatusOK, wRef.Code)
		var refBody authRespPayload
		assert.NoError(t, json.Unmarshal(wRef.Body.Bytes(), &refBody))
		assert.True(t, strings.HasPrefix(refBody.RefreshToken, auth.RefreshTokenPrefix))
		assert.NotEqual(t, loginBody.RefreshToken, refBody.RefreshToken)
		assert.Nil(t, findCookie(wRef.Result().Cookies(), "refresh_token"))

		// If a mobile token is sent via cookie -> omit refresh_token from JSON
		curNow = baseNow.Add(48 * time.Hour)
		wCookie := httptest.NewRecorder()
		reqCookie := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", nil)
		reqCookie.Header.Set("X-API-Key", "test-api-key")
		reqCookie.AddCookie(&http.Cookie{Name: "refresh_token", Value: refBody.RefreshToken})
		router.ServeHTTP(wCookie, reqCookie)
		assert.Equal(t, http.StatusOK, wCookie.Code)
		var rawCookieMap map[string]interface{}
		assert.NoError(t, json.Unmarshal(wCookie.Body.Bytes(), &rawCookieMap))
		_, hasTok := rawCookieMap["refresh_token"]
		assert.False(t, hasTok)
	})

	t.Run("15s_grace_window_allows_retry_without_extending_used_at_and_blocks_after_15s", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)
		curNow := baseNow
		refreshNow = func() time.Time { return curNow }

		// Login (mobile so token is in JSON, or web via cookie — test mobile here to verify body flow as well)
		wLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","client_type":"mobile"}`))
		reqLogin.Header.Set("Content-Type", "application/json")
		reqLogin.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wLogin, reqLogin)
		var loginBody authRespPayload
		assert.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginBody))

		// First rotation at t=1m
		firstUseAt := baseNow.Add(1 * time.Minute)
		curNow = firstUseAt
		w1 := httptest.NewRecorder()
		r1 := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
		r1.Header.Set("Content-Type", "application/json")
		r1.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w1, r1)
		assert.Equal(t, http.StatusOK, w1.Code)
		var b1 authRespPayload
		assert.NoError(t, json.Unmarshal(w1.Body.Bytes(), &b1))

		// Replay same token at +10s (within 15s grace window)
		curNow = firstUseAt.Add(10 * time.Second)
		w2 := httptest.NewRecorder()
		r2 := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
		r2.Header.Set("Content-Type", "application/json")
		r2.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w2, r2)
		assert.Equal(t, http.StatusOK, w2.Code)
		var b2 authRespPayload
		assert.NoError(t, json.Unmarshal(w2.Body.Bytes(), &b2))
		assert.NotEqual(t, b1.RefreshToken, b2.RefreshToken)

		// Original parent used_at MUST still equal firstUseAt (NOT extended to +10s)
		if assert.NotNil(t, store.refreshTokens[0].UsedAt) {
			assert.Equal(t, firstUseAt, *store.refreshTokens[0].UsedAt)
		}

		// Replay at +15s exact boundary -> still allowed
		curNow = firstUseAt.Add(15 * time.Second)
		w3 := httptest.NewRecorder()
		r3 := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
		r3.Header.Set("Content-Type", "application/json")
		r3.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(w3, r3)
		assert.Equal(t, http.StatusOK, w3.Code)

		// Replay at +15s + 1ms -> reuse detected -> 401 + entire family revoked + audit log
		curNow = firstUseAt.Add(15*time.Second + time.Millisecond)
		wReuse := httptest.NewRecorder()
		rReuse := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
		rReuse.Header.Set("Content-Type", "application/json")
		rReuse.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wReuse, rReuse)
		assert.Equal(t, http.StatusUnauthorized, wReuse.Code)

		ck := findCookie(wReuse.Result().Cookies(), "refresh_token")
		if assert.NotNil(t, ck) {
			assert.Equal(t, -1, ck.MaxAge)
		}

		for _, rt := range store.refreshTokens {
			assert.NotNil(t, rt.RevokedAt)
			if assert.NotNil(t, rt.RevokeReason) {
				assert.Equal(t, models.RefreshRevokeReuseDetected, *rt.RevokeReason)
			}
		}

		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "refresh_token_reuse_detected", store.auditLogs[0].Action)
			assert.NotContains(t, store.auditLogs[0].AfterJSON, loginBody.RefreshToken)
		}

		// Valid child token b1 from same family must now fail with 401
		wChild := httptest.NewRecorder()
		rChild := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+b1.RefreshToken+`"}`))
		rChild.Header.Set("Content-Type", "application/json")
		rChild.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wChild, rChild)
		assert.Equal(t, http.StatusUnauthorized, wChild.Code)
	})
}

func TestRefreshToken_ConcurrentRefreshGraceWindow(t *testing.T) {
	store, router, _, _ := setupRefreshTestEnv(t)
	fixedNow := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	refreshNow = func() time.Time { return fixedNow }

	wLogin := httptest.NewRecorder()
	reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!","client_type":"mobile"}`))
	reqLogin.Header.Set("Content-Type", "application/json")
	reqLogin.Header.Set("X-API-Key", "test-api-key")
	router.ServeHTTP(wLogin, reqLogin)
	var loginBody authRespPayload
	assert.NoError(t, json.Unmarshal(wLogin.Body.Bytes(), &loginBody))

	const workers = 10
	var wg sync.WaitGroup
	wg.Add(workers)
	codes := make([]int, workers)
	tokens := make([]string, workers)

	for i := 0; i < workers; i++ {
		go func(idx int) {
			defer wg.Done()
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/refresh", strings.NewReader(`{"refresh_token":"`+loginBody.RefreshToken+`"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-API-Key", "test-api-key")
			router.ServeHTTP(w, req)
			codes[idx] = w.Code
			var resp authRespPayload
			_ = json.Unmarshal(w.Body.Bytes(), &resp)
			tokens[idx] = resp.RefreshToken
		}(i)
	}
	wg.Wait()

	seen := make(map[string]struct{})
	for i := 0; i < workers; i++ {
		assert.Equal(t, http.StatusOK, codes[i])
		assert.True(t, strings.HasPrefix(tokens[i], auth.RefreshTokenPrefix))
		_, dup := seen[tokens[i]]
		assert.False(t, dup)
		seen[tokens[i]] = struct{}{}
	}
	// 1 root + 10 rotated children
	assert.Len(t, store.refreshTokens, 1+workers)
	assert.NotNil(t, store.refreshTokens[0].UsedAt)
}

func TestRefreshToken_Logout_LogoutAll_And_RevocationTriggers(t *testing.T) {
	t.Run("logout_revokes_family_and_is_idempotent", func(t *testing.T) {
		store, router, _, _ := setupRefreshTestEnv(t)

		wLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!"}`))
		reqLogin.Header.Set("Content-Type", "application/json")
		reqLogin.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wLogin, reqLogin)
		ckLogin := findCookie(wLogin.Result().Cookies(), "refresh_token")
		if !assert.NotNil(t, ckLogin) {
			t.FailNow()
		}

		wOut := httptest.NewRecorder()
		reqOut := httptest.NewRequest(http.MethodPost, "/api/v1/logout", nil)
		reqOut.Header.Set("X-API-Key", "test-api-key")
		reqOut.AddCookie(&http.Cookie{Name: "refresh_token", Value: ckLogin.Value})
		router.ServeHTTP(wOut, reqOut)
		assert.Equal(t, http.StatusOK, wOut.Code)
		ck := findCookie(wOut.Result().Cookies(), "refresh_token")
		if assert.NotNil(t, ck) {
			assert.Equal(t, -1, ck.MaxAge)
		}
		assert.NotNil(t, store.refreshTokens[0].RevokedAt)
		assert.Equal(t, models.RefreshRevokeLogout, *store.refreshTokens[0].RevokeReason)

		// Second logout with no body is idempotent 200
		wOut2 := httptest.NewRecorder()
		reqOut2 := httptest.NewRequest(http.MethodPost, "/api/v1/logout", nil)
		reqOut2.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wOut2, reqOut2)
		assert.Equal(t, http.StatusOK, wOut2.Code)
	})

	t.Run("logout_all_revokes_only_caller_tokens_and_blocks_impersonation", func(t *testing.T) {
		store, router, userA, adminUser := setupRefreshTestEnv(t)

		// Login userA twice (2 families) and adminUser once
		for _, uname := range []string{"guru.satu", "guru.satu", "admin.satu"} {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"`+uname+`","password":"Password123!"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-API-Key", "test-api-key")
			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusOK, w.Code)
		}

		// Impersonated caller gets 403
		impTok, err := auth.GenerateImpersonatedAccessToken(userA.Username, userA.Role, userA.SchoolID, adminUser.Username)
		assert.NoError(t, err)
		wImp := httptest.NewRecorder()
		reqImp := httptest.NewRequest(http.MethodPost, "/api/v1/logout-all", nil)
		reqImp.Header.Set("X-API-Key", "test-api-key")
		reqImp.Header.Set("Authorization", "Bearer "+impTok)
		router.ServeHTTP(wImp, reqImp)
		assert.Equal(t, http.StatusForbidden, wImp.Code)

		// Normal caller succeeds and revokes only userA's 2 tokens
		tok, err := auth.GenerateAccessToken(userA.Username, userA.Role, userA.SchoolID)
		assert.NoError(t, err)
		wAll := httptest.NewRecorder()
		reqAll := httptest.NewRequest(http.MethodPost, "/api/v1/logout-all", nil)
		reqAll.Header.Set("X-API-Key", "test-api-key")
		reqAll.Header.Set("Authorization", "Bearer "+tok)
		router.ServeHTTP(wAll, reqAll)
		assert.Equal(t, http.StatusOK, wAll.Code, wAll.Body.String())
		assert.Contains(t, wAll.Body.String(), `"revoked_count":2`)

		assert.NotNil(t, store.refreshTokens[0].RevokedAt)
		assert.NotNil(t, store.refreshTokens[1].RevokedAt)
		assert.Nil(t, store.refreshTokens[2].RevokedAt) // admin token untouched
		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "user_logout_all", store.auditLogs[0].Action)
		}
	})

	t.Run("update_me_password_change_revokes_tokens_and_audits", func(t *testing.T) {
		store, router, userA, _ := setupRefreshTestEnv(t)

		wLogin := httptest.NewRecorder()
		reqLogin := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!"}`))
		reqLogin.Header.Set("Content-Type", "application/json")
		reqLogin.Header.Set("X-API-Key", "test-api-key")
		router.ServeHTTP(wLogin, reqLogin)
		assert.Equal(t, http.StatusOK, wLogin.Code)

		tok, _ := auth.GenerateAccessToken(userA.Username, userA.Role, userA.SchoolID)
		wUpd := httptest.NewRecorder()
		reqUpd := httptest.NewRequest(http.MethodPut, "/api/v1/me", strings.NewReader(`{"current_password":"Password123!","new_password":"NewPassword456!"}`))
		reqUpd.Header.Set("Content-Type", "application/json")
		reqUpd.Header.Set("X-API-Key", "test-api-key")
		reqUpd.Header.Set("Authorization", "Bearer "+tok)
		router.ServeHTTP(wUpd, reqUpd)
		assert.Equal(t, http.StatusOK, wUpd.Code, wUpd.Body.String())

		assert.NotNil(t, store.refreshTokens[0].RevokedAt)
		assert.Equal(t, models.RefreshRevokePasswordChanged, *store.refreshTokens[0].RevokeReason)
		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "password_changed", store.auditLogs[0].Action)
		}
	})

	t.Run("update_teacher_password_reset_and_role_change_and_delete_revoke_tokens", func(t *testing.T) {
		store, router, userA, adminUser := setupRefreshTestEnv(t)

		loginGuru := func() {
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/api/v1/login", strings.NewReader(`{"username":"guru.satu","password":"Password123!"}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-API-Key", "test-api-key")
			router.ServeHTTP(w, req)
			assert.Equal(t, http.StatusOK, w.Code)
		}
		loginGuru()

		adminTok, _ := auth.GenerateAccessToken(adminUser.Username, adminUser.Role, adminUser.SchoolID)

		// 1. Admin resets teacher password -> revoked with admin_password_reset
		wReset := httptest.NewRecorder()
		reqReset := httptest.NewRequest(http.MethodPut, "/api/v1/teachers/"+userA.ID, strings.NewReader(`{"nama_lengkap":"Guru Satu","new_password":"Password123!"}`))
		reqReset.Header.Set("Content-Type", "application/json")
		reqReset.Header.Set("X-API-Key", "test-api-key")
		reqReset.Header.Set("Authorization", "Bearer "+adminTok)
		router.ServeHTTP(wReset, reqReset)
		assert.Equal(t, http.StatusOK, wReset.Code, wReset.Body.String())
		assert.NotNil(t, store.refreshTokens[0].RevokedAt)
		assert.Equal(t, models.RefreshRevokeAdminReset, *store.refreshTokens[0].RevokeReason)

		// 2. Login again, then change role guru -> wali_kelas -> revoked with role_changed
		loginGuru()
		wRole := httptest.NewRecorder()
		reqRole := httptest.NewRequest(http.MethodPut, "/api/v1/teachers/"+userA.ID, strings.NewReader(`{"nama_lengkap":"Guru Satu","role":"wali_kelas"}`))
		reqRole.Header.Set("Content-Type", "application/json")
		reqRole.Header.Set("X-API-Key", "test-api-key")
		reqRole.Header.Set("Authorization", "Bearer "+adminTok)
		router.ServeHTTP(wRole, reqRole)
		assert.Equal(t, http.StatusOK, wRole.Code)
		assert.NotNil(t, store.refreshTokens[1].RevokedAt)
		assert.Equal(t, models.RefreshRevokeRoleChanged, *store.refreshTokens[1].RevokeReason)

		// 3. School admin deletes teacher -> revokes tokens with user_deleted + audit + deletes user
		store.users[0].Role = "guru_mapel"
		loginGuru()
		wDel := httptest.NewRecorder()
		reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/teachers/"+userA.ID, nil)
		reqDel.Header.Set("X-API-Key", "test-api-key")
		reqDel.Header.Set("Authorization", "Bearer "+adminTok)
		router.ServeHTTP(wDel, reqDel)
		assert.Equal(t, http.StatusOK, wDel.Code)
		assert.NotNil(t, store.refreshTokens[2].RevokedAt)
		assert.Equal(t, models.RefreshRevokeUserDeleted, *store.refreshTokens[2].RevokeReason)
		assert.Len(t, store.users, 1)
	})

	t.Run("impersonate_teacher_issues_only_jwt_no_refresh_token_no_cookie", func(t *testing.T) {
		store, router, userA, adminUser := setupRefreshTestEnv(t)
		adminTok, _ := auth.GenerateAccessToken(adminUser.Username, adminUser.Role, adminUser.SchoolID)

		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/teachers/"+userA.ID+"/impersonate", nil)
		req.Header.Set("X-API-Key", "test-api-key")
		req.Header.Set("Authorization", "Bearer "+adminTok)
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.NotContains(t, w.Body.String(), `"refresh_token"`)
		assert.Nil(t, findCookie(w.Result().Cookies(), "refresh_token"))
		assert.Empty(t, store.refreshTokens)
	})
}

func TestRefreshTokenPruner_BatchedAndGracefulStop(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	store := &fakeRefreshStore{}

	revokedOld := now.Add(-8 * 24 * time.Hour)
	revokedRecent := now.Add(-2 * 24 * time.Hour)

	// 2500 stale rows (expired > 7d ago or revoked > 7d ago)
	for i := 0; i < 1500; i++ {
		store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			TokenHash:      uuid.NewString(),
			ExpiresAt:      now.Add(-8 * 24 * time.Hour),
		})
	}
	for i := 0; i < 1000; i++ {
		rAt := revokedOld
		store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
			TokenHash:      uuid.NewString(),
			ExpiresAt:      now.Add(24 * time.Hour),
			RevokedAt:      &rAt,
		})
	}
	// Rows that MUST be preserved:
	// 1) Active used parent token (expires_at within 7d)
	usedAt := now.Add(-1 * time.Hour)
	store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "keep-active-parent"},
		TokenHash:      "keep1",
		ExpiresAt:      now.Add(6 * 24 * time.Hour),
		UsedAt:         &usedAt,
	})
	// 2) Recently expired (< 7d) token
	store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "keep-recent-expired"},
		TokenHash:      "keep2",
		ExpiresAt:      now.Add(-3 * 24 * time.Hour),
	})
	// 3) Recently revoked (< 7d) token
	store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "keep-recent-revoked"},
		TokenHash:      "keep3",
		ExpiresAt:      now.Add(3 * 24 * time.Hour),
		RevokedAt:      &revokedRecent,
	})

	db := newFakeRefreshDB(store)
	deleted, err := PruneExpiredRefreshTokensOnce(context.Background(), db, now, RefreshTokenPruneBatchSize)
	assert.NoError(t, err)
	assert.Equal(t, int64(2500), deleted)
	assert.Len(t, store.refreshTokens, 3)

	// Env interval override check
	t.Setenv("REFRESH_TOKEN_PRUNE_INTERVAL", "2h")
	assert.Equal(t, 2*time.Hour, PruneIntervalFromEnv())
	t.Setenv("REFRESH_TOKEN_PRUNE_INTERVAL", "invalid")
	assert.Equal(t, RefreshTokenPruneInterval, PruneIntervalFromEnv())

	// Background pruner starts and stops cleanly via WaitGroup
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	startRefreshTokenPrunerWithTiming(ctx, db, zap.NewNop(), &wg, 5*time.Millisecond, 50*time.Millisecond)
	time.Sleep(25 * time.Millisecond)
	cancel()

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("pruner goroutine did not stop cleanly after context cancellation")
	}
}

func TestRefreshToken_PostgresDryRun_SQLAndForUpdateLocking(t *testing.T) {
	gdb := openRealPostgresDryRunGorm(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

	var target models.RefreshToken
	resLock := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("token_hash = ?", strings.Repeat("a", 64)).First(&target)
	assert.NoError(t, resLock.Error)
	assert.Contains(t, resLock.Statement.SQL.String(), `FROM "refresh_tokens"`)
	assert.Contains(t, resLock.Statement.SQL.String(), `FOR UPDATE`)

	resRevokeUser, err := revokeUserRefreshTokens(gdb, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", ptr("11111111-1111-1111-1111-111111111111"), models.RefreshRevokeLogoutAll, now)
	assert.NoError(t, err)
	assert.Equal(t, int64(0), resRevokeUser)

	resRevokeSuperAdmin, err := revokeUserRefreshTokens(gdb, "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", nil, models.RefreshRevokeLogoutAll, now)
	assert.NoError(t, err)
	assert.Equal(t, int64(0), resRevokeSuperAdmin)

	resRevokeUserDirect := updateModelWhere(
		gdb,
		&models.RefreshToken{},
		"user_id = ? AND school_id = ? AND revoked_at IS NULL",
		[]interface{}{"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", "11111111-1111-1111-1111-111111111111"},
		map[string]interface{}{"revoked_at": now, "revoke_reason": models.RefreshRevokeLogoutAll, "updated_at": now},
	)
	assert.NoError(t, resRevokeUserDirect.Error)
	assert.Contains(t, resRevokeUserDirect.Statement.SQL.String(), `UPDATE "refresh_tokens" SET`)
	assert.Contains(t, resRevokeUserDirect.Statement.SQL.String(), `school_id =`)

	resRevokeFamily := updateModelWhere(
		gdb,
		&models.RefreshToken{},
		"family_id = ? AND revoked_at IS NULL",
		[]interface{}{"ffffffff-ffff-ffff-ffff-ffffffffffff"},
		map[string]interface{}{"revoked_at": now, "revoke_reason": models.RefreshRevokeReuseDetected, "updated_at": now},
	)
	assert.NoError(t, resRevokeFamily.Error)
	assert.Contains(t, resRevokeFamily.Statement.SQL.String(), `UPDATE "refresh_tokens" SET`)

	resPrune := gdb.DB.Exec(
		`DELETE FROM refresh_tokens WHERE id IN (SELECT id FROM refresh_tokens WHERE (revoked_at IS NOT NULL AND revoked_at < ?) OR (expires_at < ?) LIMIT ?)`,
		now.Add(-7*24*time.Hour), now.Add(-7*24*time.Hour), RefreshTokenPruneBatchSize,
	)
	assert.NoError(t, resPrune.Error)
	assert.Contains(t, resPrune.Statement.SQL.String(), `DELETE FROM refresh_tokens`)
}

func TestRefreshToken_MultiTenantSameUsernameIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() { auth.JwtKey = origKey })
	auth.JwtKey = []byte("multi-tenant-refresh-secret-32-chars")
	t.Setenv("API_SECRET_KEY", "test-api-key")

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	userAID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaa1"
	userBID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbb2"
	pwdA, err := auth.HashPassword("PasswordA123!")
	assert.NoError(t, err)
	pwdB, err := auth.HashPassword("PasswordB123!")
	assert.NoError(t, err)

	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	store := &fakeRefreshStore{
		users: []models.User{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: userAID},
				Username:       "budi",
				Password:       pwdA,
				Role:           "guru",
				SchoolID:       &schoolA,
				NamaLengkap:    "Budi Sekolah A",
			},
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: userBID},
				Username:       "budi",
				Password:       pwdB,
				Role:           "guru",
				SchoolID:       &schoolB,
				NamaLengkap:    "Budi Sekolah B",
			},
		},
		refreshTokens: []models.RefreshToken{
			{
				UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: "rt-a"},
				UserID:            userAID,
				SchoolID:          &schoolA,
				FamilyID:          "fam-a",
				TokenHash:         auth.HashRefreshToken("ert_token_a"),
				ClientType:        "mobile",
				RememberMe:        true,
				ExpiresAt:         now.Add(7 * 24 * time.Hour),
				AbsoluteExpiresAt: now.Add(30 * 24 * time.Hour),
			},
			{
				UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: "rt-b"},
				UserID:            userBID,
				SchoolID:          &schoolB,
				FamilyID:          "fam-b",
				TokenHash:         auth.HashRefreshToken("ert_token_b"),
				ClientType:        "mobile",
				RememberMe:        true,
				ExpiresAt:         now.Add(7 * 24 * time.Hour),
				AbsoluteExpiresAt: now.Add(30 * 24 * time.Hour),
			},
		},
	}

	ctx := context.Background()
	router := NewRouter(zap.NewNop(), newFakeRefreshDB(store), &ctx)

	// Token for "budi" in School B
	tokB, err := auth.GenerateAccessToken("budi", "guru", &schoolB)
	assert.NoError(t, err)

	// 1. GET /me for School B returns Budi Sekolah B (not School A)
	wMe := httptest.NewRecorder()
	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqMe.Header.Set("X-API-Key", "test-api-key")
	reqMe.Header.Set("Authorization", "Bearer "+tokB)
	router.ServeHTTP(wMe, reqMe)
	assert.Equal(t, http.StatusOK, wMe.Code)
	assert.Contains(t, wMe.Body.String(), "Budi Sekolah B")
	assert.NotContains(t, wMe.Body.String(), "Budi Sekolah A")

	// 2. PUT /me password change for School B only updates School B's user and only revokes rt-b
	wUpd := httptest.NewRecorder()
	reqUpd := httptest.NewRequest(http.MethodPut, "/api/v1/me", strings.NewReader(`{"current_password":"PasswordB123!","new_password":"NewPasswordB456!"}`))
	reqUpd.Header.Set("Content-Type", "application/json")
	reqUpd.Header.Set("X-API-Key", "test-api-key")
	reqUpd.Header.Set("Authorization", "Bearer "+tokB)
	router.ServeHTTP(wUpd, reqUpd)
	assert.Equal(t, http.StatusOK, wUpd.Code, wUpd.Body.String())
	assert.Nil(t, store.refreshTokens[0].RevokedAt, "School A token must NOT be revoked by School B /me")
	assert.NotNil(t, store.refreshTokens[1].RevokedAt, "School B token MUST be revoked by School B /me")
	assert.Equal(t, pwdA, store.users[0].Password, "School A user password must remain unchanged")

	// 3. POST /logout-all for School A only revokes rt-a (rt-b already revoked, add a fresh active rt-b2 to verify)
	store.refreshTokens = append(store.refreshTokens, models.RefreshToken{
		UUIDPrimaryKey:    models.UUIDPrimaryKey{ID: "rt-b2"},
		UserID:            userBID,
		SchoolID:          &schoolB,
		FamilyID:          "fam-b2",
		TokenHash:         auth.HashRefreshToken("ert_token_b2"),
		ClientType:        "mobile",
		RememberMe:        true,
		ExpiresAt:         now.Add(7 * 24 * time.Hour),
		AbsoluteExpiresAt: now.Add(30 * 24 * time.Hour),
	})
	tokA, err := auth.GenerateAccessToken("budi", "guru", &schoolA)
	assert.NoError(t, err)
	wAllA := httptest.NewRecorder()
	reqAllA := httptest.NewRequest(http.MethodPost, "/api/v1/logout-all", nil)
	reqAllA.Header.Set("X-API-Key", "test-api-key")
	reqAllA.Header.Set("Authorization", "Bearer "+tokA)
	router.ServeHTTP(wAllA, reqAllA)
	assert.Equal(t, http.StatusOK, wAllA.Code, wAllA.Body.String())
	assert.Contains(t, wAllA.Body.String(), `"revoked_count":1`)
	assert.NotNil(t, store.refreshTokens[0].RevokedAt)
	assert.Nil(t, store.refreshTokens[2].RevokedAt, "School B active token must remain untouched by School A /logout-all")
}
