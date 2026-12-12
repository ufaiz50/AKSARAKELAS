package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestFase3_CBT_TokenSession_StrictRouteIsolationAndTargetPropagation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() {
		auth.JwtKey = origKey
		ResetStudentTokenRevocationForTest()
		ConfigureStudentTokenRevocation(nil, nil)
	})
	auth.JwtKey = []byte("fase3-cbt-sec01-test-jwt-key-32b!")
	ResetStudentTokenRevocationForTest()
	ConfigureStudentTokenRevocation(nil, nil)

	r := gin.New()
	var capturedTargetType, capturedTargetID string
	okHandler := func(c *gin.Context) {
		if v, ok := c.Get("target_entity_type"); ok {
			capturedTargetType, _ = v.(string)
		}
		if v, ok := c.Get("target_entity_id"); ok {
			capturedTargetID, _ = v.(string)
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}

	allowedRoutes := []struct {
		method string
		reg    string
		call   string
	}{
		{http.MethodGet, "/api/v1/cbt/exams/:id", "/api/v1/cbt/exams/exam-1"},
		{http.MethodPost, "/api/v1/cbt/exams/:id/attempts", "/api/v1/cbt/exams/exam-1/attempts"},
		{http.MethodGet, "/api/v1/cbt/attempts/:id", "/api/v1/cbt/attempts/att-1"},
		{http.MethodPut, "/api/v1/cbt/attempts/:id/answers", "/api/v1/cbt/attempts/att-1/answers"},
		{http.MethodPost, "/api/v1/cbt/attempts/:id/submit", "/api/v1/cbt/attempts/att-1/submit"},
		{http.MethodGet, "/api/v1/cbt/attempts/:id/result", "/api/v1/cbt/attempts/att-1/result"},
		{http.MethodGet, "/api/v1/media/:id/stream", "/api/v1/media/m-1/stream"},
		{http.MethodGet, "/api/v1/media/:id/presign", "/api/v1/media/m-1/presign"},
		{http.MethodGet, "/api/v1/schools/profile", "/api/v1/schools/profile"},
	}

	blockedRoutes := []struct {
		method string
		reg    string
		call   string
	}{
		{http.MethodGet, "/api/v1/lms/classrooms", "/api/v1/lms/classrooms"},
		{http.MethodGet, "/api/v1/lms/materials/:id", "/api/v1/lms/materials/mat-1"},
		{http.MethodGet, "/api/v1/lms/assignments/:id", "/api/v1/lms/assignments/asg-1"},
		{http.MethodPost, "/api/v1/lms/assignments/:id/submissions", "/api/v1/lms/assignments/asg-1/submissions"},
		{http.MethodGet, "/api/v1/schedules", "/api/v1/schedules"},
		{http.MethodGet, "/api/v1/students", "/api/v1/students"},
		{http.MethodGet, "/api/v1/grades", "/api/v1/grades"},
		{http.MethodGet, "/api/v1/reports/summary", "/api/v1/reports/summary"},
		{http.MethodPost, "/api/v1/media/upload", "/api/v1/media/upload"},
		{http.MethodGet, "/api/v1/cbt/questions", "/api/v1/cbt/questions"},
		{http.MethodGet, "/api/v1/cbt/exams/:id/attempts", "/api/v1/cbt/exams/exam-1/attempts"},
		{http.MethodPut, "/api/v1/cbt/exams/:id", "/api/v1/cbt/exams/exam-1"},
		{http.MethodGet, "/api/v1/cbt/classrooms/:ta_id/exams", "/api/v1/cbt/classrooms/ta-1/exams"},
	}

	for _, rt := range allowedRoutes {
		r.Handle(rt.method, rt.reg, JWTAuth(), okHandler)
	}
	for _, rt := range blockedRoutes {
		r.Handle(rt.method, rt.reg, JWTAuth(), okHandler)
	}

	schoolID := "11111111-1111-1111-1111-111111111111"
	examID := "99999999-9999-9999-9999-999999999999"
	tokStr, err := auth.GenerateStudentSessionToken(
		"22222222-2222-2222-2222-222222222222",
		"33333333-3333-3333-3333-333333333333",
		"44444444-4444-4444-4444-444444444444",
		"cbt_exam",
		&schoolID,
		time.Now().Add(time.Hour),
		"cbt_exam",
		examID,
	)
	assert.NoError(t, err)

	for _, rt := range allowedRoutes {
		capturedTargetType = ""
		capturedTargetID = ""
		w := httptest.NewRecorder()
		req := httptest.NewRequest(rt.method, rt.call, nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "cbt_exam token must be allowed on %s %s", rt.method, rt.call)
		assert.Equal(t, "cbt_exam", capturedTargetType)
		assert.Equal(t, examID, capturedTargetID)
	}

	for _, rt := range blockedRoutes {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(rt.method, rt.call, nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, "cbt_exam token MUST be blocked (403) on %s %s", rt.method, rt.call)
	}
}

func TestFase3_CBT_AutosaveRateLimiter_NATSafetyPerAttempt(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewRateLimitStore(nil)
	r := gin.New()
	r.PUT("/api/v1/cbt/attempts/:id/answers", CBTAutosaveRateLimiter(store), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"ok": true})
	})

	// 60 requests on attempt-A from shared school NAT IP succeed; 61st gets 429.
	for i := 1; i <= 60; i++ {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPut, "/api/v1/cbt/attempts/attempt-A/answers", nil)
		req.RemoteAddr = "203.0.113.5:50000"
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "request %d for attempt-A should pass", i)
	}
	w61 := httptest.NewRecorder()
	req61 := httptest.NewRequest(http.MethodPut, "/api/v1/cbt/attempts/attempt-A/answers", nil)
	req61.RemoteAddr = "203.0.113.5:50000"
	r.ServeHTTP(w61, req61)
	assert.Equal(t, http.StatusTooManyRequests, w61.Code)

	// Different student attempt-B from the EXACT SAME school NAT IP is NOT throttled!
	wB := httptest.NewRecorder()
	reqB := httptest.NewRequest(http.MethodPut, "/api/v1/cbt/attempts/attempt-B/answers", nil)
	reqB.RemoteAddr = "203.0.113.5:50000"
	r.ServeHTTP(wB, reqB)
	assert.Equal(t, http.StatusOK, wB.Code)
}
