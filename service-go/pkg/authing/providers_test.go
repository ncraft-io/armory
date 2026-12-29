package authing

import (
	"io"
	"net/http"
	"strings"
	"testing"

	jsoniter "github.com/json-iterator/go"
)

type vendorTransport func(*http.Request) (*http.Response, error)

func (f vendorTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestVendorAcceptance(t *testing.T) {
	suffix := strings.Repeat("0", 32)
	t.Setenv("IAM_ACCOUNT", "AC"+suffix)
	for _, c := range []Channel{
		{Provider: "twilio", Name: "sms", Template: "HX" + suffix, From: "MG" + suffix, AccountEnv: "IAM_ACCOUNT", TokenEnv: "IAM_TOKEN"},
		{Provider: "sendgrid", Name: "email", Template: "d-" + suffix, From: "no-reply@example.invalid", TokenEnv: "IAM_TOKEN"},
	} {
		c.HourlyLimit, c.MinIntervalSeconds, c.TotalPerHour, c.TTLSeconds = 3, 30, 6, 120
		if !c.valid() {
			t.Fatal(c.Provider)
		}
		msg := DeliveryMessage{Channel: c.Name, Destination: "person@example.invalid", Code: "234567", TTLSeconds: 120}
		if c.Name == "sms" {
			msg.Destination = "+15555550123"
		}
		for _, status := range []int{201, 202, 307, 429, 500} {
			calls := 0
			transport := vendorTransport(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.Method != "POST" || r.URL.Scheme != "https" || r.URL.RawQuery != "" {
					t.Fatal("invalid vendor request")
				}
				if c.Name == "sms" {
					user, key, _ := r.BasicAuth()
					if r.URL.Host != "api.twilio.com" || user != "AC"+suffix || key != "fixture" || r.ParseForm() != nil || r.Form.Get("ContentVariables") != `{"1":"234567"}` || r.Form.Get("To") != msg.Destination {
						t.Fatal("invalid SMS payload")
					}
				} else {
					var body struct {
						Template         string `json:"template_id"`
						Personalizations []struct {
							Data map[string]any `json:"dynamic_template_data"`
						} `json:"personalizations"`
					}
					if r.URL.Host != "api.sendgrid.com" || r.Header.Get("Authorization") != "Bearer fixture" || jsoniter.NewDecoder(r.Body).Decode(&body) != nil || body.Template != c.Template || len(body.Personalizations) != 1 || body.Personalizations[0].Data["code"] != msg.Code {
						t.Fatal("invalid email payload")
					}
				}
				return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://elsewhere.invalid"}}, Body: io.NopCloser(strings.NewReader(`{"status":"queued","sid":"SMtest","detail":"private-marker"}`))}, nil
			})
			err := sendVendor(t.Context(), c, msg, "fixture", transport)
			if (err == nil) != (c.Name == "sms" && status == 201 || c.Name == "email" && status == 202) || calls != 1 || err != nil && strings.Contains(err.Error(), "private-marker") {
				t.Fatal(status, err)
			}
		}
		c.Endpoint = "https://elsewhere.invalid"
		if c.valid() {
			t.Fatal("vendor credentials redirectable")
		}
	}
}
