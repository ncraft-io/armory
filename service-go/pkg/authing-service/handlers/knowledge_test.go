package handlers_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"google.golang.org/grpc/metadata"
	"gorm.io/gorm"
)

const knowledgeName = "arcknowledge.v1.Knowledge"

var readTools = []string{"search_standard", "search_basis", "search_table", "read_basis", "trace_basis", "get_original_page", "compare_editions", "verify_basis"}

type jointFixture struct {
	*enterprise
	key, session string
	q            authing.Qualification
}

func setupKnowledge(t *testing.T) *jointFixture {
	t.Helper()
	f := directoryFixture(t)
	// Configure this fresh test deployment before admitting a session or agent.
	check(t, f.m.DB.Model(&auth.Application{}).Where("id=?", "docs").Update("service", knowledgeName).Error)
	key := rand.Text() + rand.Text()
	f.m.Config.Knowledge = []authing.KnowledgeService{{Domain: "d1", Application: "docs", Environment: "prod", Audience: "files", ServiceDigest: fmt.Sprintf("%x", sha256.Sum256([]byte(key)))}}
	login := func(name string) context.Context {
		result, err := f.m.Login(anonymous, "d1", name, "name", "test-password", "")
		check(t, err)
		return testauth.Context(result.Token)
	}
	f.admin, f.alice = login("admin"), login("alice")
	const resource = "system:knowledge.docs"
	_, err := f.CreateResource(f.admin, &pb.CreateResourceRequest{Resource: &auth.Resource{Id: resource, Kind: "system", Domain: "d1", Application: "docs", Environment: "prod", Actions: append([]string{"read", "search", "mcp", "publish"}, readTools...)}})
	check(t, err)
	_, err = f.CreatePolicy(f.admin, &pb.CreatePolicyRequest{Policy: &auth.Policy{Id: "library", Domain: "d1", Effect: auth.Policy_EFFECT_ALLOW, Permissions: []*auth.Permission{{Resource: resource, Action: "*"}}}})
	check(t, err)
	_, err = f.CreateRole(f.admin, &pb.CreateRoleRequest{Role: &auth.Role{Id: "research", Domain: "d1", PolicyIds: []string{"library"}}})
	check(t, err)
	b := binding("A", "alice")
	b.Binding.Resource, b.Binding.RoleId = resource, "research"
	_, err = f.CreateBinding(f.admin, b)
	check(t, err)
	q := authing.Qualification{Domain: "d1", EmployeeID: "Aalice", CompanyID: "A", Application: "docs", Environment: "prod", Revision: 1, ExpiresAt: time.Now().Add(time.Hour), Disciplines: []string{"structure"}, ProjectIDs: []string{"P"}}
	check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, q) }))
	agentChange(t, f, true)
	app, err := f.EnterApplication(f.alice, &pb.EnterApplicationRequest{Input: &auth.ApplicationEntry{Application: "docs", Environment: "prod", EmployeeId: "Aalice"}})
	check(t, err)
	return &jointFixture{f, key, app.Token, q}
}
func (f *jointFixture) issue(t *testing.T, tools, editions []string) *auth.IssuedAgent {
	in := agentRequest(t, f.enterprise)
	in.Tools, in.EditionIds = tools, editions
	issued, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: in})
	check(t, err)
	return issued
}
func (f *jointFixture) trusted(raw string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+raw, "x-ncraft-service", f.key))
}
func TestKnowledgeTrustAndCeilings(t *testing.T) {
	f := setupKnowledge(t)
	in := &auth.KnowledgeRequest{Application: "docs", Environment: "prod", Audience: "files", Service: knowledgeName, Purpose: "mcp_read"}
	req := &pb.ResolveKnowledgeAgentRequest{Input: in}
	bad := agentRequest(t, f.enterprise)
	bad.Tools = []string{"publish"}
	_, err := f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: bad})
	denied(t, err)
	bad.Tools = readTools
	bad.ProjectIds = []string{"Q"}
	_, err = f.IssueAgent(f.alice, &pb.IssueAgentRequest{Input: bad})
	denied(t, err)
	a := f.issue(t, []string{"search_basis"}, []string{"1"})
	_, err = f.ResolveKnowledgeAgent(testauth.Context(a.Token), req)
	denied(t, err)
	_, err = f.ResolveKnowledgeAgent(f.trusted(f.session), req)
	denied(t, err)
	pat := f.trusted(a.Token)
	g, err := f.ResolveKnowledgeAgent(pat, req)
	check(t, err)
	if g.CanPublish || len(g.Tools) != 1 || len(g.EditionIds) != 1 || g.Generation != 1 || g.ConnectionId != a.Connection.ConnectionId {
		t.Fatal("incorrect PAT grant")
	}
	in.Audience = "wrong"
	_, err = f.ResolveKnowledgeAgent(pat, req)
	denied(t, err)
	in.Audience = "files"
	f.q.Revision++
	f.q.Disciplines = []string{"building", "structure"}
	f.q.ProjectIDs = []string{"P", "Q"}
	check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, f.q) }))
	g2, err := f.ResolveKnowledgeAgent(pat, req)
	check(t, err)
	if g2.Version == g.Version || len(g2.Disciplines) != 1 || len(g2.ProjectIds) != 1 {
		t.Fatal("grant widened or stale version")
	}
	in.Purpose = "publish"
	in.Target = strings.Repeat("1", 64)
	_, err = f.DelegateKnowledgeTask(pat, &pb.DelegateKnowledgeTaskRequest{Input: in})
	denied(t, err)
	job, err := f.DelegateKnowledgeTask(f.trusted(f.session), &pb.DelegateKnowledgeTaskRequest{Input: in})
	check(t, err)
	checkTask := func(token string) error {
		_, err := f.ResolveKnowledgeTask(f.trusted(token), &pb.ResolveKnowledgeTaskRequest{Input: in})
		return err
	}
	check(t, checkTask(job.TaskToken))
	denied(t, checkTask(a.Token))
	denied(t, checkTask(f.session))
	in.Target = strings.Repeat("2", 64)
	denied(t, checkTask(job.TaskToken))
	in.Target = strings.Repeat("1", 64)
	f.q.Revision++
	f.q.Disciplines = []string{"building"}
	check(t, f.m.DB.Transaction(func(tx *gorm.DB) error { return authing.SyncQualification(tx, f.q) }))
	denied(t, checkTask(job.TaskToken))
	in.Purpose, in.Target = "mcp_read", ""
	_, err = f.ResolveKnowledgeAgent(pat, req)
	denied(t, err)
}
