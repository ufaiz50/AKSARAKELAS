package api

import (
	"context"
	"net/http"
	"os"
	"strings"

	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"

	// "time"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	// "golang.org/x/time/rate"
)

func ContextMiddleware(bookRepository BookRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("appCtx", bookRepository)
		c.Next()
	}
}

func NewRouter(logger *zap.Logger, db database.Database, ctx *context.Context) *gin.Engine {
	bookRepository := NewBookRepository(db, ctx)
	studentRepository := NewStudentRepository(db, ctx)
	classRepository := NewClassRepository(db, ctx)
	gradeRepository := NewGradeRepository(db, ctx)
	reportRepository := NewReportRepository(db)
	reportSummaryRepository := NewReportSummaryRepository(db)
	dashboardRepository := NewDashboardRepository(db)
	academicRepository := NewAcademicRepository(db)
	schoolRepository := NewSchoolRepository(db)
	schoolProfileRepository := NewSchoolProfileRepository(db)
	subscriptionRepository := NewSubscriptionRepository(db)
	attendanceRepository := NewAttendanceRepository(db, ctx)
	reportNoteRepository := NewReportNoteRepository(db, ctx)
	enrollmentRepository := NewEnrollmentRepository(db, ctx)
	userRepository := NewUserRepository(db, ctx)
	assessmentGroupRepo := NewAssessmentGroupRepository(db)
	assessmentTypeRepo := NewAssessmentTypeRepository(db, ctx)
	curriculumTemplateRepo := NewCurriculumTemplateRepository(db)
	structureTypeRepo := NewStructureTypeRepository(db)
	reportCategoryRepo := NewReportCategoryRepository(db)
	narrativeMappingRepo := NewNarrativeMappingRepository(db)
	developmentNarrativeRepo := NewDevelopmentNarrativeRepository(db)
	studentEvidenceRepo := NewStudentEvidenceRepository(db)
	studentHealthRepo := NewStudentHealthRepository(db)
	parentReflectionRepo := NewParentReflectionRepository(db)
	excelExchangeRepo := NewExcelExchangeRepository(db)
	auditLogRepo := NewAuditLogRepository(db)
	paiRepo := NewPAIRepository(db)
	ppraRepo := NewPPRARepository(db)
	kokurikulerRepo := NewKokurikulerRepository(db)
	mulokRepo := NewMulokRepository(db)
	extracurricularRepo := NewExtracurricularRepository(db)
	coverPdfRepo := NewCoverPdfRepository(db)
	reportWatermarkRepo := NewReportWatermarkRepository(db)
	docxTemplateRepo := NewDocxTemplateRepository(db)
	parentLinkRepo := NewParentLinkRepository(db)
	teachingAssignmentRepo := NewTeachingAssignmentRepository(db)
	classScheduleRepo := NewClassScheduleRepository(db)
	mediaRepo := NewMediaRepository(db)
	studentTokenRepo := NewStudentTokenRepository(db)
	lmsClassroomRepo := NewLMSClassroomRepository(db)
	lmsMaterialRepo := NewLMSMaterialRepository(db)
	lmsAnnouncementRepo := NewLMSAnnouncementRepository(db)
	lmsAssignmentRepo := NewLMSAssignmentRepository(db)
	lmsAttendanceRepo := NewLMSAttendanceRepository(db)
	cbtQuestionRepo := NewCBTQuestionRepository(db)
	cbtExamRepo := NewCBTExamRepository(db)
	cbtAttemptRepo := NewCBTAttemptRepository(db)
	cbtGradingRepo := NewCBTGradingRepository(db)
	gradebookRepo := NewGradebookRepository(db)
	p5ProjectRepo := NewP5ProjectRepository(db)
	studentEkskulRepo := NewStudentExtracurricularRepository(db)
	studentPromoRepo := NewStudentPromotionRepository(db)
	portalRepo := NewPortalRepository(db)
	notificationRepo := NewNotificationRepository(db)
	releaseReadinessRepo := NewReleaseReadinessRepository(db)

	redisClient := middleware.NewOptionalRedisClient()
	tenantCache := cache.NewTenantCache(redisClient)
	schoolProfileRepository.Cache = tenantCache
	schoolRepository.Cache = tenantCache
	docxTemplateRepo.Cache = tenantCache
	academicRepository.Cache = tenantCache
	dashboardRepository.Cache = tenantCache
	reportRepository.Cache = tenantCache

	bgJobWorker := NewBackgroundJobWorker(db, redisClient, logger)
	backgroundJobRepo := NewBackgroundJobRepository(db, bgJobWorker)
	paymentRepo := NewPaymentRepository(db, tenantCache)

	middleware.ConfigureStudentTokenRevocation(redisClient, NewStudentSessionDBChecker(db))
	rateLimitStore := middleware.NewRateLimitStore(redisClient)
	loginRateLimiter := middleware.LoginRateLimiter(rateLimitStore)
	refreshRateLimiter := middleware.RefreshRateLimiter(rateLimitStore)
	mediaUploadRateLimiter := middleware.MediaUploadRateLimiter(rateLimitStore)
	studentRedeemRateLimiter := middleware.StudentTokenRedeemRateLimiter(rateLimitStore)
	cbtAutosaveRateLimiter := middleware.CBTAutosaveRateLimiter(rateLimitStore)
	gradebookDescRateLimiter := middleware.GradebookDescriptionRateLimiter(rateLimitStore)
	exportJobRateLimiter := middleware.ExportJobRateLimiter(rateLimitStore)
	paymentWebhookRateLimiter := middleware.PaymentWebhookRateLimiter(rateLimitStore)

	r := gin.Default()
	if rawProxies := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); rawProxies != "" {
		parts := strings.Split(rawProxies, ",")
		proxies := make([]string, 0, len(parts))
		for _, p := range parts {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				proxies = append(proxies, trimmed)
			}
		}
		if len(proxies) > 0 {
			_ = r.SetTrustedProxies(proxies)
		} else {
			_ = r.SetTrustedProxies(nil)
		}
	} else {
		_ = r.SetTrustedProxies(nil)
	}
	r.Use(ContextMiddleware(bookRepository))

	//r.Use(gin.Logger())
	r.Use(middleware.Logger(logger))
	if gin.Mode() == gin.ReleaseMode {
		r.Use(middleware.Security())
		r.Use(middleware.Xss())
	}
	r.Use(middleware.Cors())
	// r.Use(middleware.RateLimiter(rate.Every(1*time.Minute), 60)) // 60 requests per minute

	// Lightweight liveness endpoint for container orchestrators and reverse proxies.
	health := func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok"})
	}
	r.GET("/health", health)
	r.HEAD("/health", health)

	v1 := r.Group("/api/v1")
	subGuard := RequireActiveSubscription(db)
	staffWriteRoles := middleware.RequireRoles("super_admin", "admin", "wali_kelas", "guru_mapel", "guru")
	staffReadRoles := middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel", "guru")
	{
		v1.GET("/", bookRepository.Healthcheck)
		v1.HEAD("/", bookRepository.Healthcheck)

		// Phase-2 alias endpoints (domain-friendly naming)
		v1.GET("/subjects", middleware.APIKeyAuth(), middleware.JWTAuth(), bookRepository.FindSubjects)
		v1.POST("/subjects", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, bookRepository.CreateSubject)
		v1.PUT("/subjects/reorder", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, bookRepository.ReorderSubjects)
		v1.GET("/subjects/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), bookRepository.FindSubject)
		v1.PUT("/subjects/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, bookRepository.UpdateSubject)
		v1.DELETE("/subjects/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, bookRepository.DeleteSubject)

		v1.GET("/students", middleware.APIKeyAuth(), middleware.JWTAuth(), studentRepository.FindStudents)
		v1.POST("/students", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, studentRepository.CreateStudent)
		v1.GET("/students/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), studentRepository.FindStudent)
		v1.PUT("/students/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, studentRepository.UpdateStudent)
		v1.DELETE("/students/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, studentRepository.DeleteStudent)

		v1.GET("/classes", middleware.APIKeyAuth(), middleware.JWTAuth(), classRepository.FindClasses)
		v1.POST("/classes", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classRepository.CreateClass)
		v1.PUT("/classes/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classRepository.UpdateClass)
		v1.DELETE("/classes/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classRepository.DeleteClass)

		v1.GET("/grades", middleware.APIKeyAuth(), middleware.JWTAuth(), gradeRepository.FindGrades)
		v1.POST("/grades", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradeRepository.CreateGrade)
		v1.POST("/grades/generate", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradeRepository.GenerateGrades)
		v1.PUT("/grades/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradeRepository.BulkUpdateGrades)
		v1.GET("/grades/completeness", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"), gradeRepository.GradeCompleteness)
		v1.PUT("/grades/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradeRepository.UpdateGrade)
		v1.DELETE("/grades/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, gradeRepository.DeleteGrade)

		v1.GET("/attendances", middleware.APIKeyAuth(), middleware.JWTAuth(), attendanceRepository.FindAttendances)
		v1.PUT("/attendances", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, attendanceRepository.UpsertAttendance)

		v1.GET("/report-notes", middleware.APIKeyAuth(), middleware.JWTAuth(), reportNoteRepository.FindReportNotes)
		v1.PUT("/report-notes", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, reportNoteRepository.UpsertReportNote)

		v1.GET("/enrollments", middleware.APIKeyAuth(), middleware.JWTAuth(), enrollmentRepository.FindEnrollments)
		v1.POST("/enrollments", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, enrollmentRepository.CreateEnrollment)
		v1.PUT("/enrollments/:id/close", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, enrollmentRepository.CloseEnrollment)

		v1.GET("/reports/classes/:class_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel", "guru"), reportRepository.PrintReportCardClassPDF)
		v1.GET("/reports/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintReportCardStudentPDF)
		v1.GET("/reports/students/:student_id/docx", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintReportCardStudentDOCX)
		// Dynamic per-category report cards (category comes from report_categories).
		v1.GET("/reports/categories/:category/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintDynamicCategoryStudentPDF)
		v1.GET("/reports/categories/:category/classes/:class_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel", "guru"), reportRepository.PrintDynamicCategoryClassPDF)
		v1.GET("/reports/students/:student_id/preview", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PreviewReportCardStudentHTML)
		v1.GET("/reports/students/:student_id/snapshot", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.GetStudentReportSnapshot)
		v1.GET("/reports/summary", middleware.APIKeyAuth(), middleware.JWTAuth(), reportSummaryRepository.Summary)
		v1.GET("/reports/classes/:class_id/checklist", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"), reportRepository.ChecklistReportCardsByClass)
		v1.POST("/reports/classes/:class_id/finalize-ready", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "wali_kelas"), subGuard, reportRepository.FinalizeReportCardsByClass)
		v1.POST("/reports/students/:student_id/unlock-finalized", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportRepository.UnlockFinalizedReportCard)

		// Fase 3.3: E-Raport Resmi SD-SMP-SMA (P5/Kokurikuler, Ekstrakurikuler, Keputusan Kenaikan/Kelulusan)
		homeroomWriteRoles := middleware.RequireRoles("super_admin", "admin", "wali_kelas", "guru")
		v1.GET("/reports/p5-projects", middleware.APIKeyAuth(), middleware.JWTAuth(), p5ProjectRepo.ListProjects)
		v1.POST("/reports/p5-projects", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, p5ProjectRepo.CreateProject)
		v1.PUT("/reports/p5-projects/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, p5ProjectRepo.UpdateProject)
		v1.DELETE("/reports/p5-projects/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, p5ProjectRepo.DeleteProject)
		v1.GET("/reports/p5-projects/:id/assessments", middleware.APIKeyAuth(), middleware.JWTAuth(), p5ProjectRepo.ListAssessments)
		v1.PUT("/reports/p5-projects/:id/assessments", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, p5ProjectRepo.BulkUpsertAssessments)
		v1.PUT("/reports/p5-projects/:id/assessments/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, p5ProjectRepo.BulkUpsertAssessments)
		v1.GET("/reports/extracurriculars", middleware.APIKeyAuth(), middleware.JWTAuth(), studentEkskulRepo.List)
		v1.PUT("/reports/extracurriculars", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, studentEkskulRepo.BulkUpsert)
		v1.PUT("/reports/extracurriculars/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, studentEkskulRepo.BulkUpsert)
		v1.GET("/reports/promotions", middleware.APIKeyAuth(), middleware.JWTAuth(), studentPromoRepo.List)
		v1.PUT("/reports/promotions", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, studentPromoRepo.BulkUpsert)
		v1.PUT("/reports/promotions/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), homeroomWriteRoles, subGuard, studentPromoRepo.BulkUpsert)
		v1.GET("/reports/students/:student_id/cover-pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), coverPdfRepo.PrintStudentCoverPDF)
		v1.GET("/reports/students/:student_id/cover", middleware.APIKeyAuth(), middleware.JWTAuth(), coverPdfRepo.PrintStudentCoverHTML)
		v1.GET("/report-watermarks", middleware.APIKeyAuth(), middleware.JWTAuth(), reportWatermarkRepo.ListWatermarks)
		v1.POST("/report-watermarks", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportWatermarkRepo.CreateWatermark)
		v1.PUT("/report-watermarks/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportWatermarkRepo.UpdateWatermark)
		v1.DELETE("/report-watermarks/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportWatermarkRepo.DeleteWatermark)
		v1.GET("/reports/students/:student_id/cover-docx", middleware.APIKeyAuth(), middleware.JWTAuth(), docxTemplateRepo.PrintStudentCoverDocx)

		// DOCX Template management — only admin/super_admin can manage templates
		v1.POST("/reports/cover-template/upload", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, docxTemplateRepo.UploadCoverTemplate)
		v1.GET("/reports/cover-template/placeholders", middleware.APIKeyAuth(), middleware.JWTAuth(), docxTemplateRepo.GetCoverTemplatePlaceholders)
		v1.DELETE("/reports/cover-template", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, docxTemplateRepo.DeleteCoverTemplate)
		v1.GET("/dashboard/summary", middleware.APIKeyAuth(), middleware.JWTAuth(), dashboardRepository.Summary)

		v1.GET("/academic-years", middleware.APIKeyAuth(), middleware.JWTAuth(), academicRepository.ListAcademicYears)
		v1.POST("/academic-years", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.CreateAcademicYear)
		v1.PUT("/academic-years/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.UpdateAcademicYear)
		v1.DELETE("/academic-years/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.DeleteAcademicYear)
		v1.GET("/semesters", middleware.APIKeyAuth(), middleware.JWTAuth(), academicRepository.ListSemesters)
		v1.POST("/semesters", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.CreateSemester)
		v1.PUT("/semesters/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.UpdateSemester)
		v1.DELETE("/semesters/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, academicRepository.DeleteSemester)

		v1.GET("/classes/:class_id/assessment-groups", middleware.APIKeyAuth(), middleware.JWTAuth(), assessmentGroupRepo.ListClassAssessmentGroups)
		v1.POST("/assessment-groups", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentGroupRepo.CreateAssessmentGroup)
		v1.POST("/assessment-groups/:id/copy", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentGroupRepo.CopyAssessmentGroup)
		v1.PUT("/assessment-groups/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentGroupRepo.UpdateAssessmentGroup)
		v1.DELETE("/assessment-groups/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentGroupRepo.DeleteAssessmentGroup)
		v1.PUT("/assessment-groups/:id/subjects", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentGroupRepo.AssignSubjectsToGroup)

		v1.GET("/assessment-types", middleware.APIKeyAuth(), middleware.JWTAuth(), assessmentTypeRepo.ListAssessmentTypes)
		v1.POST("/assessment-types", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentTypeRepo.CreateAssessmentType)
		v1.PUT("/assessment-types/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentTypeRepo.UpdateAssessmentType)
		v1.DELETE("/assessment-types/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, assessmentTypeRepo.DeleteAssessmentType)
		v1.GET("/curriculum-templates", middleware.APIKeyAuth(), middleware.JWTAuth(), curriculumTemplateRepo.List)
		v1.GET("/curriculum-templates/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), curriculumTemplateRepo.Find)
		v1.POST("/curriculum-templates", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, curriculumTemplateRepo.Create)
		v1.PUT("/curriculum-templates/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, curriculumTemplateRepo.Update)
		v1.DELETE("/curriculum-templates/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, curriculumTemplateRepo.Delete)
		v1.GET("/structure-types", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), structureTypeRepo.List)
		v1.POST("/structure-types", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, structureTypeRepo.Create)
		v1.PUT("/structure-types/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, structureTypeRepo.Update)
		v1.DELETE("/structure-types/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, structureTypeRepo.Delete)
		v1.GET("/report-categories", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), reportCategoryRepo.List)
		v1.POST("/report-categories", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportCategoryRepo.Create)
		v1.PUT("/report-categories/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportCategoryRepo.Update)
		v1.DELETE("/report-categories/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, reportCategoryRepo.Delete)
		v1.GET("/subjects/:id/narrative-mappings", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), narrativeMappingRepo.List)
		v1.PUT("/subjects/:id/narrative-mappings", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, narrativeMappingRepo.Save)
		v1.POST("/curriculum-templates/:id/apply", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, curriculumTemplateRepo.Apply)
		v1.GET("/development-narratives", middleware.APIKeyAuth(), middleware.JWTAuth(), developmentNarrativeRepo.List)
		v1.POST("/development-narratives/generate", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, developmentNarrativeRepo.Generate)
		v1.PUT("/development-narratives/manual", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, developmentNarrativeRepo.UpsertManual)
		v1.PUT("/development-narratives/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, developmentNarrativeRepo.Update)
		v1.POST("/development-narratives/:id/reset", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, developmentNarrativeRepo.Reset)
		v1.GET("/student-evidences", middleware.APIKeyAuth(), middleware.JWTAuth(), studentEvidenceRepo.List)
		v1.POST("/student-evidences", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentEvidenceRepo.Upload)
		v1.GET("/student-evidences/:id/file", middleware.APIKeyAuth(), middleware.JWTAuth(), studentEvidenceRepo.File)
		v1.PUT("/student-evidences/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentEvidenceRepo.Update)
		v1.DELETE("/student-evidences/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentEvidenceRepo.Delete)
		v1.GET("/student-health", middleware.APIKeyAuth(), middleware.JWTAuth(), studentHealthRepo.List)
		v1.PUT("/student-health", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentHealthRepo.Upsert)
		v1.PUT("/student-health/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentHealthRepo.BulkUpsert)
		v1.DELETE("/student-health/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentHealthRepo.Delete)
		v1.GET("/parent-reflections", middleware.APIKeyAuth(), middleware.JWTAuth(), parentReflectionRepo.List)
		v1.PUT("/parent-reflections", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, parentReflectionRepo.Upsert)
		v1.POST("/parent-reflections/:id/confirm", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, parentReflectionRepo.Confirm)
		v1.POST("/excel/import/:target", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, excelExchangeRepo.Import)
		v1.GET("/excel/export/:target", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), excelExchangeRepo.Export)
		v1.GET("/excel/template/:target", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), excelExchangeRepo.Template)
		v1.GET("/audit-logs", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), auditLogRepo.List)
		v1.POST("/pai/setup", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, paiRepo.Setup)
		v1.GET("/pai/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintPAIStudentPDF)
		v1.POST("/ppra/setup", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, ppraRepo.Setup)
		v1.GET("/ppra/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintPPRAStudentPDF)
		v1.POST("/kokurikuler/setup", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, kokurikulerRepo.Setup)
		v1.POST("/mulok/setup", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, mulokRepo.Setup)
		v1.GET("/mulok/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintMulokStudentPDF)
		v1.POST("/extracurricular/setup", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, extracurricularRepo.Setup)
		v1.GET("/extracurricular/students/:student_id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), reportRepository.PrintExtracurricularStudentPDF)

		// Fase 1.2: Parent-Student Links
		v1.GET("/parent-links", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), parentLinkRepo.List)
		v1.POST("/parent-links", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, parentLinkRepo.Create)
		v1.DELETE("/parent-links/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, parentLinkRepo.Delete)
		v1.GET("/parent-links/me", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("orang_tua"), parentLinkRepo.ListMyChildren)

		// Fase 1.3: Teaching Assignments & Class Schedules
		v1.GET("/teaching-assignments", middleware.APIKeyAuth(), middleware.JWTAuth(), teachingAssignmentRepo.List)
		v1.POST("/teaching-assignments", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, teachingAssignmentRepo.Create)
		v1.PUT("/teaching-assignments/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, teachingAssignmentRepo.Update)
		v1.DELETE("/teaching-assignments/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, teachingAssignmentRepo.Delete)

		v1.GET("/schedules", middleware.APIKeyAuth(), middleware.JWTAuth(), classScheduleRepo.List)
		v1.POST("/schedules", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classScheduleRepo.Create)
		v1.PUT("/schedules/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classScheduleRepo.Update)
		v1.DELETE("/schedules/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, classScheduleRepo.Delete)

		// Fase 1.4: Unified Private Media Storage
		v1.POST("/media/upload", middleware.APIKeyAuth(), middleware.JWTAuth(), mediaUploadRateLimiter, subGuard, mediaRepo.Upload)
		v1.GET("/media/:id/stream", middleware.APIKeyAuth(), middleware.JWTAuth(), mediaRepo.Stream)
		v1.GET("/media/:id/presign", middleware.APIKeyAuth(), middleware.JWTAuth(), mediaRepo.Presign)

		// Fase 2.1: Per-Session Student Access Tokens
		v1.POST("/student-tokens/redeem", middleware.APIKeyAuth(), studentRedeemRateLimiter, studentTokenRepo.RedeemToken)
		v1.GET("/student-sessions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, studentTokenRepo.ListSessions)
		v1.POST("/student-sessions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.CreateSession)
		v1.POST("/student-sessions/:id/tokens/generate", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.GenerateTokens)
		v1.POST("/student-sessions/:id/tokens/generate-pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.GenerateTokensPDF)
		v1.GET("/student-sessions/:id/tokens", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, studentTokenRepo.ListSessionTokens)
		v1.POST("/student-sessions/:id/tokens/:student_id/rotate", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.RotateStudentToken)
		v1.POST("/student-sessions/:id/tokens/:student_id/revoke", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.RevokeStudentToken)
		v1.POST("/student-sessions/:id/close", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, studentTokenRepo.CloseSession)

		// Fase 2.2: Virtual Classrooms, Modules, Materials & Announcements
		v1.GET("/lms/classrooms", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsClassroomRepo.ListClassrooms)
		v1.GET("/lms/classrooms/:ta_id", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsClassroomRepo.GetClassroom)
		v1.GET("/lms/classrooms/:ta_id/modules", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsClassroomRepo.ListModules)
		v1.POST("/lms/classrooms/:ta_id/modules", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsClassroomRepo.CreateModule)
		v1.PUT("/lms/modules/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsClassroomRepo.UpdateModule)
		v1.DELETE("/lms/modules/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsClassroomRepo.DeleteModule)
		v1.POST("/lms/classrooms/:ta_id/materials", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsMaterialRepo.CreateMaterial)
		v1.GET("/lms/materials/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsMaterialRepo.GetMaterial)
		v1.PUT("/lms/materials/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsMaterialRepo.UpdateMaterial)
		v1.DELETE("/lms/materials/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsMaterialRepo.DeleteMaterial)
		v1.POST("/lms/materials/:id/progress", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), subGuard, lmsMaterialRepo.RecordProgress)
		v1.GET("/lms/classrooms/:ta_id/progress", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsMaterialRepo.ClassroomProgress)
		v1.GET("/lms/classrooms/:ta_id/announcements", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAnnouncementRepo.ListAnnouncements)
		v1.POST("/lms/classrooms/:ta_id/announcements", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAnnouncementRepo.CreateAnnouncement)
		v1.PUT("/lms/announcements/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAnnouncementRepo.UpdateAnnouncement)
		v1.DELETE("/lms/announcements/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAnnouncementRepo.DeleteAnnouncement)

		// Fase 2.3: LMS Assignments, Submissions & Grading
		v1.GET("/lms/classrooms/:ta_id/assignments", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAssignmentRepo.ListAssignments)
		v1.POST("/lms/classrooms/:ta_id/assignments", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAssignmentRepo.CreateAssignment)
		v1.GET("/lms/assignments/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAssignmentRepo.GetAssignment)
		v1.PUT("/lms/assignments/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAssignmentRepo.UpdateAssignment)
		v1.DELETE("/lms/assignments/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAssignmentRepo.DeleteAssignment)
		v1.POST("/lms/assignments/:id/submissions", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), subGuard, lmsAssignmentRepo.SubmitAssignment)
		v1.GET("/lms/assignments/:id/submissions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, lmsAssignmentRepo.ListSubmissions)
		v1.GET("/lms/submissions/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAssignmentRepo.GetSubmission)
		v1.PUT("/lms/submissions/:id/grade", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAssignmentRepo.GradeSubmission)

		// Fase 2.4: Per-Session Attendance & 423-Safe E-Raport Sync
		v1.GET("/lms/attendance/sessions", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAttendanceRepo.ListSessions)
		v1.POST("/lms/attendance/sessions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAttendanceRepo.CreateSession)
		v1.GET("/lms/attendance/sessions/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAttendanceRepo.GetSession)
		v1.PUT("/lms/attendance/sessions/:id/records", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, lmsAttendanceRepo.UpsertRecords)
		v1.GET("/lms/attendance/summary", middleware.APIKeyAuth(), middleware.JWTAuth(), lmsAttendanceRepo.Summary)
		v1.POST("/lms/attendance/sync-report", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "wali_kelas", "guru"), subGuard, lmsAttendanceRepo.SyncToReport)

		// Fase 3.1: Bank Soal & Mesin CBT / Kuis / UAS
		v1.GET("/cbt/questions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, cbtQuestionRepo.ListQuestions)
		v1.POST("/cbt/questions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtQuestionRepo.CreateQuestion)
		v1.PUT("/cbt/questions/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtQuestionRepo.UpdateQuestion)
		v1.DELETE("/cbt/questions/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtQuestionRepo.DeleteQuestion)

		v1.GET("/cbt/classrooms/:ta_id/exams", middleware.APIKeyAuth(), middleware.JWTAuth(), cbtExamRepo.ListExams)
		v1.POST("/cbt/classrooms/:ta_id/exams", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtExamRepo.CreateExam)
		v1.GET("/cbt/exams/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), cbtExamRepo.GetExam)
		v1.PUT("/cbt/exams/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtExamRepo.UpdateExam)
		v1.PUT("/cbt/exams/:id/questions", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtExamRepo.SetExamQuestions)
		v1.POST("/cbt/exams/:id/token-session", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtExamRepo.CreateExamTokenSession)
		v1.GET("/cbt/exams/:id/attempts", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, cbtExamRepo.ListExamAttempts)
		v1.GET("/cbt/exams/:id/essay-queue", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, cbtGradingRepo.ListEssayQueue)
		v1.PUT("/cbt/attempts/:id/answers/:answer_id/grade", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, cbtGradingRepo.GradeEssayAnswer)

		v1.POST("/cbt/exams/:id/attempts", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), subGuard, cbtAttemptRepo.StartAttempt)
		v1.GET("/cbt/attempts/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), cbtAttemptRepo.GetAttempt)
		v1.PUT("/cbt/attempts/:id/answers", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), cbtAutosaveRateLimiter, subGuard, cbtAttemptRepo.AutosaveAnswers)
		v1.POST("/cbt/attempts/:id/submit", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), subGuard, cbtAttemptRepo.SubmitAttempt)
		v1.GET("/cbt/attempts/:id/result", middleware.APIKeyAuth(), middleware.JWTAuth(), cbtAttemptRepo.GetAttemptResult)

		// Fase 3.2: Buku Nilai Berbobot (Weighted Gradebook), Sinkronisasi LMS & CBT, dan Deskripsi Capaian Kompetensi
		v1.GET("/gradebook/weights", middleware.APIKeyAuth(), middleware.JWTAuth(), gradebookRepo.GetWeights)
		v1.PUT("/gradebook/weights", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.UpsertWeights)
		v1.GET("/gradebook/classrooms/:ta_id", middleware.APIKeyAuth(), middleware.JWTAuth(), gradebookRepo.GetClassroomGradebook)
		v1.POST("/gradebook/classrooms/:ta_id/columns", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.CreateColumn)
		v1.PUT("/gradebook/columns/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.UpdateColumn)
		v1.DELETE("/gradebook/columns/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.DeleteColumn)
		v1.PUT("/gradebook/classrooms/:ta_id/scores/bulk", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.BulkUpsertScores)
		v1.POST("/gradebook/classrooms/:ta_id/sync-lms", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.SyncLMSAssignments)
		v1.POST("/gradebook/classrooms/:ta_id/sync-cbt", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.SyncCBTExams)
		v1.POST("/gradebook/classrooms/:ta_id/descriptions/generate", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, gradebookDescRateLimiter, subGuard, gradebookRepo.GenerateDescriptions)
		v1.PUT("/gradebook/subject-grades/:id/description", middleware.APIKeyAuth(), middleware.JWTAuth(), staffWriteRoles, subGuard, gradebookRepo.UpdateSubjectGradeDescription)

		// Fase 4.1: Unified Student & Parent Portals, In-App Notifications & Optional FCM Device Registry
		v1.GET("/portal/student/overview", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("siswa"), portalRepo.StudentOverview)
		v1.GET("/portal/parent/overview", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("orang_tua"), portalRepo.ParentOverview)
		v1.GET("/notifications", middleware.APIKeyAuth(), middleware.JWTAuth(), notificationRepo.ListNotifications)
		v1.PUT("/notifications/read-all", middleware.APIKeyAuth(), middleware.JWTAuth(), notificationRepo.MarkAllNotificationsRead)
		v1.PUT("/notifications/:id/read", middleware.APIKeyAuth(), middleware.JWTAuth(), notificationRepo.MarkNotificationRead)
		v1.POST("/devices/fcm-token", middleware.APIKeyAuth(), middleware.JWTAuth(), notificationRepo.RegisterFCMToken)
		v1.DELETE("/devices/fcm-token", middleware.APIKeyAuth(), middleware.JWTAuth(), notificationRepo.RevokeFCMToken)

		// Fase 4.2: Background Export Jobs (Bulk Report ZIP & Leger Nilai .xlsx) + 4-Gate Release Readiness
		exportJobRoles := middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru")
		v1.POST("/jobs/reports/export-zip", middleware.APIKeyAuth(), middleware.JWTAuth(), exportJobRoles, exportJobRateLimiter, subGuard, backgroundJobRepo.EnqueueReportZipExport)
		v1.POST("/jobs/gradebook/export-leger", middleware.APIKeyAuth(), middleware.JWTAuth(), exportJobRoles, exportJobRateLimiter, subGuard, backgroundJobRepo.EnqueueLegerExcelExport)
		v1.GET("/jobs", middleware.APIKeyAuth(), middleware.JWTAuth(), staffReadRoles, backgroundJobRepo.ListJobs)
		v1.GET("/jobs/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), backgroundJobRepo.GetJob)
		v1.GET("/reports/release-readiness", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas"), releaseReadinessRepo.Evaluate)

		v1.GET("/schools", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), schoolRepository.ListSchools)
		v1.POST("/schools", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), schoolRepository.CreateSchool)
		v1.GET("/schools/profile", middleware.APIKeyAuth(), middleware.JWTAuth(), schoolProfileRepository.Get)
		v1.PUT("/schools/profile", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, schoolProfileRepository.Upsert)
		v1.GET("/schools/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), schoolRepository.GetSchool)
		v1.PUT("/schools/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), schoolRepository.UpdateSchool)
		v1.DELETE("/schools/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), schoolRepository.DeleteSchool)
		v1.POST("/schools/:id/renew", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), schoolRepository.RenewSchoolSubscription)
		v1.GET("/schools/:id/invoice-pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), schoolRepository.PrintSubscriptionInvoicePDF)
		v1.GET("/schools/:id/invoices", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subscriptionRepository.ListSchoolInvoices)

		// Subscription plans catalog & invoices history
		v1.GET("/subscription-plans", middleware.APIKeyAuth(), middleware.JWTAuth(), subscriptionRepository.ListPlans)
		v1.POST("/subscription-plans", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), subscriptionRepository.CreatePlan)
		v1.PUT("/subscription-plans/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), subscriptionRepository.UpdatePlan)
		v1.GET("/subscription-invoices", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), subscriptionRepository.ListAllInvoices)
		v1.PUT("/subscription-invoices/:id/paid", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), subscriptionRepository.MarkInvoicePaid)
		v1.PUT("/subscription-invoices/:id/void", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin"), subscriptionRepository.VoidInvoice)
		v1.GET("/subscription-invoices/:id/pdf", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subscriptionRepository.PrintInvoicePDF)

		// Fase 4.3: Self-Service School Subscription Checkout (QRIS & Virtual Accounts) + Signed Public Webhooks
		// CRITICAL: NEVER attach subGuard to self-renew/checkout/transactions/plans so 402 Expired schools can pay!
		v1.GET("/subscriptions/plans", middleware.APIKeyAuth(), middleware.JWTAuth(), subscriptionRepository.ListPlans)
		v1.POST("/subscriptions/invoices/self-renew", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), paymentRepo.SelfRenewSubscription)
		v1.POST("/subscriptions/invoices/:id/checkout", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), paymentRepo.CreateInvoiceCheckout)
		v1.GET("/subscriptions/invoices/:id/transactions", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), paymentRepo.ListInvoiceTransactions)
		v1.POST("/webhooks/payments/:provider", paymentWebhookRateLimiter, paymentRepo.HandlePaymentWebhook)

		v1.POST("/login", middleware.APIKeyAuth(), loginRateLimiter, userRepository.LoginHandler)
		v1.POST("/refresh", middleware.APIKeyAuth(), refreshRateLimiter, userRepository.RefreshTokenHandler)
		v1.POST("/logout", middleware.APIKeyAuth(), userRepository.LogoutHandler)
		v1.POST("/logout-all", middleware.APIKeyAuth(), middleware.JWTAuth(), userRepository.LogoutAllHandler)
		v1.POST("/register", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, userRepository.RegisterHandler)
		v1.GET("/me", middleware.APIKeyAuth(), middleware.JWTAuth(), userRepository.MeHandler)
		v1.PUT("/me", middleware.APIKeyAuth(), middleware.JWTAuth(), userRepository.UpdateMeHandler)
		v1.GET("/teachers", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin", "kepsek", "wali_kelas", "guru_mapel"), userRepository.ListTeachers)
		v1.POST("/teachers", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, userRepository.RegisterHandler)
		v1.PUT("/teachers/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, userRepository.UpdateTeacher)
		v1.POST("/teachers/:id/impersonate", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), userRepository.ImpersonateTeacher)
		v1.POST("/users/:id/impersonate", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), userRepository.ImpersonateTeacher)
		v1.DELETE("/teachers/:id", middleware.APIKeyAuth(), middleware.JWTAuth(), middleware.RequireRoles("super_admin", "admin"), subGuard, userRepository.DeleteTeacher)
	}
	// SEC-17: Do not expose interactive API docs in release mode unless explicitly enabled.
	if gin.Mode() != gin.ReleaseMode || strings.EqualFold(strings.TrimSpace(os.Getenv("ENABLE_API_DOCS")), "true") {
		r.GET("/docs", ScalarDocs)
		r.GET("/openapi.yaml", OpenAPIDoc)
	}

	return r
}
