package authing

import (
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// These labels come only from the compiled contract and fixed result codes.
// Never attach caller IDs, tokens, addresses, request bodies or SQL.
var decisionSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "armory_iam_decision_seconds", Help: "Time observed at the IAM enforcement boundary.",
	Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2, 5, 10},
}, []string{"method", "outcome"})

var codeSeconds = promauto.NewHistogramVec(prometheus.HistogramOpts{
	Name: "armory_iam_code_seconds", Help: "Code delivery attempts up to provider acceptance.",
}, []string{"channel", "outcome"})

func observeDecision(method string, start time.Time, failure error) {
	outcome := "ok"
	if failure != nil {
		switch {
		case core.IsResourceExhaustedError(failure):
			outcome = "limited"
		case core.IsUnavailableError(failure):
			outcome = "unavailable"
		case core.IsPermissionDeniedError(failure), core.IsUnauthenticatedError(failure):
			outcome = "denied"
		default:
			outcome = "failed"
		}
	}
	decisionSeconds.WithLabelValues(method, outcome).Observe(time.Since(start).Seconds())
}
