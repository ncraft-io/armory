package authing

import (
	"crypto/rand"
	"fmt"
	"time"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

// Device is a user-supplied display label. Recognition requires independent
// server-issued evidence bound to the account and its current security epoch.
type KnownDevice struct {
	ID        string `gorm:"primaryKey;size:64"`
	UserID    string `gorm:"index;size:128"`
	Version   int64
	ExpiresAt time.Time `gorm:"index"`
}

func (KnownDevice) TableName() string { return "auth_known_devices" }

type RiskPolicy struct {
	AdminTOTP             bool `json:"adminTOTP"`
	NewDeviceTOTP         bool `json:"newDeviceTOTP"`
	PasswordSMS           bool `json:"passwordSMS"`
	DeviceSeconds         int  `json:"deviceSeconds"`
	FailuresTOTP          int  `json:"failuresTOTP"`
	MaxFailures           int  `json:"maxFailures"`
	LockSeconds           int  `json:"lockSeconds"`
	ReauthenticateSeconds int  `json:"reauthenticateSeconds"`
}

type SMSDeployment struct {
	Domain      string `json:"domain"`
	Application string `json:"application"`
	Environment string `json:"environment"`
}

const (
	smsOnly     = "sms"
	passwordSMS = "password_sms"
)

func (c Config) risk() RiskPolicy {
	var p RiskPolicy
	if c.Risk != nil {
		p = *c.Risk
	}
	if p.MaxFailures == 0 {
		p.MaxFailures = 5
	}
	if p.LockSeconds == 0 {
		p.LockSeconds = 900
	}
	if p.DeviceSeconds == 0 {
		p.DeviceSeconds = 7 * 86400
	}
	return p
}

func (c Config) validateRisk() error {
	p := c.risk()
	if p.MaxFailures < 1 || p.MaxFailures > 5 || p.LockSeconds < 1 || p.LockSeconds > 86400 ||
		p.DeviceSeconds < 60 || p.DeviceSeconds > 30*86400 ||
		p.FailuresTOTP < 0 || p.FailuresTOTP >= p.MaxFailures ||
		p.ReauthenticateSeconds < 0 || p.ReauthenticateSeconds > 86400 ||
		p.ReauthenticateSeconds > 0 && p.ReauthenticateSeconds < 30 {
		return fmt.Errorf("invalid risk policy")
	}
	seen := map[string]bool{}
	for _, v := range c.Channels {
		if seen[v.Name] || !v.valid() {
			return fmt.Errorf("invalid delivery channel")
		}
		seen[v.Name] = true
	}
	if (p.PasswordSMS || len(c.SMSApplications) > 0) && !seen["sms"] {
		return fmt.Errorf("SMS policy requires SMS channel")
	}
	apps := map[SMSDeployment]bool{}
	for _, d := range c.SMSApplications {
		if d.Domain == "" || d.Application == "" || d.Environment == "" || d.Domain == "*" || d.Application == "*" || d.Environment == "*" || apps[d] || p.PasswordSMS || !c.DisableOTP {
			return fmt.Errorf("invalid SMS deployment")
		}
		apps[d] = true
	}
	return nil
}

func (c Config) smsAllowed(u *auth.User, s Scope) bool {
	if !u.Active || u.IsAdmin || !u.PhoneVerified || u.PhoneNumber == "" || s.EmployeeID == "" || s.Application == "" || !c.DisableOTP || c.risk().PasswordSMS {
		return false
	}
	for _, r := range c.Factors {
		// An explicit password requirement is never satisfied by SMS alone.
		if (r.Domain == "" || r.Domain == u.Domain) && (r.Company == "" || r.Company == s.CompanyID) && (r.Application == "" || r.Application == s.Application) && (r.Purpose == "" || r.Purpose == "login") {
			return false
		}
	}
	for _, entry := range c.SMSApplications {
		if entry.Domain == u.Domain && entry.Application == s.Application && entry.Environment == s.Environment {
			return true
		}
	}
	return false
}

func (m *Manager) knownDevice(tx *gorm.DB, u *auth.User, id string) (bool, error) {
	if id == "" {
		return false, nil
	}
	var n int64
	err := tx.Model(&KnownDevice{}).Where("id=? AND user_id=? AND version=? AND expires_at>?", id, u.Id, u.SessionVersion, time.Now()).Count(&n).Error
	return n == 1, err
}

func (m *Manager) loginLevel(tx *gorm.DB, u *auth.User, f *Flow) (string, error) {
	level, err := m.strength(tx, u, f.Scope, f.Purpose)
	if err != nil {
		return "", err
	}
	cfg := m.Config.risk()
	if f.Purpose == "activation" && (cfg.NewDeviceTOTP || cfg.PasswordSMS) {
		return passwordOTP, nil
	}
	if f.Purpose == "recovery" && (u.OtpSecret != "" || cfg.NewDeviceTOTP || cfg.PasswordSMS) {
		return passwordOTP, nil
	}
	if f.Purpose != "login" && f.Purpose != "sensitive" || level == passwordOTP {
		return level, nil
	}
	if cfg.NewDeviceTOTP {
		known, err := m.knownDevice(tx, u, f.DeviceDigest)
		if err != nil {
			return "", err
		}
		if !known {
			return passwordOTP, nil
		}
	}
	if cfg.FailuresTOTP > 0 {
		a, err := loadAttempt(tx, u.Id)
		if err != nil {
			return "", err
		}
		if a.Failures >= cfg.FailuresTOTP || !a.LockedUntil.IsZero() {
			return passwordOTP, nil
		}
	}
	if cfg.PasswordSMS {
		return passwordSMS, nil
	}
	return level, nil
}

func (m *Manager) rememberDevice(tx *gorm.DB, u *auth.User, f *Flow, out *auth.LogonUser) error {
	if !m.Config.risk().NewDeviceTOTP || f.Level != passwordOTP || f.OTPTime == nil || out.Token == "" {
		return nil
	}
	if err := tx.Where("expires_at <= ?", time.Now()).Delete(&KnownDevice{}).Error; err != nil {
		return err
	}
	known, err := m.knownDevice(tx, u, f.DeviceDigest)
	if err != nil {
		return err
	}
	if known {
		return nil
	}
	out.DeviceToken = rand.Text() + rand.Text()
	if err := tx.Create(&KnownDevice{ID: flowID(out.DeviceToken), UserID: u.Id, Version: u.SessionVersion, ExpiresAt: time.Now().Add(time.Duration(m.Config.risk().DeviceSeconds) * time.Second)}).Error; err != nil {
		return err
	}
	return Notify(tx, u.Id, "new_device", "inbox", u.Id)
}

func (m *Manager) badAttempt(tx *gorm.DB, a *LoginAttempt, now time.Time) error {
	p := m.Config.risk()
	a.Failures++
	if a.Failures >= p.MaxFailures {
		a.LockedUntil = now.Add(time.Duration(p.LockSeconds) * time.Second)
		a.Failures = 0
		if err := Notify(tx, a.UserID, "login_locked", "inbox", a.UserID); err != nil {
			return err
		}
	} else if a.Failures == p.FailuresTOTP {
		if err := Notify(tx, a.UserID, "login_risk", "inbox", a.UserID); err != nil {
			return err
		}
	}
	return tx.Save(a).Error
}
