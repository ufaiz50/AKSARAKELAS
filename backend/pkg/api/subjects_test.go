package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

type subjectTestStore struct {
	mu      sync.Mutex
	books   []models.Book
	users   []models.User
	queries []recordedQuery
}

func (s *subjectTestStore) record(query string, args []interface{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cp := append([]interface{}(nil), args...)
	s.queries = append(s.queries, recordedQuery{SQL: query, Args: cp})
}

type subjectSQLDriver struct {
	store *subjectTestStore
}

func (d *subjectSQLDriver) Connect(context.Context) (driver.Conn, error) {
	return &subjectSQLConn{store: d.store}, nil
}
func (d *subjectSQLDriver) Driver() driver.Driver { return d }
func (d *subjectSQLDriver) Open(string) (driver.Conn, error) {
	return &subjectSQLConn{store: d.store}, nil
}

type subjectSQLConn struct {
	store *subjectTestStore
}

func (c *subjectSQLConn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("not used") }
func (c *subjectSQLConn) Close() error                        { return nil }
func (c *subjectSQLConn) Begin() (driver.Tx, error)           { return nil, fmt.Errorf("not used") }

func toInterfaceArgs(named []driver.NamedValue) []interface{} {
	args := make([]interface{}, len(named))
	for i, nv := range named {
		args[i] = nv.Value
	}
	return args
}

func (c *subjectSQLConn) ExecContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := toInterfaceArgs(namedArgs)
	c.store.record(query, args)

	if strings.HasPrefix(strings.TrimSpace(query), `UPDATE "books" SET`) {
		c.store.applyBookUpdate(query, args)
	} else if strings.HasPrefix(strings.TrimSpace(query), `INSERT INTO "books"`) {
		c.store.insertBook(query, args)
	}
	return driver.RowsAffected(1), nil
}

func (c *subjectSQLConn) QueryContext(ctx context.Context, query string, namedArgs []driver.NamedValue) (driver.Rows, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	args := toInterfaceArgs(namedArgs)
	c.store.record(query, args)

	switch {
	case strings.HasPrefix(strings.TrimSpace(query), `INSERT INTO "books"`):
		id := c.store.insertBook(query, args)
		return &sliceDriverRows{
			cols: []string{"id"},
			rows: [][]driver.Value{{id}},
		}, nil

	case strings.Contains(query, `COALESCE(MAX(order_no), 0)`):
		return &sliceDriverRows{
			cols: []string{"coalesce"},
			rows: [][]driver.Value{{int64(0)}},
		}, nil

	case strings.Contains(query, `count(*)`):
		c.store.mu.Lock()
		matched := c.store.matchBooks(query, args)
		c.store.mu.Unlock()
		return &sliceDriverRows{
			cols: []string{"count"},
			rows: [][]driver.Value{{int64(len(matched))}},
		}, nil

	case strings.Contains(query, `FROM "books"`):
		c.store.mu.Lock()
		matched := c.store.matchBooks(query, args)
		c.store.mu.Unlock()
		cols := []string{
			"id", "title", "author", "school_id", "parent_id", "reference_id",
			"teacher_id", "assessment_type_id", "code", "category", "node_type",
			"order_no", "semester", "phase", "report_visible", "narrative_template",
			"created_at", "updated_at",
		}
		rows := make([][]driver.Value, 0, len(matched))
		for _, b := range matched {
			rows = append(rows, []driver.Value{
				b.ID, b.Title, b.Author, nullableStrVal(b.SchoolID), nullableStrVal(b.ParentID),
				nullableStrVal(b.ReferenceID), nullableStrVal(b.TeacherID), nullableStrVal(b.AssessmentTypeID),
				b.Code, b.Category, b.NodeType, int64(b.OrderNo), int64(b.Semester),
				b.Phase, b.ReportVisible, b.NarrativeTemplate, b.CreatedAt, b.UpdatedAt,
			})
		}
		return &sliceDriverRows{cols: cols, rows: rows}, nil

	case strings.Contains(query, `FROM "users"`):
		c.store.mu.Lock()
		matched := c.store.matchUsers(query, args)
		c.store.mu.Unlock()
		cols := []string{"id", "username", "school_id", "role", "nama_lengkap"}
		rows := make([][]driver.Value, 0, len(matched))
		for _, u := range matched {
			rows = append(rows, []driver.Value{
				u.ID, u.Username, nullableStrVal(u.SchoolID), u.Role, u.NamaLengkap,
			})
		}
		return &sliceDriverRows{cols: cols, rows: rows}, nil

	case strings.Contains(query, `FROM "schools"`):
		return &sliceDriverRows{cols: []string{"id", "name"}, rows: nil}, nil

	case strings.Contains(query, `FROM "assessment_types"`):
		return &sliceDriverRows{cols: []string{"id", "name"}, rows: nil}, nil

	default:
		return &sliceDriverRows{cols: []string{"id"}, rows: nil}, nil
	}
}

func nullableStrVal(p *string) driver.Value {
	if p == nil {
		return nil
	}
	return *p
}

func parseSetAssignments(query string) []string {
	setIdx := strings.Index(query, " SET ")
	whereIdx := strings.Index(query, " WHERE ")
	if setIdx < 0 || whereIdx < 0 || whereIdx <= setIdx+5 {
		return nil
	}
	setClause := query[setIdx+5 : whereIdx]
	parts := strings.Split(setClause, ",")
	cols := make([]string, 0, len(parts))
	for _, p := range parts {
		eq := strings.Index(p, "=")
		if eq < 0 {
			continue
		}
		col := strings.TrimSpace(p[:eq])
		col = strings.Trim(col, `"`)
		cols = append(cols, col)
	}
	return cols
}

func parseInsertColumns(query string) []string {
	open := strings.Index(query, "(")
	close := strings.Index(query, ") VALUES")
	if open < 0 || close < 0 || close <= open {
		return nil
	}
	raw := query[open+1 : close]
	parts := strings.Split(raw, ",")
	cols := make([]string, 0, len(parts))
	for _, p := range parts {
		cols = append(cols, strings.Trim(strings.TrimSpace(p), `"`))
	}
	return cols
}

func argToOptStr(v interface{}) *string {
	if v == nil {
		return nil
	}
	switch x := v.(type) {
	case string:
		s := x
		return &s
	case []byte:
		s := string(x)
		return &s
	default:
		s := fmt.Sprintf("%v", x)
		return &s
	}
}

func (s *subjectTestStore) insertBook(query string, args []interface{}) string {
	cols := parseInsertColumns(query)
	now := time.Now().UTC()
	b := models.Book{CreatedAt: now, UpdatedAt: now}
	for i, col := range cols {
		if i >= len(args) {
			break
		}
		v := args[i]
		switch col {
		case "id":
			if sp := argToOptStr(v); sp != nil {
				b.ID = *sp
			}
		case "title":
			if sp := argToOptStr(v); sp != nil {
				b.Title = *sp
			}
		case "author":
			if sp := argToOptStr(v); sp != nil {
				b.Author = *sp
			}
		case "school_id":
			b.SchoolID = argToOptStr(v)
		case "parent_id":
			b.ParentID = argToOptStr(v)
		case "reference_id":
			b.ReferenceID = argToOptStr(v)
		case "teacher_id":
			b.TeacherID = argToOptStr(v)
		case "assessment_type_id":
			b.AssessmentTypeID = argToOptStr(v)
		case "code":
			if sp := argToOptStr(v); sp != nil {
				b.Code = *sp
			}
		case "category":
			if sp := argToOptStr(v); sp != nil {
				b.Category = *sp
			}
		case "node_type":
			if sp := argToOptStr(v); sp != nil {
				b.NodeType = *sp
			}
		case "order_no":
			if n, ok := v.(int64); ok {
				b.OrderNo = int(n)
			}
		case "semester":
			if n, ok := v.(int64); ok {
				b.Semester = int(n)
			}
		case "phase":
			if sp := argToOptStr(v); sp != nil {
				b.Phase = *sp
			}
		case "report_visible":
			if bv, ok := v.(bool); ok {
				b.ReportVisible = bv
			}
		case "narrative_template":
			if sp := argToOptStr(v); sp != nil {
				b.NarrativeTemplate = *sp
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.books = append(s.books, b)
	return b.ID
}

func (s *subjectTestStore) applyBookUpdate(query string, args []interface{}) {
	cols := parseSetAssignments(query)
	if len(args) <= len(cols) {
		return
	}
	// Last arg in WHERE "id" = $N
	targetID := strArg(args[len(args)-1])

	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.books {
		if s.books[idx].ID != targetID {
			continue
		}
		for i, col := range cols {
			if i >= len(args) {
				break
			}
			v := args[i]
			switch col {
			case "title":
				if sp := argToOptStr(v); sp != nil {
					s.books[idx].Title = *sp
				}
			case "author":
				if sp := argToOptStr(v); sp != nil {
					s.books[idx].Author = *sp
				}
			case "school_id":
				s.books[idx].SchoolID = argToOptStr(v)
			case "parent_id":
				s.books[idx].ParentID = argToOptStr(v)
			case "reference_id":
				s.books[idx].ReferenceID = argToOptStr(v)
			case "teacher_id":
				s.books[idx].TeacherID = argToOptStr(v)
			case "assessment_type_id":
				s.books[idx].AssessmentTypeID = argToOptStr(v)
			case "category":
				if sp := argToOptStr(v); sp != nil {
					s.books[idx].Category = *sp
				}
			case "node_type":
				if sp := argToOptStr(v); sp != nil {
					s.books[idx].NodeType = *sp
				}
			}
		}
	}
}

func extractWhereValues(query string, args []interface{}) map[string][]string {
	whereIdx := strings.Index(query, " WHERE ")
	if whereIdx < 0 {
		return nil
	}
	wherePart := query[whereIdx+7:]
	// Count placeholders before WHERE to align args
	prefix := query[:whereIdx]
	argOffset := strings.Count(prefix, "$")

	result := make(map[string][]string)
	// Strip ORDER BY / LIMIT / OFFSET
	for _, stop := range []string{" ORDER BY ", " LIMIT ", " OFFSET "} {
		if idx := strings.Index(wherePart, stop); idx >= 0 {
			wherePart = wherePart[:idx]
		}
	}
	conds := strings.Split(wherePart, " AND ")
	for _, cond := range conds {
		cond = strings.TrimSpace(cond)
		cond = strings.Trim(cond, "()")
		eqIdx := strings.Index(cond, "=")
		inIdx := strings.Index(cond, " IN ")
		if eqIdx > 0 {
			col := strings.TrimSpace(cond[:eqIdx])
			col = strings.Trim(col, `"() `)
			if dot := strings.LastIndex(col, "."); dot >= 0 {
				col = strings.Trim(col[dot+1:], `"() `)
			}
			ph := strings.Count(cond, "$")
			if ph > 0 && argOffset < len(args) {
				result[col] = append(result[col], strArg(args[argOffset]))
				argOffset += ph
			}
		} else if inIdx > 0 {
			col := strings.TrimSpace(cond[:inIdx])
			col = strings.Trim(col, `"() `)
			if dot := strings.LastIndex(col, "."); dot >= 0 {
				col = strings.Trim(col[dot+1:], `"() `)
			}
			ph := strings.Count(cond, "$")
			for k := 0; k < ph && argOffset < len(args); k++ {
				result[col] = append(result[col], strArg(args[argOffset]))
				argOffset++
			}
		} else {
			argOffset += strings.Count(cond, "$")
		}
	}
	return result
}

func (s *subjectTestStore) matchBooks(query string, args []interface{}) []models.Book {
	filters := extractWhereValues(query, args)
	var out []models.Book
	for _, b := range s.books {
		if ids, ok := filters["id"]; ok && !stringInSlice(b.ID, ids) {
			continue
		}
		if sids, ok := filters["school_id"]; ok {
			if b.SchoolID == nil || !stringInSlice(*b.SchoolID, sids) {
				continue
			}
		}
		if pids, ok := filters["parent_id"]; ok {
			if b.ParentID == nil || !stringInSlice(*b.ParentID, pids) {
				continue
			}
		}
		if strings.Contains(query, "parent_id IS NULL") && b.ParentID != nil {
			continue
		}
		out = append(out, b)
	}
	return out
}

func (s *subjectTestStore) matchUsers(query string, args []interface{}) []models.User {
	filters := extractWhereValues(query, args)
	var out []models.User
	for _, u := range s.users {
		if ids, ok := filters["id"]; ok && !stringInSlice(u.ID, ids) {
			continue
		}
		if roles, ok := filters["role"]; ok && !stringInSlice(u.Role, roles) {
			continue
		}
		if sids, ok := filters["school_id"]; ok {
			if u.SchoolID == nil || !stringInSlice(*u.SchoolID, sids) {
				continue
			}
		}
		out = append(out, u)
	}
	return out
}

func stringInSlice(val string, list []string) bool {
	for _, item := range list {
		if item == val {
			return true
		}
	}
	return false
}

func setupSubjectTestRepo(t *testing.T, store *subjectTestStore) *bookRepository {
	t.Helper()
	gin.SetMode(gin.TestMode)
	drv := &subjectSQLDriver{store: store}
	sqlDB := sql.OpenDB(drv)
	t.Cleanup(func() { _ = sqlDB.Close() })

	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		DisableAutomaticPing:   true,
		SkipDefaultTransaction: true,
	})
	if !assert.NoError(t, err) {
		t.FailNow()
	}
	return &bookRepository{DB: &database.GormDatabase{DB: gdb}}
}

func newSubjectJSONContext(method, target, body, role, schoolID string) (*gin.Context, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(method, target, strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set("role", role)
	if schoolID != "" {
		sid := schoolID
		c.Set("school_id", &sid)
	}
	return c, w
}

func TestSubjects_EmptyAndNullTeacherID_CreateAndUpdate(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	teacherA := "aaaa1111-1111-1111-1111-111111111111"
	parentID := "bbbb1111-1111-1111-1111-111111111111"

	store := &subjectTestStore{
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherA}, Username: "guru.a", Role: "guru", SchoolID: &schoolA},
		},
		books: []models.Book{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: parentID},
				Title:          "Parent Elemen",
				Author:         "guru.a",
				SchoolID:       &schoolA,
				TeacherID:      &teacherA,
				Category:       "foundation_element",
				NodeType:       "element",
			},
		},
	}
	repo := setupSubjectTestRepo(t, store)

	// 1. Create root subject with teacher_id: "" -> 201, teacher_id is nil (not 400 teacher not found)
	c, w := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects", `{"name":"Root Empty Teacher","teacher_id":""}`, "admin", schoolA)
	repo.CreateSubject(c)
	assert.Equal(t, http.StatusCreated, w.Code, w.Body.String())

	var createdResp struct {
		Data subjectResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(w.Body.Bytes(), &createdResp))
	assert.Nil(t, createdResp.Data.TeacherID)
	assert.Nil(t, store.books[1].TeacherID)
	assert.Equal(t, "-", store.books[1].Author)

	// 2. Create root subject with teacher_id: "   " (whitespace) -> 201, teacher_id is nil
	cWS, wWS := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects", `{"name":"Root Whitespace Teacher","teacher_id":"   "}`, "admin", schoolA)
	repo.CreateSubject(cWS)
	assert.Equal(t, http.StatusCreated, wWS.Code, wWS.Body.String())
	assert.Nil(t, store.books[2].TeacherID)

	// 3. Create child subject with explicit teacher_id: "" when parent has teacherA -> 201, does NOT inherit parent's teacher
	cChildEmpty, wChildEmpty := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Child Explicit Empty","parent_id":%q,"teacher_id":""}`, parentID),
		"admin", schoolA)
	repo.CreateSubject(cChildEmpty)
	assert.Equal(t, http.StatusCreated, wChildEmpty.Code, wChildEmpty.Body.String())
	assert.Nil(t, store.books[3].TeacherID)
	assert.Equal(t, "-", store.books[3].Author)

	// 4. Create child subject with explicit teacher_id: null when parent has teacherA -> 201, does NOT inherit
	cChildNull, wChildNull := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Child Explicit Null","parent_id":%q,"teacher_id":null}`, parentID),
		"admin", schoolA)
	repo.CreateSubject(cChildNull)
	assert.Equal(t, http.StatusCreated, wChildNull.Code, wChildNull.Body.String())
	assert.Nil(t, store.books[4].TeacherID)
	assert.Equal(t, "-", store.books[4].Author)

	// 5. Update root subject with teacher_id: "" -> 200, teacher_id cleared to NULL and author reset to "-"
	rootID := store.books[1].ID
	// First assign teacherA to rootID
	cAssign, wAssign := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+rootID,
		fmt.Sprintf(`{"name":"Root Assigned","teacher_id":%q}`, teacherA),
		"admin", schoolA)
	cAssign.Params = gin.Params{{Key: "id", Value: rootID}}
	repo.UpdateSubject(cAssign)
	assert.Equal(t, http.StatusOK, wAssign.Code, wAssign.Body.String())
	assert.NotNil(t, store.books[1].TeacherID)
	assert.Equal(t, teacherA, *store.books[1].TeacherID)
	assert.Equal(t, "guru.a", store.books[1].Author)

	// Now clear with ""
	cClearEmpty, wClearEmpty := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+rootID,
		`{"name":"Root Cleared","teacher_id":""}`,
		"admin", schoolA)
	cClearEmpty.Params = gin.Params{{Key: "id", Value: rootID}}
	repo.UpdateSubject(cClearEmpty)
	assert.Equal(t, http.StatusOK, wClearEmpty.Code, wClearEmpty.Body.String())
	assert.Nil(t, store.books[1].TeacherID)
	assert.Equal(t, "-", store.books[1].Author)
}

func TestSubjects_UpdateBook_ClearingTeacherOnChildDoesNotReinheritParent(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	teacherA := "aaaa1111-1111-1111-1111-111111111111"
	parentID := "bbbb1111-1111-1111-1111-111111111111"
	childID := "cccc1111-1111-1111-1111-111111111111"

	store := &subjectTestStore{
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherA}, Username: "guru.a", Role: "guru", SchoolID: &schoolA},
		},
		books: []models.Book{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: parentID},
				Title:          "Parent Elemen",
				Author:         "guru.a",
				SchoolID:       &schoolA,
				TeacherID:      &teacherA,
				Category:       "foundation_element",
				NodeType:       "element",
			},
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: childID},
				Title:          "Child TP",
				Author:         "guru.a",
				SchoolID:       &schoolA,
				ParentID:       &parentID,
				TeacherID:      &teacherA,
				Category:       "foundation_element",
				NodeType:       "indicator",
			},
		},
	}
	repo := setupSubjectTestRepo(t, store)

	// Clear child teacher_id with null
	cNull, wNull := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+childID,
		fmt.Sprintf(`{"name":"Child TP Cleared Null","parent_id":%q,"teacher_id":null}`, parentID),
		"admin", schoolA)
	cNull.Params = gin.Params{{Key: "id", Value: childID}}
	repo.UpdateSubject(cNull)
	assert.Equal(t, http.StatusOK, wNull.Code, wNull.Body.String())

	var resp struct {
		Data subjectResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wNull.Body.Bytes(), &resp))
	assert.Nil(t, resp.Data.TeacherID)
	assert.Nil(t, resp.Data.Teacher)
	assert.Nil(t, store.books[1].TeacherID)
	assert.Equal(t, "-", store.books[1].Author)

	// Verify UPDATE SQL explicitly passes nil for teacher_id
	var lastUpdate recordedQuery
	for _, q := range store.queries {
		if strings.HasPrefix(strings.TrimSpace(q.SQL), `UPDATE "books" SET`) {
			lastUpdate = q
		}
	}
	assert.NotEmpty(t, lastUpdate.SQL)
	updateCols := parseSetAssignments(lastUpdate.SQL)
	teacherColIdx := -1
	for idx, col := range updateCols {
		if col == "teacher_id" {
			teacherColIdx = idx
			break
		}
	}
	assert.GreaterOrEqual(t, teacherColIdx, 0)
	if teacherColIdx >= 0 {
		assert.Nil(t, lastUpdate.Args[teacherColIdx])
	}

	// Re-assign then clear with ""
	cReassign, wReassign := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+childID,
		fmt.Sprintf(`{"name":"Child TP Reassigned","parent_id":%q,"teacher_id":%q}`, parentID, teacherA),
		"admin", schoolA)
	cReassign.Params = gin.Params{{Key: "id", Value: childID}}
	repo.UpdateSubject(cReassign)
	assert.Equal(t, http.StatusOK, wReassign.Code)
	assert.NotNil(t, store.books[1].TeacherID)

	cEmpty, wEmpty := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+childID,
		fmt.Sprintf(`{"name":"Child TP Cleared Empty","parent_id":%q,"teacher_id":""}`, parentID),
		"admin", schoolA)
	cEmpty.Params = gin.Params{{Key: "id", Value: childID}}
	repo.UpdateSubject(cEmpty)
	assert.Equal(t, http.StatusOK, wEmpty.Code, wEmpty.Body.String())
	assert.Nil(t, store.books[1].TeacherID)
	assert.Equal(t, "-", store.books[1].Author)

	// Omitting teacher_id on update while child is cleared must NOT silently re-inherit parent's teacher
	cOmit, wOmit := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+childID,
		fmt.Sprintf(`{"name":"Child TP Edited Title","parent_id":%q}`, parentID),
		"admin", schoolA)
	cOmit.Params = gin.Params{{Key: "id", Value: childID}}
	repo.UpdateSubject(cOmit)
	assert.Equal(t, http.StatusOK, wOmit.Code, wOmit.Body.String())
	assert.Nil(t, store.books[1].TeacherID)
	assert.Equal(t, "-", store.books[1].Author)
}

func TestSubjects_ParentInheritance_ValidVsOrphanedOrCrossSchool(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	teacherA := "aaaa1111-1111-1111-1111-111111111111"
	teacherB := "aaaa2222-2222-2222-2222-222222222222"
	orphanTeacher := "aaaa9999-9999-9999-9999-999999999999"

	parentValid := "bbbb1111-1111-1111-1111-111111111111"
	parentCrossSchoolTeacher := "bbbb2222-2222-2222-2222-222222222222"
	parentOrphanTeacher := "bbbb3333-3333-3333-3333-333333333333"

	store := &subjectTestStore{
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherA}, Username: "guru.a", Role: "guru", SchoolID: &schoolA},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherB}, Username: "guru.b", Role: "guru", SchoolID: &schoolB},
		},
		books: []models.Book{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: parentValid},
				Title:          "Parent Valid",
				SchoolID:       &schoolA,
				TeacherID:      &teacherA,
				Category:       "foundation_element",
				NodeType:       "element",
			},
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: parentCrossSchoolTeacher},
				Title:          "Parent Cross School Teacher",
				SchoolID:       &schoolA,
				TeacherID:      &teacherB,
				Category:       "foundation_element",
				NodeType:       "element",
			},
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: parentOrphanTeacher},
				Title:          "Parent Orphan Teacher",
				SchoolID:       &schoolA,
				TeacherID:      &orphanTeacher,
				Category:       "foundation_element",
				NodeType:       "element",
			},
		},
	}
	repo := setupSubjectTestRepo(t, store)

	// 1. Create child omitting teacher_id under parent with valid same-school guru -> inherits teacherA
	c1, w1 := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Child Inherit Valid","parent_id":%q}`, parentValid),
		"admin", schoolA)
	repo.CreateSubject(c1)
	assert.Equal(t, http.StatusCreated, w1.Code, w1.Body.String())
	assert.NotNil(t, store.books[3].TeacherID)
	assert.Equal(t, teacherA, *store.books[3].TeacherID)
	assert.Equal(t, "guru.a", store.books[3].Author)

	// 2. Create child omitting teacher_id under parent with cross-school teacher -> 201 (ignores invalid parent teacher)
	c2, w2 := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Child Parent CrossSchool","parent_id":%q}`, parentCrossSchoolTeacher),
		"admin", schoolA)
	repo.CreateSubject(c2)
	assert.Equal(t, http.StatusCreated, w2.Code, w2.Body.String())
	assert.Nil(t, store.books[4].TeacherID)
	assert.Equal(t, "-", store.books[4].Author)

	// 3. Create child omitting teacher_id under parent with orphaned teacher -> 201 (ignores orphaned parent teacher)
	c3, w3 := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Child Parent Orphan","parent_id":%q}`, parentOrphanTeacher),
		"admin", schoolA)
	repo.CreateSubject(c3)
	assert.Equal(t, http.StatusCreated, w3.Code, w3.Body.String())
	assert.Nil(t, store.books[5].TeacherID)
	assert.Equal(t, "-", store.books[5].Author)

	// 4. Update child under parent with cross-school teacher omitting teacher_id -> 200 (does not fail)
	childID := store.books[4].ID
	cUpd, wUpd := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+childID,
		fmt.Sprintf(`{"name":"Child Updated","parent_id":%q}`, parentCrossSchoolTeacher),
		"admin", schoolA)
	cUpd.Params = gin.Params{{Key: "id", Value: childID}}
	repo.UpdateSubject(cUpd)
	assert.Equal(t, http.StatusOK, wUpd.Code, wUpd.Body.String())
	assert.Nil(t, store.books[4].TeacherID)
}

func TestSubjects_ExplicitCrossSchoolOrNonGuruTeacherRejected(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	teacherB := "aaaa2222-2222-2222-2222-222222222222"
	adminA := "aaaa3333-3333-3333-3333-333333333333"
	bookID := "bbbb1111-1111-1111-1111-111111111111"

	store := &subjectTestStore{
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherB}, Username: "guru.b", Role: "guru", SchoolID: &schoolB},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: adminA}, Username: "admin.a", Role: "admin", SchoolID: &schoolA},
		},
		books: []models.Book{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: bookID},
				Title:          "Existing Subject",
				SchoolID:       &schoolA,
				Category:       "foundation_element",
				NodeType:       "element",
			},
		},
	}
	repo := setupSubjectTestRepo(t, store)

	// Create with cross-school teacher_id -> 400 teacher not found
	c1, w1 := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Cross School Teacher","teacher_id":%q}`, teacherB),
		"admin", schoolA)
	repo.CreateSubject(c1)
	assert.Equal(t, http.StatusBadRequest, w1.Code)
	assert.Contains(t, w1.Body.String(), "teacher not found")

	// Update with cross-school teacher_id -> 400 teacher not found
	c2, w2 := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/"+bookID,
		fmt.Sprintf(`{"name":"Cross School Teacher","teacher_id":%q}`, teacherB),
		"admin", schoolA)
	c2.Params = gin.Params{{Key: "id", Value: bookID}}
	repo.UpdateSubject(c2)
	assert.Equal(t, http.StatusBadRequest, w2.Code)
	assert.Contains(t, w2.Body.String(), "teacher not found")

	// Create with same-school admin (non-guru) -> 400 teacher not found
	c3, w3 := newSubjectJSONContext(http.MethodPost, "/api/v1/subjects",
		fmt.Sprintf(`{"name":"Non Guru Teacher","teacher_id":%q}`, adminA),
		"admin", schoolA)
	repo.CreateSubject(c3)
	assert.Equal(t, http.StatusBadRequest, w3.Code)
	assert.Contains(t, w3.Body.String(), "teacher not found")
}

func TestSubjects_Read_DoesNotLeakOrErrorOnCrossSchoolTeacher(t *testing.T) {
	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	teacherB := "aaaa2222-2222-2222-2222-222222222222"
	bookID := "bbbb1111-1111-1111-1111-111111111111"

	store := &subjectTestStore{
		users: []models.User{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherB}, Username: "guru.b", Role: "guru", SchoolID: &schoolB},
		},
		books: []models.Book{
			{
				UUIDPrimaryKey: models.UUIDPrimaryKey{ID: bookID},
				Title:          "Book With Broken Cross School Teacher",
				SchoolID:       &schoolA,
				TeacherID:      &teacherB,
				Category:       "foundation_element",
				NodeType:       "element",
			},
		},
	}
	repo := setupSubjectTestRepo(t, store)

	// super_admin FindSubject without ?school_id= must still scope teacher lookup to book.SchoolID
	cGet, wGet := newSubjectJSONContext(http.MethodGet, "/api/v1/subjects/"+bookID, "", "super_admin", "")
	cGet.Params = gin.Params{{Key: "id", Value: bookID}}
	repo.FindSubject(cGet)
	assert.Equal(t, http.StatusOK, wGet.Code, wGet.Body.String())

	var getResp struct {
		Data subjectResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGet.Body.Bytes(), &getResp))
	assert.Nil(t, getResp.Data.Teacher)

	// super_admin FindSubjects without ?school_id= must not leak cross-school teacher
	cList, wList := newSubjectJSONContext(http.MethodGet, "/api/v1/subjects?offset=0&limit=10", "", "super_admin", "")
	repo.FindSubjects(cList)
	assert.Equal(t, http.StatusOK, wList.Code, wList.Body.String())

	var listResp struct {
		Data []subjectResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wList.Body.Bytes(), &listResp))
	assert.Len(t, listResp.Data, 1)
	assert.Nil(t, listResp.Data[0].Teacher)

	// Same-school valid teacher MUST still be loaded and have password stripped
	teacherA := "aaaa1111-1111-1111-1111-111111111111"
	validBookID := "bbbb2222-2222-2222-2222-222222222222"
	store.users = append(store.users, models.User{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: teacherA},
		Username:       "guru.a",
		Password:       "secret-hash",
		Role:           "guru",
		SchoolID:       &schoolA,
	})
	store.books = append(store.books, models.Book{
		UUIDPrimaryKey: models.UUIDPrimaryKey{ID: validBookID},
		Title:          "Book With Same School Teacher",
		SchoolID:       &schoolA,
		TeacherID:      &teacherA,
		Category:       "foundation_element",
		NodeType:       "element",
	})

	cGetValid, wGetValid := newSubjectJSONContext(http.MethodGet, "/api/v1/subjects/"+validBookID, "", "super_admin", "")
	cGetValid.Params = gin.Params{{Key: "id", Value: validBookID}}
	repo.FindSubject(cGetValid)
	assert.Equal(t, http.StatusOK, wGetValid.Code, wGetValid.Body.String())

	var validResp struct {
		Data subjectResponse `json:"data"`
	}
	assert.NoError(t, json.Unmarshal(wGetValid.Body.Bytes(), &validResp))
	if assert.NotNil(t, validResp.Data.Teacher) {
		assert.Equal(t, teacherA, validResp.Data.Teacher.ID)
		assert.Equal(t, "", validResp.Data.Teacher.Password)
	}
}

func TestSubjects_ReorderSubjects(t *testing.T) {
	gin.SetMode(gin.TestMode)

	schoolA := "11111111-1111-1111-1111-111111111111"
	schoolB := "22222222-2222-2222-2222-222222222222"
	root1 := "aaaa0001-0000-0000-0000-000000000001"
	root2 := "aaaa0001-0000-0000-0000-000000000002"
	root3 := "aaaa0001-0000-0000-0000-000000000003"
	parent1 := root1
	child1 := "bbbb0001-0000-0000-0000-000000000001"
	child2 := "bbbb0001-0000-0000-0000-000000000002"
	foreignRoot := "cccc0001-0000-0000-0000-000000000001"

	var books []models.Book
	var audits []models.AuditLog
	resetFixture := func() {
		books = []models.Book{
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: root1}, SchoolID: &schoolA, Title: "Elemen 1", OrderNo: 1},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: root2}, SchoolID: &schoolA, Title: "Elemen 2", OrderNo: 2},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: root3}, SchoolID: &schoolA, Title: "Elemen 3", OrderNo: 3},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: child1}, SchoolID: &schoolA, ParentID: &parent1, Title: "Sub 1", OrderNo: 1},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: child2}, SchoolID: &schoolA, ParentID: &parent1, Title: "Sub 2", OrderNo: 2},
			{UUIDPrimaryKey: models.UUIDPrimaryKey{ID: foreignRoot}, SchoolID: &schoolB, Title: "Foreign", OrderNo: 1},
		}
		audits = nil
	}
	resetFixture()

	subscriptionStatus := models.SubscriptionStatusActive
	subscriptionExpiry := time.Now().UTC().AddDate(0, 6, 0)

	db, drv := openRWScriptedGormDB(t, func(_ context.Context, query string, args []interface{}) ([]string, [][]driver.Value, error) {
		switch {
		case strings.Contains(query, `FROM "schools"`):
			return []string{"id", "name", "subscription_status", "subscription_expires_at", "subscription_grace_until"}, [][]driver.Value{
				{schoolA, "TK Test", subscriptionStatus, subscriptionExpiry, nil},
			}, nil
		case strings.Contains(query, `FROM "books"`):
			var matched []models.Book
			for _, b := range books {
				if !containsArg(args, b.ID) {
					continue
				}
				if b.SchoolID == nil || !containsArg(args, *b.SchoolID) {
					continue
				}
				if strings.Contains(query, "parent_id IS NULL") && b.ParentID != nil {
					continue
				}
				if strings.Contains(query, "parent_id =") {
					if b.ParentID == nil || !containsArg(args, *b.ParentID) {
						continue
					}
				}
				matched = append(matched, b)
			}
			cols := []string{"id", "school_id", "parent_id", "title", "order_no"}
			rows := make([][]driver.Value, 0, len(matched))
			for _, b := range matched {
				rows = append(rows, []driver.Value{b.ID, nullableStrVal(b.SchoolID), nullableStrVal(b.ParentID), b.Title, int64(b.OrderNo)})
			}
			return cols, rows, nil
		case strings.Contains(query, `INSERT INTO "audit_logs"`):
			// Capture action, entity_type, entity_id, after_json from args
			entry := models.AuditLog{}
			for _, a := range args {
				s := strArg(a)
				if s == "subjects_reordered" {
					entry.Action = s
				} else if s == "book" {
					entry.EntityType = s
				} else if s == schoolA || s == parent1 {
					if entry.EntityID == "" && entry.Action != "" {
						entry.EntityID = s
					}
				}
				if strings.Contains(s, `"ordered_ids"`) {
					entry.AfterJSON = s
				}
			}
			audits = append(audits, entry)
			return []string{"id"}, [][]driver.Value{{"audit-1"}}, nil
		default:
			return []string{}, nil, nil
		}
	}, func(_ context.Context, query string, args []interface{}) error {
		if strings.HasPrefix(strings.TrimSpace(query), `UPDATE "books" SET`) && len(args) >= 3 {
			// args: [order_no, updated_at, id, school_id]
			orderNo, ok := args[0].(int64)
			if !ok {
				return nil
			}
			targetID := strArg(args[len(args)-2])
			targetSchool := strArg(args[len(args)-1])
			for i := range books {
				if books[i].ID == targetID && books[i].SchoolID != nil && *books[i].SchoolID == targetSchool {
					books[i].OrderNo = int(orderNo)
				}
			}
		} else if strings.Contains(query, `INSERT INTO "audit_logs"`) {
			entry := models.AuditLog{}
			for _, a := range args {
				s := strArg(a)
				if s == "subjects_reordered" {
					entry.Action = s
				} else if s == "book" {
					entry.EntityType = s
				} else if (s == schoolA || s == parent1) && entry.EntityID == "" && entry.Action != "" {
					entry.EntityID = s
				}
				if strings.Contains(s, `"ordered_ids"`) {
					entry.AfterJSON = s
				}
			}
			audits = append(audits, entry)
		}
		return nil
	})

	repo := &bookRepository{DB: db}

	t.Run("reorders root elements atomically and writes audit log", func(t *testing.T) {
		resetFixture()
		body := fmt.Sprintf(`{"parent_id":null,"ordered_ids":[%q,%q,%q]}`, root3, root1, root2)
		c, w := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/reorder", body, "admin", schoolA)
		repo.ReorderSubjects(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.JSONEq(t, `{"data":{"updated_count":3}}`, w.Body.String())

		orderByID := map[string]int{}
		for _, b := range books {
			orderByID[b.ID] = b.OrderNo
		}
		assert.Equal(t, 1, orderByID[root3])
		assert.Equal(t, 2, orderByID[root1])
		assert.Equal(t, 3, orderByID[root2])

		if assert.Len(t, audits, 1) {
			assert.Equal(t, "subjects_reordered", audits[0].Action)
			assert.Equal(t, "book", audits[0].EntityType)
			assert.Contains(t, audits[0].AfterJSON, root3)
		}
	})

	t.Run("reorders children under parent_id", func(t *testing.T) {
		resetFixture()
		body := fmt.Sprintf(`{"parent_id":%q,"ordered_ids":[%q,%q]}`, parent1, child2, child1)
		c, w := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/reorder", body, "admin", schoolA)
		repo.ReorderSubjects(c)
		assert.Equal(t, http.StatusOK, w.Code, w.Body.String())
		assert.Equal(t, 1, books[4].OrderNo, "child2 must become order_no 1")
		assert.Equal(t, 2, books[3].OrderNo, "child1 must become order_no 2")
		assert.Len(t, audits, 1)
	})

	t.Run("rejects empty, duplicate, and invalid UUIDs", func(t *testing.T) {
		resetFixture()
		for _, badBody := range []string{
			`{"ordered_ids":[]}`,
			fmt.Sprintf(`{"ordered_ids":[%q,%q]}`, root1, root1),
			`{"ordered_ids":["not-a-uuid"]}`,
			fmt.Sprintf(`{"parent_id":"bad-uuid","ordered_ids":[%q]}`, root1),
		} {
			c, w := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/reorder", badBody, "admin", schoolA)
			repo.ReorderSubjects(c)
			assert.Equal(t, http.StatusBadRequest, w.Code, badBody)
		}
	})

	t.Run("rejects cross-tenant IDs and mismatched parent_id", func(t *testing.T) {
		resetFixture()
		drv.mu.Lock()
		drv.execs = nil
		drv.mu.Unlock()

		// Cross-tenant root ID included
		cCross, wCross := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/reorder",
			fmt.Sprintf(`{"parent_id":null,"ordered_ids":[%q,%q]}`, root1, foreignRoot), "admin", schoolA)
		repo.ReorderSubjects(cCross)
		assert.Equal(t, http.StatusBadRequest, wCross.Code)

		// Child ID passed under parent_id=null
		cMismatch, wMismatch := newSubjectJSONContext(http.MethodPut, "/api/v1/subjects/reorder",
			fmt.Sprintf(`{"parent_id":null,"ordered_ids":[%q,%q]}`, root1, child1), "admin", schoolA)
		repo.ReorderSubjects(cMismatch)
		assert.Equal(t, http.StatusBadRequest, wMismatch.Code)

		drv.mu.Lock()
		execCount := len(drv.execs)
		drv.mu.Unlock()
		assert.Equal(t, 0, execCount, "rejected reorder must not issue any UPDATEs")
		assert.Empty(t, audits)
	})

	t.Run("obeys subGuard 402 when school subscription is expired", func(t *testing.T) {
		resetFixture()
		subscriptionStatus = models.SubscriptionStatusExpired
		subscriptionExpiry = time.Now().UTC().AddDate(0, 0, -45)
		defer func() {
			subscriptionStatus = models.SubscriptionStatusActive
			subscriptionExpiry = time.Now().UTC().AddDate(0, 6, 0)
		}()

		r := gin.New()
		r.PUT("/api/v1/subjects/reorder",
			func(c *gin.Context) {
				c.Set("role", "admin")
				c.Set("school_id", &schoolA)
				c.Next()
			},
			middleware.RequireRoles("super_admin", "admin"),
			RequireActiveSubscription(db),
			repo.ReorderSubjects,
		)

		body := fmt.Sprintf(`{"parent_id":null,"ordered_ids":[%q,%q]}`, root2, root1)
		req := httptest.NewRequest(http.MethodPut, "/api/v1/subjects/reorder", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		assert.Equal(t, http.StatusPaymentRequired, w.Code, w.Body.String())
		assert.Contains(t, w.Body.String(), "subscription_expired")
		assert.Equal(t, 1, books[0].OrderNo, "order_no must not change when 402")
	})
}
