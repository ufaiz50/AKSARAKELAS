package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestScrubPII_RedactsStudentNamesPhonesEmailsAndNumericIDs(t *testing.T) {
	ctx := PIIContext{
		StudentName: "Budi Santoso",
		Nickname:    "Udin",
		NIS:         "240105",
		NISN:        "0098765432",
	}

	raw := "Budi Santoso (panggilan Udin, NIS 240105, NISN 0098765432, NIK 3201012008010001) aktif berdiskusi. Orang tua dapat dihubungi di 0812-3456-7890 atau +62 813 9876 5432 serta email budi.ortu@example.sch.id."
	scrubbed := ScrubPII(raw, ctx)

	assert.NotContains(t, scrubbed, "Budi")
	assert.NotContains(t, scrubbed, "Santoso")
	assert.NotContains(t, scrubbed, "Udin")
	assert.NotContains(t, scrubbed, "240105")
	assert.NotContains(t, scrubbed, "0098765432")
	assert.NotContains(t, scrubbed, "3201012008010001")
	assert.NotContains(t, scrubbed, "0812-3456-7890")
	assert.NotContains(t, scrubbed, "813 9876 5432")
	assert.NotContains(t, scrubbed, "budi.ortu@example.sch.id")

	assert.Contains(t, scrubbed, "[NAMA_SISWA]")
	assert.Contains(t, scrubbed, "[NO_HP]")
	assert.Contains(t, scrubbed, "[EMAIL]")
	assert.Contains(t, scrubbed, "[NOMOR_ID]")
}

func TestCopilotService_ScrubsPIIBeforeOutboundLLMCallAndRestoresName(t *testing.T) {
	var capturedPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body openAIChatRequest
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		if !assert.Len(t, body.Messages, 2) {
			t.FailNow()
		}
		capturedPrompt = body.Messages[1].Content

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{
				{
					"message": map[string]any{
						"content": "Ananda [NAMA_SISWA] menunjukkan kemajuan luar biasa dalam literasi numerasi.",
					},
				},
			},
		})
	}))
	defer srv.Close()

	svc := NewCopilotService(CopilotConfig{
		Enabled:  true,
		Provider: "openai",
		APIKey:   "test-key",
		Endpoint: srv.URL,
		Model:    "gpt-4o-mini",
	})

	result, usedAI := svc.GenerateNarrative(context.Background(), NarrativeRequest{
		StudentName:     "Siti Rahmawati",
		StudentNickname: "Rara",
		NIS:             "250099",
		NISN:            "0087654321",
		Element:         "Matematika",
		Achieved:        []string{"Siti Rahmawati menguasai pecahan"},
		Developing:      []string{"Rara berlatih soal cerita"},
		TeacherNotes:    "Siti aktif, ibu bisa dihubungi di 081234567890 atau ibu.siti@mail.test (NISN 0087654321)",
	})

	assert.True(t, usedAI)
	assert.NotContains(t, capturedPrompt, "Siti")
	assert.NotContains(t, capturedPrompt, "Rahmawati")
	assert.NotContains(t, capturedPrompt, "Rara")
	assert.NotContains(t, capturedPrompt, "081234567890")
	assert.NotContains(t, capturedPrompt, "ibu.siti@mail.test")
	assert.NotContains(t, capturedPrompt, "0087654321")
	assert.Contains(t, capturedPrompt, "[NAMA_SISWA]")
	assert.Contains(t, capturedPrompt, "[NO_HP]")
	assert.Contains(t, capturedPrompt, "[EMAIL]")
	assert.Contains(t, capturedPrompt, "[NOMOR_ID]")

	// Restores [NAMA_SISWA] cleanly back to student name
	assert.Equal(t, "Ananda Siti Rahmawati menunjukkan kemajuan luar biasa dalam literasi numerasi.", result)
}
