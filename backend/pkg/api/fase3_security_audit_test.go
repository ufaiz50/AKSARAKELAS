package api

import (
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

// helper to create a simple published MCQ exam with 1 question and return (examID, examQuestionID, questionID).
func seedAudPublishedExam(
	t *testing.T,
	env *fase2TestEnv,
	guruTok, taID, subjID string,
	requireSessionToken bool,
	opensAt, closesAt time.Time,
	mediaObjID *string,
) (string, string, string) {
	t.Helper()
	qPayload := map[string]any{
		"subject_id":    subjID,
		"question_type": "mcq_single",
		"stem_html":     "<p>Berapakah 5 + 7?</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "12", "is_correct": true},
			{"key": "B", "text_html": "11", "is_correct": false},
		},
		"default_points":   10,
		"is_shared_school": false,
	}
	if mediaObjID != nil {
		qPayload["media_object_id"] = *mediaObjID
	}
	wQ := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, qPayload)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wQ.Code, wQ.Body.String()))
	var qResp struct{ Data models.CBTQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wQ.Body.Bytes(), &qResp)))

	wE := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+taID+"/exams", guruTok, map[string]any{
		"title":                 "Ujian Audit Keamanan",
		"assessment_category":   "sumatif",
		"duration_minutes":      60,
		"opens_at":              opensAt.Format(time.RFC3339),
		"closes_at":             closesAt.Format(time.RFC3339),
		"require_session_token": requireSessionToken,
		"show_result_mode":      models.CBTShowResultAfterSubmit,
		"show_correct_answers":  false,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wE.Code, wE.Body.String()))
	var eResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wE.Body.Bytes(), &eResp)))

	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+eResp.Data.ID+"/questions", guruTok, map[string]any{
		"items": []map[string]any{
			{"question_id": qResp.Data.ID, "points": 10},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code, wAttach.Body.String()))
	var attachResp struct{ Data []models.CBTExamQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAttach.Body.Bytes(), &attachResp)))

	wPub := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+eResp.Data.ID, guruTok, map[string]any{
		"status": models.CBTExamStatusPublished,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wPub.Code, wPub.Body.String()))

	return eResp.Data.ID, attachResp.Data[0].ID, qResp.Data.ID
}

// F3-AUD-01: Regular siswa password JWT MUST get 403 on active in-progress attempt GET/autosave/submit
// when exam.require_session_token == true, while still allowed to view submitted result afterwards.
func TestFase3_AUD01_RequireSessionTokenEnforcedOnActiveAttempt(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaRegularTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	now := time.Now().UTC()
	examID, eqID, _ := seedAudPublishedExam(t, env, guruTok, env.IDs["taMath"], env.IDs["subjMath"], true, now.Add(-10*time.Minute), now.Add(2*time.Hour), nil)

	// Mint single-use CBT token session and redeem for studentA1
	wSess := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examID+"/token-session", guruTok, map[string]any{
		"generate_tokens": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wSess.Code, wSess.Body.String()))
	var sessResp struct {
		Data struct {
			Cards []studentTokenCard `json:"cards"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp)))

	var plainTok string
	for _, card := range sessResp.Data.Cards {
		if card.StudentID == env.IDs["studentA1"] {
			plainTok = card.TokenPlain
		}
	}
	mustAssert(t, assert.NotEmpty(t, plainTok))

	wRedeem := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{"token": plainTok})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRedeem.Code, wRedeem.Body.String()))
	var redeemResp struct {
		Token string `json:"token"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRedeem.Body.Bytes(), &redeemResp)))
	cbtJWT := redeemResp.Token

	// Start attempt with cbt_exam JWT -> 201
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examID+"/attempts", cbtJWT, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code, wStart.Body.String()))
	var attResp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &attResp)))
	attemptID := attResp.Data.ID

	// Regular password siswa JWT MUST be rejected (403) on GET (in_progress), PUT /answers, and POST /submit!
	wRegGet := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attemptID, siswaRegularTok, nil)
	assert.Equal(t, http.StatusForbidden, wRegGet.Code, "regular password JWT must not read active attempt on token-gated exam")

	wRegSave := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attemptID+"/answers", siswaRegularTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqID, "answer": map[string]any{"selected_key": "A"}, "client_seq": 1},
		},
	})
	assert.Equal(t, http.StatusForbidden, wRegSave.Code, "regular password JWT must not autosave on token-gated exam")

	wRegSubmit := env.doJSON(http.MethodPost, "/api/v1/cbt/attempts/"+attemptID+"/submit", siswaRegularTok, nil)
	assert.Equal(t, http.StatusForbidden, wRegSubmit.Code, "regular password JWT must not submit on token-gated exam")

	// Valid cbt_exam JWT succeeds on GET, autosave, and submit
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attemptID, cbtJWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attemptID+"/answers", cbtJWT, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqID, "answer": map[string]any{"selected_key": "A"}, "client_seq": 1},
		},
	}).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPost, "/api/v1/cbt/attempts/"+attemptID+"/submit", cbtJWT, nil).Code)

	// Once submitted, regular password siswa JWT CAN review attempt & result (200 OK)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attemptID, siswaRegularTok, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attemptID+"/result", siswaRegularTok, nil).Code)
}

// F3-AUD-02: Generic POST /api/v1/student-sessions with session_type=cbt_exam enforces target_entity_id,
// CBT exam authorization, class match, and strict single-use (allow_multi_redeem=false).
func TestFase3_AUD02_GenericCreateSessionCBTExamHardening(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPATok := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])

	now := time.Now().UTC()
	examMathID, _, _ := seedAudPublishedExam(t, env, guruMathTok, env.IDs["taMath"], env.IDs["subjMath"], true, now.Add(-10*time.Minute), now.Add(2*time.Hour), nil)

	basePayload := func() map[string]any {
		return map[string]any{
			"academic_year_id": env.IDs["ayA"],
			"semester_id":      env.IDs["semA"],
			"class_id":         env.IDs["classA"],
			"session_type":     models.SessionTypeCBTExam,
			"title":            "Sesi CBT Generic",
			"expires_at":       now.Add(2 * time.Hour).Format(time.RFC3339),
		}
	}

	// 1. Missing target_entity_id -> 422
	p1 := basePayload()
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p1).Code)

	// 2. Non-UUID target_entity_id -> 422
	p2 := basePayload()
	p2["target_entity_id"] = "not-a-uuid"
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p2).Code)

	// 3. Unknown exam ID -> 404
	p3 := basePayload()
	p3["target_entity_id"] = uuid.NewString()
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p3).Code)

	// 4. Teacher B (guruIPA, same classA, different subject) cannot mint cbt_exam session for Teacher A's Math exam -> 403
	p4 := basePayload()
	p4["target_entity_id"] = examMathID
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruIPATok, p4).Code)

	// 5. Explicit allow_multi_redeem=true -> 422
	p5 := basePayload()
	p5["target_entity_id"] = examMathID
	p5["allow_multi_redeem"] = true
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p5).Code)

	// 6. Mismatched class_id (classA2 != taMath.ClassID) -> 422
	p6 := basePayload()
	p6["class_id"] = env.IDs["classA2"]
	p6["target_entity_id"] = examMathID
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p6).Code)

	// 7. Valid request by owning teacher (omitting allow_multi_redeem & teaching_assignment_id) -> 201 with forced single-use + bindings
	p7 := basePayload()
	p7["target_entity_id"] = examMathID
	wOK := env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathTok, p7)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wOK.Code, wOK.Body.String()))
	var sessResp struct{ Data models.StudentAccessSession }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wOK.Body.Bytes(), &sessResp)))
	assert.False(t, sessResp.Data.AllowMultiRedeem, "cbt_exam session MUST force allow_multi_redeem=false")
	assert.Equal(t, models.SessionTypeCBTExam, sessResp.Data.TargetEntityType)
	mustAssert(t, assert.NotNil(t, sessResp.Data.TeachingAssignmentID))
	assert.Equal(t, env.IDs["taMath"], *sessResp.Data.TeachingAssignmentID)
}

// F3-AUD-03 + F3-AUD-08: Tampered snapshot_hash returns 409 on preview & student/class PDF;
// empty finalized snapshot returns 500 (never falls back to live draft);
// all report preview/PDF/snapshot endpoints emit Cache-Control: private, no-store & nosniff headers.
func TestFase3_AUD03_AUD08_ReportSnapshotIntegrityEmptyNoFallbackAndHeaders(t *testing.T) {
	env := setupFase2TestEnv(t)
	seedCompleteKurmerSchoolProfile(env, env.IDs["schoolA"])
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])

	// Seed grades, attendance, notes for studentA1 & studentA2 so classA can finalize cleanly
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taMath"], env.IDs["classA"], env.IDs["subjMath"], env.IDs["studentA1"], "2026/2027", 1, 88, "Baik dalam Matematika.")
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taIPA"], env.IDs["classA"], env.IDs["subjIPA"], env.IDs["studentA1"], "2026/2027", 1, 90, "Sangat baik dalam IPA.")
	seedTermAttendanceAndNote(env, env.IDs["schoolA"], env.IDs["studentA1"], "2026/2027", 1, 1, 0, 0, "Terus pertahankan prestasi.")

	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taMath"], env.IDs["classA"], env.IDs["subjMath"], env.IDs["studentA2"], "2026/2027", 1, 82, "Cukup baik dalam Matematika.")
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taIPA"], env.IDs["classA"], env.IDs["subjIPA"], env.IDs["studentA2"], "2026/2027", 1, 84, "Baik dalam IPA.")
	seedTermAttendanceAndNote(env, env.IDs["schoolA"], env.IDs["studentA2"], "2026/2027", 1, 0, 1, 0, "Semangat belajar terus.")

	wFin := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wFin.Code, wFin.Body.String()))

	assertNoStoreHeaders := func(w *http.Header, label string) {
		assert.Equal(t, "private, no-store", w.Get("Cache-Control"), label+" Cache-Control")
		assert.Equal(t, "no-cache", w.Get("Pragma"), label+" Pragma")
		assert.Equal(t, "nosniff", w.Get("X-Content-Type-Options"), label+" X-Content-Type-Options")
	}

	// Verify F3-AUD-08 headers on all 4 endpoints when healthy
	wSnap := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", adminTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSnap.Code))
	hSnap := wSnap.Header()
	assertNoStoreHeaders(&hSnap, "snapshot")

	wPrev := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1", adminTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wPrev.Code))
	hPrev := wPrev.Header()
	assertNoStoreHeaders(&hPrev, "preview")

	wStuPDF := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wStuPDF.Code))
	hStuPDF := wStuPDF.Header()
	assertNoStoreHeaders(&hStuPDF, "student PDF")

	wClsPDF := env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wClsPDF.Code))
	hClsPDF := wClsPDF.Header()
	assertNoStoreHeaders(&hClsPDF, "class PDF")

	// F3-AUD-03 Part A: Tamper studentA1 snapshot_hash -> preview, student PDF, class PDF MUST return 409 Conflict
	var origHashA1 string
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["report_cards"] {
		if valStr(row["student_id"]) == env.IDs["studentA1"] {
			origHashA1 = valStr(row["snapshot_hash"])
			row["snapshot_hash"] = strings.Repeat("0", 64)
		}
	}
	env.Store.mu.Unlock()

	assert.Equal(t, http.StatusConflict, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusConflict, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusConflict, env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil).Code)

	// F3-AUD-03 Part B: Restore studentA1 hash, wipe studentA2 finalized snapshot to empty bytes -> MUST return 500 (never fall back to live draft!)
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["report_cards"] {
		if valStr(row["student_id"]) == env.IDs["studentA1"] {
			row["snapshot_hash"] = origHashA1
		}
		if valStr(row["student_id"]) == env.IDs["studentA2"] {
			row["snapshot"] = []byte{}
		}
	}
	env.Store.mu.Unlock()

	assert.Equal(t, http.StatusInternalServerError, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/snapshot?academic_year=2026/2027&semester=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusInternalServerError, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/preview?academic_year=2026/2027&semester=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusInternalServerError, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil).Code)
	assert.Equal(t, http.StatusInternalServerError, env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/pdf?academic_year=2026/2027&semester=1", adminTok, nil).Code)
}

// F3-AUD-04: Teacher B cannot attach Teacher A's private bank question (403) or cross-tenant learning_objective_id (422).
func TestFase3_AUD04_SetExamQuestionsPrivateBankAndCrossTenantLO(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPATok := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])

	// Teacher A creates a private question and a school-shared question
	createQ := func(shared bool, stem string) string {
		w := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruMathTok, map[string]any{
			"subject_id":    env.IDs["subjMath"],
			"question_type": "mcq_single",
			"stem_html":     stem,
			"options_json": []map[string]any{
				{"key": "A", "text_html": "Ya", "is_correct": true},
				{"key": "B", "text_html": "Tidak", "is_correct": false},
			},
			"is_shared_school": shared,
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()))
		var resp struct{ Data models.CBTQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)))
		return resp.Data.ID
	}
	privateQID := createQ(false, "<p>Soal Privat Guru A</p>")
	sharedQID := createQ(true, "<p>Soal Bersama Sekolah</p>")

	// Teacher B creates an exam on taIPA
	now := time.Now().UTC()
	wE := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taIPA"]+"/exams", guruIPATok, map[string]any{
		"title":            "Ujian IPA",
		"duration_minutes": 45,
		"opens_at":         now.Add(-5 * time.Minute).Format(time.RFC3339),
		"closes_at":        now.Add(1 * time.Hour).Format(time.RFC3339),
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wE.Code, wE.Body.String()))
	var eResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wE.Body.Bytes(), &eResp)))

	// 1. Teacher B attempts to attach Teacher A's private question -> 403 Forbidden
	wPriv := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+eResp.Data.ID+"/questions", guruIPATok, map[string]any{
		"items": []map[string]any{
			{"question_id": privateQID, "points": 10},
		},
	})
	assert.Equal(t, http.StatusForbidden, wPriv.Code)

	// 2. Teacher B attempts to attach shared question with School B's learning_objective_id -> 422
	wCrossLO := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+eResp.Data.ID+"/questions", guruIPATok, map[string]any{
		"items": []map[string]any{
			{"question_id": sharedQID, "points": 10, "learning_objective_id": env.IDs["subjB"]},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wCrossLO.Code)

	// 3. Teacher B attaches shared question with School A's valid learning_objective_id -> 200 OK
	wOK := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+eResp.Data.ID+"/questions", guruIPATok, map[string]any{
		"items": []map[string]any{
			{"question_id": sharedQID, "points": 10, "learning_objective_id": env.IDs["subjIPA"]},
		},
	})
	assert.Equal(t, http.StatusOK, wOK.Code)
}

// F3-AUD-05: Pre-open and token-gated active cbt_question_media blocked for regular siswa/orang_tua.
func TestFase3_AUD05_CBTQuestionMediaPreOpenAndTokenGatedDenied(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parentTok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	uploadPNG := func() string {
		w := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "q.png", validTinyPNGBytes)
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()))
		var resp struct{ Data models.MediaObject }
		mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)))
		return resp.Data.ID
	}

	now := time.Now().UTC()

	// Case 1: Published exam that has NOT opened yet (opens_at = +1h, require_session_token = false)
	mediaPreOpen := uploadPNG()
	seedAudPublishedExam(t, env, guruTok, env.IDs["taMath"], env.IDs["subjMath"], false, now.Add(1*time.Hour), now.Add(2*time.Hour), &mediaPreOpen)

	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaPreOpen+"/stream", siswaTok, nil).Code, "siswa must not stream cbt_question_media before opens_at")
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaPreOpen+"/stream", parentTok, nil).Code, "orang_tua must not stream cbt_question_media before opens_at")
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaPreOpen+"/stream", guruTok, nil).Code, "teacher may still access question media")

	// Case 2: Published exam currently open with require_session_token=true
	mediaTokenGated := uploadPNG()
	examGatedID, _, _ := seedAudPublishedExam(t, env, guruTok, env.IDs["taMath"], env.IDs["subjMath"], true, now.Add(-10*time.Minute), now.Add(1*time.Hour), &mediaTokenGated)

	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaTokenGated+"/stream", siswaTok, nil).Code, "regular password siswa must not stream token-gated cbt_question_media during active exam")
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaTokenGated+"/stream", parentTok, nil).Code, "parent must not stream token-gated cbt_question_media during active exam")

	// Mint valid cbt_exam token for examGatedID -> 200 OK
	wSess := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examGatedID+"/token-session", guruTok, map[string]any{"generate_tokens": true})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wSess.Code))
	var sr struct {
		Data struct {
			Cards []studentTokenCard `json:"cards"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sr)))
	var tokPlain string
	for _, card := range sr.Data.Cards {
		if card.StudentID == env.IDs["studentA1"] {
			tokPlain = card.TokenPlain
		}
	}
	wRed := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{"token": tokPlain})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRed.Code))
	var rr struct{ Token string }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRed.Body.Bytes(), &rr)))
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaTokenGated+"/stream", rr.Token, nil).Code, "valid cbt_exam token must stream its exam question media")

	// Case 3: Once exam window closes (closes_at in the past), regular siswa can stream media to review results -> 200 OK
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["cbt_exams"] {
		if valStr(row["id"]) == examGatedID {
			row["closes_at"] = now.Add(-1 * time.Minute)
		}
	}
	env.Store.mu.Unlock()
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaTokenGated+"/stream", siswaTok, nil).Code, "regular siswa may access media after exam closes")
}

// F3-AUD-06: School.Logo rejects javascript:/SVG/external URLs on PUT /schools/profile,
// and safeURL in Kurmer v2 HTML renderer strips unsafe URLs.
func TestFase3_AUD06_SchoolLogoValidationAndSafeURLHardening(t *testing.T) {
	env := setupFase2TestEnv(t)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])

	svgDataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg onload="alert(1)"/>`))
	fakePNGDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(`<html><script>alert(1)</script></html>`))
	validPNGDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(validTinyPNGBytes)
	validMediaURL := "/api/v1/media/" + uuid.NewString() + "/stream"

	// API validation on PUT /api/v1/schools/profile
	for _, badLogo := range []string{
		"javascript:alert(1)",
		svgDataURL,
		fakePNGDataURL,
		"https://evil.example/tracker.png",
		"http://169.254.169.254/latest/meta-data/",
	} {
		w := env.doJSON(http.MethodPut, "/api/v1/schools/profile", adminTok, map[string]any{
			"school_name": "SMP Negeri 1 Aksara",
			"logo":        badLogo,
		})
		assert.Equal(t, http.StatusUnsupportedMediaType, w.Code, "must reject unsafe school logo: %s", badLogo)
	}

	// Valid internal media URL and valid PNG data URI accepted
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/schools/profile", adminTok, map[string]any{
		"school_name": "SMP Negeri 1 Aksara",
		"logo":        validMediaURL,
	}).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/schools/profile", adminTok, map[string]any{
		"school_name": "SMP Negeri 1 Aksara",
		"logo":        validPNGDataURL,
	}).Code)

	// Defense-in-depth in safeURL + HTML rendering
	assert.Equal(t, "", string(sanitizeReportImageURL("javascript:alert(1)")))
	assert.Equal(t, "", string(sanitizeReportImageURL(svgDataURL)))
	assert.Equal(t, "", string(sanitizeReportImageURL("https://evil.example/a.png")))
	assert.Equal(t, validMediaURL, string(sanitizeReportImageURL(validMediaURL)))
	assert.Equal(t, validPNGDataURL, string(sanitizeReportImageURL(validPNGDataURL)))

	snap := KurmerReportSnapshotV2{
		School: KurmerSnapshotSchool{
			Name:                   "SMP Test",
			Jenjang:                "SMP",
			Logo:                   "javascript:alert(1)",
			ReportWatermarkEnabled: true,
		},
		Student: KurmerSnapshotStudent{Name: "Andi"},
	}
	htmlOut, err := renderKurmerV2HTML(snap, ReportPaperA4)
	mustAssert(t, assert.NoError(t, err))
	assert.NotContains(t, htmlOut, "javascript:alert(1)")
	assert.NotContains(t, htmlOut, `<img src=""`)

	snap.School.Logo = svgDataURL
	htmlSVG, err := renderKurmerV2HTML(snap, ReportPaperA4)
	mustAssert(t, assert.NoError(t, err))
	assert.NotContains(t, htmlSVG, "data:image/svg+xml")
}

// F3-AUD-07: Per-user rate limit (10 req/min/user) on descriptions/generate AND 32KB per-answer cap on CBT autosave.
func TestFase3_AUD07_DescriptionGenRateLimitAndCBTAnswerSizeCap(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPATok := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	// Part 1: 32KB per-answer byte cap in AutosaveAnswers
	now := time.Now().UTC()
	examID, eqID, _ := seedAudPublishedExam(t, env, guruMathTok, env.IDs["taMath"], env.IDs["subjMath"], false, now.Add(-10*time.Minute), now.Add(2*time.Hour), nil)
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code, wStart.Body.String()))
	var attResp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &attResp)))

	oversized := strings.Repeat("A", 32769)
	wOver := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attResp.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqID, "answer": map[string]any{"text": oversized}, "client_seq": 1},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wOver.Code, "oversized >32KB CBT answer must return 422")

	// Normal payload within 32KB succeeds
	wNormal := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attResp.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqID, "answer": map[string]any{"selected_key": "A"}, "client_seq": 2},
		},
	})
	assert.Equal(t, http.StatusOK, wNormal.Code)

	// Part 2: 10 req/min/user rate limiter on POST /gradebook/classrooms/:ta_id/descriptions/generate
	for i := 0; i < 10; i++ {
		w := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+env.IDs["taMath"]+"/descriptions/generate", guruMathTok, map[string]any{
			"mode": "template",
		})
		assert.NotEqual(t, http.StatusTooManyRequests, w.Code, "request %d/10 should not be rate-limited", i+1)
	}
	w11 := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+env.IDs["taMath"]+"/descriptions/generate", guruMathTok, map[string]any{
		"mode": "template",
	})
	assert.Equal(t, http.StatusTooManyRequests, w11.Code, "11th request within 1 min for same user must return 429")

	// Another user (guruIPA) has an independent bucket -> not throttled!
	wOtherUser := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+env.IDs["taIPA"]+"/descriptions/generate", guruIPATok, map[string]any{
		"mode": "template",
	})
	assert.NotEqual(t, http.StatusTooManyRequests, wOtherUser.Code, "different user must have separate rate-limit bucket")
}

// F3-AUD-09 (#1): Concurrent StartAttempt hitting unique constraint on (exam_id, student_id, attempt_no)
// recovers idempotently by returning the existing in_progress attempt (200 OK) instead of HTTP 500.
func TestFase3_AUD09_ConcurrentStartAttemptUniqueConstraintRecovery(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	now := time.Now().UTC()
	examID, eqID, _ := seedAudPublishedExam(t, env, guruTok, env.IDs["taMath"], env.IDs["subjMath"], false, now.Add(-10*time.Minute), now.Add(2*time.Hour), nil)

	winnerAttemptID := uuid.NewString()
	orderJSONBytes, _ := json.Marshal([]cbtFrozenQuestionOrderItem{{ExamQuestionID: eqID}})
	var injected atomic.Bool
	var seeded atomic.Bool

	// Simulate race: right when StartAttempt runs INSERT INTO "cbt_attempts", another goroutine has already
	// committed the winning in_progress row and Postgres raises SQLSTATE 23505. After GORM rolls back the
	// failed implicit INSERT transaction, the winning row is visible to the recovery SELECT.
	env.Store.onQueryHook = func(table, query string, _ []driver.NamedValue) error {
		upper := strings.ToUpper(strings.TrimSpace(query))
		if table == "cbt_attempts" && strings.HasPrefix(upper, "INSERT") && injected.CompareAndSwap(false, true) {
			return fmt.Errorf(`ERROR: duplicate key value violates unique constraint "uq_cbt_attempt_exam_student_no" (SQLSTATE 23505)`)
		}
		if table == "cbt_attempts" && strings.HasPrefix(upper, "SELECT") && injected.Load() && seeded.CompareAndSwap(false, true) {
			env.Store.tables["cbt_attempts"] = append(env.Store.tables["cbt_attempts"], map[string]driver.Value{
				"id":                  winnerAttemptID,
				"school_id":           env.IDs["schoolA"],
				"exam_id":             examID,
				"student_id":          env.IDs["studentA1"],
				"attempt_no":          int64(1),
				"seed":                int64(42),
				"question_order_json": string(orderJSONBytes),
				"status":              models.CBTAttemptStatusInProgress,
				"started_at":          now,
				"expires_at":          now.Add(60 * time.Minute),
				"max_score":           float64(10),
			})
		}
		return nil
	}

	w := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, w.Code, "concurrent StartAttempt unique violation must recover with 200 OK, body: %s", w.Body.String()))

	var resp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)))
	assert.Equal(t, winnerAttemptID, resp.Data.ID)
	assert.Equal(t, models.CBTAttemptStatusInProgress, resp.Data.Status)
}
