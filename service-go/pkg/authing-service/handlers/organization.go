package handlers

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
)

func (s *authingServer) ManagedDirectory(ctx context.Context, in *pb.ManagedDirectoryRequest) (*auth.DirectorySnapshot, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if p.Session.Application != "" || p.Session.Purpose != "access" || in.GetInput().GetAt() != nil || in.GetInput().GetDomain() != "" && in.GetInput().Domain != p.User.Domain {
		return nil, forbidden()
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	d, err := authing.LoadDirectory(m.DB.WithContext(ctx), p.User.Domain, false)
	if err != nil {
		return nil, authing.DBError(err)
	}
	out := &auth.DirectorySnapshot{Domains: d.Domains}
	employees, units, positions, apps, jobs := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}
	for _, v := range d.Delegations {
		if !d.Delegate(v, p.User.Id, v.Kind, v.CompanyId, v.Application, v.Environment) {
			continue
		}
		out.Delegations = append(out.Delegations, v)
		if !slices.Contains([]string{"organization", "application", "simulate"}, v.Kind) {
			continue
		}
		app := d.App(v.Application, v.Environment)
		if app != nil {
			apps[app.Id] = true
		}
		units[v.CompanyId] = true
		if v.Kind == "organization" {
			for _, u := range d.Units {
				if u.CompanyId == v.CompanyId && d.InDepartment(v, u.Id) {
					units[u.Id] = true
				}
			}
			for _, position := range d.Positions {
				if position.CompanyId == v.CompanyId && d.InDepartment(v, position.DepartmentId) {
					positions[position.Id] = true
				}
			}
		}
		for _, e := range d.Employees {
			if e.CompanyId != v.CompanyId || e.LeftTime != nil {
				continue
			}
			active := d.Jobs(e)
			if app != nil {
				active = d.AdmittedJobs(e, app)
			}
			if v.Kind == "organization" && v.DepartmentId == "" {
				employees[e.Id] = true
			}
			for _, a := range active {
				if !d.InDepartment(v, a.DepartmentId) {
					continue
				}
				employees[e.Id] = true
				units[a.DepartmentId] = true
				positions[a.PositionId] = true
				jobs[a.Id] = true
			}
		}
	}
	if len(out.Delegations) == 0 {
		return nil, forbidden()
	}
	for _, u := range d.Units {
		if units[u.Id] {
			out.Units = append(out.Units, u)
		}
	}
	for _, p := range d.Positions {
		if positions[p.Id] {
			out.Positions = append(out.Positions, p)
		}
	}
	for _, a := range d.Applications {
		if apps[a.Id] {
			out.Applications = append(out.Applications, a)
		}
	}
	for _, e := range d.Employees {
		if employees[e.Id] {
			out.Employees = append(out.Employees, e)
		}
	}
	for _, a := range d.Assignments {
		if jobs[a.Id] {
			out.Assignments = append(out.Assignments, a)
		}
	}
	return out, nil
}

func (s *authingServer) DirectoryHistory(ctx context.Context, in *pb.DirectoryHistoryRequest) (*auth.DirectorySnapshot, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	return authing.DirectoryAt(tx, in.GetInput().GetDomain(), in.GetInput().GetAt())
}

func (s *authingServer) PreviewDirectoryChange(ctx context.Context, in *pb.PreviewDirectoryChangeRequest) (*auth.DirectoryChangeResult, error) {
	return s.directoryChange(ctx, in.GetInput(), false)
}
func (s *authingServer) ApplyDirectoryChange(ctx context.Context, in *pb.ApplyDirectoryChangeRequest) (*auth.DirectoryChangeResult, error) {
	return s.directoryChange(ctx, in.GetInput(), true)
}

func (s *authingServer) directoryChange(ctx context.Context, req *auth.DirectoryChange, apply bool) (*auth.DirectoryChangeResult, error) {
	actor, err := authing.RequireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil || req.Domain == "" || req.CompanyId == "" || req.TargetId == "" || len(req.Reason) > 512 || apply && strings.TrimSpace(req.Reason) == "" {
		return nil, bad("invalid organization change")
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	out := &auth.DirectoryChangeResult{}
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, req.Domain, true)
		if err != nil {
			return err
		}
		if !d.Enabled() || !d.Company(req.CompanyId) {
			return forbidden()
		}
		selector := &auth.DirectoryScope{Domain: req.Domain, CompanyId: req.CompanyId}
		var old *auth.Assignment
		var target *auth.Position
		switch req.Kind {
		case "transfer":
			old = authing.FindID(d.Assignments, req.AssignmentId)
			target = authing.FindID(d.Positions, req.TargetId)
			if old == nil || target == nil || target.Disabled || old.CompanyId != req.CompanyId || target.Id == old.PositionId || len(d.Ancestors(target.CompanyId, target.DepartmentId)) < 2 || authing.FindID(d.Jobs(authing.FindID(d.Employees, old.EmployeeId)), old.Id) == nil {
				return bad("active origin assignment and target position required")
			}
			if target.CompanyId != req.CompanyId {
				source := authing.FindID(d.Employees, old.EmployeeId)
				if slices.ContainsFunc(d.Employees, func(e *auth.Employee) bool {
					return e.UserId == source.UserId && e.CompanyId == target.CompanyId && e.LeftTime == nil
				}) {
					return bad("target employment already exists")
				}
			}
			for _, other := range d.Assignments {
				if other.EmployeeId == old.EmployeeId && other.PositionId == target.Id && (other.EndTime == nil || other.EndTime.ToTime().After(d.Now)) && (old.EndTime == nil || other.StartTime.ToTime().Before(old.EndTime.ToTime())) {
					return bad("duplicate assignment")
				}
			}
			selector.EmployeeId = old.EmployeeId
		case "merge":
			chain := d.Ancestors(req.CompanyId, req.TargetId)
			if len(chain) < 2 || len(d.Ancestors(req.CompanyId, req.DepartmentId)) < 2 || slices.Contains(chain, req.DepartmentId) {
				return bad("invalid department merge")
			}
			selector.DepartmentId = req.DepartmentId
		case "reorder":
			u := authing.FindID(d.Units, req.TargetId)
			if u == nil || u.CompanyId != req.CompanyId || u.Disabled {
				return forbidden()
			}
			selector.DepartmentId = u.Id
		default:
			return bad("unknown directory operation")
		}
		impact, err := scopePreview(tx, selector)
		if err != nil {
			return err
		}
		out.Impact = impact
		// Recompute the preview under the domain lock. Any employee, grant,
		// pending item or connection change requires another confirmation.
		var bindings []*auth.Binding
		if err = tx.Where("domain=? AND company_id=?", req.Domain, req.CompanyId).Order("id").Find(&bindings).Error; err != nil {
			return err
		}
		raw, err := jsoniter.Marshal([]any{actor.Id, req.Kind, req.Domain, req.CompanyId, req.DepartmentId, req.TargetId, req.AssignmentId, req.SortOrder, d.DirectorySnapshot, bindings, impact})
		if err != nil {
			return err
		}
		out.Version = fmt.Sprintf("%x", sha256.Sum256(raw))
		if !apply {
			return nil
		}
		if req.Version != out.Version {
			return core.NewAlreadyExistsError("directory preview changed")
		}
		out.ChangeId = rand.Text()
		crossCompany := target != nil && target.CompanyId != req.CompanyId
		if req.Kind != "reorder" && !crossCompany {
			for _, id := range impact.EmployeeIds {
				e := authing.FindID(d.Employees, id)
				if e == nil {
					return forbidden()
				}
				if err := authing.ResetEmploymentScope(tx, e, out.ChangeId); err != nil {
					return err
				}
			}
		}
		switch req.Kind {
		case "reorder":
			err = tx.Model(&auth.OrgUnit{}).Where("id=? AND domain=?", req.TargetId, req.Domain).Update("sort_order", req.SortOrder).Error
		case "merge":
			err = mergeDepartment(tx, d, req)
		case "transfer":
			// The old employment interval remains in history. No assignment ID
			// or qualification follows the employee to the new position.
			next := proto.Clone(old).(*auth.Assignment)
			next.StartTime = core.FromTime(d.Now)
			next.Id = out.ChangeId
			next.PositionId = target.Id
			next.DepartmentId = target.DepartmentId
			next.Duties = ""
			if crossCompany {
				source := authing.FindID(d.Employees, old.EmployeeId)
				if err := authing.CloseEmployment(tx, source, out.ChangeId); err != nil {
					return err
				}
				employee := &auth.Employee{Id: rand.Text(), Domain: req.Domain, CompanyId: target.CompanyId, UserId: source.UserId}
				if err := tx.Create(employee).Error; err != nil {
					return err
				}
				next.EmployeeId, next.CompanyId, next.StartTime = employee.Id, employee.CompanyId, source.LeftTime
				if err := authing.RecordScopedChange(tx, "transfer_in", out.ChangeId, authing.Scope{CompanyID: employee.CompanyId, EmployeeID: employee.Id}); err != nil {
					return err
				}
			} else if err := tx.Model(old).UpdateColumn("end_time", next.StartTime).Error; err != nil {
				return err
			}
			err = tx.Create(next).Error
		}
		if err != nil {
			return err
		}
		if err := authing.SnapshotDirectory(tx, req.Domain, req.Kind, req.TargetId, req.Reason, out.ChangeId); err != nil {
			return err
		}
		return authing.RecordScopedChange(tx, "apply_directory_change", out.ChangeId, authing.Scope{CompanyID: req.CompanyId})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func mergeDepartment(tx *gorm.DB, d *authing.Directory, in *auth.DirectoryChange) error {
	move := func(model any, column string) error {
		return tx.Model(model).Where("domain=? AND company_id=? AND "+column+"=?", in.Domain, in.CompanyId, in.DepartmentId).Update(column, in.TargetId).Error
	}
	if err := move(&auth.OrgUnit{}, "parent_id"); err != nil {
		return err
	}
	if err := move(&auth.Position{}, "department_id"); err != nil {
		return err
	}
	for _, a := range d.Assignments {
		if a.DepartmentId != in.DepartmentId || a.EndTime != nil && !a.EndTime.ToTime().After(d.Now) {
			continue
		}
		if err := tx.Model(a).Update("department_id", in.TargetId).Error; err != nil {
			return err
		}
	}
	// The retired department's grants and admission rules are never copied
	// to the target, and an unrelated company cannot be selected.
	if err := tx.Model(&auth.Delegation{}).Where("domain=? AND department_id=?", in.Domain, in.DepartmentId).Update("disabled", true).Error; err != nil {
		return err
	}
	if err := tx.Model(&auth.Admission{}).Where("domain=? AND subject_type=? AND subject_id=?", in.Domain, "department", in.DepartmentId).Update("disabled", true).Error; err != nil {
		return err
	}
	return tx.Model(&auth.OrgUnit{}).Where("domain=? AND id=?", in.Domain, in.DepartmentId).Update("disabled", true).Error
}
