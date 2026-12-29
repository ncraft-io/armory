package authing

import (
	"context"
	"slices"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

// SimulatePolicy is strictly explanatory. The operator's identity stays on
// the context and the hypothetical employee is never given a session.
func (m *Manager) SimulatePolicy(ctx context.Context, in *auth.PolicySimulation) (*auth.AccessDecision, error) {
	if in == nil || in.Domain == "" || in.CompanyId == "" || in.EmployeeId == "" || in.Action == "" || in.Resource == "" || in.Revision < 0 || (in.Id == "") != (in.Revision == 0) {
		return nil, core.NewInvalidArgumentError("invalid simulation")
	}
	var out *auth.AccessDecision
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		app := d.App(in.Application, in.Environment)
		e := FindID(d.Employees, in.EmployeeId)
		if app == nil || p.User.Domain != in.Domain || e == nil || e.CompanyId != in.CompanyId || len(d.AdmittedJobs(e, app)) == 0 || !slices.ContainsFunc(d.Delegations, func(v *auth.Delegation) bool {
			return d.Delegate(v, p.User.Id, "simulate", in.CompanyId, app.Id, app.Environment)
		}) {
			return scopeDenied()
		}
		var target auth.User
		if err := tx.First(&target, "id=? AND domain=?", e.UserId, in.Domain).Error; err != nil {
			return requiredRow(err)
		}
		var r auth.Resource
		if err := tx.First(&r, "id=? AND domain=? AND application=? AND environment=?", in.Resource, in.Domain, in.Application, in.Environment).Error; err != nil {
			return requiredRow(err)
		}
		rights := &actionSet{}
		if in.Id != "" {
			var draft PolicyDraft
			if err := tx.First(&draft, "id=? AND domain=? AND revision=?", in.Id, in.Domain, in.Revision).Error; err != nil {
				return requiredRow(err)
			}
			var current auth.Policy
			if err := tx.First(&current, "id=? AND domain=? AND revision=?", in.Id, in.Domain, draft.Base).Error; err != nil {
				return requiredRow(err)
			}
			var policy auth.Policy
			if jsoniter.Unmarshal(draft.Snapshot, &policy) != nil || policy.Id != draft.ID || policy.Domain != draft.Domain || policy.Revision != draft.Revision {
				return scopeDenied()
			}
			rights.simulation = &policy
		}
		scope := agentScope(e, app)
		local := *m
		local.DB = tx
		decision, err := local.collectActions(ctx, &Principal{User: &target, Session: Session{Scope: scope}}, in.Resource, in.Action, d, rights)
		if err != nil {
			return err
		}
		// Mirror the boolean access boundary. No object identifier is resolved
		// and an action-only preview never grants a row or field.
		restricted := strings.HasPrefix(in.Resource, "system:files.")
		if strings.HasPrefix(in.Resource, "table:") {
			restricted, err = local.RestrictedTable(ctx, in.Resource)
		}
		if rest, ok := strings.CutPrefix(in.Resource, "query:"); ok {
			db, _, _ := strings.Cut(rest, ".")
			restricted, err = local.RestrictedDatabase(ctx, db)
		}
		if err != nil {
			return err
		}
		if restricted && decision.Allowed {
			decision.Allowed = false
			decision.Reason = "data_scope_required"
		}
		out = decision
		return RecordScopedChange(tx, "simulate_policy", e.Id+"/"+in.Resource+"/"+in.Action, scope)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
