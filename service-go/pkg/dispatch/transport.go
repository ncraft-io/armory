// Package dispatch delivers committed IAM outbox rows. No network operation
// runs inside the transaction that changes a user's privileges.
package dispatch

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
)

type Deployment struct {
	Domain      string `json:"domain,omitempty"`
	CompanyID   string `json:"companyId,omitempty"`
	Application string `json:"application,omitempty"`
	Environment string `json:"environment,omitempty"`
}
type Route struct {
	Channel string `json:"channel"`
	Deployment
}
type Endpoint struct {
	Route
	URL      string `json:"url"`
	TokenEnv string `json:"tokenEnv"`
}
type Message struct {
	ID string `json:"id"`
	Route
	Audit        *auth.AuditEntry        `json:"audit,omitempty"`
	AuditDomain  string                  `json:"auditDomain,omitempty"`
	Kind         string                  `json:"kind,omitempty"`
	UserID       string                  `json:"userId,omitempty"`
	Destination  string                  `json:"destination,omitempty"`
	EmployeeID   string                  `json:"employeeId,omitempty"`
	ChangeID     string                  `json:"changeId,omitempty"`
	Released     []authing.ReleasedClaim `json:"released,omitempty"`
	ReleaseCount int64                   `json:"releaseCount,omitempty"`
	Reconcile    bool                    `json:"reconcile,omitempty"`
}

func (m Message) Key() string { return m.Channel + "/" + m.ID }

type Receipt struct {
	Key       string `json:"key"`
	Committed bool   `json:"committed"`
}
type Worker struct {
	endpoints map[Route]Endpoint
	client    *http.Client
	now       func() time.Time
}

var strict = jsoniter.Config{DisallowUnknownFields: true}.Froze()
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
var badRoute = errors.New("invalid or duplicate IAM delivery route")

func (r Route) valid() bool {
	switch r.Channel {
	case "audit", "email", "phone", "operator":
		return r.Deployment == (Deployment{})
	case "application":
		for _, id := range []string{r.Domain, r.CompanyID, r.Application, r.Environment} {
			if strings.TrimSpace(id) == "" || strings.Contains(id, "*") {
				return false
			}
		}
		return true
	}
	return false
}

func New(raw []byte) (*Worker, error) {
	var config struct {
		Routes []Endpoint `json:"routes"`
	}
	if len(raw) > 1<<20 || strict.Unmarshal(raw, &config) != nil || config.Routes == nil {
		return nil, badRoute
	}
	w := &Worker{endpoints: map[Route]Endpoint{}, now: time.Now, client: &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	for _, r := range config.Routes {
		u, err := url.Parse(r.URL)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || !r.Route.valid() || !envName.MatchString(r.TokenEnv) {
			return nil, badRoute
		}
		if _, ok := w.endpoints[r.Route]; ok {
			return nil, badRoute
		}
		w.endpoints[r.Route] = r
	}
	return w, nil
}

// Only bounded codes are persisted. Do not return provider responses,
// addresses, bearer credentials or raw transport errors to the operator.
func (w *Worker) send(ctx context.Context, m Message) string {
	endpoint, ok := w.endpoints[m.Route]
	if !ok {
		return "no_route"
	}
	secret := os.Getenv(endpoint.TokenEnv)
	if strings.TrimSpace(secret) == "" {
		return "missing_token"
	}
	data, err := jsoniter.Marshal(m)
	if err != nil || len(data) > 8<<20 {
		return "invalid_payload"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint.URL, bytes.NewReader(data))
	if err != nil {
		return "request"
	}
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", m.Key())
	resp, err := w.client.Do(req)
	if err != nil {
		return "unavailable"
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "rejected"
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1025))
	var ack Receipt
	if err != nil || len(raw) > 1024 || strict.Unmarshal(raw, &ack) != nil || !ack.Committed || ack.Key != m.Key() {
		return "unconfirmed"
	}
	return ""
}
