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
	"golang-rest-api-template/pkg/sanitize"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type studentPromotionRepository struct {
	DB database.Database
}

func NewStudentPromotionRepository(db database.Database) *studentPromotionRepository {
	return &studentPromotionRepository{DB: db}
}

func (r *studentPromotionRepository) List(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: cbt_exam session token cannot access report endpoints"})
		return
	}

	classID := strings.TrimSpace(c.Query("class_id"))
	studentID := strings.TrimSpace(c.Query("student_id"))
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	semester, err := parseRequiredInt(c, "semester")
	if (classID == "" && studentID == "") || academicYear == "" || err != nil || (semester != 1 && semester != 2) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id or student_id, academic_year, and semester (1 or 2) are required"})
		return
	}

	if classID != "" {
		resolvedClassID, rErr := resolveClassID(ctxDB, actor.SchoolID, classID)
		if rErr != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		classID = resolvedClassID
		if !requireClassAccess(ctxDB, c, classID) {
			return
		}
	}
	if studentID != "" {
		if !requireStudentAccess(ctxDB, c, studentID) {
			return
		}
	}

	q := ctxDB.Model(&models.StudentPromotionDecision{}).
		Where("academic_year = ? AND semester = ?", academicYear, semester)
	if actor.Role != auth.RoleSuperAdmin && actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if classID != "" {
		q = q.Where("class_id = ?", classID)
	}
	if studentID != "" {
		q = q.Where("student_id = ?", studentID)
	}
	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		_, scopedIDs, sErr := ScopedStudentIDs(ctxDB, actor)
		if sErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if len(scopedIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{"data": []models.StudentPromotionDecision{}})
			return
		}
		q = q.Where("student_id IN ?", scopedIDs)
	}

	var rows []models.StudentPromotionDecision
	if err := q.Order("student_id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student promotion decisions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

type promotionItemInput struct {
	StudentID        string `json:"student_id" binding:"required"`
	Decision         string `json:"decision" binding:"required"`
	TargetGradeLevel *int16 `json:"target_grade_level"`
	DecisionNote     string `json:"decision_note"`
}

type bulkUpsertPromotionsInput struct {
	SchoolID         *string              `json:"school_id"`
	ClassID          string               `json:"class_id" binding:"required"`
	AcademicYear     string               `json:"academic_year" binding:"required"`
	Semester         int                  `json:"semester" binding:"required"`
	Items            []promotionItemInput `json:"items"`
	StudentID        string               `json:"student_id"`
	Decision         string               `json:"decision"`
	TargetGradeLevel *int16               `json:"target_grade_level"`
	DecisionNote     string               `json:"decision_note"`
}

func validatePromotionForGrade(gradeLevel int, decision string, targetGrade *int16) (*int16, error) {
	d := strings.ToLower(strings.TrimSpace(decision))
	if !models.IsValidPromotionDecision(d) {
		return nil, fmt.Errorf("invalid decision %q (allowed: naik_kelas, tinggal_kelas, lulus, tidak_lulus)", decision)
	}
	if gradeLevel >= 1 && gradeLevel <= 12 && !models.IsPromotionDecisionAllowedForGrade(gradeLevel, d) {
		if models.IsTerminalGradeLevel(gradeLevel) {
			return nil, fmt.Errorf("grade %d is a terminal grade; only 'lulus' or 'tidak_lulus' is allowed", gradeLevel)
		}
		return nil, fmt.Errorf("grade %d is not a terminal grade; only 'naik_kelas' or 'tinggal_kelas' is allowed", gradeLevel)
	}
	if targetGrade != nil {
		if *targetGrade < 1 || *targetGrade > 12 {
			return nil, fmt.Errorf("target_grade_level must be between 1 and 12")
		}
	}
	switch d {
	case models.PromotionNaikKelas:
		if targetGrade != nil {
			if gradeLevel > 0 && int(*targetGrade) <= gradeLevel {
				return nil, fmt.Errorf("target_grade_level (%d) must be greater than current grade (%d) for naik_kelas", *targetGrade, gradeLevel)
			}
			v := *targetGrade
			return &v, nil
		}
		if gradeLevel >= 1 && gradeLevel < 12 {
			v := int16(gradeLevel + 1)
			return &v, nil
		}
		return nil, nil
	case models.PromotionTinggalKelas:
		if targetGrade != nil {
			v := *targetGrade
			return &v, nil
		}
		if gradeLevel >= 1 && gradeLevel <= 12 {
			v := int16(gradeLevel)
			return &v, nil
		}
		return nil, nil
	default:
		// lulus / tidak_lulus have no target grade level.
		return nil, nil
	}
}

func (r *studentPromotionRepository) BulkUpsert(c *gin.Context) {
	var input bulkUpsertPromotionsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	academicYear := strings.TrimSpace(input.AcademicYear)
	if academicYear == "" || (input.Semester != 1 && input.Semester != 2) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "academic_year and semester (1 or 2) are required"})
		return
	}

	items := input.Items
	if len(items) == 0 && strings.TrimSpace(input.StudentID) != "" {
		items = []promotionItemInput{{
			StudentID:        strings.TrimSpace(input.StudentID),
			Decision:         input.Decision,
			TargetGradeLevel: input.TargetGradeLevel,
			DecisionNote:     input.DecisionNote,
		}}
	}
	if len(items) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "items must contain at least one promotion decision"})
		return
	}
	if len(items) > 200 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "items cannot exceed 200 entries"})
		return
	}

	allowed, err := CanManageHomeroomClass(ctxDB, actor, input.ClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	var cls models.Class
	if err := ctxDB.Where("id = ? AND school_id = ?", strings.TrimSpace(input.ClassID), *schoolID).First(&cls).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	gradeLevel := 0
	if cls.GradeLevel != nil {
		gradeLevel = int(*cls.GradeLevel)
	}

	classStudents, err := classStudentIDSetForTerm(ctxDB, *schoolID, cls.ID, academicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
		return
	}

	type preparedPromotion struct {
		studentID        string
		decision         string
		targetGradeLevel *int16
		note             string
	}
	prepared := make([]preparedPromotion, 0, len(items))
	for i, item := range items {
		sid := strings.TrimSpace(item.StudentID)
		if sid == "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].student_id is required", i)})
			return
		}
		if !classStudents[sid] {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("student %s is not enrolled in this class", sid)})
			return
		}
		d := strings.ToLower(strings.TrimSpace(item.Decision))
		targetGrade, vErr := validatePromotionForGrade(gradeLevel, d, item.TargetGradeLevel)
		if vErr != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d]: %s", i, vErr.Error())})
			return
		}
		prepared = append(prepared, preparedPromotion{
			studentID:        sid,
			decision:         d,
			targetGradeLevel: targetGrade,
			note:             sanitize.PlainText(item.DecisionNote),
		})
	}

	effSchoolID := *schoolID
	now := time.Now().UTC()
	saved := make([]models.StudentPromotionDecision, 0, len(prepared))
	err = ctxDB.Transaction(func(tx database.Database) error {
		for _, item := range prepared {
			if lockErr := ensureGradeEditable(tx, &effSchoolID, item.studentID, academicYear, input.Semester); lockErr != nil {
				return errReportLocked
			}
			var existing models.StudentPromotionDecision
			lookupErr := tx.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
				effSchoolID, item.studentID, academicYear, input.Semester).First(&existing).Error()
			if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				return lookupErr
			}
			if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				row := models.StudentPromotionDecision{
					SchoolID:         effSchoolID,
					StudentID:        item.studentID,
					ClassID:          cls.ID,
					AcademicYear:     academicYear,
					Semester:         input.Semester,
					Decision:         item.decision,
					TargetGradeLevel: item.targetGradeLevel,
					DecisionNote:     item.note,
					DecidedBy:        actorUserIDPtr(actor),
					DecidedAt:        now,
				}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				if err := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:     &effSchoolID,
					Action:       "student_promotion_decided",
					EntityType:   "student_promotion_decision",
					EntityID:     row.ID,
					StudentID:    studentIDPtr(item.studentID),
					Semester:     input.Semester,
					AcademicYear: academicYear,
					AfterJSON:    auditJSON(row),
				}); err != nil {
					return err
				}
				saved = append(saved, row)
			} else {
				before := existing
				updates := map[string]interface{}{
					"class_id":           cls.ID,
					"decision":           item.decision,
					"target_grade_level": item.targetGradeLevel,
					"decision_note":      item.note,
					"decided_by":         actorUserIDPtr(actor),
					"decided_at":         now,
				}
				if err := tx.Model(&models.StudentPromotionDecision{}).
					Where("id = ? AND school_id = ?", existing.ID, effSchoolID).
					Updates(updates).Error; err != nil {
					return err
				}
				existing.ClassID = cls.ID
				existing.Decision = item.decision
				existing.TargetGradeLevel = item.targetGradeLevel
				existing.DecisionNote = item.note
				existing.DecidedBy = actorUserIDPtr(actor)
				existing.DecidedAt = now
				if err := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:     &effSchoolID,
					Action:       "student_promotion_decided",
					EntityType:   "student_promotion_decision",
					EntityID:     existing.ID,
					StudentID:    studentIDPtr(item.studentID),
					Semester:     input.Semester,
					AcademicYear: academicYear,
					BeforeJSON:   auditJSON(before),
					AfterJSON:    auditJSON(existing),
				}); err != nil {
					return err
				}
				saved = append(saved, existing)
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save student promotion decisions"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": saved, "saved_count": len(saved)})
}
