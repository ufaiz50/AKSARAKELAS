package api

import (
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type dashboardRepository struct {
	DB    database.Database
	Cache *cache.TenantCache
}

func NewDashboardRepository(db database.Database) *dashboardRepository {
	return &dashboardRepository{DB: db}
}

type dashboardSummaryResponse struct {
	RoleScope            string                          `json:"role_scope"`
	AcademicYear         string                          `json:"academic_year"`
	Semester             int                             `json:"semester"`
	Totals               dashboardTotals                 `json:"totals"`
	AdminKPIs            *dashboardAdminKPIs             `json:"admin_kpis"`
	CapaianDistribution  *dashboardCapaianDistribution   `json:"capaian_distribution"`
	SemesterTrends       []semesterTrendItem             `json:"semester_trends"`
	ClassCompleteness    []classCompletenessItem         `json:"class_completeness"`
	TeacherKPIs          *dashboardTeacherKPIs           `json:"teacher_kpis"`
	StudentsChecklist    []dashboardStudentChecklistItem `json:"students_checklist"`
	Reminders            []dashboardReminder             `json:"reminders"`
	Recommendations      []string                        `json:"recommendations"`
}

type dashboardTotals struct {
	Students               int64 `json:"students"`
	Classes                int64 `json:"classes"`
	Grades                 int64 `json:"grades"`
	Attendances            int64 `json:"attendances"`
	ReportNotes            int64 `json:"report_notes"`
	SubjectsWithoutTeacher int64 `json:"subjects_without_teacher"`
	IncompleteStudents     int64 `json:"incomplete_students"`
}

type dashboardSchoolProfileStatus struct {
	Complete          bool     `json:"complete"`
	FilledCount       int      `json:"filled_count"`
	TotalRequired     int      `json:"total_required"`
	MissingFields     []string `json:"missing_fields"`
	HasNPSNOrNSM      bool     `json:"has_npsn_or_nsm"`
	HasPrincipalName  bool     `json:"has_principal_name"`
	HasReportDate     bool     `json:"has_report_date"`
	HasHeadmasterSign bool     `json:"has_headmaster_sign"`
	HasSchoolStamp    bool     `json:"has_school_stamp"`
}

type dashboardAdminKPIs struct {
	ActiveStudents     int                          `json:"active_students"`
	ActiveClasses      int                          `json:"active_classes"`
	ReadyReports       int                          `json:"ready_reports"`
	FinalizedReports   int                          `json:"finalized_reports"`
	IncompleteStudents int                          `json:"incomplete_students"`
	SchoolProfile      dashboardSchoolProfileStatus `json:"school_profile"`
}

type dashboardCapaianDistribution struct {
	BB    int `json:"bb"`
	MB    int `json:"mb"`
	BSH   int `json:"bsh"`
	BSB   int `json:"bsb"`
	Total int `json:"total"`
}

type dashboardAssignedClass struct {
	ClassID      string `json:"class_id"`
	ClassName    string `json:"class_name"`
	Level        string `json:"level"`
	StudentCount int    `json:"student_count"`
}

type dashboardTeacherKPIs struct {
	AssignedClasses             []dashboardAssignedClass `json:"assigned_classes"`
	Students                    int                      `json:"students"`
	GradesReadyStudents         int                      `json:"grades_ready_students"`
	GradesPct                   int                      `json:"grades_pct"`
	SupportReadyStudents        int                      `json:"support_ready_students"`
	HealthReadyStudents         int                      `json:"health_ready_students"`
	AttendanceNoteReadyStudents int                      `json:"attendance_note_ready_students"`
	NarrativesReadyStudents     int                      `json:"narratives_ready_students"`
	ReadyReports                int                      `json:"ready_reports"`
	FinalizedReports            int                      `json:"finalized_reports"`
	IncompleteStudents          int                      `json:"incomplete_students"`
}

type dashboardStudentChecks struct {
	Grades     bool `json:"grades"`
	Evidence   bool `json:"evidence"`
	Health     bool `json:"health"`
	Attendance bool `json:"attendance"`
	ReportNote bool `json:"report_note"`
	Narratives bool `json:"narratives"`
}

type dashboardStudentChecklistItem struct {
	StudentID         string                 `json:"student_id"`
	StudentName       string                 `json:"student_name"`
	ClassID           string                 `json:"class_id"`
	ClassName         string                 `json:"class_name"`
	NISN              string                 `json:"nisn"`
	Complete          bool                   `json:"complete"`
	Finalized         bool                   `json:"finalized"`
	CompletenessPct   int                    `json:"completeness_pct"`
	RequiredGrades    int                    `json:"required_grades"`
	CompletedGrades   int                    `json:"completed_grades"`
	Checks            dashboardStudentChecks `json:"checks"`
	MissingChips      []string               `json:"missing_chips"`
	PrimaryMissingTab string                 `json:"primary_missing_tab"`
}

type dashboardReminder struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Count       int    `json:"count"`
	ActionHref  string `json:"action_href"`
	ActionLabel string `json:"action_label"`
}

type semesterTrendItem struct {
	AcademicYear string  `json:"academic_year"`
	Semester     int     `json:"semester"`
	AvgFinal     float64 `json:"avg_final"`
	Count        int     `json:"count"`
}

type classCompletenessItem struct {
	ClassID             string  `json:"class_id"`
	ClassName           string  `json:"class_name"`
	Level               string  `json:"level"`
	HomeroomTeacherID   *string `json:"homeroom_teacher_id"`
	HomeroomTeacherName string  `json:"homeroom_teacher_name"`
	TotalStudents       int     `json:"total_students"`
	ReadyStudents       int     `json:"ready_students"`
	GradesReadyStudents int     `json:"grades_ready_students"`
	FinalizedStudents   int     `json:"finalized_students"`
	HasAssessmentGroups bool    `json:"has_assessment_groups"`
	GradePct            int     `json:"grade_pct"`
	EvidencePct         int     `json:"evidence_pct"`
	HealthPct           int     `json:"health_pct"`
	AttendancePct       int     `json:"attendance_pct"`
	ReportNotePct       int     `json:"report_note_pct"`
	NarrativePct        int     `json:"narrative_pct"`
	CompletenessPct     int     `json:"completeness_pct"`
	Status              string  `json:"status"`
}

type dashboardSchoolRow struct {
	ID                string `gorm:"column:id"`
	Name              string `gorm:"column:name"`
	Code              string `gorm:"column:code"`
	NPSN              string `gorm:"column:npsn"`
	NSM               string `gorm:"column:nsm"`
	UnitType          string `gorm:"column:unit_type"`
	Phone             string `gorm:"column:phone"`
	Province          string `gorm:"column:province"`
	PostalCode        string `gorm:"column:postal_code"`
	Foundation        string `gorm:"column:foundation"`
	ReportPlace       string `gorm:"column:report_place"`
	ReportDate        string `gorm:"column:report_date"`
	Address           string `gorm:"column:address"`
	PrincipalName     string `gorm:"column:principal_name"`
	HasHeadmasterSign bool   `gorm:"column:has_headmaster_sign"`
	HasSchoolStamp    bool   `gorm:"column:has_school_stamp"`
}

type dashboardGradeRow struct {
	StudentID  string `gorm:"column:student_id"`
	BookID     string `gorm:"column:book_id"`
	FinalScore string `gorm:"column:final_score"`
}

func selectDashboardTeacherSummary(db *gorm.DB) *gorm.DB {
	return db.Select("id, nama_lengkap, username")
}

func resolveDashboardTerm(db database.Database, schoolID *string, rawYear, rawSemester string) (string, int, error) {
	academicYear := strings.TrimSpace(rawYear)
	semester := 0
	if rawSem := strings.TrimSpace(rawSemester); rawSem != "" {
		parsed, err := strconv.Atoi(rawSem)
		if err != nil || (parsed != 1 && parsed != 2) {
			return "", 0, fmt.Errorf("semester must be 1 or 2")
		}
		semester = parsed
	}

	if academicYear == "" {
		var years []models.AcademicYear
		yq := db.Model(&models.AcademicYear{}).Select("id, year, is_active")
		if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
			yq = yq.Where("school_id = ?", strings.TrimSpace(*schoolID))
		}
		if err := yq.Order("is_active desc, year desc, created_at desc").Limit(1).Find(&years).Error; err == nil && len(years) > 0 && strings.TrimSpace(years[0].Year) != "" {
			academicYear = strings.TrimSpace(years[0].Year)
		} else {
			now := time.Now()
			academicYear = fmt.Sprintf("%d/%d", now.Year(), now.Year()+1)
		}
	}

	if semester == 0 {
		var sems []models.Semester
		sq := db.Model(&models.Semester{}).Select("id, order_no, is_active").Where("is_active = ? AND order_no IN ?", true, []int{1, 2})
		if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
			sq = sq.Where("school_id = ?", strings.TrimSpace(*schoolID))
		}
		if err := sq.Order("created_at desc").Limit(1).Find(&sems).Error; err == nil && len(sems) > 0 && (sems[0].OrderNo == 1 || sems[0].OrderNo == 2) {
			semester = sems[0].OrderNo
		} else {
			semester = 1
		}
	}

	return academicYear, semester, nil
}

func (r *dashboardRepository) Summary(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	ctxDB := requestDB(r.DB, c)

	academicYear, semester, err := resolveDashboardTerm(ctxDB, schoolID, c.Query("academic_year"), c.Query("semester"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	isAdmin := auth.IsSchoolOversightRole(role)
	isTeacher := auth.IsTeacherRole(role)
	if !isAdmin && !isTeacher {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden role"})
		return
	}

	cacheSchoolID := ""
	if schoolID != nil {
		cacheSchoolID = strings.TrimSpace(*schoolID)
	}
	cacheSubkey := ""

	var classes []models.Class
	classQuery := ctxDB.Model(&models.Class{}).Preload("HomeroomTeacher", selectDashboardTeacherSummary).Order("created_at asc")
	if cacheSchoolID != "" {
		classQuery = classQuery.Where("school_id = ?", cacheSchoolID)
	}

	if isTeacher {
		usernameVal, _ := c.Get("username")
		usernameStr, _ := usernameVal.(string)
		usernameStr = strings.TrimSpace(usernameStr)
		if usernameStr == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing user context"})
			return
		}
		var teacher models.User
		tq := ctxDB.Model(&models.User{}).Select("id, username, nama_lengkap, school_id").Where("LOWER(username) = LOWER(?)", usernameStr)
		if cacheSchoolID != "" {
			tq = tq.Where("school_id = ?", cacheSchoolID)
		}
		if err := tq.First(&teacher).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "teacher account not found"})
			return
		}
		classQuery = classQuery.Where("homeroom_teacher_id = ?", teacher.ID)
		cacheSubkey = fmt.Sprintf("teacher:%s:%s:%d", teacher.ID, academicYear, semester)
	} else {
		cacheSubkey = fmt.Sprintf("admin:%s:%d", academicYear, semester)
	}

	if r.Cache != nil && cacheSchoolID != "" && cacheSubkey != "" {
		var cached dashboardSummaryResponse
		if r.Cache.GetJSON(c.Request.Context(), cacheSchoolID, cache.NamespaceDashboard, cacheSubkey, &cached) {
			c.JSON(http.StatusOK, gin.H{"data": cached})
			return
		}
	}

	if err := classQuery.Find(&classes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classes"})
		return
	}

	// Non-homeroom teacher: return immediately with zeroed/empty payload and zero cross-class leaks.
	if isTeacher && len(classes) == 0 {
		resp := dashboardSummaryResponse{
			RoleScope:           "non_homeroom_teacher",
			AcademicYear:        academicYear,
			Semester:            semester,
			Totals:              dashboardTotals{},
			AdminKPIs:           nil,
			CapaianDistribution: nil,
			SemesterTrends:      []semesterTrendItem{},
			ClassCompleteness:   []classCompletenessItem{},
			TeacherKPIs:         nil,
			StudentsChecklist:   []dashboardStudentChecklistItem{},
			Reminders:           []dashboardReminder{},
			Recommendations: []string{
				"Akun Anda belum ditugaskan sebagai Wali Kelas pada semester ini. Hubungi Admin Sekolah untuk penugasan kelas.",
			},
		}
		c.JSON(http.StatusOK, gin.H{"data": resp})
		return
	}

	roleScope := "admin"
	if isTeacher {
		roleScope = "homeroom_teacher"
	}

	// Build class map & IDs.
	classMap := make(map[string]models.Class, len(classes))
	classIDs := make([]string, 0, len(classes))
	for _, cls := range classes {
		classMap[cls.ID] = cls
		classIDs = append(classIDs, cls.ID)
	}

	// Resolve strict leaf-explicit curriculum scopes for all target classes in 2 flat queries.
	classScopes, err := batchResolveClassScopes(ctxDB, schoolID, classes, semester, true)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve curriculum scopes"})
		return
	}

	// Fetch active enrollments for target classes in the active/requested term with lightweight Student summary.
	type uniqueEnrollment struct {
		StudentID   string
		StudentName string
		NISN        string
		ClassID     string
		ClassName   string
	}
	var enrolledEntries []uniqueEnrollment
	studentIDs := make([]string, 0)
	if len(classIDs) > 0 {
		var enrollments []models.StudentEnrollment
		enrQuery := ctxDB.Model(&models.StudentEnrollment{}).
			Preload("Student", selectStudentSummary).
			Where("academic_year = ? AND semester = ? AND is_active = ? AND class_id IN ?", academicYear, semester, true, classIDs).
			Order("created_at asc")
		if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
			enrQuery = enrQuery.Where("school_id = ?", strings.TrimSpace(*schoolID))
		}
		if err := enrQuery.Find(&enrollments).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load student enrollments"})
			return
		}

		seenPair := make(map[string]bool, len(enrollments))
		seenStudent := make(map[string]bool, len(enrollments))
		enrolledEntries = make([]uniqueEnrollment, 0, len(enrollments))
		for _, e := range enrollments {
			if e.Student == nil {
				continue
			}
			cls, exists := classMap[e.ClassID]
			if !exists {
				continue
			}
			pairKey := e.ClassID + "|" + e.StudentID
			if seenPair[pairKey] {
				continue
			}
			seenPair[pairKey] = true

			studentName := "Siswa"
			if strings.TrimSpace(e.Student.Nama) != "" {
				studentName = strings.TrimSpace(e.Student.Nama)
			}
			nisn := strings.TrimSpace(e.Student.NISN)

			enrolledEntries = append(enrolledEntries, uniqueEnrollment{
				StudentID:   e.StudentID,
				StudentName: studentName,
				NISN:        nisn,
				ClassID:     e.ClassID,
				ClassName:   cls.Name,
			})
			if !seenStudent[e.StudentID] {
				seenStudent[e.StudentID] = true
				studentIDs = append(studentIDs, e.StudentID)
			}
		}
	}

	// Flat O(1) IN studentIDs aggregations across all report components.
	gradedScoreByStudent := make(map[string]map[string]string, len(studentIDs))
	evidenceCountByStudent := make(map[string]int64, len(studentIDs))
	hasHealth := make(map[string]bool, len(studentIDs))
	hasAttendance := make(map[string]bool, len(studentIDs))
	hasReportNote := make(map[string]bool, len(studentIDs))
	narrativeCountByStudent := make(map[string]int64, len(studentIDs))
	finalizedStudent := make(map[string]bool, len(studentIDs))

	if len(studentIDs) > 0 {
		scopedSID := ""
		if schoolID != nil {
			scopedSID = strings.TrimSpace(*schoolID)
		}

		// 1. Grades (non-empty final_score, ordered updated_at desc for deterministic dedup).
		var gradeRows []dashboardGradeRow
		gq := ctxDB.Model(&models.Grade{}).
			Select("student_id, book_id, final_score").
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND final_score != ''", academicYear, semester, studentIDs).
			Order("updated_at desc")
		if scopedSID != "" {
			gq = gq.Where("school_id = ?", scopedSID)
		}
		if err := gq.Scan(&gradeRows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate grades"})
			return
		}
		for _, gr := range gradeRows {
			trimmedScore := strings.TrimSpace(gr.FinalScore)
			if trimmedScore == "" {
				continue
			}
			m := gradedScoreByStudent[gr.StudentID]
			if m == nil {
				m = make(map[string]string)
				gradedScoreByStudent[gr.StudentID] = m
			}
			if _, seen := m[gr.BookID]; !seen {
				m[gr.BookID] = strings.ToUpper(trimmedScore)
			}
		}

		// 2. Student evidences count per student (informational, scoped to active books).
		type studentCountRow struct {
			StudentID string `gorm:"column:student_id"`
			Count     int64  `gorm:"column:count"`
		}
		var evidenceRows []studentCountRow
		evq := ctxDB.Model(&models.StudentEvidence{}).
			Select("student_evidences.student_id, COUNT(*) AS count").
			Joins("JOIN books b ON b.id = student_evidences.book_id AND b.deleted_at IS NULL").
			Where("student_evidences.academic_year = ? AND student_evidences.semester = ? AND student_evidences.student_id IN ?", academicYear, semester, studentIDs).
			Group("student_evidences.student_id")
		if scopedSID != "" {
			evq = evq.Where("student_evidences.school_id = ?", scopedSID)
		}
		if err := evq.Scan(&evidenceRows).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate student evidences"})
			return
		}
		for _, row := range evidenceRows {
			evidenceCountByStudent[row.StudentID] = row.Count
		}

		// 3. Health examinations (matching report_checklist.go rules).
		var healthStudentIDs []string
		hq := ctxDB.Model(&models.StudentHealthExamination{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND (nutrition_status > 0 OR hair_head > 0 OR vision_eyes > 0 OR hearing_ears > 0 OR nose > 0 OR mouth_teeth > 0 OR skin > 0 OR nails > 0 OR body_hygiene > 0 OR clothing_hygiene > 0 OR weight_kg IS NOT NULL OR height_cm IS NOT NULL OR head_circumference IS NOT NULL)",
				academicYear, semester, studentIDs)
		if scopedSID != "" {
			hq = hq.Where("school_id = ?", scopedSID)
		}
		if err := hq.Pluck("DISTINCT student_id", &healthStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate health examinations"})
			return
		}
		for _, sid := range healthStudentIDs {
			hasHealth[sid] = true
		}

		// 4. Attendances.
		var attendanceStudentIDs []string
		aq := ctxDB.Model(&models.Attendance{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ?", academicYear, semester, studentIDs)
		if scopedSID != "" {
			aq = aq.Where("school_id = ?", scopedSID)
		}
		if err := aq.Pluck("DISTINCT student_id", &attendanceStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate attendances"})
			return
		}
		for _, sid := range attendanceStudentIDs {
			hasAttendance[sid] = true
		}

		// 5. Report notes (non-empty homeroom_comment).
		var noteStudentIDs []string
		nq := ctxDB.Model(&models.ReportNote{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND homeroom_comment != ''", academicYear, semester, studentIDs)
		if scopedSID != "" {
			nq = nq.Where("school_id = ?", scopedSID)
		}
		if err := nq.Pluck("DISTINCT student_id", &noteStudentIDs).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to aggregate report notes"})
			return
		}
		for _, sid := range noteStudentIDs {
			hasReportNote[sid] = true
		}

		// 6. Development narratives count per student (scoped to active books).
		var narrativeRows []studentCountRow
		dnq := ctxDB.Model(&models.DevelopmentNarrative{}).
			Select("development_narratives.student_id, COUNT(*) AS count").
			Joins("JOIN books b ON b.id = development_narratives.book_id AND b.deleted_at IS NULL").
			Where("development_narratives.academic_year = ? AND development_narratives.semester = ? AND development_narratives.student_id IN ? AND (development_narratives.final_text != '' OR development_narratives.generated_text != '')", academicYear, semester, studentIDs).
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

		// 7. Finalized report cards.
		var finalizedStudentIDs []string
		rcq := ctxDB.Model(&models.ReportCard{}).
			Where("academic_year = ? AND semester = ? AND student_id IN ? AND status = ?", academicYear, semester, studentIDs, models.ReportCardFinalized)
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

	// Compute per-class & per-student completion metrics.
	type classStats struct {
		totalStudents     int
		readyStudents     int
		finalizedStudents int
		gradeHits         int
		completedGradeSum int
		requiredGradeSum  int
		evidenceHits      int
		healthHits        int
		attendanceHits    int
		reportNoteHits    int
		narrativeHits     int
	}
	statsByClass := make(map[string]*classStats, len(classes))
	for _, cls := range classes {
		statsByClass[cls.ID] = &classStats{}
	}

	var (
		totalGradedLeafPairs int64
		capaian              dashboardCapaianDistribution
		readyReports         int
		finalizedReports     int
		gradesReadyCount     int
		supportReadyCount    int
		healthReadyCount     int
		attNoteReadyCount    int
		narrativesReadyCount int
		studentsChecklist    = make([]dashboardStudentChecklistItem, 0)
	)
	if roleScope == "homeroom_teacher" {
		studentsChecklist = make([]dashboardStudentChecklistItem, 0, len(enrolledEntries))
	}

	for _, entry := range enrolledEntries {
		scope := classScopes[entry.ClassID]
		requiredGrades := 0
		var leafIDSet map[string]bool
		if scope != nil {
			requiredGrades = len(scope.LeafBooks)
			leafIDSet = scope.LeafBookIDSet
		}

		completedGrades := 0
		studentGrades := gradedScoreByStudent[entry.StudentID]
		for bookID := range leafIDSet {
			if score, ok := studentGrades[bookID]; ok && score != "" {
				completedGrades++
				totalGradedLeafPairs++
				if roleScope == "admin" {
					switch score {
					case "BB":
						capaian.BB++
						capaian.Total++
					case "MB":
						capaian.MB++
						capaian.Total++
					case "BSH":
						capaian.BSH++
						capaian.Total++
					case "BSB":
						capaian.BSB++
						capaian.Total++
					}
				}
			}
		}

		checks := dashboardStudentChecks{
			Grades:     requiredGrades > 0 && completedGrades == requiredGrades,
			Evidence:   evidenceCountByStudent[entry.StudentID] > 0,
			Health:     hasHealth[entry.StudentID],
			Attendance: hasAttendance[entry.StudentID],
			ReportNote: hasReportNote[entry.StudentID],
			Narratives: checklistNarrativesReady(narrativeCountByStudent[entry.StudentID], completedGrades),
		}
		complete := checks.Grades && checks.Health && checks.Attendance && checks.ReportNote && checks.Narratives
		finalized := finalizedStudent[entry.StudentID]

		if complete {
			readyReports++
		}
		if finalized {
			finalizedReports++
		}
		if checks.Grades {
			gradesReadyCount++
		}
		if checks.Health {
			healthReadyCount++
		}
		if checks.Attendance && checks.ReportNote {
			attNoteReadyCount++
		}
		if checks.Health && checks.Attendance && checks.ReportNote {
			supportReadyCount++
		}
		if checks.Narratives {
			narrativesReadyCount++
		}

		cs := statsByClass[entry.ClassID]
		cs.totalStudents++
		cs.completedGradeSum += completedGrades
		cs.requiredGradeSum += requiredGrades
		if complete {
			cs.readyStudents++
		}
		if finalized {
			cs.finalizedStudents++
		}
		if checks.Grades {
			cs.gradeHits++
		}
		if checks.Evidence {
			cs.evidenceHits++
		}
		if checks.Health {
			cs.healthHits++
		}
		if checks.Attendance {
			cs.attendanceHits++
		}
		if checks.ReportNote {
			cs.reportNoteHits++
		}
		if checks.Narratives {
			cs.narrativeHits++
		}

		if roleScope == "homeroom_teacher" {
			missingChips := make([]string, 0, 4)
			primaryTab := ""
			if !checks.Grades {
				missingChips = append(missingChips, "Nilai")
				if primaryTab == "" {
					primaryTab = "grades"
				}
			}
			if !checks.Health {
				missingChips = append(missingChips, "Kesehatan")
				if primaryTab == "" {
					primaryTab = "health"
				}
			}
			if !checks.Attendance || !checks.ReportNote {
				missingChips = append(missingChips, "Absen & Catatan")
				if primaryTab == "" {
					primaryTab = "notes"
				}
			}
			if !checks.Narratives {
				missingChips = append(missingChips, "Narasi")
				if primaryTab == "" {
					primaryTab = "narratives"
				}
			}

			doneChecks := 0
			for _, okCheck := range []bool{checks.Grades, checks.Health, checks.Attendance, checks.ReportNote, checks.Narratives} {
				if okCheck {
					doneChecks++
				}
			}

			studentsChecklist = append(studentsChecklist, dashboardStudentChecklistItem{
				StudentID:         entry.StudentID,
				StudentName:       entry.StudentName,
				ClassID:           entry.ClassID,
				ClassName:         entry.ClassName,
				NISN:              entry.NISN,
				Complete:          complete,
				Finalized:         finalized,
				CompletenessPct:   (doneChecks * 100) / 5,
				RequiredGrades:    requiredGrades,
				CompletedGrades:   completedGrades,
				Checks:            checks,
				MissingChips:      missingChips,
				PrimaryMissingTab: primaryTab,
			})
		}
	}

	// Build class_completeness slice.
	classCompleteness := make([]classCompletenessItem, 0, len(classes))
	missingAssessmentGroupClasses := 0
	for _, cls := range classes {
		cs := statsByClass[cls.ID]
		scope := classScopes[cls.ID]
		hasGroups := scope != nil && scope.HasConfiguredGroups
		if !hasGroups {
			missingAssessmentGroupClasses++
		}

		teacherName := ""
		if cls.HomeroomTeacher != nil {
			teacherName = strings.TrimSpace(cls.HomeroomTeacher.NamaLengkap)
			if teacherName == "" {
				teacherName = strings.TrimSpace(cls.HomeroomTeacher.Username)
			}
		}

		total := cs.totalStudents
		item := classCompletenessItem{
			ClassID:             cls.ID,
			ClassName:           cls.Name,
			Level:               cls.Level,
			HomeroomTeacherID:   cls.HomeroomTeacherID,
			HomeroomTeacherName: teacherName,
			TotalStudents:       total,
			ReadyStudents:       cs.readyStudents,
			GradesReadyStudents: cs.gradeHits,
			FinalizedStudents:   cs.finalizedStudents,
			HasAssessmentGroups: hasGroups,
			Status:              "empty",
		}
		if total > 0 {
			if cs.requiredGradeSum > 0 {
				item.GradePct = (cs.completedGradeSum * 100) / cs.requiredGradeSum
			}
			item.EvidencePct = (cs.evidenceHits * 100) / total
			item.HealthPct = (cs.healthHits * 100) / total
			item.AttendancePct = (cs.attendanceHits * 100) / total
			item.ReportNotePct = (cs.reportNoteHits * 100) / total
			item.NarrativePct = (cs.narrativeHits * 100) / total
			item.CompletenessPct = (item.GradePct + item.HealthPct + item.AttendancePct + item.ReportNotePct + item.NarrativePct) / 5
			if cs.readyStudents == total {
				item.Status = "ready"
			} else {
				item.Status = "in_progress"
			}
		}
		classCompleteness = append(classCompleteness, item)
	}

	sort.Slice(classCompleteness, func(i, j int) bool {
		if classCompleteness[i].CompletenessPct != classCompleteness[j].CompletenessPct {
			return classCompleteness[i].CompletenessPct < classCompleteness[j].CompletenessPct
		}
		return naturalCodeLess(classCompleteness[i].ClassName, classCompleteness[j].ClassName)
	})

	activeStudentCount := len(enrolledEntries)
	incompleteStudents := int64(activeStudentCount - readyReports)

	totals := dashboardTotals{
		Students:           int64(activeStudentCount),
		Classes:            int64(len(classes)),
		Grades:             totalGradedLeafPairs,
		Attendances:        int64(len(hasAttendance)),
		ReportNotes:        int64(len(hasReportNote)),
		IncompleteStudents: incompleteStudents,
	}

	// Homeroom Teacher branch: strictly scoped, zero school-wide leaks.
	if roleScope == "homeroom_teacher" {
		sort.Slice(studentsChecklist, func(i, j int) bool {
			if studentsChecklist[i].Complete != studentsChecklist[j].Complete {
				return !studentsChecklist[i].Complete
			}
			ni := strings.ToLower(studentsChecklist[i].StudentName)
			nj := strings.ToLower(studentsChecklist[j].StudentName)
			if ni != nj {
				return ni < nj
			}
			return studentsChecklist[i].StudentID < studentsChecklist[j].StudentID
		})

		assignedClasses := make([]dashboardAssignedClass, 0, len(classes))
		for _, cls := range classes {
			assignedClasses = append(assignedClasses, dashboardAssignedClass{
				ClassID:      cls.ID,
				ClassName:    cls.Name,
				Level:        cls.Level,
				StudentCount: statsByClass[cls.ID].totalStudents,
			})
		}
		sort.Slice(assignedClasses, func(i, j int) bool {
			return naturalCodeLess(assignedClasses[i].ClassName, assignedClasses[j].ClassName)
		})

		gradesPct := 0
		if activeStudentCount > 0 {
			gradesPct = (gradesReadyCount * 100) / activeStudentCount
		}

		teacherKPIs := &dashboardTeacherKPIs{
			AssignedClasses:             assignedClasses,
			Students:                    activeStudentCount,
			GradesReadyStudents:         gradesReadyCount,
			GradesPct:                   gradesPct,
			SupportReadyStudents:        supportReadyCount,
			HealthReadyStudents:         healthReadyCount,
			AttendanceNoteReadyStudents: attNoteReadyCount,
			NarrativesReadyStudents:     narrativesReadyCount,
			ReadyReports:                readyReports,
			FinalizedReports:            finalizedReports,
			IncompleteStudents:          int(incompleteStudents),
		}

		resp := dashboardSummaryResponse{
			RoleScope:           roleScope,
			AcademicYear:        academicYear,
			Semester:            semester,
			Totals:              totals,
			AdminKPIs:           nil,
			CapaianDistribution: nil,
			SemesterTrends:      []semesterTrendItem{},
			ClassCompleteness:   classCompleteness,
			TeacherKPIs:         teacherKPIs,
			StudentsChecklist:   studentsChecklist,
			Reminders:           []dashboardReminder{},
			Recommendations:     buildTeacherRecommendations(teacherKPIs),
		}
		if r.Cache != nil && cacheSchoolID != "" && cacheSubkey != "" {
			_ = r.Cache.SetJSON(c.Request.Context(), cacheSchoolID, cache.NamespaceDashboard, cacheSubkey, resp, 60*time.Second)
		}
		c.JSON(http.StatusOK, gin.H{"data": resp})
		return
	}

	// Admin / Super Admin branch.
	subjectsWithoutTeacherQuery := ctxDB.Model(&models.Book{}).Where("teacher_id IS NULL")
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		subjectsWithoutTeacherQuery = subjectsWithoutTeacherQuery.Where("school_id = ?", strings.TrimSpace(*schoolID))
	}
	subjectsWithoutTeacherQuery.Count(&totals.SubjectsWithoutTeacher)

	// School profile readiness (only when scoped to a concrete school).
	profileStatus := dashboardSchoolProfileStatus{
		TotalRequired: 11,
		MissingFields: []string{},
	}
	hasSchoolContext := schoolID != nil && strings.TrimSpace(*schoolID) != ""
	if hasSchoolContext {
		var schoolRow dashboardSchoolRow
		if err := ctxDB.Model(&models.School{}).
			Select("id, name, code, npsn, nsm, unit_type, phone, province, postal_code, foundation, report_place, report_date, address, principal_name, CASE WHEN TRIM(COALESCE(headmaster_sign, '')) <> '' THEN true ELSE false END AS has_headmaster_sign, CASE WHEN TRIM(COALESCE(school_stamp, '')) <> '' THEN true ELSE false END AS has_school_stamp").
			Where("id = ?", strings.TrimSpace(*schoolID)).
			First(&schoolRow).Error; err == nil {
			schoolModel := models.School{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: schoolRow.ID},
				Name:           schoolRow.Name,
				Code:           schoolRow.Code,
				NPSN:           schoolRow.NPSN,
				NSM:            schoolRow.NSM,
				UnitType:       schoolRow.UnitType,
				Phone:          schoolRow.Phone,
				Province:       schoolRow.Province,
				PostalCode:     schoolRow.PostalCode,
				Foundation:     schoolRow.Foundation,
				ReportPlace:    schoolRow.ReportPlace,
				ReportDate:     schoolRow.ReportDate,
				Address:        schoolRow.Address,
				PrincipalName:  schoolRow.PrincipalName,
			}
			missing := missingRequiredSchoolProfileFields(schoolModel)
			profileStatus.MissingFields = missing
			profileStatus.FilledCount = profileStatus.TotalRequired - len(missing)
			if profileStatus.FilledCount < 0 {
				profileStatus.FilledCount = 0
			}
			profileStatus.Complete = len(missing) == 0
			profileStatus.HasNPSNOrNSM = strings.TrimSpace(schoolRow.NPSN) != "" || strings.TrimSpace(schoolRow.NSM) != ""
			profileStatus.HasPrincipalName = strings.TrimSpace(schoolRow.PrincipalName) != ""
			profileStatus.HasReportDate = strings.TrimSpace(schoolRow.ReportDate) != ""
			profileStatus.HasHeadmasterSign = schoolRow.HasHeadmasterSign
			profileStatus.HasSchoolStamp = schoolRow.HasSchoolStamp
		} else {
			profileStatus.MissingFields = []string{"school_profile"}
		}
	}

	// Semester trends via SQL GROUP BY academic_year, semester supporting numeric + BB/MB/BSH/BSB mapping.
	semesterTrends, err := querySemesterTrends(ctxDB, schoolID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load semester trends"})
		return
	}

	adminKPIs := &dashboardAdminKPIs{
		ActiveStudents:     activeStudentCount,
		ActiveClasses:      len(classes),
		ReadyReports:       readyReports,
		FinalizedReports:   finalizedReports,
		IncompleteStudents: int(incompleteStudents),
		SchoolProfile:      profileStatus,
	}

	reminders := buildAdminReminders(hasSchoolContext, profileStatus, missingAssessmentGroupClasses, int(incompleteStudents))

	resp := dashboardSummaryResponse{
		RoleScope:           "admin",
		AcademicYear:        academicYear,
		Semester:            semester,
		Totals:              totals,
		AdminKPIs:           adminKPIs,
		CapaianDistribution: &capaian,
		SemesterTrends:      semesterTrends,
		ClassCompleteness:   classCompleteness,
		TeacherKPIs:         nil,
		StudentsChecklist:   studentsChecklist,
		Reminders:           reminders,
		Recommendations:     buildAdminRecommendations(totals, classCompleteness, hasSchoolContext, profileStatus),
	}

	if r.Cache != nil && cacheSchoolID != "" && cacheSubkey != "" {
		_ = r.Cache.SetJSON(c.Request.Context(), cacheSchoolID, cache.NamespaceDashboard, cacheSubkey, resp, 60*time.Second)
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

func querySemesterTrends(db database.Database, schoolID *string) ([]semesterTrendItem, error) {
	type trendRow struct {
		AcademicYear string  `gorm:"column:academic_year"`
		Semester     int     `gorm:"column:semester"`
		AvgFinal     float64 `gorm:"column:avg_final"`
		Count        int     `gorm:"column:count"`
	}
	var rows []trendRow
	q := db.Model(&models.Grade{}).
		Select(`grades.academic_year, grades.semester, COALESCE(AVG(
			CASE UPPER(TRIM(grades.final_score))
				WHEN 'BB' THEN 25.0
				WHEN 'MB' THEN 50.0
				WHEN 'BSH' THEN 75.0
				WHEN 'BSB' THEN 100.0
				ELSE CASE
					WHEN TRIM(grades.final_score) ~ '^[0-9]+(\.[0-9]+)?$' THEN CAST(TRIM(grades.final_score) AS DOUBLE PRECISION)
					ELSE NULL
				END
			END
		), 0) AS avg_final, COUNT(*) AS count`).
		Joins("JOIN books b ON b.id = grades.book_id AND b.deleted_at IS NULL").
		Joins("JOIN students st ON st.id = grades.student_id AND st.deleted_at IS NULL").
		Where("grades.final_score != ''")
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		q = q.Where("grades.school_id = ?", strings.TrimSpace(*schoolID))
	}
	if err := q.Group("grades.academic_year, grades.semester").Order("grades.academic_year asc, grades.semester asc").Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]semesterTrendItem, 0, len(rows))
	for _, r := range rows {
		if r.Count == 0 {
			continue
		}
		out = append(out, semesterTrendItem{
			AcademicYear: r.AcademicYear,
			Semester:     r.Semester,
			AvgFinal:     r.AvgFinal,
			Count:        r.Count,
		})
	}
	return out, nil
}

func buildAdminReminders(hasSchoolContext bool, profile dashboardSchoolProfileStatus, missingGroupClasses, incompleteStudents int) []dashboardReminder {
	reminders := make([]dashboardReminder, 0, 4)
	if hasSchoolContext && !profile.Complete {
		reminders = append(reminders, dashboardReminder{
			Code:        "missing_school_profile",
			Severity:    "warning",
			Title:       "Profil Sekolah Belum Lengkap",
			Description: fmt.Sprintf("Masih ada %d data wajib profil sekolah yang belum diisi.", len(profile.MissingFields)),
			Count:       len(profile.MissingFields),
			ActionHref:  "/school-profile",
			ActionLabel: "Lengkapi Profil",
		})
	}
	if hasSchoolContext && (!profile.HasHeadmasterSign || !profile.HasSchoolStamp) {
		missingMedia := 0
		parts := make([]string, 0, 2)
		if !profile.HasHeadmasterSign {
			missingMedia++
			parts = append(parts, "tanda tangan kepala sekolah")
		}
		if !profile.HasSchoolStamp {
			missingMedia++
			parts = append(parts, "stempel sekolah")
		}
		reminders = append(reminders, dashboardReminder{
			Code:        "missing_sign_or_stamp",
			Severity:    "warning",
			Title:       "TTD / Stempel Sekolah Belum Diunggah",
			Description: fmt.Sprintf("Unggah %s agar dokumen rapor resmi siap dicetak.", strings.Join(parts, " dan ")),
			Count:       missingMedia,
			ActionHref:  "/school-profile",
			ActionLabel: "Unggah Dokumen",
		})
	}
	if missingGroupClasses > 0 {
		reminders = append(reminders, dashboardReminder{
			Code:        "missing_assessment_groups",
			Severity:    "warning",
			Title:       "Kelompok Penilaian Belum Diatur",
			Description: fmt.Sprintf("%d kelas belum memiliki konfigurasi kelompok penilaian.", missingGroupClasses),
			Count:       missingGroupClasses,
			ActionHref:  "/classes",
			ActionLabel: "Atur Kelompok Penilaian",
		})
	}
	if incompleteStudents > 0 {
		reminders = append(reminders, dashboardReminder{
			Code:        "incomplete_students",
			Severity:    "info",
			Title:       "Rapor Siswa Belum Lengkap",
			Description: fmt.Sprintf("%d siswa masih memiliki komponen rapor yang belum lengkap pada semester ini.", incompleteStudents),
			Count:       incompleteStudents,
			ActionHref:  "/reports",
			ActionLabel: "Buka Rapor",
		})
	}
	return reminders
}

func buildAdminRecommendations(t dashboardTotals, classes []classCompletenessItem, hasSchoolContext bool, profile dashboardSchoolProfileStatus) []string {
	tips := make([]string, 0, 4)
	if t.Students == 0 {
		tips = append(tips, "Mulai dari input data siswa agar proses akademik bisa berjalan.")
	}
	if t.Classes == 0 {
		tips = append(tips, "Tambahkan kelas dan tahun ajaran agar struktur rapor siap dipakai.")
	}
	if hasSchoolContext && !profile.Complete {
		tips = append(tips, "Lengkapi profil sekolah agar identitas rapor dan sampul valid.")
	}
	if t.IncompleteStudents > 0 {
		tips = append(tips, "Lengkapi nilai, kesehatan, absensi, catatan, dan narasi siswa yang belum siap cetak.")
	}
	if t.SubjectsWithoutTeacher > 0 {
		tips = append(tips, "Masih ada mata pelajaran tanpa guru pengampu. Lengkapi agar pengajaran konsisten.")
	}
	hasLowCompletenessClass := false
	for _, cls := range classes {
		if cls.TotalStudents > 0 && cls.CompletenessPct < 70 {
			hasLowCompletenessClass = true
			break
		}
	}
	if hasLowCompletenessClass {
		tips = append(tips, "Prioritaskan perbaikan data pada kelas dengan completeness terendah.")
	}
	if len(tips) == 0 {
		tips = append(tips, "Data utama sudah terisi rapi. Lanjutkan quality check sebelum cetak rapor.")
	}
	if len(tips) > 4 {
		return tips[:4]
	}
	return tips
}

func buildTeacherRecommendations(kpi *dashboardTeacherKPIs) []string {
	if kpi == nil || kpi.Students == 0 {
		return []string{"Belum ada siswa aktif pada kelas binaan Anda di semester ini."}
	}
	tips := make([]string, 0, 4)
	if kpi.GradesReadyStudents < kpi.Students {
		tips = append(tips, "Lengkapi penilaian indikator untuk seluruh siswa di kelas binaan Anda.")
	}
	if kpi.HealthReadyStudents < kpi.Students {
		tips = append(tips, "Lengkapi data pemeriksaan kesehatan fisik siswa.")
	}
	if kpi.AttendanceNoteReadyStudents < kpi.Students {
		tips = append(tips, "Lengkapi data absensi dan catatan wali kelas.")
	}
	if kpi.NarrativesReadyStudents < kpi.Students {
		tips = append(tips, "Generate atau lengkapi narasi perkembangan siswa.")
	}
	if len(tips) == 0 {
		tips = append(tips, "Seluruh data rapor kelas binaan Anda sudah lengkap dan siap dicetak.")
	}
	if len(tips) > 4 {
		return tips[:4]
	}
	return tips
}
