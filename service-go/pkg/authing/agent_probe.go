package authing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

// PAT verification deliberately installs neither a session Principal nor a
// forwarding target. Only the probe and the service-authenticated read grant consume it.
type agentIdentity struct {
	id, domain, user, connection string
	generation                   int64
	scope                        Scope
}

func invalidPAT() error { return core.NewUnauthenticatedError("invalid personal credential") }

func (m *Manager) AuthenticatePAT(ctx context.Context, request any) (context.Context, error) {
	op := "probe_agent"
	if _, ok := request.(*pb.ResolveKnowledgeAgentRequest); ok {
		op = "resolve_knowledge_agent"
	}
	verified, err := credential.Verify(ctx, func(ctx context.Context, raw string) (*agentIdentity, error) {
		if _, ok := request.(*pb.ProbeAgentRequest); !ok && op == "probe_agent" || !strings.HasPrefix(raw, "arm_pat_") || len(raw) > 128 {
			return nil, invalidPAT()
		}
		var t agentToken
		err := m.DB.WithContext(ctx).Select("id", "domain", "user_id", "connection_id", "generation", "employee_id", "company_id", "application", "environment").Where("digest = ? AND expires_at > ? AND revoked_at IS NULL", flowID(raw), time.Now()).First(&t).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, invalidPAT()
		}
		if err != nil {
			return nil, err
		}
		return &agentIdentity{t.ID, t.Domain, t.UserID, t.ConnectionID, t.Generation, t.Scope}, nil
	})
	// Probe observes its own denials. The knowledge endpoint uses the
	// common IAM observer so each failed authentication has one audit event.
	if err != nil && op == "probe_agent" {
		if auditErr := m.Transaction(verified, func(tx *gorm.DB) error {
			return record(tx, AuditEvent{Operation: op, Outcome: "denied", Reason: credential.Reason(err)})
		}); auditErr != nil {
			return verified, DBError(auditErr)
		}
	}
	return verified, err
}

func (m *Manager) validateProbe(ctx context.Context, tx *gorm.DB, d *Directory, t *agentToken, in *auth.ProbeAgentInput) error {
	if in == nil || in.Application != t.Application || in.Environment != t.Environment || in.Audience != t.Audience || in.Service != t.Service || in.Purpose != agentPurpose || in.Purpose != t.Purpose || in.Tool != agentTool || in.Tool != t.Tool {
		return agentDenied()
	}
	var u auth.User
	if err := locked(tx).First(&u, "id = ? AND domain = ?", t.UserID, t.Domain).Error; err != nil {
		return requiredRow(err)
	}
	if !u.Active || u.Disabled || u.Locked {
		return agentDenied()
	}
	a, err := loadMembership(tx, &u, d, t.EmployeeID, t.Application, t.Environment)
	if err != nil {
		return err
	}
	if a.ID != t.MembershipID || t.MembershipRevision != a.Revision || a.Scope != t.Scope || t.ExpiresAt.After(t.CreatedAt.Add(time.Duration(a.MaxDays)*24*time.Hour)) {
		return agentDenied()
	}
	local := *m
	local.DB = tx
	decision, err := local.decideFor(ctx, &Principal{User: &u, Session: Session{Scope: t.Scope, Purpose: "pat"}}, "system:mcp."+t.Application, agentTool, d)
	if err != nil {
		return err
	}
	if !decision.Allowed {
		return agentDenied()
	}
	return nil
}

func (m *Manager) ProbeAgent(ctx context.Context, in *auth.ProbeAgentInput) (*auth.AgentProbe, error) {
	identity, ok := credential.Verified[agentIdentity](ctx)
	if !ok {
		return nil, invalidPAT()
	}
	var result *auth.AgentProbe
	var rejected error
	err := m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := LoadDirectory(tx, identity.domain, true)
		if err != nil {
			return err
		}
		event := AuditEvent{Operation: "probe_agent", Domain: identity.domain, Outcome: "denied"}
		var t agentToken
		// Account revocation locks the user before the credential. Read the
		// selector now and acquire the credential lock at the final conditional
		// update below, after validateProbe has locked the user.
		err = tx.First(&t, "id = ? AND domain = ? AND revoked_at IS NULL AND expires_at > ?", identity.id, identity.domain, time.Now()).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rejected = invalidPAT()
		} else if err != nil {
			return err
		} else {
			event.ActorID, event.EmployeeID, event.CompanyID = t.UserID, t.EmployeeID, t.CompanyID
			event.Application, event.Environment, event.TargetID = t.Application, t.Environment, t.reference()
			rejected = m.validateProbe(ctx, tx, d, &t, in)
		}
		if rejected == nil {
			now := time.Now()
			res := tx.Model(&t).Where("revoked_at IS NULL AND expires_at > ?", now).UpdateColumn("last_use_time", now)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				rejected = invalidPAT()
			}
		}
		if rejected != nil {
			if !core.IsUnauthenticatedError(rejected) && !core.IsPermissionDeniedError(rejected) {
				rejected = DBError(rejected)
			}
			event.Reason = credential.Reason(rejected)
		} else {
			result = &auth.AgentProbe{ConnectionId: t.ConnectionID, Generation: t.Generation, Status: "no_data"}
			event.Outcome, event.Reason = "success", "no_data"
		}
		return record(tx, event)
	})
	if err != nil {
		return nil, DBError(err)
	}
	if rejected != nil {
		return nil, rejected
	}
	return result, nil
}
