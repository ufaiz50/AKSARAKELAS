package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/stretchr/testify/assert"
)

func TestFase2_StudentAccessTokens_FullLifecycleHashOnlyPDFScopeAndInstantRevocation(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

	// 1. Create a session locked specifically to taMath (Matematika)
	wSess := env.doJSON(http.MethodPost, "/api/v1/student-sessions", guruMathJWT, map[string]any{
		"academic_year_id":       env.IDs["ayA"],
		"semester_id":            env.IDs["semA"],
		"class_id":               env.IDs["classA"],
		"teaching_assignment_id": env.IDs["taMath"],
		"session_type":           "lms_class",
		"title":                  "Pertemuan Matematika VII-A",
		"expires_at":             time.Now().UTC().Add(3 * time.Hour),
	})
	assert.Equal(t, http.StatusCreated, wSess.Code, wSess.Body.String())
	var sessResp struct {
		Data struct{ ID string } `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp))
	sessionID := sessResp.Data.ID

	// 2. Generate tokens for class students
	wGen := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/generate", guruMathJWT, map[string]any{})
	assert.Equal(t, http.StatusCreated, wGen.Code, wGen.Body.String())
	assert.Equal(t, "no-store", wGen.Header().Get("Cache-Control"))

	var genResp struct {
		Data struct {
			Cards []struct {
				StudentID  string `json:"student_id"`
				TokenID    string `json:"token_id"`
				TokenPlain string `json:"token_plain"`
				TokenHint  string `json:"token_hint"`
				JoinURL    string `json:"join_url"`
			} `json:"cards"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGen.Body.Bytes(), &genResp))
	assert.Len(t, genResp.Data.Cards, 2)

	var cardA1, cardA2 struct {
		StudentID  string
		TokenID    string
		TokenPlain string
		TokenHint  string
	}
	for _, c := range genResp.Data.Cards {
		assert.Regexp(t, `^[2-9A-HJ-NP-Z]{5}-[2-9A-HJ-NP-Z]{5}$`, c.TokenPlain)
		assert.True(t, strings.HasSuffix(c.TokenHint, "-*****"))
		assert.Contains(t, c.JoinURL, "/join?token=")
		if c.StudentID == env.IDs["studentA1"] {
			cardA1 = struct{ StudentID, TokenID, TokenPlain, TokenHint string }{c.StudentID, c.TokenID, c.TokenPlain, c.TokenHint}
		} else if c.StudentID == env.IDs["studentA2"] {
			cardA2 = struct{ StudentID, TokenID, TokenPlain, TokenHint string }{c.StudentID, c.TokenID, c.TokenPlain, c.TokenHint}
		}
	}
	assert.NotEmpty(t, cardA1.TokenPlain)
	assert.NotEmpty(t, cardA2.TokenPlain)

	// 3. ZERO plaintext stored in DB (token_hash is 64-char hex, never equals or contains token_plain)
	dbRows := env.Store.rows("student_session_tokens")
	assert.Len(t, dbRows, 2)
	for _, r := range dbRows {
		hashVal := valStr(r["token_hash"])
		assert.Len(t, hashVal, 64)
		assert.NotContains(t, hashVal, strings.ReplaceAll(cardA1.TokenPlain, "-", ""))
		assert.NotContains(t, hashVal, strings.ReplaceAll(cardA2.TokenPlain, "-", ""))
	}

	// 4. GET /tokens returns ONLY token_hint, never plaintext or token_hash
	wList := env.doJSON(http.MethodGet, "/api/v1/student-sessions/"+sessionID+"/tokens", guruMathJWT, nil)
	assert.Equal(t, http.StatusOK, wList.Code)
	assert.NotContains(t, wList.Body.String(), cardA1.TokenPlain)
	assert.NotContains(t, wList.Body.String(), cardA2.TokenPlain)
	assert.Contains(t, wList.Body.String(), cardA1.TokenHint)

	// 5. Redeem Student A1 & Student A2 tokens (case/hyphen-insensitive normalization)
	wRedeem1 := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
		"token": strings.ToLower(strings.ReplaceAll(cardA1.TokenPlain, "-", " ")),
	})
	assert.Equal(t, http.StatusOK, wRedeem1.Code, wRedeem1.Body.String())
	var red1 struct {
		Token string `json:"token"`
	}
	assert.NoError(t, json.Unmarshal(wRedeem1.Body.Bytes(), &red1))
	assert.NotEmpty(t, red1.Token)

	wRedeem2 := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
		"token": cardA2.TokenPlain,
	})
	assert.Equal(t, http.StatusOK, wRedeem2.Code, wRedeem2.Body.String())
	var red2 struct {
		Token string `json:"token"`
	}
	assert.NoError(t, json.Unmarshal(wRedeem2.Body.Bytes(), &red2))

	// 6. Token-session JWT blocked on PUT /me, POST /refresh, POST /logout-all with 403
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPut, "/api/v1/me", red1.Token, map[string]any{"nama_lengkap": "X"}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/refresh", red1.Token, map[string]any{}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/logout-all", red1.Token, nil).Code)

	// 7. Scope isolation: Student A1's token is locked to taMath -> GET taMath 200, GET taIPA 404!
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], red1.Token, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taIPA"], red1.Token, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taB"], red1.Token, nil).Code)

	// 8. Single-student rotate: invalidates Student A1's OLD JWT immediately (401) while Student A2 continues working (200)!
	wRot := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/"+env.IDs["studentA1"]+"/rotate", guruMathJWT, nil)
	assert.Equal(t, http.StatusOK, wRot.Code, wRot.Body.String())
	assert.Equal(t, "no-store", wRot.Header().Get("Cache-Control"))

	var rotResp struct {
		Data struct {
			TokenPlain string `json:"token_plain"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wRot.Body.Bytes(), &rotResp))
	assert.NotEmpty(t, rotResp.Data.TokenPlain)
	assert.NotEqual(t, cardA1.TokenPlain, rotResp.Data.TokenPlain)

	// Old JWT for A1 MUST fail with 401 immediately!
	wOldA1 := env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], red1.Token, nil)
	assert.Equal(t, http.StatusUnauthorized, wOldA1.Code, "rotated student's old JWT must be immediately rejected")

	// Old plaintext token for A1 cannot be redeemed anymore (401)
	assert.Equal(t, http.StatusUnauthorized, env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{"token": cardA1.TokenPlain}).Code)

	// Classmate A2's JWT MUST STILL WORK (200)!
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], red2.Token, nil).Code)

	// Student A1 redeems rotated token -> works (200)
	wRedeemNew := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{"token": rotResp.Data.TokenPlain})
	assert.Equal(t, http.StatusOK, wRedeemNew.Code)
	var redNew struct{ Token string `json:"token"` }
	assert.NoError(t, json.Unmarshal(wRedeemNew.Body.Bytes(), &redNew))
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], redNew.Token, nil).Code)

	// 9. Generate printable A4 QR PDF
	wPDF := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/tokens/generate-pdf", guruMathJWT, map[string]any{})
	assert.Equal(t, http.StatusOK, wPDF.Code, wPDF.Body.String())
	assert.Equal(t, "application/pdf", wPDF.Header().Get("Content-Type"))
	assert.Equal(t, "no-store", wPDF.Header().Get("Cache-Control"))
	assert.True(t, strings.HasPrefix(wPDF.Body.String(), "%PDF-"), "response must be valid PDF bytes")

	// 10. Close session -> invalidates remaining active JWTs immediately
	wClose := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessionID+"/close", guruMathJWT, nil)
	assert.Equal(t, http.StatusOK, wClose.Code)
	assert.Equal(t, http.StatusUnauthorized, env.doJSON(http.MethodGet, "/api/v1/lms/classrooms/"+env.IDs["taMath"], red2.Token, nil).Code)
}
