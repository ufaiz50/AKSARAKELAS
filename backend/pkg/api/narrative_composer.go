package api

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"golang-rest-api-template/pkg/models"
)

const fallbackNarrativeText = "(Narasi capaian belum diisi di menu Elemen & Capaian)"

const tierSplitThreshold = 4

var (
	reLeadingIndicatorCode = regexp.MustCompile(`^\s*(?:[A-Za-z]\s*\.?\s*)?\d+(?:\.\d+)+\.?\s*`)
	reTrailingTaxonomyCode = regexp.MustCompile(`\s*\([CAPcap]\d+\)\s*$`)
	reLeadingAnakWord      = regexp.MustCompile(`^(?i)anak\s+`)
	reLeadingNum           = regexp.MustCompile(`^\s*\d+\.\s*`)
)

func narrativeCategorySupported(category string) bool {
	return category == "foundation_element" || category == "graduate_profile"
}

// isNarrativeEligibleRoot reports whether a root curriculum book should be
// treated as a development narrative element rather than a Section II table.
func isNarrativeEligibleRoot(book models.Book, at *models.AssessmentType) bool {
	if isTableReportLayout(at) {
		return false
	}
	if at != nil && strings.EqualFold(strings.TrimSpace(at.ReportLayout), "narrative_evidence") {
		return true
	}
	return narrativeCategorySupported(book.Category)
}

func cleanElementDisplayName(title string) string {
	trimmed := strings.TrimSpace(title)
	trimmed = reLeadingNum.ReplaceAllString(trimmed, "")
	if idx := strings.LastIndex(trimmed, " - "); idx != -1 && idx+3 < len(trimmed) {
		trimmed = strings.TrimSpace(trimmed[idx+3:])
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "elemen:") {
		trimmed = strings.TrimSpace(trimmed[7:])
	} else if strings.HasPrefix(lower, "elemen ") {
		trimmed = strings.TrimSpace(trimmed[7:])
	}
	return trimmed
}

func cleanIndicatorPointText(raw string) string {
	cleaned := strings.TrimSpace(raw)
	cleaned = reLeadingIndicatorCode.ReplaceAllString(cleaned, "")
	cleaned = reTrailingTaxonomyCode.ReplaceAllString(cleaned, "")
	cleaned = reLeadingAnakWord.ReplaceAllString(cleaned, "")
	cleaned = strings.TrimSpace(cleaned)
	cleaned = strings.TrimRight(cleaned, ".;,")
	if len(cleaned) > 0 {
		runes := []rune(cleaned)
		if len(runes) == 1 || (len(runes) > 1 && !(runes[0] >= 'A' && runes[0] <= 'Z' && runes[1] >= 'A' && runes[1] <= 'Z')) {
			runes[0] = []rune(strings.ToLower(string(runes[0])))[0]
			cleaned = string(runes)
		}
	}
	return strings.TrimSpace(cleaned)
}

func joinIndicatorPointsParagraph(points []string) string {
	valid := make([]string, 0, len(points))
	seen := make(map[string]bool, len(points))
	for _, p := range points {
		cp := cleanIndicatorPointText(p)
		if cp == "" {
			continue
		}
		key := strings.ToLower(cp)
		if !seen[key] {
			seen[key] = true
			valid = append(valid, cp)
		}
	}
	if len(valid) == 0 {
		return ""
	}
	if len(valid) == 1 {
		return valid[0]
	}
	if len(valid) == 2 {
		return valid[0] + " serta " + valid[1]
	}
	return strings.Join(valid[:len(valid)-1], ", ") + ", serta " + valid[len(valid)-1]
}

// joinRawIndicatorPoints joins already-cleaned (and optionally annotated)
// indicator phrases with natural Indonesian conjunctions while preserving order.
func joinRawIndicatorPoints(points []string) string {
	valid := make([]string, 0, len(points))
	seen := make(map[string]bool, len(points))
	for _, p := range points {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		key := strings.ToLower(trimmed)
		if !seen[key] {
			seen[key] = true
			valid = append(valid, trimmed)
		}
	}
	if len(valid) == 0 {
		return ""
	}
	if len(valid) == 1 {
		return valid[0]
	}
	if len(valid) == 2 {
		return valid[0] + " serta " + valid[1]
	}
	return strings.Join(valid[:len(valid)-1], ", ") + ", serta " + valid[len(valid)-1]
}

// normalizeNarrativeTier maps a categorical or numeric grade score into a
// canonical tier key and priority (1..5):
//
//	1: BSB / SANGAT BAIK / MAMPU
//	2: BSH / BAIK
//	3: MB / CUKUP
//	4: BB / KURANG / PERLU BIMBINGAN
//	5: OTHER
func normalizeNarrativeTier(rawScore string, at *models.AssessmentType) (string, int) {
	upper := strings.ToUpper(strings.TrimSpace(rawScore))
	switch upper {
	case "BSB", "SANGAT BAIK", "MAMPU":
		return upper, 1
	case "BSH", "BAIK":
		return upper, 2
	case "MB", "CUKUP":
		return upper, 3
	case "BB", "KURANG", "PERLU BIMBINGAN":
		return upper, 4
	}

	if num, ok := parseNarrativeScore(rawScore); ok {
		if at != nil && at.MaxScore != nil {
			minV := 0.0
			if at.MinScore != nil {
				minV = *at.MinScore
			}
			maxV := *at.MaxScore
			if maxV > minV {
				pct := (num - minV) / (maxV - minV)
				if maxV-minV <= 10 {
					switch {
					case pct >= 0.85:
						return "BSB", 1
					case pct >= 0.60:
						return "BSH", 2
					case pct >= 0.30:
						return "MB", 3
					default:
						return "BB", 4
					}
				}
				switch {
				case pct >= 0.85:
					return "BSB", 1
				case pct >= 0.70:
					return "BSH", 2
				case pct >= 0.55:
					return "MB", 3
				default:
					return "BB", 4
				}
			}
		}

		if num >= 1 && num <= 4 {
			switch {
			case num >= 3.5:
				return "BSB", 1
			case num >= 2.5:
				return "BSH", 2
			case num >= 1.5:
				return "MB", 3
			default:
				return "BB", 4
			}
		}
		if num >= 0 && num <= 100 {
			switch {
			case num >= 85:
				return "BSB", 1
			case num >= 70:
				return "BSH", 2
			case num >= 55:
				return "MB", 3
			default:
				return "BB", 4
			}
		}
	}

	return "OTHER", 5
}

func scoreTierPriority(scoreKey string) int {
	_, p := normalizeNarrativeTier(scoreKey, nil)
	return p
}

// scoreLabelPhrase returns the natural-language rendering of an assessment
// score for indicator phrases.
func scoreLabelPhrase(scoreKey string) string {
	switch strings.TrimSpace(strings.ToUpper(scoreKey)) {
	case "BSB", "SANGAT BAIK":
		return "telah berkembang sangat baik"
	case "BSH", "BAIK":
		return "berkembang sesuai harapan"
	case "MB", "CUKUP":
		return "mulai berkembang"
	case "BB", "KURANG":
		return "belum berkembang dan memerlukan bimbingan"
	case "MAMPU":
		return "telah mampu"
	case "PERLU BIMBINGAN":
		return "masih memerlukan bimbingan"
	default:
		return "telah berkembang"
	}
}

// isFullNarrativeSentence distinguishes a teacher-authored sentence from a
// short score annotation such as "narasi BSB". Full sentences are emitted
// verbatim as their own sentence; short annotations are kept as a parenthetical
// suffix on the indicator phrase.
func isFullNarrativeSentence(tmpl string) bool {
	t := strings.TrimSpace(strings.TrimRight(tmpl, "."))
	if t == "" {
		return false
	}
	lower := strings.ToLower(t)
	if strings.HasPrefix(lower, "narasi ") || strings.HasPrefix(lower, "catatan ") {
		return false
	}
	return len(strings.Fields(t)) >= 5
}

// isPointMentionedInTemplate reports whether a custom narrative template
// already describes the indicator itself.
func isPointMentionedInTemplate(point, tmpl string) bool {
	cleanPoint := cleanIndicatorPointText(point)
	if cleanPoint == "" || tmpl == "" {
		return false
	}
	lowerTmpl := strings.ToLower(tmpl)
	words := strings.Fields(strings.ToLower(cleanPoint))
	significant := 0
	matched := 0
	for _, w := range words {
		w = strings.Trim(w, ".,()[]{}\"'")
		if len(w) >= 4 {
			significant++
			if strings.Contains(lowerTmpl, w) {
				matched++
			}
		}
	}
	return significant >= 3 && matched >= significant-1
}

func composeTierPrimarySentence(elemName, student, tierKey string, priority int, joinedPoints string, isFirstParagraph bool) string {
	switch priority {
	case 1:
		if tierKey == "MAMPU" {
			if isFirstParagraph {
				return fmt.Sprintf("Pada elemen %s, Ananda %s telah mampu dalam %s.", elemName, student, joinedPoints)
			}
			return fmt.Sprintf("Selain itu, Ananda juga telah mampu dalam %s.", joinedPoints)
		}
		if isFirstParagraph {
			return fmt.Sprintf("Pada elemen %s, Ananda %s telah berkembang sangat baik dalam %s.", elemName, student, joinedPoints)
		}
		return fmt.Sprintf("Lebih lanjut, Ananda juga telah berkembang sangat baik dalam %s.", joinedPoints)
	case 2:
		if isFirstParagraph {
			return fmt.Sprintf("Pada elemen %s, Ananda %s telah berkembang sesuai harapan dalam %s.", elemName, student, joinedPoints)
		}
		return fmt.Sprintf("Selanjutnya, Ananda berkembang sesuai harapan dalam %s.", joinedPoints)
	case 3:
		if isFirstParagraph {
			return fmt.Sprintf("Pada elemen %s, Ananda %s mulai berkembang dan memerlukan stimulasi pendampingan dalam %s.", elemName, student, joinedPoints)
		}
		return fmt.Sprintf("Adapun dalam %s, Ananda mulai berkembang dan memerlukan stimulasi serta pendampingan.", joinedPoints)
	case 4:
		if tierKey == "PERLU BIMBINGAN" {
			if isFirstParagraph {
				return fmt.Sprintf("Pada elemen %s, Ananda %s masih memerlukan bimbingan dalam %s.", elemName, student, joinedPoints)
			}
			return fmt.Sprintf("Sementara itu, Ananda masih memerlukan bimbingan dan pendampingan dalam %s.", joinedPoints)
		}
		if isFirstParagraph {
			return fmt.Sprintf("Pada elemen %s, Ananda %s belum berkembang dan masih memerlukan stimulasi pendampingan intensif dalam %s.", elemName, student, joinedPoints)
		}
		return fmt.Sprintf("Sementara itu, Ananda masih memerlukan stimulasi dan pendampingan intensif dalam %s.", joinedPoints)
	default:
		if isFirstParagraph {
			return fmt.Sprintf("Pada elemen %s, Ananda %s telah menunjukkan perkembangan dalam %s.", elemName, student, joinedPoints)
		}
		return fmt.Sprintf("Selain itu, Ananda juga menunjukkan perkembangan dalam %s.", joinedPoints)
	}
}

func composeTierContinuationSentence(tierKey string, priority int, joinedPoints string) string {
	switch priority {
	case 1:
		if tierKey == "MAMPU" {
			return fmt.Sprintf("Ananda juga menunjukkan kemampuan dalam %s.", joinedPoints)
		}
		return fmt.Sprintf("Di samping itu, Ananda juga menunjukkan perkembangan sangat baik dalam %s.", joinedPoints)
	case 2:
		return fmt.Sprintf("Dalam keseharian belajar, Ananda juga berkembang sesuai harapan dalam %s.", joinedPoints)
	case 3:
		return fmt.Sprintf("Di samping itu, Ananda juga mulai berkembang serta terus didampingi dalam %s.", joinedPoints)
	case 4:
		return fmt.Sprintf("Selain itu, pendampingan berkelanjutan juga diberikan agar Ananda berkembang dalam %s.", joinedPoints)
	default:
		return fmt.Sprintf("Selain itu, Ananda juga menunjukkan perkembangan dalam %s.", joinedPoints)
	}
}

func normalizeSingleLineText(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

type narrativeIndicatorInput struct {
	Subject           string
	ParentSubject     string
	NodeType          string
	TreeOrder         int
	RawScore          string
	Notes             string
	AssessmentTypeID  *string
	AssessmentType    *models.AssessmentType
	NarrativeMappings []models.BookNarrativeMapping
}

// composeUnifiedNarrative produces a deterministic Kurikulum Merdeka narrative
// grouped by achievement tier (priority 1..5), preserving Elemen & Capaian
// tree order within each tier, and emitting EXACTLY 1 paragraph per tier
// separated by "\n".
func composeUnifiedNarrative(elementTitle, studentName string, items []narrativeIndicatorInput) string {
	if len(items) == 0 {
		return fallbackNarrativeText
	}

	elemName := cleanElementDisplayName(elementTitle)
	if elemName == "" {
		elemName = "Perkembangan"
	}
	student := strings.TrimSpace(studentName)
	if student == "" {
		student = "Ananda"
	}

	ordered := make([]narrativeIndicatorInput, len(items))
	copy(ordered, items)
	sort.SliceStable(ordered, func(i, j int) bool {
		a, b := ordered[i], ordered[j]
		if a.TreeOrder > 0 && b.TreeOrder > 0 && a.TreeOrder != b.TreeOrder {
			return a.TreeOrder < b.TreeOrder
		}
		return false
	})

	resolveItemTemplate := func(it narrativeIndicatorInput) string {
		if len(it.NarrativeMappings) == 0 {
			return ""
		}
		matched := matchNarrativeMapping(it.NarrativeMappings, it.AssessmentTypeID, it.RawScore)
		if matched == nil && it.AssessmentTypeID != nil {
			matched = matchNarrativeMapping(it.NarrativeMappings, nil, it.RawScore)
		}
		if matched != nil {
			return normalizeSingleLineText(interpolateNarrative(matched.Narrative, student))
		}
		return ""
	}

	type tierBucket struct {
		priority        int
		tierKey         string
		points          []string
		customSentences []string
		seenCustom      map[string]bool
	}
	buckets := make(map[int]*tierBucket, 5)
	getBucket := func(priority int, tierKey string) *tierBucket {
		b := buckets[priority]
		if b == nil {
			b = &tierBucket{
				priority:   priority,
				tierKey:    tierKey,
				seenCustom: make(map[string]bool),
			}
			buckets[priority] = b
		}
		return b
	}

	var firstMappedTemplate string
	var notesList []string
	seenNotes := make(map[string]bool)

	for _, it := range ordered {
		rowTmpl := resolveItemTemplate(it)
		if firstMappedTemplate == "" && rowTmpl != "" {
			firstMappedTemplate = rowTmpl
		}
		if note := normalizeSingleLineText(it.Notes); note != "" {
			key := strings.ToLower(note)
			if !seenNotes[key] {
				seenNotes[key] = true
				notesList = append(notesList, note)
			}
		}

		isChild := (strings.TrimSpace(it.ParentSubject) != "" && !strings.EqualFold(strings.TrimSpace(it.ParentSubject), strings.TrimSpace(it.Subject))) || it.NodeType == "indicator"
		if !isChild {
			continue
		}

		tierKey, priority := normalizeNarrativeTier(it.RawScore, it.AssessmentType)
		bucket := getBucket(priority, tierKey)

		if rowTmpl != "" && (isPointMentionedInTemplate(it.Subject, rowTmpl) || isFullNarrativeSentence(rowTmpl)) {
			sentence := strings.TrimRight(rowTmpl, ".") + "."
			if !bucket.seenCustom[strings.ToLower(sentence)] {
				bucket.seenCustom[strings.ToLower(sentence)] = true
				bucket.customSentences = append(bucket.customSentences, sentence)
			}
			continue
		}

		indText := cleanIndicatorPointText(it.Subject)
		if indText == "" {
			continue
		}
		if rowTmpl != "" {
			indText += " (" + strings.TrimRight(rowTmpl, ".") + ")"
		}
		bucket.points = append(bucket.points, indText)
	}

	paragraphs := make([]string, 0, 5)
	for priority := 1; priority <= 5; priority++ {
		b := buckets[priority]
		if b == nil || (len(b.points) == 0 && len(b.customSentences) == 0) {
			continue
		}
		isFirstParagraph := len(paragraphs) == 0
		sentences := make([]string, 0, 2+len(b.customSentences))

		if len(b.points) > 0 {
			// Deduplicate points while preserving Elemen & Capaian tree order.
			deduped := make([]string, 0, len(b.points))
			seenPt := make(map[string]bool, len(b.points))
			for _, pt := range b.points {
				key := strings.ToLower(strings.TrimSpace(pt))
				if key != "" && !seenPt[key] {
					seenPt[key] = true
					deduped = append(deduped, pt)
				}
			}

			if len(deduped) > tierSplitThreshold {
				mid := (len(deduped) + 1) / 2
				joined1 := joinRawIndicatorPoints(deduped[:mid])
				joined2 := joinRawIndicatorPoints(deduped[mid:])
				if joined1 != "" {
					sentences = append(sentences, composeTierPrimarySentence(elemName, student, b.tierKey, b.priority, joined1, isFirstParagraph))
				}
				if joined2 != "" {
					sentences = append(sentences, composeTierContinuationSentence(b.tierKey, b.priority, joined2))
				}
			} else {
				joined := joinRawIndicatorPoints(deduped)
				if joined != "" {
					sentences = append(sentences, composeTierPrimarySentence(elemName, student, b.tierKey, b.priority, joined, isFirstParagraph))
				}
			}
		}

		for _, cs := range b.customSentences {
			sentences = append(sentences, cs)
		}

		if len(sentences) > 0 {
			paragraphs = append(paragraphs, strings.Join(sentences, " "))
		}
	}

	if len(paragraphs) > 0 {
		if len(notesList) > 0 {
			nt := strings.TrimRight(strings.TrimSpace(strings.Join(notesList, " ")), ".")
			if nt != "" {
				lastIdx := len(paragraphs) - 1
				paragraphs[lastIdx] = paragraphs[lastIdx] + " " + nt + "."
			}
		}
		return strings.Join(paragraphs, "\n")
	}

	if firstMappedTemplate != "" {
		if len(notesList) > 0 {
			nt := strings.TrimRight(strings.TrimSpace(strings.Join(notesList, " ")), ".")
			if nt != "" {
				return strings.TrimRight(firstMappedTemplate, ".") + ". " + nt + "."
			}
		}
		return firstMappedTemplate
	}
	if len(notesList) > 0 {
		return strings.Join(notesList, " ")
	}
	return fallbackNarrativeText
}

// resolveAssessmentTypeFromMap mirrors resolveAssessmentTypeForBook using
// preloaded books and assessment types maps (zero DB queries).
func resolveAssessmentTypeFromMap(book models.Book, booksByID map[string]models.Book, atByID map[string]models.AssessmentType) *models.AssessmentType {
	if len(atByID) == 0 {
		return nil
	}
	const maxDepth = 16
	visited := map[string]bool{}
	if book.ID != "" {
		visited[book.ID] = true
	}
	chain := []models.Book{book}
	root := book
	current := book
	for depth := 0; depth < maxDepth; depth++ {
		if current.ParentID == nil || strings.TrimSpace(*current.ParentID) == "" {
			break
		}
		parentID := strings.TrimSpace(*current.ParentID)
		if visited[parentID] {
			break
		}
		visited[parentID] = true
		parent, ok := booksByID[parentID]
		if !ok {
			break
		}
		chain = append(chain, parent)
		root = parent
		current = parent
	}

	if root.AssessmentTypeID != nil {
		if at, ok := atByID[strings.TrimSpace(*root.AssessmentTypeID)]; ok {
			copyAT := at
			return &copyAT
		}
	}
	for i := range chain {
		if chain[i].AssessmentTypeID != nil {
			if at, ok := atByID[strings.TrimSpace(*chain[i].AssessmentTypeID)]; ok {
				copyAT := at
				return &copyAT
			}
		}
	}
	return nil
}

// resolveChainNarrativeMappings returns the mappings from the nearest book in
// the leaf->root chain that defines mappings matching leafATID.
func resolveChainNarrativeMappings(book models.Book, booksByID map[string]models.Book, leafATID *string, mappingsByBookID map[string][]models.BookNarrativeMapping) []models.BookNarrativeMapping {
	if len(mappingsByBookID) == 0 {
		return nil
	}
	const maxDepth = 16
	visited := map[string]bool{}
	if book.ID != "" {
		visited[book.ID] = true
	}
	chain := []models.Book{book}
	current := book
	for depth := 0; depth < maxDepth; depth++ {
		if current.ParentID == nil || strings.TrimSpace(*current.ParentID) == "" {
			break
		}
		parentID := strings.TrimSpace(*current.ParentID)
		if visited[parentID] {
			break
		}
		visited[parentID] = true
		parent, ok := booksByID[parentID]
		if !ok {
			break
		}
		chain = append(chain, parent)
		current = parent
	}

	for _, candidate := range chain {
		rows := mappingsByBookID[candidate.ID]
		if len(rows) == 0 {
			continue
		}
		if leafATID == nil || strings.TrimSpace(*leafATID) == "" {
			return rows
		}
		scoped := make([]models.BookNarrativeMapping, 0, len(rows))
		for _, row := range rows {
			if row.AssessmentTypeID == *leafATID {
				scoped = append(scoped, row)
			}
		}
		if len(scoped) > 0 {
			return scoped
		}
	}
	return nil
}
