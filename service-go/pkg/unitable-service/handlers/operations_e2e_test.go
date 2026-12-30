package handlers

import (
	"bytes"
	"context"
	"os"
	"testing"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	api "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/go/pkg/armory/unitable"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	host "github.com/ncraft-io/armory/service-go/internal/authing-server"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	accounts "github.com/ncraft-io/armory/service-go/pkg/authing-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/hook"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

func TestDataOperations(t *testing.T) {
	m := testauth.New(t)
	admin := testauth.Context(testauth.Token(t, m, testauth.User(t, m, "admin", "d", true, true), "access"))
	user := testauth.Context(testauth.Token(t, m, testauth.User(t, m, "alice", "d", false, true), "access"))
	iam := host.NewEndpoints(nil, accounts.NewServiceWithManager(m))
	const name = "scope_operations"
	const resource = "table:test." + name
	const query = "query:test.review_items"
	server := NewService().(unitableServer)
	fields := []string{"id", "company_id", "project_id", "applicable_disciplines", "model_allowed", "revision", "title", "status", "reviewer_id", "phone", "department_id"}
	var cols []*unitable.Column
	var policyCols []*auth.DataColumn
	for _, k := range fields {
		col := &unitable.Column{Name: k, Type: "string"}
		rule := &auth.DataColumn{Key: k, ValueType: "string"}
		switch k {
		case "revision":
			col.Type, rule.ValueType = "integer", "integer"
		case "applicable_disciplines":
			col.Format, rule.Many = "json", true
		case "model_allowed":
			col.Type, rule.ValueType = "bool", "boolean"
		}
		cols = append(cols, col)
		policyCols = append(policyCols, rule)
	}
	cols = append(cols, &unitable.Column{Name: "extra", Type: "string"})
	table, err := server.CreateTable(context.Background(), &pb.CreateTableRequest{Database: "test", Table: &unitable.Table{Name: name, JsonStyle: "lowerCamel", Columns: cols}})
	requireOK(t, err)
	actions := []string{"row.read", "row.create", "row.update", "row.delete", "row.export", "row.stat", "row.hook"}
	policy := &auth.Policy{Id: "lookup", Domain: "d", Revision: 1, Effect: auth.Policy_EFFECT_ALLOW}
	for _, act := range actions {
		policy.Permissions = append(policy.Permissions, &auth.Permission{Resource: resource, Action: act})
	}
	policy.Permissions = append(policy.Permissions, &auth.Permission{Resource: query, Action: "run"})
	for _, r := range []any{
		&auth.IdentityDomain{Id: "d", Name: "test"},
		&auth.OrgUnit{Id: "A", Domain: "d", Kind: "company", CompanyId: "A"},
		&auth.OrgUnit{Id: "Team", Domain: "d", CompanyId: "A", Kind: "department", ParentId: "A"},
		&auth.Employee{Id: "employee", Domain: "d", CompanyId: "A", UserId: "alice"},
		&auth.Position{Id: "job", Domain: "d", CompanyId: "A", DepartmentId: "Team"},
		&auth.Assignment{Id: "primary", Domain: "d", CompanyId: "A", EmployeeId: "employee", DepartmentId: "Team", PositionId: "job", StartTime: core.FromTime(time.Now().Add(-time.Hour)), IsPrimary: true},
		&auth.Application{Id: "docs", Name: "Standards", Domain: "d", Environment: "prod", Audience: "docs-prod", Service: "armory.unitable.v1.Unitable", OwnerId: "admin"},
		&auth.Admission{Id: "allow", Domain: "d", CompanyId: "A", Application: "docs", Environment: "prod", SubjectType: "company", SubjectId: "A"},
		&auth.Resource{Id: resource, Kind: "table", Domain: "d", Application: "docs", Environment: "prod", Actions: actions},
		&auth.Resource{Id: query, Kind: "query", Domain: "d", Application: "docs", Environment: "prod", Actions: []string{"run"}},
		&auth.Policy{Id: "only-read", Domain: "d", Revision: 1, Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: resource, Action: "row.read"}}},
		policy,
		&auth.Role{Id: "review", Domain: "d", PolicyIds: []string{"lookup"}},
		&auth.Binding{Id: "b", Domain: "d", SubjectType: "user", SubjectId: "alice", EmployeeId: "employee", CompanyId: "A", Resource: "*", RoleId: "review", RoleCeiling: []string{"review"}, Application: "docs", Environment: "prod"},
	} {
		requireOK(t, m.DB.Create(r).Error)
	}
	qualification := authing.Qualification{Domain: "d", EmployeeID: "employee", CompanyID: "A", Application: "docs", Environment: "prod", Revision: 1, ExpiresAt: time.Now().Add(time.Hour), Disciplines: []string{"structure"}, ProjectIDs: []string{"P"}}
	requireOK(t, m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, qualification) }))
	definition := &unitable.DbQuery{Name: "review_items", Database: "test", Sql: "SELECT id, title, department_id FROM " + name, Columns: []*unitable.Column{{Name: "id", Type: "string"}, {Name: "title", Type: "string"}, {Name: "department_id", Type: "string"}}}
	server.Queries()["test.review_items"] = definition
	defer delete(server.Queries(), "test.review_items")
	dataQuery := &auth.DataQuery{Name: "review_items", Fields: []string{"id", "title", "department_id"}, RelationKey: "department_id", RelatedTable: name, RelatedFields: []string{"id", "title"}, DefinitionDigest: DataQueryDigest(server.configuredQuery("test", "review_items"))}
	draft := &auth.DataPolicyDraft{
		PolicyId: "ops", Domain: "d", Application: "docs", Environment: "prod", Resource: resource, Mapping: "unitable.columns.v2", Columns: policyCols, Queries: []*auth.DataQuery{dataQuery},
		Rules: []*auth.DataRule{{PolicyId: "lookup", Read: []string{"id", "revision", "title", "department_id"}, Mask: []string{"phone"}, FilterFields: []string{"title"}, StatFields: []string{"title", "phone", "revision"}, CreateFields: []string{"project_id", "applicable_disciplines", "model_allowed", "title", "phone"}, UpdateFields: []string{"title", "phone"}, DeleteRows: true, ExportFields: []string{"id", "phone"}}},
	}
	// The read rule cannot borrow the separate lookup policy's delete action.
	draft.Rules = append(draft.Rules, &auth.DataRule{PolicyId: "only-read", DeleteRows: true})
	if _, err := iam.SaveDataPolicy(admin, &api.SaveDataPolicyRequest{Input: draft}); !core.IsInvalidArgumentError(err) {
		t.Fatalf("delete was not checked on its own action policy: %v", err)
	}
	draft.Rules = draft.Rules[:1]
	state, err := iam.SaveDataPolicy(admin, &api.SaveDataPolicyRequest{Input: draft})
	requireOK(t, err)
	challenge, err := iam.BeginStepUp(admin, &api.BeginStepUpRequest{Input: &auth.StepUpTarget{Operation: "publish_policy", Application: "docs", Target: "ops@1"}})
	requireOK(t, err)
	proof, err := iam.VerifyStepUp(admin, &api.VerifyStepUpRequest{Input: &auth.StepUpInput{Challenge: challenge.Challenge, Password: "test-password"}})
	requireOK(t, err)
	_, err = iam.PublishDataPolicy(admin, &api.PublishDataPolicyRequest{Input: &auth.DataPolicyTarget{PolicyId: "ops", Revision: state.Draft.Revision, Proof: proof.Proof}})
	requireOK(t, err)
	app, err := iam.EnterApplication(user, &api.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "employee"}})
	requireOK(t, err)
	ctx := testauth.Context(app.Token)
	db := synchro.GetDataDB("test")
	if os.Getenv("ARMORY_TEST_PG_SOCKET") != "" {
		business := privatePostgres(t)
		requireOK(t, business.Exec(`CREATE TABLE scope_operations(id text PRIMARY KEY,company_id text,project_id text,applicable_disciplines jsonb,model_allowed boolean,revision bigint,title text,status text,reviewer_id text,phone text,department_id text,extra text)`).Error)
		original := db.DB
		db.DB = business
		t.Cleanup(func() { db.DB = original })
	}
	for _, r := range [][]string{{"1", "A", "draft", "employee", "2"}, {"2", "B", "draft", "employee", ""}, {"3", "A", "published", "employee", "1"}, {"4", "A", "draft", "other", "1"}} {
		requireOK(t, db.Table(table.Name).Create(map[string]any{"id": r[0], "company_id": r[1], "status": r[2], "reviewer_id": r[3], "department_id": r[4], "title": "name" + r[0], "phone": "private", "extra": "new", "revision": 1, "model_allowed": false, "project_id": "P", "applicable_disciplines": `["structure"]`}).Error)
	}
	endpoints := svc.Endpoints{
		DeleteRowEndpoint:       svc.MakeDeleteRowEndpoint(server),
		BatchDeleteRowsEndpoint: svc.MakeBatchDeleteRowsEndpoint(server),
		UpdateRowEndpoint:       svc.MakeUpdateRowEndpoint(server),
		BatchUpdateRowsEndpoint: svc.MakeBatchUpdateRowsEndpoint(server),
		CreateRowEndpoint:       svc.MakeCreateRowEndpoint(server),
		ExportRowEndpoint:       svc.MakeExportRowEndpoint(server),
		GetRowStatEndpoint:      svc.MakeGetRowStatEndpoint(server),
		ListRowEndpoint:         svc.MakeListRowEndpoint(server),
		RunDbQueryEndpoint:      svc.MakeRunDbQueryEndpoint(server),
	}
	endpoints = svc.SecureEndpoints(WrapEndpoints(endpoints, nil), server, map[string]any{"security": m})
	deny := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("expected rejection")
		}
	}
	page, err := endpoints.ExportRow(ctx, &pb.ExportRowRequest{Database: "test", Table: name})
	requireOK(t, err)
	if page.TotalCount != 3 || len(page.Objects) != 3 || page.Objects[0].GetString("phone") != "***" || len(page.Objects[0].Vals) != 2 {
		t.Fatal("wrong export")
	}
	_, err = endpoints.ExportRow(ctx, &pb.ExportRowRequest{Database: "test", Table: name, FieldMask: core.NewFieldMask("title")})
	deny(err)
	xlsx, err := endpoints.ExportRow(ctx, &pb.ExportRowRequest{Database: "test", Table: name, Filename: "test.xlsx"})
	requireOK(t, err)
	book, err := excelize.OpenReader(bytes.NewReader(xlsx.Objects[0].GetValue("@fileContent").GetBytes()))
	requireOK(t, err)
	defer book.Close()
	xrows, err := book.GetRows("Sheet1")
	requireOK(t, err)
	if len(xrows) != 4 || len(xrows[0]) != 2 || xrows[1][1] != "***" {
		t.Fatal("spreadsheet scope")
	}
	result, err := endpoints.GetRowStat(ctx, &pb.GetRowStatRequest{Database: "test", Table: name, Stats: []string{"sum revision"}})
	requireOK(t, err)
	if result.GetValue("revision").GetObjectArray()[0].GetInt64("sum") != 3 {
		t.Fatal("scope aggregate")
	}
	_, err = endpoints.GetRowStat(ctx, &pb.GetRowStatRequest{Database: "test", Table: name, Stats: []string{"count phone"}})
	deny(err)
	listed, err := endpoints.ListRow(ctx, &pb.ListRowRequest{Database: "test", Table: name, Query: "review_items"})
	requireOK(t, err)
	if listed.TotalCount != 3 || listed.Objects[0].GetValue("related") != nil || listed.Objects[1].GetValue("related").GetObject().GetString("title") != "name1" {
		t.Fatal("relation scope")
	}
	run := func() (*pb.RunDbQueryResponse, error) {
		return endpoints.RunDbQuery(ctx, &pb.RunDbQueryRequest{Database: "test", Id: "review_items"})
	}
	named, err := run()
	requireOK(t, err)
	if named.TotalCount != 3 {
		t.Fatal("query scope")
	}
	originalSQL := definition.Sql
	definition.Sql += " LIMIT 2"
	_, err = run()
	deny(err)
	definition.Sql = originalSQL
	h := hook.GetHook()
	pending, enabled := h.Pending(), h.Config.Enable
	h.Config.Enable = true
	defer func() { h.Config.Enable = enabled }()
	verified, err := m.Authenticate(ctx, false)
	requireOK(t, err)
	worker := context.Background()
	task, err := NewRevisionTask(verified, m, "test", name, "1", 1)
	requireOK(t, err)
	requireOK(t, task(worker))
	requireOK(t, task(worker))
	_, err = NewRevisionTask(verified, m, "test", name, "2", 1)
	deny(err)
	patch := func(id string) *core.Object {
		return core.NewObject().SetString("id", id).SetInt64("revision", 1).SetString("title", "")
	}
	save := func(id string, row *core.Object) error {
		_, err := endpoints.UpdateRow(ctx, &pb.UpdateRowRequest{Database: "test", Table: name, Id: id, Row: row})
		return err
	}
	for _, id := range []string{"2", "3", "4", "missing"} {
		deny(save(id, patch(id)))
	}
	deny(save("1", patch("1").SetString("extra", "unauthorized")))
	deny(save("1", patch("1").SetValue("title", core.NewObjectValue(core.NewObject().SetString("nested", "bad")))))
	_, err = endpoints.BatchUpdateRows(ctx, &pb.BatchUpdateRowsRequest{Database: "test", Table: name, Rows: []*core.Object{patch("1"), patch("3")}})
	deny(err)
	var count int64
	requireOK(t, db.Table(name).Where("revision=1 AND title<>'' AND extra='new'").Count(&count).Error)
	if count != 4 {
		t.Fatal("failed batch changed records")
	}
	if h.Pending() != pending {
		t.Fatal("rejected batch enqueued SQL hook")
	}
	if db.Dialector.Name() == "postgres" {
		requireOK(t, db.Exec("CREATE FUNCTION reject_side_effect() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'unexpected trigger'; END $$").Error)
		requireOK(t, db.Exec("CREATE TRIGGER unsafe_op AFTER UPDATE OR DELETE ON "+name+" FOR EACH ROW EXECUTE FUNCTION reject_side_effect()").Error)
	} else {
		requireOK(t, db.Exec("CREATE TRIGGER unsafe_op AFTER UPDATE ON "+name+" BEGIN UPDATE "+name+" SET title='side_effect'; END").Error)
	}
	deny(save("1", patch("1")))
	remove := func(id string, rev int64) error {
		_, err := endpoints.DeleteRow(ctx, &pb.DeleteRowRequest{Database: "test", Table: name, Id: id, Revision: rev})
		return err
	}
	if err := remove("1", 1); !core.IsPermissionDeniedError(err) {
		t.Fatalf("trigger not rejected: %v", err)
	}
	if db.Dialector.Name() == "postgres" {
		requireOK(t, db.Exec("DROP TRIGGER unsafe_op ON "+name).Error)
	} else {
		requireOK(t, db.Exec("DROP TRIGGER unsafe_op").Error)
	}
	requireOK(t, db.Table(name).Where("revision=1 AND title<>'side_effect'").Count(&count).Error)
	if count != 4 {
		t.Fatal("side effect after denied update")
	}
	var change core.Object
	requireOK(t, jsoniter.UnmarshalFromString(`{"revision":1,"title":"","phone":null}`, &change))
	requireOK(t, save("1", &change))
	deny(save("1", &change))
	requireOK(t, db.Table(name).Where("revision=2 AND title='' AND phone IS NULL AND extra='new'").Count(&count).Error)
	if count != 1 {
		t.Fatal("null, empty or absent field lost")
	}
	deny(task(worker))
	masked := func(paths ...string) error {
		_, err := endpoints.UpdateRow(ctx, &pb.UpdateRowRequest{Database: "test", Table: name, Id: "1", Row: core.NewObject().SetInt64("revision", 2).SetString("title", "fresh"), UpdateMask: &core.FieldMask{Paths: paths}})
		return err
	}
	deny(masked())
	deny(masked("phone"))
	deny(masked("title.nested"))
	deny(masked("title", "title"))
	requireOK(t, masked("title"))
	create := core.NewObject().SetString("title", "new").SetString("projectId", "P").SetBool("modelAllowed", false).SetValue("applicableDisciplines", core.NewArrayValue(core.NewStringValue("structure")))
	created, err := endpoints.CreateRow(ctx, &pb.CreateRowRequest{Database: "test", Table: name, Row: create})
	requireOK(t, err)
	if created.GetString("id") == "" || created.GetInt64("revision") != 1 {
		t.Fatal("wrong creation receipt")
	}

	requireOK(t, db.Table(name).Where("id=? AND company_id='A' AND NOT model_allowed AND reviewer_id='employee' AND status='draft'", created.GetString("id")).Count(&count).Error)
	if count != 1 {
		t.Fatal("bad creation defaults")
	}
	t.Run("versioned delete", func(t *testing.T) {
		verifyScopedDelete(t, ctx, endpoints, db.DB, name, created.GetString("id"), app.Token)
	})
	// A page opened by the old reviewer cannot be saved after reassignment.
	requireOK(t, db.Table(name).Where("id='4'").Updates(map[string]any{"reviewer_id": "employee", "revision": 2}).Error)
	if err := save("4", patch("4")); !core.IsAlreadyExistsError(err) {
		t.Fatalf("expected stale revision, got %v", err)
	}
	requireOK(t, save("4", patch("4").SetInt64("revision", 2)))
	requireOK(t, db.Table(name).Where("id='4'").Updates(map[string]any{"status": "published", "revision": 4}).Error)
	deny(save("4", patch("4").SetInt64("revision", 4).SetString("title", "rejected")))
	requireOK(t, db.Table(name).Where("id='4' AND title='' AND revision=4").Count(&count).Error)
	if count != 1 {
		t.Fatal("published record overwritten")
	}
	// A validated request cannot reuse its old plan after the qualification
	// changes, even if the new qualification still covers this project.
	previous, err := m.DataAccess(verified, resource, "row.delete", "test", "")
	requireOK(t, err)
	qualification.Revision++
	requireOK(t, m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, qualification) }))
	stale := &readScope{resource: resource, action: "row.delete", manager: m, plan: previous.Plan}
	_, err = server.deleteScoped(verified, stale, "test", name, []string{"1"}, []int64{3})
	deny(err)
	task, err = NewRevisionTask(verified, m, "test", name, "1", 3)
	requireOK(t, err)
	requireOK(t, task(worker))
	requireOK(t, m.DB.Delete(&auth.Binding{}, "id=?", "b").Error)
	deny(task(worker))
	deny(save("1", patch("1").SetInt64("revision", 3)))
	deny(remove("1", 3))
	_, err = run()
	deny(err)
	_, err = endpoints.ExportRow(ctx, &pb.ExportRowRequest{Database: "test", Table: name})
	deny(err)
	_, err = endpoints.GetRowStat(ctx, &pb.GetRowStatRequest{Database: "test", Table: name, Stats: []string{"sum revision"}})
	deny(err)
	requireOK(t, db.Table(name).Where("id='1' AND title='fresh' AND revision=3").Count(&count).Error)
	if count != 1 || h.Pending() != pending {
		t.Fatal("unexpected side effects after revocation")
	}
}
