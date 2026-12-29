package handlers

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func privatePostgres(t *testing.T) *gorm.DB {
	t.Helper()
	sock := os.Getenv("ARMORY_TEST_PG_SOCKET")
	if sock == "" {
		t.Skip("run scripts/verify-iam-postgres.py")
	}
	if filepath.Dir(sock) != "/tmp" || !strings.HasPrefix(filepath.Base(sock), "iam-pg-") || strings.ContainsAny(sock, " =\\'\n\t") {
		t.Fatal("use verify-iam-postgres.py")
	}
	db, err := gorm.Open(postgres.Open("host="+sock+" dbname=postgres sslmode=disable"), &gorm.Config{})
	requireOK(t, err)
	pool, err := db.DB()
	requireOK(t, err)
	t.Cleanup(func() { pool.Close() })
	return db
}

func TestPostgresScope(t *testing.T) {
	db := privatePostgres(t)
	must := func(err error) { t.Helper(); requireOK(t, err) }
	must(db.Exec("CREATE TABLE scope_work(id text PRIMARY KEY,revision bigint,company text,phone text,amount bigint,active boolean,tags jsonb)").Error)
	must(db.Exec(`INSERT INTO scope_work VALUES ('a',1,'A','hidden',9,true,'["X"]'),('b',1,'a','other',20,true,'["X"]'),('c',1,'A','other',21,true,'["Y"]')`).Error)
	fields := scope.Schema{}
	for key, kind := range map[string]string{"id": "string", "revision": "integer", "company": "string", "phone": "string", "amount": "integer", "active": "boolean", "tags": "string"} {
		fields[key] = scope.Field{Column: key, Type: kind, Many: key == "tags"}
	}
	val := func(x string) scope.Value { return scope.Value{Type: "string", Values: []string{x}} }
	expr := func(op, k, v string) *scope.Expr {
		x := val(v)
		return &scope.Expr{Op: op, Left: &scope.Operand{Key: k}, Right: &scope.Operand{Constant: &x}}
	}
	rule := scope.Rule{When: &scope.Expr{Op: "and", Args: []*scope.Expr{expr("eq", "company", "A"), expr("contains", "tags", "X")}}, Read: []string{"id", "company", "amount", "revision", "active"}, Mask: []string{"phone"}, Export: []string{"id", "phone"}, Filter: []string{"company"}, Sort: []string{"amount"}, Update: []string{"amount", "company"}, Aggregate: []string{"amount", "company"}}
	plan, err := scope.Compile("v2", fields, nil, []scope.Rule{rule})
	requireOK(t, err)
	q := scope.Query{IDKey: "id", Export: true, Order: []scope.Order{{Key: "amount"}}, Filters: []scope.Filter{{Key: "company", Op: "eq", Value: val("A")}}}
	page, err := plan.Query(db, "scope_work", q)
	requireOK(t, err)
	if page.Total != 1 || len(page.Rows) != 1 || len(page.Rows[0]) != 2 || page.Rows[0]["id"] != "a" || page.Rows[0]["phone"] != "***" {
		t.Fatal("scope or mask bypassed")
	}
	update := func(id, k string, v scope.Value) error {
		return db.Transaction(func(tx *gorm.DB) error {
			return plan.Mutate(tx, "scope_work", scope.Mutation{ID: id, Revision: 1, Patch: map[string]*scope.Value{k: &v}}, func(scope.Facts, scope.Facts) error { return nil })
		})
	}
	amount := scope.Value{Type: "integer", Values: []string{"12"}}
	if update("b", "amount", amount) == nil || update("a", "company", val("B")) == nil {
		t.Fatal("unauthorized mutation")
	}
	must(update("a", "amount", amount))
	if update("a", "amount", amount) == nil {
		t.Fatal("stale write")
	}
	rows, err := plan.Aggregate(db, "scope_work", scope.Query{IDKey: "id"}, scope.Aggregate{Key: "amount", Functions: []string{"sum", "count"}, Groups: []string{"company"}})
	requireOK(t, err)
	if len(rows) != 1 || rows[0]["sum"] != int64(12) || rows[0]["count"] != int64(1) {
		t.Fatal(rows)
	}
	must(db.Exec("CREATE VIEW scope_view AS SELECT * FROM scope_work").Error)
	if _, err := plan.Query(db, "scope_view", q); err == nil {
		t.Fatal("view accepted")
	}
	must(db.Exec("ALTER TABLE scope_work ADD COLUMN reviewer_id text").Error)
	if err := db.Transaction(func(tx *gorm.DB) error { return scope.CheckPostgres(tx, "scope_work", fields, true) }); err == nil {
		t.Fatal("unregistered reviewer accepted")
	}
}
