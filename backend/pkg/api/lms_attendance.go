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
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type lmsAttendanceRepository struct {
	DB database.Database
}

func NewLMSAttendanceRepository(db database.Database) *lmsAttendanceRepository {
	return &lmsAttendanceRepository{DB: db}
}

func isValidAttendanceStatus(s string) bool {
	switch s {
	case models.LMSAttendanceStatusHadir, models.LMSAttendanceStatusSakit, models.LMSAttendanceStatusIzin, models.LMSAttendanceStatusAlfa:
		return true
	default:
		return false
	}
}

// attendancePrecedenceRank defines deterministic daily precedence when rolling up multiple
// subject_session attendance records on the same date: hadir > sakit > izin > alfa.
func attendancePrecedenceRank(status string) int {
	switch status {
	case models.LMSAttendanceStatusHadir:
		return 4
	case models.LMSAttendanceStatusSakit:
		return 3
	case models.LMSAttendanceStatusIzin:
		return 2
	case models.LMSAttendanceStatusAlfa:
		return 1
	default:
		return 0
	}
}

func normalizeISODate(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 10 {
		trimmed = trimmed[:10]
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return "", false
	}
	return t.Format("2006-01-02"), true
}

// resolveActiveTokenSession loads the active StudentAccessSession when a siswa caller
// is authenticated via a token-session JWT. Returns (nil, true) for non-token-session callers.
func resolveActiveTokenSession(db database.Database, actor ActorContext) (*models.StudentAccessSession, bool) {
	if actor.Role != auth.RoleSiswa || strings.TrimSpace(actor.SessionID) == "" {
		return nil, true
	}
	var sess models.StudentAccessSession
	q := db.Where("id = ?", strings.TrimSpace(actor.SessionID))
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sess).Error(); err != nil {
		return nil, false
	}
	now := time.Now().UTC()
	if sess.Status != models.StudentSessionStatusActive || now.After(sess.ExpiresAt) {
		return nil, false
	}
	return &sess, true
}

// ListSessions handles GET /api/v1/lms/attendance/sessions
func (r *lmsAttendanceRepository) ListSessions(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	tokenSess, tokenSessOK := resolveActiveTokenSession(ctxDB, actor)
	if !tokenSessOK {
		c.JSON(http.StatusOK, gin.H{"data": []models.LMSAttendanceSession{}})
		return
	}

	q := ctxDB.Model(&models.LMSAttendanceSession{})
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if classID := strings.TrimSpace(c.Query("class_id")); classID != "" {
		q = q.Where("class_id = ?", classID)
	}
	if taID := strings.TrimSpace(c.Query("teaching_assignment_id")); taID != "" {
		q = q.Where("teaching_assignment_id = ?", taID)
	}
	if scope := strings.TrimSpace(c.Query("scope")); scope != "" {
		q = q.Where("scope = ?", scope)
	}
	if ayID := strings.TrimSpace(c.Query("academic_year_id")); ayID != "" {
		q = q.Where("academic_year_id = ?", ayID)
	}
	if semID := strings.TrimSpace(c.Query("semester_id")); semID != "" {
		q = q.Where("semester_id = ?", semID)
	}
	// F2-SEC-01: Restrict token-session attendance queries to session's class and optional TA.
	if tokenSess != nil {
		q = q.Where("class_id = ?", tokenSess.ClassID)
		if tokenSess.TeachingAssignmentID != nil && strings.TrimSpace(*tokenSess.TeachingAssignmentID) != "" {
			q = q.Where("scope = ? AND teaching_assignment_id = ?",
				models.LMSAttendanceScopeSubjectSession, strings.TrimSpace(*tokenSess.TeachingAssignmentID))
		}
	}

	var all []models.LMSAttendanceSession
	if err := q.Find(&all).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attendance sessions"})
		return
	}

	fromDate := strings.TrimSpace(c.Query("from"))
	toDate := strings.TrimSpace(c.Query("to"))

	visible := make([]models.LMSAttendanceSession, 0, len(all))
	for _, s := range all {
		sd, _ := normalizeISODate(s.SessionDate)
		if fromDate != "" && sd < fromDate {
			continue
		}
		if toDate != "" && sd > toDate {
			continue
		}
		if s.Scope == models.LMSAttendanceScopeSubjectSession && s.TeachingAssignmentID != nil {
			allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, *s.TeachingAssignmentID)
			if err != nil || !allowed {
				continue
			}
		} else {
			allowed, err := CanAccessClass(ctxDB, actor, s.ClassID)
			if err != nil || !allowed {
				continue
			}
		}
		visible = append(visible, s)
	}

	sort.Slice(visible, func(i, j int) bool {
		if visible[i].SessionDate != visible[j].SessionDate {
			return visible[i].SessionDate > visible[j].SessionDate
		}
		return visible[i].MeetingNo > visible[j].MeetingNo
	})

	c.JSON(http.StatusOK, gin.H{"data": visible})
}

type createAttendanceSessionRequest struct {
	SchoolID             *string `json:"school_id"`
	AcademicYearID       string  `json:"academic_year_id" binding:"required"`
	SemesterID           string  `json:"semester_id" binding:"required"`
	ClassID              string  `json:"class_id" binding:"required"`
	TeachingAssignmentID *string `json:"teaching_assignment_id"`
	Scope                string  `json:"scope" binding:"required"`
	SessionDate          string  `json:"session_date" binding:"required"`
	MeetingNo            int     `json:"meeting_no"`
	Topic                string  `json:"topic"`
}

// CreateSession handles POST /api/v1/lms/attendance/sessions
func (r *lmsAttendanceRepository) CreateSession(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	var req createAttendanceSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}
	if !isValidUUID(req.AcademicYearID) || !isValidUUID(req.SemesterID) || !isValidUUID(req.ClassID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid academic_year_id, semester_id, or class_id"})
		return
	}

	sessionDate, validDate := normalizeISODate(req.SessionDate)
	if !validDate {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_date must use YYYY-MM-DD format"})
		return
	}

	scope := strings.ToLower(strings.TrimSpace(req.Scope))
	taID := normalizeOptionalID(req.TeachingAssignmentID)
	meetingNo := req.MeetingNo
	if meetingNo <= 0 {
		meetingNo = 1
	}

	switch scope {
	case models.LMSAttendanceScopeHomeroomDaily:
		if taID != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "teaching_assignment_id must be omitted for homeroom_daily scope"})
			return
		}
		allowed, err := CanManageHomeroomClass(ctxDB, actor, req.ClassID)
		if err != nil || !allowed {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for homeroom_daily attendance"})
			return
		}
		// Check duplicate homeroom_daily for (school, class, date)
		var dupCount int64
		_ = ctxDB.Model(&models.LMSAttendanceSession{}).
			Where("school_id = ? AND class_id = ? AND scope = ? AND session_date = ?", *schoolID, req.ClassID, scope, sessionDate).
			Count(&dupCount).Error
		if dupCount > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "sesi presensi harian untuk kelas dan tanggal ini sudah ada"})
			return
		}

	case models.LMSAttendanceScopeSubjectSession:
		if taID == nil || !isValidUUID(*taID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "teaching_assignment_id is required for subject_session scope"})
			return
		}
		allowed, ta, err := CanManageTeachingAssignment(ctxDB, actor, *taID)
		if err != nil || !allowed || ta == nil {
			c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized for teaching_assignment_id"})
			return
		}
		if strings.TrimSpace(ta.ClassID) != strings.TrimSpace(req.ClassID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "teaching_assignment_id does not belong to class_id"})
			return
		}
		var dupCount int64
		_ = ctxDB.Model(&models.LMSAttendanceSession{}).
			Where("school_id = ? AND teaching_assignment_id = ? AND scope = ? AND session_date = ? AND meeting_no = ?", *schoolID, *taID, scope, sessionDate, meetingNo).
			Count(&dupCount).Error
		if dupCount > 0 {
			c.JSON(http.StatusConflict, gin.H{"error": "sesi presensi mapel untuk tanggal dan pertemuan ini sudah ada"})
			return
		}

	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "scope must be homeroom_daily or subject_session"})
		return
	}

	var recordedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		recordedBy = &uid
	}

	sess := models.LMSAttendanceSession{
		UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: uuid.NewString()},
		SchoolID:             strings.TrimSpace(*schoolID),
		AcademicYearID:       strings.TrimSpace(req.AcademicYearID),
		SemesterID:           strings.TrimSpace(req.SemesterID),
		ClassID:              strings.TrimSpace(req.ClassID),
		TeachingAssignmentID: taID,
		Scope:                scope,
		SessionDate:          sessionDate,
		MeetingNo:            meetingNo,
		Topic:                strings.TrimSpace(req.Topic),
		RecordedBy:           recordedBy,
	}

	if err := ctxDB.Create(&sess).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create attendance session"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": sess})
}

func (r *lmsAttendanceRepository) loadSessionForActor(c *gin.Context, requireWrite bool) (*models.LMSAttendanceSession, ActorContext, bool) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return nil, ActorContext{}, false
	}
	sessID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(sessID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
		return nil, actor, false
	}

	var sess models.LMSAttendanceSession
	q := ctxDB.Where("id = ?", sessID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
			return nil, actor, false
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&sess).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
		return nil, actor, false
	}

	if requireWrite {
		if sess.Scope == models.LMSAttendanceScopeSubjectSession && sess.TeachingAssignmentID != nil {
			allowed, _, err := CanManageTeachingAssignment(ctxDB, actor, *sess.TeachingAssignmentID)
			if err != nil || !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return nil, actor, false
			}
		} else {
			allowed, err := CanManageHomeroomClass(ctxDB, actor, sess.ClassID)
			if err != nil || !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
				return nil, actor, false
			}
		}
	} else {
		// F2-SEC-01: Enforce token-session class & optional TA lock on attendance session reads.
		tokenSess, tokenSessOK := resolveActiveTokenSession(ctxDB, actor)
		if !tokenSessOK {
			c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
			return nil, actor, false
		}
		if tokenSess != nil {
			if strings.TrimSpace(sess.ClassID) != strings.TrimSpace(tokenSess.ClassID) {
				c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
				return nil, actor, false
			}
			if tokenSess.TeachingAssignmentID != nil && strings.TrimSpace(*tokenSess.TeachingAssignmentID) != "" {
				if sess.Scope != models.LMSAttendanceScopeSubjectSession ||
					sess.TeachingAssignmentID == nil ||
					strings.TrimSpace(*sess.TeachingAssignmentID) != strings.TrimSpace(*tokenSess.TeachingAssignmentID) {
					c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
					return nil, actor, false
				}
			}
		}
		if sess.Scope == models.LMSAttendanceScopeSubjectSession && sess.TeachingAssignmentID != nil {
			allowed, _, err := CanAccessTeachingAssignment(ctxDB, actor, *sess.TeachingAssignmentID)
			if err != nil || !allowed {
				c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
				return nil, actor, false
			}
		} else {
			allowed, err := CanAccessClass(ctxDB, actor, sess.ClassID)
			if err != nil || !allowed {
				c.JSON(http.StatusNotFound, gin.H{"error": "attendance session not found"})
				return nil, actor, false
			}
		}
	}
	return &sess, actor, true
}

// GetSession handles GET /api/v1/lms/attendance/sessions/:id
// CRITICAL anti-IDOR: siswa & orang_tua see ONLY their own / linked child's record — NEVER classmates!
func (r *lmsAttendanceRepository) GetSession(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, false)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)

	var records []models.LMSAttendanceRecord
	q := ctxDB.Model(&models.LMSAttendanceRecord{}).
		Where("school_id = ? AND attendance_session_id = ?", sess.SchoolID, sess.ID)

	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		_, scopedIDs, err := ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if len(scopedIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"data": gin.H{"session": sess, "records": []models.LMSAttendanceRecord{}},
			})
			return
		}
		q = q.Where("student_id IN ?", scopedIDs)
	}

	if err := q.Find(&records).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load attendance records"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": gin.H{
			"session": sess,
			"records": records,
		},
	})
}

type attendanceRecordInput struct {
	StudentID string `json:"student_id" binding:"required"`
	Status    string `json:"status" binding:"required"`
	Notes     string `json:"notes"`
}

type bulkUpsertAttendanceRecordsRequest struct {
	Records []attendanceRecordInput `json:"records" binding:"required"`
}

func loadEnrolledClassStudentSet(db database.Database, schoolID, classID string) map[string]models.Student {
	studentIDs := []string{}
	var enrollments []models.StudentEnrollment
	_ = db.Model(&models.StudentEnrollment{}).
		Where("school_id = ? AND class_id = ? AND is_active = ?", schoolID, classID, true).
		Find(&enrollments).Error
	for _, e := range enrollments {
		studentIDs = append(studentIDs, e.StudentID)
	}
	var direct []models.Student
	_ = db.Model(&models.Student{}).
		Where("school_id = ? AND class_id = ?", schoolID, classID).
		Find(&direct).Error
	for _, st := range direct {
		studentIDs = append(studentIDs, st.ID)
	}
	studentIDs = dedupStrings(studentIDs)
	out := make(map[string]models.Student, len(studentIDs))
	if len(studentIDs) == 0 {
		return out
	}
	var students []models.Student
	_ = db.Model(&models.Student{}).
		Where("school_id = ? AND id IN ?", schoolID, studentIDs).
		Find(&students).Error
	for _, st := range students {
		out[st.ID] = st
	}
	return out
}

// UpsertRecords handles PUT /api/v1/lms/attendance/sessions/:id/records
func (r *lmsAttendanceRepository) UpsertRecords(c *gin.Context) {
	sess, actor, ok := r.loadSessionForActor(c, true)
	if !ok {
		return
	}
	ctxDB := requestDB(r.DB, c)

	var req bulkUpsertAttendanceRecordsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.Records) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "records cannot be empty"})
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, sess.SchoolID, sess.ClassID)
	for _, item := range req.Records {
		sid := strings.TrimSpace(item.StudentID)
		st := strings.ToLower(strings.TrimSpace(item.Status))
		if !isValidAttendanceStatus(st) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid attendance status (allowed: hadir, sakit, izin, alfa)"})
			return
		}
		if _, enrolled := enrolledMap[sid]; !enrolled {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this class"})
			return
		}
	}

	var recordedBy *string
	if isValidUUID(actor.UserID) {
		uid := actor.UserID
		recordedBy = &uid
	}
	now := time.Now().UTC()
	saved := make([]models.LMSAttendanceRecord, 0, len(req.Records))

	if err := ctxDB.Transaction(func(tx database.Database) error {
		for _, item := range req.Records {
			sid := strings.TrimSpace(item.StudentID)
			st := strings.ToLower(strings.TrimSpace(item.Status))
			notes := strings.TrimSpace(item.Notes)

			var existing models.LMSAttendanceRecord
			if err := tx.Where("school_id = ? AND attendance_session_id = ? AND student_id = ?", sess.SchoolID, sess.ID, sid).First(&existing).Error(); err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				rec := models.LMSAttendanceRecord{
					UUIDPrimaryKey:      models.UUIDPrimaryKey{ID: uuid.NewString()},
					SchoolID:            sess.SchoolID,
					AttendanceSessionID: sess.ID,
					StudentID:           sid,
					Status:              st,
					Notes:               notes,
					RecordedBy:          recordedBy,
				}
				if err := tx.Create(&rec).Error; err != nil {
					return err
				}
				saved = append(saved, rec)
			} else {
				res := updateModelWhere(
					tx,
					&models.LMSAttendanceRecord{},
					"id = ? AND school_id = ?",
					[]interface{}{existing.ID, sess.SchoolID},
					map[string]interface{}{
						"status":      st,
						"notes":       notes,
						"recorded_by": recordedBy,
						"updated_at":  now,
					},
				)
				if res != nil && res.Error != nil {
					return res.Error
				}
				existing.Status = st
				existing.Notes = notes
				existing.RecordedBy = recordedBy
				saved = append(saved, existing)
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save attendance records"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"data": saved})
}

type studentAttendanceSummaryRow struct {
	StudentID    string `json:"student_id"`
	StudentName  string `json:"student_name"`
	NIS          string `json:"nis,omitempty"`
	Hadir        int    `json:"hadir"`
	Sakit        int    `json:"sakit"`
	Izin         int    `json:"izin"`
	Alfa         int    `json:"alfa"`
	TotalDays    int    `json:"total_days"`
	ReportLocked bool   `json:"report_locked"`
}

func computeClassAttendanceSummary(
	db database.Database,
	schoolID string,
	academicYear models.AcademicYear,
	semester models.Semester,
	classID string,
	source string,
	targetStudents []models.Student,
	scopedTAID string,
) ([]studentAttendanceSummaryRow, error) {
	if source == "" {
		source = models.LMSAttendanceScopeHomeroomDaily
	}

	sessionScope := models.LMSAttendanceScopeHomeroomDaily
	if source == "derived_from_subjects" {
		sessionScope = models.LMSAttendanceScopeSubjectSession
	}

	var sessions []models.LMSAttendanceSession
	sq := db.Model(&models.LMSAttendanceSession{}).
		Where("school_id = ? AND academic_year_id = ? AND semester_id = ? AND class_id = ? AND scope = ?",
			schoolID, academicYear.ID, semester.ID, classID, sessionScope)
	if strings.TrimSpace(scopedTAID) != "" && sessionScope == models.LMSAttendanceScopeSubjectSession {
		sq = sq.Where("teaching_assignment_id = ?", strings.TrimSpace(scopedTAID))
	}
	if err := sq.Find(&sessions).Error; err != nil {
		return nil, err
	}

	sessionDateByID := make(map[string]string, len(sessions))
	sessionIDs := make([]string, 0, len(sessions))
	for _, s := range sessions {
		sd, _ := normalizeISODate(s.SessionDate)
		sessionDateByID[s.ID] = sd
		sessionIDs = append(sessionIDs, s.ID)
	}

	var records []models.LMSAttendanceRecord
	if len(sessionIDs) > 0 {
		if err := db.Model(&models.LMSAttendanceRecord{}).
			Where("school_id = ? AND attendance_session_id IN ?", schoolID, sessionIDs).
			Find(&records).Error; err != nil {
			return nil, err
		}
	}

	type counts struct {
		hadir, sakit, izin, alfa int
	}
	byStudent := map[string]*counts{}
	for _, st := range targetStudents {
		byStudent[st.ID] = &counts{}
	}

	if source == "derived_from_subjects" {
		// Group per (student_id, date) and apply strict precedence: hadir > sakit > izin > alfa
		dailyBest := map[string]map[string]string{}
		for _, rec := range records {
			if _, ok := byStudent[rec.StudentID]; !ok {
				continue
			}
			dt := sessionDateByID[rec.AttendanceSessionID]
			if dt == "" {
				continue
			}
			if dailyBest[rec.StudentID] == nil {
				dailyBest[rec.StudentID] = map[string]string{}
			}
			prev := dailyBest[rec.StudentID][dt]
			if attendancePrecedenceRank(rec.Status) > attendancePrecedenceRank(prev) {
				dailyBest[rec.StudentID][dt] = rec.Status
			}
		}
		for sid, dateMap := range dailyBest {
			cnt := byStudent[sid]
			for _, st := range dateMap {
				switch st {
				case models.LMSAttendanceStatusHadir:
					cnt.hadir++
				case models.LMSAttendanceStatusSakit:
					cnt.sakit++
				case models.LMSAttendanceStatusIzin:
					cnt.izin++
				case models.LMSAttendanceStatusAlfa:
					cnt.alfa++
				}
			}
		}
	} else {
		for _, rec := range records {
			cnt, ok := byStudent[rec.StudentID]
			if !ok {
				continue
			}
			switch rec.Status {
			case models.LMSAttendanceStatusHadir:
				cnt.hadir++
			case models.LMSAttendanceStatusSakit:
				cnt.sakit++
			case models.LMSAttendanceStatusIzin:
				cnt.izin++
			case models.LMSAttendanceStatusAlfa:
				cnt.alfa++
			}
		}
	}

	rows := make([]studentAttendanceSummaryRow, 0, len(targetStudents))
	sidCopy := schoolID
	for _, st := range targetStudents {
		cnt := byStudent[st.ID]
		locked := ensureGradeEditable(db, &sidCopy, st.ID, academicYear.Year, semester.OrderNo) != nil
		rows = append(rows, studentAttendanceSummaryRow{
			StudentID:    st.ID,
			StudentName:  st.Nama,
			NIS:          st.NIS,
			Hadir:        cnt.hadir,
			Sakit:        cnt.sakit,
			Izin:         cnt.izin,
			Alfa:         cnt.alfa,
			TotalDays:    cnt.hadir + cnt.sakit + cnt.izin + cnt.alfa,
			ReportLocked: locked,
		})
	}
	return rows, nil
}

// Summary handles GET /api/v1/lms/attendance/summary
func (r *lmsAttendanceRepository) Summary(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	classID := strings.TrimSpace(c.Query("class_id"))
	ayID := strings.TrimSpace(c.Query("academic_year_id"))
	semID := strings.TrimSpace(c.Query("semester_id"))
	source := strings.ToLower(strings.TrimSpace(c.Query("source")))
	if source == "" {
		source = models.LMSAttendanceScopeHomeroomDaily
	}
	if source != models.LMSAttendanceScopeHomeroomDaily && source != "derived_from_subjects" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source must be homeroom_daily or derived_from_subjects"})
		return
	}
	if !isValidUUID(classID) || !isValidUUID(ayID) || !isValidUUID(semID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "class_id, academic_year_id, and semester_id are required"})
		return
	}

	scopedTAID := ""
	tokenSess, tokenSessOK := resolveActiveTokenSession(ctxDB, actor)
	if !tokenSessOK {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	if tokenSess != nil {
		if strings.TrimSpace(classID) != strings.TrimSpace(tokenSess.ClassID) {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		if tokenSess.TeachingAssignmentID != nil && strings.TrimSpace(*tokenSess.TeachingAssignmentID) != "" {
			if source == models.LMSAttendanceScopeHomeroomDaily {
				c.JSON(http.StatusForbidden, gin.H{"error": "token sesi siswa ini terbatas pada mata pelajaran tertentu"})
				return
			}
			scopedTAID = strings.TrimSpace(*tokenSess.TeachingAssignmentID)
		}
	}

	allowed, err := CanAccessClass(ctxDB, actor, classID)
	if err != nil || !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}

	var cls models.Class
	if err := ctxDB.Where("id = ?", classID).First(&cls).Error(); err != nil || cls.SchoolID == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return
	}
	schoolID := strings.TrimSpace(*cls.SchoolID)

	var ay models.AcademicYear
	if err := ctxDB.Where("id = ? AND school_id = ?", ayID, schoolID).First(&ay).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year not found"})
		return
	}
	var sem models.Semester
	if err := ctxDB.Where("id = ? AND school_id = ?", semID, schoolID).First(&sem).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found"})
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, schoolID, classID)
	targetStudents := make([]models.Student, 0, len(enrolledMap))

	reqStudentID := strings.TrimSpace(c.Query("student_id"))
	if actor.Role == auth.RoleSiswa || actor.Role == auth.RoleOrangTua {
		_, scopedIDs, err := ScopedStudentIDs(ctxDB, actor)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
			return
		}
		if reqStudentID != "" && !containsString(scopedIDs, reqStudentID) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		for _, sid := range scopedIDs {
			if reqStudentID != "" && sid != reqStudentID {
				continue
			}
			if st, ok := enrolledMap[sid]; ok {
				targetStudents = append(targetStudents, st)
			}
		}
	} else {
		for _, st := range enrolledMap {
			if reqStudentID != "" && st.ID != reqStudentID {
				continue
			}
			targetStudents = append(targetStudents, st)
		}
	}
	sort.Slice(targetStudents, func(i, j int) bool {
		return strings.ToLower(targetStudents[i].Nama) < strings.ToLower(targetStudents[j].Nama)
	})

	rows, err := computeClassAttendanceSummary(ctxDB, schoolID, ay, sem, classID, source, targetStudents, scopedTAID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute attendance summary"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data":          rows,
		"source":        source,
		"academic_year": ay.Year,
		"semester":      sem.OrderNo,
	})
}

type syncAttendanceReportRequest struct {
	SchoolID       *string `json:"school_id"`
	ClassID        string  `json:"class_id" binding:"required"`
	AcademicYearID string  `json:"academic_year_id" binding:"required"`
	SemesterID     string  `json:"semester_id" binding:"required"`
	Source         string  `json:"source"`
	StudentID      *string `json:"student_id"`
	Strict         bool    `json:"strict"`
}

// SyncToReport handles POST /api/v1/lms/attendance/sync-report
// Strictly honors 423 Locked report immutability via ensureGradeEditable.
func (r *lmsAttendanceRepository) SyncToReport(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	var req syncAttendanceReportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, req.SchoolID)
	if !ok {
		return
	}
	if !isValidUUID(req.ClassID) || !isValidUUID(req.AcademicYearID) || !isValidUUID(req.SemesterID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id, academic_year_id, or semester_id"})
		return
	}

	allowed, err := CanManageHomeroomClass(ctxDB, actor, req.ClassID)
	if err != nil || !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required to sync report attendance"})
		return
	}

	source := strings.ToLower(strings.TrimSpace(req.Source))
	if source == "" {
		source = models.LMSAttendanceScopeHomeroomDaily
	}
	if source != models.LMSAttendanceScopeHomeroomDaily && source != "derived_from_subjects" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "source must be homeroom_daily or derived_from_subjects"})
		return
	}

	var ay models.AcademicYear
	if err := ctxDB.Where("id = ? AND school_id = ?", req.AcademicYearID, *schoolID).First(&ay).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year not found"})
		return
	}
	var sem models.Semester
	if err := ctxDB.Where("id = ? AND school_id = ?", req.SemesterID, *schoolID).First(&sem).Error(); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "semester not found"})
		return
	}

	enrolledMap := loadEnrolledClassStudentSet(ctxDB, *schoolID, req.ClassID)
	singleStudentID := normalizeOptionalID(req.StudentID)
	targetStudents := make([]models.Student, 0, len(enrolledMap))

	if singleStudentID != nil {
		if !isValidUUID(*singleStudentID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student_id"})
			return
		}
		st, ok := enrolledMap[*singleStudentID]
		if !ok {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "student_id is not enrolled in this class"})
			return
		}
		targetStudents = append(targetStudents, st)
	} else {
		for _, st := range enrolledMap {
			targetStudents = append(targetStudents, st)
		}
	}
	sort.Slice(targetStudents, func(i, j int) bool {
		return strings.ToLower(targetStudents[i].Nama) < strings.ToLower(targetStudents[j].Nama)
	})

	summaryRows, err := computeClassAttendanceSummary(ctxDB, *schoolID, ay, sem, req.ClassID, source, targetStudents, "")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compute attendance summary"})
		return
	}

	lockedIDs := make([]string, 0)
	unlockedRows := make([]studentAttendanceSummaryRow, 0, len(summaryRows))
	for _, row := range summaryRows {
		if row.ReportLocked {
			lockedIDs = append(lockedIDs, row.StudentID)
		} else {
			unlockedRows = append(unlockedRows, row)
		}
	}

	// Enforce 423 Locked when:
	// 1. Single targeted student is finalized
	// 2. strict=true and ANY student is finalized
	// 3. All targeted students are finalized
	if (singleStudentID != nil && len(lockedIDs) > 0) ||
		(req.Strict && len(lockedIDs) > 0) ||
		(len(summaryRows) > 0 && len(unlockedRows) == 0 && len(lockedIDs) == len(summaryRows)) {
		c.JSON(http.StatusLocked, gin.H{
			"error":              "report card is finalized; attendance records are locked",
			"synced_count":       0,
			"locked_count":       len(lockedIDs),
			"locked_student_ids": lockedIDs,
		})
		return
	}

	errStrictReportLocked := errors.New("strict_report_locked")
	now := time.Now().UTC()
	syncedCount := 0
	if err := ctxDB.Transaction(func(tx database.Database) error {
		for _, row := range unlockedRows {
			// Double-check immutability inside transaction
			if lockErr := ensureGradeEditable(tx, schoolID, row.StudentID, ay.Year, sem.OrderNo); lockErr != nil {
				lockedIDs = append(lockedIDs, row.StudentID)
				if req.Strict || singleStudentID != nil {
					return errStrictReportLocked
				}
				continue
			}

			var enrollmentID *string
			if enr, enrErr := resolveEnrollmentForTerm(tx, schoolID, nil, row.StudentID, ay.Year, sem.OrderNo); enrErr == nil && enr != nil {
				eid := enr.ID
				enrollmentID = &eid
			}

			var existing models.Attendance
			if err := tx.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?",
				*schoolID, row.StudentID, sem.OrderNo, ay.Year).First(&existing).Error(); err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
				att := models.Attendance{
					UUIDPrimaryKey: models.UUIDPrimaryKey{ID: uuid.NewString()},
					SchoolID:       schoolID,
					EnrollmentID:   enrollmentID,
					StudentID:      row.StudentID,
					Semester:       sem.OrderNo,
					AcademicYear:   ay.Year,
					PresentDays:    row.Hadir,
					SickDays:       row.Sakit,
					PermissionDays: row.Izin,
					AbsentDays:     row.Alfa,
				}
				if err := tx.Create(&att).Error; err != nil {
					return err
				}
			} else {
				res := updateModelWhere(
					tx,
					&models.Attendance{},
					"id = ? AND school_id = ?",
					[]interface{}{existing.ID, *schoolID},
					map[string]interface{}{
						"enrollment_id":   enrollmentID,
						"present_days":    row.Hadir,
						"sick_days":       row.Sakit,
						"permission_days": row.Izin,
						"absent_days":     row.Alfa,
						"updated_at":      now,
					},
				)
				if res != nil && res.Error != nil {
					return res.Error
				}
			}
			syncedCount++
		}

		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   schoolID,
			Action:     "lms_attendance_synced_to_report",
			EntityType: "class",
			EntityID:   req.ClassID,
			AfterJSON: auditJSON(map[string]any{
				"class_id":           req.ClassID,
				"academic_year":      ay.Year,
				"semester":           sem.OrderNo,
				"source":             source,
				"synced_count":       syncedCount,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			}),
		})
	}); err != nil {
		if errors.Is(err, errStrictReportLocked) {
			c.JSON(http.StatusLocked, gin.H{
				"error":              "report card is finalized; attendance records are locked",
				"synced_count":       0,
				"locked_count":       len(lockedIDs),
				"locked_student_ids": lockedIDs,
			})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to sync attendance to report"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"synced_count":       syncedCount,
		"locked_count":       len(lockedIDs),
		"locked_student_ids": lockedIDs,
	})
}
