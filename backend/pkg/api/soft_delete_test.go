package api

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"golang-rest-api-template/pkg/models"
)

func TestDeleteSubject_SubtreeSoftDeleteAndOrphanPruning(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	rootID := "22222222-0000-0000-0000-000000000001"
	subA := "22222222-0000-0000-0000-000000000002"
	leafA1 := "22222222-0000-0000-0000-000000000003"
	otherRoot := "22222222-0000-0000-0000-000000000004"
	groupID := "33333333-0000-0000-0000-000000000001"

	t.Run("invalid_uuid_returns_400", func(t *testing.T) {
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{}, nil, nil
		}, nil)
		ctx := context.Background()
		repo := NewBookRepository(db, &ctx)

		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: "not-a-uuid"}}
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/subjects/not-a-uuid", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.DeleteSubject(c)
		assert.Equal(t, http.StatusBadRequest, w.Code)
	})

	t.Run("soft_deletes_subtree_mappings_and_prunes_orphan_container_while_preserving_grades", func(t *testing.T) {
		var execSQLs []recordedQuery
		db, drv := openRWScriptedGormDB(t,
			func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
				switch {
				case strings.Contains(query, `FROM "books"`) && (strings.Contains(query, ` id =`) || strings.Contains(query, `AND id =`)):
					// Initial lookup for subA
					return []string{"id", "school_id", "parent_id", "title", "code", "node_type"}, [][]driver.Value{
						{subA, schoolID, rootID, "Sub Elemen A", "SE-A", "sub_element"},
					}, nil
				case strings.Contains(query, `FROM "books"`):
					return []string{"id", "school_id", "parent_id", "title", "code", "node_type"}, [][]driver.Value{
						{rootID, schoolID, nil, "Elemen 1", "E1", "element"},
						{subA, schoolID, rootID, "Sub Elemen A", "SE-A", "sub_element"},
						{leafA1, schoolID, subA, "TP A1", "TP-A1", "learning_objective"},
						{otherRoot, schoolID, nil, "Elemen 2", "E2", "element"},
					}, nil
				case strings.Contains(query, `FROM "assessment_group_subjects"`) && strings.Contains(query, `DISTINCT assessment_group_subjects.assessment_group_id`):
					return []string{"assessment_group_id"}, [][]driver.Value{{groupID}}, nil
				case strings.Contains(query, `FROM "assessment_group_subjects"`):
					// Remaining rows in groupID after leafA1/subA are soft-deleted: rootID becomes an orphan 0-leaf container!
					return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
						{"ags-root-orphan", groupID, rootID},
					}, nil
				default:
					return []string{}, nil, nil
				}
			},
			func(_ context.Context, query string, args []interface{}) error {
				execSQLs = append(execSQLs, recordedQuery{SQL: query, Args: args})
				return nil
			},
		)

		ctx := context.Background()
		repo := NewBookRepository(db, &ctx)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/subjects/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("username", "admin.tk")
			c.Set("school_id", &schoolID)
			repo.DeleteSubject(c)
		})
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/subjects/"+subA, nil))
		assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

		var deletedMappings, deletedAGS, deletedOrphanAGS, deletedBooks, insertedAudit bool
		for _, ex := range execSQLs {
			// Ensure soft-delete uses UPDATE ... SET "deleted_at"=... (never hard DELETE)
			assert.NotContains(t, strings.ToUpper(ex.SQL), "DELETE FROM")
			// Ensure historical grades / student_evidences / development_narratives are NEVER modified
			assert.NotContains(t, ex.SQL, `"grades"`)
			assert.NotContains(t, ex.SQL, `"student_evidences"`)
			assert.NotContains(t, ex.SQL, `"development_narratives"`)

			if strings.Contains(ex.SQL, `UPDATE "book_narrative_mappings" SET "deleted_at"`) {
				deletedMappings = true
				assert.True(t, containsArg(ex.Args, subA))
				assert.True(t, containsArg(ex.Args, leafA1))
			}
			if strings.Contains(ex.SQL, `UPDATE "assessment_group_subjects" SET "deleted_at"`) {
				if containsArg(ex.Args, "ags-root-orphan") {
					deletedOrphanAGS = true
				} else {
					deletedAGS = true
					assert.True(t, containsArg(ex.Args, subA))
					assert.True(t, containsArg(ex.Args, leafA1))
				}
			}
			if strings.Contains(ex.SQL, `UPDATE "books" SET "deleted_at"`) {
				deletedBooks = true
				assert.True(t, containsArg(ex.Args, subA))
				assert.True(t, containsArg(ex.Args, leafA1))
				assert.False(t, containsArg(ex.Args, otherRoot))
			}
		}
		for _, q := range append(append([]recordedQuery(nil), drv.queries...), execSQLs...) {
			if strings.Contains(q.SQL, `INSERT INTO "audit_logs"`) {
				insertedAudit = true
				assert.True(t, containsArg(q.Args, "subject_deleted"))
			}
		}
		assert.True(t, deletedMappings, "must soft-delete book_narrative_mappings for subtree")
		assert.True(t, deletedAGS, "must soft-delete assessment_group_subjects for subtree")
		assert.True(t, deletedOrphanAGS, "must prune 0-leaf orphan container row in affected assessment group")
		assert.True(t, deletedBooks, "must soft-delete all books in subtree")
		assert.True(t, insertedAudit, "must record subject_deleted in audit_logs")
	})

	t.Run("db_error_returns_500_never_false_204", func(t *testing.T) {
		db, _ := openRWScriptedGormDB(t,
			func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
				if strings.Contains(query, `FROM "books"`) {
					return []string{"id", "school_id", "title", "code", "node_type"}, [][]driver.Value{
						{rootID, schoolID, "Elemen 1", "E1", "element"},
					}, nil
				}
				return []string{}, nil, nil
			},
			func(_ context.Context, query string, _ []interface{}) error {
				if strings.Contains(query, `UPDATE "books" SET "deleted_at"`) {
					return errors.New("simulated DB failure")
				}
				return nil
			},
		)

		ctx := context.Background()
		repo := NewBookRepository(db, &ctx)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: rootID}}
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/subjects/"+rootID, nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.DeleteSubject(c)
		assert.Equal(t, http.StatusInternalServerError, w.Code)
	})

	t.Run("3_level_tree_prunes_both_SE1_and_E1_when_only_leaf_TP1_is_deleted", func(t *testing.T) {
		e1 := "22222222-1000-0000-0000-000000000001"
		se1 := "22222222-1000-0000-0000-000000000002"
		tp1 := "22222222-1000-0000-0000-000000000003"
		var execSQLs []recordedQuery
		db, drv := openRWScriptedGormDB(t,
			func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
				switch {
				case strings.Contains(query, `FROM "books"`) && (strings.Contains(query, ` id =`) || strings.Contains(query, `AND id =`)):
					return []string{"id", "school_id", "parent_id", "title", "code", "node_type"}, [][]driver.Value{
						{tp1, schoolID, se1, "TP 1", "TP-1", "learning_objective"},
					}, nil
				case strings.Contains(query, `FROM "books"`):
					return []string{"id", "school_id", "parent_id", "title", "code", "node_type"}, [][]driver.Value{
						{e1, schoolID, nil, "Elemen 1", "E1", "element"},
						{se1, schoolID, e1, "Sub Elemen 1", "SE1", "sub_element"},
						{tp1, schoolID, se1, "TP 1", "TP-1", "learning_objective"},
					}, nil
				case strings.Contains(query, `FROM "assessment_group_subjects"`) && strings.Contains(query, `DISTINCT assessment_group_subjects.assessment_group_id`):
					return []string{"assessment_group_id"}, [][]driver.Value{{groupID}}, nil
				case strings.Contains(query, `FROM "assessment_group_subjects"`):
					return []string{"id", "assessment_group_id", "book_id"}, [][]driver.Value{
						{"ags-e1", groupID, e1},
						{"ags-se1", groupID, se1},
					}, nil
				default:
					return []string{}, nil, nil
				}
			},
			func(_ context.Context, query string, args []interface{}) error {
				execSQLs = append(execSQLs, recordedQuery{SQL: query, Args: args})
				return nil
			},
		)

		ctx := context.Background()
		repo := NewBookRepository(db, &ctx)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/subjects/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("username", "admin.tk")
			c.Set("school_id", &schoolID)
			repo.DeleteSubject(c)
		})
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/subjects/"+tp1, nil))
		assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

		var sawScopedGroupLookup, prunedBothContainers bool
		for _, q := range drv.queries {
			if strings.Contains(q.SQL, `FROM "assessment_group_subjects"`) && strings.Contains(q.SQL, `JOIN assessment_groups ag`) {
				sawScopedGroupLookup = true
				assert.Contains(t, q.SQL, "ag.deleted_at IS NULL")
				assert.Contains(t, q.SQL, "ag.school_id =")
			}
		}
		for _, ex := range execSQLs {
			if strings.Contains(ex.SQL, `UPDATE "assessment_group_subjects" SET "deleted_at"`) &&
				containsArg(ex.Args, "ags-e1") && containsArg(ex.Args, "ags-se1") {
				prunedBothContainers = true
			}
		}
		assert.True(t, sawScopedGroupLookup, "affectedGroupIDs lookup must join active assessment_groups scoped to school_id")
		assert.True(t, prunedBothContainers, "both E1 and SE1 0-leaf orphan containers must be pruned when TP1 is deleted")
	})
}

func TestDeleteHandlers_GuardsCascadeAndErrorPropagation(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-2222-2222-2222-222222222222"
	studentID := "33333333-3333-3333-3333-333333333333"
	ayID := "44444444-4444-4444-4444-444444444444"
	semID := "55555555-5555-5555-5555-555555555555"
	gradeID := "66666666-6666-6666-6666-666666666666"
	healthID := "77777777-7777-7777-7777-777777777777"
	groupID := "88888888-8888-8888-8888-888888888888"

	t.Run("DeleteClass_rejects_409_when_active_enrollments_exist", func(t *testing.T) {
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "classes"`) {
				return []string{"id", "school_id", "name", "level"}, [][]driver.Value{{classID, schoolID, "Kelompok A", "TK A"}}, nil
			}
			if strings.Contains(query, `FROM "student_enrollments"`) && strings.Contains(query, "count(*)") {
				return []string{"count"}, [][]driver.Value{{int64(2)}}, nil
			}
			return []string{}, nil, nil
		}, nil)

		ctx := context.Background()
		repo := NewClassRepository(db, &ctx)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: classID}}
		c.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/classes/"+classID, nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.DeleteClass(c)
		assert.Equal(t, http.StatusConflict, w.Code)
		assert.Contains(t, w.Body.String(), "Kelas masih memiliki siswa aktif")
	})

	t.Run("DeleteClass_soft_deletes_groups_detaches_students_and_writes_audit", func(t *testing.T) {
		var execs []recordedQuery
		db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "classes"`):
				return []string{"id", "school_id", "name", "level"}, [][]driver.Value{{classID, schoolID, "Kelompok A", "TK A"}}, nil
			case strings.Contains(query, `FROM "student_enrollments"`) && strings.Contains(query, "count(*)"):
				return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
			case strings.Contains(query, `FROM "assessment_groups"`):
				return []string{"id"}, [][]driver.Value{{groupID}}, nil
			default:
				return []string{}, nil, nil
			}
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		ctx := context.Background()
		repo := NewClassRepository(db, &ctx)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/classes/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("username", "admin.tk")
			c.Set("school_id", &schoolID)
			repo.DeleteClass(c)
		})
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/classes/"+classID, nil))
		assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

		var sawAGS, sawAG, sawStudentNull, sawClass, sawAudit bool
		for _, ex := range execs {
			if strings.Contains(ex.SQL, `UPDATE "assessment_group_subjects" SET "deleted_at"`) {
				sawAGS = true
			}
			if strings.Contains(ex.SQL, `UPDATE "assessment_groups" SET "deleted_at"`) {
				sawAG = true
			}
			if strings.Contains(ex.SQL, `UPDATE "students" SET "class_id"=`) {
				sawStudentNull = true
			}
			if strings.Contains(ex.SQL, `UPDATE "classes" SET "deleted_at"`) {
				sawClass = true
			}
		}
		for _, q := range append(append([]recordedQuery(nil), drv.queries...), execs...) {
			if strings.Contains(q.SQL, `INSERT INTO "audit_logs"`) && containsArg(q.Args, "class_deleted") {
				sawAudit = true
			}
		}
		assert.True(t, sawAGS && sawAG && sawStudentNull && sawClass && sawAudit)
	})

	t.Run("DeleteStudent_soft_deletes_enrollments_and_student_propagates_500", func(t *testing.T) {
		var execs []recordedQuery
		db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "students"`) {
				return []string{"id", "school_id", "class_id", "status"}, [][]driver.Value{{studentID, schoolID, classID, "active"}}, nil
			}
			return []string{}, nil, nil
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		ctx := context.Background()
		repo := NewStudentRepository(db, &ctx)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/students/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			repo.DeleteStudent(c)
		})
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/students/"+studentID, nil))
		assert.Equal(t, http.StatusNoContent, w.Code, w.Body.String())

		var sawEnr, sawStud, sawAudit bool
		for _, ex := range execs {
			if strings.Contains(ex.SQL, `UPDATE "student_enrollments" SET "deleted_at"`) {
				sawEnr = true
			}
			if strings.Contains(ex.SQL, `UPDATE "students" SET "deleted_at"`) {
				sawStud = true
			}
		}
		for _, q := range append(append([]recordedQuery(nil), drv.queries...), execs...) {
			if strings.Contains(q.SQL, `INSERT INTO "audit_logs"`) && containsArg(q.Args, "student_deleted") {
				sawAudit = true
			}
		}
		assert.True(t, sawEnr && sawStud && sawAudit)

		// Verify DB error returns 500
		errDB, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "students"`) {
				return []string{"id", "school_id"}, [][]driver.Value{{studentID, schoolID}}, nil
			}
			return []string{}, nil, nil
		}, func(_ context.Context, query string, _ []interface{}) error {
			if strings.Contains(query, `UPDATE "students" SET "deleted_at"`) {
				return errors.New("db err")
			}
			return nil
		})
		errRepo := NewStudentRepository(errDB, &ctx)
		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: studentID}}
		c2.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/students/"+studentID, nil)
		c2.Set("role", "admin")
		c2.Set("school_id", &schoolID)
		errRepo.DeleteStudent(c2)
		assert.Equal(t, http.StatusInternalServerError, w2.Code)
	})

	t.Run("DeleteAcademicYear_and_DeleteSemester_reject_409_when_active", func(t *testing.T) {
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "academic_years"`) {
				return []string{"id", "school_id", "year", "is_active"}, [][]driver.Value{{ayID, schoolID, "2026/2027", true}}, nil
			}
			if strings.Contains(query, `FROM "semesters"`) {
				return []string{"id", "school_id", "name", "order_no", "is_active"}, [][]driver.Value{{semID, schoolID, "Ganjil", int64(1), true}}, nil
			}
			return []string{}, nil, nil
		}, nil)

		repo := NewAcademicRepository(db)

		w1 := httptest.NewRecorder()
		c1, _ := gin.CreateTestContext(w1)
		c1.Params = gin.Params{{Key: "id", Value: ayID}}
		c1.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/academic-years/"+ayID, nil)
		c1.Set("role", "admin")
		c1.Set("school_id", &schoolID)
		repo.DeleteAcademicYear(c1)
		assert.Equal(t, http.StatusConflict, w1.Code)

		w2 := httptest.NewRecorder()
		c2, _ := gin.CreateTestContext(w2)
		c2.Params = gin.Params{{Key: "id", Value: semID}}
		c2.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/semesters/"+semID, nil)
		c2.Set("role", "admin")
		c2.Set("school_id", &schoolID)
		repo.DeleteSemester(c2)
		assert.Equal(t, http.StatusConflict, w2.Code)
	})

	t.Run("DeleteGrade_and_HealthDelete_and_DeleteAssessmentGroup_and_DeleteSchool_return_500_on_error", func(t *testing.T) {
		failExec := func(_ context.Context, query string, _ []interface{}) error {
			if strings.Contains(query, `SET "deleted_at"`) {
				return errors.New("db write failed")
			}
			return nil
		}
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "grades"`):
				return []string{"id", "school_id", "student_id", "academic_year", "semester"}, [][]driver.Value{{gradeID, schoolID, studentID, "2026/2027", int64(1)}}, nil
			case strings.Contains(query, `FROM "academic_years"`):
				return []string{"count"}, [][]driver.Value{{int64(1)}}, nil
			case strings.Contains(query, `FROM "student_health_examinations"`):
				return []string{"id", "school_id", "student_id", "academic_year", "semester", "period"}, [][]driver.Value{{healthID, schoolID, studentID, "2026/2027", int64(1), int64(1)}}, nil
			case strings.Contains(query, `FROM "assessment_groups"`):
				return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{{groupID, schoolID, classID, "Grup A"}}, nil
			case strings.Contains(query, `FROM "schools"`):
				return []string{"id", "name", "code"}, [][]driver.Value{{schoolID, "TK A", "TKA"}}, nil
			case strings.Contains(query, `count(*)`):
				return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
			default:
				return []string{}, nil, nil
			}
		}, failExec)

		ctx := context.Background()

		// Grade
		gRepo := NewGradeRepository(db, &ctx)
		wg := httptest.NewRecorder()
		cg, _ := gin.CreateTestContext(wg)
		cg.Params = gin.Params{{Key: "id", Value: gradeID}}
		cg.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/grades/"+gradeID, nil)
		cg.Set("role", "admin")
		cg.Set("school_id", &schoolID)
		gRepo.DeleteGrade(cg)
		assert.Equal(t, http.StatusInternalServerError, wg.Code)

		// Health
		hRepo := NewStudentHealthRepository(db)
		wh := httptest.NewRecorder()
		ch, _ := gin.CreateTestContext(wh)
		ch.Params = gin.Params{{Key: "id", Value: healthID}}
		ch.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/student-health/"+healthID, nil)
		ch.Set("role", "admin")
		ch.Set("school_id", &schoolID)
		hRepo.Delete(ch)
		assert.Equal(t, http.StatusInternalServerError, wh.Code)

		// AssessmentGroup
		agRepo := NewAssessmentGroupRepository(db)
		wa := httptest.NewRecorder()
		ca, _ := gin.CreateTestContext(wa)
		ca.Params = gin.Params{{Key: "id", Value: groupID}}
		ca.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/assessment-groups/"+groupID, nil)
		ca.Set("role", "admin")
		ca.Set("school_id", &schoolID)
		agRepo.DeleteAssessmentGroup(ca)
		assert.Equal(t, http.StatusInternalServerError, wa.Code)

		// School
		sRepo := NewSchoolRepository(db)
		ws := httptest.NewRecorder()
		cs, _ := gin.CreateTestContext(ws)
		cs.Params = gin.Params{{Key: "id", Value: schoolID}}
		cs.Request = httptest.NewRequest(http.MethodDelete, "/api/v1/schools/"+schoolID, nil)
		cs.Set("role", "super_admin")
		sRepo.DeleteSchool(cs)
		assert.Equal(t, http.StatusInternalServerError, ws.Code)
	})
}

func TestRawSQLAndJoinScopingExcludesSoftDeleted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	rootID := "22222222-0000-0000-0000-000000000001"
	classID := "33333333-0000-0000-0000-000000000001"
	atID := "44444444-0000-0000-0000-000000000001"
	teacherID := "55555555-0000-0000-0000-000000000001"

	t.Run("cascadeAssessmentTypeToDescendants_scopes_deleted_at_is_null", func(t *testing.T) {
		var execs []recordedQuery
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{}, nil, nil
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})
		assert.NoError(t, cascadeAssessmentTypeToDescendants(db, rootID, &atID))
		if !assert.Len(t, execs, 1) {
			t.FailNow()
		}
		sql := execs[0].SQL
		assert.Contains(t, sql, "WHERE parent_id = $1 AND deleted_at IS NULL")
		assert.Contains(t, sql, "WHERE b.deleted_at IS NULL")
		assert.Contains(t, sql, "WHERE deleted_at IS NULL AND id IN (SELECT id FROM tree)")
	})

	t.Run("syncSchoolPrincipalIdentity_scopes_deleted_at_is_null", func(t *testing.T) {
		var execs []recordedQuery
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{}, nil, nil
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})
		assert.NoError(t, syncSchoolPrincipalIdentity(db, schoolID, teacherID, "Kepsek", "123"))
		if !assert.Len(t, execs, 1) {
			t.FailNow()
		}
		assert.Contains(t, execs[0].SQL, "AND deleted_at IS NULL")
	})

	t.Run("FindEnrollments_joins_active_students_for_both_count_and_find", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, "count(*)") {
				return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
			}
			return []string{"id"}, nil, nil
		})
		ctx := context.Background()
		repo := NewEnrollmentRepository(db, &ctx)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/enrollments", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.FindEnrollments(c)
		assert.Equal(t, http.StatusOK, w.Code)
		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "student_enrollments"`) {
				assert.Contains(t, q.SQL, "JOIN students ON students.id = student_enrollments.student_id AND students.deleted_at IS NULL")
			}
		}
	})

	t.Run("assessment_group_scope_joins_active_assessment_groups", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{}, nil, nil
		})
		_, err := resolveClassAssignedScope(db, schoolID, classID, 1, true)
		assert.NoError(t, err)
		_, err = batchResolveClassScopes(db, &schoolID, []models.Class{{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: classID}, SchoolID: &schoolID}}, 1, true)
		assert.NoError(t, err)

		hits := 0
		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `JOIN assessment_groups ag`) {
				hits++
				assert.Contains(t, q.SQL, "AND ag.deleted_at IS NULL")
			}
		}
		assert.Equal(t, 2, hits)
	})

	t.Run("assessmentTypeUsage_excludes_soft_deleted_books_in_subquery", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, _ string, _ []interface{}) ([]string, [][]driver.Value, error) {
			return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
		})
		ctx := context.Background()
		repo := NewAssessmentTypeRepository(db, &ctx)
		_, err := repo.assessmentTypeUsage(atID)
		assert.NoError(t, err)

		var sawSubquery bool
		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "grades"`) {
				sawSubquery = true
				assert.Contains(t, q.SQL, "SELECT id FROM books WHERE assessment_type_id =")
				assert.Contains(t, q.SQL, "AND deleted_at IS NULL")
			}
		}
		assert.True(t, sawSubquery)
	})

	t.Run("FindGrades_Evidences_Narratives_join_active_books_and_students", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, "count(*)") {
				return []string{"count"}, [][]driver.Value{{int64(0)}}, nil
			}
			return []string{"id"}, nil, nil
		})
		ctx := context.Background()
		gRepo := NewGradeRepository(db, &ctx)
		eRepo := NewStudentEvidenceRepository(db)
		nRepo := NewDevelopmentNarrativeRepository(db)

		for _, tc := range []struct {
			name string
			call func(*gin.Context)
			url  string
		}{
			{"grades", gRepo.FindGrades, "/api/v1/grades"},
			{"evidences", eRepo.List, "/api/v1/student-evidences"},
			{"narratives", nRepo.List, "/api/v1/development-narratives?student_id=" + rootID + "&academic_year=2026/2027&semester=1"},
		} {
			drv.resetQueries()
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodGet, tc.url, nil)
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			tc.call(c)
			assert.Equal(t, http.StatusOK, w.Code, tc.name)

			var sawBookJoin, sawStudentJoin bool
			for _, q := range drv.snapshotQueries() {
				if strings.Contains(q.SQL, "JOIN books b ON b.id =") && strings.Contains(q.SQL, "b.deleted_at IS NULL") {
					sawBookJoin = true
				}
				if strings.Contains(q.SQL, "JOIN students st ON st.id =") && strings.Contains(q.SQL, "st.deleted_at IS NULL") {
					sawStudentJoin = true
				}
			}
			assert.True(t, sawBookJoin, "%s must join active books", tc.name)
			assert.True(t, sawStudentJoin, "%s must join active students", tc.name)
		}
	})
}

func TestAggregationsExcludeSoftDeletedStudentsAndBooks(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classA := "22222222-0000-0000-0000-000000000001"
	sActive := "aaaaaaaa-0000-0000-0000-000000000001"
	sDeleted := "aaaaaaaa-0000-0000-0000-000000000002"
	elemID := "eeeeeeee-0000-0000-0000-000000000001"
	leaf1 := "bbbbbbbb-0000-0000-0000-000000000001"

	responder := func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "academic_years"`):
			return []string{"id", "year", "is_active"}, [][]driver.Value{{"ay-1", "2026/2027", true}}, nil
		case strings.Contains(query, `FROM "semesters"`):
			return []string{"id", "order_no", "is_active"}, [][]driver.Value{{"sem-1", int64(1), true}}, nil
		case strings.Contains(query, `FROM "classes"`):
			return []string{"id", "school_id", "name", "level"}, [][]driver.Value{{classA, schoolID, "Kelompok A1", "TK-A"}}, nil
		case strings.Contains(query, `FROM "books"`):
			return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
				{elemID, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
				{leaf1, schoolID, elemID, "Berdoa", "foundation_element", "indicator", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "assessment_group_subjects"`):
			if strings.Contains(query, "DISTINCT ag.class_id") {
				return []string{"class_id", "book_id"}, [][]driver.Value{{classA, elemID}, {classA, leaf1}}, nil
			}
			return []string{"book_id"}, [][]driver.Value{{elemID}, {leaf1}}, nil
		case strings.Contains(query, `FROM "student_enrollments"`):
			// Enrollment still exists for sDeleted, but Student query returns only sActive
			return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}, [][]driver.Value{
				{"e1", schoolID, sActive, classA, "2026/2027", int64(1), true},
				{"e2", schoolID, sDeleted, classA, "2026/2027", int64(1), true},
			}, nil
		case strings.Contains(query, `FROM "students"`):
			// sDeleted has deleted_at IS NOT NULL so it is NOT returned!
			return []string{"id", "nama", "nisn", "class_id", "school_id"}, [][]driver.Value{
				{sActive, "Aisyah", "001", classA, schoolID},
			}, nil
		case strings.Contains(query, `FROM "grades"`) && strings.Contains(query, "GROUP BY"):
			return []string{"academic_year", "semester", "avg_final", "count"}, nil, nil
		case strings.Contains(query, `FROM "grades"`):
			return []string{"student_id", "book_id", "final_score"}, [][]driver.Value{{sActive, leaf1, "BSH"}}, nil
		case strings.Contains(query, `FROM "student_evidences"`):
			return []string{"student_id", "count"}, nil, nil
		case strings.Contains(query, `FROM "student_health_examinations"`):
			return []string{"student_id"}, [][]driver.Value{{sActive}}, nil
		case strings.Contains(query, `FROM "attendances"`):
			return []string{"student_id"}, [][]driver.Value{{sActive}}, nil
		case strings.Contains(query, `FROM "report_notes"`):
			return []string{"student_id"}, [][]driver.Value{{sActive}}, nil
		case strings.Contains(query, `FROM "development_narratives"`):
			return []string{"student_id", "count"}, [][]driver.Value{{sActive, int64(1)}}, nil
		case strings.Contains(query, `FROM "schools"`):
			if strings.Contains(query, "has_headmaster_sign") {
				return []string{
					"id", "name", "code", "npsn", "nsm", "unit_type", "phone",
					"province", "postal_code", "foundation", "report_place", "report_date",
					"address", "principal_name", "has_headmaster_sign", "has_school_stamp",
				}, [][]driver.Value{
					{schoolID, "TK A", "TKA", "123", "", "TK", "081", "Jateng", "51314", "Y", "Kendal", "2026-12-20", "Jl", "Kepsek", true, true},
				}, nil
			}
			return []string{"id", "name", "code", "npsn", "unit_type", "phone", "province", "postal_code", "foundation", "address", "principal_name", "report_place", "report_date"}, [][]driver.Value{
				{schoolID, "TK A", "TKA", "123", "TK", "081", "Jateng", "51314", "Y", "Jl", "Kepsek", "Kendal", "2026-12-20"},
			}, nil
		default:
			return []string{}, nil, nil
		}
	}

	// 1. Dashboard summary skips soft-deleted student
	db1, drv1 := openScriptedGormDB(t, responder)
	dRepo := NewDashboardRepository(db1)
	w1 := httptest.NewRecorder()
	c1, _ := gin.CreateTestContext(w1)
	c1.Request = httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary?academic_year=2026/2027&semester=1", nil)
	c1.Set("role", "admin")
	c1.Set("school_id", &schoolID)
	dRepo.Summary(c1)
	assert.Equal(t, http.StatusOK, w1.Code)
	var dashResp struct{ Data dashboardSummaryResponse `json:"data"` }
	assert.NoError(t, json.Unmarshal(w1.Body.Bytes(), &dashResp))
	assert.Equal(t, int64(1), dashResp.Data.Totals.Students, "soft-deleted student must be excluded")
	for _, q := range drv1.snapshotQueries() {
		if strings.Contains(q.SQL, `FROM "development_narratives"`) || strings.Contains(q.SQL, `FROM "student_evidences"`) {
			assert.Contains(t, q.SQL, "JOIN books b ON b.id =")
			assert.Contains(t, q.SQL, "b.deleted_at IS NULL")
		}
	}

	// 2. Report summary skips soft-deleted student
	db2, drv2 := openScriptedGormDB(t, responder)
	rsRepo := NewReportSummaryRepository(db2)
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/summary?academic_year=2026/2027&semester=1", nil)
	c2.Set("role", "admin")
	c2.Set("school_id", &schoolID)
	rsRepo.Summary(c2)
	assert.Equal(t, http.StatusOK, w2.Code)
	var sumResp struct{ Data reportSummaryResponse `json:"data"` }
	assert.NoError(t, json.Unmarshal(w2.Body.Bytes(), &sumResp))
	assert.Equal(t, 1, sumResp.Data.Totals["students"])
	assert.Len(t, sumResp.Data.Students, 1)
	assert.Equal(t, sActive, sumResp.Data.Students[0].StudentID)
	for _, q := range drv2.snapshotQueries() {
		if strings.Contains(q.SQL, `FROM "development_narratives"`) {
			assert.Contains(t, q.SQL, "JOIN books b ON b.id =")
			assert.Contains(t, q.SQL, "b.deleted_at IS NULL")
		}
	}

	// 3. Report checklist skips soft-deleted student
	db3, drv3 := openScriptedGormDB(t, responder)
	checklist, err := buildReportChecklist(db3, &schoolID, classA, "2026/2027", 1)
	assert.NoError(t, err)
	assert.Equal(t, 1, checklist.Total)
	if !assert.Len(t, checklist.Students, 1) {
		t.FailNow()
	}
	assert.Equal(t, sActive, checklist.Students[0].StudentID)
	for _, q := range drv3.snapshotQueries() {
		if strings.Contains(q.SQL, `FROM "development_narratives"`) {
			assert.Contains(t, q.SQL, "JOIN books b ON b.id =")
			assert.Contains(t, q.SQL, "b.deleted_at IS NULL")
		}
	}
}

func TestFinalizedReportSnapshotFallsBackWhenLiveSchoolSoftDeleted(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "aaaaaaaa-0000-0000-0000-000000000001"
	frozenView := reportView{
		StudentName:            "Aisyah",
		SchoolName:             "TK Frozen",
		SchoolLogo:             "data:image/png;base64,FROZENLOGO",
		ReportWatermarkEnabled: true,
		ReportStatus:           string(models.ReportCardFinalized),
		FinalizedAtStr:         "2026-12-01 10:00",
	}
	snapBytes, err := json.Marshal(frozenView)
	if !assert.NoError(t, err) {
		t.FailNow()
	}

	db, _ := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "students"`):
			return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Aisyah"}}, nil
		case strings.Contains(query, `FROM "report_cards"`):
			return []string{"id", "school_id", "student_id", "semester", "academic_year", "status", "snapshot"}, [][]driver.Value{
				{"rc-1", schoolID, studentID, int64(1), "2026/2027", "finalized", snapBytes},
			}, nil
		case strings.Contains(query, `FROM "schools"`):
			// Simulate soft-deleted school: 0 rows returned!
			return []string{"logo", "report_watermark_enabled"}, nil, nil
		default:
			return []string{}, nil, nil
		}
	})

	repo := NewReportRepository(db)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
	c.Set("role", "admin")
	c.Set("school_id", &schoolID)

	view, code, err := repo.buildReportView(studentID, c)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, code)
	assert.Equal(t, "TK Frozen", view.SchoolName)
	assert.Equal(t, "data:image/png;base64,FROZENLOGO", view.SchoolLogo)
	assert.True(t, view.ReportWatermarkEnabled)
	assert.Equal(t, string(models.ReportCardFinalized), view.ReportStatus)
	_ = time.Now()
}

func TestDeleteTeacher_ClearsHomeroomAndBookTeachers_And_DeleteInactiveAcademic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	teacherID := "22222222-2222-2222-2222-222222222222"
	ayID := "33333333-3333-3333-3333-333333333333"
	semID := "44444444-4444-4444-4444-444444444444"

	t.Run("DeleteTeacher_clears_classes_homeroom_and_books_teacher_id", func(t *testing.T) {
		var execs []recordedQuery
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "users"`) {
				return []string{"id", "school_id", "username", "role"}, [][]driver.Value{{teacherID, schoolID, "guru.a", "guru"}}, nil
			}
			return []string{}, nil, nil
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		ctx := context.Background()
		repo := NewUserRepository(db, &ctx)
		w := httptest.NewRecorder()
		router := gin.New()
		router.DELETE("/api/v1/teachers/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			repo.DeleteTeacher(c)
		})
		router.ServeHTTP(w, httptest.NewRequest(http.MethodDelete, "/api/v1/teachers/"+teacherID, nil))
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var clearedClass, clearedBook, softDeletedUser bool
		for _, ex := range execs {
			if strings.Contains(ex.SQL, `UPDATE "classes" SET "homeroom_teacher_id"=`) {
				clearedClass = true
			}
			if strings.Contains(ex.SQL, `UPDATE "books" SET "teacher_id"=`) {
				clearedBook = true
			}
			if strings.Contains(ex.SQL, `UPDATE "users" SET "deleted_at"`) {
				softDeletedUser = true
			}
		}
		assert.True(t, clearedClass && clearedBook && softDeletedUser)
	})

	t.Run("DeleteAcademicYear_and_DeleteSemester_soft_delete_when_inactive", func(t *testing.T) {
		var execs []recordedQuery
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "academic_years"`) {
				return []string{"id", "school_id", "year", "is_active"}, [][]driver.Value{{ayID, schoolID, "2025/2026", false}}, nil
			}
			if strings.Contains(query, `FROM "semesters"`) {
				return []string{"id", "school_id", "name", "order_no", "is_active"}, [][]driver.Value{{semID, schoolID, "Genap", int64(2), false}}, nil
			}
			return []string{}, nil, nil
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		repo := NewAcademicRepository(db)
		router := gin.New()
		router.DELETE("/api/v1/academic-years/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			repo.DeleteAcademicYear(c)
		})
		router.DELETE("/api/v1/semesters/:id", func(c *gin.Context) {
			c.Set("role", "admin")
			c.Set("school_id", &schoolID)
			repo.DeleteSemester(c)
		})

		w1 := httptest.NewRecorder()
		router.ServeHTTP(w1, httptest.NewRequest(http.MethodDelete, "/api/v1/academic-years/"+ayID, nil))
		assert.Equal(t, http.StatusNoContent, w1.Code)

		w2 := httptest.NewRecorder()
		router.ServeHTTP(w2, httptest.NewRequest(http.MethodDelete, "/api/v1/semesters/"+semID, nil))
		assert.Equal(t, http.StatusNoContent, w2.Code)

		var sawAY, sawSem bool
		for _, ex := range execs {
			if strings.Contains(ex.SQL, `UPDATE "academic_years" SET "deleted_at"`) {
				sawAY = true
			}
			if strings.Contains(ex.SQL, `UPDATE "semesters" SET "deleted_at"`) {
				sawSem = true
			}
		}
		assert.True(t, sawAY && sawSem)
	})
}

func TestRecreateAfterSoftDelete_QueriesActiveScopeAndUpsertsCleanly(t *testing.T) {
	gin.SetMode(gin.TestMode)
	schoolID := "11111111-1111-1111-1111-111111111111"
	studentID := "aaaaaaaa-0000-0000-0000-000000000001"
	enrollID := "eeeeeeee-0000-0000-0000-000000000001"
	classID := "22222222-0000-0000-0000-000000000001"
	groupID := "33333333-0000-0000-0000-000000000001"
	bookID := "bbbbbbbb-0000-0000-0000-000000000001"

	t.Run("UpsertAttendance_and_ReportNote_recreate_when_prior_soft_deleted", func(t *testing.T) {
		var execs []recordedQuery
		db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "students"`):
				return []string{"id", "school_id", "nama"}, [][]driver.Value{{studentID, schoolID, "Aisyah"}}, nil
			case strings.Contains(query, `FROM "student_enrollments"`):
				return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester"}, [][]driver.Value{{enrollID, schoolID, studentID, classID, "2026/2027", int64(1)}}, nil
			default:
				// report_cards, attendances, report_notes return 0 rows (simulating soft-deleted prior records!)
				return []string{}, nil, nil
			}
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		ctx := context.Background()
		attRepo := NewAttendanceRepository(db, &ctx)
		noteRepo := NewReportNoteRepository(db, &ctx)

		wAtt := httptest.NewRecorder()
		cAtt, _ := gin.CreateTestContext(wAtt)
		cAtt.Request = httptest.NewRequest(http.MethodPut, "/api/v1/attendances", strings.NewReader(`{"student_id":"`+studentID+`","semester":1,"academic_year":"2026/2027","present_days":100}`))
		cAtt.Request.Header.Set("Content-Type", "application/json")
		cAtt.Set("role", "admin")
		cAtt.Set("school_id", &schoolID)
		attRepo.UpsertAttendance(cAtt)
		assert.Equal(t, http.StatusCreated, wAtt.Code, wAtt.Body.String())

		wNote := httptest.NewRecorder()
		cNote, _ := gin.CreateTestContext(wNote)
		cNote.Request = httptest.NewRequest(http.MethodPut, "/api/v1/report-notes", strings.NewReader(`{"student_id":"`+studentID+`","semester":1,"academic_year":"2026/2027","homeroom_comment":"Bagus sekali"}`))
		cNote.Request.Header.Set("Content-Type", "application/json")
		cNote.Set("role", "admin")
		cNote.Set("school_id", &schoolID)
		noteRepo.UpsertReportNote(cNote)
		assert.Equal(t, http.StatusCreated, wNote.Code, wNote.Body.String())

		var attLookupHasDeletedAt, noteLookupHasDeletedAt bool
		for _, q := range drv.queries {
			if strings.Contains(q.SQL, `FROM "attendances"`) && strings.Contains(q.SQL, `"attendances"."deleted_at" IS NULL`) {
				attLookupHasDeletedAt = true
			}
			if strings.Contains(q.SQL, `FROM "report_notes"`) && strings.Contains(q.SQL, `"report_notes"."deleted_at" IS NULL`) {
				noteLookupHasDeletedAt = true
			}
		}
		assert.True(t, attLookupHasDeletedAt && noteLookupHasDeletedAt)

		var sawAttInsert, sawNoteInsert bool
		for _, ex := range append(append([]recordedQuery(nil), drv.queries...), execs...) {
			if strings.Contains(ex.SQL, `INSERT INTO "attendances"`) {
				sawAttInsert = true
			}
			if strings.Contains(ex.SQL, `INSERT INTO "report_notes"`) {
				sawNoteInsert = true
			}
		}
		assert.True(t, sawAttInsert && sawNoteInsert)
	})

	t.Run("AssignSubjectsToGroup_soft_deletes_old_and_reinserts_book", func(t *testing.T) {
		var execs []recordedQuery
		db, _ := openRWScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "assessment_groups"`):
				return []string{"id", "school_id", "class_id", "name"}, [][]driver.Value{{groupID, schoolID, classID, "Grup A"}}, nil
			case strings.Contains(query, `FROM "books"`):
				return []string{"id", "school_id", "title", "node_type"}, [][]driver.Value{{bookID, schoolID, "TP 1", "learning_objective"}}, nil
			default:
				return []string{}, nil, nil
			}
		}, func(_ context.Context, query string, args []interface{}) error {
			execs = append(execs, recordedQuery{SQL: query, Args: args})
			return nil
		})

		agRepo := NewAssessmentGroupRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Params = gin.Params{{Key: "id", Value: groupID}}
		c.Request = httptest.NewRequest(http.MethodPut, "/api/v1/assessment-groups/"+groupID+"/subjects", strings.NewReader(`{"book_ids":["`+bookID+`"]}`))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		agRepo.AssignSubjectsToGroup(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())

		var softDeletedOld, reinserted bool
		for _, ex := range execs {
			if strings.Contains(ex.SQL, `UPDATE "assessment_group_subjects" SET "deleted_at"`) {
				softDeletedOld = true
			}
			if strings.Contains(ex.SQL, `INSERT INTO "assessment_group_subjects"`) {
				reinserted = true
			}
		}
		assert.True(t, softDeletedOld && reinserted)
	})
}

func TestBuildReportView_ExcludesDeletedBookNarrativeWithoutGroups_And_GradeCompletenessJoinsStudents(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolID := "11111111-1111-1111-1111-111111111111"
	classID := "22222222-0000-0000-0000-000000000001"
	studentID := "aaaaaaaa-0000-0000-0000-000000000001"
	activeRoot := "eeeeeeee-0000-0000-0000-000000000001"
	activeLeaf := "bbbbbbbb-0000-0000-0000-000000000001"
	deletedRoot := "eeeeeeee-0000-0000-0000-000000000099"

	t.Run("buildReportView_skips_deleted_book_narrative_when_HasConfiguredGroups_is_false", func(t *testing.T) {
		db, _ := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			switch {
			case strings.Contains(query, `FROM "students"`):
				return []string{"id", "school_id", "class_id", "nama"}, [][]driver.Value{{studentID, schoolID, classID, "Aisyah"}}, nil
			case strings.Contains(query, `FROM "student_enrollments"`):
				return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester"}, [][]driver.Value{
					{"enr-1", schoolID, studentID, classID, "2026/2027", int64(1)},
				}, nil
			case strings.Contains(query, `FROM "classes"`):
				return []string{"id", "school_id", "name"}, [][]driver.Value{{classID, schoolID, "Kelompok A"}}, nil
			case strings.Contains(query, `FROM "books"`):
				// Only activeRoot & activeLeaf exist; deletedRoot was soft-deleted
				return []string{"id", "school_id", "parent_id", "title", "category", "node_type", "semester", "report_visible"}, [][]driver.Value{
					{activeRoot, schoolID, nil, "Nilai Agama", "foundation_element", "element", int64(0), true},
					{activeLeaf, schoolID, activeRoot, "Berdoa", "foundation_element", "indicator", int64(1), true},
				}, nil
			case strings.Contains(query, `FROM "assessment_group_subjects"`):
				// 0 rows -> HasConfiguredGroups == false!
				return []string{"book_id"}, nil, nil
			case strings.Contains(query, `FROM "grades"`):
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "final_score"}, [][]driver.Value{
					{"g-1", schoolID, studentID, activeLeaf, "2026/2027", int64(1), "BSH"},
				}, nil
			case strings.Contains(query, `FROM "development_narratives"`):
				// Both activeRoot and deletedRoot have saved narratives; deletedRoot must NOT render "Elemen Perkembangan"
				return []string{"id", "school_id", "student_id", "book_id", "academic_year", "semester", "generated_text", "final_text", "status"}, [][]driver.Value{
					{"nar-active", schoolID, studentID, activeRoot, "2026/2027", int64(1), "Narasi aktif.", "Narasi aktif.", "generated"},
					{"nar-deleted", schoolID, studentID, deletedRoot, "2026/2027", int64(1), "Narasi buku terhapus.", "Narasi buku terhapus.", "generated"},
				}, nil
			case strings.Contains(query, `FROM "schools"`):
				return []string{"id", "name", "code"}, [][]driver.Value{{schoolID, "TK A", "TKA"}}, nil
			default:
				return []string{}, nil, nil
			}
		})

		repo := NewReportRepository(db)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/reports/students/"+studentID+"/preview?academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		view, code, err := repo.buildReportView(studentID, c)
		assert.NoError(t, err)
		assert.Equal(t, http.StatusOK, code)
		assert.Len(t, view.Narratives, 1)
		assert.Equal(t, "Nilai Agama", view.Narratives[0].ElementName)
		for _, nar := range view.Narratives {
			assert.NotEqual(t, "Elemen Perkembangan", nar.ElementName)
			assert.NotContains(t, nar.Text, "Narasi buku terhapus.")
		}
	})

	t.Run("GradeCompleteness_joins_active_students", func(t *testing.T) {
		db, drv := openScriptedGormDB(t, func(_ context.Context, query string, _ []interface{}) ([]string, [][]driver.Value, error) {
			if strings.Contains(query, `FROM "classes"`) {
				return []string{"id", "school_id"}, [][]driver.Value{{classID, schoolID}}, nil
			}
			return []string{}, nil, nil
		})
		ctx := context.Background()
		repo := NewGradeRepository(db, &ctx)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/grades/completeness?class_id="+classID+"&academic_year=2026/2027&semester=1", nil)
		c.Set("role", "admin")
		c.Set("school_id", &schoolID)

		repo.GradeCompleteness(c)
		assert.Equal(t, http.StatusOK, w.Code)

		var sawStudentJoin bool
		for _, q := range drv.snapshotQueries() {
			if strings.Contains(q.SQL, `FROM "student_enrollments"`) {
				assert.Contains(t, q.SQL, "JOIN students ON students.id = student_enrollments.student_id AND students.deleted_at IS NULL")
				sawStudentJoin = true
			}
		}
		assert.True(t, sawStudentJoin)
	})
}
