package authing

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/scope"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// QualificationCodes stores only arrays. Missing collections cannot stand
// in for an explicit empty (withdrawn) qualification.
type QualificationCodes []string

func (v QualificationCodes) Value() (driver.Value, error) {
	return jsoniter.MarshalToString(v)
}
func (v *QualificationCodes) Scan(raw any) error {
	var data []byte
	switch x := raw.(type) {
	case string:
		data = []byte(x)
	case []byte:
		data = x
	default:
		return invalidScope()
	}
	if err := jsoniter.Unmarshal(data, v); err != nil || *v == nil {
		return invalidScope()
	}
	return nil
}

// Qualification is an application-owned snapshot, refreshed by a trusted
// importer, never by a public policy request or a caller-supplied header.
type Qualification struct {
	Domain      string             `json:"domain" gorm:"primaryKey;size:128"`
	EmployeeID  string             `json:"employeeId" gorm:"primaryKey;size:191"`
	Application string             `json:"application" gorm:"primaryKey;size:191"`
	CompanyID   string             `json:"companyId"`
	Environment string             `json:"environment"`
	Revision    int64              `json:"revision"`
	ExpiresAt   time.Time          `json:"expiresAt"`
	Disciplines QualificationCodes `json:"disciplines" gorm:"type:text"`
	ProjectIDs  QualificationCodes `json:"projectIds" gorm:"type:text"`
}

func (Qualification) TableName() string { return "auth_application_qualifications" }

// SyncQualification is for a trusted application process in a caller-owned
// transaction. Empty sets and expired replacements revoke prior qualifications.
func SyncQualification(tx *gorm.DB, q Qualification) error {
	if q.Domain == "" || q.EmployeeID == "" || q.Application == "" || q.CompanyID == "" || q.Environment == "" || q.Revision < 1 || q.ExpiresAt.IsZero() {
		return invalidScope()
	}
	d, err := LoadDirectory(tx, q.Domain, true)
	if err != nil {
		return err
	}
	e := FindID(d.Employees, q.EmployeeID)
	a := FindID(d.Applications, q.Application)
	if e == nil || e.CompanyId != q.CompanyID || a == nil || a.Environment != q.Environment || a.Service != "armory.unitable.v1.Unitable" && a.Service != knowledgeService && a.Service != "armory.file.v1.File" {
		return invalidScope()
	}
	for _, ptr := range []*QualificationCodes{&q.Disciplines, &q.ProjectIDs} {
		if *ptr == nil || len(*ptr) > 256 {
			return invalidScope()
		}
		codes := slices.Clone(*ptr)
		for _, code := range codes {
			if code == "" || len(code) > 128 || strings.TrimSpace(code) != code || strings.ContainsRune(code, 0) {
				return invalidScope()
			}
		}
		slices.Sort(codes)
		*ptr = slices.Compact(codes)
	}
	q.ExpiresAt = q.ExpiresAt.UTC()
	var old Qualification
	err = tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("domain = ? AND employee_id = ? AND application = ?", q.Domain, q.EmployeeID, q.Application).First(&old).Error
	var write *gorm.DB
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		write = tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&q)
	case err != nil:
		return err
	case old.Revision >= q.Revision:
		return staleScope()
	default:
		write = tx.Model(&q).Where("revision = ?", old.Revision).Select("revision", "company_id", "environment", "expires_at", "disciplines", "project_ids").Updates(&q)
	}
	if write.Error != nil {
		return write.Error
	}
	if write.RowsAffected != 1 {
		return staleScope()
	}
	return record(tx, AuditEvent{Operation: "sync_qualification", Domain: q.Domain, CompanyID: q.CompanyID, EmployeeID: q.EmployeeID, Application: q.Application, Environment: q.Environment, TargetID: q.EmployeeID, Outcome: "success"})
}

func scalarFact(v string) scope.Value { return scope.Value{Type: "string", Values: []string{v}} }
func setFact(v []string) scope.Value  { return scope.Value{Type: "string", Many: true, Values: v} }

// Mandatory constraints are separate row denials. No broad allow rule or
// wildcard role can remove a company, professional, project or purpose limit.
func bounds(delegated bool) []scope.Rule {
	compare := func(op, l, r string) *scope.Expr {
		return &scope.Expr{Op: op, Left: &scope.Operand{Key: l}, Right: &scope.Operand{Key: r}}
	}
	required := []*scope.Expr{
		compare("eq", "subject.company_id", "company_id"),
		compare("contains", "subject.project_ids", "project_id"),
		compare("intersects", "subject.disciplines", "applicable_disciplines"),
	}
	if delegated {
		required = append(required, &scope.Expr{Op: "eq", Left: &scope.Operand{Key: "model_allowed"}, Right: &scope.Operand{Constant: &scope.Value{Type: "boolean", Values: []string{"true"}}}})
	}
	return []scope.Rule{{Deny: true, When: &scope.Expr{Op: "not", Args: []*scope.Expr{{Op: "and", Args: required}}}}}
}

func (m *Manager) compileRead(ctx context.Context, tx *gorm.DB, d *Directory, p *Principal, draft *auth.DataPolicyDraft, version int64, delegated bool) (*scope.Plan, error) {
	return m.compileData(ctx, tx, d, p, draft, version, delegated, "row.read")
}

func (m *Manager) compileData(ctx context.Context, tx *gorm.DB, d *Directory, p *Principal, draft *auth.DataPolicyDraft, version int64, delegated bool, action string) (*scope.Plan, error) {
	s := p.Session
	e, app, jobs := d.Resolve(p.User, s.Scope)
	if len(jobs) == 0 || p.User.Domain != draft.Domain || s.Application != draft.Application || s.Environment != draft.Environment || app.Service != "armory.unitable.v1.Unitable" {
		return nil, scopeDenied()
	}
	local := *m
	local.DB = tx
	actions := &actionSet{}
	decision, err := local.collectActions(ctx, p, draft.Resource, "row.read", d, actions)
	if err != nil {
		return nil, err
	}
	if !decision.Allowed || !actions.has(action) || (action != "row.read" && (draft.Mapping != dataMapping || delegated)) {
		return nil, scopeDenied()
	}
	schema, rules, err := definitions(tx, d, draft)
	if err != nil {
		if core.IsUnavailableError(err) {
			return nil, err
		}
		return nil, scopeDenied()
	}
	selected := bounds(delegated)
	granted := false
	for i, r := range rules {
		id := draft.Rules[i].PolicyId
		if id != "" && !slices.Contains(decision.PolicyIds, id) {
			continue
		}
		if !r.Deny && len(r.Read)+len(r.Mask) > 0 {
			granted = true
		}
		if op, keep := forOperation(r, action); keep {
			selected = append(selected, op)
		}
	}
	if !granted {
		return nil, scopeDenied()
	}
	var q Qualification
	// An imported timestamp can have any offset. SQLite may compare its text
	// representation rather than the instant, so check the decoded value.
	err = tx.First(&q, "domain = ? AND employee_id = ? AND application = ?", draft.Domain, e.Id, app.Id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, scopeDenied()
	}
	if err != nil {
		return nil, DBError(err)
	}
	if q.CompanyID != s.CompanyID || q.Environment != app.Environment || q.Revision < 1 || !q.ExpiresAt.After(time.Now()) {
		return nil, scopeDenied()
	}
	var depts, jobIDs []string
	for _, j := range jobs {
		depts = append(depts, j.DepartmentId)
		jobIDs = append(jobIDs, j.Id)
	}
	facts := scope.Facts{"subject.company_id": scalarFact(e.CompanyId), "subject.employee_id": scalarFact(e.Id), "subject.department_ids": setFact(depts), "subject.disciplines": setFact(q.Disciplines), "subject.project_ids": setFact(q.ProjectIDs)}
	// The opaque cache key also invalidates on reissue, assignment change
	// and on an authority publishing a new revision with identical values.
	slices.Sort(actions.revisions)
	source, err := jsoniter.Marshal([]any{action, actions.revisions, draft.Mapping, draft.Queries, draft.PolicyId, draft.Resource, draft.Domain, version, s.Scope, s.ID, p.User.Id, p.User.SessionVersion, jobIDs, depts, decision.PolicyIds, q.Revision, q.ExpiresAt, delegated})
	if err != nil {
		return nil, scopeDenied()
	}
	key := fmt.Sprintf("%s:%d:%x", draft.Mapping, version, sha256.Sum256(source))
	plan, err := scope.Compile(key, schema, facts, selected)
	if err != nil {
		return nil, scopeDenied()
	}
	return plan, nil
}

// ReadScope is called by trusted adapters only. A real PAT never has a
// session Principal. The delegated branch is a strictly narrower simulation.
func (m *Manager) ReadScope(ctx context.Context, resource string, delegated bool) (*scope.Plan, error) {
	var plan *scope.Plan
	err := m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		if p.Session.Application == "" {
			return scopeDenied()
		}
		var row DataPolicyRecord
		err := tx.First(&row, "resource = ? AND enabled = ?", resource, true).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return scopeDenied()
		}
		if err != nil {
			return DBError(err)
		}
		draft, err := row.snapshot(row.Published)
		if err != nil {
			return err
		}
		plan, err = m.compileRead(ctx, tx, d, p, draft, row.Version, delegated)
		return err
	})
	if err != nil {
		if core.IsPermissionDeniedError(err) || core.IsUnauthenticatedError(err) {
			return nil, err
		}
		return nil, DBError(err)
	}
	return plan, nil
}

func (m *Manager) PreviewDataPolicy(ctx context.Context, in *auth.DataPreviewInput) (*auth.DataPreview, error) {
	if _, err := RequireAdmin(ctx); err != nil {
		return nil, err
	}
	if in == nil || in.PolicyId == "" || in.EmployeeId == "" || len(in.Row) > 128 {
		return nil, invalidScope()
	}
	result := &auth.DataPreview{Reason: "denied"}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, actor *Principal, d *Directory) error {
		var row DataPolicyRecord
		if err := tx.First(&row, "id = ? AND domain = ?", in.PolicyId, actor.User.Domain).Error; err != nil {
			return requiredRow(err)
		}
		if in.Revision != row.Revision {
			return staleScope()
		}
		draft, err := row.snapshot(row.Draft)
		if err != nil {
			return err
		}
		e, a := FindID(d.Employees, in.EmployeeId), d.App(row.Application, row.Environment)
		if e == nil || a == nil {
			return scopeDenied()
		}
		var u auth.User
		if err := tx.First(&u, "id = ? AND domain = ?", e.UserId, row.Domain).Error; err != nil {
			return requiredRow(err)
		}
		subject := &Principal{User: &u, Session: Session{Scope: Scope{EmployeeID: e.Id, CompanyID: e.CompanyId, Application: a.Id, Environment: a.Environment, Audience: a.Audience, Service: a.Service}}}
		plan, err := m.compileRead(ctx, tx, d, subject, draft, row.Revision, in.Delegated)
		if core.IsPermissionDeniedError(err) {
			return RecordChange(tx, "preview_data_policy", row.ID)
		}
		if err != nil {
			return err
		}
		sample := scope.Facts{}
		fields := plan.Fields()
		for _, pair := range in.Row {
			if pair == nil || pair.Value == nil || fields[pair.Key].Column == "" || sample[pair.Key].Type != "" {
				return invalidScope()
			}
			v, err := scope.Normalize(toValue(pair.Value))
			if err != nil || fields[pair.Key].Type != v.Type || fields[pair.Key].Many != v.Many {
				return invalidScope()
			}
			sample[pair.Key] = v
		}
		if len(sample) != len(draft.Columns) {
			return invalidScope()
		}
		values, masked, allowed, err := plan.ProjectDetails(sample)
		if err != nil {
			return invalidScope()
		}
		result.Allowed, result.Version = allowed, plan.Version()
		if allowed {
			result.Reason = "allowed"
		}
		for key := range values {
			result.Visible = append(result.Visible, key)
		}
		result.Masked = masked
		slices.Sort(result.Visible)
		slices.Sort(result.Masked)
		return RecordChange(tx, "preview_data_policy", row.ID)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (m *Manager) CheckExport(ctx context.Context, resource string) error {
	if !m.Config.StepUpExports {
		return nil
	}
	p, err := Current(ctx)
	if err != nil {
		return err
	}
	proof, err := credential.OperationProof(ctx)
	if err != nil {
		return err
	}
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		local := *m
		local.DB = tx
		if err := local.Require(ctx, resource, "row.export"); err != nil {
			return err
		}
		return m.ConsumeStepUp(tx, p, proof, p.Session.Application, "export_rows", resource)
	})
}

// CheckDataExport consumes the resource-bound proof after the typed scope
// has been resolved. Require alone must never grant a controlled export.
func (m *Manager) CheckDataExport(ctx context.Context, resource string) error {
	if !m.Config.StepUpExports {
		return nil
	}
	proof, err := credential.OperationProof(ctx)
	if err != nil {
		return err
	}
	return m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		return m.ConsumeStepUp(tx, p, proof, p.Session.Application, "export_rows", resource)
	})
}
