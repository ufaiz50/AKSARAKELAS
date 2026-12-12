package api

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func seedLearningObjective(env *fase2TestEnv, schoolID, parentSubjectID, title string, orderNo int) string {
	id := uuid.NewString()
	env.Store.seedRow("books", map[string]driver.Value{
		"id":             id,
		"school_id":      schoolID,
		"parent_id":      parentSubjectID,
		"title":          title,
		"node_type":      "learning_objective",
		"order_no":       int64(orderNo),
		"subject_group":  "wajib",
		"report_visible": true,
	})
	return id
}

func seedFinalizedReportCard(env *fase2TestEnv, schoolID, studentID, academicYear string, semester int) string {
	id := uuid.NewString()
	env.Store.seedRow("report_cards", map[string]driver.Value{
		"id":            id,
		"school_id":     schoolID,
		"student_id":    studentID,
		"academic_year": academicYear,
		"semester":      int64(semester),
		"status":        models.ReportCardFinalized,
	})
	return id
}

func TestFase3_Gradebook_WeightsValidationPrecedenceAndDeterministicRounding(t *testing.T) {
	env := setupFase2TestEnv(t)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]

	// 1. System default fallback: 30/40/30, half_up_int, kktp=75
	wDef := env.doJSON(http.MethodGet, "/api/v1/gradebook/weights?teaching_assignment_id="+taMath, guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wDef.Code, wDef.Body.String()))
	var defResp struct {
		Source string                       `json:"source"`
		Data   models.GradebookWeightConfig `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wDef.Body.Bytes(), &defResp)))
	assert.Equal(t, "system_default", defResp.Source)
	assert.Equal(t, 30, defResp.Data.FormatifWeight)
	assert.Equal(t, 40, defResp.Data.SumatifWeight)
	assert.Equal(t, 30, defResp.Data.SasSatWeight)
	assert.Equal(t, models.GradebookRoundingHalfUpInt, defResp.Data.RoundingMode)
	assert.Equal(t, 75.0, defResp.Data.KKTPThreshold)

	// 2. Weight validation rejections (422)
	wSumBad := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", adminTok, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"formatif_weight":  30,
		"sumatif_weight":   30,
		"sas_sat_weight":   30,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wSumBad.Code)

	wNegBad := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", adminTok, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"formatif_weight":  -10,
		"sumatif_weight":   60,
		"sas_sat_weight":   50,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wNegBad.Code)

	wRoundBad := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", adminTok, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"formatif_weight":  30,
		"sumatif_weight":   40,
		"sas_sat_weight":   30,
		"rounding_mode":    "bankers_round",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wRoundBad.Code)

	// 3. Non-admin cannot set school default -> 403
	wGuruSchoolDef := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", guruTok, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"formatif_weight":  20,
		"sumatif_weight":   50,
		"sas_sat_weight":   30,
	})
	assert.Equal(t, http.StatusForbidden, wGuruSchoolDef.Code)

	// 4. Admin sets school default 20/50/30 -> TA inherits school_default
	wSchoolSave := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", adminTok, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"formatif_weight":  20,
		"sumatif_weight":   50,
		"sas_sat_weight":   30,
		"kktp_threshold":   78,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSchoolSave.Code, wSchoolSave.Body.String()))

	wInherit := env.doJSON(http.MethodGet, "/api/v1/gradebook/weights?teaching_assignment_id="+taMath, guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wInherit.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wInherit.Body.Bytes(), &defResp)))
	assert.Equal(t, "school_default", defResp.Source)
	assert.Equal(t, 20, defResp.Data.FormatifWeight)
	assert.Equal(t, 50, defResp.Data.SumatifWeight)
	assert.Equal(t, 78.0, defResp.Data.KKTPThreshold)

	// 5. Guru Mapel sets per-TA override 30/40/30 -> TA override wins precedence
	wTAOverride := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", guruTok, map[string]any{
		"teaching_assignment_id": taMath,
		"formatif_weight":        30,
		"sumatif_weight":         40,
		"sas_sat_weight":         30,
		"rounding_mode":          "half_up_int",
		"kktp_threshold":         75,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wTAOverride.Code, wTAOverride.Body.String()))

	wGetTA := env.doJSON(http.MethodGet, "/api/v1/gradebook/weights?teaching_assignment_id="+taMath, guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wGetTA.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wGetTA.Body.Bytes(), &defResp)))
	assert.Equal(t, "teaching_assignment", defResp.Source)
	assert.Equal(t, 30, defResp.Data.FormatifWeight)
	assert.Equal(t, 40, defResp.Data.SumatifWeight)

	// 6. Create columns for all 3 components + test deterministic boundary rounding (79.5 -> 80, 79.49 -> 79)
	createCol := func(title, comp string, maxScore, weight float64) string {
		w := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
			"title":         title,
			"component":     comp,
			"max_score":     maxScore,
			"column_weight": weight,
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code, w.Body.String()))
		var resp struct {
			Data models.GradebookColumn `json:"data"`
		}
		mustAssert(t, assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp)))
		return resp.Data.ID
	}

	colF := createCol("Tugas 1", "formatif", 50, 1)
	colS := createCol("UH 1", "sumatif", 100, 1)
	colSAS := createCol("SAS", "sas_sat", 100, 1)

	// Out-of-range score rejected with 422
	wBadScore := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colF, "student_id": env.IDs["studentA1"], "raw_score": 55},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadScore.Code)

	// Missing-component re-normalization test: enter only Formatif (40/50 = 80.00) & Sumatif (90.00), omit SAS
	// Expected renormalized final = (80*30 + 90*40) / 70 = 6000/70 = 85.714285... -> 85.71, rounded = 86
	wPartial := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colF, "student_id": env.IDs["studentA1"], "raw_score": 40},
			{"column_id": colS, "student_id": env.IDs["studentA1"], "raw_score": 90},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wPartial.Code, wPartial.Body.String()))

	// Verify matrix exposes incomplete_components: ["sas_sat"] and renormalized score
	wMat := env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, guruTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wMat.Code, wMat.Body.String()))
	var matResp struct {
		Data struct {
			Students []gradebookStudentRowDTO `json:"students"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wMat.Body.Bytes(), &matResp)))
	var stA1Row *gradebookStudentRowDTO
	for i := range matResp.Data.Students {
		if matResp.Data.Students[i].StudentID == env.IDs["studentA1"] {
			stA1Row = &matResp.Data.Students[i]
		}
	}
	mustAssert(t, assert.NotNil(t, stA1Row))
	assert.Equal(t, []string{"sas_sat"}, stA1Row.IncompleteComponents)
	mustAssert(t, assert.NotNil(t, stA1Row.FinalGrade))
	assert.Equal(t, 85.71, *stA1Row.FinalGrade.FinalScore)
	assert.Equal(t, 86, *stA1Row.FinalGrade.FinalScoreRounded)

	// Exact rounding boundary tests:
	// Student A1: Formatif=79.5 (39.75/50), Sumatif=79.5, SAS=79.5 -> 79.50 -> rounded 80!
	// Student A2: Formatif=79.49 (39.745 -> raw 39.75 wait: use max_score 100 col or raw that gives 79.49):
	// Let's make Formatif 79.48 (39.74/50 = 79.48), Sumatif 79.50, SAS 79.49 -> (79.48*30 + 79.50*40 + 79.49*30)/100 = 79.491 -> 79.49 -> rounded 79!
	wBound := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colF, "student_id": env.IDs["studentA1"], "raw_score": 39.75},
			{"column_id": colS, "student_id": env.IDs["studentA1"], "raw_score": 79.5},
			{"column_id": colSAS, "student_id": env.IDs["studentA1"], "raw_score": 79.5},
			{"column_id": colF, "student_id": env.IDs["studentA2"], "raw_score": 39.74},
			{"column_id": colS, "student_id": env.IDs["studentA2"], "raw_score": 79.5},
			{"column_id": colSAS, "student_id": env.IDs["studentA2"], "raw_score": 79.49},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wBound.Code, wBound.Body.String()))
	var boundResp struct {
		FinalGrades []models.SubjectFinalGrade `json:"final_grades"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wBound.Body.Bytes(), &boundResp)))
	fgMap := map[string]models.SubjectFinalGrade{}
	for _, fg := range boundResp.FinalGrades {
		fgMap[fg.StudentID] = fg
	}
	assert.Equal(t, 79.5, *fgMap[env.IDs["studentA1"]].FinalScore)
	assert.Equal(t, 80, *fgMap[env.IDs["studentA1"]].FinalScoreRounded)
	assert.Equal(t, "B", *fgMap[env.IDs["studentA1"]].Predicate)

	assert.Equal(t, 79.49, *fgMap[env.IDs["studentA2"]].FinalScore)
	assert.Equal(t, 79, *fgMap[env.IDs["studentA2"]].FinalScoreRounded)
	assert.Equal(t, "C", *fgMap[env.IDs["studentA2"]].Predicate)

	// Direct unit check on pure math boundary
	assert.Equal(t, 80, gradebookRoundHalfUpInt(79.5))
	assert.Equal(t, 79, gradebookRoundHalfUpInt(79.49))
}

func TestFase3_Gradebook_TwinStudentsStrictUUIDIsolation(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]

	// Seed twin students with identical Nama in the exact same class VII-A
	twin1 := uuid.NewString()
	twin2 := uuid.NewString()
	env.Store.seedRow("students", map[string]driver.Value{
		"id": twin1, "school_id": env.IDs["schoolA"], "class_id": env.IDs["classA"],
		"nama": "Rizky Pratama", "nis": "26101", "nisn": "0099110001", "status": "aktif",
	})
	env.Store.seedRow("students", map[string]driver.Value{
		"id": twin2, "school_id": env.IDs["schoolA"], "class_id": env.IDs["classA"],
		"nama": "Rizky Pratama", "nis": "26102", "nisn": "0099110002", "status": "aktif",
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "student_id": twin1, "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "student_id": twin2, "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})

	tp1 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "mengoperasikan bilangan bulat", 1)
	tp2 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "menyelesaikan persamaan linear", 2)

	wC1 := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
		"title": "UH TP1", "component": "sumatif", "learning_objective_id": tp1, "max_score": 100,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wC1.Code))
	var c1 struct{ Data models.GradebookColumn }
	_ = json.Unmarshal(wC1.Body.Bytes(), &c1)

	wC2 := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
		"title": "UH TP2", "component": "sumatif", "learning_objective_id": tp2, "max_score": 100,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wC2.Code))
	var c2 struct{ Data models.GradebookColumn }
	_ = json.Unmarshal(wC2.Body.Bytes(), &c2)

	// Twin 1 excels on TP1 (95) & weak on TP2 (65); Twin 2 opposite: TP1 (60) & TP2 (96)
	wBulk := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": c1.Data.ID, "student_id": twin1, "raw_score": 95},
			{"column_id": c2.Data.ID, "student_id": twin1, "raw_score": 65},
			{"column_id": c1.Data.ID, "student_id": twin2, "raw_score": 60},
			{"column_id": c2.Data.ID, "student_id": twin2, "raw_score": 96},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wBulk.Code))

	wDesc := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"student_ids": []string{twin1, twin2},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wDesc.Code, wDesc.Body.String()))
	var descResp struct {
		Data []models.SubjectFinalGrade `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wDesc.Body.Bytes(), &descResp)))
	byID := map[string]models.SubjectFinalGrade{}
	for _, d := range descResp.Data {
		byID[d.StudentID] = d
	}

	assert.Equal(t, 80, *byID[twin1].FinalScoreRounded)
	assert.Equal(t, tp1, *byID[twin1].HighestTPID)
	assert.Equal(t, tp2, *byID[twin1].LowestTPID)

	assert.Equal(t, 78, *byID[twin2].FinalScoreRounded)
	assert.Equal(t, tp2, *byID[twin2].HighestTPID)
	assert.Equal(t, tp1, *byID[twin2].LowestTPID)
}

func TestFase3_Gradebook_SyncLMSAndCBT_IdempotencyPolicyAndManualOverride(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]
	tp1 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "aljabar dasar", 1)

	// 1. Create LMS assignment with additive assessment_category + learning_objective_id
	wBadCat := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+taMath+"/assignments", guruTok, map[string]any{
		"title": "Bad Cat", "assessment_category": "sas_sat", "status": "published",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadCat.Code)

	wAsgn := env.doJSON(http.MethodPost, "/api/v1/lms/classrooms/"+taMath+"/assignments", guruTok, map[string]any{
		"title":                 "Tugas Aljabar 1",
		"assessment_category":   "sumatif",
		"learning_objective_id": tp1,
		"max_score":             50,
		"status":                "published",
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wAsgn.Code, wAsgn.Body.String()))
	var asgnResp struct{ Data models.LMSAssignment }
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAsgn.Body.Bytes(), &asgnResp)))
	assert.Equal(t, "sumatif", asgnResp.Data.AssessmentCategory)
	mustAssert(t, assert.NotNil(t, asgnResp.Data.LearningObjectiveID))
	assert.Equal(t, tp1, *asgnResp.Data.LearningObjectiveID)

	// Seed graded LMS submissions (40/50 -> 80.00 for A1; 45/50 -> 90.00 for A2)
	now := time.Now().UTC()
	subA1ID := uuid.NewString()
	env.Store.seedRow("lms_assignment_submissions", map[string]driver.Value{
		"id": subA1ID, "school_id": env.IDs["schoolA"], "assignment_id": asgnResp.Data.ID,
		"student_id": env.IDs["studentA1"], "status": models.LMSSubmissionStatusGraded,
		"score": float64(40), "graded_at": now,
	})
	env.Store.seedRow("lms_assignment_submissions", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "assignment_id": asgnResp.Data.ID,
		"student_id": env.IDs["studentA2"], "status": models.LMSSubmissionStatusGraded,
		"score": float64(45), "graded_at": now,
	})

	// 2. Sync LMS twice -> idempotent (still 1 column, 2 scores) + audit log written
	wSync1 := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSync1.Code, wSync1.Body.String()))
	wSync2 := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSync2.Code, wSync2.Body.String()))
	assert.Len(t, env.Store.rows("gradebook_columns"), 1)

	colLMSID := env.Store.rows("gradebook_columns")[0]["id"].(string)

	// 3. Manual override on synced LMS column for studentA1 (48/50 -> 96)
	wOverride := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colLMSID, "student_id": env.IDs["studentA1"], "raw_score": 48},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wOverride.Code))

	// Re-sync without overwrite_manual -> manual override preserved (skipped_manual_count = 1)
	wSyncSkip := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{
		"overwrite_manual": false,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSyncSkip.Code))
	var skipResp struct {
		SkippedManualCount int                        `json:"skipped_manual_count"`
		FinalGrades        []models.SubjectFinalGrade `json:"final_grades"`
	}
	_ = json.Unmarshal(wSyncSkip.Body.Bytes(), &skipResp)
	assert.Equal(t, 1, skipResp.SkippedManualCount)
	for _, fg := range skipResp.FinalGrades {
		if fg.StudentID == env.IDs["studentA1"] {
			assert.Equal(t, 96.0, *fg.SumatifAvg)
		}
	}

	// Re-sync with overwrite_manual=true -> reverts to LMS score (40/50 = 80)
	wSyncForce := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{
		"overwrite_manual": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSyncForce.Code))
	_ = json.Unmarshal(wSyncForce.Body.Bytes(), &skipResp)
	assert.Equal(t, 0, skipResp.SkippedManualCount)
	for _, fg := range skipResp.FinalGrades {
		if fg.StudentID == env.IDs["studentA1"] {
			assert.Equal(t, 80.0, *fg.SumatifAvg)
		}
	}

	// 4. Sync CBT: seed CBT exam with 2 attempts for studentA1 (attempt 1 = 92, attempt 2 = 74)
	// plus an EXPIRED in_progress attempt for studentA2 to verify auto-sweep before sync!
	examID := uuid.NewString()
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examID, "school_id": env.IDs["schoolA"], "teaching_assignment_id": taMath,
		"title": "SAS Matematika", "assessment_category": models.CBTCategorySASSAT,
		"duration_minutes": int64(60), "opens_at": now.Add(-2 * time.Hour), "closes_at": now.Add(2 * time.Hour),
		"grace_seconds": int64(15), "max_attempts": int64(2), "status": models.CBTExamStatusPublished,
	})
	// Seed 1 MCQ question for exam so expired sweep auto-grades it cleanly
	qID := uuid.NewString()
	eqID := uuid.NewString()
	optsJSON := `[{"key":"A","text_html":"Benar","is_correct":true},{"key":"B","text_html":"Salah","is_correct":false}]`
	env.Store.seedRow("cbt_questions", map[string]driver.Value{
		"id": qID, "school_id": env.IDs["schoolA"], "subject_id": env.IDs["subjMath"],
		"learning_objective_id": tp1, "question_type": models.CBTQuestionTypeMCQSingle,
		"stem_html": "<p>2+2?</p>", "options_json": optsJSON, "default_points": float64(10),
	})
	env.Store.seedRow("cbt_exam_questions", map[string]driver.Value{
		"id": eqID, "school_id": env.IDs["schoolA"], "exam_id": examID, "question_id": qID,
		"learning_objective_id": tp1, "sort_order": int64(1), "points": float64(10),
	})

	orderJSON := fmt.Sprintf(`[{"exam_question_id":"%s","option_keys":["A","B"]}]`, eqID)
	tSub1 := now.Add(-30 * time.Minute)
	tSub2 := now.Add(-10 * time.Minute)
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "exam_id": examID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "seed": int64(11), "question_order_json": orderJSON,
		"status": models.CBTAttemptStatusGraded, "started_at": now.Add(-45 * time.Minute),
		"expires_at": now.Add(-15 * time.Minute), "submitted_at": tSub1,
		"auto_score": float64(9.2), "max_score": float64(10), "final_score": float64(92),
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "exam_id": examID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(2), "seed": int64(12), "question_order_json": orderJSON,
		"status": models.CBTAttemptStatusSubmitted, "started_at": now.Add(-20 * time.Minute),
		"expires_at": now.Add(10 * time.Minute), "submitted_at": tSub2,
		"auto_score": float64(7.4), "max_score": float64(10), "final_score": float64(74),
	})

	// Expired in_progress attempt for studentA2 with saved correct answer "A" -> auto-swept to 100!
	expiredAttID := uuid.NewString()
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": expiredAttID, "school_id": env.IDs["schoolA"], "exam_id": examID, "student_id": env.IDs["studentA2"],
		"attempt_no": int64(1), "seed": int64(13), "question_order_json": orderJSON,
		"status": models.CBTAttemptStatusInProgress, "started_at": now.Add(-90 * time.Minute),
		"expires_at": now.Add(-5 * time.Minute), "max_score": float64(10),
	})
	env.Store.seedRow("cbt_attempt_answers", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "attempt_id": expiredAttID,
		"exam_question_id": eqID, "question_id": qID, "answer_json": `{"selected_key":"A"}`, "client_seq": int64(1),
	})

	// Invalid policy -> 422
	wBadPol := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{
		"policy": "average",
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadPol.Code)

	// Sync CBT with policy=highest -> A1 gets 92, A2 auto-swept to 100
	wCBTHigh := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{
		"policy": "highest",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wCBTHigh.Code, wCBTHigh.Body.String()))
	var cbtResp struct {
		Policy             string                     `json:"policy"`
		SweptAttemptsCount int                        `json:"swept_attempts_count"`
		SyncedColumns      int                        `json:"synced_columns"`
		SyncedCount        int                        `json:"synced_count"`
		FinalGrades        []models.SubjectFinalGrade `json:"final_grades"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wCBTHigh.Body.Bytes(), &cbtResp)))
	assert.Equal(t, "highest", cbtResp.Policy)
	assert.Equal(t, 1, cbtResp.SweptAttemptsCount)
	assert.Equal(t, 1, cbtResp.SyncedColumns)
	assert.Equal(t, 2, cbtResp.SyncedCount)
	for _, fg := range cbtResp.FinalGrades {
		if fg.StudentID == env.IDs["studentA1"] {
			assert.Equal(t, 92.0, *fg.SasSatAvg)
		}
		if fg.StudentID == env.IDs["studentA2"] {
			assert.Equal(t, 100.0, *fg.SasSatAvg)
		}
	}

	// Sync CBT with policy=latest -> A1 updates to 74, columns still idempotent (total 2: 1 LMS + 1 CBT)
	wCBTLatest := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{
		"policy": "latest",
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wCBTLatest.Code, wCBTLatest.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wCBTLatest.Body.Bytes(), &cbtResp)))
	assert.Len(t, env.Store.rows("gradebook_columns"), 2)
	for _, fg := range cbtResp.FinalGrades {
		if fg.StudentID == env.IDs["studentA1"] {
			assert.Equal(t, 74.0, *fg.SasSatAvg)
		}
	}

	// Verify audit logs were written for both LMS and CBT sync
	auditActions := map[string]bool{}
	for _, al := range env.Store.rows("audit_logs") {
		if act, ok := al["action"].(string); ok {
			auditActions[act] = true
		}
	}
	assert.True(t, auditActions["gradebook_synced_lms"])
	assert.True(t, auditActions["gradebook_synced_cbt"])
}

func TestFase3_Gradebook_CompetencyDescriptions_TieBreak_Reset_And_AIPiiDeIdentification(t *testing.T) {
	// Capture outbound LLM HTTP request to assert ZERO raw PII leaves the server
	var capturedBody string
	llmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		capturedBody = string(b)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[NAMA_SISWA] menunjukkan penguasaan yang sangat baik dalam memahami operasi pecahan. Namun, [NAMA_SISWA] perlu bimbingan lebih lanjut dalam menyelesaikan soal cerita aljabar."}}]}`))
	}))
	defer llmSrv.Close()

	t.Setenv("AI_ENABLED", "true")
	t.Setenv("AI_API_KEY", "test-ai-secret-key")
	t.Setenv("AI_API_ENDPOINT", llmSrv.URL)
	t.Setenv("AI_MODEL", "gpt-4o-mini")

	env := setupFase2TestEnv(t)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]

	// Enrich studentA1 with nickname and parent names to verify full UU PDP scrubbing
	for _, row := range env.Store.tables["students"] {
		if row["id"] == env.IDs["studentA1"] {
			row["nama_panggilan"] = "Dika"
			row["nama_ayah"] = "Bapak Bambang Hartono"
			row["nama_ibu"] = "Ibu Dewi Sartika"
		}
	}

	// Seed 3 TPs: TP1 (order 1) and TP2 (order 2) will TIE at 92 -> deterministic tie-break must pick TP1!
	// TP3 (order 3) has score 65 -> lowest! Also embed PII strings inside TP title to test scrubbing!
	tp1 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "memahami operasi pecahan oleh Dika 26001", 1)
	tp2 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "menggambar grafik fungsi", 2)
	tp3 := seedLearningObjective(env, env.IDs["schoolA"], env.IDs["subjMath"], "menyelesaikan soal cerita aljabar (NISN 0099001122, Ibu Dewi Sartika)", 3)

	mkCol := func(title, tpID string) string {
		w := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
			"title": title, "component": "sumatif", "learning_objective_id": tpID, "max_score": 100,
		})
		mustAssert(t, assert.Equal(t, http.StatusCreated, w.Code))
		var r struct{ Data models.GradebookColumn }
		_ = json.Unmarshal(w.Body.Bytes(), &r)
		return r.Data.ID
	}
	c1 := mkCol("UH 1", tp1)
	c2 := mkCol("UH 2", tp2)
	c3 := mkCol("UH 3", tp3)

	// StudentA1: TP1=92, TP2=92 (tied highest -> TP1 wins by order_no ASC), TP3=65 (lowest)
	// StudentA2: only single TP1=88 (single TP edge case)
	wScores := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": c1, "student_id": env.IDs["studentA1"], "raw_score": 92},
			{"column_id": c2, "student_id": env.IDs["studentA1"], "raw_score": 92},
			{"column_id": c3, "student_id": env.IDs["studentA1"], "raw_score": 65},
			{"column_id": c1, "student_id": env.IDs["studentA2"], "raw_score": 88},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wScores.Code))

	// 1. Deterministic generation (use_ai: false)
	wDet := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"use_ai": false,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wDet.Code, wDet.Body.String()))
	var genResp struct {
		Data            []models.SubjectFinalGrade `json:"data"`
		GeneratedCount  int                        `json:"generated_count"`
		AIAssistedCount int                        `json:"ai_assisted_count"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wDet.Body.Bytes(), &genResp)))
	assert.Equal(t, 2, genResp.GeneratedCount)
	assert.Equal(t, 0, genResp.AIAssistedCount)

	bySt := map[string]models.SubjectFinalGrade{}
	for _, row := range genResp.Data {
		bySt[row.StudentID] = row
	}
	// Tied TPs: TP1 (order_no=1) beats TP2 (order_no=2); TP3 is lowest
	mustAssert(t, assert.NotNil(t, bySt[env.IDs["studentA1"]].HighestTPID))
	mustAssert(t, assert.NotNil(t, bySt[env.IDs["studentA1"]].LowestTPID))
	assert.Equal(t, tp1, *bySt[env.IDs["studentA1"]].HighestTPID)
	assert.Equal(t, tp3, *bySt[env.IDs["studentA1"]].LowestTPID)
	assert.Contains(t, bySt[env.IDs["studentA1"]].FinalDescription, "Andi Pratama")

	// Single TP edge case for studentA2: highest=TP1, lowest=nil
	mustAssert(t, assert.NotNil(t, bySt[env.IDs["studentA2"]].HighestTPID))
	assert.Equal(t, tp1, *bySt[env.IDs["studentA2"]].HighestTPID)
	assert.Nil(t, bySt[env.IDs["studentA2"]].LowestTPID)

	// 2. Manual edit > 5000 chars rejected (422)
	sfgA1ID := bySt[env.IDs["studentA1"]].ID
	wTooLong := env.doJSON(http.MethodPut, "/api/v1/gradebook/subject-grades/"+sfgA1ID+"/description", guruTok, map[string]any{
		"final_description": strings.Repeat("a", 5001),
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wTooLong.Code)

	// 3. Valid manual edit sets manually_edited_description=true & is preserved across regeneration
	customText := "Andi sangat aktif berdiskusi di kelas Matematika."
	wEdit := env.doJSON(http.MethodPut, "/api/v1/gradebook/subject-grades/"+sfgA1ID+"/description", guruTok, map[string]any{
		"final_description": customText,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wEdit.Code, wEdit.Body.String()))

	wRegenKeep := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"student_ids":      []string{env.IDs["studentA1"]},
		"overwrite_manual": false,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wRegenKeep.Code))
	var regenResp struct {
		Data               []models.SubjectFinalGrade `json:"data"`
		SkippedManualCount int                        `json:"skipped_manual_count"`
	}
	_ = json.Unmarshal(wRegenKeep.Body.Bytes(), &regenResp)
	assert.Equal(t, 1, regenResp.SkippedManualCount)
	assert.Equal(t, customText, regenResp.Data[0].FinalDescription)
	assert.True(t, regenResp.Data[0].ManuallyEditedDescription)

	// 4. Reset to default restores generated_description & clears manually_edited_description
	wReset := env.doJSON(http.MethodPut, "/api/v1/gradebook/subject-grades/"+sfgA1ID+"/description", guruTok, map[string]any{
		"reset_to_default": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wReset.Code, wReset.Body.String()))
	var resetResp struct{ Data models.SubjectFinalGrade }
	_ = json.Unmarshal(wReset.Body.Bytes(), &resetResp)
	assert.False(t, resetResp.Data.ManuallyEditedDescription)
	assert.Equal(t, resetResp.Data.GeneratedDescription, resetResp.Data.FinalDescription)

	// 5. AI-assisted generation (use_ai: true) — verify UU PDP zero-PII outbound payload & local restoration!
	capturedBody = ""
	wAI := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"student_ids":      []string{env.IDs["studentA1"]},
		"use_ai":           true,
		"overwrite_manual": true,
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wAI.Code, wAI.Body.String()))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wAI.Body.Bytes(), &genResp)))
	assert.Equal(t, 1, genResp.AIAssistedCount)
	assert.True(t, genResp.Data[0].AIAssisted)
	assert.Contains(t, genResp.Data[0].FinalDescription, "Andi Pratama")
	assert.NotContains(t, genResp.Data[0].FinalDescription, "[NAMA_SISWA]")

	// Assert outbound LLM payload had [NAMA_SISWA] & [NOMOR_ID] and ZERO raw PII
	assert.Contains(t, capturedBody, "[NAMA_SISWA]")
	assert.Contains(t, capturedBody, "[NOMOR_ID]")
	for _, pii := range []string{"Andi", "Pratama", "Dika", "26001", "0099001122", "Bambang", "Hartono", "Dewi", "Sartika"} {
		assert.NotContains(t, capturedBody, pii, "outbound LLM request leaked PII %q", pii)
	}
}

func TestFase3_Gradebook_CompleteHTTP423LockedMatrix(t *testing.T) {
	env := setupFase2TestEnv(t)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]

	// Create 1 column & initial scores for both studentA1 and studentA2 BEFORE locking
	wCol := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
		"title": "UH Awal", "component": "sumatif", "max_score": 100,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wCol.Code))
	var colResp struct{ Data models.GradebookColumn }
	_ = json.Unmarshal(wCol.Body.Bytes(), &colResp)
	colID := colResp.Data.ID

	wInit := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colID, "student_id": env.IDs["studentA1"], "raw_score": 80},
			{"column_id": colID, "student_id": env.IDs["studentA2"], "raw_score": 70},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wInit.Code))
	var initResp struct {
		FinalGrades []models.SubjectFinalGrade `json:"final_grades"`
	}
	_ = json.Unmarshal(wInit.Body.Bytes(), &initResp)
	var sfgA1ID string
	for _, fg := range initResp.FinalGrades {
		if fg.StudentID == env.IDs["studentA1"] {
			sfgA1ID = fg.ID
		}
	}
	mustAssert(t, assert.NotEmpty(t, sfgA1ID))

	// Seed graded LMS assignment + finished CBT exam for sync tests
	now := time.Now().UTC()
	asgnID := uuid.NewString()
	env.Store.seedRow("lms_assignments", map[string]driver.Value{
		"id": asgnID, "school_id": env.IDs["schoolA"], "teaching_assignment_id": taMath,
		"title": "PR Lock Test", "assessment_category": "formatif", "max_score": float64(100), "status": "published",
	})
	env.Store.seedRow("lms_assignment_submissions", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "assignment_id": asgnID,
		"student_id": env.IDs["studentA1"], "status": models.LMSSubmissionStatusGraded, "score": float64(99),
	})
	env.Store.seedRow("lms_assignment_submissions", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "assignment_id": asgnID,
		"student_id": env.IDs["studentA2"], "status": models.LMSSubmissionStatusGraded, "score": float64(85),
	})
	examID := uuid.NewString()
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examID, "school_id": env.IDs["schoolA"], "teaching_assignment_id": taMath,
		"title": "SAS Lock Test", "assessment_category": "sas_sat",
		"duration_minutes": int64(60), "opens_at": now.Add(-time.Hour), "closes_at": now.Add(time.Hour), "status": "published",
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "exam_id": examID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "seed": int64(1), "question_order_json": "[]",
		"status": models.CBTAttemptStatusGraded, "started_at": now.Add(-time.Hour), "expires_at": now, "final_score": float64(95),
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "exam_id": examID, "student_id": env.IDs["studentA2"],
		"attempt_no": int64(1), "seed": int64(2), "question_order_json": "[]",
		"status": models.CBTAttemptStatusGraded, "started_at": now.Add(-time.Hour), "expires_at": now, "final_score": float64(88),
	})

	// === FINALIZE studentA1 ONLY (studentA2 remains unlocked) ===
	seedFinalizedReportCard(env, env.IDs["schoolA"], env.IDs["studentA1"], "2026/2027", 1)

	// 1. PUT /gradebook/weights (TA & school default) -> 423 Locked
	wWtTA := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", guruTok, map[string]any{
		"teaching_assignment_id": taMath,
		"formatif_weight":        20, "sumatif_weight": 50, "sas_sat_weight": 30,
	})
	assert.Equal(t, http.StatusLocked, wWtTA.Code)

	wWtSchool := env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", adminTok, map[string]any{
		"academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"formatif_weight": 20, "sumatif_weight": 50, "sas_sat_weight": 30,
	})
	assert.Equal(t, http.StatusLocked, wWtSchool.Code)

	// 2. PUT & DELETE /gradebook/columns/:id -> 423 Locked
	wColPut := env.doJSON(http.MethodPut, "/api/v1/gradebook/columns/"+colID, guruTok, map[string]any{"title": "Renamed"})
	assert.Equal(t, http.StatusLocked, wColPut.Code)

	wColDel := env.doJSON(http.MethodDelete, "/api/v1/gradebook/columns/"+colID, guruTok, nil)
	assert.Equal(t, http.StatusLocked, wColDel.Code)

	// 3. Bulk scores: strict=true -> 423 Locked with zero writes (studentA2 stays 70)
	wBulkStrict := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"strict": true,
		"scores": []map[string]any{
			{"column_id": colID, "student_id": env.IDs["studentA1"], "raw_score": 100},
			{"column_id": colID, "student_id": env.IDs["studentA2"], "raw_score": 99},
		},
	})
	assert.Equal(t, http.StatusLocked, wBulkStrict.Code)

	// Bulk scores: non-strict skips locked studentA1 and updates unlocked studentA2
	wBulkPartial := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruTok, map[string]any{
		"strict": false,
		"scores": []map[string]any{
			{"column_id": colID, "student_id": env.IDs["studentA1"], "raw_score": 100},
			{"column_id": colID, "student_id": env.IDs["studentA2"], "raw_score": 91},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wBulkPartial.Code, wBulkPartial.Body.String()))
	var bulkPartResp struct {
		SavedCount       int      `json:"saved_count"`
		LockedCount      int      `json:"locked_count"`
		LockedStudentIDs []string `json:"locked_student_ids"`
	}
	_ = json.Unmarshal(wBulkPartial.Body.Bytes(), &bulkPartResp)
	assert.Equal(t, 1, bulkPartResp.SavedCount)
	assert.Equal(t, 1, bulkPartResp.LockedCount)
	assert.Equal(t, []string{env.IDs["studentA1"]}, bulkPartResp.LockedStudentIDs)

	// 4. sync-lms: strict=true -> 423; non-strict partial -> skips A1, syncs A2
	wLMSStrict := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{"strict": true})
	assert.Equal(t, http.StatusLocked, wLMSStrict.Code)

	wLMSPartial := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{"strict": false})
	mustAssert(t, assert.Equal(t, http.StatusOK, wLMSPartial.Code, wLMSPartial.Body.String()))
	var syncResp struct {
		SyncedCount      int      `json:"synced_count"`
		LockedCount      int      `json:"locked_count"`
		LockedStudentIDs []string `json:"locked_student_ids"`
	}
	_ = json.Unmarshal(wLMSPartial.Body.Bytes(), &syncResp)
	assert.Equal(t, 1, syncResp.SyncedCount)
	assert.Equal(t, 1, syncResp.LockedCount)
	assert.Equal(t, []string{env.IDs["studentA1"]}, syncResp.LockedStudentIDs)

	// 5. sync-cbt: strict=true -> 423; non-strict partial -> skips A1, syncs A2
	wCBTStrict := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{"strict": true})
	assert.Equal(t, http.StatusLocked, wCBTStrict.Code)

	wCBTPartial := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{"strict": false})
	mustAssert(t, assert.Equal(t, http.StatusOK, wCBTPartial.Code, wCBTPartial.Body.String()))
	_ = json.Unmarshal(wCBTPartial.Body.Bytes(), &syncResp)
	assert.Equal(t, 1, syncResp.SyncedCount)
	assert.Equal(t, 1, syncResp.LockedCount)
	assert.Equal(t, []string{env.IDs["studentA1"]}, syncResp.LockedStudentIDs)

	// 6. descriptions/generate: targeting locked A1 -> 423; strict -> 423; partial -> generates A2 only
	wDescSingle := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"student_ids": []string{env.IDs["studentA1"]},
	})
	assert.Equal(t, http.StatusLocked, wDescSingle.Code)

	wDescStrict := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{
		"strict": true,
	})
	assert.Equal(t, http.StatusLocked, wDescStrict.Code)

	wDescPartial := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{})
	mustAssert(t, assert.Equal(t, http.StatusOK, wDescPartial.Code))
	var dPartResp struct {
		GeneratedCount   int      `json:"generated_count"`
		LockedCount      int      `json:"locked_count"`
		LockedStudentIDs []string `json:"locked_student_ids"`
	}
	_ = json.Unmarshal(wDescPartial.Body.Bytes(), &dPartResp)
	assert.Equal(t, 1, dPartResp.GeneratedCount)
	assert.Equal(t, 1, dPartResp.LockedCount)

	// 7. PUT /subject-grades/:id/description for locked A1 -> 423 Locked
	wDescEdit := env.doJSON(http.MethodPut, "/api/v1/gradebook/subject-grades/"+sfgA1ID+"/description", guruTok, map[string]any{
		"final_description": "Attempted tamper on finalized report",
	})
	assert.Equal(t, http.StatusLocked, wDescEdit.Code)

	// Verify locked studentA1's subject_final_grade remained completely unchanged (80.0)
	for _, r := range env.Store.rows("subject_final_grades") {
		if r["student_id"] == env.IDs["studentA1"] {
			assert.Equal(t, float64(80), r["final_score"])
		}
	}

	// === FINALIZE studentA2 TOO (ALL students in TA finalized) ===
	seedFinalizedReportCard(env, env.IDs["schoolA"], env.IDs["studentA2"], "2026/2027", 1)

	// POST /columns -> 423 when ALL students in TA finalized
	wColAllLocked := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruTok, map[string]any{
		"title": "Blocked Col", "component": "formatif",
	})
	assert.Equal(t, http.StatusLocked, wColAllLocked.Code)

	// All sync/description endpoints return 423 even with strict=false when all students are locked
	assert.Equal(t, http.StatusLocked, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruTok, map[string]any{}).Code)
	assert.Equal(t, http.StatusLocked, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", guruTok, map[string]any{}).Code)
	assert.Equal(t, http.StatusLocked, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", guruTok, map[string]any{}).Code)
}

func TestFase3_Gradebook_AntiIDOR_RBAC_And_CBTExamTokenBlocking(t *testing.T) {
	env := setupFase2TestEnv(t)
	guruMathTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPATok := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, env.IDs["schoolB"])
	kepsekTok := env.jwtFor(t, env.IDs["kepsekA"], "kepsek.a", auth.RoleKepsek, env.IDs["schoolA"])
	siswaA1Tok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parentA1Tok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])
	taMath := env.IDs["taMath"]

	// Seed 1 column & scores for studentA1 and studentA2
	wCol := env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruMathTok, map[string]any{
		"title": "UH 1", "component": "sumatif", "max_score": 100,
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wCol.Code))
	var colResp struct{ Data models.GradebookColumn }
	_ = json.Unmarshal(wCol.Body.Bytes(), &colResp)

	wSc := env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", guruMathTok, map[string]any{
		"scores": []map[string]any{
			{"column_id": colResp.Data.ID, "student_id": env.IDs["studentA1"], "raw_score": 88},
			{"column_id": colResp.Data.ID, "student_id": env.IDs["studentA2"], "raw_score": 62},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wSc.Code))

	// 1. Unassigned guru_mapel (guruIPA on taMath) -> 404 GET, 403 writes
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, guruIPATok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", guruIPATok, map[string]any{"title": "X", "component": "formatif"}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPut, "/api/v1/gradebook/weights", guruIPATok, map[string]any{
		"teaching_assignment_id": taMath, "formatif_weight": 30, "sumatif_weight": 40, "sas_sat_weight": 30,
	}).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", guruIPATok, map[string]any{}).Code)

	// 2. Cross-tenant adminB -> 404 GET, 403 writes
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, adminBTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", adminBTok, map[string]any{"title": "X", "component": "formatif"}).Code)

	// 3. Kepsek -> 200 read-only matrix, 403 on writes
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, kepsekTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", kepsekTok, map[string]any{"title": "X", "component": "formatif"}).Code)

	// 4. Siswa & Orang Tua -> strictly scoped own/child summary only, 403 on all writes
	for _, tok := range []string{siswaA1Tok, parentA1Tok} {
		wGet := env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, tok, nil)
		mustAssert(t, assert.Equal(t, http.StatusOK, wGet.Code, wGet.Body.String()))
		body := wGet.Body.String()
		assert.Contains(t, body, env.IDs["studentA1"])
		assert.NotContains(t, body, env.IDs["studentA2"], "peer student data must never leak to siswa/orang_tua")
		assert.NotContains(t, body, "Budi Santoso")

		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/columns", tok, map[string]any{"title": "X", "component": "formatif"}).Code)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPut, "/api/v1/gradebook/classrooms/"+taMath+"/scores/bulk", tok, map[string]any{
			"scores": []map[string]any{{"column_id": colResp.Data.ID, "student_id": env.IDs["studentA1"], "raw_score": 100}},
		}).Code)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-lms", tok, map[string]any{}).Code)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/sync-cbt", tok, map[string]any{}).Code)
		assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/gradebook/classrooms/"+taMath+"/descriptions/generate", tok, map[string]any{}).Code)
	}

	// 5. cbt_exam scoped token MUST be blocked (403) on gradebook reads
	sidA := env.IDs["schoolA"]
	sessID := uuid.NewString()
	stTokID := uuid.NewString()
	examID := uuid.NewString()
	now := time.Now().UTC()
	env.Store.seedRow("student_access_sessions", map[string]driver.Value{
		"id": sessID, "school_id": sidA, "class_id": env.IDs["classA"], "teaching_assignment_id": taMath,
		"session_type": models.SessionTypeCBTExam, "target_entity_type": models.SessionTypeCBTExam, "target_entity_id": examID,
		"status": models.StudentSessionStatusActive, "starts_at": now.Add(-5 * time.Minute), "expires_at": now.Add(30 * time.Minute),
	})
	env.Store.seedRow("student_session_tokens", map[string]driver.Value{
		"id": stTokID, "school_id": sidA, "session_id": sessID, "student_id": env.IDs["studentA1"],
		"token_hash": "hash-cbt-gb-test", "token_hint": "TEST", "max_uses": int64(1), "use_count": int64(1),
		"expires_at": now.Add(30 * time.Minute),
	})
	cbtToken, err := auth.GenerateStudentSessionToken(
		env.IDs["studentA1"],
		sessID,
		stTokID,
		models.SessionTypeCBTExam,
		&sidA,
		now.Add(30*time.Minute),
		models.SessionTypeCBTExam,
		examID,
	)
	mustAssert(t, assert.NoError(t, err))
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/gradebook/classrooms/"+taMath, cbtToken, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/gradebook/weights?teaching_assignment_id="+taMath, cbtToken, nil).Code)
}
