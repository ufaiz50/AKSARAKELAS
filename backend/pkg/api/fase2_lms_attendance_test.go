package api

import (
	"database/sql/driver"
	"encoding/json"
	"net/http"
	"testing"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestFase2_LMSAttendance_IsolationRollupAnd423LockedReportSync(t *testing.T) {
	env := setupFase2TestEnv(t)
	waliJWT := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])
	guruMathJWT := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	guruIPAJWT := env.jwtFor(t, env.IDs["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswa1JWT := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parent1JWT := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// 1. guru_mapel CANNOT create homeroom_daily session -> 403
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", guruMathJWT, map[string]any{
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"class_id":         env.IDs["classA"],
		"scope":            "homeroom_daily",
		"session_date":     "2026-10-01",
	}).Code)

	// 2. wali_kelas creates two homeroom_daily sessions
	createHomeroomSess := func(date string) string {
		w := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", waliJWT, map[string]any{
			"academic_year_id": env.IDs["ayA"],
			"semester_id":      env.IDs["semA"],
			"class_id":         env.IDs["classA"],
			"scope":            "homeroom_daily",
			"session_date":     date,
		})
		assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())
		var out struct{ Data struct{ ID string } `json:"data"` }
		assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return out.Data.ID
	}

	s1 := createHomeroomSess("2026-10-01")
	s2 := createHomeroomSess("2026-10-02")

	// 3. Reject student from another class (studentA3 is in classA2) -> 422
	wBadStudent := env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+s1+"/records", waliJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA3"], "status": "hadir"},
		},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadStudent.Code)

	// 4. Record attendance for A1 & A2
	// Day 1: A1=hadir, A2=sakit
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+s1+"/records", waliJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA1"], "status": "hadir"},
			{"student_id": env.IDs["studentA2"], "status": "sakit"},
		},
	}).Code)
	// Day 2: A1=izin, A2=alfa
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+s2+"/records", waliJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA1"], "status": "izin"},
			{"student_id": env.IDs["studentA2"], "status": "alfa"},
		},
	}).Code)

	// 5. Anti-IDOR: siswa1 & parent1 see ONLY studentA1's record on GET /sessions/:id, NEVER classmate studentA2!
	for _, tok := range []string{siswa1JWT, parent1JWT} {
		wGet := env.doJSON(http.MethodGet, "/api/v1/lms/attendance/sessions/"+s1, tok, nil)
		assert.Equal(t, http.StatusOK, wGet.Code, wGet.Body.String())
		var detail struct {
			Data struct {
				Records []struct {
					StudentID string `json:"student_id"`
					Status    string `json:"status"`
				} `json:"records"`
			} `json:"data"`
		}
		assert.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &detail))
		assert.Len(t, detail.Data.Records, 1, "siswa/parent must see ONLY own/child record")
		assert.Equal(t, env.IDs["studentA1"], detail.Data.Records[0].StudentID)
	}

	// 6. Test derived_from_subjects precedence (hadir > sakit > izin > alfa) on same date 2026-10-05:
	// Math session: A1=alfa, A2=izin
	// IPA session same day: A1=hadir, A2=sakit
	// Expected daily derived result: A1=hadir (1), A2=sakit (1)
	wSubj1 := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", guruMathJWT, map[string]any{
		"academic_year_id":       env.IDs["ayA"],
		"semester_id":            env.IDs["semA"],
		"class_id":               env.IDs["classA"],
		"teaching_assignment_id": env.IDs["taMath"],
		"scope":                  "subject_session",
		"session_date":           "2026-10-05",
		"meeting_no":             1,
	})
	assert.Equal(t, http.StatusCreated, wSubj1.Code)
	var subj1 struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wSubj1.Body.Bytes(), &subj1))
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+subj1.Data.ID+"/records", guruMathJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA1"], "status": "alfa"},
			{"student_id": env.IDs["studentA2"], "status": "izin"},
		},
	}).Code)

	wSubj2 := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sessions", guruIPAJWT, map[string]any{
		"academic_year_id":       env.IDs["ayA"],
		"semester_id":            env.IDs["semA"],
		"class_id":               env.IDs["classA"],
		"teaching_assignment_id": env.IDs["taIPA"],
		"scope":                  "subject_session",
		"session_date":           "2026-10-05",
		"meeting_no":             1,
	})
	assert.Equal(t, http.StatusCreated, wSubj2.Code)
	var subj2 struct{ Data struct{ ID string } `json:"data"` }
	assert.NoError(t, json.Unmarshal(wSubj2.Body.Bytes(), &subj2))
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodPut, "/api/v1/lms/attendance/sessions/"+subj2.Data.ID+"/records", guruIPAJWT, map[string]any{
		"records": []map[string]any{
			{"student_id": env.IDs["studentA1"], "status": "hadir"},
			{"student_id": env.IDs["studentA2"], "status": "sakit"},
		},
	}).Code)

	wDerived := env.doJSON(http.MethodGet, "/api/v1/lms/attendance/summary?class_id="+env.IDs["classA"]+"&academic_year_id="+env.IDs["ayA"]+"&semester_id="+env.IDs["semA"]+"&source=derived_from_subjects", waliJWT, nil)
	assert.Equal(t, http.StatusOK, wDerived.Code, wDerived.Body.String())
	var derivedResp struct {
		Data []struct {
			StudentID string `json:"student_id"`
			Hadir     int    `json:"hadir"`
			Sakit     int    `json:"sakit"`
			Izin      int    `json:"izin"`
			Alfa      int    `json:"alfa"`
		} `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wDerived.Body.Bytes(), &derivedResp))
	for _, row := range derivedResp.Data {
		if row.StudentID == env.IDs["studentA1"] {
			assert.Equal(t, 1, row.Hadir, "hadir beats alfa on same date")
			assert.Equal(t, 0, row.Alfa)
		}
		if row.StudentID == env.IDs["studentA2"] {
			assert.Equal(t, 1, row.Sakit, "sakit beats izin on same date")
			assert.Equal(t, 0, row.Izin)
		}
	}

	// 7. Finalize Student A1's report card -> lock test!
	env.Store.seedRow("report_cards", map[string]driver.Value{
		"id":            uuid.NewString(),
		"school_id":     env.IDs["schoolA"],
		"student_id":    env.IDs["studentA1"],
		"academic_year": "2026/2027",
		"semester":      int64(1),
		"status":        models.ReportCardFinalized,
	})

	// 7a. Single finalized student sync -> 423 Locked!
	wSingleLocked := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sync-report", waliJWT, map[string]any{
		"class_id":         env.IDs["classA"],
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"student_id":       env.IDs["studentA1"],
	})
	assert.Equal(t, http.StatusLocked, wSingleLocked.Code, wSingleLocked.Body.String())

	// 7b. Strict class sync with 1 finalized student -> 423 Locked (no rows written)!
	wStrictLocked := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sync-report", waliJWT, map[string]any{
		"class_id":         env.IDs["classA"],
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"strict":           true,
	})
	assert.Equal(t, http.StatusLocked, wStrictLocked.Code, wStrictLocked.Body.String())
	assert.Len(t, env.Store.rows("attendances"), 0, "strict=true must not write any attendance row when any student is locked")

	// 7c. Non-strict class sync -> 200 partial sync: updates draft A2, skips finalized A1!
	wPartial := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sync-report", waliJWT, map[string]any{
		"class_id":         env.IDs["classA"],
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
		"strict":           false,
	})
	assert.Equal(t, http.StatusOK, wPartial.Code, wPartial.Body.String())
	var syncResp struct {
		SyncedCount      int      `json:"synced_count"`
		LockedCount      int      `json:"locked_count"`
		LockedStudentIDs []string `json:"locked_student_ids"`
	}
	assert.NoError(t, json.Unmarshal(wPartial.Body.Bytes(), &syncResp))
	assert.Equal(t, 1, syncResp.SyncedCount)
	assert.Equal(t, 1, syncResp.LockedCount)
	assert.Equal(t, []string{env.IDs["studentA1"]}, syncResp.LockedStudentIDs)

	attRows := env.Store.rows("attendances")
	assert.Len(t, attRows, 1)
	assert.Equal(t, env.IDs["studentA2"], valStr(attRows[0]["student_id"]))
	assert.Equal(t, int64(1), valInt64(attRows[0]["sick_days"]))
	assert.Equal(t, int64(1), valInt64(attRows[0]["absent_days"]))

	// 7d. Finalize Student A2 too -> all finalized -> 423 Locked!
	env.Store.seedRow("report_cards", map[string]driver.Value{
		"id":            uuid.NewString(),
		"school_id":     env.IDs["schoolA"],
		"student_id":    env.IDs["studentA2"],
		"academic_year": "2026/2027",
		"semester":      int64(1),
		"status":        models.ReportCardFinalized,
	})
	wAllLocked := env.doJSON(http.MethodPost, "/api/v1/lms/attendance/sync-report", waliJWT, map[string]any{
		"class_id":         env.IDs["classA"],
		"academic_year_id": env.IDs["ayA"],
		"semester_id":      env.IDs["semA"],
	})
	assert.Equal(t, http.StatusLocked, wAllLocked.Code, wAllLocked.Body.String())
}
