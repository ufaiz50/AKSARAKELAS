package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type CopilotConfig struct {
	Enabled     bool
	Provider    string // "openai", "gemini", "ollama", "custom"
	APIKey      string
	Endpoint    string // e.g., "https://api.openai.com/v1/chat/completions" or Ollama endpoint
	Model       string // e.g., "gpt-4o-mini", "llama3.2"
	TimeoutSecs int
}

type CopilotService struct {
	Config     CopilotConfig
	HTTPClient *http.Client
}

func LoadConfigFromEnv() CopilotConfig {
	enabled := strings.ToLower(os.Getenv("AI_ENABLED")) == "true" || strings.ToLower(os.Getenv("AI_ENABLED")) == "1"
	endpoint := os.Getenv("AI_API_ENDPOINT")
	if endpoint == "" {
		endpoint = "https://api.openai.com/v1/chat/completions"
	}
	model := os.Getenv("AI_MODEL")
	if model == "" {
		model = "gpt-4o-mini"
	}
	provider := os.Getenv("AI_PROVIDER")
	if provider == "" {
		provider = "openai"
	}

	return CopilotConfig{
		Enabled:     enabled,
		Provider:    provider,
		APIKey:      os.Getenv("AI_API_KEY"),
		Endpoint:    endpoint,
		Model:       model,
		TimeoutSecs: 15,
	}
}

func NewCopilotService(cfg CopilotConfig) *CopilotService {
	if cfg.TimeoutSecs <= 0 {
		cfg.TimeoutSecs = 15
	}
	return &CopilotService{
		Config: cfg,
		HTTPClient: &http.Client{
			Timeout: time.Duration(cfg.TimeoutSecs) * time.Second,
		},
	}
}

type NarrativeRequest struct {
	StudentName     string   `json:"student_name"`
	StudentNickname string   `json:"student_nickname,omitempty"`
	NIS             string   `json:"nis,omitempty"`
	NISN            string   `json:"nisn,omitempty"`
	ExtraNames      []string `json:"extra_names,omitempty"`
	Element         string   `json:"element"`
	Achieved        []string `json:"achieved"`
	Developing      []string `json:"developing"`
	TeacherNotes    string   `json:"teacher_notes,omitempty"`
	Tone            string   `json:"tone,omitempty"`
}

type openAIChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIChatRequest struct {
	Model       string              `json:"model"`
	Messages    []openAIChatMessage `json:"messages"`
	Temperature float32             `json:"temperature"`
	MaxTokens   int                 `json:"max_tokens"`
}

type openAIChatResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// GenerateNarrative generates a pedagogical kindergarten narrative.
// If AI is disabled or fails, it falls back seamlessly to deterministic generation.
func (s *CopilotService) GenerateNarrative(ctx context.Context, req NarrativeRequest) (string, bool) {
	// If AI is not enabled or no API key, immediately use deterministic fallback
	if !s.Config.Enabled || s.Config.APIKey == "" {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	piiCtx := PIIContext{
		StudentName: req.StudentName,
		Nickname:    req.StudentNickname,
		NIS:         req.NIS,
		NISN:        req.NISN,
		ExtraNames:  req.ExtraNames,
	}
	scrubbedElement := ScrubPII(req.Element, piiCtx)
	scrubbedAchieved := ScrubPIISlice(req.Achieved, piiCtx)
	scrubbedDeveloping := ScrubPIISlice(req.Developing, piiCtx)
	scrubbedNotes := ScrubPII(req.TeacherNotes, piiCtx)

	userPrompt := BuildPrompt(scrubbedElement, scrubbedAchieved, scrubbedDeveloping, scrubbedNotes, req.Tone)

	bodyPayload := openAIChatRequest{
		Model: s.Config.Model,
		Messages: []openAIChatMessage{
			{Role: "system", Content: KurmerPAUDSystemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.6,
		MaxTokens:   400,
	}

	jsonBytes, err := json.Marshal(bodyPayload)
	if err != nil {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Config.Endpoint, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+s.Config.APIKey)

	resp, err := s.HTTPClient.Do(httpReq)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	var chatResp openAIChatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil || len(chatResp.Choices) == 0 {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	rawGenerated := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	if rawGenerated == "" {
		return s.ComposeDeterministic(req.StudentName, req.Element, req.Achieved, req.Developing, req.TeacherNotes), false
	}

	// Restore real child name from placeholder (Privacy & Pseudonymization)
	finalNarrative := s.RestoreStudentName(rawGenerated, req.StudentName)

	return finalNarrative, true
}

// RestoreStudentName replaces the privacy placeholders with the child's actual name.
func (s *CopilotService) RestoreStudentName(text, studentName string) string {
	cleaned := text
	// Remove outer quotes if returned by model
	if strings.HasPrefix(cleaned, "\"") && strings.HasSuffix(cleaned, "\"") && len(cleaned) > 2 {
		cleaned = cleaned[1 : len(cleaned)-1]
	}
	cleaned = strings.ReplaceAll(cleaned, "[NAMA_ANANDA]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "[Nama Ananda]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "[nama ananda]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "[NAMA_SISWA]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "[Nama Siswa]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "[nama siswa]", studentName)
	cleaned = strings.ReplaceAll(cleaned, "Ananda Ananda", "Ananda") // avoid accidental double prefix
	return strings.TrimSpace(cleaned)
}

// JoinNarrativeItems formats strings into a natural Indonesian list ("a, b, dan c").
func JoinNarrativeItems(items []string) string {
	if len(items) == 0 {
		return ""
	}
	if len(items) == 1 {
		return items[0]
	}
	return strings.Join(items[:len(items)-1], ", ") + ", dan " + items[len(items)-1]
}

// ComposeDeterministic provides rule-based fallback when AI is not invoked.
func (s *CopilotService) ComposeDeterministic(studentName, element string, achieved, developing []string, teacherNotes string) string {
	const maxItems = 3
	a := achieved
	if len(a) > maxItems {
		a = a[:maxItems]
	}
	d := developing
	if len(d) > maxItems {
		d = d[:maxItems]
	}

	parts := []string{fmt.Sprintf("Pada elemen %s, Ananda %s", element, studentName)}
	if len(a) > 0 {
		parts[0] += " telah menunjukkan perkembangan yang sangat baik dalam " + JoinNarrativeItems(a) + "."
	} else {
		parts[0] += " sedang bertumbuh sesuai tahapan perkembangannya dengan antusias."
	}

	if len(d) > 0 {
		parts = append(parts, "Untuk aspek yang sedang berkembang, Ananda akan terus didampingi dan diberikan stimulasi dalam "+JoinNarrativeItems(d)+".")
	}

	if strings.TrimSpace(teacherNotes) != "" {
		parts = append(parts, fmt.Sprintf("Guru mencatat bahwa %s.", strings.Trim(strings.TrimSpace(teacherNotes), ".")))
	}

	return strings.Join(parts, " ")
}
