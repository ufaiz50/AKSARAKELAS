package api

import (
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func createAndRedeemStudentToken(t *testing.T, env *fase2TestEnv, teacherJWT string, taID *string, allowMulti bool) (sessionID, studentA1TokenPlain, studentA1JWT string) {
	t.Helper()
	payload := map[string]any{
		"academic_year_id":   env.IDs["ayA"],
		"semester_id":        env.IDs["semA"],
		"class_id":           env.IDs["classA"],
		"session_type":       "lms_class",
		"title":              "Sesi Uji Stage 3",
		"expires_at":         time.Now().UTC().Add(3 * time.Hour),
		"allow_multi_redeem": allowMulti,
	}
	if taID != nil {
		payload["teaching_assignment_id"] = *taID
	}
	wSess := env.doJSON(http.MethodPost, "/api/v1/student-sessions", teacherJWT, payload)
	assert.Equal(t, http.StatusCreated, wSess.Code, wSess.Body.String())
	var sessResp struct {
		Data struct{ ID string } `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp))
	sessionID = sessResp.Data.ID

	wGen := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/generate", teacherJWT, map[string]any{})
	assert.Equal(t, http.StatusCreated, wGen.Code, wGen.Body.String())
	var genResp struct {
		Data struct {
			Cards []struct {
				StudentID  string `json:"student_id"`
				TokenPlain string `json:"token_plain"`
			} `json:"cards"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGen.Body.Bytes(), &genResp))
	for _, c := range genResp.Data.Cards {
		if c.StudentID == env.IDs["studentA1"] {
			studentA1TokenPlain = c.TokenPlain
		}
	}
	assert.NotEmpty(t, studentA1TokenPlain)

	if !allowMulti {
		return sessionID, studentA1TokenPlain, ""
	}

	wRedeem := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
		"token": studentA1TokenPlain,
	})
	assert.Equal(t, http.StatusOK, wRedeem.Code, wRedeem.Body.String())
	var redResp struct {
		Token string `json:"token"`
	}
	assert.NoError(t, json.Unmarshal(wRedeem.Body.Bytes(), &redResp))
	assert.NotEmpty(t, redResp.Token)
	return sessionID, studentA1TokenPlain, redResp.Token
}

func TestFase2_Stage3_SEC02_RotateAndRevokeRejectNonEnrolledStudents(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]
	sessionID, _, _ := createAndRedeemStudentToken(t, env, guruMathJWT, &taMath, true)

	// studentA3 is in schoolA but enrolled in classA2 (NOT sess.ClassID=classA) -> 404!
	wRotOtherClass := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentA3"]+"/rotate", guruMathJWT, nil)
	assert.Equal(t, http.StatusNotFound, wRotOtherClass.Code, wRotOtherClass.Body.String())

	wRevOtherClass := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentA3"]+"/revoke", guruMathJWT, map[string]any{"reason": "test"})
	assert.Equal(t, http.StatusNotFound, wRevOtherClass.Code, wRevOtherClass.Body.String())

	// studentB1 is in another school -> 404!
	wRotOtherSchool := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentB1"]+"/rotate", guruMathJWT, nil)
	assert.Equal(t, http.StatusNotFound, wRotOtherSchool.Code)

	wRevOtherSchool := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentB1"]+"/revoke", guruMathJWT, map[string]any{"reason": "test"})
	assert.Equal(t, http.StatusNotFound, wRevOtherSchool.Code)

	// Enrolled studentA1 still rotates and revokes with 200!
	wRotOK := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentA1"]+"/rotate", guruMathJWT, nil)
	assert.Equal(t, http.StatusOK, wRotOK.Code, wRotOK.Body.String())

	wRevOK := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentA1"]+"/revoke", guruMathJWT, map[string]any{"reason": "lost_card"})
	assert.Equal(t, http.StatusOK, wRevOK.Code, wRevOK.Body.String())
}

func TestFase2_Stage3_SEC01_TokenSessionRouteAllowlistMediaScopeAndAttendanceTAScope(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPAJWT := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	waliJWT := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])

	taMath := env.IDs["taMath"]
	_, _, tokJWT := createAndRedeemStudentToken(t, env, guruMathJWT, &taMath, true)

	// 1. Blocked non-LMS routes must return 403 Forbidden
	blocked := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/v1/students/" + env.IDs["studentA1"]},
		{http.MethodGet, "/api/v1/grades"},
		{http.MethodGet, "/api/v1/reports/students/" + env.IDs["studentA1"] + "/pdf"},
		{http.MethodGet, "/api/v1/attendances"},
		{http.MethodGet, "/api/v1/student-health"},
		{http.MethodGet, "/api/v1/student-evidences"},
		{http.MethodGet, "/api/v1/development-narratives"},
		{http.MethodGet, "/api/v1/me"},
		{http.MethodPost, "/api/v1/logout-all"},
		{http.MethodGet, "/api/v1/schools"},
	}
	for _, b := range blocked {
		w := env.doJSON(b.method, b.path, tokJWT, nil)
		assert.Equal(t, http.StatusForbidden, w.Code, "expected 403 on %s %s, got %d: %s", b.method, b.path, w.Code, w.Body.String())
	}

	// 2. Allowed LMS & supporting read paths succeed
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+taMath, tokJWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/schedules", tokJWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/schools/profile", tokJWT, nil).Code)

	// 3. Media upload restricted strictly to assignment_submission (403 for user_avatar)
	wAvatar := uploadMultipartViaRouter(t, env, tokJWT, map[string]string{"scope": "user_avatar"}, "a.png", validTinyPNGBytes)
	assert.Equal(t, http.StatusForbidden, wAvatar.Code, wAvatar.Body.String())

	wAssign := uploadMultipartViaRouter(t, env, tokJWT, map[string]string{"scope": "assignment_submission"}, "tugas.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusCreated, wAssign.Code, wAssign.Body.String())

	// 4. Attendance TA scoping: create homeroom_daily, taMath subject_session, and taIPA subject_session
	wHR := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", waliJWT, map[string]any{
		"academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "scope": "homeroom_daily", "session_date": "2026-12-10",
	})
	assert.Equal(t, http.StatusCreated, wHR.Code, wHR.Body.String())
	var hrResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wHR.Body.Bytes(), &hrResp))

	wMathSess := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", guruMathJWT, map[string]any{
		"academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "teaching_assignment_id": taMath,
		"scope": "subject_session", "session_date": "2026-12-10", "meeting_no": 1,
	})
	assert.Equal(t, http.StatusCreated, wMathSess.Code, wMathSess.Body.String())
	var mathResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wMathSess.Body.Bytes(), &mathResp))

	wIPASess := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", guruIPAJWT, map[string]any{
		"academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "teaching_assignment_id": env.IDs["taIPA"],
		"scope": "subject_session", "session_date": "2026-12-11", "meeting_no": 1,
	})
	assert.Equal(t, http.StatusCreated, wIPASess.Code, wIPASess.Body.String())
	var ipaResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wIPASess.Body.Bytes(), &ipaResp))

	// Record attendance in Math (2026-12-10 hadir) and IPA (2026-12-11 alfa)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+mathResp.Data.ID+"/records", guruMathJWT, map[string]any{
		"records": []map[string]any{{"student_id": env.IDs["studentA1"], "status": "hadir"}},
	}).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+ipaResp.Data.ID+"/records", guruIPAJWT, map[string]any{
		"records": []map[string]any{{"student_id": env.IDs["studentA1"], "status": "alfa"}},
	}).Code)

	// Token-session scoped to taMath MUST list ONLY taMath session!
	wList := env.doJSON(http.MethodGet, "/api/v1/lms/attendance/sessions?class_id="+env.IDs["classA"], tokJWT, nil)
	assert.Equal(t, http.StatusOK, wList.Code)
	assert.Contains(t, wList.Body.String(), mathResp.Data.ID)
	assert.NotContains(t, wList.Body.String(), hrResp.Data.ID)
	assert.NotContains(t, wList.Body.String(), ipaResp.Data.ID)

	// Direct GetSession on homeroom_daily or IPA -> 404, on Math -> 200
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/attendance/sessions/"+hrResp.Data.ID, tokJWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/attendance/sessions/"+ipaResp.Data.ID, tokJWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/attendance/sessions/"+mathResp.Data.ID, tokJWT, nil).Code)

	// Summary with homeroom_daily denied (403); derived_from_subjects sees ONLY taMath (hadir=1, alfa=0)
	qBase := "/api/v1/lms/attendance/summary?class_id=" + env.IDs["classA"] + "&academic_year_id=" + env.IDs["ayA"] + "&semester_id=" + env.IDs["semA"]
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, qBase+"&source=homeroom_daily", tokJWT, nil).Code)

	wSum := env.doJSON(http.MethodGet, qBase+"&source=derived_from_subjects", tokJWT, nil)
	assert.Equal(t, http.StatusOK, wSum.Code, wSum.Body.String())
	var sumResp struct {
		Data []struct {
			StudentID string `json:"student_id"`
			Hadir     int    `json:"hadir"`
			Alfa      int    `json:"alfa"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSum.Body.Bytes(), &sumResp))
	if assert.Len(t, sumResp.Data, 1) {
		assert.Equal(t, 1, sumResp.Data[0].Hadir)
		assert.Equal(t, 0, sumResp.Data[0].Alfa, "IPA attendance must NOT leak into Math-scoped token session summary")
	}
}

func TestFase2_Stage3_SEC03_AtomicSingleUseRaceAndSubscriptionDBErrorFailClosed(t *testing.T) {
	t.Run("concurrent_single_use_redemption_allows_exactly_one_200_and_rest_409", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
		taMath := env.IDs["taMath"]
		_, plainTok, _ := createAndRedeemStudentToken(t, env, guruMathJWT, &taMath, false)

		const workers = 8
		codes := make([]int, workers)
		var wg sync.WaitGroup
		wg.Add(workers)
		start := make(chan struct{})
		for i := 0; i < workers; i++ {
			idx := i
			go func() {
				defer wg.Done()
				<-start
				w := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
					"token": plainTok,
				})
				codes[idx] = w.Code
			}()
		}
		close(start)
		wg.Wait()

		var okCount, conflictCount int
		for _, code := range codes {
			switch code {
			case http.StatusOK:
				okCount++
			case http.StatusConflict:
				conflictCount++
			}
		}
		assert.Equal(t, 1, okCount, "single-use token MUST succeed exactly once under concurrency; codes=%v", codes)
		assert.Equal(t, workers-1, conflictCount, "all losing concurrent single-use redemptions MUST get 409; codes=%v", codes)
	})

	t.Run("INFO1_school_subscription_db_error_fails_closed_with_503", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
		taMath := env.IDs["taMath"]
		_, plainTok, _ := createAndRedeemStudentToken(t, env, guruMathJWT, &taMath, false)

		env.Store.onQueryHook = func(table, _ string, _ []driver.NamedValue) error {
			if table == "schools" {
				return errors.New("simulated pg connection reset")
			}
			return nil
		}
		defer func() { env.Store.onQueryHook = nil }()

		w := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
			"token": plainTok,
		})
		assert.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
	})
}

func TestFase2_Stage3_SEC05_And_D05_CrossTeacherMediaHijackBlockedAndInlineMediaRebound(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPAJWT := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswa1JWT := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parent1JWT := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// 1. Guru IPA uploads an unowned lms_material PNG
	wIPAUp := uploadMultipartViaRouter(t, env, guruIPAJWT, map[string]string{"scope": "lms_material"}, "ipa-secret.png", validTinyPNGBytes)
	assert.Equal(t, http.StatusCreated, wIPAUp.Code)
	var ipaUpResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wIPAUp.Body.Bytes(), &ipaUpResp))
	ipaMediaID := ipaUpResp.Data.ID

	// 2. Guru Math attempts to hijack Guru IPA's unowned media via media_object_id -> 403!
	wHijackMat := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"title": "Hijack Test", "content_type": "file", "media_object_id": ipaMediaID, "status": "published",
	})
	assert.Equal(t, http.StatusForbidden, wHijackMat.Code, wHijackMat.Body.String())

	// 3. Guru Math attempts to hijack Guru IPA's media via inline <img> in material, announcement, and assignment -> 403!
	hijackHTML := `<p>Diagram</p><img src="/api/v1/media/` + ipaMediaID + `/stream" alt="x">`
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"title": "Hijack Inline", "content_type": "rich_text", "body_html": hijackHTML, "status": "published",
	}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/announcements", guruMathJWT, map[string]any{
		"title": "Hijack Ann", "body_html": hijackHTML,
	}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title": "Hijack Asgn", "instructions_html": hijackHTML, "status": "published",
	}).Code)

	// 4. D-05: Guru Math uploads own inline images and embeds them in Material, Announcement, and Assignment -> rebound & streamable by siswa & orang_tua!
	uploadOwnPNG := func(name string) string {
		w := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{"scope": "lms_material"}, name, validTinyPNGBytes)
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var r struct{ Data struct{ ID string } `json:"data"` }
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &r))
		return r.Data.ID
	}

	matImgID := uploadOwnPNG("mat-inline.png")
	annImgID := uploadOwnPNG("ann-inline.png")
	asgImgID := uploadOwnPNG("asg-inline.png")

	// Before binding, siswa cannot stream Guru Math's unowned image (404)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+matImgID+"/stream", siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+asgImgID+"/stream", siswa1JWT, nil).Code)

	// Create published Material with inline <img>
	wMat := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"title":        "Materi Gambar Inline",
		"content_type": "rich_text",
		"body_html":    `<p>Lihat gambar:</p><img src="/api/v1/media/` + matImgID + `/stream">`,
		"status":       "published",
	})
	assert.Equal(t, http.StatusCreated, wMat.Code, wMat.Body.String())
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+matImgID+"/stream", siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+matImgID+"/stream", parent1JWT, nil).Code)

	// Create Announcement with inline <img>
	wAnn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/announcements", guruMathJWT, map[string]any{
		"title":     "Pengumuman Bergambar",
		"body_html": `<p>Info:</p><img src="/api/v1/media/` + annImgID + `/stream">`,
	})
	assert.Equal(t, http.StatusCreated, wAnn.Code, wAnn.Body.String())
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+annImgID+"/stream", siswa1JWT, nil).Code)

	// Create DRAFT Assignment with inline <img> -> siswa gets 404 until published, then 200!
	wAsg := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title":             "Tugas Bergambar",
		"instructions_html": `<p>Kerjakan soal:</p><img src="/api/v1/media/` + asgImgID + `/stream">`,
		"status":            "draft",
	})
	assert.Equal(t, http.StatusCreated, wAsg.Code, wAsg.Body.String())
	var asgResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wAsg.Body.Bytes(), &asgResp))
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+asgImgID+"/stream", siswa1JWT, nil).Code, "draft assignment inline image must stay hidden from siswa")

	// Publish assignment (keeping same inline image owned by this assignment -> allowed!)
	wPub := env.doJSON(http.MethodPut, "/api/v1/lms/assignments/"+asgResp.Data.ID, guruMathJWT, map[string]any{
		"instructions_html": `<p>Soal final:</p><img src="/api/v1/media/` + asgImgID + `/stream">`,
		"status":            "published",
	})
	assert.Equal(t, http.StatusOK, wPub.Code, wPub.Body.String())
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+asgImgID+"/stream", siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+asgImgID+"/stream", parent1JWT, nil).Code)

	// Guru IPA still cannot steal Guru Math's already-bound matImgID (403)!
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taIPA"]+"/materials", guruIPAJWT, map[string]any{
		"title": "Steal Bound", "content_type": "file", "media_object_id": matImgID, "status": "published",
	}).Code)
}

func TestFase2_Stage3_SEC09_UnknownMediaOwnerTypeAndStudentPhotoValidation(t *testing.T) {
	env := setupFase2TestEnv(t)
	adminJWT := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

	// 1. Direct upload with unknown owner_entity_type -> 400 Bad Request
	wBadOwner := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{
		"scope":             "lms_material",
		"owner_entity_type": "lms_material",
		"owner_entity_id":   uuid.NewString(),
	}, "doc.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusBadRequest, wBadOwner.Code, wBadOwner.Body.String())

	wBogusOwner := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{
		"scope":             "lms_material",
		"owner_entity_type": "bogus_entity",
	}, "doc.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusBadRequest, wBogusOwner.Code, wBogusOwner.Body.String())

	// 2. CreateStudent & UpdateStudent reject SVG/HTML/disguised base64 foto with 415
	svgDataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg onload="alert(1)"/>`))
	disguisedPNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte(`<html><script>alert(1)</script></html>`))

	wCreateSVG := env.doJSON(http.MethodPost, "/api/v1/students", adminJWT, map[string]any{
		"nama": "Siswa XSS", "foto": svgDataURL,
	})
	assert.Equal(t, http.StatusUnsupportedMediaType, wCreateSVG.Code, wCreateSVG.Body.String())

	wCreateDisguised := env.doJSON(http.MethodPost, "/api/v1/students", adminJWT, map[string]any{
		"nama": "Siswa Disguised", "foto": disguisedPNG,
	})
	assert.Equal(t, http.StatusUnsupportedMediaType, wCreateDisguised.Code, wCreateDisguised.Body.String())

	wUpdateSVG := env.doJSON(http.MethodPut, "/api/v1/students/"+env.IDs["studentA1"], adminJWT, map[string]any{
		"nama": "Andi Pratama", "foto": svgDataURL,
	})
	assert.Equal(t, http.StatusUnsupportedMediaType, wUpdateSVG.Code, wUpdateSVG.Body.String())

	// Valid PNG data URL succeeds!
	validPNGDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(validTinyPNGBytes)
	wUpdateOK := env.doJSON(http.MethodPut, "/api/v1/students/"+env.IDs["studentA1"], adminJWT, map[string]any{
		"nama": "Andi Pratama", "foto": validPNGDataURL,
	})
	assert.Equal(t, http.StatusOK, wUpdateOK.Code, wUpdateOK.Body.String())
}

func TestFase2_Stage3_D01_AssignmentNullRubricJSONWritesNilNotEmptyString(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

	// Create assignment without rubric_json
	wCreate := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title":  "Tugas Tanpa Rubrik",
		"status": "published",
	})
	assert.Equal(t, http.StatusCreated, wCreate.Code, wCreate.Body.String())
	var createResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wCreate.Body.Bytes(), &createResp))

	rows := env.Store.rows("lms_assignments")
	found := false
	for _, r := range rows {
		if valStr(r["id"]) == createResp.Data.ID {
			found = true
			assert.Nil(t, r["rubric_json"], "omitted rubric_json must store SQL NULL (nil), never empty string")
		}
	}
	assert.True(t, found)

	// Set valid rubric, then clear with null -> must store nil (SQL NULL) again
	wSet := env.doJSON(http.MethodPut, "/api/v1/lms/assignments/"+createResp.Data.ID, guruMathJWT, map[string]any{
		"rubric_json": []map[string]any{{"criterion": "Ketepatan", "max_points": 100}},
	})
	assert.Equal(t, http.StatusOK, wSet.Code, wSet.Body.String())

	wClear := env.doJSON(http.MethodPut, "/api/v1/lms/assignments/"+createResp.Data.ID, guruMathJWT, map[string]any{
		"rubric_json": nil,
	})
	assert.Equal(t, http.StatusOK, wClear.Code, wClear.Body.String())

	rows = env.Store.rows("lms_assignments")
	for _, r := range rows {
		if valStr(r["id"]) == createResp.Data.ID {
			assert.Nil(t, r["rubric_json"], "null rubric_json update must write SQL NULL (nil)")
		}
	}
}

func TestFase2_Stage3_D09_And_INFO2_CompletedMaterialIDsAndUnpublishedModuleFiltering(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswa1JWT := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parent1JWT := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// Create 1 published module & 1 unpublished module
	pubTrue, pubFalse := true, false
	wModPub := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/modules", guruMathJWT, map[string]any{
		"title": "Bab 1 Terbit", "is_published": pubTrue,
	})
	assert.Equal(t, http.StatusCreated, wModPub.Code)
	var modPubResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wModPub.Body.Bytes(), &modPubResp))

	wModDraft := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/modules", guruMathJWT, map[string]any{
		"title": "Bab 2 Draft", "is_published": pubFalse,
	})
	assert.Equal(t, http.StatusCreated, wModDraft.Code)
	var modDraftResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wModDraft.Body.Bytes(), &modDraftResp))

	// Upload attachment for the hidden module's material
	wUp := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{"scope": "lms_material"}, "rahasia.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusCreated, wUp.Code)
	var upResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wUp.Body.Bytes(), &upResp))

	// Material 1 in published module
	wMat1 := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"module_id": modPubResp.Data.ID, "title": "Materi Terlihat", "content_type": "rich_text", "body_html": "<p>Halo</p>", "status": "published",
	})
	assert.Equal(t, http.StatusCreated, wMat1.Code)
	var mat1Resp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wMat1.Body.Bytes(), &mat1Resp))

	// Material 2 (status=published!) inside UNPUBLISHED module
	wMat2 := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"module_id": modDraftResp.Data.ID, "title": "Materi Di Modul Draft", "content_type": "file",
		"media_object_id": upResp.Data.ID, "status": "published",
	})
	assert.Equal(t, http.StatusCreated, wMat2.Code)
	var mat2Resp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wMat2.Body.Bytes(), &mat2Resp))

	// INFO 2: siswa & orang_tua MUST NOT see Material 2 in GetClassroom, GetMaterial, RecordProgress, or Stream!
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+mat2Resp.Data.ID, siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+mat2Resp.Data.ID, parent1JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodPost, "/api/v1/lms/materials/"+mat2Resp.Data.ID+"/progress", siswa1JWT, map[string]any{"status": "completed"}).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+upResp.Data.ID+"/stream", siswa1JWT, nil).Code)
	// Teacher CAN still view Material 2
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+mat2Resp.Data.ID, guruMathJWT, nil).Code)

	// D-09: Siswa marks Material 1 completed -> GET /lms/classrooms/:ta_id includes completed_material_ids=[mat1] and excludes mat2!
	assert.Equal(t, http.StatusCreated, env.doJSON(http.MethodPost, "/api/v1/lms/materials/"+mat1Resp.Data.ID+"/progress", siswa1JWT, map[string]any{"status": "completed"}).Code)

	wCls := env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], siswa1JWT, nil)
	assert.Equal(t, http.StatusOK, wCls.Code, wCls.Body.String())
	var clsResp struct {
		Data struct {
			Materials            []struct{ ID string } `json:"materials"`
			CompletedMaterialIDs []string              `json:"completed_material_ids"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wCls.Body.Bytes(), &clsResp))
	assert.Len(t, clsResp.Data.Materials, 1)
	assert.Equal(t, mat1Resp.Data.ID, clsResp.Data.Materials[0].ID)
	assert.Equal(t, []string{mat1Resp.Data.ID}, clsResp.Data.CompletedMaterialIDs)
}

func TestFase2_Stage3_INFO3_SyncToReportStrictRollsBackOnMidTransactionLock(t *testing.T) {
	env := setupFase2TestEnv(t)
	waliJWT := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])

	// Create homeroom_daily session & record attendance for both studentA1 and studentA2
	wSess := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", waliJWT, map[string]any{
		"academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "scope": "homeroom_daily", "session_date": "2026-12-10",
	})
	assert.Equal(t, http.StatusCreated, wSess.Code)
	var sessResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp))

	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+sessResp.Data.ID+"/records", waliJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA1"], "status": "hadir"},
			{"student_id": env.IDs["studentA2"], "status": "sakit"},
		},
	}).Code)

	// Inject mid-transaction finalization for studentA2 right after studentA1 is written inside the transaction:
	// First 2 queries on report_cards come from pre-tx computeClassAttendanceSummary (both unlocked).
	// On the 4th query on report_cards (2nd student inside tx), seed a finalized report_card for studentA2!
	rcChecks := 0
	env.Store.onQueryHook = func(table, query string, _ []driver.NamedValue) error {
		if table == "report_cards" && strings.Contains(strings.ToUpper(query), "SELECT") {
			rcChecks++
			if rcChecks == 4 {
				env.Store.tables["report_cards"] = append(env.Store.tables["report_cards"], map[string]driver.Value{
					"id":            uuid.NewString(),
					"school_id":     env.IDs["schoolA"],
					"student_id":    env.IDs["studentA2"],
					"academic_year": "2026/2027",
					"semester":      int64(1),
					"status":        "finalized",
					"is_locked":     true,
				})
			}
		}
		return nil
	}
	defer func() { env.Store.onQueryHook = nil }()

	wSync := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sync-report", waliJWT, map[string]any{
		"class_id":         env.IDs["classA"],
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"source":           "homeroom_daily",
		"strict":           true,
	})
	assert.Equal(t, http.StatusLocked, wSync.Code, wSync.Body.String())

	var syncResp struct {
		SyncedCount      int      `json:"synced_count"`
		LockedCount      int      `json:"locked_count"`
		LockedStudentIDs []string `json:"locked_student_ids"`
	}
	assert.NoError(t, json.Unmarshal(wSync.Body.Bytes(), &syncResp))
	assert.Equal(t, 0, syncResp.SyncedCount)
	assert.Equal(t, 1, syncResp.LockedCount)
	assert.Contains(t, syncResp.LockedStudentIDs, env.IDs["studentA2"])

	// Verify transaction rolled back: ZERO attendances rows persisted for studentA1!
	attRows := env.Store.rows("attendances")
	assert.Len(t, attRows, 0, "strict=true mid-tx lock must roll back studentA1 attendance write")
}
