package handlers_test

import (
	"testing"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
)

func TestPersonalInbox(t *testing.T) {
	f := directoryFixture(t)
	d := f.m.DB
	for i := 0; i < 51; i++ {
		check(t, authing.Notify(d, "alice", "new_device", "inbox", "alice"))
	}
	check(t, authing.Notify(d, "alice", "contact_changed", "email", "person@example.invalid"))
	list := func() *auth.SecurityInbox {
		out, err := f.GetMyNotices(f.alice, &pb.GetMyNoticesRequest{})
		check(t, err)
		return out
	}
	first := list()
	if !first.HasMore || len(first.Notices) != 50 {
		t.Fatal("unbounded inbox")
	}
	q := &pb.ReadMyNoticeRequest{Input: &auth.ReadNoticeInput{Id: first.Notices[0].Id}}
	_, err := f.ReadMyNotice(f.bob, q)
	check(t, err)
	if !list().HasMore {
		t.Fatal("another account acknowledged notification")
	}
	app := f.enter(t, "A")
	_, err = f.GetMyNotices(app, &pb.GetMyNoticesRequest{})
	denied(t, err)
	_, err = f.ReadMyNotice(app, q)
	denied(t, err)
	for range 2 {
		_, err = f.ReadMyNotice(f.alice, q)
		check(t, err)
	}
	next := list()
	if next.HasMore || len(next.Notices) != 50 {
		t.Fatal("unexpected next page")
	}
	for _, n := range next.Notices {
		if n.Id == q.Input.Id || n.Kind != "new_device" {
			t.Fatal("private channel visible or ack lost")
		}
	}
}

func TestT23ForwardRollback(t *testing.T) {
	f := directoryFixture(t)
	agentChange(t, f, true)
	grantAgentProbe(t, f)
	issued := agentIssue(t, f)
	probe(t, f, issued.Token, true)
	_, err := f.GetMyNotices(testauth.Context(issued.Token), &pb.GetMyNoticesRequest{})
	denied(t, err)
	_, err = f.CreateBinding(f.admin, binding("A", "alice"))
	check(t, err)
	session := f.enter(t, "A")
	f.access(t, session, true)
	policy, err := f.GetPolicy(f.admin, &pb.GetPolicyRequest{Id: "read"})
	check(t, err)
	previous := policy.Revision
	policy.Effect = auth.Policy_EFFECT_DENY
	change := &auth.PolicyChange{Domain: "d1", Id: "read", Operation: "draft", Revision: previous, Policy: policy, Reason: "cutover"}
	revise := func() *auth.Policy {
		result, e := f.RevisePolicy(f.admin, &pb.RevisePolicyRequest{Input: change})
		check(t, e)
		return result
	}
	draft := revise()
	change.Operation, change.Policy, change.DraftRevision = "publish", nil, draft.Revision
	published := revise()
	f.access(t, session, false)
	check(t, f.m.DB.Create(&auth.WorkItem{Id: "signed", Domain: "d1", CompanyId: "A", EmployeeId: "Aalice", UserId: "alice", Application: "docs", Environment: "prod", State: "submitted", Signature: "alice", Revision: 7}).Error)
	_, err = f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
	check(t, err)
	probe(t, f, issued.Token, false)
	var pending []authing.PendingEvent
	check(t, f.m.DB.Find(&pending).Error)
	if len(pending) == 0 {
		t.Fatal("missing audit")
	}
	change.Operation, change.Revision, change.SourceRevision, change.DraftRevision = "rollback", published.Revision, previous, 0
	restored := revise()
	if restored.Revision <= published.Revision || restored.Effect != auth.Policy_EFFECT_ALLOW {
		t.Fatal("rollback rewound authorization version")
	}
	probe(t, f, issued.Token, false)
	_, err = f.GetMySessions(session, &pb.GetMySessionsRequest{})
	denied(t, err)
	var count int64
	for _, row := range pending {
		check(t, f.m.DB.Model(&authing.PendingEvent{}).Where("event_id=?", row.EventID).Count(&count).Error)
		if count != 1 {
			t.Fatal("pending event lost")
		}
	}
	check(t, f.m.DB.Model(&authing.AuditEvent{}).Count(&count).Error)
	if count <= int64(len(pending)) {
		t.Fatal("rollback was not audited")
	}
	check(t, f.m.DB.Model(&authing.DepartureNotice{}).Where("employee_id=? AND delivered_time IS NULL", "Aalice").Count(&count).Error)
	if count != 1 {
		t.Fatal("outstanding handoff lost")
	}
	var item auth.WorkItem
	check(t, f.m.DB.First(&item, "id=?", "signed").Error)
	if item.EmployeeId != "Aalice" || item.Signature != "alice" || item.Revision != 7 || item.State != "submitted" {
		t.Fatal("history lost")
	}
}

func TestSuccessorClaimAfterExit(t *testing.T) {
	f, alice, bob := workbenchEmployees(t)
	item, err := f.OpenWorkItem(alice, &pb.OpenWorkItemRequest{Input: &auth.WorkItemInput{ItemId: "handoff", Title: "review"}})
	check(t, err)
	claim := &pb.ClaimWorkItemRequest{Input: &auth.WorkItemInput{ItemId: item.Id, Revision: item.Revision}}
	claimed, err := f.ClaimWorkItem(alice, claim)
	check(t, err)
	_, err = f.LeaveCompany(f.admin, &pb.LeaveCompanyRequest{Input: &auth.CompanyExit{EmployeeId: "Aalice"}})
	check(t, err)
	var notice authing.DepartureNotice
	check(t, f.m.DB.First(&notice, "employee_id=? AND application=? AND environment=?", "Aalice", "desk", "prod").Error)
	var released authing.ReleasedClaim
	check(t, f.m.DB.First(&released, "notice_id=?", notice.ID).Error)
	if released.WorkID != item.Id || released.Revision != claimed.Revision+1 {
		t.Fatal("wrong release revision")
	}
	claim.Input.Revision = released.Revision
	_, err = f.ClaimWorkItem(alice, claim)
	denied(t, err)
	successor, err := f.ClaimWorkItem(bob, claim)
	check(t, err)
	if successor.EmployeeId != "Abob" || successor.UserId != "bob" {
		t.Fatal("successor identity")
	}
	_, err = f.ClaimWorkItem(bob, claim)
	denied(t, err)
	done, err := f.SubmitWorkItem(bob, &pb.SubmitWorkItemRequest{Input: &auth.WorkItemInput{ItemId: item.Id, Revision: successor.Revision, Conclusion: "reviewed"}})
	check(t, err)
	if done.Signature != "bob" || done.State != "submitted" {
		t.Fatal("incorrect signature after handoff")
	}
}
