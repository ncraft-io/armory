package handlers_test

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	client "github.com/ncraft-io/armory/client-go/pkg/authing-client"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestGeneratedClients(t *testing.T) {
	for _, transport := range []string{"http", "grpc"} {
		t.Run(transport, func(t *testing.T) {
			_, e, _, _ := fixture(t)
			var c client.Client
			var err error
			forward := client.CtxValuesToSend("Authorization")
			if transport == "grpc" {
				c, err = client.NewGrpc(grpcFixture(t, e), forward)
			} else {
				router := mux.NewRouter()
				svc.RegisterHttpHandler(router, e, nil, log.NewNopLogger())
				server := httptest.NewServer(router)
				defer server.Close()
				c, err = client.NewHttpClient(server.URL, forward)
			}
			check(t, err)
			ctx := context.Background()
			login := func(user, password string) context.Context {
				res, err := c.SignIn(ctx, &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: user, Password: password}})
				check(t, err)
				if res.Token == "" || res.User.Password != "" {
					t.Fatal("invalid sign in response")
				}
				return context.WithValue(ctx, "Authorization", "Bearer "+res.Token)
			}
			admin := login("admin", "test-password")
			alice := login("alice", "test-password")
			start, err := c.BeginAuthentication(ctx, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", Device: "contract"}})
			check(t, err)
			verified, err := c.VerifyAuthentication(ctx, &pb.VerifyAuthenticationRequest{Input: &auth.VerifyAuthenticationInput{FlowId: start.FlowId, Factor: "password", Secret: "test-password"}})
			check(t, err)
			if verified.NextFactor != "complete" {
				t.Fatal("unexpected login step")
			}
			complete := &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: start.FlowId}}
			session, err := c.CompleteAuthentication(ctx, complete)
			check(t, err)
			if session.Session.GetDevice() != "contract" || session.Token == "" {
				t.Fatal("missing session")
			}
			signedDevice := context.WithValue(ctx, "Authorization", "Bearer "+session.Token)
			devices, err := c.GetMySessions(signedDevice, &pb.GetMySessionsRequest{})
			check(t, err)
			found := false
			for _, device := range devices.Sessions {
				if device.Current && device.SessionId == session.Session.SessionId {
					found = true
				}
			}
			if !found {
				t.Fatal("no current device")
			}
			_, err = c.CompleteAuthentication(ctx, complete)
			denied(t, err)
			_, err = c.RevokeSession(alice, &pb.RevokeSessionRequest{Input: &auth.RevokeSessionInput{SessionId: session.Session.SessionId}})
			check(t, err)
			_, err = c.GetCurrentUser(signedDevice, &pb.GetCurrentUserRequest{})
			denied(t, err)
			_, err = c.SaveIdentityDomain(admin, &pb.SaveIdentityDomainRequest{Input: &auth.IdentityDomain{Id: "d1", Name: "Engineering"}})
			check(t, err)
			_, err = c.SaveOrgUnit(admin, &pb.SaveOrgUnitRequest{Input: &auth.OrgUnit{Id: "Acme", Name: "Acme", Kind: "company", Domain: "d1"}})
			check(t, err)
			directory, err := c.GetDirectory(admin, &pb.GetDirectoryRequest{Domain: "d1"})
			check(t, err)
			if len(directory.Units) != 1 || directory.Units[0].Id != "Acme" {
				t.Fatal(directory)
			}
			_, err = c.GetDirectory(alice, &pb.GetDirectoryRequest{Domain: "d1"})
			denied(t, err)
			report, err := c.PreviewUsers(admin, &pb.PreviewUsersRequest{Input: &auth.ImportBatch{Domain: "d1", Rows: []*auth.ImportRow{{User: &auth.User{Name: "alice", Password: "initial-secret"}}}}})
			check(t, err)
			if len(report.Conflicts) != 1 || report.Conflicts[0].Field != "name" {
				t.Fatal(report)
			}
			_, err = c.ListUser(alice, &pb.ListUserRequest{Domain: "d1"})
			denied(t, err)
			_, err = c.ListUser(admin, &pb.ListUserRequest{Domain: "d1"})
			check(t, err)
			for _, authCtx := range []context.Context{admin, alice} {
				me, err := c.GetCurrentUser(authCtx, &pb.GetCurrentUserRequest{})
				check(t, err)
				if me.IsAdmin != (authCtx == admin) || me.Password != "" {
					t.Fatal("wrong identity")
				}
				decision, err := c.CheckAccess(authCtx, &pb.CheckAccessRequest{Resource: "system:files", Action: "read"})
				check(t, err)
				if decision.Allowed {
					t.Fatal("unregistered resource allowed")
				}
			}
			u, err := c.CreateUser(admin, &pb.CreateUserRequest{Domain: "d1", User: &auth.User{Name: "newbie", Password: "first-password"}})
			check(t, err)
			setup := login("newbie", "first-password")
			_, err = c.GetCurrentUser(setup, &pb.GetCurrentUserRequest{})
			denied(t, err)
			active, err := c.ActivateAccount(setup, &pb.ActivateAccountRequest{Input: &auth.ActivateAccountInput{Domain: "d1", UserId: u.Id, ResetPassword: "next-password"}})
			check(t, err)
			signed := context.WithValue(ctx, "Authorization", "Bearer "+active.Token)
			_, err = c.ChangePassword(signed, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{Domain: "d1", UserId: u.Id, OldPassword: "next-password", NewPassword: "last-password"}})
			check(t, err)
			_, err = c.GetCurrentUser(signed, &pb.GetCurrentUserRequest{})
			denied(t, err)
			login("newbie", "last-password")
		})
	}
}

func TestRetiredAndMalformedHTTP(t *testing.T) {
	_, e, _, user := fixture(t)
	router := mux.NewRouter()
	var logs bytes.Buffer
	svc.RegisterHttpHandler(router, e, nil, log.NewLogfmtLogger(&logs))
	for _, prefix := range []string{"", "/domains/d1"} {
		for _, old := range []struct{ verb, path string }{{"POST", "/users:login"}, {"POST", "/users/alice:active"}, {"PUT", "/users/alice/passwords"}} {
			r := httptest.NewRequest(old.verb, "/armory/auth/v1"+prefix+old.path+"?password=private-marker", nil)
			w := httptest.NewRecorder()
			router.ServeHTTP(w, r)
			if w.Code != 404 && w.Code != 405 {
				t.Fatalf("old route %s: %d", old.path, w.Code)
			}
		}
	}
	for _, tc := range []struct {
		path, body, encoding string
		code                 int
	}{
		{"/sessions", `{"password":"private-marker",`, "", 400},
		{"/sessions", "private-marker", "gzip", 400},
		{"/sessions?input.password=private-marker", "{}", "", 400},
		{"/sessions?password=private-marker", `{"domain":"d1","user":"alice","password":"test-password"}`, "", 400},
		{"/activations?passcode=private-marker", "{}", "", 400},
		{"/password_changes?oldPassword=private-marker", "{}", "", 400},
		{"/users?user.password=private-marker", "{}", "", 400},
		{"/domains/d1/users?password=private-marker", "{}", "", 400},
		{"/me?access_key=private-marker", "", "", 401},
		{"/me", "", "duplicate", 401},
	} {
		verb := "POST"
		if strings.HasPrefix(tc.path, "/me") {
			verb = "GET"
		}
		r := httptest.NewRequest(verb, "/armory/auth/v1"+tc.path, strings.NewReader(tc.body))
		r.Header.Set("Authorization", "Bearer "+user)
		if tc.encoding == "duplicate" {
			r.Header.Add("Authorization", "Bearer private-marker")
		} else {
			r.Header.Set("Content-Encoding", tc.encoding)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Errorf("%s: got %d want %d", tc.path, w.Code, tc.code)
		}
		for _, secret := range []string{user, "private-marker", "test-password"} {
			if strings.Contains(w.Body.String()+logs.String(), secret) {
				t.Fatal("input leaked")
			}
		}
	}
}

func TestTransportDenialCorrelation(t *testing.T) {
	m, e, _, user := fixture(t)
	router := mux.NewRouter()
	svc.RegisterHttpHandler(router, e, nil, log.NewNopLogger())
	r := httptest.NewRequest("GET", "/armory/auth/v1/users/admin", nil)
	r.Header.Set("X-Request-Id", "untrusted-marker")
	r.Header.Set("Authorization", "Bearer "+user)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 403 || strings.Contains(w.Body.String(), "untrusted-marker") {
		t.Fatalf("status %d", w.Code)
	}
	ctx := metadata.NewOutgoingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+user, "x-request-id", "untrusted-marker"))
	var headers metadata.MD
	_, err := pb.NewAuthingClient(grpcFixture(t, e)).GetUser(ctx, &pb.GetUserRequest{Id: "admin"}, grpc.Header(&headers))
	if status.Code(err) != codes.PermissionDenied || len(headers.Get("x-request-id")) != 1 {
		t.Fatalf("RPC denial %v", err)
	}
	ids := []string{w.Header().Get("X-Request-Id"), headers.Get("x-request-id")[0]}
	if ids[0] == ids[1] {
		t.Fatal("reused request id")
	}
	for _, id := range ids {
		if id == "" || id == "untrusted-marker" {
			t.Fatal("untrusted request id")
		}
		var event authing.AuditEvent
		check(t, m.DB.First(&event, "request_id = ?", id).Error)
		if event.ActorID != "alice" || event.Operation != "get_user" || event.Reason != "permission_denied" {
			t.Fatal("wrong actor or reason")
		}
	}
}
