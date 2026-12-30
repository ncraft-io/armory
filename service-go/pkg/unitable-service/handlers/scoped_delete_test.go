package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	client "github.com/ncraft-io/armory/client-go/pkg/unitable-client"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/armory/service-go/pkg/unitable-service/svc"
	"gorm.io/gorm"
)

// Run through generated, secured endpoints with a published v2 policy and
// SQLite identity store. The PostgreSQL verifier swaps only the business DB.
func verifyScopedDelete(t *testing.T, ctx context.Context, e svc.Endpoints, db *gorm.DB, name, created, token string) {
	const large int64 = 9007199254740993
	for _, row := range []struct {
		id, project, tags string
		revision          int64
	}{
		{"a", "P", `["structure"]`, large}, {"b", "P", `["structure"]`, 2}, {"c", "other", `["structure"]`, 1}, {"d", "P", `["other"]`, 1},
	} {
		requireOK(t, db.Table(name).Create(map[string]any{"id": row.id, "project_id": row.project, "company_id": "A", "status": "draft", "reviewer_id": "employee", "model_allowed": false, "revision": row.revision, "applicable_disciplines": row.tags}).Error)
	}
	single := func(id string, revision int64) error {
		_, err := e.DeleteRow(ctx, &pb.DeleteRowRequest{Database: "test", Table: name, Id: id, Revision: revision})
		return err
	}
	batch := func(ids []string, versions ...int64) error {
		_, err := e.BatchDeleteRows(ctx, &pb.BatchDeleteRowsRequest{Database: "test", Table: name, Ids: ids, Revisions: versions})
		return err
	}
	reject := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("unexpected delete success")
		}
	}
	count := func(expected int64) {
		t.Helper()
		var n int64
		requireOK(t, db.Table(name).Count(&n).Error)
		if n != expected {
			t.Fatalf("unexpected row count %d, expected %d", n, expected)
		}
	}
	count(9)
	for _, id := range []string{"2", "3", "4", "c", "d", "absent"} {
		if err := single(id, 1); !core.IsPermissionDeniedError(err) {
			t.Fatalf("expected scoped denial for %s: %v", id, err)
		}
	}
	reject(single("a", 0))
	reject(single("a", -1))
	if err := single("a", large-1); !core.IsAlreadyExistsError(err) {
		t.Fatalf("expected conflict: %v", err)
	}
	reject(batch(nil))
	reject(batch([]string{"a"}))
	reject(batch([]string{"a", "a"}, large, large))
	reject(batch([]string{"a", "b"}, large))
	reject(batch([]string{"a"}, large, 2))
	reject(batch([]string{"a", "b"}, large, 0))
	reject(batch(make([]string, 101), make([]int64, 101)...))
	// The executor attempts "a" first. A denial, missing row or stale
	// revision on the second ID must leave that first row untouched.
	reject(batch([]string{"a", "c"}, large, 1))
	reject(batch([]string{"a", "missing"}, large, 1))
	if err := batch([]string{"a", "b"}, large, 1); !core.IsAlreadyExistsError(err) {
		t.Fatalf("expected batch conflict: %v", err)
	}
	count(9)
	router := mux.NewRouter()
	svc.RegisterHttpHandler(router, e, nil, log.NewNopLogger())
	base := "/armory/unitable/v1/databases/test/tables/" + name + "/rows"
	for _, suffix := range []string{"/" + created + "?revision=1&revision=1", ":batch?ids=a,b&revisions=9007199254740993,2", ":batch?ids=a&revisions=9007199254740993&unsafe=true"} {
		r := httptest.NewRequest(http.MethodDelete, base+suffix, nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Fatalf("ambiguous delete returned HTTP %d", w.Code)
		}
	}
	server := httptest.NewServer(router)
	defer server.Close()
	c, err := client.NewHttpClient(server.URL, client.CtxValuesToSend("Authorization"))
	requireOK(t, err)
	signed := context.WithValue(t.Context(), "Authorization", "Bearer "+token)
	_, err = c.DeleteRow(signed, &pb.DeleteRowRequest{Database: "test", Table: name, Id: created, Revision: 1})
	requireOK(t, err)
	reject(single(created, 1))
	_, err = c.BatchDeleteRows(signed, &pb.BatchDeleteRowsRequest{Database: "test", Table: name, Ids: []string{"b", "a"}, Revisions: []int64{2, large}})
	requireOK(t, err)
	count(6)
	var remaining int64
	requireOK(t, db.Table(name).Where("id IN ?", []string{"a", "b", created}).Count(&remaining).Error)
	if remaining != 0 {
		t.Fatal("wrong rows deleted")
	}
}

func TestDeleteQueryParameters(t *testing.T) {
	single := &pb.DeleteRowRequest{Revision: 1}
	multiple := &pb.BatchDeleteRowsRequest{Ids: []string{"b", "a"}, Revisions: []int64{2, 1}}
	for _, test := range []struct {
		request any
		raw     string
		valid   bool
	}{
		{single, "revision=1", true}, {single, "revision=1&revision=1", false}, {single, "revision=01", false}, {single, "revision=1&unsafe=1", false},
		{multiple, "ids=b&ids=a&revisions=2&revisions=1&envelope=true", true},
		{multiple, "ids=b,a&revisions=2,1", false}, {multiple, "ids=b&ids=a&revisions=1&revisions=2", false},
		{multiple, "ids=b&ids=a&revisions=2&revisions=1&revision=2", false},
	} {
		params, err := url.ParseQuery(test.raw)
		requireOK(t, err)
		if validDataParameters(test.request, params, nil) != test.valid {
			t.Error(test.raw)
		}
	}
}

func TestDeleteLegacyCompatibility(t *testing.T) {
	server, table := testTable(t, "legacy_delete")
	db := synchro.GetDataDB("test")
	for _, id := range []string{"a", "b"} {
		requireOK(t, db.Table(table.Name).Create(map[string]any{"id": id}).Error)
	}
	one := &pb.DeleteRowRequest{Database: "test", Table: table.Name, Id: "a", Revision: 1}
	many := &pb.BatchDeleteRowsRequest{Database: "test", Table: table.Name, Ids: []string{"b"}, Revisions: []int64{1}}
	if _, err := server.DeleteRow(t.Context(), one); err == nil {
		t.Fatal("ignored revision")
	}
	if _, err := server.BatchDeleteRows(t.Context(), many); err == nil {
		t.Fatal("ignored revisions")
	}
	one.Revision, many.Revisions = 0, nil
	_, err := server.DeleteRow(t.Context(), one)
	requireOK(t, err)
	_, err = server.BatchDeleteRows(t.Context(), many)
	requireOK(t, err)
	var count int64
	requireOK(t, db.Table(table.Name).Count(&count).Error)
	if count != 0 {
		t.Fatal("legacy delete failed")
	}
}
