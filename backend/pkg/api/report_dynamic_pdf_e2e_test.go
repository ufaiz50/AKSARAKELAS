package api

import (
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestReportDynamicCategoryPDFE2E(t *testing.T) {
	dsn := os.Getenv("E2E_TEST_DSN")
	if dsn == "" {
		t.Skip("no E2E_TEST_DSN")
	}
	gdb, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	repo := NewReportRepository(&database.GormDatabase{DB: gdb})
	schoolID := "4a4c17b8-e85e-5b83-a390-664ae0509d1f"
	gin.SetMode(gin.TestMode)

	for _, category := range []string{"foundation_element", "local_content", "mulok", "extracurricular", "pai", "ppra"} {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest("GET", "/?semester=1&academic_year=2026/2027", nil)
		c.Request = req
		c.Params = gin.Params{
			{Key: "category", Value: category},
			{Key: "student_id", Value: "f17b88fd-b59f-5abf-981b-0908b68f13b4"},
		}
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)
		repo.PrintDynamicCategoryStudentPDF(c)
		body := w.Body.String()
		t.Logf("category=%s status=%d ctype=%q disposition=%q prefix=%q", category, w.Code,
			w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"), firstN(body, 8))
		if w.Code != 200 && w.Code != 404 {
			t.Errorf("category %s unexpected status %d: %s", category, w.Code, firstN(body, 200))
		}
	}

	// class endpoint
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/?semester=1&academic_year=2026/2027", nil)
	c.Params = gin.Params{{Key: "category", Value: "foundation_element"}, {Key: "class_id", Value: "253e2e3d-2a80-5e10-a43b-0c83b06a3e38"}}
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)
	repo.PrintDynamicCategoryClassPDF(c)
	t.Logf("class status=%d ctype=%q disposition=%q prefix=%q", w.Code,
		w.Header().Get("Content-Type"), w.Header().Get("Content-Disposition"), firstN(w.Body.String(), 8))
	if w.Code != 200 && w.Code != 404 {
		t.Errorf("class unexpected status %d: %s", w.Code, firstN(w.Body.String(), 200))
	}
}

func firstN(s string, n int) string {
	if len(s) < n {
		return s
	}
	if n > 0 && len(s) > n {
		return strings.TrimSpace(s[:n])
	}
	return s
}
