package handlers

import (
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
)

// Method-to-action bindings live in the compiled IDL. This package only
// resolves canonical object IDs and additional query dependencies.
func validResolver(rule string) bool {
	kind, action, ok := strings.Cut(rule, "/")
	if !ok || action == "" || strings.ContainsAny(action, " /:*") {
		return false
	}
	switch kind {
	case "unitable.database", "unitable.table_id", "unitable.table", "unitable.query":
		return true
	}
	return false
}
func authorizeOperation(ctx context.Context, m *authing.Manager, rule string, request any) error {
	source, ok := request.(interface{ GetDatabase() string })
	if !ok || !validResolver(rule) {
		return core.NewPermissionDeniedError("unregistered resolver")
	}
	database := source.GetDatabase()
	kind, action, _ := strings.Cut(rule, "/")
	// Resolve protected query names from published templates, even when
	// the request names a different (unrestricted) table in this database.
	var queryName, requested string
	switch in := request.(type) {
	case *pb.RunDbQueryRequest:
		queryName = in.Id
	case *pb.ListRowRequest:
		if in.Query != "" {
			id, _, err := tableIdentity(database, in.Table)
			if err != nil {
				return err
			}
			requested, queryName = "table:"+id, in.Query
		}
	}
	if queryName != "" {
		protected, err := m.RestrictedDatabase(ctx, database)
		if err != nil {
			return err
		}
		if protected {
			_, name, err := queryIdentity(database, queryName)
			if err != nil {
				return err
			}
			return attachOperation(ctx, m, requested, "row.read", database, name, request)
		}
	}
	// A query grant cannot prove that its SQL only uses unprotected tables.
	// Even query validation runs EXPLAIN and inspects the result schema.
	checkSQL := func() error {
		restricted, err := m.RestrictedDatabase(ctx, database)
		if err != nil {
			return err
		}
		if restricted {
			return unsupportedScope()
		}
		return nil
	}
	query := func(id, action string) error {
		if id == "" {
			return core.NewInvalidArgumentError("query id required")
		}
		_, q, err := queryIdentity(database, id)
		if err != nil {
			return err
		}
		if action == "run" || action == "update" {
			if err := checkSQL(); err != nil {
				return err
			}
		}
		return m.Require(ctx, "query:"+database+"."+q, action)
	}
	var table string
	switch kind {
	case "unitable.database":
		if _, _, err := tableIdentity(database, "validation"); err != nil {
			return err
		}
		switch v := request.(type) {
		case *pb.CreateTableRequest:
			// CreateTable also updates an existing definition when the
			// requested name is already present.
			id, _, err := tableIdentity(database, v.GetTable().GetName())
			if err != nil {
				return err
			}
			restricted, err := m.RestrictedTable(ctx, "table:"+id)
			if err != nil {
				return err
			}
			if restricted {
				return unsupportedScope()
			}
		case *pb.CreateDbQueryRequest:
			if err := checkSQL(); err != nil {
				return err
			}
		}
		return m.Require(ctx, "database:"+database, action)
	case "unitable.table_id", "unitable.query":
		ref, ok := request.(interface{ GetId() string })
		if !ok {
			return core.NewPermissionDeniedError("missing resource selector")
		}
		if kind == "unitable.query" {
			return query(ref.GetId(), action)
		}
		table = ref.GetId()
	case "unitable.table":
		ref, ok := request.(interface{ GetTable() string })
		if !ok {
			return core.NewPermissionDeniedError("missing table selector")
		}
		table = ref.GetTable()
		if q, ok := request.(interface{ GetQuery() string }); ok && q.GetQuery() != "" {
			if err := query(q.GetQuery(), "run"); err != nil {
				return err
			}
		}
	}
	if table == "" {
		return core.NewInvalidArgumentError("table id required")
	}
	id, _, err := tableIdentity(database, table)
	if err != nil {
		return err
	}
	resource := "table:" + id
	restricted, err := m.RestrictedTable(ctx, resource)
	if err != nil {
		return err
	}
	if !restricted {
		if err := m.Require(ctx, resource, action); err != nil {
			return err
		}
		if action == "row.export" {
			return m.CheckExport(ctx, resource)
		}
		return nil
	}
	return attachOperation(ctx, m, resource, action, database, "", request)
}

func attachOperation(ctx context.Context, m *authing.Manager, resource, action, database, name string, request any) error {
	params, _ := ctx.Value("http-request-query").(url.Values)
	approval, ok := ctx.Value(readScopeKey{}).(*readScope)
	if !ok || approval == nil {
		return unsupportedScope()
	}
	if action == "row.read" && name == "" {
		if !validScopedRead(request, params) {
			return unsupportedScope()
		}
		plan, err := m.ReadScope(ctx, resource, false)
		if err != nil {
			return err
		}
		if plan == nil {
			return unsupportedScope()
		}
		*approval = readScope{resource: resource, plan: plan, reload: m.ReadScope, action: action}
		return nil
	}
	access, err := m.DataAccess(ctx, resource, action, database, name)
	if err != nil {
		return err
	}
	if !validDataParameters(request, params, access.Query) {
		return unsupportedScope()
	}
	if action == "row.export" {
		if err := m.CheckDataExport(ctx, access.Resource); err != nil {
			return err
		}
	}
	*approval = readScope{resource: access.Resource, action: action, manager: m, plan: access.Plan, template: access.Query,
		reload: func(ctx context.Context, resource string, _ bool) (*scope.Plan, error) {
			current, err := m.DataAccess(ctx, resource, action, database, name)
			if err != nil {
				return nil, err
			}
			return current.Plan, nil
		}}
	return nil
}

func validDataParameters(request any, params url.Values, template *auth.DataQuery) bool {
	for key, values := range params {
		if len(values) == 0 {
			return false
		}
		if key == "envelope" && len(values) == 1 && (values[0] == "true" || values[0] == "false") {
			continue
		}
		// A version and its ID must have the same position on the wire
		// and after decoding. Reject alternative encodings and extra keys.
		switch in := request.(type) {
		case *pb.DeleteRowRequest:
			if key != "revision" || len(values) != 1 || values[0] != strconv.FormatInt(in.Revision, 10) {
				return false
			}
			continue
		case *pb.BatchDeleteRowsRequest:
			switch key {
			case "ids":
				if !slices.Equal(values, in.Ids) {
					return false
				}
			case "revisions":
				if len(values) != len(in.Revisions) {
					return false
				}
				for i, v := range in.Revisions {
					if values[i] != strconv.FormatInt(v, 10) {
						return false
					}
				}
			default:
				return false
			}
			continue
		}
		if len(values) != 1 && key != "stats" {
			return false
		}
		switch request.(type) {
		case *pb.UpdateRowRequest, *pb.BatchUpdateRowsRequest:
			if key != "update_mask" || values[0] == "" {
				return false
			}
			mask := request.(interface{ GetUpdateMask() *core.FieldMask }).GetUpdateMask()
			if mask == nil || len(mask.Paths) == 0 {
				return false
			}
		case *pb.GetRowStatRequest:
			if key != "filter" && key != "stats" {
				return false
			}
		case *pb.ExportRowRequest, *pb.RunDbQueryRequest, *pb.ListRowRequest:
			if _, list := request.(*pb.ListRowRequest); list && template != nil && (key == "query" || key == template.Parameter) {
				continue
			}
			switch key {
			case "page_size", "page_token", "skip", "filter", "order", "field_mask", "unique":
			default:
				return false
			}
		default:
			return false
		}
	}
	return true
}

// The generated decoder accepts unknown HTTP query keys for legacy named
// SQL bindings. A scoped read accepts only its own inputs. The generated SDK
// includes an empty query parameter even when no named query was requested.
func validScopedRead(request any, params url.Values) bool {
	switch in := request.(type) {
	case *pb.GetRowRequest, *pb.BatchGetRowRequest:
	case *pb.ListRowRequest:
		if in.Query != "" || in.Unique {
			return false
		}
	default:
		return false
	}
	for key, values := range params {
		if key == "envelope" {
			if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
				return false
			}
			continue
		}
		switch request.(type) {
		case *pb.BatchGetRowRequest:
			if key != "ids" {
				return false
			}
		case *pb.ListRowRequest:
			switch key {
			case "filter", "order", "page_size", "page_token", "skip", "field_mask", "unique", "query":
				if len(values) != 1 || (key == "query" && values[0] != "") {
					return false
				}
			default:
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Private, per-request handoff from the shared authorization endpoint to
// Unitable. A plan issued for one table must never reach the legacy reader.
type readScopeKey struct{}
type readScope struct {
	resource string
	action   string
	manager  *authing.Manager
	template *auth.DataQuery
	plan     *scope.Plan
	reload   func(context.Context, string, bool) (*scope.Plan, error)
}

func attachReadScope(rules *credential.Enforcement) {
	verify := rules.Verify
	rules.Verify = func(ctx context.Context, method credential.Method, req any) (context.Context, error) {
		verified, err := verify(ctx, method, req)
		if err != nil {
			return verified, err
		}
		return context.WithValue(verified, readScopeKey{}, &readScope{}), nil
	}
}

func restrictedRead(ctx context.Context) *readScope {
	approved, _ := ctx.Value(readScopeKey{}).(*readScope)
	if approved == nil || approved.plan == nil {
		return nil
	}
	return approved
}

func unsupportedScope() error { return core.NewPermissionDeniedError("data scope cannot be enforced") }
