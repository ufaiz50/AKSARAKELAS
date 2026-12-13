package api

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// portalNow allows deterministic clock injection in tests; defaults to cbtNow/time.Now.
var portalNow = func() time.Time { return cbtNow().UTC() }

type portalRepository struct {
	DB database.Database
}

func NewPortalRepository(db database.Database) *portalRepository {
	return &portalRepository{DB: db}
}

type portalStudentSummaryDTO struct {
	ID         string  `json:"id"`
	Nama       string  `json:"nama"`
	NIS        string  `json:"nis,omitempty"`
	NISN       string  `json:"nisn,omitempty"`
	ClassID    *string `json:"class_id,omitempty"`
	ClassName  string  `json:"class_name,omitempty"`
	GradeLevel *int16  `json:"grade_level,omitempty"`
	Fase       string  `json:"fase,omitempty"`
	Foto       string  `json:"foto,omitempty"`
}

type portalTermDTO struct {
	AcademicYearID string `json:"academic_year_id,omitempty"`
	AcademicYear   string `json:"academic_year,omitempty"`
	SemesterID     string `json:"semester_id,omitempty"`
	SemesterName   string `json:"semester_name,omitempty"`
	SemesterOrder  int    `json:"semester_order,omitempty"`
}

type portalScheduleItemDTO struct {
	ID                   string `json:"id"`
	TeachingAssignmentID string `json:"teaching_assignment_id"`
	SubjectID            string `json:"subject_id"`
	SubjectTitle         string `json:"subject_title"`
	TeacherName          string `json:"teacher_name"`
	DayOfWeek            int16  `json:"day_of_week"`
	StartTime            string `json:"start_time"`
	EndTime              string `json:"end_time"`
	Room                 string `json:"room,omitempty"`
}

type portalUpcomingAssignmentDTO struct {
	ID                   string     `json:"id"`
	TeachingAssignmentID string     `json:"teaching_assignment_id"`
	SubjectID            string     `json:"subject_id"`
	SubjectTitle         string     `json:"subject_title"`
	Title                string     `json:"title"`
	AssessmentCategory   string     `json:"assessment_category"`
	MaxScore             float64    `json:"max_score"`
	DueAt                *time.Time `json:"due_at,omitempty"`
	AllowLate            bool       `json:"allow_late"`
	SubmissionStatus     string     `json:"submission_status"`
	IsOverdue            bool       `json:"is_overdue"`
	Score                *float64   `json:"score,omitempty"`
}

type portalUpcomingCBTExamDTO struct {
	ID                   string    `json:"id"`
	TeachingAssignmentID string    `json:"teaching_assignment_id"`
	SubjectID            string    `json:"subject_id"`
	SubjectTitle         string    `json:"subject_title"`
	Title                string    `json:"title"`
	AssessmentCategory   string    `json:"assessment_category"`
	DurationMinutes      int       `json:"duration_minutes"`
	OpensAt              time.Time `json:"opens_at"`
	ClosesAt             time.Time `json:"closes_at"`
	MaxAttempts          int       `json:"max_attempts"`
	RequireSessionToken  bool      `json:"require_session_token"`
	ShowResultMode       string    `json:"show_result_mode"`
	Status               string    `json:"status"`
	AttemptStatus        string    `json:"attempt_status"`
	AttemptsUsed         int       `json:"attempts_used"`
}

type portalRecentGradeDTO struct {
	Source               string    `json:"source"` // "lms_assignment" or "cbt_exam"
	EntityID             string    `json:"entity_id"`
	TeachingAssignmentID string    `json:"teaching_assignment_id"`
	SubjectID            string    `json:"subject_id"`
	SubjectTitle         string    `json:"subject_title"`
	Title                string    `json:"title"`
	Score                float64   `json:"score"`
	MaxScore             float64   `json:"max_score"`
	GradedAt             time.Time `json:"graded_at"`
}

type portalAttendanceSummaryDTO struct {
	Hadir int `json:"hadir"`
	Sakit int `json:"sakit"`
	Izin  int `json:"izin"`
	Alfa  int `json:"alfa"`
}

type portalFinalizedReportDTO struct {
	ReportCardID    string     `json:"report_card_id"`
	AcademicYear    string     `json:"academic_year"`
	Semester        int        `json:"semester"`
	FinalizedAt     *time.Time `json:"finalized_at,omitempty"`
	SnapshotHash    string     `json:"snapshot_hash,omitempty"`
	SnapshotVersion int        `json:"snapshot_version"`
}

type studentPortalOverviewDTO struct {
	Student             portalStudentSummaryDTO       `json:"student"`
	Term                portalTermDTO                 `json:"term"`
	TodaySchedule       []portalScheduleItemDTO       `json:"today_schedule"`
	UpcomingAssignments []portalUpcomingAssignmentDTO `json:"upcoming_assignments"`
	UpcomingCBTExams    []portalUpcomingCBTExamDTO    `json:"upcoming_cbt_exams"`
	RecentGrades        []portalRecentGradeDTO        `json:"recent_grades"`
	AttendanceSummary   portalAttendanceSummaryDTO    `json:"attendance_summary"`
	FinalizedReports    []portalFinalizedReportDTO    `json:"finalized_reports"`
	UnreadNotifications int64                         `json:"unread_notifications"`
}

type parentPortalChildDTO struct {
	StudentID    string  `json:"student_id"`
	Nama         string  `json:"nama"`
	NIS          string  `json:"nis,omitempty"`
	NISN         string  `json:"nisn,omitempty"`
	ClassID      *string `json:"class_id,omitempty"`
	ClassName    string  `json:"class_name,omitempty"`
	Relationship string  `json:"relationship"`
	IsPrimary    bool    `json:"is_primary"`
}

func isoDayOfWeek(t time.Time) int16 {
	wd := int16(t.Weekday())
	if wd == 0 {
		return 7
	}
	return wd
}

func resolvePortalActiveTerm(db database.Database, schoolID, studentID string) (portalTermDTO, string) {
	var term portalTermDTO

	var ay models.AcademicYear
	if err := db.Where("school_id = ? AND is_active = ?", schoolID, true).First(&ay).Error(); err == nil {
		term.AcademicYearID = ay.ID
		term.AcademicYear = ay.Year

		var sem models.Semester
		if err := db.Where("school_id = ? AND academic_year_id = ? AND is_active = ?", schoolID, ay.ID, true).First(&sem).Error(); err == nil {
			term.SemesterID = sem.ID
			term.SemesterName = sem.Name
			term.SemesterOrder = sem.OrderNo
		} else {
			var fallbackSem models.Semester
			if err := db.Where("school_id = ? AND is_active = ?", schoolID, true).First(&fallbackSem).Error(); err == nil {
				term.SemesterID = fallbackSem.ID
				term.SemesterName = fallbackSem.Name
				term.SemesterOrder = fallbackSem.OrderNo
			}
		}
	}

	// Resolve student's active class ID using existing enrollment priority helper.
	sidCopy := schoolID
	classID := resolveStudentActiveClassID(db, &sidCopy, studentID, nil, term.AcademicYear, term.SemesterOrder)

	// If active AcademicYear was not configured, fall back to active enrollment term info.
	if term.AcademicYear == "" || term.SemesterOrder == 0 {
		var enr models.StudentEnrollment
		if err := db.Where("school_id = ? AND student_id = ? AND is_active = ?", schoolID, studentID, true).First(&enr).Error(); err == nil {
			if term.AcademicYear == "" {
				term.AcademicYear = enr.AcademicYear
			}
			if term.SemesterOrder == 0 {
				term.SemesterOrder = enr.Semester
			}
			if classID == "" {
				classID = strings.TrimSpace(enr.ClassID)
			}
		}
	}

	return term, classID
}

func buildStudentPortalOverview(
	db database.Database,
	schoolID string,
	studentID string,
	callerUserID string,
) (*studentPortalOverviewDTO, error) {
	var student models.Student
	if err := db.Where("id = ? AND school_id = ?", studentID, schoolID).First(&student).Error(); err != nil {
		return nil, err
	}

	now := portalNow().UTC()
	term, classID := resolvePortalActiveTerm(db, schoolID, student.ID)

	studentSummary := portalStudentSummaryDTO{
		ID:   student.ID,
		Nama: student.Nama,
		NIS:  student.NIS,
		NISN: student.NISN,
		Foto: student.Foto,
	}
	if classID != "" {
		cid := classID
		studentSummary.ClassID = &cid
		var cls models.Class
		if err := db.Where("id = ? AND school_id = ?", classID, schoolID).First(&cls).Error(); err == nil {
			studentSummary.ClassName = cls.Name
			studentSummary.GradeLevel = cls.GradeLevel
			if cls.Fase != nil {
				studentSummary.Fase = strings.TrimSpace(*cls.Fase)
			}
		}
	} else if student.ClassID != nil && strings.TrimSpace(*student.ClassID) != "" {
		studentSummary.ClassID = student.ClassID
	}

	// Load active teaching assignments for student's class (scoped to active term when available).
	var tas []models.TeachingAssignment
	if classID != "" {
		taQ := db.Model(&models.TeachingAssignment{}).
			Where("school_id = ? AND class_id = ? AND is_active = ?", schoolID, classID, true)
		if term.AcademicYearID != "" && term.SemesterID != "" {
			taQ = taQ.Where("academic_year_id = ? AND semester_id = ?", term.AcademicYearID, term.SemesterID)
		}
		_ = taQ.Find(&tas).Error
		// Fallback to any active TA in class if term filter matched nothing
		if len(tas) == 0 && term.AcademicYearID != "" {
			_ = db.Model(&models.TeachingAssignment{}).
				Where("school_id = ? AND class_id = ? AND is_active = ?", schoolID, classID, true).
				Find(&tas).Error
		}
	}

	taByID := make(map[string]models.TeachingAssignment, len(tas))
	taIDs := make([]string, 0, len(tas))
	subjectIDs := make([]string, 0, len(tas))
	teacherIDs := make([]string, 0, len(tas))
	for _, ta := range tas {
		taByID[ta.ID] = ta
		taIDs = append(taIDs, ta.ID)
		if strings.TrimSpace(ta.SubjectID) != "" {
			subjectIDs = append(subjectIDs, ta.SubjectID)
		}
		if strings.TrimSpace(ta.TeacherID) != "" {
			teacherIDs = append(teacherIDs, ta.TeacherID)
		}
	}
	subjectIDs = dedupStrings(subjectIDs)
	teacherIDs = dedupStrings(teacherIDs)

	// Load subject titles and sanitized teacher display names (nama_lengkap ONLY — no teacher PII).
	subjectTitles := map[string]string{}
	if len(subjectIDs) > 0 {
		var books []models.Book
		_ = db.Model(&models.Book{}).
			Where("school_id = ? AND id IN ?", schoolID, subjectIDs).
			Find(&books).Error
		for _, b := range books {
			subjectTitles[b.ID] = b.Title
		}
	}

	// 1. Today's Schedule
	todaySchedule := []portalScheduleItemDTO{}
	if classID != "" {
		todayDOW := isoDayOfWeek(now)
		var schedules []models.ClassSchedule
		sq := db.Model(&models.ClassSchedule{}).
			Where("school_id = ? AND class_id = ? AND day_of_week = ?", schoolID, classID, todayDOW)
		if term.AcademicYearID != "" && term.SemesterID != "" {
			sq = sq.Where("academic_year_id = ? AND semester_id = ?", term.AcademicYearID, term.SemesterID)
		}
		_ = sq.Find(&schedules).Error

		for _, sc := range schedules {
			if strings.TrimSpace(sc.TeacherID) != "" {
				teacherIDs = append(teacherIDs, sc.TeacherID)
			}
		}
		teacherIDs = dedupStrings(teacherIDs)

		teacherNames := map[string]string{}
		if len(teacherIDs) > 0 {
			var teachers []models.User
			_ = db.Model(&models.User{}).
				Select("id, nama_lengkap").
				Where("school_id = ? AND id IN ?", schoolID, teacherIDs).
				Find(&teachers).Error
			for _, t := range teachers {
				teacherNames[t.ID] = strings.TrimSpace(t.NamaLengkap)
			}
		}

		for _, sc := range schedules {
			subjID := ""
			subjTitle := ""
			if ta, ok := taByID[sc.TeachingAssignmentID]; ok {
				subjID = ta.SubjectID
				subjTitle = subjectTitles[ta.SubjectID]
			}
			todaySchedule = append(todaySchedule, portalScheduleItemDTO{
				ID:                   sc.ID,
				TeachingAssignmentID: sc.TeachingAssignmentID,
				SubjectID:            subjID,
				SubjectTitle:         subjTitle,
				TeacherName:          teacherNames[sc.TeacherID],
				DayOfWeek:            sc.DayOfWeek,
				StartTime:            sc.StartTime,
				EndTime:              sc.EndTime,
				Room:                 sc.Room,
			})
		}
		sort.Slice(todaySchedule, func(i, j int) bool {
			if todaySchedule[i].StartTime == todaySchedule[j].StartTime {
				return todaySchedule[i].ID < todaySchedule[j].ID
			}
			return todaySchedule[i].StartTime < todaySchedule[j].StartTime
		})
	}

	// 2. Upcoming Assignments + Graded Submissions (for recent_grades)
	upcomingAssignments := []portalUpcomingAssignmentDTO{}
	recentGrades := []portalRecentGradeDTO{}

	if len(taIDs) > 0 {
		var allAssignments []models.LMSAssignment
		_ = db.Model(&models.LMSAssignment{}).
			Where("school_id = ? AND teaching_assignment_id IN ?", schoolID, taIDs).
			Find(&allAssignments).Error

		asgnByID := make(map[string]models.LMSAssignment, len(allAssignments))
		for _, a := range allAssignments {
			asgnByID[a.ID] = a
		}

		var submissions []models.LMSAssignmentSubmission
		_ = db.Model(&models.LMSAssignmentSubmission{}).
			Where("school_id = ? AND student_id = ?", schoolID, student.ID).
			Find(&submissions).Error
		subByAsgnID := make(map[string]models.LMSAssignmentSubmission, len(submissions))
		for _, sub := range submissions {
			subByAsgnID[sub.AssignmentID] = sub
		}

		for _, a := range allAssignments {
			ta := taByID[a.TeachingAssignmentID]
			subjTitle := subjectTitles[ta.SubjectID]
			sub, hasSub := subByAsgnID[a.ID]

			if a.Status == models.LMSAssignmentStatusPublished {
				subStatus := "not_submitted"
				var scorePtr *float64
				if hasSub {
					subStatus = sub.Status
					if sub.Status == models.LMSSubmissionStatusGraded {
						scorePtr = sub.Score
					}
				}
				completed := subStatus == models.LMSSubmissionStatusSubmitted ||
					subStatus == models.LMSSubmissionStatusLate ||
					subStatus == models.LMSSubmissionStatusGraded
				isOverdue := a.DueAt != nil && now.After(a.DueAt.UTC()) && !completed

				upcomingAssignments = append(upcomingAssignments, portalUpcomingAssignmentDTO{
					ID:                   a.ID,
					TeachingAssignmentID: a.TeachingAssignmentID,
					SubjectID:            ta.SubjectID,
					SubjectTitle:         subjTitle,
					Title:                a.Title,
					AssessmentCategory:   a.AssessmentCategory,
					MaxScore:             a.MaxScore,
					DueAt:                a.DueAt,
					AllowLate:            a.AllowLate,
					SubmissionStatus:     subStatus,
					IsOverdue:            isOverdue,
					Score:                scorePtr,
				})
			}
		}

		// Order by due_at ASC NULLS LAST, then title ASC; cap at 15.
		sort.Slice(upcomingAssignments, func(i, j int) bool {
			di, dj := upcomingAssignments[i].DueAt, upcomingAssignments[j].DueAt
			if di == nil && dj == nil {
				return upcomingAssignments[i].Title < upcomingAssignments[j].Title
			}
			if di == nil {
				return false
			}
			if dj == nil {
				return true
			}
			if !di.Equal(*dj) {
				return di.Before(*dj)
			}
			return upcomingAssignments[i].Title < upcomingAssignments[j].Title
		})
		if len(upcomingAssignments) > 15 {
			upcomingAssignments = upcomingAssignments[:15]
		}

		// Collect graded assignment submissions for recent_grades.
		for _, sub := range submissions {
			if sub.Status != models.LMSSubmissionStatusGraded || sub.Score == nil {
				continue
			}
			asgn, ok := asgnByID[sub.AssignmentID]
			if !ok {
				continue
			}
			ta := taByID[asgn.TeachingAssignmentID]
			gradedAt := sub.UpdatedAt
			if sub.GradedAt != nil {
				gradedAt = sub.GradedAt.UTC()
			}
			recentGrades = append(recentGrades, portalRecentGradeDTO{
				Source:               "lms_assignment",
				EntityID:             asgn.ID,
				TeachingAssignmentID: asgn.TeachingAssignmentID,
				SubjectID:            ta.SubjectID,
				SubjectTitle:         subjectTitles[ta.SubjectID],
				Title:                asgn.Title,
				Score:                *sub.Score,
				MaxScore:             asgn.MaxScore,
				GradedAt:             gradedAt,
			})
		}
	}

	// 3. Upcoming CBT Exams + CBT Recent Grades (strictly respecting show_result_mode & ZERO answer keys!)
	upcomingCBTExams := []portalUpcomingCBTExamDTO{}
	if len(taIDs) > 0 {
		var allExams []models.CBTExam
		_ = db.Model(&models.CBTExam{}).
			Where("school_id = ? AND teaching_assignment_id IN ?", schoolID, taIDs).
			Find(&allExams).Error

		examByID := make(map[string]models.CBTExam, len(allExams))
		examIDs := make([]string, 0, len(allExams))
		for _, ex := range allExams {
			examByID[ex.ID] = ex
			examIDs = append(examIDs, ex.ID)
		}

		var attempts []models.CBTAttempt
		if len(examIDs) > 0 {
			_ = db.Model(&models.CBTAttempt{}).
				Where("school_id = ? AND student_id = ? AND exam_id IN ?", schoolID, student.ID, examIDs).
				Find(&attempts).Error
		}

		attemptsByExam := map[string][]models.CBTAttempt{}
		for _, att := range attempts {
			attemptsByExam[att.ExamID] = append(attemptsByExam[att.ExamID], att)
		}

		cutoff := now.Add(-24 * time.Hour)
		for _, ex := range allExams {
			if ex.Status != models.CBTExamStatusPublished {
				continue
			}
			if ex.ClosesAt.UTC().Before(cutoff) {
				continue
			}
			ta := taByID[ex.TeachingAssignmentID]
			exAttempts := attemptsByExam[ex.ID]
			attemptStatus := "not_started"
			if len(exAttempts) > 0 {
				sort.Slice(exAttempts, func(i, j int) bool { return exAttempts[i].AttemptNo < exAttempts[j].AttemptNo })
				attemptStatus = exAttempts[len(exAttempts)-1].Status
			}
			upcomingCBTExams = append(upcomingCBTExams, portalUpcomingCBTExamDTO{
				ID:                   ex.ID,
				TeachingAssignmentID: ex.TeachingAssignmentID,
				SubjectID:            ta.SubjectID,
				SubjectTitle:         subjectTitles[ta.SubjectID],
				Title:                ex.Title,
				AssessmentCategory:   ex.AssessmentCategory,
				DurationMinutes:      ex.DurationMinutes,
				OpensAt:              ex.OpensAt,
				ClosesAt:             ex.ClosesAt,
				MaxAttempts:          ex.MaxAttempts,
				RequireSessionToken:  ex.RequireSessionToken,
				ShowResultMode:       ex.ShowResultMode,
				Status:               ex.Status,
				AttemptStatus:        attemptStatus,
				AttemptsUsed:         len(exAttempts),
			})
		}
		sort.Slice(upcomingCBTExams, func(i, j int) bool {
			if !upcomingCBTExams[i].OpensAt.Equal(upcomingCBTExams[j].OpensAt) {
				return upcomingCBTExams[i].OpensAt.Before(upcomingCBTExams[j].OpensAt)
			}
			return upcomingCBTExams[i].Title < upcomingCBTExams[j].Title
		})
		if len(upcomingCBTExams) > 15 {
			upcomingCBTExams = upcomingCBTExams[:15]
		}

		// Add CBT attempts to recent_grades ONLY when exam.ShowResultMode permits score visibility.
		for _, att := range attempts {
			if att.Status == models.CBTAttemptStatusInProgress || att.FinalScore == nil {
				continue
			}
			ex, ok := examByID[att.ExamID]
			if !ok {
				continue
			}
			canShowScore := ex.ShowResultMode == models.CBTShowResultAfterSubmit ||
				(ex.ShowResultMode == models.CBTShowResultAfterClose && now.After(ex.ClosesAt.UTC()))
			if !canShowScore {
				continue
			}
			ta := taByID[ex.TeachingAssignmentID]
			gradedAt := att.UpdatedAt
			if att.SubmittedAt != nil {
				gradedAt = att.SubmittedAt.UTC()
			}
			recentGrades = append(recentGrades, portalRecentGradeDTO{
				Source:               "cbt_exam",
				EntityID:             ex.ID,
				TeachingAssignmentID: ex.TeachingAssignmentID,
				SubjectID:            ta.SubjectID,
				SubjectTitle:         subjectTitles[ta.SubjectID],
				Title:                ex.Title,
				Score:                *att.FinalScore,
				MaxScore:             100,
				GradedAt:             gradedAt,
			})
		}
	}

	sort.Slice(recentGrades, func(i, j int) bool {
		if !recentGrades[i].GradedAt.Equal(recentGrades[j].GradedAt) {
			return recentGrades[i].GradedAt.After(recentGrades[j].GradedAt)
		}
		return recentGrades[i].EntityID > recentGrades[j].EntityID
	})
	if len(recentGrades) > 10 {
		recentGrades = recentGrades[:10]
	}

	// 4. Attendance Summary for active term (LMS attendance with fallback to attendances table)
	attSummary := computePortalAttendanceSummary(db, schoolID, student.ID, classID, term)

	// 5. Finalized Reports
	finalizedReports := []portalFinalizedReportDTO{}
	var reports []models.ReportCard
	_ = db.Model(&models.ReportCard{}).
		Where("school_id = ? AND student_id = ? AND status = ?", schoolID, student.ID, models.ReportCardFinalized).
		Find(&reports).Error
	for _, rc := range reports {
		finalizedReports = append(finalizedReports, portalFinalizedReportDTO{
			ReportCardID:    rc.ID,
			AcademicYear:    rc.AcademicYear,
			Semester:        rc.Semester,
			FinalizedAt:     rc.FinalizedAt,
			SnapshotHash:    rc.SnapshotHash,
			SnapshotVersion: rc.SnapshotVersion,
		})
	}
	sort.Slice(finalizedReports, func(i, j int) bool {
		if finalizedReports[i].AcademicYear != finalizedReports[j].AcademicYear {
			return finalizedReports[i].AcademicYear > finalizedReports[j].AcademicYear
		}
		return finalizedReports[i].Semester > finalizedReports[j].Semester
	})

	// 6. Unread Notifications for caller user
	var unreadCount int64
	if isValidUUID(callerUserID) {
		_ = db.Model(&models.Notification{}).
			Where("school_id = ? AND recipient_user_id = ? AND is_read = ?", schoolID, callerUserID, false).
			Count(&unreadCount).Error
	}

	return &studentPortalOverviewDTO{
		Student:             studentSummary,
		Term:                term,
		TodaySchedule:       todaySchedule,
		UpcomingAssignments: upcomingAssignments,
		UpcomingCBTExams:    upcomingCBTExams,
		RecentGrades:        recentGrades,
		AttendanceSummary:   attSummary,
		FinalizedReports:    finalizedReports,
		UnreadNotifications: unreadCount,
	}, nil
}

func computePortalAttendanceSummary(
	db database.Database,
	schoolID, studentID, classID string,
	term portalTermDTO,
) portalAttendanceSummaryDTO {
	var summary portalAttendanceSummaryDTO

	hasLMSData := false
	if classID != "" {
		var sessions []models.LMSAttendanceSession
		sq := db.Model(&models.LMSAttendanceSession{}).
			Where("school_id = ? AND class_id = ?", schoolID, classID)
		if term.AcademicYearID != "" && term.SemesterID != "" {
			sq = sq.Where("academic_year_id = ? AND semester_id = ?", term.AcademicYearID, term.SemesterID)
		}
		_ = sq.Find(&sessions).Error

		if len(sessions) > 0 {
			homeroomIDs := make([]string, 0, len(sessions))
			subjectDateByID := map[string]string{}
			subjectIDs := make([]string, 0, len(sessions))
			for _, s := range sessions {
				if s.Scope == models.LMSAttendanceScopeHomeroomDaily {
					homeroomIDs = append(homeroomIDs, s.ID)
				} else {
					sd, _ := normalizeISODate(s.SessionDate)
					subjectDateByID[s.ID] = sd
					subjectIDs = append(subjectIDs, s.ID)
				}
			}

			if len(homeroomIDs) > 0 {
				var recs []models.LMSAttendanceRecord
				_ = db.Model(&models.LMSAttendanceRecord{}).
					Where("school_id = ? AND student_id = ? AND attendance_session_id IN ?", schoolID, studentID, homeroomIDs).
					Find(&recs).Error
				if len(recs) > 0 {
					hasLMSData = true
					for _, r := range recs {
						switch r.Status {
						case models.LMSAttendanceStatusHadir:
							summary.Hadir++
						case models.LMSAttendanceStatusSakit:
							summary.Sakit++
						case models.LMSAttendanceStatusIzin:
							summary.Izin++
						case models.LMSAttendanceStatusAlfa:
							summary.Alfa++
						}
					}
				}
			}

			if !hasLMSData && len(subjectIDs) > 0 {
				var recs []models.LMSAttendanceRecord
				_ = db.Model(&models.LMSAttendanceRecord{}).
					Where("school_id = ? AND student_id = ? AND attendance_session_id IN ?", schoolID, studentID, subjectIDs).
					Find(&recs).Error
				if len(recs) > 0 {
					hasLMSData = true
					dailyBest := map[string]string{}
					for _, r := range recs {
						dt := subjectDateByID[r.AttendanceSessionID]
						if dt == "" {
							dt = r.AttendanceSessionID
						}
						if attendancePrecedenceRank(r.Status) > attendancePrecedenceRank(dailyBest[dt]) {
							dailyBest[dt] = r.Status
						}
					}
					for _, st := range dailyBest {
						switch st {
						case models.LMSAttendanceStatusHadir:
							summary.Hadir++
						case models.LMSAttendanceStatusSakit:
							summary.Sakit++
						case models.LMSAttendanceStatusIzin:
							summary.Izin++
						case models.LMSAttendanceStatusAlfa:
							summary.Alfa++
						}
					}
				}
			}
		}
	}

	// Fallback to semester attendances table when no LMS attendance sessions/records exist.
	if !hasLMSData && term.AcademicYear != "" && term.SemesterOrder > 0 {
		var att models.Attendance
		if err := db.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?",
			schoolID, studentID, term.AcademicYear, term.SemesterOrder).First(&att).Error(); err == nil {
			summary.Hadir = att.PresentDays
			summary.Sakit = att.SickDays
			summary.Izin = att.PermissionDays
			summary.Alfa = att.AbsentDays
		}
	}

	return summary
}

// StudentOverview handles GET /api/v1/portal/student/overview (siswa ONLY).
func (r *portalRepository) StudentOverview(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role != auth.RoleSiswa {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: siswa role required"})
		return
	}
	// Strictly block student session tokens (cbt_exam / lms_class / lms_assignment).
	if strings.TrimSpace(actor.TokenScope) != "" || strings.TrimSpace(actor.SessionID) != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak memiliki izin mengakses portal siswa"})
		return
	}
	if actor.SchoolID == nil || !isValidUUID(*actor.SchoolID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "school context is required"})
		return
	}

	studentID, err := resolveActorStudentID(ctxDB, actor)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student identity"})
		return
	}
	if studentID == "" {
		c.JSON(http.StatusNotFound, gin.H{"error": "student profile not found"})
		return
	}

	overview, err := buildStudentPortalOverview(ctxDB, strings.TrimSpace(*actor.SchoolID), studentID, actor.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student profile not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build student portal overview"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": overview})
}

// ParentOverview handles GET /api/v1/portal/parent/overview (orang_tua ONLY).
func (r *portalRepository) ParentOverview(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	if actor.Role != auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: orang_tua role required"})
		return
	}
	if strings.TrimSpace(actor.TokenScope) != "" || strings.TrimSpace(actor.SessionID) != "" {
		c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa tidak memiliki izin mengakses portal orang tua"})
		return
	}
	if !isValidUUID(actor.UserID) || actor.SchoolID == nil || !isValidUUID(*actor.SchoolID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "parent identity and school context are required"})
		return
	}

	schoolID := strings.TrimSpace(*actor.SchoolID)

	var links []models.ParentStudentLink
	if err := ctxDB.Model(&models.ParentStudentLink{}).
		Where("school_id = ? AND parent_user_id = ?", schoolID, actor.UserID).
		Find(&links).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load linked children"})
		return
	}
	sort.Slice(links, func(i, j int) bool {
		if links[i].IsPrimary != links[j].IsPrimary {
			return links[i].IsPrimary
		}
		if !links[i].CreatedAt.Equal(links[j].CreatedAt) {
			return links[i].CreatedAt.Before(links[j].CreatedAt)
		}
		return links[i].ID < links[j].ID
	})

	requestedStudentID := strings.TrimSpace(c.Query("student_id"))

	if len(links) == 0 {
		if requestedStudentID != "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"children":            []parentPortalChildDTO{},
				"selected_student_id": "",
				"overview":            nil,
			},
		})
		return
	}

	linkedStudentIDs := make([]string, 0, len(links))
	linkByStudentID := make(map[string]models.ParentStudentLink, len(links))
	for _, lk := range links {
		linkedStudentIDs = append(linkedStudentIDs, lk.StudentID)
		linkByStudentID[lk.StudentID] = lk
	}

	var students []models.Student
	_ = ctxDB.Model(&models.Student{}).
		Where("school_id = ? AND id IN ?", schoolID, dedupStrings(linkedStudentIDs)).
		Find(&students).Error
	studentByID := make(map[string]models.Student, len(students))
	classIDs := make([]string, 0, len(students))
	for _, st := range students {
		studentByID[st.ID] = st
		if st.ClassID != nil && strings.TrimSpace(*st.ClassID) != "" {
			classIDs = append(classIDs, strings.TrimSpace(*st.ClassID))
		}
	}

	classNames := map[string]string{}
	if len(classIDs) > 0 {
		var classes []models.Class
		_ = ctxDB.Model(&models.Class{}).
			Where("school_id = ? AND id IN ?", schoolID, dedupStrings(classIDs)).
			Find(&classes).Error
		for _, cl := range classes {
			classNames[cl.ID] = cl.Name
		}
	}

	children := make([]parentPortalChildDTO, 0, len(links))
	linkedSet := map[string]bool{}
	for _, lk := range links {
		st, exists := studentByID[lk.StudentID]
		if !exists {
			continue
		}
		linkedSet[st.ID] = true
		cName := ""
		if st.ClassID != nil {
			cName = classNames[strings.TrimSpace(*st.ClassID)]
		}
		children = append(children, parentPortalChildDTO{
			StudentID:    st.ID,
			Nama:         st.Nama,
			NIS:          st.NIS,
			NISN:         st.NISN,
			ClassID:      st.ClassID,
			ClassName:    cName,
			Relationship: lk.Relationship,
			IsPrimary:    lk.IsPrimary,
		})
	}

	if len(children) == 0 {
		if requestedStudentID != "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusOK, gin.H{
			"data": gin.H{
				"children":            []parentPortalChildDTO{},
				"selected_student_id": "",
				"overview":            nil,
			},
		})
		return
	}

	selectedStudentID := children[0].StudentID
	if requestedStudentID != "" {
		// Anti-existence oracle: unlinked student (same school or cross-school) or invalid UUID -> 404.
		if !isValidUUID(requestedStudentID) || !linkedSet[requestedStudentID] {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		selectedStudentID = requestedStudentID
	}

	overview, err := buildStudentPortalOverview(ctxDB, schoolID, selectedStudentID, actor.UserID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build parent portal overview"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"children":            children,
			"selected_student_id": selectedStudentID,
			"overview":            overview,
		},
	})
}
