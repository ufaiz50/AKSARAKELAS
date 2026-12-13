package api

import (
	"bytes"
	"errors"
	"fmt"
	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type schoolRepository struct {
	DB    database.Database
	Cache *cache.TenantCache
}

func NewSchoolRepository(db database.Database) *schoolRepository {
	return &schoolRepository{DB: db}
}

// ListSchools godoc
// @Summary Get all schools
// @Description Get all schools. Super admins receive every school; admin (school-scoped) users receive only their own school. Automatically synchronizes subscription status (grace/expired).
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param offset query int false "Offset for pagination" default(0)
// @Param limit query int false "Limit for pagination" default(10)
// @Success 200 {array} models.School
// @Router /schools [get]
func (r *schoolRepository) ListSchools(c *gin.Context) {
	schoolID, _, ok := requireTenant(c)
	if !ok {
		return
	}

	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	var total int64
	query := r.DB.Model(&models.School{})
	if schoolID != nil {
		query = query.Where("id = ?", *schoolID)
	}
	if uuid := c.Query("uuid"); uuid != "" {
		query = query.Where("uuid = ?", uuid)
	}
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count schools"})
		return
	}

	var schools []models.School
	query.Offset(offset).Limit(limit).Order("id asc").Find(&schools)

	now := subscriptionNow()
	for i := range schools {
		syncSchoolSubscriptionStatus(r.DB, &schools[i], now)
	}

	c.JSON(http.StatusOK, gin.H{
		"data": schools,
		"meta": gin.H{
			"offset": offset,
			"limit":  limit,
			"total":  total,
			"count":  len(schools),
		},
	})
}

// GetSchool godoc
// @Summary Get single school
// @Description Get a single school by ID. Admin users are strictly scoped to their own school (uniform 404 otherwise). Automatically synchronizes subscription status.
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param id path string true "School ID"
// @Success 200 {object} models.School
// @Router /schools/{id} [get]
func (r *schoolRepository) GetSchool(c *gin.Context) {
	id := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(id) {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	tenantSchoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}
	if role != "super_admin" {
		if tenantSchoolID == nil || strings.TrimSpace(*tenantSchoolID) != id {
			c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
			return
		}
	}

	var school models.School
	if err := whereByIDOrUUID(r.DB, id, nil).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	syncSchoolSubscriptionStatus(r.DB, &school, subscriptionNow())
	c.JSON(http.StatusOK, gin.H{"data": school})
}

// CreateSchool godoc
// @Summary Create school
// @Description Create a new school (super admin only)
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param input body models.School true "School object"
// @Success 201 {object} models.School
// @Router /schools [post]
func (r *schoolRepository) CreateSchool(c *gin.Context) {
	var input models.School
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	subStatus := strings.TrimSpace(input.SubscriptionStatus)
	if subStatus == "" {
		subStatus = models.SubscriptionStatusActive
	} else if !models.IsValidSubscriptionStatus(subStatus) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription_status: must be one of trial, active, grace, expired"})
		return
	}

	subExpiresAt := input.SubscriptionExpiresAt
	if subExpiresAt.IsZero() {
		subExpiresAt = models.DefaultSubscriptionExpiresAt()
	}

	subGraceUntil := input.SubscriptionGraceUntil
	if subGraceUntil == nil || subGraceUntil.IsZero() {
		g := models.ComputeSubscriptionGraceUntil(subExpiresAt)
		subGraceUntil = &g
	}

	var subPlanID *string
	subPlan := strings.TrimSpace(input.SubscriptionPlan)
	if input.SubscriptionPlanID != nil && strings.TrimSpace(*input.SubscriptionPlanID) != "" {
		pid := strings.TrimSpace(*input.SubscriptionPlanID)
		if !isValidUUID(pid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription_plan_id"})
			return
		}
		plan, err := findSubscriptionPlanByID(r.DB, pid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
			return
		}
		subPlanID = &plan.ID
		if subPlan == "" {
			subPlan = plan.Name
		}
	} else if defPlan, err := findDefaultSubscriptionPlan(r.DB); err == nil && defPlan != nil && isValidUUID(defPlan.ID) {
		pid := defPlan.ID
		subPlanID = &pid
		if subPlan == "" {
			subPlan = defPlan.Name
		}
	}
	if subPlan == "" {
		subPlan = models.DefaultSubscriptionPlan
	}

	newSchoolID := uuid.NewString()
	principalName := strings.TrimSpace(input.PrincipalName)
	principalNIP := strings.TrimSpace(input.PrincipalNIP)
	var principalUserID *string
	if input.PrincipalUserID != nil && strings.TrimSpace(*input.PrincipalUserID) != "" {
		principalUser, resolvedPrincipalID, errStatus, errMsg := resolveSchoolPrincipal(r.DB, newSchoolID, input.PrincipalUserID)
		if errStatus != 0 {
			c.JSON(errStatus, gin.H{"error": errMsg})
			return
		}
		if principalUser != nil {
			principalUserID = resolvedPrincipalID
			principalName = firstNonEmpty(strings.TrimSpace(principalUser.NamaLengkap), principalUser.Username)
			principalNIP = strings.TrimSpace(principalUser.NIP)
		}
	}

	resolvedJenjang, jStatus, jErr := validateOptionalJenjang(input.Jenjang, input.UnitType)
	if jStatus != 0 {
		c.JSON(jStatus, gin.H{"error": jErr})
		return
	}
	if lStatus, lErr := validateSchoolLogoValue(input.Logo); lStatus != 0 {
		c.JSON(lStatus, gin.H{"error": lErr})
		return
	}

	school := models.School{
		UUIDPrimaryKey:         models.UUIDPrimaryKey{ID: newSchoolID},
		Name:                   input.Name,
		Code:                   input.Code,
		Address:                input.Address,
		NPSN:                   input.NPSN,
		NSM:                    input.NSM,
		UnitType:               input.UnitType,
		Jenjang:                resolvedJenjang,
		Phone:                  input.Phone,
		Province:               input.Province,
		PostalCode:             input.PostalCode,
		Foundation:             input.Foundation,
		ReportPlace:            input.ReportPlace,
		ReportDate:             input.ReportDate,
		PrincipalName:          principalName,
		PrincipalNIP:           principalNIP,
		PrincipalUserID:        principalUserID,
		HeadmasterSign:         input.HeadmasterSign,
		SchoolStamp:            input.SchoolStamp,
		Desa:                   input.Desa,
		Kecamatan:              input.Kecamatan,
		Kabupaten:              input.Kabupaten,
		Logo:                   input.Logo,
		ReportWatermarkEnabled: input.ReportWatermarkEnabled,
		CoverHTML:              input.CoverHTML,
		SubscriptionStatus:     subStatus,
		SubscriptionExpiresAt:  subExpiresAt,
		SubscriptionGraceUntil: subGraceUntil,
		SubscriptionPlan:       subPlan,
		SubscriptionPlanID:     subPlanID,
	}
	if err := r.DB.Create(&school).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to create school"})
		return
	}

	schoolID := school.ID
	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:   &schoolID,
		Action:     "school_created",
		EntityType: "school",
		EntityID:   school.ID,
		AfterJSON:  auditJSON(school),
	})

	c.JSON(http.StatusCreated, gin.H{"data": school})
}

// UpdateSchool godoc
// @Summary Update school
// @Description Update school by id (super admin only)
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path int true "School ID"
// @Param input body models.School true "School object"
// @Success 200 {object} models.School
// @Router /schools/{id} [put]
func (r *schoolRepository) UpdateSchool(c *gin.Context) {
	idParam := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(idParam) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid school id"})
		return
	}

	var school models.School
	if err := whereByIDOrUUID(r.DB, idParam, nil).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	var input models.School
	rawMap, err := bindJSONWithPresence(c, &input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	subStatus := strings.TrimSpace(input.SubscriptionStatus)
	if subStatus != "" && !models.IsValidSubscriptionStatus(subStatus) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription_status: must be one of trial, active, grace, expired"})
		return
	}

	subPlan := strings.TrimSpace(input.SubscriptionPlan)
	var subPlanID *string
	if input.SubscriptionPlanID != nil && strings.TrimSpace(*input.SubscriptionPlanID) != "" {
		pid := strings.TrimSpace(*input.SubscriptionPlanID)
		if !isValidUUID(pid) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid subscription_plan_id"})
			return
		}
		plan, err := findSubscriptionPlanByID(r.DB, pid)
		if err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "subscription plan not found"})
			return
		}
		subPlanID = &plan.ID
		if subPlan == "" {
			subPlan = plan.Name
		}
	}

	var subGraceUntil *time.Time
	if input.SubscriptionGraceUntil != nil && !input.SubscriptionGraceUntil.IsZero() {
		g := *input.SubscriptionGraceUntil
		subGraceUntil = &g
	} else if !input.SubscriptionExpiresAt.IsZero() {
		// Automatically recompute grace deadline (+30 days) whenever expiry is updated without explicit grace_until
		g := models.ComputeSubscriptionGraceUntil(input.SubscriptionExpiresAt)
		subGraceUntil = &g
	}

	_, hasPrincipalUserID := rawMap["principal_user_id"]
	var principalUser *models.User
	var resolvedPrincipalID *string
	if hasPrincipalUserID || (input.PrincipalUserID != nil && strings.TrimSpace(*input.PrincipalUserID) != "") {
		var errStatus int
		var errMsg string
		principalUser, resolvedPrincipalID, errStatus, errMsg = resolveSchoolPrincipal(r.DB, school.ID, input.PrincipalUserID)
		if errStatus != 0 {
			c.JSON(errStatus, gin.H{"error": errMsg})
			return
		}
	}

	before := school

	updates := map[string]interface{}{}
	if strings.TrimSpace(input.Name) != "" {
		updates["name"] = strings.TrimSpace(input.Name)
	}
	if strings.TrimSpace(input.Code) != "" {
		updates["code"] = strings.TrimSpace(input.Code)
	}
	setSchoolFieldIfPresent := func(jsonKey, col, val string) {
		if _, exists := rawMap[jsonKey]; exists {
			updates[col] = val
		}
	}
	setSchoolFieldIfPresent("address", "address", input.Address)
	setSchoolFieldIfPresent("npsn", "npsn", input.NPSN)
	setSchoolFieldIfPresent("nsm", "nsm", input.NSM)
	setSchoolFieldIfPresent("unit_type", "unit_type", input.UnitType)
	if _, hasJenjang := rawMap["jenjang"]; hasJenjang {
		resolvedJenjang, jStatus, jErr := validateOptionalJenjang(input.Jenjang, "")
		if jStatus != 0 {
			c.JSON(jStatus, gin.H{"error": jErr})
			return
		}
		if resolvedJenjang == nil {
			updates["jenjang"] = nil
		} else {
			updates["jenjang"] = *resolvedJenjang
		}
	} else if _, hasUnitType := rawMap["unit_type"]; hasUnitType && school.Jenjang == nil {
		if inferred := models.InferJenjangFromUnitType(input.UnitType); inferred != nil {
			updates["jenjang"] = *inferred
		}
	}
	setSchoolFieldIfPresent("phone", "phone", input.Phone)
	setSchoolFieldIfPresent("province", "province", input.Province)
	setSchoolFieldIfPresent("postal_code", "postal_code", input.PostalCode)
	setSchoolFieldIfPresent("foundation", "foundation", input.Foundation)
	setSchoolFieldIfPresent("report_place", "report_place", input.ReportPlace)
	setSchoolFieldIfPresent("report_date", "report_date", input.ReportDate)
	setSchoolFieldIfPresent("headmaster_sign", "headmaster_sign", input.HeadmasterSign)
	setSchoolFieldIfPresent("school_stamp", "school_stamp", input.SchoolStamp)
	setSchoolFieldIfPresent("desa", "desa", input.Desa)
	setSchoolFieldIfPresent("kecamatan", "kecamatan", input.Kecamatan)
	setSchoolFieldIfPresent("kabupaten", "kabupaten", input.Kabupaten)
	if _, hasLogo := rawMap["logo"]; hasLogo {
		if lStatus, lErr := validateSchoolLogoValue(input.Logo); lStatus != 0 {
			c.JSON(lStatus, gin.H{"error": lErr})
			return
		}
		updates["logo"] = strings.TrimSpace(input.Logo)
	}
	if rawVal, exists := rawMap["report_watermark_enabled"]; exists && !bytes.Equal(bytes.TrimSpace(rawVal), []byte("null")) {
		updates["report_watermark_enabled"] = input.ReportWatermarkEnabled
	}
	setSchoolFieldIfPresent("cover_html", "cover_html", input.CoverHTML)

	if principalUser != nil {
		updates["principal_user_id"] = *resolvedPrincipalID
		updates["principal_name"] = firstNonEmpty(strings.TrimSpace(principalUser.NamaLengkap), principalUser.Username)
		updates["principal_nip"] = strings.TrimSpace(principalUser.NIP)
	} else if hasPrincipalUserID {
		updates["principal_user_id"] = nil
		updates["principal_name"] = strings.TrimSpace(input.PrincipalName)
		updates["principal_nip"] = strings.TrimSpace(input.PrincipalNIP)
	} else {
		setSchoolFieldIfPresent("principal_name", "principal_name", strings.TrimSpace(input.PrincipalName))
		setSchoolFieldIfPresent("principal_nip", "principal_nip", strings.TrimSpace(input.PrincipalNIP))
	}

	if subStatus != "" {
		updates["subscription_status"] = subStatus
	}
	if !input.SubscriptionExpiresAt.IsZero() {
		updates["subscription_expires_at"] = input.SubscriptionExpiresAt
	}
	if subGraceUntil != nil {
		updates["subscription_grace_until"] = *subGraceUntil
	}
	if subPlan != "" {
		updates["subscription_plan"] = subPlan
	}
	if subPlanID != nil {
		updates["subscription_plan_id"] = *subPlanID
	}

	if len(updates) > 0 {
		if res := updateModelWhere(r.DB, &models.School{}, "id = ?", []interface{}{school.ID}, updates); res != nil && res.Error != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "failed to update school"})
			return
		}
	}

	applySchoolMapToModel(&school, updates)
	if subStatus != "" {
		school.SubscriptionStatus = subStatus
	}
	if !input.SubscriptionExpiresAt.IsZero() {
		school.SubscriptionExpiresAt = input.SubscriptionExpiresAt
	}
	if subGraceUntil != nil {
		school.SubscriptionGraceUntil = subGraceUntil
	}
	if subPlan != "" {
		school.SubscriptionPlan = subPlan
	}
	if subPlanID != nil {
		school.SubscriptionPlanID = subPlanID
	}

	schoolID := school.ID
	writeAuditLog(r.DB, c, models.AuditLog{
		SchoolID:   &schoolID,
		Action:     "school_updated",
		EntityType: "school",
		EntityID:   school.ID,
		BeforeJSON: auditJSON(before),
		AfterJSON:  auditJSON(school),
	})

	if r.Cache != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile)
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceDashboard)
	}

	c.JSON(http.StatusOK, gin.H{"data": school})
}

type renewSubscriptionRequest struct {
	PlanID        *string `json:"plan_id"`
	Years         int     `json:"years"`
	Plan          string  `json:"plan"`
	Amount        *int64  `json:"amount"`
	PaymentMethod string  `json:"payment_method"`
	Notes         string  `json:"notes"`
	Reason        string  `json:"reason"`
	MarkPaid      bool    `json:"mark_paid"`
}

// RenewSchoolSubscription godoc
// @Summary Renew school annual subscription and generate a subscription invoice
// @Description Extends a school's subscription using the plan catalog price (or optional override), sets grace_until = newExpiry + 30 days, creates a subscription_invoices row (unpaid by default, or paid if mark_paid=true), and writes an audit log atomically (super admin only)
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Accept json
// @Produce json
// @Param id path string true "School ID"
// @Success 200 {object} map[string]interface{}
// @Router /schools/{id}/renew [post]
func (r *schoolRepository) RenewSchoolSubscription(c *gin.Context) {
	schoolIDParam := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(schoolIDParam) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid school id"})
		return
	}

	var req renewSubscriptionRequest
	if c.Request != nil && c.Request.Body != nil {
		if err := c.ShouldBindJSON(&req); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
	}

	if req.Years < 0 || req.Years > models.MaxSubscriptionYears {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("years must be between 1 and %d", models.MaxSubscriptionYears)})
		return
	}
	if req.Amount != nil && *req.Amount < 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "amount must be non-negative"})
		return
	}

	customPlanName := sanitizeMasterText(req.Plan)
	if len([]rune(customPlanName)) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "plan name must be at most 100 characters"})
		return
	}
	paymentMethod := sanitizeMasterText(req.PaymentMethod)
	if len([]rune(paymentMethod)) > 80 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "payment_method must be at most 80 characters"})
		return
	}
	notes := sanitizeMasterText(req.Notes)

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

	actor := auditActor(c)
	now := subscriptionNow()

	var school models.School
	var createdInvoice models.SubscriptionInvoice

	err := r.DB.Transaction(func(tx database.Database) error {
		// Lock school row FOR UPDATE on real GORM so concurrent renewals serialize
		// and never compute duplicate overlapping periods.
		if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
			if err := gdb.DB.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", schoolIDParam).First(&school).Error; err != nil {
				return err
			}
		} else {
			if err := whereByIDOrUUID(tx, schoolIDParam, nil).First(&school).Error(); err != nil {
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
		if req.Amount != nil && *req.Amount > 0 {
			amount = *req.Amount
		} else if years == planDuration {
			amount = priceSnapshot
		} else if planDuration == 1 {
			amount = priceSnapshot * int64(years)
		} else {
			amount = (priceSnapshot * int64(years)) / int64(planDuration)
		}

		planName := customPlanName
		if planName == "" {
			planName = strings.TrimSpace(resolvedPlan.Name)
			if planName == "" {
				planName = strings.TrimSpace(school.SubscriptionPlan)
			}
			if planName == "" {
				planName = models.DefaultSubscriptionPlan
			}
		}

		var planIDPtr *string
		if isValidUUID(resolvedPlan.ID) {
			pid := resolvedPlan.ID
			planIDPtr = &pid
		}

		periodStart := now
		if !school.SubscriptionExpiresAt.IsZero() && school.SubscriptionExpiresAt.After(now) {
			periodStart = school.SubscriptionExpiresAt
		}
		periodEnd := periodStart.AddDate(years, 0, 0)
		newGraceUntil := models.ComputeSubscriptionGraceUntil(periodEnd)

		invStatus := models.SubscriptionInvoiceStatusUnpaid
		var paidAt *time.Time
		paidBy := ""
		if req.MarkPaid {
			invStatus = models.SubscriptionInvoiceStatusPaid
			t := now
			paidAt = &t
			paidBy = actor
		}

		before := school
		invoiceNumber := generateUniqueInvoiceNumber(tx, school, now)

		schoolUpdates := map[string]interface{}{
			"subscription_status":      models.SubscriptionStatusActive,
			"subscription_expires_at":  periodEnd,
			"subscription_grace_until": newGraceUntil,
			"subscription_plan":        planName,
		}
		if planIDPtr != nil {
			schoolUpdates["subscription_plan_id"] = *planIDPtr
		}

		if res := updateModelWhere(tx, &models.School{}, "id = ?", []interface{}{school.ID}, schoolUpdates); res == nil {
			return errors.New("failed to update school subscription")
		} else if res.Error != nil {
			return res.Error
		}

		inv := models.SubscriptionInvoice{
			InvoiceNumber:    invoiceNumber,
			SchoolID:         school.ID,
			PlanID:           planIDPtr,
			PlanNameSnapshot: planName,
			PriceIDRSnapshot: priceSnapshot,
			YearsSnapshot:    years,
			AmountIDR:        amount,
			Status:           invStatus,
			PeriodStart:      periodStart,
			PeriodEnd:        periodEnd,
			PaymentMethod:    paymentMethod,
			Notes:            notes,
			IssuedAt:         now,
			PaidAt:           paidAt,
			PaidBy:           paidBy,
			CreatedBy:        actor,
		}
		if err := tx.Create(&inv).Error; err != nil {
			return err
		}
		createdInvoice = inv

		school.SubscriptionStatus = models.SubscriptionStatusActive
		school.SubscriptionExpiresAt = periodEnd
		g := newGraceUntil
		school.SubscriptionGraceUntil = &g
		school.SubscriptionPlan = planName
		if planIDPtr != nil {
			school.SubscriptionPlanID = planIDPtr
		}

		reason := sanitizeMasterText(req.Reason)
		if reason == "" {
			reason = fmt.Sprintf("Perpanjangan langganan +%d tahun (%s)", years, invoiceNumber)
		}

		schoolID := school.ID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &schoolID,
			Action:     "subscription_renew",
			EntityType: "school",
			EntityID:   school.ID,
			Reason:     reason,
			BeforeJSON: auditJSON(before),
			AfterJSON:  auditJSON(school),
		})
	})
	if errors.Is(err, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to renew school subscription"})
		return
	}

	enrichSubscriptionInvoice(&createdInvoice, school.Name)

	invoiceResp := gin.H{
		"id":                 createdInvoice.ID,
		"invoice_number":     createdInvoice.InvoiceNumber,
		"issued_at":          createdInvoice.IssuedAt,
		"school_id":          school.ID,
		"school_name":        school.Name,
		"npsn":               school.NPSN,
		"plan_id":            createdInvoice.PlanID,
		"plan":               createdInvoice.PlanNameSnapshot,
		"plan_name_snapshot": createdInvoice.PlanNameSnapshot,
		"price_idr_snapshot": createdInvoice.PriceIDRSnapshot,
		"years":              createdInvoice.YearsSnapshot,
		"years_snapshot":     createdInvoice.YearsSnapshot,
		"amount":             createdInvoice.AmountIDR,
		"amount_idr":         createdInvoice.AmountIDR,
		"formatted_amount":   createdInvoice.FormattedAmount,
		"terbilang":          createdInvoice.Terbilang,
		"status":             createdInvoice.Status,
		"period_start":       createdInvoice.PeriodStart,
		"period_end":         createdInvoice.PeriodEnd,
		"valid_until":        createdInvoice.PeriodEnd,
		"payment_method":     createdInvoice.PaymentMethod,
		"notes":              createdInvoice.Notes,
		"paid_at":            createdInvoice.PaidAt,
		"paid_by":            createdInvoice.PaidBy,
		"created_by":         createdInvoice.CreatedBy,
	}

	if r.Cache != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile)
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceDashboard)
	}

	c.JSON(http.StatusOK, gin.H{
		"data":    school,
		"invoice": invoiceResp,
	})
}

// DeleteSchool godoc
// @Summary Delete school
// @Description Delete school by id (super admin only)
// @Tags schools
// @Security ApiKeyAuth
// @Security JwtAuth
// @Produce json
// @Param id path int true "School ID"
// @Success 204 {string} string "Successfully deleted school"
// @Router /schools/{id} [delete]
func (r *schoolRepository) DeleteSchool(c *gin.Context) {
	idParam := strings.TrimSpace(c.Param("id"))
	if !isValidUUID(idParam) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid school id"})
		return
	}

	var school models.School
	if err := whereByIDOrUUID(r.DB, idParam, nil).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
	}

	// guard: prevent deleting school with dependent data
	var count int64
	r.DB.Where("school_id = ?", school.ID).Model(&models.User{}).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete school: users still linked"})
		return
	}
	r.DB.Where("school_id = ?", school.ID).Model(&models.Student{}).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete school: students still linked"})
		return
	}
	r.DB.Where("school_id = ?", school.ID).Model(&models.Class{}).Count(&count)
	if count > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "cannot delete school: classes still linked"})
		return
	}

	if err := r.DB.Transaction(func(tx database.Database) error {
		res := tx.Where("id = ?", school.ID).Delete(&models.School{})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		sid := school.ID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "school_deleted",
			EntityType: "school",
			EntityID:   school.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":   school.ID,
				"name": school.Name,
				"code": school.Code,
			}),
		})
	}); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete school"})
		return
	}
	c.Status(http.StatusNoContent)
}
