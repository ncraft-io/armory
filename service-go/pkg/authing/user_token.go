package authing

import (
	"context"
	"crypto/rand"
	"errors"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/auth/jwt"
	"gorm.io/gorm"
)

// Scope binds one employment to a registered deployment. A personal session has an empty scope.
type Scope struct {
	CompanyID, EmployeeID, Application, Environment, Audience, Service string
}

// Session stores no token or credential. The signed token references this record.
// User session_version also prevents sessions racing with password/status changes.
type Proof struct {
	AuthenticationTime                            time.Time
	Strength, PolicyVersion, Device, DeviceDigest string
}
type Session struct {
	Proof                  `gorm:"embedded"`
	CreatedAt, LastUseTime time.Time
	Challenge              string
	Scope                  `gorm:"embedded"`
	ID                     string `gorm:"primaryKey;size:64"`
	UserID                 string `gorm:"index;size:128"`
	Version                int64
	Purpose                string    `gorm:"size:16"`
	ExpiresAt              time.Time `gorm:"index"`
}

func (Session) TableName() string { return "auth_sessions" }

type Principal struct {
	User    *auth.User
	Session Session
}

func (p *Principal) CredentialTarget() credential.Target {
	return credential.Target{Service: p.Session.Service, Audience: p.Session.Audience, Environment: p.Session.Environment}
}
func Current(ctx context.Context) (*Principal, error) {
	p, _ := credential.Verified[Principal](ctx)
	if p == nil || p.User == nil {
		return nil, core.NewUnauthenticatedError("authentication required")
	}
	return p, nil
}
func RequireAdmin(ctx context.Context) (*auth.User, error) {
	p, err := Current(ctx)
	if err != nil {
		return nil, err
	}
	if p.Session.Application != "" || p.Session.Purpose != "access" || !p.User.Active || !p.User.IsAdmin {
		return nil, core.NewPermissionDeniedError("platform administrator required")
	}
	return p.User, nil
}

func (m *Manager) Issue(tx *gorm.DB, u *auth.User, purpose string) (*auth.LogonUser, error) {
	return m.IssueSession(tx, u, purpose, Scope{}, Proof{AuthenticationTime: time.Now(), Strength: passwordOnly, PolicyVersion: m.Config.version()}, "")
}

func (m *Manager) IssueSession(tx *gorm.DB, u *auth.User, purpose string, scope Scope, proof Proof, challenge string) (*auth.LogonUser, error) {
	if scope.Application != "" {
		d, err := LoadDirectory(tx, u.Domain, true)
		if err != nil {
			return nil, err
		}
		if _, _, jobs := d.Resolve(u, scope); len(jobs) == 0 || purpose != "access" || !u.Active || u.Disabled || u.Locked {
			return nil, core.NewPermissionDeniedError("application admission required")
		}
	}
	if purpose == "access" {
		if err := m.checkStrength(tx, u, scope, proof); err != nil {
			return nil, err
		}
	}
	duration := m.Config.SessionSeconds
	if purpose == "activation" {
		duration = m.Config.ActivationSeconds
	}
	session := Session{Proof: proof, CreatedAt: time.Now(), LastUseTime: time.Now(), Challenge: challenge, Scope: scope, ID: rand.Text(), UserID: u.Id, Version: u.SessionVersion, Purpose: purpose, ExpiresAt: time.Now().Add(time.Duration(duration) * time.Second)}
	token := jwt.Token{}
	token.SetIssuer("armory").SetSubject(u.Id).SetIssuedAt().SetExpirationTime(time.Duration(duration)*time.Second).Set("jti", session.ID).Set("purpose", purpose)
	if scope.Application != "" {
		token.Set("aud", scope.Audience).Set("environment", scope.Environment).Set("service", scope.Service)
	}
	signed, err := m.JWT.Generate(token)
	if err != nil {
		return nil, err
	}
	if err := tx.Create(&session).Error; err != nil {
		return nil, err
	}
	return &auth.LogonUser{Session: session.Info(session.ID), User: auth.PublicUser(u), Token: signed, LoginTime: u.LoginTime}, nil
}

func (m *Manager) Authenticate(ctx context.Context, allowActivation bool) (context.Context, error) {
	return credential.Verify(ctx, func(ctx context.Context, raw string) (*Principal, error) {
		if m == nil || m.DB == nil || m.JWT == nil || len(m.JWT.Key) < 32 {
			return nil, core.NewUnavailableError("authentication unavailable")
		}
		token, err := m.JWT.Parse(raw)
		if err != nil {
			return nil, core.NewUnauthenticatedError("invalid session")
		}
		id, _ := token.Get("jti").(string)
		purpose, _ := token.Get("purpose").(string)
		subject, _ := token.GetSubject()
		issuer, _ := token.GetIssuer()
		exp, expErr := token.GetExpirationTime()
		if id == "" || subject == "" || issuer != "armory" || expErr != nil || exp == nil || !time.Now().Before(*exp) {
			return nil, core.NewUnauthenticatedError("invalid session")
		}
		var session Session
		if err := m.DB.WithContext(ctx).Where("id = ? AND user_id = ? AND expires_at > ?", id, subject, time.Now()).First(&session).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			return nil, core.NewUnauthenticatedError("invalid session")
		}
		var u auth.User
		if err := m.DB.WithContext(ctx).First(&u, "id = ?", subject).Error; err != nil {
			if !errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, err
			}
			return nil, core.NewUnauthenticatedError("invalid session")
		}
		if u.Disabled || u.Locked || session.Version != u.SessionVersion || purpose != session.Purpose {
			return nil, core.NewUnauthenticatedError("invalid session")
		}
		if session.PolicyVersion != m.Config.version() {
			return nil, invalidFlow()
		}
		if session.Purpose != "access" || !u.Active {
			if !allowActivation || session.Purpose != "activation" || u.Active {
				return nil, core.NewUnauthenticatedError("active account required")
			}
		}
		if session.Application != "" {
			d, err := LoadDirectory(m.DB.WithContext(ctx), u.Domain, false)
			if err != nil {
				return nil, err
			}
			if _, _, jobs := d.Resolve(&u, session.Scope); len(jobs) == 0 {
				return nil, core.NewUnauthenticatedError("application session invalid")
			}
		} else if enabled, err := CheckDomain(m.DB.WithContext(ctx), u.Domain); err != nil {
			return nil, err
		} else if !enabled {
			return nil, core.NewUnauthenticatedError("domain disabled")
		}
		if session.Purpose == "access" {
			if err := m.checkStrength(m.DB.WithContext(ctx), &u, session.Scope, session.Proof); err != nil {
				return nil, err
			}
		}
		if time.Since(session.LastUseTime) > time.Minute {
			session.LastUseTime = time.Now()
			if err := m.DB.WithContext(ctx).Model(&session).UpdateColumn("last_use_time", session.LastUseTime).Error; err != nil {
				return nil, err
			}
		}
		return &Principal{User: &u, Session: session}, nil
	})
}

// RevokeUser must be in the same transaction as the account mutation.
func RevokeUser(tx *gorm.DB, id string) error {
	if err := RevokeSessions(tx, id); err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", id).Delete(&RecoveryCode{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", id).Delete(&KnownDevice{}).Error; err != nil {
		return err
	}
	return revokeAgent(tx, agentToken{UserID: id}, false)
}

// RevokeSessions only ends interactive sessions. Explicit account security
// changes call RevokeUser to also retire independently issued PATs.
func RevokeSessions(tx *gorm.DB, id string) error {
	if id == "" {
		return agentBad()
	}
	if err := tx.Model(&auth.User{}).Where("id = ?", id).UpdateColumn("session_version", gorm.Expr("COALESCE(session_version, 0) + 1")).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", id).Delete(&Session{}).Error; err != nil {
		return err
	}
	if err := tx.Where("user_id = ?", id).Delete(&stepUpRecord{}).Error; err != nil {
		return err
	}
	return RecordChange(tx, "revoke_sessions", id)
}

func FromOptions(options map[string]interface{}) (*Manager, error) {
	if candidate, configured := options["security"]; configured {
		m, ok := candidate.(*Manager)
		if !ok || m == nil || m.DB == nil || m.JWT == nil || len(m.JWT.Key) < 32 {
			return nil, core.NewUnavailableError("authentication unavailable")
		}
		return m, nil
	}
	return Default()
}

func DBError(err error) error {
	if err == nil {
		return nil
	}
	return core.NewUnavailableError("authentication store unavailable")
}

func (s Session) Info(current string) *auth.SessionInfo {
	return &auth.SessionInfo{SessionId: s.ID, Device: s.Device, Current: current == s.ID, CreateTime: core.FromTime(s.CreatedAt), LastUseTime: core.FromTime(s.LastUseTime), ExpireTime: core.FromTime(s.ExpiresAt), AuthenticationTime: core.FromTime(s.AuthenticationTime), Strength: s.Strength, PolicyVersion: s.PolicyVersion, CompanyId: s.CompanyID, EmployeeId: s.EmployeeID, Application: s.Application, Environment: s.Environment}
}
