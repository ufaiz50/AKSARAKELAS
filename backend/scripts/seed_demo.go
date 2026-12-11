//go:build ignore

// Aksara Kelas — Idempotent Local & Play Store Review Demo Seeder
//
// Usage (from backend/ directory):
//   go run ./scripts/seed_demo.go
//
// Safe to run multiple times without creating duplicates.
// All seeded student, parent, and teacher identities are 100% synthetic/fictional
// (zero real student PII — UU PDP compliant).

package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"golang-rest-api-template/pkg/api"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/joho/godotenv"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	demoSchoolCode = "SMP-DEMO-01"
	demoSchoolName = "SMP Negeri Demo Aksara Kelas"
	demoSchoolNPSN = "20299901"
	demoAYLabel    = "2026/2027"
)

type demoStudentSpec struct {
	Nama         string
	Panggilan    string
	NIS          string
	NISN         string
	JenisKelamin string
	TempatLahir  string
	TanggalLahir string
	Agama        string
	NamaAyah     string
	NamaIbu      string
	DemoToken    string // 10-char Base32 (no 0/1/I/O) formatted XXXXX-XXXXX
	LinkParent   bool
	ParentPrim   bool
	LinkUser     bool
	AttStatus    string
	AttNotes     string
}

func strPtr(v string) *string { return &v }
func int16Ptr(v int16) *int16 { return &v }
func timePtr(v time.Time) *time.Time {
	return &v
}

func parseDate(s string) *time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return nil
	}
	return &t
}

func loadEnvFiles() {
	// Support running from backend/ or repo root without overwriting explicit env vars.
	for _, candidate := range []string{".env", "backend/.env"} {
		if _, err := os.Stat(candidate); err == nil {
			_ = godotenv.Load(candidate)
			break
		}
	}
}

func connectDB() *gorm.DB {
	dsn := database.BuildPostgresDSN()
	if strings.TrimSpace(dsn) == "" {
		log.Fatal("database DSN is empty; configure DB_HOST/DB_PORT/DB_USER/DB_PASSWORD/DB_NAME")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		Logger: logger.New(
			log.New(os.Stderr, "", log.LstdFlags),
			logger.Config{
				SlowThreshold:             time.Second,
				LogLevel:                  logger.Warn,
				IgnoreRecordNotFoundError: true,
				Colorful:                  false,
			},
		),
	})
	if err != nil {
		log.Fatalf("failed to connect to PostgreSQL: %v", err)
	}
	return db
}

// ensureScheduleTimeColumns converts class_schedules.start_time/end_time from
// timestamptz to time without time zone when GORM AutoMigrate mapped gorm:"type:time"
// to timestamptz on PostgreSQL.
func ensureScheduleTimeColumns(db *gorm.DB) {
	var dataType string
	err := db.Raw(`
		SELECT data_type FROM information_schema.columns
		WHERE table_schema = 'public' AND table_name = 'class_schedules' AND column_name = 'start_time'
	`).Scan(&dataType).Error
	if err != nil || dataType != "timestamp with time zone" {
		return
	}
	stmt := `
		ALTER TABLE class_schedules
			ALTER COLUMN start_time TYPE time without time zone USING start_time::time,
			ALTER COLUMN end_time TYPE time without time zone USING end_time::time;
	`
	if err := db.Exec(stmt).Error; err != nil {
		log.Fatalf("failed normalizing class_schedules time columns: %v", err)
	}
}

func ensurePasswordHash(existingHash, plainPassword string) (string, error) {
	if existingHash != "" && bcrypt.CompareHashAndPassword([]byte(existingHash), []byte(plainPassword)) == nil {
		return existingHash, nil
	}
	b, err := bcrypt.GenerateFromPassword([]byte(plainPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func upsertSubscriptionPlan(db *gorm.DB) models.SubscriptionPlan {
	var plan models.SubscriptionPlan
	err := db.Where("code = ?", models.DefaultSubscriptionPlanCode).First(&plan).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		plan = models.SubscriptionPlan{
			Code:          models.DefaultSubscriptionPlanCode,
			Name:          models.DefaultSubscriptionPlan,
			DurationYears: models.DefaultSubscriptionPlanDurationYears,
			PriceIDR:      models.DefaultSubscriptionPlanPriceIDR,
			IsActive:      true,
			Description:   "Paket langganan tahunan standar Aksara Kelas per sekolah.",
		}
		if err := db.Create(&plan).Error; err != nil {
			log.Fatalf("failed creating default subscription plan: %v", err)
		}
		return plan
	}
	if err != nil {
		log.Fatalf("failed querying subscription plan: %v", err)
	}
	return plan
}

func upsertUser(db *gorm.DB, username, plainPassword, role, namaLengkap, email, nip, noHP string, schoolID *string) models.User {
	var user models.User
	err := db.Where("LOWER(username) = LOWER(?)", username).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		hash, hErr := ensurePasswordHash("", plainPassword)
		if hErr != nil {
			log.Fatalf("failed hashing password for %s: %v", username, hErr)
		}
		user = models.User{
			Username:    username,
			SchoolID:    schoolID,
			Password:    hash,
			Role:        role,
			NamaLengkap: namaLengkap,
			Email:       email,
			NIP:         nip,
			NoHP:        noHP,
		}
		if err := db.Create(&user).Error; err != nil {
			log.Fatalf("failed creating user %s: %v", username, err)
		}
		return user
	}
	if err != nil {
		log.Fatalf("failed querying user %s: %v", username, err)
	}

	hash, hErr := ensurePasswordHash(user.Password, plainPassword)
	if hErr != nil {
		log.Fatalf("failed verifying/updating password for %s: %v", username, hErr)
	}
	updates := map[string]any{
		"password":     hash,
		"role":         role,
		"nama_lengkap": namaLengkap,
		"email":        email,
		"nip":          nip,
		"no_hp":        noHP,
		"school_id":    schoolID,
	}
	if err := db.Model(&user).Updates(updates).Error; err != nil {
		log.Fatalf("failed updating user %s: %v", username, err)
	}
	user.Role = role
	user.NamaLengkap = namaLengkap
	user.SchoolID = schoolID
	return user
}

func upsertDemoSchool(db *gorm.DB, plan models.SubscriptionPlan, now time.Time) models.School {
	expiresAt := now.AddDate(1, 0, 0)
	graceUntil := models.ComputeSubscriptionGraceUntil(expiresAt)

	var school models.School
	err := db.Where("code = ? OR npsn = ?", demoSchoolCode, demoSchoolNPSN).First(&school).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		school = models.School{
			Name:                   demoSchoolName,
			Code:                   demoSchoolCode,
			NPSN:                   demoSchoolNPSN,
			UnitType:               "SMP",
			Jenjang:                strPtr("SMP"),
			Address:                "Jl. Pendidikan Merdeka No. 10, Kelurahan Cempaka, Kecamatan Harapan",
			Desa:                   "Cempaka",
			Kecamatan:              "Harapan",
			Kabupaten:              "Kota Bandung",
			Province:               "Jawa Barat",
			PostalCode:             "40115",
			Phone:                  "022-5550199",
			ReportPlace:            "Bandung",
			ReportDate:             "19 Desember 2026",
			PrincipalName:          "Drs. Hendra Gunawan, M.Pd.",
			PrincipalNIP:           "197205141998021001",
			SubscriptionStatus:     models.SubscriptionStatusActive,
			SubscriptionExpiresAt:  expiresAt,
			SubscriptionGraceUntil: &graceUntil,
			SubscriptionPlan:       plan.Name,
			SubscriptionPlanID:     strPtr(plan.ID),
		}
		if err := db.Create(&school).Error; err != nil {
			log.Fatalf("failed creating demo school: %v", err)
		}
		return school
	}
	if err != nil {
		log.Fatalf("failed querying demo school: %v", err)
	}

	// Ensure subscription stays active and jenjang/unit_type stay consistent.
	updates := map[string]any{
		"name":                     demoSchoolName,
		"npsn":                     demoSchoolNPSN,
		"unit_type":                "SMP",
		"jenjang":                  "SMP",
		"principal_name":           "Drs. Hendra Gunawan, M.Pd.",
		"principal_nip":            "197205141998021001",
		"subscription_status":      models.SubscriptionStatusActive,
		"subscription_expires_at":  expiresAt,
		"subscription_grace_until": graceUntil,
		"subscription_plan":        plan.Name,
		"subscription_plan_id":     plan.ID,
	}
	if err := db.Model(&school).Updates(updates).Error; err != nil {
		log.Fatalf("failed updating demo school: %v", err)
	}
	return school
}

func upsertAcademicYear(db *gorm.DB, schoolID string) models.AcademicYear {
	var ay models.AcademicYear
	err := db.Where("school_id = ? AND year = ?", schoolID, demoAYLabel).First(&ay).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ay = models.AcademicYear{
			SchoolID: strPtr(schoolID),
			Year:     demoAYLabel,
			IsActive: true,
		}
		if err := db.Create(&ay).Error; err != nil {
			log.Fatalf("failed creating academic year: %v", err)
		}
		return ay
	}
	if err != nil {
		log.Fatalf("failed querying academic year: %v", err)
	}
	if !ay.IsActive {
		_ = db.Model(&ay).Update("is_active", true).Error
	}
	return ay
}

func upsertSemester(db *gorm.DB, schoolID, academicYearID, name string, orderNo int, isActive bool) models.Semester {
	var sem models.Semester
	err := db.Where("school_id = ? AND academic_year_id = ? AND order_no = ?", schoolID, academicYearID, orderNo).First(&sem).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sem = models.Semester{
			SchoolID:       strPtr(schoolID),
			AcademicYearID: academicYearID,
			Name:           name,
			OrderNo:        orderNo,
			IsActive:       isActive,
		}
		if err := db.Create(&sem).Error; err != nil {
			log.Fatalf("failed creating semester %s: %v", name, err)
		}
		return sem
	}
	if err != nil {
		log.Fatalf("failed querying semester %s: %v", name, err)
	}
	_ = db.Model(&sem).Updates(map[string]any{"name": name, "is_active": isActive}).Error
	return sem
}

func upsertClass(db *gorm.DB, schoolID, academicYearID, name string, gradeLevel int16, fase string, homeroomTeacherID *string) models.Class {
	var cls models.Class
	err := db.Where("school_id = ? AND name = ?", schoolID, name).First(&cls).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		cls = models.Class{
			Name:              name,
			SchoolID:          strPtr(schoolID),
			Level:             fmt.Sprintf("%d", gradeLevel),
			GradeLevel:        int16Ptr(gradeLevel),
			Fase:              strPtr(fase),
			AcademicYearID:    strPtr(academicYearID),
			Capacity:          int16Ptr(32),
			HomeroomTeacherID: homeroomTeacherID,
		}
		if err := db.Create(&cls).Error; err != nil {
			log.Fatalf("failed creating class %s: %v", name, err)
		}
		return cls
	}
	if err != nil {
		log.Fatalf("failed querying class %s: %v", name, err)
	}
	_ = db.Model(&cls).Updates(map[string]any{
		"level":               fmt.Sprintf("%d", gradeLevel),
		"grade_level":         gradeLevel,
		"fase":                fase,
		"academic_year_id":    academicYearID,
		"homeroom_teacher_id": homeroomTeacherID,
	}).Error
	return cls
}

func upsertSubjectWithTPs(
	db *gorm.DB,
	schoolID string,
	teacherID string,
	code, title string,
	orderNo int,
	tps []struct{ Code, Title string },
) models.Book {
	var subj models.Book
	err := db.Where("school_id = ? AND code = ? AND parent_id IS NULL", schoolID, code).First(&subj).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		subj = models.Book{
			SchoolID:      strPtr(schoolID),
			TeacherID:     strPtr(teacherID),
			Code:          code,
			Title:         title,
			Author:        "Kurikulum Merdeka Fase D",
			Category:      "foundation_element",
			NodeType:      "subject",
			OrderNo:       orderNo,
			Semester:      0,
			Phase:         "D",
			SubjectGroup:  "wajib",
			Jenjang:       strPtr("SMP"),
			ReportVisible: true,
		}
		if err := db.Create(&subj).Error; err != nil {
			log.Fatalf("failed creating subject %s: %v", code, err)
		}
	} else if err != nil {
		log.Fatalf("failed querying subject %s: %v", code, err)
	} else {
		_ = db.Model(&subj).Updates(map[string]any{
			"title":         title,
			"teacher_id":    teacherID,
			"phase":         "D",
			"subject_group": "wajib",
			"jenjang":       "SMP",
			"node_type":     "subject",
		}).Error
	}

	for i, tp := range tps {
		var node models.Book
		tpErr := db.Where("school_id = ? AND parent_id = ? AND code = ?", schoolID, subj.ID, tp.Code).First(&node).Error
		if errors.Is(tpErr, gorm.ErrRecordNotFound) {
			node = models.Book{
				SchoolID:      strPtr(schoolID),
				ParentID:      strPtr(subj.ID),
				TeacherID:     strPtr(teacherID),
				Code:          tp.Code,
				Title:         tp.Title,
				Author:        "Kurikulum Merdeka Fase D",
				Category:      "foundation_element",
				NodeType:      "learning_objective",
				OrderNo:       i + 1,
				Semester:      0,
				Phase:         "D",
				SubjectGroup:  "wajib",
				Jenjang:       strPtr("SMP"),
				ReportVisible: true,
			}
			if err := db.Create(&node).Error; err != nil {
				log.Fatalf("failed creating TP %s: %v", tp.Code, err)
			}
		} else if tpErr != nil {
			log.Fatalf("failed querying TP %s: %v", tp.Code, tpErr)
		}
	}

	return subj
}

func upsertTeachingAssignment(db *gorm.DB, schoolID, ayID, semID, classID, subjectID, teacherID string) models.TeachingAssignment {
	var ta models.TeachingAssignment
	err := db.Where(
		"school_id = ? AND academic_year_id = ? AND semester_id = ? AND class_id = ? AND subject_id = ?",
		schoolID, ayID, semID, classID, subjectID,
	).First(&ta).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ta = models.TeachingAssignment{
			SchoolID:       schoolID,
			AcademicYearID: ayID,
			SemesterID:     semID,
			ClassID:        classID,
			SubjectID:      subjectID,
			TeacherID:      teacherID,
			IsActive:       true,
		}
		if err := db.Create(&ta).Error; err != nil {
			log.Fatalf("failed creating teaching assignment: %v", err)
		}
		return ta
	}
	if err != nil {
		log.Fatalf("failed querying teaching assignment: %v", err)
	}
	_ = db.Model(&ta).Updates(map[string]any{"teacher_id": teacherID, "is_active": true}).Error
	return ta
}

func upsertClassSchedule(db *gorm.DB, schoolID, ayID, semID string, ta models.TeachingAssignment, dayOfWeek int16, startTime, endTime, room string) {
	var sched models.ClassSchedule
	err := db.Where(
		"school_id = ? AND academic_year_id = ? AND semester_id = ? AND class_id = ? AND day_of_week = ? AND start_time = ?",
		schoolID, ayID, semID, ta.ClassID, dayOfWeek, startTime,
	).First(&sched).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sched = models.ClassSchedule{
			SchoolID:             schoolID,
			AcademicYearID:       ayID,
			SemesterID:           semID,
			TeachingAssignmentID: ta.ID,
			ClassID:              ta.ClassID,
			TeacherID:            ta.TeacherID,
			DayOfWeek:            dayOfWeek,
			StartTime:            startTime,
			EndTime:              endTime,
			Room:                 room,
		}
		if err := db.Create(&sched).Error; err != nil {
			log.Fatalf("failed creating class schedule day %d: %v", dayOfWeek, err)
		}
		return
	}
	if err != nil {
		log.Fatalf("failed querying class schedule day %d: %v", dayOfWeek, err)
	}
	_ = db.Model(&sched).Updates(map[string]any{
		"teaching_assignment_id": ta.ID,
		"teacher_id":             ta.TeacherID,
		"end_time":               endTime,
		"room":                   room,
	}).Error
}

func upsertStudentAndEnrollment(
	db *gorm.DB,
	schoolID string,
	classID string,
	spec demoStudentSpec,
	siswaUserID *string,
	now time.Time,
) models.Student {
	var st models.Student
	err := db.Where("school_id = ? AND nis = ?", schoolID, spec.NIS).First(&st).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		st = models.Student{
			Nama:                    spec.Nama,
			NamaPanggilan:           spec.Panggilan,
			NIS:                     spec.NIS,
			NISN:                    spec.NISN,
			TempatLahir:             spec.TempatLahir,
			TanggalLahir:            parseDate(spec.TanggalLahir),
			Agama:                   spec.Agama,
			JenisKelamin:            spec.JenisKelamin,
			NamaAyah:                spec.NamaAyah,
			PekerjaanAyah:           "Karyawan Swasta",
			NamaIbu:                 spec.NamaIbu,
			PekerjaanIbu:            "Wiraswasta",
			NoHPOrangtua:            "081200000105",
			AlamatOrangtuaJalan:     "Jl. Melati Demo No. 5",
			AlamatOrangtuaKecamatan: "Harapan",
			AlamatOrangtuaKabupaten: "Kota Bandung",
			AlamatOrangtuaProvinsi:  "Jawa Barat",
			TanggalDiterima:         parseDate("2026-07-13"),
			Status:                  "active",
			SchoolID:                strPtr(schoolID),
			ClassID:                 strPtr(classID),
			UserID:                  siswaUserID,
		}
		if err := db.Create(&st).Error; err != nil {
			log.Fatalf("failed creating student %s: %v", spec.Nama, err)
		}
	} else if err != nil {
		log.Fatalf("failed querying student %s: %v", spec.Nama, err)
	} else {
		updates := map[string]any{
			"nama":     spec.Nama,
			"nisn":     spec.NISN,
			"class_id": classID,
			"status":   "active",
		}
		if siswaUserID != nil {
			updates["user_id"] = *siswaUserID
		}
		if err := db.Model(&st).Updates(updates).Error; err != nil {
			log.Fatalf("failed updating student %s: %v", spec.Nama, err)
		}
	}

	var enroll models.StudentEnrollment
	enErr := db.Where(
		"student_id = ? AND class_id = ? AND academic_year = ? AND semester = ?",
		st.ID, classID, demoAYLabel, 1,
	).First(&enroll).Error
	if errors.Is(enErr, gorm.ErrRecordNotFound) {
		enroll = models.StudentEnrollment{
			SchoolID:     strPtr(schoolID),
			StudentID:    st.ID,
			ClassID:      classID,
			AcademicYear: demoAYLabel,
			Semester:     1,
			IsActive:     true,
			StartDate:    now.AddDate(0, -1, 0),
		}
		if err := db.Create(&enroll).Error; err != nil {
			log.Fatalf("failed creating enrollment for %s: %v", spec.Nama, err)
		}
	} else if enErr != nil {
		log.Fatalf("failed querying enrollment for %s: %v", spec.Nama, enErr)
	} else if !enroll.IsActive {
		_ = db.Model(&enroll).Update("is_active", true).Error
	}

	return st
}

func upsertParentLink(db *gorm.DB, schoolID, parentUserID, studentID, relationship string, isPrimary bool) {
	var link models.ParentStudentLink
	err := db.Where(
		"school_id = ? AND parent_user_id = ? AND student_id = ?",
		schoolID, parentUserID, studentID,
	).First(&link).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		link = models.ParentStudentLink{
			SchoolID:     schoolID,
			ParentUserID: parentUserID,
			StudentID:    studentID,
			Relationship: relationship,
			IsPrimary:    isPrimary,
		}
		if err := db.Create(&link).Error; err != nil {
			log.Fatalf("failed creating parent_student_link: %v", err)
		}
		return
	}
	if err != nil {
		log.Fatalf("failed querying parent_student_link: %v", err)
	}
	_ = db.Model(&link).Updates(map[string]any{"relationship": relationship, "is_primary": isPrimary}).Error
}

func upsertLMSModule(db *gorm.DB, schoolID, taID, title, description string, sortOrder int, createdBy string) models.LMSModule {
	var mod models.LMSModule
	err := db.Where("school_id = ? AND teaching_assignment_id = ? AND title = ?", schoolID, taID, title).First(&mod).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mod = models.LMSModule{
			SchoolID:             schoolID,
			TeachingAssignmentID: taID,
			Title:                title,
			Description:          description,
			SortOrder:            sortOrder,
			IsPublished:          true,
			CreatedBy:            strPtr(createdBy),
		}
		if err := db.Create(&mod).Error; err != nil {
			log.Fatalf("failed creating lms_module %s: %v", title, err)
		}
		return mod
	}
	if err != nil {
		log.Fatalf("failed querying lms_module %s: %v", title, err)
	}
	return mod
}

func upsertLMSMaterial(db *gorm.DB, schoolID, taID, moduleID, title, contentType, bodyHTML, externalURL string, sortOrder int, createdBy string) {
	var mat models.LMSMaterial
	err := db.Where("school_id = ? AND teaching_assignment_id = ? AND title = ?", schoolID, taID, title).First(&mat).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		mat = models.LMSMaterial{
			SchoolID:             schoolID,
			TeachingAssignmentID: taID,
			ModuleID:             strPtr(moduleID),
			Title:                title,
			ContentType:          contentType,
			BodyHTML:             bodyHTML,
			ExternalURL:          externalURL,
			Status:               models.LMSMaterialStatusPublished,
			SortOrder:            sortOrder,
			CreatedBy:            strPtr(createdBy),
		}
		if err := db.Create(&mat).Error; err != nil {
			log.Fatalf("failed creating lms_material %s: %v", title, err)
		}
		return
	}
	if err != nil {
		log.Fatalf("failed querying lms_material %s: %v", title, err)
	}
}

func upsertLMSAnnouncement(db *gorm.DB, schoolID, taID, title, bodyHTML string, pinned bool, createdBy string) {
	var ann models.LMSAnnouncement
	err := db.Where("school_id = ? AND teaching_assignment_id = ? AND title = ?", schoolID, taID, title).First(&ann).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		ann = models.LMSAnnouncement{
			SchoolID:             schoolID,
			TeachingAssignmentID: taID,
			Title:                title,
			BodyHTML:             bodyHTML,
			IsPinned:             pinned,
			CreatedBy:            strPtr(createdBy),
		}
		if err := db.Create(&ann).Error; err != nil {
			log.Fatalf("failed creating lms_announcement %s: %v", title, err)
		}
		return
	}
	if err != nil {
		log.Fatalf("failed querying lms_announcement %s: %v", title, err)
	}
}

func upsertLMSAssignment(db *gorm.DB, schoolID, taID, moduleID, title, instructionsHTML, rubricJSON string, dueAt time.Time, createdBy string) {
	var asg models.LMSAssignment
	err := db.Where("school_id = ? AND teaching_assignment_id = ? AND title = ?", schoolID, taID, title).First(&asg).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		var rubricPtr *string
		if strings.TrimSpace(rubricJSON) != "" {
			rubricPtr = strPtr(rubricJSON)
		}
		asg = models.LMSAssignment{
			SchoolID:             schoolID,
			TeachingAssignmentID: taID,
			ModuleID:             strPtr(moduleID),
			Title:                title,
			InstructionsHTML:     instructionsHTML,
			MaxScore:             100,
			DueAt:                timePtr(dueAt),
			AllowLate:            true,
			RubricJSON:           rubricPtr,
			Status:               models.LMSAssignmentStatusPublished,
			CreatedBy:            strPtr(createdBy),
		}
		if err := db.Create(&asg).Error; err != nil {
			log.Fatalf("failed creating lms_assignment %s: %v", title, err)
		}
		return
	}
	if err != nil {
		log.Fatalf("failed querying lms_assignment %s: %v", title, err)
	}
	// Keep due date in the future when re-running demo seeder.
	if asg.DueAt == nil || asg.DueAt.Before(time.Now().UTC()) {
		_ = db.Model(&asg).Update("due_at", dueAt).Error
	}
}

func upsertAttendanceSessionAndRecords(
	db *gorm.DB,
	schoolID, ayID, semID, classID, recordedBy string,
	sessionDate string,
	students []models.Student,
	specs []demoStudentSpec,
) {
	var sess models.LMSAttendanceSession
	err := db.Where(
		"school_id = ? AND class_id = ? AND scope = ? AND session_date = ?",
		schoolID, classID, models.LMSAttendanceScopeHomeroomDaily, sessionDate,
	).First(&sess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sess = models.LMSAttendanceSession{
			SchoolID:       schoolID,
			AcademicYearID: ayID,
			SemesterID:     semID,
			ClassID:        classID,
			Scope:          models.LMSAttendanceScopeHomeroomDaily,
			SessionDate:    sessionDate,
			MeetingNo:      1,
			Topic:          "Presensi Harian Kelas 7A (Demo)",
			RecordedBy:     strPtr(recordedBy),
		}
		if err := db.Create(&sess).Error; err != nil {
			log.Fatalf("failed creating lms_attendance_session: %v", err)
		}
	} else if err != nil {
		log.Fatalf("failed querying lms_attendance_session: %v", err)
	}

	for i, st := range students {
		status := specs[i].AttStatus
		notes := specs[i].AttNotes
		var rec models.LMSAttendanceRecord
		rErr := db.Where("attendance_session_id = ? AND student_id = ?", sess.ID, st.ID).First(&rec).Error
		if errors.Is(rErr, gorm.ErrRecordNotFound) {
			rec = models.LMSAttendanceRecord{
				SchoolID:            schoolID,
				AttendanceSessionID: sess.ID,
				StudentID:           st.ID,
				Status:              status,
				Notes:               notes,
				RecordedBy:          strPtr(recordedBy),
			}
			if err := db.Create(&rec).Error; err != nil {
				log.Fatalf("failed creating lms_attendance_record for %s: %v", st.Nama, err)
			}
		} else if rErr != nil {
			log.Fatalf("failed querying lms_attendance_record for %s: %v", st.Nama, rErr)
		}
	}
}

func upsertStudentAccessSessionAndTokens(
	db *gorm.DB,
	schoolID, ayID, semID, classID, createdBy string,
	students []models.Student,
	specs []demoStudentSpec,
	now time.Time,
) (models.StudentAccessSession, []struct{ Name, NIS, Token string }) {
	const sessTitle = "Sesi LMS Demo Kelas 7A (Semester Ganjil 2026/2027)"
	startsAt := now.Add(-1 * time.Hour)
	expiresAt := now.AddDate(0, 0, 30)

	var sess models.StudentAccessSession
	err := db.Where("school_id = ? AND class_id = ? AND title = ?", schoolID, classID, sessTitle).First(&sess).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		sess = models.StudentAccessSession{
			SchoolID:         schoolID,
			AcademicYearID:   ayID,
			SemesterID:       semID,
			ClassID:          classID,
			SessionType:      models.SessionTypeLMSClass,
			Title:            sessTitle,
			StartsAt:         startsAt,
			ExpiresAt:        expiresAt,
			Status:           models.StudentSessionStatusActive,
			AllowMultiRedeem: true,
			CreatedBy:        strPtr(createdBy),
		}
		if err := db.Create(&sess).Error; err != nil {
			log.Fatalf("failed creating student_access_session: %v", err)
		}
	} else if err != nil {
		log.Fatalf("failed querying student_access_session: %v", err)
	} else {
		// Refresh expiry window so demo session stays active on re-run.
		_ = db.Model(&sess).Updates(map[string]any{
			"status":             models.StudentSessionStatusActive,
			"allow_multi_redeem": true,
			"expires_at":         expiresAt,
		}).Error
	}

	printed := make([]struct{ Name, NIS, Token string }, 0, len(students))
	for i, st := range students {
		rawCode := specs[i].DemoToken
		canonical, ok := api.NormalizeStudentTokenCode(rawCode)
		if !ok {
			log.Fatalf("invalid demo token code %q for student %s", rawCode, st.Nama)
		}
		formatted := api.FormatStudentTokenCode(canonical)
		hint := api.BuildStudentTokenHint(canonical)
		hashHex := api.HashStudentSessionToken(canonical)

		var tok models.StudentSessionToken
		tErr := db.Where("session_id = ? AND student_id = ? AND revoked_at IS NULL", sess.ID, st.ID).First(&tok).Error
		if errors.Is(tErr, gorm.ErrRecordNotFound) {
			tok = models.StudentSessionToken{
				SchoolID:  schoolID,
				SessionID: sess.ID,
				StudentID: st.ID,
				TokenHash: hashHex,
				TokenHint: hint,
				ExpiresAt: expiresAt,
			}
			if err := db.Create(&tok).Error; err != nil {
				log.Fatalf("failed creating student_session_token for %s: %v", st.Nama, err)
			}
		} else if tErr != nil {
			log.Fatalf("failed querying student_session_token for %s: %v", st.Nama, tErr)
		} else {
			_ = db.Model(&tok).Updates(map[string]any{
				"token_hash": hashHex,
				"token_hint": hint,
				"expires_at": expiresAt,
			}).Error
		}
		printed = append(printed, struct{ Name, NIS, Token string }{
			Name:  st.Nama,
			NIS:   st.NIS,
			Token: formatted,
		})
	}
	return sess, printed
}

func main() {
	loadEnvFiles()
	isProd := strings.EqualFold(strings.TrimSpace(os.Getenv("ENV")), "production") ||
		strings.EqualFold(strings.TrimSpace(os.Getenv("GIN_MODE")), "release")
	if isProd && !strings.EqualFold(strings.TrimSpace(os.Getenv("ALLOW_DEMO_SEED")), "true") {
		log.Fatal("refusing to run seed_demo in production/release mode (ENV=production or GIN_MODE=release); set ALLOW_DEMO_SEED=true to override")
	}
	auth.MustEnsureJwtKey()
	db := connectDB()
	ensureScheduleTimeColumns(db)

	now := time.Now().UTC()
	wib := time.FixedZone("WIB", 7*3600)
	todayWIB := now.In(wib).Format("2006-01-02")

	// 1. Default Subscription Plan & Super Admin
	plan := upsertSubscriptionPlan(db)
	superAdmin := upsertUser(
		db,
		"admin",
		"password",
		"super_admin",
		"Super Admin Aksara Kelas",
		"admin@aksarakelas.demo",
		"",
		"081200000001",
		nil,
	)

	// 2. Demo School
	school := upsertDemoSchool(db, plan, now)

	// 3. Academic Year & Semesters
	ay := upsertAcademicYear(db, school.ID)
	sem1 := upsertSemester(db, school.ID, ay.ID, "Ganjil", 1, true)
	_ = upsertSemester(db, school.ID, ay.ID, "Genap", 2, false)

	// 4. Demo School Accounts (all password "demo1234")
	schoolIDPtr := strPtr(school.ID)
	adminDemo := upsertUser(db, "admin.demo", "demo1234", "admin", "Operator Sekolah Demo", "admin.demo@aksarakelas.demo", "198503102010011002", "081200000101", schoolIDPtr)
	kepsekDemo := upsertUser(db, "kepsek.demo", "demo1234", "kepsek", "Drs. Hendra Gunawan, M.Pd.", "kepsek.demo@aksarakelas.demo", "197205141998021001", "081200000102", schoolIDPtr)
	waliDemo := upsertUser(db, "wali.demo", "demo1234", "wali_kelas", "Ibu Ratna Sari, S.Pd.", "wali.demo@aksarakelas.demo", "198807152014022003", "081200000103", schoolIDPtr)
	guruDemo := upsertUser(db, "guru.demo", "demo1234", "guru_mapel", "Bapak Agus Santoso, S.Si.", "guru.demo@aksarakelas.demo", "198911222015031004", "081200000104", schoolIDPtr)
	ortuDemo := upsertUser(db, "ortu.demo", "demo1234", "orang_tua", "Bapak Wahyu Pratama", "ortu.demo@aksarakelas.demo", "", "081200000105", schoolIDPtr)
	siswaDemo := upsertUser(db, "siswa.demo", "demo1234", "siswa", "Budi Pratama", "siswa.demo@aksarakelas.demo", "", "081200000106", schoolIDPtr)

	// Link principal_user_id on demo school
	if err := db.Model(&school).Update("principal_user_id", kepsekDemo.ID).Error; err != nil {
		log.Fatalf("failed linking principal_user_id: %v", err)
	}

	// 5. Academic Structure: 2 Rombel (7A, 7B)
	class7A := upsertClass(db, school.ID, ay.ID, "7A", 7, "D", strPtr(waliDemo.ID))
	class7B := upsertClass(db, school.ID, ay.ID, "7B", 7, "D", nil)

	// 3 Mapel Fase D + TP child nodes
	mtkSubj := upsertSubjectWithTPs(db, school.ID, guruDemo.ID, "MTK-7", "Matematika", 1, []struct{ Code, Title string }{
		{"MTK-7.TP1", "Memahami dan menerapkan operasi hitung bilangan bulat serta pecahan dalam pemecahan masalah kontekstual"},
		{"MTK-7.TP2", "Menyelesaikan persamaan dan pertidaksamaan linear satu variabel secara sistematis"},
	})
	bindSubj := upsertSubjectWithTPs(db, school.ID, waliDemo.ID, "BIND-7", "Bahasa Indonesia", 2, []struct{ Code, Title string }{
		{"BIND-7.TP1", "Mengidentifikasi informasi penting dan struktur kebahasaan teks deskripsi"},
		{"BIND-7.TP2", "Menyusun teks narasi dan cerita fantasi dengan ejaan serta kosakata yang tepat"},
	})
	ipaSubj := upsertSubjectWithTPs(db, school.ID, guruDemo.ID, "IPA-7", "Ilmu Pengetahuan Alam", 3, []struct{ Code, Title string }{
		{"IPA-7.TP1", "Melakukan pengukuran besaran fisika menggunakan alat ukur baku dengan ketelitian yang benar"},
		{"IPA-7.TP2", "Menganalisis klasifikasi makhluk hidup dan interaksi antar komponen ekosistem"},
	})

	// Teaching Assignments
	taBind7A := upsertTeachingAssignment(db, school.ID, ay.ID, sem1.ID, class7A.ID, bindSubj.ID, waliDemo.ID)
	taMtk7A := upsertTeachingAssignment(db, school.ID, ay.ID, sem1.ID, class7A.ID, mtkSubj.ID, guruDemo.ID)
	taIpa7A := upsertTeachingAssignment(db, school.ID, ay.ID, sem1.ID, class7A.ID, ipaSubj.ID, guruDemo.ID)
	_ = upsertTeachingAssignment(db, school.ID, ay.ID, sem1.ID, class7B.ID, mtkSubj.ID, guruDemo.ID)

	// Non-clashing weekly schedule Mon-Thu for 7A
	upsertClassSchedule(db, school.ID, ay.ID, sem1.ID, taMtk7A, 1, "07:30:00", "09:00:00", "R-7A")
	upsertClassSchedule(db, school.ID, ay.ID, sem1.ID, taBind7A, 2, "07:30:00", "09:00:00", "R-7A")
	upsertClassSchedule(db, school.ID, ay.ID, sem1.ID, taIpa7A, 3, "09:15:00", "10:45:00", "Lab IPA")
	upsertClassSchedule(db, school.ID, ay.ID, sem1.ID, taMtk7A, 4, "07:30:00", "09:00:00", "R-7A")

	// 6 Fictional Students in 7A (100% synthetic — zero real PII)
	studentSpecs := []demoStudentSpec{
		{
			Nama: "Budi Pratama", Panggilan: "Budi", NIS: "2607001", NISN: "0012990001",
			JenisKelamin: "L", TempatLahir: "Bandung", TanggalLahir: "2013-04-12", Agama: "Islam",
			NamaAyah: "Wahyu Pratama", NamaIbu: "Dewi Lestari",
			DemoToken: "AKSR7-A2345", LinkParent: true, ParentPrim: true, LinkUser: true,
			AttStatus: models.LMSAttendanceStatusHadir, AttNotes: "",
		},
		{
			Nama: "Siti Rahma", Panggilan: "Siti", NIS: "2607002", NISN: "0012990002",
			JenisKelamin: "P", TempatLahir: "Bandung", TanggalLahir: "2013-08-21", Agama: "Islam",
			NamaAyah: "Wahyu Pratama", NamaIbu: "Dewi Lestari",
			DemoToken: "AKSR7-A2346", LinkParent: true, ParentPrim: false, LinkUser: false,
			AttStatus: models.LMSAttendanceStatusHadir, AttNotes: "",
		},
		{
			Nama: "Andi Saputra", Panggilan: "Andi", NIS: "2607003", NISN: "0012990003",
			JenisKelamin: "L", TempatLahir: "Cimahi", TanggalLahir: "2013-02-05", Agama: "Islam",
			NamaAyah: "Hendra Saputra", NamaIbu: "Nining Kartika",
			DemoToken: "AKSR7-A2347", LinkParent: false, LinkUser: false,
			AttStatus: models.LMSAttendanceStatusHadir, AttNotes: "",
		},
		{
			Nama: "Rina Kusuma", Panggilan: "Rina", NIS: "2607004", NISN: "0012990004",
			JenisKelamin: "P", TempatLahir: "Garut", TanggalLahir: "2013-06-18", Agama: "Kristen",
			NamaAyah: "Darmawan Kusuma", NamaIbu: "Lina Marlina",
			DemoToken: "AKSR7-A2348", LinkParent: false, LinkUser: false,
			AttStatus: models.LMSAttendanceStatusHadir, AttNotes: "",
		},
		{
			Nama: "Dimas Wijaya", Panggilan: "Dimas", NIS: "2607005", NISN: "0012990005",
			JenisKelamin: "L", TempatLahir: "Sumedang", TanggalLahir: "2013-09-30", Agama: "Islam",
			NamaAyah: "Bambang Wijaya", NamaIbu: "Sri Wahyuni",
			DemoToken: "AKSR7-A2349", LinkParent: false, LinkUser: false,
			AttStatus: models.LMSAttendanceStatusIzin, AttNotes: "Izin mengikuti kegiatan pramuka sekolah",
		},
		{
			Nama: "Nadia Putri", Panggilan: "Nadia", NIS: "2607006", NISN: "0012990006",
			JenisKelamin: "P", TempatLahir: "Bandung", TanggalLahir: "2013-11-09", Agama: "Islam",
			NamaAyah: "Taufik Hidayat", NamaIbu: "Yuniarti",
			DemoToken: "AKSR7-A2352", LinkParent: false, LinkUser: false,
			AttStatus: models.LMSAttendanceStatusHadir, AttNotes: "",
		},
	}

	students := make([]models.Student, 0, len(studentSpecs))
	for _, spec := range studentSpecs {
		var uID *string
		if spec.LinkUser {
			uID = strPtr(siswaDemo.ID)
		}
		st := upsertStudentAndEnrollment(db, school.ID, class7A.ID, spec, uID, now)
		students = append(students, st)
		if spec.LinkParent {
			upsertParentLink(db, school.ID, ortuDemo.ID, st.ID, models.RelationshipAyah, spec.ParentPrim)
		}
	}

	// 6. Fase 2 LMS Demo Data
	modMtk1 := upsertLMSModule(db, school.ID, taMtk7A.ID, "Bab 1: Bilangan Bulat dan Pecahan", "Operasi hitung bilangan bulat, garis bilangan, dan penerapan pecahan.", 1, guruDemo.ID)
	_ = upsertLMSModule(db, school.ID, taMtk7A.ID, "Bab 2: Persamaan Linear Satu Variabel", "Mengenal variabel, konstanta, dan menyusun model persamaan linear sederhana.", 2, guruDemo.ID)
	modBind1 := upsertLMSModule(db, school.ID, taBind7A.ID, "Bab 1: Teks Deskripsi Nusantara", "Mengenali objek, struktur identifikasi, dan majas dalam teks deskripsi.", 1, waliDemo.ID)
	modIpa1 := upsertLMSModule(db, school.ID, taIpa7A.ID, "Bab 1: Hakikat Ilmu Sains dan Pengukuran", "Metode ilmiah, keselamatan laboratorium, dan satuan internasional (SI).", 1, guruDemo.ID)

	upsertLMSMaterial(
		db, school.ID, taMtk7A.ID, modMtk1.ID,
		"Pengantar Operasi Bilangan Bulat",
		models.LMSMaterialTypeRichText,
		"<h3>Tujuan Pembelajaran</h3><p>Siswa mampu membandingkan dan mengoperasikan bilangan bulat positif maupun negatif menggunakan garis bilangan.</p><ul><li>Penjumlahan dan pengurangan bilangan bulat</li><li>Perkalian dan pembagian bertanda</li><li>Contoh penerapan suhu dan ketinggian</li></ul>",
		"", 1, guruDemo.ID,
	)
	upsertLMSMaterial(
		db, school.ID, taMtk7A.ID, modMtk1.ID,
		"Simulasi Garis Bilangan Interaktif",
		models.LMSMaterialTypeLink,
		"<p>Gunakan simulasi interaktif berikut untuk memvisualisasikan operasi bilangan bulat.</p>",
		"https://phet.colorado.edu/in/simulations/number-line-operations", 2, guruDemo.ID,
	)
	upsertLMSMaterial(
		db, school.ID, taBind7A.ID, modBind1.ID,
		"Struktur dan Ciri Kebahasaan Teks Deskripsi",
		models.LMSMaterialTypeRichText,
		"<h3>Struktur Teks Deskripsi</h3><p>Teks deskripsi terdiri dari identifikasi objek, deskripsi bagian, dan simpulan/kesan.</p>",
		"", 1, waliDemo.ID,
	)
	upsertLMSMaterial(
		db, school.ID, taIpa7A.ID, modIpa1.ID,
		"Besaran Pokok, Besaran Turunan, dan Satuan SI",
		models.LMSMaterialTypeRichText,
		"<h3>Pengukuran dalam Sains</h3><p>Tujuh besaran pokok SI: panjang (m), massa (kg), waktu (s), suhu (K), kuat arus (A), intensitas cahaya (cd), dan jumlah zat (mol).</p>",
		"", 1, guruDemo.ID,
	)

	upsertLMSAnnouncement(
		db, school.ID, taMtk7A.ID,
		"Selamat Datang di Kelas Matematika 7A!",
		"<p>Halo siswa kelas 7A! Silakan pelajari materi Bab 1 dan selesaikan Tugas Formatif 1 sebelum batas waktu yang ditentukan.</p>",
		true, guruDemo.ID,
	)
	upsertLMSAnnouncement(
		db, school.ID, taBind7A.ID,
		"Selamat Datang di Kelas Bahasa Indonesia 7A!",
		"<p>Selamat belajar di Semester Ganjil 2026/2027. Mari membiasakan literasi membaca 15 menit setiap hari.</p>",
		true, waliDemo.ID,
	)

	upsertLMSAssignment(
		db, school.ID, taMtk7A.ID, modMtk1.ID,
		"Tugas Formatif 1: Soal Cerita Bilangan Bulat",
		"<p>Kerjakan 5 soal cerita berikut pada buku catatan atau ketik langsung di kolom jawaban:</p><ol><li>Suhu di puncak gunung pukul 05.00 adalah -4°C, lalu naik 11°C pada siang hari. Berapa suhu siang hari?</li><li>Sebuah kapal selam berada di kedalaman 25 meter di bawah permukaan laut, kemudian naik 9 meter. Tentukan posisinya sekarang.</li></ol>",
		`[{"criterion":"Ketepatan konsep bilangan bulat","weight":40},{"criterion":"Langkah perhitungan sistematis","weight":40},{"criterion":"Kerapian dan kesimpulan jawaban","weight":20}]`,
		now.AddDate(0, 0, 14),
		guruDemo.ID,
	)
	upsertLMSAssignment(
		db, school.ID, taBind7A.ID, modBind1.ID,
		"Tugas Formatif 1: Menulis Teks Deskripsi Lingkungan Sekolah",
		"<p>Tuliskan 2 paragraf teks deskripsi mengenai sudut favorit di sekolah dengan memperhatikan ejaan (EYD V) dan penggunaan kata konkret.</p>",
		`[{"criterion":"Kelengkapan struktur teks deskripsi","weight":40},{"criterion":"Pilihan diksi dan kalimat deskriptif","weight":35},{"criterion":"Ketepatan ejaan dan tanda baca","weight":25}]`,
		now.AddDate(0, 0, 10),
		waliDemo.ID,
	)

	upsertAttendanceSessionAndRecords(db, school.ID, ay.ID, sem1.ID, class7A.ID, waliDemo.ID, todayWIB, students, studentSpecs)

	sess, tokenCards := upsertStudentAccessSessionAndTokens(db, school.ID, ay.ID, sem1.ID, class7A.ID, waliDemo.ID, students, studentSpecs, now)

	// Print concise summary (no secrets)
	fmt.Println("=== Aksara Kelas Demo Seeder Completed ===")
	fmt.Printf("School        : %s (NPSN: %s, ID: %s)\n", school.Name, school.NPSN, school.ID)
	fmt.Printf("Academic Term : %s — Semester %d (%s)\n", ay.Year, sem1.OrderNo, sem1.Name)
	fmt.Printf("Classes       : %s (%s), %s (%s)\n", class7A.Name, class7A.ID, class7B.Name, class7B.ID)
	fmt.Printf("Super Admin   : %s (ID: %s)\n", superAdmin.Username, superAdmin.ID)
	fmt.Printf("Demo Staff    : %s, %s, %s, %s, %s, %s\n",
		adminDemo.Username, kepsekDemo.Username, waliDemo.Username, guruDemo.Username, ortuDemo.Username, siswaDemo.Username)
	fmt.Printf("Student Sess  : %s (ID: %s, expires: %s)\n", sess.Title, sess.ID, sess.ExpiresAt.Format(time.RFC3339))
	fmt.Println("Demo Student Session Tokens (Kelas 7A):")
	for _, card := range tokenCards {
		fmt.Printf("  - %-15s (NIS %s): %s\n", card.Name, card.NIS, card.Token)
	}
}
