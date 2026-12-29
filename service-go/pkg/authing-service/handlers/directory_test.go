package handlers_test

import (
	"context"
	"testing"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

type enterprise struct {
	svc.Endpoints
	m                 *authing.Manager
	admin, alice, bob context.Context
}

func directoryFixture(t *testing.T) *enterprise {
	t.Helper()
	m, e, admin, user := fixture(t)
	ac := testauth.Context(admin)
	bob := testauth.User(t, m, "bob", "d1", false, true)
	f := &enterprise{e, m, ac, testauth.Context(user), testauth.Context(testauth.Token(t, m, bob, "access"))}
	_, err := e.SaveIdentityDomain(ac, &pb.SaveIdentityDomainRequest{Input: &auth.IdentityDomain{Id: "d1", Name: "Engineering", AllowEmail: true}})
	check(t, err)
	_, err = e.SaveApplication(ac, &pb.SaveApplicationRequest{Input: &auth.Application{Id: "docs", Name: "Files", Domain: "d1", OwnerId: "admin", Environment: "prod", Service: "armory.file.v1.File", Audience: "files"}})
	check(t, err)
	_, err = e.CreateResource(ac, &pb.CreateResourceRequest{Resource: &auth.Resource{Id: "system:files", Kind: "system", Domain: "d1", Application: "docs", Environment: "prod", Actions: []string{"read"}}})
	check(t, err)
	_, err = e.CreatePolicy(ac, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "read", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: "system:files", Action: "read"}}}})
	check(t, err)
	_, err = e.CreateRole(ac, &pb.CreateRoleRequest{Role: &auth.Role{Id: "reader", Domain: "d1", PolicyIds: []string{"read"}}})
	check(t, err)
	for _, co := range []string{"A", "B"} {
		_, err = e.SaveOrgUnit(ac, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: co, Domain: "d1", Kind: "company", Name: co}})
		check(t, err)
		for _, u := range []*auth.OrgUnit{{Id: co + "1", ParentId: co}, {Id: co + "2", ParentId: co + "1"}, {Id: co + "3", ParentId: co}} {
			u.Domain, u.CompanyId, u.Kind, u.Name = "d1", co, "department", "Design"
			_, err = e.SaveOrgUnit(ac, &pb.SaveOrgUnitRequest{Input: u})
			check(t, err)
		}
		_, err = e.SavePosition(ac, &pb.SavePositionRequest{Input: &auth.Position{Id: co + "p", Name: "Engineer", Domain: "d1", DepartmentId: co + "2", CompanyId: co}})
		check(t, err)
		for _, person := range []string{"alice", "bob"} {
			if person == "bob" && co == "B" {
				continue
			}
			f.hire(t, person, co, co+person)
		}
		_, err = e.SaveAdmission(ac, &pb.SaveAdmissionRequest{Input: &auth.Admission{Id: co + "rule", Domain: "d1", CompanyId: co, Application: "docs", Environment: "prod", SubjectType: "department", SubjectId: co + "1"}})
		check(t, err)
	}
	return f
}
func (f *enterprise) hire(t *testing.T, user, co, id string) {
	t.Helper()
	_, err := f.SaveEmployee(f.admin, &pb.SaveEmployeeRequest{Input: &auth.Employee{Id: id, Domain: "d1", UserId: user, CompanyId: co, ExternalCode: user}})
	check(t, err)
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: &auth.Assignment{Id: id + "job", Domain: "d1", CompanyId: co, EmployeeId: id, DepartmentId: co + "2", PositionId: co + "p", IsPrimary: true, StartTime: core.FromTime(time.Now().Add(-time.Hour))}})
	check(t, err)
}
func (f *enterprise) enter(t *testing.T, co string) context.Context {
	t.Helper()
	login, err := f.EnterApplication(f.alice, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", EmployeeId: co + "alice", Environment: "prod"}})
	check(t, err)
	return testauth.Context(login.Token)
}
func binding(co, user string) *pb.CreateBindingRequest {
	return &pb.CreateBindingRequest{Binding: &auth.Binding{Domain: "d1", SubjectId: user, SubjectType: "user", Resource: "system:files", Application: "docs", Environment: "prod", RoleId: "reader", CompanyId: co}}
}
func (f *enterprise) access(t *testing.T, ctx context.Context, want bool) {
	t.Helper()
	v, err := f.CheckAccess(ctx, &pb.CheckAccessRequest{Resource: "system:files", Action: "read"})
	check(t, err)
	if v.Allowed != want {
		t.Fatal(v)
	}
}

func TestEmploymentIsolation(t *testing.T) {
	f := directoryFixture(t)
	for _, co := range []string{"A", "B"} {
		_, err := f.CreateBinding(f.admin, binding(co, "alice"))
		check(t, err)
	}
	a, b := f.enter(t, "A"), f.enter(t, "B")
	f.access(t, a, true)
	f.access(t, b, true)
	f.access(t, f.alice, false)
	f.access(t, f.admin, false)
	verified, err := f.m.Authenticate(a, false)
	check(t, err)
	_, err = credential.ForwardHTTP(verified, credential.Target{Service: "armory.file.v1.File", Audience: "files", Environment: "prod"})
	check(t, err)
	_, err = credential.ForwardHTTP(verified, credential.Target{Service: "armory.file.v1.File", Audience: "files", Environment: "test"})
	denied(t, err)
	_, err = f.EnterApplication(a, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "Balice"}})
	denied(t, err)
	report, err := f.PreviewScope(f.admin, &pb.PreviewScopeRequest{Input: &auth.DirectoryScope{Domain: "d1", CompanyId: "A", DepartmentId: "A1"}})
	check(t, err)
	if len(report.EmployeeIds) != 2 || len(report.RoleIds) != 1 || len(report.Applications) != 1 {
		t.Fatal(report)
	}
	for i := 0; i < 2; i++ {
		_, err = f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
		check(t, err)
	}
	var count int64
	check(t, f.m.DB.Model(&authing.Notice{}).Where("employee_id = ?", "Aalice").Count(&count).Error)
	if count != 1 {
		t.Fatal("duplicate handoff")
	}
	_, err = f.GetCurrentUser(a, &pb.GetCurrentUserRequest{})
	denied(t, err)
	f.access(t, b, true)
	f.hire(t, "alice", "A", "Anew")
	newLogin, err := f.EnterApplication(f.alice, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "Anew"}})
	check(t, err)
	f.access(t, testauth.Context(newLogin.Token), false)
}

func TestDirectoryBoundaries(t *testing.T) {
	f := directoryFixture(t)
	testauth.User(t, f.m, "other", "d2", false, true)
	_, err := f.SaveEmployee(f.admin, &pb.SaveEmployeeRequest{Input: &auth.Employee{Id: "wrong", Domain: "d1", CompanyId: "A", UserId: "other"}})
	denied(t, err)
	for _, parent := range []string{"A2", "B1", "A1", "missing"} {
		_, err = f.SaveOrgUnit(f.admin, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: "A1", Name: "unit", Domain: "d1", CompanyId: "A", ParentId: parent, Kind: "department"}})
		denied(t, err)
	}
	job := &auth.Assignment{Id: "newjob", CompanyId: "A", Domain: "d1", EmployeeId: "Aalice", PositionId: "Ap", DepartmentId: "A2", IsPrimary: true, StartTime: core.Now()}
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: job})
	denied(t, err)
	for _, entry := range []*auth.ApplicationEntry{{Application: "docs", Environment: "test", EmployeeId: "Aalice"}, {Application: "docs", Environment: "prod", EmployeeId: "Abob"}} {
		_, err = f.EnterApplication(f.alice, &pb.EnterApplicationRequest{Input: entry})
		denied(t, err)
	}
	a, b := f.enter(t, "A"), f.enter(t, "B")
	_, err = f.SaveOrgUnit(f.admin, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: "A2", Name: "unit", Domain: "d1", CompanyId: "A", ParentId: "A3", Kind: "department"}})
	check(t, err)
	_, err = f.GetCurrentUser(a, &pb.GetCurrentUserRequest{})
	denied(t, err)
	job.Id, job.CompanyId, job.EmployeeId, job.PositionId, job.DepartmentId = "Balicejob", "B", "Balice", "Bp", "B2"
	job.StartTime = core.FromTime(time.Now().Add(-time.Hour))
	job.EndTime = core.FromTime(time.Now().Add(-time.Second))
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: job})
	check(t, err)
	_, err = f.GetCurrentUser(b, &pb.GetCurrentUserRequest{})
	denied(t, err)
}

func TestDelegatedGrants(t *testing.T) {
	f := directoryFixture(t)
	delegation := &auth.Delegation{Id: "manager", Domain: "d1", EmployeeId: "Abob", CompanyId: "A", Kind: "application", Application: "docs", Environment: "prod", RoleIds: []string{"reader"}}
	_, err := f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: delegation})
	check(t, err)
	_, err = f.CreateRole(f.admin, &pb.CreateRoleRequest{Role: &auth.Role{Id: "owner", Domain: "d1"}})
	check(t, err)
	_, err = f.CreateGroup(f.admin, &pb.CreateGroupRequest{Group: &auth.Group{Id: "team", Domain: "d1", UserIds: []string{"bob", "alice"}}})
	check(t, err)
	for _, in := range []*pb.CreateBindingRequest{binding("A", "bob"), binding("B", "alice"), binding("A", "team"), binding("A", "alice")} {
		in.Binding.DelegationId = delegation.Id
		if in.Binding.SubjectId == "team" {
			in.Binding.SubjectType = "group"
		}
		if in.Binding.SubjectId == "alice" && in.Binding.CompanyId == "A" {
			in.Binding.RoleId = "owner"
		}
		_, err = f.CreateBinding(f.bob, in)
		denied(t, err)
	}
	in := binding("A", "alice")
	in.Binding.DelegationId = delegation.Id
	_, err = f.CreateBinding(f.bob, in)
	check(t, err)
	a := f.enter(t, "A")
	f.access(t, a, true)
	delegation.Disabled = true
	_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: delegation})
	check(t, err)
	f.access(t, a, false)
	group := binding("A", "team")
	group.Binding.SubjectType = "group"
	_, err = f.CreateBinding(f.admin, group)
	check(t, err)
	f.access(t, a, true)
	_, err = f.SaveApplication(f.admin, &pb.SaveApplicationRequest{Input: &auth.Application{Id: "docs", Name: "Files", Domain: "d1", OwnerId: "admin", Environment: "prod", Service: "armory.file.v1.File", Audience: "files", Disabled: true}})
	check(t, err)
	_, err = f.GetCurrentUser(a, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = f.EnterApplication(f.alice, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "Aalice"}})
	denied(t, err)
}

func TestImportRollbackAndContact(t *testing.T) {
	f := directoryFixture(t)
	batch := &auth.ImportBatch{Domain: "d1"}
	for _, id := range []string{"first", "second"} {
		batch.Rows = append(batch.Rows, &auth.ImportRow{User: &auth.User{Id: id, Name: "first", NickName: "same", Password: "initial-password"}, CompanyId: "A", ExternalCode: id})
	}
	r, err := f.PreviewUsers(f.admin, &pb.PreviewUsersRequest{Input: batch})
	check(t, err)
	if len(r.Conflicts) != 1 || r.Conflicts[0].Row != 2 || r.Conflicts[0].Field != "name" {
		t.Fatal(r)
	}
	batch.Rows[1].User.Name = "second"
	check(t, f.m.DB.Exec("CREATE TRIGGER fail_batch BEFORE INSERT ON auth_notices WHEN new.user_id='second' BEGIN SELECT RAISE(ABORT,'fail'); END").Error)
	_, err = f.ImportUsers(f.admin, &pb.ImportUsersRequest{Input: batch})
	denied(t, err)
	var n int64
	check(t, f.m.DB.Model(&auth.User{}).Where("id = ?", "first").Count(&n).Error)
	if n != 0 {
		t.Fatal("partial import")
	}
	check(t, f.m.DB.Exec("DROP TRIGGER fail_batch").Error)
	r, err = f.ImportUsers(f.admin, &pb.ImportUsersRequest{Input: batch})
	check(t, err)
	if r.BatchId == "" || len(r.Conflicts) > 0 {
		t.Fatal(r)
	}
	r, err = f.ImportUsers(f.admin, &pb.ImportUsersRequest{Input: batch})
	check(t, err)
	if r.BatchId != "" || len(r.Conflicts) == 0 {
		t.Fatal("reimport")
	}
	update := &pb.UpdateUserRequest{Domain: "d1", Id: "alice", User: &auth.User{EmailAddress: "alice@example.test"}}
	_, err = f.UpdateUser(f.alice, update)
	check(t, err)
	login := func() error {
		_, err := f.m.Login(context.Background(), "d1", "alice@example.test", "email", "test-password", "")
		return err
	}
	denied(t, login())
	check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.VerifyContact(tx, "alice", "email", "alice@example.test") }))
	check(t, login())
	update.User.EmailAddress = "new@example.test"
	_, err = f.UpdateUser(f.alice, update)
	check(t, err)
	denied(t, login())
	check(t, f.m.DB.Model(&authing.Notice{}).Where("destination = ?", "alice@example.test").Count(&n).Error)
	if n != 1 {
		t.Fatal("missing original-channel notice")
	}
}

func TestOrganizationAuthorityAndAttributes(t *testing.T) {
	f := directoryFixture(t)
	v := &auth.Delegation{Id: "org", Domain: "d1", EmployeeId: "Abob", CompanyId: "A", Kind: "organization"}
	_, err := f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: v})
	check(t, err)
	for _, tc := range []struct {
		id, company, parent string
		allowed             bool
	}{
		{"A4", "A", "A", true}, {"A1", "A", "A3", false}, {"B4", "B", "B", false},
	} {
		_, err = f.SaveOrgUnit(f.bob, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: tc.id, Name: "New", CompanyId: tc.company, ParentId: tc.parent, Kind: "department", Domain: "d1"}})
		if tc.allowed {
			check(t, err)
		} else {
			denied(t, err)
		}
	}
	v.Id = "unknown"
	v.Kind = "supervisor"
	_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: v})
	denied(t, err)
	def := &auth.AttributeDefinition{Id: "quality", Domain: "d1", Application: "docs", Environment: "prod", ObjectType: "file", FieldKey: "grade", ValueType: "enum", AllowedValues: []string{"A", "B"}, Authority: "document-service", Revision: 1, Missing: "deny"}
	_, err = f.SaveAttributeDefinition(f.admin, &pb.SaveAttributeDefinitionRequest{Input: def})
	check(t, err)
	def.Revision = 2
	def.ValueType = "boolean"
	_, err = f.SaveAttributeDefinition(f.admin, &pb.SaveAttributeDefinitionRequest{Input: def})
	denied(t, err)
}

func TestPartTimeRoleExpiryAndScopedRefresh(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.SavePosition(f.admin, &pb.SavePositionRequest{Input: &auth.Position{Id: "part", Name: "Reviewer", CompanyId: "A", Domain: "d1", DepartmentId: "A2"}})
	check(t, err)
	v := &auth.Assignment{Id: "review", EmployeeId: "Aalice", PositionId: "part", DepartmentId: "A2", CompanyId: "A", Domain: "d1", StartTime: core.FromTime(time.Now().Add(-time.Hour))}
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: v})
	check(t, err)
	grant := binding("A", "alice")
	grant.Binding.AssignmentId = v.Id
	_, err = f.CreateBinding(f.admin, grant)
	check(t, err)
	original := f.enter(t, "A")
	result, err := f.RefreshSession(original, &pb.RefreshSessionRequest{})
	check(t, err)
	refreshed := testauth.Context(result.Token)
	f.access(t, refreshed, true)
	_, err = f.GetCurrentUser(original, &pb.GetCurrentUserRequest{})
	denied(t, err)
	v.EndTime = core.FromTime(time.Now().Add(-time.Minute))
	_, err = f.SaveAssignment(f.admin, &pb.SaveAssignmentRequest{Input: v})
	check(t, err)
	f.access(t, refreshed, false)
	_, err = f.GetMyDirectory(refreshed, &pb.GetMyDirectoryRequest{})
	denied(t, err)
}

func TestArchivePreservesIDs(t *testing.T) {
	f := directoryFixture(t)
	scoped := f.enter(t, "A")
	_, err := f.DeleteUser(f.admin, &pb.DeleteUserRequest{Id: "alice"})
	check(t, err)
	_, err = f.GetCurrentUser(scoped, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = f.CreateUser(f.admin, &pb.CreateUserRequest{Domain: "d1", User: &auth.User{Id: "alice", Name: "replacement", Password: "new-password"}})
	denied(t, err)
	var archived auth.Employee
	check(t, f.m.DB.First(&archived, "id = ?", "Aalice").Error)
	if archived.LeftTime == nil || archived.UserId != "alice" {
		t.Fatal("history lost")
	}
}

func TestNoSelfGrantBeforeDirectoryMigration(t *testing.T) {
	_, e, admin, _ := fixture(t)
	ctx := testauth.Context(admin)
	_, err := e.CreateRole(ctx, &pb.CreateRoleRequest{Role: &auth.Role{Id: "role", Domain: "d1"}})
	check(t, err)
	b := &auth.Binding{Domain: "d1", RoleId: "role", SubjectType: "user", SubjectId: "admin", Resource: "*"}
	_, err = e.CreateBinding(ctx, &pb.CreateBindingRequest{Binding: b})
	denied(t, err)
	group := &auth.Group{Domain: "d1", Id: "team", UserIds: []string{"alice"}}
	_, err = e.CreateGroup(ctx, &pb.CreateGroupRequest{Group: group})
	check(t, err)
	b.SubjectType, b.SubjectId = "group", "team"
	_, err = e.CreateBinding(ctx, &pb.CreateBindingRequest{Binding: b})
	check(t, err)
	group.UserIds = append(group.UserIds, "admin")
	_, err = e.UpdateGroup(ctx, &pb.UpdateGroupRequest{Id: "team", Group: group})
	denied(t, err)
}
