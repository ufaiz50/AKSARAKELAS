package api

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang-rest-api-template/pkg/auth"

	"github.com/stretchr/testify/assert"
)

func TestExcelTeachersTemplateAndBulkImport_DryRunVsCommit(t *testing.T) {
	store, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]
	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)
	guruTok := makeFase1Token(t, ids["guruMapelA"], "mapel.math", auth.RoleGuruMapel, &sA)

	// 1. Template download works for admin and returns required headers
	wTpl := doFase1Req(router, http.MethodGet, "/api/v1/excel/template/teachers", adminATok, "")
	assert.Equal(t, http.StatusOK, wTpl.Code)
	recs, err := csv.NewReader(wTpl.Body).ReadAll()
	assert.NoError(t, err)
	assert.Equal(t, []string{"nama_lengkap", "role", "nip", "email", "no_hp", "password"}, recs[0])

	// Guru is forbidden from downloading template
	assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/excel/template/teachers", guruTok, "").Code)

	// 2. Bulk teacher CSV with:
	// - 2 teachers with identical names -> must resolve unique usernames (budi.santoso, budi.santoso2)
	// - 1 kepsek
	// - 1 escalated admin row -> must be rejected as row error
	csvBody := strings.Join([]string{
		"nama_lengkap,role,nip,email,no_hp,password",
		"Drs. Budi Santoso,guru_mapel,19800101,budi1@sch.id,08111,Password123!",
		"Budi Santoso,wali_kelas,19800102,budi2@sch.id,08112,Password123!",
		"Hj. Ratna Sari,kepsek,19750505,ratna@sch.id,08113,Password123!",
		"Hacker Admin,admin,99999,hack@sch.id,08999,Password123!",
	}, "\n")

	initialUserCount := len(store.users)

	// Dry run -> preview shows generated unique usernames, ZERO DB writes
	reqDry := buildMultipartFileRequest(t, http.MethodPost, "/api/v1/excel/import/teachers?dry_run=true", "teachers.csv", []byte(csvBody), nil)
	reqDry.Header.Set("X-API-Key", "fase1-api-key")
	reqDry.Header.Set("Authorization", "Bearer "+adminATok)
	wDry := httptest.NewRecorder()
	router.ServeHTTP(wDry, reqDry)
	assert.Equal(t, http.StatusOK, wDry.Code, wDry.Body.String())

	var dryResp struct {
		Data importResult `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wDry.Body.Bytes(), &dryResp))
	assert.True(t, dryResp.Data.DryRun)
	assert.Equal(t, 3, dryResp.Data.Inserted)
	assert.Equal(t, 1, dryResp.Data.Skipped)
	assert.Len(t, dryResp.Data.Errors, 1)
	assert.Len(t, dryResp.Data.Preview, 3)
	assert.Equal(t, "budi.santoso", dryResp.Data.Preview[0]["username"])
	assert.Equal(t, "budi.santoso2", dryResp.Data.Preview[1]["username"])
	assert.Equal(t, "ratna.sari", dryResp.Data.Preview[2]["username"])
	assert.Equal(t, initialUserCount, len(store.users), "dry_run=true must not insert users")

	// Commit (dry_run=false) -> persists 3 users with hashed passwords + audit logs
	reqCommit := buildMultipartFileRequest(t, http.MethodPost, "/api/v1/excel/import/teachers?dry_run=false", "teachers.csv", []byte(csvBody), nil)
	reqCommit.Header.Set("X-API-Key", "fase1-api-key")
	reqCommit.Header.Set("Authorization", "Bearer "+adminATok)
	wCommit := httptest.NewRecorder()
	router.ServeHTTP(wCommit, reqCommit)
	assert.Equal(t, http.StatusOK, wCommit.Code, wCommit.Body.String())

	var commitResp struct {
		Data importResult `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCommit.Body.Bytes(), &commitResp))
	assert.False(t, commitResp.Data.DryRun)
	assert.Equal(t, 3, commitResp.Data.Inserted)
	assert.Equal(t, 1, commitResp.Data.Skipped)
	assert.Equal(t, initialUserCount+3, len(store.users))

	// Verify passwords hashed (not plaintext)
	for _, u := range store.users[initialUserCount:] {
		assert.NotEqual(t, "Password123!", u.Password)
		assert.True(t, strings.HasPrefix(u.Password, "$2a$") || strings.HasPrefix(u.Password, "$2b$"))
	}
}

func TestExcelSubjectsImport_SupportsSubjectGroupAndFase(t *testing.T) {
	store, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]
	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)

	csvBody := strings.Join([]string{
		"title,code,category,node_type,semester,subject_group,fase",
		"Fisika Lanjutan,FIS-F,foundation_element,subject,1,pilihan,F",
		"Bahasa Jawa,BJAWA-D,local_content,subject,1,muatan_lokal,D",
	}, "\n")

	beforeBooks := len(store.books)
	req := buildMultipartFileRequest(t, http.MethodPost, "/api/v1/excel/import/subjects?dry_run=false", "subjects_sma.csv", []byte(csvBody), nil)
	req.Header.Set("X-API-Key", "fase1-api-key")
	req.Header.Set("Authorization", "Bearer "+adminATok)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
	assert.Equal(t, beforeBooks+2, len(store.books))

	fisika := store.books[beforeBooks]
	assert.Equal(t, "pilihan", fisika.SubjectGroup)
	assert.Equal(t, "F", fisika.Phase)

	bjawa := store.books[beforeBooks+1]
	assert.Equal(t, "muatan_lokal", bjawa.SubjectGroup)
	assert.Equal(t, "D", bjawa.Phase)
}
