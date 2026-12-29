package handlers_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/mojo-lang/mojo/go/pkg/mojo/db"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	host "github.com/ncraft-io/armory/service-go/internal/authing-server"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"github.com/pquerna/otp/totp"
	"gorm.io/gorm"
)

var anonymous = context.Background()

func begin(t *testing.T, e svc.Endpoints, name string) *auth.AuthenticationStep {
	t.Helper()
	f, err := e.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: name, Device: "Laptop"}})
	check(t, err)
	if f.FlowId == "" || f.NextFactor != "password" || f.Purpose != "" || f.ExpireTime == nil || f.Totp != nil {
		t.Fatal("unexpected initial step")
	}
	return f
}
func verify(e svc.Endpoints, ref, factor, secret string) (*auth.AuthenticationStep, error) {
	return e.VerifyAuthentication(anonymous, &pb.VerifyAuthenticationRequest{Input: &auth.VerifyAuthenticationInput{FlowId: ref, Factor: factor, Secret: secret}})
}
func finish(e svc.Endpoints, ref string) (*auth.LogonUser, error) {
	return e.CompleteAuthentication(anonymous, &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: ref}})
}

func TestFlowStateAndConcurrency(t *testing.T) {
	m, e, _, token := fixture(t)
	unknown := begin(t, e, "unknown")
	_, err := verify(e, unknown.FlowId, "password", "test-password")
	denied(t, err)
	f := begin(t, e, "alice")
	_, err = finish(e, f.FlowId)
	denied(t, err)
	_, err = verify(e, f.FlowId, "totp", "000000")
	denied(t, err)
	_, err = e.GetCurrentUser(testauth.Context(f.FlowId), &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.VerifyAuthentication(testauth.Context(token), &pb.VerifyAuthenticationRequest{Input: &auth.VerifyAuthenticationInput{FlowId: f.FlowId, Factor: "password", Secret: "test-password"}})
	denied(t, err)
	state, err := verify(e, f.FlowId, "password", "test-password")
	check(t, err)
	if state.NextFactor != "complete" {
		t.Fatal("wrong step")
	}
	_, err = verify(e, f.FlowId, "password", "test-password")
	denied(t, err)
	var wins atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			result, err := finish(e, f.FlowId)
			if err == nil && result.Token != "" {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("issued %d sessions", wins.Load())
	}
	f = begin(t, e, "alice")
	_, err = e.CancelAuthentication(anonymous, &pb.CancelAuthenticationRequest{Input: &auth.CancelAuthenticationInput{FlowId: f.FlowId}})
	check(t, err)
	_, err = verify(e, f.FlowId, "password", "test-password")
	denied(t, err)
	f = begin(t, e, "alice")
	check(t, m.DB.Model(&authing.Flow{}).Where("user_id = ?", "alice").Update("expires_at", time.Now().Add(-time.Second)).Error)
	_, err = verify(e, f.FlowId, "password", "test-password")
	denied(t, err)
	f = begin(t, e, "alice")
	_, err = verify(e, f.FlowId, "password", "test-password")
	check(t, err)
	m.Config.PolicyVersion = "new"
	_, err = finish(e, f.FlowId)
	denied(t, err)
}

func TestOTPConsumedAcrossProtocols(t *testing.T) {
	m, e, _, _ := fixture(t)
	m.Config.DisableOTP = false
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id = ?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	a, b := begin(t, e, "alice"), begin(t, e, "alice")
	for _, f := range []*auth.AuthenticationStep{a, b} {
		s, err := verify(e, f.FlowId, "password", "test-password")
		check(t, err)
		if s.NextFactor != "totp" {
			t.Fatal("second factor skipped")
		}
		_, err = finish(e, f.FlowId)
		denied(t, err)
	}
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	_, err = verify(e, a.FlowId, "totp", code)
	check(t, err)
	_, err = verify(e, b.FlowId, "totp", code)
	denied(t, err)
	_, err = m.Login(anonymous, "d1", "alice", "name", "test-password", code)
	denied(t, err)
	result, err := finish(e, a.FlowId)
	check(t, err)
	if result.Session.Strength != "password_totp" || result.Session.Device != "Laptop" || result.Session.AuthenticationTime == nil {
		t.Fatal("authentication evidence missing")
	}
}

func TestEnrollmentAndRecoveryIsolation(t *testing.T) {
	m, e, _, _ := fixture(t)
	testauth.User(t, m, "new", "d1", false, false)
	m.Config.DisableOTP = false
	f := begin(t, e, "new")
	state, err := verify(e, f.FlowId, "password", "test-password")
	check(t, err)
	if state.Purpose != "activation" || state.GetTotp().GetQrCode() == "" {
		t.Fatal("missing enrollment")
	}
	var u auth.User
	check(t, m.DB.First(&u, "id = ?", "new").Error)
	if u.OtpSecret != "" {
		t.Fatal("unconfirmed secret was bound")
	}
	var stored authing.Flow
	check(t, m.DB.First(&stored, "user_id = ?", "new").Error)
	code, err := totp.GenerateCode(stored.PendingSecret, time.Now())
	check(t, err)
	_, err = verify(e, f.FlowId, "totp", code)
	check(t, err)
	got, err := e.CompleteAuthentication(anonymous, &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: f.FlowId, NewPassword: "new-password"}})
	check(t, err)
	if !got.User.Active || got.Token == "" || got.User.OtpSecret != "" {
		t.Fatal("activation failed")
	}
	_, err = m.Login(anonymous, "d1", "new", "", "new-password", code)
	denied(t, err)
	testauth.User(t, m, "recover", "d1", false, false)
	check(t, m.DB.Create(&authing.Recovery{UserID: "recover"}).Error)
	m.Config.DisableOTP = true
	f = begin(t, e, "recover")
	state, err = verify(e, f.FlowId, "password", "test-password")
	check(t, err)
	if state.Purpose != "recovery" {
		t.Fatal("wrong purpose")
	}
	recovered, err := e.CompleteAuthentication(anonymous, &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: f.FlowId, NewPassword: "recovered-password"}})
	check(t, err)
	if recovered.Token != "" {
		t.Fatal("recovery granted a business session")
	}
}

func TestSwitchAndDeviceRevocation(t *testing.T) {
	f := directoryFixture(t)
	a := f.enter(t, "A")
	_, err := f.SwitchCompany(a, &pb.SwitchCompanyRequest{Input: &auth.ApplicationEntry{EmployeeId: "Balice", Application: "docs", Environment: "test"}})
	denied(t, err)
	b, err := f.SwitchCompany(a, &pb.SwitchCompanyRequest{Input: &auth.ApplicationEntry{EmployeeId: "Balice", Application: "docs", Environment: "prod"}})
	check(t, err)
	if b.Session.CompanyId != "B" {
		t.Fatal("missing company")
	}
	_, err = f.GetCurrentUser(a, &pb.GetCurrentUserRequest{})
	denied(t, err)
	sessions, err := f.GetMySessions(f.alice, &pb.GetMySessionsRequest{})
	check(t, err)
	if len(sessions.Sessions) != 2 {
		t.Fatal("invalid session list")
	}
	target := &pb.RevokeSessionRequest{Input: &auth.RevokeSessionInput{SessionId: b.Session.SessionId}}
	_, err = f.RevokeSession(f.bob, target)
	denied(t, err)
	_, err = f.RevokeSession(f.alice, target)
	check(t, err)
	_, err = f.GetCurrentUser(testauth.Context(b.Token), &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = f.RevokeSession(f.alice, &pb.RevokeSessionRequest{Input: &auth.RevokeSessionInput{All: true}})
	check(t, err)
	_, err = f.GetCurrentUser(f.alice, &pb.GetCurrentUserRequest{})
	denied(t, err)
}

func TestOfflinePolicyConversionAndConflict(t *testing.T) {
	m, e, admin, _ := fixture(t)
	p := &auth.Policy{Id: "old", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: "*", Action: "read"}}, Conditions: []*auth.Policy_Condition{{Key: "subject.id", Operator: "not_in", Values: []*core.Value{core.NewStringValue("bob"), core.NewStringValue("bob")}}}}
	denied(t, authing.ValidatePolicy(p))
	check(t, m.DB.Create(p).Error)
	check(t, m.DB.Transaction(func(tx *gorm.DB) error {
		ids, err := authing.ConvertConditions(tx, true)
		if len(ids) != 1 {
			t.Errorf("missing conversion %v", err)
		}
		return err
	}))
	var got auth.Policy
	check(t, m.DB.First(&got, "id = ?", "old").Error)
	if got.Revision != 1 || got.Conditions[0].Operator != "contains" || !got.Conditions[0].Negated || len(got.Conditions[0].Values) != 1 {
		t.Fatal("bad conversion")
	}
	update := &pb.UpdatePolicyRequest{Id: "old", Policy: &got}
	_, err := e.UpdatePolicy(testauth.Context(admin), update)
	check(t, err)
	_, err = e.UpdatePolicy(testauth.Context(admin), update)
	if !core.IsAlreadyExistsError(err) {
		t.Fatal("stale policy accepted", err)
	}
}

func workbenchEmployees(t *testing.T) (*enterprise, context.Context, context.Context) {
	t.Helper()
	f := directoryFixture(t)
	_, err := f.SaveApplication(f.admin, &pb.SaveApplicationRequest{Input: &auth.Application{Id: "desk", Name: "Workbench", Domain: "d1", OwnerId: "admin", Environment: "prod", Service: "armory.auth.v1.Authing", Audience: "desk-prod"}})
	check(t, err)
	_, err = f.SaveAdmission(f.admin, &pb.SaveAdmissionRequest{Input: &auth.Admission{Id: "desk-rule", Domain: "d1", CompanyId: "A", Application: "desk", Environment: "prod", SubjectType: "company", SubjectId: "A"}})
	check(t, err)
	_, err = f.CreateResource(f.admin, &pb.CreateResourceRequest{Resource: &auth.Resource{Id: "system:workbench", Kind: "system", Domain: "d1", Application: "desk", Environment: "prod", Actions: []string{"open", "claim", "release", "submit", "get"}}})
	check(t, err)
	_, err = f.CreatePolicy(f.admin, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "work", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: "system:workbench", Action: "*"}}}})
	check(t, err)
	_, err = f.CreateRole(f.admin, &pb.CreateRoleRequest{Role: &auth.Role{Id: "staff", Domain: "d1", PolicyIds: []string{"work"}}})
	check(t, err)
	employee := func(user string) context.Context {
		_, err := f.CreateBinding(f.admin, &pb.CreateBindingRequest{Binding: &auth.Binding{Domain: "d1", CompanyId: "A", SubjectType: "user", SubjectId: user, Resource: "system:workbench", RoleId: "staff", Application: "desk", Environment: "prod"}})
		check(t, err)
		step, err := f.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: user, Application: "desk", Environment: "prod", EmployeeId: "A" + user}})
		check(t, err)
		_, err = verify(f.Endpoints, step.FlowId, "password", "test-password")
		check(t, err)
		session, err := finish(f.Endpoints, step.FlowId)
		check(t, err)
		return testauth.Context(session.Token)
	}
	return f, employee("alice"), employee("bob")
}

func TestNamedEmployeeSubmissions(t *testing.T) {
	f, alice, bob := workbenchEmployees(t)
	open := &pb.OpenWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "task", Title: "Review"}}
	_, err := f.OpenWorkItem(f.admin, open)
	denied(t, err)
	_, err = f.OpenWorkItem(alice, open)
	check(t, err)
	claim := &pb.ClaimWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "task", Revision: 1}}
	var wg sync.WaitGroup
	var wins atomic.Int32
	for range 6 {
		wg.Go(func() {
			if _, err := f.ClaimWorkItem(alice, claim); err == nil {
				wins.Add(1)
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatalf("claim winners: %d", wins.Load())
	}
	_, err = f.ClaimWorkItem(bob, claim)
	denied(t, err)
	submit := &pb.SubmitWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "task", Revision: 2, Conclusion: "accepted"}}
	_, err = f.SubmitWorkItem(bob, submit)
	denied(t, err)
	_, err = f.ReleaseWorkItem(alice, &pb.ReleaseWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "task", Revision: 2}})
	check(t, err)
	claim.Input.Revision = 3
	_, err = f.ClaimWorkItem(bob, claim)
	check(t, err)
	_, err = f.SubmitWorkItem(alice, submit)
	if !core.IsAlreadyExistsError(err) {
		t.Fatal("expected stale revision", err)
	}
	submit.Input.Revision = 4
	item, err := f.SubmitWorkItem(bob, submit)
	check(t, err)
	if item.Signature != "bob" || item.UserId != "bob" || item.EmployeeId != "Abob" || item.Revision != 5 || item.State != "submitted" {
		t.Fatal("missing signature")
	}
	submit.Input.Revision = 5
	_, err = f.SubmitWorkItem(bob, submit)
	denied(t, err)
	_, err = f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Abob"}})
	check(t, err)
	item, err = f.GetWorkItem(alice, &pb.GetWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "task"}})
	check(t, err)
	if item.Signature != "bob" || item.UserId != "bob" {
		t.Fatal("history rewritten")
	}
}

func TestScopedMinimumDoesNotAllowDowngrade(t *testing.T) {
	f := directoryFixture(t)
	f.m.Config.Factors = []authing.FactorRule{{Application: "docs", Company: "A", Allowed: []string{"password_totp"}}}
	account, err := f.m.Login(anonymous, "d1", "alice", "name", "test-password", "")
	check(t, err)
	_, err = f.EnterApplication(testauth.Context(account.Token), &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "Aalice"}})
	denied(t, err)
	input := &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", Application: "docs", Environment: "prod", EmployeeId: "Aalice"}}
	s, err := f.BeginAuthentication(anonymous, input)
	check(t, err)
	s, err = verify(f.Endpoints, s.FlowId, "password", "test-password")
	check(t, err)
	if s.NextFactor != "totp" {
		t.Fatal("ignored application minimum")
	}
	_, err = finish(f.Endpoints, s.FlowId)
	denied(t, err)
}

func TestSensitiveFlowAndRetiredAccount(t *testing.T) {
	m, e, _, _ := fixture(t)
	m.Config.Factors = []authing.FactorRule{{Purpose: "sensitive", Allowed: []string{"password_totp"}}}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id = ?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	login, err := m.Login(anonymous, "d1", "alice", "name", "test-password", "")
	check(t, err)
	_, err = e.ChangePassword(testauth.Context(login.Token), &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{Domain: "d1", UserId: "alice", OldPassword: "test-password", NewPassword: "next-password"}})
	denied(t, err)
	step, err := e.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", Purpose: "sensitive"}})
	check(t, err)
	_, err = verify(e, step.FlowId, "password", "test-password")
	check(t, err)
	request := &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: step.FlowId, NewPassword: "next-password"}}
	_, err = e.CompleteAuthentication(anonymous, request)
	denied(t, err)
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	_, err = verify(e, step.FlowId, "totp", code)
	check(t, err)
	done, err := e.CompleteAuthentication(anonymous, request)
	check(t, err)
	if done.Token != "" {
		t.Fatal("password change signed in")
	}
	_, err = e.GetCurrentUser(testauth.Context(login.Token), &pb.GetCurrentUserRequest{})
	denied(t, err)
	login, err = m.Login(anonymous, "d1", "alice", "name", "next-password", "")
	check(t, err)
	admin, err := m.Login(anonymous, "d1", "admin", "name", "test-password", "")
	check(t, err)
	check(t, m.DB.Transaction(func(tx *gorm.DB) error { return authing.RetireShared(tx, "alice") }))
	_, err = e.GetCurrentUser(testauth.Context(login.Token), &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.SetUserStatus(testauth.Context(admin.Token), &pb.SetUserStatusRequest{Id: "alice"})
	denied(t, err)
	_, err = m.Login(anonymous, "d1", "alice", "name", "next-password", "")
	denied(t, err)
}

func TestActionDoesNotImplyDataAccess(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.CreateBinding(f.admin, binding("A", "alice"))
	check(t, err)
	ctx, err := f.m.Authenticate(f.enter(t, "A"), false)
	check(t, err)
	// CheckAccess remains the action preview. Execution also requires a
	// deployment with no fine-grained restrictions or a future scoped executor.
	d, err := f.m.Decide(ctx, "system:files", "read")
	check(t, err)
	if !d.Allowed {
		t.Fatal("explicit action grant missing")
	}
	denied(t, f.m.Require(ctx, "system:files", "read"))
	f.m.Config.WholeResourceActions = []authing.WholeResourceAction{{Domain: "d1", Company: "B", Application: "docs", Environment: "prod", Resource: "system:files", Action: "read"}}
	denied(t, f.m.Require(ctx, "system:files", "read"))
	f.m.Config.WholeResourceActions[0].Company = "A"
	check(t, f.m.Require(ctx, "system:files", "read"))
	denied(t, f.m.Require(ctx, "system:files", "write"))
}

func TestStartupAndMigrationRollback(t *testing.T) {
	m := testauth.New(t)
	check(t, host.ValidateIAM(handlers.NewServiceWithManager(m)))
	denied(t, host.ValidateIAM(handlers.NewServiceWithManager(&authing.Manager{})))
	store := &db.DB{DB: m.DB}
	_, err := authing.NewManager(store, m.JWT, authing.Config{DisableOTP: true, Factors: []authing.FactorRule{{Allowed: []string{"password"}}, {Domain: "d1", Allowed: []string{"password_totp"}}}})
	denied(t, err)
	for _, op := range []string{"in", "subset_of"} {
		p := &auth.Policy{Id: op, Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: "*", Action: "read"}}, Conditions: []*auth.Policy_Condition{{Key: "subject.id", Operator: op, Values: []*core.Value{core.NewStringValue("alice")}}}}
		check(t, m.DB.Create(p).Error)
	}
	_, err = authing.NewManager(store, m.JWT, m.Config)
	denied(t, err)
	convert := func(apply bool) error {
		return m.DB.Transaction(func(tx *gorm.DB) error {
			_, err := authing.ConvertConditions(tx, apply)
			return err
		})
	}
	denied(t, convert(true))
	var count int64
	check(t, m.DB.Model(&authing.PolicyBackup{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("partial backups after rollback")
	}
	check(t, m.DB.Where("id = ?", "subset_of").Delete(&auth.Policy{}).Error)
	check(t, convert(false))
	var saved auth.Policy
	check(t, m.DB.First(&saved, "id = ?", "in").Error)
	if saved.Conditions[0].Operator != "in" || saved.Revision != 0 {
		t.Fatal("dry run or aborted migration changed data")
	}
	check(t, convert(true))
	check(t, convert(true))
	check(t, m.DB.Model(&authing.PolicyBackup{}).Count(&count).Error)
	if count != 1 {
		t.Fatal("conversion not idempotent")
	}
	_, err = authing.NewManager(store, m.JWT, m.Config)
	check(t, err)
}
