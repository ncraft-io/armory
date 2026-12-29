package authing

import (
	"errors"
	"slices"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Directory is a request-local view. Writers serialize on the identity domain,
// including changes to separate rows that could together form a cycle or overlap.
type Directory struct {
	*auth.DirectorySnapshot
	Groups []*auth.Group
	Now    time.Time
}

func LoadDirectory(tx *gorm.DB, domain string, lock bool) (*Directory, error) {
	d := &Directory{DirectorySnapshot: &auth.DirectorySnapshot{}, Now: time.Now()}
	q := tx
	if lock {
		q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Where("id = ?", domain).Find(&d.Domains).Error; err != nil {
		return nil, err
	}
	if len(d.Domains) == 0 {
		return d, nil
	}
	for _, v := range []any{&d.Units, &d.Employees, &d.Assignments, &d.Positions, &d.Applications, &d.Admissions, &d.Delegations, &d.Attributes, &d.Groups} {
		if err := tx.Where("domain = ?", domain).Order("id").Find(v).Error; err != nil {
			return nil, err
		}
	}
	slices.SortStableFunc(d.Units, func(a, b *auth.OrgUnit) int {
		if a.SortOrder < b.SortOrder {
			return -1
		}
		if a.SortOrder > b.SortOrder {
			return 1
		}
		return 0
	})
	return d, nil
}

func FindID[T interface{ GetId() string }](items []T, id string) T {
	for _, item := range items {
		if item.GetId() == id {
			return item
		}
	}
	var empty T
	return empty
}
func (d *Directory) Managed() bool { return len(d.Domains) == 1 }
func (d *Directory) Enabled() bool { return d.Managed() && !d.Domains[0].Disabled }
func (d *Directory) App(id, env string) *auth.Application {
	a := FindID(d.Applications, id)
	if !d.Enabled() || a == nil || a.Disabled || a.Environment != env {
		return nil
	}
	return a
}
func (d *Directory) Company(id string) bool {
	u := FindID(d.Units, id)
	return u != nil && u.Kind == "company" && u.CompanyId == id && u.ParentId == "" && !u.Disabled
}

// Ancestors validates the whole chain even on an exact department match.
func (d *Directory) Ancestors(company, dept string) []string {
	if !d.Company(company) {
		return nil
	}
	path := []string{}
	for dept != company {
		u := FindID(d.Units, dept)
		if u == nil || u.Kind != "department" || u.Disabled || u.CompanyId != company || slices.Contains(path, dept) {
			return nil
		}
		path = append(path, dept)
		dept = u.ParentId
	}
	return append(path, company)
}
func ValidPeriod(start, end *core.Timestamp) bool {
	for _, ts := range []*core.Timestamp{start, end} {
		if ts == nil {
			continue
		}
		if ts.Nanoseconds < 0 || ts.Nanoseconds >= int32(time.Second) {
			return false
		}
		if year := ts.ToTime().Year(); year < 1 || year > 9999 {
			return false
		}
	}
	return start == nil || end == nil || start.ToTime().Before(end.ToTime())
}
func (d *Directory) Active(start, end *core.Timestamp) bool {
	return ValidPeriod(start, end) && (start == nil || !d.Now.Before(start.ToTime())) && (end == nil || d.Now.Before(end.ToTime()))
}
func (d *Directory) Jobs(e *auth.Employee) []*auth.Assignment {
	var jobs []*auth.Assignment
	if e == nil || e.LeftTime != nil || !d.Enabled() {
		return nil
	}
	for _, a := range d.Assignments {
		if a.EmployeeId != e.Id || a.CompanyId != e.CompanyId || !d.Active(a.StartTime, a.EndTime) {
			continue
		}
		p := FindID(d.Positions, a.PositionId)
		if p != nil && !p.Disabled && p.CompanyId == e.CompanyId && p.DepartmentId == a.DepartmentId && len(d.Ancestors(e.CompanyId, a.DepartmentId)) > 0 {
			jobs = append(jobs, a)
		}
	}
	return jobs
}
func (d *Directory) Member(group, user string) bool {
	return slices.Contains(FindID(d.Groups, group).GetUserIds(), user)
}

// AdmittedJobs keeps the exact qualifying assignment. An unrelated concurrent
// post must not satisfy a department rule for an assignment-specific grant.
func (d *Directory) AdmittedJobs(e *auth.Employee, app *auth.Application) []*auth.Assignment {
	if app == nil || app.Disabled {
		return nil
	}
	var result []*auth.Assignment
	for _, job := range d.Jobs(e) {
		for _, r := range d.Admissions {
			if r.Disabled || r.CompanyId != e.CompanyId || r.Application != app.Id || r.Environment != app.Environment || !d.Active(r.StartTime, r.EndTime) {
				continue
			}
			ok := false
			switch r.SubjectType {
			case "company":
				ok = r.SubjectId == e.CompanyId
			case "department":
				ok = slices.Contains(d.Ancestors(e.CompanyId, job.DepartmentId), r.SubjectId)
			case "group":
				ok = d.Member(r.SubjectId, e.UserId)
			case "user":
				ok = r.SubjectId == e.UserId
			}
			if ok {
				result = append(result, job)
				break
			}
		}
	}
	return result
}
func (d *Directory) Delegate(v *auth.Delegation, user, kind, company, app, env string) bool {
	if v == nil || v.Disabled || v.Kind != kind || v.CompanyId != company || v.Application != app || v.Environment != env || !d.Active(v.StartTime, v.EndTime) {
		return false
	}
	e := FindID(d.Employees, v.EmployeeId)
	if e == nil || e.UserId != user || e.CompanyId != company {
		return false
	}
	jobs := d.Jobs(e)
	switch kind {
	case "organization":
	case "application", "simulate":
		jobs = d.AdmittedJobs(e, d.App(app, env))
	case "audit_read", "audit_export", "audit_purge", "risk":
		if app != "" && d.App(app, env) == nil {
			return false
		}
	default:
		return false
	}
	return slices.ContainsFunc(jobs, func(a *auth.Assignment) bool { return d.InDepartment(v, a.DepartmentId) })
}

// GrantMember pins a group grant to an employment generation. Removing a user
// from the group takes effect immediately. Rehiring requires a fresh grant.
type GrantMember struct {
	BindingID  string `gorm:"primaryKey;size:191"`
	EmployeeID string `gorm:"primaryKey;size:191"`
}

func (GrantMember) TableName() string { return "auth_grant_members" }
func (d *Directory) Matches(tx *gorm.DB, b *auth.Binding, e *auth.Employee, app *auth.Application, jobs []*auth.Assignment) (bool, error) {
	if !d.matchesScope(b, e, app, jobs) {
		return false, nil
	}
	if b.SubjectType == "user" || b.SubjectType == "employee" {
		return true, nil
	}
	var n int64
	err := tx.Model(&GrantMember{}).Where("binding_id = ? AND employee_id = ?", b.Id, e.Id).Count(&n).Error
	return n == 1, err
}

// Collective grants require current membership and the pinned employment
// in auth_grant_members. Do not silently include a rehire or a new group member.
func (d *Directory) matchesScope(b *auth.Binding, e *auth.Employee, app *auth.Application, jobs []*auth.Assignment) bool {
	if len(jobs) == 0 || e.CompanyId != b.CompanyId || app.Id != b.Application || app.Environment != b.Environment || !d.Active(b.StartTime, b.EndTime) || !slices.Contains(b.RoleCeiling, b.RoleId) {
		return false
	}
	if b.AssignmentId != "" {
		only := FindID(jobs, b.AssignmentId)
		if only == nil {
			return false
		}
		jobs = []*auth.Assignment{only}
	}
	if b.DelegationId != "" {
		v := FindID(d.Delegations, b.DelegationId)
		owner := FindID(d.Employees, v.GetEmployeeId())
		if owner == nil || owner.UserId == e.UserId || !d.Delegate(v, owner.UserId, "application", e.CompanyId, app.Id, app.Environment) || !slices.Contains(v.RoleIds, b.RoleId) {
			return false
		}
		if v.DepartmentId != "" && slices.ContainsFunc(jobs, func(a *auth.Assignment) bool { return !d.InDepartment(v, a.DepartmentId) }) {
			return false
		}
	}
	switch b.SubjectType {
	case "employee":
		return b.SubjectId == e.Id && b.EmployeeId == e.Id
	case "company":
		return b.SubjectId == e.CompanyId
	case "position":
		return slices.ContainsFunc(jobs, func(a *auth.Assignment) bool { return a.PositionId == b.SubjectId })
	case "department":
		return slices.ContainsFunc(jobs, func(a *auth.Assignment) bool {
			return a.DepartmentId == b.SubjectId || b.IncludeDescendants && slices.Contains(d.Ancestors(e.CompanyId, a.DepartmentId), b.SubjectId)
		})
	case "user":
		return b.SubjectId == e.UserId && b.EmployeeId == e.Id
	case "group":
		return d.Member(b.SubjectId, e.UserId)
	}
	return false
}

func (d *Directory) Resolve(u *auth.User, scope Scope) (*auth.Employee, *auth.Application, []*auth.Assignment) {
	e := FindID(d.Employees, scope.EmployeeID)
	app := d.App(scope.Application, scope.Environment)
	if e == nil || app == nil || e.UserId != u.Id || e.CompanyId != scope.CompanyID || app.Audience != scope.Audience || app.Service != scope.Service {
		return nil, nil, nil
	}
	return e, app, d.AdmittedJobs(e, app)
}

func CheckDomain(tx *gorm.DB, domain string) (bool, error) {
	var row auth.IdentityDomain
	err := tx.Select("id", "disabled").Where("id = ?", domain).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return true, nil
	}
	return !row.Disabled, err
}
