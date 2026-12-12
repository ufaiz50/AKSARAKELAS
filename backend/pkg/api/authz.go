package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// ActorContext captures the authenticated caller's verified identity & tenant scope.
type ActorContext struct {
	UserID           string
	Username         string
	Role             string
	SchoolID         *string
	StudentID        string
	SessionID        string
	StudentTokenID   string
	TokenScope       string
	TargetEntityType string
	TargetEntityID   string
}

func contextClaimString(c *gin.Context, key string) string {
	if val, exists := c.Get(key); exists {
		if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if claimsAny, exists := c.Get("user"); exists {
		if claims, ok := claimsAny.(map[string]any); ok {
			if s, _ := claims[key].(string); strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

// resolveActor extracts the authenticated caller from Gin context and resolves UserID
// via DB lookup when JWT claims omit user_id (e.g. legacy tokens or unit tests).
func resolveActor(db database.Database, c *gin.Context) (ActorContext, bool) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return ActorContext{}, false
	}

	userID := contextClaimString(c, "user_id")
	username := callerUsernameFromContext(c)

	actor := ActorContext{
		UserID:           userID,
		Username:         username,
		Role:             strings.ToLower(strings.TrimSpace(role)),
		SchoolID:         schoolID,
		StudentID:        contextClaimString(c, "student_id"),
		SessionID:        contextClaimString(c, "session_id"),
		StudentTokenID:   contextClaimString(c, "st_id"),
		TokenScope:       contextClaimString(c, "token_scope"),
		TargetEntityType: contextClaimString(c, "target_entity_type"),
		TargetEntityID:   contextClaimString(c, "target_entity_id"),
	}

	if actor.UserID == "" && actor.StudentID == "" && actor.Username != "" && db != nil && !auth.IsSchoolOversightRole(actor.Role) {
		var u models.User
		q := db.Where("LOWER(username) = LOWER(?)", actor.Username)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := q.First(&u).Error(); err == nil && strings.TrimSpace(u.ID) != "" {
			actor.UserID = strings.TrimSpace(u.ID)
		}
	}
	return actor, true
}

func dedupStrings(items []string) []string {
	if len(items) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}

func containsString(items []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, item := range items {
		if strings.TrimSpace(item) == target {
			return true
		}
	}
	return false
}

func isMissingTableErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table") || strings.Contains(msg, "does not exist")
}

// ScopedClassIDs returns (allInSchool, classIDs, err) for actor.
// When allInSchool is true, actor may read all classes within actor.SchoolID
// (or across all schools for super_admin without school_id filter).
// For all non-oversight roles, it fails closed and returns an empty slice when unlinked.
func ScopedClassIDs(db database.Database, actor ActorContext) (bool, []string, error) {
	if db == nil {
		return false, []string{}, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if auth.IsSchoolOversightRole(role) {
		return true, nil, nil
	}
	if role == auth.RoleSiswa && strings.TrimSpace(actor.StudentID) != "" {
		return false, classesForStudents(db, actor.SchoolID, []string{strings.TrimSpace(actor.StudentID)}), nil
	}
	if strings.TrimSpace(actor.UserID) == "" {
		return false, []string{}, nil
	}

	var classIDs []string
	switch role {
	case auth.RoleWaliKelas, auth.RoleGuruMapel, auth.LegacyRoleGuru:
		// 1. Homeroom classes
		var homeroomClasses []models.Class
		hq := db.Model(&models.Class{}).Select("id").Where("homeroom_teacher_id = ?", actor.UserID)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			hq = hq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := hq.Find(&homeroomClasses).Error; err == nil {
			for _, cls := range homeroomClasses {
				classIDs = append(classIDs, cls.ID)
			}
		} else if !isMissingTableErr(err) {
			return false, nil, err
		}

		// 2. Active teaching assignments (primary mechanism for guru_mapel, also supported for wali_kelas)
		var assignments []models.TeachingAssignment
		aq := db.Model(&models.TeachingAssignment{}).Select("class_id").Where("teacher_id = ? AND is_active = ?", actor.UserID, true)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			aq = aq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := aq.Find(&assignments).Error; err == nil {
			for _, a := range assignments {
				classIDs = append(classIDs, a.ClassID)
			}
		} else if !isMissingTableErr(err) {
			return false, nil, err
		}
		return false, dedupStrings(classIDs), nil

	case auth.RoleSiswa:
		_, studentIDs, err := ScopedStudentIDs(db, actor)
		if err != nil || len(studentIDs) == 0 {
			return false, []string{}, err
		}
		return false, classesForStudents(db, actor.SchoolID, studentIDs), nil

	case auth.RoleOrangTua:
		_, studentIDs, err := ScopedStudentIDs(db, actor)
		if err != nil || len(studentIDs) == 0 {
			return false, []string{}, err
		}
		return false, classesForStudents(db, actor.SchoolID, studentIDs), nil

	default:
		return false, []string{}, nil
	}
}

func classesForStudents(db database.Database, schoolID *string, studentIDs []string) []string {
	if len(studentIDs) == 0 {
		return []string{}
	}
	var ids []string
	var students []models.Student
	sq := db.Model(&models.Student{}).Select("class_id").Where("id IN ?", studentIDs)
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		sq = sq.Where("school_id = ?", strings.TrimSpace(*schoolID))
	}
	if err := sq.Find(&students).Error; err == nil {
		for _, s := range students {
			if s.ClassID != nil && strings.TrimSpace(*s.ClassID) != "" {
				ids = append(ids, *s.ClassID)
			}
		}
	}

	var enrollments []models.StudentEnrollment
	eq := db.Model(&models.StudentEnrollment{}).Select("class_id").Where("student_id IN ? AND is_active = ?", studentIDs, true)
	if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		eq = eq.Where("school_id = ?", strings.TrimSpace(*schoolID))
	}
	if err := eq.Find(&enrollments).Error; err == nil {
		for _, e := range enrollments {
			ids = append(ids, e.ClassID)
		}
	}
	return dedupStrings(ids)
}

// ScopedStudentIDs returns (allInSchool, studentIDs, err) for actor.
// Fails closed for any unknown/unlinked role.
func ScopedStudentIDs(db database.Database, actor ActorContext) (bool, []string, error) {
	if db == nil {
		return false, []string{}, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if auth.IsSchoolOversightRole(role) {
		return true, nil, nil
	}
	if role == auth.RoleSiswa && strings.TrimSpace(actor.StudentID) != "" {
		return false, []string{strings.TrimSpace(actor.StudentID)}, nil
	}
	if strings.TrimSpace(actor.UserID) == "" {
		return false, []string{}, nil
	}

	switch role {
	case auth.RoleSiswa:
		var students []models.Student
		q := db.Model(&models.Student{}).Select("id").Where("user_id = ?", actor.UserID)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := q.Find(&students).Error; err != nil {
			return false, nil, err
		}
		ids := make([]string, 0, len(students))
		for _, s := range students {
			ids = append(ids, s.ID)
		}
		return false, dedupStrings(ids), nil

	case auth.RoleOrangTua:
		var links []models.ParentStudentLink
		q := db.Model(&models.ParentStudentLink{}).Select("student_id").Where("parent_user_id = ?", actor.UserID)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := q.Find(&links).Error; err != nil {
			if isMissingTableErr(err) {
				return false, []string{}, nil
			}
			return false, nil, err
		}
		ids := make([]string, 0, len(links))
		for _, l := range links {
			ids = append(ids, l.StudentID)
		}
		return false, dedupStrings(ids), nil

	case auth.RoleWaliKelas, auth.RoleGuruMapel, auth.LegacyRoleGuru:
		_, classIDs, err := ScopedClassIDs(db, actor)
		if err != nil {
			return false, nil, err
		}
		if len(classIDs) == 0 {
			return false, []string{}, nil
		}
		var ids []string

		var directStudents []models.Student
		sq := db.Model(&models.Student{}).Select("id").Where("class_id IN ?", classIDs)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			sq = sq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := sq.Find(&directStudents).Error; err == nil {
			for _, s := range directStudents {
				ids = append(ids, s.ID)
			}
		} else if !isMissingTableErr(err) {
			return false, nil, err
		}

		var enrollments []models.StudentEnrollment
		eq := db.Model(&models.StudentEnrollment{}).Select("student_id").Where("class_id IN ? AND is_active = ?", classIDs, true)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			eq = eq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := eq.Find(&enrollments).Error; err == nil {
			for _, e := range enrollments {
				ids = append(ids, e.StudentID)
			}
		} else if !isMissingTableErr(err) {
			return false, nil, err
		}
		return false, dedupStrings(ids), nil

	default:
		return false, []string{}, nil
	}
}

// CanAccessClass checks tenant boundary AND object-level authorization for a class.
func CanAccessClass(db database.Database, actor ActorContext, classID string) (bool, error) {
	classID = strings.TrimSpace(classID)
	if db == nil || classID == "" {
		return false, nil
	}

	var cls models.Class
	q := db.Where("id = ?", classID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			return false, nil
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&cls).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}

	all, scopedIDs, err := ScopedClassIDs(db, actor)
	if err != nil {
		return false, err
	}
	if all {
		return true, nil
	}
	return containsString(scopedIDs, cls.ID), nil
}

// CanAccessStudent checks tenant boundary AND object-level authorization for a student.
func CanAccessStudent(db database.Database, actor ActorContext, studentID string) (bool, error) {
	studentID = strings.TrimSpace(studentID)
	if db == nil || studentID == "" {
		return false, nil
	}

	var student models.Student
	q := db.Where("id = ?", studentID)
	if actor.Role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			return false, nil
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&student).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}

	all, scopedIDs, err := ScopedStudentIDs(db, actor)
	if err != nil {
		return false, err
	}
	if all {
		return true, nil
	}
	return containsString(scopedIDs, student.ID), nil
}

// resolveRootBookID walks parent_id pointers (bounded depth) to find the top-level subject ID.
func resolveRootBookID(db database.Database, schoolID *string, bookID string) string {
	currentID := strings.TrimSpace(bookID)
	if currentID == "" || db == nil {
		return ""
	}
	visited := map[string]bool{currentID: true}
	for depth := 0; depth < 16; depth++ {
		var b models.Book
		q := db.Where("id = ?", currentID)
		if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*schoolID))
		}
		if err := q.First(&b).Error(); err != nil {
			break
		}
		if b.ParentID == nil || strings.TrimSpace(*b.ParentID) == "" {
			return b.ID
		}
		parentID := strings.TrimSpace(*b.ParentID)
		if visited[parentID] {
			break
		}
		visited[parentID] = true
		currentID = parentID
	}
	return currentID
}

// CanGradeSubject verifies whether actor is permitted to write grades for (classID, subjectID).
// - super_admin / admin: allowed within tenant scope.
// - kepsek / siswa / orang_tua: always denied.
// - wali_kelas (and legacy guru): allowed if homeroom teacher of classID OR holds an active teaching_assignment for (classID, subjectID/rootSubjectID).
// - guru_mapel: allowed strictly if an active teaching_assignment exists for (teacher_id, class_id, subject_id or root_subject_id).
func CanGradeSubject(db database.Database, actor ActorContext, classID, subjectID string) (bool, error) {
	if db == nil {
		return false, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role == auth.RoleKepsek || role == auth.RoleSiswa || role == auth.RoleOrangTua {
		return false, nil
	}

	classID = strings.TrimSpace(classID)
	subjectID = strings.TrimSpace(subjectID)

	// Verify class belongs to actor's school when classID is given.
	var cls models.Class
	if classID != "" {
		cq := db.Where("id = ?", classID)
		if role != auth.RoleSuperAdmin {
			if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
				return false, nil
			}
			cq = cq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := cq.First(&cls).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
	}

	// Verify subject belongs to actor's school for non-super_admin roles whenever subjectID is given.
	if subjectID != "" && role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			return false, nil
		}
		var b models.Book
		if err := db.Where("id = ? AND school_id = ?", subjectID, strings.TrimSpace(*actor.SchoolID)).First(&b).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
	}

	if auth.IsAdminLike(role) {
		return true, nil
	}

	if strings.TrimSpace(actor.UserID) == "" {
		return false, nil
	}

	if (role == auth.RoleWaliKelas || role == auth.LegacyRoleGuru) && classID != "" {
		if cls.HomeroomTeacherID != nil && strings.TrimSpace(*cls.HomeroomTeacherID) == actor.UserID {
			return true, nil
		}
	}

	if role == auth.RoleWaliKelas || role == auth.RoleGuruMapel || role == auth.LegacyRoleGuru {
		if classID == "" || subjectID == "" {
			return false, nil
		}
		subjectCandidates := []string{subjectID}
		if rootID := resolveRootBookID(db, actor.SchoolID, subjectID); rootID != "" && rootID != subjectID {
			subjectCandidates = append(subjectCandidates, rootID)
		}
		var count int64
		tq := db.Model(&models.TeachingAssignment{}).
			Where("teacher_id = ? AND class_id = ? AND subject_id IN ? AND is_active = ?", actor.UserID, classID, subjectCandidates, true)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			tq = tq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := tq.Count(&count).Error; err != nil {
			if isMissingTableErr(err) {
				return false, nil
			}
			return false, err
		}
		return count > 0, nil
	}

	return false, nil
}

// resolveStudentActiveClassID resolves the student's class ID from enrollmentID, term enrollment,
// active enrollment, or student.class_id (in that priority order).
func resolveStudentActiveClassID(db database.Database, schoolID *string, studentID string, enrollmentID *string, academicYear string, semester int) string {
	studentID = strings.TrimSpace(studentID)
	if db == nil || studentID == "" {
		return ""
	}
	scopedSID := ""
	if schoolID != nil {
		scopedSID = strings.TrimSpace(*schoolID)
	}

	if enrollmentID != nil && strings.TrimSpace(*enrollmentID) != "" {
		var e models.StudentEnrollment
		q := db.Where("id = ? AND student_id = ?", strings.TrimSpace(*enrollmentID), studentID)
		if scopedSID != "" {
			q = q.Where("school_id = ?", scopedSID)
		}
		if err := q.First(&e).Error(); err == nil && strings.TrimSpace(e.ClassID) != "" {
			return strings.TrimSpace(e.ClassID)
		}
	}

	if strings.TrimSpace(academicYear) != "" && semester > 0 {
		var e models.StudentEnrollment
		q := db.Where("student_id = ? AND academic_year = ? AND semester = ?", studentID, strings.TrimSpace(academicYear), semester)
		if scopedSID != "" {
			q = q.Where("school_id = ?", scopedSID)
		}
		if err := q.First(&e).Error(); err == nil && strings.TrimSpace(e.ClassID) != "" {
			return strings.TrimSpace(e.ClassID)
		}
	}

	var active models.StudentEnrollment
	aq := db.Where("student_id = ? AND is_active = ?", studentID, true)
	if scopedSID != "" {
		aq = aq.Where("school_id = ?", scopedSID)
	}
	if err := aq.First(&active).Error(); err == nil && strings.TrimSpace(active.ClassID) != "" {
		return strings.TrimSpace(active.ClassID)
	}

	var st models.Student
	sq := db.Where("id = ?", studentID)
	if scopedSID != "" {
		sq = sq.Where("school_id = ?", scopedSID)
	}
	if err := sq.First(&st).Error(); err == nil && st.ClassID != nil && strings.TrimSpace(*st.ClassID) != "" {
		return strings.TrimSpace(*st.ClassID)
	}
	return ""
}

// CanManageHomeroomClass verifies whether actor may mutate homeroom-owned records for classID.
// Allowed: super_admin, admin (within school), and homeroom wali_kelas of classID.
// Denied: guru_mapel, non-homeroom wali_kelas, kepsek, siswa, orang_tua.
func CanManageHomeroomClass(db database.Database, actor ActorContext, classID string) (bool, error) {
	if db == nil {
		return false, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role == auth.RoleSuperAdmin {
		return true, nil
	}
	if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
		return false, nil
	}
	classID = strings.TrimSpace(classID)
	if classID == "" {
		return false, nil
	}
	var cls models.Class
	if err := db.Where("id = ? AND school_id = ?", classID, strings.TrimSpace(*actor.SchoolID)).First(&cls).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	if role == auth.RoleAdmin {
		return true, nil
	}
	if role == auth.RoleWaliKelas || role == auth.LegacyRoleGuru {
		if strings.TrimSpace(actor.UserID) == "" {
			return false, nil
		}
		return cls.HomeroomTeacherID != nil && strings.TrimSpace(*cls.HomeroomTeacherID) == actor.UserID, nil
	}
	return false, nil
}

// CanManageHomeroomStudent verifies whether actor may mutate homeroom-owned records
// (attendance, report_notes, student_health, parent_reflections) for studentID.
func CanManageHomeroomStudent(db database.Database, actor ActorContext, studentID, preferredClassID string) (bool, error) {
	if db == nil {
		return false, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role == auth.RoleSuperAdmin {
		return true, nil
	}
	if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
		return false, nil
	}
	studentID = strings.TrimSpace(studentID)
	if studentID == "" {
		return false, nil
	}
	if role == auth.RoleAdmin {
		var st models.Student
		if err := db.Where("id = ? AND school_id = ?", studentID, strings.TrimSpace(*actor.SchoolID)).First(&st).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return false, nil
			}
			return false, err
		}
		return true, nil
	}
	if role != auth.RoleWaliKelas && role != auth.LegacyRoleGuru {
		return false, nil
	}
	if strings.TrimSpace(actor.UserID) == "" {
		return false, nil
	}
	classID := strings.TrimSpace(preferredClassID)
	if classID == "" {
		classID = resolveStudentActiveClassID(db, actor.SchoolID, studentID, nil, "", 0)
	}
	if classID == "" {
		return false, nil
	}
	return CanManageHomeroomClass(db, actor, classID)
}

// assignedSubjectIDsForClass returns (allSubjects, subjectIDSet, err) for actor in classID.
// allSubjects is true for super_admin, admin, and homeroom wali_kelas of classID.
// For guru_mapel (or non-homeroom wali_kelas), subjectIDSet lists active teaching_assignments subject_ids.
func assignedSubjectIDsForClass(db database.Database, actor ActorContext, classID string) (bool, map[string]bool, error) {
	if db == nil {
		return false, nil, errors.New("database is nil")
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if auth.IsAdminLike(role) {
		return true, nil, nil
	}
	classID = strings.TrimSpace(classID)
	if classID == "" || strings.TrimSpace(actor.UserID) == "" {
		return false, map[string]bool{}, nil
	}
	if role == auth.RoleWaliKelas || role == auth.LegacyRoleGuru {
		homeroomOK, err := CanManageHomeroomClass(db, actor, classID)
		if err != nil {
			return false, nil, err
		}
		if homeroomOK {
			return true, nil, nil
		}
	}
	if role != auth.RoleWaliKelas && role != auth.RoleGuruMapel && role != auth.LegacyRoleGuru {
		return false, map[string]bool{}, nil
	}
	var assignments []models.TeachingAssignment
	tq := db.Model(&models.TeachingAssignment{}).
		Select("subject_id").
		Where("teacher_id = ? AND class_id = ? AND is_active = ?", actor.UserID, classID, true)
	if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
		tq = tq.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := tq.Find(&assignments).Error; err != nil {
		if isMissingTableErr(err) {
			return false, map[string]bool{}, nil
		}
		return false, nil, err
	}
	out := make(map[string]bool, len(assignments))
	for _, a := range assignments {
		if sid := strings.TrimSpace(a.SubjectID); sid != "" {
			out[sid] = true
		}
	}
	return false, out, nil
}

// requireHomeroomStudentWrite aborts with 403 Forbidden if actor may not mutate
// homeroom-owned records for studentID.
func requireHomeroomStudentWrite(db database.Database, c *gin.Context, studentID, preferredClassID string) bool {
	actor, ok := resolveActor(db, c)
	if !ok {
		return false
	}
	allowed, err := CanManageHomeroomStudent(db, actor, studentID, preferredClassID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return false
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this student"})
		return false
	}
	return true
}

// requireGradeSubjectWrite aborts with 403 Forbidden if actor may not write grades/narratives/evidences
// for (classID, subjectID).
func requireGradeSubjectWrite(db database.Database, c *gin.Context, classID, subjectID string) bool {
	actor, ok := resolveActor(db, c)
	if !ok {
		return false
	}
	allowed, err := CanGradeSubject(db, actor, classID, subjectID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify subject grading authorization"})
		return false
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: not authorized to grade this subject in this class"})
		return false
	}
	return true
}

func intersectStrings(a, b []string) []string {
	if len(a) == 0 || len(b) == 0 {
		return []string{}
	}
	setB := make(map[string]struct{}, len(b))
	for _, item := range b {
		setB[strings.TrimSpace(item)] = struct{}{}
	}
	out := make([]string, 0, len(a))
	for _, item := range a {
		trimmed := strings.TrimSpace(item)
		if _, ok := setB[trimmed]; ok {
			out = append(out, trimmed)
		}
	}
	return dedupStrings(out)
}

// requireStudentAccess aborts the request with 404 Not Found (anti-IDOR) when the caller
// is not authorized to access studentID.
func requireStudentAccess(db database.Database, c *gin.Context, studentID string) bool {
	actor, ok := resolveActor(db, c)
	if !ok {
		return false
	}
	allowed, err := CanAccessStudent(db, actor, studentID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student access"})
		return false
	}
	if !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return false
	}
	return true
}

// requireClassAccess aborts the request with 404 Not Found (anti-IDOR) when the caller
// is not authorized to access classID.
func requireClassAccess(db database.Database, c *gin.Context, classID string) bool {
	actor, ok := resolveActor(db, c)
	if !ok {
		return false
	}
	allowed, err := CanAccessClass(db, actor, classID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify class access"})
		return false
	}
	if !allowed {
		c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
		return false
	}
	return true
}

// resolveActorStudentID returns the single verified student_id for a siswa actor
// (either from student session token claim or linked students.user_id).
func resolveActorStudentID(db database.Database, actor ActorContext) (string, error) {
	if strings.ToLower(strings.TrimSpace(actor.Role)) != auth.RoleSiswa {
		return "", nil
	}
	if sid := strings.TrimSpace(actor.StudentID); sid != "" {
		// Verify student still belongs to actor's school.
		var st models.Student
		q := db.Where("id = ?", sid)
		if actor.SchoolID != nil && strings.TrimSpace(*actor.SchoolID) != "" {
			q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
		}
		if err := q.First(&st).Error(); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return "", nil
			}
			return "", err
		}
		return st.ID, nil
	}
	_, ids, err := ScopedStudentIDs(db, actor)
	if err != nil || len(ids) == 0 {
		return "", err
	}
	return ids[0], nil
}

// CanAccessTeachingAssignment checks tenant boundary AND object-level read access
// for a teaching_assignment (virtual classroom), including student session token scope locks.
func CanAccessTeachingAssignment(db database.Database, actor ActorContext, taID string) (bool, *models.TeachingAssignment, error) {
	taID = strings.TrimSpace(taID)
	if db == nil || taID == "" {
		return false, nil, nil
	}
	var ta models.TeachingAssignment
	q := db.Where("id = ?", taID)
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			return false, nil, nil
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&ta).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil, nil
		}
		return false, nil, err
	}

	if auth.IsSchoolOversightRole(role) {
		return true, &ta, nil
	}

	switch role {
	case auth.RoleGuruMapel:
		if strings.TrimSpace(actor.UserID) == "" || !ta.IsActive {
			return false, nil, nil
		}
		return strings.TrimSpace(ta.TeacherID) == strings.TrimSpace(actor.UserID), &ta, nil

	case auth.RoleWaliKelas, auth.LegacyRoleGuru:
		if strings.TrimSpace(actor.UserID) == "" {
			return false, nil, nil
		}
		if ta.IsActive && strings.TrimSpace(ta.TeacherID) == strings.TrimSpace(actor.UserID) {
			return true, &ta, nil
		}
		homeroomOK, err := CanManageHomeroomClass(db, actor, ta.ClassID)
		if err != nil || !homeroomOK {
			return false, nil, err
		}
		return true, &ta, nil

	case auth.RoleSiswa:
		// If authenticated via a student session token, enforce session class & optional TA lock.
		if sid := strings.TrimSpace(actor.SessionID); sid != "" {
			var sess models.StudentAccessSession
			sq := db.Where("id = ? AND school_id = ?", sid, ta.SchoolID)
			if err := sq.First(&sess).Error(); err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return false, nil, nil
				}
				return false, nil, err
			}
			now := time.Now().UTC()
			if sess.Status != models.StudentSessionStatusActive || now.After(sess.ExpiresAt) {
				return false, nil, nil
			}
			if strings.TrimSpace(sess.ClassID) != strings.TrimSpace(ta.ClassID) {
				return false, nil, nil
			}
			if sess.TeachingAssignmentID != nil && strings.TrimSpace(*sess.TeachingAssignmentID) != "" {
				if strings.TrimSpace(*sess.TeachingAssignmentID) != strings.TrimSpace(ta.ID) {
					return false, nil, nil
				}
			}
		}
		allowed, err := CanAccessClass(db, actor, ta.ClassID)
		if err != nil || !allowed {
			return false, nil, err
		}
		return true, &ta, nil

	case auth.RoleOrangTua:
		allowed, err := CanAccessClass(db, actor, ta.ClassID)
		if err != nil || !allowed {
			return false, nil, err
		}
		return true, &ta, nil

	default:
		return false, nil, nil
	}
}

// CanManageTeachingAssignment checks whether actor may create/update/delete LMS content
// or grade submissions for a teaching_assignment.
// Strictly blocks kepsek, siswa, orang_tua, and other guru_mapel teaching different subjects in the same class.
func CanManageTeachingAssignment(db database.Database, actor ActorContext, taID string) (bool, *models.TeachingAssignment, error) {
	taID = strings.TrimSpace(taID)
	if db == nil || taID == "" {
		return false, nil, nil
	}
	role := strings.ToLower(strings.TrimSpace(actor.Role))
	if role == auth.RoleKepsek || role == auth.RoleSiswa || role == auth.RoleOrangTua {
		return false, nil, nil
	}

	var ta models.TeachingAssignment
	q := db.Where("id = ?", taID)
	if role != auth.RoleSuperAdmin {
		if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
			return false, nil, nil
		}
		q = q.Where("school_id = ?", strings.TrimSpace(*actor.SchoolID))
	}
	if err := q.First(&ta).Error(); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil, nil
		}
		return false, nil, err
	}

	if auth.IsAdminLike(role) {
		return true, &ta, nil
	}
	if strings.TrimSpace(actor.UserID) == "" {
		return false, nil, nil
	}
	if role == auth.RoleGuruMapel {
		if !ta.IsActive {
			return false, nil, nil
		}
		return strings.TrimSpace(ta.TeacherID) == strings.TrimSpace(actor.UserID), &ta, nil
	}
	if role == auth.RoleWaliKelas || role == auth.LegacyRoleGuru {
		if ta.IsActive && strings.TrimSpace(ta.TeacherID) == strings.TrimSpace(actor.UserID) {
			return true, &ta, nil
		}
		homeroomOK, err := CanManageHomeroomClass(db, actor, ta.ClassID)
		if err != nil || !homeroomOK {
			return false, nil, err
		}
		return true, &ta, nil
	}
	return false, nil, nil
}
