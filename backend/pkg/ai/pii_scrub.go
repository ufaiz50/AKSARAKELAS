package ai

import (
	"regexp"
	"sort"
	"strings"
)

// PIIContext holds known student identifiers to be scrubbed before sending text to an external LLM.
type PIIContext struct {
	StudentName string
	Nickname    string
	NIS         string
	NISN        string
	ExtraNames  []string
}

var (
	reEmail       = regexp.MustCompile(`(?i)\b[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}\b`)
	reIndoPhone   = regexp.MustCompile(`(?:\+?62[\s\-]?|0)8[1-9](?:[\s\-]?\d){6,11}\b`)
	reNumericID10 = regexp.MustCompile(`\b\d{10,16}\b`)
)

// ScrubPII redacts personally identifiable information (UU PDP) from text before
// passing it to external AI providers:
//   - Student full name, nickname, and name tokens -> [NAMA_SISWA]
//   - Explicit NIS / NISN -> [NOMOR_ID]
//   - Email addresses -> [EMAIL]
//   - Indonesian mobile phone numbers -> [NO_HP]
//   - Standalone 10-16 digit numeric identifiers (NIK/NISN/etc.) -> [NOMOR_ID]
func ScrubPII(text string, ctx PIIContext) string {
	if strings.TrimSpace(text) == "" {
		return text
	}
	out := text

	// 1. Scrub emails first so name tokens inside emails don't produce malformed placeholders.
	out = reEmail.ReplaceAllString(out, "[EMAIL]")

	// 2. Scrub explicit NIS and NISN values (longest first).
	idCandidates := make([]string, 0, 2)
	if nisn := strings.TrimSpace(ctx.NISN); len(nisn) >= 4 {
		idCandidates = append(idCandidates, nisn)
	}
	if nis := strings.TrimSpace(ctx.NIS); len(nis) >= 4 {
		idCandidates = append(idCandidates, nis)
	}
	sort.Slice(idCandidates, func(i, j int) bool { return len(idCandidates[i]) > len(idCandidates[j]) })
	for _, cand := range idCandidates {
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(cand) + `\b`)
		out = re.ReplaceAllString(out, "[NOMOR_ID]")
	}

	// 3. Scrub Indonesian mobile phone numbers before generic numeric ID scrub.
	out = reIndoPhone.ReplaceAllString(out, "[NO_HP]")

	// 4. Scrub any remaining 10-16 digit numbers (NIK, NISN, account/ID numbers).
	out = reNumericID10.ReplaceAllString(out, "[NOMOR_ID]")

	// 5. Scrub student full name, nickname, extra names, and individual significant tokens (>= 3 runes).
	nameSet := map[string]struct{}{}
	addName := func(s string) {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return
		}
		nameSet[trimmed] = struct{}{}
		for _, tok := range strings.Fields(trimmed) {
			cleanTok := strings.Trim(tok, ".,;:!?\"'()[]{}")
			if len([]rune(cleanTok)) >= 3 {
				nameSet[cleanTok] = struct{}{}
			}
		}
	}
	addName(ctx.StudentName)
	addName(ctx.Nickname)
	for _, extra := range ctx.ExtraNames {
		addName(extra)
	}

	names := make([]string, 0, len(nameSet))
	for n := range nameSet {
		names = append(names, n)
	}
	// Replace longest phrases first (full name before single tokens).
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, name := range names {
		re := regexp.MustCompile(`(?i)\b` + regexp.QuoteMeta(name) + `\b`)
		out = re.ReplaceAllString(out, "[NAMA_SISWA]")
	}

	// Collapse adjacent duplicate [NAMA_SISWA] placeholders (e.g. "[NAMA_SISWA] [NAMA_SISWA]").
	reDup := regexp.MustCompile(`\[NAMA_SISWA\](\s+\[NAMA_SISWA\])+`)
	out = reDup.ReplaceAllString(out, "[NAMA_SISWA]")

	return out
}

// ScrubPIISlice applies ScrubPII to each element of items and returns a new slice.
func ScrubPIISlice(items []string, ctx PIIContext) []string {
	if len(items) == 0 {
		return items
	}
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = ScrubPII(it, ctx)
	}
	return out
}
