package sanitize

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHTML_StripsXSSAndDangerousSchemes(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		forbidden []string
		expected  []string
	}{
		{
			name:      "script tag and inline event handler stripped",
			input:     `<p>Materi <strong>Aljabar</strong></p><script>alert(1)</script><img src="x" onerror="alert(2)">`,
			forbidden: []string{"<script", "alert(", "onerror"},
			expected:  []string{"<p>Materi <strong>Aljabar</strong></p>"},
		},
		{
			name:      "javascript and data URIs stripped from links and images",
			input:     `<a href="javascript:alert(1)">Klik</a><img src="data:image/svg+xml;base64,PHN2Zz4=" alt="x"><iframe src="https://evil.test"></iframe><svg onload="alert(3)"></svg>`,
			forbidden: []string{"javascript:", "data:", "<iframe", "<svg", "onload"},
			expected:  []string{"Klik"},
		},
		{
			name:      "safe academic formatting and internal media URLs preserved",
			input:     `<h2>Bab 1</h2><ul><li>Poin <em>penting</em></li></ul><a href="https://kemdikbud.go.id/kurmer">Ref</a><img src="/api/v1/media/11111111-1111-1111-1111-111111111111/stream" alt="Diagram">`,
			forbidden: []string{"<script"},
			expected:  []string{"<h2>Bab 1</h2>", "<em>penting</em>", `href="https://kemdikbud.go.id/kurmer"`, `src="/api/v1/media/11111111-1111-1111-1111-111111111111/stream"`},
		},
		{
			name:      "tables and code blocks preserved",
			input:     `<table><thead><tr><th>No</th></tr></thead><tbody><tr><td><code>x = 2</code></td></tr></tbody></table>`,
			forbidden: []string{"<script"},
			expected:  []string{"<table>", "<code>x = 2</code>"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := HTML(tc.input)
			for _, bad := range tc.forbidden {
				assert.NotContains(t, out, bad)
			}
			for _, good := range tc.expected {
				assert.Contains(t, out, good)
			}
		})
	}
}

func TestIsSafeExternalURL(t *testing.T) {
	assert.True(t, IsSafeExternalURL(""))
	assert.True(t, IsSafeExternalURL("https://www.youtube.com/watch?v=abc"))
	assert.True(t, IsSafeExternalURL("http://example.edu/modul.pdf"))
	assert.False(t, IsSafeExternalURL("javascript:alert(1)"))
	assert.False(t, IsSafeExternalURL("data:text/html,<script>alert(1)</script>"))
	assert.False(t, IsSafeExternalURL("file:///etc/passwd"))
	assert.False(t, IsSafeExternalURL("/relative/path"))
}
