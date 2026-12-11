package middleware

import (
	"bufio"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis/v8"
	"github.com/stretchr/testify/assert"
)

func TestFase2_SEC01_StudentSessionJWT_StrictRouteAllowlist(t *testing.T) {
	gin.SetMode(gin.TestMode)
	origKey := auth.JwtKey
	t.Cleanup(func() {
		auth.JwtKey = origKey
		ResetStudentTokenRevocationForTest()
		ConfigureStudentTokenRevocation(nil, nil)
	})
	auth.JwtKey = []byte("stage3-sec01-test-jwt-key-32bytes")
	ResetStudentTokenRevocationForTest()
	ConfigureStudentTokenRevocation(nil, nil)

	r := gin.New()
	okHandler := func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"ok": true}) }

	allowedRoutes := []struct {
		method string
		reg    string
		call   string
	}{
		{http.MethodGet, "/api/v1/lms/classrooms", "/api/v1/lms/classrooms"},
		{http.MethodGet, "/api/v1/lms/classrooms/:ta_id", "/api/v1/lms/classrooms/ta-1"},
		{http.MethodGet, "/api/v1/lms/materials/:id", "/api/v1/lms/materials/mat-1"},
		{http.MethodPost, "/api/v1/lms/materials/:id/progress", "/api/v1/lms/materials/mat-1/progress"},
		{http.MethodGet, "/api/v1/lms/assignments/:id", "/api/v1/lms/assignments/asg-1"},
		{http.MethodPost, "/api/v1/lms/assignments/:id/submissions", "/api/v1/lms/assignments/asg-1/submissions"},
		{http.MethodGet, "/api/v1/lms/submissions/:id", "/api/v1/lms/submissions/sub-1"},
		{http.MethodGet, "/api/v1/lms/attendance/sessions", "/api/v1/lms/attendance/sessions"},
		{http.MethodGet, "/api/v1/lms/attendance/sessions/:id", "/api/v1/lms/attendance/sessions/s-1"},
		{http.MethodGet, "/api/v1/lms/attendance/summary", "/api/v1/lms/attendance/summary"},
		{http.MethodGet, "/api/v1/schedules", "/api/v1/schedules"},
		{http.MethodGet, "/api/v1/schools/profile", "/api/v1/schools/profile"},
		{http.MethodPost, "/api/v1/media/upload", "/api/v1/media/upload"},
		{http.MethodGet, "/api/v1/media/:id/stream", "/api/v1/media/m-1/stream"},
		{http.MethodGet, "/api/v1/media/:id/presign", "/api/v1/media/m-1/presign"},
	}

	blockedRoutes := []struct {
		method string
		reg    string
		call   string
	}{
		{http.MethodGet, "/api/v1/students", "/api/v1/students"},
		{http.MethodGet, "/api/v1/students/:id", "/api/v1/students/stu-1"},
		{http.MethodGet, "/api/v1/grades", "/api/v1/grades"},
		{http.MethodGet, "/api/v1/reports/students/:student_id/pdf", "/api/v1/reports/students/stu-1/pdf"},
		{http.MethodGet, "/api/v1/attendances", "/api/v1/attendances"},
		{http.MethodGet, "/api/v1/student-health", "/api/v1/student-health"},
		{http.MethodGet, "/api/v1/student-evidences", "/api/v1/student-evidences"},
		{http.MethodGet, "/api/v1/development-narratives", "/api/v1/development-narratives"},
		{http.MethodGet, "/api/v1/me", "/api/v1/me"},
		{http.MethodPut, "/api/v1/me", "/api/v1/me"},
		{http.MethodPost, "/api/v1/logout-all", "/api/v1/logout-all"},
		{http.MethodGet, "/api/v1/teachers", "/api/v1/teachers"},
		{http.MethodGet, "/api/v1/schools", "/api/v1/schools"},
		{http.MethodPut, "/api/v1/schools/profile", "/api/v1/schools/profile"},
		{http.MethodPost, "/api/v1/schedules", "/api/v1/schedules"},
		{http.MethodPost, "/api/v1/lms/attendance/sync-report", "/api/v1/lms/attendance/sync-report"},
	}

	for _, rt := range allowedRoutes {
		r.Handle(rt.method, rt.reg, JWTAuth(), okHandler)
	}
	for _, rt := range blockedRoutes {
		r.Handle(rt.method, rt.reg, JWTAuth(), okHandler)
	}

	schoolID := "11111111-1111-1111-1111-111111111111"
	tokStr, err := auth.GenerateStudentSessionToken(
		"22222222-2222-2222-2222-222222222222",
		"33333333-3333-3333-3333-333333333333",
		"44444444-4444-4444-4444-444444444444",
		"lms_class",
		&schoolID,
		time.Now().Add(time.Hour),
	)
	assert.NoError(t, err)

	for _, rt := range allowedRoutes {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(rt.method, rt.call, nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code, "expected 200 for %s %s", rt.method, rt.call)
	}

	for _, rt := range blockedRoutes {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(rt.method, rt.call, nil)
		req.Header.Set("Authorization", "Bearer "+tokStr)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusForbidden, w.Code, "expected 403 for %s %s", rt.method, rt.call)
	}

	// Regular siswa account JWT (without token_scope/session_id) still allowed on /api/v1/me and /api/v1/students/:id.
	regularTok, err := auth.GenerateAccessTokenWithUserID("55555555-5555-5555-5555-555555555555", "siswa.biasa", auth.RoleSiswa, &schoolID)
	assert.NoError(t, err)
	wMe := httptest.NewRecorder()
	reqMe := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqMe.Header.Set("Authorization", "Bearer "+regularTok)
	r.ServeHTTP(wMe, reqMe)
	assert.Equal(t, http.StatusOK, wMe.Code)
}

func TestFase2_SEC07_FailureWeightedLimiter_ParallelBurstCappedByInFlightSemaphore(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := NewRateLimitStore(nil)
	limiter := FailureWeightedRateLimiter(FailureLimiterConfig{
		Store:            store,
		Prefix:           "burst_test",
		ValidLimitPerMin: 150,
		MaxInFlightPerIP: 10,
		FailShortLimit:   5,
		FailShortWindow:  time.Minute,
	})

	started := make(chan struct{}, 20)
	release := make(chan struct{})

	r := gin.New()
	r.POST("/redeem", limiter, func(c *gin.Context) {
		started <- struct{}{}
		<-release
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid"})
	})

	const total = 15
	codes := make([]int, total)
	var wg sync.WaitGroup
	wg.Add(total)
	for i := 0; i < total; i++ {
		idx := i
		go func() {
			defer wg.Done()
			w := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/redeem", nil)
			req.RemoteAddr = "10.10.0.5:43210"
			r.ServeHTTP(w, req)
			codes[idx] = w.Code
		}()
	}

	// Wait until 10 requests are actively in-flight, then allow a tiny moment for remaining 5 to hit 429
	for i := 0; i < 10; i++ {
		select {
		case <-started:
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for in-flight slot %d", i+1)
		}
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	var count401, count429 int
	for _, code := range codes {
		switch code {
		case http.StatusUnauthorized:
			count401++
		case http.StatusTooManyRequests:
			count429++
		}
	}
	assert.Equal(t, 10, count401, "at most 10 simultaneous in-flight attempts may proceed")
	assert.Equal(t, 5, count429, "excess simultaneous burst attempts must be rejected with 429")
}

func TestFase2_D06_UserOrIPKey_UsesStudentIDForTokenSessionStudents(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Token-session student: empty user_id, non-empty student_id
	w1 := httptest.NewRecorder()
	c1, _ := gin.CreateTestContext(w1)
	c1.Request = httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", nil)
	c1.Request.RemoteAddr = "10.20.30.40:12345"
	c1.Set("user_id", "")
	c1.Set("student_id", "stu-aaa")
	assert.Equal(t, "stu:stu-aaa", UserOrIPKey(c1))

	// Another student behind the exact same NAT IP gets a separate bucket key
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", nil)
	c2.Request.RemoteAddr = "10.20.30.40:54321"
	c2.Set("user_id", "")
	c2.Set("student_id", "stu-bbb")
	assert.Equal(t, "stu:stu-bbb", UserOrIPKey(c2))
	assert.NotEqual(t, UserOrIPKey(c1), UserOrIPKey(c2))

	// Regular user with user_id still uses uid:
	w3 := httptest.NewRecorder()
	c3, _ := gin.CreateTestContext(w3)
	c3.Request = httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", nil)
	c3.Set("user_id", "usr-123")
	c3.Set("student_id", "stu-ccc")
	assert.Equal(t, "uid:usr-123", UserOrIPKey(c3))
}

func startFakeEmptyRedisServer(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	assert.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				for {
					line, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if !strings.HasPrefix(line, "*") {
						continue
					}
					var argc int
					if _, err := strings.NewReader(strings.TrimSpace(line[1:])).Read(make([]byte, 0)); err == nil {
						for _, ch := range strings.TrimSpace(line[1:]) {
							argc = argc*10 + int(ch-'0')
						}
					}
					args := make([]string, 0, argc)
					for i := 0; i < argc; i++ {
						lenLine, err := r.ReadString('\n')
						if err != nil {
							return
						}
						if !strings.HasPrefix(lenLine, "$") {
							return
						}
						valLine, err := r.ReadString('\n')
						if err != nil {
							return
						}
						args = append(args, strings.TrimSpace(valLine))
					}
					if len(args) == 0 {
						continue
					}
					cmd := strings.ToUpper(args[0])
					switch cmd {
					case "EXISTS":
						// Simulate evicted / restarted empty Redis returning 0.
						_, _ = c.Write([]byte(":0\r\n"))
					case "SET":
						_, _ = c.Write([]byte("-ERR simulated redis write failure\r\n"))
					default:
						_, _ = c.Write([]byte("+OK\r\n"))
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().String()
}

func TestFase2_SEC08_RedisEvictionDoesNotResurrectRevokedTokenAndPositiveCacheInvalidates(t *testing.T) {
	t.Cleanup(func() {
		ResetStudentTokenRevocationForTest()
		ConfigureStudentTokenRevocation(nil, nil)
	})
	ResetStudentTokenRevocationForTest()

	addr := startFakeEmptyRedisServer(t)
	rc := redis.NewClient(&redis.Options{
		Addr:        addr,
		DialTimeout: 500 * time.Millisecond,
		ReadTimeout: 500 * time.Millisecond,
	})
	t.Cleanup(func() { _ = rc.Close() })

	var dbCalls int32
	revokedInDB := map[string]bool{
		"st-revoked": true,
		"st-active":  false,
	}
	ConfigureStudentTokenRevocation(rc, func(_ context.Context, stID, _ string) bool {
		atomic.AddInt32(&dbCalls, 1)
		return revokedInDB[stID]
	})

	// 1. Redis returns Exists=0 (simulating restart/eviction), yet DB knows st-revoked is revoked -> MUST return true!
	assert.True(t, IsStudentSessionTokenRevoked(context.Background(), "st-revoked", "sess-1"),
		"Redis cache miss/eviction must consult dbCheck and reject revoked token")
	assert.Equal(t, int32(1), atomic.LoadInt32(&dbCalls))

	// 2. Active token hits DB once, then serves from 15s positive cache on second call.
	assert.False(t, IsStudentSessionTokenRevoked(context.Background(), "st-active", "sess-1"))
	assert.Equal(t, int32(2), atomic.LoadInt32(&dbCalls))
	assert.False(t, IsStudentSessionTokenRevoked(context.Background(), "st-active", "sess-1"))
	assert.Equal(t, int32(2), atomic.LoadInt32(&dbCalls), "positive active cache should avoid redundant DB hit within 15s")

	// 3. Marking st-active revoked immediately invalidates positive cache even if Redis SET errors!
	MarkStudentTokenRevoked(context.Background(), "st-active", time.Hour)
	assert.True(t, IsStudentSessionTokenRevoked(context.Background(), "st-active", "sess-1"),
		"MarkStudentTokenRevoked must immediately invalidate positive cache")
}
