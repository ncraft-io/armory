package authing

import (
	"context"
	"crypto/rand"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Step-up records are neither login flows nor bearer credentials. A successful
// verification atomically replaces the challenge with a different one-use proof.
type stepUpRecord struct {
	ID                                      string `gorm:"primaryKey;size:64"`
	SessionID, UserID, PolicyVersion, Level string
	Scope                                   `gorm:"embedded"`
	Operation, Target                       string
	Verified                                bool
	Attempts                                int
	ExpiresAt                               time.Time `gorm:"index"`
}

func (stepUpRecord) TableName() string { return "auth_step_up" }

var requestNumber = regexp.MustCompile(`^[A-Za-z0-9_-]{16,96}$`)

func agentDenied() error   { return core.NewPermissionDeniedError("agent access denied") }
func stepRequired() error  { return core.NewPermissionDeniedError("step up required") }
func agentConflict() error { return core.NewAlreadyExistsError("agent revision conflict") }
func agentBad() error      { return core.NewInvalidArgumentError("invalid agent request") }

func locked(tx *gorm.DB) *gorm.DB { return tx.Clauses(clause.Locking{Strength: "UPDATE"}) }
func requiredRow(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return agentDenied()
	}
	return err
}

// The endpoint check precedes the transaction. Recheck the exact session,
// account and domain here to serialize against rotation, logout and lockout.
func (m *Manager) confirmSession(tx *gorm.DB, p *Principal) (*auth.User, error) {
	if p == nil || p.User == nil || p.Session.Purpose != "access" {
		return nil, agentDenied()
	}
	var u auth.User
	if err := locked(tx).First(&u, "id = ? AND domain = ?", p.User.Id, p.User.Domain).Error; err != nil {
		return nil, requiredRow(err)
	}
	if !u.Active || u.Disabled || u.Locked || u.SessionVersion != p.Session.Version || u.IsAdmin != p.User.IsAdmin {
		return nil, agentDenied()
	}
	var current Session
	if err := locked(tx).First(&current, "id = ? AND user_id = ? AND version = ? AND expires_at > ?", p.Session.ID, u.Id, u.SessionVersion, time.Now()).Error; err != nil {
		return nil, requiredRow(err)
	}
	if current.Purpose != "access" || current.Scope != p.Session.Scope {
		return nil, agentDenied()
	}
	if err := m.checkStrength(tx, &u, current.Scope, current.Proof); err != nil {
		return nil, err
	}
	return &u, nil
}

func (m *Manager) personalTransaction(ctx context.Context, fn func(*gorm.DB, *Principal, *Directory) error) error {
	return m.sessionTransaction(ctx, false, fn)
}
func (m *Manager) sessionTransaction(ctx context.Context, allowApplication bool, fn func(*gorm.DB, *Principal, *Directory) error) error {
	p, err := Current(ctx)
	if err != nil {
		return err
	}
	return m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := LoadDirectory(tx, p.User.Domain, true)
		if err != nil {
			return err
		}
		if d.Managed() && !d.Enabled() {
			return agentDenied()
		}
		if p.Session.Application != "" {
			if !allowApplication {
				return agentDenied()
			}
			if _, _, jobs := d.Resolve(p.User, p.Session.Scope); len(jobs) == 0 {
				return agentDenied()
			}
		}
		user, err := m.confirmSession(tx, p)
		if err != nil {
			return err
		}
		return fn(tx, &Principal{User: user, Session: p.Session}, d)
	})
}

func (m *Manager) BeginStepUp(ctx context.Context, in *auth.StepUpTarget) (*auth.StepUpChallenge, error) {
	if in == nil || len(in.Target) == 0 || len(in.Target) > 512 || len(in.Application) > 191 || len(in.EmployeeId) > 191 {
		return nil, agentBad()
	}
	var result *auth.StepUpChallenge
	err := m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		a := FindID(d.Applications, in.Application)
		scope := Scope{Application: in.Application}
		if in.Application != "" {
			if a == nil || a.Disabled {
				return agentDenied()
			}
			scope.Service, scope.Audience, scope.Environment = a.Service, a.Audience, a.Environment
		}
		if p.Session.Application != "" && in.Operation != "export_rows" {
			return agentDenied()
		}
		switch in.Operation {
		case "security_factor", "issue_recovery_codes", "approve_recovery":
			if in.Application != "" || in.EmployeeId != "" {
				return agentBad()
			}
			switch in.Operation {
			case "security_factor":
				if !validFactor(in.Target) {
					return agentBad()
				}
			case "issue_recovery_codes":
				if in.Target != p.User.Id {
					return agentDenied()
				}
			case "approve_recovery":
				if !p.User.IsAdmin {
					return agentDenied()
				}
			}
		case "issue_agent", "rotate_agent":
			if a == nil || !requestNumber.MatchString(in.Target) {
				return agentBad()
			}
			access, err := loadMembership(tx, p.User, d, in.EmployeeId, a.Id, a.Environment)
			if err != nil {
				return err
			}
			scope = access.Scope
			if in.Operation == "rotate_agent" {
				var current agentToken
				if err := locked(tx).Where("connection_id = ? AND user_id = ? AND membership_id = ? AND revoked_at IS NULL", in.Target, p.User.Id, access.ID).First(&current).Error; err != nil {
					return requiredRow(err)
				}
			}
		case "set_agent_access":
			e := FindID(d.Employees, in.Target)
			if a == nil || in.EmployeeId != "" || e == nil || e.UserId == p.User.Id || !canManageAgent(d, p.User, e, a) || len(d.AdmittedJobs(e, a)) == 0 {
				return agentDenied()
			}
			scope.CompanyID = e.CompanyId
		case "grant_role":
			if in.EmployeeId != "" {
				return agentBad()
			}
			// The grant endpoint checks application delegation and role ceilings.
			parts := strings.Split(in.Target, "@")
			if len(parts) != 5 || parts[0] == "" || parts[2] == "" || parts[4] == "" {
				return agentBad()
			}
			scope.CompanyID = parts[3]
		case "publish_policy":
			if !p.User.IsAdmin || in.EmployeeId != "" || a == nil {
				return agentDenied()
			}
		case "export_audit", "purge_audit":
			kind := "audit_export"
			if in.Operation == "purge_audit" {
				kind = "audit_purge"
			}
			if in.EmployeeId != "" || !canOperate(d, p.User, kind, in.Target, in.Application) {
				return agentDenied()
			}
			scope.CompanyID = in.Target
		case "export_rows":
			if in.Application != p.Session.Application || in.EmployeeId != "" && in.EmployeeId != p.Session.EmployeeID {
				return agentDenied()
			}
			scope = p.Session.Scope
		default:
			return agentBad()
		}
		level, err := m.strength(tx, p.User, scope, "sensitive")
		if err != nil {
			return err
		}
		if (in.Operation == "security_factor" || in.Operation == "issue_recovery_codes" || in.Operation == "approve_recovery") && p.User.OtpSecret != "" {
			level = passwordOTP
		}
		if level == passwordOTP && p.User.OtpSecret == "" {
			return stepRequired()
		}
		now := time.Now()
		if err := tx.Where("expires_at <= ?", now).Delete(&stepUpRecord{}).Error; err != nil {
			return err
		}
		ref := rand.Text()
		r := stepUpRecord{ID: flowID(ref), SessionID: p.Session.ID, UserID: p.User.Id, PolicyVersion: m.Config.version(), Level: level, Scope: scope, Operation: in.Operation, Target: in.Target, ExpiresAt: minTime(p.Session.ExpiresAt, now.Add(time.Duration(m.Config.FlowSeconds)*time.Second))}
		if err := tx.Create(&r).Error; err != nil {
			return err
		}
		result = &auth.StepUpChallenge{Challenge: ref, RequireTotp: level == passwordOTP, ExpireTime: core.FromTime(r.ExpiresAt)}
		return RecordChange(tx, "begin_step_up", in.Operation)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (m *Manager) stepRecord(tx *gorm.DB, p *Principal, ref string, verified bool) (*stepUpRecord, error) {
	if verified && ref == "" {
		return nil, credential.StepUpRequired()
	}
	if ref == "" || len(ref) > 128 {
		return nil, stepRequired()
	}
	var r stepUpRecord
	err := locked(tx).Where("id = ? AND session_id = ? AND user_id = ? AND verified = ? AND expires_at > ? AND attempts < ?", flowID(ref), p.Session.ID, p.User.Id, verified, time.Now(), m.Config.risk().MaxFailures).First(&r).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, stepRequired()
	}
	if err != nil {
		return nil, err
	}
	if r.PolicyVersion != m.Config.version() {
		return nil, stepRequired()
	}
	level, err := m.strength(tx, p.User, r.Scope, "sensitive")
	if err != nil {
		return nil, err
	}
	if level == passwordOTP && r.Level != passwordOTP {
		return nil, stepRequired()
	}
	return &r, nil
}
func consumeRecord(tx *gorm.DB, r *stepUpRecord) error {
	res := tx.Where("id = ? AND verified = ? AND expires_at > ? AND attempts < 5", r.ID, r.Verified, time.Now()).Delete(&stepUpRecord{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return stepRequired()
	}
	return nil
}

func (m *Manager) VerifyStepUp(ctx context.Context, in *auth.StepUpInput) (*auth.StepUpProof, error) {
	if in == nil || len(in.Password) > 1024 || len(in.Otp) > 16 {
		return nil, agentBad()
	}
	var result *auth.StepUpProof
	err := m.sessionTransaction(ctx, true, func(tx *gorm.DB, p *Principal, d *Directory) error {
		r, err := m.stepRecord(tx, p, in.Challenge, false)
		if err != nil {
			return err
		}
		attempts, err := loadAttempt(tx, p.User.Id)
		if err != nil {
			return err
		}
		now := time.Now()
		if now.Before(attempts.LockedUntil) {
			return stepRequired()
		}
		ok := p.User.CheckPassword(in.Password)
		if ok && r.Level == passwordOTP {
			ok, err = consumeOTP(tx, p.User.Id, p.User.OtpSecret, in.Otp, now)
			if err != nil {
				return err
			}
		}
		if !ok {
			if err := m.badAttempt(tx, attempts, now); err != nil {
				return err
			}
			if err := tx.Model(r).UpdateColumn("attempts", gorm.Expr("attempts + 1")).Error; err != nil {
				return err
			}
			return RecordDenial(tx, "verify_step_up", p.User)
		}
		if err := consumeRecord(tx, r); err != nil {
			return err
		}
		if err := tx.Where("user_id = ?", p.User.Id).Delete(&LoginAttempt{}).Error; err != nil {
			return err
		}
		ref := rand.Text()
		r.ID, r.Verified = flowID(ref), true
		r.ExpiresAt = minTime(r.ExpiresAt, time.Now().Add(2*time.Minute))
		if err := tx.Create(r).Error; err != nil {
			return err
		}
		result = &auth.StepUpProof{Proof: ref, ExpireTime: core.FromTime(r.ExpiresAt)}
		return RecordChange(tx, "verify_step_up", r.Operation)
	})
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, &recordedDenial{stepRequired()}
	}
	return result, nil
}

// ConsumeStepUp is called in the caller's mutation transaction. The operation
// must still check authorization for its current target in that transaction.
func (m *Manager) ConsumeStepUp(tx *gorm.DB, p *Principal, proof, application, operation, target string) error {
	if _, err := m.confirmSession(tx, p); err != nil {
		return err
	}
	employee := ""
	if operation == "export_rows" {
		if p.Session.Application != application {
			return agentDenied()
		}
		employee = p.Session.EmployeeID
	} else if p.Session.Application != "" {
		return agentDenied()
	}
	return m.consumeStep(tx, p, proof, application, operation, target, employee)
}

func (m *Manager) consumeStep(tx *gorm.DB, p *Principal, proof, application, operation, target, employee string) error {
	r, err := m.stepRecord(tx, p, proof, true)
	if err != nil {
		return err
	}
	if r.Application != application || r.Operation != operation || r.Target != target || r.EmployeeID != employee {
		return stepRequired()
	}
	if err := consumeRecord(tx, r); err != nil {
		return err
	}
	return RecordChange(tx, "consume_step_up", operation)
}
