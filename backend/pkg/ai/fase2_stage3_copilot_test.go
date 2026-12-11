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

func TestFase2_SEC06_CopilotScrubsElementNicknameNISNISNAndFamilyNames(t *testing.T) {
	var capturedPrompt string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req openAIChatRequest
		_ = json.Unmarshal(raw, &req)
		if len(req.Messages) >= 2 {
			capturedPrompt = req.Messages[1].Content
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[NAMA_SISWA] berkembang sangat baik."}}]}`))
	}))
	defer srv.Close()

	svc := NewCopilotService(CopilotConfig{
		Enabled:  true,
		Provider: "openai",
		APIKey:   "test-key",
		Endpoint: srv.URL,
		Model:    "gpt-4o-mini",
	})

	out, usedAI := svc.GenerateNarrative(context.Background(), NarrativeRequest{
		StudentName:     "Raka Pratama",
		StudentNickname: "Kaka",
		NIS:             "2026001",
		NISN:            "0098765432",
		ExtraNames:      []string{"Bapak Hendra Wijaya", "Ibu Sari Lestari", "Paman Joko"},
		Element:         "Proyek Mandiri Kaka 2026001 bersama Hendra",
		Achieved:        []string{"Kaka dengan NISN 0098765432 mampu berhitung cepat"},
		Developing:      []string{"Ibu Sari Lestari mendampingi di rumah"},
		TeacherNotes:    "Paman Joko dan Bapak Hendra Wijaya hadir saat konseling",
	})

	assert.True(t, usedAI)
	assert.Contains(t, out, "Raka Pratama")
	assert.NotContains(t, capturedPrompt, "Raka")
	assert.NotContains(t, capturedPrompt, "Kaka")
	assert.NotContains(t, capturedPrompt, "2026001")
	assert.NotContains(t, capturedPrompt, "0098765432")
	assert.NotContains(t, capturedPrompt, "Hendra")
	assert.NotContains(t, capturedPrompt, "Wijaya")
	assert.NotContains(t, capturedPrompt, "Lestari")
	assert.NotContains(t, capturedPrompt, "Joko")
	assert.Contains(t, capturedPrompt, "[NAMA_SISWA]")
	assert.Contains(t, capturedPrompt, "[NOMOR_ID]")
}

type trackingBody struct {
	closed bool
}

func (b *trackingBody) Read(_ []byte) (int, error) { return 0, io.EOF }
func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

type staticRoundTripper struct {
	resp *http.Response
	err  error
}

func (rt *staticRoundTripper) RoundTrip(_ *http.Request) (*http.Response, error) {
	return rt.resp, rt.err
}

func TestFase2_SEC06_CopilotClosesResponseBodyOnNon200Status(t *testing.T) {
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
				StatusCode: http.StatusTooManyRequests,
				Body:       body,
			},
		},
	}

	out, usedAI := svc.GenerateNarrative(context.Background(), NarrativeRequest{
		StudentName: "Alya",
		Element:     "Matematika",
		Achieved:    []string{"berhitung"},
	})
	assert.False(t, usedAI)
	assert.Contains(t, out, "Alya")
	assert.True(t, body.closed, "resp.Body MUST be closed even when HTTP status != 200")
}
