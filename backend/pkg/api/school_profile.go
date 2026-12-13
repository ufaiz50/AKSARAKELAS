package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/cache"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

type schoolProfileRepository struct {
	DB    database.Database
	Cache *cache.TenantCache
}

func NewSchoolProfileRepository(db database.Database) *schoolProfileRepository {
	return &schoolProfileRepository{DB: db}
}

// bindJSONWithPresence binds the request JSON body into dst while also returning
// the top-level keys present in the JSON payload (including keys explicitly set
// to empty string or null).
func bindJSONWithPresence(c *gin.Context, dst interface{}) (map[string]json.RawMessage, error) {
	if c.Request == nil || c.Request.Body == nil {
		return nil, io.EOF
	}
	rawBody, err := io.ReadAll(c.Request.Body)
	if err != nil {
		return nil, err
	}
	c.Request.Body = io.NopCloser(bytes.NewReader(rawBody))
	if err := c.ShouldBindJSON(dst); err != nil {
		return nil, err
	}
	rawMap := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(rawBody)) > 0 {
		_ = json.Unmarshal(rawBody, &rawMap)
	}
	return rawMap, nil
}

// resolveSchoolPrincipal validates that principalUserID (when non-empty) refers
// to an active teacher/admin user belonging strictly to targetSchoolID.
// Cross-school users, non-existent users, or super_admin users are rejected
// with a uniform 400 Bad Request to prevent cross-tenant linking and IDOR probing.
func resolveSchoolPrincipal(db database.Database, targetSchoolID string, principalUserID *string) (*models.User, *string, int, string) {
	if principalUserID == nil || strings.TrimSpace(*principalUserID) == "" {
		return nil, nil, 0, ""
	}
	uid := strings.TrimSpace(*principalUserID)
	if !isValidUUID(uid) {
		return nil, nil, http.StatusBadRequest, "invalid principal_user_id"
	}

	eligibleRoles := auth.PrincipalEligibleRoles()
	var u models.User
	if err := db.Where("id = ? AND school_id = ? AND role IN (?)", uid, targetSchoolID, eligibleRoles).First(&u).Error(); err != nil {
		return nil, nil, http.StatusBadRequest, "principal_user_id harus merupakan kepala sekolah, guru, atau admin di sekolah ini"
	}
	roleEligible := false
	for _, r := range eligibleRoles {
		if u.Role == r {
			roleEligible = true
			break
		}
	}
	if u.ID != uid || u.SchoolID == nil || strings.TrimSpace(*u.SchoolID) != targetSchoolID || !roleEligible {
		return nil, nil, http.StatusBadRequest, "principal_user_id harus merupakan kepala sekolah, guru, atau admin di sekolah ini"
	}
	cleanID := u.ID
	return &u, &cleanID, 0, ""
}

func validateOptionalJenjang(raw *string, fallbackUnitType string) (*string, int, string) {
	if raw != nil {
		trimmed := models.NormalizeJenjang(*raw)
		if trimmed == "" {
			return nil, 0, ""
		}
		if !models.IsValidJenjang(trimmed) {
			return nil, http.StatusUnprocessableEntity, "invalid jenjang: must be one of SD, SMP, SMA"
		}
		return &trimmed, 0, ""
	}
	if inferred := models.InferJenjangFromUnitType(fallbackUnitType); inferred != nil {
		return inferred, 0, ""
	}
	return nil, 0, ""
}

func lookupSchoolJenjang(db database.Database, schoolID *string) string {
	if db == nil || schoolID == nil || strings.TrimSpace(*schoolID) == "" {
		return ""
	}
	var school models.School
	if err := db.Where("id = ?", strings.TrimSpace(*schoolID)).First(&school).Error(); err != nil {
		return ""
	}
	if school.Jenjang != nil && models.IsValidJenjang(*school.Jenjang) {
		return models.NormalizeJenjang(*school.Jenjang)
	}
	if inferred := models.InferJenjangFromUnitType(school.UnitType); inferred != nil {
		return *inferred
	}
	return ""
}

func applySchoolMapToModel(school *models.School, updates map[string]interface{}) {
	if school == nil {
		return
	}
	if v, ok := updates["name"].(string); ok {
		school.Name = v
	}
	if v, ok := updates["code"].(string); ok {
		school.Code = v
	}
	if v, ok := updates["address"].(string); ok {
		school.Address = v
	}
	if v, ok := updates["npsn"].(string); ok {
		school.NPSN = v
	}
	if v, ok := updates["nsm"].(string); ok {
		school.NSM = v
	}
	if v, ok := updates["unit_type"].(string); ok {
		school.UnitType = v
	}
	if rawVal, exists := updates["jenjang"]; exists {
		if rawVal == nil {
			school.Jenjang = nil
		} else if s, ok := rawVal.(string); ok && strings.TrimSpace(s) != "" {
			j := models.NormalizeJenjang(s)
			school.Jenjang = &j
		} else if sp, ok := rawVal.(*string); ok {
			if sp == nil || strings.TrimSpace(*sp) == "" {
				school.Jenjang = nil
			} else {
				j := models.NormalizeJenjang(*sp)
				school.Jenjang = &j
			}
		}
	}
	if v, ok := updates["phone"].(string); ok {
		school.Phone = v
	}
	if v, ok := updates["province"].(string); ok {
		school.Province = v
	}
	if v, ok := updates["postal_code"].(string); ok {
		school.PostalCode = v
	}
	if v, ok := updates["foundation"].(string); ok {
		school.Foundation = v
	}
	if v, ok := updates["report_place"].(string); ok {
		school.ReportPlace = v
	}
	if v, ok := updates["report_date"].(string); ok {
		school.ReportDate = v
	}
	if v, ok := updates["principal_name"].(string); ok {
		school.PrincipalName = v
	}
	if v, ok := updates["principal_nip"].(string); ok {
		school.PrincipalNIP = v
	}
	if rawVal, exists := updates["principal_user_id"]; exists {
		if rawVal == nil {
			school.PrincipalUserID = nil
		} else if s, ok := rawVal.(string); ok && strings.TrimSpace(s) != "" {
			idCopy := s
			school.PrincipalUserID = &idCopy
		} else if sp, ok := rawVal.(*string); ok {
			if sp == nil || strings.TrimSpace(*sp) == "" {
				school.PrincipalUserID = nil
			} else {
				idCopy := strings.TrimSpace(*sp)
				school.PrincipalUserID = &idCopy
			}
		}
	}
	if v, ok := updates["headmaster_sign"].(string); ok {
		school.HeadmasterSign = v
	}
	if v, ok := updates["school_stamp"].(string); ok {
		school.SchoolStamp = v
	}
	if v, ok := updates["desa"].(string); ok {
		school.Desa = v
	}
	if v, ok := updates["kecamatan"].(string); ok {
		school.Kecamatan = v
	}
	if v, ok := updates["kabupaten"].(string); ok {
		school.Kabupaten = v
	}
	if v, ok := updates["logo"].(string); ok {
		school.Logo = v
	}
	if v, ok := updates["report_watermark_enabled"].(bool); ok {
		school.ReportWatermarkEnabled = v
	} else if vp, ok := updates["report_watermark_enabled"].(*bool); ok && vp != nil {
		school.ReportWatermarkEnabled = *vp
	}
	if v, ok := updates["cover_html"].(string); ok {
		school.CoverHTML = v
	}
}

func (r *schoolProfileRepository) Get(c *gin.Context) {
	if c.FullPath() == "/api/v1/school-profile" {
		c.Header("Deprecation", "true")
		c.Header("Sunset", "2026-12-31")
		c.Header("Link", "</api/v1/schools/profile>; rel=\"successor-version\"")
	}

	schoolID, role, ok := requireTenant(c)
	if !ok {
		return
	}

	normRole := strings.ToLower(strings.TrimSpace(role))
	restrictSensitiveProfile := normRole == auth.RoleSiswa || normRole == auth.RoleOrangTua || normRole == auth.RoleGuruMapel || normRole == auth.LegacyRoleGuru
	profileCacheSubkey := "full"
	if restrictSensitiveProfile {
		profileCacheSubkey = "restricted"
	}
	if r.Cache != nil && schoolID != nil && strings.TrimSpace(*schoolID) != "" {
		var cached models.UpsertSchoolProfile
		if r.Cache.GetJSON(c.Request.Context(), *schoolID, cache.NamespaceSchoolProfile, profileCacheSubkey, &cached) {
			c.JSON(http.StatusOK, gin.H{"data": cached})
			return
		}
	}

	var school models.School
	if role != "super_admin" {
		if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "school profile not found"})
			return
		}
	} else if schoolID != nil {
		if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "school profile not found"})
			return
		}
	} else if err := r.DB.Order("created_at asc").First(&school).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school profile not found"})
		return
	}

	syncSchoolSubscriptionStatus(r.DB, &school, subscriptionNow())

	// Extract placeholders from stored DOCX if present and caller is permitted to view template assets.
	var docxPlaceholders []string
	if !restrictSensitiveProfile && school.CoverDocx != "" {
		if docxBytes, err := base64.StdEncoding.DecodeString(school.CoverDocx); err == nil {
			docxPlaceholders, _ = extractDocxPlaceholders(docxBytes)
		}
	}

	var subExpiresAt *time.Time
	if !school.SubscriptionExpiresAt.IsZero() {
		t := school.SubscriptionExpiresAt
		subExpiresAt = &t
	}
	reportWatermarkEnabled := school.ReportWatermarkEnabled
	effectiveJenjang := school.Jenjang
	if effectiveJenjang == nil {
		effectiveJenjang = models.InferJenjangFromUnitType(school.UnitType)
	}
	var supportedLevels []int
	var supportedFases []string
	if effectiveJenjang != nil {
		supportedLevels = models.SupportedGradeLevels(*effectiveJenjang)
		supportedFases = models.SupportedFases(*effectiveJenjang)
	}

	resp := models.UpsertSchoolProfile{
		SchoolID:               &school.ID,
		SchoolName:             school.Name,
		NPSN:                   school.NPSN,
		NSM:                    school.NSM,
		UnitType:               school.UnitType,
		Jenjang:                effectiveJenjang,
		SupportedGradeLevels:   supportedLevels,
		SupportedFases:         supportedFases,
		Phone:                  school.Phone,
		Address:                school.Address,
		Province:               school.Province,
		PostalCode:             school.PostalCode,
		Foundation:             school.Foundation,
		ReportPlace:            school.ReportPlace,
		ReportDate:             school.ReportDate,
		PrincipalName:          school.PrincipalName,
		PrincipalNIP:           school.PrincipalNIP,
		PrincipalUserID:        school.PrincipalUserID,
		HeadmasterSign:         school.HeadmasterSign,
		SchoolStamp:            school.SchoolStamp,
		Desa:                   school.Desa,
		Kecamatan:              school.Kecamatan,
		Kabupaten:              school.Kabupaten,
		Logo:                   school.Logo,
		ReportWatermarkEnabled: &reportWatermarkEnabled,
		CoverHTML:              school.CoverHTML,
		CoverDocx:              school.CoverDocx,
		CoverDocxName:          school.CoverDocxName,
		CoverDocxPlaceholders:  docxPlaceholders,
		SubscriptionStatus:     school.SubscriptionStatus,
		SubscriptionExpiresAt:  subExpiresAt,
		SubscriptionGraceUntil: school.SubscriptionGraceUntil,
		SubscriptionPlan:       school.SubscriptionPlan,
		SubscriptionPlanID:     school.SubscriptionPlanID,
	}
	if restrictSensitiveProfile {
		resp.HeadmasterSign = ""
		resp.SchoolStamp = ""
		resp.CoverDocx = ""
		resp.CoverDocxName = ""
		resp.CoverDocxPlaceholders = nil
		resp.SubscriptionStatus = ""
		resp.SubscriptionExpiresAt = nil
		resp.SubscriptionGraceUntil = nil
		resp.SubscriptionPlan = ""
		resp.SubscriptionPlanID = nil
	}

	if r.Cache != nil && strings.TrimSpace(school.ID) != "" {
		_ = r.Cache.SetJSON(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile, profileCacheSubkey, resp, 2*time.Minute)
	}

	c.JSON(http.StatusOK, gin.H{"data": resp})
}

func (r *schoolProfileRepository) Upsert(c *gin.Context) {
	if c.FullPath() == "/api/v1/school-profile" {
		c.Header("Deprecation", "true")
		c.Header("Sunset", "2026-12-31")
		c.Header("Link", "</api/v1/schools/profile>; rel=\"successor-version\"")
	}

	var input models.UpsertSchoolProfile
	rawMap, err := bindJSONWithPresence(c, &input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	schoolID, _, ok := resolveWriteSchoolID(c, input.SchoolID)
	if !ok {
		return
	}

	var school models.School
	if err := r.DB.Where("id = ?", *schoolID).First(&school).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "school not found"})
		return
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

	// Explicitly whitelist editable profile fields; subscription_* fields MUST be ignored.
	profileUpdates := map[string]interface{}{
		"name": strings.TrimSpace(input.SchoolName),
	}
	setIfPresent := func(jsonKey, col string, val string) {
		if _, exists := rawMap[jsonKey]; exists {
			profileUpdates[col] = val
		}
	}
	setIfPresent("npsn", "npsn", input.NPSN)
	setIfPresent("nsm", "nsm", input.NSM)
	setIfPresent("unit_type", "unit_type", input.UnitType)
	if _, hasJenjang := rawMap["jenjang"]; hasJenjang {
		resolvedJenjang, jStatus, jErr := validateOptionalJenjang(input.Jenjang, "")
		if jStatus != 0 {
			c.JSON(jStatus, gin.H{"error": jErr})
			return
		}
		if resolvedJenjang == nil {
			profileUpdates["jenjang"] = nil
		} else {
			profileUpdates["jenjang"] = *resolvedJenjang
		}
	} else if _, hasUnitType := rawMap["unit_type"]; hasUnitType && school.Jenjang == nil {
		if inferred := models.InferJenjangFromUnitType(input.UnitType); inferred != nil {
			profileUpdates["jenjang"] = *inferred
		}
	}
	setIfPresent("phone", "phone", input.Phone)
	setIfPresent("address", "address", input.Address)
	setIfPresent("province", "province", input.Province)
	setIfPresent("postal_code", "postal_code", input.PostalCode)
	setIfPresent("foundation", "foundation", input.Foundation)
	setIfPresent("report_place", "report_place", input.ReportPlace)
	setIfPresent("report_date", "report_date", input.ReportDate)
	setIfPresent("headmaster_sign", "headmaster_sign", input.HeadmasterSign)
	setIfPresent("school_stamp", "school_stamp", input.SchoolStamp)
	setIfPresent("desa", "desa", input.Desa)
	setIfPresent("kecamatan", "kecamatan", input.Kecamatan)
	setIfPresent("kabupaten", "kabupaten", input.Kabupaten)
	if _, hasLogo := rawMap["logo"]; hasLogo {
		if lStatus, lErr := validateSchoolLogoValue(input.Logo); lStatus != 0 {
			c.JSON(lStatus, gin.H{"error": lErr})
			return
		}
		profileUpdates["logo"] = strings.TrimSpace(input.Logo)
	}
	if _, exists := rawMap["report_watermark_enabled"]; exists && input.ReportWatermarkEnabled != nil {
		profileUpdates["report_watermark_enabled"] = *input.ReportWatermarkEnabled
	}
	setIfPresent("cover_html", "cover_html", input.CoverHTML)

	if principalUser != nil {
		profileUpdates["principal_user_id"] = *resolvedPrincipalID
		profileUpdates["principal_name"] = firstNonEmpty(strings.TrimSpace(principalUser.NamaLengkap), principalUser.Username)
		profileUpdates["principal_nip"] = strings.TrimSpace(principalUser.NIP)
	} else if hasPrincipalUserID {
		profileUpdates["principal_user_id"] = nil
		profileUpdates["principal_name"] = strings.TrimSpace(input.PrincipalName)
		profileUpdates["principal_nip"] = strings.TrimSpace(input.PrincipalNIP)
	} else {
		setIfPresent("principal_name", "principal_name", strings.TrimSpace(input.PrincipalName))
		setIfPresent("principal_nip", "principal_nip", strings.TrimSpace(input.PrincipalNIP))
	}

	before := school
	applySchoolMapToModel(&school, profileUpdates)

	txErr := r.DB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.School{}, "id = ?", []interface{}{school.ID}, profileUpdates); res != nil && res.Error != nil {
			return res.Error
		}
		sid := school.ID
		return writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   &sid,
			Action:     "school_profile_updated",
			EntityType: "school",
			EntityID:   school.ID,
			BeforeJSON: auditJSON(before),
			AfterJSON:  auditJSON(school),
		})
	})
	if txErr != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "failed to update profile"})
		return
	}

	if r.Cache != nil {
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceSchoolProfile)
		_ = r.Cache.Invalidate(c.Request.Context(), school.ID, cache.NamespaceDashboard)
	}

	c.JSON(http.StatusOK, gin.H{"data": school})
}
