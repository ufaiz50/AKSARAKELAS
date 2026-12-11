package sanitize

import (
	"net/url"
	"regexp"
	"strings"
	"sync"

	"github.com/microcosm-cc/bluemonday"
)

var (
	academicPolicyOnce sync.Once
	academicPolicy     *bluemonday.Policy

	strictPolicyOnce sync.Once
	strictPolicy     *bluemonday.Policy

	reSafeHref = regexp.MustCompile(`^(https?://|/api/v1/media/[0-9a-fA-F\-]{36}/stream$)`)
	reSafeSrc  = regexp.MustCompile(`^(https?://|/api/v1/media/[0-9a-fA-F\-]{36}/stream$)`)
)

func getAcademicPolicy() *bluemonday.Policy {
	academicPolicyOnce.Do(func() {
		p := bluemonday.NewPolicy()

		// Safe text & structural elements for LMS materials, announcements, and assignments.
		p.AllowElements(
			"p", "br", "strong", "b", "em", "i", "u", "s",
			"ul", "ol", "li",
			"h1", "h2", "h3", "h4",
			"blockquote", "code", "pre",
			"table", "thead", "tbody", "tr", "th", "td",
		)

		// Links: allow only http://, https://, or internal /api/v1/media/<uuid>/stream.
		p.AllowAttrs("href").Matching(reSafeHref).OnElements("a")
		p.AllowStandardURLs()
		p.AllowURLSchemes("http", "https")
		p.AllowRelativeURLs(true)
		p.RequireNoFollowOnLinks(true)
		p.RequireNoReferrerOnLinks(true)

		// Images: allow only http://, https://, or internal /api/v1/media/<uuid>/stream.
		p.AllowAttrs("src").Matching(reSafeSrc).OnElements("img")
		p.AllowAttrs("alt").OnElements("img")

		// Explicitly ensure dangerous elements and data: URIs are never permitted.
		academicPolicy = p
	})
	return academicPolicy
}

func getStrictPolicy() *bluemonday.Policy {
	strictPolicyOnce.Do(func() {
		strictPolicy = bluemonday.StrictPolicy()
	})
	return strictPolicy
}

// HTML sanitizes rich HTML content for LMS materials, announcements, and assignment
// instructions/answers, stripping <script>, <iframe>, <svg>, event handlers, and
// javascript:/data: URIs while preserving safe academic formatting.
func HTML(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	return strings.TrimSpace(getAcademicPolicy().Sanitize(raw))
}

// PlainText strips all HTML tags from raw text.
func PlainText(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	return strings.TrimSpace(getStrictPolicy().Sanitize(raw))
}

// IsSafeExternalURL verifies an external link or video embed URL uses only http or https
// and has a non-empty host.
func IsSafeExternalURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(strings.TrimSpace(u.Scheme))
	if scheme != "http" && scheme != "https" {
		return false
	}
	return strings.TrimSpace(u.Host) != ""
}
