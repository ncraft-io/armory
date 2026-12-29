package handlers

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/go-kit/kit/endpoint"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
)

func grant(t *testing.T, m *authing.Manager, id, resource string, actions ...string) {
	t.Helper()
	permissions := auth.PolicyPermissions{}
	for _, a := range actions {
		permissions = append(permissions, &auth.Permission{Resource: resource, Action: a})
	}
	requireOK(t, m.DB.Create(&auth.Policy{Id: id, Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: permissions}).Error)
	requireOK(t, m.DB.Create(&auth.Role{Id: id, Domain: "d1", PolicyIds: []string{id}}).Error)
	requireOK(t, m.DB.Create(&auth.Binding{Id: id, Domain: "d1", SubjectType: "user", SubjectId: id, RoleId: id, Resource: "*"}).Error)
}
func TestEveryUnitableEndpointRequiresSession(t *testing.T) {
	var e svc.Endpoints
	value := reflect.ValueOf(&e).Elem()
	reached := false
	for i := 0; i < value.NumField(); i++ {
		value.Field(i).Set(reflect.ValueOf(endpoint.Endpoint(func(context.Context, interface{}) (interface{}, error) { reached = true; return &core.Null{}, nil })))
	}
	e = svc.SecureEndpoints(WrapEndpoints(e, nil), &unitableServer{}, map[string]interface{}{"security": testauth.New(t)})
	value = reflect.ValueOf(e)
	for i := 0; i < value.NumField(); i++ {
		fn := value.Field(i).Interface().(endpoint.Endpoint)
		if _, err := fn(context.Background(), nil); err == nil {
			t.Fatalf("%s accepted anonymous request", value.Type().Field(i).Name)
		}
	}
	if reached {
		t.Fatal("anonymous caller reached business handler")
	}
}
func TestTwoRolesEnforceTableOperations(t *testing.T) {
	m := testauth.New(t)
	reader := testauth.User(t, m, "reader", "d1", false, true)
	writer := testauth.User(t, m, "writer", "d1", false, true)
	service, table := testTable(t, "authorization_orders")
	_, err := service.CreateRow(context.Background(), &pb.CreateRowRequest{Database: "test", Table: table.Name, Row: core.NewObject().SetString("id", "existing").SetString("label", "protected")})
	requireOK(t, err)
	resource := "table:" + table.Id
	requireOK(t, m.DB.Create(&auth.Resource{Id: resource, Domain: "d1", Kind: "table", Actions: []string{"row.read", "row.create", "row.update", "row.export", "row.stat", "schema.read", "schema.update"}}).Error)
	grant(t, m, "reader", resource, "row.read", "schema.read")
	grant(t, m, "writer", resource, "row.read", "row.create")
	e := svc.Endpoints{GetRowEndpoint: svc.MakeGetRowEndpoint(service), CreateRowEndpoint: svc.MakeCreateRowEndpoint(service), UpdateRowEndpoint: svc.MakeUpdateRowEndpoint(service), ExportRowEndpoint: svc.MakeExportRowEndpoint(service), ListRowEndpoint: svc.MakeListRowEndpoint(service)}
	e = svc.SecureEndpoints(WrapEndpoints(e, nil), service, map[string]interface{}{"security": m})
	admin := testauth.User(t, m, "admin", "d1", true, true)
	ac := testauth.Context(testauth.Token(t, m, admin, "access"))
	if _, err := e.GetRow(ac, &pb.GetRowRequest{Database: "test", Table: table.Name, Id: "existing"}); !core.IsPermissionDeniedError(err) {
		t.Fatal("admin received implicit row access")
	}
	grant(t, m, "admin", resource, "row.read")
	_, err = e.GetRow(ac, &pb.GetRowRequest{Database: "test", Table: table.Name, Id: "existing"})
	requireOK(t, err)
	rc := testauth.Context(testauth.Token(t, m, reader, "access"))
	wc := testauth.Context(testauth.Token(t, m, writer, "access"))
	got, err := e.GetRow(rc, &pb.GetRowRequest{Database: "test", Table: table.Name, Id: "existing"})
	requireOK(t, err)
	if got.GetString("label") != "protected" {
		t.Fatal("read failed")
	}
	_, err = e.CreateRow(rc, &pb.CreateRowRequest{Database: "test", Table: table.Name, Row: core.NewObject().SetString("label", "forbidden")})
	if err == nil {
		t.Fatal("reader created row")
	}
	_, err = e.CreateRow(wc, &pb.CreateRowRequest{Database: "test", Table: table.Name, Row: core.NewObject().SetString("id", "new").SetString("label", "allowed")})
	requireOK(t, err)
	_, err = e.CreateRow(wc, &pb.CreateRowRequest{Database: "test", Table: table.Name, Row: core.NewObject().SetString("id", "existing").SetString("label", "overwritten")})
	if err == nil {
		t.Fatal("create upsert bypassed update permission")
	} else if strings.Contains(err.Error(), "overwritten") {
		t.Fatal("row in failure response")
	}
	got, err = e.GetRow(rc, &pb.GetRowRequest{Database: "test", Table: table.Name, Id: "existing"})
	requireOK(t, err)
	if got.GetString("label") != "protected" {
		t.Fatal("duplicate create changed record")
	}
	_, err = e.UpdateRow(wc, &pb.UpdateRowRequest{Database: "test", Table: table.Name, Id: "existing", Row: core.NewObject().SetString("label", "bad")})
	if err == nil {
		t.Fatal("writer exceeded create grant")
	}
	_, err = e.ExportRow(rc, &pb.ExportRowRequest{Database: "test", Table: table.Name})
	if err == nil {
		t.Fatal("read permission leaked export")
	}
	_, err = e.ListRow(rc, &pb.ListRowRequest{Database: "test", Table: table.Name, Query: "ungranted-query"})
	if err == nil {
		t.Fatal("named query bypassed authorization")
	}
	_, err = e.GetRow(rc, &pb.GetRowRequest{Database: "test", Table: "unregistered", Id: "existing"})
	if err == nil {
		t.Fatal("unregistered resource allowed")
	}
	// Removing the role binding takes effect for the same already-issued token.
	requireOK(t, m.DB.Delete(&auth.Binding{}, "id = ?", "reader").Error)
	_, err = e.GetRow(rc, &pb.GetRowRequest{Database: "test", Table: table.Name, Id: "existing"})
	if err == nil {
		t.Fatal("stale binding")
	}
}
func TestUnitableActionMappings(t *testing.T) {
	m := testauth.New(t)
	u := testauth.User(t, m, "mapped", "d1", false, true)
	ctx := testauth.Principal(t, m, u)
	requireOK(t, m.DB.Create(&auth.Resource{Id: "table:test.t", Kind: "table", Domain: "d1", Actions: []string{"row.create"}}).Error)
	grant(t, m, "mapped", "table:test.t", "row.create")
	requireOK(t, authorizeOperation(ctx, m, "unitable.table/row.create", &pb.BatchCreateRowsRequest{Database: "test", Table: "test.t"}))
	for i, request := range []interface{}{&pb.BatchUpdateRowsRequest{Database: "test", Table: "t"}, &pb.BatchDeleteRowsRequest{Database: "test", Table: "t"}, &pb.GetRowStatRequest{Database: "test", Table: "t"}, &pb.CreateColumnRequest{Database: "test", Table: "t"}, &pb.RunDbQueryRequest{Database: "test", Id: "q"}, &pb.ListDatabasesRequest{}, &pb.ListTablesRequest{Database: "test"}} {
		if err := authorizeOperation(ctx, m, []string{"unitable.table/row.update", "unitable.table/row.delete", "unitable.table/row.stat", "unitable.table/schema.update", "unitable.query/run", "unknown", "unitable.database/table.list"}[i], request); err == nil {
			t.Fatalf("unexpected permission for %T", request)
		}
	}
	if err := authorizeOperation(ctx, m, "future_operation", struct{}{}); err == nil {
		t.Fatal("future operation allowed")
	}
}
