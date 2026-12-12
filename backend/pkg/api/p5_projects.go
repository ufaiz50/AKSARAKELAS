package api

import (
	"encoding/json"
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
	"gorm.io/gorm"
)

type P5DimensionItem struct {
	Code        string `json:"code,omitempty"`
	Dimension   string `json:"dimension"`
	SubElement  string `json:"sub_element,omitempty"`
	TargetPhase string `json:"target_phase,omitempty"`
}

type P5DimensionRating struct {
	Code       string `json:"code,omitempty"`
	Dimension  string `json:"dimension"`
	SubElement string `json:"sub_element,omitempty"`
	Rating     string `json:"rating"`
}

type p5ProjectResponse struct {
	models.P5Project
	Dimensions []P5DimensionItem `json:"dimensions"`
}

type p5AssessmentResponse struct {
	models.P5StudentAssessment
	DimensionRatings []P5DimensionRating `json:"dimension_ratings"`
}

type p5ProjectRepository struct {
	DB database.Database
}

func NewP5ProjectRepository(db database.Database) *p5ProjectRepository {
	return &p5ProjectRepository{DB: db}
}

var errReportLocked = errors.New("report card is finalized; records are locked")

func decodeP5Dimensions(raw *string) []P5DimensionItem {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []P5DimensionItem{}
	}
	var out []P5DimensionItem
	if err := json.Unmarshal([]byte(*raw), &out); err != nil || out == nil {
		return []P5DimensionItem{}
	}
	return out
}

func decodeP5DimensionRatings(raw *string) []P5DimensionRating {
	if raw == nil || strings.TrimSpace(*raw) == "" {
		return []P5DimensionRating{}
	}
	var out []P5DimensionRating
	if err := json.Unmarshal([]byte(*raw), &out); err != nil || out == nil {
		return []P5DimensionRating{}
	}
	return out
}

func normalizeAndValidateP5Dimensions(items []P5DimensionItem) ([]P5DimensionItem, string, error) {
	if len(items) == 0 {
		return nil, "", fmt.Errorf("dimensions must contain at least one P5 dimension")
	}
	if len(items) > 12 {
		return nil, "", fmt.Errorf("dimensions cannot exceed 12 items")
	}
	cleaned := make([]P5DimensionItem, 0, len(items))
	for i, d := range items {
		dim := sanitize.PlainText(d.Dimension)
		if dim == "" {
			return nil, "", fmt.Errorf("dimensions[%d].dimension is required", i)
		}
		code := sanitize.PlainText(d.Code)
		if code == "" {
			code = fmt.Sprintf("D%d", i+1)
		}
		cleaned = append(cleaned, P5DimensionItem{
			Code:        code,
			Dimension:   dim,
			SubElement:  sanitize.PlainText(d.SubElement),
			TargetPhase: sanitize.PlainText(d.TargetPhase),
		})
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return nil, "", err
	}
	return cleaned, string(raw), nil
}

func normalizeAndValidateP5Ratings(items []P5DimensionRating) ([]P5DimensionRating, string, error) {
	if len(items) == 0 {
		return nil, "", fmt.Errorf("dimension_ratings must contain at least one rating")
	}
	if len(items) > 12 {
		return nil, "", fmt.Errorf("dimension_ratings cannot exceed 12 items")
	}
	cleaned := make([]P5DimensionRating, 0, len(items))
	for i, item := range items {
		dim := sanitize.PlainText(item.Dimension)
		if dim == "" {
			return nil, "", fmt.Errorf("dimension_ratings[%d].dimension is required", i)
		}
		rating := models.NormalizeP5Rating(item.Rating)
		if !models.IsValidP5Rating(rating) {
			return nil, "", fmt.Errorf("dimension_ratings[%d].rating %q is invalid (allowed: BB, MB, BSH, SAB)", i, item.Rating)
		}
		code := sanitize.PlainText(item.Code)
		if code == "" {
			code = fmt.Sprintf("D%d", i+1)
		}
		cleaned = append(cleaned, P5DimensionRating{
			Code:       code,
			Dimension:  dim,
			SubElement: sanitize.PlainText(item.SubElement),
			Rating:     rating,
		})
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return nil, "", err
	}
	return cleaned, string(raw), nil
}

func classStudentIDSetForTerm(db database.Database, schoolID, classID, academicYear string, semester int) (map[string]bool, error) {
	set := make(map[string]bool)
	var enrollments []models.StudentEnrollment
	if err := db.Model(&models.StudentEnrollment{}).
		Select("student_id").
		Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?",
			schoolID, classID, academicYear, semester, true).
		Find(&enrollments).Error; err != nil {
		return nil, err
	}
	for _, e := range enrollments {
		if strings.TrimSpace(e.StudentID) != "" {
			set[strings.TrimSpace(e.StudentID)] = true
		}
	}
	var directStudents []models.Student
	if err := db.Model(&models.Student{}).
		Select("id").
		Where("school_id = ? AND class_id = ?", schoolID, classID).
		Find(&directStudents).Error; err != nil {
		return nil, err
	}
	for _, s := range directStudents {
		if strings.TrimSpace(s.ID) != "" {
			set[strings.TrimSpace(s.ID)] = true
		}
	}
	return set, nil
}

// ensureClassTermEditable returns errReportLocked if any student in the class
// has a finalized report card for (academicYear, semester).
func ensureClassTermEditable(tx database.Database, schoolID, classID, academicYear string, semester int) error {
	studentSet, err := classStudentIDSetForTerm(tx, schoolID, classID, academicYear, semester)
	if err != nil {
		return err
	}
	sid := strings.TrimSpace(schoolID)
	for studentID := range studentSet {
		if lockErr := ensureGradeEditable(tx, &sid, studentID, academicYear, semester); lockErr != nil {
			return errReportLocked
		}
	}
	return nil
}

func actorUserIDPtr(actor ActorContext) *string {
	if strings.TrimSpace(actor.UserID) == "" {
		return nil
	}
	id := strings.TrimSpace(actor.UserID)
	return &id
}

func toP5ProjectResponse(p models.P5Project) p5ProjectResponse {
	return p5ProjectResponse{
		P5Project:  p,
		Dimensions: decodeP5Dimensions(p.DimensionsJSON),
	}
}

func toP5AssessmentResponse(a models.P5StudentAssessment) p5AssessmentResponse {
	return p5AssessmentResponse{
		P5StudentAssessment: a,
		DimensionRatings:    decodeP5DimensionRatings(a.DimensionRatingsJSON),
	}
}

func (r *p5ProjectRepository) ListProjects(c *gin.Context) {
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
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	semester, err := parseRequiredInt(c, "semester")
	if classID == "" || academicYear == "" || err != nil || (semester != 1 && semester != 2) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id, academic_year, and semester (1 or 2) are required"})
		return
	}
	resolvedClassID, err := resolveClassID(ctxDB, actor.SchoolID, classID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	if !requireClassAccess(ctxDB, c, resolvedClassID) {
		return
	}

	effSchoolID := ""
	if actor.SchoolID != nil {
		effSchoolID = strings.TrimSpace(*actor.SchoolID)
	}
	if effSchoolID == "" {
		var cls models.Class
		if err := ctxDB.Where("id = ?", resolvedClassID).First(&cls).Error(); err == nil && cls.SchoolID != nil {
			effSchoolID = strings.TrimSpace(*cls.SchoolID)
		}
	}

	var projects []models.P5Project
	q := ctxDB.Model(&models.P5Project{}).
		Where("class_id = ? AND academic_year = ? AND semester = ?", resolvedClassID, academicYear, semester)
	if effSchoolID != "" {
		q = q.Where("school_id = ?", effSchoolID)
	}
	if err := q.Order("sort_order asc, created_at asc").Find(&projects).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load P5 projects"})
		return
	}
	sort.SliceStable(projects, func(i, j int) bool {
		if projects[i].SortOrder != projects[j].SortOrder {
			return projects[i].SortOrder < projects[j].SortOrder
		}
		return projects[i].CreatedAt.Before(projects[j].CreatedAt)
	})
	resp := make([]p5ProjectResponse, 0, len(projects))
	for _, p := range projects {
		resp = append(resp, toP5ProjectResponse(p))
	}
	c.JSON(http.StatusOK, gin.H{"data": resp})
}

type createP5ProjectInput struct {
	SchoolID     *string           `json:"school_id"`
	ClassID      string            `json:"class_id" binding:"required"`
	AcademicYear string            `json:"academic_year" binding:"required"`
	Semester     int               `json:"semester" binding:"required"`
	Theme        string            `json:"theme" binding:"required"`
	Title        string            `json:"title" binding:"required"`
	Description  string            `json:"description"`
	Dimensions   []P5DimensionItem `json:"dimensions"`
	SortOrder    int               `json:"sort_order"`
}

func (r *p5ProjectRepository) CreateProject(c *gin.Context) {
	var input createP5ProjectInput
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

	if input.Semester != 1 && input.Semester != 2 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "semester must be 1 or 2"})
		return
	}
	theme := sanitize.PlainText(input.Theme)
	title := sanitize.PlainText(input.Title)
	academicYear := strings.TrimSpace(input.AcademicYear)
	if theme == "" || title == "" || academicYear == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "theme, title, and academic_year are required"})
		return
	}
	_, dimsJSON, dimErr := normalizeAndValidateP5Dimensions(input.Dimensions)
	if dimErr != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": dimErr.Error()})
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

	var project models.P5Project
	err = ctxDB.Transaction(func(tx database.Database) error {
		if lockErr := ensureClassTermEditable(tx, *schoolID, input.ClassID, academicYear, input.Semester); lockErr != nil {
			return lockErr
		}
		dimsCopy := dimsJSON
		project = models.P5Project{
			SchoolID:       *schoolID,
			ClassID:        strings.TrimSpace(input.ClassID),
			AcademicYear:   academicYear,
			Semester:       input.Semester,
			Theme:          theme,
			Title:          title,
			Description:    sanitize.PlainText(input.Description),
			DimensionsJSON: &dimsCopy,
			SortOrder:      input.SortOrder,
			CreatedBy:      actorUserIDPtr(actor),
		}
		if err := tx.Create(&project).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     schoolID,
			Action:       "p5_project_created",
			EntityType:   "p5_project",
			EntityID:     project.ID,
			Semester:     project.Semester,
			AcademicYear: project.AcademicYear,
			AfterJSON:    auditJSON(project),
		})
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create P5 project"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": toP5ProjectResponse(project)})
}

type updateP5ProjectInput struct {
	SchoolID    *string            `json:"school_id"`
	Theme       *string            `json:"theme"`
	Title       *string            `json:"title"`
	Description *string            `json:"description"`
	Dimensions  *[]P5DimensionItem `json:"dimensions"`
	SortOrder   *int               `json:"sort_order"`
}

func (r *p5ProjectRepository) UpdateProject(c *gin.Context) {
	var input updateP5ProjectInput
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

	var project models.P5Project
	q := ctxDB.Where("id = ?", strings.TrimSpace(c.Param("id")))
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&project).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "P5 project not found"})
		return
	}

	allowed, err := CanManageHomeroomClass(ctxDB, actor, project.ClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	updates := map[string]interface{}{}
	if input.Theme != nil {
		theme := sanitize.PlainText(*input.Theme)
		if theme == "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "theme cannot be empty"})
			return
		}
		updates["theme"] = theme
		project.Theme = theme
	}
	if input.Title != nil {
		title := sanitize.PlainText(*input.Title)
		if title == "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "title cannot be empty"})
			return
		}
		updates["title"] = title
		project.Title = title
	}
	if input.Description != nil {
		desc := sanitize.PlainText(*input.Description)
		updates["description"] = desc
		project.Description = desc
	}
	if input.Dimensions != nil {
		_, dimsJSON, dimErr := normalizeAndValidateP5Dimensions(*input.Dimensions)
		if dimErr != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": dimErr.Error()})
			return
		}
		dimsCopy := dimsJSON
		updates["dimensions_json"] = dimsCopy
		project.DimensionsJSON = &dimsCopy
	}
	if input.SortOrder != nil {
		updates["sort_order"] = *input.SortOrder
		project.SortOrder = *input.SortOrder
	}

	before := project
	effSchoolID := project.SchoolID
	err = ctxDB.Transaction(func(tx database.Database) error {
		if lockErr := ensureClassTermEditable(tx, effSchoolID, project.ClassID, project.AcademicYear, project.Semester); lockErr != nil {
			return lockErr
		}
		if len(updates) > 0 {
			if err := tx.Model(&models.P5Project{}).Where("id = ? AND school_id = ?", project.ID, effSchoolID).Updates(updates).Error; err != nil {
				return err
			}
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     &effSchoolID,
			Action:       "p5_project_updated",
			EntityType:   "p5_project",
			EntityID:     project.ID,
			Semester:     project.Semester,
			AcademicYear: project.AcademicYear,
			BeforeJSON:   auditJSON(before),
			AfterJSON:    auditJSON(project),
		})
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update P5 project"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": toP5ProjectResponse(project)})
}

func (r *p5ProjectRepository) DeleteProject(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	var project models.P5Project
	q := ctxDB.Where("id = ?", strings.TrimSpace(c.Param("id")))
	if schoolID != nil {
		q = q.Where("school_id = ?", *schoolID)
	}
	if err := q.First(&project).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "P5 project not found"})
		return
	}
	allowed, err := CanManageHomeroomClass(ctxDB, actor, project.ClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	effSchoolID := project.SchoolID
	err = ctxDB.Transaction(func(tx database.Database) error {
		if lockErr := ensureClassTermEditable(tx, effSchoolID, project.ClassID, project.AcademicYear, project.Semester); lockErr != nil {
			return lockErr
		}
		if err := tx.Delete(&project).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:     &effSchoolID,
			Action:       "p5_project_deleted",
			EntityType:   "p5_project",
			EntityID:     project.ID,
			Semester:     project.Semester,
			AcademicYear: project.AcademicYear,
			BeforeJSON:   auditJSON(project),
		})
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete P5 project"})
		return
	}
	c.Status(http.StatusNoContent)
}

func (r *p5ProjectRepository) ListAssessments(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: cbt_exam session token cannot access report endpoints"})
		return
	}

	var project models.P5Project
	q := ctxDB.Where("id = ?", strings.TrimSpace(c.Param("id")))
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "P5 project not found"})
			return
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&project).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "P5 project not found"})
		return
	}
	if !requireClassAccess(ctxDB, c, project.ClassID) {
		return
	}

	aq := ctxDB.Model(&models.P5StudentAssessment{}).
		Where("school_id = ? AND project_id = ?", project.SchoolID, project.ID)
	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		_, scopedStudentIDs, err := ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if len(scopedStudentIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{"data": gin.H{
				"project":     toP5ProjectResponse(project),
				"assessments": []p5AssessmentResponse{},
			}})
			return
		}
		aq = aq.Where("student_id IN ?", scopedStudentIDs)
	}
	if studentID := strings.TrimSpace(c.Query("student_id")); studentID != "" {
		aq = aq.Where("student_id = ?", studentID)
	}

	var rows []models.P5StudentAssessment
	if err := aq.Order("student_id asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load P5 assessments"})
		return
	}
	out := make([]p5AssessmentResponse, 0, len(rows))
	for _, row := range rows {
		out = append(out, toP5AssessmentResponse(row))
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{
		"project":     toP5ProjectResponse(project),
		"assessments": out,
	}})
}

type p5AssessmentItemInput struct {
	StudentID        string              `json:"student_id" binding:"required"`
	DimensionRatings []P5DimensionRating `json:"dimension_ratings"`
	ProcessNotes     string              `json:"process_notes"`
}

type bulkUpsertP5AssessmentsInput struct {
	SchoolID         *string                 `json:"school_id"`
	Items            []p5AssessmentItemInput `json:"items"`
	StudentID        string                  `json:"student_id"`
	DimensionRatings []P5DimensionRating     `json:"dimension_ratings"`
	ProcessNotes     string                  `json:"process_notes"`
}

func (r *p5ProjectRepository) BulkUpsertAssessments(c *gin.Context) {
	var input bulkUpsertP5AssessmentsInput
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

	items := input.Items
	if len(items) == 0 && strings.TrimSpace(input.StudentID) != "" {
		items = []p5AssessmentItemInput{{
			StudentID:        strings.TrimSpace(input.StudentID),
			DimensionRatings: input.DimensionRatings,
			ProcessNotes:     input.ProcessNotes,
		}}
	}
	if len(items) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "items must contain at least one student assessment"})
		return
	}
	if len(items) > 200 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "items cannot exceed 200 entries"})
		return
	}

	var project models.P5Project
	pq := ctxDB.Where("id = ?", strings.TrimSpace(c.Param("id")))
	if schoolID != nil {
		pq = pq.Where("school_id = ?", *schoolID)
	}
	if err := pq.First(&project).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "P5 project not found"})
		return
	}

	allowed, err := CanManageHomeroomClass(ctxDB, actor, project.ClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	classStudents, err := classStudentIDSetForTerm(ctxDB, project.SchoolID, project.ClassID, project.AcademicYear, project.Semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve class students"})
		return
	}

	type preparedItem struct {
		studentID   string
		ratingsJSON string
		notes       string
	}
	prepared := make([]preparedItem, 0, len(items))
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
		_, ratingsJSON, rErr := normalizeAndValidateP5Ratings(item.DimensionRatings)
		if rErr != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("items[%d]: %s", i, rErr.Error())})
			return
		}
		prepared = append(prepared, preparedItem{
			studentID:   sid,
			ratingsJSON: ratingsJSON,
			notes:       sanitize.PlainText(item.ProcessNotes),
		})
	}

	effSchoolID := project.SchoolID
	saved := make([]p5AssessmentResponse, 0, len(prepared))
	err = ctxDB.Transaction(func(tx database.Database) error {
		for _, item := range prepared {
			if lockErr := ensureGradeEditable(tx, &effSchoolID, item.studentID, project.AcademicYear, project.Semester); lockErr != nil {
				return errReportLocked
			}
			var existing models.P5StudentAssessment
			lookupErr := tx.Where("project_id = ? AND student_id = ?", project.ID, item.studentID).First(&existing).Error()
			if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				return lookupErr
			}
			ratingsCopy := item.ratingsJSON
			if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				row := models.P5StudentAssessment{
					SchoolID:             effSchoolID,
					ProjectID:            project.ID,
					StudentID:            item.studentID,
					DimensionRatingsJSON: &ratingsCopy,
					ProcessNotes:         item.notes,
					UpdatedBy:            actorUserIDPtr(actor),
				}
				if err := tx.Create(&row).Error; err != nil {
					return err
				}
				if err := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:     &effSchoolID,
					Action:       "p5_assessment_upserted",
					EntityType:   "p5_student_assessment",
					EntityID:     row.ID,
					StudentID:    studentIDPtr(item.studentID),
					Semester:     project.Semester,
					AcademicYear: project.AcademicYear,
					AfterJSON:    auditJSON(row),
				}); err != nil {
					return err
				}
				saved = append(saved, toP5AssessmentResponse(row))
			} else {
				before := existing
				updates := map[string]interface{}{
					"dimension_ratings_json": ratingsCopy,
					"process_notes":          item.notes,
					"updated_by":             actorUserIDPtr(actor),
				}
				if err := tx.Model(&models.P5StudentAssessment{}).Where("id = ? AND school_id = ?", existing.ID, effSchoolID).Updates(updates).Error; err != nil {
					return err
				}
				existing.DimensionRatingsJSON = &ratingsCopy
				existing.ProcessNotes = item.notes
				existing.UpdatedBy = actorUserIDPtr(actor)
				if err := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:     &effSchoolID,
					Action:       "p5_assessment_upserted",
					EntityType:   "p5_student_assessment",
					EntityID:     existing.ID,
					StudentID:    studentIDPtr(item.studentID),
					Semester:     project.Semester,
					AcademicYear: project.AcademicYear,
					BeforeJSON:   auditJSON(before),
					AfterJSON:    auditJSON(existing),
				}); err != nil {
					return err
				}
				saved = append(saved, toP5AssessmentResponse(existing))
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errReportLocked) {
			c.JSON(http.StatusLocked, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save P5 assessments"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": saved, "saved_count": len(saved)})
}
