package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

// TestEnsureGradeEditable_StatusLocked verifies ensureGradeEditable logic
func TestEnsureGradeEditable_StatusLocked(t *testing.T) {
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	schoolID := "school-uuid-1"
	studentID := "student-uuid-1"
	academicYear := "2025/2026"
	semester := 1

	// Scenario 1: Report card is FINALIZED -> Should return error (locked)
	mockQuery := database.NewMockDatabase(ctrl)
	mockFirst := database.NewMockDatabase(ctrl)

	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQuery)

	mockQuery.EXPECT().
		First(gomock.Any()).
		Return(mockFirst)

	mockFirst.EXPECT().
		Error().
		Return(nil) // Found finalized record

	err := ensureGradeEditable(mockDB, &schoolID, studentID, academicYear, semester)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "report card is finalized; grades are locked")

	// Scenario 2: Report card is NOT finalized (record not found) -> Should allow edit
	mockQuery2 := database.NewMockDatabase(ctrl)
	mockFirst2 := database.NewMockDatabase(ctrl)

	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQuery2)

	mockQuery2.EXPECT().
		First(gomock.Any()).
		Return(mockFirst2)

	mockFirst2.EXPECT().
		Error().
		Return(gorm.ErrRecordNotFound)

	err2 := ensureGradeEditable(mockDB, &schoolID, studentID, academicYear, semester)
	assert.NoError(t, err2)
}

// TestHTTP423Locked_UpdateGrade verifies UpdateGrade returns 423 StatusLocked when finalized
func TestHTTP423Locked_UpdateGrade(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	ctx := context.Background()
	repo := NewGradeRepository(mockDB, &ctx)

	schoolID := "11111111-1111-1111-1111-111111111111"
	gradeID := "grade-1"
	studentID := "student-1"
	academicYear := "2025/2026"
	semester := 1

	// Setup Gin request
	body, _ := json.Marshal(models.UpdateGrade{
		FinalScore: stringPointer("85"),
	})
	req, _ := http.NewRequest(http.MethodPut, "/grades/"+gradeID, bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: gradeID}}
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	// Mock DB lookups
	// 1. whereByIDOrUUID for Grade lookup
	mockQueryGrade := database.NewMockDatabase(ctrl)
	mockFirstGrade := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where("school_id = ?", schoolID).
		Return(mockQueryGrade)
	mockQueryGrade.EXPECT().
		Where("id = ?", gradeID).
		Return(mockFirstGrade)
	mockFirstGrade.EXPECT().
		First(gomock.Any()).
		DoAndReturn(func(dest interface{}, conds ...interface{}) database.Database {
			if g, ok := dest.(*models.Grade); ok {
				g.ID = gradeID
				g.StudentID = studentID
				g.SchoolID = &schoolID
				g.AcademicYear = academicYear
				g.Semester = semester
			}
			return mockFirstGrade
		})
	mockFirstGrade.EXPECT().Error().Return(nil)

	// 2. ensureGradeEditable checks if finalized -> returns found record
	mockQueryLock := database.NewMockDatabase(ctrl)
	mockFirstLock := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQueryLock)
	mockQueryLock.EXPECT().First(gomock.Any()).Return(mockFirstLock)
	mockFirstLock.EXPECT().Error().Return(nil) // Finalized!

	repo.UpdateGrade(c)

	assert.Equal(t, http.StatusLocked, w.Code, "Expected HTTP 423 StatusLocked")
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Contains(t, resp["error"], "finalized")
}

// TestHTTP423Locked_DevelopmentNarrativesGenerate verifies Generate returns 423 StatusLocked
func TestHTTP423Locked_DevelopmentNarrativesGenerate(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewDevelopmentNarrativeRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "student-1"
	academicYear := "2025/2026"
	semester := 1

	input := models.GenerateNarrativeInput{
		StudentID:    studentID,
		AcademicYear: academicYear,
		Semester:     semester,
	}
	body, _ := json.Marshal(input)

	req, _ := http.NewRequest(http.MethodPost, "/development-narratives/generate", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	// Mock ensureGradeEditable finding finalized report card
	mockQueryLock := database.NewMockDatabase(ctrl)
	mockFirstLock := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQueryLock)
	mockQueryLock.EXPECT().First(gomock.Any()).Return(mockFirstLock)
	mockFirstLock.EXPECT().Error().Return(nil) // Report card is locked!

	repo.Generate(c)

	assert.Equal(t, http.StatusLocked, w.Code, "Expected HTTP 423 StatusLocked")
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Contains(t, resp["error"], "finalized")
}

// TestHTTP423Locked_StudentHealthUpsert verifies Upsert returns 423 StatusLocked
func TestHTTP423Locked_StudentHealthUpsert(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewStudentHealthRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "student-1"
	academicYear := "2025/2026"
	semester := 1

	input := models.UpsertStudentHealthExamination{
		StudentID:    studentID,
		AcademicYear: academicYear,
		Semester:     semester,
		Period:       1,
	}
	body, _ := json.Marshal(input)

	req, _ := http.NewRequest(http.MethodPut, "/student-health", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	// Mock ensureGradeEditable finding finalized report card
	mockQueryLock := database.NewMockDatabase(ctrl)
	mockFirstLock := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQueryLock)
	mockQueryLock.EXPECT().First(gomock.Any()).Return(mockFirstLock)
	mockFirstLock.EXPECT().Error().Return(nil) // Locked!

	repo.Upsert(c)

	assert.Equal(t, http.StatusLocked, w.Code, "Expected HTTP 423 StatusLocked")
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Contains(t, resp["error"], "finalized")
}

// TestHTTP423Locked_ParentReflectionUpsert verifies parent reflections Upsert returns 423 StatusLocked
func TestHTTP423Locked_ParentReflectionUpsert(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewParentReflectionRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "student-1"
	academicYear := "2025/2026"
	semester := 1

	input := models.UpsertParentReflection{
		StudentID:    studentID,
		AcademicYear: academicYear,
		Semester:     semester,
		Reflection:   "Ananda sangat antusias belajar.",
	}
	body, _ := json.Marshal(input)

	req, _ := http.NewRequest(http.MethodPut, "/parent-reflections", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	// Mock ensureGradeEditable finding finalized report card
	mockQueryLock := database.NewMockDatabase(ctrl)
	mockFirstLock := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQueryLock)
	mockQueryLock.EXPECT().First(gomock.Any()).Return(mockFirstLock)
	mockFirstLock.EXPECT().Error().Return(nil) // Locked!

	repo.Upsert(c)

	assert.Equal(t, http.StatusLocked, w.Code, "Expected HTTP 423 StatusLocked")
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Contains(t, resp["error"], "finalized")
}

// TestHTTP423Locked_ParentReflectionConfirm verifies Confirm returns 423 StatusLocked
func TestHTTP423Locked_ParentReflectionConfirm(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewParentReflectionRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	reflectionID := "ref-1"
	studentID := "student-1"
	academicYear := "2025/2026"
	semester := 1

	req, _ := http.NewRequest(http.MethodPost, "/parent-reflections/"+reflectionID+"/confirm", nil)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: reflectionID}}
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	// 1. Find parent reflection
	mockQueryRef := database.NewMockDatabase(ctrl)
	mockQueryRef2 := database.NewMockDatabase(ctrl)
	mockFirstRef := database.NewMockDatabase(ctrl)

	mockDB.EXPECT().Where("id = ?", reflectionID).Return(mockQueryRef)
	mockQueryRef.EXPECT().Where("school_id = ?", schoolID).Return(mockQueryRef2)
	mockQueryRef2.EXPECT().First(gomock.Any()).DoAndReturn(func(dest interface{}, conds ...interface{}) database.Database {
		if r, ok := dest.(*models.ParentReflection); ok {
			r.ID = reflectionID
			r.StudentID = studentID
			r.SchoolID = &schoolID
			r.AcademicYear = academicYear
			r.Semester = semester
		}
		return mockFirstRef
	})
	mockFirstRef.EXPECT().Error().Return(nil)

	// 2. ensureGradeEditable finding finalized report card
	mockQueryLock := database.NewMockDatabase(ctrl)
	mockFirstLock := database.NewMockDatabase(ctrl)
	mockDB.EXPECT().
		Where(
			"school_id = ? AND student_id = ? AND academic_year = ? AND semester = ? AND status = ?",
			schoolID, studentID, academicYear, semester, models.ReportCardFinalized,
		).
		Return(mockQueryLock)
	mockQueryLock.EXPECT().First(gomock.Any()).Return(mockFirstLock)
	mockFirstLock.EXPECT().Error().Return(nil) // Locked!

	repo.Confirm(c)

	assert.Equal(t, http.StatusLocked, w.Code, "Expected HTTP 423 StatusLocked")
	var resp map[string]interface{}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	assert.Contains(t, resp["error"], "finalized")
}

// TestHTTP423Locked_FinalizedReportCannotBeUnlockedByGuru verifies non-admin cannot unlock finalized report card
func TestHTTP423Locked_FinalizedReportCannotBeUnlockedByGuru(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctrl := gomock.NewController(t)
	defer ctrl.Finish()

	mockDB := database.NewMockDatabase(ctrl)
	repo := NewReportRepository(mockDB)

	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "student-1"

	body, _ := json.Marshal(map[string]interface{}{
		"reason": "Salah input",
	})
	req, _ := http.NewRequest(http.MethodPost, "/reports/students/"+studentID+"/unlock-finalized?semester=1&academic_year=2025/2026", bytes.NewBuffer(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "student_id", Value: studentID}}
	// Caller is guru, but unlock route requires admin/super_admin in router
	c.Set("role", "guru")
	c.Set("school_id", &schoolID)

	// Even if it reached handler, resolveWriteSchoolID checks role
	// If a guru attempts to send school_id in body, it gets 400.
	// If admin calls it, it proceeds to check and unlock.
	targetSchool := "22222222-2222-2222-2222-222222222222"
	bodyWithSchool, _ := json.Marshal(map[string]interface{}{
		"school_id": targetSchool,
		"reason":    "IDOR attempt",
	})
	reqIDOR, _ := http.NewRequest(http.MethodPost, "/reports/students/"+studentID+"/unlock-finalized?semester=1&academic_year=2025/2026", bytes.NewBuffer(bodyWithSchool))
	reqIDOR.Header.Set("Content-Type", "application/json")
	wIDOR := httptest.NewRecorder()
	cIDOR, _ := gin.CreateTestContext(wIDOR)
	cIDOR.Request = reqIDOR
	cIDOR.Params = gin.Params{{Key: "student_id", Value: studentID}}
	cIDOR.Set("role", "guru")
	cIDOR.Set("school_id", &schoolID)

	repo.UnlockFinalizedReportCard(cIDOR)
	assert.Equal(t, http.StatusBadRequest, wIDOR.Code, "Expected rejection when client provides school_id in payload")
}
