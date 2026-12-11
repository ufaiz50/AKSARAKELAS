package models

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFase2_D01_LMSAssignmentRubricJSONIsNullablePointer(t *testing.T) {
	f, ok := reflect.TypeOf(LMSAssignment{}).FieldByName("RubricJSON")
	assert.True(t, ok)
	assert.Equal(t, reflect.Ptr, f.Type.Kind(), "RubricJSON must be *string so empty rubric writes SQL NULL on PG16")
	assert.Equal(t, reflect.String, f.Type.Elem().Kind())

	a := LMSAssignment{Title: "Tugas 1", RubricJSON: nil}
	raw, err := json.Marshal(a)
	assert.NoError(t, err)
	assert.NotContains(t, string(raw), "rubric_json")
}

func TestFase2_D02_ClassScheduleTimeColumnsUseTimeWithoutTimeZone(t *testing.T) {
	st, ok1 := reflect.TypeOf(ClassSchedule{}).FieldByName("StartTime")
	et, ok2 := reflect.TypeOf(ClassSchedule{}).FieldByName("EndTime")
	assert.True(t, ok1)
	assert.True(t, ok2)
	assert.Equal(t, "type:time without time zone;not null", st.Tag.Get("gorm"))
	assert.Equal(t, "type:time without time zone;not null", et.Tag.Get("gorm"))
}

func TestFase2_D08_LMSAttendanceSessionAfterFindTrimsDateTimestamp(t *testing.T) {
	s1 := LMSAttendanceSession{SessionDate: "2026-12-10T00:00:00Z"}
	assert.NoError(t, s1.AfterFind(nil))
	assert.Equal(t, "2026-12-10", s1.SessionDate)

	s2 := LMSAttendanceSession{SessionDate: "2026-12-10"}
	assert.NoError(t, s2.AfterFind(nil))
	assert.Equal(t, "2026-12-10", s2.SessionDate)

	s3 := LMSAttendanceSession{SessionDate: ""}
	assert.NoError(t, s3.AfterFind(nil))
	assert.Equal(t, "", s3.SessionDate)
}
