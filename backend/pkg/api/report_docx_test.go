package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"hash/crc32"
	"html/template"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	"github.com/stretchr/testify/assert"
	"go.uber.org/zap"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/models"
)

// valid 1x1 VP8 WebP image
const testWebPBase64 = "UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA="

func makeTestPNGRGB(t *testing.T, w, h int, c color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func makeTestJPEG(t *testing.T, w, h int, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func readDocxZipEntries(t *testing.T, docxBytes []byte) map[string][]byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		t.Fatalf("failed to open docx zip: %v", err)
	}
	entries := make(map[string][]byte, len(zr.File))
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("failed to open zip entry %s: %v", f.Name, err)
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("failed to read zip entry %s: %v", f.Name, err)
		}
		entries[f.Name] = data
	}
	return entries
}

func assertValidDocxXML(t *testing.T, entries map[string][]byte) {
	t.Helper()
	for name, content := range entries {
		if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
			var node interface{}
			if err := xml.Unmarshal(content, &node); err != nil {
				t.Fatalf("invalid XML in ZIP entry %s: %v", name, err)
			}
		}
	}
}

func TestRenderStudentReportDOCX_ValidPackageAndXMLEscaping(t *testing.T) {
	logoPNG := makeTestPNGRGB(t, 40, 40, color.NRGBA{R: 5, G: 150, B: 105, A: 255})
	logoDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG)

	view := reportView{
		ReportTitle:            "Laporan Capaian & Perkembangan <Anak>",
		SchoolName:             `TK "Ceria" & Mandiri`,
		SchoolLogo:             logoDataURL,
		ReportWatermarkEnabled: true,
		SchoolAddress:          "Jl. Melati No. 1 <Kendal>",
		SchoolNPSN:             "20358521",
		PrincipalName:          "Ibu Kepala, S.Pd",
		PrincipalNIP:           "197505052000032002",
		ParentName:             "Bapak & Ibu Wali",
		ReportPlace:            "Kendal",
		ReportDate:             "2026-12-19",
		StudentName:            "Aisyah <Putri> \"A&B\"\x00\x07\x1f",
		ClassName:              "Kelompok B1",
		Semester:               1,
		AcademicYear:           "2026/2027",
		HomeroomTeach:          "Ibu Guru, S.Pd",
		HomeroomTeachNIP:       "198001012010012001",
		SickDays:               1,
		PermissionDays:         2,
		AbsentDays:             0,
		HomeroomNote:           "Ananda rajin & ceria.\nTerus tingkatkan semangat belajar!",
		ParentReflectionText:   "",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen Nilai Agama & Budi Pekerti",
				Text:        "Paragraf pertama dengan <tag> & 'kutip'.\nParagraf kedua berlanjut dengan baik.",
			},
		},
		Groups: []ReportGroupData{
			{
				GroupName: "Muatan Lokal",
				Rows: []reportRow{
					{
						No:            1,
						ParentSubject: "Bahasa Arab",
						Subject:       "Mengenal huruf hijaiyah & angka 1-10",
						FinalScoreStr: "Sangat Baik",
						RowFormat:     "B",
						InputType:     "select",
						Options:       []string{"Cukup", "Baik", "Sangat Baik"},
						Category:      "local_content",
						NodeType:      "indicator",
					},
				},
			},
			{
				GroupName: "Penilaian Angka",
				Rows: []reportRow{
					{
						No:         1,
						Subject:    "Berhitung & Logika",
						FinalScore: 92.5,
						Predicate:  "A",
						Notes:      "Sangat baik <mantap>",
						RowFormat:  "number",
					},
				},
			},
		},
		HealthRows: []reportHealthRow{
			{No: 1, Label: "Status Gizi", Rating: 3},
			{No: 11, Label: "Berat Badan", IsMetric: true, ValueStr: "18 KG"},
		},
	}

	docxBytes, err := renderStudentReportDOCX(&view)
	if err != nil {
		t.Fatalf("renderStudentReportDOCX failed: %v", err)
	}
	if len(docxBytes) == 0 {
		t.Fatal("expected non-empty docx")
	}

	entries := readDocxZipEntries(t, docxBytes)
	for _, required := range []string{
		"[Content_Types].xml",
		"_rels/.rels",
		"word/document.xml",
		"word/_rels/document.xml.rels",
		"word/styles.xml",
		"word/header1.xml",
		"word/_rels/header1.xml.rels",
		"word/media/wm_logo.png",
	} {
		_, ok := entries[required]
		assert.True(t, ok, "missing required ZIP entry %s", required)
	}

	assertValidDocxXML(t, entries)

	docXML := string(entries["word/document.xml"])
	assert.Contains(t, docXML, `w:pgSz w:w="11906" w:h="16838"`)
	assert.Contains(t, docXML, `w:top="567" w:right="567" w:bottom="567" w:left="567"`)
	assert.Contains(t, docXML, `w:tblW w:w="10770" w:type="dxa"`)
	assert.Contains(t, docXML, `<w:headerReference w:type="default" r:id="rId2"/>`)
	assert.Contains(t, docXML, `I. NILAI PERELEMEN`)
	assert.Contains(t, docXML, `II. MUATAN LOKAL`)
	assert.Contains(t, docXML, `III. PENILAIAN ANGKA`)
	assert.Contains(t, docXML, `KESEHATAN FISIK`)
	assert.Contains(t, docXML, `CATATAN WALI KELAS`)
	assert.Contains(t, docXML, `REFLEKSI ORANG TUA`)
	assert.Contains(t, docXML, `NIP. 198001012010012001`)
	assert.Contains(t, docXML, `NIP. 197505052000032002`)
	assert.Contains(t, docXML, `Aisyah &lt;Putri&gt; &quot;A&amp;B&quot;`)
	assert.Contains(t, docXML, `Paragraf pertama dengan &lt;tag&gt; &amp; &apos;kutip&apos;.`)
	assert.Contains(t, docXML, `<w:ind w:firstLine="420"/>`)
	assert.Contains(t, docXML, `19 Desember 2026`)
	assert.NotContains(t, docXML, "\x00")
	assert.NotContains(t, docXML, "\x07")
	assert.NotContains(t, docXML, "\x1f")

	hdrXML := string(entries["word/header1.xml"])
	assert.Contains(t, hdrXML, `behindDoc="1"`)
	assert.Contains(t, hdrXML, `<wp:positionH relativeFrom="page"><wp:align>center</wp:align></wp:positionH>`)
	assert.Contains(t, hdrXML, `<wp:positionV relativeFrom="page"><wp:align>center</wp:align></wp:positionV>`)
	assert.Contains(t, hdrXML, `<wp:wrapNone/>`)
}

func TestBuildFadedWatermarkPNG_ScalesAlphaAndDownscales(t *testing.T) {
	// 1. Alpha scaling to 12%
	srcPNG := makeTestPNGRGB(t, 20, 10, color.NRGBA{R: 200, G: 50, B: 20, A: 200})
	fadedBytes, w, h, err := buildFadedWatermarkPNG(srcPNG)
	if err != nil {
		t.Fatalf("buildFadedWatermarkPNG failed: %v", err)
	}
	assert.Equal(t, 20, w)
	assert.Equal(t, 10, h)

	decoded, err := png.Decode(bytes.NewReader(fadedBytes))
	if err != nil {
		t.Fatalf("png.Decode failed: %v", err)
	}
	px := color.NRGBAModel.Convert(decoded.At(5, 5)).(color.NRGBA)
	expectedAlpha := uint8(float64(200) * 0.12) // 24
	assert.InDelta(t, float64(expectedAlpha), float64(px.A), 1.0)

	// 2. Oversized image > 1000px is downscaled proportionally
	bigPNG := makeTestPNGRGB(t, 2000, 1200, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	_, dw, dh, err := buildFadedWatermarkPNG(bigPNG)
	if err != nil {
		t.Fatalf("buildFadedWatermarkPNG downscale failed: %v", err)
	}
	assert.Equal(t, 1000, dw)
	assert.Equal(t, 600, dh)

	// 3. SVG / corrupt rejected gracefully
	_, _, _, err = buildFadedWatermarkPNG([]byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`))
	assert.Error(t, err)
	_, _, _, err = buildFadedWatermarkPNG([]byte(`not-an-image`))
	assert.Error(t, err)
}

func TestRenderStudentReportDOCX_PhotoDeduplicationWebPAndSafeSkip(t *testing.T) {
	uploadDir := t.TempDir()
	t.Setenv("UPLOAD_DIR", uploadDir)

	// Create valid WebP file inside allowed upload dir
	webpRaw, err := base64.StdEncoding.DecodeString(testWebPBase64)
	if err != nil {
		t.Fatal(err)
	}
	webpPath := filepath.Join(uploadDir, "evidence", "photo1.webp")
	if err := os.MkdirAll(filepath.Dir(webpPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(webpPath, webpRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	// Create valid JPEG file inside allowed upload dir
	jpgRaw := makeTestJPEG(t, 24, 18, color.RGBA{R: 100, G: 140, B: 180, A: 255})
	jpgPath := filepath.Join(uploadDir, "evidence", "photo2.jpg")
	if err := os.WriteFile(jpgPath, jpgRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	// Create an outside file that MUST NOT be readable via path traversal
	outsideDir := t.TempDir()
	outsidePNG := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsidePNG, makeTestPNGRGB(t, 10, 10, color.NRGBA{R: 255, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	_, okTraversal := readSafeLocalImageBytes("../secret.png")
	assert.False(t, okTraversal, "path traversal with .. must be rejected")
	_, okOutsideAbs := readSafeLocalImageBytes(outsidePNG)
	assert.False(t, okOutsideAbs, "file outside allowed upload dirs must be rejected")

	svgDataURL := template.URL("data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg></svg>`)))
	corruptDataURL := template.URL("data:image/png;base64,bm90LWEtcG5n")

	view := reportView{
		StudentName:            "Budi",
		SchoolName:             "TK Test",
		SchoolLogo:             "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(`<svg></svg>`)),
		ReportWatermarkEnabled: true, // SVG logo must be skipped gracefully without failing export
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen 1",
				Text:        "Narasi elemen 1.",
				Evidences: []reportEvidenceView{
					{Caption: "Foto WebP", Path: "evidence/photo1.webp"},
					{Caption: "Foto JPEG 1", Path: "evidence/photo2.jpg"},
					{Caption: "Foto JPEG Duplikat", Path: "evidence/photo2.jpg"},
				},
			},
			{
				ElementName: "Elemen 2",
				Text:        "Narasi elemen 2.",
				Evidences: []reportEvidenceView{
					{Caption: "SVG Skip", DataURL: svgDataURL},
					{Caption: "Corrupt Skip", DataURL: corruptDataURL},
					{Caption: "Traversal Skip", Path: "../../etc/passwd"},
				},
			},
		},
	}

	docxBytes, err := renderStudentReportDOCX(&view)
	if err != nil {
		t.Fatalf("renderStudentReportDOCX failed: %v", err)
	}
	entries := readDocxZipEntries(t, docxBytes)
	assertValidDocxXML(t, entries)

	// SVG logo must skip watermark header cleanly
	_, hasWm := entries["word/header1.xml"]
	assert.False(t, hasWm, "SVG logo must skip watermark header gracefully")

	// Photo media count: photo1.webp (transcoded to .jpg) + photo2.jpg (deduplicated across slots 2 & 3) = 2 media files
	mediaCount := 0
	for name := range entries {
		if strings.HasPrefix(name, "word/media/img_") {
			mediaCount++
		}
	}
	assert.Equal(t, 2, mediaCount, "duplicate evidence photo must be deduplicated in word/media/")
}

func TestFinalizedSnapshotDOCX_WatermarkOnOffWithoutMutatingDB(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "33333333-0000-0000-0000-000000000099"

	logoPNG := makeTestPNGRGB(t, 20, 20, color.NRGBA{R: 5, G: 150, B: 105, A: 255})
	liveLogo := "data:image/png;base64," + base64.StdEncoding.EncodeToString(logoPNG)

	frozenView := reportView{
		ReportTitle:            "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK",
		SchoolName:             "TK Negeri Pembina Kab Kendal",
		SchoolLogo:             "",
		ReportWatermarkEnabled: false,
		StudentName:            "Ananda Final",
		ClassName:              "Kelompok B1",
		Semester:               1,
		AcademicYear:           "2026/2027",
		ReportStatus:           string(models.ReportCardFinalized),
		Narratives: []reportNarrativeView{
			{ElementName: "ELEMEN NILAI AGAMA", Text: "Frozen narrative text."},
		},
	}
	snapshotBytes, err := json.Marshal(frozenView)
	if err != nil {
		t.Fatal(err)
	}
	originalHash := fmt.Sprintf("%x", sha256.Sum256(snapshotBytes))

	liveWatermarkEnabled := true
	db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Ananda Final"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot", "snapshot_hash"}, [][]driver.Value{
				{"rc-frozen-1", schoolID, studentID, int64(1), "2026/2027", string(models.ReportCardFinalized), snapshotBytes, originalHash},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			assert.Contains(t, args, schoolID)
			return []string{"logo", "report_watermark_enabled"}, [][]driver.Value{
				{liveLogo, liveWatermarkEnabled},
			}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	repo := NewReportRepository(db)

	callDOCX := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "student_id", Value: studentID}}
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/docx?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)
		repo.PrintReportCardStudentDOCX(c)
		return w
	}

	// 1. Watermark ON
	wOn := callDOCX()
	if wOn.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", wOn.Code, wOn.Body.String())
	}
	assert.Equal(t, docxContentType, wOn.Header().Get("Content-Type"))
	assert.Contains(t, wOn.Header().Get("Content-Disposition"), `rapor_siswa_Ananda_Final_s1_2026-2027.docx`)

	entriesOn := readDocxZipEntries(t, wOn.Body.Bytes())
	assertValidDocxXML(t, entriesOn)
	assert.Contains(t, entriesOn, "word/header1.xml")
	assert.Contains(t, entriesOn, "word/_rels/header1.xml.rels")
	assert.Contains(t, entriesOn, "word/media/wm_logo.png")
	assert.Contains(t, string(entriesOn["word/header1.xml"]), `behindDoc="1"`)
	assert.Contains(t, string(entriesOn["word/document.xml"]), "Frozen narrative text.")

	// 2. Watermark OFF
	liveWatermarkEnabled = false
	wOff := callDOCX()
	if wOff.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", wOff.Code, wOff.Body.String())
	}
	entriesOff := readDocxZipEntries(t, wOff.Body.Bytes())
	assertValidDocxXML(t, entriesOff)
	assert.NotContains(t, entriesOff, "word/header1.xml")
	assert.NotContains(t, entriesOff, "word/_rels/header1.xml.rels")
	assert.NotContains(t, entriesOff, "word/media/wm_logo.png")
	assert.NotContains(t, string(entriesOff["word/document.xml"]), "<w:headerReference")

	// 3. Zero DB mutations & snapshot hash intact
	drv.mu.Lock()
	execCount := len(drv.execs)
	drv.mu.Unlock()
	assert.Equal(t, 0, execCount)
	assert.Equal(t, originalHash, fmt.Sprintf("%x", sha256.Sum256(snapshotBytes)))
}

func TestRouter_DOCX_CrossTenantIDOR_And_ExpiredSubscriptionStill200(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const apiKey = "test-docx-api-key"
	t.Setenv("API_SECRET_KEY", apiKey)
	auth.JwtKey = []byte("test-docx-jwt-secret-key-32-chars-ok")

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	studentB := "99999999-0000-0000-0000-000000000002"

	frozenB := reportView{
		SchoolName:   "TK School B",
		StudentName:  "Anak B",
		Semester:     1,
		AcademicYear: "2026/2027",
		ReportStatus: string(models.ReportCardFinalized),
	}
	snapB, err := json.Marshal(frozenB)
	if err != nil {
		t.Fatal(err)
	}

	db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			// Simulate tenant filter: studentB belongs only to schoolB
			for _, a := range args {
				if fmt.Sprint(a) == schoolA {
					return []string{}, nil, nil
				}
			}
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentB, schoolB, "Anak B"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot", "snapshot_hash"}, [][]driver.Value{
				{"rc-b", schoolB, studentB, int64(1), "2026/2027", string(models.ReportCardFinalized), snapB, "hash-b"},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			// Return full expired school row so both subGuard (402 on writes) and
			// buildReportView (live watermark flag) can read what they need.
			return []string{"id", "name", "code", "logo", "report_watermark_enabled", "subscription_status", "subscription_expires_at"}, [][]driver.Value{
				{schoolB, "TK School B", "TKB", "", false, models.SubscriptionStatusExpired, time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)},
			}, nil
		default:
			return []string{}, nil, nil
		}
	}, nil)

	ctx := context.Background()
	router := NewRouter(zap.NewNop(), db, &ctx)

	// 1. Cross-tenant IDOR: School A teacher/admin requesting School B student gets 404
	tokenA, err := auth.GenerateAccessToken("admin_a", "admin", &schoolA)
	if err != nil {
		t.Fatal(err)
	}
	reqIDOR := httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentB+"/docx?semester=1&academic_year=2026/2027", nil)
	reqIDOR.Header.Set("X-API-Key", apiKey)
	reqIDOR.Header.Set("Authorization", "Bearer "+tokenA)
	wIDOR := httptest.NewRecorder()
	router.ServeHTTP(wIDOR, reqIDOR)
	assert.Equal(t, http.StatusNotFound, wIDOR.Code)

	// 2. Expired subscription on School B blocks writes with 402, while DOCX export STILL gets 200 OK
	prevNow := subscriptionNow
	subscriptionNow = func() time.Time { return time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC) }
	defer func() { subscriptionNow = prevNow }()

	tokenB, err := auth.GenerateAccessToken("admin_b", "admin", &schoolB)
	if err != nil {
		t.Fatal(err)
	}
	reqWrite := httptest.NewRequest(http.MethodPost, "/api/v1/grades", nil)
	reqWrite.Header.Set("X-API-Key", apiKey)
	reqWrite.Header.Set("Authorization", "Bearer "+tokenB)
	wWrite := httptest.NewRecorder()
	router.ServeHTTP(wWrite, reqWrite)
	assert.Equal(t, http.StatusPaymentRequired, wWrite.Code)
	assert.Contains(t, wWrite.Body.String(), `"error":"subscription_expired"`)

	reqExp := httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentB+"/docx?semester=1&academic_year=2026/2027", nil)
	reqExp.Header.Set("X-API-Key", apiKey)
	reqExp.Header.Set("Authorization", "Bearer "+tokenB)
	wExp := httptest.NewRecorder()
	router.ServeHTTP(wExp, reqExp)
	assert.Equal(t, http.StatusOK, wExp.Code)
	assert.Equal(t, docxContentType, wExp.Header().Get("Content-Type"))
	entriesExp := readDocxZipEntries(t, wExp.Body.Bytes())
	assertValidDocxXML(t, entriesExp)
}

func TestSanitizeDOCXFilenamePart(t *testing.T) {
	assert.Equal(t, "Aisyah_Putri", sanitizeDOCXFilenamePart("  Aisyah\r\n/\\Putri\"*?:<>|;  ", "siswa"))
	assert.Equal(t, "2026-2027", sanitizeDOCXFilenamePart(strings.ReplaceAll("2026/2027", "/", "-"), "tahun"))
	assert.Equal(t, "siswa", sanitizeDOCXFilenamePart("\x00\x01\r\n", "siswa"))

	// Multi-byte UTF-8 truncation must cut at rune boundary (64 runes), never mid-UTF-8 byte.
	longUTF8 := strings.Repeat("é", 70)
	sanitized := sanitizeDOCXFilenamePart(longUTF8, "siswa")
	assert.True(t, utf8.ValidString(sanitized), "truncated filename must remain valid UTF-8")
	assert.Equal(t, 64, utf8.RuneCountInString(sanitized))
	assert.Equal(t, strings.Repeat("é", 64), sanitized)
}

// makeCraftedPNGHeader creates a minimal PNG signature + IHDR chunk with arbitrary
// dimensions without allocating pixel buffers, to test image decompression bomb guards.
func makeCraftedPNGHeader(w, h uint32) []byte {
	var buf bytes.Buffer
	buf.WriteString("\x89PNG\r\n\x1a\n")
	var ihdr [13]byte
	binary.BigEndian.PutUint32(ihdr[0:4], w)
	binary.BigEndian.PutUint32(ihdr[4:8], h)
	ihdr[8] = 8 // bit depth
	ihdr[9] = 6 // RGBA
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(ihdr)))
	buf.Write(lenBuf[:])
	buf.WriteString("IHDR")
	buf.Write(ihdr[:])
	crc := crc32.NewIEEE()
	crc.Write([]byte("IHDR"))
	crc.Write(ihdr[:])
	var crcBuf [4]byte
	binary.BigEndian.PutUint32(crcBuf[:], crc.Sum32())
	buf.Write(crcBuf[:])
	return buf.Bytes()
}

func TestReportDocx_ImageDecompressionBombAndBase64Limits(t *testing.T) {
	cases := []struct {
		name string
		w, h uint32
	}{
		{"width_exceeds_8192", 8193, 100},
		{"height_exceeds_8192", 100, 8193},
		{"total_pixels_exceed_25M", 5001, 5001},
		{"massive_bomb_100000x100000", 100000, 100000},
	}
	store := newDocxMediaStore(2)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			crafted := makeCraftedPNGHeader(tc.w, tc.h)
			_, _, _, err := buildFadedWatermarkPNG(crafted)
			assert.Error(t, err, "buildFadedWatermarkPNG must reject oversized dimensions")

			_, ok := store.addImage(crafted, false)
			assert.False(t, ok, "addImage must reject oversized dimensions")
		})
	}

	// Oversized base64 data URL and raw base64 must be rejected before/after decode.
	oversizedB64 := strings.Repeat("A", docxMaxBase64InputBytes+4)
	_, okDataURL := decodeSafeReportImageBytes("data:image/png;base64," + oversizedB64)
	assert.False(t, okDataURL, "oversized base64 data URL must be rejected")

	_, okRawB64 := decodeSafeReportImageBytes(oversizedB64)
	assert.False(t, okRawB64, "oversized raw base64 must be rejected")

	// Decoded payload > docxMaxLocalImgBytes (even if base64 length checked) must be rejected.
	tooBigPayload := base64.StdEncoding.EncodeToString(make([]byte, docxMaxLocalImgBytes+1))
	_, okTooBig := decodeSafeReportImageBytes("data:image/png;base64," + tooBigPayload)
	assert.False(t, okTooBig, "decoded payload > 20MiB must be rejected")
}

func TestReadSafeLocalImageBytes_SymlinkEscapeRejected(t *testing.T) {
	uploadDir := t.TempDir()
	outsideDir := t.TempDir()
	t.Setenv("UPLOAD_DIR", uploadDir)

	outsideFile := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsideFile, makeTestPNGRGB(t, 4, 4, color.NRGBA{R: 1, G: 2, B: 3, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	symlinkPath := filepath.Join(uploadDir, "escape.png")
	if err := os.Symlink(outsideFile, symlinkPath); err != nil {
		t.Skipf("symlinks not supported in test environment: %v", err)
	}

	_, ok := readSafeLocalImageBytes("escape.png")
	assert.False(t, ok, "symlink pointing outside uploadDir must be rejected")
}

func TestPhotoSlotHeightUnifiedAcrossHTMLPDFAndDOCX(t *testing.T) {
	tallPNG := makeTestPNGRGB(t, 100, 300, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
	tallDataURL := template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(tallPNG))
	wideJPG := makeTestJPEG(t, 400, 150, color.RGBA{R: 59, G: 130, B: 246, A: 255})
	wideDataURL := template.URL("data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(wideJPG))

	view := reportView{
		StudentName:  "Ananda Uji",
		SchoolName:   "TK Uji",
		ClassName:    "Kelompok A",
		Semester:     1,
		AcademicYear: "2026/2027",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen Uji",
				Text:        "Narasi uji tinggi slot foto 54-55mm dan rasio seragam 5:4.",
				Evidences: []reportEvidenceView{
					{Caption: "Foto Tinggi", DataURL: tallDataURL},
					{Caption: "Foto Lebar", DataURL: wideDataURL},
				},
			},
		},
	}

	// 1. HTML preview CSS uses Times New Roman 12pt, 10mm padding, connected Section I cards, 55mm slot min-height, 45mm frame height, and top-biased object-position
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("reportTemplate.Execute failed: %v", err)
	}
	htmlOut := htmlBuf.String()
	assert.Contains(t, htmlOut, `"Times New Roman", Times, serif;`)
	assert.Contains(t, htmlOut, "font-size: 12pt;")
	assert.Contains(t, htmlOut, "padding: 10mm;")
	assert.Contains(t, htmlOut, "@page { size: A4 portrait; margin: 10mm; }")
	assert.Contains(t, htmlOut, ".elements-table {")
	assert.Contains(t, htmlOut, ".element-card { margin-bottom: 0; border-radius: 0;")
	assert.Contains(t, htmlOut, ".element-card + .element-card { border-top: 1px solid #A7F3D0; }")
	assert.Contains(t, htmlOut, "min-height: 55mm;")
	assert.Contains(t, htmlOut, "height: 45mm;")
	assert.Contains(t, htmlOut, "object-position: center 25%;")
	assert.NotContains(t, htmlOut, "min-height: 220px;")
	assert.NotContains(t, htmlOut, "height: 190px;")

	// 2. DOCX styles.xml & document.xml use Times New Roman 12pt (w:sz w:val="24"), 10mm margins (567 dxa, 10770 width),
	// photo slot row uses 3062 dxa (~54mm), and uniform 5:4 drawing box (1944000 x 1555200 EMU = 54mm x 43.2mm).
	docxBytes, err := renderStudentReportDOCX(&view)
	if err != nil {
		t.Fatalf("renderStudentReportDOCX failed: %v", err)
	}
	entries := readDocxZipEntries(t, docxBytes)
	assertValidDocxXML(t, entries)
	stylesXML := string(entries["word/styles.xml"])
	assert.Contains(t, stylesXML, `<w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>`)
	assert.Contains(t, stylesXML, `<w:sz w:val="24"/><w:szCs w:val="24"/>`)

	docXML := string(entries["word/document.xml"])
	assert.Contains(t, docXML, `<w:rFonts w:ascii="Times New Roman" w:hAnsi="Times New Roman" w:cs="Times New Roman"/>`)
	assert.Contains(t, docXML, `w:top="567" w:right="567" w:bottom="567" w:left="567"`)
	assert.Contains(t, docXML, `w:tblW w:w="10770" w:type="dxa"`)
	assert.Contains(t, docXML, `<w:gridSpan w:val="3"/>`)
	assert.Contains(t, docXML, `<w:trHeight w:val="3062" w:hRule="atLeast"/>`)
	assert.Contains(t, docXML, `<w:sz w:val="24"/>`)
	assert.Contains(t, docXML, `<w:spacing w:before="0" w:after="80" w:line="260" w:lineRule="auto"/>`)
	assert.Equal(t, 2, strings.Count(docXML, `<wp:extent cx="1944000" cy="1555200"/>`), "both portrait and landscape photos must share exact 5:4 EMU box")

	// 3. PDF renders cleanly with Times core font, 10mm auto page break, 12pt narrative, and 54mm photo slot height
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.SetMargins(10, 10, 10)
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("pdf.Output failed: %v", err)
	}
	pdfStr := pdfBuf.String()
	assert.True(t, strings.HasPrefix(pdfStr, "%PDF-"), "expected valid PDF output")
	assert.Contains(t, pdfStr, "/BaseFont /Times-Roman")
	assert.Contains(t, pdfStr, "/BaseFont /Times-Bold")
	assert.Contains(t, pdfStr, "12.00 Tf")
	assert.NotContains(t, pdfStr, "/BaseFont /Helvetica")
	autoBreak, bottomMargin := pdf.GetAutoPageBreak()
	assert.True(t, autoBreak)
	assert.InDelta(t, 10.0, bottomMargin, 0.01)
}

func TestSectionIConnectedTableAcrossHTMLPDFAndDOCX(t *testing.T) {
	photoPNG := makeTestPNGRGB(t, 120, 96, color.NRGBA{R: 16, G: 185, B: 129, A: 255})
	photoDataURL := template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(photoPNG))

	view := reportView{
		StudentName:  "Ananda Koneksi",
		SchoolName:   "TK Uji Koneksi",
		ClassName:    "Kelompok B1",
		Semester:     1,
		AcademicYear: "2026/2027",
		Narratives: []reportNarrativeView{
			{
				ElementName: "Elemen Pertama",
				Text:        "Narasi elemen pertama untuk tabel terhubung.",
				Evidences: []reportEvidenceView{
					{Caption: "Foto 1", DataURL: photoDataURL},
				},
			},
			{
				ElementName: "Elemen Kedua",
				Text:        "Narasi elemen kedua langsung tersambung di bawah foto elemen pertama.",
				Evidences: []reportEvidenceView{
					{Caption: "Foto 2", DataURL: photoDataURL},
				},
			},
		},
	}

	// 1. HTML wraps all Section I cards inside one .elements-table container
	var htmlBuf bytes.Buffer
	if err := reportTemplate.Execute(&htmlBuf, view); err != nil {
		t.Fatalf("reportTemplate.Execute failed: %v", err)
	}
	htmlOut := htmlBuf.String()
	assert.Equal(t, 1, strings.Count(htmlOut, `<div class="elements-table">`))
	assert.Equal(t, 2, strings.Count(htmlOut, `<div class="element-card">`))
	assert.Contains(t, htmlOut, `"Times New Roman", Times, serif;`)

	// 2. DOCX places both elements in ONE single <w:tbl> (Kop + Biodata + Section I + Signatures = 4 tables total)
	docxBytes, err := renderStudentReportDOCX(&view)
	if err != nil {
		t.Fatalf("renderStudentReportDOCX failed: %v", err)
	}
	entries := readDocxZipEntries(t, docxBytes)
	assertValidDocxXML(t, entries)

	docXML := string(entries["word/document.xml"])
	// Kop (1) + Biodata (1) + Section I (1) + Catatan Wali Kelas (1) + Refleksi Orang Tua (1) + Signatures (1) = 6 tables total
	assert.Equal(t, 6, strings.Count(docXML, `<w:tbl>`), "Section I must use ONE single table across all elements")
	secStart := strings.Index(docXML, "I. NILAI PERELEMEN")
	secEnd := strings.Index(docXML, "Kehadiran:")
	assert.Greater(t, secEnd, secStart)
	secXML := docXML[secStart:secEnd]
	assert.Equal(t, 1, strings.Count(secXML, `<w:tbl>`), "Section I must contain exactly one <w:tbl>")
	assert.Equal(t, 1, strings.Count(secXML, `</w:tbl>`), "Section I must contain exactly one </w:tbl>")
	assert.Equal(t, 6, strings.Count(docXML, `<w:gridSpan w:val="3"/>`), "2 elements * 3 full-width rows (title, narrative, lampiran)")
	assert.Equal(t, 2, strings.Count(docXML, `<w:trHeight w:val="3062" w:hRule="atLeast"/>`))
	assert.Contains(t, docXML, `ELEMEN PERTAMA`)
	assert.Contains(t, docXML, `LAMPIRAN ELEMEN PERTAMA`)
	assert.Contains(t, docXML, `ELEMEN KEDUA`)
	assert.Contains(t, docXML, `LAMPIRAN ELEMEN KEDUA`)

	// Ensure Element 2 header follows Element 1 photo row directly inside the same table (no </w:tbl> between them)
	idxLamp1 := strings.Index(docXML, "LAMPIRAN ELEMEN PERTAMA")
	idxElem2 := strings.Index(docXML, "ELEMEN KEDUA")
	assert.Greater(t, idxElem2, idxLamp1)
	assert.NotContains(t, docXML[idxLamp1:idxElem2], "</w:tbl>", "elements must remain inside one single connected table")

	// 3. PDF renders multiple elements cleanly with Times core font and 0mm vertical gap between elements
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.SetMargins(10, 10, 10)
	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	assert.NoError(t, pdf.Error())

	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("pdf.Output failed: %v", err)
	}
	pdfStr := pdfBuf.String()
	assert.Contains(t, pdfStr, "/BaseFont /Times-Roman")
	assert.Contains(t, pdfStr, "/BaseFont /Times-Bold")
	assert.NotContains(t, pdfStr, "/BaseFont /Helvetica")
	assert.Contains(t, pdfStr, "(ELEMEN PERTAMA)Tj")
	assert.Contains(t, pdfStr, "(ELEMEN KEDUA)Tj")
}

func TestCoverCropEvidencePhotoBytes_TopBiasedAndBombSafe(t *testing.T) {
	// 1. Portrait 300x600 -> 5:4 cropWidth=300, cropHeight=240, cropY = (600-240)/4 = 90 (y in [90, 330)).
	// Paint y in [0..89] red, y in [90..329] green (face/head zone), y in [330..599] blue.
	// A 25% top-biased crop yields pure green; a 50% center crop would include blue at the bottom.
	portrait := image.NewNRGBA(image.Rect(0, 0, 300, 600))
	for y := 0; y < 600; y++ {
		c := color.NRGBA{R: 16, G: 200, B: 80, A: 255} // green
		if y < 90 {
			c = color.NRGBA{R: 220, G: 20, B: 20, A: 255} // red top edge
		} else if y >= 330 {
			c = color.NRGBA{R: 20, G: 40, B: 220, A: 255} // blue lower body
		}
		for x := 0; x < 300; x++ {
			portrait.SetNRGBA(x, y, c)
		}
	}
	var portraitBuf bytes.Buffer
	if err := png.Encode(&portraitBuf, portrait); err != nil {
		t.Fatal(err)
	}

	croppedPortrait, ok := coverCropEvidencePhotoBytes(portraitBuf.Bytes(), 650, 520)
	assert.True(t, ok, "portrait image must crop cleanly")
	pImg, _, err := image.Decode(bytes.NewReader(croppedPortrait))
	if err != nil {
		t.Fatalf("decode cropped portrait: %v", err)
	}
	assert.Equal(t, 650, pImg.Bounds().Dx())
	assert.Equal(t, 520, pImg.Bounds().Dy())

	// Bottom sample (y=500) must stay in the green top-biased region, not blue.
	r, g, b, _ := pImg.At(325, 500).RGBA()
	assert.Greater(t, g>>8, uint32(150), "top-biased portrait crop must preserve green upper-middle zone")
	assert.Less(t, b>>8, uint32(130), "top-biased portrait crop must not dip into bottom blue band")
	assert.Less(t, r>>8, uint32(60), "top-biased portrait crop must not include red top band")

	// 2. Landscape 800x300 -> 5:4 cropHeight=300, cropWidth=375, cropX=(800-375)/2=212 (x in [212, 587)).
	landscape := image.NewNRGBA(image.Rect(0, 0, 800, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 800; x++ {
			c := color.NRGBA{R: 16, G: 200, B: 80, A: 255} // green center
			if x < 212 {
				c = color.NRGBA{R: 220, G: 20, B: 20, A: 255} // red left
			} else if x >= 587 {
				c = color.NRGBA{R: 20, G: 40, B: 220, A: 255} // blue right
			}
			landscape.SetNRGBA(x, y, c)
		}
	}
	var landscapeBuf bytes.Buffer
	if err := png.Encode(&landscapeBuf, landscape); err != nil {
		t.Fatal(err)
	}

	croppedLandscape, ok := coverCropEvidencePhotoBytes(landscapeBuf.Bytes(), 650, 520)
	assert.True(t, ok, "landscape image must crop cleanly")
	lImg, _, err := image.Decode(bytes.NewReader(croppedLandscape))
	if err != nil {
		t.Fatalf("decode cropped landscape: %v", err)
	}
	assert.Equal(t, 650, lImg.Bounds().Dx())
	assert.Equal(t, 520, lImg.Bounds().Dy())
	lr, lg, lb, _ := lImg.At(325, 260).RGBA()
	assert.Greater(t, lg>>8, uint32(150), "centered landscape crop must preserve green center")
	assert.Less(t, lr>>8, uint32(60))
	assert.Less(t, lb>>8, uint32(130))

	// 3. Oversized dimension PNG bomb (8193x100) rejected before decode.
	bomb := makeCraftedPNGHeader(8193, 100)
	_, okBomb := coverCropEvidencePhotoBytes(bomb, 650, 520)
	assert.False(t, okBomb, "8193x100 PNG bomb must be rejected before decode")
}

func TestPDFAndEvidenceImageGuards_TraversalSVGAndBombs(t *testing.T) {
	uploadDir := t.TempDir()
	outsideDir := t.TempDir()
	t.Setenv("UPLOAD_DIR", uploadDir)

	outsidePNG := filepath.Join(outsideDir, "secret.png")
	if err := os.WriteFile(outsidePNG, makeTestPNGRGB(t, 8, 8, color.NRGBA{R: 255, A: 255}), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. evidenceDataURL rejects .. path traversal and absolute paths outside UPLOAD_DIR
	assert.Equal(t, template.URL(""), evidenceDataURL(models.StudentEvidence{FilePath: "../secret.png"}))
	assert.Equal(t, template.URL(""), evidenceDataURL(models.StudentEvidence{FilePath: outsidePNG}))

	// Symlink escape inside UPLOAD_DIR also rejected
	symlinkPath := filepath.Join(uploadDir, "escape.png")
	if err := os.Symlink(outsidePNG, symlinkPath); err == nil {
		assert.Equal(t, template.URL(""), evidenceDataURL(models.StudentEvidence{FilePath: "escape.png"}))
	}

	// 2. embedPDFImageBytes & embedBase64PDFImage reject SVG payloads, traversal paths, and PNG bombs
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	svgRaw := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"></svg>`)
	assert.False(t, embedPDFImageBytes(pdf, svgRaw, 10, 10, 20, 20), "embedPDFImageBytes must reject SVG")
	assert.False(t, embedBase64PDFImage(pdf, "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(svgRaw), 10, 10, 20, 20), "embedBase64PDFImage must reject SVG data URL")
	assert.False(t, embedBase64PDFImage(pdf, outsidePNG, 10, 10, 20, 20), "embedBase64PDFImage must reject outside local path")
	assert.False(t, embedBase64PDFImage(pdf, "../secret.png", 10, 10, 20, 20), "embedBase64PDFImage must reject .. traversal")

	for _, tc := range []struct {
		name string
		w, h uint32
	}{
		{"width_exceeds_8192", 8193, 100},
		{"height_exceeds_8192", 100, 8193},
		{"pixels_exceed_25M", 5001, 5001},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bomb := makeCraftedPNGHeader(tc.w, tc.h)
			assert.False(t, embedPDFImageBytes(pdf, bomb, 10, 10, 20, 20), "embedPDFImageBytes must reject %s", tc.name)
			bombDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(bomb)
			assert.False(t, embedBase64PDFImage(pdf, bombDataURL, 10, 10, 20, 20), "embedBase64PDFImage must reject %s", tc.name)
		})
	}
	assert.NoError(t, pdf.Error(), "rejected payloads must not leave sticky error on gofpdf")

	// 3. drawReportPageLogoWatermark skips traversal paths, SVG, and PNG bombs cleanly without ExtGState alpha leak
	for _, tc := range []struct {
		name string
		logo string
	}{
		{"outside_path", outsidePNG},
		{"traversal_path", "../secret.png"},
		{"svg_payload", "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString(svgRaw)},
		{"png_bomb", "data:image/png;base64," + base64.StdEncoding.EncodeToString(makeCraftedPNGHeader(8193, 100))},
	} {
		t.Run("watermark_"+tc.name, func(t *testing.T) {
			wPDF := gofpdf.New("P", "mm", "A4", "")
			wPDF.SetCompression(false)
			wPDF.AddPage()
			drawReportPageLogoWatermark(wPDF, tc.logo, true)
			assert.NoError(t, wPDF.Error())
			var buf bytes.Buffer
			if err := wPDF.Output(&buf); err != nil {
				t.Fatalf("pdf.Output failed: %v", err)
			}
			assert.NotContains(t, buf.String(), "/ca 0.12", "rejected watermark must not emit 0.12 alpha ExtGState")
		})
	}

	// 4. scaleRegionBilinear handles zero/negative/empty bounds cleanly before allocation
	src := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	assert.True(t, scaleRegionBilinear(src, image.Rect(0, 0, 10, 10), 0, 10).Bounds().Empty())
	assert.True(t, scaleRegionBilinear(src, image.Rect(0, 0, 10, 10), -5, -5).Bounds().Empty())
	assert.True(t, scaleRegionBilinear(src, image.Rect(20, 20, 30, 30), 10, 10).Bounds().Empty())
}

func TestPDFHeaderWrappingAndFirstParagraphIndent(t *testing.T) {
	const longElement = "DASAR-DASAR LITERASI, MATEMATIKA, SAINS, TEKNOLOGI, REKAYASA, DAN SENI (STEAM)"
	const longGroup = "PEMBIASAAN IBADAH HARIAN DAN KEGIATAN EKSTRAKURIKULER PENGEMBANGAN MINAT BAKAT ANAK USIA DINI"
	const p1Prefix = "Paragraf pertama dimulai dengan menjorok tujuh spasi"
	const p2Prefix = "Paragraf kedua juga dimulai dengan menjorok tujuh spasi"

	view := reportView{
		StudentName:  "Ananda STEAM",
		SchoolName:   "TK Uji Coba",
		ClassName:    "Kelompok B1",
		Semester:     1,
		AcademicYear: "2026/2027",
		Narratives: []reportNarrativeView{
			{
				ElementName: longElement,
				Text:        p1Prefix + " untuk mengecek apakah baris pertama tidak dipangkas oleh pdfSplitLines.\n" + p2Prefix + " agar konsisten dengan paragraf pertama.",
			},
		},
		Groups: []ReportGroupData{
			{
				GroupName: longGroup,
				Rows: []reportRow{
					{
						No:            1,
						Subject:       "Hafalan Surat Pendek",
						FinalScoreStr: "BSH",
					},
				},
			},
		},
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetCompression(false)
	pdf.SetMargins(10, 10, 10)

	// Measure wrapped box dimensions directly for both header types
	elemLines, elemBoxH := measurePDFWrappedHeaderBox(pdf, longElement, 12, 5.2, 7.5)
	assert.Greater(t, len(elemLines), 1, "long element title must wrap onto multiple lines")
	assert.Greater(t, elemBoxH, 7.5, "wrapped element box height must grow beyond 7.5mm")

	lampLines, lampBoxH := measurePDFWrappedHeaderBox(pdf, "LAMPIRAN "+longElement, 11, 4.8, 7.5)
	assert.Greater(t, len(lampLines), 1, "long lampiran title must wrap onto multiple lines")
	assert.Greater(t, lampBoxH, 7.5, "wrapped lampiran box height must grow beyond 7.5mm")

	repo := &reportRepository{}
	repo.renderStudentReportPDF(pdf, view)
	assert.NoError(t, pdf.Error())

	var pdfBuf bytes.Buffer
	if err := pdf.Output(&pdfBuf); err != nil {
		t.Fatalf("pdf.Output failed: %v", err)
	}
	pdfStr := pdfBuf.String()

	pdfEscape := func(s string) string {
		s = strings.ReplaceAll(s, `\`, `\\`)
		s = strings.ReplaceAll(s, `(`, `\(`)
		return strings.ReplaceAll(s, `)`, `\)`)
	}

	// 1. Long element & lampiran headers must NOT be emitted as a single overflowing line
	assert.NotContains(t, pdfStr, "("+pdfEscape(longElement)+")Tj")
	assert.NotContains(t, pdfStr, "("+pdfEscape("LAMPIRAN "+longElement)+")Tj")
	for _, line := range elemLines {
		assert.Contains(t, pdfStr, "("+pdfEscape(line)+")Tj")
	}
	for _, line := range lampLines {
		assert.Contains(t, pdfStr, "("+pdfEscape(line)+")Tj")
	}

	// 2. Long group header must wrap instead of overflowing single-line CellFormat
	assert.NotContains(t, pdfStr, "(II. "+pdfEscape(longGroup)+")Tj")
	assert.Contains(t, pdfStr, "(MINAT BAKAT ANAK USIA DINI)Tj")

	// 3. Both Paragraph 1 and Paragraph 2 must retain their 7-space indent in the PDF stream
	assert.Contains(t, pdfStr, "(       "+p1Prefix, "Paragraph 1 must retain its 7-space first-line indent")
	assert.Contains(t, pdfStr, "(       "+p2Prefix, "Paragraph 2 must retain its 7-space first-line indent")
}
