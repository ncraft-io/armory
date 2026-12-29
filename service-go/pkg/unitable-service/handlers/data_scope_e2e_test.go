package handlers

import (
	"context"
	"fmt"
	"os"
	"slices"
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
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/gorm"
)

// T13–16 and the five-version acceptance fixture. The simulated delegated
// plan is never attached to a public PAT endpoint.
func TestPublishedScopeAcrossServices(t *testing.T) {
	m := testauth.New(t)
	m.Config.StepUpGrants = true
	admin := testauth.Context(testauth.Token(t, m, testauth.User(t, m, "admin", "d", true, true), "access"))
	user := testauth.Context(testauth.Token(t, m, testauth.User(t, m, "alice", "d", false, true), "access"))
	iam := host.NewEndpoints(nil, accounts.NewServiceWithManager(m))
	ctx := context.Background()
	server := NewService()
	const tableName = "scope_e2e"
	const resource = "table:test." + tableName
	columns := []*unitable.Column{{Name: "id", Type: "string"}, {Name: "company_id", Type: "string"}, {Name: "project_id", Type: "string"}, {Name: "applicable_disciplines", Type: "string", Format: "json"}, {Name: "model_allowed", Type: "bool"}, {Name: "title", Type: "string"}, {Name: "department_id", Type: "string"}, {Name: "phone", Type: "string"}, {Name: "extra", Type: "string"}}
	table, err := server.CreateTable(ctx, &pb.CreateTableRequest{Database: "test", Table: &unitable.Table{Name: tableName, Columns: columns, JsonStyle: "lowerCamel"}})
	requireOK(t, err)
	for _, r := range []any{
		&auth.IdentityDomain{Id: "d", Name: "test"},
		&auth.OrgUnit{Id: "A", Domain: "d", Kind: "company", CompanyId: "A"},
		&auth.OrgUnit{Id: "Team", Domain: "d", CompanyId: "A", Kind: "department", ParentId: "A"},
		&auth.Employee{Id: "employee", Domain: "d", CompanyId: "A", UserId: "alice"},
		&auth.Position{Id: "job", Domain: "d", CompanyId: "A", DepartmentId: "Team"},
		&auth.Assignment{Id: "primary", Domain: "d", CompanyId: "A", EmployeeId: "employee", DepartmentId: "Team", PositionId: "job", StartTime: core.FromTime(time.Now().Add(-time.Hour)), IsPrimary: true},
		&auth.Application{Id: "docs", Name: "Standards", Domain: "d", Environment: "prod", Audience: "docs-prod", Service: "armory.unitable.v1.Unitable", OwnerId: "admin"},
		&auth.Admission{Id: "allow", Domain: "d", CompanyId: "A", Application: "docs", Environment: "prod", SubjectType: "company", SubjectId: "A"},
		&auth.Resource{Id: resource, Kind: "table", Domain: "d", Application: "docs", Environment: "prod", Actions: []string{"row.read", "row.export"}},
		&auth.Policy{Id: "lookup", Domain: "d", Revision: 1, Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: resource, Action: "row.read"}}},
		&auth.Role{Id: "review", Domain: "d", PolicyIds: []string{"lookup"}},
	} {
		requireOK(t, m.DB.Create(r).Error)
	}
	proof := func(op, target string) string {
		t.Helper()
		c, err := iam.BeginStepUp(admin, &api.BeginStepUpRequest{Input: &auth.StepUpTarget{Application: "docs", Operation: op, Target: target}})
		requireOK(t, err)
		p, err := iam.VerifyStepUp(admin, &api.VerifyStepUpRequest{Input: &auth.StepUpInput{Challenge: c.Challenge, Password: "test-password"}})
		requireOK(t, err)
		return p.Proof
	}
	grant := &api.CreateBindingRequest{Binding: &auth.Binding{SubjectType: "user", SubjectId: "alice", CompanyId: "A", RoleId: "review", Resource: resource, Application: "docs", Environment: "prod", Domain: "d"}}
	if _, err := iam.CreateBinding(admin, grant); core.AsError(err) == nil || core.AsError(err).StatusCode() != 428 {
		t.Fatalf("missing proof: %v", err)
	}
	grant.Binding.Proof = proof("grant_role", "review@user@alice@A@"+resource)
	grant.Binding.Resource = "*"
	if _, err := iam.CreateBinding(admin, grant); err == nil {
		t.Fatal("grant proof transferred to a different resource")
	}
	grant.Binding.Resource = resource
	bound, err := iam.CreateBinding(admin, grant)
	requireOK(t, err)
	if bound.Proof != "" {
		t.Fatal("grant proof echoed")
	}
	var fixture struct {
		Version int
		Policy  string
		Subject struct {
			Company     string `json:"company_id"`
			Employee    string `json:"employee_id"`
			Disciplines []string
			Projects    []string `json:"project_ids"`
			Departments []string `json:"department_ids"`
		}
		Expected struct{ Human, Delegated, Phone []string }
		Rows     []map[string]any
	}
	raw, err := os.ReadFile("testdata/standards-cases.json")
	requireOK(t, err)
	requireOK(t, jsoniter.Unmarshal(raw, &fixture))
	subject := fixture.Subject
	if fixture.Version != 1 || fixture.Policy != "standards-policy.json" || len(fixture.Rows) != 8 || !slices.Equal(subject.Departments, []string{"Team"}) {
		t.Fatal("incorrect pilot fixture")
	}
	q := authing.Qualification{
		Domain: "d", EmployeeID: subject.Employee, CompanyID: subject.Company,
		Application: "docs", Environment: "prod", Revision: 1,
		ExpiresAt:   time.Now().Add(time.Hour).In(time.FixedZone("west", -12*3600)),
		Disciplines: subject.Disciplines, ProjectIDs: subject.Projects,
	}
	syncFacts := func() error {
		return m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, q) })
	}
	requireOK(t, syncFacts())
	if err := syncFacts(); err == nil {
		t.Fatal("stale qualification accepted")
	}
	raw, err = os.ReadFile("testdata/standards-policy.json")
	requireOK(t, err)
	draft := &auth.DataPolicyDraft{}
	requireOK(t, jsoniter.Unmarshal(raw, draft))
	expr := draft.Rules[1].When
	save := func() (*auth.DataPolicyState, error) {
		return iam.SaveDataPolicy(admin, &api.SaveDataPolicyRequest{Input: draft})
	}
	for _, op := range []string{"in", "not_in", "subset_of", "unknown"} {
		expr.Op = op
		if _, err := save(); err == nil {
			t.Fatalf("alias %s accepted", op)
		}
	}
	expr.Op = "contains"
	state, err := save()
	requireOK(t, err)
	if _, err = save(); err == nil {
		t.Fatal("stale draft accepted")
	}
	target := &auth.DataPolicyTarget{PolicyId: draft.PolicyId, Revision: state.Draft.Revision}
	readback, err := iam.GetDataPolicy(admin, &api.GetDataPolicyRequest{Input: target})
	requireOK(t, err)
	if !slices.Equal(readback.Draft.Rules[0].When.Args[1].Right.Constant.Values, []string{"P"}) || readback.Enabled {
		t.Fatal("set not normalized on readback")
	}
	if _, err := iam.GetDataPolicy(user, &api.GetDataPolicyRequest{Input: target}); err == nil {
		t.Fatal("employee read admin draft")
	}
	app, err := iam.EnterApplication(user, &api.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "employee"}})
	requireOK(t, err)
	signed := testauth.Context(app.Token)
	verified, err := m.Authenticate(signed, false)
	requireOK(t, err)
	if _, err := m.ReadScope(verified, resource, false); err == nil {
		t.Fatal("draft enabled")
	}
	target.Proof = proof("publish_policy", "standards@1")
	released, err := iam.PublishDataPolicy(admin, &api.PublishDataPolicyRequest{Input: target})
	requireOK(t, err)
	if !released.Enabled || released.Version != 1 || released.Draft.Revision != 2 {
		t.Fatal("wrong policy state")
	}
	if _, err := iam.PublishDataPolicy(admin, &api.PublishDataPolicyRequest{Input: target}); err == nil {
		t.Fatal("published twice")
	}
	decision, err := iam.CheckAccess(signed, &api.CheckAccessRequest{Resource: resource, Action: "row.read"})
	requireOK(t, err)
	if decision.Allowed {
		t.Fatal("boolean downgrade")
	}
	// Reuse the exact published policy, generated endpoints and denial
	// cases with business rows in PostgreSQL and identity in SQLite.
	if os.Getenv("ARMORY_TEST_PG_SOCKET") != "" {
		business := privatePostgres(t)
		requireOK(t, business.Exec(`CREATE TABLE scope_e2e(id text PRIMARY KEY,company_id text,project_id text,applicable_disciplines jsonb,model_allowed boolean,title text,department_id text,phone text,extra text)`).Error)
		ds := synchro.GetDataDB("test")
		original := ds.DB
		ds.DB = business
		t.Cleanup(func() { ds.DB = original })
	}
	var samples []scope.Facts
	for _, row := range fixture.Rows {
		sample := scope.Facts{}
		for _, col := range draft.Columns {
			value, ok := row[col.Key]
			if !ok {
				t.Fatalf("sample missing column %s", col.Key)
			}
			fact := scope.Value{Type: col.ValueType, Many: col.Many}
			if col.Many {
				for _, v := range value.([]any) {
					fact.Values = append(fact.Values, v.(string))
				}
				row[col.Key], err = jsoniter.MarshalToString(fact.Values)
				requireOK(t, err)
			} else {
				fact.Values = []string{fmt.Sprint(value)}
			}
			sample[col.Key] = fact
		}
		samples = append(samples, sample)
		requireOK(t, synchro.GetDataDB("test").Table(table.Name).Create(row).Error)
	}
	// Feed the same imported policy and all eight rows through the admin
	// preview, the pre-retrieval adapter, and current-row cache revalidation.
	for _, delegated := range []bool{false, true} {
		plan, err := m.ReadScope(verified, resource, delegated)
		requireOK(t, err)
		candidates, err := plan.Candidates(samples)
		requireOK(t, err)
		expected := fixture.Expected.Human
		if delegated {
			expected = fixture.Expected.Delegated
		}
		index := 0
		for i, row := range samples {
			id := row["id"].Values[0]
			want := slices.Contains(expected, id)
			input := &auth.DataPreviewInput{PolicyId: draft.PolicyId, Revision: released.Draft.Revision, EmployeeId: q.EmployeeID, Delegated: delegated}
			for k, v := range row {
				input.Row = append(input.Row, &auth.DataSample{Key: k, Value: &auth.DataValue{ValueType: v.Type, Many: v.Many, Values: v.Values}})
			}
			preview, err := iam.PreviewDataPolicy(admin, &api.PreviewDataPolicyRequest{Input: input})
			requireOK(t, err)
			projected, ok, err := plan.Recheck(plan.Digest(), row)
			requireOK(t, err)
			if preview.Allowed != want || ok != want || len(preview.Visible) != len(projected) {
				t.Fatalf("preview / cache mismatch for row %d delegated=%v", i, delegated)
			}
			if want {
				if index >= len(candidates) || candidates[index]["id"].Values[0] != id || slices.Contains(preview.Visible, "phone") != slices.Contains(fixture.Expected.Phone, id) {
					t.Fatal("candidate projection mismatch")
				}
				index++
			}
			if i == 0 {
				input.Row = input.Row[1:]
				if _, err := iam.PreviewDataPolicy(admin, &api.PreviewDataPolicyRequest{Input: input}); err == nil {
					t.Fatal("missing fact accepted")
				}
			}
		}
		if index != len(candidates) || index != len(expected) {
			t.Fatal("extra candidates")
		}
	}
	// Editing the draft has no impact on the current immutable release.
	draft = readback.Draft
	draft.Revision = released.Draft.Revision
	draft.Rules[0].Read = []string{"id"}
	edited, err := save()
	requireOK(t, err)
	if !edited.Enabled || edited.Version != 1 || !slices.Contains(edited.Published.Rules[0].Read, "title") {
		t.Fatal("edited live release")
	}
	endpoints := svc.Endpoints{ListRowEndpoint: svc.MakeListRowEndpoint(server), GetRowEndpoint: svc.MakeGetRowEndpoint(server), BatchGetRowEndpoint: svc.MakeBatchGetRowEndpoint(server), ExportRowEndpoint: svc.MakeExportRowEndpoint(server)}
	endpoints = svc.SecureEndpoints(WrapEndpoints(endpoints, nil), server, map[string]any{"security": m})
	list := func(filter string) (*pb.ListRowResponse, error) {
		return endpoints.ListRow(signed, &pb.ListRowRequest{Database: "test", Table: tableName, Filter: filter})
	}
	page, err := list("")
	requireOK(t, err)
	names := []string{}
	for _, o := range page.Objects {
		names = append(names, o.GetString("title"))
		if o.GetValue("extra") != nil || (o.GetString("title") == "乙") != (o.GetValue("phone") == nil) {
			t.Fatal("wrong field scope")
		}
	}
	if page.TotalCount != 3 || !slices.Equal(names, []string{"甲", "乙", "丁"}) {
		t.Fatalf("human: %v (%d)", names, page.TotalCount)
	}
	exerciseScopedTransports(t, endpoints, app.Token, tableName)
	page, err = list(`title == "丙"`)
	requireOK(t, err)
	if page.TotalCount != 0 || len(page.Objects) != 0 {
		t.Fatal("filter expanded scope")
	}
	if _, err = list(`phone == "private"`); err == nil {
		t.Fatal("unauthorized filter")
	}
	if _, err := endpoints.GetRow(signed, &pb.GetRowRequest{Database: "test", Table: tableName, Id: "6"}); err == nil {
		t.Fatal("foreign ID")
	}
	if _, err := endpoints.ExportRow(signed, &pb.ExportRowRequest{Database: "test", Table: tableName}); err == nil {
		t.Fatal("export bypass")
	}
	agent, err := m.ReadScope(verified, resource, true)
	requireOK(t, err)
	delegated, err := agent.Query(synchro.GetDataDB("test").DB, table.Name, scope.Query{IDKey: "id", Limit: 50})
	requireOK(t, err)
	if delegated.Total != 2 || len(delegated.Rows) != 2 || delegated.Rows[0]["title"] != "甲" || delegated.Rows[1]["title"] != "丁" {
		t.Fatal("delegated result mismatch")
	}
	q.Disciplines = []string{"building"}
	q.Revision++
	requireOK(t, syncFacts())
	newer, err := m.ReadScope(verified, resource, true)
	requireOK(t, err)
	if _, _, err := newer.Recheck(agent.Digest(), scope.Facts{}); err == nil {
		t.Fatal("cached authority survived change")
	}
	q.Disciplines = []string{}
	q.Revision++
	requireOK(t, syncFacts())
	if _, err := list(""); err == nil {
		t.Fatal("empty authority widened scope")
	}
	q.Revision++
	q.Disciplines = []string{"structure"}
	q.ExpiresAt = time.Now().Add(-time.Minute).In(time.FixedZone("east", 14*3600))
	requireOK(t, syncFacts())
	if _, err := list(""); err == nil {
		t.Fatal("expired qualification allowed")
	}
	q.Revision++
	q.ExpiresAt = time.Now().Add(time.Hour)
	requireOK(t, syncFacts())
	page, err = list("")
	requireOK(t, err)
	if page.TotalCount != 3 {
		t.Fatal("fresh authority did not restore expected scope")
	}
	target.Proof = ""
	target.Revision = edited.Draft.Revision
	_, err = iam.DisableDataPolicy(admin, &api.DisableDataPolicyRequest{Input: target})
	requireOK(t, err)
	if _, err := list(""); err == nil {
		t.Fatal("disabled policy exposed legacy table")
	}
}
