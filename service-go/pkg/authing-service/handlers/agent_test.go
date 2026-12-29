package handlers_test

import (
	"context"
	"crypto/rand"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	client "github.com/ncraft-io/armory/client-go/pkg/authing-client"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"github.com/pquerna/otp/totp"
	"gorm.io/gorm"
)

func agentProof(t *testing.T, f *enterprise, ctx context.Context, op, target, employee string) string {
	t.Helper()
	challenge, err := f.BeginStepUp(ctx, &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Application: "docs", EmployeeId: employee, Operation: op, Target: target}})
	check(t, err)
	proof, err := f.VerifyStepUp(ctx, &pb.VerifyStepUpRequest{Input: &auth.StepUpInput{Challenge: challenge.Challenge, Password: "test-password"}})
	check(t, err)
	return proof.Proof
}
func agentChange(t *testing.T, f *enterprise, enabled bool) *auth.AgentDirectory {
	t.Helper()
	in := &auth.AgentAccessInput{Application: "docs", Environment: "prod", EmployeeId: "Aalice", Enabled: enabled}
	before, err := f.PreviewAgentAccess(f.admin, &pb.PreviewAgentAccessRequest{Input: in})
	check(t, err)
	in.Revision = before.Access[0].Revision
	if enabled {
		in.Proof = agentProof(t, f, f.admin, "set_agent_access", "Aalice", "")
	}
	result, err := f.SetAgentAccess(f.admin, &pb.SetAgentAccessRequest{Input: in})
	check(t, err)
	if result.Access[0].Enabled != enabled || result.Access[0].Revision != in.Revision+1 {
		t.Fatal("wrong membership revision")
	}
	return result
}
func grantAgentProbe(t *testing.T, f *enterprise) string {
	t.Helper()
	const id = "system:mcp.docs"
	_, err := f.CreateResource(f.admin, &pb.CreateResourceRequest{Resource: &auth.Resource{Id: id, Kind: "system", Domain: "d1", Application: "docs", Environment: "prod", Actions: []string{"probe"}}})
	check(t, err)
	_, err = f.CreatePolicy(f.admin, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "probe", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: id, Action: "probe"}}}})
	check(t, err)
	_, err = f.CreateRole(f.admin, &pb.CreateRoleRequest{Role: &auth.Role{Id: "mcp", Domain: "d1", PolicyIds: []string{"probe"}}})
	check(t, err)
	b := binding("A", "alice")
	b.Binding.Resource, b.Binding.RoleId = id, "mcp"
	created, err := f.CreateBinding(f.admin, b)
	check(t, err)
	return created.Id
}
func agentRequest(t *testing.T, f *enterprise) *auth.IssueAgentInput {
	t.Helper()
	in := &auth.IssueAgentInput{EmployeeId: "Aalice", Application: "docs", Environment: "prod", Name: "agent", Days: 5, RequestId: rand.Text(), Purpose: "mcp_read", Tools: []string{"probe"}}
	in.Proof = agentProof(t, f, f.alice, "issue_agent", in.RequestId, "Aalice")
	return in
}
func agentIssue(t *testing.T, f *enterprise) *auth.IssuedAgent {
	t.Helper()
	out, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: agentRequest(t, f)})
	check(t, err)
	if out.Token == "" || strings.Contains(out.Connection.Template, out.Token) {
		t.Fatal("bad secret handling")
	}
	return out
}
func agentProbeInput() *auth.ProbeAgentInput {
	return &auth.ProbeAgentInput{Application: "docs", Environment: "prod", Service: "armory.file.v1.File", Audience: "files", Tool: "probe", Purpose: "mcp_read"}
}
func probe(t *testing.T, f *enterprise, raw string, allowed bool) {
	t.Helper()
	out, err := f.ProbeAgent(testauth.Context(raw), &pb.ProbeAgentRequest{Input: agentProbeInput()})
	if allowed {
		check(t, err)
		if out.Status != "no_data" {
			t.Fatal("probe returned real data")
		}
	} else if !core.IsUnauthenticatedError(err) {
		t.Fatal("expected unauthenticated", err)
	}
}

func TestAgentIsolationRotationAndWithdrawal(t *testing.T) {
	f := directoryFixture(t)
	_, err := f.BeginStepUp(f.alice, &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Operation: "issue_agent", Target: rand.Text(), Application: "docs", EmployeeId: "Aalice"}})
	denied(t, err)
	if n := len(agentChange(t, f, true).Connections); n != 0 {
		t.Fatal("grant issued credentials")
	}
	a, b := agentIssue(t, f), agentIssue(t, f)
	_, err = f.ProbeAgent(testauth.Context(a.Token), &pb.ProbeAgentRequest{Input: agentProbeInput()})
	if !core.IsPermissionDeniedError(err) {
		t.Fatal("membership should not grant data permission", err)
	}
	grantAgentProbe(t, f)
	probe(t, f, a.Token, true)
	probe(t, f, b.Token, true)
	_, err = f.ListMyAgents(testauth.Context(a.Token), &pb.ListMyAgentsRequest{})
	denied(t, err)
	_, err = f.BeginStepUp(testauth.Context(a.Token), &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Operation: "issue_agent", Target: rand.Text(), Application: "docs", EmployeeId: "Aalice"}})
	denied(t, err)
	_, err = f.ProbeAgent(f.alice, &pb.ProbeAgentRequest{Input: agentProbeInput()})
	denied(t, err)
	for _, bad := range []func(*auth.ProbeAgentInput){
		func(i *auth.ProbeAgentInput) { i.Application = "another" }, func(i *auth.ProbeAgentInput) { i.Environment = "test" }, func(i *auth.ProbeAgentInput) { i.Audience = "other" }, func(i *auth.ProbeAgentInput) { i.Service = "other" }, func(i *auth.ProbeAgentInput) { i.Tool = "write" }, func(i *auth.ProbeAgentInput) { i.Purpose = "sign" },
	} {
		input := agentProbeInput()
		bad(input)
		_, err = f.ProbeAgent(testauth.Context(a.Token), &pb.ProbeAgentRequest{Input: input})
		if !core.IsPermissionDeniedError(err) {
			t.Fatal("credential target widened", err)
		}
	}
	_, err = f.RevokeAgent(f.bob, &pb.RevokeAgentRequest{Input: &auth.RevokeAgentInput{ConnectionId: a.Connection.ConnectionId}})
	denied(t, err)
	r := &auth.IssueAgentInput{Application: "docs", Environment: "prod", EmployeeId: "Aalice", RequestId: rand.Text(), ConnectionId: a.Connection.ConnectionId, Generation: 1, OverlapSeconds: 600}
	r.Proof = agentProof(t, f, f.alice, "rotate_agent", r.ConnectionId, "Aalice")
	renewed, err := f.RotateAgent(f.alice, &pb.RotateAgentRequest{Input: r})
	check(t, err)
	if renewed.Connection.Generation != 2 || renewed.Connection.ConnectionId != r.ConnectionId {
		t.Fatal("rotation changed connection")
	}
	probe(t, f, a.Token, true)
	probe(t, f, renewed.Token, true)
	mine, err := f.ListMyAgents(f.alice, &pb.ListMyAgentsRequest{})
	check(t, err)
	if len(mine.Connections) != 3 {
		t.Fatal("missing generations")
	}
	raw, err := jsoniter.MarshalToString(mine)
	check(t, err)
	if !strings.Contains(raw, "overlap") || strings.Contains(raw, a.Token) || strings.Contains(raw, b.Token) || strings.Contains(raw, renewed.Token) {
		t.Fatal("unsafe agent directory")
	}
	_, err = f.RevokeAgent(f.alice, &pb.RevokeAgentRequest{Input: &auth.RevokeAgentInput{ConnectionId: r.ConnectionId}})
	check(t, err)
	probe(t, f, a.Token, false)
	probe(t, f, renewed.Token, false)
	probe(t, f, b.Token, true)
	_, err = f.Logout(f.alice, &pb.LogoutRequest{})
	check(t, err)
	probe(t, f, b.Token, true)
	agentChange(t, f, false)
	agentChange(t, f, true)
	probe(t, f, b.Token, false)
	var events []authing.AuditEvent
	check(t, f.m.DB.Find(&events).Error)
	encoded, err := jsoniter.MarshalToString(events)
	check(t, err)
	if strings.Contains(encoded, b.Token) || strings.Contains(encoded, r.Proof) || !strings.Contains(encoded, "probe_agent") {
		t.Fatal("unsafe audit")
	}
}

func TestAgentIdempotentIssueAndExpiry(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	grantAgentProbe(t, f)
	input := agentRequest(t, f)
	_, err := f.IssueAgent(f.bob, &pb.IssueAgentRequest{Input: input})
	denied(t, err)
	_, err = f.IssueAgent(f.admin, &pb.IssueAgentRequest{Input: input})
	denied(t, err)
	var wg sync.WaitGroup
	var wins atomic.Int32
	var token string
	for range 4 {
		wg.Go(func() {
			v, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: input})
			if err != nil {
				t.Error(err)
				return
			}
			if v.Token != "" {
				if wins.Add(1) == 1 {
					token = v.Token
				}
			} else if !v.Replayed {
				t.Error("lost replay flag")
			}
		})
	}
	wg.Wait()
	if wins.Load() != 1 {
		t.Fatal("repeated delivery")
	}
	for range 2 {
		check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.EnqueueAgentExpiry(tx, time.Now()) }))
	}
	var n int64
	check(t, f.m.DB.Model(&authing.Notice{}).Where("kind = ?", "agent_expiry").Count(&n).Error)
	if n != 1 {
		t.Fatal("duplicate or missing notice")
	}
	input.Name = "mismatch"
	_, err = f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: input})
	if !core.IsAlreadyExistsError(err) {
		t.Fatal("request number did not bind the input")
	}
	probe(t, f, token, true)
	check(t, f.m.DB.Table("auth_agent_tokens").Where("user_id = ?", "alice").UpdateColumn("expires_at", time.Now().Add(-time.Minute)).Error)
	probe(t, f, token, false)
}

func TestStepUpIsSingleUseAndBound(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	a := agentRequest(t, f)
	initial := a.RequestId
	a.RequestId = rand.Text()
	_, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: a})
	denied(t, err)
	a.RequestId = initial
	other, err := f.m.Login(anonymous, "d1", "alice", "name", "test-password", "")
	check(t, err)
	_, err = f.IssueAgent(testauth.Context(other.Token), &pb.IssueAgentRequest{Input: a})
	denied(t, err)
	_, err = f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: a})
	check(t, err)
	a.RequestId = rand.Text()
	_, err = f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: a})
	denied(t, err)
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, f.m.DB.Model(&auth.User{}).Where("id = ?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	f.m.Config.Factors = []authing.FactorRule{{Purpose: "sensitive", Application: "docs", Allowed: []string{"password_totp"}}}
	user, err := f.m.Login(anonymous, "d1", "alice", "name", "test-password", "")
	check(t, err)
	ctx := testauth.Context(user.Token)
	challenge, err := f.BeginStepUp(ctx, &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Operation: "issue_agent", Application: "docs", EmployeeId: "Aalice", Target: a.RequestId}})
	check(t, err)
	if !challenge.RequireTotp {
		t.Fatal("skipped MFA")
	}
	v := &auth.StepUpInput{Challenge: challenge.Challenge, Password: "test-password"}
	_, err = f.VerifyStepUp(ctx, &pb.VerifyStepUpRequest{Input: v})
	denied(t, err)
	v.Otp, err = totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	_, err = f.VerifyStepUp(ctx, &pb.VerifyStepUpRequest{Input: v})
	check(t, err)
	_, err = f.VerifyStepUp(ctx, &pb.VerifyStepUpRequest{Input: v})
	denied(t, err)
}

func TestAgentDeactivationCannotResurrectTokens(t *testing.T) {
	for _, reason := range []string{"application", "employment", "account", "all", "admin"} {
		t.Run(reason, func(t *testing.T) {
			f := directoryFixture(t)
			agentChange(t, f, true)
			grantAgentProbe(t, f)
			a := agentIssue(t, f)
			probe(t, f, a.Token, true)
			switch reason {
			case "application":
				for _, disabled := range []bool{true, false} {
					_, err := f.SaveApplication(f.admin, &pb.SaveApplicationRequest{Input: &auth.Application{Id: "docs", Name: "Files", Domain: "d1", OwnerId: "admin", Environment: "prod", Service: "armory.file.v1.File", Audience: "files", Disabled: disabled}})
					check(t, err)
				}
			case "employment":
				_, err := f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
				check(t, err)
			case "account":
				for _, locked := range []bool{true, false} {
					_, err := f.SetUserStatus(f.admin, &pb.SetUserStatusRequest{Id: "alice", Locked: locked})
					check(t, err)
				}
			case "all":
				_, err := f.RevokeSession(f.alice, &pb.RevokeSessionRequest{Input: &auth.RevokeSessionInput{All: true}})
				check(t, err)
				probe(t, f, a.Token, true)
				fresh, err := f.m.Login(anonymous, "d1", "alice", "name", "test-password", "")
				check(t, err)
				_, err = f.RevokeAllCredentials(testauth.Context(fresh.Token), &pb.RevokeAllCredentialsRequest{})
				check(t, err)
				_, err = f.GetCurrentUser(testauth.Context(fresh.Token), &pb.GetCurrentUserRequest{})
				denied(t, err)
			case "admin":
				result, err := f.SetAgentAccess(f.admin, &pb.SetAgentAccessRequest{Input: &auth.AgentAccessInput{Application: "docs", EmployeeId: "Aalice", Environment: "prod", ConnectionId: a.Connection.ConnectionId}})
				check(t, err)
				if len(result.Connections) != 1 || result.Connections[0].Status != "revoked" || !result.Access[0].Enabled {
					t.Fatal("incorrect targeted revocation")
				}
			}
			probe(t, f, a.Token, false)
			var n int64
			check(t, f.m.DB.Table("auth_agent_tokens").Where("connection_id = ? AND revoked_at IS NOT NULL", a.Connection.ConnectionId).Count(&n).Error)
			if n != 1 {
				t.Fatal("revocation was not persisted")
			}
		})
	}
}

func TestAgentPermissionLossAndFailure(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	grant := grantAgentProbe(t, f)
	a := agentIssue(t, f)
	probe(t, f, a.Token, true)
	_, err := f.DeleteBinding(f.admin, &pb.DeleteBindingRequest{Id: grant})
	check(t, err)
	_, err = f.ProbeAgent(testauth.Context(a.Token), &pb.ProbeAgentRequest{Input: agentProbeInput()})
	if !core.IsPermissionDeniedError(err) {
		t.Fatal("revoked grant authorized", err)
	}
	check(t, f.m.DB.Migrator().DropTable(&auth.Binding{}))
	_, err = f.ProbeAgent(testauth.Context(a.Token), &pb.ProbeAgentRequest{Input: agentProbeInput()})
	if !core.IsUnavailableError(err) {
		t.Fatal("authorization failure returned data", err)
	}
}

func TestStepUpRevocationAndRollback(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	input := agentRequest(t, f)
	agentChange(t, f, false)
	agentChange(t, f, true)
	_, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: input})
	denied(t, err)
	input = agentRequest(t, f)
	// A transaction failure must not consume the proof or create a hidden generation.
	check(t, f.m.DB.Exec("CREATE TRIGGER prevent_issue BEFORE INSERT ON auth_agent_tokens BEGIN SELECT RAISE(ABORT, 'test'); END").Error)
	_, err = f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: input})
	denied(t, err)
	check(t, f.m.DB.Exec("DROP TRIGGER prevent_issue").Error)
	issued, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: input})
	check(t, err)
	if issued.Token == "" || issued.Replayed {
		t.Fatal("failed issue left an inaccessible generation")
	}
}

func TestAgentTransport(t *testing.T) {
	for _, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			f := directoryFixture(t)
			agentChange(t, f, true)
			grantAgentProbe(t, f)
			var c client.Client
			var err error
			forward := client.CtxValuesToSend("Authorization")
			if transport == "grpc" {
				c, err = client.NewGrpc(grpcFixture(t, f.Endpoints), forward)
			} else {
				r := mux.NewRouter()
				svc.RegisterHttpHandler(r, f.Endpoints, nil, log.NewNopLogger())
				server := httptest.NewServer(r)
				defer server.Close()
				c, err = client.NewHttpClient(server.URL, forward)
			}
			check(t, err)
			login, err := f.m.Login(anonymous, "d1", "alice", "name", "test-password", "")
			check(t, err)
			signed := context.WithValue(anonymous, "Authorization", "Bearer "+login.Token)
			in := &auth.IssueAgentInput{RequestId: rand.Text(), Application: "docs", Environment: "prod", EmployeeId: "Aalice", Name: "worker", Purpose: "mcp_read", Tools: []string{"probe"}}
			challenge, err := c.BeginStepUp(signed, &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Application: "docs", EmployeeId: "Aalice", Operation: "issue_agent", Target: in.RequestId}})
			check(t, err)
			proof, err := c.VerifyStepUp(signed, &pb.VerifyStepUpRequest{Input: &auth.StepUpInput{Challenge: challenge.Challenge, Password: "test-password"}})
			check(t, err)
			in.Proof = proof.Proof
			issued, err := c.IssueAgent(signed, &pb.IssueAgentRequest{Input: in})
			check(t, err)
			pat := context.WithValue(anonymous, "Authorization", "Bearer "+issued.Token)
			probeReq := &pb.ProbeAgentRequest{Input: agentProbeInput()}
			got, err := c.ProbeAgent(pat, probeReq)
			check(t, err)
			if got.Status != "no_data" || got.ConnectionId != issued.Connection.ConnectionId {
				t.Fatal("wrong probe")
			}
			_, err = c.GetCurrentUser(pat, &pb.GetCurrentUserRequest{})
			denied(t, err)
			_, err = c.ProbeAgent(signed, probeReq)
			denied(t, err)
			_, err = c.RevokeAgent(signed, &pb.RevokeAgentRequest{Input: &auth.RevokeAgentInput{ConnectionId: got.ConnectionId}})
			check(t, err)
			_, err = c.ProbeAgent(pat, probeReq)
			denied(t, err)
		})
	}
}

func TestStepUpExportAndGrantSeparation(t *testing.T) {
	f := directoryFixture(t)
	a, b := f.enter(t, "A"), f.enter(t, "B")
	const resource = "table:db.people"
	proof := agentProof(t, f, a, "export_rows", resource, "Aalice")
	consume := func(ctx context.Context, op, target string) error {
		c, err := f.m.Authenticate(ctx, false)
		if err != nil {
			return err
		}
		actor, err := authing.Current(c)
		if err != nil {
			return err
		}
		return f.m.Transaction(c, func(tx *gorm.DB) error { return f.m.ConsumeStepUp(tx, actor, proof, "docs", op, target) })
	}
	denied(t, consume(b, "export_rows", resource))
	denied(t, consume(f.alice, "grant_role", resource))
	denied(t, consume(a, "export_rows", "table:db.other"))
	check(t, consume(a, "export_rows", resource))
	denied(t, consume(a, "export_rows", resource))
}
