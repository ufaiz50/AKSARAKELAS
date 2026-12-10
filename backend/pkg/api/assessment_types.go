package api

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type AssessmentTypeRepository interface {
	ListAssessmentTypes(c *gin.Context)
	CreateAssessmentType(c *gin.Context)
	UpdateAssessmentType(c *gin.Context)
	DeleteAssessmentType(c *gin.Context)
}

type assessmentTypeRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewAssessmentTypeRepository(db database.Database, ctx *context.Context) *assessmentTypeRepository {
	return &assessmentTypeRepository{DB: db, Ctx: ctx}
}

var assessmentCategoryPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// AssessmentTypeInput is the create payload for POST /assessment-types.
// Options accepts either a JSON array of strings or a string holding a JSON array.
type AssessmentTypeInput struct {
	SchoolID     *string         `json:"school_id"`
	Name         string          `json:"name"`
	Category     string          `json:"category"`
	InputType    string          `json:"input_type"`
	ReportLayout string          `json:"report_layout"`
	Options      json.RawMessage `json:"options"`
	MinScore     *float64        `json:"min_score"`
	MaxScore     *float64        `json:"max_score"`
}

// AssessmentTypeUpdateInput is the partial-update payload for PUT /assessment-types/:id.
type AssessmentTypeUpdateInput struct {
	SchoolID     *string         `json:"school_id"`
	Name         *string         `json:"name"`
	Category     *string         `json:"category"`
	InputType    *string         `json:"input_type"`
	ReportLayout *string         `json:"report_layout"`
	Options      json.RawMessage `json:"options"`
	MinScore     *float64        `json:"min_score"`
	MaxScore     *float64        `json:"max_score"`
}

func validateAssessmentReportLayout(layout string) (string, string) {
	layout = strings.ToLower(strings.TrimSpace(layout))
	if layout == "" {
		return "auto", ""
	}
	switch layout {
	case "auto", "matrix_checklist", "narrative_evidence", "numeric_table":
		return layout, ""
	default:
		return "", "report_layout must be one of 'auto', 'matrix_checklist', 'narrative_evidence', or 'numeric_table'"
	}
}

// parseAssessmentOptions normalizes raw options into a cleaned string slice.
func parseAssessmentOptions(raw json.RawMessage) ([]string, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" || trimmed == "null" {
		return nil, nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		var asString string
		if err2 := json.Unmarshal(raw, &asString); err2 != nil {
			return nil, err
		}
		asString = strings.TrimSpace(asString)
		if asString == "" {
			return nil, nil
		}
		if err3 := json.Unmarshal([]byte(asString), &list); err3 != nil {
			return nil, err3
		}
	}
	seen := map[string]bool{}
	cleaned := make([]string, 0, len(list))
	for _, item := range list {
		item = sanitizeMasterText(item)
		if item == "" || seen[strings.ToLower(item)] {
			continue
		}
		seen[strings.ToLower(item)] = true
		cleaned = append(cleaned, item)
	}
	return cleaned, nil
}

// decodeStoredOptions decodes AssessmentType.Options (JSON string array) leniently.
func decodeStoredOptions(stored string) []string {
	var list []string
	if strings.TrimSpace(stored) == "" {
		return nil
	}
	_ = json.Unmarshal([]byte(stored), &list)
	return list
}

// validateAssessmentTypeShape enforces input_type-specific invariants and
// returns normalized options JSON. Empty message means valid.
func validateAssessmentTypeShape(inputType string, options []string, minScore, maxScore *float64) (string, string) {
	switch inputType {
	case "number":
		if len(options) > 0 {
			return "", "options must be empty for number input_type"
		}
		if (minScore == nil) != (maxScore == nil) {
			return "", "min_score and max_score must be provided together"
		}
		if minScore != nil && *minScore > *maxScore {
			return "", "min_score must be less than or equal to max_score"
		}
		return "", ""
	case "select":
		if len(options) == 0 {
			return "", "options is required for select input_type"
		}
		if minScore != nil || maxScore != nil {
			return "", "min_score and max_score are only allowed for number input_type"
		}
		data, err := json.Marshal(options)
		if err != nil {
			return "", "options is invalid"
		}
		return string(data), ""
	default:
		return "", "input_type must be 'number' or 'select'"
	}
}

func validateAssessmentCategory(category string) (string, string) {
	category = strings.TrimSpace(category)
	if category == "" {
		return "", "category is required"
	}
	if !assessmentCategoryPattern.MatchString(category) {
		return "", "category must be lowercase letters, digits or '_' (max 40)"
	}
	return category, ""
}

func (r *assessmentTypeRepository) ListAssessmentTypes(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == "super_admin" && schoolID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required for super_admin reads"})
		return
	}

	var types []models.AssessmentType
	q := r.DB.Where("school_id IS NULL OR school_id = ?", schoolID)
	if schoolID == nil {
		q = r.DB.Where("school_id IS NULL")
	}
	if err := q.Order("created_at asc").Find(&types).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to list assessment types"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": types})
}

func (r *assessmentTypeRepository) CreateAssessmentType(c *gin.Context) {
	var input AssessmentTypeInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	name, msg := normalizeMasterName(input.Name, 100)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	category, msg := validateAssessmentCategory(input.Category)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	inputType := strings.TrimSpace(input.InputType)
	options, err := parseAssessmentOptions(input.Options)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "options must be a JSON array of strings"})
		return
	}
	optionsJSON, msg := validateAssessmentTypeShape(inputType, options, input.MinScore, input.MaxScore)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	reportLayout, msg := validateAssessmentReportLayout(input.ReportLayout)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	var dup models.AssessmentType
	if err := r.DB.Where("school_id = ? AND LOWER(name) = ?", schoolID, strings.ToLower(name)).First(&dup).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "assessment type name already exists in this school"})
		return
	}
	sid := schoolID
	row := models.AssessmentType{SchoolID: &sid, Name: name, Category: category, InputType: inputType, ReportLayout: reportLayout, Options: optionsJSON, MinScore: input.MinScore, MaxScore: input.MaxScore}
	if err := r.DB.Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create assessment type"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "assessment_type_created", "assessment_type", row.ID, nil, row)
	c.JSON(http.StatusCreated, gin.H{"data": row})
}

func (r *assessmentTypeRepository) UpdateAssessmentType(c *gin.Context) {
	var input AssessmentTypeUpdateInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ctxSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role != "super_admin" && input.SchoolID != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id cannot be provided by client"})
		return
	}

	var lookupSchoolID *string
	if role != "super_admin" {
		if ctxSchoolID == nil || strings.TrimSpace(*ctxSchoolID) == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
			return
		}
		lookupSchoolID = ctxSchoolID
	} else if input.SchoolID != nil && strings.TrimSpace(*input.SchoolID) != "" {
		s := strings.TrimSpace(*input.SchoolID)
		lookupSchoolID = &s
	}

	var row models.AssessmentType
	if err := whereByIDOrUUID(r.DB, c.Param("id"), lookupSchoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment type not found"})
		return
	}
	before := row

	var schoolID string
	if lookupSchoolID != nil {
		schoolID = *lookupSchoolID
	} else if row.SchoolID != nil && strings.TrimSpace(*row.SchoolID) != "" {
		schoolID = strings.TrimSpace(*row.SchoolID)
	} else if ctxSchoolID != nil && strings.TrimSpace(*ctxSchoolID) != "" {
		schoolID = strings.TrimSpace(*ctxSchoolID)
	}

	if input.Name != nil {
		name, msg := normalizeMasterName(*input.Name, 100)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		if !strings.EqualFold(name, row.Name) {
			var dup models.AssessmentType
			dupQuery := r.DB.Where("LOWER(name) = ? AND id <> ?", strings.ToLower(name), row.ID)
			if row.SchoolID != nil {
				dupQuery = dupQuery.Where("school_id = ?", *row.SchoolID)
			} else if schoolID != "" {
				dupQuery = dupQuery.Where("school_id = ?", schoolID)
			} else {
				dupQuery = dupQuery.Where("school_id IS NULL")
			}
			if err := dupQuery.First(&dup).Error(); err == nil {
				c.JSON(http.StatusConflict, gin.H{"error": "assessment type name already exists in this school"})
				return
			}
		}
		row.Name = name
	}
	if input.Category != nil {
		category, msg := validateAssessmentCategory(*input.Category)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		row.Category = category
	}
	if input.ReportLayout != nil {
		reportLayout, msg := validateAssessmentReportLayout(*input.ReportLayout)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		row.ReportLayout = reportLayout
	} else if strings.TrimSpace(row.ReportLayout) == "" {
		row.ReportLayout = "auto"
	}
	inputTypeChanged := false
	if input.InputType != nil {
		newType := strings.TrimSpace(*input.InputType)
		inputTypeChanged = newType != row.InputType
		row.InputType = newType
	}
	options := decodeStoredOptions(row.Options)
	if input.Options != nil {
		parsed, err := parseAssessmentOptions(input.Options)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "options must be a JSON array of strings"})
			return
		}
		options = parsed
	} else if inputTypeChanged {
		options = nil
	}
	if input.MinScore != nil || input.MaxScore != nil {
		if input.MinScore != nil {
			row.MinScore = input.MinScore
		}
		if input.MaxScore != nil {
			row.MaxScore = input.MaxScore
		}
	} else if inputTypeChanged {
		row.MinScore, row.MaxScore = nil, nil
	}
	optionsJSON, msg := validateAssessmentTypeShape(row.InputType, options, row.MinScore, row.MaxScore)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	row.Options = optionsJSON

	if inputTypeChanged {
		if used, _ := r.assessmentTypeUsage(row.ID); used.books > 0 || used.grades > 0 || used.mappings > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "input_type cannot change: assessment type is already used"})
			return
		}
	}

	updates := map[string]interface{}{"name": row.Name, "category": row.Category, "input_type": row.InputType, "report_layout": row.ReportLayout, "options": row.Options, "min_score": row.MinScore, "max_score": row.MaxScore}
	if err := r.DB.Model(&row).Updates(updates).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update assessment type"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "assessment_type_updated", "assessment_type", row.ID, before, row)
	c.JSON(http.StatusOK, gin.H{"data": row})
}

type assessmentTypeUsage struct{ books, grades, mappings int64 }

func (r *assessmentTypeRepository) assessmentTypeUsage(id string) (assessmentTypeUsage, error) {
	var usage assessmentTypeUsage
	if err := r.DB.Model(&models.Book{}).Where("assessment_type_id = ?", id).Count(&usage.books).Error; err != nil {
		return usage, err
	}
	if err := r.DB.Model(&models.Grade{}).Where("book_id IN (SELECT id FROM books WHERE assessment_type_id = ? AND deleted_at IS NULL)", id).Count(&usage.grades).Error; err != nil {
		return usage, err
	}
	if err := r.DB.Model(&models.BookNarrativeMapping{}).Where("assessment_type_id = ?", id).Count(&usage.mappings).Error; err != nil {
		return usage, err
	}
	return usage, nil
}

func (r *assessmentTypeRepository) DeleteAssessmentType(c *gin.Context) {
	schoolID, ok := requireSchoolScope(c)
	if !ok {
		return
	}
	var row models.AssessmentType
	if err := whereByIDOrUUID(r.DB, c.Param("id"), &schoolID).First(&row).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "assessment type not found"})
		return
	}
	usage, err := r.assessmentTypeUsage(row.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to check assessment type usage"})
		return
	}
	if usage.books > 0 || usage.grades > 0 || usage.mappings > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "assessment type is in use and cannot be deleted", "used_by_books": usage.books, "used_by_grades": usage.grades, "used_by_narrative_mappings": usage.mappings})
		return
	}
	if err := r.DB.Where("id = ? AND school_id = ?", row.ID, schoolID).Delete(&models.AssessmentType{}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete assessment type"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "assessment_type_deleted", "assessment_type", row.ID, row, nil)
	c.Status(http.StatusNoContent)
}
