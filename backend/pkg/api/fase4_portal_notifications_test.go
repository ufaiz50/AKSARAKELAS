package api

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestFase4_StudentPortalOverview_And_Security(t *testing.T) {
	env := setupFase2TestEnv(t)
	now := time.Now().UTC()
	sidA := env.IDs["schoolA"]

	siswa1Tok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)
	parentTok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, sidA)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, sidA)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, sidA)

	todayDOW := isoDayOfWeek(now)
	otherDOW := (todayDOW % 7) + 1

	// Seed today's schedule (2 slots) + another day's schedule (must be excluded)
	env.Store.seedRow("class_schedules", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"teaching_assignment_id": env.IDs["taIPA"], "class_id": env.IDs["classA"], "teacher_id": env.IDs["guruIPAA"],
		"day_of_week": int64(todayDOW), "start_time": "09:00:00", "end_time": "10:30:00", "room": "Lab IPA",
	})
	env.Store.seedRow("class_schedules", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"teaching_assignment_id": env.IDs["taMath"], "class_id": env.IDs["classA"], "teacher_id": env.IDs["guruMathA"],
		"day_of_week": int64(todayDOW), "start_time": "07:30:00", "end_time": "09:00:00", "room": "R.7A",
	})
	env.Store.seedRow("class_schedules", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"teaching_assignment_id": env.IDs["taMath"], "class_id": env.IDs["classA"], "teacher_id": env.IDs["guruMathA"],
		"day_of_week": int64(otherDOW), "start_time": "07:30:00", "end_time": "09:00:00", "room": "R.7A",
	})

	// Seed assignments: overdue, upcoming, no-due, graded, and draft (excluded)
	asgnOverdueID := uuid.NewString()
	asgnUpcomingID := uuid.NewString()
	asgnNoDueID := uuid.NewString()
	asgnDraftID := uuid.NewString()
	env.Store.seedRow("lms_assignments", map[string]driver.Value{
		"id": asgnOverdueID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Tugas Terlambat", "assessment_category": "formatif", "max_score": float64(100),
		"due_at": now.Add(-2 * time.Hour), "allow_late": true, "status": "published", "created_at": now.Add(-48 * time.Hour),
	})
	env.Store.seedRow("lms_assignments", map[string]driver.Value{
		"id": asgnUpcomingID, "school_id": sidA, "teaching_assignment_id": env.IDs["taIPA"],
		"title": "Tugas IPA Mendatang", "assessment_category": "sumatif", "max_score": float64(100),
		"due_at": now.Add(24 * time.Hour), "allow_late": false, "status": "published", "created_at": now.Add(-24 * time.Hour),
	})
	env.Store.seedRow("lms_assignments", map[string]driver.Value{
		"id": asgnNoDueID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Tugas Tanpa Tenggat", "assessment_category": "formatif", "max_score": float64(100),
		"due_at": nil, "allow_late": false, "status": "published", "created_at": now.Add(-12 * time.Hour),
	})
	env.Store.seedRow("lms_assignments", map[string]driver.Value{
		"id": asgnDraftID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Draft Rahasia Guru", "assessment_category": "formatif", "max_score": float64(100),
		"due_at": now.Add(12 * time.Hour), "allow_late": false, "status": "draft", "created_at": now,
	})
	// Graded submission on asgnUpcomingID
	env.Store.seedRow("lms_assignment_submissions", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "assignment_id": asgnUpcomingID, "student_id": env.IDs["studentA1"],
		"text_answer": "Laporan praktikum", "status": "graded", "score": float64(92),
		"graded_at": now.Add(-1 * time.Hour), "updated_at": now.Add(-1 * time.Hour),
	})

	// Seed CBT exams testing show_result_mode & cutoff
	examVisibleID := uuid.NewString()
	examNeverID := uuid.NewString()
	examAfterCloseOpenID := uuid.NewString()
	examOldID := uuid.NewString()
	examDraftID := uuid.NewString()

	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examVisibleID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Kuis Aljabar", "assessment_category": "formatif", "duration_minutes": int64(30),
		"opens_at": now.Add(-1 * time.Hour), "closes_at": now.Add(2 * time.Hour), "max_attempts": int64(1),
		"show_result_mode": models.CBTShowResultAfterSubmit, "status": models.CBTExamStatusPublished,
	})
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examNeverID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Ujian Rahasia Skor", "assessment_category": "sumatif", "duration_minutes": int64(45),
		"opens_at": now.Add(-2 * time.Hour), "closes_at": now.Add(3 * time.Hour), "max_attempts": int64(1),
		"show_result_mode": models.CBTShowResultNever, "status": models.CBTExamStatusPublished,
	})
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examAfterCloseOpenID, "school_id": sidA, "teaching_assignment_id": env.IDs["taIPA"],
		"title": "SAS IPA Masih Buka", "assessment_category": "sas_sat", "duration_minutes": int64(60),
		"opens_at": now.Add(-1 * time.Hour), "closes_at": now.Add(4 * time.Hour), "max_attempts": int64(1),
		"show_result_mode": models.CBTShowResultAfterClose, "status": models.CBTExamStatusPublished,
	})
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examOldID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Ujian Minggu Lalu", "assessment_category": "formatif", "duration_minutes": int64(30),
		"opens_at": now.Add(-72 * time.Hour), "closes_at": now.Add(-48 * time.Hour), "max_attempts": int64(1),
		"show_result_mode": models.CBTShowResultAfterClose, "status": models.CBTExamStatusPublished,
	})
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examDraftID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "Draft Ujian", "assessment_category": "formatif", "duration_minutes": int64(30),
		"opens_at": now.Add(1 * time.Hour), "closes_at": now.Add(5 * time.Hour), "max_attempts": int64(1),
		"show_result_mode": models.CBTShowResultAfterSubmit, "status": models.CBTExamStatusDraft,
	})

	// Seed attempts for studentA1
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "exam_id": examVisibleID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "status": models.CBTAttemptStatusGraded, "started_at": now.Add(-50 * time.Minute),
		"expires_at": now.Add(-20 * time.Minute), "submitted_at": now.Add(-30 * time.Minute),
		"final_score": float64(88.5), "updated_at": now.Add(-30 * time.Minute),
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "exam_id": examNeverID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "status": models.CBTAttemptStatusGraded, "started_at": now.Add(-90 * time.Minute),
		"expires_at": now.Add(-45 * time.Minute), "submitted_at": now.Add(-40 * time.Minute),
		"final_score": float64(42.0), "updated_at": now.Add(-40 * time.Minute),
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "exam_id": examAfterCloseOpenID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "status": models.CBTAttemptStatusSubmitted, "started_at": now.Add(-40 * time.Minute),
		"expires_at": now.Add(20 * time.Minute), "submitted_at": now.Add(-10 * time.Minute),
		"final_score": float64(77.0), "updated_at": now.Add(-10 * time.Minute),
	})

	// Seed legacy attendances fallback (should be used when no LMS sessions exist)
	env.Store.seedRow("attendances", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA1"],
		"academic_year": "2026/2027", "semester": int64(1),
		"present_days": int64(18), "sick_days": int64(1), "permission_days": int64(2), "absent_days": int64(0),
	})

	// Seed finalized report card + draft report card (draft must not appear)
	finReportID := uuid.NewString()
	env.Store.seedRow("report_cards", map[string]driver.Value{
		"id": finReportID, "school_id": sidA, "student_id": env.IDs["studentA1"],
		"academic_year": "2025/2026", "semester": int64(2), "status": string(models.ReportCardFinalized),
		"finalized_at": now.Add(-24 * time.Hour), "snapshot_hash": strings.Repeat("a", 64), "snapshot_version": int64(2),
	})
	env.Store.seedRow("report_cards", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA1"],
		"academic_year": "2026/2027", "semester": int64(1), "status": string(models.ReportCardDraft),
		"snapshot_version": int64(2),
	})

	// Seed 2 notifications for siswaA1U (1 unread, 1 read)
	env.Store.seedRow("notifications", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "recipient_user_id": env.IDs["siswaA1U"],
		"recipient_role": auth.RoleSiswa, "category": models.NotificationCategorySystem,
		"title": "Belum Dibaca", "body": "Halo", "is_read": false, "created_at": now,
	})
	env.Store.seedRow("notifications", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "recipient_user_id": env.IDs["siswaA1U"],
		"recipient_role": auth.RoleSiswa, "category": models.NotificationCategorySystem,
		"title": "Sudah Dibaca", "body": "Halo 2", "is_read": true, "created_at": now.Add(-1 * time.Hour),
	})

	// Call GET /api/v1/portal/student/overview as siswaA1U
	w := env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, w.Code, w.Body.String()))

	// Verify ZERO sensitive fields / answer keys leaked in response JSON
	rawBody := w.Body.String()
	assert.NotContains(t, rawBody, "answer_key")
	assert.NotContains(t, rawBody, "is_correct")
	assert.NotContains(t, rawBody, "guru.math")
	assert.NotContains(t, rawBody, "Draft Rahasia Guru")
	assert.NotContains(t, rawBody, "Draft Ujian")

	var resp struct {
		Data studentPortalOverviewDTO `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)))
	ov := resp.Data

	assert.Equal(t, env.IDs["studentA1"], ov.Student.ID)
	assert.Equal(t, "VII-A", ov.Student.ClassName)
	assert.Equal(t, "D", ov.Student.Fase)
	assert.Equal(t, "2026/2027", ov.Term.AcademicYear)
	assert.Equal(t, 1, ov.Term.SemesterOrder)

	// Today schedule: 2 items ordered by start_time ASC, sanitized teacher_name
	mustAssert(t, assert.Len(t, ov.TodaySchedule, 2))
	assert.Equal(t, "07:30:00", ov.TodaySchedule[0].StartTime)
	assert.Equal(t, "Matematika", ov.TodaySchedule[0].SubjectTitle)
	assert.Equal(t, "Guru Matematika", ov.TodaySchedule[0].TeacherName)
	assert.Equal(t, "09:00:00", ov.TodaySchedule[1].StartTime)
	assert.Equal(t, "Guru IPA", ov.TodaySchedule[1].TeacherName)

	// Upcoming assignments: 3 published ordered due_at ASC NULLS LAST
	mustAssert(t, assert.Len(t, ov.UpcomingAssignments, 3))
	assert.Equal(t, asgnOverdueID, ov.UpcomingAssignments[0].ID)
	assert.Equal(t, "not_submitted", ov.UpcomingAssignments[0].SubmissionStatus)
	assert.True(t, ov.UpcomingAssignments[0].IsOverdue)
	assert.Equal(t, asgnUpcomingID, ov.UpcomingAssignments[1].ID)
	assert.Equal(t, "graded", ov.UpcomingAssignments[1].SubmissionStatus)
	assert.False(t, ov.UpcomingAssignments[1].IsOverdue)
	assert.Equal(t, asgnNoDueID, ov.UpcomingAssignments[2].ID)
	assert.Nil(t, ov.UpcomingAssignments[2].DueAt)

	// Upcoming CBT exams: 3 published within 24h cutoff (old & draft excluded)
	mustAssert(t, assert.Len(t, ov.UpcomingCBTExams, 3))

	// Recent grades: ONLY graded assignment (92) + after_submit CBT (88.5)!
	// examNeverID (42.0) and examAfterCloseOpenID (77.0) MUST be hidden!
	mustAssert(t, assert.Len(t, ov.RecentGrades, 2))
	assert.Equal(t, "cbt_exam", ov.RecentGrades[0].Source)
	assert.Equal(t, examVisibleID, ov.RecentGrades[0].EntityID)
	assert.InDelta(t, 88.5, ov.RecentGrades[0].Score, 0.01)
	assert.Equal(t, "lms_assignment", ov.RecentGrades[1].Source)
	assert.Equal(t, asgnUpcomingID, ov.RecentGrades[1].EntityID)
	assert.InDelta(t, 92.0, ov.RecentGrades[1].Score, 0.01)

	// Attendance summary: fallback from attendances table
	assert.Equal(t, portalAttendanceSummaryDTO{Hadir: 18, Sakit: 1, Izin: 2, Alfa: 0}, ov.AttendanceSummary)

	// Finalized reports: only 1 finalized report (draft excluded)
	mustAssert(t, assert.Len(t, ov.FinalizedReports, 1))
	assert.Equal(t, finReportID, ov.FinalizedReports[0].ReportCardID)
	assert.Equal(t, 2, ov.FinalizedReports[0].SnapshotVersion)

	// Unread notifications
	assert.Equal(t, int64(1), ov.UnreadNotifications)

	// Now seed LMS homeroom attendance sessions + records -> attendance_summary should prefer LMS records
	attSess1 := uuid.NewString()
	attSess2 := uuid.NewString()
	env.Store.seedRow("lms_attendance_sessions", map[string]driver.Value{
		"id": attSess1, "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "scope": models.LMSAttendanceScopeHomeroomDaily, "session_date": "2026-08-01", "meeting_no": int64(1),
	})
	env.Store.seedRow("lms_attendance_sessions", map[string]driver.Value{
		"id": attSess2, "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"class_id": env.IDs["classA"], "scope": models.LMSAttendanceScopeHomeroomDaily, "session_date": "2026-08-02", "meeting_no": int64(1),
	})
	env.Store.seedRow("lms_attendance_records", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "attendance_session_id": attSess1,
		"student_id": env.IDs["studentA1"], "status": models.LMSAttendanceStatusHadir,
	})
	env.Store.seedRow("lms_attendance_records", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "attendance_session_id": attSess2,
		"student_id": env.IDs["studentA1"], "status": models.LMSAttendanceStatusSakit,
	})

	w2 := env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, w2.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(w2.Body.Bytes(), &resp)))
	assert.Equal(t, portalAttendanceSummaryDTO{Hadir: 1, Sakit: 1, Izin: 0, Alfa: 0}, resp.Data.AttendanceSummary)

	// Role enforcement: non-siswa -> 403
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", parentTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", guruTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", adminTok, nil).Code)

	// Token-session security: cbt_exam token-session JWT MUST receive 403 on portal/notifications/devices
	cbtSessID := uuid.NewString()
	cbtTokenID := uuid.NewString()
	env.Store.seedRow("student_access_sessions", map[string]driver.Value{
		"id": cbtSessID, "school_id": sidA, "class_id": env.IDs["classA"], "teaching_assignment_id": env.IDs["taMath"],
		"session_type": models.SessionTypeCBTExam, "target_entity_type": models.SessionTypeCBTExam, "target_entity_id": examVisibleID,
		"status": models.StudentSessionStatusActive, "starts_at": now.Add(-5 * time.Minute), "expires_at": now.Add(30 * time.Minute),
	})
	env.Store.seedRow("student_session_tokens", map[string]driver.Value{
		"id": cbtTokenID, "school_id": sidA, "session_id": cbtSessID, "student_id": env.IDs["studentA1"],
		"token_hash": "hash-f4-cbt", "token_hint": "F4CB", "max_uses": int64(1), "use_count": int64(1),
		"expires_at": now.Add(30 * time.Minute),
	})
	cbtTok, err := auth.GenerateStudentSessionToken(
		env.IDs["studentA1"], cbtSessID, cbtTokenID, models.SessionTypeCBTExam,
		&sidA, now.Add(30*time.Minute), models.SessionTypeCBTExam, examVisibleID,
	)
	mustAssert(t, assert.NoError(t, err))

	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/portal/student/overview", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/notifications", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPut, "/api/v1/notifications/read-all", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", cbtTok, map[string]any{
		"platform": "android", "fcm_token": "tok-blocked",
	}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodDelete, "/api/v1/devices/fcm-token?fcm_token=tok-blocked", cbtTok, nil).Code)
}

func TestFase4_ParentPortalOverview_MultiChild_And_AntiIDOR(t *testing.T) {
	env := setupFase2TestEnv(t)
	now := time.Now().UTC()
	sidA := env.IDs["schoolA"]

	// Link parentA1 to a second child (studentA3 in classA2, is_primary = false)
	env.Store.seedRow("parent_student_links", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "parent_user_id": env.IDs["parentA1"],
		"student_id": env.IDs["studentA3"], "relationship": "ibu", "is_primary": false,
		"created_at": now.Add(1 * time.Minute),
	})

	// Seed a parent user with 0 linked children
	parentEmptyID := uuid.NewString()
	env.Store.seedRow("users", map[string]driver.Value{
		"id": parentEmptyID, "username": "ortu.kosong", "role": auth.RoleOrangTua,
		"school_id": sidA, "nama_lengkap": "Ortu Tanpa Anak", "password": cachedFase2TestPasswordHash(),
	})

	// Seed distinct attendance for Child 1 (studentA1) vs Child 2 (studentA3)
	env.Store.seedRow("attendances", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA1"],
		"academic_year": "2026/2027", "semester": int64(1),
		"present_days": int64(20), "sick_days": int64(0), "permission_days": int64(1), "absent_days": int64(0),
	})
	env.Store.seedRow("attendances", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA3"],
		"academic_year": "2026/2027", "semester": int64(1),
		"present_days": int64(15), "sick_days": int64(3), "permission_days": int64(0), "absent_days": int64(1),
	})

	parentTok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, sidA)
	parentEmptyTok := env.jwtFor(t, parentEmptyID, "ortu.kosong", auth.RoleOrangTua, sidA)
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)

	// 1. Default call selects primary child (studentA1)
	wDefault := env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview", parentTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wDefault.Code, wDefault.Body.String()))

	var pResp struct {
		Data struct {
			Children          []parentPortalChildDTO    `json:"children"`
			SelectedStudentID string                    `json:"selected_student_id"`
			Overview          *studentPortalOverviewDTO `json:"overview"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wDefault.Body.Bytes(), &pResp)))
	mustAssert(t, assert.Len(t, pResp.Data.Children, 2))
	assert.Equal(t, env.IDs["studentA1"], pResp.Data.Children[0].StudentID)
	assert.True(t, pResp.Data.Children[0].IsPrimary)
	assert.Equal(t, env.IDs["studentA3"], pResp.Data.Children[1].StudentID)
	assert.Equal(t, env.IDs["studentA1"], pResp.Data.SelectedStudentID)
	mustAssert(t, assert.NotNil(t, pResp.Data.Overview))
	assert.Equal(t, "VII-A", pResp.Data.Overview.Student.ClassName)
	assert.Equal(t, 20, pResp.Data.Overview.AttendanceSummary.Hadir)

	// 2. Switch to Child 2 (studentA3)
	wChild2 := env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview?student_id="+env.IDs["studentA3"], parentTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wChild2.Code, wChild2.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wChild2.Body.Bytes(), &pResp)))
	assert.Equal(t, env.IDs["studentA3"], pResp.Data.SelectedStudentID)
	mustAssert(t, assert.NotNil(t, pResp.Data.Overview))
	assert.Equal(t, "VII-B", pResp.Data.Overview.Student.ClassName)
	assert.Equal(t, 15, pResp.Data.Overview.AttendanceSummary.Hadir)
	assert.Equal(t, 3, pResp.Data.Overview.AttendanceSummary.Sakit)

	// 3. Anti-IDOR: unlinked student in SAME school (studentA2) -> 404
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview?student_id="+env.IDs["studentA2"], parentTok, nil).Code)
	// 4. Anti-IDOR: student in SCHOOL B (studentB1) -> 404 (anti-existence oracle)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview?student_id="+env.IDs["studentB1"], parentTok, nil).Code)
	// 5. Invalid UUID -> 404
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview?student_id=not-a-uuid", parentTok, nil).Code)

	// 6. Parent with 0 linked children -> 200 OK with empty children & overview: null
	wEmpty := env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview", parentEmptyTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wEmpty.Code, wEmpty.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wEmpty.Body.Bytes(), &pResp)))
	assert.Empty(t, pResp.Data.Children)
	assert.Equal(t, "", pResp.Data.SelectedStudentID)
	assert.Nil(t, pResp.Data.Overview)
	// Probing any student_id as 0-children parent -> 404
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview?student_id="+env.IDs["studentA1"], parentEmptyTok, nil).Code)

	// 7. Non-orang_tua role -> 403
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/portal/parent/overview", siswaTok, nil).Code)
}

func TestFase4_Notifications_FanOut_Triggers_AntiIDOR_And_FCM(t *testing.T) {
	env := setupFase2TestEnv(t)
	now := time.Now().UTC()
	sidA := env.IDs["schoolA"]
	sidB := env.IDs["schoolB"]

	// Add an enrolled student in classA WITHOUT user_id to verify non-blocking fan-out safety!
	studentNoUserID := uuid.NewString()
	env.Store.seedRow("students", map[string]driver.Value{
		"id": studentNoUserID, "school_id": sidA, "class_id": env.IDs["classA"],
		"nama": "Siswa Tanpa Akun", "nis": "26099", "status": "aktif",
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": studentNoUserID, "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})

	guruMathTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, sidA)
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, sidA)
	siswa1Tok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)
	siswa2Tok := env.jwtFor(t, env.IDs["siswaA2U"], "siswa.a2", auth.RoleSiswa, sidA)
	parentTok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, sidA)
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, sidB)

	countNotifs := func(userID, category string) int {
		cnt := 0
		for _, row := range env.Store.rows("notifications") {
			if valStr(row["recipient_user_id"]) == userID && (category == "" || valStr(row["category"]) == category) {
				cnt++
			}
		}
		return cnt
	}
	notifActionURL := func(userID, category string) string {
		for _, row := range env.Store.rows("notifications") {
			if valStr(row["recipient_user_id"]) == userID && valStr(row["category"]) == category {
				return valStr(row["action_url"])
			}
		}
		return ""
	}

	// --- Trigger 1: Material draft -> 0 notifs; Update to published -> students ONLY (not parent) ---
	wMatDraft := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/materials", guruMathTok, map[string]any{
		"title": "Persamaan Linear", "content_type": "rich_text", "body_html": "<p>Bab 1</p>", "status": "draft",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wMatDraft.Code, wMatDraft.Body.String()))
	var matResp struct {
		Data models.LMSMaterial `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wMatDraft.Body.Bytes(), &matResp)))
	assert.Equal(t, 0, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryMaterialPublished))

	wMatPub := env.doJSON(http.MethodPut, "/api/v1/lms/materials/"+matResp.Data.ID, guruMathTok, map[string]any{
		"status": "published",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wMatPub.Code, wMatPub.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryMaterialPublished))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryMaterialPublished))
	assert.Equal(t, 0, countNotifs(env.IDs["parentA1"], models.NotificationCategoryMaterialPublished))
	assert.Equal(t, "/kelas/"+env.IDs["taMath"]+"?tab=materials", notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryMaterialPublished))

	// --- Trigger 2: Announcement -> students + parents ---
	wAnn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/announcements", guruMathTok, map[string]any{
		"title": "Jadwal Remedial", "body_html": "<p>Hari Jumat pukul 13.00</p>",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wAnn.Code, wAnn.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryAnnouncementPosted))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryAnnouncementPosted))
	assert.Equal(t, 1, countNotifs(env.IDs["parentA1"], models.NotificationCategoryAnnouncementPosted))
	assert.Equal(t, "/kelas/"+env.IDs["taMath"]+"?tab=stream", notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryAnnouncementPosted))

	// --- Trigger 3: Assignment draft -> 0; update to published -> students + parents ---
	wAsgn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+env.IDs["taMath"]+"/assignments", guruMathTok, map[string]any{
		"title": "Latihan PLSV", "max_score": 100, "status": "draft", "due_at": now.Add(48 * time.Hour),
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wAsgn.Code, wAsgn.Body.String()))
	var asgnResp struct {
		Data models.LMSAssignment `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAsgn.Body.Bytes(), &asgnResp)))
	assert.Equal(t, 0, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryAssignmentPublished))

	wAsgnPub := env.doJSON(http.MethodPut, "/api/v1/lms/assignments/"+asgnResp.Data.ID, guruMathTok, map[string]any{
		"status": "published",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAsgnPub.Code, wAsgnPub.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryAssignmentPublished))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryAssignmentPublished))
	assert.Equal(t, 1, countNotifs(env.IDs["parentA1"], models.NotificationCategoryAssignmentPublished))
	assert.Equal(t, "/kelas/"+env.IDs["taMath"]+"?tab=assignments", notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryAssignmentPublished))

	// --- Trigger 4: Assignment graded -> ONLY target student + their parents (NOT classmate!) ---
	wSub := env.doJSON(http.MethodPost, "/api/v1/lms/assignments/"+asgnResp.Data.ID+"/submissions", siswa1Tok, map[string]any{
		"text_answer": "<p>x = 5</p>",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wSub.Code, wSub.Body.String()))
	var subResp struct {
		Data models.LMSAssignmentSubmission `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSub.Body.Bytes(), &subResp)))

	wGrade := env.doJSON(http.MethodPut, "/api/v1/lms/submissions/"+subResp.Data.ID+"/grade", guruMathTok, map[string]any{
		"score": 95, "feedback": "Sangat baik!", "status": "graded",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wGrade.Code, wGrade.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryAssignmentGraded))
	assert.Equal(t, 1, countNotifs(env.IDs["parentA1"], models.NotificationCategoryAssignmentGraded))
	assert.Equal(t, 0, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryAssignmentGraded), "classmate must NOT receive another student's grade notification")
	assert.Equal(t, "/kelas/"+env.IDs["taMath"]+"?tab=assignments", notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryAssignmentGraded))

	// --- Trigger 5: CBT exam published -> students + parents ---
	wQ := env.doJSON(http.MethodPost, "/api/v1/cbt/questions", guruMathTok, map[string]any{
		"subject_id": env.IDs["subjMath"], "question_type": "true_false",
		"stem_html": "<p>2+2=4</p>", "answer_key_json": map[string]any{"value": true}, "default_points": 10,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wQ.Code, wQ.Body.String()))
	var qResp struct {
		Data models.CBTQuestion `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wQ.Body.Bytes(), &qResp)))

	wExam := env.doJSON(http.MethodPost, "/api/v1/cbt/classrooms/"+env.IDs["taMath"]+"/exams", guruMathTok, map[string]any{
		"title": "Ujian Tengah Semester", "duration_minutes": 45,
		"opens_at": now.Add(1 * time.Hour), "closes_at": now.Add(4 * time.Hour),
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wExam.Code, wExam.Body.String()))
	var examResp struct {
		Data models.CBTExam `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wExam.Body.Bytes(), &examResp)))

	wSetQ := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID+"/questions", guruMathTok, map[string]any{
		"items": []map[string]any{{"question_id": qResp.Data.ID, "points": 10}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSetQ.Code, wSetQ.Body.String()))
	assert.Equal(t, 0, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryCBTPublished))

	wExamPub := env.doJSON(http.MethodPut, "/api/v1/cbt/exams/"+examResp.Data.ID, guruMathTok, map[string]any{
		"status": "published",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wExamPub.Code, wExamPub.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryCBTPublished))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryCBTPublished))
	assert.Equal(t, 1, countNotifs(env.IDs["parentA1"], models.NotificationCategoryCBTPublished))
	assert.Equal(t, "/cbt/"+examResp.Data.ID, notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryCBTPublished))

	// --- Trigger 6: Report card finalized -> each newly finalized student + parents ---
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["schools"] {
		if valStr(row["id"]) == sidA {
			row["npsn"] = "20201234"
			row["address"] = "Jl. Merdeka No. 1"
			row["principal_name"] = "Drs. Kepala Sekolah"
			row["report_date"] = "2026-12-20"
		}
	}
	env.Store.mu.Unlock()
	for _, stID := range []string{env.IDs["studentA1"], env.IDs["studentA2"], studentNoUserID} {
		for _, pair := range [][2]string{{env.IDs["taMath"], env.IDs["subjMath"]}, {env.IDs["taIPA"], env.IDs["subjIPA"]}} {
			env.Store.seedRow("subject_final_grades", map[string]driver.Value{
				"id": uuid.NewString(), "school_id": sidA, "teaching_assignment_id": pair[0],
				"student_id": stID, "subject_id": pair[1], "academic_year": "2026/2027", "semester": int64(1),
				"final_score": float64(86), "final_score_rounded": float64(86), "final_description": "Menunjukkan penguasaan yang baik.",
			})
		}
		env.Store.seedRow("attendances", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "student_id": stID,
			"academic_year": "2026/2027", "semester": int64(1),
			"present_days": int64(20), "sick_days": int64(0), "permission_days": int64(0), "absent_days": int64(0),
		})
		env.Store.seedRow("report_notes", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "student_id": stID,
			"academic_year": "2026/2027", "semester": int64(1), "homeroom_comment": "Terus tingkatkan semangat belajar.",
		})
	}

	wFin := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wFin.Code, wFin.Body.String()))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryReportFinalized))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA2U"], models.NotificationCategoryReportFinalized))
	assert.Equal(t, 1, countNotifs(env.IDs["parentA1"], models.NotificationCategoryReportFinalized))
	assert.Equal(t, "/reports", notifActionURL(env.IDs["siswaA1U"], models.NotificationCategoryReportFinalized))
	assert.Equal(t, "/reports", notifActionURL(env.IDs["parentA1"], models.NotificationCategoryReportFinalized))

	// Re-finalizing already finalized reports MUST NOT emit duplicate notifications
	wFinAgain := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wFinAgain.Code))
	assert.Equal(t, 1, countNotifs(env.IDs["siswaA1U"], models.NotificationCategoryReportFinalized))

	// --- Test GET /api/v1/notifications + pagination + unread_only + mark read + anti-IDOR + read-all ---
	// siswaA1U should have 6 notifications total (material, announcement, assignment, graded, cbt, report)
	wList := env.doJSON(http.MethodGet, "/api/v1/notifications?unread_only=true&limit=2&offset=0", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wList.Code, wList.Body.String()))
	var listResp struct {
		Data []models.Notification `json:"data"`
		Meta struct {
			Offset      int   `json:"offset"`
			Limit       int   `json:"limit"`
			Total       int64 `json:"total"`
			UnreadCount int64 `json:"unread_count"`
		} `json:"meta"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wList.Body.Bytes(), &listResp)))
	assert.Equal(t, int64(6), listResp.Meta.Total)
	assert.Equal(t, int64(6), listResp.Meta.UnreadCount)
	mustAssert(t, assert.Len(t, listResp.Data, 2))

	firstNotifID := listResp.Data[0].ID

	// Anti-IDOR: siswaA2U probing siswaA1U's notification -> 404
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodPut, "/api/v1/notifications/"+firstNotifID+"/read", siswa2Tok, nil).Code)
	// Anti-IDOR: School B user probing School A notification -> 404
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodPut, "/api/v1/notifications/"+firstNotifID+"/read", adminBTok, nil).Code)

	// Owner marks single notification read -> 200 OK, unread_count drops to 5
	wReadOne := env.doJSON(http.MethodPut, "/api/v1/notifications/"+firstNotifID+"/read", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wReadOne.Code, wReadOne.Body.String()))
	var readOneResp struct {
		Data models.Notification `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReadOne.Body.Bytes(), &readOneResp)))
	assert.True(t, readOneResp.Data.IsRead)
	assert.NotNil(t, readOneResp.Data.ReadAt)

	wAfterOne := env.doJSON(http.MethodGet, "/api/v1/notifications?unread_only=true", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wAfterOne.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAfterOne.Body.Bytes(), &listResp)))
	assert.Equal(t, int64(5), listResp.Meta.UnreadCount)
	assert.Equal(t, int64(5), listResp.Meta.Total)

	// Mark all read for siswaA1U -> updated == 5, unread_count == 0; parentA1 unaffected!
	wReadAll := env.doJSON(http.MethodPut, "/api/v1/notifications/read-all", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wReadAll.Code, wReadAll.Body.String()))
	var readAllResp struct {
		Data struct {
			Updated     int64 `json:"updated"`
			UnreadCount int64 `json:"unread_count"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReadAll.Body.Bytes(), &readAllResp)))
	assert.Equal(t, int64(5), readAllResp.Data.Updated)
	assert.Equal(t, int64(0), readAllResp.Data.UnreadCount)

	// Parent still has 5 unread notifications (announcement, assignment, graded, cbt, report)
	wParentNotifs := env.doJSON(http.MethodGet, "/api/v1/notifications?unread_only=true", parentTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wParentNotifs.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wParentNotifs.Body.Bytes(), &listResp)))
	assert.Equal(t, int64(5), listResp.Meta.UnreadCount)

	// --- PG16 strict JSONB safety check: omitted metadata must store nil, never "" ---
	insertNotificationsBestEffort(env.DB, sidA, []notificationRecipient{{UserID: env.IDs["siswaA1U"], Role: auth.RoleSiswa}}, NotificationPayload{
		Category: models.NotificationCategorySystem,
		Title:    "Tanpa Metadata",
		Body:     "Cek NULL jsonb",
	})
	foundNilMeta := false
	for _, row := range env.Store.rows("notifications") {
		if valStr(row["title"]) == "Tanpa Metadata" {
			assert.Nil(t, row["metadata_json"], "omitted metadata_json MUST be SQL NULL (nil), never empty string")
			foundNilMeta = true
		}
	}
	assert.True(t, foundNilMeta)

	// --- Test FCM Device Token Registry (POST / DELETE /api/v1/devices/fcm-token) ---
	// Invalid platform -> 422
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"platform": "windows", "fcm_token": "tok-abc-123",
	}).Code)

	// First register -> 201 Created
	wReg1 := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"platform": "android", "fcm_token": "fcm-token-siswa1-xyz", "device_label": "Pixel 8",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wReg1.Code, wReg1.Body.String()))
	var fcmResp struct {
		Data models.UserDeviceToken `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReg1.Body.Bytes(), &fcmResp)))
	firstTokID := fcmResp.Data.ID
	assert.Equal(t, "android", fcmResp.Data.Platform)
	assert.Equal(t, "Pixel 8", fcmResp.Data.DeviceLabel)

	// Idempotent refresh same token -> 200 OK, same ID, updated label
	wReg2 := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"platform": "android", "fcm_token": "fcm-token-siswa1-xyz", "device_label": "Pixel 8 Pro",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wReg2.Code, wReg2.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReg2.Body.Bytes(), &fcmResp)))
	assert.Equal(t, firstTokID, fcmResp.Data.ID)
	assert.Equal(t, "Pixel 8 Pro", fcmResp.Data.DeviceLabel)

	// Cross-user cannot revoke siswa1's token -> revoked == 0
	wCrossRevoke := env.doJSON(http.MethodDelete, "/api/v1/devices/fcm-token", siswa2Tok, map[string]any{
		"fcm_token": "fcm-token-siswa1-xyz",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wCrossRevoke.Code))
	var revResp struct {
		Data struct {
			Revoked int64 `json:"revoked"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wCrossRevoke.Body.Bytes(), &revResp)))
	assert.Equal(t, int64(0), revResp.Data.Revoked)

	// Owner revokes token -> revoked == 1
	wRev1 := env.doJSON(http.MethodDelete, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"fcm_token": "fcm-token-siswa1-xyz",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRev1.Code, wRev1.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRev1.Body.Bytes(), &revResp)))
	assert.Equal(t, int64(1), revResp.Data.Revoked)

	// Second revoke is idempotent -> revoked == 0
	wRev2 := env.doJSON(http.MethodDelete, "/api/v1/devices/fcm-token?fcm_token=fcm-token-siswa1-xyz", siswa1Tok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wRev2.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wRev2.Body.Bytes(), &revResp)))
	assert.Equal(t, int64(0), revResp.Data.Revoked)

	// Re-registering after revoke creates a new active row -> 201 Created
	wReg3 := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"platform": "ios", "fcm_token": "fcm-token-siswa1-xyz", "device_label": "iPhone 15",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wReg3.Code, wReg3.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wReg3.Body.Bytes(), &fcmResp)))
	assert.NotEqual(t, firstTokID, fcmResp.Data.ID)
	assert.Equal(t, "ios", fcmResp.Data.Platform)
}

func TestFase4_FCMToken_SharedDeviceRevokesPreviousUser(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]
	sidB := env.IDs["schoolB"]

	siswa1Tok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)
	siswa2Tok := env.jwtFor(t, env.IDs["siswaA2U"], "siswa.a2", auth.RoleSiswa, sidA)
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, sidB)

	const sharedToken = "fcm-shared-device-token-uu-pdp-001"

	// 1. User A registers device token -> 201 Created, active
	wA := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa1Tok, map[string]any{
		"platform": "android", "fcm_token": sharedToken, "device_label": "Shared Family Tablet",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wA.Code, wA.Body.String()))
	var respA struct {
		Data models.UserDeviceToken `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wA.Body.Bytes(), &respA)))
	assert.Nil(t, respA.Data.RevokedAt)

	// 2. User B logs in on the SAME shared device and registers the same fcm_token -> 201 Created
	wB := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", siswa2Tok, map[string]any{
		"platform": "android", "fcm_token": sharedToken, "device_label": "Shared Family Tablet",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wB.Code, wB.Body.String()))
	var respB struct {
		Data models.UserDeviceToken `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wB.Body.Bytes(), &respB)))
	assert.NotEqual(t, respA.Data.ID, respB.Data.ID)
	assert.Nil(t, respB.Data.RevokedAt)

	// 3. F4-SEC-07: User A's row MUST be immediately soft-revoked; only User B remains active!
	var rowA, rowB models.UserDeviceToken
	mustAssert(t, assert.NoError(t, env.DB.Where("id = ?", respA.Data.ID).First(&rowA).Error()))
	mustAssert(t, assert.NoError(t, env.DB.Where("id = ?", respB.Data.ID).First(&rowB).Error()))
	assert.NotNil(t, rowA.RevokedAt, "previous user's active FCM token on shared device must be revoked")
	assert.Nil(t, rowB.RevokedAt, "new user's FCM token must remain active")

	// 4. Cross-school shared device registration by adminB ALSO revokes User B's row
	wC := env.doJSON(http.MethodPost, "/api/v1/devices/fcm-token", adminBTok, map[string]any{
		"platform": "android", "fcm_token": sharedToken, "device_label": "Shared Tablet School B",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wC.Code, wC.Body.String()))
	var rowBAfter models.UserDeviceToken
	mustAssert(t, assert.NoError(t, env.DB.Where("id = ?", respB.Data.ID).First(&rowBAfter).Error()))
	assert.NotNil(t, rowBAfter.RevokedAt, "cross-school shared device registration must revoke prior active row")
}
