package api

import (
	"context"
	"errors"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type StudentRepository interface {
	FindStudents(c *gin.Context)
	CreateStudent(c *gin.Context)
	FindStudent(c *gin.Context)
	UpdateStudent(c *gin.Context)
	DeleteStudent(c *gin.Context)
}

type studentRepository struct {
	DB  database.Database
	Ctx *context.Context
}

func NewStudentRepository(db database.Database, ctx *context.Context) *studentRepository {
	return &studentRepository{DB: db, Ctx: ctx}
}

func (r *studentRepository) FindStudents(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}
	schoolID := actor.SchoolID

	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	query := ctxDB.Model(&models.Student{})
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}

	allInSchool, scopedStudentIDs, err := ScopedStudentIDs(ctxDB, actor)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve student scope"})
		return
	}
	if !allInSchool {
		if len(scopedStudentIDs) == 0 {
			c.JSON(http.StatusOK, gin.H{
				"data": []models.Student{},
				"meta": gin.H{"offset": offset, "limit": limit, "total": 0, "count": 0},
			})
			return
		}
		query = query.Where("id IN ?", scopedStudentIDs)
	}

	keyword := c.Query("keyword")
	if keyword != "" {
		query = query.Where("LOWER(nama) LIKE LOWER(?) OR LOWER(nisn) LIKE LOWER(?) OR LOWER(nis) LIKE LOWER(?)", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count students"})
		return
	}

	var students []models.Student
	dataQuery := ctxDB.Model(&models.Student{}).Preload("Class").Preload("School", selectSchoolSummary)
	if c.Query("fields") == "summary" {
		dataQuery = dataQuery.Omit("foto")
	}
	if schoolID != nil {
		dataQuery = dataQuery.Where("school_id = ?", *schoolID)
	}
	if !allInSchool {
		dataQuery = dataQuery.Where("id IN ?", scopedStudentIDs)
	}
	if keyword != "" {
		dataQuery = dataQuery.Where("LOWER(nama) LIKE LOWER(?) OR LOWER(nisn) LIKE LOWER(?) OR LOWER(nis) LIKE LOWER(?)", "%"+keyword+"%", "%"+keyword+"%", "%"+keyword+"%")
	}
	if err := dataQuery.Offset(offset).Limit(limit).Order("nama asc").Find(&students).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch students"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"data": students,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(students),
		},
	})
}

func (r *studentRepository) CreateStudent(c *gin.Context) {
	var input models.CreateStudent
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	// Validate photo format, magic bytes, and size (reject SVG/HTML/disguised files with 415)
	if status, errMsg := validateAvatarValue(input.Foto); status != 0 {
		c.JSON(status, gin.H{"error": errMsg})
		return
	}

	// Validate ClassID if provided (optional — student is master data)
	if input.ClassID != nil && *input.ClassID != "" {
		var class models.Class
		if err := r.DB.Where("id = ? AND school_id = ?", *input.ClassID, *schoolID).First(&class).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "class not found"})
			return
		}
	}

	student := models.Student{
		Nama:                    input.Nama,
		NamaPanggilan:           input.NamaPanggilan,
		Email:                   input.Email,
		NIS:                     input.NIS,
		NISN:                    input.NISN,
		TempatLahir:             input.TempatLahir,
		TanggalLahir:            input.TanggalLahir,
		Agama:                   input.Agama,
		AnakKe:                  input.AnakKe,
		JenisKelamin:            input.JenisKelamin,
		NamaAyah:                input.NamaAyah,
		PekerjaanAyah:           input.PekerjaanAyah,
		NamaIbu:                 input.NamaIbu,
		PekerjaanIbu:            input.PekerjaanIbu,
		NoHPOrangtua:            input.NoHPOrangtua,
		AlamatOrangtuaJalan:     input.AlamatOrangtuaJalan,
		AlamatOrangtuaKecamatan: input.AlamatOrangtuaKecamatan,
		AlamatOrangtuaKabupaten: input.AlamatOrangtuaKabupaten,
		AlamatOrangtuaProvinsi:  input.AlamatOrangtuaProvinsi,
		NamaWali:                input.NamaWali,
		PekerjaanWali:           input.PekerjaanWali,
		NoHPWali:                input.NoHPWali,
		AlamatWaliJalan:         input.AlamatWaliJalan,
		AlamatWaliKecamatan:     input.AlamatWaliKecamatan,
		AlamatWaliKabupaten:     input.AlamatWaliKabupaten,
		AlamatWaliProvinsi:      input.AlamatWaliProvinsi,
		TanggalDiterima:         input.TanggalDiterima,
		CatatanGuru:             input.CatatanGuru,
		Status:                  input.Status,
		SchoolID:                schoolID,
		ClassID:                 input.ClassID,
		Type:                    "junior",
		Foto:                    input.Foto,
	}

	if err := r.DB.Create(&student).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create student"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"data": student})
}

func (r *studentRepository) FindStudent(c *gin.Context) {
	ctxDB := requestDB(r.DB, c)
	actor, ok := resolveActor(ctxDB, c)
	if !ok {
		return
	}

	var student models.Student
	if err := whereByIDOrUUID(ctxDB, c.Param("id"), actor.SchoolID).Preload("Class").Preload("School", selectSchoolSummary).First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}
	if !auth.IsSchoolOversightRole(actor.Role) {
		allowed, err := CanAccessStudent(ctxDB, actor, student.ID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify student access"})
			return
		}
		if !allowed {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"data": student})
}

func (r *studentRepository) UpdateStudent(c *gin.Context) {
	var input models.UpdateStudent

	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	if status, errMsg := validateAvatarValue(input.Foto); status != 0 {
		c.JSON(status, gin.H{"error": errMsg})
		return
	}

	var student models.Student
	if err := whereByIDOrUUID(r.DB, c.Param("id"), schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	// Validate ClassID if provided (optional)
	if input.ClassID != nil && *input.ClassID != "" {
		var class models.Class
		if err := r.DB.Where("id = ? AND school_id = ?", *input.ClassID, *schoolID).First(&class).Error(); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "class not found"})
			return
		}
	}

	if err := r.DB.Model(&student).Updates(models.Student{
		Nama:                    input.Nama,
		NamaPanggilan:           input.NamaPanggilan,
		Email:                   input.Email,
		NIS:                     input.NIS,
		NISN:                    input.NISN,
		TempatLahir:             input.TempatLahir,
		TanggalLahir:            input.TanggalLahir,
		Agama:                   input.Agama,
		AnakKe:                  input.AnakKe,
		JenisKelamin:            input.JenisKelamin,
		NamaAyah:                input.NamaAyah,
		PekerjaanAyah:           input.PekerjaanAyah,
		NamaIbu:                 input.NamaIbu,
		PekerjaanIbu:            input.PekerjaanIbu,
		NoHPOrangtua:            input.NoHPOrangtua,
		AlamatOrangtuaJalan:     input.AlamatOrangtuaJalan,
		AlamatOrangtuaKecamatan: input.AlamatOrangtuaKecamatan,
		AlamatOrangtuaKabupaten: input.AlamatOrangtuaKabupaten,
		AlamatOrangtuaProvinsi:  input.AlamatOrangtuaProvinsi,
		NamaWali:                input.NamaWali,
		PekerjaanWali:           input.PekerjaanWali,
		NoHPWali:                input.NoHPWali,
		AlamatWaliJalan:         input.AlamatWaliJalan,
		AlamatWaliKecamatan:     input.AlamatWaliKecamatan,
		AlamatWaliKabupaten:     input.AlamatWaliKabupaten,
		AlamatWaliProvinsi:      input.AlamatWaliProvinsi,
		TanggalDiterima:         input.TanggalDiterima,
		CatatanGuru:             input.CatatanGuru,
		Status:                  input.Status,
		SchoolID:                schoolID,
		ClassID:                 input.ClassID,
		Foto:                    input.Foto,
	}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update student"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": student})
}

func (r *studentRepository) DeleteStudent(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	studentID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(studentID) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid student id"})
		return
	}

	var student models.Student
	if err := whereByIDOrUUID(r.DB, studentID, schoolID).First(&student).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
		return
	}

	effectiveSchoolID := schoolID
	if effectiveSchoolID == nil {
		effectiveSchoolID = student.SchoolID
	}

	err := r.DB.Transaction(func(tx database.Database) error {
		enrDelQ := tx.Where("student_id = ?", student.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			enrDelQ = enrDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		if err := enrDelQ.Delete(&models.StudentEnrollment{}).Error; err != nil {
			return err
		}

		studDelQ := tx.Where("id = ?", student.ID)
		if effectiveSchoolID != nil && strings.TrimSpace(*effectiveSchoolID) != "" {
			studDelQ = studDelQ.Where("school_id = ?", strings.TrimSpace(*effectiveSchoolID))
		}
		res := studDelQ.Delete(&models.Student{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}

		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   effectiveSchoolID,
			Action:     "student_deleted",
			EntityType: "student",
			EntityID:   student.ID,
			StudentID:  studentIDPtr(student.ID),
			BeforeJSON: auditJSON(map[string]any{
				"id":       student.ID,
				"class_id": student.ClassID,
				"status":   student.Status,
			}),
		})
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "student not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete student"})
		return
	}

	c.Status(http.StatusNoContent)
}
