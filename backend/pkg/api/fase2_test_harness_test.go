package api

import (
	"bytes"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"golang-rest-api-template/pkg/auth"
	"golang-rest-api-template/pkg/database"
	"golang-rest-api-template/pkg/middleware"
	"golang-rest-api-template/pkg/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.uber.org/zap"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fase2Store is a generic, thread-safe in-memory table store backing a Postgres-compatible
// database/sql driver so GORM models, transactions, updates, soft-deletes, and joins work
// across all Fase 1 and Fase 2 tables inside real Gin router integration tests.
type fase2Store struct {
	mu          sync.Mutex
	txMu        sync.Mutex
	tables      map[string][]map[string]driver.Value
	onQueryHook func(table, query string, args []driver.NamedValue) error
}

func (s *fase2Store) snapshotLocked() map[string][]map[string]driver.Value {
	snap := make(map[string][]map[string]driver.Value, len(s.tables))
	for tbl, rows := range s.tables {
		copiedRows := make([]map[string]driver.Value, len(rows))
		for i, r := range rows {
			cp := make(map[string]driver.Value, len(r))
			for k, v := range r {
				cp[k] = v
			}
			copiedRows[i] = cp
		}
		snap[tbl] = copiedRows
	}
	return snap
}

func newFase2Store() *fase2Store {
	return &fase2Store{
		tables: make(map[string][]map[string]driver.Value),
	}
}

func (s *fase2Store) seedRow(table string, row map[string]driver.Value) {
	s.mu.Lock()
	defer s.mu.Unlock()
	copied := make(map[string]driver.Value, len(row))
	for k, v := range row {
		copied[strings.ToLower(k)] = v
	}
	if _, ok := copied["id"]; !ok {
		copied["id"] = uuid.NewString()
	}
	s.tables[strings.ToLower(table)] = append(s.tables[strings.ToLower(table)], copied)
}

func (s *fase2Store) rows(table string) []map[string]driver.Value {
	s.mu.Lock()
	defer s.mu.Unlock()
	src := s.tables[strings.ToLower(table)]
	out := make([]map[string]driver.Value, len(src))
	for i, r := range src {
		cp := make(map[string]driver.Value, len(r))
		for k, v := range r {
			cp[k] = v
		}
		out[i] = cp
	}
	return out
}

func newFase2TestDB(store *fase2Store) *database.GormDatabase {
	sqlDB := sql.OpenDB(&fase2Connector{store: store})
	gdb, err := gorm.Open(postgres.New(postgres.Config{
		Conn:                 sqlDB,
		PreferSimpleProtocol: true,
	}), &gorm.Config{
		Logger:               logger.Discard,
		DisableAutomaticPing: true,
	})
	if err != nil {
		panic(fmt.Sprintf("failed to open fase2 test gorm db: %v", err))
	}
	return &database.GormDatabase{DB: gdb}
}

type fase2Connector struct{ store *fase2Store }

func (c *fase2Connector) Connect(context.Context) (driver.Conn, error) {
	return &fase2Conn{store: c.store}, nil
}
func (c *fase2Connector) Driver() driver.Driver { return &fase2Driver{store: c.store} }

type fase2Driver struct{ store *fase2Store }

func (d *fase2Driver) Open(string) (driver.Conn, error) { return &fase2Conn{store: d.store}, nil }

type fase2Tx struct {
	store    *fase2Store
	snapshot map[string][]map[string]driver.Value
	done     bool
}

func (t *fase2Tx) Commit() error {
	if !t.done && t.store != nil {
		t.done = true
		t.snapshot = nil
		t.store.txMu.Unlock()
	}
	return nil
}

func (t *fase2Tx) Rollback() error {
	if !t.done && t.store != nil {
		t.done = true
		if t.snapshot != nil {
			t.store.mu.Lock()
			t.store.tables = t.snapshot
			t.store.mu.Unlock()
			t.snapshot = nil
		}
		t.store.txMu.Unlock()
	}
	return nil
}

type fase2Conn struct{ store *fase2Store }

func (c *fase2Conn) Prepare(string) (driver.Stmt, error) { return nil, fmt.Errorf("prepare unused") }
func (c *fase2Conn) Close() error                        { return nil }
func (c *fase2Conn) Begin() (driver.Tx, error) {
	c.store.txMu.Lock()
	c.store.mu.Lock()
	snap := c.store.snapshotLocked()
	c.store.mu.Unlock()
	return &fase2Tx{store: c.store, snapshot: snap}, nil
}
func (c *fase2Conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	return c.Begin()
}

var (
	reF2DeleteFrom  = regexp.MustCompile(`(?i)\bDELETE\s+FROM\s+"?([a-z_]+)"?`)
	reF2SetAssign   = regexp.MustCompile(`"([a-z0-9_]+)"\s*=\s*(\$\d+|NULL|true|false)`)
	reF2SetIncr     = regexp.MustCompile(`(?i)"([a-z0-9_]+)"\s*=\s*"?([a-z0-9_]+)"?\s*\+\s*(\d+)`)
	reF2SetCoalesce = regexp.MustCompile(`(?i)"([a-z0-9_]+)"\s*=\s*COALESCE\(\s*"?([a-z0-9_]+)"?\s*,\s*(\$\d+)\s*\)`)
)

func extractF2Table(q string) string {
	if m := reF2DeleteFrom.FindStringSubmatch(q); len(m) == 2 {
		return strings.ToLower(m[1])
	}
	return extractSQLTable(q)
}

func evalF2Where(query string, args []driver.NamedValue, row map[string]driver.Value) bool {
	whereIdx := strings.Index(strings.ToUpper(query), " WHERE ")
	if whereIdx < 0 {
		return true
	}
	clause := query[whereIdx+7:]
	for _, cut := range []string{" ORDER BY ", " LIMIT ", " OFFSET ", " GROUP BY ", " RETURNING "} {
		if i := strings.Index(strings.ToUpper(clause), cut); i >= 0 {
			clause = clause[:i]
		}
	}
	argList := make([]driver.Value, len(args))
	for i, a := range args {
		argList[i] = a.Value
	}
	return evalF2Expr(clause, argList, row)
}

func evalF2Expr(expr string, args []driver.Value, row map[string]driver.Value) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" {
		return true
	}
	for strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") && isBalancedParens(expr[1:len(expr)-1]) {
		expr = strings.TrimSpace(expr[1 : len(expr)-1])
	}
	if parts := splitTopLevel(expr, " AND "); len(parts) > 1 {
		for _, p := range parts {
			if !evalF2Expr(p, args, row) {
				return false
			}
		}
		return true
	}
	if parts := splitTopLevel(expr, " OR "); len(parts) > 1 {
		for _, p := range parts {
			if evalF2Expr(p, args, row) {
				return true
			}
		}
		return false
	}

	upper := strings.ToUpper(expr)
	if strings.ReplaceAll(expr, " ", "") == "1=1" {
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
	for _, op := range []string{" <> ", " != "} {
		if idx := strings.Index(expr, op); idx > 0 {
			col := cleanColName(expr[:idx])
			rhs := strings.TrimSpace(expr[idx+len(op):])
			want := resolveRHS(rhs, args)
			return valStr(row[col]) != want
		}
	}
	if idx := strings.Index(expr, " > "); idx > 0 {
		col := cleanColName(expr[:idx])
		rhs := strings.TrimSpace(expr[idx+3:])
		return compareF2Greater(row[col], resolveRawRHS(rhs, args))
	}
	if idx := strings.Index(expr, " < "); idx > 0 {
		col := cleanColName(expr[:idx])
		rhs := strings.TrimSpace(expr[idx+3:])
		return compareF2Greater(resolveRawRHS(rhs, args), row[col])
	}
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

func resolveRawRHS(rhs string, args []driver.Value) driver.Value {
	rhs = strings.TrimSpace(rhs)
	if strings.HasPrefix(rhs, "$") {
		var idx int
		if _, err := fmt.Sscanf(rhs[1:], "%d", &idx); err == nil && idx >= 1 && idx <= len(args) {
			return args[idx-1]
		}
	}
	return resolveRHS(rhs, args)
}

func toF2Time(v driver.Value) (time.Time, bool) {
	switch tv := v.(type) {
	case time.Time:
		return tv.UTC(), true
	case string:
		for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05-07", "2006-01-02"} {
			if parsed, err := time.Parse(layout, strings.TrimSpace(tv)); err == nil {
				return parsed.UTC(), true
			}
		}
	}
	return time.Time{}, false
}

func compareF2Greater(a, b driver.Value) bool {
	if a == nil || b == nil {
		return false
	}
	if ta, okA := toF2Time(a); okA {
		if tb, okB := toF2Time(b); okB {
			return ta.After(tb)
		}
	}
	if ai, okA := toF2Int64(a); okA {
		if bi, okB := toF2Int64(b); okB {
			return ai > bi
		}
	}
	return valStr(a) > valStr(b)
}

func toF2Int64(v driver.Value) (int64, bool) {
	switch n := v.(type) {
	case int64:
		return n, true
	case int:
		return int64(n), true
	case int32:
		return int64(n), true
	case float64:
		return int64(n), true
	case string:
		var parsed int64
		if _, err := fmt.Sscanf(strings.TrimSpace(n), "%d", &parsed); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

func (c *fase2Conn) insertRow(table, query string, args []driver.NamedValue) string {
	cols := parseInsertedColumns(query)
	if len(cols) == 0 {
		return uuid.NewString()
	}

	upper := strings.ToUpper(query)
	isOnConflict := strings.Contains(upper, "ON CONFLICT")
	rowCount := 1
	if len(args) > len(cols) && len(args)%len(cols) == 0 {
		rowCount = len(args) / len(cols)
	}

	lastID := ""
	for r := 0; r < rowCount; r++ {
		row := make(map[string]driver.Value, len(cols)+2)
		base := r * len(cols)
		for i, col := range cols {
			if base+i < len(args) {
				row[strings.ToLower(col)] = args[base+i].Value
			}
		}
		id := valStr(row["id"])
		if id == "" {
			id = uuid.NewString()
			row["id"] = id
		}
		lastID = id

		if isOnConflict && table == "cbt_attempt_answers" {
			attID := valStr(row["attempt_id"])
			eqID := valStr(row["exam_question_id"])
			newSeq, _ := toF2Int64(row["client_seq"])
			updated := false
			for _, existing := range c.store.tables[table] {
				if valStr(existing["attempt_id"]) == attID && valStr(existing["exam_question_id"]) == eqID {
					curSeq, _ := toF2Int64(existing["client_seq"])
					if newSeq >= curSeq {
						existing["answer_json"] = row["answer_json"]
						existing["client_seq"] = row["client_seq"]
						existing["is_flagged"] = row["is_flagged"]
						existing["updated_at"] = row["updated_at"]
					}
					updated = true
					break
				}
			}
			if updated {
				continue
			}
		}

		c.store.tables[table] = append(c.store.tables[table], row)
	}
	return lastID
}

func (c *fase2Conn) updateRows(table, query string, args []driver.NamedValue) int64 {
	upper := strings.ToUpper(query)
	setIdx := strings.Index(upper, " SET ")
	if setIdx < 0 {
		return 0
	}
	whereIdx := strings.Index(upper, " WHERE ")
	setPart := query[setIdx+5:]
	if whereIdx > setIdx {
		setPart = query[setIdx+5 : whereIdx]
	}

	assigns := reF2SetAssign.FindAllStringSubmatch(setPart, -1)
	incrs := reF2SetIncr.FindAllStringSubmatch(setPart, -1)
	coalesces := reF2SetCoalesce.FindAllStringSubmatch(setPart, -1)
	rows := c.store.tables[table]
	var affected int64
	for _, row := range rows {
		if evalF2Where(query, args, row) {
			for _, m := range assigns {
				col := strings.ToLower(m[1])
				rawVal := m[2]
				switch {
				case strings.EqualFold(rawVal, "NULL"):
					row[col] = nil
				case strings.EqualFold(rawVal, "true"):
					row[col] = true
				case strings.EqualFold(rawVal, "false"):
					row[col] = false
				case strings.HasPrefix(rawVal, "$"):
					var idx int
					_, _ = fmt.Sscanf(rawVal[1:], "%d", &idx)
					if idx >= 1 && idx <= len(args) {
						row[col] = args[idx-1].Value
					}
				}
			}
			for _, m := range incrs {
				col := strings.ToLower(m[1])
				srcCol := strings.ToLower(m[2])
				var delta int64
				_, _ = fmt.Sscanf(m[3], "%d", &delta)
				cur, _ := toF2Int64(row[srcCol])
				row[col] = cur + delta
			}
			for _, m := range coalesces {
				col := strings.ToLower(m[1])
				srcCol := strings.ToLower(m[2])
				if row[srcCol] == nil {
					var idx int
					_, _ = fmt.Sscanf(m[3][1:], "%d", &idx)
					if idx >= 1 && idx <= len(args) {
						row[col] = args[idx-1].Value
					}
				}
			}
			affected++
		}
	}
	return affected
}

func (c *fase2Conn) deleteRows(table, query string, args []driver.NamedValue) int64 {
	rows := c.store.tables[table]
	kept := make([]map[string]driver.Value, 0, len(rows))
	var removed int64
	for _, row := range rows {
		if evalF2Where(query, args, row) {
			removed++
			continue
		}
		kept = append(kept, row)
	}
	c.store.tables[table] = kept
	return removed
}

func (c *fase2Conn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	table := extractF2Table(query)
	if c.store.onQueryHook != nil {
		if err := c.store.onQueryHook(table, query, args); err != nil {
			return nil, err
		}
	}
	switch {
	case strings.HasPrefix(upper, "INSERT"):
		c.insertRow(table, query, args)
		return driver.RowsAffected(1), nil
	case strings.HasPrefix(upper, "UPDATE"):
		n := c.updateRows(table, query, args)
		return driver.RowsAffected(n), nil
	case strings.HasPrefix(upper, "DELETE"):
		n := c.deleteRows(table, query, args)
		return driver.RowsAffected(n), nil
	default:
		return driver.RowsAffected(1), nil
	}
}

func (c *fase2Conn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.store.mu.Lock()
	defer c.store.mu.Unlock()

	upper := strings.ToUpper(strings.TrimSpace(query))
	table := extractF2Table(query)

	if c.store.onQueryHook != nil {
		if err := c.store.onQueryHook(table, query, args); err != nil {
			return nil, err
		}
	}

	if strings.HasPrefix(upper, "INSERT") {
		id := c.insertRow(table, query, args)
		return &fase1Rows{cols: []string{"id"}, data: [][]driver.Value{{id}}}, nil
	}

	allRows := c.store.tables[table]
	var matched []map[string]driver.Value
	for _, r := range allRows {
		if evalF2Where(query, args, r) {
			matched = append(matched, r)
		}
	}

	if strings.Contains(upper, "COUNT(*)") {
		return &fase1Rows{cols: []string{"count"}, data: [][]driver.Value{{int64(len(matched))}}}, nil
	}

	// Collect union of all columns present in matched rows (or select list if explicit).
	colSet := map[string]bool{}
	cols := []string{}
	fromIdx := strings.Index(upper, " FROM ")
	if fromIdx > 7 && strings.HasPrefix(upper, "SELECT ") {
		sel := strings.TrimSpace(query[7:fromIdx])
		if sel != "*" && !strings.HasSuffix(sel, ".*") {
			for _, part := range strings.Split(sel, ",") {
				cn := cleanColName(part)
				if cn != "" && !colSet[cn] {
					colSet[cn] = true
					cols = append(cols, cn)
				}
			}
		}
	}
	if len(cols) == 0 {
		for _, r := range matched {
			for k := range r {
				if !colSet[k] {
					colSet[k] = true
					cols = append(cols, k)
				}
			}
		}
	}
	if len(cols) == 0 {
		cols = []string{"id"}
	}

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

// fase2TestEnv sets up a complete 2-school Aksara Kelas environment wired through real NewRouter.
type fase2TestEnv struct {
	Store  *fase2Store
	DB     *database.GormDatabase
	Router *gin.Engine
	APIKey string
	IDs    map[string]string
}

var (
	fase2TestPwHashOnce sync.Once
	fase2TestPwHash     string
)

func cachedFase2TestPasswordHash() string {
	fase2TestPwHashOnce.Do(func() {
		fase2TestPwHash, _ = auth.HashPassword("Password123!")
	})
	return fase2TestPwHash
}

func setupFase2TestEnv(t *testing.T) *fase2TestEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	middleware.ResetStudentTokenRevocationForTest()
	t.Setenv("API_SECRET_KEY", "test-fase2-api-key")
	t.Setenv("JWT_SECRET_KEY", "test-fase2-jwt-secret-key-32bytes!")
	t.Setenv("STUDENT_TOKEN_PEPPER", "test-fase2-student-pepper")
	t.Setenv("STORAGE_DRIVER", "filesystem")
	t.Setenv("UPLOAD_DIR", t.TempDir())
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_ADDR", "")
	auth.JwtKey = []byte("test-fase2-jwt-secret-key-32bytes!")

	store := newFase2Store()
	now := time.Now().UTC()
	futureExp := now.Add(365 * 24 * time.Hour)
	futureGrace := futureExp.Add(30 * 24 * time.Hour)

	ids := map[string]string{
		"schoolA":   uuid.NewString(),
		"schoolB":   uuid.NewString(),
		"ayA":       uuid.NewString(),
		"semA":      uuid.NewString(),
		"classA":    uuid.NewString(),
		"classA2":   uuid.NewString(),
		"classB":    uuid.NewString(),
		"subjMath":  uuid.NewString(),
		"subjIPA":   uuid.NewString(),
		"subjB":     uuid.NewString(),
		"adminA":    uuid.NewString(),
		"kepsekA":   uuid.NewString(),
		"waliA":     uuid.NewString(),
		"guruMathA": uuid.NewString(),
		"guruIPAA":  uuid.NewString(),
		"siswaA1U":  uuid.NewString(),
		"siswaA2U":  uuid.NewString(),
		"parentA1":  uuid.NewString(),
		"studentA1": uuid.NewString(),
		"studentA2": uuid.NewString(),
		"studentA3": uuid.NewString(), // in classA2 (different class)
		"studentB1": uuid.NewString(),
		"taMath":    uuid.NewString(),
		"taIPA":     uuid.NewString(),
		"taB":       uuid.NewString(),
		"enrA1":     uuid.NewString(),
		"enrA2":     uuid.NewString(),
		"enrA3":     uuid.NewString(),
		"adminB":    uuid.NewString(),
	}

	pwHash := cachedFase2TestPasswordHash()

	store.seedRow("schools", map[string]driver.Value{
		"id": ids["schoolA"], "name": "SMP Negeri 1 Aksara", "code": "SMPN1", "jenjang": "SMP",
		"subscription_status": "active", "subscription_plan": "tahunan_standar",
		"subscription_expires_at": futureExp, "subscription_grace_until": futureGrace,
	})
	store.seedRow("schools", map[string]driver.Value{
		"id": ids["schoolB"], "name": "SMP Negeri 2 Lain", "code": "SMPN2", "jenjang": "SMP",
		"subscription_status": "active", "subscription_plan": "tahunan_standar",
		"subscription_expires_at": futureExp, "subscription_grace_until": futureGrace,
	})

	store.seedRow("academic_years", map[string]driver.Value{
		"id": ids["ayA"], "school_id": ids["schoolA"], "year": "2026/2027", "is_active": true,
	})
	store.seedRow("semesters", map[string]driver.Value{
		"id": ids["semA"], "school_id": ids["schoolA"], "academic_year_id": ids["ayA"], "name": "Ganjil", "order_no": int64(1), "is_active": true,
	})

	seedUser := func(id, username, role, schoolID, nama string) {
		store.seedRow("users", map[string]driver.Value{
			"id": id, "username": username, "role": role, "school_id": schoolID,
			"nama_lengkap": nama, "password": pwHash,
		})
	}
	seedUser(ids["adminA"], "admin.a", auth.RoleAdmin, ids["schoolA"], "Admin Sekolah A")
	seedUser(ids["kepsekA"], "kepsek.a", auth.RoleKepsek, ids["schoolA"], "Kepala Sekolah A")
	seedUser(ids["waliA"], "wali.a", auth.RoleWaliKelas, ids["schoolA"], "Wali Kelas 7A")
	seedUser(ids["guruMathA"], "guru.math", auth.RoleGuruMapel, ids["schoolA"], "Guru Matematika")
	seedUser(ids["guruIPAA"], "guru.ipa", auth.RoleGuruMapel, ids["schoolA"], "Guru IPA")
	seedUser(ids["siswaA1U"], "siswa.a1", auth.RoleSiswa, ids["schoolA"], "Andi Pratama")
	seedUser(ids["siswaA2U"], "siswa.a2", auth.RoleSiswa, ids["schoolA"], "Budi Santoso")
	seedUser(ids["parentA1"], "ortu.a1", auth.RoleOrangTua, ids["schoolA"], "Orang Tua Andi")
	seedUser(ids["adminB"], "admin.b", auth.RoleAdmin, ids["schoolB"], "Admin Sekolah B")

	store.seedRow("classes", map[string]driver.Value{
		"id": ids["classA"], "school_id": ids["schoolA"], "name": "VII-A",
		"grade_level": int64(7), "fase": "D", "academic_year_id": ids["ayA"], "homeroom_teacher_id": ids["waliA"],
	})
	store.seedRow("classes", map[string]driver.Value{
		"id": ids["classA2"], "school_id": ids["schoolA"], "name": "VII-B",
		"grade_level": int64(7), "fase": "D", "academic_year_id": ids["ayA"],
	})
	store.seedRow("classes", map[string]driver.Value{
		"id": ids["classB"], "school_id": ids["schoolB"], "name": "VII-A", "grade_level": int64(7), "fase": "D",
	})

	store.seedRow("books", map[string]driver.Value{
		"id": ids["subjMath"], "school_id": ids["schoolA"], "title": "Matematika", "code": "MTK", "subject_group": "wajib", "report_visible": true,
	})
	store.seedRow("books", map[string]driver.Value{
		"id": ids["subjIPA"], "school_id": ids["schoolA"], "title": "Ilmu Pengetahuan Alam", "code": "IPA", "subject_group": "wajib", "report_visible": true,
	})
	store.seedRow("books", map[string]driver.Value{
		"id": ids["subjB"], "school_id": ids["schoolB"], "title": "Matematika B", "code": "MTK", "subject_group": "wajib", "report_visible": true,
	})

	store.seedRow("students", map[string]driver.Value{
		"id": ids["studentA1"], "school_id": ids["schoolA"], "class_id": ids["classA"],
		"user_id": ids["siswaA1U"], "nama": "Andi Pratama", "nis": "26001", "nisn": "0099001122", "status": "aktif",
	})
	store.seedRow("students", map[string]driver.Value{
		"id": ids["studentA2"], "school_id": ids["schoolA"], "class_id": ids["classA"],
		"user_id": ids["siswaA2U"], "nama": "Budi Santoso", "nis": "26002", "nisn": "0099001123", "status": "aktif",
	})
	store.seedRow("students", map[string]driver.Value{
		"id": ids["studentA3"], "school_id": ids["schoolA"], "class_id": ids["classA2"],
		"nama": "Citra Kelas Lain", "nis": "26003", "nisn": "0099001124", "status": "aktif",
	})
	store.seedRow("students", map[string]driver.Value{
		"id": ids["studentB1"], "school_id": ids["schoolB"], "class_id": ids["classB"],
		"nama": "Doni Sekolah B", "nis": "26901", "status": "aktif",
	})

	store.seedRow("student_enrollments", map[string]driver.Value{
		"id": ids["enrA1"], "school_id": ids["schoolA"], "student_id": ids["studentA1"], "class_id": ids["classA"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})
	store.seedRow("student_enrollments", map[string]driver.Value{
		"id": ids["enrA2"], "school_id": ids["schoolA"], "student_id": ids["studentA2"], "class_id": ids["classA"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})
	store.seedRow("student_enrollments", map[string]driver.Value{
		"id": ids["enrA3"], "school_id": ids["schoolA"], "student_id": ids["studentA3"], "class_id": ids["classA2"],
		"academic_year": "2026/2027", "semester": int64(1), "is_active": true,
	})

	store.seedRow("parent_student_links", map[string]driver.Value{
		"id": uuid.NewString(), "school_id": ids["schoolA"], "parent_user_id": ids["parentA1"],
		"student_id": ids["studentA1"], "relationship": "ibu", "is_primary": true,
	})

	store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": ids["taMath"], "school_id": ids["schoolA"], "academic_year_id": ids["ayA"], "semester_id": ids["semA"],
		"class_id": ids["classA"], "subject_id": ids["subjMath"], "teacher_id": ids["guruMathA"], "is_active": true,
	})
	store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": ids["taIPA"], "school_id": ids["schoolA"], "academic_year_id": ids["ayA"], "semester_id": ids["semA"],
		"class_id": ids["classA"], "subject_id": ids["subjIPA"], "teacher_id": ids["guruIPAA"], "is_active": true,
	})
	store.seedRow("teaching_assignments", map[string]driver.Value{
		"id": ids["taB"], "school_id": ids["schoolB"], "academic_year_id": uuid.NewString(), "semester_id": uuid.NewString(),
		"class_id": ids["classB"], "subject_id": ids["subjB"], "teacher_id": ids["adminB"], "is_active": true,
	})

	db := newFase2TestDB(store)
	ctx := context.Background()
	router := NewRouter(zap.NewNop(), db, &ctx)

	return &fase2TestEnv{
		Store:  store,
		DB:     db,
		Router: router,
		APIKey: "test-fase2-api-key",
		IDs:    ids,
	}
}

func (e *fase2TestEnv) jwtFor(t *testing.T, userID, username, role, schoolID string) string {
	t.Helper()
	var sid *string
	if schoolID != "" {
		s := schoolID
		sid = &s
	}
	tok, err := auth.GenerateAccessTokenWithUserID(userID, username, role, sid)
	if err != nil {
		t.Fatalf("failed to generate jwt: %v", err)
	}
	return tok
}

func (e *fase2TestEnv) doJSON(method, path, jwtToken string, body any) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("X-API-Key", e.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if jwtToken != "" {
		req.Header.Set("Authorization", "Bearer "+jwtToken)
	}
	req.RemoteAddr = "203.0.113.10:12345"
	w := httptest.NewRecorder()
	e.Router.ServeHTTP(w, req)
	return w
}

// Helper valid 1x1 PNG bytes for upload / avatar tests
var validTinyPNGBytes = []byte{
	0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
	0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x02, 0x00, 0x00, 0x00, 0x90, 0x77, 0x53,
	0xDE, 0x00, 0x00, 0x00, 0x0C, 0x49, 0x44, 0x41,
	0x54, 0x08, 0xD7, 0x63, 0xF8, 0xCF, 0xC0, 0x00,
	0x00, 0x03, 0x01, 0x01, 0x00, 0x18, 0xDD, 0x8D,
	0xB0, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E,
	0x44, 0xAE, 0x42, 0x60, 0x82,
}

var validTinyPDFBytes = []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")

// unused helper silence
var _ = models.AuditLog{}
