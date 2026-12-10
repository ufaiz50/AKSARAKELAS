package database

import (
	"encoding/json"
	"testing"
)

func TestKurmerPondasiV13Seed(t *testing.T) {
	var seed curriculumSeed
	if err := json.Unmarshal(kurmerPondasiV13JSON, &seed); err != nil {
		t.Fatalf("invalid seed JSON: %v", err)
	}
	if seed.Code != "KURMER-PONDASI" || seed.Version != "1.3" {
		t.Fatalf("unexpected seed identity: %#v", seed)
	}
	if len(seed.Nodes) != 150 {
		t.Fatalf("expected 150 workbook nodes, got %d", len(seed.Nodes))
	}
	seen := map[string]bool{}
	roots := 0
	for _, node := range seed.Nodes {
		if node.ParentKey == nil {
			roots++
		} else if !seen[*node.ParentKey] {
			t.Fatalf("node %s references missing/non-prior parent %s", node.Key, *node.ParentKey)
		}
		seen[node.Key] = true
	}
	if roots != 4 {
		t.Fatalf("expected 4 root sections, got %d", roots)
	}
}
