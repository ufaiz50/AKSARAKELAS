package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type auditLogRepository struct{ DB database.Database }

func NewAuditLogRepository(db database.Database) *auditLogRepository {
	return &auditLogRepository{DB: db}
}

func auditActor(c *gin.Context) string {
	username, _ := c.Get("username")
	if value, ok := username.(string); ok && value != "" {
		if imp, exists := c.Get("impersonated_by"); exists {
			if impBy, ok := imp.(string); ok && impBy != "" {
				return fmt.Sprintf("%s (impersonated by %s)", value, impBy)
			}
		}
		return value
	}
	return "system"
}

func auditJSON(value interface{}) string {
	if value == nil {
		return ""
	}
	data, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(data)
}

// studentIDPtr returns a pointer to a non-empty student ID, or nil when empty
// so that audit log inserts write NULL instead of an invalid empty UUID string.
func studentIDPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func writeAuditLog(db database.Database, c *gin.Context, entry models.AuditLog) {
	_ = writeAuditLogChecked(db, c, entry)
}

func writeAuditLogChecked(db database.Database, c *gin.Context, entry models.AuditLog) error {
	if strings.TrimSpace(entry.Actor) == "" {
		entry.Actor = auditActor(c)
	}
	if entry.IPAddress == "" && c != nil && c.Request != nil {
		ip := strings.TrimSpace(c.ClientIP())
		if len(ip) > 64 {
			ip = ip[:64]
		}
		entry.IPAddress = ip
	}
	return db.Create(&entry).Error
}

func (r *auditLogRepository) List(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}
	query := r.DB.Model(&models.AuditLog{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if action := c.Query("action"); action != "" {
		query = query.Where("action = ?", action)
	}
	if entityType := c.Query("entity_type"); entityType != "" {
		query = query.Where("entity_type = ?", entityType)
	}
	if studentID := c.Query("student_id"); studentID != "" {
		query = query.Where("student_id = ?", studentID)
	}
	if semester := c.Query("semester"); semester != "" {
		query = query.Where("semester = ?", semester)
	}
	if academicYear := c.Query("academic_year"); academicYear != "" {
		query = query.Where("academic_year = ?", academicYear)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count audit logs"})
		return
	}
	var logs []models.AuditLog
	if err := query.Offset(offset).Limit(limit).Order("created_at desc").Find(&logs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load audit logs"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": logs, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(logs)}})
}
