package handlers_test

import (
	"crypto/rand"
	"strings"
	"testing"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
)

func operationGrant(t *testing.T, f *enterprise, kind string) *auth.Delegation {
	t.Helper()
	d := &auth.Delegation{Id: rand.Text(), Kind: kind, Domain: "d1", CompanyId: "A", EmployeeId: "Abob", Application: "docs", Environment: "prod"}
	if kind == "application" {
		d.RoleIds = []string{"reader"}
	}
	out, err := f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: d})
	check(t, err)
	return out
}

func TestAuditDelegationRetentionAndBatch(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	grantAgentProbe(t, f)
	first, second := agentIssue(t, f), agentIssue(t, f)
	probe(t, f, first.Token, true)
	probe(t, f, second.Token, true)
	q := &auth.AuditQuery{CompanyId: "A", Application: "docs", Operation: "probe_agent", Limit: 1}
	req := &pb.QueryAuditRequest{Input: q}
	_, err := f.QueryAudit(f.admin, req)
	denied(t, err)
	_, err = f.QueryAudit(f.bob, req)
	denied(t, err)
	read := operationGrant(t, f, "audit_read")
	data, err := f.QueryAudit(f.bob, req)
	check(t, err)
	if data.Count != 2 || len(data.Entries) != 1 || len(data.Totals) != 1 || data.Totals[0].Count != 2 || data.Totals[0].LastTime == nil || data.Entries[0].Channel != "agent" || data.Entries[0].ConnectionId == "" || data.Entries[0].EmployeeId != "Aalice" {
		t.Fatal("scope, page or usage mismatch", data)
	}
	q.Application = ""
	_, err = f.QueryAudit(f.bob, req)
	denied(t, err)
	q.Application = "docs"
	q.CompanyId = "B"
	_, err = f.QueryAudit(f.bob, req)
	denied(t, err)
	q.CompanyId = "A"
	q.ConnectionId = first.Connection.ConnectionId
	export := &pb.ExportAuditRequest{Input: q}
	_, err = f.ExportAudit(f.bob, export)
	denied(t, err)
	operationGrant(t, f, "audit_export")
	_, err = f.ExportAudit(f.bob, export)
	denied(t, err)
	q.Proof = agentProof(t, f, f.bob, "export_audit", "A", "")
	report, err := f.ExportAudit(f.bob, export)
	check(t, err)
	var line map[string]any
	check(t, jsoniter.UnmarshalFromString(report.ExportData, &line))
	if report.Count != 1 || len(report.Entries) != 0 || line["connectionId"] != first.Connection.ConnectionId || strings.Contains(report.ExportData, first.Token) || strings.Contains(report.ExportData, q.Proof) {
		t.Fatal("unexpected audit export")
	}
	_, err = f.ExportAudit(f.bob, export)
	denied(t, err)
	q.Proof = ""
	batch := &auth.AgentBatch{Application: "docs", CompanyId: "A", Reason: "incident", ConnectionIds: []string{first.Connection.ConnectionId, rand.Text()}}
	stop := &pb.BatchRevokeAgentsRequest{Input: batch}
	_, err = f.BatchRevokeAgents(f.bob, stop)
	denied(t, err)
	operationGrant(t, f, "risk")
	_, err = f.BatchRevokeAgents(f.bob, stop)
	denied(t, err)
	probe(t, f, first.Token, true)
	batch.ConnectionIds[1] = second.Connection.ConnectionId
	batch.Preview = true
	summary, err := f.BatchRevokeAgents(f.bob, stop)
	check(t, err)
	if summary.Count != 2 || !summary.Preview {
		t.Fatal(summary)
	}
	probe(t, f, second.Token, true)
	batch.Preview = false
	result, err := f.BatchRevokeAgents(f.bob, stop)
	check(t, err)
	if result.Count != 2 {
		t.Fatal(result)
	}
	probe(t, f, first.Token, false)
	probe(t, f, second.Token, false)
	result, err = f.BatchRevokeAgents(f.bob, stop)
	check(t, err)
	if result.Count != 0 {
		t.Fatal("replay")
	}
	cleanup := &auth.AuditCleanup{Application: "docs", CompanyId: "A", BeforeTime: core.FromTime(time.Now().AddDate(0, 0, -182)), Preview: true}
	purge := &pb.PurgeAuditRequest{Input: cleanup}
	_, err = f.PurgeAudit(f.bob, purge)
	denied(t, err)
	operationGrant(t, f, "audit_purge")
	// Backdate two events but acknowledge only one outbox record.
	var events []authing.AuditEvent
	check(t, f.m.DB.Where("operation=?", "batch_revoke_agents").Where("outcome=?", "success").Find(&events).Error)
	if len(events) != 2 {
		t.Fatal("missing generation events")
	}
	for _, e := range events {
		check(t, f.m.DB.Model(&e).UpdateColumn("occurred_at", time.Now().AddDate(-1, 0, 0)).Error)
	}
	check(t, f.m.DB.Where("event_id=?", events[0].ID).Delete(&authing.PendingEvent{}).Error)
	result, err = f.PurgeAudit(f.bob, purge)
	check(t, err)
	if result.Count != 1 {
		t.Fatal(result)
	}
	cleanup.Preview = false
	cleanup.Proof = agentProof(t, f, f.bob, "purge_audit", "A", "")
	result, err = f.PurgeAudit(f.bob, purge)
	check(t, err)
	if result.Count != 1 {
		t.Fatal(result)
	}
	var remaining int64
	check(t, f.m.DB.Model(&authing.AuditEvent{}).Where("id IN ?", []string{events[0].ID, events[1].ID}).Count(&remaining).Error)
	if remaining != 1 {
		t.Fatal("cleared pending events")
	}
	read.Disabled = true
	_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: read})
	check(t, err)
	_, err = f.QueryAudit(f.bob, req)
	denied(t, err)
}

func TestConnectionLimitAndApplicationManager(t *testing.T) {
	f := directoryFixture(t)
	grantAgentProbe(t, f)
	operationGrant(t, f, "application")
	in := &auth.AgentAccessInput{Application: "docs", Environment: "prod", EmployeeId: "Aalice", Enabled: true}
	in.Proof = agentProof(t, f, f.bob, "set_agent_access", in.EmployeeId, "")
	_, err := f.SetAgentAccess(f.bob, &pb.SetAgentAccessRequest{Input: in})
	check(t, err)
	in.EmployeeId = "Abob"
	_, err = f.SetAgentAccess(f.bob, &pb.SetAgentAccessRequest{Input: in})
	denied(t, err)
	in.EmployeeId = "Balice"
	_, err = f.PreviewAgentAccess(f.bob, &pb.PreviewAgentAccessRequest{Input: in})
	denied(t, err)
	a, b := agentIssue(t, f), agentIssue(t, f)
	f.m.Config.Operations = &authing.OperationsConfig{Connection: 1}
	// The quota is shared by the connection's generations but not by a second connection.
	probe(t, f, a.Token, true)
	_, err = f.ProbeAgent(testauth.Context(a.Token), &pb.ProbeAgentRequest{Input: agentProbeInput()})
	if !core.IsResourceExhaustedError(err) {
		t.Fatalf("want 429, got %v", err)
	}
	probe(t, f, b.Token, true)
	var event authing.AuditEvent
	check(t, f.m.DB.First(&event, "reason=?", "rate_limited_connection").Error)
	if event.ConnectionID != a.Connection.ConnectionId || event.QuotaUsed != 1 || event.QuotaLimit != 1 || event.CompanyID != "A" || event.Channel != "agent" {
		t.Fatal("lost rate limit context")
	}
	var notices int64
	check(t, f.m.DB.Model(&authing.Notice{}).Where("kind=?", "rate_limited_connection").Count(&notices).Error)
	if notices != 1 {
		t.Fatal("missing notice")
	}
}

func TestAuditTotalsUseScopedRowsBeforePaging(t *testing.T) {
	f := directoryFixture(t)
	operationGrant(t, f, "audit_read")
	start := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	for i, sample := range []struct {
		company, app, outcome, reason string
	}{
		{"A", "docs", "success", ""},
		{"A", "docs", "denied", "inactive"},
		{"A", "docs", "denied", "limit"},
		{"A", "docs", "denied", "inactive"},
		{"B", "docs", "denied", "inactive"},
		{"A", "other", "denied", "limit"},
		{"A", "docs", "denied", "limit"}, // exclusive end
	} {
		check(t, f.m.DB.Create(&authing.AuditEvent{
			ID: rand.Text(), Domain: "d1", CompanyID: sample.company, Application: sample.app,
			Operation: "sample", Outcome: sample.outcome, Reason: sample.reason, ElapsedMs: int64(i + 1),
			OccurredAt: start.Add(time.Duration(i) * time.Minute),
		}).Error)
	}
	page, err := f.QueryAudit(f.bob, &pb.QueryAuditRequest{Input: &auth.AuditQuery{
		CompanyId: "A", Application: "docs", Operation: "sample",
		StartTime: core.FromTime(start), EndTime: core.FromTime(start.Add(6 * time.Minute)), Offset: 1, Limit: 1,
	}})
	check(t, err)
	if page.Count != 4 || len(page.Entries) != 1 || page.Entries[0].Reason != "limit" || len(page.Totals) != 3 {
		t.Fatal("expected one page and three scoped groups", page)
	}
	for i, expectation := range []struct {
		reason                 string
		count, elapsed, minute int64
	}{{"inactive", 2, 6, 3}, {"limit", 1, 3, 2}, {"", 1, 1, 0}} {
		g := page.Totals[i]
		if g.Reason != expectation.reason || g.Count != expectation.count || g.ElapsedMs != expectation.elapsed ||
			g.LastTime == nil || !g.LastTime.ToTime().Equal(start.Add(time.Duration(expectation.minute)*time.Minute)) {
			t.Fatal("incorrect scoped total", g)
		}
	}
}

func TestAuditTargetAndCompanyIsolation(t *testing.T) {
	f := directoryFixture(t)
	operationGrant(t, f, "audit_read")
	for _, employee := range []string{"", "Aalice", "Balice"} {
		in := &auth.BeginAuthenticationInput{Domain: "d1", User: "alice"}
		if employee != "" {
			in.EmployeeId, in.Application, in.Environment = employee, "docs", "prod"
		}
		step, err := f.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: in})
		check(t, err)
		_, err = verify(f.Endpoints, step.FlowId, "password", "wrong-marker")
		denied(t, err)
	}
	query := func(operation string) *auth.AuditPage {
		t.Helper()
		page, err := f.QueryAudit(f.bob, &pb.QueryAuditRequest{Input: &auth.AuditQuery{CompanyId: "A", Application: "docs", Operation: operation}})
		check(t, err)
		return page
	}
	page := query("verify_authentication")
	if page.Count != 1 || page.Entries[0].EmployeeId != "Aalice" || page.Entries[0].ActorId != "" || page.Entries[0].TargetId != "alice" {
		t.Fatal("unexpected sign-in attribution", page)
	}
	var unscoped int64
	check(t, f.m.DB.Model(&authing.AuditEvent{}).Where("operation = ? AND target_id = ? AND company_id = ''", "verify_authentication", "alice").Count(&unscoped).Error)
	if unscoped != 1 {
		t.Fatal("personal attempt should have no company", unscoped)
	}
	v, err := f.CreateBinding(f.admin, binding("A", "alice"))
	check(t, err)
	next := binding("B", "alice").Binding
	_, err = f.UpdateBinding(f.admin, &pb.UpdateBindingRequest{Id: v.Id, Binding: next})
	check(t, err)
	_, err = f.DeleteBinding(f.admin, &pb.DeleteBindingRequest{Id: v.Id})
	check(t, err)
	if query("create_binding").Count != 1 || query("withdraw_binding").Count != 1 || query("update_binding").Count != 0 || query("delete_binding").Count != 0 {
		t.Fatal("grant events must stay within their respective companies")
	}
}
