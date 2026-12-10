package api

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

// TestListSchools_RequireTenantAdminScopedByJWT verifies that requireTenant
// (used by ListSchools) scopes an admin (school-scoped) user to the school_id
// carried in the JWT context, rather than returning nil. A non-nil schoolID
// causes ListSchools to apply Where("id = ?", *schoolID), ensuring an admin
// only receives their own school and preventing cross-tenant IDOR.
func TestListSchools_RequireTenantAdminScopedByJWT(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools?offset=0&limit=200", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	resolved, role, ok := requireTenant(c)
	if !ok {
		t.Fatalf("expected requireTenant to succeed for admin, got ok=false (status %d)", w.Code)
	}
	if role != "admin" {
		t.Fatalf("expected role admin, got %s", role)
	}
	if resolved == nil {
		t.Fatalf("expected requireTenant to return non-nil schoolID for admin so ListSchools applies tenant filter; got nil")
	}
	if *resolved != schoolID {
		t.Fatalf("expected resolved school_id %s, got %s", schoolID, *resolved)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("expected no error response written (status 200 default), got %d", w.Code)
	}
}

// TestListSchools_RequireTenantSuperAdminUnscoped verifies that a super_admin
// without a school_id query param receives a nil schoolID from requireTenant,
// preserving the legacy behaviour of returning all schools.
func TestListSchools_RequireTenantSuperAdminUnscoped(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools?offset=0&limit=200", nil)
	c.Set("role", "super_admin")
	c.Set("school_id", (*string)(nil))

	resolved, role, ok := requireTenant(c)
	if !ok {
		t.Fatalf("expected requireTenant to succeed for super_admin, got ok=false (status %d)", w.Code)
	}
	if role != "super_admin" {
		t.Fatalf("expected role super_admin, got %s", role)
	}
	if resolved != nil {
		t.Fatalf("expected requireTenant to return nil schoolID for super_admin without school_id param; got %s", *resolved)
	}
}

// TestListSchools_RequireTenantSuperAdminHonorsSchoolIDParam verifies that a
// super_admin can still scope via the school_id query param (legacy behaviour).
func TestListSchools_RequireTenantSuperAdminHonorsSchoolIDParam(t *testing.T) {
	gin.SetMode(gin.TestMode)

	target := "22222222-2222-2222-2222-222222222222"
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools?offset=0&limit=200&school_id="+target, nil)
	c.Set("role", "super_admin")
	c.Set("school_id", (*string)(nil))

	resolved, _, ok := requireTenant(c)
	if !ok {
		t.Fatalf("expected requireTenant to succeed for super_admin with school_id param, got ok=false")
	}
	if resolved == nil || *resolved != target {
		t.Fatalf("expected resolved school_id %s, got %v", target, resolved)
	}
}

// TestListSchools_RequireTenantAdminFallbackInTestMode verifies that an admin
// without a school_id in context receives the TestMode fallback school ID
// (see tenant.go), so ListSchools still applies a tenant filter rather than
// silently returning all schools. This documents the test-mode fallback noted
// in the task constraints (00000000-0000-0000-0000-000000000001).
func TestListSchools_RequireTenantAdminFallbackInTestMode(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/schools?offset=0&limit=200", nil)
	c.Set("role", "admin")
	c.Set("school_id", (*string)(nil))

	resolved, _, ok := requireTenant(c)
	if !ok {
		t.Fatalf("expected requireTenant to succeed for admin via TestMode fallback, got ok=false (status %d)", w.Code)
	}
	if resolved == nil {
		t.Fatalf("expected TestMode fallback schoolID, got nil")
	}
	const expected = "00000000-0000-0000-0000-000000000001"
	if *resolved != expected {
		t.Fatalf("expected fallback schoolID %s, got %s", expected, *resolved)
	}
}
