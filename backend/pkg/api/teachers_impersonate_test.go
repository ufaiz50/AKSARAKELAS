package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

const (
	impSchoolA = "11111111-1111-1111-1111-111111111111"
	impSchoolB = "22222222-2222-2222-2222-222222222222"
)

type impCase struct {
	callerRole     string
	callerSchool   *string
	impersonatedBy string       // already impersonating
	target         *models.User // nil -> not found
	scoped         bool
	expectAudit    bool
}

func runImpersonate(t *testing.T, tc impCase) (*httptest.ResponseRecorder, *models.AuditLog) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	auth.JwtKey = []byte("test-secret")
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()
	mockDB := database.NewMockDatabase(ctrl)
	ctx := context.Background()
	repo := NewUserRepository(mockDB, &ctx)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/teachers/target-id/impersonate", nil)
	c.Params = gin.Params{{Key: "id", Value: "target-id"}}
	c.Set("username", "caller")
	c.Set("role", tc.callerRole)
	c.Set("school_id", tc.callerSchool)
	if tc.impersonatedBy != "" {
		c.Set("impersonated_by", tc.impersonatedBy)
	}

	var saved *models.AuditLog
	if tc.callerRole == "super_admin" || tc.callerRole == "admin" {
		if tc.impersonatedBy == "" {
			q1 := database.NewMockDatabase(ctrl)
			mockDB.EXPECT().Where("id = ?", "target-id").Return(q1)
			var last database.Database = q1
			if tc.scoped {
				q2 := database.NewMockDatabase(ctrl)
				q1.EXPECT().Where("school_id = ?", *tc.callerSchool).Return(q2)
				last = q2
			}
			first := database.NewMockDatabase(ctrl)
			last.(*database.MockDatabase).EXPECT().First(gomock.Any()).DoAndReturn(func(dest interface{}, _ ...interface{}) database.Database {
				if tc.target != nil {
					*(dest.(*models.User)) = *tc.target
				}
				return first
			})
			if tc.target != nil {
				first.EXPECT().Error().Return(nil)
			} else {
				first.EXPECT().Error().Return(gorm.ErrRecordNotFound)
			}
			if tc.expectAudit {
				mockDB.EXPECT().Create(gomock.Any()).DoAndReturn(func(v interface{}) *gorm.DB {
					saved = v.(*models.AuditLog)
					return &gorm.DB{}
				})
			}
		}
	}

	repo.ImpersonateTeacher(c)
	return w, saved
}

func ptr(s string) *string { return &s }

func TestImpersonate_SuperAdminToGuruAndAdmin(t *testing.T) {
	for _, role := range []string{"guru", "admin"} {
		target := &models.User{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "target-id"}, Username: "t1", Role: role, SchoolID: ptr(impSchoolB)}
		w, audit := runImpersonate(t, impCase{callerRole: "super_admin", target: target, expectAudit: true})
		assert.Equal(t, http.StatusOK, w.Code, role)
		assert.Contains(t, w.Body.String(), `"impersonated_by":"caller"`)
		assert.Contains(t, w.Body.String(), `"access_token"`)
		if assert.NotNil(t, audit) {
			assert.Equal(t, "user_impersonated", audit.Action)
			assert.Equal(t, "target-id", audit.EntityID)
			assert.Equal(t, "caller", audit.Actor)
			assert.Contains(t, audit.AfterJSON, "t1")
		}
	}
}

func TestImpersonate_TokenCarriesClaim(t *testing.T) {
	target := &models.User{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "target-id"}, Username: "t1", Role: "guru", SchoolID: ptr(impSchoolA)}
	w, _ := runImpersonate(t, impCase{callerRole: "super_admin", target: target, expectAudit: true})
	assert.Equal(t, http.StatusOK, w.Code)
	var body struct {
		Token string `json:"token"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	claims := &auth.Claims{}
	tok, err := jwt.ParseWithClaims(body.Token, claims, func(*jwt.Token) (interface{}, error) { return auth.JwtKey, nil })
	assert.NoError(t, err)
	assert.True(t, tok.Valid)
	assert.Equal(t, "t1", claims.Username)
	assert.Equal(t, "guru", claims.Role)
	assert.Equal(t, "caller", claims.ImpersonatedBy)
}

func user(role string, school *string) *models.User {
	return &models.User{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: "target-id"}, Username: "t1", Role: role, SchoolID: school}
}

func TestImpersonate_AdminToGuruSameSchool(t *testing.T) {
	w, audit := runImpersonate(t, impCase{callerRole: "admin", callerSchool: ptr(impSchoolA), scoped: true, target: user("guru", ptr(impSchoolA)), expectAudit: true})
	assert.Equal(t, http.StatusOK, w.Code)
	if assert.NotNil(t, audit) {
		assert.Equal(t, "user_impersonated", audit.Action)
	}
}

func TestImpersonate_AdminCannotImpersonateAdmin(t *testing.T) {
	w, audit := runImpersonate(t, impCase{callerRole: "admin", callerSchool: ptr(impSchoolA), scoped: true, target: user("admin", ptr(impSchoolA))})
	assert.Equal(t, http.StatusForbidden, w.Code)
	assert.Nil(t, audit)
	assert.NotContains(t, w.Body.String(), "access_token")
}

func TestImpersonate_AdminCannotImpersonateSuperAdmin(t *testing.T) {
	w, _ := runImpersonate(t, impCase{callerRole: "admin", callerSchool: ptr(impSchoolA), scoped: true, target: user("super_admin", ptr(impSchoolA))})
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestImpersonate_SuperAdminCannotImpersonateSuperAdmin(t *testing.T) {
	w, _ := runImpersonate(t, impCase{callerRole: "super_admin", target: user("super_admin", nil)})
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestImpersonate_AdminCrossSchoolNotFound(t *testing.T) {
	// school-scoped query returns not found for teacher in other school
	w, _ := runImpersonate(t, impCase{callerRole: "admin", callerSchool: ptr(impSchoolA), scoped: true, target: nil})
	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestImpersonate_GuruForbidden(t *testing.T) {
	w, _ := runImpersonate(t, impCase{callerRole: "guru", callerSchool: ptr(impSchoolA)})
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestImpersonate_NestedForbidden(t *testing.T) {
	w, _ := runImpersonate(t, impCase{callerRole: "admin", callerSchool: ptr(impSchoolA), impersonatedBy: "boss"})
	assert.Equal(t, http.StatusForbidden, w.Code)
}

func TestAuditActor_Impersonated(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	assert.Equal(t, "system", auditActor(c))
	c.Set("username", "guru1")
	assert.Equal(t, "guru1", auditActor(c))
	c.Set("impersonated_by", "")
	assert.Equal(t, "guru1", auditActor(c))
	c.Set("impersonated_by", "admin1")
	assert.Equal(t, "guru1 (impersonated by admin1)", auditActor(c))
}
