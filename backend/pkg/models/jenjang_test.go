package models

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGradeLevelToFase(t *testing.T) {
	validCases := []struct {
		jenjang string
		level   int
		want    string
	}{
		{"SD", 1, "A"},
		{"SD", 2, "A"},
		{"SD", 3, "B"},
		{"SD", 4, "B"},
		{"SD", 5, "C"},
		{"SD", 6, "C"},
		{"SMP", 7, "D"},
		{"SMP", 8, "D"},
		{"SMP", 9, "D"},
		{"SMA", 10, "E"},
		{"SMA", 11, "F"},
		{"SMA", 12, "F"},
		{"sd", 2, "A"},
		{"", 1, "A"},
		{"", 8, "D"},
		{"", 12, "F"},
	}

	for _, tc := range validCases {
		got, err := GradeLevelToFase(tc.jenjang, tc.level)
		assert.NoError(t, err, "jenjang=%q level=%d", tc.jenjang, tc.level)
		assert.Equal(t, tc.want, got, "jenjang=%q level=%d", tc.jenjang, tc.level)
	}

	invalidCases := []struct {
		jenjang string
		level   int
	}{
		{"SD", 0},
		{"SD", 7},
		{"SD", 10},
		{"SMP", 6},
		{"SMP", 10},
		{"SMA", 9},
		{"SMA", 13},
		{"PAUD", 1},
		{"TK", 2},
		{"", 0},
		{"", 13},
	}

	for _, tc := range invalidCases {
		_, err := GradeLevelToFase(tc.jenjang, tc.level)
		assert.Error(t, err, "expected error for jenjang=%q level=%d", tc.jenjang, tc.level)
	}
}

func TestSupportedGradeLevelsAndFases(t *testing.T) {
	assert.Equal(t, []int{1, 2, 3, 4, 5, 6}, SupportedGradeLevels("SD"))
	assert.Equal(t, []int{7, 8, 9}, SupportedGradeLevels("SMP"))
	assert.Equal(t, []int{10, 11, 12}, SupportedGradeLevels("SMA"))
	assert.Empty(t, SupportedGradeLevels("PAUD"))

	assert.Equal(t, []string{"A", "B", "C"}, SupportedFases("SD"))
	assert.Equal(t, []string{"D"}, SupportedFases("SMP"))
	assert.Equal(t, []string{"E", "F"}, SupportedFases("SMA"))
	assert.Empty(t, SupportedFases(""))

	assert.Equal(t, "A", NormalizeFase("fase a"))
	assert.Equal(t, "D", NormalizeFase("FASE_D"))
	assert.Equal(t, "pondasi", NormalizeFase("pondasi"))

	assert.True(t, IsValidSubjectGroup("wajib"))
	assert.True(t, IsValidSubjectGroup("pilihan"))
	assert.True(t, IsValidSubjectGroup("muatan_lokal"))
	assert.True(t, IsValidSubjectGroup("kokurikuler"))
	assert.True(t, IsValidSubjectGroup("ekstrakurikuler"))
	assert.True(t, IsValidSubjectGroup("legacy"))
	assert.False(t, IsValidSubjectGroup("unknown"))
}
