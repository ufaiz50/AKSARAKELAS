package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type classScheduleRepository struct {
	DB database.Database
}

func NewClassScheduleRepository(db database.Database) *classScheduleRepository {
	return &classScheduleRepository{DB: db}
}

// parseScheduleClock parses "HH:MM" or "HH:MM:SS" into normalized "HH:MM:SS" and seconds since midnight.
func parseScheduleClock(raw string) (string, int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", 0, fmt.Errorf("time is required")
	}
	layouts := []string{"15:04:05", "15:04"}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, s); err == nil {
			secs := t.Hour()*3600 + t.Minute()*60 + t.Second()
			return t.Format("15:04:05"), secs, nil
		}
	}
	return "", 0, fmt.Errorf("invalid time format %q (expected HH:MM or HH:MM:SS)", raw)
}

// intervalsOverlap returns true iff [startA, endA) and [startB, endB) strictly overlap.
// Touching boundaries (endA == startB or endB == startA) do NOT overlap.
func intervalsOverlap(startA, endA, startB, endB int) bool {
	return startA < endB && endA > startB
}

type scheduleConflict struct {
	ConflictType          string
	ConflictingScheduleID string
	Message               string
}

func checkScheduleOverlap(
	db database.Database,
	schoolID, academicYearID, semesterID, classID, teacherID string,
	dayOfWeek int16,
	startSecs, endSecs int,
	excludeScheduleID string,
) (*scheduleConflict, error) {
	var existing []models.ClassSchedule
	q := db.Model(&models.ClassSchedule{}).
		Where("school_id = ? AND academic_year_id = ? AND semester_id = ? AND day_of_week = ? AND (class_id = ? OR teacher_id = ?)",
			schoolID, academicYearID, semesterID, dayOfWeek, classID, teacherID)
	if excludeScheduleID != "" {
		q = q.Where("id <> ?", excludeScheduleID)
	}
	if err := q.Find(&existing).Error; err != nil {
		return nil, err
	}

	for _, item := range existing {
		_, exStart, err1 := parseScheduleClock(item.StartTime)
		_, exEnd, err2 := parseScheduleClock(item.EndTime)
		if err1 != nil || err2 != nil {
			continue
		}
		if !intervalsOverlap(startSecs, endSecs, exStart, exEnd) {
			continue
		}
		if item.TeacherID == teacherID {
			return &scheduleConflict{
				ConflictType:          "teacher_clash",
				ConflictingScheduleID: item.ID,
				Message:               fmt.Sprintf("teacher already has a schedule from %s to %s on day %d", item.StartTime, item.EndTime, dayOfWeek),
			}, nil
		}
		if item.ClassID == classID {
			return &scheduleConflict{
				ConflictType:          "class_clash",
				ConflictingScheduleID: item.ID,
				Message:               fmt.Sprintf("class already has a schedule from %s to %s on day %d", item.StartTime, item.EndTime, dayOfWeek),
			}, nil
		}
	}
	return nil, nil
}

func (r *classScheduleRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	query := ctxDB.Model(&models.ClassSchedule{})
	if actor.SchoolID != nil {
		query = query.Where("school_id = ?", *actor.SchoolID)
	}

	if !auth.IsSchoolOversightRole(actor.Role) {
		switch actor.Role {
		case auth.RoleGuruMapel, auth.RoleWaliKelas, auth.LegacyRoleGuru:
			if strings.TrimSpace(actor.UserID) == "" {
				c.JSON(http.StatusOK, gin.H{"data": []models.ClassSchedule{}, "meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0}})
				return
			}
			_, classIDs, err := ScopedClassIDs(ctxDB, actor)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve scope"})
				return
			}
			if len(classIDs) > 0 {
				query = query.Where("teacher_id = ? OR class_id IN ?", actor.UserID, classIDs)
			} else {
				query = query.Where("teacher_id = ?", actor.UserID)
			}
		case auth.RoleSiswa, auth.RoleOrangTua:
			_, classIDs, err := ScopedClassIDs(ctxDB, actor)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve scope"})
				return
			}
			if len(classIDs) == 0 {
				c.JSON(http.StatusOK, gin.H{"data": []models.ClassSchedule{}, "meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0}})
				return
			}
			query = query.Where("class_id IN ?", classIDs)
		default:
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
	}

	for param, col := range map[string]string{
		"academic_year_id":       "academic_year_id",
		"semester_id":            "semester_id",
		"class_id":               "class_id",
		"teacher_id":             "teacher_id",
		"teaching_assignment_id": "teaching_assignment_id",
		"day_of_week":            "day_of_week",
	} {
		if val := strings.TrimSpace(c.Query(param)); val != "" {
			query = query.Where(col+" = ?", val)
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count schedules"})
		return
	}

	var items []models.ClassSchedule
	if err := query.Preload("Class").Preload("Teacher", selectTeacherSummary).Preload("TeachingAssignment").Preload("TeachingAssignment.Subject").
		Offset(offset).Limit(limit).Order("day_of_week asc, start_time asc").Find(&items).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load schedules"})
		return
	}
	for i := range items {
		sanitizeTeacherProjection(items[i].Teacher)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(items),
		},
	})
}

func (r *classScheduleRepository) Create(c *gin.Context) {
	var input models.CreateClassSchedule
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	taID := strings.TrimSpace(input.TeachingAssignmentID)
	if !isValidUUID(taID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teaching_assignment_id"})
		return
	}

	startNorm, startSecs, err := parseScheduleClock(input.StartTime)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "start_time: " + err.Error()})
		return
	}
	endNorm, endSecs, err := parseScheduleClock(input.EndTime)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "end_time: " + err.Error()})
		return
	}
	if endSecs <= startSecs {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "end_time must be after start_time"})
		return
	}

	var ta models.TeachingAssignment
	if err := r.DB.Where("id = ? AND school_id = ? AND is_active = ?", taID, *schoolID, true).First(&ta).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "active teaching_assignment not found in this school"})
		return
	}

	conflict, err := checkScheduleOverlap(r.DB, *schoolID, ta.AcademicYearID, ta.SemesterID, ta.ClassID, ta.TeacherID, input.DayOfWeek, startSecs, endSecs, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check schedule conflict"})
		return
	}
	if conflict != nil {
		c.JSON(http.StatusConflict, gin.H{
			"error":                   conflict.Message,
			"conflict_type":           conflict.ConflictType,
			"conflicting_schedule_id": conflict.ConflictingScheduleID,
		})
		return
	}

	schedule := models.ClassSchedule{
		SchoolID:             *schoolID,
		AcademicYearID:       ta.AcademicYearID,
		SemesterID:           ta.SemesterID,
		TeachingAssignmentID: ta.ID,
		ClassID:              ta.ClassID,
		TeacherID:            ta.TeacherID,
		DayOfWeek:            input.DayOfWeek,
		StartTime:            startNorm,
		EndTime:              endNorm,
		Room:                 strings.TrimSpace(input.Room),
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Create(&schedule).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "class_schedule_created",
			EntityType: "class_schedule",
			EntityID:   schedule.ID,
			AfterJSON: auditJSON(map[string]any{
				"id":                     schedule.ID,
				"teaching_assignment_id": schedule.TeachingAssignmentID,
				"class_id":               schedule.ClassID,
				"teacher_id":             schedule.TeacherID,
				"day_of_week":            schedule.DayOfWeek,
				"start_time":             schedule.StartTime,
				"end_time":               schedule.EndTime,
				"room":                   schedule.Room,
			}),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create schedule"})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"data": schedule})
}

func (r *classScheduleRepository) Update(c *gin.Context) {
	var input models.UpdateClassSchedule
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule id"})
		return
	}

	var existing models.ClassSchedule
	if err := r.DB.Where("id = ? AND school_id = ?", id, *schoolID).First(&existing).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
		return
	}

	next := existing
	if taID := strings.TrimSpace(input.TeachingAssignmentID); taID != "" && taID != existing.TeachingAssignmentID {
		if !isValidUUID(taID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid teaching_assignment_id"})
			return
		}
		var ta models.TeachingAssignment
		if err := r.DB.Where("id = ? AND school_id = ? AND is_active = ?", taID, *schoolID, true).First(&ta).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "active teaching_assignment not found in this school"})
			return
		}
		next.TeachingAssignmentID = ta.ID
		next.AcademicYearID = ta.AcademicYearID
		next.SemesterID = ta.SemesterID
		next.ClassID = ta.ClassID
		next.TeacherID = ta.TeacherID
	}
	if input.DayOfWeek != nil {
		if *input.DayOfWeek < 1 || *input.DayOfWeek > 7 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "day_of_week must be between 1 and 7"})
			return
		}
		next.DayOfWeek = *input.DayOfWeek
	}
	if strings.TrimSpace(input.StartTime) != "" {
		next.StartTime = strings.TrimSpace(input.StartTime)
	}
	if strings.TrimSpace(input.EndTime) != "" {
		next.EndTime = strings.TrimSpace(input.EndTime)
	}
	if input.Room != nil {
		next.Room = strings.TrimSpace(*input.Room)
	}

	startNorm, startSecs, err := parseScheduleClock(next.StartTime)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "start_time: " + err.Error()})
		return
	}
	endNorm, endSecs, err := parseScheduleClock(next.EndTime)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "end_time: " + err.Error()})
		return
	}
	if endSecs <= startSecs {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "end_time must be after start_time"})
		return
	}
	next.StartTime = startNorm
	next.EndTime = endNorm

	conflict, err := checkScheduleOverlap(r.DB, *schoolID, next.AcademicYearID, next.SemesterID, next.ClassID, next.TeacherID, next.DayOfWeek, startSecs, endSecs, existing.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check schedule conflict"})
		return
	}
	if conflict != nil {
		c.JSON(http.StatusConflict, gin.H{
			"error":                   conflict.Message,
			"conflict_type":           conflict.ConflictType,
			"conflicting_schedule_id": conflict.ConflictingScheduleID,
		})
		return
	}

	updates := map[string]interface{}{
		"academic_year_id":       next.AcademicYearID,
		"semester_id":            next.SemesterID,
		"teaching_assignment_id": next.TeachingAssignmentID,
		"class_id":               next.ClassID,
		"teacher_id":             next.TeacherID,
		"day_of_week":            next.DayOfWeek,
		"start_time":             next.StartTime,
		"end_time":               next.EndTime,
		"room":                   next.Room,
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.ClassSchedule{}, "id = ? AND school_id = ?", []interface{}{existing.ID, *schoolID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "class_schedule_updated",
			EntityType: "class_schedule",
			EntityID:   existing.ID,
			BeforeJSON: auditJSON(existing),
			AfterJSON:  auditJSON(updates),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update schedule"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": next})
}

func (r *classScheduleRepository) Delete(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid schedule id"})
		return
	}

	var existing models.ClassSchedule
	q := r.DB.Where("id = ?", id)
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&existing).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "schedule not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load schedule"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		sid := existing.SchoolID
		effectiveSchoolID = &sid
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Delete(&existing).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "class_schedule_deleted",
			EntityType: "class_schedule",
			EntityID:   existing.ID,
			BeforeJSON: auditJSON(existing),
		})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete schedule"})
		return
	}

	c.Status(http.StatusNoContent)
}
