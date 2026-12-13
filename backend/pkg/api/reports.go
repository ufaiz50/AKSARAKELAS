package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
	"html/template"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"math"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
	_ "golang.org/x/image/webp"
)

type reportRepository struct {
	DB    database.Database
	Cache *cache.TenantCache
}

func NewReportRepository(db database.Database) *reportRepository {
	return &reportRepository{DB: db}
}

type reportRow struct {
	No            int
	Subject       string
	ParentSubject string
	OrderNo       int `json:"order_no,omitempty"`
	ParentOrderNo int `json:"parent_order_no,omitempty"`
	// TreeOrder is the 1-based position of this row's book in the Elemen &
	// Capaian tree traversal (order_no, created_at, title at every level).
	// It is the authoritative sort key for report card rows; codes are never
	// used to order rows that carry a tree position.
	TreeOrder         int `json:"tree_order,omitempty"`
	FinalScoreStr     string
	FinalScore        float64
	Predicate         string
	Notes             string
	RowFormat         string
	InputType         string
	Options           []string
	Category          string
	NodeType          string
	AssessmentTypeID  *string
	AssessmentType    *models.AssessmentType `json:"-"`
	NarrativeMappings []models.BookNarrativeMapping
	// BookID/ParentBookID/Evidences let normalizeReportView recover the real
	// photos when legacy "narrative_evidence" (RowFormat A) rows are synthesized
	// into narrative cards. They are optional so older snapshots stay compatible.
	BookID       string `json:"book_id,omitempty"`
	ParentBookID string `json:"parent_book_id,omitempty"`
	// RootBookID/RootSubject identify the top-level development element (e.g.
	// "Nilai Agama dan Budi Pekerti") so narrative_evidence rows from every
	// sub-element (1.1, 1.2, ...) roll up into one narrative card, including
	// when a finalized snapshot is re-normalized later.
	RootBookID  string               `json:"root_book_id,omitempty"`
	RootSubject string               `json:"root_subject,omitempty"`
	Evidences   []reportEvidenceView `json:"evidences,omitempty"`
}

type reportParentBlock struct {
	No       int
	Title    string
	HasTitle bool
	Children []reportRow
}

type reportMatrixSubTable struct {
	Options      []string
	ParentBlocks []reportParentBlock
	Rows         []reportRow
}

type ReportGroupData struct {
	GroupName    string
	Options      []string
	IsMatrix     bool
	ParentBlocks []reportParentBlock
	MatrixTables []reportMatrixSubTable
	Rows         []reportRow
}

type reportEvidenceView struct {
	Caption string
	DataURL template.URL
	Path    string
}
type reportNarrativeView struct {
	ElementName string
	Text        string
	Evidences   []reportEvidenceView
	PhotoSlots  []reportEvidenceView
}
type reportHealthView struct {
	Period                             int
	Date, Ratings, Measurements, Notes string
}

// reportHealthRow is one row of the 13-row KESEHATAN FISIK checklist rendered
// on both the HTML preview and the PDF report card. Rows 1-10 are checklist
// rows (Kurang=1, Cukup=2, Baik=3); rows 11-13 are metric rows whose value
// spans the three rating columns.
type reportHealthRow struct {
	No       int    `json:"no"`
	Label    string `json:"label"`
	Rating   int    `json:"rating"`
	IsMetric bool   `json:"is_metric"`
	ValueStr string `json:"value_str"`
}

type reportView struct {
	ReportTitle            string
	SchoolName             string
	SchoolLogo             string
	ReportWatermarkEnabled bool `json:"report_watermark_enabled,omitempty"`
	SchoolAddress          string
	SchoolNPSN             string
	PrincipalName          string
	PrincipalNIP           string
	ParentName             string
	ReportPlace            string
	ReportDate             string
	StudentName            string
	StudentEmail           string
	StudentType            string
	ClassName              string
	Semester               int
	AcademicYear           string
	IsTKFormat             bool
	Groups                 []ReportGroupData
	Average                float64
	Rank                   int
	ReportStatus           string
	HomeroomTeach          string
	HomeroomTeachNIP       string
	FinalizedAtStr         string
	SickDays               int
	PermissionDays         int
	AbsentDays             int
	HomeroomNote           string
	ParentReflectionText   string
	ParentReflectionStatus string
	VerificationID         string
	Narratives             []reportNarrativeView
	Health                 []reportHealthView
	HealthRows             []reportHealthRow
}

var reportTemplate = template.Must(template.New("report_card").Funcs(template.FuncMap{
	"upper":    strings.ToUpper,
	"trimText": strings.TrimSpace,
	"inc":      func(i int) int { return i + 1 },
	"roman": func(i int) string {
		numerals := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}
		if i >= 0 && i < len(numerals) {
			return numerals[i]
		}
		return fmt.Sprintf("%d", i+1)
	},
	"eqFold": func(a, b string) bool {
		return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
	},
	"optCount": func(opts []string) int {
		return len(opts)
	},
	"narrativeSectionNo": func(hasNarratives bool, idx int) string {
		offset := 0
		if hasNarratives {
			offset = 1
		}
		numerals := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}
		pos := idx + offset
		if pos >= 0 && pos < len(numerals) {
			return numerals[pos]
		}
		return fmt.Sprintf("%d", pos+1)
	},
	"safeURL": func(u string) template.URL {
		return template.URL(u)
	},
	// paragraphs splits a composed narrative into its individual paragraphs.
	// html/template applies text-indent to each <p>, so every paragraph — not
	// just the first one — receives the same first-line indentation.
	"paragraphs": func(s string) []string {
		raw := strings.Split(strings.TrimSpace(s), "\n")
		out := make([]string, 0, len(raw))
		for _, p := range raw {
			if trimmed := strings.TrimSpace(p); trimmed != "" {
				out = append(out, trimmed)
			}
		}
		return out
	},
	"wmPages": func(v reportView) []struct{} {
		// Conservative A4 page estimate for screen preview watermark slots, clamped to [4, 16].
		// Trailing slots are clipped cleanly by .report-wm-layer { overflow: hidden; }.
		pages := 2 + len(v.Narratives)
		groupRows := 0
		for _, g := range v.Groups {
			groupRows += len(g.Rows) + 2
			for _, pb := range g.ParentBlocks {
				groupRows += len(pb.Children) + 1
			}
			for _, mt := range g.MatrixTables {
				groupRows += len(mt.Rows) + 2
				for _, pb := range mt.ParentBlocks {
					groupRows += len(pb.Children) + 1
				}
			}
		}
		if groupRows > 0 {
			pages += (groupRows + 17) / 18
		}
		if len(v.HealthRows) > 0 {
			pages++
		}
		if pages < 4 {
			pages = 4
		} else if pages > 16 {
			pages = 16
		}
		return make([]struct{}, pages)
	},
}).Parse(`<!doctype html>
<html lang="id">
<head>
  <meta charset="utf-8"/>
  <title>Rapor - {{.StudentName}}</title>
  <style>
    @page { size: A4 portrait; margin: 10mm; }
    * { box-sizing: border-box; }
    body { font-family: "Times New Roman", Times, serif; margin: 0; padding: 20px; background: #f3f4f6; color: #111; font-size: 12pt; line-height: 1.45; }
    @media print {
      body { background: #fff; padding: 0; }
      .page-container { box-shadow: none !important; margin: 0 !important; padding: 0 !important; width: 100% !important; max-width: none !important; }
      .no-print { display: none !important; }
    }
    .page-container { position: relative; z-index: 1; width: 210mm; min-height: 297mm; margin: 0 auto; background: #fff; padding: 10mm; box-shadow: 0 4px 20px rgba(0,0,0,0.1); }
    {{if and .ReportWatermarkEnabled (trimText .SchoolLogo)}}
    /* Centered school-logo watermark: position:fixed repeats on every printed page above page background without blocking text/clicks. */
    .report-logo-wm { position: fixed; top: 50%; left: 50%; transform: translate(-50%, -50%); width: 95mm; height: 95mm; object-fit: contain; opacity: 0.12; z-index: 2; pointer-events: none; }
    @media screen {
      .report-logo-wm { display: none; }
      .report-wm-layer { position: absolute; inset: 0; overflow: hidden; pointer-events: none; z-index: 2; }
      .report-wm-page { width: 100%; height: 297mm; display: flex; align-items: center; justify-content: center; border-bottom: 1px dashed #e2e8f0; }
      .report-wm-page:last-child { border-bottom: none; }
      .report-wm-page img { width: 95mm; height: 95mm; object-fit: contain; opacity: 0.12; }
    }
    @media print {
      .report-wm-layer { display: none !important; }
    }
    {{end}}
    h1, h2, h3, p { margin: 0; }
    .tk-header { display: flex; align-items: center; justify-content: center; position: relative; min-height: 60px; margin-bottom: 8px; }
    .school-logo { position: absolute; left: 0; max-width: 65px; max-height: 65px; object-fit: contain; }
    .tk-header-content { text-align: center; width: 100%; padding: 0 65px; }
    .tk-header h1 { font-size: 13pt; font-weight: bold; text-transform: uppercase; line-height: 1.35; color: #334155; }
    .tk-header h2 { font-size: 14pt; font-weight: 800; text-transform: uppercase; line-height: 1.35; color: #065F46; margin-top: 2px; }
    .tk-header p { font-size: 10pt; color: #64748B; margin-top: 2px; }
    .double-line { border-top: 2.5px solid #059669; border-bottom: 1px solid #059669; height: 3px; margin: 8px 0 12px 0; }
    .biodata-box { background: #F8FAFC; border: 1px solid #E2E8F0; border-radius: 8px; padding: 8px 14px; margin-bottom: 12px; }
    .biodata-grid { width: 100%; border-collapse: collapse; }
    .biodata-grid td { border: none; padding: 2px 4px; font-size: 11.5pt; vertical-align: top; color: #334155; }
    .biodata-grid td strong { color: #0F172A; }
    .section-title { font-size: 12pt; font-weight: bold; text-transform: uppercase; margin: 14px 0 6px 0; color: #065F46; letter-spacing: 0.5px; }
    .elements-table { border: 1px solid #A7F3D0; border-radius: 8px; margin-bottom: 12px; background: #fff; box-shadow: 0 1px 3px rgba(0,0,0,0.03); }
    .element-card { margin-bottom: 0; border-radius: 0; background: #fff; }
    .element-card + .element-card { border-top: 1px solid #A7F3D0; }
    .element-card:first-child .box-header { border-radius: 7px 7px 0 0; }
    .element-card:last-child .photo-slots { border-radius: 0 0 7px 7px; }
    .box-header { background: #ECFDF5; border-bottom: 1px solid #A7F3D0; color: #065F46; font-weight: bold; padding: 6px 10px; border-radius: 0; text-align: center; font-size: 12pt; text-transform: uppercase; page-break-after: avoid; break-after: avoid; }
    .box-narrative { border-bottom: 1px solid #A7F3D0; padding: 10px 14px; text-align: justify; line-height: 1.6; font-size: 12pt; min-height: 36px; color: #1E293B; }
    .box-narrative p { text-indent: 28px; margin: 0 0 6px 0; }
    .box-narrative p:last-child { margin-bottom: 0; }
    .box-sub-header { border-bottom: 1px solid #A7F3D0; padding: 5px 8px; text-align: center; font-weight: bold; font-size: 11pt; text-transform: uppercase; background: #F0FDF4; color: #047857; page-break-after: avoid; break-after: avoid; }
    .photo-slots { display: grid; grid-template-columns: repeat(3, 1fr); width: 100%; background: #FAFDFB; border-radius: 0; page-break-inside: avoid; break-inside: avoid; }
    .photo-slot { border-right: 1px solid #E2E8F0; min-height: 55mm; display: flex; flex-direction: column; align-items: center; justify-content: center; padding: 8px; overflow: hidden; }
    .photo-slot:last-child { border-right: none; }
    .photo-frame { width: 100%; height: 45mm; border: 1px solid #CBD5E1; border-radius: 6px; overflow: hidden; display: flex; align-items: center; justify-content: center; background: #fff; }
    .photo-frame img { width: 100%; height: 100%; object-fit: cover; object-position: center 25%; display: block; }
    .photo-slot .caption { font-size: 9.5pt; text-align: center; margin-top: 4px; max-height: 24px; overflow: hidden; color: #475569; background: #F1F5F9; border: 1px solid #E2E8F0; border-radius: 4px; padding: 2px 6px; width: 90%; white-space: nowrap; text-overflow: ellipsis; }
    table.report-table { width: 100%; border-collapse: collapse; margin-top: 4px; margin-bottom: 12px; border: 1px solid #CBD5E1; border-radius: 6px; }
    table.report-table th, table.report-table td { border: 1px solid #E2E8F0; padding: 5px 7px; font-size: 10.5pt; vertical-align: middle; }
    table.report-table th { font-weight: bold; text-align: center; text-transform: uppercase; background: #ECFDF5; color: #065F46; }
    table.report-table tbody tr:nth-child(even) { background-color: #F8FAFC; }
    .col-no { width: 36px; text-align: center; }
    .col-opt { width: 95px; text-align: center; }
    .parent-row td.parent-title { font-weight: bold; color: #0F172A; background-color: #F1F5F9; }
    .checkmark { font-size: 13pt; font-weight: bold; text-align: center; color: #059669; }
    .right { text-align: right; }
    .center { text-align: center; }
    .muted { color: #64748B; font-size: 10pt; margin-top: 6px; }
    .info-box { margin-top: 14px; page-break-inside: avoid; }
    .attendance-bar { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; margin-bottom: 10px; font-size: 11.5pt; }
    .att-title { font-weight: bold; color: #334155; }
    .badge { display: inline-flex; align-items: center; gap: 4px; padding: 3px 10px; border-radius: 12px; font-size: 10.5pt; border: 1px solid #CBD5E1; background: #F8FAFC; color: #475569; }
    .badge strong { color: #0F172A; }
    .badge-sick { border-color: #FED7AA; background: #FFF7ED; color: #C2410C; }
    .badge-perm { border-color: #BAE6FD; background: #F0F9FF; color: #0369A1; }
    .badge-absent { border-color: #FECACA; background: #FEF2F2; color: #B91C1C; }
    .homeroom-note-card { background: #FAF5FF; border: 1px solid #E9D5FF; border-left: 4px solid #8B5CF6; border-radius: 6px; padding: 10px 14px; margin-bottom: 8px; }
    .note-label { font-weight: bold; color: #6B21A8; font-size: 11pt; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 3px; }
    .note-content { font-size: 12pt; color: #3B0764; line-height: 1.5; font-style: italic; }
    .parent-reflection-card { background: #F0FDF4; border: 1px solid #BBF7D0; border-left: 4px solid #10B981; border-radius: 6px; padding: 10px 14px; margin-bottom: 8px; }
    .reflection-label { font-weight: bold; color: #047857; font-size: 11pt; text-transform: uppercase; letter-spacing: 0.5px; margin-bottom: 3px; }
    .reflection-content { font-size: 12pt; color: #064E3B; line-height: 1.5; }
    .footer-sigs-wrap { margin-top: 20px; text-align: center; font-size: 12pt; color: #0F172A; page-break-inside: avoid; break-inside: avoid; }
    .footer-sigs-row1 { display: grid; grid-template-columns: 1fr 1fr; gap: 16px; text-align: center; page-break-inside: avoid; break-inside: avoid; }
    .footer-sigs-row2 { margin-top: 16px; text-align: center; page-break-inside: avoid; break-inside: avoid; }
    .sig-line { margin: 0; line-height: 1.45; }
    .sig-space { height: 50px; }
    .sig-name { margin: 0; font-weight: 700; text-decoration: underline; }
    .sig-nip { font-size: 9.5pt; color: #334155; margin: 2px 0 0; }
    .no-print { position: fixed; bottom: 24px; right: 24px; background: #059669; color: #fff; border: none; border-radius: 10px; padding: 12px 20px; font-size: 14px; font-weight: bold; cursor: pointer; box-shadow: 0 4px 14px rgba(5,150,105,0.35); z-index: 999; }
    .no-print:hover { background: #047857; }
  </style>
</head>
<body>
  {{if and .ReportWatermarkEnabled (trimText .SchoolLogo)}}<img src="{{safeURL .SchoolLogo}}" class="report-logo-wm" alt="">{{end}}
  <div class="page-container">
    {{if and .ReportWatermarkEnabled (trimText .SchoolLogo)}}<div class="report-wm-layer" aria-hidden="true">{{range wmPages .}}<div class="report-wm-page"><img src="{{safeURL $.SchoolLogo}}" alt=""></div>{{end}}</div>{{end}}
    <div class="tk-header">
      {{if .SchoolLogo}}<img src="{{safeURL .SchoolLogo}}" class="school-logo" alt="Logo Sekolah">{{end}}
      <div class="tk-header-content">
        <h1>{{if .ReportTitle}}{{upper .ReportTitle}}{{else}}LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK{{end}}</h1>
        <h2>{{upper .SchoolName}}</h2>
        <p>{{.SchoolAddress}}{{if .SchoolNPSN}} | NPSN: {{.SchoolNPSN}}{{end}}</p>
      </div>
    </div>
    <div class="double-line"></div>

    <div class="biodata-box">
      <table class="biodata-grid">
        <tr>
          <td style="width:14%;">Nama</td>
          <td style="width:2%;">:</td>
          <td style="width:36%;"><strong>{{.StudentName}}</strong></td>
          <td style="width:16%;">Semester</td>
          <td style="width:2%;">:</td>
          <td style="width:30%;">{{if eq .Semester 1}}1 (Satu){{else if eq .Semester 2}}2 (Dua){{else}}{{.Semester}}{{end}}</td>
        </tr>
        <tr>
          <td>Kelompok</td>
          <td>:</td>
          <td><strong>{{.ClassName}}</strong></td>
          <td>Tahun Pelajaran</td>
          <td>:</td>
          <td><strong>{{.AcademicYear}}</strong></td>
        </tr>
        <tr>
          <td>Fase</td>
          <td>:</td>
          <td>Pondasi</td>
          <td>Status Rapor</td>
          <td>:</td>
          <td>{{.ReportStatus}}{{if .FinalizedAtStr}} ({{.FinalizedAtStr}}){{end}}</td>
        </tr>
      </table>
    </div>

    {{$hasNarratives := gt (len .Narratives) 0}}
    {{if $hasNarratives}}
    <div class="section-title">I. NILAI PERELEMEN</div>
    <div class="elements-table">
    {{range .Narratives}}
    <div class="element-card">
      <div class="box-header">{{upper .ElementName}}</div>
      <div class="box-narrative">{{with paragraphs .Text}}{{range .}}<p>{{.}}</p>{{end}}{{else}}-{{end}}</div>
      <div class="box-sub-header">LAMPIRAN {{upper .ElementName}}</div>
      <div class="photo-slots">
        {{range .PhotoSlots}}
        <div class="photo-slot">
          {{if .DataURL}}
            <div class="photo-frame">
              <img src="{{.DataURL}}" alt="{{.Caption}}"/>
            </div>
            {{if .Caption}}<div class="caption">{{.Caption}}</div>{{end}}
          {{end}}
        </div>
        {{end}}
      </div>
    </div>
    {{end}}
    </div>
    {{end}}

    {{range $gIdx, $group := .Groups}}
    <div class="section-title">{{narrativeSectionNo $hasNarratives $gIdx}}. {{upper $group.GroupName}}</div>
    {{if $group.IsMatrix}}
    {{if gt (len $group.MatrixTables) 0}}
    {{range $tbl := $group.MatrixTables}}
    <table class="report-table">
      <thead>
        <tr>
          <th rowspan="2" class="col-no">No</th>
          <th rowspan="2">CAPAIAN {{upper $group.GroupName}}</th>
          <th colspan="{{optCount $tbl.Options}}">NILAI</th>
        </tr>
        <tr>
          {{range $tbl.Options}}
          <th class="col-opt">{{upper .}}</th>
          {{end}}
        </tr>
      </thead>
      <tbody>
        {{range $block := $tbl.ParentBlocks}}
          {{if $block.HasTitle}}
          <tr class="parent-row">
            <td rowspan="{{inc (len $block.Children)}}" class="col-no">{{$block.No}}</td>
            <td class="parent-title">{{$block.Title}}</td>
            {{range $tbl.Options}}<td></td>{{end}}
          </tr>
          {{range $child := $block.Children}}
          <tr>
            <td>{{$child.Subject}}</td>
            {{range $opt := $tbl.Options}}
            <td class="checkmark">{{if eqFold $child.FinalScoreStr $opt}}&#10003;{{end}}</td>
            {{end}}
          </tr>
          {{end}}
          {{else}}
          {{range $cIdx, $child := $block.Children}}
          <tr>
            {{if eq $cIdx 0}}<td rowspan="{{len $block.Children}}" class="col-no">{{$block.No}}</td>{{end}}
            <td>{{$child.Subject}}</td>
            {{range $opt := $tbl.Options}}
            <td class="checkmark">{{if eqFold $child.FinalScoreStr $opt}}&#10003;{{end}}</td>
            {{end}}
          </tr>
          {{end}}
          {{end}}
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{else}}
    <table class="report-table">
      <thead>
        <tr>
          <th rowspan="2" class="col-no">No</th>
          <th rowspan="2">CAPAIAN {{upper $group.GroupName}}</th>
          <th colspan="{{optCount $group.Options}}">NILAI</th>
        </tr>
        <tr>
          {{range $group.Options}}
          <th class="col-opt">{{upper .}}</th>
          {{end}}
        </tr>
      </thead>
      <tbody>
        {{range $block := $group.ParentBlocks}}
          {{if $block.HasTitle}}
          <tr class="parent-row">
            <td rowspan="{{inc (len $block.Children)}}" class="col-no">{{$block.No}}</td>
            <td class="parent-title">{{$block.Title}}</td>
            {{range $group.Options}}<td></td>{{end}}
          </tr>
          {{range $child := $block.Children}}
          <tr>
            <td>{{$child.Subject}}</td>
            {{range $opt := $group.Options}}
            <td class="checkmark">{{if eqFold $child.FinalScoreStr $opt}}&#10003;{{end}}</td>
            {{end}}
          </tr>
          {{end}}
          {{else}}
          {{range $cIdx, $child := $block.Children}}
          <tr>
            {{if eq $cIdx 0}}<td rowspan="{{len $block.Children}}" class="col-no">{{$block.No}}</td>{{end}}
            <td>{{$child.Subject}}</td>
            {{range $opt := $group.Options}}
            <td class="checkmark">{{if eqFold $child.FinalScoreStr $opt}}&#10003;{{end}}</td>
            {{end}}
          </tr>
          {{end}}
          {{end}}
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{else}}
    <table class="report-table">
      <thead>
        <tr>
          <th class="col-no">No</th>
          <th>Mata Pelajaran / Indikator</th>
          <th class="right" style="width:90px;">Nilai Akhir</th>
          <th class="center" style="width:70px;">Predikat</th>
          <th>Catatan</th>
        </tr>
      </thead>
      <tbody>
        {{range $idx, $row := $group.Rows}}
        <tr>
          <td class="col-no">{{inc $idx}}</td>
          <td>{{$row.Subject}}</td>
          <td class="right">{{printf "%.2f" $row.FinalScore}}</td>
          <td class="center">{{$row.Predicate}}</td>
          <td>{{$row.Notes}}</td>
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}
    {{end}}

    {{if not .IsTKFormat}}
    <p style="text-align:right; font-weight:bold; margin-top:4px;">Rata-rata: {{printf "%.2f" .Average}} | Ranking: {{.Rank}}</p>
    {{end}}

    {{if gt (len .HealthRows) 0}}
    <div class="section-title">KESEHATAN FISIK</div>
    <table class="report-table">
      <thead>
        <tr>
          <th class="col-no">NO</th>
          <th>PEMERIKSAAN KESEHATAN</th>
          <th class="col-opt">KURANG</th>
          <th class="col-opt">CUKUP</th>
          <th class="col-opt">BAIK</th>
        </tr>
      </thead>
      <tbody>
        {{range .HealthRows}}
        <tr>
          <td class="center">{{.No}}</td>
          <td>{{.Label}}</td>
          {{if .IsMetric}}
          <td colspan="3" class="center"><strong>{{.ValueStr}}</strong></td>
          {{else}}
          <td class="checkmark">{{if eq .Rating 1}}&#10003;{{end}}</td>
          <td class="checkmark">{{if eq .Rating 2}}&#10003;{{end}}</td>
          <td class="checkmark">{{if eq .Rating 3}}&#10003;{{end}}</td>
          {{end}}
        </tr>
        {{end}}
      </tbody>
    </table>
    {{end}}

    <div class="info-box">
      <div class="attendance-bar">
        <span class="att-title">Kehadiran:</span>
        <span class="badge badge-sick">Sakit: <strong>{{.SickDays}}</strong> hari</span>
        <span class="badge badge-perm">Izin: <strong>{{.PermissionDays}}</strong> hari</span>
        <span class="badge badge-absent">Alpha: <strong>{{.AbsentDays}}</strong> hari</span>
      </div>

      <div class="homeroom-note-card">
        <div class="note-label">Catatan Wali Kelas:</div>
        <div class="note-content">{{.HomeroomNote}}</div>
      </div>

      <div class="parent-reflection-card">
        <div class="reflection-label">Refleksi Orang Tua:</div>
        <div class="reflection-content" style="min-height: 96px;">{{if .ParentReflectionText}}{{.ParentReflectionText}}{{end}}</div>
      </div>
    </div>

    <div class="footer-sigs-wrap">
      <div class="footer-sigs-row1">
        <div>
          <p class="sig-line">Mengetahui :</p>
          <p class="sig-line">Orang Tua Siswa</p>
          <div class="sig-space"></div>
          <p class="sig-name"><u><strong>{{.ParentName}}</strong></u></p>
        </div>
        <div>
          <p class="sig-line">{{.ReportPlace}}, {{.ReportDate}}</p>
          <p class="sig-line">Wali Kelas</p>
          <div class="sig-space"></div>
          <p class="sig-name"><u><strong>{{.HomeroomTeach}}</strong></u></p>
          {{if trimText .HomeroomTeachNIP}}<p class="sig-nip">NIP. {{trimText .HomeroomTeachNIP}}</p>{{end}}
        </div>
      </div>
      <div class="footer-sigs-row2">
        <p class="sig-line">Mengetahui :</p>
        <p class="sig-line">{{if trimText .SchoolName}}Kepala {{trimText .SchoolName}}{{else}}Kepala Sekolah{{end}}</p>
        <div class="sig-space"></div>
        <p class="sig-name"><u><strong>{{.PrincipalName}}</strong></u></p>
        {{if trimText .PrincipalNIP}}<p class="sig-nip">NIP. {{trimText .PrincipalNIP}}</p>{{end}}
      </div>
    </div>
  </div>
  <button class="no-print" onclick="window.print()">🖨️ Cetak / Simpan PDF</button>
</body>
</html>`))

func (r *reportRepository) PreviewReportCardStudentHTML(c *gin.Context) {
	paper, paperErr := parseReportPaperSize(c.Query("paper"))
	if paperErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paperErr.Error()})
		return
	}
	resolved, status, err := r.resolveKurmerReportForStudent(c.Param("student_id"), c)
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	if resolved.IsFinalized && !resolved.SnapshotVerified {
		c.JSON(http.StatusConflict, gin.H{"error": "report snapshot integrity verification failed"})
		return
	}
	if resolved.IsKurmer {
		htmlOut, renderErr := renderKurmerV2HTML(resolved.Report, paper)
		if renderErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render report preview"})
			return
		}
		setNoStoreReportHeaders(c)
		c.Header("Content-Type", "text/html; charset=utf-8")
		_, _ = c.Writer.WriteString(htmlOut)
		return
	}

	view, status, err := r.buildReportView(c.Param("student_id"), c)
	if err != nil {
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	setNoStoreReportHeaders(c)
	c.Header("Content-Type", "text/html; charset=utf-8")
	if err := reportTemplate.Execute(c.Writer, view); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to render report preview"})
	}
}

func predicate(score float64) string {
	switch {
	case score >= 90:
		return "A"
	case score >= 80:
		return "B"
	case score >= 70:
		return "C"
	default:
		return "D"
	}
}

func healthRatingLabel(value int) string {
	if value < 0 || value > 3 {
		value = 0
	}
	return []string{"Belum diisi", "Kurang", "Cukup", "Baik"}[value]
}

var healthChecklistLabels = [10]string{
	"Status Gizi",
	"Kepala / Rambut",
	"Mata/ Penglihatan",
	"Pendengaran / Telinga",
	"Hidung",
	"Mulut/ Gigi",
	"Kulit",
	"Kuku",
	"Kebersihan Badan",
	"Kebersihan Pakaian",
}

// formatHealthMetric renders a physical measurement the way it appears on the
// printed report card: integer values lose their decimal part ("12 KG") while
// fractional values keep it ("12.5 KG"). Missing/non-positive values show "-".
func formatHealthMetric(value *float64, unit string) string {
	if value == nil || *value <= 0 {
		return "-"
	}
	return strconv.FormatFloat(*value, 'f', -1, 64) + " " + unit
}

// buildReportHealthRows converts the latest health examination record into the
// 13 rows of the KESEHATAN FISIK matrix. Empty records produce no rows so the
// section is omitted from the report entirely.
func buildReportHealthRows(item models.StudentHealthExamination) []reportHealthRow {
	ratings := [10]int{
		item.NutritionStatus, item.HairHead, item.VisionEyes, item.HearingEars, item.Nose,
		item.MouthTeeth, item.Skin, item.Nails, item.BodyHygiene, item.ClothingHygiene,
	}
	hasData := item.WeightKg != nil || item.HeightCm != nil || item.HeadCircumference != nil
	for _, rating := range ratings {
		if rating > 0 {
			hasData = true
			break
		}
	}
	if !hasData {
		return nil
	}

	rows := make([]reportHealthRow, 0, 13)
	for i, label := range healthChecklistLabels {
		rows = append(rows, reportHealthRow{No: i + 1, Label: label, Rating: ratings[i]})
	}
	rows = append(rows,
		reportHealthRow{No: 11, Label: "Berat Badan", IsMetric: true, ValueStr: formatHealthMetric(item.WeightKg, "KG")},
		reportHealthRow{No: 12, Label: "Tinggi Badan", IsMetric: true, ValueStr: formatHealthMetric(item.HeightCm, "cm")},
		reportHealthRow{No: 13, Label: "Lingkar Kepala", IsMetric: true, ValueStr: formatHealthMetric(item.HeadCircumference, "cm")},
	)
	return rows
}

// healthRowsFromSnapshot derives the checklist rows from the human-readable
// Health field stored in older finalized snapshots (which predate HealthRows).
// Finalized report cards must render from the snapshot, never from live data.
func healthRowsFromSnapshot(health []reportHealthView) []reportHealthRow {
	if len(health) == 0 {
		return nil
	}
	latest := health[0]
	for _, item := range health {
		if item.Period >= latest.Period {
			latest = item
		}
	}

	ratings := [10]int{}
	for i, part := range strings.Split(latest.Ratings, ";") {
		if i >= len(ratings) {
			break
		}
		lower := strings.ToLower(strings.TrimSpace(part))
		switch {
		case strings.HasSuffix(lower, "kurang"):
			ratings[i] = 1
		case strings.HasSuffix(lower, "cukup"):
			ratings[i] = 2
		case strings.HasSuffix(lower, "baik"):
			ratings[i] = 3
		}
	}

	metrics := map[string]string{}
	for _, part := range strings.Split(latest.Measurements, ";") {
		fields := strings.Fields(part)
		if len(fields) < 2 {
			continue
		}
		unit := strings.ToLower(fields[len(fields)-1])
		if unit == "kg" {
			unit = "KG"
		}
		value := fields[len(fields)-2]
		switch strings.ToLower(fields[0]) {
		case "bb":
			metrics["BB"] = value + " " + unit
		case "tb":
			metrics["TB"] = value + " " + unit
		case "lk":
			metrics["LK"] = value + " " + unit
		}
	}

	hasData := len(metrics) > 0
	for _, rating := range ratings {
		if rating > 0 {
			hasData = true
			break
		}
	}
	if !hasData {
		return nil
	}

	rows := make([]reportHealthRow, 0, 13)
	for i, label := range healthChecklistLabels {
		rows = append(rows, reportHealthRow{No: i + 1, Label: label, Rating: ratings[i]})
	}
	rows = append(rows,
		reportHealthRow{No: 11, Label: "Berat Badan", IsMetric: true, ValueStr: firstNonEmpty(metrics["BB"], "-")},
		reportHealthRow{No: 12, Label: "Tinggi Badan", IsMetric: true, ValueStr: firstNonEmpty(metrics["TB"], "-")},
		reportHealthRow{No: 13, Label: "Lingkar Kepala", IsMetric: true, ValueStr: firstNonEmpty(metrics["LK"], "-")},
	)
	return rows
}

func evidenceDataURL(item models.StudentEvidence) template.URL {
	data, ok := readSafeLocalImageBytes(item.FilePath)
	if !ok {
		return ""
	}
	mime := strings.TrimSpace(item.MimeType)
	if mime == "" || mime == "image/png" {
		// Some older uploads were stored with a generic/incorrect MIME type.
		// Trust the stored extension so WebP/JPEG data URLs are rendered by
		// browsers instead of being rejected as a mismatched PNG payload.
		ext := strings.ToLower(filepath.Ext(item.FilePath))
		if ext == ".webp" {
			mime = "image/webp"
		} else if ext == ".jpg" || ext == ".jpeg" {
			mime = "image/jpeg"
		}
	}
	if mime == "" {
		mime = "image/png"
	}
	return template.URL("data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data))
}

// embedPDFImageBytes registers and draws an image from raw bytes. The bundled
// gofpdf only embeds JPEG/PNG/GIF natively, so WebP (and any other decodable
// format) is transcoded to JPEG in memory. Undecodable, SVG, or bomb payloads
// are rejected before decode: handing them to gofpdf would set a sticky error
// or allocate excessive memory.
func embedPDFImageBytes(pdf *gofpdf.Fpdf, raw []byte, x, y, w, h float64) bool {
	if pdf == nil || pdf.Err() || len(raw) == 0 || len(raw) > docxMaxLocalImgBytes || isLikelySVG(raw) {
		return false
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !isValidReportImageConfig(cfg) {
		return false
	}
	data := raw
	imgType := ""
	switch http.DetectContentType(raw) {
	case "image/jpeg":
		imgType = "JPEG"
	case "image/png":
		imgType = "PNG"
	case "image/gif":
		imgType = "GIF"
	default:
		// The webp decoder is registered by the blank import above. Re-encode
		// through JPEG so browsers' compressed uploads (image/webp, .webp)
		// appear in the PDF just as they do in the HTML preview.
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return false
		}
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err != nil {
			return false
		}
		data = buf.Bytes()
		imgType = "JPEG"
	}
	// A deterministic name lets gofpdf reuse an image registered earlier in the
	// same document instead of duplicating its data on every photo slot.
	name := "pdf_img_" + fmt.Sprintf("%x", sha256.Sum256(data))[:16]
	opt := gofpdf.ImageOptions{ImageType: imgType, ReadDpi: false}
	info := pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(data))
	if info == nil || pdf.Err() {
		pdf.ClearError()
		if imgType != "JPEG" {
			if img, _, err := image.Decode(bytes.NewReader(raw)); err == nil {
				var buf bytes.Buffer
				if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 88}); err == nil {
					data = buf.Bytes()
					imgType = "JPEG"
					name = "pdf_img_" + fmt.Sprintf("%x", sha256.Sum256(data))[:16]
					opt = gofpdf.ImageOptions{ImageType: imgType, ReadDpi: false}
					info = pdf.RegisterImageOptionsReader(name, opt, bytes.NewReader(data))
					if info != nil && !pdf.Err() {
						pdf.ImageOptions(name, x, y, w, h, false, opt, 0, "")
						return true
					}
					pdf.ClearError()
				}
			}
		}
		return false
	}
	pdf.ImageOptions(name, x, y, w, h, false, opt, 0, "")
	return true
}

func embedBase64PDFImage(pdf *gofpdf.Fpdf, b64 string, x, y, w, h float64) bool {
	raw, ok := decodeSafeReportImageBytes(b64)
	if !ok {
		return false
	}
	return embedPDFImageBytes(pdf, raw, x, y, w, h)
}

// drawReportPageLogoWatermark draws the school logo centered and translucent
// on a report page when enabled for the school. gofpdf calls this from the
// page-header hook, so it runs on every page including automatic page breaks.
// All graphic state is saved and restored so the watermark cannot affect
// report content. Unparseable, SVG, or bomb logos are skipped without setting an error.
func drawReportPageLogoWatermark(pdf *gofpdf.Fpdf, logo string, enabled bool) {
	if pdf == nil || !enabled || strings.TrimSpace(logo) == "" {
		return
	}
	raw, ok := decodeSafeReportImageBytes(logo)
	if !ok || len(raw) == 0 || len(raw) > docxMaxLocalImgBytes || isLikelySVG(raw) {
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || !isValidReportImageConfig(cfg) {
		return
	}
	boxW, boxH := 85.0, 85.0
	drawW, drawH := boxW, boxH
	ratio := float64(cfg.Width) / float64(cfg.Height)
	if ratio >= 1 {
		drawW = boxW
		drawH = boxW / ratio
	} else {
		drawH = boxH
		drawW = boxH * ratio
	}
	x := (210.0 - drawW) / 2.0
	y := (297.0 - drawH) / 2.0

	oldX, oldY := pdf.GetXY()
	drawR, drawG, drawB := pdf.GetDrawColor()
	fillR, fillG, fillB := pdf.GetFillColor()
	textR, textG, textB := pdf.GetTextColor()
	oldAlpha, oldBlend := pdf.GetAlpha()

	pdf.SetAlpha(0.12, "Normal")
	embedPDFImageBytes(pdf, raw, x, y, drawW, drawH)

	pdf.SetAlpha(oldAlpha, oldBlend)
	pdf.SetDrawColor(drawR, drawG, drawB)
	pdf.SetFillColor(fillR, fillG, fillB)
	pdf.SetTextColor(textR, textG, textB)
	pdf.SetXY(oldX, oldY)
}

func (r *reportRepository) PrintReportCardClassPDF(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == auth.RoleSiswa || role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	paper, paperErr := parseReportPaperSize(c.Query("paper"))
	if paperErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paperErr.Error()})
		return
	}

	classID, err := resolveClassID(r.DB, schoolID, c.Param("class_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !auth.IsSchoolOversightRole(role) {
		if !requireClassAccess(r.DB, c, classID) {
			return
		}
	}

	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}

	var students []models.Student
	query := r.DB.Where("class_id = ?", classID)
	if role != "super_admin" {
		query = query.Where("school_id = ?", *schoolID)
	}
	if err := query.Order("nama asc, created_at asc").Find(&students).Error; err != nil || len(students) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class students not found"})
		return
	}

	pdf := newReportFpdf(paper)
	for _, s := range students {
		resolved, status, resErr := r.resolveKurmerReportForStudent(s.ID, c)
		if resErr != nil {
			if status == http.StatusInternalServerError || status == http.StatusConflict || status == http.StatusForbidden {
				c.JSON(status, gin.H{"error": resErr.Error()})
				return
			}
			continue
		}
		if resolved.IsFinalized && !resolved.SnapshotVerified {
			c.JSON(http.StatusConflict, gin.H{"error": "report snapshot integrity verification failed"})
			return
		}
		if resolved.IsKurmer {
			renderKurmerV2PDF(pdf, resolved.Report, paper)
			continue
		}
		view, _, err := r.buildReportView(s.ID, c)
		if err != nil {
			continue
		}
		r.renderStudentReportPDF(pdf, view)
	}

	filename := fmt.Sprintf("rapor_kelas_%s_s%d_%s.pdf", classID, semester, academicYear)
	setNoStoreReportHeaders(c)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_ = pdf.Output(c.Writer)
}

func (r *reportRepository) PrintReportCardStudentPDF(c *gin.Context) {
	_, _, ok := requireTenant(c)
	if !ok {
		return
	}
	paper, paperErr := parseReportPaperSize(c.Query("paper"))
	if paperErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": paperErr.Error()})
		return
	}

	studentID := c.Param("student_id")
	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}

	resolved, status, resErr := r.resolveKurmerReportForStudent(studentID, c)
	if resErr != nil {
		c.JSON(status, gin.H{"error": resErr.Error()})
		return
	}
	if resolved.IsFinalized && !resolved.SnapshotVerified {
		c.JSON(http.StatusConflict, gin.H{"error": "report snapshot integrity verification failed"})
		return
	}
	pdf := newReportFpdf(paper)
	if resolved.IsKurmer {
		renderKurmerV2PDF(pdf, resolved.Report, paper)
	} else {
		view, _, err := r.buildReportView(studentID, c)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "student report not found"})
			return
		}
		r.renderStudentReportPDF(pdf, view)
	}

	filename := fmt.Sprintf("rapor_siswa_%s_s%d_%s.pdf", studentID, semester, academicYear)
	setNoStoreReportHeaders(c)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_ = pdf.Output(c.Writer)
}

func missingRequiredSchoolProfileFields(school models.School) []string {
	idKey := "npsn"
	idVal := school.NPSN
	if strings.EqualFold(strings.TrimSpace(school.UnitType), "RA") {
		idKey = "nsm"
		idVal = school.NSM
	}

	required := []struct {
		key   string
		value string
	}{
		{"name", school.Name},
		{idKey, idVal},
		{"unit_type", school.UnitType},
		{"phone", school.Phone},
		{"province", school.Province},
		{"postal_code", school.PostalCode},
		{"foundation", school.Foundation},
		{"report_place", school.ReportPlace},
		{"report_date", school.ReportDate},
		{"address", school.Address},
		{"principal_name", school.PrincipalName},
	}
	missing := []string{}
	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			missing = append(missing, item.key)
		}
	}
	return missing
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func (r *reportRepository) PrintPAIStudentPDF(c *gin.Context) {
	r.printCategoryStudentPDF(c, "pai", "Muatan Pendidikan Agama Islam (PAI)", "LAPORAN MUATAN PENDIDIKAN AGAMA ISLAM (PAI)", "rapor_pai_")
}

func (r *reportRepository) PrintPPRAStudentPDF(c *gin.Context) {
	r.printCategoryStudentPDF(c, "ppra", "Profil Pelajar Rahmatan lil 'Alamin (PPRA)", "LAPORAN PROFIL PELAJAR RAHMATAN LIL 'ALAMIN (PPRA)", "rapor_ppra_")
}

func (r *reportRepository) PrintMulokStudentPDF(c *gin.Context) {
	r.printCategoryStudentPDF(c, "local_content", "Muatan Lokal", "LAPORAN MUATAN LOKAL", "rapor_mulok_")
}

func (r *reportRepository) PrintExtracurricularStudentPDF(c *gin.Context) {
	r.printCategoryStudentPDF(c, "extracurricular", "Ekstrakurikuler", "LAPORAN EKSTRAKURIKULER", "rapor_ekstrakurikuler_")
}

// prettifyReportCategoryName provides sensible Indonesian defaults for the
// well-known report categories when no report_categories row is configured.
func prettifyReportCategoryName(category string) string {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "local_content", "mulok", "muatan_lokal":
		return "Muatan Lokal"
	case "extracurricular", "ekstrakurikuler":
		return "Ekstrakurikuler"
	case "foundation_element", "elemen_fase_pondasi":
		return "Elemen Fase Pondasi"
	case "pai":
		return "Muatan Pendidikan Agama Islam (PAI)"
	case "ppra":
		return "Profil Pelajar Rahmatan lil 'Alamin (PPRA)"
	case "graduate_profile":
		return "Profil Pelajar Pancasila"
	case "kokurikuler":
		return "Kokurikuler"
	}
	words := strings.Fields(strings.ReplaceAll(category, "_", " "))
	if len(words) == 0 {
		return strings.ToUpper(category)
	}
	for i, word := range words {
		runes := []rune(word)
		runes[0] = unicode.ToUpper(runes[0])
		words[i] = string(runes)
	}
	return strings.Join(words, " ")
}

// resolveReportCategory maps the URL category to the category code stored on
// books and resolves its display name. "mulok" is an alias of "local_content"
// so both URLs render exactly the same report. The display name is looked up
// in report_categories (scoped to the authenticated school) and falls back to
// a prettified name when no master row exists.
func (r *reportRepository) resolveReportCategory(c *gin.Context, schoolID *string, raw string) (dataCategory, displayName string) {
	raw = strings.TrimSpace(raw)
	key := strings.ToLower(raw)
	switch key {
	case "mulok", "muatan_lokal":
		dataCategory = "local_content"
	case "ekstrakurikuler":
		dataCategory = "extracurricular"
	default:
		dataCategory = key
	}
	displayName = prettifyReportCategoryName(dataCategory)

	if schoolID != nil && strings.TrimSpace(*schoolID) != "" && r.DB != nil {
		var row models.ReportCategory
		for _, code := range []string{raw, key, dataCategory} {
			if code == "" {
				continue
			}
			if err := r.DB.Where("school_id = ? AND code = ?", *schoolID, code).First(&row).Error(); err == nil {
				if name := strings.TrimSpace(row.Name); name != "" {
					displayName = name
					break
				}
			}
		}
	}
	return dataCategory, displayName
}

// filterCategoryReportGroups keeps only graded rows that belong to a category.
// Element/sub-element rows share the same category but are structural, so only
// leaf assessment rows (indicator or learning_objective) are retained.
func filterCategoryReportGroups(groups []ReportGroupData, category, groupName string) []ReportGroupData {
	filtered := make([]ReportGroupData, 0, len(groups))
	for _, group := range groups {
		rows := []reportRow{}
		for _, row := range group.Rows {
			if row.Category != category {
				continue
			}
			if row.NodeType != "indicator" && row.NodeType != "learning_objective" {
				continue
			}
			rows = append(rows, row)
		}
		if len(rows) > 0 {
			filtered = append(filtered, ReportGroupData{GroupName: groupName, Rows: rows})
		}
	}
	return filtered
}

// PrintDynamicCategoryStudentPDF renders a single-student PDF for any report
// category supplied in the URL (e.g. local_content, mulok, extracurricular,
// foundation_element, pai, ppra, or a custom report_categories code).
func (r *reportRepository) PrintDynamicCategoryStudentPDF(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	rawCategory := c.Param("category")
	dataCategory, categoryName := r.resolveReportCategory(c, schoolID, rawCategory)
	reportTitle := "LAPORAN " + strings.ToUpper(categoryName)
	filenamePrefix := "rapor_" + rawCategory + "_"
	r.printCategoryStudentPDF(c, dataCategory, categoryName, reportTitle, filenamePrefix)
}

// PrintDynamicCategoryClassPDF bulk-renders the category PDF for every student
// in a class. Students without grades for this category/term are skipped.
func (r *reportRepository) PrintDynamicCategoryClassPDF(c *gin.Context) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role == auth.RoleSiswa || role == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	rawCategory := c.Param("category")
	dataCategory, categoryName := r.resolveReportCategory(c, schoolID, rawCategory)

	classID, err := resolveClassID(r.DB, schoolID, c.Param("class_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !auth.IsSchoolOversightRole(role) {
		if !requireClassAccess(r.DB, c, classID) {
			return
		}
	}
	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}

	var students []models.Student
	query := r.DB.Where("class_id = ?", classID)
	if role != "super_admin" {
		query = query.Where("school_id = ?", *schoolID)
	}
	if err := query.Order("nama asc, created_at asc").Find(&students).Error; err != nil || len(students) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "class students not found"})
		return
	}

	reportTitle := "LAPORAN " + strings.ToUpper(categoryName)
	pdf := gofpdf.New("P", "mm", "A4", "")
	rendered := 0
	for _, student := range students {
		view, _, viewErr := r.buildReportView(student.ID, c)
		if viewErr != nil {
			continue
		}
		filtered := filterCategoryReportGroups(view.Groups, dataCategory, categoryName)
		if len(filtered) == 0 {
			continue
		}
		view.Groups = filtered
		view.Narratives = nil
		view.Health = nil
		view.ReportTitle = reportTitle
		normalizeReportView(&view)
		r.renderStudentReportPDF(pdf, view)
		rendered++
	}
	if rendered == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": strings.ToUpper(dataCategory) + " grades not found for this class and term"})
		return
	}

	filename := fmt.Sprintf("rapor_%s_kelas_%s_s%d_%s.pdf", rawCategory, classID, semester, academicYear)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filename))
	_ = pdf.Output(c.Writer)
}

func (r *reportRepository) printCategoryStudentPDF(c *gin.Context, category, groupName, reportTitle, filenamePrefix string) {
	_, _, ok := requireTenant(c)
	if !ok {
		return
	}
	view, _, err := r.buildReportView(c.Param("student_id"), c)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "student " + strings.ToUpper(category) + " report not found"})
		return
	}
	filtered := filterCategoryReportGroups(view.Groups, category, groupName)
	if len(filtered) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": strings.ToUpper(category) + " grades not found for this term"})
		return
	}
	view.Groups = filtered
	view.Narratives = nil
	view.Health = nil
	view.ReportTitle = reportTitle
	normalizeReportView(&view)
	pdf := gofpdf.New("P", "mm", "A4", "")
	r.renderStudentReportPDF(pdf, view)
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf("inline; filename=%q", filenamePrefix+c.Param("student_id")+".pdf"))
	_ = pdf.Output(c.Writer)
}

var errReportAuditWrite = errors.New("report audit write failed")

func (r *reportRepository) FinalizeReportCardsByClass(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}
	if schoolID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "school_id is required"})
		return
	}

	ctxDB := requestDB(r.DB, c)
	actor, actorOK := resolveActor(ctxDB, c)
	if !actorOK {
		return
	}
	classID, err := resolveClassID(ctxDB, schoolID, c.Param("class_id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	allowed, authErr := CanManageHomeroomClass(ctxDB, actor, classID)
	if authErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to verify homeroom authorization"})
		return
	}
	if !allowed {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden: homeroom teacher or admin required for this class"})
		return
	}

	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}

	checklist, err := buildReportChecklist(ctxDB, schoolID, classID, academicYear, semester)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to build report checklist"})
		return
	}
	if checklist.Total == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "no enrollments found for this class and term"})
		return
	}
	if checklist.ReadyCount != checklist.Total {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "report checklist is incomplete", "data": checklist})
		return
	}

	var school models.School
	isKurmer := false
	if err := ctxDB.Where("id = ?", *schoolID).First(&school).Error(); err == nil && isKurmerSchool(school) {
		isKurmer = true
	}

	var enrollments []models.StudentEnrollment
	ctxDB.Where("school_id = ? AND class_id = ? AND academic_year = ? AND semester = ? AND is_active = ?", *schoolID, classID, academicYear, semester, true).Find(&enrollments)

	finalizedCount := 0
	now := time.Now().UTC()

	if isKurmer {
		seenStudent := make(map[string]bool, len(enrollments))
		for _, enrollment := range enrollments {
			if seenStudent[enrollment.StudentID] {
				continue
			}
			seenStudent[enrollment.StudentID] = true

			var student models.Student
			if err := ctxDB.Where("id = ? AND school_id = ?", enrollment.StudentID, *schoolID).First(&student).Error(); err != nil {
				continue
			}

			snap, snapErr := buildLiveKurmerSnapshotV2(ctxDB, school, student, academicYear, semester, models.ReportCardFinalized, &now)
			if snapErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to compile v2 report snapshot"})
				return
			}
			snapshot, marshalErr := json.Marshal(snap)
			if marshalErr != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to marshal v2 report snapshot"})
				return
			}
			hash := fmt.Sprintf("%x", sha256.Sum256(snapshot))
			alreadyFinalized := false
			finalizedReportID := ""
			mutationErr := ctxDB.Transaction(func(tx database.Database) error {
				var reportCard models.ReportCard
				lookupErr := tx.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?", *schoolID, enrollment.StudentID, semester, academicYear).First(&reportCard).Error()
				if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
					return lookupErr
				}
				if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
					reportCard = models.ReportCard{
						SchoolID:        schoolID,
						StudentID:       enrollment.StudentID,
						Semester:        semester,
						AcademicYear:    academicYear,
						Status:          models.ReportCardFinalized,
						FinalizedAt:     &now,
						Snapshot:        snapshot,
						SnapshotHash:    hash,
						SnapshotVersion: 2,
					}
					if err := tx.Create(&reportCard).Error; err != nil {
						return err
					}
					finalizedReportID = reportCard.ID
					if err := writeAuditLogChecked(tx, c, models.AuditLog{
						SchoolID:     schoolID,
						Action:       "report_finalized",
						EntityType:   "report_card",
						EntityID:     reportCard.ID,
						StudentID:    studentIDPtr(enrollment.StudentID),
						Semester:     semester,
						AcademicYear: academicYear,
						AfterJSON: auditJSON(map[string]interface{}{
							"status":           reportCard.Status,
							"snapshot_hash":    reportCard.SnapshotHash,
							"snapshot_version": reportCard.SnapshotVersion,
						}),
					}); err != nil {
						return fmt.Errorf("%w: %v", errReportAuditWrite, err)
					}
					return nil
				}
				if reportCard.Status == models.ReportCardFinalized {
					alreadyFinalized = true
					return nil
				}
				before := reportCard
				if err := tx.Model(&models.ReportCard{}).
					Where("id = ? AND school_id = ?", reportCard.ID, *schoolID).
					Updates(map[string]interface{}{
						"status":           models.ReportCardFinalized,
						"finalized_at":     &now,
						"snapshot":         snapshot,
						"snapshot_hash":    hash,
						"snapshot_version": 2,
					}).Error; err != nil {
					return err
				}
				finalizedReportID = reportCard.ID
				if err := writeAuditLogChecked(tx, c, models.AuditLog{
					SchoolID:     schoolID,
					Action:       "report_finalized",
					EntityType:   "report_card",
					EntityID:     reportCard.ID,
					StudentID:    studentIDPtr(enrollment.StudentID),
					Semester:     semester,
					AcademicYear: academicYear,
					BeforeJSON: auditJSON(map[string]interface{}{
						"status":           before.Status,
						"snapshot_hash":    before.SnapshotHash,
						"snapshot_version": before.SnapshotVersion,
					}),
					AfterJSON: auditJSON(map[string]interface{}{
						"status":           models.ReportCardFinalized,
						"snapshot_hash":    hash,
						"snapshot_version": 2,
					}),
				}); err != nil {
					return fmt.Errorf("%w: %v", errReportAuditWrite, err)
				}
				return nil
			})
			if mutationErr != nil {
				if errors.Is(mutationErr, errReportAuditWrite) {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write report finalization audit log"})
				} else {
					c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to finalize report card"})
				}
				return
			}
			if !alreadyFinalized {
				finalizedCount++
				NotifyStudentAndParents(ctxDB, *schoolID, enrollment.StudentID, true, NotificationPayload{
					Category:   models.NotificationCategoryReportFinalized,
					Title:      fmt.Sprintf("Rapor Semester %d (%s) telah difinalisasi", semester, academicYear),
					Body:       fmt.Sprintf("Rapor %s untuk Semester %d Tahun Ajaran %s telah resmi difinalisasi dan siap dilihat.", student.Nama, semester, academicYear),
					EntityType: "report_card",
					EntityID:   finalizedReportID,
					ActionURL:  "/reports",
					Metadata: map[string]any{
						"report_card_id":   finalizedReportID,
						"student_id":       enrollment.StudentID,
						"academic_year":    academicYear,
						"semester":         semester,
						"snapshot_version": 2,
					},
				})
			}
		}
		if r.Cache != nil && schoolID != nil {
			_ = r.Cache.Invalidate(c.Request.Context(), *schoolID, cache.NamespaceDashboard)
		}
		c.JSON(http.StatusOK, gin.H{"data": gin.H{"finalized_count": finalizedCount, "snapshot_version": 2}})
		return
	}

	for _, enrollment := range enrollments {
		var grades []models.Grade
		r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?", *schoolID, enrollment.StudentID, academicYear, semester).Find(&grades)
		if len(grades) == 0 {
			continue
		}
		var attendance models.Attendance
		if err := r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?", *schoolID, enrollment.StudentID, academicYear, semester).First(&attendance).Error(); err != nil {
			continue
		}
		var note models.ReportNote
		if err := r.DB.Where("school_id = ? AND student_id = ? AND academic_year = ? AND semester = ?", *schoolID, enrollment.StudentID, academicYear, semester).First(&note).Error(); err != nil {
			continue
		}

		var reportCard models.ReportCard
		view, _, viewErr := r.buildReportView(enrollment.StudentID, c)
		if viewErr != nil {
			continue
		}
		view.ReportStatus = string(models.ReportCardFinalized)
		view.FinalizedAtStr = now.Format("2006-01-02 15:04")
		snapshot, marshalErr := json.Marshal(view)
		if marshalErr != nil {
			continue
		}
		hash := fmt.Sprintf("%x", sha256.Sum256(snapshot))
		var mutationErr error
		alreadyFinalized := false
		mutationErr = r.DB.Transaction(func(tx database.Database) error {
			lookupErr := tx.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ?", *schoolID, enrollment.StudentID, semester, academicYear).First(&reportCard).Error()
			if lookupErr != nil && !errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				return lookupErr
			}
			if errors.Is(lookupErr, gorm.ErrRecordNotFound) {
				reportCard = models.ReportCard{SchoolID: schoolID, StudentID: enrollment.StudentID, Semester: semester, AcademicYear: academicYear, Status: models.ReportCardFinalized, FinalizedAt: &now, Snapshot: snapshot, SnapshotHash: hash, SnapshotVersion: 1}
				if err := tx.Create(&reportCard).Error; err != nil {
					return err
				}
				if err := writeAuditLogChecked(tx, c, models.AuditLog{SchoolID: schoolID, Action: "report_finalized", EntityType: "report_card", EntityID: reportCard.ID, StudentID: studentIDPtr(enrollment.StudentID), Semester: semester, AcademicYear: academicYear, AfterJSON: auditJSON(map[string]interface{}{"status": reportCard.Status, "snapshot_hash": reportCard.SnapshotHash, "snapshot_version": reportCard.SnapshotVersion})}); err != nil {
					return fmt.Errorf("%w: %v", errReportAuditWrite, err)
				}
				return nil
			}
			if reportCard.Status == models.ReportCardFinalized {
				alreadyFinalized = true
				return nil
			}
			before := reportCard
			if err := tx.Model(&reportCard).Updates(map[string]interface{}{"status": models.ReportCardFinalized, "finalized_at": &now, "snapshot": snapshot, "snapshot_hash": hash, "snapshot_version": 1}).Error; err != nil {
				return err
			}
			after := reportCard
			after.Status = models.ReportCardFinalized
			after.FinalizedAt = &now
			after.Snapshot = snapshot
			after.SnapshotHash = hash
			after.SnapshotVersion = 1
			if err := writeAuditLogChecked(tx, c, models.AuditLog{SchoolID: schoolID, Action: "report_finalized", EntityType: "report_card", EntityID: reportCard.ID, StudentID: studentIDPtr(enrollment.StudentID), Semester: semester, AcademicYear: academicYear, BeforeJSON: auditJSON(map[string]interface{}{"status": before.Status, "snapshot_hash": before.SnapshotHash, "snapshot_version": before.SnapshotVersion}), AfterJSON: auditJSON(map[string]interface{}{"status": after.Status, "snapshot_hash": after.SnapshotHash, "snapshot_version": after.SnapshotVersion})}); err != nil {
				return fmt.Errorf("%w: %v", errReportAuditWrite, err)
			}
			return nil
		})
		if mutationErr != nil {
			if errors.Is(mutationErr, errReportAuditWrite) {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to write report finalization audit log"})
			} else {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to finalize report card"})
			}
			return
		}
		if !alreadyFinalized {
			finalizedCount++
			NotifyStudentAndParents(ctxDB, *schoolID, enrollment.StudentID, true, NotificationPayload{
				Category:   models.NotificationCategoryReportFinalized,
				Title:      fmt.Sprintf("Rapor Semester %d (%s) telah difinalisasi", semester, academicYear),
				Body:       fmt.Sprintf("Rapor Semester %d Tahun Ajaran %s telah resmi difinalisasi dan siap dilihat.", semester, academicYear),
				EntityType: "report_card",
				EntityID:   reportCard.ID,
				ActionURL:  "/reports",
				Metadata: map[string]any{
					"report_card_id":   reportCard.ID,
					"student_id":       enrollment.StudentID,
					"academic_year":    academicYear,
					"semester":         semester,
					"snapshot_version": 1,
				},
			})
		}
	}

	if r.Cache != nil && schoolID != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), *schoolID, cache.NamespaceDashboard)
	}
	c.JSON(http.StatusOK, gin.H{"data": gin.H{"finalized_count": finalizedCount}})
}

type unlockReportCardInput struct {
	SchoolID *string `json:"school_id"`
	Reason   string  `json:"reason"`
}

func (r *reportRepository) UnlockFinalizedReportCard(c *gin.Context) {
	var input unlockReportCardInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "reason is required to unlock a finalized report card"})
		return
	}
	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}
	studentID := c.Param("student_id")
	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "academic_year is required"})
		return
	}
	var reportCard models.ReportCard
	if err := r.DB.Where("school_id = ? AND student_id = ? AND semester = ? AND academic_year = ? AND status = ?", *schoolID, studentID, semester, academicYear, models.ReportCardFinalized).First(&reportCard).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "finalized report card not found"})
		return
	}
	before := reportCard
	reportCard.Status = models.ReportCardDraft
	reportCard.FinalizedAt = nil
	if err := r.DB.Transaction(func(tx database.Database) error {
		if err := tx.Model(&models.ReportCard{}).Where("id = ? AND school_id = ? AND status = ?", before.ID, *schoolID, models.ReportCardFinalized).Updates(map[string]interface{}{"status": models.ReportCardDraft, "finalized_at": nil}).Error; err != nil {
			return err
		}
		return writeAuditLogChecked(tx, c, models.AuditLog{SchoolID: schoolID, Action: "report_unlocked", EntityType: "report_card", EntityID: before.ID, StudentID: studentIDPtr(studentID), Semester: semester, AcademicYear: academicYear, Reason: input.Reason, BeforeJSON: auditJSON(before), AfterJSON: auditJSON(reportCard)})
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to unlock report card"})
		return
	}
	if r.Cache != nil && schoolID != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), *schoolID, cache.NamespaceDashboard)
	}
	c.JSON(http.StatusOK, gin.H{"data": reportCard})
}

func buildParentBlocks(rows []reportRow) []reportParentBlock {
	var parentOrder []string
	parentMap := make(map[string][]reportRow)
	for _, row := range rows {
		p := strings.TrimSpace(row.ParentSubject)
		key := p
		if key == "" {
			key = "__single__" + row.Subject + fmt.Sprintf("_%d", row.No)
		}
		if _, exists := parentMap[key]; !exists {
			parentOrder = append(parentOrder, key)
		}
		parentMap[key] = append(parentMap[key], row)
	}

	blocks := make([]reportParentBlock, 0, len(parentOrder))
	for idx, key := range parentOrder {
		children := parentMap[key]
		p := strings.TrimSpace(children[0].ParentSubject)
		hasTitle := p != "" && !(len(children) == 1 && strings.EqualFold(p, strings.TrimSpace(children[0].Subject)))
		blocks = append(blocks, reportParentBlock{
			No:       idx + 1,
			Title:    p,
			HasTitle: hasTitle,
			Children: children,
		})
	}
	return blocks
}

func buildPhotoSlots(evidences []reportEvidenceView) []reportEvidenceView {
	slots := make([]reportEvidenceView, 3)
	for i := 0; i < 3 && i < len(evidences); i++ {
		slots[i] = evidences[i]
	}
	return slots
}

// lookupEvidence returns the first non-empty evidence list found for the given
// keys. Keys may be book IDs, root ancestor IDs or normalized element titles.
func lookupEvidence(byKey map[string][]reportEvidenceView, keys ...string) []reportEvidenceView {
	for _, key := range keys {
		if key == "" {
			continue
		}
		if evs := byKey[key]; len(evs) > 0 {
			return evs
		}
	}
	return nil
}

// narrativeEvidenceKeys lists the identifiers a narrative may be known by:
// its book (or parent book) id, then its raw/normalized title. Photos uploaded
// against a root element are indexed under each of these keys in buildReportView.
func narrativeEvidenceKeys(title, bookID string, ancestorIDs ...string) []string {
	keys := make([]string, 0, 4+len(ancestorIDs))
	for _, value := range append([]string{bookID}, ancestorIDs...) {
		if value = strings.TrimSpace(value); value != "" {
			keys = append(keys, value)
		}
	}
	for _, value := range []string{strings.ToLower(strings.TrimSpace(title)), normalizeNarrativeKey(title)} {
		if value != "" {
			keys = append(keys, value)
		}
	}
	return keys
}

// rootBookID walks the (preloaded) book parent chain to the root element so
// evidence attached to a root element can be reused by descendant rows.
func rootBookID(booksByID map[string]models.Book, bookID string) string {
	current := strings.TrimSpace(bookID)
	seen := make(map[string]bool)
	for current != "" && !seen[current] {
		seen[current] = true
		book, ok := booksByID[current]
		if !ok || book.ParentID == nil || strings.TrimSpace(*book.ParentID) == "" {
			return current
		}
		current = strings.TrimSpace(*book.ParentID)
	}
	return strings.TrimSpace(bookID)
}

// resolveNarrativeRootTarget returns the top-level development element for a
// graded book. Every indicator below a root (1.1, 1.2, 1.3, 1.4, ...) must use
// the same target id/title so its points roll up into a single narrative box.
func resolveNarrativeRootTarget(booksByID map[string]models.Book, bookID, fallbackTitle string) (string, string) {
	rootID := rootBookID(booksByID, bookID)
	rootTitle := ""
	if rootBook, ok := booksByID[rootID]; ok {
		rootTitle = strings.TrimSpace(rootBook.Title)
	}
	if rootTitle == "" {
		rootTitle = fallbackTitle
	}
	return rootID, rootTitle
}

// reportRowSortKey extracts the assessment-grid code from a matrix row title
// ("B.1.1.1. Anak ..." -> "B.1.1.1"). Rows without a code sort by their title.
func reportRowSortKey(subject string) string {
	trimmed := strings.TrimSpace(subject)
	if match := reReportRowCodePrefix.FindString(trimmed); match != "" {
		return match
	}
	return trimmed
}

// naturalCodeLess compares two code/title chunks so numeric parts are ordered
// numerically: B.1.1.2 < B.1.1.10 < B.1.2.1 (a plain string compare would put
// 10 before 2).
func naturalCodeLess(a, b string) bool {
	ai, bi := 0, 0
	for ai < len(a) && bi < len(b) {
		ac, bc := a[ai], b[bi]
		if ac >= '0' && ac <= '9' && bc >= '0' && bc <= '9' {
			aj, bj := ai, bi
			for aj < len(a) && a[aj] >= '0' && a[aj] <= '9' {
				aj++
			}
			for bj < len(b) && b[bj] >= '0' && b[bj] <= '9' {
				bj++
			}
			an := strings.TrimLeft(a[ai:aj], "0")
			bn := strings.TrimLeft(b[bi:bj], "0")
			if len(an) != len(bn) {
				return len(an) < len(bn)
			}
			if an != bn {
				return an < bn
			}
			ai, bi = aj, bj
			continue
		}
		al, bl := unicode.ToLower(rune(ac)), unicode.ToLower(rune(bc))
		if al != bl {
			return al < bl
		}
		ai++
		bi++
	}
	return len(a) < len(b)
}

// computeBookTreeOrder returns the 1-based DFS traversal position of every
// book in the Elemen & Capaian tree. Siblings at EVERY parent-child level are
// ordered by order_no asc, created_at asc, title asc — never by code. Books
// whose parent is missing from allBooks are treated as roots so no graded
// book is left without a tree position.
func computeBookTreeOrder(allBooks []models.Book) map[string]int {
	knownIDs := make(map[string]bool, len(allBooks))
	for _, book := range allBooks {
		knownIDs[book.ID] = true
	}

	childrenByParent := make(map[string][]models.Book, len(allBooks))
	for _, book := range allBooks {
		parentID := ""
		if book.ParentID != nil {
			parentID = strings.TrimSpace(*book.ParentID)
		}
		if parentID != "" && !knownIDs[parentID] {
			parentID = ""
		}
		childrenByParent[parentID] = append(childrenByParent[parentID], book)
	}

	less := func(a, b models.Book) bool {
		if a.OrderNo != b.OrderNo {
			return a.OrderNo < b.OrderNo
		}
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.Title < b.Title
	}
	for parentID := range childrenByParent {
		siblings := childrenByParent[parentID]
		sort.SliceStable(siblings, func(i, j int) bool { return less(siblings[i], siblings[j]) })
		childrenByParent[parentID] = siblings
	}

	treePosByBookID := make(map[string]int, len(allBooks))
	visited := make(map[string]bool, len(allBooks))
	assign := func(book models.Book) {
		if visited[book.ID] {
			return
		}
		visited[book.ID] = true
		treePosByBookID[book.ID] = len(treePosByBookID) + 1
	}
	var walk func(parentID string)
	walk = func(parentID string) {
		for _, book := range childrenByParent[parentID] {
			assign(book)
			walk(book.ID)
		}
	}
	walk("")

	// Defensive: malformed cyclic data must not leave a row without a tree
	// position (which would silently fall back to code-based ordering).
	remaining := make([]models.Book, 0)
	for _, book := range allBooks {
		if !visited[book.ID] {
			remaining = append(remaining, book)
		}
	}
	sort.SliceStable(remaining, func(i, j int) bool { return less(remaining[i], remaining[j]) })
	for _, book := range remaining {
		if !visited[book.ID] {
			assign(book)
			walk(book.ID)
		}
	}

	return treePosByBookID
}

// sortReportRows orders matrix rows by their Elemen & Capaian tree traversal
// position (TreeOrder) and renumbers them so the displayed "No" column matches
// the rendered order. Codes are NEVER consulted when both rows carry a tree
// position. Rows without tree metadata (older snapshots, unit tests) keep the
// historical fallback: natural code order when codes exist, otherwise parent
// group order followed by the sibling's order_no.
func sortReportRows(rows []reportRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		// Primary key: tree traversal order — a code prefix must not override it.
		if a.TreeOrder > 0 && b.TreeOrder > 0 && a.TreeOrder != b.TreeOrder {
			return a.TreeOrder < b.TreeOrder
		}

		ci := reReportRowCodePrefix.FindString(strings.TrimSpace(a.Subject))
		cj := reReportRowCodePrefix.FindString(strings.TrimSpace(b.Subject))
		if ci != "" && cj != "" {
			return naturalCodeLess(ci, cj)
		}
		if ci != "" || cj != "" {
			return ci != ""
		}

		// Uncoded rows (e.g. MULOK, PAI): keep parent groups together in the
		// parent's configured order, then sort children by their OrderNo.
		if a.ParentSubject != b.ParentSubject {
			if a.ParentOrderNo != b.ParentOrderNo {
				return a.ParentOrderNo < b.ParentOrderNo
			}
			return false // preserve original group order
		}
		if a.OrderNo != b.OrderNo {
			return a.OrderNo < b.OrderNo
		}
		return false
	})
	for i := range rows {
		rows[i].No = i + 1
	}
}

func rowOptions(r reportRow, fallback []string) []string {
	if len(r.Options) > 0 {
		return r.Options
	}
	v := strings.ToUpper(strings.TrimSpace(r.FinalScoreStr))
	if v == "BB" || v == "MB" || v == "BSH" || v == "BSB" {
		return []string{"BB", "MB", "BSH", "BSB"}
	}
	if v == "PERLU BIMBINGAN" || v == "MAMPU" {
		return []string{"PERLU BIMBINGAN", "MAMPU"}
	}
	if len(fallback) > 0 {
		return fallback
	}
	return []string{"CUKUP", "BAIK", "SANGAT BAIK"}
}

func optionsSignature(opts []string) string {
	parts := make([]string, len(opts))
	for i, o := range opts {
		parts[i] = strings.ToUpper(strings.TrimSpace(o))
	}
	return strings.Join(parts, "|")
}

func partitionMatrixSubTables(rows []reportRow, fallbackOpts []string) []reportMatrixSubTable {
	var sigOrder []string
	rowsBySig := make(map[string][]reportRow)
	optsBySig := make(map[string][]string)

	for _, r := range rows {
		opts := rowOptions(r, fallbackOpts)
		sig := optionsSignature(opts)
		if _, exists := rowsBySig[sig]; !exists {
			sigOrder = append(sigOrder, sig)
			optsBySig[sig] = opts
		}
		rowsBySig[sig] = append(rowsBySig[sig], r)
	}

	tables := make([]reportMatrixSubTable, 0, len(sigOrder))
	for _, sig := range sigOrder {
		subRows := rowsBySig[sig]
		tables = append(tables, reportMatrixSubTable{
			Options:      optsBySig[sig],
			ParentBlocks: buildParentBlocks(subRows),
			Rows:         subRows,
		})
	}
	return tables
}

func defaultMatrixOptions(rows []reportRow) []string {
	for _, r := range rows {
		if len(r.Options) > 0 {
			return r.Options
		}
	}
	for _, r := range rows {
		v := strings.ToUpper(strings.TrimSpace(r.FinalScoreStr))
		if v == "BB" || v == "MB" || v == "BSH" || v == "BSB" {
			return []string{"BB", "MB", "BSH", "BSB"}
		}
		if v == "PERLU BIMBINGAN" || v == "MAMPU" {
			return []string{"PERLU BIMBINGAN", "MAMPU"}
		}
	}
	return []string{"CUKUP", "BAIK", "SANGAT BAIK"}
}

var (
	// Matrix rows carry their assessment-grid code as a title prefix, e.g.
	// "B.1.1.10. Anak dapat ...". Sorting by that prefix (not by UUID) keeps
	// the report table in the same order as the assessment grid.
	reReportRowCodePrefix = regexp.MustCompile(`^[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)+`)
)

func composeNarrativeParagraphFromRows(elementTitle, studentName string, rows []reportRow) string {
	inputs := make([]narrativeIndicatorInput, len(rows))
	for i, r := range rows {
		at := r.AssessmentType
		if at == nil && (r.InputType != "" || len(r.Options) > 0) {
			var optsJSON string
			if len(r.Options) > 0 {
				if b, err := json.Marshal(r.Options); err == nil {
					optsJSON = string(b)
				}
			}
			at = &models.AssessmentType{
				InputType: r.InputType,
				Options:   optsJSON,
			}
		}
		inputs[i] = narrativeIndicatorInput{
			Subject:           r.Subject,
			ParentSubject:     r.ParentSubject,
			NodeType:          r.NodeType,
			TreeOrder:         r.TreeOrder,
			RawScore:          r.FinalScoreStr,
			Notes:             r.Notes,
			AssessmentTypeID:  r.AssessmentTypeID,
			AssessmentType:    at,
			NarrativeMappings: r.NarrativeMappings,
		}
	}
	return composeUnifiedNarrative(elementTitle, studentName, inputs)
}

func formatNarrativeElementHeader(title string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return "ELEMEN PERKEMBANGAN"
	}
	if idx := strings.LastIndex(trimmed, " - "); idx != -1 && idx+3 < len(trimmed) {
		trimmed = strings.TrimSpace(trimmed[idx+3:])
	}
	lower := strings.ToLower(trimmed)
	if !strings.HasPrefix(lower, "elemen ") && !strings.HasPrefix(lower, "elemen:") {
		trimmed = "ELEMEN " + trimmed
	}
	return trimmed
}

func normalizeNarrativeKey(title string) string {
	return strings.ToLower(strings.TrimSpace(formatNarrativeElementHeader(title)))
}

// isTableReportLayout reports whether an assessment type is rendered as a
// Section II table (matrix checklist or numeric table) and therefore must not
// also produce a narrative card in Section I.
func isTableReportLayout(at *models.AssessmentType) bool {
	if at == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(at.ReportLayout)) {
	case "matrix_checklist", "numeric_table":
		return true
	default:
		return false
	}
}

func normalizeReportView(view *reportView) {
	if view == nil {
		return
	}

	view.ReportDate = formatReportDateID(view.ReportDate)

	// Snapshots finalized before HealthRows was introduced only carry the
	// human-readable Health strings. Rebuild the matrix from the snapshot so
	// finalized report cards keep rendering the physical checklist layout.
	if len(view.HealthRows) == 0 {
		view.HealthRows = healthRowsFromSnapshot(view.Health)
	}

	// Ensure every narrative has 3 photo slots and clean title.
	// A finalized snapshot may already carry PhotoSlots while Evidences is empty,
	// so keep them instead of wiping the photos from the preview/PDF.
	existingNarratives := make(map[string]bool)
	for i := range view.Narratives {
		if len(view.Narratives[i].Evidences) > 0 {
			view.Narratives[i].PhotoSlots = buildPhotoSlots(view.Narratives[i].Evidences)
		} else if len(view.Narratives[i].PhotoSlots) == 0 {
			view.Narratives[i].PhotoSlots = buildPhotoSlots(nil)
		}
		rawKey := strings.ToLower(strings.TrimSpace(view.Narratives[i].ElementName))
		existingNarratives[rawKey] = true
		existingNarratives[normalizeNarrativeKey(view.Narratives[i].ElementName)] = true
	}

	// Index the real evidences already present in the view. Legacy narrative_evidence
	// rows (RowFormat "A") may be synthesized into new narrative cards below; those
	// cards must receive the uploaded photos instead of three empty slots.
	evidenceByKey := make(map[string][]reportEvidenceView)
	addEvidenceKeys := func(evs []reportEvidenceView, keys ...string) {
		if len(evs) == 0 {
			return
		}
		for _, key := range keys {
			if key == "" {
				continue
			}
			if _, exists := evidenceByKey[key]; !exists {
				evidenceByKey[key] = evs
			}
		}
	}
	for _, n := range view.Narratives {
		keys := []string{strings.ToLower(strings.TrimSpace(n.ElementName)), normalizeNarrativeKey(n.ElementName)}
		addEvidenceKeys(n.Evidences, keys...)
		if len(n.Evidences) == 0 {
			addEvidenceKeys(n.PhotoSlots, keys...)
		}
	}
	for _, g := range view.Groups {
		for _, row := range g.Rows {
			if row.RowFormat != "A" {
				continue
			}
			for _, title := range []string{row.RootSubject, row.ParentSubject, row.Subject} {
				addEvidenceKeys(row.Evidences, narrativeEvidenceKeys(title, row.BookID, row.ParentBookID, row.RootBookID)...)
			}
		}
	}

	// Filter groups: convert any RowFormat=="A" (narrative_evidence) rows into Narratives,
	// and keep select/matrix rows in matrix groups.
	cleanGroups := make([]ReportGroupData, 0, len(view.Groups))
	for _, g := range view.Groups {
		var matrixRows []reportRow
		var numericRows []reportRow
		var legacyTypeARows []reportRow

		for _, row := range g.Rows {
			if row.RowFormat == "A" {
				legacyTypeARows = append(legacyTypeARows, row)
				continue
			}
			if row.RowFormat == "number" {
				numericRows = append(numericRows, row)
			} else if row.InputType == "select" || row.RowFormat == "B" || len(row.Options) > 0 {
				matrixRows = append(matrixRows, row)
			} else if _, err := strconv.ParseFloat(strings.TrimSpace(row.FinalScoreStr), 64); err != nil && strings.TrimSpace(row.FinalScoreStr) != "" {
				// Non-numeric score string means categorical select assessment
				matrixRows = append(matrixRows, row)
			} else {
				numericRows = append(numericRows, row)
			}
		}

		// Any RowFormat == "A" rows are synthesized/moved to view.Narratives as a unified paragraph
		// and NEVER appear as a sequence checklist table in Section II.
		if len(legacyTypeARows) > 0 {
			var parents []string
			rowsByParent := make(map[string][]reportRow)
			for _, r := range legacyTypeARows {
				// Prefer the root development element carried in the row over the
				// immediate parent (sub-element 1.1, 1.2, ...) so all indicators
				// merge into a single narrative card for the root element.
				p := strings.TrimSpace(r.RootSubject)
				if p == "" {
					p = strings.TrimSpace(r.ParentSubject)
				}
				if p == "" {
					p = strings.TrimSpace(r.Subject)
				}
				if p == "" {
					p = g.GroupName
				}
				if _, ok := rowsByParent[p]; !ok {
					parents = append(parents, p)
				}
				rowsByParent[p] = append(rowsByParent[p], r)
			}
			for _, p := range parents {
				rawKey := strings.ToLower(strings.TrimSpace(p))
				normKey := normalizeNarrativeKey(p)
				keys := []string{rawKey, normKey}
				for _, row := range rowsByParent[p] {
					keys = append(keys, narrativeEvidenceKeys(row.RootSubject, row.BookID, row.ParentBookID, row.RootBookID)...)
					keys = append(keys, narrativeEvidenceKeys(row.ParentSubject, row.BookID, row.ParentBookID, row.RootBookID)...)
					keys = append(keys, narrativeEvidenceKeys(row.Subject, row.BookID, row.ParentBookID, row.RootBookID)...)
				}
				// Use the actual uploaded evidence (attached to the element or its
				// root ancestor) rather than throwing it away with empty slots.
				evs := lookupEvidence(evidenceByKey, keys...)
				text := composeNarrativeParagraphFromRows(p, view.StudentName, rowsByParent[p])

				if existingNarratives[rawKey] || existingNarratives[normKey] {
					// The root element card already exists (fallback card or a
					// saved narrative). Fill an empty card with the rolled-up
					// indicators, but never overwrite teacher-authored text.
					for i := range view.Narratives {
						name := view.Narratives[i].ElementName
						if normalizeNarrativeKey(name) == normKey || strings.EqualFold(strings.TrimSpace(name), p) {
							if strings.TrimSpace(view.Narratives[i].Text) == "" && text != "" {
								view.Narratives[i].Text = text
							}
							if len(view.Narratives[i].Evidences) == 0 && len(evs) > 0 {
								view.Narratives[i].Evidences = evs
								view.Narratives[i].PhotoSlots = buildPhotoSlots(evs)
							}
							break
						}
					}
					continue
				}

				elemName := formatNarrativeElementHeader(p)
				view.Narratives = append(view.Narratives, reportNarrativeView{
					ElementName: elemName,
					Text:        text,
					Evidences:   evs,
					PhotoSlots:  buildPhotoSlots(evs),
				})
				existingNarratives[rawKey] = true
				existingNarratives[normKey] = true
			}
		}

		if len(matrixRows) > 0 {
			// Re-order rows that carry tree positions or explicit order_no
			// values (including older snapshots), and legacy all-coded rows.
			// Tree positions always win over codes inside sortReportRows.
			allCoded := true
			shouldSort := false
			for _, row := range matrixRows {
				if reReportRowCodePrefix.FindString(strings.TrimSpace(row.Subject)) == "" {
					allCoded = false
				}
				if row.TreeOrder > 0 || row.OrderNo > 0 {
					shouldSort = true
				}
			}
			if shouldSort || allCoded {
				sortReportRows(matrixRows)
			}
			opts := g.Options
			if len(opts) == 0 {
				opts = defaultMatrixOptions(matrixRows)
			}
			subTables := partitionMatrixSubTables(matrixRows, opts)
			cleanGroups = append(cleanGroups, ReportGroupData{
				GroupName:    g.GroupName,
				Options:      opts,
				IsMatrix:     true,
				ParentBlocks: buildParentBlocks(matrixRows),
				MatrixTables: subTables,
				Rows:         matrixRows,
			})
		} else if len(numericRows) > 0 {
			cleanGroups = append(cleanGroups, ReportGroupData{
				GroupName: g.GroupName,
				IsMatrix:  false,
				Rows:      numericRows,
			})
		}
	}
	view.Groups = cleanGroups

	// An element rendered in Section II as a matrix/numeric table must appear
	// ONLY there. Collect every element/parent title that Section II renders
	// (including finalized-snapshot matrix tables) and drop any matching
	// narrative card, so legacy rows or fallbacks can never duplicate the same
	// element as a blank card in Section I.
	sectionIIKeys := make(map[string]bool)
	addSectionIIKey := func(title string) {
		title = strings.TrimSpace(title)
		if title == "" {
			return
		}
		sectionIIKeys[strings.ToLower(title)] = true
		sectionIIKeys[normalizeNarrativeKey(title)] = true
	}
	addSectionIIRowKeys := func(row reportRow) {
		addSectionIIKey(row.RootSubject)
		addSectionIIKey(row.ParentSubject)
		addSectionIIKey(row.Subject)
	}
	for _, g := range cleanGroups {
		for _, row := range g.Rows {
			addSectionIIRowKeys(row)
		}
		for _, block := range g.ParentBlocks {
			addSectionIIKey(block.Title)
		}
		for _, table := range g.MatrixTables {
			for _, row := range table.Rows {
				addSectionIIRowKeys(row)
			}
			for _, block := range table.ParentBlocks {
				addSectionIIKey(block.Title)
			}
		}
	}
	if len(sectionIIKeys) > 0 {
		keptNarratives := make([]reportNarrativeView, 0, len(view.Narratives))
		for _, nar := range view.Narratives {
			name := strings.TrimSpace(nar.ElementName)
			if sectionIIKeys[strings.ToLower(name)] || sectionIIKeys[normalizeNarrativeKey(name)] {
				continue
			}
			keptNarratives = append(keptNarratives, nar)
		}
		view.Narratives = keptNarratives
	}

	if len(view.Narratives) > 0 {
		view.IsTKFormat = true
	}
	for _, g := range view.Groups {
		if g.IsMatrix {
			view.IsTKFormat = true
			break
		}
	}
	if view.IsTKFormat && (view.ReportTitle == "" || view.ReportTitle == "Laporan Hasil Belajar Siswa") {
		view.ReportTitle = "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK"
	}
}

// gofpdf's core fonts use a single-byte encoding (CP1252/Latin-1), so UTF-8
// typographic characters would otherwise be rendered as mojibake (for example
// "Isra’ Mi’raj" became "Israâ€™ Miâ€™raj"). Normalize them to ASCII before
// handing any dynamic text to MultiCell/SplitLines/CellFormat.
var pdfTextReplacer = strings.NewReplacer(
	"\u2019", "'", // right single quotation mark
	"\u2018", "'", // left single quotation mark
	"`", "'",
	"\u201c", "\"", // left double quotation mark
	"\u201d", "\"", // right double quotation mark
	"\u2013", "-", // en dash
	"\u2014", "-", // em dash
	"\u2026", "...", // ellipsis
)

func sanitizePDFText(s string) string {
	return pdfTextReplacer.Replace(s)
}

// indentNarrativeParagraphsForPDF prepends the first-line indent to every
// paragraph of a composed narrative. gofpdf's MultiCell honours the embedded
// newlines, so each paragraph starts on a fresh, indented line.
func indentNarrativeParagraphsForPDF(text string) string {
	raw := strings.Split(strings.TrimSpace(text), "\n")
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, "       "+trimmed)
		}
	}
	return strings.Join(out, "\n")
}

func pdfSplitLines(pdf *gofpdf.Fpdf, text string, width float64) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{""}
	}
	rawLines := pdf.SplitLines([]byte(text), width)
	if len(rawLines) == 0 {
		return []string{text}
	}
	out := make([]string, 0, len(rawLines))
	for _, l := range rawLines {
		out = append(out, string(l))
	}
	return out
}

// pdfSplitParagraphsPreserveIndent splits text into wrapped lines paragraph by
// paragraph without trimming leading spaces from any paragraph, so first-line
// indentation added by indentNarrativeParagraphsForPDF is preserved on
// Paragraph 1 as well as Paragraph 2+.
func pdfSplitParagraphsPreserveIndent(pdf *gofpdf.Fpdf, text string, width float64) []string {
	if strings.TrimSpace(text) == "" {
		return []string{""}
	}
	paragraphs := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(paragraphs))
	for _, para := range paragraphs {
		if strings.TrimSpace(para) == "" {
			continue
		}
		rawLines := pdf.SplitLines([]byte(para), width)
		if len(rawLines) == 0 {
			out = append(out, para)
			continue
		}
		for _, l := range rawLines {
			out = append(out, string(l))
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func measurePDFWrappedHeaderBox(pdf *gofpdf.Fpdf, text string, fontSize, lineH, minH float64) ([]string, float64) {
	pdf.SetFont("Times", "B", fontSize)
	lines := pdfSplitLines(pdf, text, 186.0)
	boxH := math.Max(minH, float64(len(lines))*lineH+2.4)
	return lines, boxH
}

func drawPDFWrappedHeaderBox(pdf *gofpdf.Fpdf, text string, fontSize, lineH, minH float64) {
	const pageBottom = 285.0
	lines, boxH := measurePDFWrappedHeaderBox(pdf, text, fontSize, lineH, minH)
	if pdf.GetY()+boxH > pageBottom {
		pdf.AddPage()
	}
	startX, startY := 10.0, pdf.GetY()
	pdf.Rect(startX, startY, 190.0, boxH, "D")
	totalTextH := float64(len(lines)) * lineH
	textStartY := startY + (boxH-totalTextH)/2.0
	for i, line := range lines {
		pdf.SetXY(startX+2.0, textStartY+float64(i)*lineH)
		pdf.CellFormat(186.0, lineH, line, "", 0, "C", false, 0, "")
	}
	pdf.SetXY(startX, startY+boxH)
}

func drawPDFTableCell(pdf *gofpdf.Fpdf, x, y, w, h float64, lines []string, lineH float64, align string, bold bool, border string) {
	if border == "1" {
		pdf.Rect(x, y, w, h, "D")
	} else {
		if strings.Contains(border, "L") {
			pdf.Line(x, y, x, y+h)
		}
		if strings.Contains(border, "R") {
			pdf.Line(x+w, y, x+w, y+h)
		}
		if strings.Contains(border, "T") {
			pdf.Line(x, y, x+w, y)
		}
		if strings.Contains(border, "B") {
			pdf.Line(x, y+h, x+w, y+h)
		}
	}

	style := ""
	if bold {
		style = "B"
	}
	pdf.SetFont("Times", style, 10)

	totalTextH := float64(len(lines)) * lineH
	startY := y + (h-totalTextH)/2
	if startY < y+1 {
		startY = y + 1
	}

	for i, line := range lines {
		pdf.SetXY(x+1.5, startY+float64(i)*lineH)
		pdf.CellFormat(w-3.0, lineH, line, "", 0, align, false, 0, "")
	}
}

func drawPDFCheckmarkCell(pdf *gofpdf.Fpdf, x, y, w, h float64, checked bool) {
	pdf.Rect(x, y, w, h, "D")
	if !checked {
		return
	}
	pdf.SetFont("ZapfDingbats", "", 11)
	pdf.SetXY(x, y+(h-5.0)/2)
	pdf.CellFormat(w, 5.0, "4", "", 0, "C", false, 0, "")
	pdf.SetFont("Times", "", 10)
}

// drawPDFMatrixHeader renders the two-row header of a matrix achievement
// table. The option labels are measured and drawn with a compact bold font and
// the sub-header row grows when a label wraps, so long labels such as
// "SANGAT BAIK" / "PERLU BIMBINGAN" never collide with the bottom border.
func drawPDFMatrixHeader(pdf *gofpdf.Fpdf, groupName string, opts []string) {
	startX, startY := 10.0, pdf.GetY()
	noW := 10.0
	capaianW := 100.0
	nilaiW := 80.0
	colW := nilaiW / float64(len(opts))

	// Option labels use 8.5pt bold: "SANGAT BAIK" then fits on a single line
	// in a three-option table instead of splitting into "SANGAT" / "BAIK".
	const optFontSize = 8.5
	const optLineH = 3.8
	pdf.SetFont("Times", "B", optFontSize)
	maxOptLines := 1
	optLinesByCol := make([][]string, len(opts))
	for i, o := range opts {
		lines := pdfSplitLines(pdf, strings.ToUpper(o), colW-2.0)
		optLinesByCol[i] = lines
		if len(lines) > maxOptLines {
			maxOptLines = len(lines)
		}
	}

	topRowH := 6.5
	optRowH := 6.5
	if maxOptLines > 1 {
		// Leave a little more room than the 3.8mm text line height so the
		// last wrapped line can never touch the bottom border.
		optRowH = float64(maxOptLines)*4.0 + 2.5
	}
	headerH := topRowH + optRowH

	// Soft emerald tint matching the KESEHATAN FISIK table header (#ECFDF5).
	pdf.SetFillColor(236, 253, 245)
	pdf.Rect(startX, startY, noW, headerH, "FD")
	pdf.Rect(startX+noW, startY, capaianW, headerH, "FD")
	pdf.Rect(startX+noW+capaianW, startY, nilaiW, topRowH, "FD")
	for i := range opts {
		optX := startX + noW + capaianW + float64(i)*colW
		pdf.Rect(optX, startY+topRowH, colW, optRowH, "FD")
	}
	pdf.SetFillColor(255, 255, 255)

	// Main header row stays at 10pt bold.
	pdf.SetFont("Times", "B", 10)
	drawPDFTableCell(pdf, startX, startY, noW, headerH, []string{"No"}, 5.0, "C", true, "")
	capaianLines := pdfSplitLines(pdf, "CAPAIAN "+strings.ToUpper(groupName), capaianW-4.0)
	drawPDFTableCell(pdf, startX+noW, startY, capaianW, headerH, capaianLines, 4.5, "C", true, "")
	drawPDFTableCell(pdf, startX+noW+capaianW, startY, nilaiW, topRowH, []string{"NILAI"}, 5.0, "C", true, "")

	// Option sub-header row: draw text directly instead of via
	// drawPDFTableCell, which hardcodes 10pt, and vertically centre every
	// (possibly wrapped) line inside the dynamically sized row.
	for i, optLines := range optLinesByCol {
		optX := startX + noW + capaianW + float64(i)*colW
		pdf.SetFont("Times", "B", optFontSize)
		startOptY := startY + topRowH + (optRowH-float64(len(optLines))*optLineH)/2
		for j, line := range optLines {
			pdf.SetXY(optX+1.5, startOptY+float64(j)*optLineH)
			pdf.CellFormat(colW-3.0, optLineH, line, "", 0, "C", false, 0, "")
		}
	}

	pdf.SetFont("Times", "", 10)
	pdf.SetXY(startX, startY+headerH)
}

func (r *reportRepository) renderStudentReportPDF(pdf *gofpdf.Fpdf, view reportView) {
	normalizeReportView(&view)
	// Header hook: repeats the centered translucent school logo watermark on
	// every page when enabled, whether pages are added manually or by auto page
	// break. Installed unconditionally on every call so a previous student's
	// watermark state cannot leak into a subsequent report rendered with the
	// same Fpdf instance.
	watermarkEnabled := view.ReportWatermarkEnabled
	watermarkLogo := view.SchoolLogo
	pdf.SetHeaderFuncMode(func() { drawReportPageLogoWatermark(pdf, watermarkLogo, watermarkEnabled) }, true)
	pdf.SetMargins(10.0, 10.0, 10.0)
	pdf.SetAutoPageBreak(true, 10.0)
	pdf.AddPage()

	startY := pdf.GetY()
	hasLogo := false
	if view.SchoolLogo != "" {
		hasLogo = embedBase64PDFImage(pdf, view.SchoolLogo, 12, startY, 18, 18)
	}

	// Document Header (TK/PAUD & General Adaptive Format)
	pdf.SetFont("Times", "B", 13)
	title := view.ReportTitle
	if title == "" {
		title = "LAPORAN CAPAIAN PERKEMBANGAN PESERTA DIDIK"
	}
	pdf.CellFormat(190, 6.5, strings.ToUpper(title), "", 1, "C", false, 0, "")
	pdf.SetFont("Times", "B", 14)
	pdf.CellFormat(190, 6.5, strings.ToUpper(view.SchoolName), "", 1, "C", false, 0, "")
	pdf.SetFont("Times", "", 10)
	addrLine := view.SchoolAddress
	if view.SchoolNPSN != "" {
		if addrLine != "" {
			addrLine += " | NPSN: " + view.SchoolNPSN
		} else {
			addrLine = "NPSN: " + view.SchoolNPSN
		}
	}
	if addrLine != "" {
		pdf.CellFormat(190, 5, addrLine, "", 1, "C", false, 0, "")
	}
	if hasLogo && pdf.GetY() < startY+20 {
		pdf.SetY(startY + 20)
	}
	pdf.Ln(2)

	// Double line
	y := pdf.GetY()
	pdf.SetDrawColor(5, 150, 105)
	pdf.SetLineWidth(0.6)
	pdf.Line(10, y, 200, y)
	pdf.SetLineWidth(0.2)
	pdf.Line(10, y+0.8, 200, y+0.8)
	pdf.SetDrawColor(0, 0, 0)
	pdf.Ln(3)

	// Biodata
	pdf.SetFont("Times", "", 11)
	pdf.CellFormat(25, 6, "Nama", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 6, ":", "", 0, "C", false, 0, "")
	pdf.SetFont("Times", "B", 11)
	pdf.CellFormat(76, 6, view.StudentName, "", 0, "L", false, 0, "")
	pdf.SetFont("Times", "", 11)
	pdf.CellFormat(35, 6, "Semester", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 6, ":", "", 0, "C", false, 0, "")
	semesterStr := fmt.Sprintf("%d", view.Semester)
	if view.Semester == 1 {
		semesterStr = "1 (Satu)"
	} else if view.Semester == 2 {
		semesterStr = "2 (Dua)"
	}
	pdf.CellFormat(46, 6, semesterStr, "", 1, "L", false, 0, "")

	pdf.CellFormat(25, 6, "Kelompok", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 6, ":", "", 0, "C", false, 0, "")
	pdf.CellFormat(76, 6, view.ClassName, "", 0, "L", false, 0, "")
	pdf.CellFormat(35, 6, "Tahun Pelajaran", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 6, ":", "", 0, "C", false, 0, "")
	pdf.CellFormat(46, 6, view.AcademicYear, "", 1, "L", false, 0, "")

	pdf.CellFormat(25, 6, "Fase", "", 0, "L", false, 0, "")
	pdf.CellFormat(4, 6, ":", "", 0, "C", false, 0, "")
	pdf.CellFormat(76, 6, "Pondasi", "", 1, "L", false, 0, "")
	pdf.Ln(1)

	// Double line
	y = pdf.GetY()
	pdf.Line(10, y, 200, y)
	pdf.Line(10, y+0.8, 200, y+0.8)
	pdf.Ln(3)

	romanNumerals := []string{"I", "II", "III", "IV", "V", "VI", "VII", "VIII", "IX", "X"}
	sectionIdx := 0
	const pageBottom = 285.0

	// 1. Render Format Image 2: I. NILAI PERELEMEN (Narratives + 3-Slot Photo Grid)
	if len(view.Narratives) > 0 {
		pdf.SetFont("Times", "B", 12)
		pdf.CellFormat(190, 7.5, romanNumerals[sectionIdx]+". NILAI PERELEMEN", "", 1, "L", false, 0, "")
		sectionIdx++

		for idx, narrative := range view.Narratives {
			elemTitle := sanitizePDFText(strings.ToUpper(strings.TrimSpace(narrative.ElementName)))
			if elemTitle == "" {
				elemTitle = "ELEMEN PERKEMBANGAN"
			}
			narText := sanitizePDFText(strings.TrimSpace(narrative.Text))
			if narText == "" {
				narText = "-"
			}

			// Prepend a 7-space first-line indent to EVERY paragraph of a real
			// narrative; keep the "-" placeholder unindented.
			pdfNarText := narText
			if narText != "-" {
				pdfNarText = indentNarrativeParagraphsForPDF(narText)
			}

			pdf.SetFont("Times", "", 12)
			narLines := pdfSplitParagraphsPreserveIndent(pdf, pdfNarText, 186.4)
			photoRowH := 54.0

			// drawNarrativeChunk renders a set of pre-split narrative lines inside
			// one bordered box and leaves the cursor just below it. Reusing the same
			// helper for both page segments keeps the box styling identical when a
			// long narrative has to continue on the next page.
			drawNarrativeChunk := func(lines []string, boxY float64) {
				const narBoxX = 10.0
				const lineH = 5.2
				const pad = 1.8
				pdf.SetFont("Times", "", 12)
				pdf.SetXY(narBoxX+pad, boxY+pad)
				pdf.MultiCell(186.4, lineH, strings.Join(lines, "\n"), "", "J", false)
				endY := pdf.GetY() + pad
				minEndY := boxY + float64(len(lines))*lineH + 2.0*pad
				if minEndY-boxY < 10.0 {
					minEndY = boxY + 10.0
				}
				if endY < minEndY {
					endY = minEndY
				}
				pdf.Rect(narBoxX, boxY, 190.0, endY-boxY, "D")
				pdf.SetXY(narBoxX, endY)
			}

			// Step A: Element Header + Narrative text flow into whatever space is
			// left on the current page. Only start a new page when there is not
			// enough room for the header plus a couple of narrative lines; otherwise
			// consume the remaining bottom space instead of leaving it blank.
			_, elemBoxH := measurePDFWrappedHeaderBox(pdf, elemTitle, 12, 5.2, 7.5)
			if pdf.GetY()+elemBoxH+14.0 > pageBottom {
				pdf.AddPage()
			}

			// Element Header Box
			drawPDFWrappedHeaderBox(pdf, elemTitle, 12, 5.2, 7.5)

			boxY := pdf.GetY()
			availLines := int((pageBottom - boxY - 3.6) / 5.2)
			if availLines < 1 {
				availLines = 1
			}
			if len(narLines) <= availLines {
				drawNarrativeChunk(narLines, boxY)
			} else {
				// Narrative crosses the bottom of this page: draw the lines that fit
				// here, then continue the remainder in fresh boxes at the top of the
				// next page(s) rather than pushing the whole card down.
				drawNarrativeChunk(narLines[:availLines], boxY)
				remaining := narLines[availLines:]
				for len(remaining) > 0 {
					pdf.AddPage()
					pageLines := int((pageBottom - pdf.GetY() - 3.6) / 5.2)
					if pageLines < 1 {
						pageLines = 1
					}
					if pageLines > len(remaining) {
						pageLines = len(remaining)
					}
					drawNarrativeChunk(remaining[:pageLines], pdf.GetY())
					remaining = remaining[pageLines:]
				}
			}

			// Step B: Lampiran Header + 3 Photo Slots must stay together, but
			// may now move to the next page independently of the narrative above.
			lampTitle := "LAMPIRAN " + elemTitle
			_, lampBoxH := measurePDFWrappedHeaderBox(pdf, lampTitle, 11, 4.8, 7.5)
			if pdf.GetY()+lampBoxH+photoRowH > pageBottom {
				pdf.AddPage()
			}
			// Lampiran Header Box
			drawPDFWrappedHeaderBox(pdf, lampTitle, 11, 4.8, 7.5)

			// 3 Photo Slots Grid (63.33mm + 63.33mm + 63.34mm = 190mm)
			slotWidths := []float64{63.33, 63.33, 63.34}
			slotStartX := 10.0
			slotStartY := pdf.GetY()
			slots := narrative.PhotoSlots
			if len(slots) < 3 {
				slots = buildPhotoSlots(narrative.Evidences)
			}

			for sIdx := 0; sIdx < 3; sIdx++ {
				w := slotWidths[sIdx]
				x := slotStartX
				for k := 0; k < sIdx; k++ {
					x += slotWidths[k]
				}
				// Always draw clean empty bordered slot (never print "0")
				pdf.Rect(x, slotStartY, w, photoRowH, "D")

				ev := reportEvidenceView{}
				if sIdx < len(slots) {
					ev = slots[sIdx]
				}
				caption := sanitizePDFText(strings.TrimSpace(ev.Caption))
				// Exact 5:4 box centered horizontally inside the 63.33mm slot, leaving
				// ~7mm at the bottom for 1-2 caption lines.
				const imgW = 55.0
				const imgH = 44.0
				imgX := x + (w-imgW)/2.0
				imgY := slotStartY + 1.8
				placed := false
				if strings.TrimSpace(ev.Path) != "" {
					if raw, ok := readSafeLocalImageBytes(ev.Path); ok {
						if cropped, ok := coverCropEvidencePhotoBytes(raw, 650, 520); ok {
							placed = embedPDFImageBytes(pdf, cropped, imgX, imgY, imgW, imgH)
						}
					}
				}
				if !placed && strings.TrimSpace(string(ev.DataURL)) != "" {
					// Snapshots may only carry the embedded data URL.
					if raw, ok := decodeSafeReportImageBytes(string(ev.DataURL)); ok {
						if cropped, ok := coverCropEvidencePhotoBytes(raw, 650, 520); ok {
							placed = embedPDFImageBytes(pdf, cropped, imgX, imgY, imgW, imgH)
						}
					}
				}
				if caption != "" {
					pdf.SetFont("Times", "", 9)
					capLines := pdfSplitLines(pdf, caption, w-3.0)
					if len(capLines) > 2 {
						capLines = capLines[:2]
					}
					const capLineH = 3.2
					capY := slotStartY + photoRowH - 1.0 - float64(len(capLines))*capLineH
					for i, line := range capLines {
						pdf.SetXY(x+1.5, capY+float64(i)*capLineH)
						pdf.CellFormat(w-3.0, capLineH, line, "", 0, "C", false, 0, "")
					}
					pdf.SetFont("Times", "", 12)
				}
			}
			pdf.SetXY(10.0, slotStartY+photoRowH)
			if idx == len(view.Narratives)-1 {
				pdf.Ln(3)
			}
		}
	}

	// 2. Render Groups (Format Image 1 Matrix Parent-Child or Standard Table)
	for _, group := range view.Groups {
		numeral := ""
		if sectionIdx < len(romanNumerals) {
			numeral = romanNumerals[sectionIdx] + "."
		} else {
			numeral = fmt.Sprintf("%d.", sectionIdx+1)
		}
		sectionIdx++

		groupHeading := sanitizePDFText(strings.TrimSpace(numeral + " " + strings.ToUpper(group.GroupName)))
		pdf.SetFont("Times", "B", 12)
		groupLines := pdfSplitLines(pdf, groupHeading, 190.0)
		groupH := float64(len(groupLines)) * 6.0
		if pdf.GetY() > 250.0 || pdf.GetY()+groupH+15.0 > pageBottom {
			pdf.AddPage()
		}

		pdf.SetFont("Times", "B", 12)
		pdf.MultiCell(190, 6.0, groupHeading, "", "L", false)
		pdf.Ln(1.5)

		if group.IsMatrix {
			subTables := group.MatrixTables
			if len(subTables) == 0 {
				opts := group.Options
				if len(opts) == 0 {
					opts = defaultMatrixOptions(group.Rows)
				}
				subTables = partitionMatrixSubTables(group.Rows, opts)
			}

			for _, tbl := range subTables {
				opts := tbl.Options
				if len(opts) == 0 {
					opts = defaultMatrixOptions(tbl.Rows)
				}
				noW := 10.0
				capaianW := 100.0
				nilaiW := 80.0
				colW := nilaiW / float64(len(opts))
				lineH := 5.0

				if pdf.GetY() > 260.0 {
					pdf.AddPage()
				}
				drawPDFMatrixHeader(pdf, group.GroupName, opts)

				blocks := tbl.ParentBlocks
				if len(blocks) == 0 {
					blocks = buildParentBlocks(tbl.Rows)
				}

				for _, block := range blocks {
					if block.HasTitle {
						pdf.SetFont("Times", "B", 10)
						pLines := pdfSplitLines(pdf, sanitizePDFText(block.Title), capaianW-3.0)
						pRowH := float64(len(pLines))*lineH + 2.0
						if pRowH < 7.0 {
							pRowH = 7.0
						}

						if pdf.GetY()+pRowH > pageBottom {
							pdf.AddPage()
							drawPDFMatrixHeader(pdf, group.GroupName, opts)
						}

						rowY := pdf.GetY()
						noBorder := "LRT"
						if len(block.Children) == 0 {
							noBorder = "1"
						}
						drawPDFTableCell(pdf, 10.0, rowY, noW, pRowH, []string{fmt.Sprintf("%d", block.No)}, lineH, "C", true, noBorder)
						drawPDFTableCell(pdf, 10.0+noW, rowY, capaianW, pRowH, pLines, lineH, "L", true, "1")

						// Empty option cells on Parent row (no checkmarks)
						for i := range opts {
							optX := 10.0 + noW + capaianW + float64(i)*colW
							pdf.Rect(optX, rowY, colW, pRowH, "D")
						}
						pdf.SetXY(10.0, rowY+pRowH)

						// Render Child Indicator rows under Parent
						for cIdx, child := range block.Children {
							pdf.SetFont("Times", "", 10)
							cLines := pdfSplitLines(pdf, sanitizePDFText(child.Subject), capaianW-3.0)
							cRowH := float64(len(cLines))*lineH + 2.0
							if cRowH < 7.0 {
								cRowH = 7.0
							}

							pageBroken := false
							if pdf.GetY()+cRowH > pageBottom {
								// Close bottom border of No column before page break
								prevY := pdf.GetY()
								pdf.Line(10.0, prevY, 10.0+noW, prevY)
								pdf.AddPage()
								drawPDFMatrixHeader(pdf, group.GroupName, opts)
								pageBroken = true
							}

							cRowY := pdf.GetY()
							cNoBorder := "LR"
							if pageBroken && cIdx == len(block.Children)-1 {
								cNoBorder = "1"
							} else if pageBroken {
								cNoBorder = "LRT"
							} else if cIdx == len(block.Children)-1 {
								cNoBorder = "LRB"
							}

							drawPDFTableCell(pdf, 10.0, cRowY, noW, cRowH, []string{""}, lineH, "C", false, cNoBorder)
							drawPDFTableCell(pdf, 10.0+noW, cRowY, capaianW, cRowH, cLines, lineH, "L", false, "1")

							val := strings.TrimSpace(child.FinalScoreStr)
							for i, o := range opts {
								optX := 10.0 + noW + capaianW + float64(i)*colW
								matched := strings.EqualFold(val, strings.TrimSpace(o))
								drawPDFCheckmarkCell(pdf, optX, cRowY, colW, cRowH, matched)
							}
							pdf.SetXY(10.0, cRowY+cRowH)
						}
					} else {
						// Standalone indicator row(s) without distinct parent title
						for cIdx, child := range block.Children {
							pdf.SetFont("Times", "", 10)
							cLines := pdfSplitLines(pdf, sanitizePDFText(child.Subject), capaianW-3.0)
							cRowH := float64(len(cLines))*lineH + 2.0
							if cRowH < 7.0 {
								cRowH = 7.0
							}

							if pdf.GetY()+cRowH > pageBottom {
								pdf.AddPage()
								drawPDFMatrixHeader(pdf, group.GroupName, opts)
							}

							cRowY := pdf.GetY()
							noLabel := ""
							if cIdx == 0 {
								noLabel = fmt.Sprintf("%d", block.No)
							}
							drawPDFTableCell(pdf, 10.0, cRowY, noW, cRowH, []string{noLabel}, lineH, "C", false, "1")
							drawPDFTableCell(pdf, 10.0+noW, cRowY, capaianW, cRowH, cLines, lineH, "L", false, "1")

							val := strings.TrimSpace(child.FinalScoreStr)
							for i, o := range opts {
								optX := 10.0 + noW + capaianW + float64(i)*colW
								matched := strings.EqualFold(val, strings.TrimSpace(o))
								drawPDFCheckmarkCell(pdf, optX, cRowY, colW, cRowH, matched)
							}
							pdf.SetXY(10.0, cRowY+cRowH)
						}
					}
				}
				pdf.Ln(3)
			}
		} else if len(group.Rows) > 0 {
			pdf.SetFont("Times", "B", 10)
			headers := []string{"No", "Mata Pelajaran / Indikator", "Nilai Akhir", "Predikat", "Catatan"}
			widths := []float64{10, 75, 25, 20, 60}
			for i, h := range headers {
				pdf.CellFormat(widths[i], 8, h, "1", 0, "C", false, 0, "")
			}
			pdf.Ln(8)

			pdf.SetFont("Times", "", 10)
			for i, row := range group.Rows {
				subjLines := pdfSplitLines(pdf, row.Subject, widths[1]-3.0)
				noteLines := pdfSplitLines(pdf, row.Notes, widths[4]-3.0)
				maxLines := len(subjLines)
				if len(noteLines) > maxLines {
					maxLines = len(noteLines)
				}
				rowH := float64(maxLines)*5.0 + 2.0
				if rowH < 7.0 {
					rowH = 7.0
				}
				if pdf.GetY()+rowH > pageBottom {
					pdf.AddPage()
				}
				rowY := pdf.GetY()
				drawPDFTableCell(pdf, 10.0, rowY, widths[0], rowH, []string{fmt.Sprintf("%d", i+1)}, 5.0, "C", false, "1")
				drawPDFTableCell(pdf, 10.0+widths[0], rowY, widths[1], rowH, subjLines, 5.0, "L", false, "1")
				drawPDFTableCell(pdf, 10.0+widths[0]+widths[1], rowY, widths[2], rowH, []string{fmt.Sprintf("%.2f", row.FinalScore)}, 5.0, "R", false, "1")
				drawPDFTableCell(pdf, 10.0+widths[0]+widths[1]+widths[2], rowY, widths[3], rowH, []string{row.Predicate}, 5.0, "C", false, "1")
				drawPDFTableCell(pdf, 10.0+widths[0]+widths[1]+widths[2]+widths[3], rowY, widths[4], rowH, noteLines, 5.0, "L", false, "1")
				pdf.SetXY(10.0, rowY+rowH)
			}
			pdf.Ln(3)
		}
	}

	if !view.IsTKFormat {
		pdf.SetFont("Times", "B", 11)
		pdf.CellFormat(85, 8, "Rata-rata", "1", 0, "R", false, 0, "")
		pdf.CellFormat(25, 8, fmt.Sprintf("%.2f", view.Average), "1", 0, "R", false, 0, "")
		pdf.CellFormat(80, 8, fmt.Sprintf("Ranking: %d", view.Rank), "1", 1, "L", false, 0, "")
	}

	// KESEHATAN FISIK: 10 checklist rows plus 3 metric rows, immediately
	// above the attendance (Absensi) block.
	if len(view.HealthRows) > 0 {
		if pdf.GetY()+105 > pageBottom {
			pdf.AddPage()
		}

		pdf.SetFont("Times", "B", 12)
		pdf.SetTextColor(6, 95, 70) // #065F46, same as the HTML section title
		pdf.CellFormat(190, 7.5, "KESEHATAN FISIK", "", 1, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)

		widths := []float64{12, 103, 25, 25, 25}
		headers := []string{"NO", "PEMERIKSAAN KESEHATAN", "KURANG", "CUKUP", "BAIK"}
		headerH := 8.0
		drawHealthHeader := func() {
			headerY := pdf.GetY()
			x := 10.0
			pdf.SetFillColor(236, 253, 245) // #ECFDF5
			for _, w := range widths {
				pdf.Rect(x, headerY, w, headerH, "FD")
				x += w
			}
			pdf.SetFillColor(255, 255, 255)
			x = 10.0
			for i, h := range headers {
				drawPDFTableCell(pdf, x, headerY, widths[i], headerH, []string{h}, 5.0, "C", true, "")
				x += widths[i]
			}
			pdf.SetXY(10.0, headerY+headerH)
		}
		drawHealthHeader()

		for _, row := range view.HealthRows {
			rowH := 6.5
			if pdf.GetY()+rowH > pageBottom {
				pdf.AddPage()
				drawHealthHeader()
			}
			rowY := pdf.GetY()
			drawPDFTableCell(pdf, 10.0, rowY, widths[0], rowH, []string{fmt.Sprintf("%d", row.No)}, 5.0, "C", false, "1")
			drawPDFTableCell(pdf, 10.0+widths[0], rowY, widths[1], rowH, []string{row.Label}, 5.0, "L", false, "1")
			if row.IsMetric {
				// Value spans KURANG + CUKUP + BAIK (25mm * 3 = 75mm).
				pdf.Rect(125.0, rowY, 75.0, rowH, "D")
				pdf.SetFont("Times", "B", 10)
				pdf.SetXY(125.0, rowY)
				pdf.CellFormat(75.0, rowH, row.ValueStr, "", 0, "C", false, 0, "")
			} else {
				drawPDFCheckmarkCell(pdf, 125.0, rowY, 25.0, rowH, row.Rating == 1)
				drawPDFCheckmarkCell(pdf, 150.0, rowY, 25.0, rowH, row.Rating == 2)
				drawPDFCheckmarkCell(pdf, 175.0, rowY, 25.0, rowH, row.Rating == 3)
			}
			pdf.SetXY(10.0, rowY+rowH)
		}
		pdf.Ln(3)
	}

	if pdf.GetY() > 235 {
		pdf.AddPage()
	}

	pdf.Ln(3)
	pdf.SetFont("Times", "", 12)
	pdf.Cell(0, 6.5, fmt.Sprintf("Absensi: Sakit %d | Izin %d | Alpha %d", view.SickDays, view.PermissionDays, view.AbsentDays))
	pdf.Ln(6)
	pdf.MultiCell(0, 6.0, sanitizePDFText("Catatan Wali Kelas: "+view.HomeroomNote), "", "L", false)

	// Refleksi Orang Tua is always present on the printed card. When the parent
	// has not submitted a written reflection, leave a roomy bordered box for
	// them to write by hand after the report card is printed.
	pdf.Ln(2)
	pdf.SetFont("Times", "B", 12)
	pdf.CellFormat(190, 6.5, "Refleksi Orang Tua:", "", 1, "L", false, 0, "")
	pdf.SetFont("Times", "", 12)
	if reflection := sanitizePDFText(strings.TrimSpace(view.ParentReflectionText)); reflection != "" {
		pdf.MultiCell(190, 6.0, reflection, "1", "L", false)
	} else {
		const reflectionBoxH = 34.0
		_, bottomMargin := pdf.GetAutoPageBreak()
		if pdf.GetY()+reflectionBoxH > 297.0-bottomMargin {
			pdf.AddPage()
		}
		boxY := pdf.GetY()
		pdf.Rect(10.0, boxY, 190.0, reflectionBoxH, "D")
		pdf.SetXY(10.0, boxY+reflectionBoxH)
	}
	// The footer stays clean and borderless in a 2-row layout:
	// Row 1: Parent (left) & Place/Date + Homeroom Teacher (right);
	// Row 2: Principal centered below.
	pdf.Ln(5)
	_, sigBottomMargin := pdf.GetAutoPageBreak()
	if pdf.GetY()+88.0 > 297.0-sigBottomMargin {
		pdf.AddPage()
	}
	sigTopY := pdf.GetY()

	const sigLeftX = 10.0
	const sigColWidth = 95.0
	const sigRightX = sigLeftX + sigColWidth
	const sigGap = 20.0

	// Row 1 Left: Parent / Guardian
	pdf.SetFont("Times", "", 12)
	pdf.SetXY(sigLeftX, sigTopY)
	pdf.CellFormat(sigColWidth, 5.5, "Mengetahui :", "", 0, "C", false, 0, "")
	pdf.SetXY(sigLeftX, sigTopY+5.5)
	pdf.CellFormat(sigColWidth, 5.5, "Orang Tua Siswa", "", 0, "C", false, 0, "")
	pdf.SetXY(sigLeftX, sigTopY+11+sigGap)
	pdf.SetFont("Times", "BU", 12)
	pdf.MultiCell(sigColWidth, 5.5, sanitizePDFText(view.ParentName), "", "C", false)
	leftBottomY := pdf.GetY()
	pdf.SetFont("Times", "", 12)

	// Row 1 Right: Place/Date + Homeroom Teacher
	pdf.SetXY(sigRightX, sigTopY)
	pdf.CellFormat(sigColWidth, 5.5, sanitizePDFText(fmt.Sprintf("%s, %s", view.ReportPlace, view.ReportDate)), "", 0, "C", false, 0, "")
	pdf.SetXY(sigRightX, sigTopY+5.5)
	pdf.CellFormat(sigColWidth, 5.5, "Wali Kelas", "", 0, "C", false, 0, "")
	pdf.SetXY(sigRightX, sigTopY+11+sigGap)
	pdf.SetFont("Times", "BU", 12)
	pdf.MultiCell(sigColWidth, 5.5, sanitizePDFText(view.HomeroomTeach), "", "C", false)
	rightBottomY := pdf.GetY()
	pdf.SetFont("Times", "", 12)
	if homeroomNIP := strings.TrimSpace(view.HomeroomTeachNIP); homeroomNIP != "" {
		pdf.SetFont("Times", "", 9)
		pdf.SetXY(sigRightX, rightBottomY+0.5)
		pdf.CellFormat(sigColWidth, 4.5, sanitizePDFText("NIP. "+homeroomNIP), "", 0, "C", false, 0, "")
		rightBottomY = pdf.GetY() + 4.5
		pdf.SetFont("Times", "", 12)
	}

	// Row 2: Centered Principal below Row 1
	row2Y := leftBottomY
	if rightBottomY > row2Y {
		row2Y = rightBottomY
	}
	row2Y += 5.0

	principalTitle := "Kepala Sekolah"
	if schoolName := strings.TrimSpace(view.SchoolName); schoolName != "" {
		principalTitle = "Kepala " + schoolName
	}
	pdf.SetFont("Times", "", 12)
	pdf.SetXY(sigLeftX, row2Y)
	pdf.CellFormat(190.0, 5.5, "Mengetahui :", "", 0, "C", false, 0, "")
	pdf.SetXY(sigLeftX, row2Y+5.5)
	pdf.CellFormat(190.0, 5.5, sanitizePDFText(principalTitle), "", 0, "C", false, 0, "")
	pdf.SetXY(sigLeftX, row2Y+11+sigGap)
	pdf.SetFont("Times", "BU", 12)
	pdf.MultiCell(190.0, 5.5, sanitizePDFText(view.PrincipalName), "", "C", false)
	row2BottomY := pdf.GetY()
	pdf.SetFont("Times", "", 12)
	if principalNIP := strings.TrimSpace(view.PrincipalNIP); principalNIP != "" {
		pdf.SetFont("Times", "", 9)
		pdf.SetXY(sigLeftX, row2BottomY+0.5)
		pdf.CellFormat(190.0, 4.5, sanitizePDFText("NIP. "+principalNIP), "", 0, "C", false, 0, "")
		row2BottomY = pdf.GetY() + 4.5
		pdf.SetFont("Times", "", 12)
	}

	pdf.SetY(row2BottomY + 2)
}

// dedupGradesByBookID collapses duplicate grade rows for the same book so a
// single indicator can never appear twice on a report card. Input is expected
// to be ordered by "book_id asc, updated_at desc", so the first row seen for a
// book is the most recently updated one. A non-empty score from a duplicate is
// preferred over an empty one.
func dedupGradesByBookID(grades []models.Grade) []models.Grade {
	deduped := make([]models.Grade, 0, len(grades))
	indexByBookID := make(map[string]int, len(grades))
	for _, g := range grades {
		if idx, seen := indexByBookID[g.BookID]; seen {
			if strings.TrimSpace(deduped[idx].FinalScore) == "" && strings.TrimSpace(g.FinalScore) != "" {
				deduped[idx] = g
			}
			continue
		}
		indexByBookID[g.BookID] = len(deduped)
		deduped = append(deduped, g)
	}
	return deduped
}

func (r *reportRepository) buildReportView(studentID string, c *gin.Context) (reportView, int, error) {
	schoolID, role, ok := requireTenant(c)
	if !ok {
		return reportView{}, http.StatusUnauthorized, fmt.Errorf("missing school context")
	}

	semester, err := parseRequiredInt(c, "semester")
	if err != nil {
		return reportView{}, http.StatusBadRequest, err
	}
	academicYear := c.Query("academic_year")
	if academicYear == "" {
		return reportView{}, http.StatusBadRequest, fmt.Errorf("academic_year is required")
	}

	var student models.Student
	studentQuery := r.DB.Where("id = ?", studentID)
	if role != "super_admin" {
		studentQuery = studentQuery.Where("school_id = ?", *schoolID)
	}
	if err := studentQuery.First(&student).Error(); err != nil {
		return reportView{}, http.StatusNotFound, fmt.Errorf("student not found")
	}
	if !auth.IsSchoolOversightRole(role) && role != "" {
		actor, ok := resolveActor(r.DB, c)
		if !ok {
			return reportView{}, http.StatusUnauthorized, fmt.Errorf("missing user context")
		}
		allowed, err := CanAccessStudent(r.DB, actor, student.ID)
		if err != nil {
			return reportView{}, http.StatusInternalServerError, fmt.Errorf("failed to verify student access")
		}
		if !allowed {
			return reportView{}, http.StatusNotFound, fmt.Errorf("student not found")
		}
	}
	var frozen models.ReportCard
	frozenQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ? AND status = ?", studentID, semester, academicYear, models.ReportCardFinalized)
	if role != "super_admin" {
		frozenQuery = frozenQuery.Where("school_id = ?", *schoolID)
	}
	if err := frozenQuery.First(&frozen).Error(); err == nil && len(frozen.Snapshot) > 0 {
		var snapshot reportView
		if json.Unmarshal(frozen.Snapshot, &snapshot) == nil {
			normalizeReportView(&snapshot)
			targetSchoolID := ""
			if frozen.SchoolID != nil && strings.TrimSpace(*frozen.SchoolID) != "" {
				targetSchoolID = strings.TrimSpace(*frozen.SchoolID)
			} else if student.SchoolID != nil && strings.TrimSpace(*student.SchoolID) != "" {
				targetSchoolID = strings.TrimSpace(*student.SchoolID)
			}
			if targetSchoolID != "" && r.DB != nil {
				var liveSchool struct {
					Logo                   string `gorm:"column:logo"`
					ReportWatermarkEnabled bool   `gorm:"column:report_watermark_enabled"`
				}
				if err := r.DB.Model(&models.School{}).
					Select("logo, report_watermark_enabled").
					Where("id = ?", targetSchoolID).
					Take(&liveSchool).Error; err == nil {
					snapshot.ReportWatermarkEnabled = liveSchool.ReportWatermarkEnabled
					if strings.TrimSpace(snapshot.SchoolLogo) == "" {
						snapshot.SchoolLogo = liveSchool.Logo
					}
				}
			}
			return snapshot, http.StatusOK, nil
		}
	}

	effectiveSchoolID := ""
	if student.SchoolID != nil && strings.TrimSpace(*student.SchoolID) != "" {
		effectiveSchoolID = strings.TrimSpace(*student.SchoolID)
	} else if schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		effectiveSchoolID = strings.TrimSpace(*schoolID)
	}

	studentClassID := resolveStudentClassID(r.DB, effectiveSchoolID, studentID, academicYear, semester)
	if studentClassID == "" && student.ClassID != nil {
		studentClassID = strings.TrimSpace(*student.ClassID)
	}

	className := "-"
	homeroom := "__________________"
	homeroomNIP := ""
	if studentClassID != "" {
		var class models.Class
		classQuery := r.DB.Where("id = ?", studentClassID)
		if effectiveSchoolID != "" {
			classQuery = classQuery.Where("school_id = ?", effectiveSchoolID)
		}
		if err := classQuery.First(&class).Error(); err == nil {
			className = class.Name
			if class.HomeroomTeacherID != nil {
				var teacher models.User
				teacherQuery := r.DB.Where("id = ?", *class.HomeroomTeacherID)
				if effectiveSchoolID != "" {
					teacherQuery = teacherQuery.Where("school_id = ?", effectiveSchoolID)
				}
				if err := teacherQuery.First(&teacher).Error(); err == nil {
					if strings.TrimSpace(teacher.NamaLengkap) != "" {
						homeroom = strings.TrimSpace(teacher.NamaLengkap)
					} else {
						homeroom = teacher.Username
					}
					homeroomNIP = strings.TrimSpace(teacher.NIP)
				}
			}
		}
	}

	// Resolve strict leaf-explicit curriculum scope for this student's school,
	// class, and semester. Always scoped to effectiveSchoolID (even when
	// super_admin calls without ?school_id=) to prevent cross-tenant leaks.
	var assignedScope *classAssignedScope
	if effectiveSchoolID != "" {
		scope, scopeErr := resolveClassAssignedScope(r.DB, effectiveSchoolID, studentClassID, semester, true)
		if scopeErr != nil {
			return reportView{}, http.StatusInternalServerError, fmt.Errorf("failed to resolve class assessment scope")
		}
		assignedScope = scope
	}

	var grades []models.Grade
	gradesQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		gradesQuery = gradesQuery.Where("school_id = ?", effectiveSchoolID)
	}
	// Order by updated_at desc within each book so that, if duplicate grade
	// rows ever exist for the same book, the most recently updated one comes
	// first and is the one retained by the dedup pass below.
	if err := gradesQuery.Order("book_id asc, updated_at desc").Find(&grades).Error; err != nil {
		return reportView{}, http.StatusInternalServerError, fmt.Errorf("failed to fetch report data")
	}
	// A single indicator (BookID) must NEVER appear twice on a student's
	// report card.
	grades = dedupGradesByBookID(grades)

	// Strict leaf-explicit filtering: exclude historical/stale grades whose
	// book_id is not an explicitly assigned leaf for this class & semester
	// without deleting any rows from grades.
	if assignedScope != nil {
		filteredGrades := make([]models.Grade, 0, len(grades))
		for _, g := range grades {
			if assignedScope.LeafBookIDSet[g.BookID] {
				filteredGrades = append(filteredGrades, g)
			}
		}
		grades = filteredGrades
	}

	// Pre-load narratives for this student & term so manual-only narratives
	// (even before any grades exist) can still be previewed.
	var narrativeModels []models.DevelopmentNarrative
	narrativeQuery := r.DB.Preload("Book").Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		narrativeQuery = narrativeQuery.Where("school_id = ?", effectiveSchoolID)
	}
	narrativeQuery.Order("created_at asc").Find(&narrativeModels)

	if len(grades) == 0 && len(narrativeModels) == 0 {
		return reportView{}, http.StatusNotFound, fmt.Errorf("report data not found for this term")
	}

	// Pre-load Assessment Group Subjects for this class. Use the same ordering
	// as ListClassAssessmentGroups so report card sections follow the order set
	// in Kelompok Penilaian rather than the UUID order of the graded books.
	bookToGroupMap := make(map[string]string)
	groupOrderIndex := make(map[string]int)
	if studentClassID != "" {
		var groups []models.AssessmentGroup
		groupQuery := r.DB.Preload("Subjects").Where("class_id = ?", studentClassID)
		if effectiveSchoolID != "" {
			groupQuery = groupQuery.Where("school_id = ?", effectiveSchoolID)
		}
		groupQuery.Order("created_at asc").Find(&groups)
		for idx, g := range groups {
			order := idx + 1
			if _, exists := groupOrderIndex[g.Name]; !exists {
				groupOrderIndex[g.Name] = order
			}
			if key := strings.ToLower(strings.TrimSpace(g.Name)); key != "" {
				if _, exists := groupOrderIndex[key]; !exists {
					groupOrderIndex[key] = order
				}
			}
			for _, asgn := range g.Subjects {
				bookToGroupMap[asgn.BookID] = g.Name
			}
		}
	}

	// Build set of graded books (with non-empty final_score) for adaptive parent-child detection
	gradedBookIDs := make(map[string]bool, len(grades))
	for _, g := range grades {
		if strings.TrimSpace(g.FinalScore) != "" {
			gradedBookIDs[g.BookID] = true
		}
	}

	// Index books once (reusing assignedScope when available) so evidence
	// uploaded against a root element can also be found by descendant rows.
	var allBooks []models.Book
	var booksByID map[string]models.Book
	var childrenByParentID map[string][]models.Book
	if assignedScope != nil {
		allBooks = assignedScope.AllBooks
		booksByID = assignedScope.BooksByID
		childrenByParentID = assignedScope.ChildrenByParentID
	} else {
		booksByID = make(map[string]models.Book)
		allBooksQuery := r.DB
		if effectiveSchoolID != "" {
			allBooksQuery = allBooksQuery.Where("school_id = ?", effectiveSchoolID)
		}
		allBooksQuery.Find(&allBooks)
		childrenByParentID = make(map[string][]models.Book, len(allBooks))
		for _, book := range allBooks {
			booksByID[book.ID] = book
			parentID := ""
			if book.ParentID != nil {
				parentID = strings.TrimSpace(*book.ParentID)
			}
			childrenByParentID[parentID] = append(childrenByParentID[parentID], book)
		}
	}

	// Authoritative Elemen & Capaian DFS traversal position for every book.
	// Report rows are ordered by this index — never by assessment code.
	treePosByBookID := computeBookTreeOrder(allBooks)

	hasAnyChildren := func(bookID string) bool {
		return len(childrenByParentID[bookID]) > 0
	}
	hasAnyGradedDescendant := func(bookID string) bool {
		visited := map[string]bool{bookID: true}
		var walk func(string) bool
		walk = func(id string) bool {
			for _, child := range childrenByParentID[id] {
				if visited[child.ID] {
					continue
				}
				visited[child.ID] = true
				if gradedBookIDs[child.ID] || walk(child.ID) {
					return true
				}
			}
			return false
		}
		return walk(bookID)
	}

	var evidenceModels []models.StudentEvidence
	evidenceQuery := r.DB.Preload("Book").Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		evidenceQuery = evidenceQuery.Where("school_id = ?", effectiveSchoolID)
	}
	evidenceQuery.Order("book_id asc, display_order asc").Find(&evidenceModels)
	evidenceByBook := map[string][]reportEvidenceView{}
	for _, item := range evidenceModels {
		if len(booksByID) > 0 {
			if _, activeBook := booksByID[item.BookID]; !activeBook {
				continue
			}
		}
		ev := reportEvidenceView{Caption: item.Caption, DataURL: evidenceDataURL(item), Path: item.FilePath}
		keys := []string{item.BookID}
		if rootID := rootBookID(booksByID, item.BookID); rootID != "" && rootID != item.BookID {
			keys = append(keys, rootID)
		}
		if item.Book != nil {
			keys = append(keys, strings.ToLower(strings.TrimSpace(item.Book.Title)), normalizeNarrativeKey(item.Book.Title))
		}
		if book, ok := booksByID[item.BookID]; ok {
			keys = append(keys, strings.ToLower(strings.TrimSpace(book.Title)), normalizeNarrativeKey(book.Title))
		}
		seenKeys := make(map[string]bool, len(keys))
		for _, key := range keys {
			key = strings.TrimSpace(key)
			if key == "" || seenKeys[key] {
				continue
			}
			seenKeys[key] = true
			evidenceByBook[key] = append(evidenceByBook[key], ev)
		}
	}

	narrativeByBookID := make(map[string]models.DevelopmentNarrative, len(narrativeModels))
	narrativeByTitle := make(map[string]models.DevelopmentNarrative, len(narrativeModels))
	for _, item := range narrativeModels {
		if len(booksByID) > 0 {
			if _, activeBook := booksByID[item.BookID]; !activeBook {
				continue
			}
		}
		if assignedScope != nil && assignedScope.HasConfiguredGroups {
			rootID := rootBookID(booksByID, item.BookID)
			if !assignedScope.AssignedRootIDSet[rootID] {
				continue
			}
		}
		narrativeByBookID[item.BookID] = item
		if item.Book != nil {
			rawTitle := strings.ToLower(strings.TrimSpace(item.Book.Title))
			narrativeByTitle[rawTitle] = item
			narrativeByTitle[normalizeNarrativeKey(item.Book.Title)] = item
		}
	}

	// Assessment-type lookups are cached per book: both the Section I narrative
	// filter and the root-layout scan below need the same answer, and resolving
	// the parent chain repeatedly would reintroduce N+1 queries.
	assessmentTypeCache := make(map[string]*models.AssessmentType)
	assessmentTypeLoaded := make(map[string]bool)
	assessmentTypeFor := func(bookID string, book models.Book) *models.AssessmentType {
		key := strings.TrimSpace(bookID)
		if !assessmentTypeLoaded[key] {
			assessmentTypeLoaded[key] = true
			assessmentTypeCache[key] = resolveAssessmentTypeForBook(r.DB, book)
		}
		return assessmentTypeCache[key]
	}

	type orderedNarrative struct {
		rootID string
		view   reportNarrativeView
	}
	orderedNarratives := make([]orderedNarrative, 0, len(narrativeModels))
	addedNarrativeKeys := make(map[string]bool)
	for _, item := range narrativeModels {
		if _, activeBook := booksByID[item.BookID]; !activeBook {
			continue
		}
		// A narrative saved on a sub-element (1.1, 1.2, ...) is rendered on its
		// root development element card, never as a separate box.
		rootID, rootTitle := resolveNarrativeRootTarget(booksByID, item.BookID, "")
		// When the class has configured assessment groups, keep only roots that
		// have at least one explicitly assigned leaf for this class.
		if assignedScope != nil && assignedScope.HasConfiguredGroups && !assignedScope.AssignedRootIDSet[rootID] {
			continue
		}
		// Stale rows (e.g. a development_narratives row saved for Muatan Lokal)
		// must not create a Section I card for an element whose scale renders
		// exclusively as a Section II table (matrix_checklist / numeric_table).
		if rootBook, ok := booksByID[rootID]; ok {
			if isTableReportLayout(assessmentTypeFor(rootID, rootBook)) {
				continue
			}
		} else if item.Book != nil {
			if isTableReportLayout(assessmentTypeFor(item.BookID, *item.Book)) {
				continue
			}
		}
		name := "Elemen Perkembangan"
		if rootTitle != "" && rootID != item.BookID {
			name = rootTitle
		} else if item.Book != nil {
			name = item.Book.Title
		} else if rootTitle != "" {
			name = rootTitle
		}
		text := strings.TrimSpace(item.FinalText)
		if text == "" {
			text = strings.TrimSpace(item.GeneratedText)
		}
		evs := lookupEvidence(evidenceByBook, narrativeEvidenceKeys(name, item.BookID, rootID)...)

		normName := normalizeNarrativeKey(name)
		existingIdx := -1
		for i := range orderedNarratives {
			if normalizeNarrativeKey(orderedNarratives[i].view.ElementName) == normName {
				existingIdx = i
				break
			}
		}
		if existingIdx >= 0 {
			// Prefer an authoritative root-level narrative, otherwise just fill
			// an empty card. Never duplicate the same element.
			if orderedNarratives[existingIdx].rootID == "" && rootID != "" {
				orderedNarratives[existingIdx].rootID = rootID
			}
			if strings.TrimSpace(text) != "" && (strings.TrimSpace(orderedNarratives[existingIdx].view.Text) == "" || rootID == item.BookID) {
				orderedNarratives[existingIdx].view.Text = text
			}
			if len(orderedNarratives[existingIdx].view.Evidences) == 0 && len(evs) > 0 {
				orderedNarratives[existingIdx].view.Evidences = evs
				orderedNarratives[existingIdx].view.PhotoSlots = buildPhotoSlots(evs)
			}
		} else {
			orderedNarratives = append(orderedNarratives, orderedNarrative{
				rootID: rootID,
				view: reportNarrativeView{
					ElementName: name,
					Text:        text,
					Evidences:   evs,
					PhotoSlots:  buildPhotoSlots(evs),
				},
			})
		}
		addedNarrativeKeys["id:"+item.BookID] = true
		if rootID != "" {
			addedNarrativeKeys["id:"+rootID] = true
		}
		addedNarrativeKeys[strings.ToLower(strings.TrimSpace(name))] = true
		addedNarrativeKeys[normName] = true
	}

	// Remember which roots are rendered as Section II tables and which carry
	// narrative_evidence grades. A root whose graded descendants all use a
	// table layout (e.g. KAIH) must never get a blank Section I card.
	type rootLayout struct{ table, narrative bool }
	rootLayoutInfo := make(map[string]rootLayout)
	for _, g := range grades {
		book, ok := booksByID[g.BookID]
		if !ok {
			continue
		}
		info := rootLayoutInfo[rootBookID(booksByID, g.BookID)]
		at := assessmentTypeFor(g.BookID, book)
		if isTableReportLayout(at) {
			info.table = true
		}
		if at != nil && strings.EqualFold(strings.TrimSpace(at.ReportLayout), "narrative_evidence") {
			info.narrative = true
		}
		rootLayoutInfo[rootBookID(booksByID, g.BookID)] = info
	}

	// Ensure element cards and photo slots always render in the HTML preview and PDF print,
	// even when the teacher has not generated narrative text yet (no development_narratives rows).
	// Fall back to the school's root foundation elements, attaching any evidences uploaded for them.
	// Always scope to effectiveSchoolID (even for super_admin when schoolID == nil).
	var rootElements []models.Book
	rootElQuery := r.DB.Where("parent_id IS NULL AND (category = 'foundation_element' OR category = '' OR category IS NULL)")
	if effectiveSchoolID != "" {
		rootElQuery = rootElQuery.Where("school_id = ?", effectiveSchoolID)
	}
	// Elemen & Capaian tree order at root level — never code order.
	rootElQuery.Order("order_no asc, created_at asc, title asc").Find(&rootElements)

	// Once the student has a real Section I narrative (saved text/evidence or a
	// graded narrative_evidence element), any remaining root with no text, no
	// evidence and no narrative grades is just a blank placeholder. Skip it —
	// including roots created in the UI with the default "foundation_element"
	// category (e.g. Dimensi Lulusan / KAIH) that have nothing to show.
	hasSectionIAnchor := len(orderedNarratives) > 0
	if !hasSectionIAnchor {
		for _, info := range rootLayoutInfo {
			if info.narrative {
				hasSectionIAnchor = true
				break
			}
		}
	}

	for _, rootEl := range rootElements {
		// When the class has configured assessment groups, only roots with
		// >= 1 explicitly assigned leaf for this class may render in Section I.
		if assignedScope != nil && assignedScope.HasConfiguredGroups && !assignedScope.AssignedRootIDSet[rootEl.ID] {
			continue
		}
		// Table-layout elements (matrix_checklist / numeric_table) are rendered
		// only in Section II. Never let the fallback create a redundant, usually
		// blank, narrative card for them in Section I.
		at := assessmentTypeFor(rootEl.ID, rootEl)
		if isTableReportLayout(at) {
			continue
		}
		layout := rootLayoutInfo[rootEl.ID]
		if layout.table && !layout.narrative {
			continue
		}
		keyID := "id:" + rootEl.ID
		keyTitle := strings.ToLower(strings.TrimSpace(rootEl.Title))
		if addedNarrativeKeys[keyID] || addedNarrativeKeys[keyTitle] || addedNarrativeKeys[normalizeNarrativeKey(rootEl.Title)] {
			continue
		}
		evs := lookupEvidence(evidenceByBook, narrativeEvidenceKeys(rootEl.Title, rootEl.ID, rootEl.ID)...)
		var text string
		if n, ok := narrativeByBookID[rootEl.ID]; ok {
			text = strings.TrimSpace(n.FinalText)
			if text == "" {
				text = strings.TrimSpace(n.GeneratedText)
			}
		} else if n, ok := narrativeByTitle[keyTitle]; ok {
			text = strings.TrimSpace(n.FinalText)
			if text == "" {
				text = strings.TrimSpace(n.GeneratedText)
			}
		}
		// Roots without authored narrative text, evidence or narrative_evidence
		// grades must not appear as empty "- / LAMPIRAN ..." cards in Section I.
		// Non-foundation roots are always skipped; foundation roots are skipped
		// as soon as the student has at least one real narrative/grade elsewhere.
		isBlank := text == "" && len(evs) == 0 && !layout.narrative
		if isBlank && (hasSectionIAnchor || !strings.EqualFold(strings.TrimSpace(rootEl.Category), "foundation_element")) {
			continue
		}
		orderedNarratives = append(orderedNarratives, orderedNarrative{
			rootID: rootEl.ID,
			view: reportNarrativeView{
				ElementName: rootEl.Title,
				Text:        text,
				Evidences:   evs,
				PhotoSlots:  buildPhotoSlots(evs),
			},
		})
		addedNarrativeKeys[keyID] = true
		addedNarrativeKeys[keyTitle] = true
	}

	groupsMap := make(map[string][]reportRow)
	var orderedGroups []string

	mappingCache := make(map[string][]models.BookNarrativeMapping)
	mappingsFor := func(bookID string) []models.BookNarrativeMapping {
		if rows, ok := mappingCache[bookID]; ok {
			return rows
		}
		var rows []models.BookNarrativeMapping
		q := r.DB.Where("subject_id = ?", bookID)
		if effectiveSchoolID != "" {
			q = q.Where("school_id = ?", effectiveSchoolID)
		}
		q.Order("id asc").Find(&rows)
		mappingCache[bookID] = rows
		return rows
	}

	var total float64
	gradedCount := 0
	type pendingNarrativeGroup struct {
		targetBookID string
		targetTitle  string
		rows         []reportRow
		evs          []reportEvidenceView
	}
	var pendingNarrativeOrder []string
	pendingNarratives := make(map[string]*pendingNarrativeGroup)

	for i, g := range grades {
		subject := fmt.Sprintf("Mapel %s", g.BookID)
		var parentSubject string
		var rowFormat string
		var inputType string
		var parsedOptions []string
		var effectiveAssessmentTypeID *string
		var assessmentType *models.AssessmentType

		bookQuery := r.DB.Preload("Parent").Preload("AssessmentType").Preload("Children").Where("id = ?", g.BookID)
		if effectiveSchoolID != "" {
			bookQuery = bookQuery.Where("school_id = ?", effectiveSchoolID)
		}

		var book models.Book
		if err := bookQuery.First(&book).Error(); err == nil {
			// A book with ANY children in the curriculum tree is a container /
			// header, never a leaf indicator — even when the grades live on
			// grandchildren (e.g. Muatan Lokal -> Bahasa Jawa ->
			// Bekomunikasi dengan Bahasa Jawa) and a stale grade was saved
			// directly on the level-1 root. Descendants at any depth count.
			if hasAnyChildren(book.ID) || hasAnyGradedDescendant(book.ID) || strings.TrimSpace(g.FinalScore) == "" {
				continue
			}
			subject = book.Title
			if book.Parent != nil {
				parentSubject = book.Parent.Title
			}
			effectiveAssessmentTypeID = book.AssessmentTypeID
			assessmentType = book.AssessmentType
			if assessmentType == nil {
				if !assessmentTypeLoaded[g.BookID] {
					assessmentTypeLoaded[g.BookID] = true
					assessmentTypeCache[g.BookID] = resolveAssessmentTypeForBook(r.DB, book)
				}
				assessmentType = assessmentTypeCache[g.BookID]
			}
			if assessmentType != nil {
				if effectiveAssessmentTypeID == nil || strings.TrimSpace(*effectiveAssessmentTypeID) == "" {
					atID := assessmentType.ID
					effectiveAssessmentTypeID = &atID
				}
				inputType = assessmentType.InputType
				if assessmentType.Options != "" {
					_ = json.Unmarshal([]byte(assessmentType.Options), &parsedOptions)
				}

				layoutOverride := strings.ToLower(strings.TrimSpace(assessmentType.ReportLayout))
				switch layoutOverride {
				case "matrix_checklist":
					rowFormat = "B"
				case "narrative_evidence":
					rowFormat = "A"
				case "numeric_table":
					rowFormat = "number"
				default:
					if inputType == "select" || len(parsedOptions) > 0 {
						rowFormat = "B"
					} else {
						rowFormat = "number"
					}
				}
			} else {
				if _, err := strconv.ParseFloat(strings.TrimSpace(g.FinalScore), 64); err != nil && strings.TrimSpace(g.FinalScore) != "" {
					rowFormat = "B"
					inputType = "select"
				} else {
					rowFormat = "number"
				}
			}
		} else {
			if strings.TrimSpace(g.FinalScore) == "" {
				continue
			}
			rowFormat = "number"
		}

		// Preserve the configured sibling/group order for uncoded rows (e.g.
		// Muatan Lokal and PAI entries that have no assessment-grid code prefix).
		parentOrderNo := 0
		if book.Parent != nil {
			parentOrderNo = book.Parent.OrderNo
		}

		// When assessmentType has report_layout == "narrative_evidence" (rowFormat == "A"),
		// collect all child indicator points into a single paragraph in Section I (view.Narratives)
		// and NEVER include them in Section II sequence checklist tables.
		if rowFormat == "A" {
			// Every indicator under a root element (its 1.1, 1.2, 1.3, 1.4
			// sub-elements and their TP points) belongs to ONE narrative box.
			// Using the immediate parent here would create a separate box for
			// each sub-element, which is not the report-card layout.
			targetBookID, targetTitle := resolveNarrativeRootTarget(booksByID, g.BookID, subject)
			parentSubject = targetTitle
			immediateParentID := ""
			if book.ParentID != nil {
				immediateParentID = strings.TrimSpace(*book.ParentID)
			}

			normKey := normalizeNarrativeKey(targetTitle)
			grp, exists := pendingNarratives[normKey]
			if !exists {
				grp = &pendingNarrativeGroup{
					targetBookID: targetBookID,
					targetTitle:  targetTitle,
				}
				pendingNarratives[normKey] = grp
				pendingNarrativeOrder = append(pendingNarrativeOrder, normKey)
			}

			// Photos are usually uploaded against the root element (e.g.
			// "1. Nilai Agama dan Budi Pekerti"), not the graded indicator.
			// Resolve the root id and also try the element title so grp.evs is
			// populated for every level of the book hierarchy.
			if len(grp.evs) == 0 {
				evs := lookupEvidence(evidenceByBook, narrativeEvidenceKeys(targetTitle, targetBookID, immediateParentID)...)
				if len(evs) == 0 {
					evs = lookupEvidence(evidenceByBook, narrativeEvidenceKeys(subject, g.BookID, immediateParentID, targetBookID)...)
				}
				if len(evs) > 0 {
					grp.evs = evs
				}
			}

			var rowMappings []models.BookNarrativeMapping
			// Nearest book in the leaf -> root chain that defines mappings
			// matching effectiveAssessmentTypeID wins (exact parity with Generate).
			chainMap := make(map[string][]models.BookNarrativeMapping)
			candidateIDs := []string{g.BookID}
			if immediateParentID != "" && immediateParentID != g.BookID {
				candidateIDs = append(candidateIDs, immediateParentID)
			}
			if targetBookID != "" && targetBookID != g.BookID && targetBookID != immediateParentID {
				candidateIDs = append(candidateIDs, targetBookID)
			}
			for _, cid := range candidateIDs {
				if m := mappingsFor(cid); len(m) > 0 {
					chainMap[cid] = m
				}
			}
			rowMappings = resolveChainNarrativeMappings(book, booksByID, effectiveAssessmentTypeID, chainMap)
			if len(rowMappings) == 0 {
				for _, cid := range candidateIDs {
					rowMappings = append(rowMappings, chainMap[cid]...)
				}
			}

			grp.rows = append(grp.rows, reportRow{
				No:                i + 1,
				Subject:           subject,
				ParentSubject:     parentSubject,
				OrderNo:           book.OrderNo,
				ParentOrderNo:     parentOrderNo,
				TreeOrder:         treePosByBookID[g.BookID],
				FinalScoreStr:     g.FinalScore,
				Notes:             g.Notes,
				RowFormat:         "A",
				InputType:         inputType,
				Options:           parsedOptions,
				Category:          book.Category,
				NodeType:          book.NodeType,
				AssessmentTypeID:  effectiveAssessmentTypeID,
				AssessmentType:    assessmentType,
				NarrativeMappings: rowMappings,
				BookID:            g.BookID,
				ParentBookID:      targetBookID,
				RootBookID:        targetBookID,
				RootSubject:       targetTitle,
				Evidences:         grp.evs,
			})
			continue
		}

		groupName := "Kelompok Umum"
		if mappedGroup, ok := bookToGroupMap[g.BookID]; ok {
			groupName = mappedGroup
		} else {
			// Level-3 indicators are often only mapped through their level-1
			// root (e.g. "Bekomunikasi dengan Bahasa Jawa" -> "Bahasa Jawa"
			// -> "Muatan Lokal"). Walk the whole ancestor chain so the graded
			// leaf still lands in the correct assessment group (MULOK).
			ancestorID := ""
			if book.ParentID != nil {
				ancestorID = strings.TrimSpace(*book.ParentID)
			}
			visitedAncestors := map[string]bool{g.BookID: true}
			for ancestorID != "" && !visitedAncestors[ancestorID] {
				visitedAncestors[ancestorID] = true
				if mappedGroup, ok := bookToGroupMap[ancestorID]; ok {
					groupName = mappedGroup
					break
				}
				ancestorBook, ok := booksByID[ancestorID]
				if !ok {
					break
				}
				ancestorID = ""
				if ancestorBook.ParentID != nil {
					ancestorID = strings.TrimSpace(*ancestorBook.ParentID)
				}
			}
		}
		if groupName == "Kelompok Umum" {
			if book.Category == "foundation_element" {
				groupName = "Capaian Perkembangan"
			} else if book.Category == "pai" {
				groupName = "Muatan Pendidikan Agama Islam (PAI)"
			} else if book.Category == "ppra" {
				groupName = "Profil Pelajar Rahmatan lil 'Alamin (PPRA)"
			} else if book.Category == "local_content" {
				groupName = "Muatan Lokal"
			} else if book.Category == "extracurricular" {
				groupName = "Ekstrakurikuler"
			} else if book.Category == "graduate_profile" || book.Category == "kokurikuler" {
				groupName = "Kokurikuler/P5 & 7 KAIH"
			}
		}

		if _, exists := groupsMap[groupName]; !exists {
			orderedGroups = append(orderedGroups, groupName)
		}

		val, _ := strconv.ParseFloat(g.FinalScore, 64)
		groupsMap[groupName] = append(groupsMap[groupName], reportRow{
			No: i + 1, Subject: subject, ParentSubject: parentSubject, OrderNo: book.OrderNo, ParentOrderNo: parentOrderNo, TreeOrder: treePosByBookID[g.BookID], FinalScoreStr: g.FinalScore, FinalScore: val, Predicate: predicate(val), Notes: g.Notes, RowFormat: rowFormat, InputType: inputType, Options: parsedOptions, Category: book.Category, NodeType: book.NodeType, BookID: g.BookID,
		})
		total += val
		gradedCount++
	}

	// Grades arrive ordered by book UUID, so the order in which Section II
	// groups were first encountered is arbitrary (e.g. "Esktra KuriKuler"
	// before "MULOK"). Put known groups back into their Kelompok Penilaian
	// order; unknown groups keep their relative position.
	groupOrder := func(name string) int {
		if order := groupOrderIndex[name]; order > 0 {
			return order
		}
		return groupOrderIndex[strings.ToLower(strings.TrimSpace(name))]
	}
	sort.SliceStable(orderedGroups, func(i, j int) bool {
		left, right := groupOrder(orderedGroups[i]), groupOrder(orderedGroups[j])
		if left > 0 && right > 0 {
			return left < right
		}
		if left > 0 {
			return true
		}
		return false
	})

	// matrix grades arrive ordered by UUID; sort them by assessment code so
	// B.1.1.1, B.1.1.2, ... B.1.1.10, B.1.2.1 render in the grid's order.
	for _, gn := range orderedGroups {
		sortReportRows(groupsMap[gn])
	}

	for _, normKey := range pendingNarrativeOrder {
		grp := pendingNarratives[normKey]
		rawKey := strings.ToLower(strings.TrimSpace(grp.targetTitle))
		var narText string
		if dn, ok := narrativeByBookID[grp.targetBookID]; ok {
			narText = strings.TrimSpace(dn.FinalText)
			if narText == "" {
				narText = strings.TrimSpace(dn.GeneratedText)
			}
		} else if dn, ok := narrativeByTitle[rawKey]; ok {
			narText = strings.TrimSpace(dn.FinalText)
			if narText == "" {
				narText = strings.TrimSpace(dn.GeneratedText)
			}
		} else if dn, ok := narrativeByTitle[normKey]; ok {
			narText = strings.TrimSpace(dn.FinalText)
			if narText == "" {
				narText = strings.TrimSpace(dn.GeneratedText)
			}
		}
		if narText == "" {
			narText = composeNarrativeParagraphFromRows(grp.targetTitle, studentDisplayName(student), grp.rows)
		}
		elemHeader := formatNarrativeElementHeader(grp.targetTitle)

		// The root element card is usually already present (fallback cards are
		// created for all root foundation elements). Merge the rolled-up TP
		// points into that single card instead of skipping them or creating a
		// duplicate card per sub-element.
		existingIdx := -1
		for i := range orderedNarratives {
			name := orderedNarratives[i].view.ElementName
			if normalizeNarrativeKey(name) == normKey || strings.EqualFold(strings.TrimSpace(name), grp.targetTitle) {
				existingIdx = i
				break
			}
		}
		if existingIdx >= 0 {
			if orderedNarratives[existingIdx].rootID == "" && grp.targetBookID != "" {
				orderedNarratives[existingIdx].rootID = grp.targetBookID
			}
			if strings.TrimSpace(orderedNarratives[existingIdx].view.Text) == "" && narText != "" {
				orderedNarratives[existingIdx].view.Text = narText
			}
			if len(orderedNarratives[existingIdx].view.Evidences) == 0 && len(grp.evs) > 0 {
				orderedNarratives[existingIdx].view.Evidences = grp.evs
				orderedNarratives[existingIdx].view.PhotoSlots = buildPhotoSlots(grp.evs)
			}
		} else {
			orderedNarratives = append(orderedNarratives, orderedNarrative{
				rootID: grp.targetBookID,
				view: reportNarrativeView{
					ElementName: elemHeader,
					Text:        narText,
					Evidences:   grp.evs,
					PhotoSlots:  buildPhotoSlots(grp.evs),
				},
			})
		}
		addedNarrativeKeys["id:"+grp.targetBookID] = true
		addedNarrativeKeys[rawKey] = true
		addedNarrativeKeys[normKey] = true
	}

	sort.SliceStable(orderedNarratives, func(i, j int) bool {
		posI := treePosByBookID[orderedNarratives[i].rootID]
		posJ := treePosByBookID[orderedNarratives[j].rootID]
		if posI > 0 && posJ > 0 {
			return posI < posJ
		}
		if posI > 0 {
			return true
		}
		return false
	})
	narratives := make([]reportNarrativeView, len(orderedNarratives))
	for i, item := range orderedNarratives {
		narratives[i] = item.view
	}

	avg := 0.0
	if gradedCount > 0 {
		avg = total / float64(gradedCount)
	}

	var groups []ReportGroupData
	for _, gn := range orderedGroups {
		groups = append(groups, ReportGroupData{GroupName: gn, Rows: groupsMap[gn]})
	}

	rank := 1
	if studentClassID != "" {
		rankSchoolID := schoolID
		if effectiveSchoolID != "" {
			sid := effectiveSchoolID
			rankSchoolID = &sid
		}
		rank = r.computeRank(studentClassID, studentID, semester, academicYear, rankSchoolID, role)
	}

	reportStatus := string(models.ReportCardDraft)
	finalizedAtStr := ""
	var rc models.ReportCard
	rcQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		rcQuery = rcQuery.Where("school_id = ?", effectiveSchoolID)
	}
	if err := rcQuery.First(&rc).Error(); err == nil {
		reportStatus = string(rc.Status)
		if rc.FinalizedAt != nil {
			finalizedAtStr = rc.FinalizedAt.Format("2006-01-02 15:04")
		}
	}

	school := models.School{Name: "E-Rapor Internal School"}
	schoolQuery := r.DB.Order("created_at asc")
	if effectiveSchoolID != "" {
		schoolQuery = schoolQuery.Where("id = ?", effectiveSchoolID)
	}
	_ = schoolQuery.First(&school).Error

	attendance := models.Attendance{}
	attendanceQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		attendanceQuery = attendanceQuery.Where("school_id = ?", effectiveSchoolID)
	}
	_ = attendanceQuery.First(&attendance).Error()

	note := models.ReportNote{HomeroomComment: "-"}
	noteQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		noteQuery = noteQuery.Where("school_id = ?", effectiveSchoolID)
	}
	_ = noteQuery.First(&note).Error()

	parentReflection := models.ParentReflection{}
	parentReflectionQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		parentReflectionQuery = parentReflectionQuery.Where("school_id = ?", effectiveSchoolID)
	}
	_ = parentReflectionQuery.First(&parentReflection).Error()

	var healthModels []models.StudentHealthExamination
	healthQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", studentID, semester, academicYear)
	if effectiveSchoolID != "" {
		healthQuery = healthQuery.Where("school_id = ?", effectiveSchoolID)
	}
	healthQuery.Order("period asc").Find(&healthModels)
	health := make([]reportHealthView, 0, len(healthModels))
	for _, item := range healthModels {
		date := "-"
		if item.ExaminationDate != nil {
			date = item.ExaminationDate.Format("02-01-2006")
		}
		ratings := fmt.Sprintf("Gizi %s; rambut %s; mata %s; telinga %s; hidung %s; mulut/gigi %s; kulit %s; kuku %s; badan %s; pakaian %s", healthRatingLabel(item.NutritionStatus), healthRatingLabel(item.HairHead), healthRatingLabel(item.VisionEyes), healthRatingLabel(item.HearingEars), healthRatingLabel(item.Nose), healthRatingLabel(item.MouthTeeth), healthRatingLabel(item.Skin), healthRatingLabel(item.Nails), healthRatingLabel(item.BodyHygiene), healthRatingLabel(item.ClothingHygiene))
		measurement := "-"
		parts := []string{}
		if item.WeightKg != nil {
			parts = append(parts, fmt.Sprintf("BB %.1f kg", *item.WeightKg))
		}
		if item.HeightCm != nil {
			parts = append(parts, fmt.Sprintf("TB %.1f cm", *item.HeightCm))
		}
		if item.HeadCircumference != nil {
			parts = append(parts, fmt.Sprintf("LK %.1f cm", *item.HeadCircumference))
		}
		if len(parts) > 0 {
			measurement = strings.Join(parts, "; ")
		}
		health = append(health, reportHealthView{Period: item.Period, Date: date, Ratings: ratings, Measurements: measurement, Notes: item.Notes})
	}

	var healthRows []reportHealthRow
	if len(healthModels) > 0 {
		// healthModels is ordered by period ascending; the last record is the
		// most recent examination and drives the physical report-card matrix.
		healthRows = buildReportHealthRows(healthModels[len(healthModels)-1])
	}

	verificationID := fmt.Sprintf("ERAPORT-%s-%d-%s", studentID, semester, academicYear)
	parentName := resolveReportParentName(student)

	rv := reportView{
		ReportTitle:            "Laporan Hasil Belajar Siswa",
		SchoolName:             school.Name,
		SchoolLogo:             school.Logo,
		ReportWatermarkEnabled: school.ReportWatermarkEnabled,
		SchoolAddress:          school.Address,
		SchoolNPSN:             school.NPSN,
		PrincipalName:          school.PrincipalName,
		PrincipalNIP:           strings.TrimSpace(school.PrincipalNIP),
		ParentName:             parentName,
		ReportPlace:            firstNonEmpty(school.ReportPlace, school.Kabupaten),
		ReportDate:             formatReportDateID(school.ReportDate),
		StudentName:            studentDisplayName(student),
		StudentEmail:           student.Email,
		StudentType:            student.Type,
		ClassName:              className,
		Semester:               semester,
		AcademicYear:           academicYear,
		Groups:                 groups,
		Average:                avg,
		Rank:                   rank,
		ReportStatus:           reportStatus,
		HomeroomTeach:          homeroom,
		HomeroomTeachNIP:       homeroomNIP,
		FinalizedAtStr:         finalizedAtStr,
		SickDays:               attendance.SickDays,
		PermissionDays:         attendance.PermissionDays,
		AbsentDays:             attendance.AbsentDays,
		HomeroomNote:           note.HomeroomComment,
		ParentReflectionText:   parentReflection.Reflection,
		ParentReflectionStatus: string(parentReflection.Status),
		VerificationID:         verificationID,
		Narratives:             narratives,
		Health:                 health,
		HealthRows:             healthRows,
	}

	normalizeReportView(&rv)
	return rv, http.StatusOK, nil
}

func (r *reportRepository) computeRank(classID string, studentID string, semester int, academicYear string, schoolID *string, role string) int {
	var students []models.Student
	query := r.DB.Where("class_id = ?", classID)
	if role != "super_admin" && schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	query.Order("nama asc, created_at asc").Find(&students)
	type score struct {
		studentID string
		avg       float64
	}
	list := make([]score, 0, len(students))
	for _, s := range students {
		var grades []models.Grade
		gradesQuery := r.DB.Where("student_id = ? AND semester = ? AND academic_year = ?", s.ID, semester, academicYear)
		if role != "super_admin" && schoolID != nil {
			gradesQuery = gradesQuery.Where("school_id = ?", *schoolID)
		}
		gradesQuery.Find(&grades)
		if len(grades) == 0 {
			continue
		}
		var total float64
		for _, g := range grades {
			val, _ := strconv.ParseFloat(g.FinalScore, 64)
			total += val
		}
		list = append(list, score{studentID: s.ID, avg: total / float64(len(grades))})
	}
	if len(list) == 0 {
		return 1
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].avg > list[j].avg })
	for i, item := range list {
		if item.studentID == studentID {
			return i + 1
		}
	}
	return len(list)
}

func resolveReportParentName(student models.Student) string {
	for _, candidate := range []string{student.NamaAyah, student.NamaIbu, student.NamaWali} {
		trimmed := strings.TrimSpace(candidate)
		if trimmed != "" && trimmed != "-" {
			return trimmed
		}
	}
	return "__________________"
}
