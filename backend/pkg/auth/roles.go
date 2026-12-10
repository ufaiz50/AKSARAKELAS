package auth

import "strings"

const (
	RoleSuperAdmin = "super_admin"
	RoleAdmin      = "admin"
	RoleKepsek     = "kepsek"
	RoleWaliKelas  = "wali_kelas"
	RoleGuruMapel  = "guru_mapel"
	RoleSiswa      = "siswa"
	RoleOrangTua   = "orang_tua"

	// LegacyRoleGuru is kept solely for backward-compatible normalization during migration.
	LegacyRoleGuru = "guru"
)

// AllRoles returns all 7 canonical Aksara Kelas RBAC roles.
func AllRoles() []string {
	return []string{
		RoleSuperAdmin,
		RoleAdmin,
		RoleKepsek,
		RoleWaliKelas,
		RoleGuruMapel,
		RoleSiswa,
		RoleOrangTua,
	}
}

// TeacherRoles returns the educator roles allowed to teach/grade/supervise classes.
func TeacherRoles() []string {
	return []string{
		RoleWaliKelas,
		RoleGuruMapel,
		RoleKepsek,
	}
}

// PrincipalEligibleRoles returns roles eligible to be assigned as school principal.
func PrincipalEligibleRoles() []string {
	return []string{
		RoleKepsek,
		RoleWaliKelas,
		RoleGuruMapel,
		RoleAdmin,
		LegacyRoleGuru,
	}
}

// HomeroomEligibleRoles returns roles eligible to be assigned as homeroom teacher.
func HomeroomEligibleRoles() []string {
	return []string{
		RoleWaliKelas,
		RoleGuruMapel,
		RoleAdmin,
		LegacyRoleGuru,
	}
}

// NormalizeLegacyRole maps trimmed/lowercased legacy role names to canonical Aksara Kelas roles.
func NormalizeLegacyRole(role string) string {
	r := strings.ToLower(strings.TrimSpace(role))
	if r == LegacyRoleGuru {
		return RoleGuruMapel
	}
	return r
}

// IsValidRole returns true if role is one of the 7 canonical roles.
func IsValidRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleSuperAdmin, RoleAdmin, RoleKepsek, RoleWaliKelas, RoleGuruMapel, RoleSiswa, RoleOrangTua:
		return true
	default:
		return false
	}
}

// IsAdminLike returns true for super_admin and admin.
func IsAdminLike(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleSuperAdmin, RoleAdmin:
		return true
	default:
		return false
	}
}

// IsTeacherRole returns true for wali_kelas, guru_mapel, or legacy guru.
func IsTeacherRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleWaliKelas, RoleGuruMapel, LegacyRoleGuru:
		return true
	default:
		return false
	}
}

// IsStaffWriteRole returns true for roles permitted to write academic records (admins + teachers).
func IsStaffWriteRole(role string) bool {
	return IsAdminLike(role) || IsTeacherRole(role)
}

// IsSchoolOversightRole returns true for roles with school-wide read visibility.
func IsSchoolOversightRole(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case RoleSuperAdmin, RoleAdmin, RoleKepsek:
		return true
	default:
		return false
	}
}
