package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
)

func seedCompleteKurmerSchoolProfile(env *fase2TestEnv, schoolID string) {
	env.Store.mu.Lock()
	defer env.Store.mu.Unlock()
	for _, row := range env.Store.tables["schools"] {
		if valStr(row["id"]) == schoolID {
			row["npsn"] = "20331234"
			row["address"] = "Jl. Merdeka Pendidikan No. 10, Semarang"
			row["report_place"] = "Semarang"
			row["report_date"] = "2026-12-19"
			row["principal_name"] = "Drs. H. Ahmad Susanto, M.Pd"
			row["principal_nip"] = "197001011998021001"
			row["report_watermark_enabled"] = false
		}
	}
	// Ensure Wali Kelas A has empty NIP so we can assert conditional NIP suppression!
	for _, row := range env.Store.tables["users"] {
		if valStr(row["id"]) == env.IDs["waliA"] {
			row["nip"] = ""
		}
	}
}

func seedSubjectFinalGrade(env *fase2TestEnv, schoolID, taID, classID, subjectID, studentID, ay string, sem int, score int, desc string) string {
	id := uuid.NewString()
	scoreF := float64(score)
	env.Store.seedRow("subject_final_grades", map[string]driver.Value{
		"id":                     id,
		"school_id":              schoolID,
		"teaching_assignment_id": taID,
		"class_id":               classID,
		"subject_id":             subjectID,
		"student_id":             studentID,
		"academic_year":          ay,
		"semester":               int64(sem),
		"final_score":            scoreF,
		"final_score_rounded":    int64(score),
		"predicate":              "B",
		"final_description":      desc,
	})
	return id
}

func seedTermAttendanceAndNote(env *fase2TestEnv, schoolID, studentID, ay string, sem int, sick, perm, absent int, note string) {
	env.Store.seedRow("attendances", map[string]driver.Value{
		"id":              uuid.NewString(),
		"school_id":       schoolID,
		"student_id":      studentID,
		"academic_year":   ay,
		"semester":        int64(sem),
		"sick_days":       int64(sick),
		"permission_days": int64(perm),
		"absent_days":     int64(absent),
		"present_days":    int64(90),
	})
	env.Store.seedRow("report_notes", map[string]driver.Value{
		"id":               uuid.NewString(),
		"school_id":        schoolID,
		"student_id":       studentID,
		"academic_year":    ay,
		"semester":         int64(sem),
		"homeroom_comment": note,
	})
}

func TestFase3_ERaportV2_P5EkskulPromotionsValidationAnd423Lock(t *testing.T) {
	env := setupFase2TestEnv(t)
	seedCompleteKurmerSchoolProfile(env, env.IDs["schoolA"])

	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])

	// Seed Grade 8 (non-terminal) and Grade 9 (terminal) classes with students for promotion validation tests.
	class8ID := uuid.NewString()
	class9ID := uuid.NewString()
	st8ID := uuid.NewString()
	st9ID := uuid.NewString()
	env.Store.seedRow("classes", map[string]driver.Value{
		"id": class8ID, "school_id": env.IDs["schoolA"], "name": "VIII-A",
		"grade_level": int64(8), "fase": "D", "academic_year_id": env.IDs["ayA"], "homeroom_teacher_id": env.IDs["waliA"],
	})
	env.Store.seedRow("classes", map[string]driver.Value{
		"id": class9ID, "school_id": env.IDs["schoolA"], "name": "IX-A",
		"grade_level": int64(9), "fase": "D", "academic_year_id": env.IDs["ayA"], "homeroom_teacher_id": env.IDs["waliA"],
	})
	env.Store.seedRow("students", map[string]driver.Value{
		"id": st8ID, "school_id": env.IDs["schoolA"], "class_id": class8ID, "nama": "Siswa Delapan", "status": "aktif",
	})
	env.Store.seedRow("students", map[string]driver.Value{
		"id": st9ID, "school_id": env.IDs["schoolA"], "class_id": class9ID, "nama": "Siswa Sembilan", "status": "aktif",
	})

	// 1. Role guards: guru_mapel denied creating P5 project; wali_kelas denied on non-homeroom classA2
	wGuruCreate := env.doJSON(http.MethodPost, "/api/v1/reports/p5-projects", guruTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"theme": "Gaya Hidup Berkelanjutan", "title": "Bank Sampah",
		"dimensions": []map[string]any{{"dimension": "Gotong Royong"}},
	})
	assert.Equal(t, http.StatusForbidden, wGuruCreate.Code)

	wWaliOther := env.doJSON(http.MethodPost, "/api/v1/reports/p5-projects", waliTok, map[string]any{
		"class_id": env.IDs["classA2"], "academic_year": "2026/2027", "semester": 1,
		"theme": "Gaya Hidup Berkelanjutan", "title": "Bank Sampah",
		"dimensions": []map[string]any{{"dimension": "Gotong Royong"}},
	})
	assert.Equal(t, http.StatusForbidden, wWaliOther.Code)

	// 2. P5 project CRUD by homeroom wali_kelas
	wCreateP5 := env.doJSON(http.MethodPost, "/api/v1/reports/p5-projects", waliTok, map[string]any{
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      1,
		"theme":         "Gaya Hidup Berkelanjutan",
		"title":         "Pengolahan Sampah Organik Sekolah",
		"description":   "Siswa merancang komposter sederhana di lingkungan sekolah.",
		"dimensions": []map[string]any{
			{"code": "D1", "dimension": "Gotong Royong", "sub_element": "Kolaborasi"},
			{"code": "D2", "dimension": "Bernalar Kritis", "sub_element": "Memperoleh dan memproses informasi"},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wCreateP5.Code, wCreateP5.Body.String()))
	var p5CreateResp struct {
		Data p5ProjectResponse `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wCreateP5.Body.Bytes(), &p5CreateResp)))
	projectID := p5CreateResp.Data.ID
	assert.Len(t, p5CreateResp.Data.Dimensions, 2)

	// Invalid P5 rating -> 422
	wBadRating := env.doJSON(http.MethodPut, "/api/v1/reports/p5-projects/"+projectID+"/assessments/bulk", waliTok, map[string]any{
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"],
			"dimension_ratings": []map[string]any{
				{"code": "D1", "dimension": "Gotong Royong", "rating": "INVALID_RATING"},
			},
		}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadRating.Code)

	// Valid P5 rating -> 200
	wGoodRating := env.doJSON(http.MethodPut, "/api/v1/reports/p5-projects/"+projectID+"/assessments/bulk", waliTok, map[string]any{
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"],
			"dimension_ratings": []map[string]any{
				{"code": "D1", "dimension": "Gotong Royong", "sub_element": "Kolaborasi", "rating": "BSH"},
				{"code": "D2", "dimension": "Bernalar Kritis", "sub_element": "Memperoleh dan memproses informasi", "rating": "SAB"},
			},
			"process_notes": "Aktif berdiskusi dan memimpin kelompok kompos.",
		}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wGoodRating.Code, wGoodRating.Body.String()))

	// 3. Extracurriculars validation & bulk upsert
	wBadEkskul := env.doJSON(http.MethodPut, "/api/v1/reports/extracurriculars/bulk", waliTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"], "activity_name": "Pramuka", "predicate": "Mantap",
		}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wBadEkskul.Code)

	wGoodEkskul := env.doJSON(http.MethodPut, "/api/v1/reports/extracurriculars/bulk", waliTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"],
			"activities": []map[string]any{
				{"activity_name": "Pramuka", "predicate": "Sangat Baik", "description": "Disiplin dan aktif dalam kegiatan kepramukaan."},
				{"activity_name": "Futsal", "predicate": "Baik", "description": "Menunjukkan sportivitas tinggi saat latihan."},
			},
		}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wGoodEkskul.Code, wGoodEkskul.Body.String()))

	// 4. Promotion terminal grade validation rules:
	// Grade 9 (terminal): rejects naik_kelas & tinggal_kelas -> 422; accepts lulus -> 200
	wG9Bad := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", waliTok, map[string]any{
		"class_id": class9ID, "academic_year": "2026/2027", "semester": 2,
		"items": []map[string]any{{"student_id": st9ID, "decision": "naik_kelas"}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wG9Bad.Code)

	wG9OK := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", waliTok, map[string]any{
		"class_id": class9ID, "academic_year": "2026/2027", "semester": 2,
		"items": []map[string]any{{"student_id": st9ID, "decision": "lulus", "decision_note": "Lulus dengan prestasi baik"}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wG9OK.Code, wG9OK.Body.String()))

	// Grade 8 (non-terminal): rejects lulus & tidak_lulus -> 422; accepts naik_kelas -> 200 (target_grade_level auto=9)
	wG8Bad := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", waliTok, map[string]any{
		"class_id": class8ID, "academic_year": "2026/2027", "semester": 2,
		"items": []map[string]any{{"student_id": st8ID, "decision": "lulus"}},
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wG8Bad.Code)

	wG8OK := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", waliTok, map[string]any{
		"class_id": class8ID, "academic_year": "2026/2027", "semester": 2,
		"items": []map[string]any{{"student_id": st8ID, "decision": "naik_kelas"}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wG8OK.Code, wG8OK.Body.String()))
	var promoResp struct {
		Data []models.StudentPromotionDecision `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wG8OK.Body.Bytes(), &promoResp)))
	mustAssert(t, assert.Len(t, promoResp.Data, 1))
	mustAssert(t, assert.NotNil(t, promoResp.Data[0].TargetGradeLevel))
	assert.Equal(t, int16(9), *promoResp.Data[0].TargetGradeLevel)

	// Also verify grade 6 and 12 model helpers directly
	assert.True(t, models.IsPromotionDecisionAllowedForGrade(6, models.PromotionLulus))
	assert.False(t, models.IsPromotionDecisionAllowedForGrade(6, models.PromotionNaikKelas))
	assert.True(t, models.IsPromotionDecisionAllowedForGrade(12, models.PromotionTidakLulus))
	assert.False(t, models.IsPromotionDecisionAllowedForGrade(12, models.PromotionTinggalKelas))

	// 5. Finalize studentA1 -> ALL mutations (P5 project, P5 assessments, Ekskul, Promotion) MUST return HTTP 423 Locked!
	seedFinalizedReportCard(env, env.IDs["schoolA"], env.IDs["studentA1"], "2026/2027", 1)

	wLockP5Create := env.doJSON(http.MethodPost, "/api/v1/reports/p5-projects", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"theme": "Kearifan Lokal", "title": "Batik Sekolah",
		"dimensions": []map[string]any{{"dimension": "Kreatif"}},
	})
	assert.Equal(t, http.StatusLocked, wLockP5Create.Code)

	wLockP5Update := env.doJSON(http.MethodPut, "/api/v1/reports/p5-projects/"+projectID, adminTok, map[string]any{
		"title": "Diubah Setelah Final",
	})
	assert.Equal(t, http.StatusLocked, wLockP5Update.Code)

	wLockP5Delete := env.doJSON(http.MethodDelete, "/api/v1/reports/p5-projects/"+projectID, adminTok, nil)
	assert.Equal(t, http.StatusLocked, wLockP5Delete.Code)

	wLockP5Assess := env.doJSON(http.MethodPut, "/api/v1/reports/p5-projects/"+projectID+"/assessments/bulk", adminTok, map[string]any{
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"],
			"dimension_ratings": []map[string]any{
				{"code": "D1", "dimension": "Gotong Royong", "rating": "SAB"},
			},
		}},
	})
	assert.Equal(t, http.StatusLocked, wLockP5Assess.Code)

	wLockEkskul := env.doJSON(http.MethodPut, "/api/v1/reports/extracurriculars/bulk", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"], "activity_name": "PMR", "predicate": "Baik",
		}},
	})
	assert.Equal(t, http.StatusLocked, wLockEkskul.Code)

	wLockPromo := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"items": []map[string]any{{"student_id": env.IDs["studentA1"], "decision": "naik_kelas"}},
	})
	assert.Equal(t, http.StatusLocked, wLockPromo.Code)
}

func TestFase3_ERaportV2_ChecklistFinalizeUnlockAndImmutableSnapshotV2(t *testing.T) {
	env := setupFase2TestEnv(t)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, env.IDs["schoolA"])
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, env.IDs["schoolB"])
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, env.IDs["schoolA"])
	siswa1Tok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, env.IDs["schoolA"])
	parent1Tok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, env.IDs["schoolA"])

	// 1. Before school profile is complete & grades exist -> checklist incomplete, finalize -> 422
	wChk1 := env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/checklist?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wChk1.Code, wChk1.Body.String()))
	var chkResp struct {
		Data reportChecklistResult `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wChk1.Body.Bytes(), &chkResp)))
	assert.False(t, chkResp.Data.SchoolComplete)
	assert.Equal(t, 2, chkResp.Data.Total)
	assert.Equal(t, 0, chkResp.Data.ReadyCount)

	wFinFail := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil)
	assert.Equal(t, http.StatusUnprocessableEntity, wFinFail.Code)

	// 2. Complete school profile, seed grades for studentA1 (both mapel) and studentA2 (only Math -> missing IPA)
	seedCompleteKurmerSchoolProfile(env, env.IDs["schoolA"])
	sfgMath1ID := seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taMath"], env.IDs["classA"], env.IDs["subjMath"], env.IDs["studentA1"], "2026/2027", 1, 88, "Ananda menunjukkan penguasaan sangat baik pada materi aljabar dan bilangan bulat.")
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taIPA"], env.IDs["classA"], env.IDs["subjIPA"], env.IDs["studentA1"], "2026/2027", 1, 91, "Ananda mampu menjelaskan sistem organ dan perubahan zat dengan sangat baik.")
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taMath"], env.IDs["classA"], env.IDs["subjMath"], env.IDs["studentA2"], "2026/2027", 1, 82, "Ananda memahami konsep persamaan linear dengan baik.")
	// Deliberately omit IPA description for studentA2 -> still incomplete!
	seedSubjectFinalGrade(env, env.IDs["schoolA"], env.IDs["taIPA"], env.IDs["classA"], env.IDs["subjIPA"], env.IDs["studentA2"], "2026/2027", 1, 79, "")

	seedTermAttendanceAndNote(env, env.IDs["schoolA"], env.IDs["studentA1"], "2026/2027", 1, 1, 0, 0, "Pertahankan semangat belajar dan kedisiplinan di kelas.")
	seedTermAttendanceAndNote(env, env.IDs["schoolA"], env.IDs["studentA2"], "2026/2027", 1, 0, 1, 0, "Terus tingkatkan ketelitian saat mengerjakan latihan.")

	// Also add Ekskul & P5 project to verify snapshot captures them!
	wP5 := env.doJSON(http.MethodPost, "/api/v1/reports/p5-projects", waliTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"theme": "Bhineka Tunggal Ika", "title": "Festival Budaya Nusantara",
		"dimensions": []map[string]any{{"code": "D1", "dimension": "Berkebinekaan Global", "sub_element": "Mengenal budaya"}},
	})
	mustAssert(t, assert.Equal(t, http.StatusCreated, wP5.Code, wP5.Body.String()))
	var p5Resp struct {
		Data p5ProjectResponse `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wP5.Body.Bytes(), &p5Resp)))

	wEkskul := env.doJSON(http.MethodPut, "/api/v1/reports/extracurriculars/bulk", waliTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
		"items": []map[string]any{{
			"student_id": env.IDs["studentA1"], "activity_name": "Pramuka", "predicate": "Sangat Baik", "description": "Aktif dalam kegiatan regu.",
		}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wEkskul.Code))

	// Checklist must report studentA1 missing P5 and studentA2 missing IPA + P5
	wChk2 := env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/checklist?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wChk2.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wChk2.Body.Bytes(), &chkResp)))
	assert.True(t, chkResp.Data.SchoolComplete)
	assert.Equal(t, 0, chkResp.Data.ReadyCount)
	byStudent := map[string]reportChecklistStudent{}
	for _, st := range chkResp.Data.Students {
		byStudent[st.StudentID] = st
	}
	assert.True(t, byStudent[env.IDs["studentA1"]].Checks["intrakurikuler"])
	assert.False(t, byStudent[env.IDs["studentA1"]].Checks["p5"])
	assert.Contains(t, byStudent[env.IDs["studentA1"]].MissingP5Projects, "Festival Budaya Nusantara")
	assert.False(t, byStudent[env.IDs["studentA2"]].Checks["intrakurikuler"])
	assert.Contains(t, byStudent[env.IDs["studentA2"]].MissingSubjects, "Ilmu Pengetahuan Alam")

	// Fill missing IPA description for studentA2 + P5 assessments for both students
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["subject_final_grades"] {
		if valStr(row["student_id"]) == env.IDs["studentA2"] && valStr(row["subject_id"]) == env.IDs["subjIPA"] {
			row["final_description"] = "Ananda menunjukkan pemahaman baik pada materi klasifikasi makhluk hidup."
		}
	}
	env.Store.mu.Unlock()

	wP5Ass := env.doJSON(http.MethodPut, "/api/v1/reports/p5-projects/"+p5Resp.Data.ID+"/assessments/bulk", waliTok, map[string]any{
		"items": []map[string]any{
			{
				"student_id": env.IDs["studentA1"],
				"dimension_ratings": []map[string]any{
					{"code": "D1", "dimension": "Berkebinekaan Global", "sub_element": "Mengenal budaya", "rating": "SAB"},
				},
				"process_notes": "Menampilkan tarian daerah dengan percaya diri.",
			},
			{
				"student_id": env.IDs["studentA2"],
				"dimension_ratings": []map[string]any{
					{"code": "D1", "dimension": "Berkebinekaan Global", "sub_element": "Mengenal budaya", "rating": "BSH"},
				},
			},
		},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wP5Ass.Code, wP5Ass.Body.String()))

	// 3. Role boundaries on finalize:
	// - guru_mapel -> 403
	// - wali_kelas on non-homeroom classA2 -> 403
	// - wali_kelas on own homeroom classA -> 200 OK (snapshot_version: 2)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", guruTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA2"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil).Code)

	wFinOK := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wFinOK.Code, wFinOK.Body.String()))
	var finResp struct {
		Data struct {
			FinalizedCount  int `json:"finalized_count"`
			SnapshotVersion int `json:"snapshot_version"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wFinOK.Body.Bytes(), &finResp)))
	assert.Equal(t, 2, finResp.Data.FinalizedCount)
	assert.Equal(t, 2, finResp.Data.SnapshotVersion)

	// 4. Tamper-resistance & ZERO live-DB leakage check:
	// Mutate live subject_final_grades, schools, and report_notes directly in DB!
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["subject_final_grades"] {
		if valStr(row["id"]) == sfgMath1ID {
			row["final_score_rounded"] = int64(42)
			row["final_description"] = "MUTATED_LIVE_DESCRIPTION_SHOULD_NOT_APPEAR"
		}
	}
	for _, row := range env.Store.tables["schools"] {
		if valStr(row["id"]) == env.IDs["schoolA"] {
			row["principal_name"] = "MUTATED_KEPSEK_LIVE"
			row["report_watermark_enabled"] = true
		}
	}
	for _, row := range env.Store.tables["report_notes"] {
		if valStr(row["student_id"]) == env.IDs["studentA1"] {
			row["homeroom_comment"] = "MUTATED_HOMEROOM_NOTE_LIVE"
		}
	}
	env.Store.mu.Unlock()

	// 4a. GET /snapshot returns strictly frozen data + verified SHA-256 hash
	wSnap := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSnap.Code, wSnap.Body.String()))
	var snapResp struct {
		Data struct {
			Status           string                 `json:"status"`
			SnapshotVersion  int                    `json:"snapshot_version"`
			SnapshotHash     string                 `json:"snapshot_hash"`
			SnapshotVerified bool                   `json:"snapshot_verified"`
			Report           KurmerReportSnapshotV2 `json:"report"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSnap.Body.Bytes(), &snapResp)))
	assert.Equal(t, "finalized", snapResp.Data.Status)
	assert.Equal(t, 2, snapResp.Data.SnapshotVersion)
	assert.Len(t, snapResp.Data.SnapshotHash, 64)
	assert.True(t, snapResp.Data.SnapshotVerified)
	assert.Equal(t, "Drs. H. Ahmad Susanto, M.Pd", snapResp.Data.Report.School.PrincipalName)
	assert.False(t, snapResp.Data.Report.School.ReportWatermarkEnabled)
	assert.Equal(t, "Pertahankan semangat belajar dan kedisiplinan di kelas.", snapResp.Data.Report.HomeroomNote)
	assert.Len(t, snapResp.Data.Report.P5Projects, 1)
	assert.Len(t, snapResp.Data.Report.Extracurriculars, 1)
	foundMath := false
	for _, row := range snapResp.Data.Report.SubjectsFlat {
		if row.SubjectID == env.IDs["subjMath"] {
			foundMath = true
			assert.Equal(t, 88, row.FinalScoreRounded)
			assert.Contains(t, row.FinalDescription, "aljabar")
			assert.NotContains(t, row.FinalDescription, "MUTATED")
		}
	}
	assert.True(t, foundMath)

	// 4b. HTML preview A4 & F4: frozen data, conditional NIP (Principal NIP shown, empty Wali NIP hidden, never "NIP. -")
	wHTMLA4 := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1&paper=a4", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wHTMLA4.Code))
	htmlA4 := wHTMLA4.Body.String()
	assert.Contains(t, htmlA4, "@page { size: A4 portrait;")
	assert.Contains(t, htmlA4, "width: 210mm;")
	assert.Contains(t, htmlA4, "NIP. 197001011998021001")
	assert.Equal(t, 1, strings.Count(htmlA4, "NIP."), "empty homeroom NIP must NOT render any NIP line")
	assert.NotContains(t, htmlA4, "NIP. -")
	assert.NotContains(t, htmlA4, "MUTATED_LIVE_DESCRIPTION")
	assert.NotContains(t, htmlA4, "MUTATED_KEPSEK_LIVE")
	assert.Contains(t, htmlA4, "Festival Budaya Nusantara")
	assert.Contains(t, htmlA4, "Pramuka")

	wHTMLF4 := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1&paper=f4", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wHTMLF4.Code))
	htmlF4 := wHTMLF4.Body.String()
	assert.Contains(t, htmlF4, "@page { size: 215mm 330mm;")
	assert.Contains(t, htmlF4, "width: 215mm;")

	// Invalid paper parameter -> 400
	wBadPaper := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1&paper=letter", waliTok, nil)
	assert.Equal(t, http.StatusBadRequest, wBadPaper.Code)

	// 4c. PDF A4 & F4 + Class batch PDF
	wPDFA4 := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/pdf?academic_year=2026/2027&semester=1&paper=a4", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wPDFA4.Code))
	assert.Equal(t, "application/pdf", wPDFA4.Header().Get("Content-Type"))
	assert.True(t, bytes.HasPrefix(wPDFA4.Body.Bytes(), []byte("%PDF-")))
	assert.Contains(t, wPDFA4.Body.String(), "595.28 841.89") // A4 page dimensions in pt

	wPDFF4 := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/pdf?academic_year=2026/2027&semester=1&paper=f4", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wPDFF4.Code))
	assert.True(t, bytes.HasPrefix(wPDFF4.Body.Bytes(), []byte("%PDF-")))
	assert.Contains(t, wPDFF4.Body.String(), "609.45 935.43") // F4 215x330mm in pt

	wClassPDF := env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/pdf?academic_year=2026/2027&semester=1&paper=f4", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wClassPDF.Code))
	assert.True(t, bytes.HasPrefix(wClassPDF.Body.Bytes(), []byte("%PDF-")))

	// Also verify uncompressed PDF text contains frozen score & conditional NIP without "NIP. -"
	uncompPDF := newReportFpdf(ReportPaperF4)
	uncompPDF.SetCompression(false)
	renderKurmerV2PDF(uncompPDF, snapResp.Data.Report, ReportPaperF4)
	var uncompBuf bytes.Buffer
	mustAssert(t, assert.NoError(t, uncompPDF.Output(&uncompBuf)))
	pdfText := uncompBuf.String()
	assert.Contains(t, pdfText, "NIP. 197001011998021001")
	assert.Equal(t, 1, strings.Count(pdfText, "NIP."), "PDF must omit empty homeroom NIP")
	assert.NotContains(t, pdfText, "NIP. -")
	assert.Contains(t, pdfText, "Festival Budaya Nusantara")

	// 5. IDOR & cbt_exam token isolation checks
	// siswaA1 -> own snapshot 200, peer studentA2 -> 404, cross-school studentB1 -> 404
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", siswa1Tok, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/snapshot?academic_year=2026/2027&semester=1", siswa1Tok, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentB1"]+"/snapshot?academic_year=2026/2027&semester=1", siswa1Tok, nil).Code)

	// parentA1 -> linked studentA1 200, unlinked studentA2 -> 404, cross-school studentB1 -> 404
	assert.Equal(t, http.StatusOK, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", parent1Tok, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/snapshot?academic_year=2026/2027&semester=1", parent1Tok, nil).Code)
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentB1"]+"/snapshot?academic_year=2026/2027&semester=1", parent1Tok, nil).Code)

	// adminB cross-school -> 404/400
	assert.Equal(t, http.StatusNotFound, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", adminBTok, nil).Code)

	// cbt_exam scoped token -> 403 Forbidden on report snapshot/preview/p5
	sidA := env.IDs["schoolA"]
	cbtSessID := uuid.NewString()
	cbtTokenID := uuid.NewString()
	examID := uuid.NewString()
	now := time.Now().UTC()
	env.Store.seedRow("student_access_sessions", map[string]driver.Value{
		"id": cbtSessID, "school_id": sidA, "class_id": env.IDs["classA"], "teaching_assignment_id": env.IDs["taMath"],
		"session_type": models.SessionTypeCBTExam, "target_entity_type": models.SessionTypeCBTExam, "target_entity_id": examID,
		"status": models.StudentSessionStatusActive, "starts_at": now.Add(-5 * time.Minute), "expires_at": now.Add(30 * time.Minute),
	})
	env.Store.seedRow("student_session_tokens", map[string]driver.Value{
		"id": cbtTokenID, "school_id": sidA, "session_id": cbtSessID, "student_id": env.IDs["studentA1"],
		"token_hash": "hash-cbt-eraport-test", "token_hint": "TEST", "max_uses": int64(1), "use_count": int64(1),
		"expires_at": now.Add(30 * time.Minute),
	})
	cbtTok, err := auth.GenerateStudentSessionToken(
		env.IDs["studentA1"],
		cbtSessID,
		cbtTokenID,
		models.SessionTypeCBTExam,
		&sidA,
		now.Add(30*time.Minute),
		models.SessionTypeCBTExam,
		examID,
	)
	mustAssert(t, assert.NoError(t, err))
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=1", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/preview?academic_year=2026/2027&semester=1", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/p5-projects?class_id="+env.IDs["classA"]+"&academic_year=2026/2027&semester=1", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/extracurriculars?class_id="+env.IDs["classA"]+"&academic_year=2026/2027&semester=1", cbtTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/promotions?class_id="+env.IDs["classA"]+"&academic_year=2026/2027&semester=1", cbtTok, nil).Code)

	// 6. Unlock rules:
	// - wali_kelas -> 403 Forbidden
	// - admin with empty/whitespace reason -> 422 Unprocessable Entity
	// - admin with valid reason -> 200 OK + audit_log recorded
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodPost, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/unlock-finalized?academic_year=2026/2027&semester=1", waliTok, map[string]any{"reason": "Perbaikan nilai"}).Code)
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/unlock-finalized?academic_year=2026/2027&semester=1", adminTok, map[string]any{"reason": "   "}).Code)

	wUnlock := env.doJSON(http.MethodPost, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/unlock-finalized?academic_year=2026/2027&semester=1", adminTok, map[string]any{"reason": "Koreksi deskripsi Matematika atas persetujuan Kepala Sekolah"})
	mustAssert(t, assert.Equal(t, http.StatusOK, wUnlock.Code, wUnlock.Body.String()))

	foundUnlockAudit := false
	for _, row := range env.Store.rows("audit_logs") {
		if valStr(row["action"]) == "report_unlocked" && valStr(row["student_id"]) == env.IDs["studentA1"] {
			foundUnlockAudit = true
			assert.Contains(t, valStr(row["reason"]), "Koreksi deskripsi Matematika")
		}
	}
	assert.True(t, foundUnlockAudit, "unlock must write append-only audit_logs entry with reason")

	// 7. Tampering with frozen snapshot JSON bytes causes snapshot_verified=false
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["report_cards"] {
		if valStr(row["student_id"]) == env.IDs["studentA2"] {
			raw := row["snapshot"].([]byte)
			tampered := bytes.Replace(raw, []byte(`"status":"finalized"`), []byte(`"status":"finalized" `), 1)
			row["snapshot"] = tampered
			assert.NotEqual(t, valStr(row["snapshot_hash"]), fmt.Sprintf("%x", sha256.Sum256(tampered)))
		}
	}
	env.Store.mu.Unlock()

	wTamper := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA2"]+"/snapshot?academic_year=2026/2027&semester=1", adminTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wTamper.Code))
	mustAssert(t, assert.NoError(t, json.Unmarshal(wTamper.Body.Bytes(), &snapResp)))
	assert.False(t, snapResp.Data.SnapshotVerified, "tampered snapshot bytes MUST fail SHA-256 verification")
}

func TestFase3_ERaportV2_Semester2ChecklistRequiresPromotionDecision(t *testing.T) {
	env := setupFase2TestEnv(t)
	seedCompleteKurmerSchoolProfile(env, env.IDs["schoolA"])
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, env.IDs["schoolA"])

	// Seed Semester 2 + enrollments + TAs + grades + attendance + note for classA (grade 7)
	sem2ID := uuid.NewString()
	env.Store.seedRow("semesters", map[string]driver.Value{
		"id": sem2ID, "school_id": env.IDs["schoolA"], "academic_year_id": env.IDs["ayA"], "name": "Genap", "order_no": int64(2), "is_active": true,
	})
	taMath2 := uuid.NewString()
	env.Store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": taMath2, "school_id": env.IDs["schoolA"], "academic_year_id": env.IDs["ayA"], "semester_id": sem2ID,
		"class_id": env.IDs["classA"], "subject_id": env.IDs["subjMath"], "teacher_id": env.IDs["guruMathA"], "is_active": true,
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": env.IDs["schoolA"], "student_id": env.IDs["studentA1"], "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(2), "is_active": true,
	})
	seedSubjectFinalGrade(env, env.IDs["schoolA"], taMath2, env.IDs["classA"], env.IDs["subjMath"], env.IDs["studentA1"], "2026/2027", 2, 90, "Menguasai seluruh capaian pembelajaran semester genap.")
	seedTermAttendanceAndNote(env, env.IDs["schoolA"], env.IDs["studentA1"], "2026/2027", 2, 0, 0, 0, "Sangat baik dan siap melanjutkan ke kelas VIII.")

	// Without promotion decision -> checklist reports promotion_decision=false, finalize -> 422
	wChkBefore := env.doJSON(http.MethodGet, "/api/v1/reports/classes/"+env.IDs["classA"]+"/checklist?academic_year=2026/2027&semester=2", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wChkBefore.Code, wChkBefore.Body.String()))
	var chkResp struct {
		Data reportChecklistResult `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wChkBefore.Body.Bytes(), &chkResp)))
	assert.Equal(t, 1, chkResp.Data.Total)
	assert.Equal(t, 0, chkResp.Data.ReadyCount)
	assert.False(t, chkResp.Data.Students[0].Checks["promotion_decision"])
	assert.Contains(t, chkResp.Data.Students[0].Missing, "Keputusan Kenaikan Kelas")
	assert.Equal(t, http.StatusUnprocessableEntity, env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=2", waliTok, nil).Code)

	// Record valid promotion decision -> checklist ready, finalize -> 200, snapshot includes promotion_decision!
	wPromo := env.doJSON(http.MethodPut, "/api/v1/reports/promotions/bulk", waliTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 2,
		"items": []map[string]any{{
			"student_id":    env.IDs["studentA1"],
			"decision":      "naik_kelas",
			"decision_note": "Naik ke kelas VIII dengan nilai sangat baik.",
		}},
	})
	mustAssert(t, assert.Equal(t, http.StatusOK, wPromo.Code, wPromo.Body.String()))

	wFin := env.doJSON(http.MethodPost, "/api/v1/reports/classes/"+env.IDs["classA"]+"/finalize-ready?academic_year=2026/2027&semester=2", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wFin.Code, wFin.Body.String()))

	wSnap := env.doJSON(http.MethodGet, "/api/v1/reports/students/"+env.IDs["studentA1"]+"/snapshot?academic_year=2026/2027&semester=2", waliTok, nil)
	mustAssert(t, assert.Equal(t, http.StatusOK, wSnap.Code))
	var snapResp struct {
		Data struct {
			Report KurmerReportSnapshotV2 `json:"report"`
		} `json:"data"`
	}
	mustAssert(t, assert.NoError(t, json.Unmarshal(wSnap.Body.Bytes(), &snapResp)))
	mustAssert(t, assert.NotNil(t, snapResp.Data.Report.PromotionDecision))
	assert.Equal(t, models.PromotionNaikKelas, snapResp.Data.Report.PromotionDecision.Decision)
	assert.Equal(t, "Naik ke Kelas VIII (8)", snapResp.Data.Report.PromotionDecision.DecisionLabel)

	// Verify PDF pagination helper renders cleanly with long multi-subject content without splitting rows or signature block
	var longSubjects []KurmerSnapshotSubjectRow
	for i := 1; i <= 14; i++ {
		longSubjects = append(longSubjects, KurmerSnapshotSubjectRow{
			No:                i,
			SubjectName:       fmt.Sprintf("Mata Pelajaran %d", i),
			SubjectGroup:      models.SubjectGroupWajib,
			FinalScoreRounded: 85 + (i % 10),
			FinalDescription:  strings.Repeat("Ananda menunjukkan penguasaan kompetensi yang sangat baik pada seluruh tujuan pembelajaran semester ini. ", 3),
		})
	}
	snapResp.Data.Report.Intrakurikuler = []KurmerSnapshotSubjectGroup{{
		GroupKey:   models.SubjectGroupWajib,
		GroupLabel: "Kelompok Mata Pelajaran Wajib",
		Subjects:   longSubjects,
	}}
	pdf := newReportFpdf(ReportPaperA4)
	renderKurmerV2PDF(pdf, snapResp.Data.Report, ReportPaperA4)
	assert.GreaterOrEqual(t, pdf.PageCount(), 2, "14 long subjects must cleanly paginate onto multiple pages")
	var outBuf bytes.Buffer
	assert.NoError(t, pdf.Output(&outBuf))
	assert.True(t, bytes.HasPrefix(outBuf.Bytes(), []byte("%PDF-")))
	_ = gofpdf.PageSizeA4
}
