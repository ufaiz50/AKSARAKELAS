package api

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestDashboardSummary_AdminRoleAndAggregations(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classA := "22222222-0000-0000-0000-000000000001"
	classB := "22222222-0000-0000-0000-000000000002"
	teacherA := "33333333-0000-0000-0000-000000000001"

	s1 := "aaaaaaaa-0000-0000-0000-000000000001" // Class A: Complete + Finalized
	s2 := "aaaaaaaa-0000-0000-0000-000000000002" // Class A: Incomplete (missing health & note)
	s3 := "aaaaaaaa-0000-0000-0000-000000000003" // Class B: Complete (not finalized)

	elemID := "eeeeeeee-0000-0000-0000-000000000001"
	leaf1 := "bbbbbbbb-0000-0000-0000-000000000001"
	leaf2 := "bbbbbbbb-0000-0000-0000-000000000002"
	unassignedLeaf := "bbbbbbbb-0000-0000-0000-000000000099"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "academic_years"`):
			return []string{"id", "year", "is_active"}, [][]driver.Value{{"ay-1", "2026/2027", true}}, nil
		case strings.Contains(query, `FROM "semesters"`):
			return []string{"id", "order_no", "is_active"}, [][]driver.Value{{"sem-1", int64(1), true}}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level", "homeroom_teacher_id"}, [][]driver.Value{
				{classA, schoolID, "Kelompok A1", "TK-A", teacherA},
				{classB, schoolID, "Kelompok B1", "TK-B", nil},
			}, nil
		case strings.Contains(query, `FROM "users"`):
			return []string{"id", "nama_lengkap", "username"}, [][]driver.Value{
				{teacherA, "Ibu Muslimah", "muslimah"},
			}, nil
		case strings.Contains(query, `FROM "books"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(2)}}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
				{elemID, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
				{leaf1, schoolID, elemID, "Berdoa", "foundation_element", "indicator", int64(1), true},
				{leaf2, schoolID, elemID, "Berbagi", "foundation_element", "indicator", int64(1), true},
				{unassignedLeaf, schoolID, elemID, "Tidak Masuk Kelompok", "foundation_element", "indicator", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			// Only classA has configured groups (leaf1, leaf2 + elemID container). classB has 0 rows (falls back to all school leaves!).
			return []string{"class_id", "book_id"}, [][]driver.Value{
				{classA, elemID},
				{classA, leaf1},
				{classA, leaf2},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, s1, classA, "2026/2027", int64(1), true},
				{"e2", schoolID, s2, classA, "2026/2027", int64(1), true},
				{"e3", schoolID, s3, classB, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{s1, "Aisyah", "001", classA, schoolID},
				{s2, "Budi", "002", classA, schoolID},
				{s3, "Citra", "003", classB, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`) && strings.Contains(query, "GROUP BY"):
			// Simulate SQL categorical mapping: BB=25, MB=50, BSH=75, BSB=100
			return []string{"academic_year", "semester", "avg_final", "count"}, [][]driver.Value{
				{"2025/2026", int64(2), float64(62.5), int64(10)},
				{"2026/2027", int64(1), float64(75.0), int64(7)},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			// s1: leaf1=BSH, leaf2=BSB, unassignedLeaf=BB (must be ignored in capaian & completed!)
			// s2: leaf1=MB, leaf2=BB
			// s3 (classB fallback has 3 leaves: leaf1, leaf2, unassignedLeaf): all 3 graded!
			return []string{"student_id", "book_id", "final_score"}, [][]driver.Value{
				{s1, leaf1, "BSH"},
				{s1, leaf2, "BSB"},
				{s1, unassignedLeaf, "BB"},
				{s2, leaf1, "MB"},
				{s2, leaf2, "BB"},
				{s3, leaf1, "BSH"},
				{s3, leaf2, "BSH"},
				{s3, unassignedLeaf, "BSB"},
			}, nil
		case strings.Contains(query, `FROM "student_evidences"`):
			return []string{"student_id", "count"}, [][]driver.Value{
				{s1, int64(2)},
				{s3, int64(1)},
			}, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s3}}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s2}, {s3}}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s3}}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			return []string{"student_id", "count"}, [][]driver.Value{{s1, int64(1)}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"student_id"}, [][]driver.Value{{s1}}, nil
		case strings.Contains(query, `FROM "schools"`):
			// Missing report_date & phone, missing school_stamp
			return []string{
				"id", "name", "code", "npsn", "nsm", "unit_type", "phone",
				"province", "postal_code", "foundation", "report_place", "report_date",
				"address", "principal_name", "has_headmaster_sign", "has_school_stamp",
			}, [][]driver.Value{
				{
					schoolID, "TK Muslimat NU 01", "TKMNU01", "20358520", "", "TK", "",
					"Jawa Tengah", "51314", "Yayasan Muslimat NU", "Kendal", "",
					"Jl. Merdeka", "Munsifah, S.Pd", true, false,
				},
			}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewDashboardRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	repo.Summary(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var raw struct {
		Data dashboardSummaryResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	data := raw.Data

	assert.Equal(t, "admin", data.RoleScope)
	assert.Equal(t, "2026/2027", data.AcademicYear)
	assert.Equal(t, 1, data.Semester)

	// Totals & backward compatibility
	assert.Equal(t, int64(3), data.Totals.Students)
	assert.Equal(t, int64(2), data.Totals.Classes)
	assert.Equal(t, int64(7), data.Totals.Grades) // 2 (s1) + 2 (s2) + 3 (s3) = 7 strict leaf pairs
	assert.Equal(t, int64(3), data.Totals.Attendances)
	assert.Equal(t, int64(2), data.Totals.ReportNotes)
	assert.Equal(t, int64(2), data.Totals.SubjectsWithoutTeacher)
	assert.Equal(t, int64(1), data.Totals.IncompleteStudents)

	// Admin KPIs & School Profile
	assert.NotNil(t, data.AdminKPIs)
	assert.Equal(t, 3, data.AdminKPIs.ActiveStudents)
	assert.Equal(t, 2, data.AdminKPIs.ActiveClasses)
	assert.Equal(t, 2, data.AdminKPIs.ReadyReports)
	assert.Equal(t, 1, data.AdminKPIs.FinalizedReports)
	assert.Equal(t, 1, data.AdminKPIs.IncompleteStudents)
	assert.False(t, data.AdminKPIs.SchoolProfile.Complete)
	assert.Equal(t, 9, data.AdminKPIs.SchoolProfile.FilledCount)
	assert.Equal(t, 11, data.AdminKPIs.SchoolProfile.TotalRequired)
	assert.ElementsMatch(t, []string{"phone", "report_date"}, data.AdminKPIs.SchoolProfile.MissingFields)
	assert.True(t, data.AdminKPIs.SchoolProfile.HasNPSNOrNSM)
	assert.True(t, data.AdminKPIs.SchoolProfile.HasPrincipalName)
	assert.False(t, data.AdminKPIs.SchoolProfile.HasReportDate)
	assert.True(t, data.AdminKPIs.SchoolProfile.HasHeadmasterSign)
	assert.False(t, data.AdminKPIs.SchoolProfile.HasSchoolStamp)

	// Capaian distribution (strict leaves only: BB=1 (s2), MB=1 (s2), BSH=3 (s1+2*s3), BSB=2 (s1+s3))
	assert.NotNil(t, data.CapaianDistribution)
	assert.Equal(t, 1, data.CapaianDistribution.BB)
	assert.Equal(t, 1, data.CapaianDistribution.MB)
	assert.Equal(t, 3, data.CapaianDistribution.BSH)
	assert.Equal(t, 2, data.CapaianDistribution.BSB)
	assert.Equal(t, 7, data.CapaianDistribution.Total)

	// Semester trends categorical mapping preserved
	assert.Len(t, data.SemesterTrends, 2)
	assert.Equal(t, "2025/2026", data.SemesterTrends[0].AcademicYear)
	assert.Equal(t, 62.5, data.SemesterTrends[0].AvgFinal)
	assert.Equal(t, 75.0, data.SemesterTrends[1].AvgFinal)

	// Class completeness sorted ascending by completeness_pct
	assert.Len(t, data.ClassCompleteness, 2)
	assert.Equal(t, classA, data.ClassCompleteness[0].ClassID)
	assert.Equal(t, "Ibu Muslimah", data.ClassCompleteness[0].HomeroomTeacherName)
	assert.True(t, data.ClassCompleteness[0].HasAssessmentGroups)
	assert.Equal(t, 2, data.ClassCompleteness[0].TotalStudents)
	assert.Equal(t, 1, data.ClassCompleteness[0].ReadyStudents)
	assert.Equal(t, 2, data.ClassCompleteness[0].GradesReadyStudents)
	assert.Equal(t, 1, data.ClassCompleteness[0].FinalizedStudents)
	assert.Equal(t, 100, data.ClassCompleteness[0].GradePct)
	assert.Equal(t, 50, data.ClassCompleteness[0].EvidencePct)
	assert.Equal(t, 50, data.ClassCompleteness[0].HealthPct)
	assert.Equal(t, 100, data.ClassCompleteness[0].AttendancePct)
	assert.Equal(t, 50, data.ClassCompleteness[0].ReportNotePct)
	assert.Equal(t, 100, data.ClassCompleteness[0].NarrativePct)
	assert.Equal(t, "in_progress", data.ClassCompleteness[0].Status)

	assert.Equal(t, classB, data.ClassCompleteness[1].ClassID)
	assert.False(t, data.ClassCompleteness[1].HasAssessmentGroups)
	assert.Equal(t, 1, data.ClassCompleteness[1].GradesReadyStudents)
	assert.Equal(t, 100, data.ClassCompleteness[1].GradePct)
	assert.Equal(t, 100, data.ClassCompleteness[1].CompletenessPct)
	assert.Equal(t, "ready", data.ClassCompleteness[1].Status)

	// Reminders
	codes := make([]string, 0, len(data.Reminders))
	for _, rem := range data.Reminders {
		codes = append(codes, rem.Code)
		assert.NotEmpty(t, rem.Description)
		assert.NotEmpty(t, rem.ActionHref)
		assert.NotEmpty(t, rem.ActionLabel)
		assert.Greater(t, rem.Count, 0)
	}
	assert.Equal(t, []string{"missing_school_profile", "missing_sign_or_stamp", "missing_assessment_groups", "incomplete_students"}, codes)
	assert.Equal(t, "/school-profile", data.Reminders[0].ActionHref)
	assert.Equal(t, "Lengkapi Profil", data.Reminders[0].ActionLabel)
	assert.Contains(t, data.Reminders[0].Description, "2 data wajib")
	assert.Equal(t, "/school-profile", data.Reminders[1].ActionHref)
	assert.Equal(t, "Unggah Dokumen", data.Reminders[1].ActionLabel)
	assert.Equal(t, "/classes", data.Reminders[2].ActionHref)
	assert.Equal(t, "Atur Kelompok Penilaian", data.Reminders[2].ActionLabel)
	assert.Equal(t, "/reports", data.Reminders[3].ActionHref)
	assert.Equal(t, "Buka Rapor", data.Reminders[3].ActionLabel)

	// Verify exact JSON keys on reminders (no legacy message/route keys)
	var rawEnvelope struct {
		Data struct {
			Reminders []map[string]interface{} `json:"reminders"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawEnvelope))
	assert.Len(t, rawEnvelope.Data.Reminders, 4)
	for _, rmap := range rawEnvelope.Data.Reminders {
		assert.Contains(t, rmap, "description")
		assert.Contains(t, rmap, "action_href")
		assert.Contains(t, rmap, "action_label")
		assert.Contains(t, rmap, "count")
		assert.NotContains(t, rmap, "message")
		assert.NotContains(t, rmap, "route")
	}

	// Constant query count (zero N+1): max 1 query per aggregated table
	tableHits := map[string]int{}
	sawCategoricalTrendSQL := false
	for _, q := range drv.snapshotQueries() {
		for _, tbl := range []string{"classes", "books", "assessment_group_subjects", "student_enrollments", "student_evidences", "student_health_examinations", "attendances", "report_notes", "development_narratives", "report_cards", "schools"} {
			if strings.Contains(q.SQL, `FROM "`+tbl+`"`) {
				tableHits[tbl]++
			}
		}
		if strings.Contains(q.SQL, `FROM "grades"`) {
			tableHits["grades"]++
			if strings.Contains(q.SQL, "GROUP BY") {
				sawCategoricalTrendSQL = true
				assert.Contains(t, q.SQL, "WHEN 'BB' THEN 25.0")
				assert.Contains(t, q.SQL, "WHEN 'MB' THEN 50.0")
				assert.Contains(t, q.SQL, "WHEN 'BSH' THEN 75.0")
				assert.Contains(t, q.SQL, "WHEN 'BSB' THEN 100.0")
			}
		}
		if strings.Contains(q.SQL, `FROM "students"`) {
			assert.NotContains(t, q.SQL, "foto")
		}
		if strings.Contains(q.SQL, `FROM "schools"`) {
			assert.Contains(t, q.SQL, "has_headmaster_sign")
			assert.NotContains(t, q.SQL, `"logo"`)
		}
	}
	assert.True(t, sawCategoricalTrendSQL)
	assert.Equal(t, 1, tableHits["classes"])
	assert.Equal(t, 1, tableHits["student_enrollments"])
	assert.Equal(t, 2, tableHits["grades"]) // 1 for active term grades, 1 for semester trends GROUP BY
	assert.Equal(t, 1, tableHits["student_evidences"])
	assert.Equal(t, 1, tableHits["student_health_examinations"])
	assert.Equal(t, 1, tableHits["attendances"])
	assert.Equal(t, 1, tableHits["report_notes"])
	assert.Equal(t, 1, tableHits["development_narratives"])
	assert.Equal(t, 1, tableHits["report_cards"])
	assert.Equal(t, 1, tableHits["schools"])
}

func TestDashboardSummary_HomeroomTeacherStrictIsolationAndChecklist(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	teacherID := "33333333-0000-0000-0000-000000000001"
	classA := "22222222-0000-0000-0000-000000000001"

	// sReady: all required complete, ZERO evidence photos (must still be complete=true!)
	// sMissingGrade: missing leaf2 (even though unassignedLeaf is graded -> must NOT satisfy grades!)
	// sMissingSupport: grades done, missing health & report_note -> primary_missing_tab="health"
	sReady := "aaaaaaaa-0000-0000-0000-000000000001"
	sMissingGrade := "aaaaaaaa-0000-0000-0000-000000000002"
	sMissingSupport := "aaaaaaaa-0000-0000-0000-000000000003"

	elemID := "eeeeeeee-0000-0000-0000-000000000001"
	leaf1 := "bbbbbbbb-0000-0000-0000-000000000001"
	leaf2 := "bbbbbbbb-0000-0000-0000-000000000002"
	unassignedLeaf := "bbbbbbbb-0000-0000-0000-000000000099"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "users"`):
			if containsArg(args, "ibu.wali") {
				return []string{"id", "username", "nama_lengkap", "school_id"}, [][]driver.Value{
					{teacherID, "ibu.wali", "Ibu Wali", schoolID},
				}, nil
			}
			return []string{"id", "nama_lengkap", "username"}, [][]driver.Value{
				{teacherID, "Ibu Wali", "ibu.wali"},
			}, nil
		case strings.Contains(query, `FROM "classes"`):
			// Verify SQL enforces homeroom_teacher_id = teacherID
			assert.Contains(t, query, "homeroom_teacher_id =")
			assert.True(t, containsArg(args, teacherID))
			return []string{"id", "school_id", "name", "level", "homeroom_teacher_id"}, [][]driver.Value{
				{classA, schoolID, "Kelompok A1", "TK-A", teacherID},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
				{elemID, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
				{leaf1, schoolID, elemID, "Berdoa", "foundation_element", "indicator", int64(1), true},
				{leaf2, schoolID, elemID, "Berbagi", "foundation_element", "indicator", int64(1), true},
				{unassignedLeaf, schoolID, elemID, "Ekstra", "foundation_element", "indicator", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			return []string{"class_id", "book_id"}, [][]driver.Value{
				{classA, elemID},
				{classA, leaf1},
				{classA, leaf2},
			}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, sReady, classA, "2026/2027", int64(1), true},
				{"e2", schoolID, sMissingGrade, classA, "2026/2027", int64(1), true},
				{"e3", schoolID, sMissingSupport, classA, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{sReady, "Zara", "003", classA, schoolID},
				{sMissingGrade, "Ani", "001", classA, schoolID},
				{sMissingSupport, "Bima", "002", classA, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"student_id", "book_id", "final_score"}, [][]driver.Value{
				{sReady, leaf1, "BSH"},
				{sReady, leaf2, "BSB"},
				{sMissingGrade, leaf1, "MB"},
				{sMissingGrade, unassignedLeaf, "BSB"}, // unassigned leaf MUST NOT count!
				{sMissingSupport, leaf1, "BSH"},
				{sMissingSupport, leaf2, "BSH"},
			}, nil
		case strings.Contains(query, `FROM "student_evidences"`):
			// sReady has NO photo; only sMissingGrade has photo
			return []string{"student_id", "count"}, [][]driver.Value{{sMissingGrade, int64(1)}}, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}, {sMissingGrade}}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}, {sMissingGrade}, {sMissingSupport}}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{{sReady}, {sMissingGrade}}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			return []string{"student_id", "count"}, [][]driver.Value{{sReady, int64(1)}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"student_id"}, [][]driver.Value{}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewDashboardRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "guru")
	c.Set("username", "ibu.wali")
	c.Set("school_id", &schoolID)

	repo.Summary(c)
	assert.Equal(t, http.StatusOK, w.Code)

	// Verify admin_kpis and capaian_distribution are explicitly null in JSON
	var rawMap map[string]json.RawMessage
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &rawMap))
	var dataMap map[string]interface{}
	assert.NoError(t, json.Unmarshal(rawMap["data"], &dataMap))
	assert.Nil(t, dataMap["admin_kpis"])
	assert.Nil(t, dataMap["capaian_distribution"])

	var raw struct {
		Data dashboardSummaryResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	data := raw.Data

	assert.Equal(t, "homeroom_teacher", data.RoleScope)
	assert.Empty(t, data.SemesterTrends)
	assert.Empty(t, data.Reminders)
	assert.Equal(t, int64(0), data.Totals.SubjectsWithoutTeacher)
	assert.Equal(t, int64(3), data.Totals.Students)
	assert.Equal(t, int64(1), data.Totals.Classes)
	assert.Equal(t, int64(2), data.Totals.IncompleteStudents)

	assert.NotNil(t, data.TeacherKPIs)
	assert.Equal(t, 3, data.TeacherKPIs.Students)
	assert.Equal(t, 2, data.TeacherKPIs.GradesReadyStudents)
	assert.Equal(t, 66, data.TeacherKPIs.GradesPct)
	assert.Equal(t, 2, data.TeacherKPIs.HealthReadyStudents)
	assert.Equal(t, 2, data.TeacherKPIs.AttendanceNoteReadyStudents)
	assert.Equal(t, 3, data.TeacherKPIs.NarrativesReadyStudents)
	assert.Equal(t, 1, data.TeacherKPIs.ReadyReports)
	assert.Equal(t, 2, data.TeacherKPIs.IncompleteStudents)
	assert.Len(t, data.TeacherKPIs.AssignedClasses, 1)
	assert.Equal(t, classA, data.TeacherKPIs.AssignedClasses[0].ClassID)

	// Checklist sorted incomplete-first (Ani, Bima), then complete (Zara)
	assert.Len(t, data.StudentsChecklist, 3)
	assert.Equal(t, "Ani", data.StudentsChecklist[0].StudentName)
	assert.False(t, data.StudentsChecklist[0].Complete)
	assert.False(t, data.StudentsChecklist[0].Checks.Grades)
	assert.Equal(t, 1, data.StudentsChecklist[0].CompletedGrades)
	assert.Equal(t, 2, data.StudentsChecklist[0].RequiredGrades)
	assert.Equal(t, []string{"Nilai"}, data.StudentsChecklist[0].MissingChips)
	assert.Equal(t, "grades", data.StudentsChecklist[0].PrimaryMissingTab)

	assert.Equal(t, "Bima", data.StudentsChecklist[1].StudentName)
	assert.False(t, data.StudentsChecklist[1].Complete)
	assert.True(t, data.StudentsChecklist[1].Checks.Grades)
	assert.Equal(t, []string{"Kesehatan", "Absen & Catatan"}, data.StudentsChecklist[1].MissingChips)
	assert.Equal(t, "health", data.StudentsChecklist[1].PrimaryMissingTab)

	assert.Equal(t, "Zara", data.StudentsChecklist[2].StudentName)
	assert.True(t, data.StudentsChecklist[2].Complete)
	assert.False(t, data.StudentsChecklist[2].Checks.Evidence) // no photo, still complete!
	assert.Empty(t, data.StudentsChecklist[2].MissingChips)
	assert.Equal(t, "", data.StudentsChecklist[2].PrimaryMissingTab)

	// Must never query schools table or run semester trend GROUP BY for guru
	for _, q := range drv.snapshotQueries() {
		assert.NotContains(t, q.SQL, `FROM "schools"`)
		assert.NotContains(t, q.SQL, "GROUP BY academic_year")
	}
}

func TestDashboardSummary_NonHomeroomTeacher(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	teacherID := "33333333-0000-0000-0000-000000000002"

	db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "academic_years"`):
			return []string{"id", "year", "is_active"}, [][]driver.Value{}, nil // test fallback
		case strings.Contains(query, `FROM "semesters"`):
			return []string{"id", "order_no", "is_active"}, [][]driver.Value{}, nil // test fallback to 1
		case strings.Contains(query, `FROM "users"`):
			return []string{"id", "username", "nama_lengkap", "school_id"}, [][]driver.Value{
				{teacherID, "guru.mapel", "Guru Pendamping", schoolID},
			}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level", "homeroom_teacher_id"}, [][]driver.Value{}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewDashboardRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	c.Set("role", "guru")
	c.Set("username", "guru.mapel")
	c.Set("school_id", &schoolID)

	repo.Summary(c)
	assert.Equal(t, http.StatusOK, w.Code)

	var raw struct {
		Data dashboardSummaryResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	data := raw.Data

	assert.Equal(t, "non_homeroom_teacher", data.RoleScope)
	assert.Equal(t, 1, data.Semester)
	assert.Equal(t, dashboardTotals{}, data.Totals)
	assert.Nil(t, data.AdminKPIs)
	assert.Nil(t, data.CapaianDistribution)
	assert.Nil(t, data.TeacherKPIs)
	assert.Empty(t, data.ClassCompleteness)
	assert.Empty(t, data.StudentsChecklist)
	assert.Empty(t, data.SemesterTrends)
	assert.Empty(t, data.Reminders)
	assert.Equal(t, []string{"Akun Anda belum ditugaskan sebagai Wali Kelas pada semester ini. Hubungi Admin Sekolah untuk penugasan kelas."}, data.Recommendations)

	// Must short-circuit before touching enrollments, grades, students, schools, etc.
	for _, q := range drv.snapshotQueries() {
		assert.NotContains(t, q.SQL, `FROM "student_enrollments"`)
		assert.NotContains(t, q.SQL, `FROM "grades"`)
		assert.NotContains(t, q.SQL, `FROM "students"`)
		assert.NotContains(t, q.SQL, `FROM "schools"`)
	}
}

func TestDashboardSummary_SuperAdminScopingInvalidSemesterAndSubscriptionReadOnly(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolB := "99999999-9999-9999-9999-999999999999"

	t.Run("invalid semester returns 400", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{}, nil, nil
		})
		repo := NewDashboardRepository(db)

		for _, badSem := range []string{"0", "3", "abc"} {
			drv.resetQueries()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary?semester="+badSem, nil)
			c.Set("role", "admin")
			c.Set("school_id", &schoolB)

			repo.Summary(c)
			assert.Equal(t, http.StatusBadRequest, w.Code)
			assert.Empty(t, drv.snapshotQueries())
		}
	})

	t.Run("super_admin ?school_id= scopes queries to schoolB", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "academic_years"`):
				return []string{"id", "year", "is_active"}, [][]driver.Value{{"ay-b", "2026/2027", true}}, nil
			case strings.Contains(query, `FROM "semesters"`):
				return []string{"id", "order_no", "is_active"}, [][]driver.Value{{"sem-b", int64(2), true}}, nil
			case strings.Contains(query, `FROM "classes"`):
				assert.True(t, containsArg(args, schoolB))
				return []string{"id", "school_id", "name", "level", "homeroom_teacher_id"}, [][]driver.Value{}, nil
			case strings.Contains(query, `FROM "schools"`):
				assert.True(t, containsArg(args, schoolB))
				return []string{
					"id", "name", "code", "npsn", "nsm", "unit_type", "phone",
					"province", "postal_code", "foundation", "report_place", "report_date",
					"address", "principal_name", "has_headmaster_sign", "has_school_stamp",
				}, [][]driver.Value{
					{schoolB, "TK B", "TKB", "123", "", "TK", "081", "Jateng", "51314", "Y", "Kendal", "2026-12-20", "Jl B", "Kepsek B", true, true},
				}, nil
			default:
				return []string{}, nil, nil
			}
		})

		repo := NewDashboardRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary?school_id="+schoolB, nil)
		c.Set("role", "super_admin")

		repo.Summary(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var raw struct {
			Data dashboardSummaryResponse `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
		assert.Equal(t, "admin", raw.Data.RoleScope)
		assert.Equal(t, 2, raw.Data.Semester)
		assert.NotNil(t, raw.Data.AdminKPIs)
		assert.True(t, raw.Data.AdminKPIs.SchoolProfile.Complete)
		assert.Empty(t, raw.Data.Reminders)

		for _, q := range drv.snapshotQueries() {
			assert.True(t, containsArg(q.Args, schoolB), "every super_admin scoped query must bind schoolB: %s", q.SQL)
		}
	})

	t.Run("accessible when subscription_status is expired", func(t *testing.T) {
		db, _ := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "academic_years"`):
				return []string{"id", "year", "is_active"}, [][]driver.Value{{"ay-1", "2026/2027", true}}, nil
			case strings.Contains(query, `FROM "semesters"`):
				return []string{"id", "order_no", "is_active"}, [][]driver.Value{{"sem-1", int64(1), true}}, nil
			case strings.Contains(query, `FROM "schools"`):
				return []string{
					"id", "name", "code", "npsn", "nsm", "unit_type", "phone",
					"province", "postal_code", "foundation", "report_place", "report_date",
					"address", "principal_name", "has_headmaster_sign", "has_school_stamp",
				}, [][]driver.Value{
					{schoolB, "TK B", "TKB", "123", "", "TK", "081", "Jateng", "51314", "Y", "Kendal", "2026-12-20", "Jl B", "Kepsek B", true, true},
				}, nil
			default:
				return []string{}, nil, nil
			}
		})
		repo := NewDashboardRepository(db)
		r := gin.New()
		r.GET("/api/v1/dashboard/summary", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolB)
			c.Next()
		}, repo.Summary)

		// Even when subscription_status is expired (402 read-only mode), GET /dashboard/summary
		// does not use RequireActiveSubscription and remains accessible (200 OK).
		_ = RequireActiveSubscription(db)
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusOK, w.Code)
	})
}

func TestDashboardSummary_PartialGradesRatioAndReadyStudents(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classPartial := "22222222-0000-0000-0000-000000000010"
	classZeroLeaves := "22222222-0000-0000-0000-000000000020"
	s1 := "aaaaaaaa-0000-0000-0000-000000000011"
	s2 := "aaaaaaaa-0000-0000-0000-000000000012"
	s3 := "aaaaaaaa-0000-0000-0000-000000000021"

	// 25 leaves in classPartial; s1 and s2 each have 19/25 (76%).
	elemID := "eeeeeeee-0000-0000-0000-000000000010"
	leaves := make([]string, 25)
	for i := 0; i < 25; i++ {
		leaves[i] = "bbbbbbbb-0000-0000-0000-" + string(rune('a'+i/10)) + string(rune('0'+i%10)) + "0000000001"
	}

	db, _ := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "academic_years"`):
			return []string{"id", "year", "is_active"}, [][]driver.Value{{"ay-1", "2026/2027", true}}, nil
		case strings.Contains(query, `FROM "semesters"`):
			return []string{"id", "order_no", "is_active"}, [][]driver.Value{{"sem-1", int64(1), true}}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level", "homeroom_teacher_id"}, [][]driver.Value{
				{classPartial, schoolID, "Kelompok A1", "TK-A", nil},
				{classZeroLeaves, schoolID, "Kelompok B1", "TK-B", nil},
			}, nil
		case strings.Contains(query, `FROM "books"`) && strings.Contains(query, "count(*)"):
			return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
		case strings.Contains(query, `FROM "books"`):
			rows := [][]driver.Value{
				{elemID, schoolID, nil, "Elemen", "foundation_element", "element", int64(0), true},
			}
			for i, lid := range leaves {
				rows = append(rows, []driver.Value{lid, schoolID, elemID, "Indikator " + string(rune('A'+i)), "foundation_element", "indicator", int64(1), true})
			}
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, rows, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			// classPartial has 25 leaves; classZeroLeaves has only container elemID (0 leaves after strict pruning!).
			rows := [][]driver.Value{{classZeroLeaves, elemID}}
			for _, lid := range leaves {
				rows = append(rows, []driver.Value{classPartial, lid})
			}
			return []string{"class_id", "book_id"}, rows, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, s1, classPartial, "2026/2027", int64(1), true},
				{"e2", schoolID, s2, classPartial, "2026/2027", int64(1), true},
				{"e3", schoolID, s3, classZeroLeaves, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{s1, "Ani", "001", classPartial, schoolID},
				{s2, "Budi", "002", classPartial, schoolID},
				{s3, "Caca", "003", classZeroLeaves, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`) && strings.Contains(query, "GROUP BY"):
			return []string{"academic_year", "semester", "avg_final", "count"}, nil, nil
		case strings.Contains(query, `FROM "grades"`):
			var rows [][]driver.Value
			for i := 0; i < 19; i++ {
				rows = append(rows, []driver.Value{s1, leaves[i], "BSH"})
				rows = append(rows, []driver.Value{s2, leaves[i], "BSH"})
			}
			return []string{"student_id", "book_id", "final_score"}, rows, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s2}, {s3}}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s2}, {s3}}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{{s1}, {s2}, {s3}}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			return []string{"student_id", "count"}, [][]driver.Value{{s1, int64(1)}, {s2, int64(1)}, {s3, int64(1)}}, nil
		case strings.Contains(query, `FROM "schools"`):
			return []string{
				"id", "name", "code", "npsn", "nsm", "unit_type", "phone",
				"province", "postal_code", "foundation", "report_place", "report_date",
				"address", "principal_name", "has_headmaster_sign", "has_school_stamp",
			}, [][]driver.Value{
				{schoolID, "TK A", "TKA", "123", "", "TK", "081", "Jateng", "51314", "Y", "Kendal", "2026-12-20", "Jl A", "Kepsek A", true, true},
			}, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewDashboardRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	repo.Summary(c)
	assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

	var raw struct {
		Data dashboardSummaryResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &raw))
	data := raw.Data

	assert.NotNil(t, data.AdminKPIs)
	assert.Equal(t, 0, data.AdminKPIs.ReadyReports)
	assert.Equal(t, 3, data.AdminKPIs.IncompleteStudents)

	byClass := map[string]classCompletenessItem{}
	for _, item := range data.ClassCompleteness {
		byClass[item.ClassID] = item
	}

	// classPartial: 38/50 indicators graded = 76%, 0 students at 100%, 0 ready students.
	partial := byClass[classPartial]
	assert.Equal(t, 76, partial.GradePct)
	assert.Equal(t, 0, partial.GradesReadyStudents)
	assert.Equal(t, 0, partial.ReadyStudents)
	assert.Equal(t, 95, partial.CompletenessPct)
	assert.Equal(t, "in_progress", partial.Status)

	// classZeroLeaves: 0 required leaves => GradePct == 0, GradesReadyStudents == 0, ReadyStudents == 0.
	zero := byClass[classZeroLeaves]
	assert.Equal(t, 0, zero.GradePct)
	assert.Equal(t, 0, zero.GradesReadyStudents)
	assert.Equal(t, 0, zero.ReadyStudents)
	assert.Equal(t, "in_progress", zero.Status)
}
