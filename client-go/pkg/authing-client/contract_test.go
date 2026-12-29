package authing_client

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
)

func TestCredentialEncoders(t *testing.T) {
	const secret = "private-marker"
	for _, tc := range []struct {
		path   string
		encode func(context.Context, *http.Request, interface{}) error
		req    interface{}
	}{
		{"sessions", EncodeHTTPSignInZeroRequest, &pb.SignInRequest{Input: &auth.SignInInput{User: "alice", Password: secret}}},
		{"activations", EncodeHTTPActivateAccountZeroRequest, &pb.ActivateAccountRequest{Input: &auth.ActivateAccountInput{UserId: "alice", ResetPassword: secret}}},
		{"password_changes", EncodeHTTPChangePasswordZeroRequest, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{UserId: "alice", NewPassword: secret}}},
		{"users", EncodeHTTPCreateUserZeroRequest, &pb.CreateUserRequest{User: &auth.User{Password: secret}}},
		{"domains/d/users", EncodeHTTPCreateUserOneRequest, &pb.CreateUserRequest{Domain: "d", User: &auth.User{Password: secret}}},
	} {
		req := httptest.NewRequest("POST", "http://test/", nil)
		if err := tc.encode(context.Background(), req, tc.req); err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(req.Body)
		if err != nil || req.URL.Path != "/armory/auth/v1/"+tc.path || strings.Contains(req.URL.String(), secret) || strings.Contains(string(data), `"input"`) || !strings.Contains(string(data), secret) {
			t.Fatalf("bad body or path for %s", tc.path)
		}
		req = httptest.NewRequest("POST", "http://test/?password=private-marker", nil)
		if err := tc.encode(context.Background(), req, tc.req); err == nil || strings.Contains(err.Error(), secret) {
			t.Fatal("unsafe base URL")
		}
	}
}
func TestClientDecodeFailureRedaction(t *testing.T) {
	for _, code := range []int{200, 403} {
		_, err := DecodeHTTPSignInResponse(context.Background(), &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(`{"token":"private-marker",`))})
		if err == nil || strings.Contains(err.Error(), "private-marker") {
			t.Fatal("unsafe response error")
		}
	}
}
