package api

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/sanitize"

	"github.com/gin-gonic/gin"
)

type studentExtracurricularRepository struct {
	DB database.Database
}

func NewStudentExtracurricularRepository(db database.Database) *studentExtracurricularRepository {
	return &studentExtracurricularRepository{DB: db}
}

func (r *studentExtracurricularRepository) List(c *gin.Context) {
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

	q := ctxDB.Model(&models.StudentExtracurricular{}).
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
			c.JSON(http.StatusOK, gin.H{"data": []models.StudentExtracurricular{}})
			return
		}
		q = q.Where("student_id IN ?", scopedIDs)
	}

	var rows []models.StudentExtracurricular
	if err := q.Order("student_id asc, sort_order asc, created_at asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student extracurriculars"})
		return
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].StudentID != rows[j].StudentID {
			return rows[i].StudentID < rows[j].StudentID
		}
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder < rows[j].SortOrder
		}
		return rows[i].CreatedAt.Before(rows[j].CreatedAt)
	})
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

type ekskulActivityInput struct {
	ActivityName string `json:"activity_name"`
	Predicate    string `json:"predicate"`
	Description  string `json:"description"`
	SortOrder    int    `json:"sort_order"`
}

type ekskulItemInput struct {
	StudentID    string                `json:"student_id" binding:"required"`
	Activities   []ekskulActivityInput `json:"activities"`
	ActivityName string                `json:"activity_name"`
	Predicate    string                `json:"predicate"`
	Description  string                `json:"description"`
	SortOrder    int                   `json:"sort_order"`
}

type bulkUpsertExtracurricularsInput struct {
	SchoolID     *string           `json:"school_id"`
	ClassID      string            `json:"class_id" binding:"required"`
	AcademicYear string            `json:"academic_year" binding:"required"`
	Semester     int               `json:"semester" binding:"required"`
	Items        []ekskulItemInput `json:"items" binding:"required,min=1,max=500"`
}

func (r *studentExtracurricularRepository) BulkUpsert(c *gin.Context) {
	var input bulkUpsertExtracurricularsInput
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

	allowed, err := CanManageHomeroomClass(ctxDB, actor, input.ClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	classStudents, err := classStudentIDSetForTerm(ctxDB, *schoolID, input.ClassID, academicYear, input.Semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
		return
	}

	// Normalize either grouped-by-student ({student_id, activities:[...]}) or flat ({student_id, activity_name, predicate, ...}).
	studentOrder := make([]string, 0, len(input.Items))
	grouped := make(map[string][]ekskulActivityInput, len(input.Items))
	for i, item := range input.Items {
		sid := strings.TrimSpace(item.StudentID)
		if sid == "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].student_id is required", i)})
			return
		}
		if !classStudents[sid] {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("student %s is not enrolled in this class", sid)})
			return
		}
		if _, seen := grouped[sid]; !seen {
			studentOrder = append(studentOrder, sid)
			grouped[sid] = []ekskulActivityInput{}
		}
		if item.Activities != nil {
			for j, act := range item.Activities {
				name := sanitize.PlainText(act.ActivityName)
				pred := strings.TrimSpace(act.Predicate)
				if name == "" {
					c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].activities[%d].activity_name is required", i, j)})
					return
				}
				if !models.IsValidEkskulPredicate(pred) {
					c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].activities[%d].predicate %q is invalid (allowed: Sangat Baik, Baik, Cukup, Kurang)", i, j, act.Predicate)})
					return
				}
				order := act.SortOrder
				if order == 0 {
					order = j + 1
				}
				grouped[sid] = append(grouped[sid], ekskulActivityInput{
					ActivityName: name,
					Predicate:    pred,
					Description:  sanitize.PlainText(act.Description),
					SortOrder:    order,
				})
			}
		} else {
			name := sanitize.PlainText(item.ActivityName)
			pred := strings.TrimSpace(item.Predicate)
			if name == "" {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].activity_name is required", i)})
				return
			}
			if !models.IsValidEkskulPredicate(pred) {
				c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d].predicate %q is invalid (allowed: Sangat Baik, Baik, Cukup, Kurang)", i, item.Predicate)})
				return
			}
			order := item.SortOrder
			if order == 0 {
				order = len(grouped[sid]) + 1
			}
			grouped[sid] = append(grouped[sid], ekskulActivityInput{
				ActivityName: name,
				Predicate:    pred,
				Description:  sanitize.PlainText(item.Description),
				SortOrder:    order,
			})
		}
	}

	effSchoolID := *schoolID
	saved := make([]models.StudentExtracurricular, 0)
	err = ctxDB.Transaction(func(tx database.Database) error {
		for _, sid := range studentOrder {
			if lockErr := ensureGradeEditable(tx, &effSchoolID, sid, academicYear, input.Semester); lockErr != nil {
				return errReportLocked
			}
			// Replace existing extracurricular entries for this student & term.
			if err := tx.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
				effSchoolID, sid, academicYear, input.Semester).Delete(&models.StudentExtracurricular{}).Error; err != nil {
				return err
			}
			createdForStudent := make([]models.StudentExtracurricular, 0, len(grouped[sid]))
			for _, act := range grouped[sid] {
				row := models.StudentExtracurricular{
					SchoolID:     effSchoolID,
					StudentID:    sid,
					ClassID:      strings.TrimSpace(input.ClassID),
					AcademicYear: academicYear,
					Semester:     input.Semester,
					ActivityName: act.ActivityName,
					Predicate:    act.Predicate,
					Description:  act.Description,
					SortOrder:    act.SortOrder,
					UpdatedBy:    actorUserIDPtr(actor),
				}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				createdForStudent = append(createdForStudent, row)
				saved = append(saved, row)
			}
			if err := writeAuditLogChecked(tx, c, models.AuditLog{
				SchoolID:     &effSchoolID,
				Action:       "student_extracurriculars_upserted",
				EntityType:   "student_extracurricular",
				EntityID:     sid,
				StudentID:    studentIDPtr(sid),
				Semester:     input.Semester,
				AcademicYear: academicYear,
				AfterJSON:    auditJSON(createdForStudent),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save student extracurriculars"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": saved, "saved_count": len(saved)})
}
