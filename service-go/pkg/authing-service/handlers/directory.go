package handlers

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"google.golang.org/protobuf/proto"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func bad(msg string) error { return core.NewInvalidArgumentError("%s", msg) }
func forbidden() error     { return core.NewPermissionDeniedError("outside management scope") }

type record interface {
	proto.Message
	GetId() string
}

func saveRecord[T record](s *authingServer, ctx context.Context, op string, input T) (T, error) {
	var empty T
	p, err := authing.Current(ctx)
	if err != nil {
		return empty, err
	}
	if p.Session.Application != "" || p.Session.Purpose != "access" {
		return empty, forbidden()
	}
	if !catalogID.MatchString(input.GetId()) {
		return empty, bad("valid stable id required")
	}
	m, err := s.security()
	if err != nil {
		return empty, err
	}
	v := proto.Clone(input).(T)
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		var scope authing.Scope
		if obj, ok := any(v).(interface{ GetCompanyId() string }); ok {
			scope.CompanyID = obj.GetCompanyId()
		}
		if obj, ok := any(v).(interface {
			GetApplication() string
			GetEnvironment() string
		}); ok {
			scope.Application, scope.Environment = obj.GetApplication(), obj.GetEnvironment()
		}
		if obj, ok := any(v).(interface{ GetEmployeeId() string }); ok {
			scope.EmployeeID = obj.GetEmployeeId()
		}
		if _, ok := any(v).(*auth.Employee); ok {
			scope.EmployeeID = v.GetId()
		}
		if u, ok := any(v).(*auth.OrgUnit); ok && u.Kind == "company" {
			scope.CompanyID = u.Id
		}
		if err := authing.RecordScopedChange(tx, op, v.GetId(), scope); err != nil {
			return err
		}
		domain := v.GetId()
		if obj, ok := any(v).(interface{ GetDomain() string }); ok {
			domain = obj.GetDomain()
		}
		if !p.User.IsAdmin && p.User.Domain != domain {
			return forbidden()
		}
		d, err := authing.LoadDirectory(tx, domain, true)
		if err != nil {
			return err
		}
		if err := validateRecord(tx, d, p.User, v); err != nil {
			return err
		}
		// A same-ID record in a different domain is never an update.
		q := tx.Model(v).Where("id = ?", v.GetId())
		var n int64
		if err := q.Count(&n).Error; err != nil {
			return err
		}
		if n == 0 {
			if err := tx.Create(v).Error; err != nil {
				return err
			}
			return authing.SnapshotDirectory(tx, domain, op, v.GetId(), "", "")
		}
		update := tx.Model(v).Where("id = ?", v.GetId())
		if _, ok := any(v).(*auth.IdentityDomain); !ok {
			update = update.Where("domain = ?", domain)
		}
		result := update.Select("*").Omit("id").Updates(v)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			var count int64
			if err := update.Count(&count).Error; err != nil {
				return err
			}
			if count == 0 {
				return forbidden()
			}
		}
		return authing.SnapshotDirectory(tx, domain, op, v.GetId(), "", "")
	})
	if err != nil {
		return empty, err
	}
	return v, nil
}
func canManageOrg(d *authing.Directory, actor *auth.User, company, user string) bool {
	return canManageDepartment(d, actor, company, user, "")
}
func canManageDepartment(d *authing.Directory, actor *auth.User, company, user, department string) bool {
	if actor.IsAdmin {
		return true
	}
	if !d.Enabled() || actor.Id == user || actor.Domain != d.Domains[0].Id {
		return false
	}
	for _, v := range d.Delegations {
		if d.Delegate(v, actor.Id, "organization", company, "", "") && d.InDepartment(v, department) {
			if v.DepartmentId != "" && user != "" {
				// A department administrator may only maintain an employee
				// who already works in the delegated unit.
				if !slices.ContainsFunc(d.Employees, func(e *auth.Employee) bool {
					return e.UserId == user && e.CompanyId == company && slices.ContainsFunc(d.Jobs(e), func(a *auth.Assignment) bool { return d.InDepartment(v, a.DepartmentId) })
				}) {
					continue
				}
			}
			return true
		}
	}
	return false
}
func validateRecord(tx *gorm.DB, d *authing.Directory, actor *auth.User, obj record) error {
	if v, ok := obj.(*auth.IdentityDomain); ok {
		if !actor.IsAdmin {
			return forbidden()
		}
		if strings.TrimSpace(v.Name) == "" || len(v.Id) > 128 {
			return bad("domain name and id required")
		}
		if v.Disabled {
			if v.Id == actor.Domain {
				return bad("cannot disable current administrator domain")
			}
			if err := authing.RevokeDeploymentAgents(tx, v.Id, ""); err != nil {
				return err
			}
			return tx.Where("user_id IN (?)", tx.Model(&auth.User{}).Select("id").Where("domain = ?", v.Id)).Delete(&authing.Session{}).Error
		}
		return nil
	}
	if !d.Enabled() {
		return bad("enabled domain required")
	}
	if !actor.IsAdmin {
		switch v := obj.(type) {
		case *auth.OrgUnit, *auth.Position:
			// An operator cannot alter eligibility by moving their own
			// department or enabling a dormant position they hold.
			for _, a := range d.Assignments {
				e := authing.FindID(d.Employees, a.EmployeeId)
				if e == nil || e.UserId != actor.Id || e.LeftTime != nil {
					continue
				}
				if _, position := v.(*auth.Position); position {
					if a.PositionId == v.GetId() {
						return forbidden()
					}
					continue
				}
				parent := a.DepartmentId
				for depth := 0; parent != "" && depth <= len(d.Units); depth++ {
					if parent == v.GetId() {
						return forbidden()
					}
					parent = authing.FindID(d.Units, parent).GetParentId()
				}
			}
		case *auth.Employee, *auth.Assignment:
		default:
			return forbidden()
		}
	}
	switch v := obj.(type) {
	case *auth.OrgUnit:
		if strings.TrimSpace(v.Name) == "" {
			return bad("name required")
		}
		if v.Kind == "company" {
			if !actor.IsAdmin {
				return forbidden()
			}
			if v.ParentId != "" || v.CompanyId != "" && v.CompanyId != v.Id {
				return bad("company must be root")
			}
			v.CompanyId = v.Id
		} else if v.Kind == "department" {
			if !canManageOrg(d, actor, v.CompanyId, "") {
				return forbidden()
			}
			chain := d.Ancestors(v.CompanyId, v.ParentId)
			if len(chain) == 0 || slices.Contains(chain, v.Id) {
				return bad("invalid parent, cycle or company boundary")
			}
		} else {
			return bad("unsupported unit kind")
		}
		if old := authing.FindID(d.Units, v.Id); old != nil && (old.CompanyId != v.CompanyId || old.Kind != v.Kind) {
			return bad("unit company and kind are immutable")
		}
	case *auth.Employee:
		if !canManageOrg(d, actor, v.CompanyId, v.UserId) {
			return forbidden()
		}
		if !d.Company(v.CompanyId) || v.LeftTime != nil {
			return bad("company required, exit time is server managed")
		}
		if err := domainReference(tx, &auth.User{}, v.UserId, v.Domain); err != nil {
			return err
		}
		if old := authing.FindID(d.Employees, v.Id); old != nil && (old.UserId != v.UserId || old.CompanyId != v.CompanyId || old.LeftTime != nil) {
			return bad("employment cannot be reassigned or reopened")
		}
		v.ExternalCode = strings.TrimSpace(v.ExternalCode)
		for _, e := range d.Employees {
			if e.Id != v.Id && e.LeftTime == nil && e.CompanyId == v.CompanyId && (e.UserId == v.UserId || v.ExternalCode != "" && strings.EqualFold(v.ExternalCode, e.ExternalCode)) {
				return bad("duplicate active employment or external code")
			}
		}
	case *auth.Position:
		if !canManageDepartment(d, actor, v.CompanyId, "", v.DepartmentId) {
			return forbidden()
		}
		if strings.TrimSpace(v.Name) == "" || len(d.Ancestors(v.CompanyId, v.DepartmentId)) < 2 {
			return bad("active department and position name required")
		}
		if old := authing.FindID(d.Positions, v.Id); old != nil && (old.CompanyId != v.CompanyId || old.DepartmentId != v.DepartmentId) {
			return bad("position department is immutable")
		}
	case *auth.Assignment:
		e := authing.FindID(d.Employees, v.EmployeeId)
		pos := authing.FindID(d.Positions, v.PositionId)
		if !canManageDepartment(d, actor, v.CompanyId, e.GetUserId(), v.DepartmentId) {
			return forbidden()
		}
		if e == nil || e.CompanyId != v.CompanyId || e.LeftTime != nil || pos == nil || pos.Disabled || pos.CompanyId != v.CompanyId || pos.DepartmentId != v.DepartmentId || len(d.Ancestors(v.CompanyId, v.DepartmentId)) < 2 {
			return bad("invalid employee, department or position")
		}
		if v.StartTime == nil || !authing.ValidPeriod(v.StartTime, v.EndTime) {
			return bad("invalid assignment interval")
		}
		for _, a := range d.Assignments {
			if a.Id == v.Id {
				if a.EmployeeId != v.EmployeeId || a.PositionId != v.PositionId || a.CompanyId != v.CompanyId || a.DepartmentId != v.DepartmentId {
					return bad("end the old assignment before transfer")
				}
				continue
			}
			if a.EmployeeId != v.EmployeeId || !(a.IsPrimary && v.IsPrimary || a.PositionId == v.PositionId) {
				continue
			}
			if (a.EndTime == nil || v.StartTime.ToTime().Before(a.EndTime.ToTime())) && (v.EndTime == nil || a.StartTime == nil || a.StartTime.ToTime().Before(v.EndTime.ToTime())) {
				return bad("overlapping primary or duplicate assignment")
			}
		}
	case *auth.Application:
		if !catalogID.MatchString(v.Environment) || !catalogID.MatchString(v.Audience) || !catalogID.MatchString(v.Service) || strings.TrimSpace(v.Name) == "" {
			return bad("application deployment fields required")
		}
		if err := domainReference(tx, &auth.User{}, v.OwnerId, v.Domain); err != nil {
			return err
		}
		if old := authing.FindID(d.Applications, v.Id); old != nil && (old.Environment != v.Environment || old.Audience != v.Audience || old.Service != v.Service) {
			return bad("register a new deployment to change the credential target")
		}
		if v.Disabled {
			if err := authing.RevokeDeploymentAgents(tx, v.Domain, v.Id); err != nil {
				return err
			}
			return tx.Where("application = ?", v.Id).Delete(&authing.Session{}).Error
		}
	case *auth.Admission:
		if d.App(v.Application, v.Environment) == nil || !d.Company(v.CompanyId) || !authing.ValidPeriod(v.StartTime, v.EndTime) {
			return bad("invalid admission scope")
		}
		switch v.SubjectType {
		case "company":
			if v.SubjectId != v.CompanyId {
				return bad("company mismatch")
			}
		case "department":
			if len(d.Ancestors(v.CompanyId, v.SubjectId)) < 2 {
				return bad("invalid department")
			}
		case "user":
			if err := domainReference(tx, &auth.User{}, v.SubjectId, v.Domain); err != nil {
				return err
			}
			if !slices.ContainsFunc(d.Employees, func(e *auth.Employee) bool {
				return e.UserId == v.SubjectId && e.CompanyId == v.CompanyId && e.LeftTime == nil
			}) {
				return bad("employment required")
			}
		case "group":
			return domainReference(tx, &auth.Group{}, v.SubjectId, v.Domain)
		default:
			return bad("unsupported admission subject")
		}
	case *auth.Delegation:
		if !actor.IsAdmin || v.IncludeDescendants && v.DepartmentId == "" {
			return forbidden()
		}
		if v.DepartmentId != "" && (v.Kind != "organization" && v.Kind != "application" || !v.Disabled && len(d.Ancestors(v.CompanyId, v.DepartmentId)) < 2) {
			return forbidden()
		}
		e := authing.FindID(d.Employees, v.EmployeeId)
		if e == nil || e.CompanyId != v.CompanyId || e.UserId == actor.Id {
			return forbidden()
		}
		if !authing.ValidPeriod(v.StartTime, v.EndTime) || len(d.Jobs(e)) == 0 && !v.Disabled {
			return bad("active employee and valid period required")
		}
		if old := authing.FindID(d.Delegations, v.Id); old != nil && (old.EmployeeId != v.EmployeeId || old.Kind != v.Kind || old.Application != v.Application || old.Environment != v.Environment || old.DepartmentId != v.DepartmentId || old.IncludeDescendants != v.IncludeDescendants) {
			return bad("delegation scope is immutable")
		}
		if !v.Disabled && !d.Delegate(v, e.UserId, v.Kind, v.CompanyId, v.Application, v.Environment) && (v.StartTime == nil || !v.StartTime.ToTime().After(d.Now)) {
			return forbidden()
		}
		switch v.Kind {
		case "audit_read", "audit_export", "audit_purge", "risk", "simulate":
			if len(v.RoleIds) != 0 || v.Kind == "simulate" && v.Application == "" || v.Application == "" && v.Environment != "" || v.Application != "" && !v.Disabled && d.App(v.Application, v.Environment) == nil {
				return forbidden()
			}
		case "organization":
			if v.Application != "" || v.Environment != "" || len(v.RoleIds) > 0 {
				return forbidden()
			}
		case "application":
			if !v.Disabled && len(d.AdmittedJobs(e, d.App(v.Application, v.Environment))) == 0 || len(v.RoleIds) == 0 || len(v.RoleIds) > 256 {
				return forbidden()
			}
			for _, id := range v.RoleIds {
				if err := domainReference(tx, &auth.Role{}, id, v.Domain); err != nil {
					return err
				}
			}
		default:
			return forbidden()
		}
	case *auth.AttributeDefinition:
		if d.App(v.Application, v.Environment) == nil || !catalogID.MatchString(v.FieldKey) || !catalogID.MatchString(v.ObjectType) || strings.TrimSpace(v.Authority) == "" || v.Revision < 1 || !slices.Contains([]string{"string", "integer", "number", "boolean", "timestamp", "enum"}, v.ValueType) || v.Missing != "deny" || v.ValueType == "enum" && len(v.AllowedValues) == 0 {
			return bad("invalid controlled attribute")
		}
		for _, old := range d.Attributes {
			same := old.Application == v.Application && old.ObjectType == v.ObjectType && old.FieldKey == v.FieldKey
			if old.Id == v.Id && (!same || old.ValueType != v.ValueType || old.Multi != v.Multi || old.Revision >= v.Revision) || old.Id != v.Id && same {
				return bad("attribute must retain meaning and advance revision")
			}
		}
	default:
		return forbidden()
	}
	return nil
}

func (s *authingServer) SaveIdentityDomain(ctx context.Context, in *pb.SaveIdentityDomainRequest) (*auth.IdentityDomain, error) {
	return saveRecord(s, ctx, "save_identity_domain", in.GetInput())
}

func (s *authingServer) SaveOrgUnit(ctx context.Context, in *pb.SaveOrgUnitRequest) (*auth.OrgUnit, error) {
	return saveRecord(s, ctx, "save_org_unit", in.GetInput())
}

func (s *authingServer) SaveEmployee(ctx context.Context, in *pb.SaveEmployeeRequest) (*auth.Employee, error) {
	return saveRecord(s, ctx, "save_employee", in.GetInput())
}

func (s *authingServer) SavePosition(ctx context.Context, in *pb.SavePositionRequest) (*auth.Position, error) {
	return saveRecord(s, ctx, "save_position", in.GetInput())
}

func (s *authingServer) SaveAssignment(ctx context.Context, in *pb.SaveAssignmentRequest) (*auth.Assignment, error) {
	return saveRecord(s, ctx, "save_assignment", in.GetInput())
}

func (s *authingServer) SaveApplication(ctx context.Context, in *pb.SaveApplicationRequest) (*auth.Application, error) {
	return saveRecord(s, ctx, "save_application", in.GetInput())
}

func (s *authingServer) SaveAdmission(ctx context.Context, in *pb.SaveAdmissionRequest) (*auth.Admission, error) {
	return saveRecord(s, ctx, "save_admission", in.GetInput())
}

func (s *authingServer) SaveDelegation(ctx context.Context, in *pb.SaveDelegationRequest) (*auth.Delegation, error) {
	return saveRecord(s, ctx, "save_delegation", in.GetInput())
}

func (s *authingServer) SaveAttributeDefinition(ctx context.Context, in *pb.SaveAttributeDefinitionRequest) (*auth.AttributeDefinition, error) {
	return saveRecord(s, ctx, "save_attribute_definition", in.GetInput())
}

func (s *authingServer) GetDirectory(ctx context.Context, in *pb.GetDirectoryRequest) (*auth.DirectorySnapshot, error) {
	tx, err := s.adminDB(ctx)
	if err != nil {
		return nil, err
	}
	d, err := authing.LoadDirectory(tx, in.GetDomain(), false)
	if err != nil {
		return nil, err
	}
	return d.DirectorySnapshot, nil
}
func (s *authingServer) GetMyDirectory(ctx context.Context, in *pb.GetMyDirectoryRequest) (*auth.DirectorySnapshot, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	d, err := authing.LoadDirectory(m.DB.WithContext(ctx), p.User.Domain, false)
	if err != nil {
		return nil, err
	}
	out := &auth.DirectorySnapshot{Domains: d.Domains}
	for _, v := range d.Delegations {
		if d.Delegate(v, p.User.Id, v.Kind, v.CompanyId, v.Application, v.Environment) {
			out.Delegations = append(out.Delegations, v)
		}
	}
	for _, e := range d.Employees {
		if e.UserId != p.User.Id || e.LeftTime != nil {
			continue
		}
		out.Employees = append(out.Employees, e)
		for _, job := range d.Jobs(e) {
			out.Assignments = append(out.Assignments, job)
			if authing.FindID(out.Positions, job.PositionId) == nil {
				out.Positions = append(out.Positions, authing.FindID(d.Positions, job.PositionId))
			}
			for _, id := range d.Ancestors(e.CompanyId, job.DepartmentId) {
				if authing.FindID(out.Units, id) == nil {
					out.Units = append(out.Units, authing.FindID(d.Units, id))
				}
			}
		}
		for _, app := range d.Applications {
			if len(d.AdmittedJobs(e, app)) == 0 {
				continue
			}
			if authing.FindID(out.Applications, app.Id) == nil {
				out.Applications = append(out.Applications, app)
			}
			out.Admissions = append(out.Admissions, &auth.Admission{CompanyId: e.CompanyId, Application: app.Id, Environment: app.Environment, SubjectType: "user", SubjectId: e.UserId})
		}
	}
	return out, nil
}
func (s *authingServer) LeaveCompany(ctx context.Context, in *pb.LeaveCompanyRequest) (*auth.Employee, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	id := in.GetInput().GetEmployeeId()
	var e *auth.Employee
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		var row auth.Employee
		if err := tx.First(&row, "id = ?", id).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			return forbidden()
		} else if err != nil {
			return err
		}
		d, err := authing.LoadDirectory(tx, row.Domain, true)
		if err != nil {
			return err
		}
		e = authing.FindID(d.Employees, id)
		if e == nil || !canManageOrg(d, p.User, e.CompanyId, e.UserId) {
			return forbidden()
		}
		if e.LeftTime != nil {
			return nil
		}
		if err := authing.EndEmployment(tx, e); err != nil {
			return err
		}
		return authing.RecordScopedChange(tx, "leave_company", id, authing.Scope{CompanyID: e.CompanyId, EmployeeID: e.Id})
	})
	if err != nil {
		return nil, err
	}
	return e, nil
}
func (s *authingServer) EnterApplication(ctx context.Context, in *pb.EnterApplicationRequest) (*auth.LogonUser, error) {
	p, err := authing.Current(ctx)
	if err != nil {
		return nil, err
	}
	if p.Session.Purpose != "access" || p.Session.Application != "" {
		return nil, forbidden()
	}
	m, err := s.security()
	if err != nil {
		return nil, err
	}
	v := in.GetInput()
	var result *auth.LogonUser
	err = authing.Mutate(m.DB.WithContext(ctx), "enter_application", v.GetApplication(), func(tx *gorm.DB) error {
		d, err := authing.LoadDirectory(tx, p.User.Domain, true)
		if err != nil {
			return err
		}
		app := d.App(v.GetApplication(), v.GetEnvironment())
		e := authing.FindID(d.Employees, v.GetEmployeeId())
		if app == nil || e == nil || e.UserId != p.User.Id {
			return forbidden()
		}
		u, err := loadUser(tx, p.User.Id, true)
		if err != nil {
			return err
		}
		if u.SessionVersion != p.Session.Version {
			return forbidden()
		}
		var current authing.Session
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND user_id = ? AND expires_at > ?", p.Session.ID, u.Id, time.Now()).First(&current).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return forbidden()
			}
			return err
		}
		result, err = m.IssueSession(tx, u, "access", authing.Scope{CompanyID: e.CompanyId, EmployeeID: e.Id, Application: app.Id, Environment: app.Environment, Audience: app.Audience, Service: app.Service}, p.Session.Proof, "")
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
