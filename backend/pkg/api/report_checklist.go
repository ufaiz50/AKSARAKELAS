package api

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
)

type reportChecklistStudent struct {
	StudentID           string          `json:"student_id"`
	StudentName         string          `json:"student_name"`
	Complete            bool            `json:"complete"`
	Missing             []string        `json:"missing"`
	RequiredGrades      int             `json:"required_grades"`
	CompletedGrades     int             `json:"completed_grades"`
	MissingSubjects     []string        `json:"missing_subjects,omitempty"`
	RequiredP5Projects  int             `json:"required_p5_projects,omitempty"`
	CompletedP5Projects int             `json:"completed_p5_projects,omitempty"`
	MissingP5Projects   []string        `json:"missing_p5_projects,omitempty"`
	Checks              map[string]bool `json:"checks"`
}

type reportChecklistResult struct {
	ClassID            string                   `json:"class_id"`
	AcademicYear       string                   `json:"academic_year"`
	Semester           int                      `json:"semester"`
	SchoolComplete     bool                     `json:"school_complete"`
	MissingSchool      []string                 `json:"missing_school_fields,omitempty"`
	Total              int                      `json:"total"`
	ReadyCount         int                      `json:"ready_count"`
	Students           []reportChecklistStudent `json:"students"`
	AssessedCategories []string                 `json:"assessed_categories"`
}

func buildReportChecklist(db database.Database, schoolID *string, classID, academicYear string, semester int) (reportChecklistResult, error) {
	result := reportChecklistResult{ClassID: classID, AcademicYear: academicYear, Semester: semester, SchoolComplete: true}
	if schoolID == nil {
		return result, fmt.Errorf("school_id is required")
	}
	var school models.School
	if err := db.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
		result.SchoolComplete = false
		result.MissingSchool = []string{"school_profile"}
	} else if isKurmerSchool(school) {
		return buildKurmerReportChecklist(db, school, classID, academicYear, semester)
	} else if missing := missingRequiredSchoolProfileFields(school); len(missing) > 0 {
		result.SchoolComplete = false
		result.MissingSchool = missing
	}

	// Resolve strict leaf-explicit books assigned to this class & semester.
	// Orphan containers with 0 explicitly assigned descendant leaves never
	// expand; fallback to all school leaves applies ONLY when the class has
	// zero assessment_group_subjects rows.
	scope, err := resolveClassAssignedScope(db, *schoolID, classID, semester, true)
	if err != nil {
		return result, err
	}
	booksByID := scope.BooksByID
	books := scope.LeafBooks

	// Collect the distinct categories assessed in this class from the strict
	// assigned leaves (falling back to the leaf's root element category if the
	// leaf itself has an empty category).
	assessedCategories := make([]string, 0)
	seenCategories := make(map[string]bool)
	addCategory := func(category string) {
		category = strings.TrimSpace(category)
		if category != "" && !seenCategories[category] {
			seenCategories[category] = true
			assessedCategories = append(assessedCategories, category)
		}
	}
	for _, book := range books {
		if strings.TrimSpace(book.Category) != "" {
			addCategory(book.Category)
		} else if rootID := rootBookID(booksByID, book.ID); rootID != "" {
			if rootBook, ok := booksByID[rootID]; ok {
				addCategory(rootBook.Category)
			}
		}
	}
	result.AssessedCategories = assessedCategories

	var rawEnrollments []models.StudentEnrollment
	if err := db.Preload("Student", selectStudentSummary).Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?", *schoolID, classID, academicYear, semester, true).Find(&rawEnrollments).Error; err != nil {
		return result, err
	}
	enrollments := make([]models.StudentEnrollment, 0, len(rawEnrollments))
	for _, enrollment := range rawEnrollments {
		if enrollment.Student == nil {
			continue
		}
		enrollments = append(enrollments, enrollment)
	}
	result.Total = len(enrollments)
	result.Students = make([]reportChecklistStudent, 0, len(enrollments))
	if len(enrollments) == 0 {
		return result, nil
	}

	studentIDs := make([]string, 0, len(enrollments))
	seenStudents := make(map[string]struct{}, len(enrollments))
	for _, enrollment := range enrollments {
		if _, exists := seenStudents[enrollment.StudentID]; !exists {
			seenStudents[enrollment.StudentID] = struct{}{}
			studentIDs = append(studentIDs, enrollment.StudentID)
		}
	}

	// Pre-resolve each required book's top-level element once for the whole class.
	type bookRootMeta struct {
		bookID    string
		rootID    string
		rootTitle string
	}
	bookMetas := make([]bookRootMeta, 0, len(books))
	bookIDs := make([]string, 0, len(books))
	for _, book := range books {
		rootID, rootTitle := resolveNarrativeRootTarget(booksByID, book.ID, book.Title)
		if rootTitle == "" {
			rootTitle = "Lainnya"
		}
		bookMetas = append(bookMetas, bookRootMeta{bookID: book.ID, rootID: rootID, rootTitle: rootTitle})
		bookIDs = append(bookIDs, book.ID)
	}

	// 1. Aggregated graded (student_id, book_id) pairs across the entire class.
	gradedByStudent := make(map[string]map[string]bool, len(studentIDs))
	if len(bookIDs) > 0 {
		type studentBookPair struct {
			StudentID string `gorm:"column:student_id"`
			BookID    string `gorm:"column:book_id"`
		}
		var gradedPairs []studentBookPair
		if err := db.Model(&models.Grade{}).
			Select("DISTINCT student_id, book_id").
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND book_id IN ? AND final_score != ''",
				*schoolID, academicYear, semester, studentIDs, bookIDs).
			Scan(&gradedPairs).Error; err != nil {
			return result, err
		}
		for _, pair := range gradedPairs {
			set := gradedByStudent[pair.StudentID]
			if set == nil {
				set = make(map[string]bool)
				gradedByStudent[pair.StudentID] = set
			}
			set[pair.BookID] = true
		}
	}

	// 2. Aggregated attendance presence per student.
	hasAttendance := make(map[string]bool, len(studentIDs))
	var attendanceStudentIDs []string
	if err := db.Model(&models.Attendance{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
			*schoolID, academicYear, semester, studentIDs).
		Pluck("DISTINCT student_id", &attendanceStudentIDs).Error; err != nil {
		return result, err
	}
	for _, sid := range attendanceStudentIDs {
		hasAttendance[sid] = true
	}

	// 3. Aggregated homeroom report notes presence per student.
	hasReportNote := make(map[string]bool, len(studentIDs))
	var noteStudentIDs []string
	if err := db.Model(&models.ReportNote{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND homeroom_comment != ''",
			*schoolID, academicYear, semester, studentIDs).
		Pluck("DISTINCT student_id", &noteStudentIDs).Error; err != nil {
		return result, err
	}
	for _, sid := range noteStudentIDs {
		hasReportNote[sid] = true
	}

	// 4. Aggregated health examination completeness per student.
	// A health examination is only complete when at least one checklist
	// rating or growth measurement was actually recorded for this student
	// and term. Note: the DB column is head_circumference (the "_cm" suffix
	// is only used in JSON/CSV payloads).
	hasHealth := make(map[string]bool, len(studentIDs))
	var healthStudentIDs []string
	if err := db.Model(&models.StudentHealthExamination{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND (nutrition_status > 0 OR hair_head > 0 OR vision_eyes > 0 OR hearing_ears > 0 OR nose > 0 OR mouth_teeth > 0 OR skin > 0 OR nails > 0 OR body_hygiene > 0 OR clothing_hygiene > 0 OR weight_kg IS NOT NULL OR height_cm IS NOT NULL OR head_circumference IS NOT NULL)",
			*schoolID, academicYear, semester, studentIDs).
		Pluck("DISTINCT student_id", &healthStudentIDs).Error; err != nil {
		return result, err
	}
	for _, sid := range healthStudentIDs {
		hasHealth[sid] = true
	}

	// 5. Aggregated development narratives count per student (scoped to active books).
	narrativeCountByStudent := make(map[string]int64, len(studentIDs))
	type studentNarrativeCountRow struct {
		StudentID string `gorm:"column:student_id"`
		Count     int64  `gorm:"column:count"`
	}
	var narrativeRows []studentNarrativeCountRow
	if err := db.Model(&models.DevelopmentNarrative{}).
		Select("development_narratives.student_id, COUNT(*) AS count").
		Joins("JOIN books b ON b.id = development_narratives.book_id AND b.deleted_at IS NULL").
		Where("development_narratives.school_id = ? AND development_narratives.academic_year = ? AND development_narratives.semester = ? AND development_narratives.student_id IN ? AND (development_narratives.final_text != '' OR development_narratives.generated_text != '')",
			*schoolID, academicYear, semester, studentIDs).
		Group("development_narratives.student_id").
		Scan(&narrativeRows).Error; err != nil {
		return result, err
	}
	for _, row := range narrativeRows {
		narrativeCountByStudent[row.StudentID] = row.Count
	}

	for _, enrollment := range enrollments {
		item := reportChecklistStudent{
			StudentID:      enrollment.StudentID,
			RequiredGrades: len(books),
			Checks:         map[string]bool{"school_profile": result.SchoolComplete},
			Missing:        []string{},
		}
		if enrollment.Student != nil {
			item.StudentName = enrollment.Student.Nama
		}
		// Count required vs completed indicators per top-level development
		// element (in tree order) so the missing-grades message can name the
		// exact elements the teacher still has to score.
		elemStats := make([]reportChecklistElemStat, 0)
		statByRoot := make(map[string]int)
		studentGraded := gradedByStudent[enrollment.StudentID]
		for _, meta := range bookMetas {
			idx, ok := statByRoot[meta.rootID]
			if !ok {
				idx = len(elemStats)
				statByRoot[meta.rootID] = idx
				elemStats = append(elemStats, reportChecklistElemStat{title: meta.rootTitle})
			}
			elemStats[idx].req++
			if studentGraded[meta.bookID] {
				item.CompletedGrades++
				elemStats[idx].done++
			}
		}
		item.Checks["grades"] = item.RequiredGrades > 0 && item.CompletedGrades == item.RequiredGrades
		item.Checks["attendance"] = hasAttendance[enrollment.StudentID]
		item.Checks["report_note"] = hasReportNote[enrollment.StudentID]
		item.Checks["health"] = hasHealth[enrollment.StudentID]
		// buildReportView synthesizes narrative paragraphs for narrative_evidence
		// (RowFormat A) elements directly from the student's indicator grades,
		// so graded indicators already produce a narrative even with zero
		// development_narratives rows.
		item.Checks["narratives"] = checklistNarrativesReady(narrativeCountByStudent[enrollment.StudentID], item.CompletedGrades)
		gradeLabel := checklistGradeLabel(elemStats, item.CompletedGrades, item.RequiredGrades)
		for _, key := range reportChecklistCheckOrder {
			if !item.Checks[key] {
				item.Missing = append(item.Missing, checklistMissingLabel(key, gradeLabel))
			}
		}
		item.Complete = len(item.Missing) == 0
		if item.Complete {
			result.ReadyCount++
		}
		result.Students = append(result.Students, item)
	}
	return result, nil
}

// reportChecklistCheckOrder keeps the "Kurang: ..." list stable for teachers
// instead of relying on Go's randomized map iteration order.
var reportChecklistCheckOrder = []string{"grades", "attendance", "report_note", "narratives", "school_profile", "health"}

// reportChecklistElemStat counts required and graded indicators for one
// top-level development element, in the order the elements appear in the tree.
type reportChecklistElemStat struct {
	title string
	req   int
	done  int
}

// checklistGradeLabel turns per-element grade counts into an actionable
// Indonesian label, e.g. "Nilai: Muatan Lokal (2/7), PAI (15/19)". When more
// than three elements still need grading it lists the first three names plus
// the overall indicator count to keep the message short.
func checklistGradeLabel(stats []reportChecklistElemStat, completed, required int) string {
	if completed >= required {
		return ""
	}
	incomplete := make([]reportChecklistElemStat, 0, len(stats))
	for _, st := range stats {
		if st.done < st.req {
			incomplete = append(incomplete, st)
		}
	}
	if len(incomplete) == 0 {
		return ""
	}
	if len(incomplete) <= 3 {
		labels := make([]string, 0, len(incomplete))
		for _, st := range incomplete {
			labels = append(labels, fmt.Sprintf("%s (%d/%d)", st.title, st.done, st.req))
		}
		return "Nilai: " + strings.Join(labels, ", ")
	}
	names := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		names = append(names, incomplete[i].title)
	}
	return "Nilai: " + strings.Join(names, ", ") + fmt.Sprintf(" (%d/%d indikator)", completed, required)
}

// checklistNarrativesReady reflects that buildReportView now composes a
// narrative paragraph directly from graded narrative_evidence indicators: a
// student with no development_narratives rows still has a rendered narrative
// as soon as any indicator has been graded.
func checklistNarrativesReady(narrativeCount int64, completedGrades int) bool {
	return narrativeCount > 0 || completedGrades > 0
}

// checklistMissingLabel replaces raw internal check keys with clear Indonesian
// labels. The detailed grade label already names the elements still missing
// scores, so it is passed through unchanged for the "grades" key.
func checklistMissingLabel(key, gradeLabel string) string {
	switch key {
	case "grades":
		if gradeLabel != "" {
			return gradeLabel
		}
		return "Nilai"
	case "attendance":
		return "Absensi"
	case "report_note":
		return "Catatan Wali Kelas"
	case "narratives":
		return "Narasi Perkembangan"
	case "school_profile":
		return "Profil Sekolah"
	case "health":
		return "Kesehatan Fisik"
	default:
		return key
	}
}

func (r *reportRepository) ChecklistReportCardsByClass(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == auth.RoleSiswa || role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if schoolID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return
	}
	ctxDB := requestDB(r.DB, c)
	classID, err := resolveClassID(ctxDB, schoolID, c.Param("class_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !requireClassAccess(ctxDB, c, classID) {
		return
	}
	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}
	checklist, err := buildReportChecklist(ctxDB, schoolID, classID, academicYear, semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build report checklist"})
		return
	}
	if checklist.Total == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "no enrollments found for this class and term"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": checklist})
}
