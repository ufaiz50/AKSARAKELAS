package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type narrativeMappingRepository struct{ DB database.Database }

func NewNarrativeMappingRepository(db database.Database) *narrativeMappingRepository {
	return &narrativeMappingRepository{DB: db}
}

const maxNarrativeMappingsPerSubject = 500

// NarrativeMappingInput is one mapping row in PUT /subjects/:id/narrative-mappings.
type NarrativeMappingInput struct {
	AssessmentTypeID string   `json:"assessment_type_id"`
	MinValue         *float64 `json:"min_value"`
	MaxValue         *float64 `json:"max_value"`
	OptionValue      *string  `json:"option_value"`
	Narrative        string   `json:"narrative"`
}

type SaveNarrativeMappingsInput struct {
	SchoolID *string                 `json:"school_id"`
	Mappings []NarrativeMappingInput `json:"mappings"`
}

func (r *narrativeMappingRepository) findSubject(c *gin.Context, schoolID string) (models.Book, bool) {
	var subject models.Book
	if err := r.DB.Where("id = ? AND school_id = ?", c.Param("id"), schoolID).First(&subject).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subject not found"})
		return subject, false
	}
	return subject, true
}

func (r *narrativeMappingRepository) List(c *gin.Context) {
	schoolID, ok := requireSchoolScope(c)
	if !ok {
		return
	}
	subject, ok := r.findSubject(c, schoolID)
	if !ok {
		return
	}
	var rows []models.BookNarrativeMapping
	if err := r.DB.Where("school_id = ? AND subject_id = ?", schoolID, subject.ID).Order("assessment_type_id asc, min_value asc, option_value asc").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch narrative mappings"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": rows})
}

// validateNarrativeMappings validates and normalizes the full mapping set for one subject.
// types maps assessment_type_id -> AssessmentType visible to the school.
// Returns normalized rows (without ids/timestamps) or a validation message.
func validateNarrativeMappings(schoolID, subjectID string, inputs []NarrativeMappingInput, types map[string]models.AssessmentType) ([]models.BookNarrativeMapping, string) {
	if len(inputs) > maxNarrativeMappingsPerSubject {
		return nil, fmt.Sprintf("too many mappings (max %d)", maxNarrativeMappingsPerSubject)
	}
	rows := make([]models.BookNarrativeMapping, 0, len(inputs))
	type interval struct{ min, max float64 }
	numeric := map[string][]interval{}
	options := map[string]bool{}
	for i, in := range inputs {
		pos := fmt.Sprintf("mappings[%d]", i)
		typeID := strings.TrimSpace(in.AssessmentTypeID)
		if !isValidUUID(typeID) {
			return nil, pos + ": assessment_type_id is invalid"
		}
		at, found := types[typeID]
		if !found {
			return nil, pos + ": assessment type not found in this school"
		}
		narrative := sanitizeMasterText(in.Narrative)
		if narrative == "" {
			return nil, pos + ": narrative is required"
		}
		row := models.BookNarrativeMapping{SchoolID: schoolID, SubjectID: subjectID, AssessmentTypeID: typeID, InputType: at.InputType, Narrative: narrative}
		switch at.InputType {
		case "number":
			if in.OptionValue != nil {
				return nil, pos + ": option_value is not allowed for number assessment type"
			}
			if in.MinValue == nil || in.MaxValue == nil {
				return nil, pos + ": min_value and max_value are required for number assessment type"
			}
			if *in.MinValue > *in.MaxValue {
				return nil, pos + ": min_value must be less than or equal to max_value"
			}
			if at.MinScore != nil && *in.MinValue < *at.MinScore || at.MaxScore != nil && *in.MaxValue > *at.MaxScore {
				return nil, pos + ": range is outside the assessment type min_score/max_score"
			}
			for _, existing := range numeric[typeID] {
				if *in.MinValue <= existing.max && existing.min <= *in.MaxValue {
					return nil, pos + ": numeric range overlaps another mapping"
				}
			}
			numeric[typeID] = append(numeric[typeID], interval{*in.MinValue, *in.MaxValue})
			minV, maxV := *in.MinValue, *in.MaxValue
			row.MinValue, row.MaxValue = &minV, &maxV
		case "select":
			if in.MinValue != nil || in.MaxValue != nil {
				return nil, pos + ": min_value/max_value are not allowed for select assessment type"
			}
			if in.OptionValue == nil || strings.TrimSpace(*in.OptionValue) == "" {
				return nil, pos + ": option_value is required for select assessment type"
			}
			canonical := ""
			for _, opt := range decodeStoredOptions(at.Options) {
				if strings.EqualFold(strings.TrimSpace(opt), strings.TrimSpace(*in.OptionValue)) {
					canonical = opt
					break
				}
			}
			if canonical == "" {
				return nil, pos + ": option_value does not match assessment type options"
			}
			key := typeID + "|" + strings.ToLower(canonical)
			if options[key] {
				return nil, pos + ": duplicate option_value"
			}
			options[key] = true
			row.OptionValue = &canonical
		default:
			return nil, pos + ": assessment type has unsupported input_type"
		}
		rows = append(rows, row)
	}
	return rows, ""
}

func (r *narrativeMappingRepository) Save(c *gin.Context) {
	var input SaveNarrativeMappingsInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if input.Mappings == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "mappings is required (use [] to clear)"})
		return
	}
	schoolID, ok := requireWriteSchoolScope(c, input.SchoolID)
	if !ok {
		return
	}
	subject, ok := r.findSubject(c, schoolID)
	if !ok {
		return
	}
	var visibleTypes []models.AssessmentType
	if err := r.DB.Where("school_id IS NULL OR school_id = ?", schoolID).Find(&visibleTypes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load assessment types"})
		return
	}
	types := make(map[string]models.AssessmentType, len(visibleTypes))
	for _, t := range visibleTypes {
		types[t.ID] = t
	}
	rows, msg := validateNarrativeMappings(schoolID, subject.ID, input.Mappings, types)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	var before []models.BookNarrativeMapping
	r.DB.Where("school_id = ? AND subject_id = ?", schoolID, subject.ID).Find(&before)
	err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Where("school_id = ? AND subject_id = ?", schoolID, subject.ID).Delete(&models.BookNarrativeMapping{}).Error; err != nil {
			return err
		}
		for i := range rows {
			if err := tx.Create(&rows[i]).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save narrative mappings; changes were rolled back"})
		return
	}
	auditMasterData(r.DB, c, schoolID, "narrative_mappings_replaced", "book_narrative_mapping", subject.ID, map[string]interface{}{"count": len(before)}, map[string]interface{}{"count": len(rows), "mappings": rows})
	c.JSON(http.StatusOK, gin.H{"data": rows, "count": len(rows)})
}

// parseNarrativeScore parses a grade final_score as number; accepts comma decimals.
func parseNarrativeScore(score string) (float64, bool) {
	v := strings.TrimSpace(strings.ReplaceAll(score, ",", "."))
	if v == "" {
		return 0, false
	}
	n, err := strconv.ParseFloat(v, 64)
	return n, err == nil
}

// matchNarrativeMapping returns the mapping that fits score, or nil when none fits.
// Number ranges are inclusive. Select options compare case-insensitively.
func matchNarrativeMapping(mappings []models.BookNarrativeMapping, assessmentTypeID *string, score string) *models.BookNarrativeMapping {
	score = strings.TrimSpace(score)
	if score == "" {
		return nil
	}
	number, isNumber := parseNarrativeScore(score)
	sorted := make([]models.BookNarrativeMapping, len(mappings))
	copy(sorted, mappings)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for i := range sorted {
		m := &sorted[i]
		if assessmentTypeID != nil && m.AssessmentTypeID != *assessmentTypeID {
			continue
		}
		switch m.InputType {
		case "number":
			if isNumber && m.MinValue != nil && m.MaxValue != nil && number >= *m.MinValue && number <= *m.MaxValue {
				return m
			}
		case "select":
			if m.OptionValue != nil && strings.EqualFold(strings.TrimSpace(*m.OptionValue), score) {
				return m
			}
		}
	}
	return nil
}

// interpolateNarrative replaces student-name placeholders in a mapping template.
func interpolateNarrative(template, studentName string) string {
	r := strings.NewReplacer("[NAMA_ANANDA]", studentName, "[NAMA_SISWA]", studentName, "[NAMA]", studentName)
	return strings.TrimSpace(r.Replace(template))
}
