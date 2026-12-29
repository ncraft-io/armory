package handlers_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	host "github.com/ncraft-io/armory/service-go/internal/authing-server"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"github.com/pquerna/otp/totp"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func denied(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected rejection")
	}
}
func fixture(t *testing.T) (*authing.Manager, svc.Endpoints, string, string) {
	t.Helper()
	m := testauth.New(t)
	a := testauth.User(t, m, "admin", "d1", true, true)
	u := testauth.User(t, m, "alice", "d1", false, true)
	s := handlers.NewServiceWithManager(m)
	e := host.NewEndpoints(map[string]interface{}{"security": m}, s)
	return m, e, testauth.Token(t, m, a, "access"), testauth.Token(t, m, u, "access")
}
func TestAccountAuthorizationAndLifecycle(t *testing.T) {
	m, e, admin, user := fixture(t)
	ac, uc := testauth.Context(admin), testauth.Context(user)
	_, err := e.BatchCreateUsers(context.Background(), &pb.BatchCreateUsersRequest{Users: []*auth.User{{Name: "x", Password: "password"}}})
	denied(t, err)
	_, err = e.CreateUser(uc, &pb.CreateUserRequest{User: &auth.User{Name: "x", Password: "password"}})
	denied(t, err)
	_, err = e.ChangePassword(uc, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{UserId: "admin", Domain: "d1", NewPassword: "hijacked-password"}})
	denied(t, err)
	_, err = e.GetUser(uc, &pb.GetUserRequest{Id: "admin"})
	denied(t, err)
	_, err = e.UpdateUser(uc, &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: &auth.User{Id: "admin"}})
	denied(t, err)
	_, err = e.UpdateUser(uc, &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: &auth.User{IsAdmin: true}})
	denied(t, err)
	_, err = e.UpdateUser(uc, &pb.UpdateUserRequest{Id: "alice", Domain: "other", User: &auth.User{NickName: "bad"}})
	denied(t, err)
	_, err = e.UpdateUser(uc, &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: &auth.User{NickName: "Alice", EmailAddress: "alice@example.test"}})
	check(t, err)
	_, err = e.UpdateUser(uc, &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: &auth.User{}})
	check(t, err)
	got, err := e.GetUser(uc, &pb.GetUserRequest{Id: "alice"})
	check(t, err)
	if got.NickName != "" {
		t.Fatal("zero-value profile update lost")
	}
	check(t, m.DB.Model(&auth.User{}).Where("id = ?", "alice").Update("otp_secret", "sensitive").Error)
	got, err = e.GetUser(uc, &pb.GetUserRequest{Id: "alice"})
	check(t, err)
	b, err := jsoniter.Marshal(got)
	check(t, err)
	if strings.Contains(string(b), "sensitive") || got.Password != "" || got.SessionVersion != 0 {
		t.Fatalf("private fields escaped: %s", b)
	}
	list, err := e.ListUser(ac, &pb.ListUserRequest{Domain: "d1", PageSize: 1})
	check(t, err)
	if list.TotalCount != 2 || len(list.Users) != 1 || list.NextPageToken != "1" {
		t.Fatalf("bad pagination: %v", list)
	}
	_, err = e.ListUser(ac, &pb.ListUserRequest{Domain: "d1", Filter: "password != ''"})
	denied(t, err)
	_, err = e.BatchCreateUsers(ac, &pb.BatchCreateUsersRequest{Domain: "d1", Users: []*auth.User{{Id: "new1", Name: "new", Password: "password1"}, {Id: "new2", Name: "new", Password: "password2"}}})
	denied(t, err)
	var count int64
	check(t, m.DB.Model(&auth.User{}).Where("id IN ?", []string{"new1", "new2"}).Count(&count).Error)
	if count != 0 {
		t.Fatal("batch did not roll back")
	}
	_, err = e.CreateUser(ac, &pb.CreateUserRequest{Domain: "d1", User: &auth.User{Id: "alice", Name: "overwrite", Password: "password"}})
	denied(t, err)
	_, err = e.SetUserStatus(ac, &pb.SetUserStatusRequest{Id: "alice", Disabled: true})
	check(t, err)
	_, err = e.GetCurrentUser(uc, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.SetUserStatus(ac, &pb.SetUserStatusRequest{Id: "alice", Disabled: false, Locked: false})
	check(t, err)
	_, err = e.GetCurrentUser(uc, &pb.GetCurrentUserRequest{})
	denied(t, err)
	login, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{User: "alice", Domain: "d1", Password: "test-password"}})
	check(t, err)
	uc = testauth.Context(login.Token)
	_, err = e.ChangePassword(uc, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{UserId: "alice", Domain: "d1", OldPassword: "wrong", NewPassword: "new-password"}})
	denied(t, err)
	_, err = e.ChangePassword(uc, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{UserId: "alice", Domain: "d1", OldPassword: "test-password", NewPassword: "new-password"}})
	check(t, err)
	_, err = e.GetCurrentUser(uc, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.DeleteUser(ac, &pb.DeleteUserRequest{Id: "alice"})
	check(t, err)
	_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{User: "alice", Domain: "d1", Password: "new-password"}})
	denied(t, err)
	_, err = e.DeleteUser(ac, &pb.DeleteUserRequest{Id: "admin"})
	denied(t, err)
}
func TestActivationRefreshAndLogout(t *testing.T) {
	m, e, admin, _ := fixture(t)
	ac := testauth.Context(admin)
	u, err := e.CreateUser(ac, &pb.CreateUserRequest{Domain: "d1", User: &auth.User{Name: "pending", Password: "pending-password"}})
	check(t, err)
	login, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "pending", Password: "pending-password"}})
	check(t, err)
	pending := testauth.Context(login.Token)
	_, err = e.GetCurrentUser(pending, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.ActivateAccount(pending, &pb.ActivateAccountRequest{Input: &auth.ActivateAccountInput{Domain: "d1", UserId: "alice", ResetPassword: "new-password"}})
	denied(t, err)
	active, err := e.ActivateAccount(pending, &pb.ActivateAccountRequest{Input: &auth.ActivateAccountInput{Domain: "d1", UserId: u.Id, ResetPassword: "new-password"}})
	check(t, err)
	_, err = e.ActivateAccount(pending, &pb.ActivateAccountRequest{Input: &auth.ActivateAccountInput{Domain: "d1", UserId: u.Id, ResetPassword: "new-password"}})
	denied(t, err)
	current := testauth.Context(active.Token)
	refreshed, err := e.RefreshSession(current, &pb.RefreshSessionRequest{})
	check(t, err)
	_, err = e.GetCurrentUser(current, &pb.GetCurrentUserRequest{})
	denied(t, err)
	current = testauth.Context(refreshed.Token)
	_, err = e.GetCurrentUser(current, &pb.GetCurrentUserRequest{})
	check(t, err)
	_, err = e.Logout(current, &pb.LogoutRequest{User: u.Id})
	check(t, err)
	_, err = e.GetCurrentUser(current, &pb.GetCurrentUserRequest{})
	denied(t, err)
	// Expiry is enforced even when the generic JWT runtime ignores time.
	token := testauth.Token(t, m, u, "access")
	check(t, m.DB.Model(&authing.Session{}).Where("user_id = ?", u.Id).Update("expires_at", "2000-01-01").Error)
	_, err = e.GetCurrentUser(testauth.Context(token), &pb.GetCurrentUserRequest{})
	denied(t, err)
}
func TestLoginDomainLockoutAndOTP(t *testing.T) {
	m, e, _, _ := fixture(t)
	testauth.User(t, m, "other", "d2", false, true)
	_, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d2", User: "alice", Password: "test-password"}})
	denied(t, err)
	for i := 0; i < 5; i++ {
		_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "wrong"}})
		denied(t, err)
	}
	_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "test-password"}})
	denied(t, err)
	check(t, m.DB.Where("user_id = ?", "alice").Delete(&authing.LoginAttempt{}).Error)
	m.Config.DisableOTP = false
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id = ?", "alice").Update("otp_secret", key.Secret()).Error)
	_, err = e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "test-password", Otp: "invalid"}})
	denied(t, err)
	// TOTP generation uses real time, as the production verifier does.
	code, err := totp.GenerateCode(key.Secret(), core.Now().ToTime())
	check(t, err)
	result, err := e.SignIn(context.Background(), &pb.SignInRequest{Input: &auth.SignInInput{Domain: "d1", User: "alice", Password: "test-password", Otp: code}})
	check(t, err)
	if result.Token == "" || result.User.OtpSecret != "" {
		t.Fatal("invalid MFA response")
	}
}
func TestHTTPAuthBoundaries(t *testing.T) {
	_, e, _, user := fixture(t)
	router := mux.NewRouter()
	svc.RegisterHttpHandler(router, e, nil, log.NewNopLogger())
	cases := []struct {
		method, path, body, token string
		status                    int
	}{
		{"POST", "/armory/auth/v1/users:batch", `[{"name":"bad","password":"password"}]`, "", 401},
		{"GET", "/armory/auth/v1/users/admin", "", user, 403},
		{"GET", "/armory/auth/v1/me", "", user, 200},
		{"POST", "/armory/auth/v1/sessions", `{"domain":"d1","user":"alice","password":"test-password"}`, "", 200},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
		req.Header.Set("Content-Type", "application/json")
		if c.token != "" {
			req.Header.Set("Authorization", "Bearer "+c.token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != c.status {
			t.Fatalf("%s %s: %d %s", c.method, c.path, w.Code, w.Body.String())
		}
		if c.status == http.StatusOK && strings.Contains(w.Body.String(), "passwordAlgorithm") {
			t.Fatal("private field in HTTP response")
		}
	}
}
