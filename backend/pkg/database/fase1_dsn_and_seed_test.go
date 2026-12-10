package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestBuildPostgresDSN_HonorsSSLMode(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "localhost")
	t.Setenv("POSTGRES_PORT", "5433")
	t.Setenv("POSTGRES_USER", "aksara")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	t.Setenv("POSTGRES_DB", "aksarakelas_db")

	t.Setenv("DB_SSLMODE", "")
	t.Setenv("POSTGRES_SSLMODE", "")
	assert.Contains(t, BuildPostgresDSN(), "sslmode=disable")

	t.Setenv("DB_SSLMODE", "require")
	assert.Contains(t, BuildPostgresDSN(), "sslmode=require")
}

func TestBuiltinFaseAFTemplatesAndMigrations(t *testing.T) {
	templates := BuiltinFaseAFTemplates()
	assert.Len(t, templates, 6)

	phases := map[string]bool{}
	for _, tpl := range templates {
		phases[tpl.Phase] = true
		assert.NotEmpty(t, tpl.Code)
		assert.NotEmpty(t, tpl.Nodes)
		seen := map[string]bool{}
		for _, node := range tpl.Nodes {
			if node.ParentKey != nil {
				assert.True(t, seen[*node.ParentKey], "template %s node %s missing parent %s", tpl.Code, node.Key, *node.ParentKey)
			}
			seen[node.Key] = true
		}
	}
	for _, p := range []string{"A", "B", "C", "D", "E", "F"} {
		assert.True(t, phases[p], "expected Fase %s template", p)
	}

	// Verify all 4 Fase 1 migrations exist with paired .down.sql and idempotency keywords
	migrations := []string{
		"202612100900_fase1_multi_jenjang_and_classes",
		"202612101000_fase1_rbac7_and_parent_links",
		"202612101100_fase1_teaching_assignments_and_schedules",
		"202612101200_fase1_media_objects",
	}
	for _, name := range migrations {
		upBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", name+".sql"))
		assert.NoError(t, err, "missing up migration %s", name)
		assert.Contains(t, string(upBytes), "IF NOT EXISTS", "up migration %s should be idempotent", name)

		downBytes, err := os.ReadFile(filepath.Join("..", "..", "migrations", name+".down.sql"))
		assert.NoError(t, err, "missing down migration %s", name)
		assert.Contains(t, string(downBytes), "IF EXISTS", "down migration %s should be idempotent", name)
	}
}
