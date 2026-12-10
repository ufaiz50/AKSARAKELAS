package api

import (
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"
	"gorm.io/gorm"
)

const (
	maxUsernameBaseLen    = 45
	maxNumericSuffix      = 99
	maxRandomFallbackTry  = 20
	maxCreateRetryAttempt = 5
)

var (
	// ErrInvalidFullNameForUsername is returned when nama_lengkap yields no usable
	// alphanumeric words after stripping titles and degrees.
	ErrInvalidFullNameForUsername = errors.New("Nama lengkap tidak valid untuk membuat username")

	// prefixTitleRegex strips Indonesian honorific/academic prefix titles repeatedly
	// (case-insensitive, optional dot). Ordered longest-first to avoid partial matches.
	prefixTitleRegex = regexp.MustCompile(
		`(?i)^(?:ustadzah|ustadz|prof|bpk|drs|dra|ust|ibu|hj|dr|ir|kh|ny|bu|pak|h)(?:\.\s*|\s+|$)`,
	)

	// suffixDegreeRegex strips trailing Indonesian academic degrees without a comma
	// repeatedly from the end of a name (case-insensitive, optional trailing dot).
	suffixDegreeRegex = regexp.MustCompile(
		`(?i)(?:^|\s+)(?:s\.pd\.aud|s\.pd\.i|s\.pd|m\.pd|s\.kom|s\.psi|s\.sos|s\.ag|s\.si|s\.sn|s\.e|s\.h|m\.ag|a\.ma|a\.md|gr)\.?$`,
	)

	nonAlphaNumRegex    = regexp.MustCompile(`[^a-z0-9]+`)
	customUsernameRegex = regexp.MustCompile(`^[a-z0-9._-]{3,50}$`)
)

func truncateUsernameBase(s string, maxLen int) string {
	if len(s) > maxLen {
		s = s[:maxLen]
	}
	return strings.TrimRight(s, ".")
}

// GenerateUsernameCandidates derives ordered, deterministic username candidates
// from a teacher's full name (nama_lengkap).
func GenerateUsernameCandidates(namaLengkap string) ([]string, error) {
	cleaned := strings.TrimSpace(namaLengkap)
	if cleaned == "" {
		return nil, ErrInvalidFullNameForUsername
	}

	// a. Discard everything after the first comma (e.g. ", S.Pd", ", S.Pd.I").
	if idx := strings.Index(cleaned, ","); idx >= 0 {
		cleaned = strings.TrimSpace(cleaned[:idx])
	}

	// b. Repeatedly strip Indonesian prefix titles.
	for {
		next := strings.TrimSpace(prefixTitleRegex.ReplaceAllString(cleaned, ""))
		if next == cleaned {
			break
		}
		cleaned = next
	}

	// c. Repeatedly strip trailing academic degrees without comma.
	for {
		next := strings.TrimSpace(suffixDegreeRegex.ReplaceAllString(cleaned, ""))
		if next == cleaned {
			break
		}
		cleaned = next
	}

	// d. Lowercase, remove apostrophes, replace non-[a-z0-9] with spaces, split into words.
	cleaned = strings.ToLower(cleaned)
	cleaned = strings.ReplaceAll(cleaned, "'", "")
	cleaned = strings.ReplaceAll(cleaned, "\u2019", "")
	cleaned = nonAlphaNumRegex.ReplaceAllString(cleaned, " ")
	words := strings.Fields(cleaned)

	// e. No usable words left.
	if len(words) == 0 {
		return nil, ErrInvalidFullNameForUsername
	}

	// f. Build candidate list capped at 45 chars without trailing dot.
	var candidates []string
	switch len(words) {
	case 1:
		candidates = []string{truncateUsernameBase(words[0], maxUsernameBaseLen)}
	case 2:
		candidates = []string{truncateUsernameBase(words[0]+"."+words[1], maxUsernameBaseLen)}
	default:
		firstLast := truncateUsernameBase(words[0]+"."+words[len(words)-1], maxUsernameBaseLen)
		allWords := truncateUsernameBase(strings.Join(words, "."), maxUsernameBaseLen)
		candidates = []string{firstLast}
		if allWords != "" && allWords != firstLast {
			candidates = append(candidates, allWords)
		}
	}

	return candidates, nil
}

func isUsernameTakenGlobally(db database.Database, candidate string, exclude map[string]struct{}) (bool, error) {
	lower := strings.ToLower(candidate)
	if _, skipped := exclude[lower]; skipped {
		return true, nil
	}
	var existing models.User
	err := db.Where("LOWER(username) = ?", lower).First(&existing).Error()
	if err == nil {
		return true, nil
	}
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return false, nil
	}
	return false, err
}

// ResolveUniqueUsername picks the first globally available username from
// candidates, then appends numeric suffixes 2..99 to candidates[0], and finally
// falls back to a random 4-digit suffix (1000..9999).
func ResolveUniqueUsername(db database.Database, candidates []string, exclude map[string]struct{}) (string, error) {
	if len(candidates) == 0 {
		return "", ErrInvalidFullNameForUsername
	}

	for _, cand := range candidates {
		taken, err := isUsernameTakenGlobally(db, cand, exclude)
		if err != nil {
			return "", err
		}
		if !taken {
			return cand, nil
		}
	}

	base := candidates[0]
	for i := 2; i <= maxNumericSuffix; i++ {
		cand := fmt.Sprintf("%s%d", base, i)
		taken, err := isUsernameTakenGlobally(db, cand, exclude)
		if err != nil {
			return "", err
		}
		if !taken {
			return cand, nil
		}
	}

	for attempt := 0; attempt < maxRandomFallbackTry; attempt++ {
		n, err := rand.Int(rand.Reader, big.NewInt(9000))
		if err != nil {
			return "", err
		}
		cand := fmt.Sprintf("%s%04d", base, 1000+n.Int64())
		taken, err := isUsernameTakenGlobally(db, cand, exclude)
		if err != nil {
			return "", err
		}
		if !taken {
			return cand, nil
		}
	}

	return "", errors.New("gagal menghasilkan username unik")
}

func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "23505") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique constraint")
}
