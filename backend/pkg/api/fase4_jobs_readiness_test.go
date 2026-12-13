package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/storage"

	"github.com/gin-gonic/gin"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
)

func seedCompleteKurmerClassA(t *testing.T, env *fase2TestEnv, academicYear string, semester int, finalize bool) (string, string) {
	t.Helper()
	sidA := env.IDs["schoolA"]
	now := time.Now().UTC()

	// Complete schoolA profile fields required for Kurmer + Profile Gate
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["schools"] {
		if valStr(row["id"]) == sidA {
			row["npsn"] = "20109988"
			row["address"] = "Jl. Pendidikan No. 1, Jakarta"
			row["principal_name"] = "Dr. H. Ahmad Kepala"
			row["report_date"] = "2026-12-20"
			row["report_place"] = "Jakarta"
			row["headmaster_sign"] = "data:image/png;base64,iVBORw0KGgo="
			row["school_stamp"] = "data:image/png;base64,iVBORw0KGgo="
		}
	}
	env.Store.mu.Unlock()

	students := []struct {
		id   string
		name string
		nis  string
		nisn string
	}{
		{env.IDs["studentA1"], "Andi Pratama", "26001", "0099001122"},
		{env.IDs["studentA2"], "Budi Santoso", "26002", "0099001123"},
	}

	rcIDs := make([]string, 0, 2)
	for idx, st := range students {
		scoreMath := 88 + idx*2
		scoreIPA := 84 + idx*3
		fMath := float64(scoreMath)
		fIPA := float64(scoreIPA)

		env.Store.seedRow("subject_final_grades", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
			"class_id": env.IDs["classA"], "subject_id": env.IDs["subjMath"], "student_id": st.id,
			"academic_year": academicYear, "semester": int64(semester),
			"final_score": fMath, "final_score_rounded": int64(scoreMath),
			"final_description": "Menunjukkan penguasaan yang sangat baik dalam aljabar dan aritmetika.",
			"computed_at":       now,
		})
		env.Store.seedRow("subject_final_grades", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "teaching_assignment_id": env.IDs["taIPA"],
			"class_id": env.IDs["classA"], "subject_id": env.IDs["subjIPA"], "student_id": st.id,
			"academic_year": academicYear, "semester": int64(semester),
			"final_score": fIPA, "final_score_rounded": int64(scoreIPA),
			"final_description": "Mampu menjelaskan sistem organ dan ekosistem dengan baik.",
			"computed_at":       now,
		})
		env.Store.seedRow("attendances", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "student_id": st.id,
			"academic_year": academicYear, "semester": int64(semester),
			"present_days": int64(90), "sick_days": int64(1), "permission_days": int64(1), "absent_days": int64(0),
		})
		env.Store.seedRow("report_notes", map[string]driver.Value{
			"id": uuid.NewString(), "school_id": sidA, "student_id": st.id,
			"academic_year": academicYear, "semester": int64(semester),
			"homeroom_comment": "Pertahankan semangat belajar dan kedisiplinan di kelas.",
		})

		if finalize {
			snap := KurmerReportSnapshotV2{
				SnapshotVersion: 2,
				Status:          string(models.ReportCardFinalized),
				AcademicYear:    academicYear,
				Semester:        semester,
				SemesterLabel:   kurmerSemesterLabel(semester),
				GeneratedAt:     now.Format(time.RFC3339),
				FinalizedAt:     now.Format(time.RFC3339),
				School: KurmerSnapshotSchool{
					ID:                  sidA,
					Name:                "SMP Negeri 1 Aksara",
					Jenjang:             "SMP",
					NPSN:                "20109988",
					Address:             "Jl. Pendidikan No. 1, Jakarta",
					ReportPlace:         "Jakarta",
					ReportDate:          "20 Desember 2026",
					PrincipalName:       "Dr. H. Ahmad Kepala",
					HomeroomTeacherName: "Wali Kelas 7A",
				},
				Student: KurmerSnapshotStudent{
					ID:         st.id,
					Name:       st.name,
					NIS:        st.nis,
					NISN:       st.nisn,
					ClassID:    env.IDs["classA"],
					ClassName:  "VII-A",
					GradeLevel: 7,
					Fase:       "D",
				},
				Intrakurikuler: []KurmerSnapshotSubjectGroup{
					{
						GroupKey:   "wajib",
						GroupLabel: "Kelompok Mata Pelajaran Wajib",
						Subjects: []KurmerSnapshotSubjectRow{
							{No: 1, SubjectID: env.IDs["subjMath"], Code: "MTK", SubjectName: "Matematika", SubjectGroup: "wajib", FinalScoreRounded: scoreMath, FinalDescription: "Sangat baik dalam aljabar."},
							{No: 2, SubjectID: env.IDs["subjIPA"], Code: "IPA", SubjectName: "Ilmu Pengetahuan Alam", SubjectGroup: "wajib", FinalScoreRounded: scoreIPA, FinalDescription: "Baik dalam ekosistem."},
						},
					},
				},
				Attendance:   KurmerSnapshotAttendance{SickDays: 1, PermissionDays: 1, AbsentDays: 0},
				HomeroomNote: "Pertahankan semangat belajar dan kedisiplinan di kelas.",
			}
			rawSnap, err := json.Marshal(snap)
			if !assert.NoError(t, err) {
				t.FailNow()
			}
			hash := fmt.Sprintf("%x", sha256.Sum256(rawSnap))
			rcID := uuid.NewString()
			rcIDs = append(rcIDs, rcID)
			env.Store.seedRow("report_cards", map[string]driver.Value{
				"id":               rcID,
				"school_id":        sidA,
				"student_id":       st.id,
				"academic_year":    academicYear,
				"semester":         int64(semester),
				"status":           string(models.ReportCardFinalized),
				"finalized_at":     now,
				"snapshot":         rawSnap,
				"snapshot_hash":    hash,
				"snapshot_version": int64(2),
			})
		}
	}
	if len(rcIDs) == 2 {
		return rcIDs[0], rcIDs[1]
	}
	return "", ""
}

func TestFase4_ReportZipExport_Worker_And_TamperDetection(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]
	rcID1, _ := seedCompleteKurmerClassA(t, env, "2026/2027", 1, true)

	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, sidA)
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, sidA)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, sidA)

	// 1. 422 when zero finalized report cards match scope/term
	wEmpty := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", adminTok, map[string]any{
		"scope":         "class",
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      2,
	})
	assert.Equal(t, http.StatusUnprocessableEntity, wEmpty.Code)

	// 2. wali_kelas blocked from scope=school (403) & non-homeroom classA2 (403)
	wWaliSchool := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", waliTok, map[string]any{
		"scope":         "school",
		"academic_year": "2026/2027",
		"semester":      1,
	})
	assert.Equal(t, http.StatusForbidden, wWaliSchool.Code)

	wWaliOther := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", waliTok, map[string]any{
		"scope":         "class",
		"class_id":      env.IDs["classA2"],
		"academic_year": "2026/2027",
		"semester":      1,
	})
	assert.Equal(t, http.StatusForbidden, wWaliOther.Code)

	// 3. guru_mapel blocked (403)
	wGuru := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", guruTok, map[string]any{
		"scope":         "class",
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      1,
	})
	assert.Equal(t, http.StatusForbidden, wGuru.Code)

	// 4. wali_kelas enqueues classA ZIP export -> 202 Accepted
	wEnqueue := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", waliTok, map[string]any{
		"scope":         "class",
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      1,
		"paper":         "a4",
	})
	if !assert.Equal(t, http.StatusAccepted, wEnqueue.Code, wEnqueue.Body.String()) {
		t.FailNow()
	}

	var enqueueResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wEnqueue.Body.Bytes(), &enqueueResp))
	jobID := enqueueResp.Data.ID
	assert.NotEmpty(t, jobID)
	assert.Equal(t, models.JobStatusQueued, enqueueResp.Data.Status)

	// 5. Run worker synchronously
	worker := NewBackgroundJobWorker(env.DB, nil, zap.NewNop())
	processed, err := worker.ProcessNextJob(context.Background())
	assert.NoError(t, err)
	assert.True(t, processed)

	// 6. Poll GET /api/v1/jobs/:id -> completed with download_url & presign_url
	wGet := env.doJSON(http.MethodGet, "/api/v1/jobs/"+jobID, waliTok, nil)
	assert.Equal(t, http.StatusOK, wGet.Code, wGet.Body.String())
	var jobResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &jobResp))
	assert.Equal(t, models.JobStatusCompleted, jobResp.Data.Status)
	assert.Equal(t, int16(100), jobResp.Data.Progress)
	assert.NotNil(t, jobResp.Data.ResultMediaID)
	assert.Contains(t, jobResp.Data.DownloadURL, "/api/v1/media/")
	assert.Contains(t, jobResp.Data.PresignURL, "/presign")

	// 7. Stream ZIP via /api/v1/media/:id/stream and verify 2 valid PDF entries
	wDL := env.doJSON(http.MethodGet, jobResp.Data.DownloadURL, waliTok, nil)
	assert.Equal(t, http.StatusOK, wDL.Code)
	assert.Contains(t, wDL.Header().Get("Content-Disposition"), "attachment")
	assert.Equal(t, "nosniff", wDL.Header().Get("X-Content-Type-Options"))

	zr, err := zip.NewReader(bytes.NewReader(wDL.Body.Bytes()), int64(wDL.Body.Len()))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	assert.Len(t, zr.File, 2)
	for _, f := range zr.File {
		assert.True(t, strings.HasSuffix(f.Name, ".pdf"), "entry=%s", f.Name)
		rc, openErr := f.Open()
		assert.NoError(t, openErr)
		pdfBytes, readErr := io.ReadAll(rc)
		_ = rc.Close()
		assert.NoError(t, readErr)
		assert.True(t, bytes.HasPrefix(pdfBytes, []byte("%PDF-")), "entry %s is not a valid PDF", f.Name)
	}

	// 8. Tamper studentA1 snapshot -> worker MUST fail with SHA-256 mismatch!
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["report_cards"] {
		if valStr(row["id"]) == rcID1 {
			row["snapshot"] = []byte(`{"tampered":true}`)
		}
	}
	env.Store.mu.Unlock()

	wTamperJob := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", adminTok, map[string]any{
		"scope":         "school",
		"academic_year": "2026/2027",
		"semester":      1,
	})
	assert.Equal(t, http.StatusAccepted, wTamperJob.Code)
	var tamperResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wTamperJob.Body.Bytes(), &tamperResp))

	err = worker.ProcessJobByID(context.Background(), tamperResp.Data.ID)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "SHA-256")

	wFailed := env.doJSON(http.MethodGet, "/api/v1/jobs/"+tamperResp.Data.ID, adminTok, nil)
	assert.Equal(t, http.StatusOK, wFailed.Code)
	var failedResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wFailed.Body.Bytes(), &failedResp))
	assert.Equal(t, models.JobStatusFailed, failedResp.Data.Status)
	assert.Nil(t, failedResp.Data.ResultMediaID)
	assert.Contains(t, failedResp.Data.ErrorMessage, "SHA-256")
}

func TestFase4_LegerExcelExport_Worker_And_FormulaSanitization(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]

	// Rename studentA1 to a formula-injection payload and add Semester 2 enrollment + promotion
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["students"] {
		if valStr(row["id"]) == env.IDs["studentA1"] {
			row["nama"] = "=CMD() Andi Injection"
		}
	}
	env.Store.mu.Unlock()

	sem2ID := uuid.NewString()
	env.Store.seedRow("semesters", map[string]driver.Value{
		"id": sem2ID, "school_id": sidA, "academic_year_id": env.IDs["ayA"], "name": "Genap", "order_no": int64(2), "is_active": false,
	})
	env.Store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": sem2ID,
		"class_id": env.IDs["classA"], "subject_id": env.IDs["subjMath"], "teacher_id": env.IDs["guruMathA"], "is_active": true,
	})
	env.Store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": sem2ID,
		"class_id": env.IDs["classA"], "subject_id": env.IDs["subjIPA"], "teacher_id": env.IDs["guruIPAA"], "is_active": true,
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA1"], "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(2), "is_active": true,
	})
	env.Store.seedRow("student_enrollments", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA2"], "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(2), "is_active": true,
	})
	seedCompleteKurmerClassA(t, env, "2026/2027", 2, false)
	env.Store.seedRow("student_promotion_decisions", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "student_id": env.IDs["studentA1"], "class_id": env.IDs["classA"],
		"academic_year": "2026/2027", "semester": int64(2), "decision": "naik_kelas", "target_grade_level": int64(8),
		"decided_at": time.Now().UTC(),
	})

	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, sidA)
	wEnq := env.doJSON(http.MethodPost, "/api/v1/jobs/gradebook/export-leger", waliTok, map[string]any{
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      2,
	})
	if !assert.Equal(t, http.StatusAccepted, wEnq.Code, wEnq.Body.String()) {
		t.FailNow()
	}
	var enqResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wEnq.Body.Bytes(), &enqResp))

	worker := NewBackgroundJobWorker(env.DB, nil, zap.NewNop())
	assert.NoError(t, worker.ProcessJobByID(context.Background(), enqResp.Data.ID))

	wGet := env.doJSON(http.MethodGet, "/api/v1/jobs/"+enqResp.Data.ID, waliTok, nil)
	assert.Equal(t, http.StatusOK, wGet.Code)
	var jobResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &jobResp))
	assert.Equal(t, models.JobStatusCompleted, jobResp.Data.Status)
	assert.NotEmpty(t, jobResp.Data.DownloadURL)

	wXLSX := env.doJSON(http.MethodGet, jobResp.Data.DownloadURL, waliTok, nil)
	assert.Equal(t, http.StatusOK, wXLSX.Code)
	assert.Contains(t, wXLSX.Header().Get("Content-Disposition"), "attachment")
	assert.Equal(t, "nosniff", wXLSX.Header().Get("X-Content-Type-Options"))

	zr, err := zip.NewReader(bytes.NewReader(wXLSX.Body.Bytes()), int64(wXLSX.Body.Len()))
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	var sheetXML string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			raw, _ := io.ReadAll(rc)
			_ = rc.Close()
			sheetXML = string(raw)
		}
	}
	assert.Contains(t, sheetXML, "'=CMD() Andi Injection")
	assert.Contains(t, sheetXML, "MTK - Matematika")
	assert.Contains(t, sheetXML, "IPA - Ilmu Pengetahuan Alam")
	assert.Contains(t, sheetXML, `<v>88</v>`)
	assert.Contains(t, sheetXML, `<v>84</v>`)
	assert.Contains(t, sheetXML, `<v>86.00</v>`)
	assert.Contains(t, sheetXML, "Keputusan Kenaikan / Kelulusan")
	assert.Contains(t, sheetXML, "Naik ke Kelas VIII (8)")
}

func TestFase4_BackgroundJob_And_Media_ACL_Matrix(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]
	sidB := env.IDs["schoolB"]
	seedCompleteKurmerClassA(t, env, "2026/2027", 1, true)

	adminATok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, sidA)
	kepsekATok := env.jwtFor(t, env.IDs["kepsekA"], "kepsek.a", auth.RoleKepsek, sidA)
	waliATok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, sidA)
	guruATok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, sidA)
	siswaATok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)
	parentATok := env.jwtFor(t, env.IDs["parentA1"], "ortu.a1", auth.RoleOrangTua, sidA)
	adminBTok := env.jwtFor(t, env.IDs["adminB"], "admin.b", auth.RoleAdmin, sidB)

	// waliA creates and completes a job
	wEnq := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", waliATok, map[string]any{
		"scope":         "class",
		"class_id":      env.IDs["classA"],
		"academic_year": "2026/2027",
		"semester":      1,
	})
	assert.Equal(t, http.StatusAccepted, wEnq.Code)
	var enqResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wEnq.Body.Bytes(), &enqResp))
	jobID := enqResp.Data.ID

	worker := NewBackgroundJobWorker(env.DB, nil, zap.NewNop())
	assert.NoError(t, worker.ProcessJobByID(context.Background(), jobID))

	wWaliGet := env.doJSON(http.MethodGet, "/api/v1/jobs/"+jobID, waliATok, nil)
	assert.Equal(t, http.StatusOK, wWaliGet.Code)
	var jobResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wWaliGet.Body.Bytes(), &jobResp))
	downloadURL := jobResp.Data.DownloadURL

	// ACL Matrix on GET /jobs/:id AND GET /media/:id/stream
	aclCases := []struct {
		name   string
		tok    string
		expect int
	}{
		{"creator waliA", waliATok, http.StatusOK},
		{"same-school adminA", adminATok, http.StatusOK},
		{"same-school kepsekA", kepsekATok, http.StatusOK},
		{"same-school other teacher guruMathA", guruATok, http.StatusNotFound},
		{"same-school siswa", siswaATok, http.StatusNotFound},
		{"same-school orang_tua", parentATok, http.StatusNotFound},
		{"cross-school adminB", adminBTok, http.StatusNotFound},
	}
	for _, tc := range aclCases {
		wJ := env.doJSON(http.MethodGet, "/api/v1/jobs/"+jobID, tc.tok, nil)
		assert.Equal(t, tc.expect, wJ.Code, "GET /jobs/:id for %s", tc.name)

		wM := env.doJSON(http.MethodGet, downloadURL, tc.tok, nil)
		assert.Equal(t, tc.expect, wM.Code, "GET /media/:id/stream for %s", tc.name)
	}

	// GET /jobs listing: guruMathA sees 0 jobs (did not create any); adminA sees 1 job
	wListGuru := env.doJSON(http.MethodGet, "/api/v1/jobs", guruATok, nil)
	assert.Equal(t, http.StatusOK, wListGuru.Code)
	var listGuru struct {
		Data []backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wListGuru.Body.Bytes(), &listGuru))
	assert.Len(t, listGuru.Data, 0)

	wListAdmin := env.doJSON(http.MethodGet, "/api/v1/jobs", adminATok, nil)
	assert.Equal(t, http.StatusOK, wListAdmin.Code)
	var listAdmin struct {
		Data []backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wListAdmin.Body.Bytes(), &listAdmin))
	assert.Len(t, listAdmin.Data, 1)

	// Direct /media/upload MUST reject system export scopes (report_export, leger_export)
	for _, forbiddenScope := range []string{models.MediaScopeReportExport, models.MediaScopeLegerExport} {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("scope", forbiddenScope)
		fw, _ := mw.CreateFormFile("file", "fake.pdf")
		_, _ = fw.Write(validTinyPDFBytes)
		_ = mw.Close()

		req := httptest.NewRequest(http.MethodPost, "/api/v1/media/upload", &body)
		req.Header.Set("X-API-Key", env.APIKey)
		req.Header.Set("Authorization", "Bearer "+adminATok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		wUp := httptest.NewRecorder()
		env.Router.ServeHTTP(wUp, req)
		assert.Equal(t, http.StatusBadRequest, wUp.Code, "direct upload must reject scope=%s", forbiddenScope)
	}

	// Stuck job recovery test + concurrency env clamp test
	now := time.Now().UTC()
	stuckRetryID := uuid.NewString()
	stuckFailID := uuid.NewString()
	env.Store.seedRow("background_jobs", map[string]driver.Value{
		"id": stuckRetryID, "school_id": sidA, "created_by_user_id": env.IDs["adminA"],
		"job_type": models.JobTypeLegerExcelExport, "status": models.JobStatusRunning,
		"progress": int64(40), "payload_json": `{}`, "attempts": int64(1), "max_attempts": int64(2),
		"started_at": now.Add(-20 * time.Minute),
	})
	env.Store.seedRow("background_jobs", map[string]driver.Value{
		"id": stuckFailID, "school_id": sidA, "created_by_user_id": env.IDs["adminA"],
		"job_type": models.JobTypeLegerExcelExport, "status": models.JobStatusRunning,
		"progress": int64(40), "payload_json": `{}`, "attempts": int64(2), "max_attempts": int64(2),
		"started_at": now.Add(-25 * time.Minute),
	})

	recovered, err := RecoverStuckJobs(context.Background(), env.DB, now)
	assert.NoError(t, err)
	assert.Equal(t, 2, recovered)

	var retryRow, failRow models.BackgroundJob
	assert.NoError(t, env.DB.Where("id = ?", stuckRetryID).First(&retryRow).Error())
	assert.NoError(t, env.DB.Where("id = ?", stuckFailID).First(&failRow).Error())
	assert.Equal(t, models.JobStatusQueued, retryRow.Status)
	assert.Equal(t, models.JobStatusFailed, failRow.Status)

	t.Setenv("JOB_WORKER_CONCURRENCY", "")
	assert.Equal(t, 2, WorkerConcurrencyFromEnv())
	t.Setenv("JOB_WORKER_CONCURRENCY", "0")
	assert.Equal(t, 1, WorkerConcurrencyFromEnv())
	t.Setenv("JOB_WORKER_CONCURRENCY", "99")
	assert.Equal(t, 4, WorkerConcurrencyFromEnv())
}

func TestFase4_ReleaseReadiness_FourGates(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]
	rcID1, _ := seedCompleteKurmerClassA(t, env, "2026/2027", 1, true)

	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, sidA)
	waliTok := env.jwtFor(t, env.IDs["waliA"], "wali.a", auth.RoleWaliKelas, sidA)
	guruTok := env.jwtFor(t, env.IDs["guruMathA"], "guru.math", auth.RoleGuruMapel, sidA)
	siswaTok := env.jwtFor(t, env.IDs["siswaA1U"], "siswa.a1", auth.RoleSiswa, sidA)

	// 1. All 4 gates PASS for classA (complete profile, 2/2 ready & finalized, valid hashes, clean CBT/storage/JWT)
	wPass := env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1&class_id="+env.IDs["classA"], adminTok, nil)
	if !assert.Equal(t, http.StatusOK, wPass.Code, wPass.Body.String()) {
		t.FailNow()
	}
	var passResp struct {
		Data releaseReadinessResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wPass.Body.Bytes(), &passResp))
	assert.True(t, passResp.Data.OverallReady)
	assert.True(t, passResp.Data.Gates.Profile.Passed)
	assert.True(t, passResp.Data.Gates.Coverage.Passed)
	assert.Equal(t, 2, passResp.Data.Gates.Coverage.TotalStudents)
	assert.Equal(t, 2, passResp.Data.Gates.Coverage.ReadyStudents)
	assert.Equal(t, 2, passResp.Data.Gates.Coverage.FinalizedStudents)
	assert.True(t, passResp.Data.Gates.Integrity.Passed)
	assert.Equal(t, 2, passResp.Data.Gates.Integrity.CheckedSnapshots)
	assert.True(t, passResp.Data.Gates.Security.Passed)

	// 2. RBAC checks: waliA allowed on own classA (200), forbidden on classA2 (403); guru_mapel & siswa forbidden (403)
	wWaliOK := env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1&class_id="+env.IDs["classA"], waliTok, nil)
	assert.Equal(t, http.StatusOK, wWaliOK.Code)
	wWaliNo := env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1&class_id="+env.IDs["classA2"], waliTok, nil)
	assert.Equal(t, http.StatusForbidden, wWaliNo.Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1", guruTok, nil).Code)
	assert.Equal(t, http.StatusForbidden, env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1", siswaTok, nil).Code)

	// 3. School-wide check fails Coverage Gate because classA2 (studentA3) is incomplete
	wSchool := env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1", adminTok, nil)
	assert.Equal(t, http.StatusOK, wSchool.Code)
	var schoolResp struct {
		Data releaseReadinessResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wSchool.Body.Bytes(), &schoolResp))
	assert.False(t, schoolResp.Data.OverallReady)
	assert.False(t, schoolResp.Data.Gates.Coverage.Passed)
	assert.Equal(t, 2, schoolResp.Data.Gates.Coverage.TotalClasses)
	assert.Equal(t, 3, schoolResp.Data.Gates.Coverage.TotalStudents)
	assert.Equal(t, 2, schoolResp.Data.Gates.Coverage.ReadyStudents)
	assert.Len(t, schoolResp.Data.Gates.Coverage.IncompleteClasses, 1)
	assert.Equal(t, env.IDs["classA2"], schoolResp.Data.Gates.Coverage.IncompleteClasses[0].ClassID)

	// 4. Tamper snapshot + seed invalid weight config + seed stuck expired CBT attempt -> Integrity & Security Gates FAIL!
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["report_cards"] {
		if valStr(row["id"]) == rcID1 {
			row["snapshot_hash"] = strings.Repeat("0", 64)
		}
	}
	env.Store.mu.Unlock()

	env.Store.seedRow("gradebook_weight_configs", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "academic_year_id": env.IDs["ayA"], "semester_id": env.IDs["semA"],
		"formatif_weight": int64(40), "sumatif_weight": int64(40), "sas_sat_weight": int64(40),
	})

	examID := uuid.NewString()
	now := time.Now().UTC()
	env.Store.seedRow("cbt_exams", map[string]driver.Value{
		"id": examID, "school_id": sidA, "teaching_assignment_id": env.IDs["taMath"],
		"title": "SAS Stuck Test", "assessment_category": "sas_sat", "duration_minutes": int64(60),
		"opens_at": now.Add(-2 * time.Hour), "closes_at": now.Add(1 * time.Hour), "grace_seconds": int64(15),
		"status": models.CBTExamStatusPublished,
	})
	env.Store.seedRow("cbt_attempts", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": sidA, "exam_id": examID, "student_id": env.IDs["studentA1"],
		"attempt_no": int64(1), "status": models.CBTAttemptStatusInProgress,
		"started_at": now.Add(-90 * time.Minute), "expires_at": now.Add(-10 * time.Minute),
	})

	wFail := env.doJSON(http.MethodGet, "/api/v1/reports/release-readiness?academic_year=2026/2027&semester=1&class_id="+env.IDs["classA"], adminTok, nil)
	assert.Equal(t, http.StatusOK, wFail.Code)
	var failResp struct {
		Data releaseReadinessResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wFail.Body.Bytes(), &failResp))
	assert.False(t, failResp.Data.OverallReady)
	assert.False(t, failResp.Data.Gates.Integrity.Passed)
	assert.Equal(t, 1, failResp.Data.Gates.Integrity.HashMismatches)
	assert.Equal(t, 1, failResp.Data.Gates.Integrity.InvalidWeightConfigs)
	assert.False(t, failResp.Data.Gates.Security.Passed)
	assert.Equal(t, 1, failResp.Data.Gates.Security.ActiveExpiredCBTAttemptsStuck)
}

func TestFase4_ExportJob_ActiveCapRateLimitAndExpiredCleanup(t *testing.T) {
	env := setupFase2TestEnv(t)
	sidA := env.IDs["schoolA"]
	seedCompleteKurmerClassA(t, env, "2026/2027", 1, true)
	adminTok := env.jwtFor(t, env.IDs["adminA"], "admin.a", auth.RoleAdmin, sidA)

	// 1. Enqueue 3 active export jobs (mix of report-zip and leger) -> all 3 succeed (202 Accepted)
	w1 := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", adminTok, map[string]any{
		"scope": "class", "class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusAccepted, w1.Code, w1.Body.String())

	w2 := env.doJSON(http.MethodPost, "/api/v1/jobs/gradebook/export-leger", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusAccepted, w2.Code, w2.Body.String())

	w3 := env.doJSON(http.MethodPost, "/api/v1/jobs/gradebook/export-leger", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusAccepted, w3.Code, w3.Body.String())

	// 2. 4th active export job for the same school -> 429 Too Many Requests on BOTH endpoints!
	w4Zip := env.doJSON(http.MethodPost, "/api/v1/jobs/reports/export-zip", adminTok, map[string]any{
		"scope": "class", "class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusTooManyRequests, w4Zip.Code, w4Zip.Body.String())
	assert.Contains(t, w4Zip.Body.String(), "terlalu banyak proses ekspor aktif untuk sekolah ini")

	w4Leger := env.doJSON(http.MethodPost, "/api/v1/jobs/gradebook/export-leger", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusTooManyRequests, w4Leger.Code, w4Leger.Body.String())
	assert.Contains(t, w4Leger.Body.String(), "terlalu banyak proses ekspor aktif untuk sekolah ini")

	// 3. Once one job completes, school can enqueue again (202 Accepted)
	var firstJobResp struct {
		Data backgroundJobResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w1.Body.Bytes(), &firstJobResp))
	env.Store.mu.Lock()
	for _, row := range env.Store.tables["background_jobs"] {
		if valStr(row["id"]) == firstJobResp.Data.ID {
			row["status"] = models.JobStatusCompleted
		}
	}
	env.Store.mu.Unlock()

	w5 := env.doJSON(http.MethodPost, "/api/v1/jobs/gradebook/export-leger", adminTok, map[string]any{
		"class_id": env.IDs["classA"], "academic_year": "2026/2027", "semester": 1,
	})
	assert.Equal(t, http.StatusAccepted, w5.Code, w5.Body.String())

	// 4. Verify ExportJobRateLimiter enforces 10 req/min/user ceiling
	rlStore := middleware.NewRateLimitStore(nil)
	rlRouter := gin.New()
	rlRouter.POST("/test-export", func(c *gin.Context) {
		c.Set("user_id", env.IDs["adminA"])
		c.Next()
	}, middleware.ExportJobRateLimiter(rlStore), func(c *gin.Context) {
		c.Status(http.StatusAccepted)
	})
	for i := 0; i < 10; i++ {
		req := httptest.NewRequest(http.MethodPost, "/test-export", nil)
		w := httptest.NewRecorder()
		rlRouter.ServeHTTP(w, req)
		assert.Equal(t, http.StatusAccepted, w.Code, "request %d should pass", i+1)
	}
	req11 := httptest.NewRequest(http.MethodPost, "/test-export", nil)
	w11 := httptest.NewRecorder()
	rlRouter.ServeHTTP(w11, req11)
	assert.Equal(t, http.StatusTooManyRequests, w11.Code, "11th request within 1m must be rate-limited")

	// 5. Verify cleanupExpiredExports deletes expired media_objects & storage files while keeping active exports
	tmpDir := t.TempDir()
	fsDrv := storage.NewFilesystem(tmpDir)
	now := time.Now().UTC()

	expiredMediaID := uuid.NewString()
	expiredKey := fmt.Sprintf("%s/%s/%s.zip", sidA, models.MediaScopeReportExport, expiredMediaID)
	assert.NoError(t, fsDrv.Put(context.Background(), expiredKey, bytes.NewReader([]byte("expired-zip")), 11, "application/zip"))

	freshMediaID := uuid.NewString()
	freshKey := fmt.Sprintf("%s/%s/%s.zip", sidA, models.MediaScopeReportExport, freshMediaID)
	assert.NoError(t, fsDrv.Put(context.Background(), freshKey, bytes.NewReader([]byte("fresh-zip")), 9, "application/zip"))

	expiredJobID := uuid.NewString()
	freshJobID := uuid.NewString()

	env.Store.seedRow("media_objects", map[string]driver.Value{
		"id": expiredMediaID, "school_id": sidA, "scope": models.MediaScopeReportExport,
		"owner_entity_type": "background_job", "owner_entity_id": expiredJobID,
		"storage_driver": "filesystem", "object_key": expiredKey, "original_name": "expired.zip",
		"mime_type": "application/zip", "size_bytes": int64(11), "sha256": strings.Repeat("a", 64),
	})
	env.Store.seedRow("media_objects", map[string]driver.Value{
		"id": freshMediaID, "school_id": sidA, "scope": models.MediaScopeReportExport,
		"owner_entity_type": "background_job", "owner_entity_id": freshJobID,
		"storage_driver": "filesystem", "object_key": freshKey, "original_name": "fresh.zip",
		"mime_type": "application/zip", "size_bytes": int64(9), "sha256": strings.Repeat("b", 64),
	})
	env.Store.seedRow("background_jobs", map[string]driver.Value{
		"id": expiredJobID, "school_id": sidA, "created_by_user_id": env.IDs["adminA"],
		"job_type": models.JobTypeReportZipExport, "status": models.JobStatusCompleted,
		"progress": int64(100), "payload_json": `{}`, "result_media_id": expiredMediaID,
		"expires_at": now.Add(-1 * time.Hour),
	})
	env.Store.seedRow("background_jobs", map[string]driver.Value{
		"id": freshJobID, "school_id": sidA, "created_by_user_id": env.IDs["adminA"],
		"job_type": models.JobTypeReportZipExport, "status": models.JobStatusCompleted,
		"progress": int64(100), "payload_json": `{}`, "result_media_id": freshMediaID,
		"expires_at": now.Add(12 * time.Hour),
	})

	worker := &BackgroundJobWorker{
		DB:         env.DB,
		Storage:    fsDrv,
		DriverName: "filesystem",
		Logger:     zap.NewNop(),
	}
	cleaned := worker.cleanupExpiredExports(context.Background(), now)
	assert.Equal(t, 1, cleaned)

	// Expired file & media_objects row removed, job.result_media_id cleared
	_, statExpiredErr := os.Stat(filepath.Join(tmpDir, filepath.FromSlash(expiredKey)))
	assert.True(t, os.IsNotExist(statExpiredErr), "expired storage file must be removed")
	var expiredMediaCheck models.MediaObject
	assert.Error(t, env.DB.Where("id = ?", expiredMediaID).First(&expiredMediaCheck).Error())
	var expiredJobAfter models.BackgroundJob
	assert.NoError(t, env.DB.Where("id = ?", expiredJobID).First(&expiredJobAfter).Error())
	assert.Nil(t, expiredJobAfter.ResultMediaID)

	// Fresh file & media_objects row preserved
	_, statFreshErr := os.Stat(filepath.Join(tmpDir, filepath.FromSlash(freshKey)))
	assert.NoError(t, statFreshErr, "non-expired storage file must remain")
	var freshMediaCheck models.MediaObject
	assert.NoError(t, env.DB.Where("id = ?", freshMediaID).First(&freshMediaCheck).Error())
}
