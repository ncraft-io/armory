package handlers

import (
	"context"
	"slices"
	"sort"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

func validateGrant(tx *gorm.DB, b *auth.Binding) error {
	p, err := authing.Current(tx.Statement.Context)
	if err != nil {
		return err
	}
	if p.Session.Purpose != "access" || p.Session.Application != "" || !authing.ValidPeriod(b.StartTime, b.EndTime) {
		return forbidden()
	}
	d, err := authing.LoadDirectory(tx, b.Domain, true)
	if err != nil {
		return err
	}
	if b.SubjectType == "user" && b.SubjectId == p.User.Id || b.IncludeDescendants && b.SubjectType != "department" || len(b.Reason) > 512 {
		return forbidden()
	}
	if !d.Managed() {
		if b.SubjectType != "user" && b.SubjectType != "group" {
			return forbidden()
		}
		if b.SubjectType == "group" {
			var group auth.Group
			if err := domainReference(tx, &group, b.SubjectId, b.Domain); err != nil {
				return err
			}
			if slices.Contains(group.UserIds, p.User.Id) {
				return forbidden()
			}
		}
		if !p.User.IsAdmin || b.Application != "" || b.Environment != "" || b.EmployeeId != "" || b.CompanyId != "" || b.AssignmentId != "" || b.DelegationId != "" || b.StartTime != nil || b.EndTime != nil || b.Source != "" || len(b.RoleCeiling) > 0 {
			return forbidden()
		}
		return nil
	}
	app := d.App(b.Application, b.Environment)
	if app == nil || !d.Company(b.CompanyId) {
		return forbidden()
	}
	if b.Resource != "*" {
		var r auth.Resource
		if err := domainReference(tx, &r, b.Resource, b.Domain); err != nil {
			return err
		}
		if r.Application != app.Id || r.Environment != app.Environment {
			return forbidden()
		}
	}
	if b.Source != "" || len(b.RoleCeiling) > 0 {
		return bad("grant source and ceiling are server managed")
	}
	b.Source = "platform"
	b.RoleCeiling = auth.BindingRoleCeiling{b.RoleId}
	if !p.User.IsAdmin || b.DelegationId != "" {
		v := authing.FindID(d.Delegations, b.DelegationId)
		if p.User.Domain != b.Domain || b.Resource == "*" || !d.Delegate(v, p.User.Id, "application", b.CompanyId, app.Id, app.Environment) || !slices.Contains(v.RoleIds, b.RoleId) {
			return forbidden()
		}
		b.Source = "delegated"
		b.RoleCeiling = append(auth.BindingRoleCeiling{}, v.RoleIds...)
	}
	if err := tx.Where("binding_id = ?", b.Id).Delete(&authing.GrantMember{}).Error; err != nil {
		return err
	}
	var targets []string
	switch b.SubjectType {
	case "employee":
		e := authing.FindID(d.Employees, b.SubjectId)
		if e == nil || e.CompanyId != b.CompanyId || e.LeftTime != nil {
			return forbidden()
		}
		b.EmployeeId = e.Id
		targets = []string{e.UserId}
	case "user":
		targets = []string{b.SubjectId}
	case "department", "position", "company":
		if b.EmployeeId != "" || b.AssignmentId != "" {
			return forbidden()
		}
		if b.SubjectType == "department" && len(d.Ancestors(b.CompanyId, b.SubjectId)) < 2 {
			return forbidden()
		}
		for _, e := range d.Employees {
			if e.CompanyId != b.CompanyId {
				continue
			}
			for _, a := range d.AdmittedJobs(e, app) {
				if b.SubjectType == "company" && b.SubjectId == e.CompanyId ||
					b.SubjectType == "position" && b.SubjectId == a.PositionId ||
					b.SubjectType == "department" && (b.SubjectId == a.DepartmentId || b.IncludeDescendants && slices.Contains(d.Ancestors(e.CompanyId, a.DepartmentId), b.SubjectId)) {
					targets = append(targets, e.UserId)
					break
				}
			}
		}
	case "group":
		if b.EmployeeId != "" || b.AssignmentId != "" {
			return forbidden()
		}
		targets = authing.FindID(d.Groups, b.SubjectId).GetUserIds()
	default:
		return forbidden()
	}
	if len(targets) == 0 || slices.Contains(targets, p.User.Id) {
		return forbidden()
	}
	for _, user := range targets {
		var employee *auth.Employee
		for _, e := range d.Employees {
			if e.UserId == user && e.CompanyId == b.CompanyId && e.LeftTime == nil {
				employee = e
				break
			}
		}
		jobs := d.AdmittedJobs(employee, app)
		if len(jobs) == 0 || b.AssignmentId != "" && authing.FindID(jobs, b.AssignmentId) == nil {
			return forbidden()
		}
		if v := authing.FindID(d.Delegations, b.DelegationId); v != nil && v.DepartmentId != "" {
			for _, a := range jobs {
				if (b.AssignmentId == "" || a.Id == b.AssignmentId) && !d.InDepartment(v, a.DepartmentId) {
					return forbidden()
				}
			}
		}
		if b.SubjectType == "user" || b.SubjectType == "employee" {
			if b.EmployeeId != "" && b.EmployeeId != employee.Id {
				return forbidden()
			}
			b.EmployeeId = employee.Id
		} else if err := tx.Create(&authing.GrantMember{BindingID: b.Id, EmployeeID: employee.Id}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *authingServer) PreviewScope(ctx context.Context, in *pb.PreviewScopeRequest) (*auth.ScopePreview, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	return scopePreview(tx, in.GetInput())
}
func scopePreview(tx *gorm.DB, q *auth.DirectoryScope) (*auth.ScopePreview, error) {
	if q == nil {
		return nil, bad("scope required")
	}
	d, err := authing.LoadDirectory(tx, q.Domain, false)
	if err != nil {
		return nil, err
	}
	if !d.Enabled() || !d.Company(q.CompanyId) || q.DepartmentId != "" && len(d.Ancestors(q.CompanyId, q.DepartmentId)) == 0 || q.Application != "" && d.App(q.Application, q.Environment) == nil || q.Application == "" && q.Environment != "" {
		return nil, bad("invalid scope")
	}
	var bindings []*auth.Binding
	if err := tx.Where("domain = ? AND company_id = ?", q.Domain, q.CompanyId).Find(&bindings).Error; err != nil {
		return nil, err
	}
	out := &auth.ScopePreview{}
	apps, roles := map[string]bool{}, map[string]bool{}
	for _, e := range d.Employees {
		if e.CompanyId != q.CompanyId || q.EmployeeId != "" && e.Id != q.EmployeeId {
			continue
		}
		selected := map[string]bool{}
		for _, a := range d.Jobs(e) {
			if q.DepartmentId == "" || slices.Contains(d.Ancestors(e.CompanyId, a.DepartmentId), q.DepartmentId) {
				selected[a.Id] = true
				out.AssignmentIds = append(out.AssignmentIds, a.Id)
			}
		}
		if len(selected) == 0 {
			continue
		}
		out.EmployeeIds = append(out.EmployeeIds, e.Id)
		for _, app := range d.Applications {
			if q.Application != "" && app.Id != q.Application {
				continue
			}
			jobs := slices.DeleteFunc(d.AdmittedJobs(e, app), func(a *auth.Assignment) bool { return !selected[a.Id] })
			if len(jobs) == 0 {
				continue
			}
			apps[app.Id] = true
			for _, b := range bindings {
				ok, err := d.Matches(tx, b, e, app, jobs)
				if err != nil {
					return nil, err
				}
				if ok {
					roles[b.RoleId] = true
				}
			}
		}
	}
	for id := range apps {
		out.Applications = append(out.Applications, id)
	}
	for id := range roles {
		out.RoleIds = append(out.RoleIds, id)
	}
	sort.Strings(out.Applications)
	sort.Strings(out.RoleIds)
	if err := authing.ScopeImpact(tx, out, q.Application); err != nil {
		return nil, err
	}
	return out, nil
}

// A platform administrator cannot remove a personal deny binding or change
// the policies behind one of their own grants. Include dormant assignments:
// a change made while the grant is inactive would otherwise take effect later.
func protectOwnGrant(tx *gorm.DB, domain, kind, id string) error {
	p, err := authing.Current(tx.Statement.Context)
	if err != nil {
		return err
	}
	if p.User.Domain != domain {
		return nil
	}
	var grants []*auth.Binding
	query := tx.Where("domain=?", domain)
	switch kind {
	case "binding":
		query = query.Where("id=?", id)
	case "role":
		query = query.Where("role_id=?", id)
	case "policy":
		var roles []*auth.Role
		if err := tx.Where("domain=?", domain).Find(&roles).Error; err != nil {
			return err
		}
		var ids []string
		for _, role := range roles {
			if slices.Contains(role.PolicyIds, id) {
				ids = append(ids, role.Id)
			}
		}
		if len(ids) == 0 {
			return nil
		}
		query = query.Where("role_id IN ?", ids)
	default:
		return forbidden()
	}
	if err := query.Find(&grants).Error; err != nil {
		return err
	}
	var collective, groups []string
	for _, g := range grants {
		if g.SubjectType == "user" {
			if g.SubjectId == p.User.Id {
				return forbidden()
			}
			continue
		}
		if g.SubjectType == "group" {
			groups = append(groups, g.SubjectId)
		}
		if g.SubjectType == "employee" {
			var count int64
			if err := tx.Model(&auth.Employee{}).Where("domain=? AND user_id=? AND id=?", domain, p.User.Id, g.EmployeeId).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				return forbidden()
			}
		} else {
			collective = append(collective, g.Id)
		}
	}
	if len(groups) > 0 {
		var teams []*auth.Group
		if err := tx.Where("domain=? AND id IN ?", domain, groups).Find(&teams).Error; err != nil {
			return err
		}
		for _, team := range teams {
			if slices.Contains(team.UserIds, p.User.Id) {
				return forbidden()
			}
		}
	}
	if len(collective) > 0 {
		employees := tx.Model(&auth.Employee{}).Select("id").Where("domain=? AND user_id=?", domain, p.User.Id)
		var count int64
		if err := tx.Model(&authing.GrantMember{}).Where("binding_id IN ? AND employee_id IN (?)", collective, employees).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return forbidden()
		}
	}
	return nil
}
