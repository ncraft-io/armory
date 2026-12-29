package authing

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

// Decide evaluates current database state on every request. No stale permission
// cache or claims survive role, membership, policy or binding revocation.
func (m *Manager) Decide(ctx context.Context, resource, action string) (*auth.AccessDecision, error) {
	p, err := Current(ctx)
	if err != nil {
		return nil, err
	}
	if p.Session.Purpose != "access" {
		return nil, core.NewPermissionDeniedError("session required")
	}
	// Legacy CheckAccess callers cannot enforce record versions or file purpose.
	restricted := strings.HasPrefix(resource, "system:files.")
	if strings.HasPrefix(resource, "table:") {
		restricted, err = m.RestrictedTable(ctx, resource)
	} else if selector, ok := strings.CutPrefix(resource, "query:"); ok && (action == "run" || action == "update") {
		database, _, _ := strings.Cut(selector, ".")
		restricted, err = m.RestrictedDatabase(ctx, database)
	}
	if err != nil {
		return nil, err
	}
	if restricted {
		return &auth.AccessDecision{Resource: resource, Action: action, Reason: "data_scope_required"}, nil
	}
	return m.decideFor(ctx, p, resource, action, nil)
}

// decideFor is internal to verified callers. It never produces a data scope.
func (m *Manager) decideFor(ctx context.Context, p *Principal, resource, action string, dir *Directory) (*auth.AccessDecision, error) {
	return m.collectActions(ctx, p, resource, action, dir, nil)
}

// Collect all actions for one resource using the same role/condition snapshot
// as a single decision. Tool discovery must not perform per-tool reads.
type actionSet struct {
	allowed, denied map[string]bool
	revisions       []string
	simulation      *auth.Policy
}

func (a *actionSet) has(action string) bool { return a.allowed[action] && !a.denied[action] }
func (m *Manager) collectActions(ctx context.Context, p *Principal, resource, action string, dir *Directory, all *actionSet) (*auth.AccessDecision, error) {
	if all != nil {
		all.allowed = map[string]bool{}
		all.denied = map[string]bool{}
	}
	d := &auth.AccessDecision{Resource: resource, Action: action, Reason: "default_deny"}
	if p == nil || p.User == nil || !p.User.Active || p.User.Locked || p.User.Disabled {
		return d, nil
	}
	if resource == "" || action == "" {
		return nil, core.NewInvalidArgumentError("resource and action are required")
	}
	var r auth.Resource
	tx := m.DB.WithContext(ctx)
	if err := tx.First(&r, "id = ?", resource).Error; errors.Is(err, gorm.ErrRecordNotFound) {
		return d, nil
	} else if err != nil {
		return nil, DBError(err)
	}
	if r.Domain != p.User.Domain || !slices.Contains(r.Actions, action) {
		return d, nil
	}
	if dir == nil {
		var err error
		dir, err = LoadDirectory(tx, r.Domain, false)
		if err != nil {
			return nil, DBError(err)
		}
	}
	var employee *auth.Employee
	var app *auth.Application
	var jobs []*auth.Assignment
	if dir.Managed() || r.Application != "" || r.Environment != "" || p.Session.Application != "" {
		employee, app, jobs = dir.Resolve(p.User, p.Session.Scope)
		if len(jobs) == 0 || app.Id != r.Application || app.Environment != r.Environment {
			return d, nil
		}
	}
	groups := dir.Groups
	if !dir.Managed() {
		if err := tx.Where("domain = ?", p.User.Domain).Find(&groups).Error; err != nil {
			return nil, DBError(err)
		}
	}
	subjects := map[string]bool{"user:" + p.User.Id: true}
	var groupIDs []string
	for _, g := range groups {
		if slices.Contains(g.UserIds, p.User.Id) {
			subjects["group:"+g.Id] = true
			groupIDs = append(groupIDs, g.Id)
		}
	}
	// Filter bindings before loading roles. A group grant covers only the
	// employees present at grant time who still belong to that group.
	bindingsQuery := tx.Where("domain = ? AND resource IN ?", p.User.Domain, []string{resource, "*"})
	subject := tx.Session(&gorm.Session{NewDB: true}).Where("subject_type = ? AND subject_id = ?", "user", p.User.Id)
	if len(groupIDs) > 0 {
		group := tx.Session(&gorm.Session{NewDB: true}).Where("subject_type = ? AND subject_id IN ?", "group", groupIDs)
		if app != nil {
			members := tx.Session(&gorm.Session{NewDB: true}).Model(&GrantMember{}).Select("binding_id").Where("employee_id = ?", employee.Id)
			group = group.Where("id IN (?)", members)
		}
		subject = subject.Or(group)
	}
	if app != nil {
		members := tx.Session(&gorm.Session{NewDB: true}).Model(&GrantMember{}).Select("binding_id").Where("employee_id=?", employee.Id)
		subject = subject.Or("subject_type=? AND subject_id=?", "employee", employee.Id).Or("subject_type IN ? AND id IN (?)", []string{"company", "department", "position"}, members)
		bindingsQuery = bindingsQuery.Where("application = ? AND environment = ? AND company_id = ?", app.Id, app.Environment, employee.CompanyId)
	}
	var bindings []*auth.Binding
	if err := bindingsQuery.Where(subject).Find(&bindings).Error; err != nil {
		return nil, DBError(err)
	}
	var roleIDs []string
	for _, b := range bindings {
		if app == nil && !subjects[b.SubjectType+":"+b.SubjectId] || !matches(b.Resource, resource) || app != nil && !dir.matchesScope(b, employee, app, jobs) {
			continue
		}
		roleIDs = append(roleIDs, b.RoleId)
		if all != nil {
			all.revisions = append(all.revisions, "b/"+b.Id+"/"+b.RoleId)
		}
	}
	if len(roleIDs) == 0 {
		return d, nil
	}
	slices.Sort(roleIDs)
	roleIDs = slices.Compact(roleIDs)
	var roles []*auth.Role
	if err := tx.Where("domain = ? AND id IN ?", p.User.Domain, roleIDs).Find(&roles).Error; err != nil {
		return nil, DBError(err)
	}
	if len(roles) != len(roleIDs) {
		return d, nil
	}
	var ids []string
	for _, role := range roles {
		ids = append(ids, role.PolicyIds...)
	}
	if len(ids) == 0 {
		return d, nil
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	var policies []*auth.Policy
	if err := tx.Where("domain = ? AND id IN ?", p.User.Domain, ids).Find(&policies).Error; err != nil {
		return nil, DBError(err)
	}
	if len(policies) != len(ids) {
		return d, nil
	}
	allowed, denied := false, false
	for _, policy := range policies {
		if all != nil && all.simulation != nil && all.simulation.Id == policy.Id {
			policy = all.simulation
		}
		if policy.Disabled {
			continue
		}
		if err := ValidatePolicy(policy); err != nil {
			return nil, core.NewPermissionDeniedError("invalid authorization policy")
		}
		if len(policy.Subjects) > 0 {
			found := false
			for _, sub := range policy.Subjects {
				if (sub.Domain == "" || sub.Domain == p.User.Domain) && subjects[sub.Type+":"+sub.Id] {
					found = true
				}
			}
			if !found {
				continue
			}
		}
		matched, err := conditionsMatch(policy.Conditions, p.User, &r)
		if err != nil {
			return nil, err
		}
		if !matched {
			continue
		}
		if all != nil {
			all.revisions = append(all.revisions, fmt.Sprintf("p/%s/%d", policy.Id, policy.Revision))
			for _, perm := range policy.Permissions {
				if !matches(perm.Resource, resource) {
					continue
				}
				for _, name := range r.Actions {
					if matches(perm.Action, name) {
						if policy.Effect == auth.Policy_EFFECT_DENY {
							all.denied[name] = true
						} else {
							all.allowed[name] = true
						}
					}
				}
			}
		}
		for _, permission := range policy.Permissions {
			if !matches(permission.Resource, resource) || !matches(permission.Action, action) {
				continue
			}
			d.PolicyIds = append(d.PolicyIds, policy.Id)
			if policy.Effect == auth.Policy_EFFECT_DENY {
				denied = true
			} else {
				allowed = true
			}
			break
		}
	}
	sort.Strings(d.PolicyIds)
	d.Allowed = allowed && !denied
	if denied {
		d.Reason = "explicit_deny"
	} else if allowed {
		d.Reason = "policy_allow"
	}
	return d, nil
}
func (m *Manager) Require(ctx context.Context, resource, action string) error {
	d, err := m.Decide(ctx, resource, action)
	if err != nil {
		return err
	}
	if !d.Allowed {
		return core.NewPermissionDeniedError("permission denied")
	}
	p, err := Current(ctx)
	if err != nil {
		return err
	}
	if p.Session.EmployeeID != "" && (resource == "system:files" || strings.HasPrefix(action, "row.") || strings.HasPrefix(resource, "query:") && action == "run") {
		whole := WholeResourceAction{Domain: p.User.Domain, Company: p.Session.CompanyID, Application: p.Session.Application, Environment: p.Session.Environment, Resource: resource, Action: action}
		if !slices.Contains(m.Config.WholeResourceActions, whole) {
			return core.NewPermissionDeniedError("data scope enforcement required")
		}
	}
	return nil
}
func matches(pattern, value string) bool { return pattern == "*" || pattern == value }

var conditionKeys = map[string]bool{"subject.id": true, "subject.name": true, "subject.domain": true, "resource.id": true, "resource.domain": true, "resource.kind": true, "resource.application": true}

func ValidatePolicy(p *auth.Policy) error {
	if p.Effect != auth.Policy_EFFECT_ALLOW && p.Effect != auth.Policy_EFFECT_DENY {
		return core.NewInvalidArgumentError("policy effect must be allow or deny")
	}
	if len(p.Permissions) == 0 || len(p.Permissions) > 256 || len(p.Conditions) > 32 || len(p.Subjects) > 256 {
		return core.NewInvalidArgumentError("invalid policy size")
	}
	for _, v := range p.Permissions {
		if v == nil || v.Resource == "" || v.Action == "" || (v.Domain != "" && v.Domain != p.Domain) || (v.Attributes.Object != nil && len(v.Attributes.Vals) > 0) {
			return core.NewInvalidArgumentError("invalid permission; field/data attributes are not supported in P1")
		}
	}
	for _, sub := range p.Subjects {
		if sub == nil || sub.Id == "" || (sub.Type != "user" && sub.Type != "group") || (sub.Domain != "" && sub.Domain != p.Domain) || (sub.Attributes.Object != nil && len(sub.Attributes.Vals) > 0) {
			return core.NewInvalidArgumentError("invalid policy subject")
		}
	}
	for _, c := range p.Conditions {
		if c == nil || !conditionKeys[c.Key] || !slices.Contains([]string{"eq", "ne", "contains"}, c.Operator) || c.Negated && c.Operator != "contains" || len(c.Values) == 0 || len(c.Values) > 256 {
			return core.NewInvalidArgumentError("unsupported policy condition")
		}
		if (c.Operator == "eq" || c.Operator == "ne") && len(c.Values) != 1 {
			return core.NewInvalidArgumentError("eq/ne require one value")
		}
		for _, v := range c.Values {
			if v == nil {
				return core.NewInvalidArgumentError("condition value required")
			}
			if _, ok := v.ToInterface().(string); !ok {
				return core.NewInvalidArgumentError("condition values must be strings")
			}
		}
	}
	return nil
}
func conditionsMatch(conditions []*auth.Policy_Condition, u *auth.User, r *auth.Resource) (bool, error) {
	values := map[string]string{"subject.id": u.Id, "subject.name": u.Name, "subject.domain": u.Domain, "resource.id": r.Id, "resource.domain": r.Domain, "resource.kind": r.Kind, "resource.application": r.Application}
	matched := true
	for _, c := range conditions {
		fact := values[c.Key]
		if fact == "" {
			return false, core.NewPermissionDeniedError("required fact missing")
		}
		matched = matched && conditionMatches(c, fact)
	}
	return matched, nil
}
func conditionMatches(c *auth.Policy_Condition, value string) bool {
	found := slices.ContainsFunc(c.Values, func(v *core.Value) bool { return v.ToInterface() == value })
	return found != (c.Operator == "ne" || c.Negated)
}
