package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
)

const (
	ReportPaperA4 = "a4"
	ReportPaperF4 = "f4"
)

// isKurmerSchool returns true for SD, SMP, and SMA schools using Kurikulum Merdeka Fase A-F.
// PAUD / TK / RA schools (nil or non-SD/SMP/SMA jenjang) remain on legacy v1.
func isKurmerSchool(school models.School) bool {
	return school.Jenjang != nil && models.IsValidJenjang(*school.Jenjang)
}

func missingRequiredKurmerSchoolFields(school models.School) []string {
	required := []struct {
		key   string
		value string
	}{
		{"name", school.Name},
		{"npsn", school.NPSN},
		{"address", school.Address},
		{"principal_name", school.PrincipalName},
		{"report_date", school.ReportDate},
	}
	missing := make([]string, 0)
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			missing = append(missing, item.key)
		}
	}
	return missing
}

func parseReportPaperSize(raw string) (string, error) {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "" || norm == ReportPaperA4 {
		return ReportPaperA4, nil
	}
	if norm == ReportPaperF4 {
		return ReportPaperF4, nil
	}
	return "", fmt.Errorf("invalid paper size %q (allowed: a4, f4)", raw)
}

func newReportFpdf(paper string) *gofpdf.Fpdf {
	if paper == ReportPaperF4 {
		return gofpdf.NewCustom(&gofpdf.InitType{
			OrientationStr: "P",
			UnitStr:        "mm",
			Size: gofpdf.SizeType{
				Wd: 215,
				Ht: 330,
			},
		})
	}
	return gofpdf.New("P", "mm", "A4", "")
}

func normalizeNIP(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "-" {
		return ""
	}
	return trimmed
}

func kurmerSemesterLabel(semester int) string {
	if semester == 1 {
		return "1 (Ganjil)"
	}
	if semester == 2 {
		return "2 (Genap)"
	}
	return strconv.Itoa(semester)
}

func kurmerSubjectGroupOrder(group string) int {
	switch strings.ToLower(strings.TrimSpace(group)) {
	case models.SubjectGroupWajib:
		return 1
	case models.SubjectGroupPilihan:
		return 2
	case models.SubjectGroupMuatanLokal:
		return 3
	default:
		return 4
	}
}

func kurmerSubjectGroupLabel(group string) string {
	switch strings.ToLower(strings.TrimSpace(group)) {
	case models.SubjectGroupWajib:
		return "Kelompok Mata Pelajaran Wajib"
	case models.SubjectGroupPilihan:
		return "Kelompok Mata Pelajaran Pilihan"
	case models.SubjectGroupMuatanLokal:
		return "Muatan Lokal"
	default:
		return "Mata Pelajaran Lainnya"
	}
}

type KurmerSnapshotSchool struct {
	ID                     string `json:"id"`
	Name                   string `json:"name"`
	Jenjang                string `json:"jenjang"`
	NPSN                   string `json:"npsn"`
	Address                string `json:"address"`
	Desa                   string `json:"desa,omitempty"`
	Kecamatan              string `json:"kecamatan,omitempty"`
	Kabupaten              string `json:"kabupaten,omitempty"`
	Province               string `json:"province,omitempty"`
	PostalCode             string `json:"postal_code,omitempty"`
	Phone                  string `json:"phone,omitempty"`
	Logo                   string `json:"logo,omitempty"`
	ReportWatermarkEnabled bool   `json:"report_watermark_enabled"`
	ReportPlace            string `json:"report_place"`
	ReportDate             string `json:"report_date"`
	PrincipalName          string `json:"principal_name"`
	PrincipalNIP           string `json:"principal_nip,omitempty"`
	HomeroomTeacherName    string `json:"homeroom_teacher_name"`
	HomeroomTeacherNIP     string `json:"homeroom_teacher_nip,omitempty"`
}

type KurmerSnapshotStudent struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	NIS        string `json:"nis"`
	NISN       string `json:"nisn"`
	ClassID    string `json:"class_id"`
	ClassName  string `json:"class_name"`
	GradeLevel int    `json:"grade_level"`
	Fase       string `json:"fase"`
	ParentName string `json:"parent_name,omitempty"`
}

type KurmerSnapshotSubjectRow struct {
	No                int      `json:"no"`
	SubjectID         string   `json:"subject_id"`
	Code              string   `json:"code,omitempty"`
	SubjectName       string   `json:"subject_name"`
	SubjectGroup      string   `json:"subject_group"`
	OrderNo           int      `json:"order_no"`
	FinalScore        *float64 `json:"final_score,omitempty"`
	FinalScoreRounded int      `json:"final_score_rounded"`
	Predicate         string   `json:"predicate,omitempty"`
	FinalDescription  string   `json:"final_description"`
}

type KurmerSnapshotSubjectGroup struct {
	GroupKey   string                     `json:"group_key"`
	GroupLabel string                     `json:"group_label"`
	Subjects   []KurmerSnapshotSubjectRow `json:"subjects"`
}

type KurmerSnapshotP5Project struct {
	ProjectID        string              `json:"project_id"`
	Theme            string              `json:"theme"`
	Title            string              `json:"title"`
	Description      string              `json:"description,omitempty"`
	Dimensions       []P5DimensionItem   `json:"dimensions"`
	DimensionRatings []P5DimensionRating `json:"dimension_ratings"`
	ProcessNotes     string              `json:"process_notes,omitempty"`
}

type KurmerSnapshotExtracurricular struct {
	No           int    `json:"no"`
	ActivityName string `json:"activity_name"`
	Predicate    string `json:"predicate"`
	Description  string `json:"description"`
}

type KurmerSnapshotAttendance struct {
	SickDays       int `json:"sick_days"`
	PermissionDays int `json:"permission_days"`
	AbsentDays     int `json:"absent_days"`
	PresentDays    int `json:"present_days,omitempty"`
}

type KurmerSnapshotPromotion struct {
	Decision         string `json:"decision"`
	DecisionLabel    string `json:"decision_label"`
	TargetGradeLevel *int16 `json:"target_grade_level,omitempty"`
	DecisionNote     string `json:"decision_note,omitempty"`
}

type KurmerReportSnapshotV2 struct {
	SnapshotVersion   int                             `json:"snapshot_version"`
	Status            string                          `json:"status"`
	AcademicYear      string                          `json:"academic_year"`
	Semester          int                             `json:"semester"`
	SemesterLabel     string                          `json:"semester_label"`
	GeneratedAt       string                          `json:"generated_at"`
	FinalizedAt       string                          `json:"finalized_at,omitempty"`
	School            KurmerSnapshotSchool            `json:"school"`
	Student           KurmerSnapshotStudent           `json:"student"`
	Intrakurikuler    []KurmerSnapshotSubjectGroup    `json:"intrakurikuler"`
	SubjectsFlat      []KurmerSnapshotSubjectRow      `json:"subjects"`
	P5Projects        []KurmerSnapshotP5Project       `json:"p5_projects"`
	Extracurriculars  []KurmerSnapshotExtracurricular `json:"extracurriculars"`
	Attendance        KurmerSnapshotAttendance        `json:"attendance"`
	HomeroomNote      string                          `json:"homeroom_note"`
	PromotionDecision *KurmerSnapshotPromotion        `json:"promotion_decision,omitempty"`
}

// resolveKurmerClassTermSubjects returns active teaching_assignment subjects for (schoolID, classID, academicYear, semester).
func resolveKurmerClassTermSubjects(
	db database.Database,
	schoolID string,
	classID string,
	academicYear string,
	semester int,
) ([]models.Book, []models.TeachingAssignment, error) {
	var ay models.AcademicYear
	ayID := ""
	if err := db.Where("school_id = ? AND year = ?", schoolID, academicYear).First(&ay).Error(); err == nil {
		ayID = strings.TrimSpace(ay.ID)
	}
	semID := ""
	if ayID != "" {
		var sem models.Semester
		if err := db.Where("school_id = ? AND academic_year_id = ? AND order_no = ?", schoolID, ayID, semester).First(&sem).Error(); err == nil {
			semID = strings.TrimSpace(sem.ID)
		}
	}

	var tas []models.TeachingAssignment
	tq := db.Model(&models.TeachingAssignment{}).
		Where("school_id = ? AND class_id = ? AND is_active = ?", schoolID, classID, true)
	if ayID != "" {
		tq = tq.Where("academic_year_id = ?", ayID)
	}
	if semID != "" {
		tq = tq.Where("semester_id = ?", semID)
	}
	if err := tq.Find(&tas).Error; err != nil {
		return nil, nil, err
	}
	if len(tas) == 0 {
		return []models.Book{}, []models.TeachingAssignment{}, nil
	}

	subjectIDs := make([]string, 0, len(tas))
	seen := make(map[string]bool, len(tas))
	for _, ta := range tas {
		sid := strings.TrimSpace(ta.SubjectID)
		if sid != "" && !seen[sid] {
			seen[sid] = true
			subjectIDs = append(subjectIDs, sid)
		}
	}
	if len(subjectIDs) == 0 {
		return []models.Book{}, tas, nil
	}

	var books []models.Book
	if err := db.Model(&models.Book{}).
		Where("school_id = ? AND id IN ?", schoolID, subjectIDs).
		Find(&books).Error; err != nil {
		return nil, tas, err
	}
	filtered := make([]models.Book, 0, len(books))
	for _, b := range books {
		if !b.ReportVisible {
			continue
		}
		filtered = append(filtered, b)
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		gi := kurmerSubjectGroupOrder(filtered[i].SubjectGroup)
		gj := kurmerSubjectGroupOrder(filtered[j].SubjectGroup)
		if gi != gj {
			return gi < gj
		}
		if filtered[i].OrderNo != filtered[j].OrderNo {
			return filtered[i].OrderNo < filtered[j].OrderNo
		}
		return strings.ToLower(filtered[i].Title) < strings.ToLower(filtered[j].Title)
	})
	return filtered, tas, nil
}

// buildKurmerReportChecklist builds the SD-SMP-SMA Kurikulum Merdeka readiness checklist.
func buildKurmerReportChecklist(
	db database.Database,
	school models.School,
	classID string,
	academicYear string,
	semester int,
) (reportChecklistResult, error) {
	result := reportChecklistResult{
		ClassID:            classID,
		AcademicYear:       academicYear,
		Semester:           semester,
		SchoolComplete:     true,
		AssessedCategories: []string{"intrakurikuler"},
	}
	if missing := missingRequiredKurmerSchoolFields(school); len(missing) > 0 {
		result.SchoolComplete = false
		result.MissingSchool = missing
	}

	var cls models.Class
	_ = db.Where("id = ? AND school_id = ?", classID, school.ID).First(&cls).Error()
	gradeLevel := 0
	if cls.GradeLevel != nil {
		gradeLevel = int(*cls.GradeLevel)
	}

	// Active term enrollments -> active students
	var enrollments []models.StudentEnrollment
	if err := db.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?",
			school.ID, classID, academicYear, semester, true).
		Find(&enrollments).Error; err != nil {
		return result, err
	}
	if len(enrollments) == 0 {
		result.Students = []reportChecklistStudent{}
		return result, nil
	}

	studentIDs := make([]string, 0, len(enrollments))
	seenStudent := make(map[string]bool, len(enrollments))
	for _, e := range enrollments {
		sid := strings.TrimSpace(e.StudentID)
		if sid != "" && !seenStudent[sid] {
			seenStudent[sid] = true
			studentIDs = append(studentIDs, sid)
		}
	}

	var students []models.Student
	if err := db.Model(&models.Student{}).
		Where("school_id = ? AND id IN ?", school.ID, studentIDs).
		Find(&students).Error; err != nil {
		return result, err
	}
	sort.SliceStable(students, func(i, j int) bool {
		li := strings.ToLower(students[i].Nama)
		lj := strings.ToLower(students[j].Nama)
		if li != lj {
			return li < lj
		}
		return students[i].ID < students[j].ID
	})
	result.Total = len(students)
	result.Students = make([]reportChecklistStudent, 0, len(students))
	if len(students) == 0 {
		return result, nil
	}

	activeStudentIDs := make([]string, 0, len(students))
	for _, st := range students {
		activeStudentIDs = append(activeStudentIDs, st.ID)
	}

	// 1. Required Intrakurikuler subjects from active teaching_assignments
	subjects, _, err := resolveKurmerClassTermSubjects(db, school.ID, classID, academicYear, semester)
	if err != nil {
		return result, err
	}
	subjectIDs := make([]string, 0, len(subjects))
	for _, s := range subjects {
		subjectIDs = append(subjectIDs, s.ID)
	}

	// Load subject_final_grades for students in this term
	sfgComplete := make(map[string]map[string]bool, len(activeStudentIDs))
	if len(subjectIDs) > 0 {
		var sfgs []models.SubjectFinalGrade
		if err := db.Model(&models.SubjectFinalGrade{}).
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ? AND subject_id IN ?",
				school.ID, academicYear, semester, activeStudentIDs, subjectIDs).
			Find(&sfgs).Error; err != nil {
			return result, err
		}
		for _, g := range sfgs {
			if g.FinalScoreRounded == nil || strings.TrimSpace(g.FinalDescription) == "" {
				continue
			}
			m := sfgComplete[g.StudentID]
			if m == nil {
				m = make(map[string]bool)
				sfgComplete[g.StudentID] = m
			}
			m[g.SubjectID] = true
		}
	}

	// 2. Attendance
	hasAttendance := make(map[string]bool, len(activeStudentIDs))
	var attRows []models.Attendance
	if err := db.Model(&models.Attendance{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
			school.ID, academicYear, semester, activeStudentIDs).
		Find(&attRows).Error; err != nil {
		return result, err
	}
	for _, a := range attRows {
		hasAttendance[a.StudentID] = true
	}

	// 3. Report notes (non-empty homeroom_comment)
	hasReportNote := make(map[string]bool, len(activeStudentIDs))
	var noteRows []models.ReportNote
	if err := db.Model(&models.ReportNote{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
			school.ID, academicYear, semester, activeStudentIDs).
		Find(&noteRows).Error; err != nil {
		return result, err
	}
	for _, n := range noteRows {
		if strings.TrimSpace(n.HomeroomComment) != "" {
			hasReportNote[n.StudentID] = true
		}
	}

	// 4. P5 projects & assessments (required only for configured projects)
	var p5Projects []models.P5Project
	if err := db.Model(&models.P5Project{}).
		Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ?",
			school.ID, classID, academicYear, semester).
		Find(&p5Projects).Error; err != nil {
		return result, err
	}
	sort.SliceStable(p5Projects, func(i, j int) bool {
		if p5Projects[i].SortOrder != p5Projects[j].SortOrder {
			return p5Projects[i].SortOrder < p5Projects[j].SortOrder
		}
		return p5Projects[i].CreatedAt.Before(p5Projects[j].CreatedAt)
	})
	if len(p5Projects) > 0 {
		result.AssessedCategories = append(result.AssessedCategories, "p5")
	}

	p5Assessed := make(map[string]map[string]bool, len(activeStudentIDs))
	if len(p5Projects) > 0 {
		projectIDs := make([]string, 0, len(p5Projects))
		for _, p := range p5Projects {
			projectIDs = append(projectIDs, p.ID)
		}
		var assessments []models.P5StudentAssessment
		if err := db.Model(&models.P5StudentAssessment{}).
			Where("school_id = ? AND project_id IN ? AND student_id IN ?", school.ID, projectIDs, activeStudentIDs).
			Find(&assessments).Error; err != nil {
			return result, err
		}
		for _, a := range assessments {
			ratings := decodeP5DimensionRatings(a.DimensionRatingsJSON)
			if len(ratings) == 0 {
				continue
			}
			allValid := true
			for _, rt := range ratings {
				if !models.IsValidP5Rating(rt.Rating) {
					allValid = false
					break
				}
			}
			if !allValid {
				continue
			}
			m := p5Assessed[a.StudentID]
			if m == nil {
				m = make(map[string]bool)
				p5Assessed[a.StudentID] = m
			}
			m[a.ProjectID] = true
		}
	}

	// 5. Promotion decision (required in Semester 2; validated against terminal grade)
	hasValidPromotion := make(map[string]bool, len(activeStudentIDs))
	if semester == 2 {
		var promos []models.StudentPromotionDecision
		if err := db.Model(&models.StudentPromotionDecision{}).
			Where("school_id = ? AND academic_year = ? AND semester = ? AND student_id IN ?",
				school.ID, academicYear, semester, activeStudentIDs).
			Find(&promos).Error; err != nil {
			return result, err
		}
		for _, p := range promos {
			if models.IsPromotionDecisionAllowedForGrade(gradeLevel, p.Decision) {
				hasValidPromotion[p.StudentID] = true
			}
		}
	}

	for _, st := range students {
		item := reportChecklistStudent{
			StudentID:          st.ID,
			StudentName:        studentDisplayName(st),
			RequiredGrades:     len(subjects),
			RequiredP5Projects: len(p5Projects),
			Checks: map[string]bool{
				"school_profile": result.SchoolComplete,
			},
			Missing: []string{},
		}

		// Intrakurikuler check
		doneSubjs := sfgComplete[st.ID]
		missingSubjs := make([]string, 0)
		for _, subj := range subjects {
			if doneSubjs[subj.ID] {
				item.CompletedGrades++
			} else {
				missingSubjs = append(missingSubjs, subj.Title)
			}
		}
		item.MissingSubjects = missingSubjs
		intraOK := len(subjects) > 0 && item.CompletedGrades == len(subjects)
		item.Checks["intrakurikuler"] = intraOK
		item.Checks["grades"] = intraOK

		// Attendance & Homeroom Note
		item.Checks["attendance"] = hasAttendance[st.ID]
		item.Checks["report_note"] = hasReportNote[st.ID]

		// P5 check
		if len(p5Projects) == 0 {
			item.Checks["p5"] = true
		} else {
			doneP5 := p5Assessed[st.ID]
			missingP5 := make([]string, 0)
			for _, p := range p5Projects {
				if doneP5[p.ID] {
					item.CompletedP5Projects++
				} else {
					missingP5 = append(missingP5, p.Title)
				}
			}
			item.MissingP5Projects = missingP5
			item.Checks["p5"] = item.CompletedP5Projects == len(p5Projects)
		}

		// Promotion check (required in Semester 2)
		if semester == 2 {
			item.Checks["promotion_decision"] = hasValidPromotion[st.ID]
		} else {
			item.Checks["promotion_decision"] = true
		}

		// Populate human-readable Missing slice in deterministic order
		if !item.Checks["school_profile"] {
			item.Missing = append(item.Missing, "Profil Sekolah ("+strings.Join(result.MissingSchool, ", ")+")")
		}
		if !intraOK {
			if len(subjects) == 0 {
				item.Missing = append(item.Missing, "Belum ada mata pelajaran aktif (Teaching Assignment)")
			} else {
				item.Missing = append(item.Missing, "Nilai/Deskripsi Intrakurikuler: "+strings.Join(missingSubjs, ", "))
			}
		}
		if !item.Checks["p5"] {
			item.Missing = append(item.Missing, "Penilaian P5: "+strings.Join(item.MissingP5Projects, ", "))
		}
		if !item.Checks["attendance"] {
			item.Missing = append(item.Missing, "Absensi")
		}
		if !item.Checks["report_note"] {
			item.Missing = append(item.Missing, "Catatan Wali Kelas")
		}
		if !item.Checks["promotion_decision"] {
			if models.IsTerminalGradeLevel(gradeLevel) {
				item.Missing = append(item.Missing, "Keputusan Kelulusan")
			} else {
				item.Missing = append(item.Missing, "Keputusan Kenaikan Kelas")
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

// buildLiveKurmerSnapshotV2 compiles a complete KurmerReportSnapshotV2 from live DB tables.
func buildLiveKurmerSnapshotV2(
	db database.Database,
	school models.School,
	student models.Student,
	academicYear string,
	semester int,
	status models.ReportCardStatus,
	finalizedAt *time.Time,
) (KurmerReportSnapshotV2, error) {
	now := time.Now().UTC()
	jenjang := ""
	if school.Jenjang != nil {
		jenjang = models.NormalizeJenjang(*school.Jenjang)
	}

	studentClassID := resolveStudentClassID(db, school.ID, student.ID, academicYear, semester)
	if studentClassID == "" && student.ClassID != nil {
		studentClassID = strings.TrimSpace(*student.ClassID)
	}

	var cls models.Class
	className := "-"
	gradeLevel := 0
	fase := ""
	homeroomName := ""
	homeroomNIP := ""
	if studentClassID != "" {
		if err := db.Where("id = ? AND school_id = ?", studentClassID, school.ID).First(&cls).Error(); err == nil {
			className = cls.Name
			if cls.GradeLevel != nil {
				gradeLevel = int(*cls.GradeLevel)
			}
			if cls.Fase != nil && strings.TrimSpace(*cls.Fase) != "" {
				fase = models.NormalizeFase(*cls.Fase)
			} else if gradeLevel >= 1 && gradeLevel <= 12 {
				if derived, dErr := models.GradeLevelToFase(jenjang, gradeLevel); dErr == nil {
					fase = derived
				}
			}
			if cls.HomeroomTeacherID != nil && strings.TrimSpace(*cls.HomeroomTeacherID) != "" {
				var teacher models.User
				if err := db.Where("id = ? AND school_id = ?", strings.TrimSpace(*cls.HomeroomTeacherID), school.ID).First(&teacher).Error(); err == nil {
					if strings.TrimSpace(teacher.NamaLengkap) != "" {
						homeroomName = strings.TrimSpace(teacher.NamaLengkap)
					} else {
						homeroomName = strings.TrimSpace(teacher.Username)
					}
					homeroomNIP = normalizeNIP(teacher.NIP)
				}
			}
		}
	}

	// Intrakurikuler subjects & final grades
	subjects, _, err := resolveKurmerClassTermSubjects(db, school.ID, studentClassID, academicYear, semester)
	if err != nil {
		return KurmerReportSnapshotV2{}, err
	}
	var sfgs []models.SubjectFinalGrade
	if err := db.Model(&models.SubjectFinalGrade{}).
		Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
			school.ID, student.ID, academicYear, semester).
		Find(&sfgs).Error; err != nil {
		return KurmerReportSnapshotV2{}, err
	}
	sfgBySubject := make(map[string]models.SubjectFinalGrade, len(sfgs))
	for _, g := range sfgs {
		sfgBySubject[g.SubjectID] = g
	}

	// Include any subject_final_grade subjects even if TA was later deactivated, keeping active TAs first.
	subjectList := make([]models.Book, 0, len(subjects))
	seenSubj := make(map[string]bool, len(subjects))
	for _, b := range subjects {
		subjectList = append(subjectList, b)
		seenSubj[b.ID] = true
	}
	extraSubjectIDs := make([]string, 0)
	for _, g := range sfgs {
		if !seenSubj[g.SubjectID] {
			seenSubj[g.SubjectID] = true
			extraSubjectIDs = append(extraSubjectIDs, g.SubjectID)
		}
	}
	if len(extraSubjectIDs) > 0 {
		var extraBooks []models.Book
		if err := db.Model(&models.Book{}).Where("school_id = ? AND id IN ?", school.ID, extraSubjectIDs).Find(&extraBooks).Error; err == nil {
			for _, b := range extraBooks {
				if b.ReportVisible {
					subjectList = append(subjectList, b)
				}
			}
		}
	}
	sort.SliceStable(subjectList, func(i, j int) bool {
		gi := kurmerSubjectGroupOrder(subjectList[i].SubjectGroup)
		gj := kurmerSubjectGroupOrder(subjectList[j].SubjectGroup)
		if gi != gj {
			return gi < gj
		}
		if subjectList[i].OrderNo != subjectList[j].OrderNo {
			return subjectList[i].OrderNo < subjectList[j].OrderNo
		}
		return strings.ToLower(subjectList[i].Title) < strings.ToLower(subjectList[j].Title)
	})

	groupMap := make(map[string][]KurmerSnapshotSubjectRow)
	groupOrder := make([]string, 0, 3)
	flatRows := make([]KurmerSnapshotSubjectRow, 0, len(subjectList))
	rowNo := 1
	for _, subj := range subjectList {
		groupKey := strings.ToLower(strings.TrimSpace(subj.SubjectGroup))
		if groupKey == "" || groupKey == models.SubjectGroupLegacy {
			groupKey = models.SubjectGroupWajib
		}
		row := KurmerSnapshotSubjectRow{
			No:           rowNo,
			SubjectID:    subj.ID,
			Code:         subj.Code,
			SubjectName:  subj.Title,
			SubjectGroup: groupKey,
			OrderNo:      subj.OrderNo,
		}
		if sfg, ok := sfgBySubject[subj.ID]; ok {
			row.FinalScore = sfg.FinalScore
			if sfg.FinalScoreRounded != nil {
				row.FinalScoreRounded = *sfg.FinalScoreRounded
			}
			if sfg.Predicate != nil {
				row.Predicate = strings.TrimSpace(*sfg.Predicate)
			}
			row.FinalDescription = strings.TrimSpace(sfg.FinalDescription)
		}
		rowNo++
		flatRows = append(flatRows, row)
		if _, exists := groupMap[groupKey]; !exists {
			groupOrder = append(groupOrder, groupKey)
		}
		groupMap[groupKey] = append(groupMap[groupKey], row)
	}
	sort.SliceStable(groupOrder, func(i, j int) bool {
		return kurmerSubjectGroupOrder(groupOrder[i]) < kurmerSubjectGroupOrder(groupOrder[j])
	})
	grouped := make([]KurmerSnapshotSubjectGroup, 0, len(groupOrder))
	for _, gk := range groupOrder {
		grouped = append(grouped, KurmerSnapshotSubjectGroup{
			GroupKey:   gk,
			GroupLabel: kurmerSubjectGroupLabel(gk),
			Subjects:   groupMap[gk],
		})
	}

	// P5 projects + student's assessments
	p5Snap := make([]KurmerSnapshotP5Project, 0)
	if studentClassID != "" {
		var p5Projects []models.P5Project
		if err := db.Model(&models.P5Project{}).
			Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ?",
				school.ID, studentClassID, academicYear, semester).
			Find(&p5Projects).Error; err == nil && len(p5Projects) > 0 {
			sort.SliceStable(p5Projects, func(i, j int) bool {
				if p5Projects[i].SortOrder != p5Projects[j].SortOrder {
					return p5Projects[i].SortOrder < p5Projects[j].SortOrder
				}
				return p5Projects[i].CreatedAt.Before(p5Projects[j].CreatedAt)
			})
			projectIDs := make([]string, 0, len(p5Projects))
			for _, p := range p5Projects {
				projectIDs = append(projectIDs, p.ID)
			}
			var assessments []models.P5StudentAssessment
			_ = db.Model(&models.P5StudentAssessment{}).
				Where("school_id = ? AND project_id IN ? AND student_id = ?", school.ID, projectIDs, student.ID).
				Find(&assessments).Error
			assessByProject := make(map[string]models.P5StudentAssessment, len(assessments))
			for _, a := range assessments {
				assessByProject[a.ProjectID] = a
			}
			for _, p := range p5Projects {
				entry := KurmerSnapshotP5Project{
					ProjectID:        p.ID,
					Theme:            p.Theme,
					Title:            p.Title,
					Description:      p.Description,
					Dimensions:       decodeP5Dimensions(p.DimensionsJSON),
					DimensionRatings: []P5DimensionRating{},
				}
				if a, ok := assessByProject[p.ID]; ok {
					entry.DimensionRatings = decodeP5DimensionRatings(a.DimensionRatingsJSON)
					entry.ProcessNotes = strings.TrimSpace(a.ProcessNotes)
				}
				p5Snap = append(p5Snap, entry)
			}
		}
	}

	// Extracurriculars
	ekskulSnap := make([]KurmerSnapshotExtracurricular, 0)
	var ekskuls []models.StudentExtracurricular
	if err := db.Model(&models.StudentExtracurricular{}).
		Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
			school.ID, student.ID, academicYear, semester).
		Find(&ekskuls).Error; err == nil && len(ekskuls) > 0 {
		sort.SliceStable(ekskuls, func(i, j int) bool {
			if ekskuls[i].SortOrder != ekskuls[j].SortOrder {
				return ekskuls[i].SortOrder < ekskuls[j].SortOrder
			}
			return ekskuls[i].CreatedAt.Before(ekskuls[j].CreatedAt)
		})
		for idx, e := range ekskuls {
			ekskulSnap = append(ekskulSnap, KurmerSnapshotExtracurricular{
				No:           idx + 1,
				ActivityName: e.ActivityName,
				Predicate:    e.Predicate,
				Description:  e.Description,
			})
		}
	}

	// Attendance
	attSnap := KurmerSnapshotAttendance{}
	var att models.Attendance
	if err := db.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
		school.ID, student.ID, academicYear, semester).First(&att).Error(); err == nil {
		attSnap = KurmerSnapshotAttendance{
			SickDays:       att.SickDays,
			PermissionDays: att.PermissionDays,
			AbsentDays:     att.AbsentDays,
			PresentDays:    att.PresentDays,
		}
	}

	// Homeroom note
	homeroomNote := ""
	var note models.ReportNote
	if err := db.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
		school.ID, student.ID, academicYear, semester).First(&note).Error(); err == nil {
		homeroomNote = strings.TrimSpace(note.HomeroomComment)
	}

	// Promotion decision
	var promoSnap *KurmerSnapshotPromotion
	var promo models.StudentPromotionDecision
	if err := db.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
		school.ID, student.ID, academicYear, semester).First(&promo).Error(); err == nil {
		promoSnap = &KurmerSnapshotPromotion{
			Decision:         promo.Decision,
			DecisionLabel:    models.PromotionDecisionLabel(promo.Decision, promo.TargetGradeLevel),
			TargetGradeLevel: promo.TargetGradeLevel,
			DecisionNote:     strings.TrimSpace(promo.DecisionNote),
		}
	}

	reportPlace := firstNonEmpty(school.ReportPlace, school.Kabupaten, school.Kecamatan)
	reportDateFormatted := ""
	if strings.TrimSpace(school.ReportDate) != "" {
		reportDateFormatted = formatReportDateID(school.ReportDate)
	}

	finalizedStr := ""
	if finalizedAt != nil {
		finalizedStr = finalizedAt.UTC().Format(time.RFC3339)
	}

	return KurmerReportSnapshotV2{
		SnapshotVersion: 2,
		Status:          string(status),
		AcademicYear:    academicYear,
		Semester:        semester,
		SemesterLabel:   kurmerSemesterLabel(semester),
		GeneratedAt:     now.Format(time.RFC3339),
		FinalizedAt:     finalizedStr,
		School: KurmerSnapshotSchool{
			ID:                     school.ID,
			Name:                   school.Name,
			Jenjang:                jenjang,
			NPSN:                   school.NPSN,
			Address:                school.Address,
			Desa:                   school.Desa,
			Kecamatan:              school.Kecamatan,
			Kabupaten:              school.Kabupaten,
			Province:               school.Province,
			PostalCode:             school.PostalCode,
			Phone:                  school.Phone,
			Logo:                   school.Logo,
			ReportWatermarkEnabled: school.ReportWatermarkEnabled,
			ReportPlace:            reportPlace,
			ReportDate:             reportDateFormatted,
			PrincipalName:          strings.TrimSpace(school.PrincipalName),
			PrincipalNIP:           normalizeNIP(school.PrincipalNIP),
			HomeroomTeacherName:    homeroomName,
			HomeroomTeacherNIP:     homeroomNIP,
		},
		Student: KurmerSnapshotStudent{
			ID:         student.ID,
			Name:       studentDisplayName(student),
			NIS:        strings.TrimSpace(student.NIS),
			NISN:       strings.TrimSpace(student.NISN),
			ClassID:    studentClassID,
			ClassName:  className,
			GradeLevel: gradeLevel,
			Fase:       fase,
			ParentName: resolveReportParentName(student),
		},
		Intrakurikuler:    grouped,
		SubjectsFlat:      flatRows,
		P5Projects:        p5Snap,
		Extracurriculars:  ekskulSnap,
		Attendance:        attSnap,
		HomeroomNote:      homeroomNote,
		PromotionDecision: promoSnap,
	}, nil
}

type resolvedKurmerReport struct {
	IsKurmer         bool
	IsFinalized      bool
	SnapshotVersion  int
	SnapshotHash     string
	SnapshotVerified bool
	Report           KurmerReportSnapshotV2
}

// resolveKurmerReportForStudent enforces tenant, cbt_exam isolation, and CanAccessStudent,
// then strictly serves finalized SnapshotVersion==2 from report_cards.snapshot (zero live DB leakage),
// or dispatches to live Kurmer v2 for draft SD-SMP-SMA schools, or returns IsKurmer=false for PAUD v1.
func (r *reportRepository) resolveKurmerReportForStudent(studentID string, c *gin.Context) (resolvedKurmerReport, int, error) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return resolvedKurmerReport{}, http.StatusUnauthorized, fmt.Errorf("missing school context")
	}
	ctxDB := requestDB(r.DB, c)
	actor, actorOK := resolveActor(ctxDB, c)
	if actorOK && strings.EqualFold(strings.TrimSpace(actor.TokenScope), models.SessionTypeCBTExam) {
		return resolvedKurmerReport{}, http.StatusForbidden, fmt.Errorf("forbidden: cbt_exam session token cannot access report cards")
	}

	semester, err := parseRequiredInt(c, "semester")
	if err != nil || (semester != 1 && semester != 2) {
		return resolvedKurmerReport{}, http.StatusBadRequest, fmt.Errorf("valid semester (1 or 2) is required")
	}
	academicYear := strings.TrimSpace(c.Query("academic_year"))
	if academicYear == "" {
		return resolvedKurmerReport{}, http.StatusBadRequest, fmt.Errorf("academic_year is required")
	}

	var student models.Student
	studentQuery := ctxDB.Where("id = ?", studentID)
	if role != auth.RoleSuperAdmin {
		if schoolID == nil || strings.TrimSpace(*schoolID) == "" {
			return resolvedKurmerReport{}, http.StatusUnauthorized, fmt.Errorf("missing school context")
		}
		studentQuery = studentQuery.Where("school_id = ?", strings.TrimSpace(*schoolID))
	}
	if err := studentQuery.First(&student).Error(); err != nil {
		return resolvedKurmerReport{}, http.StatusNotFound, fmt.Errorf("student not found")
	}
	if !auth.IsSchoolOversightRole(role) && role != "" {
		if !actorOK {
			return resolvedKurmerReport{}, http.StatusUnauthorized, fmt.Errorf("missing user context")
		}
		allowed, err := CanAccessStudent(ctxDB, actor, student.ID)
		if err != nil {
			return resolvedKurmerReport{}, http.StatusInternalServerError, fmt.Errorf("failed to verify student access")
		}
		if !allowed {
			return resolvedKurmerReport{}, http.StatusNotFound, fmt.Errorf("student not found")
		}
	}

	var frozen models.ReportCard
	frozenQuery := ctxDB.Where("student_id = ? AND semester = ? AND academic_year = ? AND status = ?",
		student.ID, semester, academicYear, models.ReportCardFinalized)
	if role != auth.RoleSuperAdmin && schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		frozenQuery = frozenQuery.Where("school_id = ?", strings.TrimSpace(*schoolID))
	}
	if err := frozenQuery.First(&frozen).Error(); err == nil {
		// F3-AUD-03: Never silently fall back to live draft when a finalized row has empty snapshot bytes.
		if len(frozen.Snapshot) == 0 {
			return resolvedKurmerReport{}, http.StatusInternalServerError, fmt.Errorf("corrupted finalized report snapshot")
		}
		if frozen.SnapshotVersion == 2 {
			var snap KurmerReportSnapshotV2
			if unmarshalErr := json.Unmarshal(frozen.Snapshot, &snap); unmarshalErr != nil {
				return resolvedKurmerReport{}, http.StatusInternalServerError, fmt.Errorf("corrupted v2 report snapshot")
			}
			computedHash := fmt.Sprintf("%x", sha256.Sum256(frozen.Snapshot))
			verified := frozen.SnapshotHash != "" && strings.EqualFold(computedHash, strings.TrimSpace(frozen.SnapshotHash))
			return resolvedKurmerReport{
				IsKurmer:         true,
				IsFinalized:      true,
				SnapshotVersion:  2,
				SnapshotHash:     frozen.SnapshotHash,
				SnapshotVerified: verified,
				Report:           snap,
			}, http.StatusOK, nil
		}
		// Finalized PAUD v1 snapshot: preserve 100% untouched legacy behavior.
		computedHash := fmt.Sprintf("%x", sha256.Sum256(frozen.Snapshot))
		verified := frozen.SnapshotHash != "" && strings.EqualFold(computedHash, strings.TrimSpace(frozen.SnapshotHash))
		return resolvedKurmerReport{
			IsKurmer:         false,
			IsFinalized:      true,
			SnapshotVersion:  1,
			SnapshotHash:     frozen.SnapshotHash,
			SnapshotVerified: verified,
		}, http.StatusOK, nil
	}

	// Draft path: check if student's school is SD/SMP/SMA.
	effSchoolID := ""
	if student.SchoolID != nil && strings.TrimSpace(*student.SchoolID) != "" {
		effSchoolID = strings.TrimSpace(*student.SchoolID)
	} else if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		effSchoolID = strings.TrimSpace(*schoolID)
	}
	if effSchoolID == "" {
		return resolvedKurmerReport{IsKurmer: false}, http.StatusOK, nil
	}
	var school models.School
	if err := ctxDB.Where("id = ?", effSchoolID).First(&school).Error(); err != nil {
		return resolvedKurmerReport{IsKurmer: false}, http.StatusOK, nil
	}
	if !isKurmerSchool(school) {
		return resolvedKurmerReport{IsKurmer: false}, http.StatusOK, nil
	}

	snap, buildErr := buildLiveKurmerSnapshotV2(ctxDB, school, student, academicYear, semester, models.ReportCardDraft, nil)
	if buildErr != nil {
		return resolvedKurmerReport{}, http.StatusInternalServerError, fmt.Errorf("failed to build report card snapshot")
	}
	return resolvedKurmerReport{
		IsKurmer:         true,
		IsFinalized:      false,
		SnapshotVersion:  2,
		SnapshotHash:     "",
		SnapshotVerified: false,
		Report:           snap,
	}, http.StatusOK, nil
}

func setNoStoreReportHeaders(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Header("Pragma", "no-cache")
	c.Header("X-Content-Type-Options", "nosniff")
}

// GetStudentReportSnapshot serves GET /api/v1/reports/students/:student_id/snapshot
func (r *reportRepository) GetStudentReportSnapshot(c *gin.Context) {
	resolved, status, err := r.resolveKurmerReportForStudent(c.Param("student_id"), c)
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	if resolved.IsKurmer {
		reportStatus := string(models.ReportCardDraft)
		if resolved.IsFinalized {
			reportStatus = string(models.ReportCardFinalized)
		}
		setNoStoreReportHeaders(c)
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"status":            reportStatus,
				"snapshot_version":  2,
				"snapshot_hash":     resolved.SnapshotHash,
				"snapshot_verified": resolved.SnapshotVerified,
				"report":            resolved.Report,
			},
		})
		return
	}

	// Legacy PAUD v1 fallback so endpoint works seamlessly for all schools.
	view, vStatus, vErr := r.buildReportView(c.Param("student_id"), c)
	if vErr != nil {
		c.JSON(vStatus, gin.H{"error": vErr.Error()})
		return
	}
	reportStatus := string(models.ReportCardDraft)
	if resolved.IsFinalized {
		reportStatus = string(models.ReportCardFinalized)
	}
	setNoStoreReportHeaders(c)
	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"status":            reportStatus,
			"snapshot_version":  1,
			"snapshot_hash":     resolved.SnapshotHash,
			"snapshot_verified": resolved.SnapshotVerified,
			"report":            view,
		},
	})
}

// --- HTML Renderer for Kurikulum Merdeka SD-SMP-SMA (A4 & F4) ---

type kurmerHTMLTemplateData struct {
	KurmerReportSnapshotV2
	Paper         string
	PageSizeCSS   string
	PageWidthMM   string
	PageHeightMM  string
	ShowP5        bool
	ShowPromotion bool
	HasPrincipalNIP bool
	HasHomeroomNIP  bool
	SignDateLine    string
}

func sanitizeReportImageURL(raw string) template.URL {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if status, _ := validateSchoolLogoValue(trimmed); status != 0 {
		return ""
	}
	return template.URL(trimmed)
}

var kurmerV2HTMLTemplate = template.Must(template.New("kurmer_v2_report").Funcs(template.FuncMap{
	"upper":    strings.ToUpper,
	"trimText": strings.TrimSpace,
	"safeURL":  sanitizeReportImageURL,
	"inc":      func(i int) int { return i + 1 },
	"p5Label":  models.P5RatingLabel,
	"eqStr":    func(a, b string) bool { return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b)) },
}).Parse(`<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8"/>
  <title>Rapor {{.School.Jenjang}} - {{.Student.Name}}</title>
  <style>
    @page { size: {{.PageSizeCSS}}; margin: 12mm; }
    * { box-sizing: border-box; }
    body {
      font-family: "Times New Roman", Times, serif;
      margin: 0;
      padding: 18px;
      background: #f3f4f6;
      color: #111827;
      font-size: 11pt;
      line-height: 1.45;
    }
    .page-container {
      position: relative;
      z-index: 1;
      width: {{.PageWidthMM}};
      min-height: {{.PageHeightMM}};
      margin: 0 auto;
      background: #ffffff;
      padding: 12mm;
      box-shadow: 0 4px 20px rgba(0, 0, 0, 0.1);
    }
    @media print {
      body { background: #ffffff; padding: 0; }
      .page-container { box-shadow: none !important; margin: 0 !important; padding: 0 !important; width: 100% !important; min-height: auto !important; }
      .no-print { display: none !important; }
    }
    {{if and .School.ReportWatermarkEnabled (trimText .School.Logo)}}
    .report-logo-wm {
      position: fixed;
      top: 50%;
      left: 50%;
      transform: translate(-50%, -50%);
      width: 90mm;
      height: 90mm;
      object-fit: contain;
      opacity: 0.10;
      z-index: 0;
      pointer-events: none;
    }
    {{end}}
    .kop-header {
      display: flex;
      align-items: center;
      justify-content: center;
      position: relative;
      min-height: 64px;
      margin-bottom: 8px;
    }
    .kop-logo {
      position: absolute;
      left: 0;
      max-width: 62px;
      max-height: 62px;
      object-fit: contain;
    }
    .kop-text {
      text-align: center;
      width: 100%;
      padding: 0 68px;
    }
    .kop-text h1 {
      margin: 0;
      font-size: 12.5pt;
      font-weight: 700;
      text-transform: uppercase;
      letter-spacing: 0.3px;
    }
    .kop-text h2 {
      margin: 2px 0 0 0;
      font-size: 14pt;
      font-weight: 800;
      text-transform: uppercase;
      color: #0f172a;
    }
    .kop-text p {
      margin: 2px 0 0 0;
      font-size: 9.5pt;
      color: #334155;
    }
    .kop-divider {
      border-top: 2.5px solid #0f172a;
      border-bottom: 1px solid #0f172a;
      height: 4px;
      margin: 8px 0 12px 0;
    }
    .biodata-table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 14px;
      font-size: 10.5pt;
    }
    .biodata-table td {
      padding: 2.5px 4px;
      vertical-align: top;
    }
    .section-heading {
      font-size: 11pt;
      font-weight: 700;
      text-transform: uppercase;
      margin: 14px 0 6px 0;
      color: #0f172a;
      break-after: avoid;
      page-break-after: avoid;
    }
    table.rapor-table {
      width: 100%;
      border-collapse: collapse;
      margin-bottom: 12px;
      font-size: 10pt;
    }
    table.rapor-table thead {
      display: table-header-group;
    }
    table.rapor-table tr,
    .subject-row,
    .p5-block,
    .decision-box,
    .signature-block {
      break-inside: avoid;
      page-break-inside: avoid;
    }
    table.rapor-table th,
    table.rapor-table td {
      border: 1px solid #334155;
      padding: 5px 7px;
      vertical-align: top;
    }
    table.rapor-table th {
      background: #f1f5f9;
      font-weight: 700;
      text-align: center;
    }
    .group-row td {
      background: #e2e8f0;
      font-weight: 700;
      text-transform: uppercase;
      font-size: 9.5pt;
    }
    .col-no { width: 34px; text-align: center; }
    .col-mapel { width: 28%; }
    .col-nilai { width: 64px; text-align: center; font-weight: 700; font-variant-numeric: tabular-nums; }
    .col-desc { text-align: justify; }
    .p5-block {
      border: 1px solid #334155;
      margin-bottom: 10px;
      padding: 8px 10px;
    }
    .p5-title {
      font-weight: 700;
      font-size: 10.5pt;
      margin-bottom: 3px;
    }
    .p5-theme {
      font-size: 9.5pt;
      color: #334155;
      margin-bottom: 4px;
    }
    .p5-notes {
      font-size: 9.5pt;
      margin-top: 6px;
      font-style: italic;
    }
    .note-box {
      border: 1px solid #334155;
      padding: 8px 10px;
      min-height: 44px;
      margin-bottom: 12px;
      text-align: justify;
    }
    .decision-box {
      border: 1.5px solid #0f172a;
      background: #f8fafc;
      padding: 8px 12px;
      margin-bottom: 14px;
    }
    .decision-title {
      font-weight: 700;
      text-transform: uppercase;
      font-size: 10pt;
      margin-bottom: 4px;
    }
    .signature-block {
      margin-top: 22px;
      font-size: 10.5pt;
    }
    .sig-grid {
      width: 100%;
      border-collapse: collapse;
      text-align: center;
    }
    .sig-grid td {
      width: 33.33%;
      vertical-align: top;
      padding: 0 8px;
    }
    .sig-space {
      height: 54px;
    }
    .sig-name {
      font-weight: 700;
      text-decoration: underline;
      margin: 0;
    }
    .sig-nip {
      font-size: 9.5pt;
      margin: 2px 0 0 0;
      color: #1e293b;
    }
    .no-print {
      position: fixed;
      bottom: 20px;
      right: 20px;
      background: #0f172a;
      color: #ffffff;
      border: none;
      border-radius: 8px;
      padding: 10px 18px;
      font-size: 13px;
      font-weight: 700;
      cursor: pointer;
      z-index: 999;
    }
  </style>
</head>
<body data-paper="{{.Paper}}">
  {{if and .School.ReportWatermarkEnabled (safeURL .School.Logo)}}<img src="{{safeURL .School.Logo}}" class="report-logo-wm" alt="">{{end}}
  <div class="page-container">
    <div class="kop-header">
      {{if safeURL .School.Logo}}<img src="{{safeURL .School.Logo}}" class="kop-logo" alt="Logo Sekolah">{{end}}
      <div class="kop-text">
        <h1>LAPORAN HASIL BELAJAR (RAPOR)</h1>
        <h2>{{upper .School.Name}}</h2>
        <p>{{.School.Address}}{{if trimText .School.NPSN}} | NPSN: {{.School.NPSN}}{{end}}</p>
      </div>
    </div>
    <div class="kop-divider"></div>

    <table class="biodata-table">
      <tr>
        <td style="width:18%;">Nama Peserta Didik</td>
        <td style="width:2%;">:</td>
        <td style="width:36%;"><strong>{{.Student.Name}}</strong></td>
        <td style="width:16%;">Kelas</td>
        <td style="width:2%;">:</td>
        <td style="width:26%;"><strong>{{.Student.ClassName}}</strong></td>
      </tr>
      <tr>
        <td>NIS / NISN</td>
        <td>:</td>
        <td>{{if trimText .Student.NIS}}{{.Student.NIS}}{{else}}-{{end}} / {{if trimText .Student.NISN}}{{.Student.NISN}}{{else}}-{{end}}</td>
        <td>Fase</td>
        <td>:</td>
        <td>{{if trimText .Student.Fase}}Fase {{.Student.Fase}}{{else}}-{{end}}</td>
      </tr>
      <tr>
        <td>Sekolah</td>
        <td>:</td>
        <td>{{.School.Name}}</td>
        <td>Semester</td>
        <td>:</td>
        <td>{{.SemesterLabel}}</td>
      </tr>
      <tr>
        <td>Alamat</td>
        <td>:</td>
        <td>{{.School.Address}}</td>
        <td>Tahun Pelajaran</td>
        <td>:</td>
        <td><strong>{{.AcademicYear}}</strong></td>
      </tr>
    </table>

    <div class="section-heading">A. Nilai Intrakurikuler</div>
    <table class="rapor-table">
      <thead>
        <tr>
          <th class="col-no">No</th>
          <th class="col-mapel">Mata Pelajaran</th>
          <th class="col-nilai">Nilai Akhir</th>
          <th>Capaian Kompetensi</th>
        </tr>
      </thead>
      <tbody>
        {{range .Intrakurikuler}}
        <tr class="group-row">
          <td colspan="4">{{.GroupLabel}}</td>
        </tr>
        {{range .Subjects}}
        <tr class="subject-row">
          <td class="col-no">{{.No}}</td>
          <td class="col-mapel">{{.SubjectName}}</td>
          <td class="col-nilai">{{.FinalScoreRounded}}</td>
          <td class="col-desc">{{.FinalDescription}}</td>
        </tr>
        {{end}}
        {{end}}
      </tbody>
    </table>

    {{if .ShowP5}}
    <div class="section-heading">B. Projek Penguatan Profil Pelajar Pancasila (P5)</div>
    {{range $idx, $p := .P5Projects}}
    <div class="p5-block">
      <div class="p5-title">{{inc $idx}}. {{$p.Title}}</div>
      <div class="p5-theme">Tema: {{$p.Theme}}{{if trimText $p.Description}} &mdash; {{$p.Description}}{{end}}</div>
      {{if gt (len $p.DimensionRatings) 0}}
      <table class="rapor-table" style="margin-bottom:4px;">
        <thead>
          <tr>
            <th style="width:36%;">Dimensi / Sub-Elemen</th>
            <th style="width:16%;">BB</th>
            <th style="width:16%;">MB</th>
            <th style="width:16%;">BSH</th>
            <th style="width:16%;">SAB</th>
          </tr>
        </thead>
        <tbody>
          {{range $p.DimensionRatings}}
          <tr>
            <td><strong>{{.Dimension}}</strong>{{if trimText .SubElement}}<br/><span style="font-size:9pt;">{{.SubElement}}</span>{{end}}</td>
            <td style="text-align:center;">{{if eqStr .Rating "BB"}}&#10003;{{end}}</td>
            <td style="text-align:center;">{{if eqStr .Rating "MB"}}&#10003;{{end}}</td>
            <td style="text-align:center;">{{if eqStr .Rating "BSH"}}&#10003;{{end}}</td>
            <td style="text-align:center;">{{if eqStr .Rating "SAB"}}&#10003;{{end}}</td>
          </tr>
          {{end}}
        </tbody>
      </table>
      {{end}}
      {{if trimText $p.ProcessNotes}}<div class="p5-notes">Catatan Proses: {{$p.ProcessNotes}}</div>{{end}}
    </div>
    {{end}}
    {{end}}

    <div class="section-heading">{{if .ShowP5}}C{{else}}B{{end}}. Ekstrakurikuler</div>
    <table class="rapor-table">
      <thead>
        <tr>
          <th class="col-no">No</th>
          <th style="width:30%;">Kegiatan Ekstrakurikuler</th>
          <th style="width:18%;">Predikat</th>
          <th>Keterangan</th>
        </tr>
      </thead>
      <tbody>
        {{if gt (len .Extracurriculars) 0}}
        {{range .Extracurriculars}}
        <tr>
          <td class="col-no">{{.No}}</td>
          <td>{{.ActivityName}}</td>
          <td style="text-align:center;">{{.Predicate}}</td>
          <td>{{.Description}}</td>
        </tr>
        {{end}}
        {{else}}
        <tr>
          <td class="col-no">-</td>
          <td>-</td>
          <td style="text-align:center;">-</td>
          <td>-</td>
        </tr>
        {{end}}
      </tbody>
    </table>

    <div class="section-heading">{{if .ShowP5}}D{{else}}C{{end}}. Ketidakhadiran</div>
    <table class="rapor-table" style="width:55%;">
      <tbody>
        <tr>
          <td style="width:65%;">Sakit</td>
          <td style="text-align:center;">{{.Attendance.SickDays}} hari</td>
        </tr>
        <tr>
          <td>Izin</td>
          <td style="text-align:center;">{{.Attendance.PermissionDays}} hari</td>
        </tr>
        <tr>
          <td>Tanpa Keterangan</td>
          <td style="text-align:center;">{{.Attendance.AbsentDays}} hari</td>
        </tr>
      </tbody>
    </table>

    <div class="section-heading">{{if .ShowP5}}E{{else}}D{{end}}. Catatan Wali Kelas</div>
    <div class="note-box">{{if trimText .HomeroomNote}}{{.HomeroomNote}}{{else}}-{{end}}</div>

    {{if .ShowPromotion}}
    <div class="decision-box">
      <div class="decision-title">Keputusan</div>
      <div>Berdasarkan pencapaian seluruh kompetensi, peserta didik dinyatakan: <strong>{{.PromotionDecision.DecisionLabel}}</strong></div>
      {{if trimText .PromotionDecision.DecisionNote}}<div style="margin-top:4px;">Catatan: {{.PromotionDecision.DecisionNote}}</div>{{end}}
    </div>
    {{end}}

    <div class="signature-block">
      <table class="sig-grid">
        <tr>
          <td>
            <p style="margin:0;">Mengetahui,</p>
            <p style="margin:0;">Orang Tua/Wali</p>
            <div class="sig-space"></div>
            <p class="sig-name">{{if trimText .Student.ParentName}}{{.Student.ParentName}}{{else}}_________________________{{end}}</p>
          </td>
          <td>
            <p style="margin:0;">{{if trimText .SignDateLine}}{{.SignDateLine}}{{else}}&nbsp;{{end}}</p>
            <p style="margin:0;">Wali Kelas</p>
            <div class="sig-space"></div>
            <p class="sig-name">{{if trimText .School.HomeroomTeacherName}}{{.School.HomeroomTeacherName}}{{else}}_________________________{{end}}</p>
            {{if .HasHomeroomNIP}}<p class="sig-nip">NIP. {{.School.HomeroomTeacherNIP}}</p>{{end}}
          </td>
          <td>
            <p style="margin:0;">Mengetahui,</p>
            <p style="margin:0;">Kepala Sekolah</p>
            <div class="sig-space"></div>
            <p class="sig-name">{{if trimText .School.PrincipalName}}{{.School.PrincipalName}}{{else}}_________________________{{end}}</p>
            {{if .HasPrincipalNIP}}<p class="sig-nip">NIP. {{.School.PrincipalNIP}}</p>{{end}}
          </td>
        </tr>
      </table>
    </div>
  </div>
  <button class="no-print" onclick="window.print()">Cetak / Simpan PDF</button>
</body>
</html>`))

func renderKurmerV2HTML(snap KurmerReportSnapshotV2, paper string) (string, error) {
	pageSizeCSS := "A4 portrait"
	pageWidthMM := "210mm"
	pageHeightMM := "297mm"
	if paper == ReportPaperF4 {
		pageSizeCSS = "215mm 330mm"
		pageWidthMM = "215mm"
		pageHeightMM = "330mm"
	}

	signDateLine := ""
	place := strings.TrimSpace(snap.School.ReportPlace)
	dateStr := strings.TrimSpace(snap.School.ReportDate)
	if place != "" && dateStr != "" {
		signDateLine = place + ", " + dateStr
	} else if dateStr != "" {
		signDateLine = dateStr
	} else if place != "" {
		signDateLine = place
	}

	data := kurmerHTMLTemplateData{
		KurmerReportSnapshotV2: snap,
		Paper:                  paper,
		PageSizeCSS:            pageSizeCSS,
		PageWidthMM:            pageWidthMM,
		PageHeightMM:           pageHeightMM,
		ShowP5:                 len(snap.P5Projects) > 0,
		ShowPromotion:          snap.PromotionDecision != nil,
		HasPrincipalNIP:        normalizeNIP(snap.School.PrincipalNIP) != "",
		HasHomeroomNIP:         normalizeNIP(snap.School.HomeroomTeacherNIP) != "",
		SignDateLine:           signDateLine,
	}

	var buf bytes.Buffer
	if err := kurmerV2HTMLTemplate.Execute(&buf, data); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// --- gofpdf Renderer for Kurikulum Merdeka SD-SMP-SMA (A4 210x297mm & F4 215x330mm) ---

func renderKurmerV2PDF(pdf *gofpdf.Fpdf, snap KurmerReportSnapshotV2, paper string) {
	marginX := 12.0
	marginTop := 12.0
	marginBottom := 14.0
	pdf.SetMargins(marginX, marginTop, marginX)
	pdf.SetAutoPageBreak(false, marginBottom)

	pageW, pageH := pdf.GetPageSize()
	contentW := pageW - 2*marginX
	pageLimit := pageH - marginBottom

	addPage := func() {
		pdf.AddPage()
		drawReportPageLogoWatermark(pdf, snap.School.Logo, snap.School.ReportWatermarkEnabled)
		pdf.SetXY(marginX, marginTop)
		pdf.SetTextColor(17, 24, 39)
		pdf.SetDrawColor(51, 65, 85)
	}

	ensureSpace := func(needed float64) bool {
		if pdf.GetY()+needed > pageLimit {
			addPage()
			return true
		}
		return false
	}

	addPage()

	// 1. Kop Sekolah
	headerY := pdf.GetY()
	if strings.TrimSpace(snap.School.Logo) != "" {
		embedBase64PDFImage(pdf, snap.School.Logo, marginX, headerY, 18, 18)
	}
	pdf.SetXY(marginX, headerY)
	pdf.SetFont("Arial", "B", 11)
	pdf.CellFormat(contentW, 5.5, sanitizePDFText("LAPORAN HASIL BELAJAR (RAPOR)"), "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "B", 13)
	pdf.CellFormat(contentW, 6.5, sanitizePDFText(strings.ToUpper(snap.School.Name)), "", 1, "C", false, 0, "")
	pdf.SetFont("Arial", "", 8.5)
	addrLine := strings.TrimSpace(snap.School.Address)
	if strings.TrimSpace(snap.School.NPSN) != "" {
		if addrLine != "" {
			addrLine += " | NPSN: " + strings.TrimSpace(snap.School.NPSN)
		} else {
			addrLine = "NPSN: " + strings.TrimSpace(snap.School.NPSN)
		}
	}
	pdf.CellFormat(contentW, 4.5, sanitizePDFText(addrLine), "", 1, "C", false, 0, "")
	if pdf.GetY() < headerY+19 {
		pdf.SetY(headerY + 19)
	}
	lineY := pdf.GetY() + 1.5
	pdf.SetLineWidth(0.7)
	pdf.Line(marginX, lineY, pageW-marginX, lineY)
	pdf.SetLineWidth(0.25)
	pdf.Line(marginX, lineY+1.2, pageW-marginX, lineY+1.2)
	pdf.SetY(lineY + 4)

	// 2. Student Biodata
	pdf.SetFont("Arial", "", 9.5)
	leftColW := contentW * 0.56
	rightColW := contentW - leftColW
	drawBioRow := func(lLabel, lVal, rLabel, rVal string, boldVal bool) {
		y := pdf.GetY()
		pdf.SetXY(marginX, y)
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(32, 5, sanitizePDFText(lLabel), "", 0, "L", false, 0, "")
		pdf.CellFormat(3, 5, ":", "", 0, "C", false, 0, "")
		if boldVal {
			pdf.SetFont("Arial", "B", 9)
		}
		pdf.CellFormat(leftColW-35, 5, sanitizePDFText(lVal), "", 0, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		pdf.CellFormat(28, 5, sanitizePDFText(rLabel), "", 0, "L", false, 0, "")
		pdf.CellFormat(3, 5, ":", "", 0, "C", false, 0, "")
		if boldVal {
			pdf.SetFont("Arial", "B", 9)
		}
		pdf.CellFormat(rightColW-31, 5, sanitizePDFText(rVal), "", 1, "L", false, 0, "")
	}
	nisPair := firstNonEmpty(snap.Student.NIS, "-") + " / " + firstNonEmpty(snap.Student.NISN, "-")
	faseStr := "-"
	if strings.TrimSpace(snap.Student.Fase) != "" {
		faseStr = "Fase " + strings.TrimSpace(snap.Student.Fase)
	}
	drawBioRow("Nama Peserta Didik", snap.Student.Name, "Kelas", snap.Student.ClassName, true)
	drawBioRow("NIS / NISN", nisPair, "Fase", faseStr, false)
	drawBioRow("Sekolah", snap.School.Name, "Semester", snap.SemesterLabel, false)
	drawBioRow("Alamat", snap.School.Address, "Tahun Pelajaran", snap.AcademicYear, false)
	pdf.Ln(3)

	// 3. Section A: Nilai Intrakurikuler
	colNoW := 10.0
	colMapelW := contentW * 0.28
	colNilaiW := 18.0
	colDescW := contentW - colNoW - colMapelW - colNilaiW

	drawIntraHeader := func() {
		pdf.SetFont("Arial", "B", 9)
		pdf.SetFillColor(241, 245, 249)
		y := pdf.GetY()
		x := marginX
		pdf.SetXY(x, y)
		pdf.CellFormat(colNoW, 7, "No", "1", 0, "C", true, 0, "")
		pdf.CellFormat(colMapelW, 7, "Mata Pelajaran", "1", 0, "C", true, 0, "")
		pdf.CellFormat(colNilaiW, 7, "Nilai Akhir", "1", 0, "C", true, 0, "")
		pdf.CellFormat(colDescW, 7, "Capaian Kompetensi", "1", 1, "C", true, 0, "")
	}

	ensureSpace(20)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(contentW, 6, "A. NILAI INTRAKURIKULER", "", 1, "L", false, 0, "")
	drawIntraHeader()

	const lineH = 4.4
	for _, grp := range snap.Intrakurikuler {
		// Group header row
		if ensureSpace(16) {
			drawIntraHeader()
		}
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetFillColor(226, 232, 240)
		pdf.CellFormat(contentW, 6, sanitizePDFText(strings.ToUpper(grp.GroupLabel)), "1", 1, "L", true, 0, "")

		for _, row := range grp.Subjects {
			// Measure exact wrapped row height BEFORE drawing so rows never split across pages!
			pdf.SetFont("Arial", "", 8.5)
			mapelLines := pdfSplitLines(pdf, sanitizePDFText(row.SubjectName), colMapelW-3)
			descLines := pdfSplitLines(pdf, sanitizePDFText(row.FinalDescription), colDescW-3)
			maxLines := len(mapelLines)
			if len(descLines) > maxLines {
				maxLines = len(descLines)
			}
			if maxLines < 1 {
				maxLines = 1
			}
			rowH := float64(maxLines)*lineH + 3.0
			if rowH < 8.0 {
				rowH = 8.0
			}
			if ensureSpace(rowH) {
				drawIntraHeader()
			}
			y := pdf.GetY()
			x := marginX
			pdf.SetFont("Arial", "", 8.5)
			drawPDFTableCell(pdf, x, y, colNoW, rowH, []string{strconv.Itoa(row.No)}, lineH, "C", false, "1")
			drawPDFTableCell(pdf, x+colNoW, y, colMapelW, rowH, mapelLines, lineH, "L", false, "1")
			drawPDFTableCell(pdf, x+colNoW+colMapelW, y, colNilaiW, rowH, []string{strconv.Itoa(row.FinalScoreRounded)}, lineH, "C", true, "1")
			drawPDFTableCell(pdf, x+colNoW+colMapelW+colNilaiW, y, colDescW, rowH, descLines, lineH, "L", false, "1")
			pdf.SetXY(marginX, y+rowH)
		}
	}
	pdf.Ln(3)

	// 4. Section B: P5 (if present)
	nextSectionLetter := 'B'
	if len(snap.P5Projects) > 0 {
		ensureSpace(16)
		pdf.SetFont("Arial", "B", 10)
		pdf.CellFormat(contentW, 6, "B. PROJEK PENGUATAN PROFIL PELAJAR PANCASILA (P5)", "", 1, "L", false, 0, "")
		nextSectionLetter = 'C'

		for idx, p := range snap.P5Projects {
			// Measure full P5 block height to prevent splitting a P5 block across pages
			pdf.SetFont("Arial", "", 8.5)
			descLines := []string{}
			if strings.TrimSpace(p.Description) != "" {
				descLines = pdfSplitLines(pdf, sanitizePDFText("Tema: "+p.Theme+" - "+p.Description), contentW-4)
			} else {
				descLines = pdfSplitLines(pdf, sanitizePDFText("Tema: "+p.Theme), contentW-4)
			}
			notesLines := []string{}
			if strings.TrimSpace(p.ProcessNotes) != "" {
				notesLines = pdfSplitLines(pdf, sanitizePDFText("Catatan Proses: "+p.ProcessNotes), contentW-4)
			}
			blockH := 7.0 + float64(len(descLines))*4.2 + float64(len(p.DimensionRatings))*6.5 + 8.0 + float64(len(notesLines))*4.2 + 4.0
			if blockH < pageLimit-marginTop {
				ensureSpace(blockH)
			} else {
				ensureSpace(24)
			}

			pdf.SetFont("Arial", "B", 9)
			pdf.SetFillColor(248, 250, 252)
			pdf.CellFormat(contentW, 6, sanitizePDFText(fmt.Sprintf("%d. %s", idx+1, p.Title)), "1", 1, "L", true, 0, "")
			pdf.SetFont("Arial", "", 8.5)
			for _, dl := range descLines {
				pdf.CellFormat(contentW, 4.4, dl, "LR", 1, "L", false, 0, "")
			}
			if len(p.DimensionRatings) > 0 {
				dimW := contentW * 0.56
				rateW := (contentW - dimW) / 4.0
				pdf.SetFont("Arial", "B", 8)
				pdf.SetFillColor(241, 245, 249)
				pdf.CellFormat(dimW, 5.5, "Dimensi / Sub-Elemen", "1", 0, "C", true, 0, "")
				pdf.CellFormat(rateW, 5.5, "BB", "1", 0, "C", true, 0, "")
				pdf.CellFormat(rateW, 5.5, "MB", "1", 0, "C", true, 0, "")
				pdf.CellFormat(rateW, 5.5, "BSH", "1", 0, "C", true, 0, "")
				pdf.CellFormat(rateW, 5.5, "SAB", "1", 1, "C", true, 0, "")

				for _, rt := range p.DimensionRatings {
					label := rt.Dimension
					if strings.TrimSpace(rt.SubElement) != "" {
						label += " (" + strings.TrimSpace(rt.SubElement) + ")"
					}
					pdf.SetFont("Arial", "", 8)
					dLines := pdfSplitLines(pdf, sanitizePDFText(label), dimW-3)
					rH := float64(len(dLines))*4.0 + 2.5
					if rH < 6.0 {
						rH = 6.0
					}
					ensureSpace(rH)
					ry := pdf.GetY()
					drawPDFTableCell(pdf, marginX, ry, dimW, rH, dLines, 4.0, "L", false, "1")
					drawPDFCheckmarkCell(pdf, marginX+dimW, ry, rateW, rH, strings.EqualFold(rt.Rating, models.P5RatingBB))
					drawPDFCheckmarkCell(pdf, marginX+dimW+rateW, ry, rateW, rH, strings.EqualFold(rt.Rating, models.P5RatingMB))
					drawPDFCheckmarkCell(pdf, marginX+dimW+2*rateW, ry, rateW, rH, strings.EqualFold(rt.Rating, models.P5RatingBSH))
					drawPDFCheckmarkCell(pdf, marginX+dimW+3*rateW, ry, rateW, rH, strings.EqualFold(rt.Rating, models.P5RatingSAB))
					pdf.SetXY(marginX, ry+rH)
				}
			}
			if len(notesLines) > 0 {
				pdf.SetFont("Arial", "I", 8)
				for i, nl := range notesLines {
					border := "LR"
					if i == len(notesLines)-1 {
						border = "LRB"
					}
					pdf.CellFormat(contentW, 4.4, nl, border, 1, "L", false, 0, "")
				}
			} else {
				pdf.Line(marginX, pdf.GetY(), marginX+contentW, pdf.GetY())
			}
			pdf.Ln(2.5)
		}
	}

	// 5. Extracurriculars
	ekNoW := 10.0
	ekActW := contentW * 0.30
	ekPredW := 28.0
	ekDescW := contentW - ekNoW - ekActW - ekPredW

	drawEkskulHeader := func() {
		pdf.SetFont("Arial", "B", 8.5)
		pdf.SetFillColor(241, 245, 249)
		pdf.CellFormat(ekNoW, 6.5, "No", "1", 0, "C", true, 0, "")
		pdf.CellFormat(ekActW, 6.5, "Kegiatan Ekstrakurikuler", "1", 0, "C", true, 0, "")
		pdf.CellFormat(ekPredW, 6.5, "Predikat", "1", 0, "C", true, 0, "")
		pdf.CellFormat(ekDescW, 6.5, "Keterangan", "1", 1, "C", true, 0, "")
	}

	ensureSpace(20)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(contentW, 6, fmt.Sprintf("%c. EKSTRAKURIKULER", nextSectionLetter), "", 1, "L", false, 0, "")
	nextSectionLetter++
	drawEkskulHeader()

	if len(snap.Extracurriculars) == 0 {
		pdf.SetFont("Arial", "", 8.5)
		pdf.CellFormat(ekNoW, 6.5, "-", "1", 0, "C", false, 0, "")
		pdf.CellFormat(ekActW, 6.5, "-", "1", 0, "L", false, 0, "")
		pdf.CellFormat(ekPredW, 6.5, "-", "1", 0, "C", false, 0, "")
		pdf.CellFormat(ekDescW, 6.5, "-", "1", 1, "L", false, 0, "")
	} else {
		for _, ek := range snap.Extracurriculars {
			pdf.SetFont("Arial", "", 8.5)
			actLines := pdfSplitLines(pdf, sanitizePDFText(ek.ActivityName), ekActW-3)
			descLines := pdfSplitLines(pdf, sanitizePDFText(ek.Description), ekDescW-3)
			ml := len(actLines)
			if len(descLines) > ml {
				ml = len(descLines)
			}
			if ml < 1 {
				ml = 1
			}
			rH := float64(ml)*4.2 + 2.5
			if rH < 6.5 {
				rH = 6.5
			}
			if ensureSpace(rH) {
				drawEkskulHeader()
			}
			y := pdf.GetY()
			drawPDFTableCell(pdf, marginX, y, ekNoW, rH, []string{strconv.Itoa(ek.No)}, 4.2, "C", false, "1")
			drawPDFTableCell(pdf, marginX+ekNoW, y, ekActW, rH, actLines, 4.2, "L", false, "1")
			drawPDFTableCell(pdf, marginX+ekNoW+ekActW, y, ekPredW, rH, []string{sanitizePDFText(ek.Predicate)}, 4.2, "C", false, "1")
			drawPDFTableCell(pdf, marginX+ekNoW+ekActW+ekPredW, y, ekDescW, rH, descLines, 4.2, "L", false, "1")
			pdf.SetXY(marginX, y+rH)
		}
	}
	pdf.Ln(3)

	// 6. Ketidakhadiran
	ensureSpace(26)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(contentW, 6, fmt.Sprintf("%c. KETIDAKHADIRAN", nextSectionLetter), "", 1, "L", false, 0, "")
	nextSectionLetter++
	attW := contentW * 0.50
	pdf.SetFont("Arial", "", 8.5)
	pdf.CellFormat(attW*0.65, 6, "Sakit", "1", 0, "L", false, 0, "")
	pdf.CellFormat(attW*0.35, 6, fmt.Sprintf("%d hari", snap.Attendance.SickDays), "1", 1, "C", false, 0, "")
	pdf.CellFormat(attW*0.65, 6, "Izin", "1", 0, "L", false, 0, "")
	pdf.CellFormat(attW*0.35, 6, fmt.Sprintf("%d hari", snap.Attendance.PermissionDays), "1", 1, "C", false, 0, "")
	pdf.CellFormat(attW*0.65, 6, "Tanpa Keterangan", "1", 0, "L", false, 0, "")
	pdf.CellFormat(attW*0.35, 6, fmt.Sprintf("%d hari", snap.Attendance.AbsentDays), "1", 1, "C", false, 0, "")
	pdf.Ln(3)

	// 7. Catatan Wali Kelas
	noteText := firstNonEmpty(strings.TrimSpace(snap.HomeroomNote), "-")
	pdf.SetFont("Arial", "", 9)
	noteLines := pdfSplitLines(pdf, sanitizePDFText(noteText), contentW-4)
	noteBoxH := float64(len(noteLines))*4.6 + 4.0
	if noteBoxH < 12.0 {
		noteBoxH = 12.0
	}
	ensureSpace(noteBoxH + 8)
	pdf.SetFont("Arial", "B", 10)
	pdf.CellFormat(contentW, 6, fmt.Sprintf("%c. CATATAN WALI KELAS", nextSectionLetter), "", 1, "L", false, 0, "")
	noteY := pdf.GetY()
	pdf.SetFont("Arial", "", 9)
	drawPDFTableCell(pdf, marginX, noteY, contentW, noteBoxH, noteLines, 4.6, "L", false, "1")
	pdf.SetXY(marginX, noteY+noteBoxH+3)

	// 8. Keputusan Kenaikan Kelas / Kelulusan
	if snap.PromotionDecision != nil {
		promoLines := pdfSplitLines(pdf, sanitizePDFText("Berdasarkan pencapaian seluruh kompetensi, peserta didik dinyatakan: "+snap.PromotionDecision.DecisionLabel), contentW-6)
		if strings.TrimSpace(snap.PromotionDecision.DecisionNote) != "" {
			promoLines = append(promoLines, pdfSplitLines(pdf, sanitizePDFText("Catatan: "+snap.PromotionDecision.DecisionNote), contentW-6)...)
		}
		promoH := 7.0 + float64(len(promoLines))*4.6 + 3.0
		ensureSpace(promoH + 4)
		py := pdf.GetY()
		pdf.SetFillColor(248, 250, 252)
		pdf.Rect(marginX, py, contentW, promoH, "DF")
		pdf.SetXY(marginX+3, py+2)
		pdf.SetFont("Arial", "B", 9)
		pdf.CellFormat(contentW-6, 5, "KEPUTUSAN", "", 1, "L", false, 0, "")
		pdf.SetFont("Arial", "", 9)
		for _, pl := range promoLines {
			pdf.SetX(marginX + 3)
			pdf.CellFormat(contentW-6, 4.6, pl, "", 1, "L", false, 0, "")
		}
		pdf.SetXY(marginX, py+promoH+4)
	}

	// 9. 3-Column Signature Block (NEVER split across pages!)
	const sigBlockH = 44.0
	ensureSpace(sigBlockH)

	sigY := pdf.GetY() + 2
	colW := contentW / 3.0
	place := strings.TrimSpace(snap.School.ReportPlace)
	dateStr := strings.TrimSpace(snap.School.ReportDate)
	dateLine := ""
	if place != "" && dateStr != "" {
		dateLine = place + ", " + dateStr
	} else if dateStr != "" {
		dateLine = dateStr
	} else if place != "" {
		dateLine = place
	}

	// Row 1: Top labels
	pdf.SetFont("Arial", "", 9)
	pdf.SetXY(marginX, sigY)
	pdf.CellFormat(colW, 4.5, "Mengetahui,", "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.5, sanitizePDFText(dateLine), "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.5, "Mengetahui,", "", 1, "C", false, 0, "")

	pdf.SetX(marginX)
	pdf.CellFormat(colW, 4.5, "Orang Tua/Wali", "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.5, "Wali Kelas", "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.5, "Kepala Sekolah", "", 1, "C", false, 0, "")

	// Signature space
	nameY := sigY + 26.0
	pdf.SetFont("Arial", "BU", 9)
	pdf.SetXY(marginX, nameY)
	parentName := firstNonEmpty(strings.TrimSpace(snap.Student.ParentName), "_________________________")
	waliName := firstNonEmpty(strings.TrimSpace(snap.School.HomeroomTeacherName), "_________________________")
	principalName := firstNonEmpty(strings.TrimSpace(snap.School.PrincipalName), "_________________________")
	pdf.CellFormat(colW, 4.8, sanitizePDFText(parentName), "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.8, sanitizePDFText(waliName), "", 0, "C", false, 0, "")
	pdf.CellFormat(colW, 4.8, sanitizePDFText(principalName), "", 1, "C", false, 0, "")

	// Conditional NIP lines (NEVER render "NIP. -" or "NIP. ")
	waliNIP := normalizeNIP(snap.School.HomeroomTeacherNIP)
	principalNIP := normalizeNIP(snap.School.PrincipalNIP)
	if waliNIP != "" || principalNIP != "" {
		pdf.SetFont("Arial", "", 8.5)
		pdf.SetX(marginX)
		pdf.CellFormat(colW, 4.4, "", "", 0, "C", false, 0, "")
		if waliNIP != "" {
			pdf.CellFormat(colW, 4.4, sanitizePDFText("NIP. "+waliNIP), "", 0, "C", false, 0, "")
		} else {
			pdf.CellFormat(colW, 4.4, "", "", 0, "C", false, 0, "")
		}
		if principalNIP != "" {
			pdf.CellFormat(colW, 4.4, sanitizePDFText("NIP. "+principalNIP), "", 1, "C", false, 0, "")
		} else {
			pdf.CellFormat(colW, 4.4, "", "", 1, "C", false, 0, "")
		}
	}
}
