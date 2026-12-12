package api

import (
	"bytes"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func mustAssert(t *testing.T, ok bool) {
	t.Helper()
	if !ok {
		t.FailNow()
	}
}

func uploadCBTMediaHelper(t *testing.T, env *fase2TestEnv, jwtTok, scope, filename string, content []byte) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("scope", scope)
	fw, err := mw.CreateFormFile("file", filename)
	mustAssert(t, assert.NoError(t, err))
	_, err = fw.Write(content)
	mustAssert(t, assert.NoError(t, err))
	mustAssert(t, assert.NoError(t, mw.Close()))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &buf)
	req.Header.Set("X-API-Key", env.APIKey)
	req.Header.Set("Authorization", "Bearer "+jwtTok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.RemoteAddr = "203.0.113.10:12345"
	w := httptest.NewRecorder()
	env.Router.ServeHTTP(w, req)
	return w
}

func TestFase3_CBT_QuestionBankCRUD_Validation_XSS_And_Media(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	// 1. Media scope cbt_question_media rejects .svg (415) and .pdf (415), accepts PNG (201)
	wSVG := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "diagram.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`))
	assert.Equal(t, http.StatusUnsupportedMediaType, wSVG.Code)

	wPDF := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "doc.pdf", validTinyPDFBytes)
	assert.Equal(t, http.StatusUnsupportedMediaType, wPDF.Code)

	wSiswaUpload := uploadCBTMediaHelper(t, env, siswaTok, models.MediaScopeCBTQuestion, "img.png", validTinyPNGBytes)
	assert.Equal(t, http.StatusForbidden, wSiswaUpload.Code)

	wPNG := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "diagram.png", validTinyPNGBytes)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wPNG.Code, wPNG.Body.String()))
	var mediaResp struct {
		Data models.MediaObject `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wPNG.Body.Bytes(), &mediaResp)))
	mediaID := mediaResp.Data.ID

	// 2. Validation rejections (422) for malformed questions
	wBadSingle := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":    env.IDs["subjMath"],
		"question_type": "mcq_single",
		"stem_html":     "<p>Bad single</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "1", "is_correct": true},
			{"key": "B", "text_html": "2", "is_correct": true},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadSingle.Code)

	wBadMulti := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":    env.IDs["subjMath"],
		"question_type": "mcq_multi",
		"stem_html":     "<p>Bad multi</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "1", "is_correct": false},
			{"key": "B", "text_html": "2", "is_correct": false},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadMulti.Code)

	wBadTF := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":    env.IDs["subjMath"],
		"question_type": "true_false",
		"stem_html":     "<p>Bad TF</p>",
		"answer_key_json": map[string]any{},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadTF.Code)

	wBadShort := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":      env.IDs["subjMath"],
		"question_type":   "short_answer",
		"stem_html":       "<p>Bad short</p>",
		"answer_key_json": map[string]any{"accepted": []string{"   "}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadShort.Code)

	// 3. Create all 5 question types with XSS payload & KaTeX preservation + media binding
	wQ1 := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":       env.IDs["subjMath"],
		"question_type":    "mcq_single",
		"stem_html":        `<p>Hitung $x^2 + y^2 = z^2$ <script>alert('xss')</script><img src="javascript:evil()" onerror="hack()"></p>`,
		"media_object_id":  mediaID,
		"explanation_html": `<p>Pythagoras $$\frac{a}{b}$$ <script>boom()</script></p>`,
		"difficulty":       "easy",
		"default_points":   10,
		"options_json": []map[string]any{
			{"key": "A", "text_html": "<p>3 <script>x()</script></p>", "is_correct": false},
			{"key": "B", "text_html": "<p>5</p>", "is_correct": true},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wQ1.Code, wQ1.Body.String()))
	var q1Resp struct {
		Data models.CBTQuestion `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wQ1.Body.Bytes(), &q1Resp)))
	assert.Contains(t, q1Resp.Data.StemHTML, "$x^2 + y^2 = z^2$")
	assert.NotContains(t, strings.ToLower(q1Resp.Data.StemHTML), "<script")
	assert.NotContains(t, strings.ToLower(q1Resp.Data.StemHTML), "onerror")
	assert.Contains(t, q1Resp.Data.ExplanationHTML, `$$\frac{a}{b}$$`)
	assert.NotContains(t, strings.ToLower(q1Resp.Data.ExplanationHTML), "<script")

	// Verify media object was rebound to owner_entity_type = cbt_question, owner_entity_id = q1.ID
	var reboundFound bool
	for _, r := range env.Store.rows("media_objects") {
		if valStr(r["id"]) == mediaID {
			assert.Equal(t, "cbt_question", valStr(r["owner_entity_type"]))
			assert.Equal(t, q1Resp.Data.ID, valStr(r["owner_entity_id"]))
			reboundFound = true
		}
	}
	assert.True(t, reboundFound)

	// Remaining 4 types
	for _, payload := range []map[string]any{
		{
			"subject_id":    env.IDs["subjMath"],
			"question_type": "mcq_multi",
			"stem_html":     "<p>Bilangan prima</p>",
			"options_json": []map[string]any{
				{"key": "A", "text_html": "2", "is_correct": true},
				{"key": "B", "text_html": "3", "is_correct": true},
				{"key": "C", "text_html": "4", "is_correct": false},
			},
		},
		{
			"subject_id":      env.IDs["subjMath"],
			"question_type":   "true_false",
			"stem_html":       "<p>2 adalah bilangan genap</p>",
			"answer_key_json": map[string]any{"value": true},
		},
		{
			"subject_id":      env.IDs["subjMath"],
			"question_type":   "short_answer",
			"stem_html":       "<p>Ibu kota Indonesia</p>",
			"answer_key_json": map[string]any{"accepted": []string{"Jakarta", "DKI Jakarta"}, "case_sensitive": false},
		},
		{
			"subject_id":      env.IDs["subjMath"],
			"question_type":   "essay",
			"stem_html":       "<p>Jelaskan teorema Pythagoras</p>",
			"answer_key_json": map[string]any{"rubric": "<p>Menyebutkan segitiga siku-siku</p>"},
		},
	} {
		w := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, payload)
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()))
	}

	// 4. Filter question bank
	wList := env.doJSON(http.MethodGet, "/api/v1/cbt/questions?subject_id="+env.IDs["subjMath"]+"&q=Pythagoras", guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wList.Code))
	var listResp struct {
		Data []models.CBTQuestion `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wList.Body.Bytes(), &listResp)))
	assert.Len(t, listResp.Data, 1)

	// 5. Update & Delete allowed before use in published exam / active attempt
	wUpd := env.doJSON(http.MethodPut, "/api/v1/cbt/questions/"+q1Resp.Data.ID, guruTok, map[string]any{
		"difficulty": "hard",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wUpd.Code))

	// Attach q1 to a published exam -> Delete must return 409; once attempt is in_progress -> Update must return 409!
	now := time.Now().UTC()
	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
		"title":            "Kuis Aljabar",
		"duration_minutes": 30,
		"opens_at":         now.Add(-5 * time.Minute),
		"closes_at":        now.Add(60 * time.Minute),
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code))
	var examResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	// Publishing with 0 questions -> 422
	wPubEmpty := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"})
	assert.Equal(t, http.StatusUnprocessableEntity, wPubEmpty.Code)

	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{
		"items": []map[string]any{{"question_id": q1Resp.Data.ID, "points": 10}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code))

	wPub := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"})
	mustAssert(t, assert.Equal(t, http.StatusOK, wPub.Code))

	// Delete question referenced by published exam -> 409
	wDelLocked := env.doJSON(http.MethodDelete, "/api/v1/cbt/questions/"+q1Resp.Data.ID, guruTok, nil)
	assert.Equal(t, http.StatusConflict, wDelLocked.Code)

	// Start attempt -> Update question during active attempt -> 409
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code))

	wUpdLocked := env.doJSON(http.MethodPut, "/api/v1/cbt/questions/"+q1Resp.Data.ID, guruTok, map[string]any{"difficulty": "easy"})
	assert.Equal(t, http.StatusConflict, wUpdLocked.Code)
}

func TestFase3_CBT_ZeroAnswerKeyLeakage_CompileTimeDTO(t *testing.T) {
	// 1. Compile-time struct field guarantee via reflection
	forbiddenFields := []string{"is_correct", "answer_key", "accepted", "rubric", "explanation"}
	for _, rt := range []reflect.Type{
		reflect.TypeOf(StudentCBTQuestionDTO{}),
		reflect.TypeOf(StudentCBTOptionDTO{}),
		reflect.TypeOf(StudentCBTSavedAnswerDTO{}),
		reflect.TypeOf(StudentCBTExamMetaDTO{}),
	} {
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			tag := strings.ToLower(f.Tag.Get("json"))
			name := strings.ToLower(f.Name)
			for _, bad := range forbiddenFields {
				assert.NotContains(t, tag, bad, "%s.%s json tag must not expose %s", rt.Name(), f.Name, bad)
				assert.NotContains(t, name, bad, "%s.%s field name must not expose %s", rt.Name(), f.Name, bad)
			}
		}
	}

	// 2. Runtime raw JSON scan across all student CBT endpoints
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	wQ := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
		"subject_id":       env.IDs["subjMath"],
		"question_type":    "mcq_single",
		"stem_html":        "<p>Berapa 2+2?</p>",
		"explanation_html": "<p>SECRET_EXPLANATION_TOKEN_999</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "3", "is_correct": false},
			{"key": "B", "text_html": "4", "is_correct": true},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wQ.Code))
	var qResp struct{ Data models.CBTQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wQ.Body.Bytes(), &qResp)))

	now := time.Now().UTC()
	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
		"title":                "UAS Anti Leak",
		"duration_minutes":     45,
		"opens_at":             now.Add(-5 * time.Minute),
		"closes_at":            now.Add(60 * time.Minute),
		"show_result_mode":     "after_close",
		"show_correct_answers": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code))
	var examResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{
		"items": []map[string]any{{"question_id": qResp.Data.ID, "points": 10}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code))
	var attachResp struct{ Data []models.CBTExamQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAttach.Body.Bytes(), &attachResp)))
	eqID := attachResp.Data[0].ID

	wPub := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"})
	mustAssert(t, assert.Equal(t, http.StatusOK, wPub.Code))

	assertNoKeyLeak := func(label, rawBody string) {
		lower := strings.ToLower(rawBody)
		for _, tok := range []string{"is_correct", "answer_key", "accepted", "rubric", "explanation", "secret_explanation_token_999"} {
			assert.NotContains(t, lower, tok, "%s leaked forbidden token %q in body: %s", label, tok, rawBody)
		}
	}

	// GET /cbt/exams/:id
	wGetExam := env.doJSON(http.MethodGet, "/api/v1/cbt/exams/"+examResp.Data.ID, siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wGetExam.Code))
	assertNoKeyLeak("GET /cbt/exams/:id", wGetExam.Body.String())

	// POST /cbt/exams/:id/attempts
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code))
	assertNoKeyLeak("POST /cbt/exams/:id/attempts", wStart.Body.String())
	var startResp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &startResp)))
	attID := startResp.Data.ID

	// GET /cbt/attempts/:id
	wGetAtt := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attID, siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wGetAtt.Code))
	assertNoKeyLeak("GET /cbt/attempts/:id", wGetAtt.Body.String())

	// PUT /cbt/attempts/:id/answers
	wSave := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqID, "answer": map[string]any{"selected_key": "B"}, "client_seq": 1},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSave.Code))
	assertNoKeyLeak("PUT /cbt/attempts/:id/answers", wSave.Body.String())

	// POST /cbt/attempts/:id/submit + GET /result before closes_at (after_close mode must hide keys!)
	wSub := env.doJSON(http.MethodPost, "/api/v1/cbt/attempts/"+attID+"/submit", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSub.Code))
	assertNoKeyLeak("POST /cbt/attempts/:id/submit", wSub.Body.String())

	wResBeforeClose := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attID+"/result", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wResBeforeClose.Code))
	assertNoKeyLeak("GET /cbt/attempts/:id/result before close", wResBeforeClose.Body.String())
	assert.Contains(t, wResBeforeClose.Body.String(), `"result_hidden":true`)
}

func TestFase3_CBT_TokenSessionIsolation_And_1ClickRotate(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaRegularTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	// Upload two cbt_question_media images: one for Exam 1, one for Exam 2
	wM1 := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "q1.png", validTinyPNGBytes)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wM1.Code))
	var m1 struct{ Data models.MediaObject }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wM1.Body.Bytes(), &m1)))

	wM2 := uploadCBTMediaHelper(t, env, guruTok, models.MediaScopeCBTQuestion, "q2.png", validTinyPNGBytes)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wM2.Code))
	var m2 struct{ Data models.MediaObject }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wM2.Body.Bytes(), &m2)))

	// Create Q1 & Q2
	createQ := func(stem, mid string) string {
		w := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
			"subject_id":      env.IDs["subjMath"],
			"question_type":   "mcq_single",
			"stem_html":       stem,
			"media_object_id": mid,
			"options_json": []map[string]any{
				{"key": "A", "text_html": "Satu", "is_correct": true},
				{"key": "B", "text_html": "Dua", "is_correct": false},
			},
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code))
		var r struct{ Data models.CBTQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &r)))
		return r.Data.ID
	}
	q1ID := createQ("<p>Soal Exam 1</p>", m1.Data.ID)
	q2ID := createQ("<p>Soal Exam 2</p>", m2.Data.ID)

	now := time.Now().UTC()
	createPublishedExam := func(title, qID string, requireToken bool) (string, string) {
		wE := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
			"title":                 title,
			"duration_minutes":      60,
			"opens_at":              now.Add(-5 * time.Minute),
			"closes_at":             now.Add(60 * time.Minute),
			"require_session_token": requireToken,
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, wE.Code))
		var er struct{ Data models.CBTExam }
		mustAssert(t, assert.NoError(t, json.Unmarshal(wE.Body.Bytes(), &er)))

		wA := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+er.Data.ID+"/questions", guruTok, map[string]any{
			"items": []map[string]any{{"question_id": qID, "points": 10}},
		})
		mustAssert(t, assert.Equal(t, http.StatusOK, wA.Code))
		var ar struct{ Data []models.CBTExamQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(wA.Body.Bytes(), &ar)))

		wP := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+er.Data.ID, guruTok, map[string]any{"status": "published"})
		mustAssert(t, assert.Equal(t, http.StatusOK, wP.Code))
		return er.Data.ID, ar.Data[0].ID
	}

	exam1ID, eq1ID := createPublishedExam("UTS Matematika", q1ID, true)
	exam2ID, _ := createPublishedExam("Kuis Susulan", q2ID, false)

	// Regular siswa JWT without cbt_exam token cannot start require_session_token=true Exam 1 -> 403
	wRegStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+exam1ID+"/attempts", siswaRegularTok, nil)
	assert.Equal(t, http.StatusForbidden, wRegStart.Code)

	// Teacher creates CBT token session for Exam 1 with printable cards
	wSess := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+exam1ID+"/token-session", guruTok, map[string]any{
		"generate_tokens": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wSess.Code, wSess.Body.String()))
	assert.Equal(t, "no-store", wSess.Header().Get("Cache-Control"))

	var sessResp struct {
		Data struct {
			Session models.StudentAccessSession `json:"session"`
			Cards   []studentTokenCard          `json:"cards"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp)))
	assert.Equal(t, models.SessionTypeCBTExam, sessResp.Data.Session.SessionType)
	assert.Equal(t, models.SessionTypeCBTExam, sessResp.Data.Session.TargetEntityType)
	mustAssert(t, assert.NotNil(t, sessResp.Data.Session.TargetEntityID))
	assert.Equal(t, exam1ID, *sessResp.Data.Session.TargetEntityID)
	assert.False(t, sessResp.Data.Session.AllowMultiRedeem)

	var stu1Card studentTokenCard
	for _, card := range sessResp.Data.Cards {
		if card.StudentID == env.IDs["studentA1"] {
			stu1Card = card
		}
	}
	mustAssert(t, assert.NotEmpty(t, stu1Card.TokenPlain))

	// Redeem card -> 200 with session.target_entity_type & target_entity_id
	wRedeem := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
		"token": stu1Card.TokenPlain,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRedeem.Code, wRedeem.Body.String()))
	var redeemResp struct {
		Token   string `json:"token"`
		Session struct {
			ID               string  `json:"id"`
			SessionType      string  `json:"session_type"`
			TargetEntityType string  `json:"target_entity_type"`
			TargetEntityID   *string `json:"target_entity_id"`
		} `json:"session"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRedeem.Body.Bytes(), &redeemResp)))
	assert.Equal(t, "cbt_exam", redeemResp.Session.SessionType)
	assert.Equal(t, "cbt_exam", redeemResp.Session.TargetEntityType)
	mustAssert(t, assert.NotNil(t, redeemResp.Session.TargetEntityID))
	assert.Equal(t, exam1ID, *redeemResp.Session.TargetEntityID)
	cbtJWT := redeemResp.Token

	// Single-use replay of same token -> 409 Conflict
	wReplay := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
		"token": stu1Card.TokenPlain,
	})
	assert.Equal(t, http.StatusConflict, wReplay.Code)

	// Isolation matrix with Exam 1 cbt_exam JWT:
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/cbt/exams/"+exam1ID, cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/cbt/exams/"+exam2ID, cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+exam2ID+"/attempts", cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms", cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/lms/materials/"+uuid.NewString(), cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/summary", cbtJWT, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/schedules", cbtJWT, nil).Code)

	// Media isolation: Exam 1 question image -> 200; Exam 2 question image -> 404!
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/media/"+m1.Data.ID+"/stream", cbtJWT, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/media/"+m2.Data.ID+"/stream", cbtJWT, nil).Code)

	// Start attempt on Exam 1 and save an answer
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+exam1ID+"/attempts", cbtJWT, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code, wStart.Body.String()))
	var attResp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &attResp)))
	origAttemptID := attResp.Data.ID

	wAns := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+origAttemptID+"/answers", cbtJWT, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eq1ID, "answer": map[string]any{"selected_key": "A"}, "client_seq": 1},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAns.Code))

	// Teacher executes 1-click rotate for studentA1 -> old JWT immediately revoked (401), new card resumes SAME attempt!
	wRot := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessResp.Data.Session.ID+"/tokens/"+env.IDs["studentA1"]+"/rotate", guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wRot.Code, wRot.Body.String()))
	var rotResp struct{ Data studentTokenCard }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRot.Body.Bytes(), &rotResp)))

	// Old JWT is dead -> 401
	assert.Equal(t, http.StatusUnauthorized, env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+origAttemptID, cbtJWT, nil).Code)

	// Redeem rotated token -> resume same attempt with saved answer intact
	wRedeem2 := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{"token": rotResp.Data.TokenPlain})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRedeem2.Code))
	var r2 struct{ Token string }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRedeem2.Body.Bytes(), &r2)))

	wResume := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+exam1ID+"/attempts", r2.Token, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wResume.Code))
	var resumeResp struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wResume.Body.Bytes(), &resumeResp)))
	assert.Equal(t, origAttemptID, resumeResp.Data.ID)
	mustAssert(t, assert.Len(t, resumeResp.Data.SavedAnswers, 1))
	assert.Contains(t, string(resumeResp.Data.SavedAnswers[0].Answer), `"A"`)
}

func TestFase3_CBT_DeterministicShuffle_TimerExpiry_Grace_And_OutOfOrderSeq(t *testing.T) {
	env := setupFase2TestEnv(t)
	origNow := cbtNow
	t.Cleanup(func() { cbtNow = origNow })

	baseTime := time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)
	cbtNow = func() time.Time { return baseTime }

	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	// Create 6 MCQ questions so shuffle is nontrivial
	qIDs := make([]string, 0, 6)
	for i := 1; i <= 6; i++ {
		wQ := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
			"subject_id":    env.IDs["subjMath"],
			"question_type": "mcq_single",
			"stem_html":     fmt.Sprintf("<p>Soal #%d</p>", i),
			"options_json": []map[string]any{
				{"key": "A", "text_html": "Opsi A", "is_correct": true},
				{"key": "B", "text_html": "Opsi B", "is_correct": false},
				{"key": "C", "text_html": "Opsi C", "is_correct": false},
				{"key": "D", "text_html": "Opsi D", "is_correct": false},
			},
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, wQ.Code))
		var qr struct{ Data models.CBTQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(wQ.Body.Bytes(), &qr)))
		qIDs = append(qIDs, qr.Data.ID)
	}

	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
		"title":             "Ujian Timer & Shuffle",
		"duration_minutes":  10,
		"opens_at":          baseTime.Add(-1 * time.Minute),
		"closes_at":         baseTime.Add(60 * time.Minute),
		"grace_seconds":     15,
		"shuffle_questions": true,
		"shuffle_options":   true,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code))
	var examResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	attachItems := make([]map[string]any, 0, len(qIDs))
	for i, qid := range qIDs {
		attachItems = append(attachItems, map[string]any{"question_id": qid, "sort_order": i + 1, "points": 10})
	}
	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{"items": attachItems})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code))
	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"}).Code))

	// Start attempt -> capture question & option order
	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code))
	var a1 struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &a1)))
	mustAssert(t, assert.Len(t, a1.Data.Questions, 6))

	// Reload via GET /attempts/:id AND resume via POST /attempts -> identical deterministic order
	wReload := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+a1.Data.ID, siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wReload.Code))
	var a2 struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReload.Body.Bytes(), &a2)))

	wResume := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wResume.Code))
	var a3 struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wResume.Body.Bytes(), &a3)))

	for i := 0; i < 6; i++ {
		assert.Equal(t, a1.Data.Questions[i].ExamQuestionID, a2.Data.Questions[i].ExamQuestionID)
		assert.Equal(t, a1.Data.Questions[i].ExamQuestionID, a3.Data.Questions[i].ExamQuestionID)
		assert.Equal(t, a1.Data.Questions[i].Options, a2.Data.Questions[i].Options)
		assert.Equal(t, a1.Data.Questions[i].Options, a3.Data.Questions[i].Options)
	}

	firstEQID := a1.Data.Questions[0].ExamQuestionID

	// Out-of-order client_seq protection: seq=5 saved -> stale seq=3 must NOT overwrite -> seq=6 overwrites!
	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+a1.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": firstEQID, "answer": map[string]any{"selected_key": "B"}, "client_seq": 5},
		},
	}).Code))
	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+a1.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": firstEQID, "answer": map[string]any{"selected_key": "C"}, "client_seq": 3},
		},
	}).Code))

	wCheck := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+a1.Data.ID, siswaTok, nil)
	var checkDTO struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wCheck.Body.Bytes(), &checkDTO)))
	mustAssert(t, assert.Len(t, checkDTO.Data.SavedAnswers, 1))
	assert.Contains(t, string(checkDTO.Data.SavedAnswers[0].Answer), `"B"`, "stale seq=3 must never overwrite seq=5")
	assert.Equal(t, int64(5), checkDTO.Data.SavedAnswers[0].ClientSeq)

	// Advance clock to expires_at + 10s (within 15s grace) -> autosave succeeds with seq=6
	cbtNow = func() time.Time { return baseTime.Add(10*time.Minute + 10*time.Second) }
	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+a1.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": firstEQID, "answer": map[string]any{"selected_key": "A"}, "client_seq": 6},
		},
	}).Code))

	// Advance clock past grace (expires_at + 20s) -> autosave returns 409 attempt_expired + auto_submitted!
	cbtNow = func() time.Time { return baseTime.Add(10*time.Minute + 20*time.Second) }
	wExp := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+a1.Data.ID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": firstEQID, "answer": map[string]any{"selected_key": "D"}, "client_seq": 7},
		},
	})
	assert.Equal(t, http.StatusConflict, wExp.Code)
	assert.Contains(t, wExp.Body.String(), `"error":"attempt_expired"`)
	assert.Contains(t, wExp.Body.String(), `"attempt_status":"auto_submitted"`)

	// Proctor monitor shows auto_submitted
	wMon := env.doJSON(http.MethodGet, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wMon.Code))
	assert.Contains(t, wMon.Body.String(), `"status":"auto_submitted"`)
}

func TestFase3_CBT_ObjectiveAutoGrader_EssayQueue_And_ResultGating(t *testing.T) {
	env := setupFase2TestEnv(t)
	origNow := cbtNow
	t.Cleanup(func() { cbtNow = origNow })

	baseTime := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	cbtNow = func() time.Time { return baseTime }

	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])

	postQ := func(body map[string]any) string {
		w := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, body)
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()))
		var r struct{ Data models.CBTQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &r)))
		return r.Data.ID
	}

	qSingle := postQ(map[string]any{
		"subject_id":       env.IDs["subjMath"],
		"question_type":    "mcq_single",
		"stem_html":        "<p>3 x 4 = ?</p>",
		"explanation_html": "<p>3 dikali 4 adalah 12</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "12", "is_correct": true},
			{"key": "B", "text_html": "7", "is_correct": false},
		},
	})
	qMulti := postQ(map[string]any{
		"subject_id":    env.IDs["subjMath"],
		"question_type": "mcq_multi",
		"stem_html":     "<p>Faktor dari 6</p>",
		"options_json": []map[string]any{
			{"key": "A", "text_html": "2", "is_correct": true},
			{"key": "B", "text_html": "3", "is_correct": true},
			{"key": "C", "text_html": "5", "is_correct": false},
		},
	})
	qTF := postQ(map[string]any{
		"subject_id":      env.IDs["subjMath"],
		"question_type":   "true_false",
		"stem_html":       "<p>Bumi bulat</p>",
		"answer_key_json": map[string]any{"value": true},
	})
	qShort := postQ(map[string]any{
		"subject_id":      env.IDs["subjMath"],
		"question_type":   "short_answer",
		"stem_html":       "<p>Kafe terkenal</p>",
		"answer_key_json": map[string]any{"accepted": []string{"Café Nusantara"}, "case_sensitive": false},
	})
	qEssay := postQ(map[string]any{
		"subject_id":      env.IDs["subjMath"],
		"question_type":   "essay",
		"stem_html":       "<p>Uraikan pembuktian segitiga</p>",
		"answer_key_json": map[string]any{"rubric": "<p>Langkah sistematis</p>"},
	})

	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
		"title":                "UAS Lengkap 5 Tipe",
		"assessment_category":  "sas_sat",
		"duration_minutes":     60,
		"opens_at":             baseTime.Add(-1 * time.Minute),
		"closes_at":            baseTime.Add(60 * time.Minute),
		"shuffle_questions":    false,
		"shuffle_options":      false,
		"show_result_mode":     "after_close",
		"show_correct_answers": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code))
	var examResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{
		"items": []map[string]any{
			{"question_id": qSingle, "sort_order": 1, "points": 10},
			{"question_id": qMulti, "sort_order": 2, "points": 10},
			{"question_id": qTF, "sort_order": 3, "points": 10},
			{"question_id": qShort, "sort_order": 4, "points": 10},
			{"question_id": qEssay, "sort_order": 5, "points": 10},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code))
	var attachResp struct{ Data []models.CBTExamQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAttach.Body.Bytes(), &attachResp)))
	eqByQ := map[string]string{}
	for _, eq := range attachResp.Data {
		eqByQ[eq.QuestionID] = eq.ID
	}

	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"}).Code))

	wStart := env.doJSON(http.MethodPost, "/api/v1/cbt/exams/"+examResp.Data.ID+"/attempts", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusCreated, wStart.Code))
	var attStart struct{ Data StudentCBTAttemptDTO }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wStart.Body.Bytes(), &attStart)))
	attID := attStart.Data.ID

	// Once attempts exist, modifying exam questions must return 409!
	wReattach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{
		"items": []map[string]any{{"question_id": qSingle, "points": 10}},
	})
	assert.Equal(t, http.StatusConflict, wReattach.Code)

	// Save answers: all 4 objective answers correct (incl. NFD "Cafe\u0301" + extra spaces + lowercase) + essay text
	wSave := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attID+"/answers", siswaTok, map[string]any{
		"answers": []map[string]any{
			{"exam_question_id": eqByQ[qSingle], "answer": map[string]any{"selected_key": "a"}, "client_seq": 1},
			{"exam_question_id": eqByQ[qMulti], "answer": map[string]any{"selected_keys": []string{"B", "A"}}, "client_seq": 1},
			{"exam_question_id": eqByQ[qTF], "answer": map[string]any{"value": true}, "client_seq": 1},
			{"exam_question_id": eqByQ[qShort], "answer": map[string]any{"text": "   cafe\u0301    nusantara  "}, "client_seq": 1},
			{"exam_question_id": eqByQ[qEssay], "answer": map[string]any{"text": "Jumlah kuadrat sisi siku-siku sama dengan kuadrat hipotenusa."}, "client_seq": 1},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSave.Code))

	// Submit (twice for idempotency)
	wSub1 := env.doJSON(http.MethodPost, "/api/v1/cbt/attempts/"+attID+"/submit", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSub1.Code))
	wSub2 := env.doJSON(http.MethodPost, "/api/v1/cbt/attempts/"+attID+"/submit", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSub2.Code))

	var subResp struct {
		Data struct {
			Status            string `json:"status"`
			NeedsEssayGrading bool   `json:"needs_essay_grading"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSub2.Body.Bytes(), &subResp)))
	assert.Equal(t, models.CBTAttemptStatusSubmitted, subResp.Data.Status)
	assert.True(t, subResp.Data.NeedsEssayGrading)

	// Essay queue lists the pending essay answer
	wQueue := env.doJSON(http.MethodGet, "/api/v1/cbt/exams/"+examResp.Data.ID+"/essay-queue", guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wQueue.Code, wQueue.Body.String()))
	var qList struct {
		Data []struct {
			AnswerID  string  `json:"answer_id"`
			MaxPoints float64 `json:"max_points"`
			IsGraded  bool    `json:"is_graded"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wQueue.Body.Bytes(), &qList)))
	mustAssert(t, assert.Len(t, qList.Data, 1))
	assert.False(t, qList.Data[0].IsGraded)
	essayAnswerID := qList.Data[0].AnswerID

	// Grade > max points -> 422
	wOver := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attID+"/answers/"+essayAnswerID+"/grade", guruTok, map[string]any{
		"points_awarded": 12.5,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wOver.Code)

	// Grade 7.5 / 10 -> total earned = 47.5 / 50 = 95.00, status flips to graded, needs_essay_grading=false!
	wGrade := env.doJSON(http.MethodPut, "/api/v1/cbt/attempts/"+attID+"/answers/"+essayAnswerID+"/grade", guruTok, map[string]any{
		"points_awarded":  7.5,
		"grader_feedback": "<p>Bagus sekali!</p>",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wGrade.Code, wGrade.Body.String()))
	var gradeResp struct {
		Data struct {
			Attempt models.CBTAttempt `json:"attempt"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wGrade.Body.Bytes(), &gradeResp)))
	assert.Equal(t, models.CBTAttemptStatusGraded, gradeResp.Data.Attempt.Status)
	assert.False(t, gradeResp.Data.Attempt.NeedsEssayGrading)
	assert.InDelta(t, 40.0, gradeResp.Data.Attempt.AutoScore, 0.01)
	assert.InDelta(t, 7.5, gradeResp.Data.Attempt.ManualScore, 0.01)
	mustAssert(t, assert.NotNil(t, gradeResp.Data.Attempt.FinalScore))
	assert.InDelta(t, 95.0, *gradeResp.Data.Attempt.FinalScore, 0.01)

	// Verify audit_log written for cbt_essay_graded
	foundAudit := false
	for _, a := range env.Store.rows("audit_logs") {
		if valStr(a["action"]) == "cbt_essay_graded" && valStr(a["entity_id"]) == essayAnswerID {
			foundAudit = true
		}
	}
	assert.True(t, foundAudit, "essay grading must write audit_logs entry")

	// Student result BEFORE closes_at -> hidden (no keys/explanations/score)
	wResBefore := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attID+"/result", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wResBefore.Code))
	assert.Contains(t, wResBefore.Body.String(), `"result_hidden":true`)
	assert.NotContains(t, wResBefore.Body.String(), "3 dikali 4 adalah 12")

	// Advance clock AFTER closes_at -> result unlocked with final_score=95 + explanations + correct_answer!
	cbtNow = func() time.Time { return baseTime.Add(65 * time.Minute) }
	wResAfter := env.doJSON(http.MethodGet, "/api/v1/cbt/attempts/"+attID+"/result", siswaTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wResAfter.Code))
	assert.Contains(t, wResAfter.Body.String(), `"result_hidden":false`)
	assert.Contains(t, wResAfter.Body.String(), `"final_score":95`)
	assert.Contains(t, wResAfter.Body.String(), "3 dikali 4 adalah 12")
	assert.Contains(t, wResAfter.Body.String(), `"correct_answer"`)
}

func TestFase3_CBT_Concurrent350Students_Autosave_RaceAndNoLoss(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

	// Create 5 questions & publish exam
	qIDs := make([]string, 0, 5)
	for i := 1; i <= 5; i++ {
		wQ := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruTok, map[string]any{
			"subject_id":    env.IDs["subjMath"],
			"question_type": "mcq_single",
			"stem_html":     fmt.Sprintf("<p>Concurrent Q%d</p>", i),
			"options_json": []map[string]any{
				{"key": "A", "text_html": "A", "is_correct": true},
				{"key": "B", "text_html": "B", "is_correct": false},
			},
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, wQ.Code))
		var qr struct{ Data models.CBTQuestion }
		mustAssert(t, assert.NoError(t, json.Unmarshal(wQ.Body.Bytes(), &qr)))
		qIDs = append(qIDs, qr.Data.ID)
	}

	now := time.Now().UTC()
	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruTok, map[string]any{
		"title":            "UAS 350 Siswa Serentak",
		"duration_minutes": 90,
		"opens_at":         now.Add(-5 * time.Minute),
		"closes_at":        now.Add(120 * time.Minute),
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code))
	var examResp struct{ Data models.CBTExam }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	attachItems := make([]map[string]any, 0, len(qIDs))
	for i, qid := range qIDs {
		attachItems = append(attachItems, map[string]any{"question_id": qid, "sort_order": i + 1, "points": 20})
	}
	wAttach := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruTok, map[string]any{"items": attachItems})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAttach.Code))
	var attachResp struct{ Data []models.CBTExamQuestion }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAttach.Body.Bytes(), &attachResp)))
	eqIDs := make([]string, len(attachResp.Data))
	for i, eq := range attachResp.Data {
		eqIDs[i] = eq.ID
	}

	mustAssert(t, assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruTok, map[string]any{"status": "published"}).Code))

	const numStudents = 350
	type studentWorker struct {
		studentID string
		jwt       string
		attemptID string
	}
	workers := make([]studentWorker, numStudents)

	// Seed 350 students + enrollments + in_progress attempts directly so setup is fast & deterministic
	orderItems := make([]cbtFrozenQuestionOrderItem, len(eqIDs))
	for i, eqID := range eqIDs {
		orderItems[i] = cbtFrozenQuestionOrderItem{ExamQuestionID: eqID, OptionKeys: []string{"A", "B"}}
	}
	orderBytes, _ := json.Marshal(orderItems)
	orderStr := string(orderBytes)
	attemptUpdatedBefore := make(map[string]driver.Value, numStudents)

	for i := 0; i < numStudents; i++ {
		uid := uuid.NewString()
		sid := uuid.NewString()
		attID := uuid.NewString()
		uname := fmt.Sprintf("siswa.stress.%03d", i)
		env.Store.seedRow("users", map[string]driver.Value{
			"id": uid, "username": uname, "role": auth.RoleSiswa, "school_id": env.IDs["schoolA"], "nama_lengkap": uname,
		})
		env.Store.seedRow("students", map[string]driver.Value{
			"id": sid, "school_id": env.IDs["schoolA"], "class_id": env.IDs["classA"],
			"user_id": uid, "nama": uname, "status": "aktif",
		})
		env.Store.seedRow("student_enrollments", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "student_id": sid,
			"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": int64(1), "is_active": true,
		})
		env.Store.seedRow("cbt_attempts", map[string]driver.Value{
			"id": attID, "school_id": env.IDs["schoolA"], "exam_id": examResp.Data.ID,
			"student_id": sid, "attempt_no": int64(1), "seed": int64(i + 100),
			"question_order_json": orderStr, "status": models.CBTAttemptStatusInProgress,
			"started_at": now, "expires_at": now.Add(90 * time.Minute),
			"auto_score": float64(0), "manual_score": float64(0), "max_score": float64(100),
			"needs_essay_grading": false, "created_at": now, "updated_at": now,
		})
		attemptUpdatedBefore[attID] = now
		workers[i] = studentWorker{
			studentID: sid,
			jwt:       env.jwtFor(t, uid, uname, auth.RoleSiswa, env.IDs["schoolA"]),
			attemptID: attID,
		}
	}

	// Fire 350 concurrent goroutines all behind 1 school NAT IP, each sending 3 waves:
	// wave 1: seq=2 ("B"), wave 2: stale seq=1 ("B"), wave 3: latest seq=3 ("A").
	var wg sync.WaitGroup
	var errCount atomic.Int64
	var rateLimitedCount atomic.Int64

	sendBatch := func(w studentWorker, key string, seq int64) {
		ans := make([]map[string]any, len(eqIDs))
		for idx, eqID := range eqIDs {
			ans[idx] = map[string]any{
				"exam_question_id": eqID,
				"answer":           map[string]any{"selected_key": key},
				"client_seq":       seq,
			}
		}
		payload, _ := json.Marshal(map[string]any{"answers": ans})
		req := httptest.NewRequest(http.MethodPut, "/api/v1/cbt/attempts/"+w.attemptID+"/answers", bytes.NewReader(payload))
		req.Header.Set("X-API-Key", env.APIKey)
		req.Header.Set("Authorization", "Bearer "+w.jwt)
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = "192.0.2.10:44321" // Single shared school NAT IP!
		rec := httptest.NewRecorder()
		env.Router.ServeHTTP(rec, req)
		if rec.Code == http.StatusTooManyRequests {
			rateLimitedCount.Add(1)
		} else if rec.Code != http.StatusOK {
			errCount.Add(1)
		}
	}

	wg.Add(numStudents)
	for i := 0; i < numStudents; i++ {
		worker := workers[i]
		go func() {
			defer wg.Done()
			sendBatch(worker, "B", 2)
			sendBatch(worker, "B", 1) // stale out-of-order
			sendBatch(worker, "A", 3) // latest authoritative
		}()
	}
	wg.Wait()

	assert.Equal(t, int64(0), rateLimitedCount.Load(), "NAT-safe per-attempt limiter must NEVER throttle 350 students on 1 IP")
	assert.Equal(t, int64(0), errCount.Load(), "zero errors expected across 1,050 concurrent autosave batches")

	// Verify zero lost answers: exactly 350 * 5 = 1,750 answer rows, ALL with client_seq=3 and answer "A"
	allAns := env.Store.rows("cbt_attempt_answers")
	assert.Len(t, allAns, numStudents*len(eqIDs))
	for _, row := range allAns {
		seq, ok := toF2Int64(row["client_seq"])
		assert.True(t, ok)
		assert.Equal(t, int64(3), seq)
		assert.Contains(t, valStr(row["answer_json"]), `"A"`)
	}

	// Verify cbt_attempts rows were NEVER updated during autosave (zero hot-row lock contention)
	for _, attRow := range env.Store.rows("cbt_attempts") {
		attID := valStr(attRow["id"])
		if before, tracked := attemptUpdatedBefore[attID]; tracked {
			assert.Equal(t, before, attRow["updated_at"], "autosave must NOT touch cbt_attempts row %s", attID)
		}
	}
}
