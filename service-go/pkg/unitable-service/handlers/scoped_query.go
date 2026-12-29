package handlers

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"slices"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/go/pkg/armory/unitable"
	pb "github.com/ncraft-io/armory/go/pkg/armory/unitable/v1"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

// DataQueryDigest binds the effective database, projection, SQL, parameters,
// output mapping and definition timestamps to the reviewed release.
func DataQueryDigest(q *unitable.DbQuery) string {
	if q == nil {
		return ""
	}
	b, err := jsoniter.ConfigCompatibleWithStandardLibrary.Marshal(q)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func templateMatches(q *unitable.DbQuery, t *auth.DataQuery, database, table string, fields scope.Schema) bool {
	if q == nil || t == nil || q.Name != t.Name || q.Database != database || q.Id != database+"."+t.Name || len(q.Columns) != len(t.Fields) || DataQueryDigest(q) != t.DefinitionDigest {
		return false
	}
	sql := "SELECT " + strings.Join(t.Fields, ", ") + " FROM " + table
	if t.Parameter != "" {
		switch t.Parameter {
		case "filter", "order", "query", "field_mask", "page_size", "page_token", "unique", "skip", "envelope", "stats", "database", "table", "id":
			return false
		}
		if len(q.Parameters) != 1 || q.Parameters[0] == nil {
			return false
		}
		p := q.Parameters[0]
		if p.Name != t.Parameter || p.Type != "string" || p.PgArray || p.IsArray || fields[p.Name].Type != "string" {
			return false
		}
		sql += " WHERE " + p.Name + " = ?"
	} else if len(q.Parameters) != 0 {
		return false
	}
	for i, key := range t.Fields {
		col := q.Columns[i]
		if col == nil || col.Name != key || col.Repeated || col.Referenced != "" || fields[key].Many {
			return false
		}
		typ := map[string]string{"string": "string", "integer": "integer", "bool": "boolean", "float": "number"}[col.Type]
		if typ != fields[key].Type {
			return false
		}
	}
	// Never execute the stored text. Only this exact template has a typed
	// equivalent in the scoped query compiler.
	return q.Sql == sql
}

func (s unitableServer) scopedTemplate(ctx context.Context, a *readScope, in *pb.ListRowRequest, parameters *core.Object) (*pb.ListRowResponse, error) {
	t := a.template
	if t == nil || a.manager == nil || a.action != "row.read" || in.FieldMask != nil || in.Unique {
		return nil, unsupportedScope()
	}
	table, ok := strings.CutPrefix(a.resource, "table:"+in.Database+".")
	if !ok || in.Table != "" && in.Table != table || strings.TrimPrefix(in.Query, in.Database+".") != t.Name {
		return nil, unsupportedScope()
	}
	def, err := s.resolveQuery(ctx, in.Database, t.Name)
	if err != nil {
		return nil, unsupportedScope()
	}
	if !templateMatches(def, t, in.Database, table, a.plan.Fields()) {
		return nil, unsupportedScope()
	}
	var value string
	if parameters != nil {
		if t.Parameter == "" && len(parameters.Vals) != 0 || t.Parameter != "" && (len(parameters.Vals) != 1 || parameters.GetValue(t.Parameter).GetKind() != core.ValueKind_VALUE_KIND_STRING) {
			return nil, badRead()
		}
		value = parameters.GetString(t.Parameter)
	} else if t.Parameter != "" {
		values, _ := ctx.Value("http-request-query").(url.Values)
		if len(values[t.Parameter]) != 1 {
			return nil, badRead()
		}
		value = values.Get(t.Parameter)
	}
	next := proto.Clone(in).(*pb.ListRowRequest)
	next.Table, next.Query = table, ""
	next.FieldMask = &core.FieldMask{Paths: t.Fields}
	if t.Parameter != "" {
		literal, err := jsoniter.MarshalToString(value)
		if err != nil {
			return nil, badRead()
		}
		if next.Filter != "" {
			next.Filter += " && "
		}
		next.Filter += t.Parameter + " == " + literal
	}
	result, err := s.readPage(ctx, a, next, nil)
	if err != nil {
		return nil, err
	}
	again, err := s.resolveQuery(ctx, in.Database, t.Name)
	if err != nil || !proto.Equal(def, again) {
		return nil, unsupportedScope()
	}
	return result, nil
}

type scopedRelation struct {
	target  *unitable.Table
	access  *readScope
	aliases *readColumns
	fields  []string
	key     string
}

func (s unitableServer) relation(ctx context.Context, a *readScope, database string) (*scopedRelation, error) {
	t := a.template
	if t == nil || t.RelationKey == "" {
		return nil, nil
	}
	resource := "table:" + database + "." + t.RelatedTable
	plan, err := a.manager.ReadScope(ctx, resource, false)
	if err != nil {
		return nil, err
	}
	table, err := s.getTable(ctx, database, t.RelatedTable)
	if err != nil {
		return nil, err
	}
	if table.Name != t.RelatedTable || table.Database != database || table.Id != database+"."+table.Name {
		return nil, unsupportedScope()
	}
	aliases, err := columnAliases(table, plan.Fields())
	if err != nil {
		return nil, err
	}
	if !slices.Contains(t.RelatedFields, "id") {
		return nil, unsupportedScope()
	}
	return &scopedRelation{table, &readScope{resource: resource, plan: plan, reload: a.manager.ReadScope}, aliases, t.RelatedFields, t.RelationKey}, nil
}

func (j *scopedRelation) attach(tx *gorm.DB, rows []map[string]any) error {
	if err := checkPhysicalColumns(tx, j.target.Name, j.access.plan.Fields()); err != nil {
		return err
	}
	ids := []string{}
	for _, row := range rows {
		id, ok := row[j.key].(string)
		if ok && id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > 100 {
		return scope.ErrUnsupported
	}
	linked, err := j.access.plan.Query(tx, j.target.Name, scope.Query{IDKey: "id", IDs: ids, Limit: 100, Fields: j.fields, RequireClear: []string{"id"}})
	if err != nil {
		return err
	}
	byID := map[string]map[string]any{}
	for _, r := range linked.Rows {
		id, ok := r["id"].(string)
		if !ok || id == "" {
			return scope.ErrDenied
		}
		mapped := map[string]any{}
		for key, val := range r {
			mapped[j.aliases.output[key]] = val
		}
		byID[id] = mapped
	}
	for _, row := range rows {
		id, _ := row[j.key].(string)
		if child, ok := byID[id]; ok {
			row["related"] = child
		}
	}
	return nil
}
