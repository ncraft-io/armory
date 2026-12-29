package authing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"regexp"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

type Channel struct {
	From               string `json:"from,omitempty"`
	AccountEnv         string `json:"accountEnv,omitempty"`
	Name               string `json:"name"`
	Provider           string `json:"provider"`
	Template           string `json:"template"`
	Endpoint           string `json:"endpoint"`
	TokenEnv           string `json:"tokenEnv"`
	TTLSeconds         int    `json:"ttlSeconds"`
	MinIntervalSeconds int    `json:"minIntervalSeconds"`
	HourlyLimit        int    `json:"hourlyLimit"`
	TotalPerHour       int    `json:"totalPerHour"`
}

func (c Channel) valid() bool {
	if c.Name != "sms" && c.Name != "email" || c.Provider == "" || c.Template == "" || c.TTLSeconds < 30 || c.TTLSeconds > 600 || c.MinIntervalSeconds < 1 || c.MinIntervalSeconds >= c.TTLSeconds || c.HourlyLimit < 1 || c.TotalPerHour < c.HourlyLimit {
		return false
	}
	if c.Provider == "twilio" || c.Provider == "sendgrid" {
		return c.validVendor()
	}
	if c.From != "" || c.AccountEnv != "" {
		return false
	}
	if c.Provider == "injected" {
		return c.Endpoint == "" && c.TokenEnv == ""
	}
	u, err := url.Parse(c.Endpoint)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil && u.RawQuery == "" && u.Fragment == "" && c.TokenEnv != ""
}

type CodeSender interface {
	Send(context.Context, Channel, DeliveryMessage) error
}
type DeliveryMessage struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`
	Channel     string `json:"channel"`
	Template    string `json:"template"`
	Purpose     string `json:"purpose"`
	Destination string `json:"destination"`
	Code        string `json:"code"`
	TTLSeconds  int    `json:"ttlSeconds"`
}
type SecurityCode struct {
	ID                                         string `gorm:"primaryKey;size:64"`
	DeliveryID, Digest, AddressDigest, Channel string
	Ready                                      bool
	ExpiresAt                                  time.Time `gorm:"index"`
}

func (SecurityCode) TableName() string { return "auth_security_codes" }

type Delivery struct {
	ID                                              string `gorm:"primaryKey;size:64"`
	UserID                                          string `gorm:"index;size:128"`
	Channel, Purpose, Application, Provider, Status string
	CreateTime                                      time.Time `gorm:"index"`
}

func (Delivery) TableName() string { return "auth_deliveries" }

// Relay accepts an HTTPS URL and an environment variable name, never a secret
// in policy configuration. Do not log provider error strings or response bodies.
type relaySender struct{}

func (relaySender) Send(ctx context.Context, c Channel, msg DeliveryMessage) error {
	unavailable := core.NewUnavailableError("verification provider unavailable")
	key := os.Getenv(c.TokenEnv)
	if !c.valid() || c.Provider == "injected" || key == "" {
		return unavailable
	}
	if c.Provider == "twilio" || c.Provider == "sendgrid" {
		return sendVendor(ctx, c, msg, key, nil)
	}
	data, err := jsoniter.Marshal(msg)
	if err != nil {
		return unavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(data))
	if err != nil {
		return unavailable
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return unavailable
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return unavailable
	}
	return nil
}
func (c Config) channel(name string) (Channel, error) {
	for _, v := range c.Channels {
		if v.Name == name && v.valid() {
			return v, nil
		}
	}
	return Channel{}, core.NewUnavailableError("verification method unavailable")
}

var phonePattern = regexp.MustCompile("^\\+?[0-9]{6,15}$")

func (m *Manager) contactDigest(value string) string {
	h := hmac.New(sha256.New, m.JWT.Key)
	fmt.Fprintf(h, "armory-contact-v1\x00%s", value)
	return fmt.Sprintf("%x", h.Sum(nil))
}

// The new phone is resent in the body only at begin, delivery and commit.
// Neither plaintext nor a reversible address is needed in the pending flow.
func (m *Manager) destination(u *auth.User, f *Flow, candidate string) (string, error) {
	if (candidate != "") != (f.OriginalDigest != "") {
		return "", invalidFlow()
	}
	if f.OriginalDigest != "" {
		if f.Purpose != "verify_phone" || !u.PhoneVerified || f.OriginalDigest != m.contactDigest(u.PhoneNumber) || !phonePattern.MatchString(candidate) || m.contactDigest(candidate) != f.ContactDigest {
			return "", invalidFlow()
		}
		return candidate, nil
	}
	var value string
	switch {
	case f.Purpose == "verify_email":
		value = u.EmailAddress
		parsed, err := mail.ParseAddress(value)
		if err != nil || parsed.Address != value {
			return "", invalidFlow()
		}
	case f.Purpose == "verify_phone", (f.Purpose == "login" || f.Purpose == "sensitive") && u.PhoneVerified:
		value = u.PhoneNumber
		if !phonePattern.MatchString(value) {
			return "", invalidFlow()
		}
	default:
		return "", invalidFlow()
	}
	if f.ContactDigest == "" || f.ContactDigest != m.contactDigest(value) {
		return "", invalidFlow()
	}
	return value, nil
}

// The short code cannot be checked from a database snapshot alone. The flow
// ID is unique and the purpose, deployment and address are fixed by that flow.
func (m *Manager) codeDigest(f *Flow, code string) string {
	h := hmac.New(sha256.New, m.JWT.Key)
	fmt.Fprintf(h, "armory-code-v1\x00%s\x00%s\x00%s\x00%s", f.ID, f.Purpose, f.ContactDigest, code)
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (m *Manager) sendLimit(tx *gorm.DB, f *Flow, c Channel, now time.Time) error {
	var n int64
	if err := tx.Model(&Delivery{}).Where("user_id=? AND channel=? AND create_time>?", f.UserID, c.Name, now.Add(-time.Duration(c.MinIntervalSeconds)*time.Second)).Count(&n).Error; err != nil {
		return err
	}
	if n != 0 {
		return core.NewResourceExhaustedError("rate limited")
	}
	for _, key := range []string{"account/" + f.UserID, "contact/" + f.ContactDigest, "application/" + f.Domain + "/" + f.Application, "total"} {
		limit := c.TotalPerHour
		if key == "account/"+f.UserID || key == "contact/"+f.ContactDigest {
			limit = c.HourlyLimit
		}
		if _, err := credential.TakeQuota(tx, "send/"+c.Name+"/"+key, limit, now, time.Hour); err != nil {
			return err
		}
	}
	return nil
}

func (m *Manager) SendCode(ctx context.Context, in *auth.VerificationCodeInput) (*auth.AuthenticationStep, error) {
	if in == nil || in.FlowId == "" || len(in.FlowId) > 128 || in.Channel != "email" && in.Channel != "sms" {
		return nil, invalidFlow()
	}
	c, err := m.Config.channel(in.Channel)
	if err != nil {
		return nil, err
	}
	var msg DeliveryMessage
	var response *auth.AuthenticationStep
	anonymous := false
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		f, err := m.lockedFlow(tx, flowID(in.FlowId), false)
		if err != nil {
			return err
		}
		if f.Next != in.Channel || len(in.Destination) > 16 || (in.Destination != "") != (f.OriginalDigest != "") {
			return invalidFlow()
		}
		response = step(f, in.FlowId)
		anonymous = f.PasswordTime == nil && f.OwnerSession == "" && f.Next == "sms"
		if anonymous {
			response.Purpose = ""
		}
		u, err := m.accountFor(tx, f)
		if err != nil {
			return err
		}
		if f.Purpose == "login" || f.Purpose == "sensitive" {
			level, err := m.loginLevel(tx, u, f)
			if err != nil {
				return err
			}
			if anonymous {
				if f.Level != smsOnly || level != passwordOnly || !m.Config.smsAllowed(u, f.Scope) {
					return invalidFlow()
				}
			} else if f.Level != passwordSMS || level != passwordSMS {
				return invalidFlow()
			}
			if f.Application != "" {
				d, err := LoadDirectory(tx, f.Domain, true)
				if err != nil {
					return err
				}
				if _, _, jobs := d.Resolve(u, f.Scope); len(jobs) == 0 {
					return invalidFlow()
				}
			}
		}
		value, err := m.destination(u, f, in.Destination)
		if err != nil {
			return err
		}
		attempt, err := loadAttempt(tx, u.Id)
		if err != nil {
			return err
		}
		now := time.Now()
		if now.Before(attempt.LockedUntil) {
			return invalidFlow()
		}
		if err := m.sendLimit(tx, f, c, now); err != nil {
			return err
		}
		var prior SecurityCode
		err = tx.First(&prior, "id=?", f.ID).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		pending := SecurityCode{ID: f.ID, DeliveryID: rand.Text(), AddressDigest: f.ContactDigest, Channel: c.Name, ExpiresAt: minTime(f.ExpiresAt, now.Add(time.Duration(c.TTLSeconds)*time.Second))}
		msg = DeliveryMessage{ID: pending.DeliveryID, Channel: c.Name, Provider: c.Provider, Template: c.Template, Purpose: f.Purpose, Destination: value, TTLSeconds: int(pending.ExpiresAt.Sub(now) / time.Second)}
		for pending.Digest == "" || pending.Digest == prior.Digest {
			n, err := rand.Int(rand.Reader, big.NewInt(100000000))
			if err != nil {
				return err
			}
			msg.Code = fmt.Sprintf("%08d", n.Int64())
			pending.Digest = m.codeDigest(f, msg.Code)
		}
		// Commit invalidation before external I/O. Only the latest accepted
		// delivery may be made usable. The attempt counter lives on the flow.
		if err := tx.Save(&pending).Error; err != nil {
			return err
		}
		if err := tx.Where("expires_at <= ?", now).Delete(&SecurityCode{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&Delivery{ID: msg.ID, UserID: u.Id, Channel: c.Name, Purpose: f.Purpose, Application: f.Application, Provider: c.Provider, Status: "sending", CreateTime: now}).Error; err != nil {
			return err
		}
		return record(tx, AuditEvent{ActorID: u.Id, Domain: u.Domain, Application: f.Application, Operation: "send_code", TargetID: msg.ID, Outcome: "pending", Reason: c.Name})
	})
	if err != nil {
		if anonymous && (core.IsUnauthenticatedError(err) || core.IsResourceExhaustedError(err)) {
			return response, nil
		}
		return nil, err
	}
	sender := m.Sender
	if sender == nil {
		sender = relaySender{}
	}
	sendCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	started := time.Now()
	failed := sender.Send(sendCtx, c, msg) != nil
	cancel()
	// A lost owner connection must not prevent recording delivery status.
	updateCtx, done := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer done()
	status := "accepted"
	if failed {
		status = "provider_failed"
		if errors.Is(sendCtx.Err(), context.DeadlineExceeded) {
			status = "provider_timeout"
		}
	}
	codeSeconds.WithLabelValues(c.Name, status).Observe(time.Since(started).Seconds())
	err = m.Transaction(updateCtx, func(tx *gorm.DB) error {
		if !failed {
			result := tx.Model(&SecurityCode{}).Where("id=? AND delivery_id=? AND expires_at>?", flowID(in.FlowId), msg.ID, time.Now()).UpdateColumn("ready", true)
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected != 1 {
				status = "superseded"
			}
		}
		return tx.Model(&Delivery{}).Where("id=?", msg.ID).UpdateColumn("status", status).Error
	})
	if err != nil {
		return nil, DBError(err)
	}
	if status != "accepted" && !anonymous {
		return nil, core.NewUnavailableError("verification provider unavailable")
	}
	return response, nil
}

func (m *Manager) consumeCode(tx *gorm.DB, u *auth.User, f *Flow, code string, now time.Time) (bool, error) {
	if len(code) != 8 {
		return false, nil
	}
	if f.OriginalDigest != "" {
		if f.Purpose != "verify_phone" || !u.PhoneVerified || f.OriginalDigest != m.contactDigest(u.PhoneNumber) {
			return false, nil
		}
	} else if _, err := m.destination(u, f, ""); err != nil {
		return false, nil
	}
	result := tx.Where("id=? AND address_digest=? AND channel=? AND ready=? AND expires_at>? AND digest=?", f.ID, f.ContactDigest, f.Next, true, now, m.codeDigest(f, code)).Delete(&SecurityCode{})
	return result.RowsAffected == 1, result.Error
}
