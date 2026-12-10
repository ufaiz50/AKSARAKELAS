package ai

import (
	"context"
	"strings"
	"testing"
)

func TestDeterministicComposition(t *testing.T) {
	svc := NewCopilotService(CopilotConfig{Enabled: false})

	t.Run("Standard elements without teacher notes", func(t *testing.T) {
		narrative := svc.ComposeDeterministic(
			"Alya",
			"Jati Diri",
			[]string{"mengenali emosi", "menjaga kebersihan"},
			[]string{"menyampaikan kebutuhan secara asertif"},
			"",
		)

		if !strings.Contains(narrative, "Alya") {
			t.Errorf("expected narrative to contain student name 'Alya', got: %s", narrative)
		}
		if !strings.Contains(narrative, "Jati Diri") {
			t.Errorf("expected narrative to contain element name, got: %s", narrative)
		}
		if !strings.Contains(narrative, "mengenali emosi") {
			t.Errorf("expected narrative to contain achieved item, got: %s", narrative)
		}
		if !strings.Contains(narrative, "menyampaikan kebutuhan secara asertif") {
			t.Errorf("expected narrative to contain developing item, got: %s", narrative)
		}
	})

	t.Run("Includes teacher anecdotal notes", func(t *testing.T) {
		notes := "Ananda sangat ceria saat kegiatan bermain peran dokter-dokteran"
		narrative := svc.ComposeDeterministic(
			"Kenzi",
			"Nilai Agama dan Budi Pekerti",
			[]string{"membaca doa sebelum makan"},
			nil,
			notes,
		)

		if !strings.Contains(narrative, notes) {
			t.Errorf("expected narrative to include teacher notes, got: %s", narrative)
		}
	})
}

func TestRestoreStudentName(t *testing.T) {
	svc := NewCopilotService(CopilotConfig{})

	tests := []struct {
		input       string
		studentName string
		expected    string
	}{
		{
			input:       "\"Ananda [NAMA_ANANDA] sangat aktif dan mandiri.\"",
			studentName: "Fathir",
			expected:    "Ananda Fathir sangat aktif dan mandiri.",
		},
		{
			input:       "Di kelas, [Nama Ananda] suka berbagi mainan bersama kawan.",
			studentName: "Siti",
			expected:    "Di kelas, Siti suka berbagi mainan bersama kawan.",
		},
		{
			input:       "Ananda [nama ananda] menunjukkan antusiasme yang tinggi.",
			studentName: "Budi",
			expected:    "Ananda Budi menunjukkan antusiasme yang tinggi.",
		},
	}

	for _, tc := range tests {
		got := svc.RestoreStudentName(tc.input, tc.studentName)
		if got != tc.expected {
			t.Errorf("RestoreStudentName(%q, %q) = %q; want %q", tc.input, tc.studentName, got, tc.expected)
		}
	}
}

func TestFallbackWhenAIDisabled(t *testing.T) {
	svc := NewCopilotService(CopilotConfig{Enabled: false})

	narrative, usedAI := svc.GenerateNarrative(context.Background(), NarrativeRequest{
		StudentName: "Mikha",
		Element:     "Dasar-dasar Literasi, Matematika, Sains, Teknologi, Rekayasa, dan Seni",
		Achieved:    []string{"mengenal pola warna", "menyusun balok"},
		Developing:  []string{"memegang pensil dengan benar"},
	})

	if usedAI {
		t.Errorf("expected usedAI=false when AI is disabled")
	}
	if !strings.Contains(narrative, "Mikha") {
		t.Errorf("expected fallback narrative to contain child name 'Mikha'")
	}
}

func TestBuildPromptGuidelines(t *testing.T) {
	prompt := BuildPrompt(
		"Nilai Agama dan Budi Pekerti",
		[]string{"terbiasa mengucapkan salam"},
		[]string{"merapikan alat salat"},
		"Rajin wudhu bersama teman",
		"warm_encouraging",
	)

	if !strings.Contains(prompt, "Nilai Agama dan Budi Pekerti") {
		t.Errorf("expected prompt to contain element title")
	}
	if !strings.Contains(prompt, "terbiasa mengucapkan salam") {
		t.Errorf("expected prompt to contain achieved list")
	}
	if !strings.Contains(prompt, "merapikan alat salat") {
		t.Errorf("expected prompt to contain developing list")
	}
	if !strings.Contains(prompt, "Rajin wudhu bersama teman") {
		t.Errorf("expected prompt to contain teacher notes")
	}
}
