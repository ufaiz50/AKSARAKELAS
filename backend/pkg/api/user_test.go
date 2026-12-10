package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func execRegister(
	t *testing.T,
	store *fakeUserStore,
	callerUsername string,
	callerRole string,
	callerSchool *string,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	ctx := context.Background()
	repo := NewUserRepository(newFakeUserDB(store), &ctx)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/v1/teachers", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("username", callerUsername)
	c.Set("role", callerRole)
	c.Set("school_id", callerSchool)

	repo.RegisterHandler(c)
	return w
}

func TestRegisterHandler_AdminAutoGeneratesAndPersistsProfile(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	store := &fakeUserStore{}

	// Admin attempting to create super_admin or admin MUST be rejected with 403 Forbidden.
	for _, escalatedRole := range []string{"super_admin", "admin"} {
		wEsc := execRegister(t, store, "admin.sdnceria01", "admin", &schoolA, `{
			"password": "SecretPassword123!",
			"nama_lengkap": "Escalated User",
			"role": "`+escalatedRole+`"
		}`)
		assert.Equal(t, http.StatusForbidden, wEsc.Code, "admin must not create %s", escalatedRole)
	}

	// Admin attempts to supply custom username and another school_id (role omitted -> defaults to guru_mapel).
	body := `{
		"username": "hijacked.name",
		"password": "SecretPassword123!",
		"nama_lengkap": "Hj. Siti Muslikhah, S.Pd.I",
		"email": "siti@tknu.sch.id",
		"nip": "198501012010012001",
		"no_hp": "081234567890",
		"school_id": "` + schoolB + `"
	}`

	w := execRegister(t, store, "admin.sdnceria01", "admin", &schoolA, body)
	if !assert.Equal(t, http.StatusCreated, w.Code) {
		t.FailNow()
	}

	// Response must not leak password or bcrypt hash.
	rawResp := w.Body.String()
	assert.NotContains(t, rawResp, "SecretPassword123!")
	assert.NotContains(t, rawResp, "$2a$")

	var resp struct {
		Message string `json:"message"`
		Data    struct {
			ID          string  `json:"id"`
			Username    string  `json:"username"`
			NamaLengkap string  `json:"nama_lengkap"`
			Role        string  `json:"role"`
			SchoolID    *string `json:"school_id"`
			Email       string  `json:"email"`
			NIP         string  `json:"nip"`
			NoHP        string  `json:"no_hp"`
		} `json:"data"`
	}
	if !assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)) {
		t.FailNow()
	}
	assert.Equal(t, "Registration successful", resp.Message)
	assert.NotEmpty(t, resp.Data.ID)
	assert.Equal(t, "siti.muslikhah", resp.Data.Username)
	assert.Equal(t, "Hj. Siti Muslikhah, S.Pd.I", resp.Data.NamaLengkap)
	assert.Equal(t, "guru_mapel", resp.Data.Role)
	if !assert.NotNil(t, resp.Data.SchoolID) {
		t.FailNow()
	}
	assert.Equal(t, schoolA, *resp.Data.SchoolID)
	assert.Equal(t, "siti@tknu.sch.id", resp.Data.Email)
	assert.Equal(t, "198501012010012001", resp.Data.NIP)
	assert.Equal(t, "081234567890", resp.Data.NoHP)

	// Persisted user matches.
	if !assert.Len(t, store.users, 1) {
		t.FailNow()
	}
	assert.Equal(t, "siti.muslikhah", store.users[0].Username)
	assert.Equal(t, "siti@tknu.sch.id", store.users[0].Email)
	assert.Equal(t, "198501012010012001", store.users[0].NIP)
	assert.Equal(t, "081234567890", store.users[0].NoHP)
	assert.Equal(t, "guru_mapel", store.users[0].Role)

	// Audit log written without password.
	if !assert.Len(t, store.auditLogs, 1) {
		t.FailNow()
	}
	audit := store.auditLogs[0]
	assert.Equal(t, "user_created", audit.Action)
	assert.Equal(t, "user", audit.EntityType)
	assert.Equal(t, resp.Data.ID, audit.EntityID)
	assert.Equal(t, "admin.sdnceria01", audit.Actor)
	if !assert.NotNil(t, audit.SchoolID) {
		t.FailNow()
	}
	assert.Equal(t, schoolA, *audit.SchoolID)
	assert.Contains(t, audit.AfterJSON, `"username":"siti.muslikhah"`)
	assert.Contains(t, audit.AfterJSON, `"email":"siti@tknu.sch.id"`)
	assert.NotContains(t, audit.AfterJSON, "password")
	assert.NotContains(t, audit.AfterJSON, "SecretPassword123!")
	assert.NotContains(t, audit.AfterJSON, "$2a$")
}

func TestRegisterHandler_AdminCrossSchoolCollisionSilentSuffix(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	store := &fakeUserStore{
		users: []models.User{
			{Username: "siti.aminah", SchoolID: &schoolB},
		},
	}

	body := `{
		"password": "Password123",
		"nama_lengkap": "Siti Aminah, S.Pd"
	}`

	w := execRegister(t, store, "admin.a", "admin", &schoolA, body)
	if !assert.Equal(t, http.StatusCreated, w.Code) {
		t.FailNow()
	}
	assert.Contains(t, w.Body.String(), `"username":"siti.aminah2"`)
}

func TestRegisterHandler_AdminInvalidFullNameRejected(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	store := &fakeUserStore{}

	w := execRegister(t, store, "admin.a", "admin", &schoolA, `{"password":"Password123","nama_lengkap":"Hj., S.Pd"}`)
	assert.Equal(t, http.StatusBadRequest, w.Code)
	assert.Contains(t, w.Body.String(), ErrInvalidFullNameForUsername.Error())
	assert.Empty(t, store.users)
	assert.Empty(t, store.auditLogs)
}

func TestRegisterHandler_ConcurrentUniqueCollisionRetries(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	store := &fakeUserStore{
		// Simulate two concurrent unique-constraint insert races before succeeding.
		failCreateErrors: []error{
			fmt.Errorf("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)"),
			fmt.Errorf("ERROR: duplicate key value violates unique constraint (SQLSTATE 23505)"),
		},
	}

	w := execRegister(t, store, "admin.a", "admin", &schoolA, `{
		"password": "Password123",
		"nama_lengkap": "Siti Nur Aminah"
	}`)
	if !assert.Equal(t, http.StatusCreated, w.Code) {
		t.FailNow()
	}
	// Attempt 1 tried siti.aminah (race), Attempt 2 tried siti.nur.aminah (race), Attempt 3 succeeded with siti.aminah2.
	assert.Contains(t, w.Body.String(), `"username":"siti.aminah2"`)
	if !assert.Len(t, store.users, 1) {
		t.FailNow()
	}
	assert.Equal(t, "siti.aminah2", store.users[0].Username)
}

func TestRegisterHandler_SuperAdminCustomAndAutoUsername(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"

	t.Run("custom_username_normalized_and_saved", func(t *testing.T) {
		store := &fakeUserStore{}
		body := `{
			"username": "  Admin.SMPN03  ",
			"password": "Password123",
			"nama_lengkap": "Admin Sekolah 03",
			"role": "admin",
			"school_id": "` + schoolA + `",
			"email": "admin03@sekolah.sch.id"
		}`
		w := execRegister(t, store, "superadmin", "super_admin", nil, body)
		if !assert.Equal(t, http.StatusCreated, w.Code) {
			t.FailNow()
		}
		assert.Contains(t, w.Body.String(), `"username":"admin.smpn03"`)
		assert.Contains(t, w.Body.String(), `"role":"admin"`)
		if !assert.Len(t, store.auditLogs, 1) {
			t.FailNow()
		}
		assert.Equal(t, "user_created", store.auditLogs[0].Action)
	})

	t.Run("custom_username_duplicate_returns_409", func(t *testing.T) {
		store := &fakeUserStore{
			users: []models.User{{Username: "admin.smpn03", SchoolID: &schoolA}},
		}
		body := `{
			"username": "ADMIN.SMPN03",
			"password": "Password123",
			"role": "admin",
			"school_id": "` + schoolA + `"
		}`
		w := execRegister(t, store, "superadmin", "super_admin", nil, body)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "username already exists")
	})

	t.Run("custom_username_invalid_format_returns_400", func(t *testing.T) {
		store := &fakeUserStore{}
		body := `{
			"username": "ab",
			"password": "Password123",
			"role": "admin",
			"school_id": "` + schoolA + `"
		}`
		w := execRegister(t, store, "superadmin", "super_admin", nil, body)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("blank_username_auto_generates_from_nama_lengkap", func(t *testing.T) {
		store := &fakeUserStore{}
		body := `{
			"username": "   ",
			"password": "Password123",
			"nama_lengkap": "Drs. Ahmad Dahlan, M.Pd",
			"role": "guru",
			"school_id": "` + schoolA + `"
		}`
		w := execRegister(t, store, "superadmin", "super_admin", nil, body)
		if !assert.Equal(t, http.StatusCreated, w.Code) {
			t.FailNow()
		}
		assert.Contains(t, w.Body.String(), `"username":"ahmad.dahlan"`)
	})
}

func TestRegisterHandler_GuruForbidden(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	store := &fakeUserStore{}

	w := execRegister(t, store, "guru1", "guru", &schoolA, `{"password":"Password123","nama_lengkap":"Guru Baru"}`)
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestRouter_PostTeachersAndRegisterEndpoints(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() { auth.JwtKey = origKey })
	auth.JwtKey = []byte("router-teachers-test-secret-32-chars")
	t.Setenv("API_SECRET_KEY", "test-api-key")

	activeSchoolID := "11111111-1111-1111-1111-111111111111"
	expiredSchoolID := "22222222-2222-2222-2222-222222222222"
	store := &fakeUserStore{
		schools: []models.School{
			{
				UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: activeSchoolID},
				Name:                  "TK Aktif",
				Code:                  "TKAKTIF",
				SubscriptionStatus:    models.SubscriptionStatusActive,
				SubscriptionExpiresAt: time.Now().Add(365 * 24 * time.Hour),
			},
			{
				UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: expiredSchoolID},
				Name:                  "TK Expired",
				Code:                  "TKEXP",
				SubscriptionStatus:    models.SubscriptionStatusExpired,
				SubscriptionExpiresAt: time.Now().Add(-48 * time.Hour),
			},
		},
	}

	ctx := context.Background()
	router := NewRouter(zap.NewNop(), newFakeUserDB(store), &ctx)

	activeToken, err := auth.GenerateAccessToken("admin.aktif", "admin", &activeSchoolID)
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	expiredToken, err := auth.GenerateAccessToken("admin.expired", "admin", &expiredSchoolID)
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	// POST /api/v1/teachers works for active admin.
	w1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/teachers", strings.NewReader(`{
		"password": "Password123",
		"nama_lengkap": "Meilina Rokhmawati, S.Pd",
		"no_hp": "0811111111"
	}`))
	req1.Header.Set("Content-Type", "application/json")
	req1.Header.Set("X-API-Key", "test-api-key")
	req1.Header.Set("Authorization", "Bearer "+activeToken)
	router.ServeHTTP(w1, req1)
	if !assert.Equal(t, http.StatusCreated, w1.Code) {
		t.FailNow()
	}
	assert.Contains(t, w1.Body.String(), `"username":"meilina.rokhmawati"`)

	// POST /api/v1/register remains backward compatible (accepts legacy payload with username).
	w2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/register", strings.NewReader(`{
		"username": "ignored.by.server",
		"password": "Password123",
		"nama_lengkap": "Lilik Nurfaizah"
	}`))
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("X-API-Key", "test-api-key")
	req2.Header.Set("Authorization", "Bearer "+activeToken)
	router.ServeHTTP(w2, req2)
	if !assert.Equal(t, http.StatusCreated, w2.Code) {
		t.FailNow()
	}
	assert.Contains(t, w2.Body.String(), `"username":"lilik.nurfaizah"`)

	// POST /api/v1/teachers enforces subGuard (402 on expired subscription).
	w3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/teachers", strings.NewReader(`{
		"password": "Password123",
		"nama_lengkap": "Guru Diblokir"
	}`))
	req3.Header.Set("Content-Type", "application/json")
	req3.Header.Set("X-API-Key", "test-api-key")
	req3.Header.Set("Authorization", "Bearer "+expiredToken)
	router.ServeHTTP(w3, req3)
	assert.Equal(t, http.StatusPaymentRequired, w3.Code)
	assert.Contains(t, w3.Body.String(), `"error":"subscription_expired"`)
}

func TestTeacherAndMe_PrincipalAutoSyncAndDelete409Conflict(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	teacherID := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	otherTeacherID := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"

	newStore := func() *fakePrincipalStore {
		pid := teacherID
		return &fakePrincipalStore{
			schools: []models.School{
				{
					UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: schoolA},
					Name:            "SD Negeri Nusantara 01",
					Code:            "SDNN01",
					PrincipalUserID: &pid,
					PrincipalName:   "Munsifah",
					PrincipalNIP:    "111",
				},
				{
					UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: schoolB},
					Name:            "SMP Negeri Nusantara 02",
					Code:            "SMPNN02",
					PrincipalUserID: &pid, // should NEVER be touched by schoolA user sync (AND id = user.SchoolID)
					PrincipalName:   "Untouched School B",
					PrincipalNIP:    "999",
				},
			},
			users: []models.User{
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherID},
					Username:       "munsifah",
					NamaLengkap:    "Munsifah",
					NIP:            "111",
					Role:           "guru",
					SchoolID:       &schoolA,
				},
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: otherTeacherID},
					Username:       "muslimah",
					NamaLengkap:    "Muslimah",
					NIP:            "222",
					Role:           "guru",
					SchoolID:       &schoolA,
				},
			},
		}
	}

	t.Run("UpdateTeacher_trims_and_syncs_linked_school_and_clears_nip", func(t *testing.T) {
		store := newStore()
		ctx := context.Background()
		repo := NewUserRepository(newFakePrincipalDB(store), &ctx)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: teacherID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/teachers/"+teacherID, strings.NewReader(`{
			"nama_lengkap": "  Munsifah, S.Pd.AUD  ",
			"nip": "  197501012005012001  "
		}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.UpdateTeacher(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "Munsifah, S.Pd.AUD", store.users[0].NamaLengkap)
		assert.Equal(t, "197501012005012001", store.users[0].NIP)
		assert.Equal(t, "Munsifah, S.Pd.AUD", store.schools[0].PrincipalName)
		assert.Equal(t, "197501012005012001", store.schools[0].PrincipalNIP)
		assert.Equal(t, "Untouched School B", store.schools[1].PrincipalName)

		// Clearing NIP syncs empty string to linked school
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: teacherID}}
		c2.Request = httptest.NewRequest(http.MethodPut, "/api/v1/teachers/"+teacherID, strings.NewReader(`{
			"nama_lengkap": "Munsifah, S.Pd.AUD",
			"nip": "   "
		}`))
		c2.Request.Header.Set("Content-Type", "application/json")
		c2.Set("role", "admin")
		c2.Set("school_id", &schoolA)

		repo.UpdateTeacher(c2)
		assert.Equal(t, http.StatusOK, w2.Code)
		assert.Equal(t, "", store.users[0].NIP)
		assert.Equal(t, "", store.schools[0].PrincipalNIP)
	})

	t.Run("UpdateMeHandler_trims_and_syncs_linked_school_and_preserves_password_only_update", func(t *testing.T) {
		store := newStore()
		hashed, _ := auth.HashPassword("oldpassword")
		store.users[0].Password = hashed
		ctx := context.Background()
		repo := NewUserRepository(newFakePrincipalDB(store), &ctx)

		// Update nama_lengkap and nip via /me
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/me", strings.NewReader(`{
			"nama_lengkap": "  Hj. Munsifah, S.Pd  ",
			"nip": "  19750505  "
		}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("user", map[string]any{"username": "munsifah"})

		repo.UpdateMeHandler(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, "Hj. Munsifah, S.Pd", store.users[0].NamaLengkap)
		assert.Equal(t, "19750505", store.users[0].NIP)
		assert.Equal(t, "Hj. Munsifah, S.Pd", store.schools[0].PrincipalName)
		assert.Equal(t, "19750505", store.schools[0].PrincipalNIP)
		assert.Equal(t, "Untouched School B", store.schools[1].PrincipalName)

		// Password-only change via /me must NOT wipe nama_lengkap or nip
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Request = httptest.NewRequest(http.MethodPut, "/api/v1/me", strings.NewReader(`{
			"current_password": "oldpassword",
			"new_password": "newpassword123"
		}`))
		c2.Request.Header.Set("Content-Type", "application/json")
		c2.Set("user", map[string]any{"username": "munsifah"})

		repo.UpdateMeHandler(c2)
		assert.Equal(t, http.StatusOK, w2.Code, w2.Body.String())
		assert.Equal(t, "Hj. Munsifah, S.Pd", store.users[0].NamaLengkap)
		assert.Equal(t, "19750505", store.users[0].NIP)
		assert.Equal(t, "Hj. Munsifah, S.Pd", store.schools[0].PrincipalName)
	})

	t.Run("DeleteTeacher_returns_409_when_referenced_as_principal_and_allows_unlinked_teacher", func(t *testing.T) {
		store := newStore()
		ctx := context.Background()
		repo := NewUserRepository(newFakePrincipalDB(store), &ctx)

		// Linked principal teacher -> 409 Conflict
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: teacherID}}
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/teachers/"+teacherID, nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.DeleteTeacher(c)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "Guru sedang ditunjuk sebagai Kepala Sekolah. Pilih Kepala Sekolah lain di Profil Sekolah terlebih dahulu.")
		assert.Len(t, store.users, 2)

		// Unlinked teacher -> 200 OK
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: otherTeacherID}}
		c2.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/teachers/"+otherTeacherID, nil)
		c2.Set("role", "admin")
		c2.Set("school_id", &schoolA)

		repo.DeleteTeacher(c2)
		assert.Equal(t, http.StatusOK, w2.Code)
		assert.Len(t, store.users, 1)
	})
}
