package authing

import (
	"testing"

	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
)

func TestDeleteOperationPolicy(t *testing.T) {
	fields := scope.Schema{"id": {Column: "id", Type: "string"}, "revision": {Column: "revision", Type: "integer"}}
	rule := scope.Rule{Delete: true}
	actions := []string{"row.read", "row.delete"}
	if !validOperations(dataMapping, fields, rule, actions) || validOperations("unitable.columns.v1", fields, rule, actions) || validOperations(dataMapping, fields, rule, actions[:1]) {
		t.Fatal("delete requires v2 and its own action")
	}
	delete(fields, "revision")
	if validOperations(dataMapping, fields, rule, actions) {
		t.Fatal("unversioned delete allowed")
	}
	for _, action := range []string{"row.read", "row.create", "row.update", "row.export", "row.stat"} {
		for _, deny := range []bool{true, false} {
			r := scope.Rule{Deny: deny, Delete: true}
			if _, keep := forOperation(r, action); keep {
				t.Fatalf("delete rule leaked into %s", action)
			}
			if op, keep := forOperation(r, "row.delete"); !keep || !op.Delete || op.Deny != deny {
				t.Fatal("delete rule lost")
			}
			r.Read = []string{"id"}
			if op, keep := forOperation(r, action); !keep || op.Delete || len(op.Read) != 1 {
				t.Fatal("field permission lost")
			}
		}
	}
	if r, keep := forOperation(scope.Rule{Deny: true}, "row.delete"); !r.Deny || !keep {
		t.Fatal("row-wide denial lost")
	}
}
