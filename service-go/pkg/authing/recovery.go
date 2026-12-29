package authing

import (
	"context"
	"crypto/rand"
	"regexp"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

type RecoveryCode struct {
	ID        string `gorm:"primaryKey;size:64"`
	UserID    string `gorm:"index;size:128"`
	Kind      string
	ExpiresAt time.Time `gorm:"index"`
}

func (RecoveryCode) TableName() string { return "auth_recovery_codes" }

var caseNumber = regexp.MustCompile("^[A-Za-z0-9_-]{8,96}$")

func validFactor(name string) bool {
	switch name {
	case "verify_phone", "verify_email", "replace_totp", "remove_totp":
		return true
	}
	return false
}

func createRecoveryCodes(tx *gorm.DB, u *auth.User, kind string, count int, ttl time.Duration) (*auth.RecoveryCodes, error) {
	if err := tx.Where("(user_id=? AND kind=?) OR expires_at<=?", u.Id, kind, time.Now()).Delete(&RecoveryCode{}).Error; err != nil {
		return nil, err
	}
	expires := time.Now().Add(ttl)
	out := &auth.RecoveryCodes{ExpireTime: core.FromTime(expires)}
	for range count {
		code := rand.Text()
		if err := tx.Create(&RecoveryCode{ID: flowID(code), UserID: u.Id, Kind: kind, ExpiresAt: expires}).Error; err != nil {
			return nil, err
		}
		out.Codes = append(out.Codes, code)
	}
	return out, nil
}
func (m *Manager) IssueRecoveryCodes(ctx context.Context, in *auth.RecoveryCodesInput) (*auth.RecoveryCodes, error) {
	if in == nil {
		return nil, invalidFlow()
	}
	var out *auth.RecoveryCodes
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		if err := m.consumeStep(tx, p, in.Proof, "", "issue_recovery_codes", p.User.Id, ""); err != nil {
			return err
		}
		var err error
		out, err = createRecoveryCodes(tx, p.User, "recovery_code", 8, 365*24*time.Hour)
		if err != nil {
			return err
		}
		if err := Notify(tx, p.User.Id, "recovery_codes_changed", "inbox", p.User.Id); err != nil {
			return err
		}
		return RecordChange(tx, "issue_recovery_codes", p.User.Id)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// The reviewer never receives the user's existing codes. A case-specific
// approval creates a separate short-lived grant for recovery only.
func (m *Manager) ApproveRecovery(ctx context.Context, in *auth.RecoveryApproval) (*auth.RecoveryCodes, error) {
	if in == nil || !caseNumber.MatchString(in.CaseId) || len(in.UserId) > 128 || in.UserId == "" {
		return nil, invalidFlow()
	}
	var out *auth.RecoveryCodes
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		if !p.User.IsAdmin || p.User.Id == in.UserId {
			return agentDenied()
		}
		var subject auth.User
		if err := locked(tx).First(&subject, "id=? AND domain=?", in.UserId, p.User.Domain).Error; err != nil {
			return requiredRow(err)
		}
		if subject.IsAdmin || !subject.Active || subject.Locked || subject.Disabled {
			return agentDenied()
		}
		if err := m.consumeStep(tx, p, in.Proof, "", "approve_recovery", in.UserId+"@"+in.CaseId, ""); err != nil {
			return err
		}
		var err error
		out, err = createRecoveryCodes(tx, &subject, "manual", 1, 10*time.Minute)
		if err != nil {
			return err
		}
		if err := Notify(tx, subject.Id, "recovery_approved", "inbox", subject.Id); err != nil {
			return err
		}
		return RecordChange(tx, "approve_recovery", subject.Id+"@"+in.CaseId)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func consumeRecovery(tx *gorm.DB, f *Flow, code string, now time.Time) (bool, error) {
	if f.Purpose != "recovery" || !f.RecoverActive || code == "" {
		return false, nil
	}
	result := tx.Where("id=? AND user_id=? AND kind=? AND expires_at>?", flowID(code), f.UserID, f.Next, now).Delete(&RecoveryCode{})
	return result.RowsAffected == 1, result.Error
}

// Keep unused high-entropy personal codes independent. Revoke the temporary
// approval, device recognizers, sessions and agents on each verified recovery.
func revokeForRecovery(tx *gorm.DB, id string) error {
	if err := RevokeSessions(tx, id); err != nil {
		return err
	}
	if err := tx.Where("user_id=? AND kind=?", id, "manual").Delete(&RecoveryCode{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id=?", id).Delete(&KnownDevice{}).Error; err != nil {
		return err
	}
	return revokeAgent(tx, agentToken{UserID: id}, false)
}

func (m *Manager) BeginSecurityFactor(ctx context.Context, in *auth.SecurityFactorInput) (*auth.AuthenticationStep, error) {
	if in == nil || !validFactor(in.Factor) || in.Destination != "" && (in.Factor != "verify_phone" || !phonePattern.MatchString(in.Destination)) {
		return nil, invalidFlow()
	}
	var out *auth.AuthenticationStep
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		if err := m.consumeStep(tx, p, in.Proof, "", "security_factor", in.Factor, ""); err != nil {
			return err
		}
		u := p.User
		ref := rand.Text()
		now := time.Now()
		f := &Flow{ID: flowID(ref), Domain: u.Domain, UserID: u.Id, AccountVersion: u.SessionVersion, Purpose: in.Factor, PolicyVersion: m.Config.version(), OwnerSession: p.Session.ID, ExpiresAt: minTime(p.Session.ExpiresAt, now.Add(time.Duration(m.Config.FlowSeconds)*time.Second)), PasswordTime: &now}
		var setup *auth.TOTP
		var err error
		switch in.Factor {
		case "verify_phone", "verify_email":
			f.Next, f.ContactDigest = "email", m.contactDigest(u.EmailAddress)
			if in.Factor == "verify_phone" {
				f.Next, f.ContactDigest = "sms", m.contactDigest(u.PhoneNumber)
				if in.Destination != "" {
					if !u.PhoneVerified || u.PhoneNumber == in.Destination {
						return invalidFlow()
					}
					f.OriginalDigest, f.ContactDigest = f.ContactDigest, m.contactDigest(in.Destination)
				}
			}
			if _, err = m.Config.channel(f.Next); err != nil {
				return err
			}
			if _, err = m.destination(u, f, in.Destination); err != nil {
				return err
			}
		case "replace_totp":
			f.Next, f.Level = "totp", passwordOTP
			f.PendingSecret, setup, err = enroll(u)
			if err != nil {
				return err
			}
		case "remove_totp":
			if !m.mayRemoveTOTP(u) {
				return agentDenied()
			}
			f.Next = "complete"
		}
		if err = tx.Where("user_id=? AND purpose=?", u.Id, in.Factor).Delete(&Flow{}).Error; err != nil {
			return err
		}
		if err = tx.Create(f).Error; err != nil {
			return err
		}
		out = step(f, ref)
		out.Totp = setup
		return RecordChange(tx, "begin_security_factor", in.Factor)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
func (m *Manager) mayRemoveTOTP(u *auth.User) bool {
	cfg := m.Config.risk()
	if u.OtpSecret == "" || !m.Config.DisableOTP || u.IsAdmin || cfg.NewDeviceTOTP || cfg.FailuresTOTP > 0 {
		return false
	}
	for _, r := range m.Config.Factors {
		if (r.Domain == "" || r.Domain == u.Domain) && len(r.Allowed) == 1 && r.Allowed[0] == passwordOTP {
			return false
		}
	}
	return true
}

func (m *Manager) finishSecurityFactor(tx *gorm.DB, u *auth.User, f *Flow, candidate string) error {
	switch f.Purpose {
	case "verify_email", "verify_phone":
		if f.OTPTime == nil {
			return invalidFlow()
		}
		if _, err := m.destination(u, f, candidate); err != nil {
			return err
		}
		col := "email_verified"
		if f.Purpose == "verify_phone" {
			col = "phone_verified"
			u.PhoneVerified = true
		} else {
			u.EmailVerified = true
		}
		if f.OriginalDigest != "" {
			old := u.PhoneNumber
			u.PhoneNumber = candidate
			if err := SyncIdentities(tx, u); err != nil {
				return err
			}
			if err := tx.Model(u).Updates(map[string]any{"phone_number": candidate, "phone_verified": true, "update_time": core.Now()}).Error; err != nil {
				return err
			}
			if err := Notify(tx, u.Id, "contact_changed", "phone", old); err != nil {
				return err
			}
			if err := RevokeUser(tx, u.Id); err != nil {
				return err
			}
		} else if err := tx.Model(u).UpdateColumn(col, true).Error; err != nil {
			return err
		}
	case "replace_totp", "remove_totp":
		if f.Purpose == "remove_totp" && !m.mayRemoveTOTP(u) || f.Purpose == "replace_totp" && (f.PendingSecret == "" || f.OTPTime == nil) {
			return invalidFlow()
		}
		if err := tx.Model(u).UpdateColumn("otp_secret", f.PendingSecret).Error; err != nil {
			return err
		}
		if err := RevokeUser(tx, u.Id); err != nil {
			return err
		}
	default:
		return invalidFlow()
	}
	if err := Notify(tx, u.Id, f.Purpose, "inbox", u.Id); err != nil {
		return err
	}
	return record(tx, AuditEvent{Domain: u.Domain, ActorID: u.Id, Operation: f.Purpose, TargetID: u.Id, Outcome: "success"})
}
