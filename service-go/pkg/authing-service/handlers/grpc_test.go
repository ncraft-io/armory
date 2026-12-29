package handlers_test

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

func grpcFixture(t *testing.T, e svc.Endpoints) *grpc.ClientConn {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	pb.RegisterAuthingServer(server, svc.MakeGRPCServer(e, nil, log.NewNopLogger()))
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); listener.Close() })
	conn, err := grpc.NewClient("passthrough:///auth-test", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
	check(t, err)
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestGRPCUsesSameAuthenticationAndAuthorization(t *testing.T) {
	_, e, _, user := fixture(t)
	conn := grpcFixture(t, e)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	client := pb.NewAuthingClient(conn)
	_, err := client.GetCurrentUser(ctx, &pb.GetCurrentUserRequest{})
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("anonymous RPC: %v", err)
	}
	signed := metadata.NewOutgoingContext(ctx, metadata.Pairs("authorization", "Bearer "+user))
	me, err := client.GetCurrentUser(signed, &pb.GetCurrentUserRequest{})
	check(t, err)
	if me.Id != "alice" || me.OtpSecret != "" {
		t.Fatal("invalid RPC identity")
	}
	_, err = client.GetUser(signed, &pb.GetUserRequest{Id: "admin"})
	if status.Code(err) != codes.PermissionDenied {
		t.Fatalf("cross-user RPC: %v", err)
	}
	// Caller-supplied identity metadata cannot replace a signed session.
	forged := metadata.NewOutgoingContext(ctx, metadata.Pairs("jwt:subject", "admin"))
	_, err = client.GetCurrentUser(forged, &pb.GetCurrentUserRequest{})
	if err == nil {
		t.Fatal("forged identity metadata accepted")
	}
}

func TestRetiredRPCsAndAmbiguousCredentials(t *testing.T) {
	_, e, _, user := fixture(t)
	conn := grpcFixture(t, e)
	for _, old := range []string{"login", "active_user", "update_password"} {
		err := conn.Invoke(context.Background(), "/armory.auth.v1.Authing/"+old, &pb.GetCurrentUserRequest{}, &pb.GetCurrentUserRequest{})
		if status.Code(err) != codes.Unimplemented {
			t.Fatalf("%s: %v", old, err)
		}
	}
	for _, md := range []metadata.MD{metadata.Pairs("authorization", "Bearer "+user, "authorization", "Bearer "+user), metadata.Pairs("bearer_token", user), metadata.Pairs("authorization", "Bearer "+user, "access_key", user)} {
		_, err := pb.NewAuthingClient(conn).GetCurrentUser(metadata.NewOutgoingContext(context.Background(), md), &pb.GetCurrentUserRequest{})
		if status.Code(err) != codes.Unauthenticated {
			t.Fatal("ambiguous credential")
		}
	}
}
