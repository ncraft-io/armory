package handlers_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/handlers"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
)

func TestConsoleAssets(t *testing.T) {
	r := mux.NewRouter()
	handlers.NewService().(interface{ RegisterHTTPHandlers(*mux.Router) }).RegisterHTTPHandlers(r)
	for _, path := range []string{"", "console.js", "agents.js", "knowledge.js", "policies.js", "security.js", "governance.js", "catalog.js", "audit.js", "console.css"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/armory/iam/"+path, nil))
		if w.Code != 200 || w.Body.Len() == 0 || w.Header().Get("Content-Security-Policy") == "" {
			t.Fatal(path, w.Code)
		}
	}
}

// The browser fixture receives codes through an anonymous pipe. No test
// delivery route, filesystem mailbox, real SMS or email account is used.
type browserCodeSender struct{ out *os.File }

func (b browserCodeSender) Send(_ context.Context, _ authing.Channel, msg authing.DeliveryMessage) error {
	_, err := fmt.Fprintln(b.out, msg.Code)
	return err
}

// ARMORY_IAM_BROWSER_TEST=1 exercises the actual HTTP transports and console
// in a fresh browser context. Only a disposable, loopback test deployment runs.
func TestIAMAdminConsole(t *testing.T) {
	if os.Getenv("ARMORY_IAM_BROWSER_TEST") != "1" {
		t.Skip("set ARMORY_IAM_BROWSER_TEST=1 with Node and Playwright installed")
	}
	f := directoryFixture(t)
	_, err := f.CreateBinding(f.admin, binding("A", "alice"))
	check(t, err)
	for _, kind := range []string{"simulate", "audit_read", "audit_export", "risk", "application"} {
		grant := &auth.Delegation{Id: "browser." + kind, Kind: kind, Domain: "d1", CompanyId: "A", EmployeeId: "Aalice", Application: "docs", Environment: "prod"}
		if kind == "application" {
			grant.RoleIds = []string{"reader"}
		}
		_, err = f.SaveDelegation(f.admin, &pb.SaveDelegationRequest{Input: grant})
		check(t, err)
	}
	agentChange(t, f, true)
	agentIssue(t, f)
	agentIssue(t, f)
	configureChannels(t, f.m)
	input, output, err := os.Pipe()
	check(t, err)
	defer input.Close()
	defer output.Close()
	f.m.Sender = browserCodeSender{out: output}
	router := mux.NewRouter()
	handlers.NewServiceWithManager(f.m).(interface{ RegisterHTTPHandlers(*mux.Router) }).RegisterHTTPHandlers(router)
	svc.RegisterHttpHandler(router, f.Endpoints, nil, log.NewNopLogger())
	server := httptest.NewServer(router)
	defer server.Close()
	script := filepath.Join("..", "..", "..", "..", "scripts", "test-iam-console.cjs")
	cmd := exec.Command("node", script, server.URL+"/armory/iam/")
	cmd.Stdin = input
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	check(t, cmd.Run())
}
