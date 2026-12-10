package database

import (
	"embed"
	"encoding/base64"
	"log"

	"golang-rest-api-template/pkg/models"

	"gorm.io/gorm"
)

//go:embed seed_watermarks/*.png
var seedWatermarkFS embed.FS

const seedWatermarkSchoolID = "4a4c17b8-e85e-5b83-a390-664ae0509d1f"

var seedWatermarks = []struct {
	File string
	Name string
}{
	{"1.png", "Bingkai Gelombang Hijau & Oranye"},
	{"2.png", "Bingkai Geometris Emas & Biru"},
	{"3.png", "Bingkai Gelombang Biru Modern"},
	{"4.png", "Bingkai Gelombang Hijau NU"},
	{"5.png", "Bingkai Kotak Alat Tulis"},
	{"6.png", "Bingkai Ceria Hijau Anak & Logo Muslimat NU"},
}

// seedInitialWatermarks seeds 6 sample watermarks for TK Muslimat NU 02 and
// maps all unmapped classes to watermark #6. Idempotent.
func seedInitialWatermarks(db *gorm.DB) {
	if db == nil {
		return
	}
	var schoolCount int64
	if err := db.Model(&models.School{}).Where("id = ?", seedWatermarkSchoolID).Count(&schoolCount).Error; err != nil || schoolCount == 0 {
		return
	}
	var wmCount int64
	if err := db.Unscoped().Model(&models.ReportWatermark{}).Where("school_id = ?", seedWatermarkSchoolID).Count(&wmCount).Error; err != nil {
		log.Printf("failed to count watermarks: %v", err)
		return
	}
	if wmCount > 0 {
		return
	}
	schoolID := seedWatermarkSchoolID
	err := db.Transaction(func(tx *gorm.DB) error {
		var lastID string
		for _, sw := range seedWatermarks {
			raw, err := seedWatermarkFS.ReadFile("seed_watermarks/" + sw.File)
			if err != nil {
				return err
			}
			wm := models.ReportWatermark{
				SchoolID:  &schoolID,
				Name:      sw.Name,
				ImageData: "data:image/png;base64," + base64.StdEncoding.EncodeToString(raw),
			}
			if err := tx.Create(&wm).Error; err != nil {
				return err
			}
			lastID = wm.ID
		}
		return tx.Model(&models.Class{}).
			Where("school_id = ? AND cover_watermark_id IS NULL", schoolID).
			Update("cover_watermark_id", lastID).Error
	})
	if err != nil {
		log.Printf("failed to seed initial watermarks: %v", err)
	}
}
