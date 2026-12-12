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

// CompetencyDescriptionRequest holds inputs for generating an SD-SMP-SMA Kurikulum Merdeka
// subject competency achievement description. All PII fields are scrubbed via ScrubPII before
// any outbound LLM request.
type CompetencyDescriptionRequest struct {
	StudentName     string   `json:"student_name"`
	StudentNickname string   `json:"student_nickname,omitempty"`
	NIS             string   `json:"nis,omitempty"`
	NISN            string   `json:"nisn,omitempty"`
	ExtraNames      []string `json:"extra_names,omitempty"`
	SubjectName     string   `json:"subject_name"`
	Jenjang         string   `json:"jenjang,omitempty"`
	Fase            string   `json:"fase,omitempty"`
	FinalScore      float64  `json:"final_score"`
	KKTPThreshold   float64  `json:"kktp_threshold"`
	HighestTPTitle  string   `json:"highest_tp_title,omitempty"`
	HighestTPScore  *float64 `json:"highest_tp_score,omitempty"`
	LowestTPTitle   string   `json:"lowest_tp_title,omitempty"`
	LowestTPScore   *float64 `json:"lowest_tp_score,omitempty"`
	MasteredTPs     []string `json:"mastered_tps,omitempty"`
	GuidanceTPs     []string `json:"guidance_tps,omitempty"`
	TeacherNotes    string   `json:"teacher_notes,omitempty"`
}

func scoreBandIndonesian(score float64, kktp float64) (band string, kktpStatus string) {
	if kktp <= 0 {
		kktp = 75
	}
	switch {
	case score >= 90:
		band = "Sangat Baik"
	case score >= 80:
		band = "Baik"
	case score >= kktp:
		band = "Cukup Baik (Tuntas KKTP)"
	default:
		band = "Perlu Bimbingan"
	}
	if score >= kktp {
		kktpStatus = "Melampaui/Mencapai KKTP"
	} else {
		kktpStatus = "Belum Mencapai KKTP"
	}
	return band, kktpStatus
}

// ComposeDeterministicCompetencyDescription produces a deterministic Indonesian Kurikulum Merdeka
// achievement description for SD-SMP-SMA Fase A-F without invoking external AI.
func (s *CopilotService) ComposeDeterministicCompetencyDescription(req CompetencyDescriptionRequest) string {
	name := strings.TrimSpace(req.StudentName)
	if name == "" {
		name = "Peserta didik"
	}
	subject := strings.TrimSpace(req.SubjectName)
	if subject == "" {
		subject = "mata pelajaran ini"
	}
	kktp := req.KKTPThreshold
	if kktp <= 0 {
		kktp = 75
	}

	highest := strings.TrimSpace(req.HighestTPTitle)
	lowest := strings.TrimSpace(req.LowestTPTitle)

	masteryPhrase := "menunjukkan penguasaan yang baik"
	if req.FinalScore >= 90 || (req.HighestTPScore != nil && *req.HighestTPScore >= 90) {
		masteryPhrase = "menunjukkan penguasaan yang sangat baik"
	} else if req.FinalScore < kktp && (req.HighestTPScore == nil || *req.HighestTPScore < kktp) {
		masteryPhrase = "mulai menunjukkan pemahaman dasar"
	}

	parts := make([]string, 0, 2)
	if highest != "" {
		parts = append(parts, fmt.Sprintf("%s %s dalam %s.", name, masteryPhrase, strings.TrimRight(highest, ".")))
	} else {
		parts = append(parts, fmt.Sprintf("%s %s pada mata pelajaran %s.", name, masteryPhrase, subject))
	}

	if lowest != "" && !strings.EqualFold(lowest, highest) {
		guidancePhrase := "perlu penguatan lebih lanjut"
		if req.LowestTPScore != nil && *req.LowestTPScore < kktp {
			guidancePhrase = "perlu bimbingan lebih lanjut"
		}
		parts = append(parts, fmt.Sprintf("Namun, %s dalam %s.", guidancePhrase, strings.TrimRight(lowest, ".")))
	} else if highest != "" && req.FinalScore < kktp {
		parts = append(parts, fmt.Sprintf("Perlu bimbingan lebih lanjut untuk memantapkan capaian kompetensi pada %s.", strings.TrimRight(highest, ".")))
	} else if highest != "" {
		parts = append(parts, "Pertahankan konsistensi belajar dan terus kembangkan pemahaman pada materi lanjutan.")
	}

	return strings.Join(parts, " ")
}

// GenerateCompetencyDescription generates an SD-SMP-SMA subject competency achievement description.
// Enforces UU PDP PII de-identification via ScrubPII before any outbound LLM call and restores
// [NAMA_SISWA] locally via RestoreStudentName. Falls back deterministically if AI is disabled or fails.
func (s *CopilotService) GenerateCompetencyDescription(ctx context.Context, req CompetencyDescriptionRequest) (string, bool) {
	if s == nil || !s.Config.Enabled || strings.TrimSpace(s.Config.APIKey) == "" {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	piiCtx := PIIContext{
		StudentName: req.StudentName,
		Nickname:    req.StudentNickname,
		NIS:         req.NIS,
		NISN:        req.NISN,
		ExtraNames:  req.ExtraNames,
	}

	scoreBand, kktpStatus := scoreBandIndonesian(req.FinalScore, req.KKTPThreshold)
	scrubbedSubject := ScrubPII(req.SubjectName, piiCtx)
	scrubbedHighest := ScrubPII(req.HighestTPTitle, piiCtx)
	scrubbedLowest := ScrubPII(req.LowestTPTitle, piiCtx)
	scrubbedMastered := ScrubPIISlice(req.MasteredTPs, piiCtx)
	scrubbedGuidance := ScrubPIISlice(req.GuidanceTPs, piiCtx)
	scrubbedNotes := ScrubPII(req.TeacherNotes, piiCtx)

	userPrompt := BuildCompetencyPrompt(
		scrubbedSubject,
		req.Jenjang,
		req.Fase,
		scoreBand,
		kktpStatus,
		scrubbedHighest,
		scrubbedLowest,
		scrubbedMastered,
		scrubbedGuidance,
		scrubbedNotes,
	)

	bodyPayload := openAIChatRequest{
		Model: s.Config.Model,
		Messages: []openAIChatMessage{
			{Role: "system", Content: KurmerFormalCompetencyPrompt},
			{Role: "user", Content: userPrompt},
		},
		Temperature: 0.4,
		MaxTokens:   300,
	}

	jsonBytes, err := json.Marshal(bodyPayload)
	if err != nil {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, s.Config.Endpoint, bytes.NewBuffer(jsonBytes))
	if err != nil {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+s.Config.APIKey)

	resp, err := s.HTTPClient.Do(httpReq)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil || resp == nil || resp.StatusCode != http.StatusOK {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	var chatResp openAIChatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil || len(chatResp.Choices) == 0 {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	rawGenerated := strings.TrimSpace(chatResp.Choices[0].Message.Content)
	if rawGenerated == "" {
		return s.ComposeDeterministicCompetencyDescription(req), false
	}

	finalDesc := s.RestoreStudentName(rawGenerated, req.StudentName)
	return finalDesc, true
}
