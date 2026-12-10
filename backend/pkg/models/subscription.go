package models

import (
	"time"

	"gorm.io/gorm"
)

const (
	SubscriptionInvoiceStatusUnpaid = "unpaid"
	SubscriptionInvoiceStatusPaid   = "paid"
	SubscriptionInvoiceStatusVoid   = "void"
)

func IsValidSubscriptionInvoiceStatus(status string) bool {
	switch status {
	case SubscriptionInvoiceStatusUnpaid, SubscriptionInvoiceStatusPaid, SubscriptionInvoiceStatusVoid:
		return true
	default:
		return false
	}
}

type SubscriptionPlan struct {
	UUIDPrimaryKey
	Code          string         `json:"code" gorm:"type:varchar(80);uniqueIndex:idx_subscription_plans_code,where:deleted_at IS NULL;not null"`
	Name          string         `json:"name" gorm:"type:varchar(120);not null"`
	DurationYears int            `json:"duration_years" gorm:"not null;default:1"`
	PriceIDR      int64          `json:"price_idr" gorm:"column:price_idr;not null"`
	IsActive      bool           `json:"is_active" gorm:"not null;default:true;index"`
	Description   string         `json:"description" gorm:"type:text;not null;default:''"`
	CreatedAt     time.Time      `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt     time.Time      `json:"updated_at" gorm:"autoUpdateTime"`
	DeletedAt     gorm.DeletedAt `json:"-" gorm:"index"`
}

func (p *SubscriptionPlan) BeforeCreate(_ *gorm.DB) error {
	p.ID = ensureUUID(p.ID)
	if p.DurationYears <= 0 {
		p.DurationYears = DefaultSubscriptionPlanDurationYears
	}
	return nil
}

type SubscriptionInvoice struct {
	UUIDPrimaryKey
	InvoiceNumber    string     `json:"invoice_number" gorm:"type:varchar(80);uniqueIndex:idx_subscription_invoices_number;not null"`
	SchoolID         string     `json:"school_id" gorm:"type:uuid;not null;index:idx_subscription_invoices_school_issued"`
	PlanID           *string    `json:"plan_id,omitempty" gorm:"type:uuid;index"`
	PlanNameSnapshot string     `json:"plan_name_snapshot" gorm:"type:varchar(120);not null"`
	PriceIDRSnapshot int64      `json:"price_idr_snapshot" gorm:"column:price_idr_snapshot;not null"`
	YearsSnapshot    int        `json:"years_snapshot" gorm:"not null;default:1"`
	AmountIDR        int64      `json:"amount_idr" gorm:"column:amount_idr;not null"`
	Status           string     `json:"status" gorm:"type:varchar(20);not null;default:'unpaid';index:idx_subscription_invoices_status_issued"`
	PeriodStart      time.Time  `json:"period_start" gorm:"type:timestamptz;not null"`
	PeriodEnd        time.Time  `json:"period_end" gorm:"type:timestamptz;not null"`
	PaymentMethod    string     `json:"payment_method" gorm:"type:varchar(80);not null;default:''"`
	Notes            string     `json:"notes" gorm:"type:text;not null;default:''"`
	VoidReason       string     `json:"void_reason,omitempty" gorm:"type:text;not null;default:''"`
	IssuedAt         time.Time  `json:"issued_at" gorm:"type:timestamptz;not null;index:idx_subscription_invoices_school_issued;index:idx_subscription_invoices_status_issued"`
	PaidAt           *time.Time `json:"paid_at,omitempty" gorm:"type:timestamptz"`
	PaidBy           string     `json:"paid_by,omitempty" gorm:"type:varchar(120);not null;default:''"`
	CreatedBy        string     `json:"created_by" gorm:"type:varchar(120);not null;default:''"`
	CreatedAt        time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt        time.Time  `json:"updated_at" gorm:"autoUpdateTime"`

	// Computed presentation fields (not persisted in DB)
	SchoolName      string `json:"school_name,omitempty" gorm:"-"`
	FormattedAmount string `json:"formatted_amount,omitempty" gorm:"-"`
	Terbilang       string `json:"terbilang,omitempty" gorm:"-"`
}

func (inv *SubscriptionInvoice) BeforeCreate(_ *gorm.DB) error {
	inv.ID = ensureUUID(inv.ID)
	if inv.Status == "" {
		inv.Status = SubscriptionInvoiceStatusUnpaid
	}
	if inv.YearsSnapshot <= 0 {
		inv.YearsSnapshot = 1
	}
	if inv.IssuedAt.IsZero() {
		inv.IssuedAt = time.Now()
	}
	return nil
}
