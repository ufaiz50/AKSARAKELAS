package models

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	PaymentProviderMock     = "mock"
	PaymentProviderMidtrans = "midtrans"
	PaymentProviderXendit   = "xendit"
	PaymentProviderTripay   = "tripay"

	PaymentChannelQRIS      = "qris"
	PaymentChannelVABCA     = "va_bca"
	PaymentChannelVABNI     = "va_bni"
	PaymentChannelVABRI     = "va_bri"
	PaymentChannelVAMandiri = "va_mandiri"
	PaymentChannelVAPermata = "va_permata"
	PaymentChannelOther     = "other"

	PaymentStatusPending  = "pending"
	PaymentStatusPaid     = "paid"
	PaymentStatusExpired  = "expired"
	PaymentStatusFailed   = "failed"
	PaymentStatusRefunded = "refunded"
)

func IsValidPaymentProvider(provider string) bool {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case PaymentProviderMock, PaymentProviderMidtrans, PaymentProviderXendit, PaymentProviderTripay:
		return true
	default:
		return false
	}
}

func IsValidPaymentChannel(channel string) bool {
	switch strings.ToLower(strings.TrimSpace(channel)) {
	case PaymentChannelQRIS,
		PaymentChannelVABCA,
		PaymentChannelVABNI,
		PaymentChannelVABRI,
		PaymentChannelVAMandiri,
		PaymentChannelVAPermata,
		PaymentChannelOther:
		return true
	default:
		return false
	}
}

func IsValidPaymentStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case PaymentStatusPending,
		PaymentStatusPaid,
		PaymentStatusExpired,
		PaymentStatusFailed,
		PaymentStatusRefunded:
		return true
	default:
		return false
	}
}

// PaymentTransaction is an immutable financial ledger entry for school subscription checkouts
// via Indonesian payment gateways (QRIS & Virtual Accounts). No soft delete (deleted_at).
// Nullable JSONB fields MUST stay *string so omitted values write SQL NULL (never ''::jsonb).
type PaymentTransaction struct {
	UUIDPrimaryKey
	SchoolID              string     `json:"school_id" gorm:"type:uuid;not null;index:idx_payment_tx_school_invoice"`
	InvoiceID             string     `json:"invoice_id" gorm:"type:uuid;not null;index:idx_payment_tx_school_invoice"`
	Provider              string     `json:"provider" gorm:"type:varchar(30);not null"`
	PaymentChannel        string     `json:"payment_channel" gorm:"type:varchar(30);not null"`
	ExternalOrderID       string     `json:"external_order_id" gorm:"type:varchar(120);not null;uniqueIndex:uq_payment_tx_external_order"`
	ExternalTransactionID *string    `json:"external_transaction_id,omitempty" gorm:"type:varchar(120)"`
	WebhookEventID        *string    `json:"webhook_event_id,omitempty" gorm:"type:varchar(120)"`
	AmountIDR             int64      `json:"amount_idr" gorm:"column:amount_idr;not null"`
	Status                string     `json:"status" gorm:"type:varchar(20);not null;default:'pending'"`
	CheckoutURL           string     `json:"checkout_url" gorm:"type:text;not null;default:''"`
	QRString              string     `json:"qr_string" gorm:"type:text;not null;default:''"`
	VANumber              string     `json:"va_number" gorm:"type:varchar(64);not null;default:''"`
	VABank                string     `json:"va_bank" gorm:"type:varchar(30);not null;default:''"`
	ExpiresAt             time.Time  `json:"expires_at" gorm:"type:timestamptz;not null"`
	PaidAt                *time.Time `json:"paid_at,omitempty" gorm:"type:timestamptz"`
	RawRequestJSON        *string    `json:"-" gorm:"type:jsonb"`
	RawWebhookJSON        *string    `json:"-" gorm:"type:jsonb"`
	CreatedAt             time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt             time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
}

func (p *PaymentTransaction) TableName() string {
	return "payment_transactions"
}

func (p *PaymentTransaction) BeforeCreate(_ *gorm.DB) error {
	p.ID = ensureUUID(p.ID)
	if p.Status == "" {
		p.Status = PaymentStatusPending
	}
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = now
	}
	return nil
}
