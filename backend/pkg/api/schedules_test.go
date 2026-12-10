package api

import (
	"encoding/json"
	"net/http"
	"testing"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/stretchr/testify/assert"
)

func TestTeachingAssignments_ValidationAndConflict(t *testing.T) {
	_, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]
	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)

	// Duplicate slot (classA1 + subjMathA already seeded) -> 409 Conflict
	wDup := doFase1Req(router, http.MethodPost, "/api/v1/teaching-assignments", adminATok, `{
		"academic_year_id": "`+ids["ayA"]+`",
		"semester_id": "`+ids["semA"]+`",
		"class_id": "`+ids["classA1"]+`",
		"subject_id": "`+ids["subjMathA"]+`",
		"teacher_id": "`+ids["guruMapelA2"]+`"
	}`)
	assert.Equal(t, http.StatusConflict, wDup.Code, wDup.Body.String())

	// Non-teaching role (siswa) -> 422
	wBadRole := doFase1Req(router, http.MethodPost, "/api/v1/teaching-assignments", adminATok, `{
		"academic_year_id": "`+ids["ayA"]+`",
		"semester_id": "`+ids["semA"]+`",
		"class_id": "`+ids["classA1"]+`",
		"subject_id": "`+ids["subjBioA"]+`",
		"teacher_id": "`+ids["siswaUserA1"]+`"
	}`)
	assert.Equal(t, http.StatusUnprocessableEntity, wBadRole.Code, wBadRole.Body.String())

	// Cross-school class -> 400
	wCross := doFase1Req(router, http.MethodPost, "/api/v1/teaching-assignments", adminATok, `{
		"academic_year_id": "`+ids["ayA"]+`",
		"semester_id": "`+ids["semA"]+`",
		"class_id": "`+ids["classB1"]+`",
		"subject_id": "`+ids["subjBioA"]+`",
		"teacher_id": "`+ids["guruMapelA"]+`"
	}`)
	assert.Equal(t, http.StatusBadRequest, wCross.Code, wCross.Body.String())

	// Valid creation: guruMapelA2 teaches subjBioA in classA1 -> 201
	wOK := doFase1Req(router, http.MethodPost, "/api/v1/teaching-assignments", adminATok, `{
		"academic_year_id": "`+ids["ayA"]+`",
		"semester_id": "`+ids["semA"]+`",
		"class_id": "`+ids["classA1"]+`",
		"subject_id": "`+ids["subjBioA"]+`",
		"teacher_id": "`+ids["guruMapelA2"]+`"
	}`)
	assert.Equal(t, http.StatusCreated, wOK.Code, wOK.Body.String())
}

func TestClassSchedules_OverlapDetectionAndTouchingBoundaries(t *testing.T) {
	store, router, ids := setupFase1Router(t)
	sA := ids["schoolA"]
	adminATok := makeFase1Token(t, ids["adminA"], "admin.a", auth.RoleAdmin, &sA)

	// Add 2 extra assignments:
	// 1. Same teacher (guruMapelA) teaching subjMathA in classA2 -> tests teacher_clash across classes
	// 2. Different teacher (guruMapelA2) teaching subjBioA in classA1 -> tests class_clash in same class
	taTeacherSameOtherClass := "70000000-0000-0000-0000-000000000010"
	taClassSameOtherTeacher := "70000000-0000-0000-0000-000000000011"
	store.teachingAssignments = append(store.teachingAssignments,
		models.TeachingAssignment{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: taTeacherSameOtherClass},
			SchoolID:       sA, AcademicYearID: ids["ayA"], SemesterID: ids["semA"],
			ClassID: ids["classA2"], SubjectID: ids["subjMathA"], TeacherID: ids["guruMapelA"], IsActive: true,
		},
		models.TeachingAssignment{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: taClassSameOtherTeacher},
			SchoolID:       sA, AcademicYearID: ids["ayA"], SemesterID: ids["semA"],
			ClassID: ids["classA1"], SubjectID: ids["subjBioA"], TeacherID: ids["guruMapelA2"], IsActive: true,
		},
	)

	// 1. Create baseline schedule: Day 1, 08:00 - 09:00, classA1, guruMapelA -> 201
	wBase := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+ids["taA1Math"]+`",
		"day_of_week": 1,
		"start_time": "08:00",
		"end_time": "09:00",
		"room": "R-101"
	}`)
	assert.Equal(t, http.StatusCreated, wBase.Code, wBase.Body.String())

	// 2. Teacher clash: same teacher guruMapelA in classA2 on Day 1, 08:30 - 09:30 -> 409 teacher_clash
	wTeacherClash := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+taTeacherSameOtherClass+`",
		"day_of_week": 1,
		"start_time": "08:30",
		"end_time": "09:30",
		"room": "R-102"
	}`)
	assert.Equal(t, http.StatusConflict, wTeacherClash.Code, wTeacherClash.Body.String())
	var tcResp map[string]any
	assert.NoError(t, json.Unmarshal(wTeacherClash.Body.Bytes(), &tcResp))
	assert.Equal(t, "teacher_clash", tcResp["conflict_type"])

	// 3. Class clash: different teacher guruMapelA2 in classA1 on Day 1, 08:15 - 08:45 -> 409 class_clash
	wClassClash := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+taClassSameOtherTeacher+`",
		"day_of_week": 1,
		"start_time": "08:15",
		"end_time": "08:45",
		"room": "Lab Bio"
	}`)
	assert.Equal(t, http.StatusConflict, wClassClash.Code, wClassClash.Body.String())
	var ccResp map[string]any
	assert.NoError(t, json.Unmarshal(wClassClash.Body.Bytes(), &ccResp))
	assert.Equal(t, "class_clash", ccResp["conflict_type"])

	// 4. Touching boundary: 09:00 - 10:00 immediately after 08:00 - 09:00 MUST be allowed -> 201
	wTouch := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+taClassSameOtherTeacher+`",
		"day_of_week": 1,
		"start_time": "09:00",
		"end_time": "10:00",
		"room": "Lab Bio"
	}`)
	assert.Equal(t, http.StatusCreated, wTouch.Code, wTouch.Body.String())

	// 5. Same teacher touching boundary: 09:00 - 10:00 in classA2 MUST also be allowed -> 201
	wTouchTeacher := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+taTeacherSameOtherClass+`",
		"day_of_week": 1,
		"start_time": "09:00",
		"end_time": "10:00",
		"room": "R-102"
	}`)
	assert.Equal(t, http.StatusCreated, wTouchTeacher.Code, wTouchTeacher.Body.String())

	// 6. Invalid range (end_time <= start_time) -> 422
	wBadTime := doFase1Req(router, http.MethodPost, "/api/v1/schedules", adminATok, `{
		"teaching_assignment_id": "`+ids["taA1Math"]+`",
		"day_of_week": 2,
		"start_time": "10:00",
		"end_time": "09:00"
	}`)
	assert.Equal(t, http.StatusUnprocessableEntity, wBadTime.Code)
}
