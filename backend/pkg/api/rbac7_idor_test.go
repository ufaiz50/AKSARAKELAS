package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func setupFase1Router(t *testing.T) (*fase1MemStore, *gin.Engine, map[string]string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() { auth.JwtKey = origKey })
	auth.JwtKey = []byte("fase1-router-secret-key-32-bytes!!")
	t.Setenv("API_SECRET_KEY", "fase1-api-key")

	store, ids := seedFase1TwoSchoolStore()
	db := newFase1TestDB(store)
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), db, &ctx)
	return store, router, ids
}

func makeFase1Token(t *testing.T, userID, username, role string, schoolID *string) string {
	t.Helper()
	tok, err := auth.GenerateAccessTokenWithUserID(userID, username, role, schoolID)
	if err != nil {
		t.Fatalf("failed to generate jwt: %v", err)
	}
	return tok
}

func doFase1Req(router *gin.Engine, method, path, token, body string) *httptest.ResponseRecorder {
	var bodyReader *strings.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	} else {
		bodyReader = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, bodyReader)
	req.Header.Set("X-API-Key", "fase1-api-key")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

func TestRBAC7_ReadOnlyRolesCannotWrite(t *testing.T) {
	_, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]

	readOnlyTokens := map[string]string{
		"kepsek":    makeFase1Token(t, ids["kepsekA"], "kepsek.a", auth.RoleKepsek, &sA),
		"siswa":     makeFase1Token(t, ids["siswaUserA1"], "siswa.a1", auth.RoleSiswa, &sA),
		"orang_tua": makeFase1Token(t, ids["orangTuaA1"], "ortu.a1", auth.RoleOrangTua, &sA),
	}

	writeEndpoints := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/grades"},
		{http.MethodPut, "/api/v1/grades/bulk"},
		{http.MethodPut, "/api/v1/attendances"},
		{http.MethodPut, "/api/v1/report-notes"},
		{http.MethodPost, "/api/v1/enrollments"},
		{http.MethodPut, "/api/v1/development-narratives/manual"},
		{http.MethodPost, "/api/v1/student-evidences"},
		{http.MethodPut, "/api/v1/student-health"},
		{http.MethodPut, "/api/v1/parent-reflections"},
		{http.MethodPost, "/api/v1/parent-links"},
		{http.MethodPost, "/api/v1/teaching-assignments"},
		{http.MethodPost, "/api/v1/schedules"},
	}

	for roleName, tok := range readOnlyTokens {
		for _, ep := range writeEndpoints {
			w := doFase1Req(router, ep.method, ep.path, tok, `{}`)
			assert.Equal(t, http.StatusForbidden, w.Code, "role=%s MUST get 403 on %s %s (got %d: %s)", roleName, ep.method, ep.path, w.Code, w.Body.String())
		}
	}
}

func TestRBAC7_IntraAndCrossSchoolIDORDefense(t *testing.T) {
	_, router, ids := setupFase1Router(t)
	sA, sB := ids["schoolA"], ids["schoolB"]

	siswaTok := makeFase1Token(t, ids["siswaUserA1"], "siswa.a1", auth.RoleSiswa, &sA)
	ortuTok := makeFase1Token(t, ids["orangTuaA1"], "ortu.a1", auth.RoleOrangTua, &sA)
	waliTok := makeFase1Token(t, ids["waliA1"], "wali.a1", auth.RoleWaliKelas, &sA)
	mapelTok := makeFase1Token(t, ids["guruMapelA"], "mapel.math", auth.RoleGuruMapel, &sA)
	kepsekTok := makeFase1Token(t, ids["kepsekA"], "kepsek.a", auth.RoleKepsek, &sA)
	adminBTok := makeFase1Token(t, ids["adminB"], "admin.b", auth.RoleAdmin, &sB)

	// Siswa: can read own studentA1, 404 on studentA2 (same school) and studentB1 (other school)
	assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA1"], siswaTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA2"], siswaTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentB1"], siswaTok, "").Code)

	// Orang Tua: can read linked child studentA1, 404 on unlinked studentA2 & cross-school studentB1
	assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA1"], ortuTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA2"], ortuTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentB1"], ortuTok, "").Code)

	// GET /parent-links/me returns only linked child for orang_tua; forbidden for siswa
	wMyChildren := doFase1Req(router, http.MethodGet, "/api/v1/parent-links/me", ortuTok, "")
	assert.Equal(t, http.StatusOK, wMyChildren.Code)
	assert.Contains(t, wMyChildren.Body.String(), ids["studentA1"])
	assert.NotContains(t, wMyChildren.Body.String(), ids["studentA2"])
	assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/parent-links/me", siswaTok, "").Code)

	// Wali Kelas: scoped to classA1 only
	assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA1"], waliTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA2"], waliTok, "").Code)

	// Guru Mapel: scoped to teaching_assignment classA1 only
	assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA1"], mapelTok, "").Code)
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA2"], mapelTok, "").Code)

	// GET /classes returns only assigned classA1 for guru_mapel, both classes for kepsek
	wClassesMapel := doFase1Req(router, http.MethodGet, "/api/v1/classes", mapelTok, "")
	assert.Equal(t, http.StatusOK, wClassesMapel.Code)
	assert.Contains(t, wClassesMapel.Body.String(), ids["classA1"])
	assert.NotContains(t, wClassesMapel.Body.String(), ids["classA2"])

	wClassesKepsek := doFase1Req(router, http.MethodGet, "/api/v1/classes", kepsekTok, "")
	assert.Equal(t, http.StatusOK, wClassesKepsek.Code)
	assert.Contains(t, wClassesKepsek.Body.String(), ids["classA1"])
	assert.Contains(t, wClassesKepsek.Body.String(), ids["classA2"])
	assert.NotContains(t, wClassesKepsek.Body.String(), ids["classB1"])

	// Cross-school adminB cannot see School A students
	assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/students/"+ids["studentA1"], adminBTok, "").Code)
}

func TestParentLinksCRUDAndImpersonateAlias(t *testing.T) {
	store, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]
	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)

	// Reject non-orang_tua user as parent_user_id -> 422
	wWrongRole := doFase1Req(router, http.MethodPost, "/api/v1/parent-links", adminATok, `{
		"parent_user_id": "`+ids["guruMapelA"]+`",
		"student_id": "`+ids["studentA2"]+`",
		"relationship": "ayah"
	}`)
	assert.Equal(t, http.StatusUnprocessableEntity, wWrongRole.Code)

	// Reject cross-school parent_user_id -> 400
	wCross := doFase1Req(router, http.MethodPost, "/api/v1/parent-links", adminATok, `{
		"parent_user_id": "`+ids["orangTuaB"]+`",
		"student_id": "`+ids["studentA2"]+`",
		"relationship": "ayah"
	}`)
	assert.Equal(t, http.StatusBadRequest, wCross.Code)

	// Create valid link for studentA2 -> 201
	wCreate := doFase1Req(router, http.MethodPost, "/api/v1/parent-links", adminATok, `{
		"parent_user_id": "`+ids["orangTuaA1"]+`",
		"student_id": "`+ids["studentA2"]+`",
		"relationship": "ayah",
		"is_primary": false
	}`)
	assert.Equal(t, http.StatusCreated, wCreate.Code, wCreate.Body.String())

	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &created))
	assert.NotEmpty(t, created.Data.ID)

	// Duplicate link -> 409
	wDup := doFase1Req(router, http.MethodPost, "/api/v1/parent-links", adminATok, `{
		"parent_user_id": "`+ids["orangTuaA1"]+`",
		"student_id": "`+ids["studentA2"]+`",
		"relationship": "ayah"
	}`)
	assert.Equal(t, http.StatusConflict, wDup.Code)

	// Delete link -> 204
	wDel := doFase1Req(router, http.MethodDelete, "/api/v1/parent-links/"+created.Data.ID, adminATok, "")
	assert.Equal(t, http.StatusNoContent, wDel.Code)

	// POST /api/v1/users/:id/impersonate works for guru_mapel and records audit log with ip_address
	wImp := doFase1Req(router, http.MethodPost, "/api/v1/users/"+ids["guruMapelA"]+"/impersonate", adminATok, "")
	assert.Equal(t, http.StatusOK, wImp.Code, wImp.Body.String())
	assert.Contains(t, wImp.Body.String(), `"impersonated_by":"admin.a"`)

	// Admin cannot impersonate another admin
	wImpAdmin := doFase1Req(router, http.MethodPost, "/api/v1/users/"+ids["adminA"]+"/impersonate", adminATok, "")
	assert.Equal(t, http.StatusForbidden, wImpAdmin.Code)

	// Audit log recorded with IP
	foundImpAudit := false
	for _, al := range store.auditLogs {
		if al.Action == "user_impersonated" && al.EntityID == ids["guruMapelA"] {
			foundImpAudit = true
			assert.NotEmpty(t, al.IPAddress)
		}
	}
	assert.True(t, foundImpAudit, "expected user_impersonated audit log")
}

// TestStage3SecurityAudit_SEC01_To_SEC12_And_D01_To_D06 validates all CRITICAL, HIGH,
// Sev-1, and Sev-2 regressions at router level.
func TestStage3SecurityAudit_SEC01_To_SEC12_And_D01_To_D06(t *testing.T) {
	store, router, ids := setupFase1Router(t)
	sA, sB := ids["schoolA"], ids["schoolB"]

	// Seed rich data across classA1 (studentA1), classA2 (studentA2), and schoolB (studentB1).
	enrA1ID := "91000000-0000-0000-0000-000000000001"
	enrA2ID := "91000000-0000-0000-0000-000000000002"
	enrB1ID := "91000000-0000-0000-0000-000000000003"
	subjSchoolBID := "60000000-0000-0000-0000-000000000099"
	gradeA1MathID := "92000000-0000-0000-0000-000000000001"
	gradeA1BioID := "92000000-0000-0000-0000-000000000002"
	gradeA2BioID := "92000000-0000-0000-0000-000000000003"
	healthA1ID := "93000000-0000-0000-0000-000000000001"
	healthA2ID := "93000000-0000-0000-0000-000000000002"
	reflA1ID := "94000000-0000-0000-0000-000000000001"
	reflA2ID := "94000000-0000-0000-0000-000000000002"
	narA1BioID := "95000000-0000-0000-0000-000000000001"
	narA2BioID := "95000000-0000-0000-0000-000000000002"
	evA1BioID := "96000000-0000-0000-0000-000000000001"
	evA2BioID := "96000000-0000-0000-0000-000000000002"

	store.schools[0].HeadmasterSign = "data:image/png;base64,TOP_SECRET_SIGN"
	store.schools[0].SchoolStamp = "data:image/png;base64,TOP_SECRET_STAMP"
	store.schools[0].CoverDocx = base64.StdEncoding.EncodeToString(buildValidDOCXBytes(t))
	store.schools[0].CoverDocxName = "cover.docx"
	store.schools[0].SubscriptionPlan = "tahunan_standar"

	// Populate teacher PII to verify stripping in SEC-03 & SEC-09
	for i := range store.users {
		store.users[i].Password = "$2a$10$secretbcryptHashShouldNeverLeak"
		store.users[i].Email = store.users[i].Username + "@secret.sch.id"
		store.users[i].NIP = "198001012010011001"
		store.users[i].NoHP = "081234567899"
		store.users[i].NamaLengkap = "Nama " + store.users[i].Username
	}

	store.books = append(store.books, models.Book{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: subjSchoolBID},
		Title:          "Fisika Sekolah B",
		SchoolID:       &sB,
		Code:           "FIS-B",
		NodeType:       "subject",
		Phase:          "E",
		SubjectGroup:   models.SubjectGroupWajib,
	})
	store.enrollments = append(store.enrollments,
		models.StudentEnrollment{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: enrA1ID}, SchoolID: &sA, StudentID: ids["studentA1"], ClassID: ids["classA1"], AcademicYear: "2026/2027", Semester: 1, IsActive: true},
		models.StudentEnrollment{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: enrA2ID}, SchoolID: &sA, StudentID: ids["studentA2"], ClassID: ids["classA2"], AcademicYear: "2026/2027", Semester: 1, IsActive: true},
		models.StudentEnrollment{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: enrB1ID}, SchoolID: &sB, StudentID: ids["studentB1"], ClassID: ids["classB1"], AcademicYear: "2026/2027", Semester: 1, IsActive: true},
	)
	store.grades = append(store.grades,
		models.Grade{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: gradeA1MathID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], BookID: ids["subjMathA"], Semester: 1, AcademicYear: "2026/2027", FinalScore: "85"},
		models.Grade{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: gradeA1BioID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", FinalScore: "80"},
		models.Grade{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: gradeA2BioID}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", FinalScore: "88"},
	)
	store.attendances = append(store.attendances,
		models.Attendance{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "97000000-0000-0000-0000-000000000001"}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], Semester: 1, AcademicYear: "2026/2027", PresentDays: 20},
		models.Attendance{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "97000000-0000-0000-0000-000000000002"}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], Semester: 1, AcademicYear: "2026/2027", PresentDays: 19},
	)
	store.reportNotes = append(store.reportNotes,
		models.ReportNote{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "98000000-0000-0000-0000-000000000001"}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], Semester: 1, AcademicYear: "2026/2027", HomeroomComment: "Catatan A1"},
		models.ReportNote{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "98000000-0000-0000-0000-000000000002"}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], Semester: 1, AcademicYear: "2026/2027", HomeroomComment: "Catatan Rahasia A2"},
	)
	store.healthExams = append(store.healthExams,
		models.StudentHealthExamination{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: healthA1ID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], Semester: 1, AcademicYear: "2026/2027", Period: 1, Notes: "Sehat A1"},
		models.StudentHealthExamination{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: healthA2ID}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], Semester: 1, AcademicYear: "2026/2027", Period: 1, Notes: "Medis Rahasia A2"},
	)
	store.parentReflections = append(store.parentReflections,
		models.ParentReflection{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: reflA1ID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], Semester: 1, AcademicYear: "2026/2027", Reflection: "Refleksi A1", Status: models.ParentReflectionDraft},
		models.ParentReflection{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: reflA2ID}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], Semester: 1, AcademicYear: "2026/2027", Reflection: "Refleksi Rahasia A2", Status: models.ParentReflectionDraft},
	)
	store.narratives = append(store.narratives,
		models.DevelopmentNarrative{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: narA1BioID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", FinalText: "Narasi Bio A1", Status: models.NarrativeStatusManual},
		models.DevelopmentNarrative{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: narA2BioID}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", FinalText: "Narasi Rahasia A2", Status: models.NarrativeStatusManual},
	)
	store.evidences = append(store.evidences,
		models.StudentEvidence{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evA1BioID}, SchoolID: &sA, EnrollmentID: &enrA1ID, StudentID: ids["studentA1"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", OriginalName: "a1.png", MimeType: "image/png", DisplayOrder: 1},
		models.StudentEvidence{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: evA2BioID}, SchoolID: &sA, EnrollmentID: &enrA2ID, StudentID: ids["studentA2"], BookID: ids["subjBioA"], Semester: 1, AcademicYear: "2026/2027", OriginalName: "a2.png", MimeType: "image/png", DisplayOrder: 1},
	)
	store.schedules = append(store.schedules, models.ClassSchedule{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "99000000-0000-0000-0000-000000000001"},
		SchoolID:       sA, AcademicYearID: ids["ayA"], SemesterID: ids["semA"],
		TeachingAssignmentID: ids["taA1Math"], ClassID: ids["classA1"], TeacherID: ids["guruMapelA"],
		DayOfWeek: 1, StartTime: "07:00", EndTime: "08:30", Room: "R-101",
	})

	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)
	waliA1Tok := makeFase1Token(t, ids["waliA1"], "wali.a1", auth.RoleWaliKelas, &sA)
	mapelMathTok := makeFase1Token(t, ids["guruMapelA"], "mapel.math", auth.RoleGuruMapel, &sA)
	siswaA1Tok := makeFase1Token(t, ids["siswaUserA1"], "siswa.a1", auth.RoleSiswa, &sA)
	ortuA1Tok := makeFase1Token(t, ids["orangTuaA1"], "ortu.a1", auth.RoleOrangTua, &sA)

	// ── SEC-01: guru_mapel & wali_kelas denied (403) on POST /enrollments & PUT /enrollments/:id/close ──
	t.Run("SEC-01_enrollments_write_admin_only", func(t *testing.T) {
		body := `{"student_id":"` + ids["studentA2"] + `","class_id":"` + ids["classA1"] + `","academic_year":"2026/2027","semester":1}`
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/enrollments", mapelMathTok, body).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/enrollments/"+enrA2ID+"/close", mapelMathTok, `{}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/enrollments", waliA1Tok, body).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/enrollments/"+enrA1ID+"/close", waliA1Tok, `{}`).Code)
	})

	// ── SEC-02 / D-03: CanGradeSubject enforced on CreateGrade, UpdateGrade, BulkUpdateGrades, GenerateGrades + cross-school subject check ──
	t.Run("SEC-02_D03_CanGradeSubject_enforced", func(t *testing.T) {
		db := newFase1TestDB(store)
		waliActor := ActorContext{UserID: ids["waliA1"], Role: auth.RoleWaliKelas, SchoolID: &sA}
		allowedCrossSubj, err := CanGradeSubject(db, waliActor, ids["classA1"], subjSchoolBID)
		assert.NoError(t, err)
		assert.False(t, allowedCrossSubj, "homeroom wali_kelas must NOT be permitted to grade a cross-school subjectID")

		// guru_mapel (assigned ONLY classA1 + subjMathA) denied 403 on:
		// 1) POST /grades for unassigned subject (subjBioA) in assigned class (studentA1)
		wCreateWrongSubj := doFase1Req(router, http.MethodPost, "/api/v1/grades", mapelMathTok, `{
			"student_id":"`+ids["studentA1"]+`","book_id":"`+ids["subjBioA"]+`",
			"academic_year":"2026/2027","semester":1,"final_score":"90"
		}`)
		assert.Equal(t, http.StatusForbidden, wCreateWrongSubj.Code, wCreateWrongSubj.Body.String())

		// 2) POST /grades for assigned subject (subjMathA) in unassigned class (studentA2)
		wCreateWrongClass := doFase1Req(router, http.MethodPost, "/api/v1/grades", mapelMathTok, `{
			"student_id":"`+ids["studentA2"]+`","book_id":"`+ids["subjMathA"]+`",
			"academic_year":"2026/2027","semester":1,"final_score":"90"
		}`)
		assert.Equal(t, http.StatusForbidden, wCreateWrongClass.Code, wCreateWrongClass.Body.String())

		// 3) PUT /grades/:id for unassigned subject or unassigned class
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/grades/"+gradeA1BioID, mapelMathTok, `{"final_score":"95"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/grades/"+gradeA2BioID, mapelMathTok, `{"final_score":"95"}`).Code)

		// 4) PUT /grades/bulk including an unassigned grade -> 403
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/grades/bulk", mapelMathTok, `{
			"items":[{"id":"`+gradeA1MathID+`","final_score":"88"},{"id":"`+gradeA1BioID+`","final_score":"99"}]
		}`).Code)

		// 5) POST /grades/generate for unassigned classA2 -> 403
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/grades/generate", mapelMathTok, `{
			"class_id":"`+ids["classA2"]+`","semester_id":"`+ids["semA"]+`"
		}`).Code)

		// 6) wali_kelas denied 403 on grades outside homeroom (studentA2 in classA2)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/grades/"+gradeA2BioID, waliA1Tok, `{"final_score":"77"}`).Code)

		// 7) guru_mapel ALLOWED on assigned (classA1, subjMathA)
		wAllowed := doFase1Req(router, http.MethodPut, "/api/v1/grades/"+gradeA1MathID, mapelMathTok, `{"final_score":"91"}`)
		assert.Equal(t, http.StatusOK, wAllowed.Code, wAllowed.Body.String())
	})

	// ── SEC-03 / D-01: GET /teachers 403 for siswa/orang_tua, minimal educator-only DTO for teachers ──
	t.Run("SEC-03_D01_teachers_directory_rbac_and_pii_minimization", func(t *testing.T) {
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/teachers", siswaA1Tok, "").Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/teachers", ortuA1Tok, "").Code)

		wTeacher := doFase1Req(router, http.MethodGet, "/api/v1/teachers", mapelMathTok, "")
		assert.Equal(t, http.StatusOK, wTeacher.Code, wTeacher.Body.String())
		bodyStr := wTeacher.Body.String()
		assert.Contains(t, bodyStr, "mapel.math")
		assert.NotContains(t, bodyStr, "siswa.a1", "teacher view must exclude siswa users")
		assert.NotContains(t, bodyStr, "ortu.a1", "teacher view must exclude orang_tua users")
		assert.NotContains(t, bodyStr, "admin.a", "teacher view must exclude admin users")
		assert.NotContains(t, bodyStr, "@secret.sch.id", "teacher view must strip email PII")
		assert.NotContains(t, bodyStr, "198001012010011001", "teacher view must strip NIP PII")
		assert.NotContains(t, bodyStr, "081234567899", "teacher view must strip NoHP PII")
		assert.NotContains(t, bodyStr, "secretbcryptHash", "password hash must never serialize")
	})

	// ── SEC-04 / D-02: Cover PDF / HTML / DOCX enforce requireStudentAccess ──
	t.Run("SEC-04_D02_cover_endpoints_student_access", func(t *testing.T) {
		for _, tok := range []string{siswaA1Tok, ortuA1Tok} {
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/reports/students/"+ids["studentA2"]+"/cover", tok, "").Code)
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/reports/students/"+ids["studentA2"]+"/cover-pdf", tok, "").Code)
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/reports/students/"+ids["studentA2"]+"/cover-docx", tok, "").Code)
			// Own / linked child succeeds
			assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/reports/students/"+ids["studentA1"]+"/cover", tok, "").Code)
			assert.Equal(t, http.StatusOK, doFase1Req(router, http.MethodGet, "/api/v1/reports/students/"+ids["studentA1"]+"/cover-pdf", tok, "").Code)
		}
	})

	// ── SEC-05 / D-02: Read & Write IDOR across health, attendances, report-notes, narratives, reflections, enrollments, evidences, completeness, checklist ──
	t.Run("SEC-05_D02_intra_school_read_and_write_scoping", func(t *testing.T) {
		for roleName, tok := range map[string]string{"siswa": siswaA1Tok, "orang_tua": ortuA1Tok} {
			// Probing another student returns 404
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/student-health?student_id="+ids["studentA2"], tok, "").Code, roleName+" health probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/attendances?student_id="+ids["studentA2"], tok, "").Code, roleName+" attendances probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/report-notes?student_id="+ids["studentA2"], tok, "").Code, roleName+" report-notes probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/development-narratives?student_id="+ids["studentA2"]+"&academic_year=2026/2027&semester=1", tok, "").Code, roleName+" narratives probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/parent-reflections?student_id="+ids["studentA2"], tok, "").Code, roleName+" reflections probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/enrollments?student_id="+ids["studentA2"], tok, "").Code, roleName+" enrollments probe")
			assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/student-evidences?student_id="+ids["studentA2"], tok, "").Code, roleName+" evidences probe")

			// Staff-only endpoints return 403
			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/grades/completeness?class_id="+ids["classA1"]+"&academic_year=2026/2027&semester=1", tok, "").Code, roleName+" completeness")
			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/reports/classes/"+ids["classA1"]+"/checklist?academic_year=2026/2027&semester=1", tok, "").Code, roleName+" checklist")

			// Unfiltered list endpoints return ONLY own/linked studentA1, NEVER studentA2
			wH := doFase1Req(router, http.MethodGet, "/api/v1/student-health", tok, "")
			assert.Equal(t, http.StatusOK, wH.Code)
			assert.Contains(t, wH.Body.String(), "Sehat A1")
			assert.NotContains(t, wH.Body.String(), "Medis Rahasia A2")

			wN := doFase1Req(router, http.MethodGet, "/api/v1/report-notes", tok, "")
			assert.Equal(t, http.StatusOK, wN.Code)
			assert.Contains(t, wN.Body.String(), "Catatan A1")
			assert.NotContains(t, wN.Body.String(), "Catatan Rahasia A2")

			wR := doFase1Req(router, http.MethodGet, "/api/v1/parent-reflections", tok, "")
			assert.Equal(t, http.StatusOK, wR.Code)
			assert.Contains(t, wR.Body.String(), "Refleksi A1")
			assert.NotContains(t, wR.Body.String(), "Refleksi Rahasia A2")
		}

		// guru_mapel denied 403 on ALL homeroom-owned writes (even for students in their assigned classA1!)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/attendances", mapelMathTok, `{"student_id":"`+ids["studentA1"]+`","academic_year":"2026/2027","semester":1,"present_days":10}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/report-notes", mapelMathTok, `{"student_id":"`+ids["studentA1"]+`","academic_year":"2026/2027","semester":1,"homeroom_comment":"x"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/student-health", mapelMathTok, `{"student_id":"`+ids["studentA1"]+`","academic_year":"2026/2027","semester":1,"period":1}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/student-health/bulk", mapelMathTok, `{"items":[{"student_id":"`+ids["studentA1"]+`","academic_year":"2026/2027","semester":1,"period":1}]}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodDelete, "/api/v1/student-health/"+healthA1ID, mapelMathTok, "").Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/parent-reflections", mapelMathTok, `{"student_id":"`+ids["studentA1"]+`","academic_year":"2026/2027","semester":1,"reflection":"x"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/parent-reflections/"+reflA1ID+"/confirm", mapelMathTok, "").Code)

		// guru_mapel denied 403 on narratives/evidences for unassigned subject (subjBioA) or unassigned class (studentA2)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/development-narratives/manual", mapelMathTok, `{"student_id":"`+ids["studentA1"]+`","book_id":"`+ids["subjBioA"]+`","academic_year":"2026/2027","semester":1,"final_text":"hijack"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/development-narratives/"+narA1BioID, mapelMathTok, `{"final_text":"hijack"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/development-narratives/"+narA1BioID+"/reset", mapelMathTok, `{}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/student-evidences/"+evA1BioID, mapelMathTok, `{"caption":"hijack","display_order":1}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodDelete, "/api/v1/student-evidences/"+evA1BioID, mapelMathTok, "").Code)

		// wali_kelas (homeroom of classA1) denied 403 when mutating records for studentA2 (classA2)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/attendances", waliA1Tok, `{"student_id":"`+ids["studentA2"]+`","academic_year":"2026/2027","semester":1,"present_days":10}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/report-notes", waliA1Tok, `{"student_id":"`+ids["studentA2"]+`","academic_year":"2026/2027","semester":1,"homeroom_comment":"x"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/student-health", waliA1Tok, `{"student_id":"`+ids["studentA2"]+`","academic_year":"2026/2027","semester":1,"period":1}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodDelete, "/api/v1/student-health/"+healthA2ID, waliA1Tok, "").Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/parent-reflections", waliA1Tok, `{"student_id":"`+ids["studentA2"]+`","academic_year":"2026/2027","semester":1,"reflection":"x"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, "/api/v1/parent-reflections/"+reflA2ID+"/confirm", waliA1Tok, "").Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/development-narratives/"+narA2BioID, waliA1Tok, `{"final_text":"hijack"}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPut, "/api/v1/student-evidences/"+evA2BioID, waliA1Tok, `{"caption":"hijack","display_order":1}`).Code)
		assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodDelete, "/api/v1/student-evidences/"+evA2BioID, waliA1Tok, "").Code)

		// wali_kelas denied 404 on unassigned classA2 checklist & completeness
		assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/reports/classes/"+ids["classA2"]+"/checklist?academic_year=2026/2027&semester=1", waliA1Tok, "").Code)
		assert.Equal(t, http.StatusNotFound, doFase1Req(router, http.MethodGet, "/api/v1/grades/completeness?class_id="+ids["classA2"]+"&academic_year=2026/2027&semester=1", waliA1Tok, "").Code)
	})

	// ── SEC-06: All 5 setup endpoints restricted to super_admin / admin ──
	t.Run("SEC-06_setup_routes_admin_only", func(t *testing.T) {
		setupPaths := []string{
			"/api/v1/pai/setup",
			"/api/v1/ppra/setup",
			"/api/v1/kokurikuler/setup",
			"/api/v1/mulok/setup",
			"/api/v1/extracurricular/setup",
		}
		payload := `{"class_id":"` + ids["classA1"] + `"}`
		for _, path := range setupPaths {
			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, path, mapelMathTok, payload).Code, "guru_mapel "+path)
			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodPost, path, waliA1Tok, payload).Code, "wali_kelas "+path)
		}
	})

	// ── D-04 & D-06: /reports/summary scoped for siswa & orang_tua; class-bulk PDF denied (403) ──
	t.Run("D-04_D-06_reports_summary_scoped_and_class_pdf_forbidden", func(t *testing.T) {
		for roleName, tok := range map[string]string{"siswa": siswaA1Tok, "orang_tua": ortuA1Tok} {
			wSum := doFase1Req(router, http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1", tok, "")
			assert.Equal(t, http.StatusOK, wSum.Code, roleName+" summary: "+wSum.Body.String())
			assert.Contains(t, wSum.Body.String(), ids["studentA1"])
			assert.NotContains(t, wSum.Body.String(), ids["studentA2"], roleName+" must not see classmates")
			assert.NotContains(t, wSum.Body.String(), ids["studentB1"], roleName+" must not see other schools")

			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/reports/classes/"+ids["classA1"]+"/pdf?academic_year=2026/2027&semester=1", tok, "").Code, roleName+" class pdf")
			assert.Equal(t, http.StatusForbidden, doFase1Req(router, http.MethodGet, "/api/v1/reports/categories/pai/classes/"+ids["classA1"]+"/pdf?academic_year=2026/2027&semester=1", tok, "").Code, roleName+" category class pdf")
		}
	})

	// ── SEC-07, SEC-08, SEC-09, SEC-10, SEC-11, SEC-12 ──
	t.Run("SEC-07_user_password_json_omitted", func(t *testing.T) {
		u := models.User{Username: "u1", Password: "hashed-password"}
		b, err := json.Marshal(u)
		assert.NoError(t, err)
		assert.NotContains(t, string(b), "hashed-password")
		assert.NotContains(t, string(b), `"password"`)
	})

	t.Run("SEC-08_school_profile_and_media_sensitive_assets_restricted", func(t *testing.T) {
		for _, tok := range []string{siswaA1Tok, ortuA1Tok, mapelMathTok} {
			wProf := doFase1Req(router, http.MethodGet, "/api/v1/schools/profile", tok, "")
			assert.Equal(t, http.StatusOK, wProf.Code)
			assert.NotContains(t, wProf.Body.String(), "TOP_SECRET_SIGN")
			assert.NotContains(t, wProf.Body.String(), "TOP_SECRET_STAMP")
			assert.NotContains(t, wProf.Body.String(), "cover.docx")
			assert.NotContains(t, wProf.Body.String(), "tahunan_standar")
		}
		// Admin and wali_kelas retain access
		wAdminProf := doFase1Req(router, http.MethodGet, "/api/v1/schools/profile", adminATok, "")
		assert.Equal(t, http.StatusOK, wAdminProf.Code)
		assert.Contains(t, wAdminProf.Body.String(), "TOP_SECRET_SIGN")

		db := newFase1TestDB(store)
		for _, scope := range []string{models.MediaScopeSchoolStamp, models.MediaScopeHeadmasterSign, models.MediaScopeCoverDocx} {
			obj := models.MediaObject{SchoolID: sA, Scope: scope}
			assert.False(t, canAccessMediaObject(db, ActorContext{UserID: ids["siswaUserA1"], Role: auth.RoleSiswa, SchoolID: &sA}, obj))
			assert.False(t, canAccessMediaObject(db, ActorContext{UserID: ids["orangTuaA1"], Role: auth.RoleOrangTua, SchoolID: &sA}, obj))
			assert.False(t, canAccessMediaObject(db, ActorContext{UserID: ids["guruMapelA"], Role: auth.RoleGuruMapel, SchoolID: &sA}, obj))
			assert.True(t, canAccessMediaObject(db, ActorContext{UserID: ids["waliA1"], Role: auth.RoleWaliKelas, SchoolID: &sA}, obj))
			assert.True(t, canAccessMediaObject(db, ActorContext{UserID: ids["adminA"], Role: auth.RoleAdmin, SchoolID: &sA}, obj))
		}
	})

	t.Run("SEC-09_teaching_assignments_and_schedules_strip_teacher_pii", func(t *testing.T) {
		wTA := doFase1Req(router, http.MethodGet, "/api/v1/teaching-assignments", mapelMathTok, "")
		assert.Equal(t, http.StatusOK, wTA.Code)
		assert.NotContains(t, wTA.Body.String(), "@secret.sch.id")
		assert.NotContains(t, wTA.Body.String(), "198001012010011001")
		assert.NotContains(t, wTA.Body.String(), "081234567899")

		wSched := doFase1Req(router, http.MethodGet, "/api/v1/schedules", siswaA1Tok, "")
		assert.Equal(t, http.StatusOK, wSched.Code)
		assert.NotContains(t, wSched.Body.String(), "@secret.sch.id")
		assert.NotContains(t, wSched.Body.String(), "198001012010011001")
		assert.NotContains(t, wSched.Body.String(), "081234567899")
	})

	t.Run("SEC-10_media_content_disposition_attachment_for_non_images_and_lms_scopes", func(t *testing.T) {
		db := newFase1TestDB(store)
		memDrv := newMemStorageDriver()
		repo := &mediaRepository{DB: db, Storage: memDrv, DriverName: "filesystem"}

		pdfID := "9a000000-0000-0000-0000-000000000001"
		pdfKey := sA + "/lms_material/" + pdfID + ".pdf"
		memDrv.objects[pdfKey] = []byte("%PDF-1.4\n%%EOF")
		classA1 := ids["classA1"]
		store.mediaObjects = append(store.mediaObjects, models.MediaObject{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: pdfID}, SchoolID: sA, Scope: models.MediaScopeLMSMaterial,
			OwnerEntityType: "class", OwnerEntityID: &classA1, StorageDriver: "filesystem", ObjectKey: pdfKey,
			OriginalName: "modul.pdf", MimeType: "application/pdf", SizeBytes: int64(len(memDrv.objects[pdfKey])), SHA256: "pdfhash",
		})

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/media/"+pdfID+"/stream", nil)
		c.Params = gin.Params{{Key: "id", Value: pdfID}}
		c.Set("role", auth.RoleAdmin)
		c.Set("user_id", ids["adminA"])
		c.Set("school_id", &sA)
		repo.Stream(c)
		assert.Equal(t, http.StatusOK, w.Code)
		assert.True(t, strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment;"))
	})

	t.Run("SEC-11_untrusted_x_forwarded_for_ignored_when_TRUSTED_PROXIES_unset", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/"+ids["guruMapelA"]+"/impersonate", nil)
		req.RemoteAddr = "198.51.100.77:54321"
		req.Header.Set("X-Forwarded-For", "1.2.3.4")
		req.Header.Set("X-API-Key", "fase1-api-key")
		req.Header.Set("Authorization", "Bearer "+adminATok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
		lastAudit := store.auditLogs[len(store.auditLogs)-1]
		assert.Equal(t, "198.51.100.77", lastAudit.IPAddress, "spoofed X-Forwarded-For must be ignored when TRUSTED_PROXIES is unset")
	})

	t.Run("SEC-12_oversized_excel_and_docx_uploads_rejected_413", func(t *testing.T) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, err := mw.CreateFormFile("file", "huge.csv")
		assert.NoError(t, err)
		_, err = part.Write(bytes.Repeat([]byte("a"), maxTabularUploadSize+1024))
		assert.NoError(t, err)
		assert.NoError(t, mw.Close())

		req := httptest.NewRequest(http.MethodPost, "/api/v1/excel/import/students", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req.Header.Set("X-API-Key", "fase1-api-key")
		req.Header.Set("Authorization", "Bearer "+adminATok)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		assert.Equal(t, http.StatusRequestEntityTooLarge, w.Code)
	})
}
