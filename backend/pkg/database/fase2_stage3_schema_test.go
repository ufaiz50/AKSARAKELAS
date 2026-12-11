package database

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFase2_D07_DBBootstrapIncludesAttendanceMeetingNoCheckConstraint(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("db.go"))
	assert.NoError(t, err)
	src := string(raw)
	assert.Contains(t, src, "chk_lms_att_sessions_meeting_no")
	assert.Contains(t, src, "CHECK (meeting_no >= 1)")
}
