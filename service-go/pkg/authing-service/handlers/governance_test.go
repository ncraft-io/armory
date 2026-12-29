package handlers_test

import (
	"slices"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

func TestGovernanceHandoff(t *testing.T) {
	f := directoryFixture(t)
	var employee auth.Employee
	check(t, f.m.DB.First(&employee, "id=?", "Aalice").Error)
	for _, state := range []string{"claimed", "submitted"} {
		check(t, f.m.DB.Create(&auth.WorkItem{Id: state, Domain: "d1", CompanyId: "A", Application: "docs", Environment: "prod", State: state, EmployeeId: "Aalice", UserId: "alice", Revision: 2, Signature: "saved"}).Error)
	}
	p, err := f.PreviewScope(f.admin, &pb.PreviewScopeRequest{Input: &auth.DirectoryScope{Domain: "d1", CompanyId: "A", EmployeeId: "Aalice"}})
	check(t, err)
	if !slices.Equal(p.WorkItemIds, []string{"claimed"}) {
		t.Fatal(p)
	}
	_, err = f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
	check(t, err)
	var ledger authing.DepartureNotice
	check(t, f.m.DB.First(&ledger, "employee_id=?", "Aalice").Error)
	var released []authing.ReleasedClaim
	check(t, f.m.DB.Where("notice_id=?", ledger.ID).Find(&released).Error)
	if !ledger.HasManifest || len(released) != 1 || released[0].WorkID != "claimed" || released[0].Revision != 3 {
		t.Fatal("incorrect handoff manifest")
	}
	var current auth.WorkItem
	check(t, f.m.DB.First(&current, "id=?", "claimed").Error)
	if ledger.ReleaseCount != 1 || current.State != "open" || current.Revision != 3 || current.EmployeeId != "" {
		t.Fatal("not handed off", ledger, current.String())
	}
	check(t, f.m.DB.Model(&current).Updates(map[string]any{"employee_id": "Abob", "state": "claimed"}).Error)
	check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.ReleaseClaims(tx, &employee, ledger.ChangeID, "company_exit") }))
	var next auth.WorkItem
	check(t, f.m.DB.First(&next, "id=?", "claimed").Error)
	if next.EmployeeId != "Abob" || next.State != "claimed" || next.Revision != 3 {
		t.Fatal("replayed handoff released another employee's work")
	}
	var done auth.WorkItem
	check(t, f.m.DB.First(&done, "id=?", "submitted").Error)
	if done.Revision != 2 || done.Signature != "saved" || done.EmployeeId != "Aalice" {
		t.Fatal("signed work changed")
	}
}

func TestGovernanceDelivery(t *testing.T) {
	f := directoryFixture(t)
	var e auth.Employee
	check(t, f.m.DB.First(&e, "id=?", "Aalice").Error)
	release := func() {
		check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.ReleaseClaims(tx, &e, "change", "transfer") }))
	}
	release()
	// The same employee can claim a new item after reauthorization. The old
	// transfer must not release a claim made after that transfer committed.
	check(t, f.m.DB.Create(&auth.WorkItem{Id: "new", Domain: "d1", CompanyId: "A", Application: "docs", Environment: "prod", State: "claimed", EmployeeId: "Aalice", Revision: 1}).Error)
	release()
	var now auth.WorkItem
	check(t, f.m.DB.First(&now, "id=?", "new").Error)
	if now.State != "claimed" || now.Revision != 1 {
		t.Fatal("old delivery released a newer claim")
	}
	var n int64
	check(t, f.m.DB.Model(&authing.DepartureNotice{}).Where("change_id=?", "change").Count(&n).Error)
	if n != 1 {
		t.Fatal("duplicate delivery")
	}
}

func TestGovernanceDelegation(t *testing.T) {
	f := directoryFixture(t)
	v := &auth.Delegation{Id: "dept", Domain: "d1", CompanyId: "A", EmployeeId: "Abob", Kind: "organization", DepartmentId: "A2"}
	_, err := f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: v})
	check(t, err)
	_, err = f.SaveOrgUnit(f.admin, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: "child", Domain: "d1", Kind: "department", CompanyId: "A", ParentId: "A2", Name: "sub"}})
	check(t, err)
	save := func(id, dep string) error {
		_, err := f.SavePosition(f.bob, &pb.SavePositionRequest{Input: &auth.Position{Id: id, CompanyId: "A", DepartmentId: dep, Name: "Engineer", Domain: "d1"}})
		return err
	}
	check(t, save("new", "A2"))
	denied(t, save("x", "A3"))
	denied(t, save("y", "child"))
	v.Id = "tree"
	v.IncludeDescendants = true
	_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: v})
	check(t, err)
	check(t, save("y", "child"))
	d, err := f.ManagedDirectory(f.bob, &pb.ManagedDirectoryRequest{Input: &auth.DirectoryMoment{}})
	check(t, err)
	if authing.FindID(d.Units, "child") == nil || authing.FindID(d.Units, "A3") != nil || authing.FindID(d.Employees, "Balice") != nil {
		t.Fatal("out of scope directory")
	}
	_, err = f.LeaveCompany(f.bob, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
	denied(t, err)
}

func TestGovernanceTransfer(t *testing.T) {
	f := directoryFixture(t)
	b := binding("A", "Ap")
	b.Binding.SubjectType = "position"
	_, err := f.CreateBinding(f.admin, b)
	check(t, err)
	a := f.enter(t, "A")
	f.access(t, a, true)
	_, err = f.SavePosition(f.admin, &pb.SavePositionRequest{Input: &auth.Position{Id: "moveTo", CompanyId: "A", DepartmentId: "A1", Name: "new", Domain: "d1"}})
	check(t, err)
	before := core.Now()
	move := &auth.DirectoryChange{Domain: "d1", CompanyId: "A", Kind: "transfer", AssignmentId: "Aalicejob", TargetId: "moveTo", Reason: "rotation"}
	out, err := f.PreviewDirectoryChange(f.admin, &pb.PreviewDirectoryChangeRequest{Input: move})
	check(t, err)
	if !slices.Contains(out.Impact.RoleIds, "reader") {
		t.Fatal(out)
	}
	apply := func() error {
		_, err := f.ApplyDirectoryChange(f.admin, &pb.ApplyDirectoryChangeRequest{Input: move})
		return err
	}
	denied(t, apply())
	move.Version = out.Version
	check(t, apply())
	denied(t, apply())
	_, err = f.GetCurrentUser(a, &pb.GetCurrentUserRequest{})
	denied(t, err)
	f.access(t, f.enter(t, "A"), false)
	old, err := f.DirectoryHistory(f.admin, &pb.DirectoryHistoryRequest{Input: &auth.DirectoryMoment{Domain: "d1", At: before}})
	check(t, err)
	if a := authing.FindID(old.Assignments, "Aalicejob"); a == nil || a.EndTime != nil || a.PositionId != "Ap" {
		t.Fatal("lost history")
	}
}

func TestGovernancePolicyTrail(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.CreateBinding(f.admin, binding("A", "alice"))
	check(t, err)
	session := f.enter(t, "A")
	f.access(t, session, true)
	v, err := f.GetPolicy(f.admin, &pb.GetPolicyRequest{Id: "read"})
	check(t, err)
	v.Effect = auth.Policy_EFFECT_DENY
	q := &auth.PolicyChange{Domain: "d1", Id: "read", Operation: "draft", Policy: v, Revision: v.Revision, Reason: "temporary restriction"}
	draft, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	_, err = f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	denied(t, err)
	f.access(t, session, true)
	trial := &pb.SimulatePolicyRequest{Input: &auth.PolicySimulation{Domain: "d1", CompanyId: "A", EmployeeId: "Aalice", Application: "docs", Environment: "prod", Resource: "system:files", Action: "read"}}
	_, err = f.SimulatePolicy(f.admin, trial)
	denied(t, err)
	_, err = f.SimulatePolicy(f.bob, trial)
	denied(t, err)
	delegation := &auth.Delegation{Id: "trial", Kind: "simulate", Domain: "d1", EmployeeId: "Abob", CompanyId: "A", Application: "docs", Environment: "prod"}
	_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: delegation})
	check(t, err)
	trialResult, err := f.SimulatePolicy(f.bob, trial)
	check(t, err)
	if !trialResult.Allowed {
		t.Fatal(trialResult)
	}
	trial.Input.Id = "read"
	trial.Input.Revision = draft.Revision
	trialResult, err = f.SimulatePolicy(f.bob, trial)
	check(t, err)
	if trialResult.Allowed || trialResult.Reason != "explicit_deny" {
		t.Fatal(trialResult)
	}
	trial.Input.CompanyId = "B"
	trial.Input.EmployeeId = "Balice"
	_, err = f.SimulatePolicy(f.bob, trial)
	denied(t, err)
	f.access(t, session, true)
	q.Operation = "publish"
	q.DraftRevision = draft.Revision
	q.Policy = nil
	publication, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	f.access(t, session, false)
	compare, err := f.InspectCatalog(f.admin, &pb.InspectCatalogRequest{Input: &auth.CatalogInspection{Domain: "d1", Id: "read", Kind: "policy", Revision: 1, CompareRevision: 2}})
	check(t, err)
	if len(compare.Revisions) != 2 || compare.Draft != nil || !slices.Equal(compare.ChangedFields, []string{"effect"}) || !slices.Contains(compare.References, "role/reader") {
		t.Fatal(compare)
	}
	q.Operation = "rollback"
	q.Revision = publication.Revision
	q.SourceRevision = 1
	q.DraftRevision = 0
	restored, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	if restored.Revision != 3 || restored.Effect != auth.Policy_EFFECT_ALLOW {
		t.Fatal(restored)
	}
	f.access(t, session, true)
	q.Operation = "disable"
	q.Revision = 3
	inactive, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	inactive.Disabled = false
	_, err = f.UpdatePolicy(f.admin, &pb.UpdatePolicyRequest{Id: inactive.Id, Policy: inactive})
	denied(t, err)
	f.access(t, session, false)
	_, err = f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	denied(t, err)
}

func TestGovernanceNewPolicy(t *testing.T) {
	f := directoryFixture(t)
	q := &auth.PolicyChange{Domain: "d1", Id: "new", Operation: "draft", Reason: "new role", Policy: &auth.Policy{Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: "system:files", Action: "read"}}}}
	draft, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	_, err = f.GetPolicy(f.admin, &pb.GetPolicyRequest{Id: "new"})
	denied(t, err)
	impact, err := f.InspectCatalog(f.admin, &pb.InspectCatalogRequest{Input: &auth.CatalogInspection{Domain: "d1", Id: "system:files", Kind: "resource"}})
	check(t, err)
	if !slices.Contains(impact.References, "draft/new") {
		t.Fatal(impact)
	}
	q.Policy = nil
	q.Operation = "publish"
	q.DraftRevision = draft.Revision
	live, err := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: q})
	check(t, err)
	if live.Revision != 1 || live.Id != "new" {
		t.Fatal(live)
	}
}

func TestGovernanceCollectiveGrants(t *testing.T) {
	f := directoryFixture(t)
	session := f.enter(t, "A")
	for kind, id := range map[string]string{"employee": "Aalice", "department": "A1", "company": "A", "position": "Ap"} {
		grant := binding("A", id)
		grant.Binding.SubjectType = kind
		grant.Binding.IncludeDescendants = kind == "department"
		created, err := f.CreateBinding(f.admin, grant)
		check(t, err)
		f.access(t, session, true)
		_, err = f.DeleteBinding(f.admin, &pb.DeleteBindingRequest{Id: created.Id})
		check(t, err)
		f.access(t, session, false)
	}
}

func TestGovernanceMergeAndSort(t *testing.T) {
	f := directoryFixture(t)
	q := &auth.DirectoryChange{Kind: "reorder", Domain: "d1", CompanyId: "A", TargetId: "A3", SortOrder: -5, Reason: "priority"}
	apply := func() error {
		_, err := f.ApplyDirectoryChange(f.admin, &pb.ApplyDirectoryChangeRequest{Input: q})
		return err
	}
	preview := func() {
		p, err := f.PreviewDirectoryChange(f.admin, &pb.PreviewDirectoryChangeRequest{Input: q})
		check(t, err)
		q.Version = p.Version
	}
	preview()
	_, err := f.SaveOrgUnit(f.admin, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: "A4", Domain: "d1", Name: "dept", CompanyId: "A", ParentId: "A", Kind: "department"}})
	check(t, err)
	denied(t, apply())
	preview()
	check(t, apply())
	d, err := f.GetDirectory(f.admin, &pb.GetDirectoryRequest{Domain: "d1"})
	check(t, err)
	if d.Units[0].Id != "A3" {
		t.Fatal("sort not applied")
	}
	q.Kind = "merge"
	q.DepartmentId = "A1"
	q.TargetId = "A2"
	_, err = f.PreviewDirectoryChange(f.admin, &pb.PreviewDirectoryChangeRequest{Input: q})
	denied(t, err)
	q.DepartmentId = "A2"
	q.TargetId = "A1"
	preview()
	check(t, apply())
	d, err = f.GetDirectory(f.admin, &pb.GetDirectoryRequest{Domain: "d1"})
	check(t, err)
	if !authing.FindID(d.Units, "A2").Disabled || authing.FindID(d.Positions, "Ap").DepartmentId != "A1" || authing.FindID(d.Assignments, "Aalicejob").DepartmentId != "A1" {
		t.Fatal("partial merge")
	}
}

func TestGovernanceCompanyTransferAtomic(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.CreateBinding(f.admin, binding("A", "bob"))
	check(t, err)
	req := &auth.DirectoryChange{Kind: "transfer", CompanyId: "A", Domain: "d1", AssignmentId: "Abobjob", TargetId: "Bp", Reason: "transfer"}
	preview, err := f.PreviewDirectoryChange(f.admin, &pb.PreviewDirectoryChangeRequest{Input: req})
	check(t, err)
	req.Version = preview.Version
	apply := func() error {
		_, err := f.ApplyDirectoryChange(f.admin, &pb.ApplyDirectoryChangeRequest{Input: req})
		return err
	}
	check(t, f.m.DB.Exec("CREATE TRIGGER fail_transfer BEFORE INSERT ON auth_departure_notice BEGIN SELECT RAISE(ABORT, 'fail'); END").Error)
	denied(t, apply())
	var old auth.Employee
	check(t, f.m.DB.First(&old, "id=?", "Abob").Error)
	if old.LeftTime != nil {
		t.Fatal("failed transfer did not roll back")
	}
	check(t, f.m.DB.Exec("DROP TRIGGER fail_transfer").Error)
	check(t, apply())
	var target auth.Employee
	check(t, f.m.DB.First(&target, "company_id=? AND user_id=?", "B", "bob").Error)
	if target.Id == "Abob" || target.LeftTime != nil {
		t.Fatal("employee identity carried over")
	}
	login, err := f.EnterApplication(f.bob, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{EmployeeId: target.Id, Application: "docs", Environment: "prod"}})
	check(t, err)
	f.access(t, testauth.Context(login.Token), false)
	_, err = f.EnterApplication(f.bob, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{EmployeeId: "Abob", Application: "docs", Environment: "prod"}})
	denied(t, err)
}

func TestGovernanceNoSelfElevation(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.CreateBinding(f.admin, binding("A", "bob"))
	check(t, err)
	check(t, f.m.DB.Model(&auth.User{}).Where("id=?", "bob").Update("is_admin", true).Error)
	role, err := f.GetRole(f.bob, &pb.GetRoleRequest{Id: "reader"})
	check(t, err)
	role.Name = "change own role"
	_, err = f.UpdateRole(f.bob, &pb.UpdateRoleRequest{Id: role.Id, Role: role})
	denied(t, err)
	_, err = f.RevisePolicy(f.bob, &pb.RevisePolicyRequest{Input: &auth.PolicyChange{Domain: "d1", Id: "read", Revision: 1, Reason: "unapproved", Operation: "disable"}})
	denied(t, err)
}
