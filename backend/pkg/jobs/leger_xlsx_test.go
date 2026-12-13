package jobs

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"io"
	"testing"

	"github.com/stretchr/testify/assert"
)

func float64Ptr(v float64) *float64 { return &v }

func TestLegerXLSX_SanitizeExcelString_FormulaInjection(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Andi Pratama", "Andi Pratama"},
		{"0099001122", "0099001122"},
		{"=CMD|' /C calc'!A0", "'=CMD|' /C calc'!A0"},
		{"+1+2", "'+1+2"},
		{"-1-2", "'-1-2"},
		{"@SUM(A1:A10)", "'@SUM(A1:A10)"},
		{"\t=1+1", "'\t=1+1"},
		{"\r=HYPERLINK(\"http://evil\")", "'\r=HYPERLINK(\"http://evil\")"},
		{"   =SUM(1,2)", "'   =SUM(1,2)"},
		{"", ""},
	}
	for _, tc := range cases {
		assert.Equal(t, tc.want, SanitizeExcelString(tc.in), "input=%q", tc.in)
	}
}

func TestLegerXLSX_ValidOOXML_TwinStudentsAndSemester2(t *testing.T) {
	var buf bytes.Buffer
	err := WriteLegerXLSX(&buf, LegerWorkbookInput{
		SchoolName:      "=SMP Negeri 1 Aksara",
		SchoolNPSN:      "20101234",
		ClassName:       "VII-A",
		GradeLevel:      7,
		Fase:            "D",
		AcademicYear:    "2026/2027",
		Semester:        2,
		HomeroomTeacher: "@Wali Kelas",
		Subjects: []LegerSubject{
			{ID: "sub-mtk", Code: "MTK", Title: "Matematika"},
			{ID: "sub-ipa", Code: "IPA", Title: "Ilmu Pengetahuan Alam"},
		},
		Rows: []LegerStudentRow{
			{
				No: 1, StudentID: "stu-1", NIS: "26001", NISN: "0099001122",
				StudentName:       "=CMD() Budi Kembar",
				SubjectScores:     map[string]*float64{"sub-mtk": float64Ptr(88), "sub-ipa": float64Ptr(92)},
				SickDays:          1,
				PermissionDays:    2,
				AbsentDays:        0,
				PromotionDecision: "Naik ke Kelas 8",
			},
			{
				No: 2, StudentID: "stu-2", NIS: "26002", NISN: "0099001123",
				StudentName:       "+Budi Kembar",
				SubjectScores:     map[string]*float64{"sub-mtk": float64Ptr(80), "sub-ipa": float64Ptr(84)},
				SickDays:          0,
				PermissionDays:    0,
				AbsentDays:        1,
				PromotionDecision: "-Tinggal di Kelas",
			},
			{
				No: 3, StudentID: "stu-3", NIS: "26003", NISN: "0099001124",
				StudentName:       "@SUM(A1:A2) Citra",
				SubjectScores:     map[string]*float64{"sub-mtk": float64Ptr(90)},
				SickDays:          0,
				PermissionDays:    1,
				AbsentDays:        0,
				PromotionDecision: "Naik ke Kelas 8",
			},
		},
	})
	mustNoError(t, err)
	mustGreater(t, buf.Len(), 100)

	// Must be a valid ZIP archive containing all required OOXML parts
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	mustNoError(t, err)

	files := make(map[string]string, len(zr.File))
	for _, f := range zr.File {
		rc, openErr := f.Open()
		mustNoError(t, openErr)
		raw, readErr := io.ReadAll(rc)
		_ = rc.Close()
		mustNoError(t, readErr)
		files[f.Name] = string(raw)

		// Every XML file must be strictly well-formed XML
		var doc any
		mustNoError(t, xml.Unmarshal(raw, &doc), "invalid XML in %s", f.Name)
	}

	assert.Contains(t, files, "[Content_Types].xml")
	assert.Contains(t, files, "_rels/.rels")
	assert.Contains(t, files, "xl/workbook.xml")
	assert.Contains(t, files, "xl/_rels/workbook.xml.rels")
	assert.Contains(t, files, "xl/styles.xml")
	assert.Contains(t, files, "xl/worksheets/sheet1.xml")

	sheet := files["xl/worksheets/sheet1.xml"]
	// Formula injections must be escaped with leading apostrophe
	assert.Contains(t, sheet, "'=CMD() Budi Kembar")
	assert.Contains(t, sheet, "'+Budi Kembar")
	assert.Contains(t, sheet, "'@SUM(A1:A2) Citra")
	assert.Contains(t, sheet, "'-Tinggal di Kelas")
	// Twin student NISNs preserved verbatim (leading zeros kept as inlineStr)
	assert.Contains(t, sheet, "0099001122")
	assert.Contains(t, sheet, "0099001123")
	// Semester 2 promotion header present
	assert.Contains(t, sheet, "Keputusan Kenaikan / Kelulusan")
	// Numeric scores & averages present
	assert.Contains(t, sheet, `<v>88</v>`)
	assert.Contains(t, sheet, `<v>92</v>`)
	assert.Contains(t, sheet, `<v>90.00</v>`)
	// Column helper sanity
	assert.Equal(t, "A", ColumnName(1))
	assert.Equal(t, "Z", ColumnName(26))
	assert.Equal(t, "AA", ColumnName(27))
	assert.Equal(t, "AB", ColumnName(28))
}

func mustNoError(t *testing.T, err error, msgAndArgs ...interface{}) {
	t.Helper()
	if !assert.NoError(t, err, msgAndArgs...) {
		t.FailNow()
	}
}

func mustGreater(t *testing.T, e1, e2 interface{}, msgAndArgs ...interface{}) {
	t.Helper()
	if !assert.Greater(t, e1, e2, msgAndArgs...) {
		t.FailNow()
	}
}
