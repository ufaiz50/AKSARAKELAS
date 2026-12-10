package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestFinalizeReadyRouteRoleGuard(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		role string
		want int
	}{{"guru", http.StatusForbidden}, {"admin", http.StatusNoContent}, {"super_admin", http.StatusNoContent}} {
		r := gin.New()
		r.POST("/reports/classes/:class_id/finalize-ready", func(c *gin.Context) { c.Set("role", tc.role); c.Next() }, RequireRoles("super_admin", "admin"), func(c *gin.Context) { c.Status(http.StatusNoContent) })
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/reports/classes/1/finalize-ready", nil))
		if w.Code != tc.want {
			t.Errorf("role %q: got %d want %d", tc.role, w.Code, tc.want)
		}
	}
}
