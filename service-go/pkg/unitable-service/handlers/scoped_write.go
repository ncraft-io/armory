package handlers

import (
	"context"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"github.com/segmentio/ksuid"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

func dataFailure(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, scope.ErrConflict):
		return core.NewAlreadyExistsError("record changed, reload before saving")
	case errors.Is(err, scope.ErrInvalid):
		return badRead()
	case errors.Is(err, scope.ErrUnsupported), errors.Is(err, scope.ErrDenied), errors.Is(err, scope.ErrMissing):
		return unsupportedScope()
	case core.AsError(err) != nil:
		return err
	default:
		return core.NewUnavailableError("scoped operation unavailable")
	}
}

func inputValue(f scope.Field, v *core.Value) (*scope.Value, error) {
	if v == nil || len(v.ProtoReflect().GetUnknown()) > 0 {
		return nil, scope.ErrInvalid
	}
	// The pinned Mojo JSON decoder retains the key and represents JSON
	// null with a zero Value. Native gRPC also supports the explicit NullVal.
	if v.GetKind() == core.ValueKind_VALUE_KIND_NULL || v.Val == nil {
		return nil, nil
	}
	if f.Many {
		if v.GetKind() != core.ValueKind_VALUE_KIND_ARRAY || f.Type != "string" {
			return nil, scope.ErrInvalid
		}
		out := scope.Value{Type: f.Type, Many: true}
		for _, x := range v.GetValues() {
			if x.GetKind() != core.ValueKind_VALUE_KIND_STRING {
				return nil, scope.ErrInvalid
			}
			out.Values = append(out.Values, x.GetStringVal())
		}
		return &out, nil
	}
	var raw any
	switch v.GetKind() {
	case core.ValueKind_VALUE_KIND_INTEGER:
		if v.GetPositiveVal() > math.MaxInt64 {
			return nil, scope.ErrInvalid
		}
		raw = v.GetInt64()
	case core.ValueKind_VALUE_KIND_NUMBER:
		raw = v.GetFloat64()
	case core.ValueKind_VALUE_KIND_BOOLEAN:
		raw = v.GetBoolVal()
	case core.ValueKind_VALUE_KIND_STRING:
		raw = v.GetStringVal()
	default:
		return nil, scope.ErrInvalid
	}
	out, err := scope.ScalarValue(f.Type, raw)
	return &out, err
}

func (cols *readColumns) change(fields scope.Schema, row *core.Object, id string, create bool) (scope.Mutation, error) {
	change := scope.Mutation{Create: create, ID: id, Patch: map[string]*scope.Value{}}
	if row == nil || len(row.Vals) == 0 || len(row.Vals) > 128 || len(row.ProtoReflect().GetUnknown()) > 0 {
		return change, scope.ErrInvalid
	}
	if create {
		change.ID = ksuid.New().String()
	}
	seen := map[string]bool{}
	for alias, value := range row.Vals {
		key := cols.input[alias]
		if key == "" || seen[key] {
			return change, scope.ErrDenied
		}
		seen[key] = true
		switch key {
		case "id":
			if create || value.GetKind() != core.ValueKind_VALUE_KIND_STRING || change.ID != "" && change.ID != value.GetStringVal() {
				return change, scope.ErrDenied
			}
			change.ID = value.GetStringVal()
		case "revision":
			if create || value.GetKind() != core.ValueKind_VALUE_KIND_INTEGER || value.GetPositiveVal() > math.MaxInt64 {
				return change, scope.ErrInvalid
			}
			change.Revision = value.GetInt64()
		case "company_id", "status", "reviewer_id":
			return change, scope.ErrDenied
		default:
			v, err := inputValue(fields[key], value)
			if err != nil {
				return change, err
			}
			change.Patch[key] = v
		}
	}
	if change.ID == "" || len(change.ID) > 191 || strings.ContainsRune(change.ID, 0) || !create && change.Revision < 1 {
		return change, scope.ErrInvalid
	}
	return change, nil
}

func (s unitableServer) writeScoped(ctx context.Context, access *readScope, database, name, id string, rows []*core.Object, create bool, mask *core.FieldMask) ([]*core.Object, error) {
	if create && access.action != "row.create" || !create && access.action != "row.update" || len(rows) == 0 || len(rows) > 100 {
		return nil, unsupportedScope()
	}
	return s.applyScoped(ctx, access, database, name, scopedBatch{id: id, rows: rows, create: create, mask: mask})
}

func (s unitableServer) deleteScoped(ctx context.Context, access *readScope, database, name string, ids []string, revisions []int64) (*core.Null, error) {
	if access.action != "row.delete" {
		return nil, unsupportedScope()
	}
	if len(ids) == 0 || len(ids) > scope.MaxDeleteBatch || len(ids) != len(revisions) {
		return nil, badRead()
	}
	targets := make([]scope.DeleteTarget, len(ids))
	for i, id := range ids {
		targets[i] = scope.DeleteTarget{ID: id, Revision: revisions[i]}
	}
	if _, err := s.applyScoped(ctx, access, database, name, scopedBatch{deletes: targets}); err != nil {
		return nil, err
	}
	return &core.Null{}, nil
}

type scopedBatch struct {
	id      string
	rows    []*core.Object
	create  bool
	mask    *core.FieldMask
	deletes []scope.DeleteTarget
}

func (s unitableServer) applyScoped(ctx context.Context, access *readScope, database, name string, batch scopedBatch) ([]*core.Object, error) {
	if access.manager == nil || access.resource != "table:"+database+"."+name {
		return nil, unsupportedScope()
	}
	table, err := s.getTable(ctx, database, name)
	if err != nil {
		return nil, err
	}
	if table.Database != database || table.Name != name || table.Id != database+"."+name {
		return nil, unsupportedScope()
	}
	fields := access.plan.Fields()
	aliases, err := columnAliases(table, fields)
	if err != nil {
		return nil, err
	}
	db := synchro.GetDataDB(database)
	if db == nil {
		return nil, core.NewUnavailableError("data source unavailable")
	}
	var changes []scope.Mutation
	seen := map[string]bool{}
	for _, row := range batch.rows {
		c, err := aliases.change(fields, row, batch.id, batch.create)
		if err != nil {
			return nil, dataFailure(err)
		}
		if mask := batch.mask; mask != nil {
			if len(mask.Paths) == 0 || len(mask.Paths) != len(c.Patch) || len(mask.ProtoReflect().GetUnknown()) > 0 {
				return nil, unsupportedScope()
			}
			submitted := map[string]bool{}
			for _, path := range mask.Paths {
				key := aliases.input[path]
				if _, ok := c.Patch[key]; !ok || submitted[key] {
					return nil, unsupportedScope()
				}
				submitted[key] = true
			}
		}
		if seen[c.ID] {
			return nil, badRead()
		}
		seen[c.ID] = true
		changes = append(changes, c)
	}
	var out []*core.Object
	err = access.manager.WithDataWrite(ctx, access.resource, access.action, access.plan.Digest(), db.DB, func(tx *gorm.DB, plan *scope.Plan, p *authing.Principal) error {
		if err := checkPhysicalColumns(tx, name, fields); err != nil {
			return err
		}
		if tx.Dialector.Name() == "postgres" {
			if err := scope.CheckPostgres(tx, name, fields, true); err != nil {
				return err
			}
			for _, k := range []string{"status", "reviewer_id", "company_id"} {
				if table.ColumnIndex()[k] != nil && fields[k].Column == "" {
					return scope.ErrUnsupported
				}
			}
		} else {
			// Do not call legacy SQL hooks or allow implicit writes in SQLite.
			var unsafe int
			if err := tx.Raw(`SELECT EXISTS(SELECT 1 FROM main.sqlite_schema WHERE type='trigger' AND tbl_name=?)
            OR EXISTS(SELECT 1 FROM temp.sqlite_schema WHERE type='trigger' AND tbl_name=?)
            OR EXISTS(SELECT 1 FROM pragma_table_xinfo(?, 'main') WHERE hidden<>0)`, name, name, name).Row().Scan(&unsafe); err != nil {
				return err
			}
			if unsafe != 0 {
				return scope.ErrUnsupported
			}
			for _, k := range []string{"status", "reviewer_id"} {
				var physical bool
				if err := tx.Raw("SELECT EXISTS(SELECT 1 FROM pragma_table_xinfo(?, 'main') WHERE lower(name)=?)", name, k).Row().Scan(&physical); err != nil {
					return err
				}
				if (physical || table.ColumnIndex()[k] != nil) && fields[k].Column == "" {
					return scope.ErrUnsupported
				}
			}
		}
		system := map[string]string{"company_id": p.Session.CompanyID, "status": "draft", "reviewer_id": p.Session.EmployeeID}
		guard := func(before, after scope.Facts) error {
			for k, value := range system {
				if fields[k].Column != "" && (after != nil && !slices.Equal(after[k].Values, []string{value}) || before != nil && !slices.Equal(before[k].Values, []string{value})) {
					return scope.ErrDenied
				}
			}
			return nil
		}
		if len(batch.deletes) > 0 {
			if err := plan.DeleteBatch(tx, name, batch.deletes, func(row scope.Facts) error { return guard(row, nil) }); err != nil {
				return err
			}
		}
		for _, c := range changes {
			if batch.create {
				c.Initial = scope.Facts{}
				for k, value := range system {
					if fields[k].Column != "" {
						c.Initial[k] = scope.Value{Type: "string", Values: []string{value}}
					}
				}
			}
			if err := plan.Mutate(tx, name, c, guard); err != nil {
				return err
			}
			out = append(out, core.NewObject().SetString("id", c.ID).SetInt64("revision", c.Revision+1))
		}
		current, err := s.getTable(ctx, database, name)
		if err != nil || !proto.Equal(table, current) {
			return scope.ErrConflict
		}
		return nil
	})
	if err != nil {
		return nil, dataFailure(err)
	}
	return out, nil
}
