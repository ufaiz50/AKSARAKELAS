package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type teacherDirectorySummaryDTO struct {
	ID          string  `json:"id"`
	Username    string  `json:"username"`
	NamaLengkap string  `json:"nama_lengkap"`
	Role        string  `json:"role"`
	SchoolID    *string `json:"school_id,omitempty"`
}

func (r *userRepository) ListTeachers(c *gin.Context) {
	schoolID, callerRole, ok := requireTenant(c)
	if !ok {
		return
	}
	normCallerRole := strings.ToLower(strings.TrimSpace(callerRole))
	if normCallerRole == auth.RoleSiswa || normCallerRole == auth.RoleOrangTua {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	offset, limit, ok := parsePagination(c)
	if !ok {
		return
	}

	isTeacherOnlyView := normCallerRole == auth.RoleWaliKelas || normCallerRole == auth.RoleGuruMapel || normCallerRole == auth.LegacyRoleGuru

	ctxDB := requestDB(r.DB, c)
	query := ctxDB.Model(&models.User{}).Where("role != ?", "super_admin")
	if isTeacherOnlyView {
		query = query.Where("role IN ?", []string{auth.RoleKepsek, auth.RoleWaliKelas, auth.RoleGuruMapel, auth.LegacyRoleGuru})
	}
	if schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	if uuid := c.Query("uuid"); uuid != "" {
		query = query.Where("uuid = ?", uuid)
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to count teachers"})
		return
	}

	var teachers []models.User
	if isTeacherOnlyView {
		if err := query.Select("id, username, nama_lengkap, role, school_id").Offset(offset).Limit(limit).Order("id asc").Find(&teachers).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch teachers"})
			return
		}
		summaries := make([]teacherDirectorySummaryDTO, 0, len(teachers))
		for _, t := range teachers {
			summaries = append(summaries, teacherDirectorySummaryDTO{
				ID:          t.ID,
				Username:    t.Username,
				NamaLengkap: t.NamaLengkap,
				Role:        t.Role,
				SchoolID:    t.SchoolID,
			})
		}
		c.JSON(http.StatusOK, gin.H{"data": summaries, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(summaries)}})
		return
	}

	fetchQuery := query.Preload("School", selectSchoolSummary)
	if c.Query("fields") == "summary" {
		fetchQuery = fetchQuery.Omit("avatar")
	}
	if err := fetchQuery.Offset(offset).Limit(limit).Order("id asc").Find(&teachers).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to fetch teachers"})
		return
	}

	for i := range teachers {
		teachers[i].Password = ""
	}

	c.JSON(http.StatusOK, gin.H{"data": teachers, "meta": gin.H{"offset": offset, "limit": limit, "total": total, "count": len(teachers)}})
}

// UpdateTeacherRequest — fields yang bisa diupdate admin/super_admin pada akun guru
type UpdateTeacherRequest struct {
	NamaLengkap  string `json:"nama_lengkap"`
	Email        string `json:"email"`
	NIP          string `json:"nip"`
	NoHP         string `json:"no_hp"`
	JenisKelamin string `json:"jenis_kelamin"`
	TempatLahir  string `json:"tempat_lahir"`
	TanggalLahir string `json:"tanggal_lahir"` // YYYY-MM-DD
	Alamat       string `json:"alamat"`
	Role         string `json:"role"`         // boleh ubah role (guru/admin)
	NewPassword  string `json:"new_password"` // jika diisi, password di-reset tanpa perlu password lama
}

func (r *userRepository) UpdateTeacher(c *gin.Context) {
	schoolID, callerRole, ok := requireTenant(c)
	if !ok {
		return
	}

	teacherID := c.Param("id")

	// Cari user target, scoped ke sekolah untuk admin
	query := r.DB.Where("id = ?", teacherID)
	if callerRole != "super_admin" && schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	var teacher models.User
	if err := query.First(&teacher).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
		return
	}

	// Admin tidak bisa mengubah akun super_admin atau sesama admin
	if (teacher.Role == auth.RoleSuperAdmin || teacher.Role == auth.RoleAdmin) && callerRole != auth.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak bisa mengubah akun admin atau super_admin"})
		return
	}

	var req UpdateTeacherRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	trimmedNama := strings.TrimSpace(req.NamaLengkap)
	trimmedNIP := strings.TrimSpace(req.NIP)

	updates := map[string]interface{}{
		"nama_lengkap":  trimmedNama,
		"email":         strings.TrimSpace(req.Email),
		"nip":           trimmedNIP,
		"no_hp":         strings.TrimSpace(req.NoHP),
		"jenis_kelamin": req.JenisKelamin,
		"tempat_lahir":  req.TempatLahir,
		"alamat":        req.Alamat,
	}

	// Update role — admin hanya bisa set role non-admin (kepsek, wali_kelas, guru_mapel, siswa, orang_tua);
	// super_admin bisa set semua 7 role.
	if strings.TrimSpace(req.Role) != "" {
		normRole := auth.NormalizeLegacyRole(req.Role)
		if !auth.IsValidRole(normRole) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid role"})
			return
		}
		if (normRole == auth.RoleAdmin || normRole == auth.RoleSuperAdmin) && callerRole != auth.RoleSuperAdmin {
			c.JSON(http.StatusForbidden, gin.H{"error": "admin sekolah tidak dapat menaikkan role menjadi admin atau super_admin"})
			return
		}
		updates["role"] = normRole
	}

	// Parse tanggal_lahir
	if req.TanggalLahir != "" {
		t, err := time.Parse("2006-01-02", req.TanggalLahir)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "tanggal_lahir harus format YYYY-MM-DD"})
			return
		}
		updates["tanggal_lahir"] = t
	}

	// Reset password oleh admin (tidak perlu password lama)
	if req.NewPassword != "" {
		if len(req.NewPassword) < 6 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "new_password minimal 6 karakter"})
			return
		}
		hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal hash password"})
			return
		}
		updates["password"] = string(hashed)
	}

	syncedPrincipalName := firstNonEmpty(trimmedNama, teacher.Username)
	syncedPrincipalNIP := trimmedNIP

	passwordReset := req.NewPassword != ""
	newRole, roleUpdated := updates["role"].(string)
	roleChanged := roleUpdated && newRole != teacher.Role

	if err := r.DB.Transaction(func(tx database.Database) error {
		if res := updateModelWhere(tx, &models.User{}, "id = ?", []interface{}{teacher.ID}, updates); res != nil && res.Error != nil {
			return res.Error
		}
		if teacher.SchoolID != nil && strings.TrimSpace(*teacher.SchoolID) != "" {
			if err := syncSchoolPrincipalIdentity(tx, *teacher.SchoolID, teacher.ID, syncedPrincipalName, syncedPrincipalNIP); err != nil {
				return err
			}
		}
		now := refreshNow().UTC()
		if passwordReset {
			if _, err := revokeUserRefreshTokens(tx, teacher.ID, teacher.SchoolID, models.RefreshRevokeAdminReset, now); err != nil {
				return err
			}
			if err := writeAuditLogChecked(tx, c, models.AuditLog{
				SchoolID:   teacher.SchoolID,
				Action:     "admin_password_reset",
				EntityType: "user",
				EntityID:   teacher.ID,
				AfterJSON: auditJSON(map[string]any{
					"user_id":                teacher.ID,
					"username":               teacher.Username,
					"revoked_refresh_tokens": true,
				}),
			}); err != nil {
				return err
			}
		}
		if roleChanged {
			if !passwordReset {
				if _, err := revokeUserRefreshTokens(tx, teacher.ID, teacher.SchoolID, models.RefreshRevokeRoleChanged, now); err != nil {
					return err
				}
			}
			if err := writeAuditLogChecked(tx, c, models.AuditLog{
				SchoolID:   teacher.SchoolID,
				Action:     "role_changed",
				EntityType: "user",
				EntityID:   teacher.ID,
				BeforeJSON: auditJSON(map[string]any{"role": teacher.Role}),
				AfterJSON: auditJSON(map[string]any{
					"role":                   newRole,
					"revoked_refresh_tokens": true,
				}),
			}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("gagal update guru: %v", err)})
		return
	}

	// Reload segar dari DB
	r.DB.Preload("School", selectSchoolSummary).Where("id = ?", teacherID).First(&teacher)
	teacher.Password = ""
	c.JSON(http.StatusOK, gin.H{"data": teacher, "message": "berhasil diupdate"})
}

// DeleteTeacher — hapus akun guru (scoped ke sekolah untuk admin)
func (r *userRepository) DeleteTeacher(c *gin.Context) {
	schoolID, callerRole, ok := requireTenant(c)
	if !ok {
		return
	}

	teacherID := c.Param("id")
	query := r.DB.Where("id = ?", teacherID)
	if callerRole != "super_admin" && schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}

	var teacher models.User
	if err := query.First(&teacher).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
		return
	}
	if teacher.Role == "super_admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak bisa menghapus akun super_admin"})
		return
	}
	// Admin tidak boleh menghapus sesama admin — hanya super_admin yang bisa
	if teacher.Role == "admin" && callerRole != "super_admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "hanya super_admin yang bisa menghapus akun admin"})
		return
	}

	// Tolak penghapusan jika guru sedang ditunjuk sebagai Kepala Sekolah
	var refSchool models.School
	refErr := r.DB.Where("principal_user_id = ?", teacher.ID).First(&refSchool).Error()
	if refErr == nil {
		c.JSON(http.StatusConflict, gin.H{"error": "Guru sedang ditunjuk sebagai Kepala Sekolah. Pilih Kepala Sekolah lain di Profil Sekolah terlebih dahulu."})
		return
	}
	if !errors.Is(refErr, gorm.ErrRecordNotFound) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal memeriksa keterkaitan kepala sekolah"})
		return
	}

	now := refreshNow().UTC()
	if err := r.DB.Transaction(func(tx database.Database) error {
		if _, err := revokeUserRefreshTokens(tx, teacher.ID, teacher.SchoolID, models.RefreshRevokeUserDeleted, now); err != nil {
			return err
		}

		classWhere := "homeroom_teacher_id = ?"
		classArgs := []interface{}{teacher.ID}
		bookWhere := "teacher_id = ?"
		bookArgs := []interface{}{teacher.ID}
		if teacher.SchoolID != nil && strings.TrimSpace(*teacher.SchoolID) != "" {
			sid := strings.TrimSpace(*teacher.SchoolID)
			classWhere = "homeroom_teacher_id = ? AND school_id = ?"
			classArgs = append(classArgs, sid)
			bookWhere = "teacher_id = ? AND school_id = ?"
			bookArgs = append(bookArgs, sid)
		}
		if res := updateModelWhere(tx, &models.Class{}, classWhere, classArgs, map[string]interface{}{"homeroom_teacher_id": nil}); res != nil && res.Error != nil {
			return res.Error
		}
		if res := updateModelWhere(tx, &models.Book{}, bookWhere, bookArgs, map[string]interface{}{"teacher_id": nil}); res != nil && res.Error != nil {
			return res.Error
		}

		if err := writeAuditLogChecked(tx, c, models.AuditLog{
			SchoolID:   teacher.SchoolID,
			Action:     "user_deleted",
			EntityType: "user",
			EntityID:   teacher.ID,
			BeforeJSON: auditJSON(map[string]any{
				"id":       teacher.ID,
				"username": teacher.Username,
				"role":     teacher.Role,
			}),
		}); err != nil {
			return err
		}
		res := tx.Delete(&teacher)
		if res != nil && res.Error != nil {
			return res.Error
		}
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal menghapus guru"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "guru berhasil dihapus"})
}

func syncSchoolPrincipalIdentity(tx database.Database, schoolID, principalUserID, principalName, principalNIP string) error {
	if strings.TrimSpace(schoolID) == "" || strings.TrimSpace(principalUserID) == "" {
		return nil
	}
	if gdb, ok := tx.(*database.GormDatabase); ok && gdb != nil && gdb.DB != nil {
		return gdb.DB.Exec(
			"UPDATE schools SET principal_name = ?, principal_nip = ?, updated_at = NOW() WHERE principal_user_id = ? AND id = ? AND deleted_at IS NULL",
			principalName, principalNIP, principalUserID, schoolID,
		).Error
	}
	schoolSync := map[string]interface{}{
		"principal_name": principalName,
		"principal_nip":  principalNIP,
		"updated_at":     time.Now(),
	}
	if res := updateModelWhere(tx, &models.School{}, "principal_user_id = ? AND id = ?", []interface{}{principalUserID, schoolID}, schoolSync); res != nil && res.Error != nil {
		return res.Error
	}
	return nil
}

// ImpersonateTeacher issues a short-lived access token for a target user so an
// admin can act as that user without knowing or changing their password.
// - super_admin: may impersonate guru/admin in any school (never another super_admin).
// - admin: may impersonate only guru within own school.
// - nested impersonation is rejected; refresh cookie and password are untouched.
func (r *userRepository) ImpersonateTeacher(c *gin.Context) {
	schoolID, callerRole, ok := requireTenant(c)
	if !ok {
		return
	}
	if callerRole != "super_admin" && callerRole != "admin" {
		c.JSON(http.StatusForbidden, gin.H{"error": "forbidden"})
		return
	}
	if imp, exists := c.Get("impersonated_by"); exists {
		if impStr, _ := imp.(string); impStr != "" {
			c.JSON(http.StatusForbidden, gin.H{"error": "tidak bisa impersonate saat sedang dalam sesi impersonate"})
			return
		}
	}
	callerUsername, _ := c.Get("username")
	callerName, _ := callerUsername.(string)
	if callerName == "" {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "missing caller identity"})
		return
	}

	query := r.DB.Where("id = ?", c.Param("id"))
	if callerRole != "super_admin" && schoolID != nil {
		query = query.Where("school_id = ?", *schoolID)
	}
	var teacher models.User
	if err := query.First(&teacher).Error(); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "teacher not found"})
		return
	}

	if teacher.Role == auth.RoleSuperAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "tidak bisa masuk sebagai super_admin"})
		return
	}
	if callerRole != auth.RoleSuperAdmin && teacher.Role == auth.RoleAdmin {
		c.JSON(http.StatusForbidden, gin.H{"error": "admin sekolah tidak dapat masuk sebagai akun admin"})
		return
	}

	accessToken, err := auth.GenerateImpersonatedAccessTokenWithUserID(teacher.ID, teacher.Username, teacher.Role, teacher.SchoolID, callerName)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal membuat token"})
		return
	}

	if err := writeAuditLogChecked(r.DB, c, models.AuditLog{
		SchoolID:   teacher.SchoolID,
		Action:     "user_impersonated",
		EntityType: "user",
		EntityID:   teacher.ID,
		AfterJSON: auditJSON(map[string]any{
			"target_user_id":  teacher.ID,
			"target_username": teacher.Username,
			"target_role":     teacher.Role,
			"impersonated_by": callerName,
		}),
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "gagal mencatat audit impersonate"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":           accessToken,
		"access_token":    accessToken,
		"impersonated_by": callerName,
		"expires_in":      int(auth.ImpersonationTTL.Seconds()),
		"user": gin.H{
			"id":           teacher.ID,
			"username":     teacher.Username,
			"nama_lengkap": teacher.NamaLengkap,
			"role":         teacher.Role,
			"school_id":    teacher.SchoolID,
		},
	})
}
