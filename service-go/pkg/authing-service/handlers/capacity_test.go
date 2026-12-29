package handlers_test

import (
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/prometheus/client_golang/prometheus"
)

// Bounded load on the generated, authenticated endpoint, with no external
// listeners or targets. Always account for every attempt and every rejection.
func TestIAMCapacity(t *testing.T) {
	if os.Getenv("ARMORY_IAM_CAPACITY") == "" {
		t.Skip("opt-in isolated load test")
	}
	count, err := strconv.Atoi(os.Getenv("ARMORY_IAM_CAPACITY"))
	if err != nil || count < 32 || count > 10000 {
		t.Fatal("expected 32..10000 requests")
	}
	f := directoryFixture(t)
	f.m.Config.Operations = &authing.OperationsConfig{Account: count / 2}
	// Configuration is part of the session policy fingerprint.
	var u auth.User
	check(t, f.m.DB.First(&u, "id=?", "alice").Error)
	f.alice = testauth.Context(testauth.Token(t, f.m, &u, "access"))
	start := time.Now()
	times := make([]time.Duration, count)
	results := make([]error, count)
	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for i := worker; i < count; i += 8 {
				now := time.Now()
				_, results[i] = f.GetMySessions(f.alice, &pb.GetMySessionsRequest{})
				times[i] = time.Since(now)
			}
		})
	}
	wg.Wait()
	elapsed := time.Since(start)
	var allowed, limited int
	for _, err := range results {
		switch {
		case err == nil:
			allowed++
		case core.IsResourceExhaustedError(err):
			limited++
		default:
			t.Fatalf("unexpected response %T %v", err, err)
		}
	}
	if allowed == 0 || start.Unix()/60 == time.Now().Unix()/60 && allowed != count/2 {
		t.Fatalf("quota mismatch: %d allowed %d limited", allowed, limited)
	}
	slices.Sort(times)
	metrics, err := prometheus.DefaultGatherer.Gather()
	check(t, err)
	observed := false
	for _, m := range metrics {
		if m.GetName() == "armory_iam_decision_seconds" {
			observed = true
		}
	}
	if !observed {
		t.Fatal("missing decision metrics")
	}
	t.Logf("requests=%d concurrency=8 ok=%d limited=%d rps=%.1f p50=%s p95=%s p99=%s", count, allowed, limited, float64(count)/elapsed.Seconds(), times[count/2], times[count*95/100], times[count*99/100])
}
