package database

import (
	"log"

	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// seedDefaultSubscriptionPlan ensures the default annual subscription plan exists.
// Idempotent via ON CONFLICT (code) DO NOTHING.
func seedDefaultSubscriptionPlan(db *gorm.DB) {
	if db == nil {
		return
	}
	var count int64
	if err := db.Model(&models.SubscriptionPlan{}).Where("code = ?", models.DefaultSubscriptionPlanCode).Count(&count).Error; err == nil && count > 0 {
		return
	}
	plan := models.SubscriptionPlan{
		Code:          models.DefaultSubscriptionPlanCode,
		Name:          models.DefaultSubscriptionPlan,
		DurationYears: models.DefaultSubscriptionPlanDurationYears,
		PriceIDR:      models.DefaultSubscriptionPlanPriceIDR,
		IsActive:      true,
		Description:   "Paket langganan tahunan standar E-Rapor TK per sekolah.",
	}
	if err := db.Clauses(clause.OnConflict{
		Columns:     []clause.Column{{Name: "code"}},
		TargetWhere: clause.Where{Exprs: []clause.Expression{gorm.Expr("deleted_at IS NULL")}},
		DoNothing:   true,
	}).Create(&plan).Error; err != nil {
		log.Printf("failed to seed default subscription plan: %v", err)
	}
}
