package database

import (
	_ "embed"
	"encoding/json"
	"log"
	"time"

	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

//go:embed kurmer_pondasi_v1_3.json
var kurmerPondasiV13JSON []byte

type curriculumSeedNode struct {
	Key               string  `json:"key"`
	Code              string  `json:"code"`
	Title             string  `json:"title"`
	Category          string  `json:"category"`
	NodeType          string  `json:"node_type"`
	Phase             string  `json:"phase"`
	SourceSheet       string  `json:"source_sheet"`
	ParentKey         *string `json:"parent_key"`
	OrderNo           int     `json:"order_no"`
	Semester          int     `json:"semester"`
	ReportVisible     bool    `json:"report_visible"`
	NarrativeTemplate string  `json:"narrative_template"`
}

type curriculumSeed struct {
	Code    string               `json:"code"`
	Name    string               `json:"name"`
	Version string               `json:"version"`
	Phase   string               `json:"phase"`
	Source  string               `json:"source"`
	Nodes   []curriculumSeedNode `json:"nodes"`
}

func seedCurriculumTemplate(db *gorm.DB, seed curriculumSeed) {
	if db == nil {
		return
	}
	var count int64
	db.Model(&models.CurriculumTemplate{}).Where("code = ? AND version = ?", seed.Code, seed.Version).Count(&count)
	if count > 0 {
		return
	}

	if err := db.Transaction(func(tx *gorm.DB) error {
		now := time.Now()
		template := models.CurriculumTemplate{
			Code:        seed.Code,
			Name:        seed.Name,
			Version:     seed.Version,
			Phase:       seed.Phase,
			Source:      seed.Source,
			IsActive:    true,
			PublishedAt: &now,
		}
		if err := tx.Create(&template).Error; err != nil {
			return err
		}
		ids := map[string]string{}
		for _, item := range seed.Nodes {
			var parentID *string
			if item.ParentKey != nil {
				id := ids[*item.ParentKey]
				parentID = &id
			}
			node := models.CurriculumTemplateNode{
				TemplateID:        template.ID,
				ParentID:          parentID,
				Code:              item.Code,
				Title:             item.Title,
				Category:          item.Category,
				NodeType:          item.NodeType,
				OrderNo:           item.OrderNo,
				Semester:          item.Semester,
				Phase:             item.Phase,
				ReportVisible:     item.ReportVisible,
				NarrativeTemplate: item.NarrativeTemplate,
				SourceSheet:       item.SourceSheet,
			}
			if err := tx.Create(&node).Error; err != nil {
				return err
			}
			ids[item.Key] = node.ID
		}
		return nil
	}); err != nil {
		log.Printf("failed to seed curriculum template %s v%s: %v", seed.Code, seed.Version, err)
	}
}

func seedKurmerPondasiTemplate(db *gorm.DB) {
	var seed curriculumSeed
	if err := json.Unmarshal(kurmerPondasiV13JSON, &seed); err != nil {
		log.Printf("failed to parse built-in curriculum seed: %v", err)
		return
	}
	if seed.Source == "" {
		seed.Source = "PAUD"
	} else {
		seed.Source = "PAUD | " + seed.Source
	}
	seedCurriculumTemplate(db, seed)
}

func strPtrSeed(s string) *string { return &s }

// BuiltinFaseAFTemplates returns Kurikulum Merdeka starter templates for SD (Fase A-C),
// SMP (Fase D), and SMA (Fase E-F).
func BuiltinFaseAFTemplates() []curriculumSeed {
	buildSubjectNodes := func(prefix, phase, jenjang string, subjects []struct{ code, title, category string }) []curriculumSeedNode {
		nodes := make([]curriculumSeedNode, 0, len(subjects)*2)
		for i, s := range subjects {
			key := prefix + "-" + s.code
			nodes = append(nodes, curriculumSeedNode{
				Key:           key,
				Code:          s.code,
				Title:         s.title,
				Category:      s.category,
				NodeType:      "subject",
				Phase:         phase,
				SourceSheet:   jenjang,
				OrderNo:       i + 1,
				Semester:      0,
				ReportVisible: true,
			})
			nodes = append(nodes, curriculumSeedNode{
				Key:           key + "-TP1",
				Code:          s.code + ".1",
				Title:         "Capaian Kompetensi Inti " + s.title,
				Category:      s.category,
				NodeType:      "learning_objective",
				Phase:         phase,
				SourceSheet:   jenjang,
				ParentKey:     strPtrSeed(key),
				OrderNo:       1,
				Semester:      0,
				ReportVisible: true,
			})
		}
		return nodes
	}

	sdSubjects := []struct{ code, title, category string }{
		{"PAI-SD", "Pendidikan Agama dan Budi Pekerti", "pai"},
		{"PPKN-SD", "Pendidikan Pancasila", "foundation_element"},
		{"BIND-SD", "Bahasa Indonesia", "foundation_element"},
		{"MTK-SD", "Matematika", "foundation_element"},
		{"IPAS-SD", "Ilmu Pengetahuan Alam dan Sosial (IPAS)", "foundation_element"},
		{"PJOK-SD", "Pendidikan Jasmani, Olahraga, dan Kesehatan", "foundation_element"},
		{"SENI-SD", "Seni dan Budaya", "foundation_element"},
		{"BING-SD", "Bahasa Inggris", "foundation_element"},
		{"MULOK-SD", "Muatan Lokal", "local_content"},
		{"P5-SD", "Projek Penguatan Profil Pelajar Pancasila (P5)", "kokurikuler"},
	}

	smpSubjects := []struct{ code, title, category string }{
		{"PAI-SMP", "Pendidikan Agama dan Budi Pekerti", "pai"},
		{"PPKN-SMP", "Pendidikan Pancasila", "foundation_element"},
		{"BIND-SMP", "Bahasa Indonesia", "foundation_element"},
		{"MTK-SMP", "Matematika", "foundation_element"},
		{"IPA-SMP", "Ilmu Pengetahuan Alam (IPA)", "foundation_element"},
		{"IPS-SMP", "Ilmu Pengetahuan Sosial (IPS)", "foundation_element"},
		{"BING-SMP", "Bahasa Inggris", "foundation_element"},
		{"PJOK-SMP", "Pendidikan Jasmani, Olahraga, dan Kesehatan", "foundation_element"},
		{"INF-SMP", "Informatika", "foundation_element"},
		{"SENI-SMP", "Seni, Budaya, dan Prakarya", "foundation_element"},
		{"MULOK-SMP", "Muatan Lokal", "local_content"},
		{"P5-SMP", "Projek Penguatan Profil Pelajar Pancasila (P5)", "kokurikuler"},
	}

	smaSubjects := []struct{ code, title, category string }{
		{"PAI-SMA", "Pendidikan Agama dan Budi Pekerti", "pai"},
		{"PPKN-SMA", "Pendidikan Pancasila", "foundation_element"},
		{"BIND-SMA", "Bahasa Indonesia", "foundation_element"},
		{"MTK-SMA", "Matematika", "foundation_element"},
		{"BING-SMA", "Bahasa Inggris", "foundation_element"},
		{"SEJ-SMA", "Sejarah", "foundation_element"},
		{"FIS-SMA", "Fisika", "foundation_element"},
		{"KIM-SMA", "Kimia", "foundation_element"},
		{"BIO-SMA", "Biologi", "foundation_element"},
		{"EKO-SMA", "Ekonomi", "foundation_element"},
		{"GEO-SMA", "Geografi", "foundation_element"},
		{"SOS-SMA", "Sosiologi", "foundation_element"},
		{"INF-SMA", "Informatika", "foundation_element"},
		{"PJOK-SMA", "Pendidikan Jasmani, Olahraga, dan Kesehatan", "foundation_element"},
		{"SENI-SMA", "Seni dan Budaya", "foundation_element"},
		{"P5-SMA", "Projek Penguatan Profil Pelajar Pancasila (P5)", "kokurikuler"},
	}

	return []curriculumSeed{
		{
			Code:    "KURMER-SD-FASE-A",
			Name:    "Kurikulum Merdeka SD — Fase A (Kelas 1–2)",
			Version: "1.0",
			Phase:   "A",
			Source:  "SD",
			Nodes:   buildSubjectNodes("SD-A", "A", "SD", sdSubjects),
		},
		{
			Code:    "KURMER-SD-FASE-B",
			Name:    "Kurikulum Merdeka SD — Fase B (Kelas 3–4)",
			Version: "1.0",
			Phase:   "B",
			Source:  "SD",
			Nodes:   buildSubjectNodes("SD-B", "B", "SD", sdSubjects),
		},
		{
			Code:    "KURMER-SD-FASE-C",
			Name:    "Kurikulum Merdeka SD — Fase C (Kelas 5–6)",
			Version: "1.0",
			Phase:   "C",
			Source:  "SD",
			Nodes:   buildSubjectNodes("SD-C", "C", "SD", sdSubjects),
		},
		{
			Code:    "KURMER-SMP-FASE-D",
			Name:    "Kurikulum Merdeka SMP — Fase D (Kelas 7–9)",
			Version: "1.0",
			Phase:   "D",
			Source:  "SMP",
			Nodes:   buildSubjectNodes("SMP-D", "D", "SMP", smpSubjects),
		},
		{
			Code:    "KURMER-SMA-FASE-E",
			Name:    "Kurikulum Merdeka SMA — Fase E (Kelas 10)",
			Version: "1.0",
			Phase:   "E",
			Source:  "SMA",
			Nodes:   buildSubjectNodes("SMA-E", "E", "SMA", smaSubjects),
		},
		{
			Code:    "KURMER-SMA-FASE-F",
			Name:    "Kurikulum Merdeka SMA — Fase F (Kelas 11–12)",
			Version: "1.0",
			Phase:   "F",
			Source:  "SMA",
			Nodes:   buildSubjectNodes("SMA-F", "F", "SMA", smaSubjects),
		},
	}
}

func seedKurmerFaseAFTemplates(db *gorm.DB) {
	for _, tpl := range BuiltinFaseAFTemplates() {
		seedCurriculumTemplate(db, tpl)
	}
}
