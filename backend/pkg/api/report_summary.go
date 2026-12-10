package api

import (
	"net/http"
	"sort"
	"strings"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
)

type reportSummaryRepository struct {
	DB database.Database
}

func NewReportSummaryRepository(db database.Database) *reportSummaryRepository {
	return &reportSummaryRepository{DB: db}
}

type reportSummaryStudentItem struct {
	StudentID       string `json:"student_id"`
	StudentName     string `json:"student_name"`
	ClassID         string `json:"class_id"`
	ClassName       string `json:"class_name"`
	HasGrades       bool   `json:"has_grades"`
	CompletedGrades int    `json:"completed_grades"`
	RequiredGrades  int    `json:"required_grades"`
	HasHealth       bool   `json:"has_health"`
	HasAttendance   bool   `json:"has_attendance"`
	HasReportNote   bool   `json:"has_report_note"`
	HasNarratives   bool   `json:"has_narratives"`
	Finalized       bool   `json:"finalized"`
	CompletenessPct int    `json:"completeness_pct"`
}

type reportSummaryClassItem struct {
	ClassID           string `json:"class_id"`
	ClassName         string `json:"class_name"`
	Level             string `json:"level"`
	TotalStudents     int    `json:"total_students"`
	ReadyStudents     int    `json:"ready_students"`
	FinalizedStudents int    `json:"finalized_students"`
	CompletenessPct   int    `json:"completeness_pct"`
}

type reportSummaryResponse struct {
	AcademicYear string                     `json:"academic_year"`
	Semester     int                        `json:"semester"`
	Totals       map[string]int             `json:"totals"`
	Classes      []reportSummaryClassItem   `json:"classes"`
	Students     []reportSummaryStudentItem `json:"students"`
}

func studentDisplayName(s models.Student) string {
	if s.Nama != "" {
		return s.Nama
	}
	if s.NamaPanggilan != "" {
		return s.NamaPanggilan
	}
	if s.Email != "" {
		return s.Email
	}
	if s.NIS != "" {
		return s.NIS
	}
	return "Siswa"
}

func (r *reportSummaryRepository) Summary(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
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

	ctxDB := requestDB(r.DB, c)
	scopedSID := ""
	if schoolID != nil {
		scopedSID = strings.TrimSpace(*schoolID)
	}

	var classes []models.Class
	var scopedStudentIDs []string
	isStudentOrParent := role == auth.RoleSiswa || role == auth.RoleOrangTua
	classQuery := ctxDB.Order("created_at asc")
	if scopedSID != "" {
		classQuery = classQuery.Where("school_id = ?", scopedSID)
	}
	if auth.IsTeacherRole(role) {
		// Lookup teacher's user ID by username when JWT lacks user_id
		username, _ := c.Get("username")
		usernameStr, _ := username.(string)
		var teacher models.User
		teacherQuery := ctxDB.Where("LOWER(username) = LOWER(?)", usernameStr)
		if scopedSID != "" {
			teacherQuery = teacherQuery.Where("school_id = ?", scopedSID)
		}
		if err := teacherQuery.First(&teacher).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "teacher account not found"})
			return
		}
		classQuery = classQuery.Where("homeroom_teacher_id = ?", teacher.ID)
	} else if isStudentOrParent {
		actor, actorOK := resolveActor(ctxDB, c)
		if !actorOK {
			return
		}
		_, ids, scopeErr := ScopedStudentIDs(ctxDB, actor)
		if scopeErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		scopedStudentIDs = ids
		if len(scopedStudentIDs) == 0 {
			resp := reportSummaryResponse{
				AcademicYear: academicYear,
				Semester:     semester,
				Totals: map[string]int{
					"students":           0,
					"ready_students":     0,
					"finalized_students": 0,
					"classes":            0,
				},
				Classes:  []reportSummaryClassItem{},
				Students: []reportSummaryStudentItem{},
			}
			c.JSON(http.StatusOK, gin.H{"data": resp})
			return
		}
		scopedClassIDs := classesForStudents(ctxDB, actor.SchoolID, scopedStudentIDs)
		if len(scopedClassIDs) == 0 {
			resp := reportSummaryResponse{
				AcademicYear: academicYear,
				Semester:     semester,
				Totals: map[string]int{
					"students":           0,
					"ready_students":     0,
					"finalized_students": 0,
					"classes":            0,
				},
				Classes:  []reportSummaryClassItem{},
				Students: []reportSummaryStudentItem{},
			}
			c.JSON(http.StatusOK, gin.H{"data": resp})
			return
		}
		classQuery = classQuery.Where("id IN ?", scopedClassIDs)
	} else if !auth.IsSchoolOversightRole(role) {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if err := classQuery.Find(&classes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classes"})
		return
	}

	if len(classes) == 0 {
		resp := reportSummaryResponse{
			AcademicYear: academicYear,
			Semester:     semester,
			Totals: map[string]int{
				"students":           0,
				"ready_students":     0,
				"finalized_students": 0,
				"classes":            0,
			},
			Classes:  []reportSummaryClassItem{},
			Students: []reportSummaryStudentItem{},
		}
		c.JSON(http.StatusOK, gin.H{"data": resp})
		return
	}

	classMap := make(map[string]models.Class, len(classes))
	classIDs := make([]string, 0, len(classes))
	for _, cls := range classes {
		classMap[cls.ID] = cls
		classIDs = append(classIDs, cls.ID)
	}

	// Resolve strict leaf-explicit curriculum scopes for all target classes in 2 flat queries (O(1)).
	classScopes, err := batchResolveClassScopes(ctxDB, schoolID, classes, semester, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve curriculum scopes"})
		return
	}

	var enrollments []models.StudentEnrollment
	enrollmentQuery := ctxDB.Where("academic_year = ? AND semester = ? AND is_active = ? AND class_id IN ?", academicYear, semester, true, classIDs).Order("created_at asc")
	if scopedSID != "" {
		enrollmentQuery = enrollmentQuery.Where("school_id = ?", scopedSID)
	}
	if isStudentOrParent {
		enrollmentQuery = enrollmentQuery.Where("student_id IN ?", scopedStudentIDs)
	}
	if err := enrollmentQuery.Find(&enrollments).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load enrollments"})
		return
	}

	var students []models.Student
	studentQuery := ctxDB.Model(&models.Student{}).Select("id, nama, nama_panggilan, email, nis, class_id, school_id").Order("nama asc")
	if scopedSID != "" {
		studentQuery = studentQuery.Where("school_id = ?", scopedSID)
	}
	if isStudentOrParent {
		studentQuery = studentQuery.Where("id IN ?", scopedStudentIDs)
	}
	if err := studentQuery.Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load students"})
		return
	}
	studentMap := make(map[string]models.Student, len(students))
	for _, s := range students {
		studentMap[s.ID] = s
	}

	// Collect unique enrolled student IDs across visible classes (excluding soft-deleted students).
	enrolledStudentIDs := make([]string, 0, len(enrollments))
	seenStudentIDs := make(map[string]struct{}, len(enrollments))
	for _, e := range enrollments {
		if _, exists := classMap[e.ClassID]; !exists {
			continue
		}
		if _, activeStudent := studentMap[e.StudentID]; !activeStudent {
			continue
		}
		if _, exists := seenStudentIDs[e.StudentID]; !exists {
			seenStudentIDs[e.StudentID] = struct{}{}
			enrolledStudentIDs = append(enrolledStudentIDs, e.StudentID)
		}
	}

	// Flat O(1) IN enrolledStudentIDs aggregations matching dashboard_summary.go & report_checklist.go.
	gradedBooksByStudent := make(map[string]map[string]bool, len(enrolledStudentIDs))
	healthStudent := make(map[string]bool, len(enrolledStudentIDs))
	attendanceStudent := make(map[string]bool, len(enrolledStudentIDs))
	noteStudent := make(map[string]bool, len(enrolledStudentIDs))
	narrativeCountByStudent := make(map[string]int64, len(enrolledStudentIDs))
	finalizedStudent := make(map[string]bool, len(enrolledStudentIDs))

	if len(enrolledStudentIDs) > 0 {
		// 1. Grades: distinct (student_id, book_id) with non-empty final_score.
		type studentBookPair struct {
			StudentID string `gorm:"column:student_id"`
			BookID    string `gorm:"column:book_id"`
		}
		var gradedPairs []studentBookPair
		gradeQuery := ctxDB.Model(&models.Grade{}).
			Select("DISTINCT student_id, book_id").
			Where("academic_year = ? AND semester = ? AND final_score != '' AND student_id IN ?", academicYear, semester, enrolledStudentIDs)
		if scopedSID != "" {
			gradeQuery = gradeQuery.Where("school_id = ?", scopedSID)
		}
		if err := gradeQuery.Scan(&gradedPairs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate grades"})
			return
		}
		for _, pair := range gradedPairs {
			set := gradedBooksByStudent[pair.StudentID]
			if set == nil {
				set = make(map[string]bool)
				gradedBooksByStudent[pair.StudentID] = set
			}
			set[pair.BookID] = true
		}

		// 2. Health examinations (matching report_checklist.go & dashboard_summary.go rules).
		var healthStudentIDs []string
		hq := ctxDB.Model(&models.StudentHealthExamination{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND (nutrition_status > 0 OR hair_head > 0 OR vision_eyes > 0 OR hearing_ears > 0 OR nose > 0 OR mouth_teeth > 0 OR skin > 0 OR nails > 0 OR body_hygiene > 0 OR clothing_hygiene > 0 OR weight_kg IS NOT NULL OR height_cm IS NOT NULL OR head_circumference IS NOT NULL)",
				academicYear, semester, enrolledStudentIDs)
		if scopedSID != "" {
			hq = hq.Where("school_id = ?", scopedSID)
		}
		if err := hq.Pluck("DISTINCT student_id", &healthStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate health examinations"})
			return
		}
		for _, sid := range healthStudentIDs {
			healthStudent[sid] = true
		}

		// 3. Attendances.
		var attendanceStudentIDs []string
		aq := ctxDB.Model(&models.Attendance{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ?", academicYear, semester, enrolledStudentIDs)
		if scopedSID != "" {
			aq = aq.Where("school_id = ?", scopedSID)
		}
		if err := aq.Pluck("DISTINCT student_id", &attendanceStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate attendances"})
			return
		}
		for _, sid := range attendanceStudentIDs {
			attendanceStudent[sid] = true
		}

		// 4. Report notes (non-empty homeroom_comment).
		var noteStudentIDs []string
		nq := ctxDB.Model(&models.ReportNote{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND homeroom_comment != ''", academicYear, semester, enrolledStudentIDs)
		if scopedSID != "" {
			nq = nq.Where("school_id = ?", scopedSID)
		}
		if err := nq.Pluck("DISTINCT student_id", &noteStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate report notes"})
			return
		}
		for _, sid := range noteStudentIDs {
			noteStudent[sid] = true
		}

		// 5. Development narratives count per student (scoped to active books).
		type studentCountRow struct {
			StudentID string `gorm:"column:student_id"`
			Count     int64  `gorm:"column:count"`
		}
		var narrativeRows []studentCountRow
		dnq := ctxDB.Model(&models.DevelopmentNarrative{}).
			Select("development_narratives.student_id, COUNT(*) AS count").
			Joins("JOIN books b ON b.id = development_narratives.book_id AND b.deleted_at IS NULL").
			Where("development_narratives.academic_year = ? AND development_narratives.semester = ? AND development_narratives.student_id IN ? AND (development_narratives.final_text != '' OR development_narratives.generated_text != '')", academicYear, semester, enrolledStudentIDs).
			Group("development_narratives.student_id")
		if scopedSID != "" {
			dnq = dnq.Where("development_narratives.school_id = ?", scopedSID)
		}
		if err := dnq.Scan(&narrativeRows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate development narratives"})
			return
		}
		for _, row := range narrativeRows {
			narrativeCountByStudent[row.StudentID] = row.Count
		}

		// 6. Finalized report cards.
		var finalizedStudentIDs []string
		rcq := ctxDB.Model(&models.ReportCard{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND status = ?", academicYear, semester, enrolledStudentIDs, models.ReportCardFinalized)
		if scopedSID != "" {
			rcq = rcq.Where("school_id = ?", scopedSID)
		}
		if err := rcq.Pluck("DISTINCT student_id", &finalizedStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate report cards"})
			return
		}
		for _, sid := range finalizedStudentIDs {
			finalizedStudent[sid] = true
		}
	}

	studentItems := make([]reportSummaryStudentItem, 0, len(enrollments))
	classAgg := map[string]*reportSummaryClassItem{}
	seenEnrollment := map[string]bool{}
	for _, e := range enrollments {
		// A student may end up with duplicate active enrollment rows for the
		// same class/term; count each (class, student) pair only once.
		enrollmentKey := e.ClassID + "|" + e.StudentID
		if seenEnrollment[enrollmentKey] {
			continue
		}
		seenEnrollment[enrollmentKey] = true
		cls, exists := classMap[e.ClassID]
		if !exists {
			// Skip students outside the homeroom teacher's assigned classes
			continue
		}
		s, hasStudent := studentMap[e.StudentID]
		if !hasStudent {
			continue
		}
		studentName := studentDisplayName(s)

		scope := classScopes[e.ClassID]
		requiredGrades := 0
		var allowedLeaves map[string]bool
		if scope != nil {
			requiredGrades = len(scope.LeafBooks)
			allowedLeaves = scope.LeafBookIDSet
		}
		completedGrades := 0
		for bookID := range gradedBooksByStudent[e.StudentID] {
			if allowedLeaves[bookID] {
				completedGrades++
			}
		}

		hasGrades := requiredGrades > 0 && completedGrades == requiredGrades
		hasHealth := healthStudent[e.StudentID]
		hasAttendance := attendanceStudent[e.StudentID]
		hasNote := noteStudent[e.StudentID]
		hasNarratives := checklistNarrativesReady(narrativeCountByStudent[e.StudentID], completedGrades)
		finalized := finalizedStudent[e.StudentID]

		doneChecks := 0
		for _, okCheck := range []bool{hasGrades, hasHealth, hasAttendance, hasNote, hasNarratives} {
			if okCheck {
				doneChecks++
			}
		}
		completeness := (doneChecks * 100) / 5

		item := reportSummaryStudentItem{
			StudentID:       e.StudentID,
			StudentName:     studentName,
			ClassID:         e.ClassID,
			ClassName:       cls.Name,
			HasGrades:       hasGrades,
			CompletedGrades: completedGrades,
			RequiredGrades:  requiredGrades,
			HasHealth:       hasHealth,
			HasAttendance:   hasAttendance,
			HasReportNote:   hasNote,
			HasNarratives:   hasNarratives,
			Finalized:       finalized,
			CompletenessPct: completeness,
		}
		studentItems = append(studentItems, item)

		if classAgg[e.ClassID] == nil {
			classAgg[e.ClassID] = &reportSummaryClassItem{ClassID: e.ClassID, ClassName: cls.Name, Level: cls.Level}
		}
		agg := classAgg[e.ClassID]
		agg.TotalStudents++
		if isReportSummaryStudentReady(item) {
			agg.ReadyStudents++
		}
		if finalized {
			agg.FinalizedStudents++
		}
	}

	classItems := make([]reportSummaryClassItem, 0, len(classAgg))
	for _, agg := range classAgg {
		if agg.TotalStudents > 0 {
			agg.CompletenessPct = (agg.ReadyStudents * 100) / agg.TotalStudents
		}
		classItems = append(classItems, *agg)
	}

	sort.Slice(classItems, func(i, j int) bool {
		return naturalCodeLess(classItems[i].ClassName, classItems[j].ClassName)
	})
	sort.Slice(studentItems, func(i, j int) bool {
		if studentItems[i].ClassName == studentItems[j].ClassName {
			return studentItems[i].StudentName < studentItems[j].StudentName
		}
		return studentItems[i].ClassName < studentItems[j].ClassName
	})

	resp := reportSummaryResponse{
		AcademicYear: academicYear,
		Semester:     semester,
		Totals: map[string]int{
			"students":           len(studentItems),
			"ready_students":     countReadyStudents(studentItems),
			"finalized_students": countFinalizedStudents(studentItems),
			"classes":            len(classItems),
		},
		Classes:  classItems,
		Students: studentItems,
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

func isReportSummaryStudentReady(item reportSummaryStudentItem) bool {
	return item.HasGrades && item.HasHealth && item.HasAttendance && item.HasReportNote && item.HasNarratives
}

func countReadyStudents(items []reportSummaryStudentItem) int {
	total := 0
	for _, item := range items {
		if isReportSummaryStudentReady(item) {
			total++
		}
	}
	return total
}

func countFinalizedStudents(items []reportSummaryStudentItem) int {
	total := 0
	for _, item := range items {
		if item.Finalized {
			total++
		}
	}
	return total
}
