package authing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Membership never implies business access. Knowledge connections require a separate,
// immutable tool and data ceiling. Legacy probes remain isolated.
const (
	agentPurpose = "mcp_read"
	agentTool    = "probe"
	maxAgentDays = 30
)

type agentMembership struct {
	ID       string `gorm:"primaryKey;size:64"`
	UserID   string `gorm:"index;size:191"`
	Domain   string
	Scope    `gorm:"embedded"`
	Enabled  bool
	MaxDays  int32
	Revision int64
}

func (agentMembership) TableName() string { return "auth_agent_memberships" }

type agentToken struct {
	ID                          string `gorm:"primaryKey;size:64"`
	ConnectionID                string `gorm:"uniqueIndex:agent_generation;size:64"`
	Generation                  int64  `gorm:"uniqueIndex:agent_generation"`
	RequestKey                  string `gorm:"uniqueIndex;size:64"`
	Ceiling                     []byte
	RequestHash                 string `gorm:"size:64"`
	Digest                      string `gorm:"uniqueIndex;size:64"`
	UserID                      string `gorm:"index;size:191"`
	MembershipID                string `gorm:"index;size:64"`
	MembershipRevision          int64
	Scope                       `gorm:"embedded"`
	Name, Domain, Purpose, Tool string
	CreatedAt                   time.Time
	ExpiresAt                   time.Time `gorm:"index"`
	LastUseTime, RevokedAt      *time.Time
}

func (agentToken) TableName() string           { return "auth_agent_tokens" }
func membershipID(employee, app string) string { return flowID(employee + "\x00" + app) }
func agentScope(e *auth.Employee, a *auth.Application) Scope {
	return Scope{EmployeeID: e.Id, CompanyID: e.CompanyId, Application: a.Id, Environment: a.Environment, Audience: a.Audience, Service: a.Service}
}
func (a *agentMembership) public() *auth.AgentAccess {
	tools := []string{agentTool}
	if a.Service == knowledgeService {
		tools = slices.Clone(knowledgeTools)
	}
	return &auth.AgentAccess{EmployeeId: a.EmployeeID, CompanyId: a.CompanyID, Application: a.Application, Environment: a.Environment, Audience: a.Audience, Service: a.Service, Enabled: a.Enabled, Revision: a.Revision, MaxDays: a.MaxDays, Purpose: agentPurpose, Tools: tools}
}
func (t *agentToken) public(now time.Time, latest int64) *auth.AgentConnection {
	status := "active"
	switch {
	case t.RevokedAt != nil:
		status = "revoked"
	case !now.Before(t.ExpiresAt):
		status = "expired"
	case t.Generation < latest:
		status = "overlap"
	}
	// No token, hash, or verifier is sent to either directory.
	out := &auth.AgentConnection{
		ConnectionId: t.ConnectionID, Name: t.Name, Generation: t.Generation,
		EmployeeId: t.EmployeeID, CompanyId: t.CompanyID, Application: t.Application, Environment: t.Environment,
		Purpose: t.Purpose, Tools: []string{t.Tool}, CreateTime: core.FromTime(t.CreatedAt), ExpireTime: core.FromTime(t.ExpiresAt),
		Status: status, ExpiresSoon: t.RevokedAt == nil && now.Before(t.ExpiresAt) && !now.Add(7*24*time.Hour).Before(t.ExpiresAt),
	}
	if t.LastUseTime != nil {
		out.LastUseTime = core.FromTime(*t.LastUseTime)
	}
	// Deployment metadata is provided by the administrator, never by the caller.
	template := map[string]any{
		"method": "POST", "path": "/armory/auth/v1/agents:probe",
		"headers": map[string]string{"Authorization": "Bearer ${ARMORY_PAT}"},
		"body":    map[string]string{"application": t.Application, "environment": t.Environment, "service": t.Service, "audience": t.Audience, "purpose": t.Purpose, "tool": t.Tool},
	}
	if t.Tool == knowledgeTool {
		ceiling, err := t.knowledgeCeiling()
		if err != nil {
			out.Status = "unavailable"
			out.Tools = nil
			return out
		}
		out.Tools, out.ProjectIds, out.EditionIds = ceiling.Tools, ceiling.Projects, ceiling.Editions
		template = map[string]any{"path": "/arcknowledge/mcp", "headers": template["headers"], "transport": "streamable-http"}
	}
	out.Template, _ = jsoniter.MarshalToString(template)
	return out
}

func loadMembership(tx *gorm.DB, u *auth.User, d *Directory, employee, app, env string) (*agentMembership, error) {
	var a agentMembership
	if err := locked(tx).First(&a, "id = ? AND user_id = ? AND domain = ? AND enabled = ?", membershipID(employee, app), u.Id, u.Domain, true).Error; err != nil {
		return nil, requiredRow(err)
	}
	if a.EmployeeID != employee || a.Application != app || a.Environment != env {
		return nil, agentDenied()
	}
	if _, _, jobs := d.Resolve(u, a.Scope); len(jobs) == 0 {
		return nil, agentDenied()
	}
	return &a, nil
}

func listTokens(tx *gorm.DB, where agentToken, before *core.Timestamp) ([]*auth.AgentConnection, error) {
	var rows []agentToken
	q := tx.Where(&where)
	if !ValidPeriod(nil, before) {
		return nil, agentBad()
	}
	if err := q.Order("connection_id ASC, generation DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	latest := map[string]int64{}
	result := make([]*auth.AgentConnection, 0, len(rows))
	now := time.Now()
	for _, r := range rows {
		latest[r.ConnectionID] = max(latest[r.ConnectionID], r.Generation)
		if before == nil || !r.ExpiresAt.After(before.ToTime()) {
			result = append(result, r.public(now, latest[r.ConnectionID]))
		}
	}
	return result, nil
}

func (m *Manager) ListMyAgents(ctx context.Context) (*auth.AgentDirectory, error) {
	result := &auth.AgentDirectory{}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		var memberships []agentMembership
		if err := tx.Where("user_id = ? AND enabled = ?", p.User.Id, true).Order("application ASC, employee_id ASC").Find(&memberships).Error; err != nil {
			return err
		}
		for _, a := range memberships {
			if _, _, jobs := d.Resolve(p.User, a.Scope); len(jobs) > 0 {
				access := a.public()
				if a.Service == knowledgeService {
					grant, err := m.knowledgeRights(ctx, tx, d, p.User, a.Scope, true)
					if core.IsPermissionDeniedError(err) {
						continue
					}
					if err != nil {
						return err
					}
					access.Tools = grant.Tools
				}
				result.Access = append(result.Access, access)
			}
		}
		var err error
		result.Connections, err = listTokens(tx, agentToken{UserID: p.User.Id}, nil)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (m *Manager) AgentAccess(ctx context.Context, in *auth.AgentAccessInput, write bool) (*auth.AgentDirectory, error) {
	if in == nil || in.EmployeeId == "" || in.Application == "" || in.Environment == "" || len(in.ConnectionId) > 64 || in.MaxDays < 0 || in.MaxDays > maxAgentDays {
		return nil, agentBad()
	}
	result := &auth.AgentDirectory{}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		e, a := FindID(d.Employees, in.EmployeeId), FindID(d.Applications, in.Application)
		if a == nil || e == nil || a.Environment != in.Environment || !canManageAgent(d, p.User, e, a) || write && in.Enabled && e.UserId == p.User.Id {
			return agentDenied()
		}
		key := membershipID(e.Id, a.Id)
		var current agentMembership
		err := locked(tx).First(&current, "id = ?", key).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			current = agentMembership{ID: key, UserID: e.UserId, Domain: e.Domain, Scope: agentScope(e, a), MaxDays: maxAgentDays}
		} else if err != nil {
			return err
		}
		if current.UserID != e.UserId || current.Scope != agentScope(e, a) {
			return agentDenied()
		}
		if write {
			if in.ConnectionId != "" {
				if in.Enabled {
					return agentBad()
				}
				if err := revokeAgent(tx, agentToken{MembershipID: key, ConnectionID: in.ConnectionId}, true); err != nil {
					return err
				}
			} else {
				if in.Revision != current.Revision {
					return agentConflict()
				}
				if in.Enabled {
					if len(d.AdmittedJobs(e, a)) == 0 {
						return agentDenied()
					}
					var member auth.User
					if err := locked(tx).First(&member, "id = ? AND domain = ?", e.UserId, e.Domain).Error; err != nil {
						return requiredRow(err)
					}
					if member.Disabled || member.Locked || !member.Active {
						return agentDenied()
					}
					if err := m.consumeStep(tx, p, in.Proof, in.Application, "set_agent_access", e.Id, ""); err != nil {
						return err
					}
				}
				if in.MaxDays != 0 {
					current.MaxDays = in.MaxDays
				}
				current.Enabled = in.Enabled
				current.Revision++
				if current.Revision == 1 {
					if err := tx.Create(&current).Error; err != nil {
						return err
					}
				} else {
					update := tx.Model(&current).Where("revision = ?", in.Revision).Select("revision", "enabled", "max_days").Updates(&current)
					if update.Error != nil {
						return update.Error
					}
					if update.RowsAffected != 1 {
						return agentConflict()
					}
					// Replacing the grant cannot silently broaden an old token.
					if err := revokeAgent(tx, agentToken{MembershipID: key}, false); err != nil {
						return err
					}
				}
				// Invalidate outstanding challenges as well as completed proofs.
				if err := tx.Where("application = ? AND (employee_id = ? OR (operation = ? AND target = ?))", a.Id, e.Id, "set_agent_access", e.Id).Delete(&stepUpRecord{}).Error; err != nil {
					return err
				}
				if err := RecordScopedChange(tx, "set_agent_access", key, current.Scope); err != nil {
					return err
				}
			}
		}
		result.Access = []*auth.AgentAccess{current.public()}
		result.Connections, err = listTokens(tx, agentToken{MembershipID: key, ConnectionID: in.ConnectionId}, in.ExpiresBefore)
		return err
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func requestFingerprint(in *auth.IssueAgentInput, op string) string {
	parts := []any{op, in.EmployeeId, in.Application, in.Environment, in.Name, in.Purpose, in.Tools, in.Days, in.ConnectionId, in.Generation, in.OverlapSeconds}
	// Keep retries of pre-2C requests byte-for-byte compatible.
	if len(in.ProjectIds)+len(in.EditionIds) > 0 {
		parts = append(parts, in.ProjectIds, in.EditionIds)
	}
	b, _ := jsoniter.Marshal(parts)
	return flowID(string(b))
}

func (m *Manager) IssueAgent(ctx context.Context, in *auth.IssueAgentInput, rotate bool) (*auth.IssuedAgent, error) {
	if in == nil || !requestNumber.MatchString(in.RequestId) || in.Application == "" || in.Environment == "" || in.EmployeeId == "" || len(in.EmployeeId) > 191 || len(in.Application) > 191 || len(in.Name) > 96 || strings.TrimSpace(in.Name) != in.Name || in.Days < 0 || in.OverlapSeconds < 0 || in.OverlapSeconds > 86400 {
		return nil, agentBad()
	}
	op, target := "issue_agent", in.RequestId
	if rotate {
		if !requestNumber.MatchString(in.ConnectionId) || in.Generation < 1 {
			return nil, agentBad()
		}
		op, target = "rotate_agent", in.ConnectionId
	} else if in.ConnectionId != "" || in.Generation != 0 || in.OverlapSeconds != 0 || in.Name == "" || in.Purpose != agentPurpose || len(in.Tools) == 0 {
		return nil, agentBad()
	}
	var result *auth.IssuedAgent
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		a, err := loadMembership(tx, p.User, d, in.EmployeeId, in.Application, in.Environment)
		if err != nil {
			return err
		}
		days := in.Days
		if days == 0 {
			days = a.MaxDays
		}
		if days < 1 || days > a.MaxDays || days > maxAgentDays {
			return agentDenied()
		}
		reqKey := flowID(p.User.Id + "\x00" + in.RequestId)
		fingerprint := requestFingerprint(in, op)
		var prior agentToken
		err = locked(tx).First(&prior, "request_key = ?", reqKey).Error
		if err == nil {
			if prior.RequestHash != fingerprint || prior.UserID != p.User.Id || prior.MembershipID != a.ID {
				return agentConflict()
			}
			var latest agentToken
			if err := tx.Where("connection_id = ?", prior.ConnectionID).Order("generation DESC").First(&latest).Error; err != nil {
				return err
			}
			result = &auth.IssuedAgent{Connection: prior.public(time.Now(), latest.Generation), Replayed: true}
			return nil
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err := m.consumeStep(tx, p, in.Proof, a.Application, op, target, a.EmployeeID); err != nil {
			return err
		}
		now := time.Now()
		r := agentToken{
			ID: rand.Text(), ConnectionID: rand.Text(), Generation: 1,
			UserID: p.User.Id, Domain: p.User.Domain, Name: in.Name, Scope: a.Scope,
			MembershipID: a.ID, MembershipRevision: a.Revision, Purpose: agentPurpose, Tool: agentTool,
			RequestKey: reqKey, RequestHash: fingerprint, CreatedAt: now, ExpiresAt: now.Add(time.Duration(days) * 24 * time.Hour),
		}
		if !rotate {
			if a.Service == knowledgeService {
				if err := m.setCeiling(ctx, tx, d, p.User, &r, in); err != nil {
					return err
				}
			} else if len(in.ProjectIds)+len(in.EditionIds) > 0 || !slices.Equal(in.Tools, []string{agentTool}) {
				return agentBad()
			}
		}
		if rotate {
			var old agentToken
			if err := locked(tx).Where("connection_id = ? AND user_id = ? AND membership_id = ?", in.ConnectionId, p.User.Id, a.ID).Order("generation DESC").First(&old).Error; err != nil {
				return requiredRow(err)
			}
			if old.RevokedAt != nil || old.Scope != a.Scope || old.MembershipRevision != a.Revision {
				return agentDenied()
			}
			if old.Generation != in.Generation {
				return agentConflict()
			}
			previous := old.public(now, old.Generation)
			if previous.Status == "unavailable" || in.Name != "" && old.Name != in.Name || in.Purpose != "" && old.Purpose != in.Purpose || len(in.Tools) > 0 && !slices.Equal(in.Tools, previous.Tools) || len(in.ProjectIds)+len(in.EditionIds) > 0 {
				return agentBad()
			}
			r.Tool, r.Ceiling = old.Tool, old.Ceiling
			if r.Service == knowledgeService {
				if _, err := m.agentGrant(ctx, tx, d, p.User, &old); err != nil {
					return err
				}
			}
			if err := rotatePrevious(tx, &old, now, in.OverlapSeconds); err != nil {
				return err
			}
			r.ConnectionID, r.Generation, r.Name = old.ConnectionID, old.Generation+1, old.Name
		}
		raw := "arm_pat_" + rand.Text() + rand.Text()
		r.Digest = flowID(raw)
		create := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&r)
		if create.Error != nil {
			return create.Error
		}
		if create.RowsAffected != 1 {
			return agentConflict()
		}
		result = &auth.IssuedAgent{Token: raw, Connection: r.public(now, r.Generation)}
		return record(tx, AuditEvent{Operation: op, TargetID: r.ID, Outcome: "success", CompanyID: r.CompanyID, EmployeeID: r.EmployeeID, Application: r.Application, Environment: r.Environment, ConnectionID: r.ConnectionID, Generation: r.Generation})
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func (t *agentToken) reference() string { return fmt.Sprintf("%s/%d", t.ConnectionID, t.Generation) }
func rotatePrevious(tx *gorm.DB, old *agentToken, now time.Time, overlap int32) error {
	// Only the immediate predecessor can overlap the new generation.
	r := tx.Model(&agentToken{}).Where("connection_id = ? AND generation < ? AND revoked_at IS NULL", old.ConnectionID, old.Generation).UpdateColumn("revoked_at", now)
	if r.Error != nil {
		return r.Error
	}
	oldQuery := tx.Model(old).Where("revoked_at IS NULL")
	if overlap == 0 {
		return oldQuery.UpdateColumn("revoked_at", now).Error
	}
	end := minTime(old.ExpiresAt, now.Add(time.Duration(overlap)*time.Second))
	return oldQuery.UpdateColumn("expires_at", end).Error
}

func revokeAgent(tx *gorm.DB, filter agentToken, required bool) error {
	var tokens []agentToken
	if err := locked(tx).Where(&filter).Order("connection_id,generation").Find(&tokens).Error; err != nil {
		return err
	}
	if required && len(tokens) == 0 {
		return agentDenied()
	}
	now := time.Now()
	for _, t := range tokens {
		if t.RevokedAt != nil {
			continue
		}
		if err := tx.Model(&t).UpdateColumn("revoked_at", now).Error; err != nil {
			return err
		}
		if err := record(tx, AuditEvent{Operation: "revoke_agent", TargetID: t.ID, Outcome: "success", CompanyID: t.CompanyID, EmployeeID: t.EmployeeID, Application: t.Application, Environment: t.Environment, ConnectionID: t.ConnectionID, Generation: t.Generation}); err != nil {
			return err
		}
	}
	return nil
}
func (m *Manager) RevokeAgent(ctx context.Context, in *auth.RevokeAgentInput) error {
	if in == nil || !requestNumber.MatchString(in.ConnectionId) {
		return agentBad()
	}
	return m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		return revokeAgent(tx, agentToken{ConnectionID: in.ConnectionId, UserID: p.User.Id}, true)
	})
}

func (m *Manager) RevokeAllCredentials(ctx context.Context) error {
	return m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		return RevokeUser(tx, p.User.Id)
	})
}

// RevokeDeploymentAgents is called while holding the identity domain lock.
func RevokeDeploymentAgents(tx *gorm.DB, domain, application string) error {
	if domain == "" {
		return agentBad()
	}
	q := tx.Where("user_id IN (?)", tx.Model(&auth.User{}).Select("id").Where("domain = ?", domain))
	if application != "" {
		q = q.Where("application = ?", application)
	}
	if err := q.Delete(&stepUpRecord{}).Error; err != nil {
		return err
	}
	return revokeAgent(tx, agentToken{Domain: domain, Scope: Scope{Application: application}}, false)
}

// EnqueueAgentExpiry is periodic and idempotent across workers and restarts.
func EnqueueAgentExpiry(tx *gorm.DB, now time.Time) error {
	var rows []agentToken
	if err := locked(tx).Where("revoked_at IS NULL AND expires_at > ? AND expires_at <= ?", now, now.Add(7*24*time.Hour)).Find(&rows).Error; err != nil {
		return err
	}
	for _, t := range rows {
		var n int64
		if err := tx.Model(&agentToken{}).Where("connection_id = ? AND generation > ?", t.ConnectionID, t.Generation).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		notice := &Notice{ID: "agent_expiry/" + t.reference(), Kind: "agent_expiry", UserID: t.UserID, EmployeeID: t.EmployeeID, Channel: "inbox", DeliveredAt: &now}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(notice).Error; err != nil {
			return err
		}
	}
	return nil
}
