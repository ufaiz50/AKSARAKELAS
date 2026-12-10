package api

import (
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

var (
	htmlTagPattern    = regexp.MustCompile(`<[^>]*>`)
	masterCodePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.\-]*$`)
)

// sanitizeMasterText strips HTML tags and control characters, then trims whitespace.
// Prevents stored XSS in master-data text fields.
func sanitizeMasterText(value string) string {
	value = htmlTagPattern.ReplaceAllString(value, "")
	value = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, value)
	return strings.TrimSpace(value)
}

func isValidUUID(value string) bool {
	_, err := uuid.Parse(strings.TrimSpace(value))
	return err == nil
}

// requireSchoolScope resolves the tenant school for requests without a body
// (DELETE/GET). super_admin must pass ?school_id=; admin uses JWT tenant.
func requireSchoolScope(c *gin.Context) (string, bool) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return "", false
	}
	if schoolID == nil || strings.TrimSpace(*schoolID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return "", false
	}
	return *schoolID, true
}

// requireWriteSchoolScope resolves the tenant school for requests with a body.
func requireWriteSchoolScope(c *gin.Context, bodySchoolID *string) (string, bool) {
	schoolID, _, ok := resolveWriteSchoolID(c, bodySchoolID)
	if !ok {
		return "", false
	}
	if schoolID == nil || strings.TrimSpace(*schoolID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return "", false
	}
	return *schoolID, true
}

// normalizeMasterCode validates and trims a master-data code.
func normalizeMasterCode(code string) (string, string) {
	code = strings.TrimSpace(code)
	if code == "" {
		return "", "code is required"
	}
	if len(code) > 80 {
		return "", "code must be at most 80 characters"
	}
	if !masterCodePattern.MatchString(code) {
		return "", "code may only contain letters, digits, '_', '.' and '-'"
	}
	return code, ""
}

// normalizeMasterName validates and sanitizes a master-data name.
func normalizeMasterName(name string, max int) (string, string) {
	name = sanitizeMasterText(name)
	if name == "" {
		return "", "name is required"
	}
	if len([]rune(name)) > max {
		return "", "name is too long"
	}
	return name, ""
}

func auditMasterData(db database.Database, c *gin.Context, schoolID string, action, entityType, entityID string, before, after interface{}) {
	entry := models.AuditLog{Action: action, EntityType: entityType}
	if strings.TrimSpace(schoolID) != "" {
		sid := strings.TrimSpace(schoolID)
		entry.SchoolID = &sid
	}
	if isValidUUID(entityID) {
		entry.EntityID = entityID
	}
	if before != nil {
		entry.BeforeJSON = auditJSON(before)
	}
	if after != nil {
		entry.AfterJSON = auditJSON(after)
	}
	writeAuditLog(db, c, entry)
}
