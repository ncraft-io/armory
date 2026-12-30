package authing

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/gorm"
)

const dataMapping = "unitable.columns.v2"

func operationFields(r scope.Rule) map[string][]string {
	ops := map[string][]string{"row.create": r.Create, "row.update": r.Update, "row.stat": r.Aggregate, "row.export": r.Export}
	if r.Delete {
		// Required visible keys for an independent row operation, never patch rights.
		ops["row.delete"] = []string{"id", "revision"}
	}
	return ops
}

func validOperations(mapping string, fields scope.Schema, r scope.Rule, actions []string) bool {
	for action, keys := range operationFields(r) {
		if len(keys) == 0 {
			continue
		}
		if mapping != dataMapping || !slices.Contains(actions, action) {
			return false
		}
		if action == "row.delete" {
			if f := fields["revision"]; f.Column != "revision" || f.Type != "integer" || f.Many {
				return false
			}
		}
		if action == "row.update" || action == "row.create" {
			if fields["revision"].Column == "" {
				return false
			}
			for _, k := range keys {
				switch k {
				case "revision", "id", "company_id", "status", "reviewer_id":
					return false
				case "project_id", "applicable_disciplines", "model_allowed", "department_id":
					if action == "row.update" {
						return false
					}
				}
			}
		}
	}
	return true
}

func validTemplates(v *auth.DataPolicyDraft, fields scope.Schema) bool {
	if len(v.Queries) > 32 || len(v.Queries) > 0 && v.Mapping != dataMapping {
		return false
	}
	names := map[string]bool{}
	for _, q := range v.Queries {
		if q == nil || !dataKey.MatchString(q.Name) || names[q.Name] || !hexID.MatchString(q.DefinitionDigest) || len(q.Fields) == 0 || len(q.Fields) > 128 {
			return false
		}
		names[q.Name] = true
		for i, k := range q.Fields {
			if fields[k].Column == "" || slices.Contains(q.Fields[:i], k) {
				return false
			}
		}
		if q.Parameter != "" && (fields[q.Parameter].Column == "" || fields[q.Parameter].Many) {
			return false
		}
		if q.RelationKey != "" || q.RelatedTable != "" || len(q.RelatedFields) > 0 {
			f := fields[q.RelationKey]
			if f.Column == "" || f.Many || f.Type != "string" || !slices.Contains(q.Fields, q.RelationKey) || !dataKey.MatchString(q.RelatedTable) || len(q.RelatedFields) == 0 || len(q.RelatedFields) > 128 || slices.Contains(q.Fields, "related") {
				return false
			}
			for i, k := range q.RelatedFields {
				if !dataKey.MatchString(k) || slices.Contains(q.RelatedFields[:i], k) {
					return false
				}
			}
		}
	}
	return true
}

// Keep row denials intact. Stripping an operation-only deny must not turn
// it into a denial of every operation on the row.
func forOperation(r scope.Rule, action string) (scope.Rule, bool) {
	hasOperation := func() bool { return r.Delete || len(r.Create)+len(r.Update)+len(r.Export)+len(r.Aggregate) > 0 }
	before := hasOperation()
	if action != "row.delete" {
		r.Delete = false
	}
	if action != "row.create" {
		r.Create = nil
	}
	if action != "row.update" {
		r.Update = nil
	}
	if action != "row.export" {
		r.Export = nil
	}
	if action != "row.stat" {
		r.Aggregate = nil
	}
	return r, !before || hasOperation() || len(r.Filter)+len(r.Sort)+len(r.Mask)+len(r.Read)+len(r.Hide) > 0
}

// DataAccess is an in-process handoff. Query mappings are pinned to their
// published policy, never supplied by an untrusted execution request.
type DataAccess struct {
	Resource string
	Plan     *scope.Plan
	Query    *auth.DataQuery
}

func (m *Manager) DataAccess(ctx context.Context, resource, action, database, name string) (*DataAccess, error) {
	var result *DataAccess
	err := m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		if p.Session.Application == "" || !slices.Contains([]string{"row.read", "row.create", "row.update", "row.delete", "row.stat", "row.export"}, action) {
			return scopeDenied()
		}
		var records []DataPolicyRecord
		query := tx.Where("enabled=? AND domain=? AND application=? AND environment=?", true, p.User.Domain, p.Session.Application, p.Session.Environment)
		if name != "" {
			if !dataKey.MatchString(name) || database == "" || action != "row.read" {
				return scopeDenied()
			}
			local := *m
			local.DB = tx
			check, err := local.decideFor(ctx, p, "query:"+database+"."+name, "run", d)
			if err != nil {
				return err
			}
			if !check.Allowed {
				return scopeDenied()
			}
			query = query.Where("database=?", database)
		} else {
			if resource == "" {
				return scopeDenied()
			}
			query = query.Where("resource=?", resource)
		}
		if err := query.Find(&records).Error; err != nil {
			return err
		}
		for _, record := range records {
			draft, err := record.snapshot(record.Published)
			if err != nil {
				return err
			}
			var template *auth.DataQuery
			if name != "" {
				for _, q := range draft.Queries {
					if q.GetName() == name {
						template = q
						break
					}
				}
				if template == nil {
					continue
				}
			}
			if result != nil || resource != "" && resource != record.Resource {
				return scopeDenied()
			}
			plan, err := m.compileData(ctx, tx, d, p, draft, record.Version, false, action)
			if err != nil {
				return err
			}
			result = &DataAccess{Resource: record.Resource, Plan: plan, Query: template}
		}
		if result == nil {
			return scopeDenied()
		}
		return nil
	})
	if err != nil {
		if core.AsError(err) != nil {
			return nil, err
		}
		return nil, DBError(err)
	}
	return result, nil
}

// WithDataWrite reserves the SQLite authority before opening the business
// write transaction. No concurrent revocation can commit between revalidation
// and the business commit. The inner transaction's only side effect is the
// guarded row batch. Unrelated hooks, arbitrary SQL and non-transactional writes
// cannot participate in this protocol.
func (m *Manager) WithDataWrite(ctx context.Context, resource, action, digest string, data *gorm.DB, mutate func(*gorm.DB, *scope.Plan, *Principal) error) error {
	if action != "row.create" && action != "row.update" && action != "row.delete" || data == nil || (data.Dialector.Name() != "sqlite" && data.Dialector.Name() != "postgres") || m.DB.Dialector.Name() != "sqlite" || mutate == nil {
		return scopeDenied()
	}
	pool, err := data.DB()
	if err != nil {
		return DBError(err)
	}
	authDB, err := m.DB.DB()
	if err != nil {
		return DBError(err)
	}
	same := pool == authDB
	if !same && data.Dialector.Name() == "sqlite" {
		file := func(db *gorm.DB) (string, error) {
			var path string
			err := db.WithContext(ctx).Raw("SELECT file FROM pragma_database_list WHERE name='main'").Row().Scan(&path)
			return path, err
		}
		authFile, err := file(m.DB)
		if err != nil {
			return DBError(err)
		}
		dataFile, err := file(data)
		if err != nil {
			return DBError(err)
		}
		same = authFile != "" && dataFile == authFile
	}
	return m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		// In WAL mode a stale reader cannot upgrade its transaction. Abort
		// on SQLITE_BUSY_SNAPSHOT instead of retrying an obsolete decision.
		lock := tx.Exec("UPDATE auth_data_policies SET version=version WHERE resource=? AND enabled=?", resource, true)
		if lock.Error != nil {
			return DBError(lock.Error)
		}
		if lock.RowsAffected != 1 {
			return scopeDenied()
		}
		var row DataPolicyRecord
		if err := tx.First(&row, "resource=? AND enabled=?", resource, true).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return scopeDenied()
			}
			return DBError(err)
		}
		draft, err := row.snapshot(row.Published)
		if err != nil {
			return err
		}
		check := func() (*scope.Plan, error) {
			if _, err := m.confirmSession(tx, p); err != nil {
				return nil, err
			}
			plan, err := m.compileData(ctx, tx, d, p, draft, row.Version, false, action)
			if err != nil {
				return nil, err
			}
			if plan.Digest() != digest || !strings.HasPrefix(plan.Version(), dataMapping+":") {
				return nil, staleScope()
			}
			return plan, nil
		}
		plan, err := check()
		if err != nil {
			return err
		}
		write := func(business *gorm.DB) error {
			if err := mutate(business, plan, p); err != nil {
				return err
			}
			_, err := check()
			return err
		}
		if same {
			return write(tx)
		}
		return data.WithContext(ctx).Transaction(write)
	})
}
