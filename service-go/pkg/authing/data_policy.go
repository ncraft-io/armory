package authing

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"slices"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Keep the table marker even when a release is disabled. A legacy boolean
// authorization path must never become the fallback for a protected table.
type DataPolicyRecord struct {
	ID                               string `gorm:"primaryKey;size:191"`
	Domain, Application, Environment string
	Resource                         string `gorm:"size:191;uniqueIndex"`
	Database                         string `gorm:"size:128;index"`
	Revision, Version                int64
	Enabled                          bool
	Draft, Published                 []byte
}

func (DataPolicyRecord) TableName() string { return "auth_data_policies" }

type dataRelease struct {
	PolicyID string `gorm:"primaryKey;size:191"`
	Version  int64  `gorm:"primaryKey;autoIncrement:false"`
	Enabled  bool
	Snapshot []byte
}

func (dataRelease) TableName() string { return "auth_data_releases" }

func dataSchema() []interface{} {
	return []interface{}{&DataPolicyRecord{}, &dataRelease{}, &Qualification{}}
}

func (m *Manager) RestrictedTable(ctx context.Context, resource string) (bool, error) {
	var n int64
	err := m.DB.WithContext(ctx).Model(&DataPolicyRecord{}).Where("resource = ?", resource).Count(&n).Error
	return n > 0, DBError(err)
}
func (m *Manager) RestrictedDatabase(ctx context.Context, database string) (bool, error) {
	var n int64
	err := m.DB.WithContext(ctx).Model(&DataPolicyRecord{}).Where("database = ?", database).Count(&n).Error
	return n > 0, DBError(err)
}
func invalidScope() error { return core.NewInvalidArgumentError("invalid data policy") }
func scopeDenied() error  { return core.NewPermissionDeniedError("restricted resource unavailable") }
func staleScope() error   { return core.NewAlreadyExistsError("data policy changed") }

var dataID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
var dataResource = regexp.MustCompile(`^table:([a-zA-Z0-9_-]+)\.([a-z][a-z0-9_]*)$`)
var dataKey = regexp.MustCompile(`^[a-z][a-z0-9_]{0,126}$`)

func (r *DataPolicyRecord) snapshot(body []byte) (*auth.DataPolicyDraft, error) {
	var v auth.DataPolicyDraft
	if err := jsoniter.Unmarshal(body, &v); err != nil || v.Domain != r.Domain || v.Application != r.Application || v.Environment != r.Environment || v.Resource != r.Resource || v.PolicyId != r.ID || v.Revision < 1 || v.Revision > r.Revision {
		return nil, scopeDenied()
	}
	return &v, nil
}
func (r *DataPolicyRecord) state() (*auth.DataPolicyState, error) {
	draft, err := r.snapshot(r.Draft)
	if err != nil {
		return nil, err
	}
	out := &auth.DataPolicyState{Draft: draft, Enabled: r.Enabled, Version: r.Version}
	if r.Version > 0 {
		out.Published, err = r.snapshot(r.Published)
	}
	return out, err
}

// DataPolicy accepts only a signed-in, same-domain administrator. The proof
// and the transition share a transaction and the same expected draft revision.
func (m *Manager) DataPolicy(ctx context.Context, op string, target *auth.DataPolicyTarget, draft *auth.DataPolicyDraft) (*auth.DataPolicyState, error) {
	_, err := RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if !dataID.MatchString(target.GetPolicyId()) || target.Revision < 0 {
		return nil, invalidScope()
	}
	var out *auth.DataPolicyState
	err = m.personalTransaction(ctx, func(tx *gorm.DB, principal *Principal, d *Directory) error {
		actor := principal.User
		if !d.Enabled() {
			return scopeDenied()
		}
		var row DataPolicyRecord
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", target.PolicyId).Error
		fresh := errors.Is(err, gorm.ErrRecordNotFound)
		if fresh {
			if op != "save" || draft == nil {
				return core.NewNotFoundError("data policy not found")
			}
			parts := dataResource.FindStringSubmatch(draft.Resource)
			if len(parts) != 3 || len(draft.Resource) > 191 {
				return invalidScope()
			}
			row = DataPolicyRecord{ID: draft.PolicyId, Domain: draft.Domain, Application: draft.Application, Environment: draft.Environment, Resource: draft.Resource, Database: parts[1]}
		} else if err != nil {
			return err
		}
		if row.Domain != actor.Domain {
			return scopeDenied()
		}
		if op == "get" {
			out, err = row.state()
			return err
		}
		if row.Revision != target.Revision {
			return staleScope()
		}
		if op == "save" {
			if draft == nil || draft.PolicyId != row.ID || draft.Domain != row.Domain || draft.Application != row.Application || draft.Environment != row.Environment || draft.Resource != row.Resource {
				return invalidScope()
			}
			if proto.Size(draft) > 256*1024 {
				return invalidScope()
			}
			draft = proto.Clone(draft).(*auth.DataPolicyDraft)
		} else {
			draft, err = row.snapshot(row.Draft)
			if err != nil {
				return err
			}
		}
		if op != "disable" {
			if _, _, err := definitions(tx, d, draft); err != nil {
				return err
			}
		}
		row.Revision++
		draft.Revision = row.Revision
		row.Draft, err = jsoniter.Marshal(draft)
		if err != nil {
			return err
		}
		switch op {
		case "save":
		case "publish", "disable":
			if op == "publish" {
				if err := m.ConsumeStepUp(tx, principal, target.Proof, row.Application, "publish_policy", fmt.Sprintf("%s@%d", row.ID, target.Revision)); err != nil {
					return err
				}
				row.Published = row.Draft
			} else if !row.Enabled {
				return staleScope()
			}
			row.Enabled = op == "publish"
			row.Version++
			if err := tx.Create(&dataRelease{PolicyID: row.ID, Version: row.Version, Enabled: row.Enabled, Snapshot: row.Published}).Error; err != nil {
				return err
			}
		default:
			return invalidScope()
		}
		var write *gorm.DB
		if fresh {
			write = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row)
		} else {
			write = tx.Model(&row).Where("revision = ?", target.Revision).Select("draft", "published", "revision", "enabled", "version").Updates(&row)
		}
		if write.Error != nil {
			return write.Error
		}
		if write.RowsAffected != 1 {
			return staleScope()
		}
		out, err = row.state()
		if err != nil {
			return err
		}
		return RecordChange(tx, op+"_data_policy", row.ID)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// These columns belong to the versioned Unitable pilot. Additional columns
// require an explicit current directory registration for this exact table.
func pilotFields() scope.Schema {
	return scope.Schema{
		"subject.company_id":     {Type: "string", NonEmpty: true},
		"subject.employee_id":    {Type: "string", NonEmpty: true},
		"subject.department_ids": {Type: "string", Many: true, NonEmpty: true},
		"subject.disciplines":    {Type: "string", Many: true, NonEmpty: true},
		"subject.project_ids":    {Type: "string", Many: true, NonEmpty: true},
	}
}
func columnDefinition(d *Directory, v *auth.DataPolicyDraft, col *auth.DataColumn) (scope.Field, error) {
	if col == nil || !dataKey.MatchString(col.Key) {
		return scope.Field{}, invalidScope()
	}
	f := scope.Field{Column: col.Key, Type: "string"}
	switch col.Key {
	case "id", "company_id", "project_id":
		f.NonEmpty = true
	case "applicable_disciplines":
		f.Many, f.NonEmpty = true, true
	case "model_allowed":
		f.Type = "boolean"
	case "revision":
		if v.Mapping != dataMapping {
			return f, invalidScope()
		}
		f.Type = "integer"
	case "status", "reviewer_id":
		if v.Mapping != dataMapping {
			return f, invalidScope()
		}
		f.NonEmpty = true
	case "department_id", "title", "name", "phone":
	default:
		a := FindID(d.Attributes, col.AttributeId)
		if a == nil || a.Domain != v.Domain || a.Application != v.Application || a.Environment != v.Environment || a.ObjectType != v.Resource || a.FieldKey != col.Key || a.Missing != "deny" || a.Authority != "unitable" || a.Revision != col.AttributeRevision || a.ValueType != col.ValueType || a.Multi != col.Many || a.ValueType == "enum" || len(a.AllowedValues) != 0 {
			return f, invalidScope()
		}
		f.Type, f.Many = a.ValueType, a.Multi
		return f, nil
	}
	if f.Type != col.ValueType || f.Many != col.Many || col.AttributeId != "" || col.AttributeRevision != 0 {
		return f, invalidScope()
	}
	return f, nil
}

func toValue(c *auth.DataValue) scope.Value {
	return scope.Value{Type: c.GetValueType(), Many: c.GetMany(), Values: c.GetValues()}
}
func operand(o *auth.DataOperand) (*scope.Operand, error) {
	if o == nil {
		return nil, nil
	}
	out := &scope.Operand{Key: o.Key}
	if o.Constant != nil {
		n, err := scope.Normalize(toValue(o.Constant))
		if err != nil {
			return nil, invalidScope()
		}
		out.Constant = &n
		o.Constant.Values = n.Values
	}
	return out, nil
}
func expression(e *auth.DataExpression, depth int, budget *int) (*scope.Expr, error) {
	if e == nil || depth > 12 || *budget <= 0 {
		return nil, invalidScope()
	}
	*budget--
	l, err := operand(e.Left)
	if err != nil {
		return nil, err
	}
	r, err := operand(e.Right)
	if err != nil {
		return nil, err
	}
	result := &scope.Expr{Op: e.Op, Left: l, Right: r}
	for _, arg := range e.Args {
		child, err := expression(arg, depth+1, budget)
		if err != nil {
			return nil, err
		}
		result.Args = append(result.Args, child)
	}
	return result, nil
}

func definitions(tx *gorm.DB, d *Directory, v *auth.DataPolicyDraft) (scope.Schema, []scope.Rule, error) {
	if v == nil || v.Mapping != "unitable.columns.v1" && v.Mapping != dataMapping || len(v.Columns) > 128 || len(v.Rules) == 0 || len(v.Rules) > 96 || !dataResource.MatchString(v.Resource) {
		return nil, nil, invalidScope()
	}
	app := d.App(v.Application, v.Environment)
	if app == nil || app.Domain != v.Domain || app.Service != "armory.unitable.v1.Unitable" {
		return nil, nil, invalidScope()
	}
	var resource auth.Resource
	if err := tx.First(&resource, "id = ? AND domain = ?", v.Resource, v.Domain).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, invalidScope()
		}
		return nil, nil, DBError(err)
	}
	if resource.Kind != "table" || resource.Application != app.Id || resource.Environment != app.Environment || !slices.Contains(resource.Actions, "row.read") {
		return nil, nil, invalidScope()
	}
	fields := pilotFields()
	for _, col := range v.Columns {
		f, err := columnDefinition(d, v, col)
		if err != nil || fields[f.Column].Type != "" {
			return nil, nil, invalidScope()
		}
		fields[f.Column] = f
	}
	for _, key := range []string{"id", "company_id", "project_id", "applicable_disciplines", "model_allowed"} {
		if fields[key].Column == "" {
			return nil, nil, invalidScope()
		}
	}
	var rules []scope.Rule
	var ids []string
	budget := 320
	for _, r := range v.Rules {
		if r == nil || r.PolicyId == "" && !r.Deny {
			return nil, nil, invalidScope()
		}
		if r.PolicyId != "" {
			ids = append(ids, r.PolicyId)
		}
		item := scope.Rule{
			Deny: r.Deny, Read: r.Read, Hide: r.Hide, Mask: r.Mask, Filter: r.FilterFields, Sort: r.SortFields,
			Create: r.CreateFields, Update: r.UpdateFields, Delete: r.DeleteRows, Export: r.ExportFields, Aggregate: r.StatFields,
		}
		if !validOperations(v.Mapping, fields, item, resource.Actions) {
			return nil, nil, invalidScope()
		}
		if r.When != nil {
			var err error
			item.When, err = expression(r.When, 0, &budget)
			if err != nil {
				return nil, nil, err
			}
		}
		rules = append(rules, item)
	}
	if len(ids) == 0 || scope.Validate(fields, rules) != nil || !validTemplates(v, fields) {
		return nil, nil, invalidScope()
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var policies []*auth.Policy
	if err := tx.Where("domain = ? AND id IN ?", v.Domain, ids).Find(&policies).Error; err != nil {
		return nil, nil, DBError(err)
	}
	if len(policies) != len(ids) {
		return nil, nil, invalidScope()
	}
	for _, p := range policies {
		if p.Disabled || ValidatePolicy(p) != nil || p.Effect != auth.Policy_EFFECT_ALLOW || !slices.ContainsFunc(p.Permissions, func(perm *auth.Permission) bool { return perm.Resource == v.Resource && perm.Action == "row.read" }) {
			return nil, nil, invalidScope()
		}
		// A different role's table action cannot turn a read-only rule
		// into an operation grant for this row.
		for i, rule := range rules {
			if rule.Deny || v.Rules[i].PolicyId != p.Id {
				continue
			}
			for action, keys := range operationFields(rule) {
				if len(keys) > 0 && !slices.ContainsFunc(p.Permissions, func(perm *auth.Permission) bool { return perm.Resource == v.Resource && perm.Action == action }) {
					return nil, nil, invalidScope()
				}
			}
		}
	}
	return fields, rules, nil
}

// Keep IDs pinned to their declared meanings, even across draft changes.
func CheckDataReference(tx *gorm.DB, kind, id string) error {
	if kind == "resource" {
		var count int64
		if err := tx.Model(&DataPolicyRecord{}).Where("resource = ?", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return staleScope()
		}
	}
	if kind == "policy" {
		var rows []DataPolicyRecord
		if err := tx.Find(&rows).Error; err != nil {
			return err
		}
		for _, row := range rows {
			for _, body := range [][]byte{row.Draft, row.Published} {
				if len(body) == 0 {
					continue
				}
				v, err := row.snapshot(body)
				if err != nil {
					return err
				}
				for _, rule := range v.Rules {
					if rule.GetPolicyId() == id {
						return staleScope()
					}
				}
			}
		}
	}
	return nil
}
