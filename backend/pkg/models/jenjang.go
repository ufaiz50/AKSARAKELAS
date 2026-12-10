package models

import (
	"fmt"
	"strings"
)

const (
	JenjangSD  = "SD"
	JenjangSMP = "SMP"
	JenjangSMA = "SMA"

	SubjectGroupWajib           = "wajib"
	SubjectGroupPilihan         = "pilihan"
	SubjectGroupMuatanLokal     = "muatan_lokal"
	SubjectGroupKokurikuler     = "kokurikuler"
	SubjectGroupEkstrakurikuler = "ekstrakurikuler"
	SubjectGroupLegacy          = "legacy"
)

// NormalizeJenjang uppercases and trims a jenjang string.
func NormalizeJenjang(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// IsValidJenjang checks whether raw is one of SD, SMP, SMA.
func IsValidJenjang(raw string) bool {
	switch NormalizeJenjang(raw) {
	case JenjangSD, JenjangSMP, JenjangSMA:
		return true
	default:
		return false
	}
}

// InferJenjangFromUnitType extracts SD/SMP/SMA from unit_type when applicable.
func InferJenjangFromUnitType(unitType string) *string {
	norm := NormalizeJenjang(unitType)
	if IsValidJenjang(norm) {
		return &norm
	}
	return nil
}

// SupportedGradeLevels returns allowed numeric grade levels for a jenjang.
func SupportedGradeLevels(jenjang string) []int {
	switch NormalizeJenjang(jenjang) {
	case JenjangSD:
		return []int{1, 2, 3, 4, 5, 6}
	case JenjangSMP:
		return []int{7, 8, 9}
	case JenjangSMA:
		return []int{10, 11, 12}
	default:
		return []int{}
	}
}

// SupportedFases returns allowed Kurikulum Merdeka Fase codes for a jenjang.
func SupportedFases(jenjang string) []string {
	switch NormalizeJenjang(jenjang) {
	case JenjangSD:
		return []string{"A", "B", "C"}
	case JenjangSMP:
		return []string{"D"}
	case JenjangSMA:
		return []string{"E", "F"}
	default:
		return []string{}
	}
}

// IsValidFase returns true for Kurikulum Merdeka Fase A..F.
func IsValidFase(fase string) bool {
	switch strings.ToUpper(strings.TrimSpace(fase)) {
	case "A", "B", "C", "D", "E", "F":
		return true
	default:
		return false
	}
}

// NormalizeFase normalizes inputs like "a", "Fase A", "FASE_B" to "A".."F" when applicable.
func NormalizeFase(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	upper := strings.ToUpper(s)
	upper = strings.TrimPrefix(upper, "FASE ")
	upper = strings.TrimPrefix(upper, "FASE_")
	upper = strings.TrimSpace(upper)
	if IsValidFase(upper) {
		return upper
	}
	return s
}

// GradeLevelToFase deterministically maps (jenjang, gradeLevel) to Kurikulum Merdeka Fase A-F.
// When jenjang is provided (SD/SMP/SMA), mismatched grade levels return an error.
// When jenjang is empty, gradeLevel 1..12 is mapped across SD/SMP/SMA ranges.
func GradeLevelToFase(jenjang string, gradeLevel int) (string, error) {
	if gradeLevel < 1 || gradeLevel > 12 {
		return "", fmt.Errorf("grade_level %d is out of range (must be 1..12)", gradeLevel)
	}
	normJenjang := NormalizeJenjang(jenjang)
	if normJenjang != "" && !IsValidJenjang(normJenjang) {
		return "", fmt.Errorf("invalid jenjang %q (must be SD, SMP, or SMA)", jenjang)
	}

	switch normJenjang {
	case JenjangSD:
		if gradeLevel < 1 || gradeLevel > 6 {
			return "", fmt.Errorf("grade_level %d is not valid for jenjang SD (allowed: 1..6)", gradeLevel)
		}
	case JenjangSMP:
		if gradeLevel < 7 || gradeLevel > 9 {
			return "", fmt.Errorf("grade_level %d is not valid for jenjang SMP (allowed: 7..9)", gradeLevel)
		}
	case JenjangSMA:
		if gradeLevel < 10 || gradeLevel > 12 {
			return "", fmt.Errorf("grade_level %d is not valid for jenjang SMA (allowed: 10..12)", gradeLevel)
		}
	}

	switch {
	case gradeLevel <= 2:
		return "A", nil
	case gradeLevel <= 4:
		return "B", nil
	case gradeLevel <= 6:
		return "C", nil
	case gradeLevel <= 9:
		return "D", nil
	case gradeLevel == 10:
		return "E", nil
	default:
		return "F", nil
	}
}

// IsValidSubjectGroup validates Kurikulum Merdeka subject groups.
func IsValidSubjectGroup(group string) bool {
	switch strings.ToLower(strings.TrimSpace(group)) {
	case SubjectGroupWajib,
		SubjectGroupPilihan,
		SubjectGroupMuatanLokal,
		SubjectGroupKokurikuler,
		SubjectGroupEkstrakurikuler,
		SubjectGroupLegacy:
		return true
	default:
		return false
	}
}
