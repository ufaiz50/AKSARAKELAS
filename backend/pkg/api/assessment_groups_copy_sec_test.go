package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

type secFakeCopyDB struct {
	*fakeCopyDB
	schools []models.School
}

func (s *secFakeCopyDB) Where(query interface{}, args ...interface{}) database.Database {
	return &secFakeCopyDB{
		fakeCopyDB: s.fakeCopyDB.Where(query, args...).(*fakeCopyDB),
		schools:    s.schools,
	}
}

func (s *secFakeCopyDB) Preload(query string, args ...interface{}) database.Database {
	return &secFakeCopyDB{
		fakeCopyDB: s.fakeCopyDB.Preload(query, args...).(*fakeCopyDB),
		schools:    s.schools,
	}
}

func (s *secFakeCopyDB) First(dest interface{}, conds ...interface{}) database.Database {
	if out, ok := dest.(*models.School); ok {
		for _, sc := range s.schools {
			matched := true
			for _, w := range s.wheres {
				if strings.TrimSpace(w.query) == "id = ?" && sc.ID != w.args[0].(string) {
					matched = false
					break
				}
			}
			if matched {
				*out = sc
				return &secFakeCopyDB{fakeCopyDB: &fakeCopyDB{store: s.store, err: nil}, schools: s.schools}
			}
		}
		return &secFakeCopyDB{fakeCopyDB: &fakeCopyDB{store: s.store, err: gorm.ErrRecordNotFound}, schools: s.schools}
	}
	return s.fakeCopyDB.First(dest, conds...)
}

func executeSecCopyRequest(
	store *fakeCopyStore,
	schools []models.School,
	role string,
	schoolID *string,
	impersonatedBy string,
	sourceGroupID string,
	queryString string,
	body interface{},
) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	db := &secFakeCopyDB{
		fakeCopyDB: newFakeCopyDB(store),
		schools:    schools,
	}
	repo := NewAssessmentGroupRepository(db)

	r := gin.New()
	r.POST("/api/v1/assessment-groups/:id/copy",
		func(c *gin.Context) {
			c.Set("role", role)
			c.Set("school_id", schoolID)
			if impersonatedBy != "" {
				c.Set("impersonated_by", impersonatedBy)
			}
			c.Next()
		},
		middleware.RequireRoles("super_admin", "admin"),
		RequireActiveSubscription(db),
		repo.CopyAssessmentGroup,
	)

	rawBody, _ := json.Marshal(body)
	targetURL := "/api/v1/assessment-groups/" + sourceGroupID + "/copy"
	if queryString != "" {
		targetURL += "?" + queryString
	}
	req := httptest.NewRequest(http.MethodPost, targetURL, bytes.NewReader(rawBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestCopyAssessmentGroup_Sec_BodySchoolIDIgnoredCannotEscalateTenant(t *testing.T) {
	schoolA, schoolB, _, classB2, classOther, groupB1, _, _, _, _, store := seedCopyTestFixture()
	schools := []models.School{
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolA}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolB}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
	}

	t.Run("admin injecting foreign school_id with valid same-school class still scopes to source school", func(t *testing.T) {
		w := executeSecCopyRequest(store, schools, "admin", &schoolA, "", groupB1, "", map[string]interface{}{
			"name":      "Injected Body School",
			"class_id":  classB2,
			"school_id": schoolB,
		})
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var resp struct {
			Data models.AssessmentGroup `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
		if assert.NotNil(t, resp.Data.SchoolID) {
			assert.Equal(t, schoolA, *resp.Data.SchoolID)
		}
	})

	t.Run("super_admin injecting foreign school_id cannot copy across schools", func(t *testing.T) {
		beforeGroups := len(store.groups)
		w := executeSecCopyRequest(store, schools, "super_admin", nil, "", groupB1, "", map[string]interface{}{
			"name":      "SuperAdmin Cross Copy",
			"class_id":  classOther,
			"school_id": schoolB,
		})
		assert.Equal(t, http.StatusForbidden, w.Code)
		assert.Len(t, store.groups, beforeGroups)
	})
}

func TestCopyAssessmentGroup_Sec_QuerySchoolIDIsolation(t *testing.T) {
	schoolA, schoolB, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	schools := []models.School{
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolA}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolB}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
	}

	t.Run("admin of school B passing ?school_id=schoolA still cannot access school A group", func(t *testing.T) {
		beforeGroups := len(store.groups)
		w := executeSecCopyRequest(store, schools, "admin", &schoolB, "", groupB1, "school_id="+schoolA, map[string]string{
			"name":     "Bypass Attempt",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Len(t, store.groups, beforeGroups)
	})

	t.Run("super_admin scoped to ?school_id=schoolB gets 404 for school A group", func(t *testing.T) {
		beforeGroups := len(store.groups)
		w := executeSecCopyRequest(store, schools, "super_admin", nil, "", groupB1, "school_id="+schoolB, map[string]string{
			"name":     "Wrong Scope Copy",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusNotFound, w.Code)
		assert.Len(t, store.groups, beforeGroups)
	})
}

func TestCopyAssessmentGroup_Sec_SubscriptionGuardEnforced(t *testing.T) {
	schoolA, _, _, classB2, _, groupB1, _, _, _, _, store := seedCopyTestFixture()
	expiredSchools := []models.School{
		{
			UUIDPrimaryKey:        models.UUIDPrimaryKey{ID: schoolA},
			SubscriptionStatus:    models.SubscriptionStatusExpired,
			SubscriptionExpiresAt: time.Now().Add(-24 * time.Hour),
		},
	}

	t.Run("expired school admin blocked with HTTP 402 and zero writes", func(t *testing.T) {
		beforeGroups := len(store.groups)
		beforeSubjects := len(store.subjects)

		w := executeSecCopyRequest(store, expiredSchools, "admin", &schoolA, "", groupB1, "", map[string]string{
			"name":     "Copy While Expired",
			"class_id": classB2,
		})

		assert.Equal(t, http.StatusPaymentRequired, w.Code)
		assert.Contains(t, w.Body.String(), "subscription_expired")
		assert.Len(t, store.groups, beforeGroups)
		assert.Len(t, store.subjects, beforeSubjects)
	})

	t.Run("unimpersonated super_admin bypasses expired school guard for same-school copy", func(t *testing.T) {
		w := executeSecCopyRequest(store, expiredSchools, "super_admin", nil, "", groupB1, "", map[string]string{
			"name":     "SuperAdmin Maintenance Copy",
			"class_id": classB2,
		})
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	})
}

func TestCopyAssessmentGroup_Sec_CrossTenantTargetClassExistenceOracle(t *testing.T) {
	// Verifies SEC-01 fix: admin of school A receives identical 404 responses for both
	// a nonexistent UUID and a real class UUID belonging to school B (no existence oracle).
	schoolA, schoolB, _, _, classOther, groupB1, _, _, _, _, store := seedCopyTestFixture()
	schools := []models.School{
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolA}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
		{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolB}, SubscriptionStatus: models.SubscriptionStatusActive, SubscriptionExpiresAt: time.Now().Add(24 * time.Hour)},
	}
	beforeGroups := len(store.groups)
	beforeSubjects := len(store.subjects)

	wMissing := executeSecCopyRequest(store, schools, "admin", &schoolA, "", groupB1, "", map[string]string{
		"name":     "Probe Missing",
		"class_id": "99999999-9999-9999-9999-999999999999",
	})
	wForeign := executeSecCopyRequest(store, schools, "admin", &schoolA, "", groupB1, "", map[string]string{
		"name":     "Probe Foreign",
		"class_id": classOther,
	})

	assert.Equal(t, http.StatusNotFound, wMissing.Code)
	assert.Equal(t, http.StatusNotFound, wForeign.Code)
	assert.Equal(t, wMissing.Body.String(), wForeign.Body.String(), "SEC-01: admin must receive identical 404 response for missing vs foreign-tenant class UUID")
	assert.Len(t, store.groups, beforeGroups)
	assert.Len(t, store.subjects, beforeSubjects)
}
