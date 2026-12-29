package handlers_test

import (
	"context"
	"strings"
	"testing"

	jsoniter "github.com/json-iterator/go"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
)

func TestContactAliasesAreNotLoginProof(t *testing.T) {
	_, e, _, token := fixture(t)
	profile := &auth.User{EmailAddress: "new@example.test", PhoneNumber: "1234567"}
	_, err := e.UpdateUser(testauth.Context(token), &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: profile})
	check(t, err)
	for kind, value := range map[string]string{"email": profile.EmailAddress, "phone": profile.PhoneNumber} {
		for _, typ := range []string{kind, ""} {
			_, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", Type: typ, User: value, Password: "test-password"}})
			denied(t, err)
		}
	}
}

func TestAuditCoverageAndAtomicOutbox(t *testing.T) {
	m, e, admin, alice := fixture(t)
	ac, uc := testauth.Context(admin), testauth.Context(alice)
	signIn := func(password string) error {
		_, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: password}})
		return err
	}
	check(t, signIn("test-password"))
	denied(t, signIn("wrong-marker"))
	_, err := e.CreateRole(ac, &pb.CreateRoleRequest{Role: &auth.Role{Id: "reader", Domain: "d1"}})
	check(t, err)
	_, err = e.ListUser(uc, &pb.ListUserRequest{})
	denied(t, err)
	d, err := e.CheckAccess(ac, &pb.CheckAccessRequest{Resource: "system:files", Action: "read"})
	check(t, err)
	if d.Allowed {
		t.Fatal("admin has implicit business access")
	}
	_, err = e.SetUserStatus(ac, &pb.SetUserStatusRequest{Id: "alice", Locked: true})
	check(t, err)
	var events []authing.AuditEvent
	check(t, m.DB.Find(&events).Error)
	var pending []authing.PendingEvent
	check(t, m.DB.Find(&pending).Error)
	if len(events) != len(pending) {
		t.Fatal("outbox count mismatch")
	}
	keys := map[string]bool{}
	for _, p := range pending {
		keys[p.EventID] = true
	}
	seen := map[string]string{}
	for _, evt := range events {
		if evt.RequestID == "" || !keys[evt.ID] || evt.OccurredAt.IsZero() {
			t.Fatal("unpaired audit entry")
		}
		seen[evt.Operation+"/"+evt.Outcome] = evt.RequestID
		if evt.Operation == "create_role" && (evt.ActorID != "admin" || evt.TargetID != "reader" || evt.Domain != "d1") {
			t.Fatal("untrusted actor or target")
		}
	}
	for _, key := range []string{"sign_in/success", "sign_in/denied", "create_role/success", "list_user/denied", "check_access/denied", "revoke_sessions/success", "set_user_status/success"} {
		if seen[key] == "" {
			t.Errorf("missing audit %s", key)
		}
	}
	if seen["revoke_sessions/success"] != seen["set_user_status/success"] {
		t.Fatal("missing request correlation")
	}
	data, err := jsoniter.Marshal(events)
	check(t, err)
	for _, secret := range []string{admin, alice, "test-password", "wrong-marker", "$argon2id"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("secret in audit")
		}
	}
}

func TestAuditFailureRollsBack(t *testing.T) {
	m, e, admin, alice := fixture(t)
	var initial int64
	check(t, m.DB.Model(&authing.AuditEvent{}).Count(&initial).Error)
	check(t, m.DB.Exec(`CREATE TRIGGER fail_delivery BEFORE INSERT ON auth_audit_pending BEGIN SELECT RAISE(ABORT, 'private-marker'); END`).Error)
	_, err := e.SetUserStatus(testauth.Context(admin), &pb.SetUserStatusRequest{Id: "alice", Disabled: true})
	if credential.Reason(err) != "unavailable" || strings.Contains(err.Error(), "private-marker") {
		t.Fatalf("unsafe failure %v", err)
	}
	_, err = e.GetCurrentUser(testauth.Context(alice), &pb.GetCurrentUserRequest{})
	check(t, err)
	_, err = e.CreateRole(testauth.Context(admin), &pb.CreateRoleRequest{Role: &auth.Role{Id: "test", Domain: "d1"}})
	denied(t, err)
	_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "test-password"}})
	denied(t, err)
	_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "wrong-marker"}})
	denied(t, err)
	for _, tc := range []struct {
		model interface{}
		count int64
	}{{&authing.AuditEvent{}, initial}, {&authing.Session{}, 2}, {&auth.Role{}, 0}, {&authing.LoginAttempt{}, 0}} {
		var count int64
		check(t, m.DB.Model(tc.model).Count(&count).Error)
		if count != tc.count {
			t.Fatalf("%T persisted after failed outbox write", tc.model)
		}
	}
}
