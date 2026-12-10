package api

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

type subscriptionRepository struct {
	DB database.Database
}

var errInvoiceStateConflict = errors.New("subscription invoice state conflict")

const maxInvoiceListLimit = 200

func NewSubscriptionRepository(db database.Database) *subscriptionRepository {
	return &subscriptionRepository{DB: db}
}

func enrichSubscriptionInvoice(inv *models.SubscriptionInvoice, schoolName string) {
	if inv == nil {
		return
	}
	inv.FormattedAmount = formatRupiah(inv.AmountIDR)
	inv.Terbilang = terbilangRupiah(inv.AmountIDR)
	if strings.TrimSpace(schoolName) != "" {
		inv.SchoolName = schoolName
	}
}

func findSubscriptionPlanByID(db database.Database, id string) (*models.SubscriptionPlan, error) {
	if db == nil || !isValidUUID(id) {
		return nil, gorm.ErrRecordNotFound
	}
	var plan models.SubscriptionPlan
	if err := db.Where("id = ?", strings.TrimSpace(id)).First(&plan).Error(); err != nil {
		return nil, err
	}
	return &plan, nil
}

func findDefaultSubscriptionPlan(db database.Database) (*models.SubscriptionPlan, error) {
	if db == nil {
		return nil, gorm.ErrRecordNotFound
	}
	var plan models.SubscriptionPlan
	if err := db.Where("code = ?", models.DefaultSubscriptionPlanCode).First(&plan).Error(); err != nil {
		return nil, err
	}
	return &plan, nil
}

// resolveFallbackSubscriptionPlan returns the school's linked plan if present,
// otherwise the default DB plan ("tahunan_standar"), and as a last-resort fallback
// (e.g. empty DB in isolated unit tests) returns the default 400.000 plan struct.
func resolveFallbackSubscriptionPlan(db database.Database, school models.School) models.SubscriptionPlan {
	if school.SubscriptionPlanID != nil && isValidUUID(*school.SubscriptionPlanID) {
		if plan, err := findSubscriptionPlanByID(db, *school.SubscriptionPlanID); err == nil && plan != nil {
			return *plan
		}
	}
	if plan, err := findDefaultSubscriptionPlan(db); err == nil && plan != nil {
		return *plan
	}
	name := strings.TrimSpace(school.SubscriptionPlan)
	if name == "" {
		name = models.DefaultSubscriptionPlan
	}
	return models.SubscriptionPlan{
		Code:          models.DefaultSubscriptionPlanCode,
		Name:          name,
		DurationYears: models.DefaultSubscriptionPlanDurationYears,
		PriceIDR:      models.DefaultSubscriptionPlanPriceIDR,
		IsActive:      true,
	}
}

func findLatestNonVoidInvoice(db database.Database, schoolID string) *models.SubscriptionInvoice {
	if db == nil || strings.TrimSpace(schoolID) == "" {
		return nil
	}
	// Optimize with SQL ORDER BY + LIMIT 1 when backed by real GORM
	if gdb, ok := db.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		var inv models.SubscriptionInvoice
		if err := gdb.DB.
			Where("school_id = ? AND status <> ?", schoolID, models.SubscriptionInvoiceStatusVoid).
			Order("issued_at desc, created_at desc").
			First(&inv).Error; err == nil {
			return &inv
		}
		return nil
	}
	var rows []models.SubscriptionInvoice
	res := db.Where("school_id = ? AND status <> ?", schoolID, models.SubscriptionInvoiceStatusVoid).Find(&rows)
	if res == nil || res.Error != nil || len(rows) == 0 {
		return nil
	}
	sort.Slice(rows, func(i, j int) bool {
		if !rows[i].IssuedAt.Equal(rows[j].IssuedAt) {
			return rows[i].IssuedAt.After(rows[j].IssuedAt)
		}
		return rows[i].CreatedAt.After(rows[j].CreatedAt)
	})
	return &rows[0]
}

func generateUniqueInvoiceNumber(db database.Database, school models.School, issuedAt time.Time) string {
	base := generateSubscriptionInvoiceNumber(school, issuedAt)
	if db == nil {
		return base
	}
	candidate := base
	for seq := 2; seq <= 99; seq++ {
		var existing models.SubscriptionInvoice
		if err := db.Where("invoice_number = ?", candidate).First(&existing).Error(); err != nil {
			return candidate
		}
		candidate = fmt.Sprintf("%s-%02d", base, seq)
	}
	suffix := strings.ToUpper(strings.ReplaceAll(uuid.NewString(), "-", ""))[:6]
	return fmt.Sprintf("%s-%s", base, suffix)
}

// ---------- Subscription Plans CRUD ----------

type createSubscriptionPlanRequest struct {
	Code          string `json:"code"`
	Name          string `json:"name"`
	DurationYears *int   `json:"duration_years"`
	PriceIDR      int64  `json:"price_idr"`
	IsActive      *bool  `json:"is_active"`
	Description   string `json:"description"`
}

type updateSubscriptionPlanRequest struct {
	Code          *string `json:"code"`
	Name          *string `json:"name"`
	DurationYears *int    `json:"duration_years"`
	PriceIDR      *int64  `json:"price_idr"`
	IsActive      *bool   `json:"is_active"`
	Description   *string `json:"description"`
}

// ListPlans godoc
// @Summary List subscription plans
// @Description Returns active subscription plans. Super Admin can pass ?include_inactive=true to include inactive plans.
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param include_inactive query bool false "Include inactive plans (super_admin only)"
// @Success 200 {object} map[string]interface{}
// @Router /subscription-plans [get]
func (r *subscriptionRepository) ListPlans(c *gin.Context) {
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	includeInactive := role == "super_admin" && strings.EqualFold(strings.TrimSpace(c.Query("include_inactive")), "true")

	var plans []models.SubscriptionPlan
	var err error
	if gdb, ok := r.DB.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		q := gdb.DB.Model(&models.SubscriptionPlan{})
		if !includeInactive {
			q = q.Where("is_active = ?", true)
		}
		err = q.Order("is_active desc, price_idr asc, name asc").Find(&plans).Error
	} else {
		var res *gorm.DB
		if includeInactive {
			res = r.DB.Find(&plans)
		} else {
			res = r.DB.Where("is_active = ?", true).Find(&plans)
		}
		if res != nil {
			err = res.Error
		}
		sort.Slice(plans, func(i, j int) bool {
			if plans[i].IsActive != plans[j].IsActive {
				return plans[i].IsActive
			}
			if plans[i].PriceIDR != plans[j].PriceIDR {
				return plans[i].PriceIDR < plans[j].PriceIDR
			}
			return plans[i].Name < plans[j].Name
		})
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscription plans"})
		return
	}
	if plans == nil {
		plans = []models.SubscriptionPlan{}
	}
	c.JSON(http.StatusOK, gin.H{"data": plans})
}

// CreatePlan godoc
// @Summary Create subscription plan
// @Description Create a new subscription plan (super admin only)
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Success 201 {object} map[string]interface{}
// @Router /subscription-plans [post]
func (r *subscriptionRepository) CreatePlan(c *gin.Context) {
	var req createSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	code, msg := normalizeMasterCode(strings.ToLower(req.Code))
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}
	name, msg := normalizeMasterName(req.Name, 100)
	if msg != "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
		return
	}

	durationYears := models.DefaultSubscriptionPlanDurationYears
	if req.DurationYears != nil {
		if *req.DurationYears < 1 || *req.DurationYears > models.MaxSubscriptionYears {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("duration_years must be between 1 and %d", models.MaxSubscriptionYears)})
			return
		}
		durationYears = *req.DurationYears
	}
	if req.PriceIDR <= 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "price_idr must be greater than 0"})
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	description := sanitizeMasterText(req.Description)

	var dup models.SubscriptionPlan
	if err := r.DB.Where("code = ?", code).First(&dup).Error(); err == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "plan code already exists"})
		return
	}

	plan := models.SubscriptionPlan{
		Code:          code,
		Name:          name,
		DurationYears: durationYears,
		PriceIDR:      req.PriceIDR,
		IsActive:      isActive,
		Description:   description,
	}
	if err := r.DB.Create(&plan).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create subscription plan"})
		return
	}

	writeAuditLog(r.DB, c, models.AuditLog{
		Action:     "subscription_plan_created",
		EntityType: "subscription_plan",
		EntityID:   plan.ID,
		AfterJSON:  auditJSON(plan),
	})

	c.JSON(http.StatusCreated, gin.H{"data": plan})
}

// UpdatePlan godoc
// @Summary Update subscription plan
// @Description Update subscription plan name, price, duration, active flag, or description (super admin only)
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path string true "Subscription Plan ID"
// @Success 200 {object} map[string]interface{}
// @Router /subscription-plans/{id} [put]
func (r *subscriptionRepository) UpdatePlan(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}

	var plan models.SubscriptionPlan
	if err := r.DB.Where("id = ?", id).First(&plan).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
		return
	}

	var req updateSubscriptionPlanRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	before := plan
	updates := map[string]interface{}{}

	if req.Code != nil {
		code, msg := normalizeMasterCode(strings.ToLower(*req.Code))
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		if code != plan.Code {
			var dup models.SubscriptionPlan
			if err := r.DB.Where("code = ? AND id <> ?", code, plan.ID).First(&dup).Error(); err == nil {
				c.JSON(http.StatusConflict, gin.H{"error": "plan code already exists"})
				return
			}
			updates["code"] = code
			plan.Code = code
		}
	}
	if req.Name != nil {
		name, msg := normalizeMasterName(*req.Name, 100)
		if msg != "" {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": msg})
			return
		}
		updates["name"] = name
		plan.Name = name
	}
	if req.DurationYears != nil {
		if *req.DurationYears < 1 || *req.DurationYears > models.MaxSubscriptionYears {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": fmt.Sprintf("duration_years must be between 1 and %d", models.MaxSubscriptionYears)})
			return
		}
		updates["duration_years"] = *req.DurationYears
		plan.DurationYears = *req.DurationYears
	}
	if req.PriceIDR != nil {
		if *req.PriceIDR <= 0 {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"error": "price_idr must be greater than 0"})
			return
		}
		updates["price_idr"] = *req.PriceIDR
		plan.PriceIDR = *req.PriceIDR
	}
	if req.IsActive != nil {
		updates["is_active"] = *req.IsActive
		plan.IsActive = *req.IsActive
	}
	if req.Description != nil {
		desc := sanitizeMasterText(*req.Description)
		updates["description"] = desc
		plan.Description = desc
	}

	if len(updates) > 0 {
		res := updateModelWhere(r.DB, &models.SubscriptionPlan{}, "id = ?", []interface{}{plan.ID}, updates)
		if res == nil || res.Error != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to update subscription plan"})
			return
		}
		writeAuditLog(r.DB, c, models.AuditLog{
			Action:     "subscription_plan_updated",
			EntityType: "subscription_plan",
			EntityID:   plan.ID,
			BeforeJSON: auditJSON(before),
			AfterJSON:  auditJSON(plan),
		})
	}

	c.JSON(http.StatusOK, gin.H{"data": plan})
}

// ---------- Subscription Invoices ----------

// ListSchoolInvoices godoc
// @Summary List subscription invoices for a school
// @Description Super Admin can view invoices for any school; School Admin can only view invoices for their own school.
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param id path string true "School ID"
// @Param status query string false "Filter by status (unpaid|paid|void)"
// @Success 200 {object} map[string]interface{}
// @Router /schools/{id}/invoices [get]
func (r *subscriptionRepository) ListSchoolInvoices(c *gin.Context) {
	schoolIDParam := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(schoolIDParam) {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	// Uniform 404 for cross-tenant access (SEC-01: prevent existence oracle)
	if role != "super_admin" {
		if tenantSchoolID == nil || strings.TrimSpace(*tenantSchoolID) != schoolIDParam {
			c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
			return
		}
	}

	statusFilter := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if statusFilter != "" && !models.IsValidSubscriptionInvoiceStatus(statusFilter) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status: must be one of unpaid, paid, void"})
		return
	}

	var school models.School
	if err := whereByIDOrUUID(r.DB, schoolIDParam, nil).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	var invoices []models.SubscriptionInvoice
	var err error
	if gdb, ok := r.DB.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		q := gdb.DB.Model(&models.SubscriptionInvoice{}).Where("school_id = ?", school.ID)
		if statusFilter != "" {
			q = q.Where("status = ?", statusFilter)
		}
		err = q.Order("issued_at desc, created_at desc").Find(&invoices).Error
	} else {
		q := r.DB.Where("school_id = ?", school.ID)
		if statusFilter != "" {
			q = q.Where("status = ?", statusFilter)
		}
		if res := q.Find(&invoices); res != nil {
			err = res.Error
		}
		sort.Slice(invoices, func(i, j int) bool {
			if !invoices[i].IssuedAt.Equal(invoices[j].IssuedAt) {
				return invoices[i].IssuedAt.After(invoices[j].IssuedAt)
			}
			return invoices[i].CreatedAt.After(invoices[j].CreatedAt)
		})
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscription invoices"})
		return
	}
	if invoices == nil {
		invoices = []models.SubscriptionInvoice{}
	}
	for i := range invoices {
		enrichSubscriptionInvoice(&invoices[i], school.Name)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": invoices,
		"meta": gin.H{
			"count": len(invoices),
		},
	})
}

// ListAllInvoices godoc
// @Summary List subscription invoices across all schools
// @Description Super Admin invoice recap with optional ?status=unpaid|paid|void and ?school_id= filters
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param status query string false "Filter by status (unpaid|paid|void)"
// @Param school_id query string false "Filter by school UUID"
// @Param offset query int false "Offset for pagination" default(0)
// @Param limit query int false "Limit for pagination" default(50)
// @Success 200 {object} map[string]interface{}
// @Router /subscription-invoices [get]
func (r *subscriptionRepository) ListAllInvoices(c *gin.Context) {
	statusFilter := strings.ToLower(strings.TrimSpace(c.Query("status")))
	if statusFilter != "" && !models.IsValidSubscriptionInvoiceStatus(statusFilter) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid status: must be one of unpaid, paid, void"})
		return
	}
	schoolFilter := strings.TrimSpace(c.Query("school_id"))
	if schoolFilter != "" && !isValidUUID(schoolFilter) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid school_id"})
		return
	}

	offset := 0
	limit := 50
	if rawOffset := strings.TrimSpace(c.Query("offset")); rawOffset != "" {
		v, err := strconv.Atoi(rawOffset)
		if err != nil || v < 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid offset format"})
			return
		}
		offset = v
	}
	if rawLimit := strings.TrimSpace(c.Query("limit")); rawLimit != "" {
		v, err := strconv.Atoi(rawLimit)
		if err != nil || v <= 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid limit format"})
			return
		}
		if v > maxInvoiceListLimit {
			v = maxInvoiceListLimit
		}
		limit = v
	}

	var total int64
	var invoices []models.SubscriptionInvoice
	var err error
	if gdb, ok := r.DB.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		q := gdb.DB.Model(&models.SubscriptionInvoice{})
		if statusFilter != "" {
			q = q.Where("status = ?", statusFilter)
		}
		if schoolFilter != "" {
			q = q.Where("school_id = ?", schoolFilter)
		}
		if err = q.Count(&total).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count subscription invoices"})
			return
		}
		err = q.Order("issued_at desc, created_at desc").Offset(offset).Limit(limit).Find(&invoices).Error
	} else {
		var q database.Database = r.DB
		if statusFilter != "" {
			q = q.Where("status = ?", statusFilter)
		}
		if schoolFilter != "" {
			q = q.Where("school_id = ?", schoolFilter)
		}
		if res := q.Find(&invoices); res != nil {
			err = res.Error
		}
		sort.Slice(invoices, func(i, j int) bool {
			if !invoices[i].IssuedAt.Equal(invoices[j].IssuedAt) {
				return invoices[i].IssuedAt.After(invoices[j].IssuedAt)
			}
			return invoices[i].CreatedAt.After(invoices[j].CreatedAt)
		})
		total = int64(len(invoices))
		if offset >= len(invoices) {
			invoices = []models.SubscriptionInvoice{}
		} else {
			end := offset + limit
			if end > len(invoices) {
				end = len(invoices)
			}
			invoices = invoices[offset:end]
		}
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to load subscription invoices"})
		return
	}
	if invoices == nil {
		invoices = []models.SubscriptionInvoice{}
	}

	// Batch load school names (avoid N+1)
	schoolNames := map[string]string{}
	if len(invoices) > 0 {
		idSet := map[string]struct{}{}
		schoolIDs := make([]string, 0, len(invoices))
		for _, inv := range invoices {
			if _, seen := idSet[inv.SchoolID]; !seen && inv.SchoolID != "" {
				idSet[inv.SchoolID] = struct{}{}
				schoolIDs = append(schoolIDs, inv.SchoolID)
			}
		}
		if len(schoolIDs) > 0 {
			var schools []models.School
			if res := r.DB.Where("id IN ?", schoolIDs).Find(&schools); res != nil && res.Error == nil {
				for _, s := range schools {
					schoolNames[s.ID] = s.Name
				}
			}
		}
	}
	for i := range invoices {
		enrichSubscriptionInvoice(&invoices[i], schoolNames[invoices[i].SchoolID])
	}

	c.JSON(http.StatusOK, gin.H{
		"data": invoices,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(invoices),
		},
	})
}

type markInvoicePaidRequest struct {
	PaymentMethod string     `json:"payment_method"`
	Notes         string     `json:"notes"`
	PaidAt        *time.Time `json:"paid_at"`
}

// MarkInvoicePaid godoc
// @Summary Mark a subscription invoice as paid
// @Description Transition an unpaid subscription invoice to paid (super admin only)
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path string true "Subscription Invoice ID"
// @Success 200 {object} map[string]interface{}
// @Router /subscription-invoices/{id}/paid [put]
func (r *subscriptionRepository) MarkInvoicePaid(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invoice id"})
		return
	}

	var req markInvoicePaidRequest
	if c.Request != nil && c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	var inv models.SubscriptionInvoice
	if err := r.DB.Where("id = ?", id).First(&inv).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
		return
	}

	switch inv.Status {
	case models.SubscriptionInvoiceStatusPaid:
		c.JSON(http.StatusConflict, gin.H{"error": "invoice is already paid"})
		return
	case models.SubscriptionInvoiceStatusVoid:
		c.JSON(http.StatusConflict, gin.H{"error": "cannot mark void invoice as paid"})
		return
	}

	before := inv
	paidAt := subscriptionNow()
	if req.PaidAt != nil && !req.PaidAt.IsZero() {
		paidAt = *req.PaidAt
	}
	paidBy := auditActor(c)

	updates := map[string]interface{}{
		"status":  models.SubscriptionInvoiceStatusPaid,
		"paid_at": paidAt,
		"paid_by": paidBy,
	}
	inv.Status = models.SubscriptionInvoiceStatusPaid
	inv.PaidAt = &paidAt
	inv.PaidBy = paidBy

	pm := sanitizeMasterText(req.PaymentMethod)
	if len([]rune(pm)) > 80 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payment_method must be at most 80 characters"})
		return
	}
	if pm != "" {
		updates["payment_method"] = pm
		inv.PaymentMethod = pm
	}
	if notes := sanitizeMasterText(req.Notes); notes != "" {
		updates["notes"] = notes
		inv.Notes = notes
	}

	err := r.DB.Transaction(func(tx database.Database) error {
		res := updateModelWhere(
			tx,
			&models.SubscriptionInvoice{},
			"id = ? AND status = ?",
			[]interface{}{inv.ID, models.SubscriptionInvoiceStatusUnpaid},
			updates,
		)
		if res == nil {
			return errors.New("nil update result")
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errInvoiceStateConflict
		}
		schoolID := inv.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &schoolID,
			Action:     "subscription_invoice_paid",
			EntityType: "subscription_invoice",
			EntityID:   inv.ID,
			Reason:     fmt.Sprintf("Verifikasi pembayaran invoice %s", inv.InvoiceNumber),
			BeforeJSON: auditJSON(before),
			AfterJSON:  auditJSON(inv),
		})
	})
	if errors.Is(err, errInvoiceStateConflict) {
		c.JSON(http.StatusConflict, gin.H{"error": "invoice status has already changed"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to mark invoice as paid"})
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", inv.SchoolID).First(&school).Error(); err == nil {
		enrichSubscriptionInvoice(&inv, school.Name)
	} else {
		enrichSubscriptionInvoice(&inv, "")
	}

	c.JSON(http.StatusOK, gin.H{"data": inv})
}

type voidInvoiceRequest struct {
	Reason string `json:"reason"`
}

// VoidInvoice godoc
// @Summary Void an unpaid subscription invoice
// @Description Transition an unpaid subscription invoice to void with mandatory reason (super admin only)
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path string true "Subscription Invoice ID"
// @Success 200 {object} map[string]interface{}
// @Router /subscription-invoices/{id}/void [put]
func (r *subscriptionRepository) VoidInvoice(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid invoice id"})
		return
	}

	var req voidInvoiceRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	reason := sanitizeMasterText(req.Reason)
	if reason == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "reason is required"})
		return
	}

	var inv models.SubscriptionInvoice
	if err := r.DB.Where("id = ?", id).First(&inv).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
		return
	}

	switch inv.Status {
	case models.SubscriptionInvoiceStatusVoid:
		c.JSON(http.StatusConflict, gin.H{"error": "invoice is already void"})
		return
	case models.SubscriptionInvoiceStatusPaid:
		c.JSON(http.StatusConflict, gin.H{"error": "cannot void a paid invoice"})
		return
	}

	before := inv
	updates := map[string]interface{}{
		"status":      models.SubscriptionInvoiceStatusVoid,
		"void_reason": reason,
	}
	inv.Status = models.SubscriptionInvoiceStatusVoid
	inv.VoidReason = reason

	err := r.DB.Transaction(func(tx database.Database) error {
		res := updateModelWhere(
			tx,
			&models.SubscriptionInvoice{},
			"id = ? AND status = ?",
			[]interface{}{inv.ID, models.SubscriptionInvoiceStatusUnpaid},
			updates,
		)
		if res == nil {
			return errors.New("nil update result")
		}
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errInvoiceStateConflict
		}
		schoolID := inv.SchoolID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &schoolID,
			Action:     "subscription_invoice_voided",
			EntityType: "subscription_invoice",
			EntityID:   inv.ID,
			Reason:     reason,
			BeforeJSON: auditJSON(before),
			AfterJSON:  auditJSON(inv),
		})
	})
	if errors.Is(err, errInvoiceStateConflict) {
		c.JSON(http.StatusConflict, gin.H{"error": "invoice status has already changed"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to void invoice"})
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", inv.SchoolID).First(&school).Error(); err == nil {
		enrichSubscriptionInvoice(&inv, school.Name)
	} else {
		enrichSubscriptionInvoice(&inv, "")
	}

	c.JSON(http.StatusOK, gin.H{"data": inv})
}

// PrintInvoicePDF godoc
// @Summary Download A4 SPJ Kwitansi/Invoice PDF from a persisted subscription invoice snapshot
// @Description Super Admin can print any invoice; School Admin can only print invoices belonging to their own school (uniform 404 otherwise).
// @Tags subscriptions
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce application/pdf
// @Param id path string true "Subscription Invoice ID"
// @Success 200 {file} binary
// @Router /subscription-invoices/{id}/pdf [get]
func (r *subscriptionRepository) PrintInvoicePDF(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
		return
	}

	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	var inv models.SubscriptionInvoice
	if role != "super_admin" {
		if tenantSchoolID == nil || strings.TrimSpace(*tenantSchoolID) == "" {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
		if err := r.DB.Where("id = ? AND school_id = ?", id, strings.TrimSpace(*tenantSchoolID)).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	} else {
		if err := r.DB.Where("id = ?", id).First(&inv).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription invoice not found"})
			return
		}
	}

	var school models.School
	if err := r.DB.Where("id = ?", inv.SchoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	periodStart := inv.PeriodStart
	meta := subscriptionInvoiceMeta{
		InvoiceNumber: inv.InvoiceNumber,
		IssuedAt:      inv.IssuedAt,
		Amount:        inv.AmountIDR,
		Plan:          inv.PlanNameSnapshot,
		PeriodStart:   &periodStart,
		ValidUntil:    inv.PeriodEnd,
		Status:        inv.Status,
		PaymentMethod: inv.PaymentMethod,
		Notes:         inv.Notes,
		PaidAt:        inv.PaidAt,
	}

	renderSubscriptionInvoicePDF(c, school, meta)
}
