package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/stretchr/testify/assert"
)

func uploadMultipartViaRouter(t *testing.T, env *fase2TestEnv, jwtToken string, fields map[string]string, filename string, data []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		assert.NoError(t, mw.WriteField(k, v))
	}
	part, err := mw.CreateFormFile("file", filename)
	assert.NoError(t, err)
	_, err = part.Write(data)
	assert.NoError(t, err)
	assert.NoError(t, mw.Close())

	req := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &buf)
	req.Header.Set("X-API-Key", env.APIKey)
	req.Header.Set("Authorization", "Bearer "+jwtToken)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = "203.0.113.11:22222"
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	return w
}

func TestFase2_LMSMaterials_XSSSanitizationVisibilityAndMediaBinding(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPAJWT := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswa1JWT := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parent1JWT := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// 1. Upload lms_material PDF
	wUp := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{"scope": "lms_material"}, "modul-bab1.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusCreated, wUp.Code, wUp.Body.String())
	var upResp struct {
		Data struct{ ID string } `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wUp.Body.Bytes(), &upResp))
	mediaID := upResp.Data.ID

	// 2. Reject SVG & oversized file (415 / 413)
	wSVG := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{"scope": "lms_material"}, "evil.svg", []byte(`<svg onload="alert(1)"/>`))
	assert.Equal(t, http.StatusUnsupportedMediaType, wSVG.Code)

	oversized := bytes.Repeat([]byte("A"), 6*1024*1024)
	copy(oversized[:8], validTinyPNGBytes[:8])
	wBig := uploadMultipartViaRouter(t, env, guruMathJWT, map[string]string{"scope": "lms_material"}, "huge.png", oversized)
	assert.Equal(t, http.StatusRequestEntityTooLarge, wBig.Code)

	// 3. Create DRAFT material with XSS payload -> bluemonday strips script/onerror
	wDraft := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"title":           "Materi Rahasia Draft",
		"content_type":    "file",
		"body_html":       `<p>Halo <strong>Kelas</strong></p><script>alert(1)</script><img src="x" onerror="alert(2)">`,
		"media_object_id": mediaID,
		"status":          "draft",
	})
	assert.Equal(t, http.StatusCreated, wDraft.Code, wDraft.Body.String())
	var draftResp struct {
		Data struct {
			ID       string `json:"id"`
			BodyHTML string `json:"body_html"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wDraft.Body.Bytes(), &draftResp))
	assert.NotContains(t, draftResp.Data.BodyHTML, "<script")
	assert.NotContains(t, draftResp.Data.BodyHTML, "onerror")
	assert.Contains(t, draftResp.Data.BodyHTML, "<strong>Kelas</strong>")

	// 4. Draft material & its media are invisible (404) to siswa & orang_tua, AND other subject teacher (guruIPA)!
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+draftResp.Data.ID, siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+draftResp.Data.ID, parent1JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+draftResp.Data.ID, guruIPAJWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaID+"/stream", siswa1JWT, nil).Code)

	// 5. Future scheduled material is also 404 for siswa
	future := time.Now().UTC().Add(24 * time.Hour)
	wSched := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathJWT, map[string]any{
		"title":      "Materi Terjadwal Besok",
		"status":     "scheduled",
		"publish_at": future,
		"body_html":  "<p>Besok</p>",
	})
	assert.Equal(t, http.StatusCreated, wSched.Code)
	var schedResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wSched.Body.Bytes(), &schedResp))
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+schedResp.Data.ID, siswa1JWT, nil).Code)

	// 6. Publish the draft material -> now siswa & parent can read it AND stream the media, and siswa records progress!
	wPub := env.doJSON(http.MethodPut, "/api/v1/lms/materials/"+draftResp.Data.ID, guruMathJWT, map[string]any{"status": "published"})
	assert.Equal(t, http.StatusOK, wPub.Code)

	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+draftResp.Data.ID, siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+draftResp.Data.ID, parent1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+mediaID+"/stream", siswa1JWT, nil).Code)

	// Parent is strictly read-only (cannot record progress or create material)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/materials/"+draftResp.Data.ID+"/progress", parent1JWT, map[string]any{"status": "completed"}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", parent1JWT, map[string]any{"title": "Hack"}).Code)

	// Siswa records progress
	wProg := env.doJSON(http.MethodPost, "/api/v1/lms/materials/"+draftResp.Data.ID+"/progress", siswa1JWT, map[string]any{"status": "completed"})
	assert.Equal(t, http.StatusCreated, wProg.Code)
}

func TestFase2_LMSAssignments_CrossStudentCrossSubjectIDORLatePolicyAndRevisionCycle(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPAJWT := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	waliJWT := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])
	siswa1JWT := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	siswa2JWT := env.jwtFor(t, env.IDs["siswaA2U"], "siswa.a2", auth.RoleSiswa, env.IDs["schoolA"])
	parent1JWT := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// 1. Rubric sum > max_score -> 422
	wBadRubric := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title":     "Tugas Rubric Over",
		"max_score": 100,
		"rubric_json": []map[string]any{
			{"criterion": "A", "max_points": 60},
			{"criterion": "B", "max_points": 50},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadRubric.Code)

	// 2. Create published Math assignment with future due_at
	futureDue := time.Now().UTC().Add(48 * time.Hour)
	wAsgn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title":             "Tugas Persamaan Linear",
		"instructions_html": `<p>Kerjakan soal 1-5</p><script>alert(9)</script>`,
		"max_score":         100,
		"due_at":            futureDue,
		"allow_late":        false,
		"status":            "published",
	})
	assert.Equal(t, http.StatusCreated, wAsgn.Code, wAsgn.Body.String())
	var asgnResp struct {
		Data struct {
			ID               string `json:"id"`
			InstructionsHTML string `json:"instructions_html"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wAsgn.Body.Bytes(), &asgnResp))
	assert.NotContains(t, asgnResp.Data.InstructionsHTML, "<script")
	asgnID := asgnResp.Data.ID

	// 3. Student A1 uploads assignment PDF attachment and submits
	wUp := uploadMultipartViaRouter(t, env, siswa1JWT, map[string]string{
		"scope":             "assignment_submission",
		"owner_entity_type": "student",
		"owner_entity_id":   env.IDs["studentA1"],
	}, "jawaban-andi.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusCreated, wUp.Code, wUp.Body.String())
	var upResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wUp.Body.Bytes(), &upResp))
	subMediaID := upResp.Data.ID

	wSub := env.doJSON(http.MethodPost, "/api/v1/lms/assignments/"+asgnID+"/submissions", siswa1JWT, map[string]any{
		"text_answer":      `<p>x = 4</p><script>alert(1)</script>`,
		"media_object_ids": []string{subMediaID},
	})
	assert.Equal(t, http.StatusCreated, wSub.Code, wSub.Body.String())
	var subResp struct {
		Data struct {
			ID         string `json:"id"`
			TextAnswer string `json:"text_answer"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSub.Body.Bytes(), &subResp))
	assert.NotContains(t, subResp.Data.TextAnswer, "<script")
	subID := subResp.Data.ID

	// 4. STRICT ANTI-IDOR on submission AND media stream/presign:
	// - Student A1 (owner): 200
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, siswa1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/stream", siswa1JWT, nil).Code)
	// - Parent of Student A1: 200
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, parent1JWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/stream", parent1JWT, nil).Code)
	// - Math teacher (assigned TA): 200
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, guruMathJWT, nil).Code)
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/stream", guruMathJWT, nil).Code)
	// - Homeroom wali_kelas: 200
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, waliJWT, nil).Code)
	// - Classmate Student A2: MUST BE 404 on BOTH submission AND media stream/presign!
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, siswa2JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/stream", siswa2JWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/presign", siswa2JWT, nil).Code)
	// - Other subject teacher (Guru IPA in SAME class VII-A): MUST BE 404 on BOTH submission AND media stream/presign!
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/submissions/"+subID, guruIPAJWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/stream", guruIPAJWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+subMediaID+"/presign", guruIPAJWT, nil).Code)
	// - Guru IPA cannot grade Math submission either (404)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodPut, "/api/v1/lms/submissions/"+subID+"/grade", guruIPAJWT, map[string]any{"score": 90, "status": "graded"}).Code)

	// 5. Score > max_score -> 422
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPut, "/api/v1/lms/submissions/"+subID+"/grade", guruMathJWT, map[string]any{
		"score":  105,
		"status": "graded",
	}).Code)

	// 6. Revision cycle: teacher requests revision -> student CAN resubmit -> teacher grades -> student gets 409 on resubmit!
	wRev := env.doJSON(http.MethodPut, "/api/v1/lms/submissions/"+subID+"/grade", guruMathJWT, map[string]any{
		"status":   "revision_requested",
		"feedback": "Lengkapi langkah nomor 3",
	})
	assert.Equal(t, http.StatusOK, wRev.Code, wRev.Body.String())

	wResub := env.doJSON(http.MethodPost, "/api/v1/lms/assignments/"+asgnID+"/submissions", siswa1JWT, map[string]any{
		"text_answer":      "<p>x = 4 dengan langkah lengkap</p>",
		"media_object_ids": []string{subMediaID},
	})
	assert.Equal(t, http.StatusOK, wResub.Code, wResub.Body.String())

	wGrade := env.doJSON(http.MethodPut, "/api/v1/lms/submissions/"+subID+"/grade", guruMathJWT, map[string]any{
		"score":    92.5,
		"feedback": "Sangat rapi!",
		"status":   "graded",
	})
	assert.Equal(t, http.StatusOK, wGrade.Code, wGrade.Body.String())

	// After graded -> resubmit blocked with 409 Conflict!
	wAfterGraded := env.doJSON(http.MethodPost, "/api/v1/lms/assignments/"+asgnID+"/submissions", siswa1JWT, map[string]any{
		"text_answer": "<p>Coba ubah setelah dinilai</p>",
	})
	assert.Equal(t, http.StatusConflict, wAfterGraded.Code)

	// 7. Late policy: past due_at with allow_late=false -> 422
	pastDue := time.Now().UTC().Add(-2 * time.Hour)
	wPastAsgn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathJWT, map[string]any{
		"title":      "Tugas Kadaluarsa",
		"due_at":     pastDue,
		"allow_late": false,
		"status":     "published",
	})
	assert.Equal(t, http.StatusCreated, wPastAsgn.Code)
	var pastResp struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wPastAsgn.Body.Bytes(), &pastResp))

	wLateBlocked := env.doJSON(http.MethodPost, "/api/v1/lms/assignments/"+pastResp.Data.ID+"/submissions", siswa2JWT, map[string]any{
		"text_answer": "<p>Telat</p>",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wLateBlocked.Code)
}
