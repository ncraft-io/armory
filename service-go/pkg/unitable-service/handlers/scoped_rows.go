package handlers

import (
	"context"
	"errors"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/iancoleman/strcase"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/unitable"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/armory/service-go/pkg/synchro"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/gorm"
)

// readPage is the only path to scoped rows, including direct and batch reads.
// Never fall back to an unrestricted query when execution or revalidation fails.
func (s unitableServer) readPage(ctx context.Context, access *readScope, in *pb.ListRowRequest, ids []string) (*pb.ListRowResponse, error) {
	resource := "table:" + in.Database + "." + in.Table
	if access.resource != resource || access.reload == nil || in.Query != "" || in.Unique {
		return nil, unsupportedScope()
	}
	table, err := s.getTable(ctx, in.Database, in.Table)
	if err != nil {
		return nil, err
	}
	if table.Name != in.Table || table.Database != in.Database || table.Id != in.Database+"."+in.Table {
		return nil, unsupportedScope()
	}
	fields := access.plan.Fields()
	aliases, err := columnAliases(table, fields)
	if err != nil {
		return nil, err
	}
	q, err := aliases.query(in, ids, fields)
	if err != nil {
		return nil, err
	}
	q.Export = access.action == "row.export"
	join, err := s.relation(ctx, access, in.Database)
	if err != nil {
		return nil, err
	}
	if join != nil {
		if aliases.output["related"] != "" {
			return nil, unsupportedScope()
		}
		aliases.output["related"] = "related"
		q.RequireClear = []string{join.key}
	}
	db := synchro.GetDataDB(in.Database)
	if db == nil {
		return nil, core.NewUnavailableError("data source unavailable")
	}
	if db.Dialector.Name() != "sqlite" && db.Dialector.Name() != "postgres" {
		return nil, unsupportedScope()
	}
	var result scope.Result
	err = scope.ReadSnapshot(db.WithContext(ctx), func(tx *gorm.DB) error {
		if err := checkPhysicalColumns(tx, in.Table, fields); err != nil {
			return err
		}
		var err error
		result, err = access.plan.Query(tx, in.Table, q)
		if err == nil && join != nil {
			return join.attach(tx, result.Rows)
		}
		return err
	})
	if err != nil {
		switch {
		case errors.Is(err, scope.ErrUnsupported), errors.Is(err, scope.ErrMissing), errors.Is(err, scope.ErrDenied):
			return nil, unsupportedScope()
		case errors.Is(err, scope.ErrInvalid):
			return nil, badRead()
		default:
			return nil, core.NewUnavailableError("scoped query unavailable")
		}
	}
	if result.Total > math.MaxInt32 {
		return nil, unsupportedScope()
	}
	page := &pb.ListRowResponse{TotalCount: int32(result.Total)}
	if q.Offset+q.Limit < int(result.Total) {
		page.NextPageToken = strconv.Itoa((q.Offset-int(in.Skip))/q.Limit + 1)
	}
	for _, row := range result.Rows {
		projected := make(map[string]any, len(row))
		for key, value := range row {
			name, ok := aliases.output[key]
			if !ok {
				return nil, unsupportedScope()
			}
			projected[name] = value
		}
		obj, err := core.NewObjectFromMap(projected)
		if err != nil {
			return nil, unsupportedScope()
		}
		page.Objects = append(page.Objects, obj)
	}
	if join != nil {
		if err = s.recheckData(ctx, join.access, join.target); err != nil {
			return nil, err
		}
	}
	if err = s.recheckData(ctx, access, table); err != nil {
		return nil, err
	}
	return page, nil
}

// Only keys registered by a published schema can be used for projection,
// ordering and filters. A new physical column has no implicit alias or grant.
type readColumns struct {
	input, output map[string]string
}

func columnAliases(table *unitable.Table, fields scope.Schema) (*readColumns, error) {
	if err := validateColumns(table); err != nil {
		return nil, unsupportedScope()
	}
	cols := table.ColumnIndex()
	aliases := &readColumns{input: map[string]string{}, output: map[string]string{}}
	for key, field := range fields {
		if field.Column == "" {
			continue
		}
		col := cols[key]
		if col == nil || field.Column != key || col.Repeated || col.Referenced != "" {
			return nil, unsupportedScope()
		}
		// Legacy repeated strings are PostgreSQL text arrays. The SQLite
		// executor accepts only a canonical JSON array held in a text column.
		typ := map[string]string{"bool": "boolean", "integer": "integer", "float": "number", "string": "string"}[col.Type]
		if field.Many {
			if typ != "string" || (col.Format != "" && col.Format != "json") {
				return nil, unsupportedScope()
			}
		} else if col.Format != "" || (field.Type != typ && !(typ == "string" && (field.Type == "enum" || field.Type == "timestamp"))) {
			return nil, unsupportedScope()
		}
		name := key
		if strings.EqualFold(table.JsonStyle, synchro.LowerCamel) {
			name = strcase.ToLowerCamel(key)
		}
		aliases.input[key], aliases.input[name], aliases.output[key] = key, key, name
	}
	if aliases.input["id"] != "id" {
		return nil, unsupportedScope()
	}
	return aliases, nil
}

func checkPhysicalColumns(tx *gorm.DB, table string, fields scope.Schema) error {
	if tx.Dialector.Name() == "postgres" {
		return scope.CheckPostgres(tx, table, fields, false)
	}
	if tx.Dialector.Name() != "sqlite" {
		return scope.ErrUnsupported
	}
	var count int64
	if err := tx.Raw("SELECT count(*) FROM pragma_table_list WHERE schema='main' AND type='table' AND name=?", table).Scan(&count).Error; err != nil {
		return err
	}
	if count != 1 {
		return scope.ErrUnsupported
	}
	var columns []struct {
		Name, Type string
		PK, Hidden int
	}
	if err := tx.Raw("SELECT name,type,pk,hidden FROM pragma_table_xinfo(?, 'main')", table).Scan(&columns).Error; err != nil {
		return err
	}
	actual := map[string]string{}
	for _, c := range columns {
		if (c.Name == "id") != (c.PK != 0) {
			return scope.ErrUnsupported
		}
		if c.Hidden == 0 {
			actual[c.Name] = strings.ToUpper(c.Type)
		}
	}
	for _, field := range fields {
		if field.Column == "" {
			continue
		}
		typ := actual[field.Column]
		switch {
		case field.Many || field.Type == "string" || field.Type == "timestamp" || field.Type == "enum":
			if typ != "TEXT" {
				return scope.ErrUnsupported
			}
		case field.Type == "boolean":
			if typ != "INTEGER" && typ != "BOOLEAN" && typ != "NUMERIC" {
				return scope.ErrUnsupported
			}
		case field.Type == "integer":
			if typ != "INTEGER" {
				return scope.ErrUnsupported
			}
		case field.Type == "number":
			if typ != "REAL" && typ != "INTEGER" {
				return scope.ErrUnsupported
			}
		default:
			return scope.ErrUnsupported
		}
	}
	return nil
}

func badRead() error { return core.NewInvalidArgumentError("invalid scoped query") }

func (cols *readColumns) query(in *pb.ListRowRequest, ids []string, fields scope.Schema) (scope.Query, error) {
	q := scope.Query{IDKey: "id", IDs: ids, Limit: int(in.PageSize)}
	if q.Limit < 0 || q.Limit > 1000 || in.Skip < 0 || len(ids) > 100 || len(in.Filter) > 4096 {
		return q, badRead()
	}
	if q.Limit == 0 {
		q.Limit = 100
	}
	var page int64
	if in.PageToken != "" {
		var err error
		page, err = strconv.ParseInt(in.PageToken, 10, 32)
		if err != nil || page < 0 || strconv.FormatInt(page, 10) != in.PageToken {
			return q, badRead()
		}
	}
	offset := page*int64(q.Limit) + int64(in.Skip)
	if offset > 1000000 {
		return q, badRead()
	}
	q.Offset = int(offset)
	seen := map[string]bool{}
	for _, path := range in.GetFieldMask().GetPaths() {
		key, ok := cols.input[path]
		if !ok || seen[key] {
			return q, unsupportedScope()
		}
		seen[key] = true
		q.Fields = append(q.Fields, key)
	}
	if in.FieldMask != nil && len(q.Fields) == 0 {
		return q, badRead()
	}
	for _, o := range in.GetOrder().GetOrders() {
		key, ok := cols.input[o.GetField()]
		if !ok {
			return q, unsupportedScope()
		}
		switch o.GetSort() {
		case core.Ordering_SORT_ASC, core.Ordering_SORT_DESC, core.Ordering_SORT_UNSPECIFIED:
			q.Order = append(q.Order, scope.Order{Key: key, Desc: o.GetSort() == core.Ordering_SORT_DESC})
		default:
			return q, badRead()
		}
	}
	filters, err := cols.filters(in.Filter, fields)
	if err != nil {
		return q, err
	}
	q.Filters = filters
	return q, nil
}

// Match the whole filter as a conjunction of typed comparisons. Do not
// pass user expressions to a SQL generator or silently accept a prefix.
var comparison = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9_]*)\s*(==|!=|<=|>=|<|>)\s*("(?:[^"\\\x00-\x1f]|\\.)*"|true|false|-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?)`)
var operators = map[string]string{"==": "eq", "!=": "ne", ">": "gt", ">=": "gte", "<": "lt", "<=": "lte"}

func (cols *readColumns) filters(raw string, fields scope.Schema) ([]scope.Filter, error) {
	var filters []scope.Filter
	for raw != "" {
		raw = strings.TrimSpace(raw)
		parts := comparison.FindStringSubmatch(raw)
		if parts == nil || len(filters) == 16 {
			return nil, badRead()
		}
		key, ok := cols.input[parts[1]]
		if !ok || fields[key].Many {
			return nil, unsupportedScope()
		}
		typ, val := fields[key].Type, parts[3]
		switch typ {
		case "string", "enum", "timestamp":
			if val[0] != '"' || jsoniter.UnmarshalFromString(val, &val) != nil {
				return nil, badRead()
			}
		case "boolean":
			if val != "true" && val != "false" {
				return nil, badRead()
			}
		case "integer", "number":
			if val[0] == '"' || val == "true" || val == "false" {
				return nil, badRead()
			}
		default:
			return nil, unsupportedScope()
		}
		filters = append(filters, scope.Filter{Key: key, Op: operators[parts[2]], Value: scope.Value{Type: typ, Values: []string{val}}})
		raw = strings.TrimSpace(raw[len(parts[0]):])
		if raw == "" {
			break
		}
		raw, ok = strings.CutPrefix(raw, "&&")
		if !ok || raw == "" {
			return nil, badRead()
		}
	}
	return filters, nil
}
