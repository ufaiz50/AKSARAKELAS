package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/middleware"
)

func TestTenantIsolation_RejectClientProvidedSchoolIDForGuruAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Simulated guru session with school A
	schoolA := "11111111-1111-1111-1111-111111111111"
	c.Set("role", "guru")
	c.Set("school_id", &schoolA)

	// Guru attempts to write with school B
	schoolB := "22222222-2222-2222-2222-222222222222"
	resolved, role, ok := resolveWriteSchoolID(c, &schoolB)

	if ok {
		t.Fatalf("expected resolveWriteSchoolID to reject client-provided school_id for role guru, but got ok=true, resolved=%v", resolved)
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 Bad Request, got %d", w.Code)
	}
	if role != "guru" {
		t.Fatalf("expected role guru, got %s", role)
	}
}

func TestTenantIsolation_AllowMatchingClientProvidedSchoolIDForAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	// Simulated admin session with school A
	schoolA := "11111111-1111-1111-1111-111111111111"
	c.Set("role", "admin")
	c.Set("school_id", &schoolA)

	// Admin sends payload with matching school A
	bodySchoolA := "11111111-1111-1111-1111-111111111111"
	resolved, role, ok := resolveWriteSchoolID(c, &bodySchoolA)

	if !ok {
		t.Fatalf("expected resolveWriteSchoolID to allow matching client-provided school_id for admin, got ok=false")
	}
	if resolved == nil || *resolved != schoolA {
		t.Fatalf("expected resolved school_id %s, got %v", schoolA, resolved)
	}
	if role != "admin" {
		t.Fatalf("expected role admin, got %s", role)
	}
}

func TestTenantIsolation_AllowContextSchoolIDWhenBodyNil(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	schoolA := "11111111-1111-1111-1111-111111111111"
	c.Set("role", "admin")
	c.Set("school_id", &schoolA)

	resolved, role, ok := resolveWriteSchoolID(c, nil)
	if !ok {
		t.Fatalf("expected ok=true when body school_id is nil, got false")
	}
	if resolved == nil || *resolved != schoolA {
		t.Fatalf("expected resolved school_id %s, got %v", schoolA, resolved)
	}
	if role != "admin" {
		t.Fatalf("expected role admin, got %s", role)
	}
}

func TestTenantIsolation_SuperAdminRequiresSchoolID(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)

	c.Set("role", "super_admin")
	c.Set("school_id", (*string)(nil))

	// Super admin without body school_id should fail
	_, _, ok := resolveWriteSchoolID(c, nil)
	if ok {
		t.Fatalf("expected resolveWriteSchoolID to fail when super_admin does not provide school_id in body")
	}
	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 Bad Request, got %d", w.Code)
	}

	// Super admin with body school_id should succeed
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Set("role", "super_admin")
	schoolTarget := "33333333-3333-3333-3333-333333333333"
	resolved, role, ok := resolveWriteSchoolID(c2, &schoolTarget)
	if !ok || resolved == nil || *resolved != schoolTarget {
		t.Fatalf("expected super_admin to succeed with target school, got ok=%v, resolved=%v", ok, resolved)
	}
	if role != "super_admin" {
		t.Fatalf("expected role super_admin, got %s", role)
	}
}

func TestJWTAuth_BearerAndQueryToken(t *testing.T) {
	gin.SetMode(gin.TestMode)
	auth.JwtKey = []byte("test-secret-key-32-characters-long!!")

	schoolID := "11111111-1111-1111-1111-111111111111"
	token, err := auth.GenerateAccessToken("guru1", "guru", &schoolID)
	if err != nil {
		t.Fatalf("failed to generate token: %v", err)
	}

	// Test 1: Header
	r := gin.New()
	r.Use(middleware.JWTAuth())
	r.GET("/test-auth", func(c *gin.Context) {
		role, _ := c.Get("role")
		sid, _ := c.Get("school_id")
		c.JSON(http.StatusOK, gin.H{"role": role, "school_id": sid})
	})

	req, _ := http.NewRequest(http.MethodGet, "/test-auth", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 with Bearer header, got %d: %s", w.Code, w.Body.String())
	}

	// Test 2: Insecure ?token= query param MUST be rejected (removed in Fase 1.0 hardening)
	req2, _ := http.NewRequest(http.MethodGet, "/test-auth?token="+token, nil)
	w2 := httptest.NewRecorder()
	r.ServeHTTP(w2, req2)
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when only ?token= query param is provided, got %d: %s", w2.Code, w2.Body.String())
	}

	// Test 3: Missing token
	req3, _ := http.NewRequest(http.MethodGet, "/test-auth", nil)
	w3 := httptest.NewRecorder()
	r.ServeHTTP(w3, req3)
	if w3.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when token missing, got %d", w3.Code)
	}
}
