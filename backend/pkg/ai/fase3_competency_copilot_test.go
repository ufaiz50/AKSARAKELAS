package ai

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFase3_CompetencyDescription_ScrubsAllPIIBeforeOutboundLLMAndRestoresLocally(t *testing.T) {
	var capturedSystem string
	var capturedUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req openAIChatRequest
		_ = json.Unmarshal(raw, &req)
		if len(req.Messages) >= 2 {
			capturedSystem = req.Messages[0].Content
			capturedUser = req.Messages[1].Content
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[NAMA_SISWA] menunjukkan penguasaan yang sangat baik dalam persamaan linear satu variabel. Namun, [NAMA_SISWA] perlu penguatan dalam bangun ruang sisi datar."}}]}`))
	}))
	defer srv.Close()

	svc := NewCopilotService(CopilotConfig{
		Enabled:  true,
		Provider: "openai",
		APIKey:   "test-key-32",
		Endpoint: srv.URL,
		Model:    "gpt-4o-mini",
	})

	hi := 95.0
	lo := 68.0
	desc, usedAI := svc.GenerateCompetencyDescription(context.Background(), CompetencyDescriptionRequest{
		StudentName:     "Aurelia Kusuma",
		StudentNickname: "Lia",
		NIS:             "26099",
		NISN:            "0088776655",
		ExtraNames:      []string{"Bapak Gunawan Santoso", "Ibu Ratna Dewi"},
		SubjectName:     "Matematika",
		Jenjang:         "SMP",
		Fase:            "D",
		FinalScore:      84.0,
		KKTPThreshold:   75.0,
		HighestTPTitle:  "Persamaan linear satu variabel oleh Lia NIS 26099",
		HighestTPScore:  &hi,
		LowestTPTitle:   "Bangun ruang sisi datar (NISN 0088776655, wali Ibu Ratna Dewi)",
		LowestTPScore:   &lo,
		TeacherNotes:    "Aurelia Kusuma didampingi Bapak Gunawan Santoso di rumah",
	})

	assert.True(t, usedAI)
	assert.Contains(t, capturedSystem, "[NAMA_SISWA]")
	assert.Contains(t, capturedUser, "[NAMA_SISWA]")
	assert.Contains(t, capturedUser, "[NOMOR_ID]")
	for _, leaked := range []string{"Aurelia", "Kusuma", "Lia", "26099", "0088776655", "Gunawan", "Santoso", "Ratna", "Dewi"} {
		assert.NotContains(t, capturedUser, leaked, "outbound LLM prompt must not leak PII token %q", leaked)
	}
	assert.Contains(t, desc, "Aurelia Kusuma")
	assert.NotContains(t, desc, "[NAMA_SISWA]")
}

func TestFase3_CompetencyDescription_FallbackAndClosesBodyOnError(t *testing.T) {
	body := &trackingBody{}
	svc := NewCopilotService(CopilotConfig{
		Enabled:  true,
		Provider: "openai",
		APIKey:   "test-key",
		Endpoint: "http://example.invalid/v1/chat/completions",
		Model:    "gpt-4o-mini",
	})
	svc.HTTPClient = &http.Client{
		Transport: &staticRoundTripper{
			resp: &http.Response{
				StatusCode: http.StatusInternalServerError,
				Body:       body,
			},
		},
	}

	hi := 92.0
	lo := 65.0
	desc, usedAI := svc.GenerateCompetencyDescription(context.Background(), CompetencyDescriptionRequest{
		StudentName:    "Daffa Nugroho",
		SubjectName:    "Fisika",
		Jenjang:        "SMA",
		Fase:           "F",
		FinalScore:     80.0,
		KKTPThreshold:  75.0,
		HighestTPTitle: "menganalisis hukum Newton",
		HighestTPScore: &hi,
		LowestTPTitle:  "menghitung impuls dan momentum",
		LowestTPScore:  &lo,
	})

	assert.False(t, usedAI)
	assert.True(t, body.closed)
	assert.Contains(t, desc, "Daffa Nugroho")
	assert.Contains(t, desc, "menganalisis hukum Newton")
	assert.Contains(t, desc, "menghitung impuls dan momentum")
}
