package authing

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"image/png"
	"sync"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/pquerna/otp/totp"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Only a digest of the opaque reference is persisted. Neither the password nor
// a submitted code is retained. Pending enrollment is confined to this flow.
type Flow struct {
	RecoverActive, AllowTOTP                                  bool
	DeviceDigest, ContactDigest, OriginalDigest, OwnerSession string

	ID                                                  string `gorm:"primaryKey;size:64"`
	Scope                                               `gorm:"embedded"`
	UserID                                              string `gorm:"index;size:128"`
	Domain, Purpose, Device, PolicyVersion, Level, Next string
	AccountVersion                                      int64
	Attempts                                            int
	ExpiresAt                                           time.Time `gorm:"index"`
	PasswordTime, OTPTime                               *time.Time
	PendingSecret                                       string
	Legacy                                              bool
}

func (Flow) TableName() string { return "auth_flows" }

type UsedOTP struct {
	ID        string    `gorm:"primaryKey;size:64"`
	ExpiresAt time.Time `gorm:"index"`
}

func (UsedOTP) TableName() string { return "auth_used_otp" }

type Recovery struct {
	UserID string `gorm:"primaryKey;size:128"`
}

func (Recovery) TableName() string { return "auth_recoveries" }

func invalidFlow() error       { return core.NewUnauthenticatedError("invalid credentials or flow") }
func flowID(ref string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(ref))) }

// Only the internal activation adapter passes the stored digest directly.
// Public requests always use an opaque, case-sensitive reference.
func flowKey(ref string, legacy bool) string {
	if legacy {
		return ref
	}
	return flowID(ref)
}
func step(f *Flow, ref string) *auth.AuthenticationStep {
	out := &auth.AuthenticationStep{FlowId: ref, NextFactor: f.Next, ExpireTime: core.FromTime(f.ExpiresAt), Purpose: f.Purpose}
	if f.Next != "complete" {
		out.Methods = []string{f.Next}
	}
	if f.Next == "sms" && f.Level == passwordSMS && f.AllowTOTP {
		out.Methods = append(out.Methods, "totp")
	}
	return out
}

func (m *Manager) Begin(ctx context.Context, in *auth.BeginAuthenticationInput, legacy bool) (*auth.AuthenticationStep, error) {
	if in == nil || len(in.DeviceToken) > 128 || in.User == "" || len(in.User) > 256 || len(in.Domain) > 128 || len(in.Device) > 96 || len(in.EmployeeId) > 191 || len(in.Application) > 191 || len(in.Environment) > 191 {
		return nil, invalidFlow()
	}
	switch in.Purpose {
	case "", "login", "activation", "recovery", "sensitive":
	default:
		return nil, invalidFlow()
	}
	ref := rand.Text()
	f := &Flow{ID: flowID(ref), Domain: in.Domain, Device: in.Device, PolicyVersion: m.Config.version(), Next: "password", Legacy: legacy, ExpiresAt: time.Now().Add(time.Duration(m.Config.FlowSeconds) * time.Second)}
	if in.DeviceToken != "" {
		f.DeviceDigest = flowID(in.DeviceToken)
	}
	switch in.Method {
	case "", "password":
	case "sms":
		if legacy || in.Purpose != "" && in.Purpose != "login" || in.Application == "" || in.EmployeeId == "" || in.Environment == "" {
			return nil, invalidFlow()
		}
		f.Next = "sms"
	case "recovery_code", "manual":
		if legacy || in.Purpose != "recovery" || in.Application != "" || in.EmployeeId != "" || in.Environment != "" {
			return nil, invalidFlow()
		}
		f.Next = in.Method
		f.RecoverActive = true
	default:
		return nil, invalidFlow()
	}
	u, err := m.identity(ctx, in.Domain, in.User, in.Type)
	if err != nil && !core.IsUnauthenticatedError(err) && !core.IsInvalidArgumentError(err) {
		return nil, err
	}
	err = m.Transaction(ctx, func(tx *gorm.DB) error {
		if u != nil {
			f.UserID, f.AccountVersion = u.Id, u.SessionVersion
			f.Purpose = "login"
			if f.RecoverActive {
				f.Purpose = "recovery"
				if !u.Active || in.Method == "manual" && u.IsAdmin {
					f.UserID = ""
				}
			} else if !u.Active {
				f.Purpose = "activation"
				var n int64
				if err := tx.Model(&Recovery{}).Where("user_id = ?", u.Id).Count(&n).Error; err != nil {
					return err
				}
				if n != 0 {
					f.Purpose = "recovery"
				}
			} else if in.Purpose == "sensitive" {
				f.Purpose = "sensitive"
			}
			if in.Purpose != "" && in.Purpose != f.Purpose {
				f.UserID = ""
			}
			if in.Application != "" || in.Environment != "" || in.EmployeeId != "" {
				d, err := LoadDirectory(tx, u.Domain, false)
				if err != nil {
					return err
				}
				e, a := FindID(d.Employees, in.EmployeeId), d.App(in.Application, in.Environment)
				if a == nil || e == nil || e.UserId != u.Id || f.Purpose != "login" || len(d.AdmittedJobs(e, a)) == 0 {
					f.UserID = ""
				} else {
					f.Scope = Scope{EmployeeID: e.Id, CompanyID: e.CompanyId, Application: a.Id, Environment: a.Environment, Service: a.Service, Audience: a.Audience}
				}
			}
			f.Level, err = m.loginLevel(tx, u, f)
			if in.Method == "sms" {
				if f.Level != passwordOnly || !m.Config.smsAllowed(u, f.Scope) {
					f.UserID = ""
				}
				f.Level = smsOnly
				f.ContactDigest = m.contactDigest(u.PhoneNumber)
			}
			if err != nil {
				return err
			}
		}
		if err := tx.Where("expires_at <= ?", time.Now()).Delete(&UsedOTP{}).Error; err != nil {
			return err
		}
		if err := tx.Where("expires_at <= ?", time.Now()).Delete(&Flow{}).Error; err != nil {
			return err
		}
		return tx.Create(f).Error
	})
	if err != nil {
		return nil, err
	}
	if legacy {
		ref = f.ID
	}
	out := step(f, ref)
	// Do not reveal existence, activation state, or the account's methods here.
	out.Purpose = ""
	return out, nil
}

func (m *Manager) lockedFlow(tx *gorm.DB, key string, legacy bool) (*Flow, error) {
	var f Flow
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND legacy = ? AND expires_at > ? AND attempts < ?", key, legacy, time.Now(), m.Config.risk().MaxFailures).First(&f).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, invalidFlow()
	}
	if err != nil {
		return nil, err
	}
	if f.PolicyVersion != m.Config.version() {
		return nil, invalidFlow()
	}
	return &f, nil
}
func (m *Manager) accountFor(tx *gorm.DB, f *Flow) (*auth.User, error) {
	var u auth.User
	if f.UserID == "" {
		return nil, invalidFlow()
	}
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ? AND domain = ?", f.UserID, f.Domain).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, invalidFlow()
	}
	if err != nil {
		return nil, err
	}
	if u.Disabled || u.Locked || u.SessionVersion != f.AccountVersion || u.Active != (f.Purpose == "login" || f.Purpose == "sensitive" || f.RecoverActive || validFactor(f.Purpose)) {
		return nil, invalidFlow()
	}
	if validFactor(f.Purpose) {
		var owner Session
		err := locked(tx).Where("id=? AND user_id=? AND version=? AND purpose=? AND expires_at>?", f.OwnerSession, u.Id, u.SessionVersion, "access", time.Now()).First(&owner).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidFlow()
		}
		if err != nil {
			return nil, err
		}
		if owner.Application != "" {
			return nil, invalidFlow()
		}
		if err := m.checkStrength(tx, &u, owner.Scope, owner.Proof); err != nil {
			return nil, err
		}
	}
	enabled, err := CheckDomain(tx, u.Domain)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, invalidFlow()
	}
	return &u, nil
}

var dummyUser = sync.OnceValue(func() *auth.User {
	hash, _ := auth.HashPassword(rand.Text())
	return &auth.User{Password: hash, PasswordAlgorithm: "argon2id"}
})

func enroll(u *auth.User) (string, *auth.TOTP, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "Armory", AccountName: u.Name})
	if err != nil {
		return "", nil, err
	}
	img, err := key.Image(200, 200)
	if err != nil {
		return "", nil, err
	}
	var buf bytes.Buffer
	if err = png.Encode(&buf, img); err != nil {
		return "", nil, err
	}
	return key.Secret(), &auth.TOTP{QrCode: base64.StdEncoding.EncodeToString(buf.Bytes())}, nil
}

// Unique insertion is shared by all purposes and both login protocols.
func consumeOTP(tx *gorm.DB, user, secret, code string, now time.Time) (bool, error) {
	if secret == "" || len(code) != 6 {
		return false, nil
	}
	for _, delta := range []int{0, -1, 1} {
		at := now.Add(time.Duration(delta) * 30 * time.Second)
		expected, err := totp.GenerateCode(secret, at)
		if err != nil || expected != code {
			continue
		}
		// Honor the prior generation's replay markers while allowing a newly
		// bound authenticator to be confirmed in the same time window.
		var legacy int64
		if err := tx.Model(&UsedOTP{}).Where("id=?", IdentityID(user, "totp", fmt.Sprint(at.Unix()/30))).Count(&legacy).Error; err != nil {
			return false, err
		}
		if legacy > 0 {
			return false, nil
		}
		key := IdentityID(user, "totp", flowID(secret)+"/"+fmt.Sprint(at.Unix()/30))
		create := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&UsedOTP{ID: key, ExpiresAt: now.Add(3 * time.Minute)})
		return create.RowsAffected == 1, create.Error
	}
	return false, nil
}
func loadAttempt(tx *gorm.DB, id string) (*LoginAttempt, error) {
	v := &LoginAttempt{UserID: id}
	err := tx.First(v, "user_id = ?", id).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return v, nil
}

func (m *Manager) VerifyStep(ctx context.Context, in *auth.VerifyAuthenticationInput, legacy bool) (*auth.AuthenticationStep, error) {
	if in == nil || len(in.FlowId) > 128 || len(in.Secret) > 1024 {
		return nil, invalidFlow()
	}
	var out *auth.AuthenticationStep
	var rejected bool
	err := m.Transaction(ctx, func(tx *gorm.DB) error {
		f, err := m.lockedFlow(tx, flowKey(in.FlowId, legacy), legacy)
		if err != nil {
			return err
		}
		alternative := f.Next == "sms" && f.Level == passwordSMS && f.AllowTOTP && in.Factor == "totp"
		if !alternative && f.Next != in.Factor || f.Next == "complete" {
			return invalidFlow()
		}
		u, err := m.accountFor(tx, f)
		if err != nil && !core.IsUnauthenticatedError(err) {
			return err
		}
		if u == nil && f.Next == "password" {
			dummyUser().CheckPassword(in.Secret)
		}
		now := time.Now()
		var a *LoginAttempt
		ok := false
		if u != nil {
			a, err = loadAttempt(tx, u.Id)
			if err != nil {
				return err
			}
			if !now.Before(a.LockedUntil) {
				switch in.Factor {
				case "sms", "email":
					ok, err = m.consumeCode(tx, u, f, in.Secret, now)
					if err != nil {
						return err
					}
				case "recovery_code", "manual":
					ok, err = consumeRecovery(tx, f, in.Secret, now)
					if err != nil {
						return err
					}
				case "password":
					ok = u.CheckPassword(in.Secret)
				case "totp":
					secret := u.OtpSecret
					if !u.Active || f.RecoverActive || f.Purpose == "replace_totp" {
						secret = f.PendingSecret
					}
					ok, err = consumeOTP(tx, u.Id, secret, in.Secret, now)
					if err != nil {
						return err
					}
				}
			}
		}
		if !ok {
			rejected = true
			if a != nil && !now.Before(a.LockedUntil) {
				if err := m.badAttempt(tx, a, now); err != nil {
					return err
				}
			}
			if err := tx.Model(f).UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error; err != nil {
				return err
			}
			operation := "verify_authentication"
			if legacy {
				operation = "sign_in"
			}
			denial := AuditEvent{Domain: f.Domain, Operation: operation, TargetID: f.UserID, Outcome: "denied", Reason: "unauthenticated"}
			if f.UserID != "" && f.Application != "" {
				denial.CompanyID, denial.EmployeeID = f.CompanyID, f.EmployeeID
				denial.Application, denial.Environment = f.Application, f.Environment
			}
			return recordForAccount(tx, denial, f.UserID)
		}
		var setup *auth.TOTP
		previous := f.Next
		f.Next = "complete"
		if previous == "password" || previous == "recovery_code" || previous == "manual" {
			// If this very flow crossed a risk threshold, upgrade immediately.
			if current, err := m.loginLevel(tx, u, f); err != nil {
				return err
			} else if current == passwordOTP {
				f.Level = current
			}
			if f.RecoverActive {
				if err := revokeForRecovery(tx, u.Id); err != nil {
					return err
				}
				f.AccountVersion++
				if err := Notify(tx, u.Id, "recovery_started", "inbox", u.Id); err != nil {
					return err
				}
			}
			// PasswordTime records completion of the primary step. A recovery
			// proof cannot change the flow purpose or issue a login session.
			f.PasswordTime = &now
			if f.Level == passwordSMS {
				f.AllowTOTP = u.OtpSecret != ""
				if !u.PhoneVerified && f.AllowTOTP {
					f.Level = passwordOTP
				} else {
					f.Next = "sms"
					f.ContactDigest = m.contactDigest(u.PhoneNumber)
				}
			}
			if f.Level == passwordOTP {
				f.Next = "totp"
				if !u.Active || f.RecoverActive {
					f.PendingSecret, setup, err = enroll(u)
					if err != nil {
						return err
					}
				}
			}
			if !u.Active {
				if err := tx.Where("user_id = ? AND id <> ? AND password_time IS NOT NULL", u.Id, f.ID).Delete(&Flow{}).Error; err != nil {
					return err
				}
				if err := tx.Where("user_id = ? AND purpose = ?", u.Id, "activation").Delete(&Session{}).Error; err != nil {
					return err
				}
			}
		} else {
			f.OTPTime = &now
			if alternative {
				f.Level = passwordOTP
			}
		}
		update := tx.Model(f).Where("next = ? AND expires_at > ?", previous, time.Now()).Select("next", "pending_secret", "password_time", "otp_time", "contact_digest", "allow_totp", "level", "account_version").Updates(f)
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected != 1 {
			return invalidFlow()
		}
		out = step(f, in.FlowId)
		out.Totp = setup
		return nil
	})
	if err != nil {
		return nil, err
	}
	if rejected {
		return nil, VerificationDenied()
	}
	return out, nil
}

func (m *Manager) Complete(ctx context.Context, in *auth.CompleteAuthenticationInput, legacy bool) (*auth.LogonUser, error) {
	if in == nil || len(in.FlowId) > 128 {
		return nil, invalidFlow()
	}
	var result *auth.LogonUser
	err := m.Transaction(ctx, func(tx *gorm.DB) error {
		f, err := m.lockedFlow(tx, flowKey(in.FlowId, legacy), legacy)
		if err != nil {
			return err
		}
		if len(in.Destination) > 16 || (in.Destination != "") != (f.OriginalDigest != "") {
			return invalidFlow()
		}
		if f.Next != "complete" || f.PasswordTime == nil && f.Level != smsOnly || (f.Level == passwordOTP || f.Level == passwordSMS || f.Level == smsOnly) && f.OTPTime == nil {
			return invalidFlow()
		}
		u, err := m.accountFor(tx, f)
		if err != nil {
			return err
		}
		attempt, err := loadAttempt(tx, u.Id)
		if err != nil {
			return err
		}
		if time.Now().Before(attempt.LockedUntil) {
			return invalidFlow()
		}
		minimum, err := m.loginLevel(tx, u, f)
		if err != nil {
			return err
		}
		if validFactor(f.Purpose) {
			if in.NewPassword != "" {
				return invalidFlow()
			}
			if err := m.finishSecurityFactor(tx, u, f, in.Destination); err != nil {
				return err
			}
		} else {
			if minimum == passwordOTP && f.Level != passwordOTP || minimum == passwordSMS && f.Level != passwordSMS && f.Level != passwordOTP {
				return invalidFlow()
			}
			if f.Level == passwordSMS || f.Level == smsOnly {
				if _, err := m.destination(u, f, ""); err != nil {
					return err
				}
			}
		}
		if f.Purpose != "login" && !validFactor(f.Purpose) {
			hash, err := auth.HashPassword(in.NewPassword)
			if err != nil {
				return core.NewInvalidArgumentError("invalid new password")
			}
			updates := map[string]any{"password": hash, "password_algorithm": "argon2id", "salt": "", "active": true, "update_time": core.Now()}
			if !u.Active || f.RecoverActive {
				updates["otp_secret"] = f.PendingSecret
			}
			if err := tx.Model(u).Updates(updates).Error; err != nil {
				return err
			}
			revoke := RevokeUser
			if f.RecoverActive {
				revoke = revokeForRecovery
			}
			if err := revoke(tx, u.Id); err != nil {
				return err
			}
			u.SessionVersion++
			u.Active = true
			if err := tx.Where("user_id = ?", u.Id).Delete(&Recovery{}).Error; err != nil {
				return err
			}
			if err := record(tx, AuditEvent{ActorID: u.Id, Domain: u.Domain, Operation: f.Purpose, TargetID: u.Id, Outcome: "success"}); err != nil {
				return err
			}
		} else if in.NewPassword != "" {
			return invalidFlow()
		}
		// Losing a completion race rolls back every effect, including OTP setup.
		deleted := tx.Where("id = ? AND next = ? AND expires_at > ?", f.ID, "complete", time.Now()).Delete(&Flow{})
		if deleted.Error != nil {
			return deleted.Error
		}
		if deleted.RowsAffected != 1 {
			return invalidFlow()
		}
		if err := tx.Where("user_id = ?", u.Id).Delete(&LoginAttempt{}).Error; err != nil {
			return err
		}
		if f.Purpose == "recovery" {
			if err := Notify(tx, u.Id, "recovery_complete", "inbox", u.Id); err != nil {
				return err
			}
		}
		if f.Purpose == "sensitive" || f.Purpose == "recovery" || validFactor(f.Purpose) {
			result = &auth.LogonUser{User: auth.PublicUser(u)}
			return nil
		}
		u.LoginTime = core.Now()
		if err := tx.Model(u).UpdateColumn("login_time", u.LoginTime).Error; err != nil {
			return err
		}
		at := f.PasswordTime
		if f.OTPTime != nil {
			at = f.OTPTime
		}
		result, err = m.IssueSession(tx, u, "access", f.Scope, Proof{AuthenticationTime: *at, Strength: f.Level, Device: f.Device, DeviceDigest: f.DeviceDigest, PolicyVersion: f.PolicyVersion}, "")
		if err != nil {
			return err
		}
		if err := m.rememberDevice(tx, u, f, result); err != nil {
			return err
		}
		return record(tx, AuditEvent{ActorID: u.Id, Domain: u.Domain, EmployeeID: f.EmployeeID, CompanyID: f.CompanyID, Application: f.Application, Environment: f.Environment, Operation: "sign_in", TargetID: u.Id, Outcome: "success", Reason: f.Level})
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// Login is the old RPC adapter. It uses the same state machine, lockouts,
// factor consumption and final checks. Pending users get activation only.
func (m *Manager) Login(ctx context.Context, domain, identifier, kind, password, otp string) (*auth.LogonUser, error) {
	start, err := m.Begin(ctx, &auth.BeginAuthenticationInput{Domain: domain, User: identifier, Type: kind}, true)
	if err != nil {
		return nil, err
	}
	input := &auth.VerifyAuthenticationInput{FlowId: start.FlowId, Factor: "password", Secret: password}
	verified, err := m.VerifyStep(ctx, input, true)
	if err != nil {
		return nil, err
	}
	if verified.Purpose != "login" {
		var result *auth.LogonUser
		err = m.Transaction(ctx, func(tx *gorm.DB) error {
			f, err := m.lockedFlow(tx, start.FlowId, true)
			if err != nil {
				return err
			}
			u, err := m.accountFor(tx, f)
			if err != nil {
				return err
			}
			result, err = m.IssueSession(tx, u, "activation", Scope{}, Proof{AuthenticationTime: *f.PasswordTime, Strength: passwordOnly, PolicyVersion: f.PolicyVersion}, start.FlowId)
			if err != nil {
				return err
			}
			result.Totp = verified.Totp
			return nil
		})
		if err != nil {
			return nil, err
		}
		return result, nil
	}
	if verified.NextFactor == "totp" || verified.NextFactor == "sms" {
		input.Factor, input.Secret = "totp", otp
		if _, err = m.VerifyStep(ctx, input, true); err != nil {
			return nil, err
		}
	}
	return m.Complete(ctx, &auth.CompleteAuthenticationInput{FlowId: start.FlowId}, true)
}

func (m *Manager) ActivateLegacy(ctx context.Context, p *Principal, in *auth.ActivateAccountInput) (*auth.LogonUser, error) {
	ref := p.Session.Challenge
	var flow Flow
	if ref == "" || m.DB.WithContext(ctx).Where("id = ? AND user_id = ? AND legacy = ?", ref, p.User.Id, true).First(&flow).Error != nil {
		return nil, invalidFlow()
	}
	if flow.Next == "totp" {
		if _, err := m.VerifyStep(ctx, &auth.VerifyAuthenticationInput{FlowId: ref, Factor: "totp", Secret: in.Passcode}, true); err != nil {
			return nil, err
		}
	}
	return m.Complete(ctx, &auth.CompleteAuthenticationInput{FlowId: ref, NewPassword: in.ResetPassword}, true)
}

func (m *Manager) Cancel(ctx context.Context, ref string) error {
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		result := tx.Where("id = ? AND legacy = ? AND expires_at > ?", flowID(ref), false, time.Now()).Delete(&Flow{})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return invalidFlow()
		}
		return RecordChange(tx, "cancel_authentication", "")
	})
}
