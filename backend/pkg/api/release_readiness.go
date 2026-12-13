package api

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"
)

type releaseReadinessRepository struct {
	DB database.Database
}

func NewReleaseReadinessRepository(db database.Database) *releaseReadinessRepository {
	return &releaseReadinessRepository{DB: db}
}

type readinessProfileGate struct {
	Passed            bool     `json:"passed"`
	MissingFields     []string `json:"missing_fields"`
	HasNPSN           bool     `json:"has_npsn"`
	HasHeadmasterSign bool     `json:"has_headmaster_sign"`
	HasSchoolStamp    bool     `json:"has_school_stamp"`
	HasReportDate     bool     `json:"has_report_date"`
	Issues            []string `json:"issues"`
}

type readinessIncompleteClass struct {
	ClassID            string `json:"class_id"`
	ClassName          string `json:"class_name"`
	TotalStudents      int    `json:"total_students"`
	ReadyStudents      int    `json:"ready_students"`
	FinalizedStudents  int    `json:"finalized_students"`
	IncompleteStudents int    `json:"incomplete_students"`
}

type readinessCoverageGate struct {
	Passed            bool                       `json:"passed"`
	TotalClasses      int                        `json:"total_classes"`
	TotalStudents     int                        `json:"total_students"`
	ReadyStudents     int                        `json:"ready_students"`
	FinalizedStudents int                        `json:"finalized_students"`
	IncompleteClasses []readinessIncompleteClass `json:"incomplete_classes"`
	Issues            []string                   `json:"issues"`
}

type readinessIntegrityGate struct {
	Passed               bool     `json:"passed"`
	CheckedSnapshots     int      `json:"checked_snapshots"`
	HashMismatches       int      `json:"hash_mismatches"`
	EmptySnapshots       int      `json:"empty_snapshots"`
	InvalidWeightConfigs int      `json:"invalid_weight_configs"`
	Issues               []string `json:"issues"`
}

type readinessSecurityGate struct {
	Passed                        bool     `json:"passed"`
	StorageReady                  bool     `json:"storage_ready"`
	SubscriptionActive            bool     `json:"subscription_active"`
	ActiveExpiredCBTAttemptsStuck int      `json:"active_expired_cbt_attempts_stuck"`
	AuditLoggingActive            bool     `json:"audit_logging_active"`
	JWTSecretConfigured           bool     `json:"jwt_secret_configured"`
	Issues                        []string `json:"issues"`
}

type releaseReadinessGates struct {
	Profile   readinessProfileGate   `json:"profile"`
	Coverage  readinessCoverageGate  `json:"coverage"`
	Integrity readinessIntegrityGate `json:"integrity"`
	Security  readinessSecurityGate  `json:"security"`
}

type releaseReadinessResponse struct {
	SchoolID     string                `json:"school_id"`
	AcademicYear string                `json:"academic_year"`
	Semester     int                   `json:"semester"`
	ClassID      string                `json:"class_id,omitempty"`
	EvaluatedAt  time.Time             `json:"evaluated_at"`
	OverallReady bool                  `json:"overall_ready"`
	Gates        releaseReadinessGates `json:"gates"`
}

func isJWTSecretProperlyConfigured() bool {
	key, err := auth.SigningKey()
	if err != nil {
		return false
	}
	trimmed := strings.TrimSpace(string(key))
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, weak := range []string{"change-me", "changeme", "default", "secret", "your-secret-key", "replace-me"} {
		if lower == weak || strings.Contains(lower, "change-me") {
			return false
		}
	}
	return true
}

// Evaluate serves GET /api/v1/reports/release-readiness?academic_year=...&semester=...&class_id=<optional>
func (r *releaseReadinessRepository) Evaluate(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	isOversight := auth.IsSchoolOversightRole(actor.Role)
	isWali := actor.Role == auth.RoleWaliKelas
	if !isOversight && !isWali {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	if actor.SchoolID == nil || strings.TrimSpace(*actor.SchoolID) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return
	}
	schoolID := strings.TrimSpace(*actor.SchoolID)

	academicYear, semester, err := resolveDashboardTerm(ctxDB, &schoolID, c.Query("academic_year"), c.Query("semester"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var school models.School
	if err := ctxDB.Where("id = ?", schoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	requestedClassID := strings.TrimSpace(c.Query("class_id"))
	var targetClasses []models.Class
	if requestedClassID != "" {
		if !isValidUUID(requestedClassID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid class_id"})
			return
		}
		var cls models.Class
		if err := ctxDB.Where("id = ? AND school_id = ?", requestedClassID, schoolID).First(&cls).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "class not found"})
			return
		}
		if isWali {
			allowed, permErr := CanManageHomeroomClass(ctxDB, actor, cls.ID)
			if permErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom permission"})
				return
			}
			if !allowed {
				c.JSON(http.StatusForbidden, gin.H{"error": "wali kelas hanya dapat memeriksa kesiapan rapor kelas binaannya sendiri"})
				return
			}
		}
		targetClasses = []models.Class{cls}
	} else {
		q := ctxDB.Model(&models.Class{}).Where("school_id = ?", schoolID)
		if isWali {
			if actor.UserID == "" {
				c.JSON(http.StatusForbidden, gin.H{"error": "missing homeroom teacher identity"})
				return
			}
			q = q.Where("homeroom_teacher_id = ?", actor.UserID)
		}
		if err := q.Find(&targetClasses).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load classes"})
			return
		}
		sort.SliceStable(targetClasses, func(i, j int) bool {
			return naturalCodeLess(targetClasses[i].Name, targetClasses[j].Name)
		})
	}

	// --- Gate 1: Profile Gate ---
	var missingFields []string
	if isKurmerSchool(school) {
		missingFields = missingRequiredKurmerSchoolFields(school)
	} else {
		missingFields = missingRequiredSchoolProfileFields(school)
	}
	hasNPSN := strings.TrimSpace(school.NPSN) != ""
	hasHeadmasterSign := strings.TrimSpace(school.HeadmasterSign) != ""
	hasSchoolStamp := strings.TrimSpace(school.SchoolStamp) != ""
	hasReportDate := strings.TrimSpace(school.ReportDate) != ""

	profileIssues := make([]string, 0)
	if len(missingFields) > 0 {
		profileIssues = append(profileIssues, "Field wajib profil sekolah belum lengkap: "+strings.Join(missingFields, ", "))
	}
	if !hasNPSN {
		profileIssues = append(profileIssues, "NPSN sekolah belum diisi")
	}
	if !hasHeadmasterSign {
		profileIssues = append(profileIssues, "Tanda tangan kepala sekolah belum diunggah")
	}
	if !hasSchoolStamp {
		profileIssues = append(profileIssues, "Stempel sekolah belum diunggah")
	}
	if !hasReportDate {
		profileIssues = append(profileIssues, "Tanggal penerbitan rapor belum diatur")
	}
	profileGate := readinessProfileGate{
		Passed:            len(missingFields) == 0 && hasNPSN && hasHeadmasterSign && hasSchoolStamp && hasReportDate,
		MissingFields:     missingFields,
		HasNPSN:           hasNPSN,
		HasHeadmasterSign: hasHeadmasterSign,
		HasSchoolStamp:    hasSchoolStamp,
		HasReportDate:     hasReportDate,
		Issues:            profileIssues,
	}

	// --- Gate 2: Coverage Gate ---
	// Preload finalized report cards for the school + term once.
	var allFinalizedRCs []models.ReportCard
	if err := ctxDB.Model(&models.ReportCard{}).
		Where("school_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, academicYear, semester, models.ReportCardFinalized).
		Find(&allFinalizedRCs).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load finalized report cards"})
		return
	}
	finalizedByStudent := make(map[string]models.ReportCard, len(allFinalizedRCs))
	for _, rc := range allFinalizedRCs {
		finalizedByStudent[rc.StudentID] = rc
	}

	coverageGate := readinessCoverageGate{
		TotalClasses:      len(targetClasses),
		IncompleteClasses: make([]readinessIncompleteClass, 0),
		Issues:            make([]string, 0),
	}
	scopedStudentSet := make(map[string]bool)

	for _, cls := range targetClasses {
		var checklist reportChecklistResult
		var chkErr error
		if isKurmerSchool(school) {
			checklist, chkErr = buildKurmerReportChecklist(ctxDB, school, cls.ID, academicYear, semester)
		} else {
			sid := school.ID
			checklist, chkErr = buildReportChecklist(ctxDB, &sid, cls.ID, academicYear, semester)
		}
		if chkErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to evaluate report checklist"})
			return
		}

		classFinalized := 0
		for _, st := range checklist.Students {
			scopedStudentSet[st.StudentID] = true
			if _, isFin := finalizedByStudent[st.StudentID]; isFin {
				classFinalized++
			}
		}

		coverageGate.TotalStudents += checklist.Total
		coverageGate.ReadyStudents += checklist.ReadyCount
		coverageGate.FinalizedStudents += classFinalized

		if checklist.Total == 0 || checklist.ReadyCount < checklist.Total {
			incomplete := checklist.Total - checklist.ReadyCount
			if incomplete < 0 {
				incomplete = 0
			}
			coverageGate.IncompleteClasses = append(coverageGate.IncompleteClasses, readinessIncompleteClass{
				ClassID:            cls.ID,
				ClassName:          cls.Name,
				TotalStudents:      checklist.Total,
				ReadyStudents:      checklist.ReadyCount,
				FinalizedStudents:  classFinalized,
				IncompleteStudents: incomplete,
			})
		}
	}

	if coverageGate.TotalStudents == 0 {
		coverageGate.Issues = append(coverageGate.Issues, "Belum ada peserta didik aktif terdaftar pada cakupan evaluasi")
	} else if coverageGate.ReadyStudents < coverageGate.TotalStudents {
		coverageGate.Issues = append(coverageGate.Issues, fmt.Sprintf("%d dari %d peserta didik belum lengkap komponen rapornya", coverageGate.TotalStudents-coverageGate.ReadyStudents, coverageGate.TotalStudents))
	}
	coverageGate.Passed = coverageGate.TotalStudents > 0 && coverageGate.ReadyStudents == coverageGate.TotalStudents

	// --- Gate 3: Integrity Gate ---
	integrityGate := readinessIntegrityGate{
		Issues: make([]string, 0),
	}
	scopeByStudent := requestedClassID != "" || isWali
	for _, rc := range allFinalizedRCs {
		if scopeByStudent && !scopedStudentSet[rc.StudentID] {
			continue
		}
		integrityGate.CheckedSnapshots++
		if len(rc.Snapshot) == 0 {
			integrityGate.EmptySnapshots++
			continue
		}
		computed := fmt.Sprintf("%x", sha256.Sum256(rc.Snapshot))
		if strings.TrimSpace(rc.SnapshotHash) == "" || !strings.EqualFold(computed, strings.TrimSpace(rc.SnapshotHash)) {
			integrityGate.HashMismatches++
		}
	}

	var weightConfigs []models.GradebookWeightConfig
	_ = ctxDB.Model(&models.GradebookWeightConfig{}).
		Where("school_id = ?", schoolID).
		Find(&weightConfigs).Error
	for _, cfg := range weightConfigs {
		if cfg.FormatifWeight+cfg.SumatifWeight+cfg.SasSatWeight != 100 {
			integrityGate.InvalidWeightConfigs++
		}
	}

	if integrityGate.HashMismatches > 0 {
		integrityGate.Issues = append(integrityGate.Issues, fmt.Sprintf("Ditemukan %d snapshot rapor final dengan ketidakcocokan hash SHA-256", integrityGate.HashMismatches))
	}
	if integrityGate.EmptySnapshots > 0 {
		integrityGate.Issues = append(integrityGate.Issues, fmt.Sprintf("Ditemukan %d rapor final dengan data snapshot kosong", integrityGate.EmptySnapshots))
	}
	if integrityGate.InvalidWeightConfigs > 0 {
		integrityGate.Issues = append(integrityGate.Issues, fmt.Sprintf("Ditemukan %d konfigurasi bobot nilai yang totalnya tidak sama dengan 100%%", integrityGate.InvalidWeightConfigs))
	}
	integrityGate.Passed = integrityGate.HashMismatches == 0 && integrityGate.EmptySnapshots == 0 && integrityGate.InvalidWeightConfigs == 0

	// --- Gate 4: Security Gate ---
	now := time.Now().UTC()
	_, storageErr := storage.ValidateFromEnv(c.Request.Context())
	storageReady := storageErr == nil

	subscriptionActive := !isSubscriptionExpired(school, subscriptionNow())

	// Check CBT attempts still in_progress past expires_at + exam grace_seconds
	stuckCBT := 0
	var inProgressAttempts []models.CBTAttempt
	if err := ctxDB.Model(&models.CBTAttempt{}).
		Where("school_id = ? AND status = ?", schoolID, models.CBTAttemptStatusInProgress).
		Find(&inProgressAttempts).Error; err == nil && len(inProgressAttempts) > 0 {
		examGrace := make(map[string]int, len(inProgressAttempts))
		examIDs := make([]string, 0, len(inProgressAttempts))
		seenExam := make(map[string]bool, len(inProgressAttempts))
		for _, att := range inProgressAttempts {
			if !seenExam[att.ExamID] {
				seenExam[att.ExamID] = true
				examIDs = append(examIDs, att.ExamID)
			}
		}
		if len(examIDs) > 0 {
			var exams []models.CBTExam
			if err := ctxDB.Model(&models.CBTExam{}).
				Where("school_id = ? AND id IN ?", schoolID, examIDs).
				Find(&exams).Error; err == nil {
				for _, ex := range exams {
					examGrace[ex.ID] = ex.GraceSeconds
				}
			}
		}
		for _, att := range inProgressAttempts {
			graceDur := time.Duration(examGrace[att.ExamID]) * time.Second
			if now.After(att.ExpiresAt.Add(graceDur)) {
				stuckCBT++
			}
		}
	}

	var auditCount int64
	auditLoggingActive := ctxDB.Model(&models.AuditLog{}).Where("school_id = ?", schoolID).Count(&auditCount).Error == nil
	jwtConfigured := isJWTSecretProperlyConfigured()

	securityIssues := make([]string, 0)
	if !storageReady {
		securityIssues = append(securityIssues, "Penyimpanan objek/berkas belum siap")
	}
	if !subscriptionActive {
		securityIssues = append(securityIssues, "Langganan sekolah tidak aktif (kedaluwarsa)")
	}
	if stuckCBT > 0 {
		securityIssues = append(securityIssues, fmt.Sprintf("Terdapat %d sesi ujian CBT kedaluwarsa yang masih berstatus in_progress", stuckCBT))
	}
	if !auditLoggingActive {
		securityIssues = append(securityIssues, "Pencatatan audit log tidak aktif")
	}
	if !jwtConfigured {
		securityIssues = append(securityIssues, "JWT secret belum dikonfigurasi dengan aman")
	}

	securityGate := readinessSecurityGate{
		Passed:                        storageReady && subscriptionActive && stuckCBT == 0 && auditLoggingActive && jwtConfigured,
		StorageReady:                  storageReady,
		SubscriptionActive:            subscriptionActive,
		ActiveExpiredCBTAttemptsStuck: stuckCBT,
		AuditLoggingActive:            auditLoggingActive,
		JWTSecretConfigured:           jwtConfigured,
		Issues:                        securityIssues,
	}

	overallReady := profileGate.Passed && coverageGate.Passed && integrityGate.Passed && securityGate.Passed

	c.JSON(http.StatusOK, gin.H{
		"data": releaseReadinessResponse{
			SchoolID:     schoolID,
			AcademicYear: academicYear,
			Semester:     semester,
			ClassID:      requestedClassID,
			EvaluatedAt:  now,
			OverallReady: overallReady,
			Gates: releaseReadinessGates{
				Profile:   profileGate,
				Coverage:  coverageGate,
				Integrity: integrityGate,
				Security:  securityGate,
			},
		},
	})
}
