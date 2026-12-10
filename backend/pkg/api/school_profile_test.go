package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

func TestMissingRequiredSchoolProfileFields(t *testing.T) {
	school := models.School{
		Name:          "RA Contoh",
		NSM:           "101234567890",
		UnitType:      "RA",
		Phone:         "021-123456",
		Province:      "Jawa Barat",
		PostalCode:    "40111",
		Foundation:    "Yayasan Contoh",
		ReportPlace:   "Bandung",
		ReportDate:    "2026-12-20",
		Address:       "Jl. Pendidikan",
		PrincipalName: "Ibu Kepala",
	}
	if missing := missingRequiredSchoolProfileFields(school); len(missing) != 0 {
		t.Fatalf("expected complete profile, got missing fields %v", missing)
	}

	school.Phone = ""
	school.ReportDate = ""
	expected := []string{"phone", "report_date"}
	if missing := missingRequiredSchoolProfileFields(school); !reflect.DeepEqual(missing, expected) {
		t.Fatalf("expected %v, got %v", expected, missing)
	}

	// TK: requires NPSN, not NSM
	tkSchool := models.School{
		Name:          "TK Melati",
		NPSN:          "69781234",
		UnitType:      "TK",
		Phone:         "021-987654",
		Province:      "DKI Jakarta",
		PostalCode:    "12345",
		Foundation:    "Yayasan Melati",
		ReportPlace:   "Jakarta",
		ReportDate:    "2026-12-20",
		Address:       "Jl. Melati No. 1",
		PrincipalName: "Kepala TK",
	}
	if missing := missingRequiredSchoolProfileFields(tkSchool); len(missing) != 0 {
		t.Fatalf("expected complete profile for TK with NPSN, got %v", missing)
	}

	tkSchool.NPSN = ""
	if missing := missingRequiredSchoolProfileFields(tkSchool); !reflect.DeepEqual(missing, []string{"npsn"}) {
		t.Fatalf("expected [npsn], got %v", missing)
	}
}

func TestSchoolProfile_Upsert_CallsErrorMethod(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewSchoolProfileRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	payload := models.UpsertSchoolProfile{
		SchoolID:   &schoolID,
		SchoolName: "RA Contoh",
	}
	body, _ := json.Marshal(payload)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", bytes.NewBuffer(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	mockWhere := database.NewMockDatabase(ctrl)
	mockFirst := database.NewMockDatabase(ctrl)

	mockDB.EXPECT().Where("id = ?", schoolID).Return(mockWhere)
	mockWhere.EXPECT().First(gomock.Any()).Return(mockFirst)
	// Crucial: Error() is called as a method on Database interface
	mockFirst.EXPECT().Error().Return(gorm.ErrRecordNotFound)

	repo.Upsert(c)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d: %s", w.Code, w.Body.String())
	}
}

// fakePrincipalStore is a self-contained in-memory store for testing
// principal_user_id linking, clearing, school profile audit logs, teacher sync,
// and delete protection.
type fakePrincipalStore struct {
	schools   []models.School
	users     []models.User
	auditLogs []models.AuditLog
}

func (s *fakePrincipalStore) clone() *fakePrincipalStore {
	cp := &fakePrincipalStore{
		schools:   append([]models.School(nil), s.schools...),
		users:     append([]models.User(nil), s.users...),
		auditLogs: append([]models.AuditLog(nil), s.auditLogs...),
	}
	return cp
}

type fakePrincipalWhere struct {
	query string
	args  []interface{}
}

type fakePrincipalDB struct {
	store  *fakePrincipalStore
	wheres []fakePrincipalWhere
	err    error
}

func newFakePrincipalDB(store *fakePrincipalStore) *fakePrincipalDB {
	return &fakePrincipalDB{store: store}
}

func (f *fakePrincipalDB) Offset(int) *gorm.DB                  { return &gorm.DB{} }
func (f *fakePrincipalDB) Limit(int) *gorm.DB                   { return &gorm.DB{} }
func (f *fakePrincipalDB) Find(interface{}, ...interface{}) *gorm.DB { return &gorm.DB{} }
func (f *fakePrincipalDB) Model(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakePrincipalDB) Order(interface{}) *gorm.DB           { return &gorm.DB{} }
func (f *fakePrincipalDB) Preload(string, ...interface{}) database.Database {
	return f
}
func (f *fakePrincipalDB) Error() error { return f.err }

func (f *fakePrincipalDB) Where(query interface{}, args ...interface{}) database.Database {
	q, _ := query.(string)
	next := make([]fakePrincipalWhere, len(f.wheres), len(f.wheres)+1)
	copy(next, f.wheres)
	next = append(next, fakePrincipalWhere{query: q, args: args})
	return &fakePrincipalDB{store: f.store, wheres: next}
}

func (f *fakePrincipalDB) Transaction(fn func(database.Database) error) error {
	snap := f.store.clone()
	if err := fn(newFakePrincipalDB(f.store)); err != nil {
		*f.store = *snap
		return err
	}
	return nil
}

func (f *fakePrincipalDB) Create(value interface{}) *gorm.DB {
	switch v := value.(type) {
	case *models.School:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		_ = v.BeforeCreate(nil)
		f.store.schools = append(f.store.schools, *v)
	case *models.AuditLog:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.auditLogs = append(f.store.auditLogs, *v)
	case *models.User:
		if v.ID == "" {
			v.ID = uuid.NewString()
		}
		f.store.users = append(f.store.users, *v)
	}
	return &gorm.DB{}
}

func matchPrincipalSchool(s models.School, wheres []fakePrincipalWhere) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if s.ID != w.args[0].(string) {
				return false
			}
		case "id = ? AND school_id = ?":
			if s.ID != w.args[0].(string) {
				return false
			}
		case "principal_user_id = ?":
			target := w.args[0].(string)
			if s.PrincipalUserID == nil || *s.PrincipalUserID != target {
				return false
			}
		case "principal_user_id = ? AND id = ?":
			pid := w.args[0].(string)
			sid := w.args[1].(string)
			if s.PrincipalUserID == nil || *s.PrincipalUserID != pid || s.ID != sid {
				return false
			}
		}
	}
	return true
}

func matchPrincipalUser(u models.User, wheres []fakePrincipalWhere) bool {
	for _, w := range wheres {
		q := strings.TrimSpace(w.query)
		switch q {
		case "id = ?":
			if u.ID != w.args[0].(string) {
				return false
			}
		case "id = ? AND school_id = ?":
			sid := w.args[1].(string)
			if u.ID != w.args[0].(string) || u.SchoolID == nil || *u.SchoolID != sid {
				return false
			}
		case "id = ? AND school_id = ? AND role IN (?)":
			uid := w.args[0].(string)
			sid := w.args[1].(string)
			roles := w.args[2].([]string)
			if u.ID != uid || u.SchoolID == nil || *u.SchoolID != sid {
				return false
			}
			roleOK := false
			for _, r := range roles {
				if u.Role == r {
					roleOK = true
					break
				}
			}
			if !roleOK {
				return false
			}
		case "username = ?":
			if u.Username != w.args[0].(string) {
				return false
			}
		}
	}
	return true
}

func (f *fakePrincipalDB) First(dest interface{}, _ ...interface{}) database.Database {
	switch out := dest.(type) {
	case *models.School:
		for _, s := range f.store.schools {
			if matchPrincipalSchool(s, f.wheres) {
				*out = s
				return &fakePrincipalDB{store: f.store, err: nil}
			}
		}
	case *models.User:
		for _, u := range f.store.users {
			if matchPrincipalUser(u, f.wheres) {
				*out = u
				return &fakePrincipalDB{store: f.store, err: nil}
			}
		}
	}
	return &fakePrincipalDB{store: f.store, err: gorm.ErrRecordNotFound}
}

func (f *fakePrincipalDB) Updates(val interface{}) *gorm.DB {
	u, ok := val.(map[string]interface{})
	if !ok {
		return &gorm.DB{}
	}
	var affected int64
	_, isUserUpdate := u["nama_lengkap"]
	_, isUserNIP := u["nip"]
	_, isUserPwd := u["password"]
	if isUserUpdate || isUserNIP || isUserPwd {
		for i := range f.store.users {
			if matchPrincipalUser(f.store.users[i], f.wheres) {
				affected++
				if v, ok := u["nama_lengkap"].(string); ok {
					f.store.users[i].NamaLengkap = v
				}
				if v, ok := u["nip"].(string); ok {
					f.store.users[i].NIP = v
				}
				if v, ok := u["email"].(string); ok {
					f.store.users[i].Email = v
				}
				if v, ok := u["no_hp"].(string); ok {
					f.store.users[i].NoHP = v
				}
				if v, ok := u["password"].(string); ok {
					f.store.users[i].Password = v
				}
			}
		}
		return &gorm.DB{RowsAffected: affected}
	}

	for i := range f.store.schools {
		if matchPrincipalSchool(f.store.schools[i], f.wheres) {
			affected++
			applySchoolMapToModel(&f.store.schools[i], u)
		}
	}
	return &gorm.DB{RowsAffected: affected}
}

func (f *fakePrincipalDB) Delete(val interface{}, _ ...interface{}) *gorm.DB {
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

func TestSchoolProfile_PrincipalUserLink_Clear_TenantIsolation_AndAudit(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	teacherA := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	adminA := "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb"
	teacherB := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	superAdminID := "dddddddd-dddd-dddd-dddd-dddddddddddd"

	newStore := func() *fakePrincipalStore {
		return &fakePrincipalStore{
			schools: []models.School{
				{
					UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolA},
					Name:                  "TK Muslimat NU 01",
					Code:                  "TKMNU01",
					HeadmasterSign:        "data:image/png;base64,KEEP_SIGN",
					SchoolStamp:           "data:image/png;base64,KEEP_STAMP",
					PrincipalName:         "Nama Lama",
					PrincipalNIP:          "999999",
					SubscriptionStatus:    models.SubscriptionStatusActive,
					SubscriptionExpiresAt: time.Now().Add(365 * 24 * time.Hour),
				},
				{
					UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolB},
					Name:                  "TK Muslimat NU 02",
					Code:                  "TKMNU02",
					SubscriptionStatus:    models.SubscriptionStatusActive,
					SubscriptionExpiresAt: time.Now().Add(365 * 24 * time.Hour),
				},
			},
			users: []models.User{
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherA},
					Username:       "munsifah",
					NamaLengkap:    "  Munsifah, S.Pd  ",
					NIP:            "  197501012005012001  ",
					Role:           "guru",
					SchoolID:       &schoolA,
				},
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: adminA},
					Username:       "admin.nu01",
					NamaLengkap:    "",
					NIP:            "198001012010012002",
					Role:           "admin",
					SchoolID:       &schoolA,
				},
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherB},
					Username:       "titik.kastiwati",
					NamaLengkap:    "Titik Kastiwati",
					NIP:            "19770101",
					Role:           "guru",
					SchoolID:       &schoolB,
				},
				{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: superAdminID},
					Username:       "superadmin",
					NamaLengkap:    "Super Admin",
					NIP:            "0000",
					Role:           "super_admin",
					SchoolID:       nil,
				},
			},
		}
	}

	t.Run("link_guru_overrides_principal_name_and_nip_preserves_omitted_fields_and_audits", func(t *testing.T) {
		store := newStore()
		repo := NewSchoolProfileRepository(newFakePrincipalDB(store))

		body := `{
			"school_name": "TK Muslimat NU 01",
			"principal_user_id": "` + teacherA + `",
			"principal_name": "Should Be Overridden",
			"principal_nip": "000000"
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "admin.nu01")
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.Upsert(c)
		if !assert.Equal(t, http.StatusOK, w.Code, w.Body.String()) {
			t.FailNow()
		}

		assert.NotNil(t, store.schools[0].PrincipalUserID)
		assert.Equal(t, teacherA, *store.schools[0].PrincipalUserID)
		assert.Equal(t, "Munsifah, S.Pd", store.schools[0].PrincipalName)
		assert.Equal(t, "197501012005012001", store.schools[0].PrincipalNIP)
		// Omitted fields must NOT be wiped
		assert.Equal(t, "data:image/png;base64,KEEP_SIGN", store.schools[0].HeadmasterSign)
		assert.Equal(t, "data:image/png;base64,KEEP_STAMP", store.schools[0].SchoolStamp)

		if assert.Len(t, store.auditLogs, 1) {
			assert.Equal(t, "school_profile_updated", store.auditLogs[0].Action)
			assert.Equal(t, schoolA, store.auditLogs[0].EntityID)
			assert.Contains(t, store.auditLogs[0].AfterJSON, `"principal_user_id":"`+teacherA+`"`)
		}

		// GET /schools/profile returns principal_user_id
		wGet := httptest.NewRecorder()
		cGet, _ := gin.CreateTestContext(wGet)
		cGet.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools/profile", nil)
		cGet.Set("role", "admin")
		cGet.Set("school_id", &schoolA)
		repo.Get(cGet)
		assert.Equal(t, http.StatusOK, wGet.Code)
		assert.Contains(t, wGet.Body.String(), `"principal_user_id":"`+teacherA+`"`)
	})

	t.Run("link_admin_without_nama_lengkap_falls_back_to_username", func(t *testing.T) {
		store := newStore()
		repo := NewSchoolProfileRepository(newFakePrincipalDB(store))

		body := `{"school_name":"TK Muslimat NU 01","principal_user_id":"` + adminA + `"}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "admin.nu01")
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.Upsert(c)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Equal(t, "admin.nu01", store.schools[0].PrincipalName)
		assert.Equal(t, "198001012010012002", store.schools[0].PrincipalNIP)
	})

	t.Run("clear_principal_user_id_and_clear_nip_persists", func(t *testing.T) {
		store := newStore()
		pid := teacherA
		store.schools[0].PrincipalUserID = &pid
		repo := NewSchoolProfileRepository(newFakePrincipalDB(store))

		body := `{
			"school_name": "TK Muslimat NU 01",
			"principal_user_id": null,
			"principal_name": "  Kepala Manual  ",
			"principal_nip": ""
		}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "admin.nu01")
		c.Set("role", "admin")
		c.Set("school_id", &schoolA)

		repo.Upsert(c)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.Nil(t, store.schools[0].PrincipalUserID)
		assert.Equal(t, "Kepala Manual", store.schools[0].PrincipalName)
		assert.Equal(t, "", store.schools[0].PrincipalNIP)
		assert.Contains(t, w.Body.String(), `"principal_user_id":null`)
	})

	t.Run("rejects_cross_school_super_admin_and_invalid_uuid_with_400", func(t *testing.T) {
		cases := []struct {
			name string
			pid  string
		}{
			{"cross_school_teacher", teacherB},
			{"super_admin_user", superAdminID},
			{"invalid_uuid", "not-a-uuid"},
			{"unknown_uuid", "eeeeeeee-eeee-eeee-eeee-eeeeeeeeeeee"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := newStore()
				repo := NewSchoolProfileRepository(newFakePrincipalDB(store))
				body := `{"school_name":"TK Muslimat NU 01","principal_user_id":"` + tc.pid + `"}`
				w := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(w)
				c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(body))
				c.Request.Header.Set("Content-Type", "application/json")
				c.Set("username", "admin.nu01")
				c.Set("role", "admin")
				c.Set("school_id", &schoolA)

				repo.Upsert(c)
				assert.Equal(t, http.StatusBadRequest, w.Code)
				assert.Nil(t, store.schools[0].PrincipalUserID)
				assert.Empty(t, store.auditLogs)
			})
		}
	})

	t.Run("UpdateSchool_and_CreateSchool_enforce_principal_validation_and_map_updates", func(t *testing.T) {
		store := newStore()
		schoolRepo := NewSchoolRepository(newFakePrincipalDB(store))

		// UpdateSchool links teacherA
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: schoolA}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"principal_user_id":"`+teacherA+`"}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("username", "superadmin")
		c.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.NotNil(t, store.schools[0].PrincipalUserID)
		assert.Equal(t, teacherA, *store.schools[0].PrincipalUserID)
		assert.Equal(t, "Munsifah, S.Pd", store.schools[0].PrincipalName)
		assert.Equal(t, "197501012005012001", store.schools[0].PrincipalNIP)

		// UpdateSchool clears principal_user_id & principal_nip
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: schoolA}}
		c2.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"principal_user_id":null,"principal_name":"Manual","principal_nip":""}`))
		c2.Request.Header.Set("Content-Type", "application/json")
		c2.Set("username", "superadmin")
		c2.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c2)
		assert.Equal(t, http.StatusOK, w2.Code)
		assert.Nil(t, store.schools[0].PrincipalUserID)
		assert.Equal(t, "Manual", store.schools[0].PrincipalName)
		assert.Equal(t, "", store.schools[0].PrincipalNIP)

		// UpdateSchool rejects cross-school teacher
		w3 := httptest.NewRecorder()
		c3, _ := gin.CreateTestContext(w3)
		c3.Params = gin.Params{{Key: "id", Value: schoolA}}
		c3.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"principal_user_id":"`+teacherB+`"}`))
		c3.Request.Header.Set("Content-Type", "application/json")
		c3.Set("username", "superadmin")
		c3.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c3)
		assert.Equal(t, http.StatusBadRequest, w3.Code)

		// CreateSchool rejects linking user from another school
		w4 := httptest.NewRecorder()
		c4, _ := gin.CreateTestContext(w4)
		c4.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools", strings.NewReader(`{"name":"TK Baru","code":"TKNEW","principal_user_id":"`+teacherA+`"}`))
		c4.Request.Header.Set("Content-Type", "application/json")
		c4.Set("username", "superadmin")
		c4.Set("role", "super_admin")
		schoolRepo.CreateSchool(c4)
		assert.Equal(t, http.StatusBadRequest, w4.Code)
	})
}

func TestSchoolProfile_And_Schools_ReportWatermarkEnabled(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	newStore := func() *fakePrincipalStore {
		return &fakePrincipalStore{
			schools: []models.School{
				{
					UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: schoolA},
					Name:                   "TK Negeri Pembina Kab Kendal",
					Code:                   "TKNPKDL",
					ReportWatermarkEnabled: true,
					SubscriptionStatus:     models.SubscriptionStatusActive,
					SubscriptionExpiresAt:  time.Now().Add(365 * 24 * time.Hour),
				},
			},
		}
	}

	t.Run("partial_PUT_schools_profile_omitting_or_null_preserves_true_and_explicit_toggle_persists", func(t *testing.T) {
		store := newStore()
		repo := NewSchoolProfileRepository(newFakePrincipalDB(store))

		// 1. Partial PUT omitting report_watermark_enabled MUST preserve true
		w1 := httptest.NewRecorder()
		c1, _ := gin.CreateTestContext(w1)
		c1.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(`{"school_name":"TK Negeri Pembina Kab Kendal","address":"Jl. Baru"}`))
		c1.Request.Header.Set("Content-Type", "application/json")
		c1.Set("username", "admin.tknpkdl")
		c1.Set("role", "admin")
		c1.Set("school_id", &schoolA)
		repo.Upsert(c1)
		assert.Equal(t, http.StatusOK, w1.Code, w1.Body.String())
		assert.True(t, store.schools[0].ReportWatermarkEnabled, "omitting report_watermark_enabled must not reset it to false")

		// 2. Partial PUT with null report_watermark_enabled (e.g. Go struct marshal) MUST preserve true
		wNull := httptest.NewRecorder()
		cNull, _ := gin.CreateTestContext(wNull)
		cNull.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(`{"school_name":"TK Negeri Pembina Kab Kendal","report_watermark_enabled":null}`))
		cNull.Request.Header.Set("Content-Type", "application/json")
		cNull.Set("username", "admin.tknpkdl")
		cNull.Set("role", "admin")
		cNull.Set("school_id", &schoolA)
		repo.Upsert(cNull)
		assert.Equal(t, http.StatusOK, wNull.Code, wNull.Body.String())
		assert.True(t, store.schools[0].ReportWatermarkEnabled, "null report_watermark_enabled must not reset it to false")

		// 3. Explicit false sets false and ignores subscription_* spoofing
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(`{"school_name":"TK Negeri Pembina Kab Kendal","report_watermark_enabled":false,"subscription_status":"expired"}`))
		c2.Request.Header.Set("Content-Type", "application/json")
		c2.Set("username", "admin.tknpkdl")
		c2.Set("role", "admin")
		c2.Set("school_id", &schoolA)
		repo.Upsert(c2)
		assert.Equal(t, http.StatusOK, w2.Code, w2.Body.String())
		assert.False(t, store.schools[0].ReportWatermarkEnabled)
		assert.Equal(t, models.SubscriptionStatusActive, store.schools[0].SubscriptionStatus)

		// 4. GET /schools/profile returns report_watermark_enabled: false
		wGet := httptest.NewRecorder()
		cGet, _ := gin.CreateTestContext(wGet)
		cGet.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools/profile", nil)
		cGet.Set("role", "admin")
		cGet.Set("school_id", &schoolA)
		repo.Get(cGet)
		assert.Equal(t, http.StatusOK, wGet.Code)
		assert.Contains(t, wGet.Body.String(), `"report_watermark_enabled":false`)

		// 5. Explicit true re-enables and writes audit log
		w3 := httptest.NewRecorder()
		c3, _ := gin.CreateTestContext(w3)
		c3.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/profile", strings.NewReader(`{"school_name":"TK Negeri Pembina Kab Kendal","report_watermark_enabled":true}`))
		c3.Request.Header.Set("Content-Type", "application/json")
		c3.Set("username", "admin.tknpkdl")
		c3.Set("role", "admin")
		c3.Set("school_id", &schoolA)
		repo.Upsert(c3)
		assert.Equal(t, http.StatusOK, w3.Code)
		assert.True(t, store.schools[0].ReportWatermarkEnabled)
		assert.Contains(t, w3.Body.String(), `"report_watermark_enabled":true`)
		if assert.NotEmpty(t, store.auditLogs) {
			lastAudit := store.auditLogs[len(store.auditLogs)-1]
			assert.Equal(t, "school_profile_updated", lastAudit.Action)
			assert.Contains(t, lastAudit.AfterJSON, `"report_watermark_enabled":true`)
		}
	})

	t.Run("UpdateSchool_and_CreateSchool_handle_report_watermark_enabled", func(t *testing.T) {
		store := newStore()
		schoolRepo := NewSchoolRepository(newFakePrincipalDB(store))

		// Partial PUT /schools/:id omitting field preserves true
		w1 := httptest.NewRecorder()
		c1, _ := gin.CreateTestContext(w1)
		c1.Params = gin.Params{{Key: "id", Value: schoolA}}
		c1.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"address":"Jl. Updated"}`))
		c1.Request.Header.Set("Content-Type", "application/json")
		c1.Set("username", "superadmin")
		c1.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c1)
		assert.Equal(t, http.StatusOK, w1.Code, w1.Body.String())
		assert.True(t, store.schools[0].ReportWatermarkEnabled)

		// Explicit false updates to false
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: schoolA}}
		c2.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"report_watermark_enabled":false}`))
		c2.Request.Header.Set("Content-Type", "application/json")
		c2.Set("username", "superadmin")
		c2.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c2)
		assert.Equal(t, http.StatusOK, w2.Code)
		assert.False(t, store.schools[0].ReportWatermarkEnabled)
		assert.Contains(t, w2.Body.String(), `"report_watermark_enabled":false`)

		// Explicit true updates to true
		w3 := httptest.NewRecorder()
		c3, _ := gin.CreateTestContext(w3)
		c3.Params = gin.Params{{Key: "id", Value: schoolA}}
		c3.Request = httptest.NewRequest(http.MethodPut, "/api/v1/schools/"+schoolA, strings.NewReader(`{"report_watermark_enabled":true}`))
		c3.Request.Header.Set("Content-Type", "application/json")
		c3.Set("username", "superadmin")
		c3.Set("role", "super_admin")
		schoolRepo.UpdateSchool(c3)
		assert.Equal(t, http.StatusOK, w3.Code)
		assert.True(t, store.schools[0].ReportWatermarkEnabled)
		assert.Contains(t, w3.Body.String(), `"report_watermark_enabled":true`)

		// CreateSchool defaults to false when omitted
		w4 := httptest.NewRecorder()
		c4, _ := gin.CreateTestContext(w4)
		c4.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools", strings.NewReader(`{"name":"TK Default","code":"TKDEF"}`))
		c4.Request.Header.Set("Content-Type", "application/json")
		c4.Set("username", "superadmin")
		c4.Set("role", "super_admin")
		schoolRepo.CreateSchool(c4)
		assert.Equal(t, http.StatusCreated, w4.Code, w4.Body.String())
		assert.Contains(t, w4.Body.String(), `"report_watermark_enabled":false`)
		assert.False(t, store.schools[1].ReportWatermarkEnabled)

		// CreateSchool honors explicit true
		w5 := httptest.NewRecorder()
		c5, _ := gin.CreateTestContext(w5)
		c5.Request = httptest.NewRequest(http.MethodPost, "/api/v1/schools", strings.NewReader(`{"name":"TK Watermark","code":"TKWM","report_watermark_enabled":true}`))
		c5.Request.Header.Set("Content-Type", "application/json")
		c5.Set("username", "superadmin")
		c5.Set("role", "super_admin")
		schoolRepo.CreateSchool(c5)
		assert.Equal(t, http.StatusCreated, w5.Code, w5.Body.String())
		assert.Contains(t, w5.Body.String(), `"report_watermark_enabled":true`)
		assert.True(t, store.schools[2].ReportWatermarkEnabled)
	})
}


