package handlers

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	client "github.com/ncraft-io/armory/client-go/pkg/unitable-client"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/go/pkg/armory/unitable"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

func TestScopedReadProjectionAndRecheck(t *testing.T) {
	service := NewService()
	table, err := service.CreateTable(context.Background(), &pb.CreateTableRequest{Database: "test", Table: &unitable.Table{Name: "scoped_people", JsonStyle: "lowerCamel", Columns: []*unitable.Column{
		{Name: "id", Type: "string"}, {Name: "company_id", Type: "string"}, {Name: "department_id", Type: "string"},
		{Name: "full_name", Type: "string"}, {Name: "phone", Type: "string"}, {Name: "staff_code", Type: "string"},
		{Name: "disciplines", Type: "string", Format: "json"}, {Name: "model_allowed", Type: "bool"}, {Name: "unregistered", Type: "string"},
	}}})
	requireOK(t, err)
	source := synchro.GetDataDB(table.Database)
	for _, row := range []struct{ id, name, company, dept, disciplines string }{
		{"1", "Alice", "A", "A1", `["S","E"]`}, {"2", "Bob", "A", "A2", `["S"]`},
		{"3", "Charlie", "B", "B1", `["S"]`}, {"4", "Dave", "A", "A1", `["M"]`},
		{"5", "Eve", "A", "A1", `["S"]`}, {"6", "Missing", "A", "A1", `[]`},
	} {
		requireOK(t, source.Table(table.Name).Create(map[string]any{
			"id": row.id, "company_id": row.company, "department_id": row.dept, "full_name": row.name,
			"phone": "tel-" + row.id, "staff_code": "private", "disciplines": row.disciplines, "unregistered": "unexpected", "model_allowed": true,
		}).Error)
	}

	fields := scope.Schema{"subject.company": {Type: "string"}, "subject.department": {Type: "string"}, "subject.disciplines": {Type: "string", Many: true, NonEmpty: true}}
	for _, k := range []string{"id", "company_id", "department_id", "full_name", "phone", "staff_code"} {
		fields[k] = scope.Field{Type: "string", Column: k}
	}
	fields["disciplines"] = scope.Field{Type: "string", Column: "disciplines", Many: true, NonEmpty: true}
	fields["model_allowed"] = scope.Field{Type: "boolean", Column: "model_allowed"}
	facts := scope.Facts{"subject.company": {Type: "string", Values: []string{"A"}}, "subject.department": {Type: "string", Values: []string{"A1"}}, "subject.disciplines": {Type: "string", Many: true, Values: []string{"S"}}}
	condition := func(op, left, right string) *scope.Expr {
		return &scope.Expr{Op: op, Left: &scope.Operand{Key: left}, Right: &scope.Operand{Key: right}}
	}
	allowed := &scope.Expr{Op: "and", Args: []*scope.Expr{condition("eq", "company_id", "subject.company"), condition("intersects", "disciplines", "subject.disciplines")}}
	own := &scope.Expr{Op: "and", Args: []*scope.Expr{allowed, condition("eq", "department_id", "subject.department")}}
	deny := &scope.Expr{Op: "eq", Left: &scope.Operand{Key: "id"}, Right: &scope.Operand{Constant: &scope.Value{Type: "string", Values: []string{"5"}}}}
	rules := []scope.Rule{
		{When: allowed, Read: []string{"id", "full_name", "staff_code", "model_allowed", "disciplines"}, Mask: []string{"staff_code"}, Filter: []string{"full_name", "model_allowed"}, Sort: []string{"full_name"}},
		{When: own, Read: []string{"phone"}, Filter: []string{"phone"}, Sort: []string{"phone"}},
		{When: deny, Deny: true},
	}
	p, err := scope.Compile("v1", fields, facts, rules)
	requireOK(t, err)
	current := p
	access := &readScope{resource: "table:" + table.Id, plan: p, reload: func(_ context.Context, r string, delegated bool) (*scope.Plan, error) {
		if delegated || r != "table:"+table.Id {
			t.Fatalf("incorrect target %q, delegated %v", r, delegated)
		}
		return current, nil
	}}
	ctx := context.WithValue(context.Background(), readScopeKey{}, access)
	row, err := service.GetRow(ctx, &pb.GetRowRequest{Database: table.Database, Table: table.Name, Id: "1"})
	requireOK(t, err)
	if row.GetString("phone") != "tel-1" || row.GetString("staffCode") != "***" || row.GetString("fullName") != "Alice" || row.GetValue("unregistered") != nil || row.GetValue("staff_code") != nil || !row.GetBool("modelAllowed") {
		t.Fatalf("unexpected projection %v", row)
	}
	for _, id := range []string{"3", "4", "5", "6", "absent"} {
		if r, e := service.GetRow(ctx, &pb.GetRowRequest{Database: table.Database, Table: table.Id, Id: id}); !core.IsNotFoundError(e) || r != nil {
			t.Fatalf("unavailable ID %s returned %v, %v", id, r, e)
		}
	}
	batch, err := service.BatchGetRow(ctx, &pb.BatchGetRowRequest{Database: table.Database, Table: table.Id, Ids: []string{"3", "2", "4", "1", "5"}})
	requireOK(t, err)
	if len(batch.Objects) != 2 || batch.Objects[1].GetString("fullName") != "Bob" || batch.Objects[1].GetValue("phone") != nil {
		t.Fatalf("batch projection leaked %v", batch)
	}
	list := func(in *pb.ListRowRequest) (*pb.ListRowResponse, error) {
		in.Table = table.Id
		in.Database = table.Database
		return service.ListRow(ctx, in)
	}
	order := &core.Ordering{Orders: []*core.Ordering_Order{{Field: "fullName", Sort: core.Ordering_SORT_DESC}}}
	page, err := list(&pb.ListRowRequest{PageSize: 1, Order: order, FieldMask: core.NewFieldMask("full_name")})
	requireOK(t, err)
	if page.TotalCount != 2 || page.NextPageToken != "1" || len(page.Objects) != 1 || len(page.Objects[0].Vals) != 1 || page.Objects[0].GetString("fullName") != "Bob" {
		t.Fatalf("first page %v", page)
	}
	page, err = list(&pb.ListRowRequest{PageSize: 1, PageToken: page.NextPageToken, Order: order})
	requireOK(t, err)
	if page.TotalCount != 2 || page.NextPageToken != "" || len(page.Objects) != 1 || page.Objects[0].GetString("fullName") != "Alice" {
		t.Fatalf("last page %v", page)
	}
	for filter, total := range map[string]int32{`fullName == "Bob" && model_allowed == true`: 1, `full_name == "Charlie"`: 0, `full_name == "not a match"`: 0} {
		page, err = list(&pb.ListRowRequest{Filter: filter})
		requireOK(t, err)
		if page.TotalCount != total || len(page.Objects) != int(total) {
			t.Fatalf("count mismatch %v", page)
		}
	}
	for _, request := range []*pb.ListRowRequest{
		{Filter: `phone == "tel-2"`}, {Filter: `modelAllowed == "true"`},
		{Filter: `full_name == "Alice" || model_allowed == true`}, {Filter: `full_name == "Alice"; full_name == "Bob"`},
		{Filter: `staffCode == "private"`}, {FieldMask: core.NewFieldMask("unregistered")}, {FieldMask: core.NewFieldMask("phone.other")},
		{FieldMask: &core.FieldMask{Paths: []string{"full_name", "fullName"}}}, {Order: &core.Ordering{Orders: []*core.Ordering_Order{{Field: "phone"}}}},
		{Unique: true}, {Query: "custom"}, {PageToken: "-1"}, {PageSize: 1001},
	} {
		if result, err := list(request); err == nil || result != nil {
			t.Fatalf("unsupported query accepted: %v", request)
		}
	}
	// Even the same publication number is unsafe when its authoritative
	// attributes have changed in the interval before returning the rows.
	facts["subject.department"] = scope.Value{Type: "string", Values: []string{"A2"}}
	current, err = scope.Compile("v1", fields, facts, rules)
	requireOK(t, err)
	if result, err := list(&pb.ListRowRequest{}); !core.IsPermissionDeniedError(err) || result != nil {
		t.Fatal("stale result exposed")
	}
	current = p
	requireOK(t, source.Exec("ALTER TABLE scoped_people RENAME COLUMN phone TO moved_phone").Error)
	if result, err := list(&pb.ListRowRequest{}); !core.IsPermissionDeniedError(err) || result != nil {
		t.Fatal("stale column mapping accepted")
	}
}

// Exercise the published policy through the generated SDK and real transports,
// including repeated query parameters and the client's empty query= default.
func exerciseScopedTransports(t *testing.T, endpoints svc.Endpoints, token, table string) {
	t.Helper()
	for _, transport := range []string{"http", "envelope", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			authorization := "Bearer " + token
			signed := context.WithValue(ctx, "Authorization", authorization)
			forward := client.CtxValuesToSend("Authorization")
			var c client.Client
			var err error
			if transport == "grpc" {
				listener := bufconn.Listen(1024 * 1024)
				defer listener.Close()
				server := grpc.NewServer()
				pb.RegisterUnitableServer(server, svc.MakeGRPCServer(endpoints, nil, log.NewNopLogger()))
				go func() { _ = server.Serve(listener) }()
				defer server.Stop()
				conn, err := grpc.NewClient("passthrough:///unitable-test", grpc.WithTransportCredentials(insecure.NewCredentials()),
					grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
				requireOK(t, err)
				defer conn.Close()
				c, err = client.NewGrpc(conn, forward)
				requireOK(t, err)
			} else {
				router := mux.NewRouter()
				svc.RegisterHttpHandler(router, endpoints, nil, log.NewNopLogger())
				server := httptest.NewServer(router)
				defer server.Close()
				if transport == "envelope" {
					c, err = client.NewHttpClient(server.URL+"?envelope=true", forward, client.WithEnvelope())
				} else {
					c, err = client.NewHttpClient(server.URL, forward)
				}
				requireOK(t, err)
				if transport == "http" {
					path := "/armory/unitable/v1/databases/test/tables/" + table + "/rows?"
					send := func(params url.Values) *httptest.ResponseRecorder {
						r := httptest.NewRequest(http.MethodGet, path+params.Encode(), nil)
						r.Header.Set("Authorization", authorization)
						w := httptest.NewRecorder()
						router.ServeHTTP(w, r)
						return w
					}
					w := send(url.Values{"page_size": {"2"}})
					if w.Code != http.StatusOK || w.Header().Get("X-Total-Count") != "3" ||
						!strings.Contains(w.Header().Get("Link"), "next-page-token=1") {
						t.Fatal("HTTP pagination did not expose the scoped count and token")
					}
					for _, params := range []url.Values{
						{"query": {"named"}}, {"filter": {"", ""}}, {"order": {"id", "title"}},
						{"sql": {"statement"}}, {"company_id": {"other"}},
					} {
						if w := send(params); w.Code != http.StatusForbidden {
							t.Fatalf("unsupported query %v: HTTP %d", params, w.Code)
						}
					}
				}
			}

			page, err := c.ListRow(signed, &pb.ListRowRequest{Database: "test", Table: table})
			requireOK(t, err)
			if page.TotalCount != 3 || len(page.Objects) != 3 {
				t.Fatal("scoped cardinality changed in transport")
			}
			for i, title := range []string{"甲", "乙", "丁"} {
				row := page.Objects[i]
				if row.GetString("title") != title || row.GetValue("extra") != nil || (title == "乙") != (row.GetValue("phone") == nil) {
					t.Fatal("scoped fields changed in transport")
				}
			}
			// HTTP carries the count/token outside its JSON array, gRPC in
			// the message. Both SDKs must expose the same restricted page.
			query := &pb.ListRowRequest{Database: "test", Table: table, PageSize: 2}
			page, err = c.ListRow(signed, query)
			requireOK(t, err)
			if page.TotalCount != 3 || len(page.Objects) != 2 || page.NextPageToken != "1" {
				t.Fatal("first page lost its scoped count or token")
			}
			query.PageToken = page.NextPageToken
			page, err = c.ListRow(signed, query)
			requireOK(t, err)
			if page.TotalCount != 3 || len(page.Objects) != 1 || page.NextPageToken != "" || page.Objects[0].GetString("title") != "丁" {
				t.Fatal("second page did not respect the original scope")
			}
			page, err = c.ListRow(signed, &pb.ListRowRequest{
				Database: "test", Table: table, PageSize: 1, Filter: `title == "甲"`,
				FieldMask: core.NewFieldMask("title"),
				Order:     &core.Ordering{Orders: []*core.Ordering_Order{{Field: "title", Sort: core.Ordering_SORT_ASC}}},
			})
			requireOK(t, err)
			if page.TotalCount != 1 || len(page.Objects) != 1 || len(page.Objects[0].Vals) != 1 || page.Objects[0].GetString("title") != "甲" {
				t.Fatal("field mask, ordering or filter lost in transport")
			}
			page, err = c.ListRow(signed, &pb.ListRowRequest{Database: "test", Table: table, Filter: `title == "丙"`})
			requireOK(t, err)
			if page.TotalCount != 0 || len(page.Objects) != 0 || page.NextPageToken != "" {
				t.Fatal("filtered-out row or count was visible")
			}
			batch, err := c.BatchGetRow(signed, &pb.BatchGetRowRequest{Database: "test", Table: table, Ids: []string{"1", "2", "3", "4", "5", "8"}})
			requireOK(t, err)
			if len(batch.Objects) != 3 || batch.Objects[1].GetValue("phone") != nil || batch.Objects[2].GetString("title") != "丁" {
				t.Fatal("scoped batch changed in transport")
			}
			row, err := c.GetRow(signed, &pb.GetRowRequest{Database: "test", Table: table, Id: "2"})
			requireOK(t, err)
			if row.GetString("title") != "乙" || row.GetValue("phone") != nil || row.GetValue("extra") != nil {
				t.Fatal("single ID projection changed in transport")
			}
			if _, err := c.GetRow(signed, &pb.GetRowRequest{Database: "test", Table: table, Id: "6"}); err == nil {
				t.Fatal("foreign ID was visible")
			}
			if _, err := c.ListRow(signed, &pb.ListRowRequest{Database: "test", Table: table, Filter: `phone == "private"`}); err == nil {
				t.Fatal("ungranted filter was accepted")
			}
		})
	}
}

func TestScopedReadBlocksLegacyAccess(t *testing.T) {
	m := testauth.New(t)
	u := testauth.User(t, m, "owner", "d1", false, true)
	ctx := testauth.Principal(t, m, u)
	for _, res := range []*auth.Resource{
		{Id: "database:test", Kind: "database", Domain: "d1", Actions: []string{"table.create", "query.create"}},
		{Id: "table:test.pilot", Kind: "table", Domain: "d1", Actions: []string{"row.read", "row.stat", "row.create", "row.export", "schema.update"}},
		{Id: "table:test.legacy", Kind: "table", Domain: "d1", Actions: []string{"row.read", "row.export"}},
		{Id: "query:test.report", Kind: "query", Domain: "d1", Actions: []string{"run", "update", "read"}},
	} {
		requireOK(t, m.DB.Create(res).Error)
	}
	grant(t, m, u.Id, "*", "*")
	blocked := []struct {
		rule    string
		request any
	}{
		{"unitable.table/row.read", &pb.GetRowRequest{Database: "test", Table: "pilot", Id: "1"}},
		{"unitable.table/row.create", &pb.CreateRowRequest{Database: "test", Table: "pilot"}},
		{"unitable.table/row.export", &pb.ExportRowRequest{Database: "test", Table: "pilot"}},
		{"unitable.table/row.stat", &pb.GetRowStatRequest{Database: "test", Table: "test.pilot"}},
		{"unitable.table_id/schema.update", &pb.SyncTableRequest{Database: "test", Id: "pilot"}},
		{"unitable.database/table.create", &pb.CreateTableRequest{Database: "test", Table: &unitable.Table{Name: "test.pilot"}}},
		{"unitable.table/row.read", &pb.ListRowRequest{Database: "test", Table: "legacy", Query: "report"}},
		{"unitable.query/run", &pb.RunDbQueryRequest{Database: "test", Id: "report"}},
		{"unitable.query/update", &pb.UpdateDbQueryRequest{Database: "test", Id: "report"}},
		{"unitable.database/query.create", &pb.CreateDbQueryRequest{Database: "test"}},
	}
	for _, tc := range blocked {
		requireOK(t, authorizeOperation(ctx, m, tc.rule, tc.request))
	}
	// The marker persists for drafts and disabled policies. Legacy grants
	// cannot restore access or execute SQL with opaque table dependencies.
	requireOK(t, m.DB.Create(&authing.DataPolicyRecord{ID: "pilot", Database: "test", Resource: "table:test.pilot"}).Error)
	for _, tc := range blocked {
		if err := authorizeOperation(ctx, m, tc.rule, tc.request); !core.IsPermissionDeniedError(err) {
			t.Fatalf("%T: expected denial, got %v", tc.request, err)
		}
	}
	requireOK(t, authorizeOperation(ctx, m, "unitable.table/row.read", &pb.ListRowRequest{Database: "test", Table: "legacy"}))
	requireOK(t, authorizeOperation(ctx, m, "unitable.query/read", &pb.GetDbQueryRequest{Database: "test", Id: "report"}))
	export := &pb.ExportRowRequest{Database: "test", Table: "legacy"}
	requireOK(t, authorizeOperation(ctx, m, "unitable.table/row.export", export))
	m.Config.StepUpExports = true
	if err := authorizeOperation(ctx, m, "unitable.table/row.export", export); err == nil {
		t.Fatal("export allowed without its operation proof")
	}
}
