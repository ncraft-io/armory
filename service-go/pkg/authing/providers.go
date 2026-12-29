package authing

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
)

var (
	accountSID    = regexp.MustCompile(`^AC[0-9a-fA-F]{32}$`)
	messagingSID  = regexp.MustCompile(`^MG[0-9a-fA-F]{32}$`)
	contentSID    = regexp.MustCompile(`^HX[0-9a-fA-F]{32}$`)
	emailTemplate = regexp.MustCompile(`^d-[0-9a-fA-F]{32}$`)
	variableName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

func (c Channel) validVendor() bool {
	if c.Endpoint != "" || !variableName.MatchString(c.TokenEnv) {
		return false
	}
	switch c.Provider {
	case "twilio":
		return c.Name == "sms" && messagingSID.MatchString(c.From) && contentSID.MatchString(c.Template) && variableName.MatchString(c.AccountEnv)
	case "sendgrid":
		sender, err := mail.ParseAddress(c.From)
		return c.Name == "email" && err == nil && sender.Address == c.From && emailTemplate.MatchString(c.Template) && c.AccountEnv == ""
	}
	return false
}

// Direct providers use fixed origins. Only the short-lived code and expiry
// enter the vendor template. Do not retry ambiguous sends or log responses.
func sendVendor(ctx context.Context, c Channel, msg DeliveryMessage, secret string, transport http.RoundTripper) error {
	unavailable := core.NewUnavailableError("verification provider unavailable")
	if !c.validVendor() || strings.TrimSpace(secret) == "" || msg.Channel != c.Name || msg.Code == "" || msg.Destination == "" {
		return unavailable
	}
	var req *http.Request
	var err error
	if c.Provider == "twilio" {
		account := os.Getenv(c.AccountEnv)
		if !accountSID.MatchString(account) {
			return unavailable
		}
		variables, _ := jsoniter.MarshalToString(map[string]string{"1": msg.Code})
		form := url.Values{"To": {msg.Destination}, "MessagingServiceSid": {c.From}, "ContentSid": {c.Template}, "ContentVariables": {variables}}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, "https://api.twilio.com/2010-04-01/Accounts/"+account+"/Messages.json", strings.NewReader(form.Encode()))
		if err != nil {
			return unavailable
		}
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(account, secret)
	} else {
		payload, err := jsoniter.Marshal(map[string]any{"from": map[string]string{"email": c.From}, "template_id": c.Template,
			"personalizations": []any{map[string]any{"to": []any{map[string]string{"email": msg.Destination}}, "dynamic_template_data": map[string]any{"code": msg.Code, "ttlSeconds": msg.TTLSeconds}}}})
		if err != nil {
			return unavailable
		}
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, "https://api.sendgrid.com/v3/mail/send", bytes.NewReader(payload))
		if err != nil {
			return unavailable
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+secret)
	}
	client := http.Client{Timeout: 5 * time.Second, Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return unavailable
	}
	defer resp.Body.Close()
	if c.Provider == "sendgrid" {
		if resp.StatusCode != http.StatusAccepted {
			return unavailable
		}
		return nil
	}
	var result struct {
		SID    string `json:"sid"`
		Status string `json:"status"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32769))
	if err != nil || resp.StatusCode != http.StatusCreated || len(raw) > 32768 || jsoniter.Unmarshal(raw, &result) != nil || result.SID == "" {
		return unavailable
	}
	switch result.Status {
	case "accepted", "queued", "sending", "sent", "delivered":
		return nil
	}
	return unavailable
}
