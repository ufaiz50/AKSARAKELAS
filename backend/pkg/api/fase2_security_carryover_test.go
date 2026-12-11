package api

import (
	"context"
	"database/sql/driver"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func TestFase2_SEC11_NATSafeRateLimiting_LoginAndRedeem(t *testing.T) {
	t.Run("40_students_behind_one_school_NAT_IP_redeem_valid_tokens_with_200", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		adminJWT := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])

		// Seed 40 students in classA
		for i := 0; i < 40; i++ {
			stID := uuid.NewString()
			env.Store.seedRow("students", map[string]driver.Value{
				"id": stID, "school_id": env.IDs["schoolA"], "class_id": env.IDs["classA"],
				"nama": fmt.Sprintf("Siswa Lab %02d", i+1), "nis": fmt.Sprintf("261%02d", i+1), "status": "aktif",
			})
			env.Store.seedRow("student_enrollments", map[string]driver.Value{
				"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "student_id": stID, "class_id": env.IDs["classA"],
				"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
			})
		}

		// Create session & generate tokens
		wSess := env.doJSON(http.MethodPost, "/api/v1/student-sessions", adminJWT, map[string]any{
			"academic_year_id": env.IDs["ayA"],
			"semester_id":      env.IDs["semA"],
			"class_id":         env.IDs["classA"],
			"title":            "Sesi Lab Komputer 40 Siswa",
			"expires_at":       time.Now().UTC().Add(2 * time.Hour),
		})
		assert.Equal(t, http.StatusCreated, wSess.Code, wSess.Body.String())
		var sessResp struct {
			Data struct{ ID string } `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(wSess.Body.Bytes(), &sessResp))

		wGen := env.doJSON(http.MethodPost, "/api/v1/student-sessions/"+sessResp.Data.ID+"/tokens/generate", adminJWT, map[string]any{})
		assert.Equal(t, http.StatusCreated, wGen.Code, wGen.Body.String())
		var genResp struct {
			Data struct {
				Cards []struct {
					TokenPlain string `json:"token_plain"`
				} `json:"cards"`
			} `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(wGen.Body.Bytes(), &genResp))
		assert.GreaterOrEqual(t, len(genResp.Data.Cards), 40)

		// All 40 students redeem from the SAME school NAT IP -> ALL MUST SUCCEED (200)
		for i := 0; i < 40; i++ {
			w := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
				"token": genResp.Data.Cards[i].TokenPlain,
			})
			assert.Equal(t, http.StatusOK, w.Code, "student %d failed behind school NAT: %s", i+1, w.Body.String())
		}
	})

	t.Run("failed_student_token_redeems_throttled_at_6th_attempt_with_429_json_and_retry_after", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		for i := 1; i <= 5; i++ {
			w := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
				"token": "AAAAA-BBBBB",
			})
			assert.Equal(t, http.StatusUnauthorized, w.Code, "attempt %d should be 401", i)
		}
		w6 := env.doJSON(http.MethodPost, "/api/v1/student-tokens/redeem", "", map[string]any{
			"token": "AAAAA-BBBBB",
		})
		assert.Equal(t, http.StatusTooManyRequests, w6.Code, w6.Body.String())
		assert.NotEmpty(t, w6.Header().Get("Retry-After"))
		assert.Contains(t, w6.Header().Get("Content-Type"), "application/json")
		assert.Contains(t, w6.Body.String(), "terlalu banyak percobaan")
		assert.Contains(t, w6.Body.String(), "retry_after")
	})

	t.Run("failed_logins_throttled_at_11th_attempt_with_429_json", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		for i := 1; i <= 10; i++ {
			w := env.doJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
				"username": "admin.a",
				"password": "WrongPassword!",
			})
			assert.Equal(t, http.StatusUnauthorized, w.Code, "attempt %d should be 401", i)
		}
		w11 := env.doJSON(http.MethodPost, "/api/v1/login", "", map[string]any{
			"username": "admin.a",
			"password": "WrongPassword!",
		})
		assert.Equal(t, http.StatusTooManyRequests, w11.Code, w11.Body.String())
		assert.NotEmpty(t, w11.Header().Get("Retry-After"))
		assert.Contains(t, w11.Body.String(), "terlalu banyak percobaan")
	})
}

func TestFase2_SEC13_S3FailFastNoSilentFallbackInReleaseMode(t *testing.T) {
	origMode := gin.Mode()
	defer gin.SetMode(origMode)

	t.Setenv("STORAGE_DRIVER", "s3")
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("S3_BUCKET", "")
	t.Setenv("S3_ACCESS_KEY", "")
	t.Setenv("S3_SECRET_KEY", "")
	t.Setenv("MINIO_ENDPOINT", "")
	t.Setenv("MINIO_BUCKET", "")
	t.Setenv("MINIO_ACCESS_KEY", "")
	t.Setenv("MINIO_SECRET_KEY", "")

	_, err := storage.ValidateFromEnv(context.Background())
	assert.Error(t, err, "ValidateFromEnv must fail when STORAGE_DRIVER=s3 lacks credentials")

	gin.SetMode(gin.ReleaseMode)
	store := newFase2Store()
	db := newFase2TestDB(store)
	repo := NewMediaRepository(db)
	assert.Error(t, repo.InitErr, "NewMediaRepository must capture init error in release mode")
	assert.Nil(t, repo.Storage, "NewMediaRepository must NEVER silently fall back to filesystem in release mode")
	assert.Equal(t, "s3", repo.DriverName)
}

func TestFase2_SEC14_ImpersonationBlocksPutMeAndWritesAuditLog(t *testing.T) {
	env := setupFase2TestEnv(t)
	sA := env.IDs["schoolA"]
	impToken, err := auth.GenerateImpersonatedAccessTokenWithUserID(env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, &sA, "admin.a")
	assert.NoError(t, err)

	w := env.doJSON(http.MethodPut, "/api/v1/me", impToken, map[string]any{
		"nama_lengkap": "Hijacked Name",
	})
	assert.Equal(t, http.StatusForbidden, w.Code, w.Body.String())

	// Verify append-only audit log was written
	logs := env.Store.rows("audit_logs")
	found := false
	for _, row := range logs {
		if valStr(row["action"]) == "impersonation_self_update_blocked" {
			found = true
			assert.NotEmpty(t, valStr(row["ip_address"]))
			break
		}
	}
	assert.True(t, found, "expected audit_logs entry with action=impersonation_self_update_blocked")
}

func TestFase2_SEC17_ReleaseDocsDisabledAndAvatarMagicByteValidation(t *testing.T) {
	t.Run("docs_and_openapi_disabled_in_release_mode_unless_ENABLE_API_DOCS_true", func(t *testing.T) {
		origMode := gin.Mode()
		defer gin.SetMode(origMode)

		t.Setenv("STORAGE_DRIVER", "filesystem")
		t.Setenv("UPLOAD_DIR", t.TempDir())
		t.Setenv("JWT_SECRET_KEY", "release-test-secret-key-32bytes!")
		t.Setenv("CORS_ALLOWED_ORIGINS", "https://aksarakelas.my.id")
		t.Setenv("ENABLE_API_DOCS", "")
		auth.JwtKey = []byte("release-test-secret-key-32bytes!")

		gin.SetMode(gin.ReleaseMode)
		store := newFase2Store()
		db := newFase2TestDB(store)
		ctx := context.Background()
		r := NewRouter(zap.NewNop(), db, &ctx)

		wDocs := httptest.NewRecorder()
		r.ServeHTTP(wDocs, httptest.NewRequest(http.MethodGet, "/docs", nil))
		assert.Equal(t, http.StatusNotFound, wDocs.Code)

		wSpec := httptest.NewRecorder()
		r.ServeHTTP(wSpec, httptest.NewRequest(http.MethodGet, "/openapi.yaml", nil))
		assert.Equal(t, http.StatusNotFound, wSpec.Code)

		// When explicitly enabled
		t.Setenv("ENABLE_API_DOCS", "true")
		rEnabled := NewRouter(zap.NewNop(), db, &ctx)
		wDocsOn := httptest.NewRecorder()
		rEnabled.ServeHTTP(wDocsOn, httptest.NewRequest(http.MethodGet, "/docs", nil))
		assert.Equal(t, http.StatusOK, wDocsOn.Code)
	})

	t.Run("avatar_rejects_svg_and_disguised_png_with_415_and_accepts_valid_png_and_internal_media", func(t *testing.T) {
		env := setupFase2TestEnv(t)
		guruJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

		// 1. SVG data URL -> 415
		svgB64 := base64.StdEncoding.EncodeToString([]byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"/>`))
		wSVG := env.doJSON(http.MethodPut, "/api/v1/me", guruJWT, map[string]any{
			"avatar": "data:image/svg+xml;base64," + svgB64,
		})
		assert.Equal(t, http.StatusUnsupportedMediaType, wSVG.Code, wSVG.Body.String())

		// 2. Disguised HTML pretending to be image/png -> 415
		fakePNGB64 := base64.StdEncoding.EncodeToString([]byte(`<html><script>alert(1)</script></html>`))
		wFake := env.doJSON(http.MethodPut, "/api/v1/me", guruJWT, map[string]any{
			"avatar": "data:image/png;base64," + fakePNGB64,
		})
		assert.Equal(t, http.StatusUnsupportedMediaType, wFake.Code, wFake.Body.String())

		// 3. Valid PNG data URL -> 200
		validPNGB64 := base64.StdEncoding.EncodeToString(validTinyPNGBytes)
		wValid := env.doJSON(http.MethodPut, "/api/v1/me", guruJWT, map[string]any{
			"avatar": "data:image/png;base64," + validPNGB64,
		})
		assert.Equal(t, http.StatusOK, wValid.Code, wValid.Body.String())

		// 4. Valid internal media stream URL -> 200
		wInternal := env.doJSON(http.MethodPut, "/api/v1/me", guruJWT, map[string]any{
			"avatar": "/api/v1/media/" + uuid.NewString() + "/stream",
		})
		assert.Equal(t, http.StatusOK, wInternal.Code, wInternal.Body.String())
	})
}
