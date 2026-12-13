package api

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/models"

	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fase1MemStore holds all entities needed for Fase 1 unit/integration tests.
type fase1MemStore struct {
	mu                  sync.Mutex
	schools             []models.School
	academicYears       []models.AcademicYear
	semesters           []models.Semester
	users               []models.User
	classes             []models.Class
	students            []models.Student
	enrollments         []models.StudentEnrollment
	books               []models.Book
	grades              []models.Grade
	attendances         []models.Attendance
	reportNotes         []models.ReportNote
	healthExams         []models.StudentHealthExamination
	parentReflections   []models.ParentReflection
	narratives          []models.DevelopmentNarrative
	evidences           []models.StudentEvidence
	parentLinks         []models.ParentStudentLink
	teachingAssignments []models.TeachingAssignment
	schedules           []models.ClassSchedule
	mediaObjects        []models.MediaObject
	auditLogs           []models.AuditLog
}

func newFase1TestDB(store *fase1MemStore) *database.GormDatabase {
	sqlDB := sql.OpenDB(&fase1Connector{store: store})
	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger:               logger.Discard,
		DisableAutomaticPing: true,
	})
	if err != nil {
		panic(fmt.Sprintf("failed to open fase1 test gorm db: %v", err))
	}
	return &database.GormDatabase{DB: gdb}
}

type fase1Connector struct{ store *fase1MemStore }

func (c *fase1Connector) Connect(context.Context) (driver.Conn, error) {
	return &fase1Conn{store: c.store}, nil
}
func (c *fase1Connector) Driver() driver.Driver { return &fase1Driver{store: c.store} }

type fase1Driver struct{ store *fase1MemStore }

func (d *fase1Driver) Open(string) (driver.Conn, error) { return &fase1Conn{store: d.store}, nil }

type fase1Conn struct{ store *fase1MemStore }

func (c *fase1Conn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("prepare unused") }
func (c *fase1Conn) Close() error                        { return nil }
func (c *fase1Conn) Begin() (driver.Tx, error)           { return &fase1Tx{}, nil }
func (c *fase1Conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return &fase1Tx{}, nil
}

type fase1Tx struct{}

func (t *fase1Tx) Commit() error   { return nil }
func (t *fase1Tx) Rollback() error { return nil }

type fase1Rows struct {
	cols []string
	data [][]driver.Value
	idx  int
}

func (r *fase1Rows) Columns() []string { return r.cols }
func (r *fase1Rows) Close() error      { return nil }
func (r *fase1Rows) Next(dest []driver.Value) error {
	if r.idx >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.idx])
	r.idx++
	return nil
}

var (
	reTableFrom   = regexp.MustCompile(`(?i)\bFROM\s+"?([a-z_]+)"?`)
	reTableInto   = regexp.MustCompile(`(?i)\bINSERT\s+INTO\s+"?([a-z_]+)"?`)
	reTableUpdate = regexp.MustCompile(`(?i)^\s*UPDATE\s+"?([a-z_]+)"?`)
)

func extractSQLTable(q string) string {
	for _, re := range []*regexp.Regexp{reTableInto, reTableUpdate, reTableFrom} {
		if m := re.FindStringSubmatch(q); len(m) == 2 {
			return strings.ToLower(m[1])
		}
	}
	return ""
}

func parseInsertedColumns(q string) []string {
	idx := strings.Index(q, "(")
	if idx < 0 {
		return nil
	}
	end := strings.Index(q[idx:], ")")
	if end < 0 {
		return nil
	}
	rawCols := strings.Split(q[idx+1:idx+end], ",")
	out := make([]string, 0, len(rawCols))
	for _, c := range rawCols {
		out = append(out, strings.Trim(strings.TrimSpace(c), `"`))
	}
	return out
}

func valStr(v driver.Value) string {
	if v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	default:
		return fmt.Sprintf("%v", t)
	}
}

func valStrPtr(v driver.Value) *string {
	if v == nil {
		return nil
	}
	s := valStr(v)
	return &s
}

func valBool(v driver.Value) bool {
	if b, ok := v.(bool); ok {
		return b
	}
	return strings.EqualFold(valStr(v), "true") || valStr(v) == "1"
}

func valInt64(v driver.Value) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	default:
		var out int64
		_, _ = fmt.Sscanf(valStr(v), "%d", &out)
		return out
	}
}

func strPtrVal(p *string) driver.Value {
	if p == nil {
		return nil
	}
	return *p
}

func int16PtrVal(p *int16) driver.Value {
	if p == nil {
		return nil
	}
	return int64(*p)
}

func timePtrVal(p *time.Time) driver.Value {
	if p == nil {
		return nil
	}
	return *p
}

// simpleFilter parses equality/IN/IS NULL conditions from the WHERE clause of GORM-generated SQL
// using positional args in order.
func evalWhere(query string, args []driver.NamedValue, row map[string]driver.Value) bool {
	whereIdx := strings.Index(strings.ToUpper(query), " WHERE ")
	if whereIdx < 0 {
		return true
	}
	clause := query[whereIdx+7:]
	for _, cut := range []string{" ORDER BY ", " LIMIT ", " OFFSET ", " GROUP BY "} {
		if i := strings.Index(strings.ToUpper(clause), cut); i >= 0 {
			clause = clause[:i]
		}
	}

	// Replace $1, $2 ... placeholders with literal tokens so we can evaluate predicates
	argList := make([]driver.Value, len(args))
	for i, a := range args {
		argList[i] = a.Value
	}

	// Handle simple OR group: (class_id = $5 OR teacher_id = $6) or teacher_id = $2 OR class_id IN (...)
	return evalExpr(clause, argList, row)
}

var rePlaceholder = regexp.MustCompile(`\$(\d+)`)

func evalExpr(expr string, args []driver.Value, row map[string]driver.Value) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	// Strip balanced outer parens
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") && isBalancedParens(expr[1:len(expr)-1]) {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}

	// Split by top-level AND first
	if parts := splitTopLevel(expr, " AND "); len(parts) > 1 {
		for _, p := range parts {
			if !evalExpr(p, args, row) {
				return false
			}
		}
		return true
	}

	// Split by top-level OR
	if parts := splitTopLevel(expr, " OR "); len(parts) > 1 {
		for _, p := range parts {
			if evalExpr(p, args, row) {
				return true
			}
		}
		return false
	}

	// Single predicate
	upper := strings.ToUpper(expr)
	if strings.ReplaceAll(expr, " ", "") == "1=1" {
		return true
	}
	if strings.Contains(upper, "DELETED_AT") && strings.Contains(upper, "IS NULL") {
		return true
	}
	if strings.HasSuffix(upper, " IS NULL") {
		col := cleanColName(expr[:len(expr)-8])
		return row[col] == nil
	}
	if strings.HasSuffix(upper, " IS NOT NULL") {
		col := cleanColName(expr[:len(expr)-12])
		return row[col] != nil
	}

	// IN (...)
	if inIdx := strings.Index(upper, " IN "); inIdx > 0 {
		col := cleanColName(expr[:inIdx])
		rhs := strings.TrimSpace(expr[inIdx+4:])
		matches := rePlaceholder.FindAllStringSubmatch(rhs, -1)
		rowVal := valStr(row[col])
		for _, m := range matches {
			var idx int
			_, _ = fmt.Sscanf(m[1], "%d", &idx)
			if idx >= 1 && idx <= len(args) {
				if rowVal == valStr(args[idx-1]) {
					return true
				}
			}
		}
		return false
	}

	// <> or !=
	for _, op := range []string{" <> ", " != "} {
		if idx := strings.Index(expr, op); idx > 0 {
			col := cleanColName(expr[:idx])
			rhs := strings.TrimSpace(expr[idx+len(op):])
			want := resolveRHS(rhs, args)
			return valStr(row[col]) != want
		}
	}

	// =
	if eqIdx := strings.Index(expr, "="); eqIdx > 0 {
		lhs := strings.TrimSpace(expr[:eqIdx])
		rhs := strings.TrimSpace(expr[eqIdx+1:])
		caseInsensitive := strings.Contains(strings.ToUpper(lhs), "LOWER(")
		col := cleanColName(lhs)
		want := resolveRHS(rhs, args)
		got := valStr(row[col])
		if caseInsensitive {
			return strings.EqualFold(got, want)
		}
		return got == want
	}

	return true
}

func resolveRHS(rhs string, args []driver.Value) string {
	rhs = strings.TrimSpace(rhs)
	if m := rePlaceholder.FindStringSubmatch(rhs); len(m) == 2 {
		var idx int
		_, _ = fmt.Sscanf(m[1], "%d", &idx)
		if idx >= 1 && idx <= len(args) {
			return valStr(args[idx-1])
		}
	}
	return strings.Trim(rhs, `"'`)
}

func cleanColName(raw string) string {
	s := strings.TrimSpace(raw)
	for {
		u := strings.ToUpper(s)
		if strings.HasPrefix(u, "LOWER(") && strings.HasSuffix(s, ")") {
			s = strings.TrimSpace(s[6 : len(s)-1])
			continue
		}
		if strings.HasPrefix(u, "TRIM(") && strings.HasSuffix(s, ")") {
			s = strings.TrimSpace(s[5 : len(s)-1])
			continue
		}
		break
	}
	if dot := strings.LastIndex(s, "."); dot >= 0 {
		s = s[dot+1:]
	}
	return strings.ToLower(strings.Trim(strings.TrimSpace(s), `"`))
}

func isBalancedParens(s string) bool {
	depth := 0
	for _, ch := range s {
		if ch == '(' {
			depth++
		} else if ch == ')' {
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

func splitTopLevel(s, sep string) []string {
	var out []string
	depth := 0
	upper := strings.ToUpper(s)
	upperSep := strings.ToUpper(sep)
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
		} else if depth == 0 && i+len(upperSep) <= len(upper) && upper[i:i+len(upperSep)] == upperSep {
			out = append(out, s[start:i])
			i += len(upperSep) - 1
			start = i + 1
		}
	}
	out = append(out, s[start:])
	return out
}

func (c *fase1Conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	table := extractSQLTable(query)

	if strings.HasPrefix(upper, "INSERT") {
		c.insertRow(table, query, args)
		return driver.RowsAffected(1), nil
	}
	if strings.HasPrefix(upper, "UPDATE") {
		n := c.updateRows(table, query, args)
		return driver.RowsAffected(n), nil
	}
	return driver.RowsAffected(1), nil
}

func (c *fase1Conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	table := extractSQLTable(query)

	if strings.HasPrefix(upper, "INSERT") {
		id := c.insertRow(table, query, args)
		return &fase1Rows{cols: []string{"id"}, data: [][]driver.Value{{id}}}, nil
	}

	allRows := c.tableRows(table)
	var matched []map[string]driver.Value
	for _, r := range allRows {
		if evalWhere(query, args, r) {
			matched = append(matched, r)
		}
	}

	if strings.Contains(upper, "GROUP BY") && strings.Contains(upper, "COUNT(*)") {
		counts := map[string]int64{}
		for _, r := range matched {
			sid := valStr(r["student_id"])
			counts[sid]++
		}
		var data [][]driver.Value
		for sid, cnt := range counts {
			data = append(data, []driver.Value{sid, cnt})
		}
		return &fase1Rows{cols: []string{"student_id", "count"}, data: data}, nil
	}

	if strings.Contains(upper, "COUNT(*)") {
		return &fase1Rows{cols: []string{"count"}, data: [][]driver.Value{{int64(len(matched))}}}, nil
	}

	if strings.HasPrefix(upper, "SELECT DISTINCT STUDENT_ID FROM ") || strings.HasPrefix(upper, `SELECT DISTINCT "STUDENT_ID" FROM `) {
		seen := map[string]bool{}
		var data [][]driver.Value
		for _, r := range matched {
			sid := valStr(r["student_id"])
			if sid != "" && !seen[sid] {
				seen[sid] = true
				data = append(data, []driver.Value{sid})
			}
		}
		return &fase1Rows{cols: []string{"student_id"}, data: data}, nil
	}

	cols := c.tableColumns(table)
	data := make([][]driver.Value, 0, len(matched))
	for _, r := range matched {
		rowSlice := make([]driver.Value, len(cols))
		for i, col := range cols {
			rowSlice[i] = r[col]
		}
		data = append(data, rowSlice)
	}
	return &fase1Rows{cols: cols, data: data}, nil
}

func (c *fase1Conn) insertRow(table, query string, args []driver.NamedValue) string {
	cols := parseInsertedColumns(query)
	vals := map[string]driver.Value{}
	for i, col := range cols {
		if i < len(args) {
			vals[col] = args[i].Value
		}
	}
	id := valStr(vals["id"])
	if id == "" {
		id = uuid.NewString()
	}

	switch table {
	case "users":
		c.store.users = append(c.store.users, models.User{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			Username:       valStr(vals["username"]),
			SchoolID:       valStrPtr(vals["school_id"]),
			Password:       valStr(vals["password"]),
			Role:           valStr(vals["role"]),
			NamaLengkap:    valStr(vals["nama_lengkap"]),
			Email:          valStr(vals["email"]),
			NIP:            valStr(vals["nip"]),
			NoHP:           valStr(vals["no_hp"]),
		})
	case "books":
		c.store.books = append(c.store.books, models.Book{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			Title:          valStr(vals["title"]),
			Author:         valStr(vals["author"]),
			SchoolID:       valStrPtr(vals["school_id"]),
			ParentID:       valStrPtr(vals["parent_id"]),
			Code:           valStr(vals["code"]),
			Category:       valStr(vals["category"]),
			NodeType:       valStr(vals["node_type"]),
			Phase:          valStr(vals["phase"]),
			SubjectGroup:   valStr(vals["subject_group"]),
			Jenjang:        valStrPtr(vals["jenjang"]),
			ReportVisible:  true,
		})
	case "parent_student_links":
		c.store.parentLinks = append(c.store.parentLinks, models.ParentStudentLink{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			SchoolID:       valStr(vals["school_id"]),
			ParentUserID:   valStr(vals["parent_user_id"]),
			StudentID:      valStr(vals["student_id"]),
			Relationship:   valStr(vals["relationship"]),
			IsPrimary:      valBool(vals["is_primary"]),
		})
	case "teaching_assignments":
		c.store.teachingAssignments = append(c.store.teachingAssignments, models.TeachingAssignment{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			SchoolID:       valStr(vals["school_id"]),
			AcademicYearID: valStr(vals["academic_year_id"]),
			SemesterID:     valStr(vals["semester_id"]),
			ClassID:        valStr(vals["class_id"]),
			SubjectID:      valStr(vals["subject_id"]),
			TeacherID:      valStr(vals["teacher_id"]),
			IsActive:       valBool(vals["is_active"]),
		})
	case "class_schedules":
		c.store.schedules = append(c.store.schedules, models.ClassSchedule{
			UUIDPrimaryKey:       models.UUIDPrimaryKey{ID: id},
			SchoolID:             valStr(vals["school_id"]),
			AcademicYearID:       valStr(vals["academic_year_id"]),
			SemesterID:           valStr(vals["semester_id"]),
			TeachingAssignmentID: valStr(vals["teaching_assignment_id"]),
			ClassID:              valStr(vals["class_id"]),
			TeacherID:            valStr(vals["teacher_id"]),
			DayOfWeek:            int16(valInt64(vals["day_of_week"])),
			StartTime:            valStr(vals["start_time"]),
			EndTime:              valStr(vals["end_time"]),
			Room:                 valStr(vals["room"]),
		})
	case "media_objects":
		c.store.mediaObjects = append(c.store.mediaObjects, models.MediaObject{
			UUIDPrimaryKey:  models.UUIDPrimaryKey{ID: id},
			SchoolID:        valStr(vals["school_id"]),
			UploaderUserID:  valStrPtr(vals["uploader_user_id"]),
			Scope:           valStr(vals["scope"]),
			OwnerEntityType: valStr(vals["owner_entity_type"]),
			OwnerEntityID:   valStrPtr(vals["owner_entity_id"]),
			StorageDriver:   valStr(vals["storage_driver"]),
			ObjectKey:       valStr(vals["object_key"]),
			OriginalName:    valStr(vals["original_name"]),
			MimeType:        valStr(vals["mime_type"]),
			SizeBytes:       valInt64(vals["size_bytes"]),
			SHA256:          valStr(vals["sha256"]),
		})
	case "grades":
		c.store.grades = append(c.store.grades, models.Grade{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			SchoolID:       valStrPtr(vals["school_id"]),
			SemesterID:     valStrPtr(vals["semester_id"]),
			EnrollmentID:   valStrPtr(vals["enrollment_id"]),
			StudentID:      valStr(vals["student_id"]),
			BookID:         valStr(vals["book_id"]),
			Semester:       int(valInt64(vals["semester"])),
			AcademicYear:   valStr(vals["academic_year"]),
			FinalScore:     valStr(vals["final_score"]),
			Notes:          valStr(vals["notes"]),
		})
	case "audit_logs":
		c.store.auditLogs = append(c.store.auditLogs, models.AuditLog{
			UUIDPrimaryKey: models.UUIDPrimaryKey{ID: id},
			SchoolID:       valStrPtr(vals["school_id"]),
			Actor:          valStr(vals["actor"]),
			Action:         valStr(vals["action"]),
			EntityType:     valStr(vals["entity_type"]),
			EntityID:       valStr(vals["entity_id"]),
			StudentID:      valStrPtr(vals["student_id"]),
			AfterJSON:      valStr(vals["after_json"]),
			BeforeJSON:     valStr(vals["before_json"]),
			IPAddress:      valStr(vals["ip_address"]),
		})
	}
	return id
}

func (c *fase1Conn) updateRows(table, query string, args []driver.NamedValue) int64 {
	isSoftDelete := strings.Contains(strings.ToLower(query), `"deleted_at"=`)
	switch table {
	case "parent_student_links":
		if isSoftDelete {
			kept := c.store.parentLinks[:0]
			var removed int64
			for _, item := range c.store.parentLinks {
				if evalWhere(query, args, c.parentLinkRow(item)) {
					removed++
					continue
				}
				kept = append(kept, item)
			}
			c.store.parentLinks = kept
			return removed
		}
	case "teaching_assignments":
		if isSoftDelete {
			kept := c.store.teachingAssignments[:0]
			var removed int64
			for _, item := range c.store.teachingAssignments {
				if evalWhere(query, args, c.taRow(item)) {
					removed++
					continue
				}
				kept = append(kept, item)
			}
			c.store.teachingAssignments = kept
			return removed
		}
	case "class_schedules":
		if isSoftDelete {
			kept := c.store.schedules[:0]
			var removed int64
			for _, item := range c.store.schedules {
				if evalWhere(query, args, c.scheduleRow(item)) {
					removed++
					continue
				}
				kept = append(kept, item)
			}
			c.store.schedules = kept
			return removed
		}
	case "students":
		// Handle user_id binding update
		if strings.Contains(strings.ToLower(query), `"user_id"=`) && len(args) > 0 {
			uid := valStr(args[0].Value)
			var affected int64
			for i := range c.store.students {
				if evalWhere(query, args, c.studentRow(c.store.students[i])) {
					c.store.students[i].UserID = &uid
					affected++
				}
			}
			return affected
		}
	}
	return 1
}

func (c *fase1Conn) tableColumns(table string) []string {
	switch table {
	case "schools":
		return []string{"id", "name", "code", "unit_type", "jenjang", "headmaster_sign", "school_stamp", "cover_docx", "cover_docx_name", "subscription_status", "subscription_plan", "subscription_expires_at", "subscription_grace_until"}
	case "academic_years":
		return []string{"id", "school_id", "year", "is_active"}
	case "semesters":
		return []string{"id", "school_id", "academic_year_id", "name", "order_no", "is_active"}
	case "users":
		return []string{"id", "username", "school_id", "password", "role", "nama_lengkap", "email", "nip", "no_hp"}
	case "classes":
		return []string{"id", "name", "school_id", "level", "grade_level", "fase", "jurusan", "academic_year_id", "capacity", "homeroom_teacher_id"}
	case "students":
		return []string{"id", "nama", "nis", "nisn", "school_id", "class_id", "user_id", "status"}
	case "student_enrollments":
		return []string{"id", "school_id", "student_id", "class_id", "academic_year", "semester", "is_active"}
	case "books":
		return []string{"id", "title", "author", "school_id", "parent_id", "code", "category", "node_type", "phase", "subject_group", "jenjang", "report_visible"}
	case "grades":
		return []string{"id", "school_id", "semester_id", "enrollment_id", "student_id", "book_id", "semester", "academic_year", "final_score", "notes"}
	case "attendances":
		return []string{"id", "school_id", "enrollment_id", "student_id", "semester", "academic_year", "sick_days", "permission_days", "absent_days", "present_days"}
	case "report_notes":
		return []string{"id", "school_id", "enrollment_id", "student_id", "semester", "academic_year", "homeroom_comment"}
	case "student_health_examinations":
		return []string{"id", "school_id", "enrollment_id", "student_id", "semester", "academic_year", "period", "notes"}
	case "parent_reflections":
		return []string{"id", "school_id", "enrollment_id", "student_id", "semester", "academic_year", "reflection", "status"}
	case "development_narratives":
		return []string{"id", "school_id", "enrollment_id", "student_id", "book_id", "semester", "academic_year", "generated_text", "final_text", "status"}
	case "student_evidences":
		return []string{"id", "school_id", "enrollment_id", "student_id", "book_id", "semester", "academic_year", "file_path", "file_url", "original_name", "mime_type", "file_size", "display_order"}
	case "parent_student_links":
		return []string{"id", "school_id", "parent_user_id", "student_id", "relationship", "is_primary"}
	case "teaching_assignments":
		return []string{"id", "school_id", "academic_year_id", "semester_id", "class_id", "subject_id", "teacher_id", "is_active"}
	case "class_schedules":
		return []string{"id", "school_id", "academic_year_id", "semester_id", "teaching_assignment_id", "class_id", "teacher_id", "day_of_week", "start_time", "end_time", "room"}
	case "media_objects":
		return []string{"id", "school_id", "uploader_user_id", "scope", "owner_entity_type", "owner_entity_id", "storage_driver", "object_key", "original_name", "mime_type", "size_bytes", "sha256"}
	default:
		return []string{"id"}
	}
}

func (c *fase1Conn) studentRow(s models.Student) map[string]driver.Value {
	return map[string]driver.Value{
		"id": s.ID, "nama": s.Nama, "nis": s.NIS, "nisn": s.NISN,
		"school_id": strPtrVal(s.SchoolID), "class_id": strPtrVal(s.ClassID),
		"user_id": strPtrVal(s.UserID), "status": s.Status,
	}
}

func (c *fase1Conn) parentLinkRow(l models.ParentStudentLink) map[string]driver.Value {
	return map[string]driver.Value{
		"id": l.ID, "school_id": l.SchoolID, "parent_user_id": l.ParentUserID,
		"student_id": l.StudentID, "relationship": l.Relationship, "is_primary": l.IsPrimary,
	}
}

func (c *fase1Conn) taRow(t models.TeachingAssignment) map[string]driver.Value {
	return map[string]driver.Value{
		"id": t.ID, "school_id": t.SchoolID, "academic_year_id": t.AcademicYearID,
		"semester_id": t.SemesterID, "class_id": t.ClassID, "subject_id": t.SubjectID,
		"teacher_id": t.TeacherID, "is_active": t.IsActive,
	}
}

func (c *fase1Conn) scheduleRow(s models.ClassSchedule) map[string]driver.Value {
	return map[string]driver.Value{
		"id": s.ID, "school_id": s.SchoolID, "academic_year_id": s.AcademicYearID,
		"semester_id": s.SemesterID, "teaching_assignment_id": s.TeachingAssignmentID,
		"class_id": s.ClassID, "teacher_id": s.TeacherID, "day_of_week": int64(s.DayOfWeek),
		"start_time": s.StartTime, "end_time": s.EndTime, "room": s.Room,
	}
}

func (c *fase1Conn) tableRows(table string) []map[string]driver.Value {
	var rows []map[string]driver.Value
	switch table {
	case "schools":
		for _, s := range c.store.schools {
			rows = append(rows, map[string]driver.Value{
				"id": s.ID, "name": s.Name, "code": s.Code, "unit_type": s.UnitType,
				"jenjang": strPtrVal(s.Jenjang), "headmaster_sign": s.HeadmasterSign,
				"school_stamp": s.SchoolStamp, "cover_docx": s.CoverDocx, "cover_docx_name": s.CoverDocxName,
				"subscription_status": s.SubscriptionStatus, "subscription_plan": s.SubscriptionPlan,
				"subscription_expires_at": s.SubscriptionExpiresAt, "subscription_grace_until": timePtrVal(s.SubscriptionGraceUntil),
			})
		}
	case "academic_years":
		for _, ay := range c.store.academicYears {
			rows = append(rows, map[string]driver.Value{
				"id": ay.ID, "school_id": strPtrVal(ay.SchoolID), "year": ay.Year, "is_active": ay.IsActive,
			})
		}
	case "semesters":
		for _, sem := range c.store.semesters {
			rows = append(rows, map[string]driver.Value{
				"id": sem.ID, "school_id": strPtrVal(sem.SchoolID), "academic_year_id": sem.AcademicYearID, "name": sem.Name, "order_no": int64(sem.OrderNo), "is_active": sem.IsActive,
			})
		}
	case "users":
		for _, u := range c.store.users {
			rows = append(rows, map[string]driver.Value{
				"id": u.ID, "username": u.Username, "school_id": strPtrVal(u.SchoolID),
				"password": u.Password, "role": u.Role, "nama_lengkap": u.NamaLengkap,
				"email": u.Email, "nip": u.NIP, "no_hp": u.NoHP,
			})
		}
	case "classes":
		for _, cl := range c.store.classes {
			rows = append(rows, map[string]driver.Value{
				"id": cl.ID, "name": cl.Name, "school_id": strPtrVal(cl.SchoolID),
				"level": cl.Level, "grade_level": int16PtrVal(cl.GradeLevel), "fase": strPtrVal(cl.Fase),
				"jurusan": cl.Jurusan, "academic_year_id": strPtrVal(cl.AcademicYearID),
				"capacity": int16PtrVal(cl.Capacity), "homeroom_teacher_id": strPtrVal(cl.HomeroomTeacherID),
			})
		}
	case "students":
		for _, s := range c.store.students {
			rows = append(rows, c.studentRow(s))
		}
	case "student_enrollments":
		for _, e := range c.store.enrollments {
			rows = append(rows, map[string]driver.Value{
				"id": e.ID, "school_id": strPtrVal(e.SchoolID), "student_id": e.StudentID,
				"class_id": e.ClassID, "academic_year": e.AcademicYear, "semester": int64(e.Semester), "is_active": e.IsActive,
			})
		}
	case "books":
		for _, b := range c.store.books {
			rows = append(rows, map[string]driver.Value{
				"id": b.ID, "title": b.Title, "author": b.Author, "school_id": strPtrVal(b.SchoolID),
				"parent_id": strPtrVal(b.ParentID), "code": b.Code, "category": b.Category,
				"node_type": b.NodeType, "phase": b.Phase, "subject_group": b.SubjectGroup,
				"jenjang": strPtrVal(b.Jenjang), "report_visible": b.ReportVisible,
			})
		}
	case "grades":
		for _, g := range c.store.grades {
			rows = append(rows, map[string]driver.Value{
				"id": g.ID, "school_id": strPtrVal(g.SchoolID), "semester_id": strPtrVal(g.SemesterID),
				"enrollment_id": strPtrVal(g.EnrollmentID), "student_id": g.StudentID, "book_id": g.BookID,
				"semester": int64(g.Semester), "academic_year": g.AcademicYear, "final_score": g.FinalScore, "notes": g.Notes,
			})
		}
	case "attendances":
		for _, a := range c.store.attendances {
			rows = append(rows, map[string]driver.Value{
				"id": a.ID, "school_id": strPtrVal(a.SchoolID), "enrollment_id": strPtrVal(a.EnrollmentID),
				"student_id": a.StudentID, "semester": int64(a.Semester), "academic_year": a.AcademicYear,
				"sick_days": int64(a.SickDays), "permission_days": int64(a.PermissionDays),
				"absent_days": int64(a.AbsentDays), "present_days": int64(a.PresentDays),
			})
		}
	case "report_notes":
		for _, n := range c.store.reportNotes {
			rows = append(rows, map[string]driver.Value{
				"id": n.ID, "school_id": strPtrVal(n.SchoolID), "enrollment_id": strPtrVal(n.EnrollmentID),
				"student_id": n.StudentID, "semester": int64(n.Semester), "academic_year": n.AcademicYear,
				"homeroom_comment": n.HomeroomComment,
			})
		}
	case "student_health_examinations":
		for _, h := range c.store.healthExams {
			rows = append(rows, map[string]driver.Value{
				"id": h.ID, "school_id": strPtrVal(h.SchoolID), "enrollment_id": strPtrVal(h.EnrollmentID),
				"student_id": h.StudentID, "semester": int64(h.Semester), "academic_year": h.AcademicYear,
				"period": int64(h.Period), "notes": h.Notes,
			})
		}
	case "parent_reflections":
		for _, pr := range c.store.parentReflections {
			rows = append(rows, map[string]driver.Value{
				"id": pr.ID, "school_id": strPtrVal(pr.SchoolID), "enrollment_id": strPtrVal(pr.EnrollmentID),
				"student_id": pr.StudentID, "semester": int64(pr.Semester), "academic_year": pr.AcademicYear,
				"reflection": pr.Reflection, "status": string(pr.Status),
			})
		}
	case "development_narratives":
		for _, dn := range c.store.narratives {
			rows = append(rows, map[string]driver.Value{
				"id": dn.ID, "school_id": strPtrVal(dn.SchoolID), "enrollment_id": strPtrVal(dn.EnrollmentID),
				"student_id": dn.StudentID, "book_id": dn.BookID, "semester": int64(dn.Semester),
				"academic_year": dn.AcademicYear, "generated_text": dn.GeneratedText, "final_text": dn.FinalText, "status": dn.Status,
			})
		}
	case "student_evidences":
		for _, ev := range c.store.evidences {
			rows = append(rows, map[string]driver.Value{
				"id": ev.ID, "school_id": strPtrVal(ev.SchoolID), "enrollment_id": strPtrVal(ev.EnrollmentID),
				"student_id": ev.StudentID, "book_id": ev.BookID, "semester": int64(ev.Semester),
				"academic_year": ev.AcademicYear, "file_path": ev.FilePath, "file_url": ev.FileURL,
				"original_name": ev.OriginalName, "mime_type": ev.MimeType, "file_size": ev.FileSize,
				"display_order": int64(ev.DisplayOrder),
			})
		}
	case "parent_student_links":
		for _, l := range c.store.parentLinks {
			rows = append(rows, c.parentLinkRow(l))
		}
	case "teaching_assignments":
		for _, t := range c.store.teachingAssignments {
			rows = append(rows, c.taRow(t))
		}
	case "class_schedules":
		for _, s := range c.store.schedules {
			rows = append(rows, c.scheduleRow(s))
		}
	case "media_objects":
		for _, m := range c.store.mediaObjects {
			rows = append(rows, map[string]driver.Value{
				"id": m.ID, "school_id": m.SchoolID, "uploader_user_id": strPtrVal(m.UploaderUserID),
				"scope": m.Scope, "owner_entity_type": m.OwnerEntityType, "owner_entity_id": strPtrVal(m.OwnerEntityID),
				"storage_driver": m.StorageDriver, "object_key": m.ObjectKey, "original_name": m.OriginalName,
				"mime_type": m.MimeType, "size_bytes": m.SizeBytes, "sha256": m.SHA256,
			})
		}
	}
	return rows
}
