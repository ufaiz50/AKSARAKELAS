package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"golang-rest-api-template/pkg/payments"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	maxPaymentWebhookBodyBytes = 1 << 20 // 1 MiB
	selfRenewReuseWindow       = 24 * time.Hour
	checkoutReuseMinRemaining  = 2 * time.Minute
)

var (
	errWebhookAlreadyProcessed = errors.New("webhook already processed")
	errWebhookAmountMismatch   = errors.New("webhook settled amount mismatch")
	errWebhookInvoiceVoid      = errors.New("webhook invoice is void")
)

type paymentRepository struct {
	DB             database.Database
	Cache          *cache.TenantCache
	GatewayFactory func(providerOverride string) (payments.Gateway, error)
}

func NewPaymentRepository(db database.Database, tenantCache *cache.TenantCache) *paymentRepository {
	return &paymentRepository{
		DB:             db,
		Cache:          tenantCache,
		GatewayFactory: payments.NewGatewayFromEnv,
	}
}

func (r *paymentRepository) getGateway(providerOverride string) (payments.Gateway, error) {
	if r.GatewayFactory != nil {
		return r.GatewayFactory(providerOverride)
	}
	return payments.NewGatewayFromEnv(providerOverride)
}

type selfRenewRequest struct {
	SchoolID *string `json:"school_id,omitempty"`
	PlanID   *string `json:"plan_id,omitempty"`
	Years    int     `json:"years,omitempty"`
	Notes    string  `json:"notes,omitempty"`
}

// SelfRenewSubscription godoc
// @Summary Create or reuse an unpaid renewal invoice for self-service payment (QRIS/VA)
// @Description Allows expired (402) or active school admins to generate an unpaid subscription invoice without prematurely extending school expiry. Idempotent within 24 hours for the same plan.
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Success 201 {object} map[string]interface{}
// @Success 200 {object} map[string]interface{}
// @Router /subscriptions/invoices/self-renew [post]
func (r *paymentRepository) SelfRenewSubscription(c *gin.Context) {
	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role != "super_admin" && role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	var req selfRenewRequest
	if c.Request != nil && c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	var targetSchoolID string
	if role == "super_admin" {
		if req.SchoolID != nil && strings.TrimSpace(*req.SchoolID) != "" {
			targetSchoolID = strings.TrimSpace(*req.SchoolID)
		} else if tenantSchoolID != nil && strings.TrimSpace(*tenantSchoolID) != "" {
			targetSchoolID = strings.TrimSpace(*tenantSchoolID)
		}
		if !isValidUUID(targetSchoolID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "valid school_id is required"})
			return
		}
	} else {
		if tenantSchoolID == nil || !isValidUUID(strings.TrimSpace(*tenantSchoolID)) {
			c.JSON(http.StatusForbidden, gin.H{"error": "school context is required"})
			return
		}
		targetSchoolID = strings.TrimSpace(*tenantSchoolID)
		if req.SchoolID != nil && strings.TrimSpace(*req.SchoolID) != "" && strings.TrimSpace(*req.SchoolID) != targetSchoolID {
			// Uniform 404 anti-IDOR for cross-school probing
			c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
			return
		}
	}

	if req.Years < 0 || req.Years > models.MaxSubscriptionYears {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("years must be between 1 and %d", models.MaxSubscriptionYears)})
		return
	}

	var explicitPlan *models.SubscriptionPlan
	if req.PlanID != nil && strings.TrimSpace(*req.PlanID) != "" {
		pid := strings.TrimSpace(*req.PlanID)
		if !isValidUUID(pid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan_id"})
			return
		}
		plan, err := findSubscriptionPlanByID(r.DB, pid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
			return
		}
		if !plan.IsActive {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "subscription plan is inactive"})
			return
		}
		explicitPlan = plan
	}

	notes := sanitizeMasterText(req.Notes)
	actor := auditActor(c)
	now := subscriptionNow().UTC()
	cutoff := now.Add(-selfRenewReuseWindow)

	var school models.School
	var resultInv models.SubscriptionInvoice
	var reused bool

	err := r.DB.Transaction(func(tx database.Database) error {
		if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
			if err := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", targetSchoolID).First(&school).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Where("id = ?", targetSchoolID).First(&school).Error(); err != nil {
				return err
			}
		}

		var resolvedPlan models.SubscriptionPlan
		if explicitPlan != nil {
			resolvedPlan = *explicitPlan
		} else {
			resolvedPlan = resolveFallbackSubscriptionPlan(tx, school)
		}

		planDuration := resolvedPlan.DurationYears
		if planDuration <= 0 {
			planDuration = models.DefaultSubscriptionPlanDurationYears
		}
		if planDuration > models.MaxSubscriptionYears {
			planDuration = models.MaxSubscriptionYears
		}
		years := req.Years
		if years == 0 {
			years = planDuration
		}

		priceSnapshot := resolvedPlan.PriceIDR
		if priceSnapshot <= 0 {
			priceSnapshot = models.DefaultSubscriptionPlanPriceIDR
		}
		var amount int64
		if years == planDuration {
			amount = priceSnapshot
		} else if planDuration == 1 {
			amount = priceSnapshot * int64(years)
		} else {
			amount = (priceSnapshot * int64(years)) / int64(planDuration)
		}

		planName := strings.TrimSpace(resolvedPlan.Name)
		if planName == "" {
			planName = strings.TrimSpace(school.SubscriptionPlan)
		}
		if planName == "" {
			planName = models.DefaultSubscriptionPlan
		}

		var planIDPtr *string
		if isValidUUID(resolvedPlan.ID) {
			pid := resolvedPlan.ID
			planIDPtr = &pid
		}

		// Idempotency check: reuse open unpaid invoice for same school + plan + years issued within 24h
		var openInvoices []models.SubscriptionInvoice
		if res := tx.Where("school_id = ? AND status = ?", school.ID, models.SubscriptionInvoiceStatusUnpaid).Find(&openInvoices); res != nil && res.Error == nil {
			sort.Slice(openInvoices, func(i, j int) bool {
				return openInvoices[i].IssuedAt.After(openInvoices[j].IssuedAt)
			})
			for _, candidate := range openInvoices {
				if !candidate.IssuedAt.After(cutoff) {
					continue
				}
				if candidate.YearsSnapshot != years {
					continue
				}
				samePlan := false
				if planIDPtr != nil && candidate.PlanID != nil {
					samePlan = strings.TrimSpace(*planIDPtr) == strings.TrimSpace(*candidate.PlanID)
				} else if planIDPtr == nil && candidate.PlanID == nil {
					samePlan = strings.EqualFold(strings.TrimSpace(candidate.PlanNameSnapshot), planName)
				}
				if samePlan {
					resultInv = candidate
					reused = true
					return nil
				}
			}
		}

		// Compute projected period WITHOUT mutating schools.subscription_expires_at!
		periodStart := now
		if !school.SubscriptionExpiresAt.IsZero() && school.SubscriptionExpiresAt.After(now) {
			periodStart = school.SubscriptionExpiresAt
		}
		periodEnd := periodStart.AddDate(years, 0, 0)

		inv := models.SubscriptionInvoice{
			InvoiceNumber:    generateUniqueInvoiceNumber(tx, school, now),
			SchoolID:         school.ID,
			PlanID:           planIDPtr,
			PlanNameSnapshot: planName,
			PriceIDRSnapshot: priceSnapshot,
			YearsSnapshot:    years,
			AmountIDR:        amount,
			Status:           models.SubscriptionInvoiceStatusUnpaid,
			PeriodStart:      periodStart,
			PeriodEnd:        periodEnd,
			Notes:            notes,
			IssuedAt:         now,
			CreatedBy:        actor,
		}
		if err := tx.Create(&inv).Error; err != nil {
			return err
		}
		resultInv = inv

		sid := school.ID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "subscription_self_renew_requested",
			EntityType: "subscription_invoice",
			EntityID:   inv.ID,
			Reason:     fmt.Sprintf("Permintaan perpanjangan mandiri (%s, %d tahun)", planName, years),
			AfterJSON:  auditJSON(inv),
		})
	})

	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create self-renewal invoice"})
		return
	}

	enrichSubscriptionInvoice(&resultInv, school.Name)
	statusCode := http.StatusCreated
	if reused {
		statusCode = http.StatusOK
	}
	c.JSON(statusCode, gin.H{
		"data":   resultInv,
		"reused": reused,
	})
}

type invoiceCheckoutRequest struct {
	PaymentChannel string `json:"payment_channel"`
	Provider       string `json:"provider,omitempty"`
}

// CreateInvoiceCheckout godoc
// @Summary Initiate or reuse a QRIS / Virtual Account payment checkout for an unpaid subscription invoice
// @Description Accessible even when school subscription is expired (402). Reuses active pending checkout if >2m remaining.
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path string true "Subscription Invoice ID"
// @Success 201 {object} map[string]interface{}
// @Success 200 {object} map[string]interface{}
// @Router /subscriptions/invoices/{id}/checkout [post]
func (r *paymentRepository) CreateInvoiceCheckout(c *gin.Context) {
	invoiceID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(invoiceID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
		return
	}

	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role != "super_admin" && role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	var req invoiceCheckoutRequest
	if c.Request != nil && c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	channel := strings.ToLower(strings.TrimSpace(req.PaymentChannel))
	if channel == "" {
		channel = models.PaymentChannelQRIS
	}
	if !models.IsValidPaymentChannel(channel) || channel == models.PaymentChannelOther {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invalid payment_channel: must be one of qris, va_bca, va_bni, va_bri, va_mandiri, va_permata"})
		return
	}

	provider := payments.ActiveProviderName(req.Provider)
	if !models.IsValidPaymentProvider(provider) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "unsupported payment provider"})
		return
	}
	if provider == models.PaymentProviderMock && payments.IsProductionEnvironment(gin.Mode()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "mock payment provider is disabled in production"})
		return
	}

	// Tenant-scoped invoice lookup (uniform 404 anti-IDOR)
	var inv models.SubscriptionInvoice
	if role != "super_admin" {
		if tenantSchoolID == nil || !isValidUUID(strings.TrimSpace(*tenantSchoolID)) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
		if err := r.DB.Where("id = ? AND school_id = ?", invoiceID, strings.TrimSpace(*tenantSchoolID)).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	} else {
		if err := r.DB.Where("id = ?", invoiceID).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	}

	if inv.Status != models.SubscriptionInvoiceStatusUnpaid {
		c.JSON(http.StatusConflict, gin.H{"error": fmt.Sprintf("invoice cannot be checked out in status %q", inv.Status)})
		return
	}
	if inv.AmountIDR <= 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "invoice amount must be positive for payment gateway checkout"})
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", inv.SchoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	now := subscriptionNow().UTC()
	reuseThreshold := now.Add(checkoutReuseMinRemaining)

	// Reuse active pending transaction for same (school, invoice, provider, channel) if expires_at > now + 2m
	var existingTxs []models.PaymentTransaction
	if res := r.DB.Where("school_id = ? AND invoice_id = ? AND status = ?", inv.SchoolID, inv.ID, models.PaymentStatusPending).Find(&existingTxs); res != nil && res.Error == nil {
		sort.Slice(existingTxs, func(i, j int) bool {
			return existingTxs[i].CreatedAt.After(existingTxs[j].CreatedAt)
		})
		for _, candidate := range existingTxs {
			if candidate.Provider == provider && candidate.PaymentChannel == channel && candidate.ExpiresAt.After(reuseThreshold) {
				c.JSON(http.StatusOK, gin.H{
					"data":   candidate,
					"reused": true,
				})
				return
			}
		}
	}

	gw, err := r.getGateway(provider)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment gateway unavailable"})
		return
	}

	externalOrderID := buildExternalOrderID(inv.InvoiceNumber)
	out, err := gw.CreateCheckout(c.Request.Context(), payments.CheckoutInput{
		ExternalOrderID: externalOrderID,
		InvoiceID:       inv.ID,
		InvoiceNumber:   inv.InvoiceNumber,
		SchoolID:        school.ID,
		SchoolName:      school.Name,
		SchoolPhone:     school.Phone,
		PlanName:        inv.PlanNameSnapshot,
		AmountIDR:       inv.AmountIDR,
		PaymentChannel:  channel,
	})
	if err != nil {
		if errors.Is(err, payments.ErrGatewayNotConfigured) {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment gateway is not configured"})
			return
		}
		if errors.Is(err, payments.ErrUnsupportedChannel) {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": "failed to create payment checkout with provider"})
		return
	}

	var extTxIDPtr *string
	if v := strings.TrimSpace(out.ExternalTransactionID); v != "" {
		extTxIDPtr = &v
	}
	rawReqPtr := optionalValidJSONPtr(out.RawRequestJSON)

	txRow := models.PaymentTransaction{
		SchoolID:              inv.SchoolID,
		InvoiceID:             inv.ID,
		Provider:              gw.Provider(),
		PaymentChannel:        channel,
		ExternalOrderID:       out.ExternalOrderID,
		ExternalTransactionID: extTxIDPtr,
		AmountIDR:             inv.AmountIDR,
		Status:                models.PaymentStatusPending,
		CheckoutURL:           out.CheckoutURL,
		QRString:              out.QRString,
		VANumber:              out.VANumber,
		VABank:                out.VABank,
		ExpiresAt:             out.ExpiresAt.UTC(),
		RawRequestJSON:        rawReqPtr,
	}

	if err := r.DB.Create(&txRow).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to persist payment transaction"})
		return
	}

	sid := inv.SchoolID
	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:   &sid,
		Action:     "subscription_checkout_created",
		EntityType: "payment_transaction",
		EntityID:   txRow.ID,
		Reason:     fmt.Sprintf("Checkout %s (%s) untuk invoice %s", txRow.Provider, txRow.PaymentChannel, inv.InvoiceNumber),
		AfterJSON:  auditJSON(txRow),
	})

	c.JSON(http.StatusCreated, gin.H{
		"data":   txRow,
		"reused": false,
	})
}

// ListInvoiceTransactions godoc
// @Summary List payment gateway transactions for a subscription invoice
// @Description Returns latest checkout status, QRIS string, or VA number for frontend polling. Accessible when expired (402).
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param id path string true "Subscription Invoice ID"
// @Success 200 {object} map[string]interface{}
// @Router /subscriptions/invoices/{id}/transactions [get]
func (r *paymentRepository) ListInvoiceTransactions(c *gin.Context) {
	invoiceID := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(invoiceID) {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
		return
	}

	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role != "super_admin" && role != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}

	var inv models.SubscriptionInvoice
	if role != "super_admin" {
		if tenantSchoolID == nil || !isValidUUID(strings.TrimSpace(*tenantSchoolID)) {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
		if err := r.DB.Where("id = ? AND school_id = ?", invoiceID, strings.TrimSpace(*tenantSchoolID)).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	} else {
		if err := r.DB.Where("id = ?", invoiceID).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	}

	var txs []models.PaymentTransaction
	if res := r.DB.Where("school_id = ? AND invoice_id = ?", inv.SchoolID, inv.ID).Find(&txs); res != nil && res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load payment transactions"})
		return
	}
	if txs == nil {
		txs = []models.PaymentTransaction{}
	}
	sort.Slice(txs, func(i, j int) bool {
		if !txs[i].CreatedAt.Equal(txs[j].CreatedAt) {
			return txs[i].CreatedAt.After(txs[j].CreatedAt)
		}
		return txs[i].ID > txs[j].ID
	})

	var latest *models.PaymentTransaction
	if len(txs) > 0 {
		cp := txs[0]
		latest = &cp
	}

	var school models.School
	if err := r.DB.Where("id = ?", inv.SchoolID).First(&school).Error(); err == nil {
		enrichSubscriptionInvoice(&inv, school.Name)
	} else {
		enrichSubscriptionInvoice(&inv, "")
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    txs,
		"invoice": inv,
		"latest":  latest,
		"meta": gin.H{
			"count": len(txs),
		},
	})
}

// HandlePaymentWebhook godoc
// @Summary Public cryptographically signed webhook receiver for Indonesian payment gateways
// @Description Verifies provider signature before touching DB, settles unpaid invoices atomically and idempotently, and activates school subscription without double-extending.
// @Tags webhooks
// @Accept json
// @Produce json
// @Param provider path string true "Payment provider (mock|midtrans|xendit|tripay)"
// @Success 200 {object} map[string]interface{}
// @Router /webhooks/payments/{provider} [post]
func (r *paymentRepository) HandlePaymentWebhook(c *gin.Context) {
	provider := strings.ToLower(strings.TrimSpace(c.Param("provider")))
	if !models.IsValidPaymentProvider(provider) {
		c.JSON(http.StatusNotFound, gin.H{"error": "unsupported payment provider"})
		return
	}

	// HARD RULE: Reject mock provider with 403 Forbidden whenever ENV=production or gin.ReleaseMode.
	if provider == models.PaymentProviderMock && payments.IsProductionEnvironment(gin.Mode()) {
		c.JSON(http.StatusForbidden, gin.H{"error": "mock payment provider is disabled in production"})
		return
	}

	// Enforce 1 MiB body cap before reading raw bytes.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxPaymentWebhookBodyBytes)
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "webhook payload exceeds 1 MiB limit"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to read webhook body"})
		return
	}

	gw, err := r.getGateway(provider)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment gateway unavailable"})
		return
	}

	// Verify cryptographic signature BEFORE touching the database!
	event, err := gw.VerifyAndParseWebhook(c.Request.Header, rawBody)
	if err != nil {
		switch {
		case errors.Is(err, payments.ErrGatewayNotConfigured):
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "payment webhook not configured"})
		case errors.Is(err, payments.ErrInvalidSignature):
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid webhook signature"})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid webhook payload"})
		}
		return
	}

	now := subscriptionNow().UTC()
	rawWebhookPtr := optionalValidJSONPtr(string(rawBody))

	var (
		settledSchoolID     string
		settledInvoiceID    string
		settledInvoiceNum   string
		settledPlanName     string
		settledAmountIDR    int64
		settledTxID         string
		settledNewExpiry    time.Time
		didSettlePaid       bool
		mismatchSchoolID    string
		mismatchTxID        string
		mismatchExpectedIDR int64
		voidSchoolID        string
		voidInvoiceID       string
		voidInvoiceNum      string
		voidAmountIDR       int64
	)

	txErr := r.DB.Transaction(func(tx database.Database) error {
		// 1. Duplicate (provider, webhook_event_id) check for replay safety
		if strings.TrimSpace(event.WebhookEventID) != "" {
			var dup models.PaymentTransaction
			if err := tx.Where("provider = ? AND webhook_event_id = ?", provider, event.WebhookEventID).First(&dup).Error(); err == nil {
				if dup.Status == models.PaymentStatusPaid || dup.Status == event.Status {
					return errWebhookAlreadyProcessed
				}
			}
		}

		// 2. Lock payment_transactions row FOR UPDATE
		var ptx models.PaymentTransaction
		if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
			if err := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("external_order_id = ? AND provider = ?", event.ExternalOrderID, provider).
				First(&ptx).Error; err != nil {
				return err
			}
		} else {
			if err := tx.Where("external_order_id = ? AND provider = ?", event.ExternalOrderID, provider).First(&ptx).Error(); err != nil {
				return err
			}
		}
		settledTxID = ptx.ID
		settledInvoiceID = ptx.InvoiceID

		// 3. Re-check idempotency AFTER acquiring lock
		if ptx.Status == models.PaymentStatusPaid {
			return errWebhookAlreadyProcessed
		}
		if ptx.WebhookEventID != nil && strings.TrimSpace(*ptx.WebhookEventID) == strings.TrimSpace(event.WebhookEventID) && ptx.Status == event.Status {
			return errWebhookAlreadyProcessed
		}

		if event.Status == models.PaymentStatusPaid {
			// 4. Verify settled_amount == tx.AmountIDR strictly
			if event.SettledAmountIDR != ptx.AmountIDR {
				mismatchSchoolID = ptx.SchoolID
				mismatchTxID = ptx.ID
				mismatchExpectedIDR = ptx.AmountIDR
				return errWebhookAmountMismatch
			}

			paidAt := now
			if event.PaidAt != nil && !event.PaidAt.IsZero() {
				paidAt = event.PaidAt.UTC()
			}

			txUpdates := map[string]interface{}{
				"status":     models.PaymentStatusPaid,
				"paid_at":    &paidAt,
				"updated_at": now,
			}
			if strings.TrimSpace(event.WebhookEventID) != "" {
				eid := strings.TrimSpace(event.WebhookEventID)
				txUpdates["webhook_event_id"] = &eid
			}
			if strings.TrimSpace(event.ExternalTransactionID) != "" {
				etx := strings.TrimSpace(event.ExternalTransactionID)
				txUpdates["external_transaction_id"] = &etx
			}
			if rawWebhookPtr != nil {
				txUpdates["raw_webhook_json"] = rawWebhookPtr
			}

			if res := updateModelWhere(tx, &models.PaymentTransaction{}, "id = ?", []interface{}{ptx.ID}, txUpdates); res == nil {
				return errors.New("failed to update payment transaction")
			} else if res.Error != nil {
				return res.Error
			}

			// 5. Lock subscription_invoices row FOR UPDATE
			var inv models.SubscriptionInvoice
			if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
				if err := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("id = ? AND school_id = ?", ptx.InvoiceID, ptx.SchoolID).
					First(&inv).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Where("id = ? AND school_id = ?", ptx.InvoiceID, ptx.SchoolID).First(&inv).Error(); err != nil {
					return err
				}
			}

			// F4-SEC-01: Never settle or extend subscription for a void invoice.
			// Roll back and emit an immutable audit log for manual refund reconciliation.
			if inv.Status == models.SubscriptionInvoiceStatusVoid {
				voidSchoolID = ptx.SchoolID
				voidInvoiceID = inv.ID
				voidInvoiceNum = inv.InvoiceNumber
				voidAmountIDR = ptx.AmountIDR
				return errWebhookInvoiceVoid
			}

			invBefore := inv
			invWasAlreadyPaid := inv.Status == models.SubscriptionInvoiceStatusPaid
			paymentMethodLabel := formatPaymentMethodLabel(provider, ptx.PaymentChannel)

			if !invWasAlreadyPaid {
				invUpdates := map[string]interface{}{
					"status":         models.SubscriptionInvoiceStatusPaid,
					"paid_at":        &paidAt,
					"paid_by":        fmt.Sprintf("webhook:%s", provider),
					"payment_method": paymentMethodLabel,
					"updated_at":     now,
				}
				if res := updateModelWhere(tx, &models.SubscriptionInvoice{}, "id = ? AND school_id = ?", []interface{}{inv.ID, inv.SchoolID}, invUpdates); res == nil {
					return errors.New("failed to update subscription invoice")
				} else if res.Error != nil {
					return res.Error
				}
				inv.Status = models.SubscriptionInvoiceStatusPaid
				inv.PaidAt = &paidAt
				inv.PaidBy = fmt.Sprintf("webhook:%s", provider)
				inv.PaymentMethod = paymentMethodLabel
			}

			// 6. Lock schools row FOR UPDATE and compute monotonic newExpiry without double-extending
			var school models.School
			if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
				if err := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).
					Where("id = ?", ptx.SchoolID).
					First(&school).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Where("id = ?", ptx.SchoolID).First(&school).Error(); err != nil {
					return err
				}
			}

			schoolBefore := school
			years := inv.YearsSnapshot
			if years < 1 {
				years = 1
			}

			newExpiry := school.SubscriptionExpiresAt
			if !invWasAlreadyPaid {
				if !inv.PeriodEnd.IsZero() && inv.PeriodEnd.After(school.SubscriptionExpiresAt) && inv.PeriodEnd.After(now) {
					newExpiry = inv.PeriodEnd
				} else {
					base := now
					if !school.SubscriptionExpiresAt.IsZero() && school.SubscriptionExpiresAt.After(base) {
						base = school.SubscriptionExpiresAt
					}
					newExpiry = base.AddDate(years, 0, 0)
				}
				newGraceUntil := models.ComputeSubscriptionGraceUntil(newExpiry)

				schoolUpdates := map[string]interface{}{
					"subscription_status":      models.SubscriptionStatusActive,
					"subscription_expires_at":  newExpiry,
					"subscription_grace_until": newGraceUntil,
					"updated_at":               now,
				}
				if strings.TrimSpace(inv.PlanNameSnapshot) != "" {
					schoolUpdates["subscription_plan"] = inv.PlanNameSnapshot
				}
				if inv.PlanID != nil && isValidUUID(*inv.PlanID) {
					schoolUpdates["subscription_plan_id"] = *inv.PlanID
				}

				if res := updateModelWhere(tx, &models.School{}, "id = ?", []interface{}{school.ID}, schoolUpdates); res == nil {
					return errors.New("failed to activate school subscription")
				} else if res.Error != nil {
					return res.Error
				}

				school.SubscriptionStatus = models.SubscriptionStatusActive
				school.SubscriptionExpiresAt = newExpiry
				school.SubscriptionGraceUntil = &newGraceUntil
			}

			sid := ptx.SchoolID
			if err := writeAuditLogChecked(tx, c, models.AuditLog{
				SchoolID:   &sid,
				Action:     "subscription_payment_settled",
				EntityType: "subscription_invoice",
				EntityID:   inv.ID,
				Reason:     fmt.Sprintf("Pembayaran %s (%s) sebesar %s terverifikasi via webhook", provider, ptx.PaymentChannel, formatRupiah(ptx.AmountIDR)),
				BeforeJSON: auditJSON(map[string]interface{}{
					"invoice": invBefore,
					"school":  schoolBefore,
				}),
				AfterJSON: auditJSON(map[string]interface{}{
					"invoice":     inv,
					"school":      school,
					"transaction": ptx.ExternalOrderID,
				}),
			}); err != nil {
				return err
			}

			settledSchoolID = ptx.SchoolID
			settledInvoiceNum = inv.InvoiceNumber
			settledPlanName = inv.PlanNameSnapshot
			settledAmountIDR = ptx.AmountIDR
			settledNewExpiry = newExpiry
			didSettlePaid = true
			return nil
		}

		// Non-paid status transitions (expired, failed, refunded, pending)
		txUpdates := map[string]interface{}{
			"status":     event.Status,
			"updated_at": now,
		}
		if strings.TrimSpace(event.WebhookEventID) != "" {
			eid := strings.TrimSpace(event.WebhookEventID)
			txUpdates["webhook_event_id"] = &eid
		}
		if strings.TrimSpace(event.ExternalTransactionID) != "" {
			etx := strings.TrimSpace(event.ExternalTransactionID)
			txUpdates["external_transaction_id"] = &etx
		}
		if rawWebhookPtr != nil {
			txUpdates["raw_webhook_json"] = rawWebhookPtr
		}
		if res := updateModelWhere(tx, &models.PaymentTransaction{}, "id = ?", []interface{}{ptx.ID}, txUpdates); res == nil {
			return errors.New("failed to update payment transaction status")
		} else if res.Error != nil {
			return res.Error
		}

		sid := ptx.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "subscription_payment_status_updated",
			EntityType: "payment_transaction",
			EntityID:   ptx.ID,
			Reason:     fmt.Sprintf("Status transaksi %s berubah menjadi %s (%s)", ptx.ExternalOrderID, event.Status, provider),
			BeforeJSON: auditJSON(map[string]interface{}{"status": ptx.Status}),
			AfterJSON:  auditJSON(map[string]interface{}{"status": event.Status, "raw_status": event.RawStatus}),
		})
	})

	if errors.Is(txErr, errWebhookAlreadyProcessed) {
		c.JSON(http.StatusOK, gin.H{"status": "already_processed"})
		return
	}
	if errors.Is(txErr, errWebhookAmountMismatch) {
		// Persist audit log outside rolled-back transaction so tampering evidence is immutable!
		sid := mismatchSchoolID
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "subscription_payment_amount_mismatch",
			EntityType: "payment_transaction",
			EntityID:   mismatchTxID,
			Reason:     fmt.Sprintf("Nominal webhook tidak cocok untuk %s: expected=%d settled=%d", event.ExternalOrderID, mismatchExpectedIDR, event.SettledAmountIDR),
			BeforeJSON: auditJSON(map[string]interface{}{"expected_amount_idr": mismatchExpectedIDR}),
			AfterJSON:  auditJSON(map[string]interface{}{"settled_amount_idr": event.SettledAmountIDR, "provider": provider}),
		})
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "settled amount mismatch"})
		return
	}
	if errors.Is(txErr, errWebhookInvoiceVoid) {
		// F4-SEC-01: Persist immutable audit log outside rolled-back transaction so
		// finance/super_admin can reconcile manual refund for delayed payment on a void invoice.
		sid := voidSchoolID
		writeAuditLog(r.DB, c, models.AuditLog{
			SchoolID:   &sid,
			Actor:      fmt.Sprintf("webhook:%s", provider),
			Action:     "subscription_payment_received_for_void_invoice",
			EntityType: "subscription_invoice",
			EntityID:   voidInvoiceID,
			Reason:     fmt.Sprintf("Pembayaran %s diterima untuk invoice void %s (%s) sebesar %s; perlu rekonsiliasi refund manual", provider, voidInvoiceNum, event.ExternalOrderID, formatRupiah(voidAmountIDR)),
			BeforeJSON: auditJSON(map[string]interface{}{
				"invoice_id":     voidInvoiceID,
				"invoice_status": models.SubscriptionInvoiceStatusVoid,
			}),
			AfterJSON: auditJSON(map[string]interface{}{
				"invoice_id":              voidInvoiceID,
				"invoice_number":          voidInvoiceNum,
				"external_order_id":       event.ExternalOrderID,
				"external_transaction_id": event.ExternalTransactionID,
				"webhook_event_id":        event.WebhookEventID,
				"amount_idr":              voidAmountIDR,
				"settled_amount_idr":      event.SettledAmountIDR,
				"provider":                provider,
			}),
		})
		c.JSON(http.StatusConflict, gin.H{"error": "invoice is void; manual refund reconciliation required"})
		return
	}
	if errors.Is(txErr, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "payment transaction not found"})
		return
	}
	if txErr != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process payment webhook"})
		return
	}

	// Post-commit side effects: cache invalidation + billing notification
	if didSettlePaid && settledSchoolID != "" {
		if r.Cache != nil {
			_ = r.Cache.Invalidate(c.Request.Context(), settledSchoolID, cache.NamespaceSchoolProfile)
			_ = r.Cache.Invalidate(c.Request.Context(), settledSchoolID, cache.NamespaceDashboard)
		}
		NotifySchoolAdmins(r.DB, settledSchoolID, NotificationPayload{
			Category:   models.NotificationCategorySubscriptionBilling,
			Title:      "Pembayaran Langganan Berhasil",
			Body:       fmt.Sprintf("Invoice %s (%s) sebesar %s telah lunas. Masa aktif diperpanjang hingga %s.", settledInvoiceNum, settledPlanName, formatRupiah(settledAmountIDR), settledNewExpiry.Format("02 Jan 2006")),
			EntityType: "subscription_invoice",
			EntityID:   settledInvoiceID,
			ActionURL:  "/school-profile",
			Metadata: map[string]any{
				"invoice_id":     settledInvoiceID,
				"invoice_number": settledInvoiceNum,
				"amount_idr":     settledAmountIDR,
				"provider":       provider,
				"expires_at":     settledNewExpiry.Format(time.RFC3339),
			},
		})
	}

	c.JSON(http.StatusOK, gin.H{
		"status":         "processed",
		"transaction_id": settledTxID,
		"invoice_id":     settledInvoiceID,
		"payment_status": event.Status,
	})
}

func buildExternalOrderID(invoiceNumber string) string {
	clean := strings.Map(func(r rune) rune {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, strings.TrimSpace(invoiceNumber))
	clean = strings.Trim(clean, "-")
	if clean == "" {
		clean = "INV"
	}
	if len(clean) > 60 {
		clean = clean[:60]
	}
	suffix := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:10]
	return fmt.Sprintf("AK-%s-%s", clean, suffix)
}

func optionalValidJSONPtr(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || !json.Valid([]byte(trimmed)) {
		return nil
	}
	return &trimmed
}

func formatPaymentMethodLabel(provider, channel string) string {
	p := strings.ToUpper(strings.TrimSpace(provider))
	ch := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(channel), "_", " "))
	label := strings.TrimSpace(p + " " + ch)
	if len(label) > 80 {
		label = label[:80]
	}
	return label
}
