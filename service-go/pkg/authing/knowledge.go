package authing

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

const knowledgeService = "arcknowledge.v1.Knowledge"
const knowledgeTool = "knowledge"

// This list is the maximum set understood by this service. Discovery at
// ArcKnowledge intersects it with implemented handlers and connection limits.
var knowledgeTools = []string{"search_standard", "search_basis", "search_table", "read_basis", "trace_basis", "get_original_page", "compare_editions", "verify_basis"}
var hexID = regexp.MustCompile("^[0-9a-f]{64}$")

type ceiling struct {
	Disciplines, Projects, Editions, Tools []string
}

func (t *agentToken) knowledgeCeiling() (ceiling, error) {
	var c ceiling
	if t.Service != knowledgeService || t.Tool != knowledgeTool || t.Purpose != agentPurpose || jsoniter.Unmarshal(t.Ceiling, &c) != nil || len(c.Tools) == 0 || len(c.Projects) == 0 || len(c.Disciplines) == 0 {
		return c, scopeDenied()
	}
	return c, nil
}

func intersect(current, limit []string) []string {
	var result []string
	for _, code := range current {
		if slices.Contains(limit, code) {
			result = append(result, code)
		}
	}
	return result
}

func (m *Manager) deployment(s Scope, domain string) *KnowledgeService {
	for _, v := range m.Config.Knowledge {
		if s.Service == knowledgeService && s.Application == v.Application && s.Audience == v.Audience && s.Environment == v.Environment && domain == v.Domain {
			return &v
		}
	}
	return nil
}

// setCeiling only accepts a subset of current effective grants. Additional
// edition selectors are restrictions and never confer an edition permission.
func (m *Manager) setCeiling(ctx context.Context, tx *gorm.DB, d *Directory, u *auth.User, t *agentToken, in *auth.IssueAgentInput) error {
	if m.deployment(t.Scope, u.Domain) == nil || len(in.Tools) > len(knowledgeTools) || len(in.ProjectIds) > 256 || len(in.EditionIds) > 256 {
		return agentBad()
	}
	grant, err := m.knowledgeRights(ctx, tx, d, u, t.Scope, true)
	if err != nil {
		return err
	}
	c := ceiling{Disciplines: grant.Disciplines, Projects: grant.ProjectIds, Tools: slices.Clone(in.Tools), Editions: slices.Clone(in.EditionIds)}
	if len(in.ProjectIds) > 0 {
		c.Projects = intersect(c.Projects, in.ProjectIds)
		if len(c.Projects) != len(in.ProjectIds) {
			return scopeDenied()
		}
	}
	for _, id := range c.Editions {
		if !dataID.MatchString(id) {
			return agentBad()
		}
	}
	for _, v := range [][]string{c.Editions, c.Tools} {
		slices.Sort(v)
		if len(slices.Compact(v)) != len(v) {
			return agentBad()
		}
	}
	if len(intersect(grant.Tools, c.Tools)) != len(c.Tools) {
		return scopeDenied()
	}
	t.Tool = knowledgeTool
	t.Ceiling, err = jsoniter.Marshal(c)
	return err
}

func fingerprint(parts ...any) string {
	raw, err := jsoniter.Marshal(parts)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

// Only values resolved by the directory, current policies and the trusted
// application import enter the result. No public request contains a subject.
func (m *Manager) knowledgeRights(ctx context.Context, tx *gorm.DB, d *Directory, u *auth.User, s Scope, agent bool) (*auth.KnowledgeGrant, error) {
	e, a, jobs := d.Resolve(u, s)
	if len(jobs) == 0 || !u.Active || u.Locked || u.Disabled || m.deployment(s, u.Domain) == nil {
		return nil, scopeDenied()
	}
	local := *m
	local.DB = tx
	rights := &actionSet{}
	p := &Principal{User: u, Session: Session{Scope: s}}
	resource := "system:knowledge." + s.Application
	decision, err := local.collectActions(ctx, p, resource, "read", d, rights)
	if err != nil {
		return nil, err
	}
	if !decision.Allowed || agent && !rights.has("mcp") {
		return nil, scopeDenied()
	}
	var q Qualification
	err = tx.First(&q, "domain=? AND application=? AND employee_id=?", u.Domain, a.Id, e.Id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, scopeDenied()
	}
	if err != nil {
		return nil, DBError(err)
	}
	if q.CompanyID != s.CompanyID || q.Environment != s.Environment || q.Revision < 1 || !q.ExpiresAt.After(time.Now()) || len(q.ProjectIDs) == 0 || len(q.Disciplines) == 0 {
		return nil, scopeDenied()
	}
	out := &auth.KnowledgeGrant{SubjectId: u.Id, EmployeeId: e.Id, CompanyId: e.CompanyId, Domain: u.Domain, ProjectIds: q.ProjectIDs, Disciplines: q.Disciplines, CanPublish: !agent && rights.has("publish") && rights.has("search") && rights.has("search_standard")}
	for _, key := range knowledgeTools {
		if strings.HasPrefix(key, "search_") && !rights.has("search") {
			continue
		}
		if rights.has(key) {
			out.Tools = append(out.Tools, key)
		}
	}
	if len(out.Tools) == 0 {
		return nil, scopeDenied()
	}
	slices.Sort(rights.revisions)
	out.Version = fingerprint(u.Id, s, jobs, rights.revisions, q, out.Tools, out.CanPublish, agent)
	if out.Version == "" {
		return nil, scopeDenied()
	}
	return out, nil
}

type knowledgeTask struct {
	ID                              string `gorm:"primaryKey;size:64"`
	Digest                          string `gorm:"uniqueIndex;size:64"`
	Scope                           `gorm:"embedded"`
	Domain, UserID, Target, Version string
	AccountVersion                  int64
	ExpiresAt                       time.Time `gorm:"index"`
}

func (knowledgeTask) TableName() string { return "auth_knowledge_tasks" }

type taskIdentity struct {
	id, domain, user string
	scope            Scope
}

func (m *Manager) authenticateTask(ctx context.Context, _ credential.Method, _ any) (context.Context, error) {
	return credential.Verify(ctx, func(ctx context.Context, raw string) (*taskIdentity, error) {
		if !strings.HasPrefix(raw, "arm_task_") || len(raw) > 128 {
			return nil, core.NewUnauthenticatedError("invalid task")
		}
		var t knowledgeTask
		err := m.DB.WithContext(ctx).Select("id", "domain", "user_id", "employee_id", "company_id", "application", "environment").First(&t, "digest=?", flowID(raw)).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, core.NewUnauthenticatedError("invalid task")
		}
		if err != nil {
			return nil, err
		}
		return &taskIdentity{t.ID, t.Domain, t.UserID, t.Scope}, nil
	})
}

func (m *Manager) agentGrant(ctx context.Context, tx *gorm.DB, d *Directory, u *auth.User, t *agentToken) (*auth.KnowledgeGrant, error) {
	if t.UserID != u.Id || t.Domain != u.Domain || t.RevokedAt != nil || !time.Now().Before(t.ExpiresAt) {
		return nil, invalidPAT()
	}
	c, err := t.knowledgeCeiling()
	if err != nil {
		return nil, err
	}
	membership, err := loadMembership(tx, u, d, t.EmployeeID, t.Application, t.Environment)
	if err != nil {
		return nil, err
	}
	if t.Scope != membership.Scope || t.MembershipRevision != membership.Revision || t.MembershipID != membership.ID || t.ExpiresAt.After(t.CreatedAt.Add(time.Duration(membership.MaxDays)*24*time.Hour)) {
		return nil, scopeDenied()
	}
	grant, err := m.knowledgeRights(ctx, tx, d, u, t.Scope, true)
	if err != nil {
		return nil, err
	}
	grant.Tools = intersect(grant.Tools, c.Tools)
	grant.ProjectIds = intersect(grant.ProjectIds, c.Projects)
	grant.Disciplines = intersect(grant.Disciplines, c.Disciplines)
	if len(grant.Tools) == 0 || len(grant.ProjectIds) == 0 || len(grant.Disciplines) == 0 {
		return nil, scopeDenied()
	}
	grant.EditionIds = c.Editions
	grant.ConnectionId, grant.Generation, grant.CredentialId = t.ConnectionID, t.Generation, t.ID
	grant.Version = fingerprint(grant.Version, t.ID, t.Generation, membership.Revision, c)
	return grant, nil
}

// ResolveKnowledge is reachable only through four separately bound endpoints.
// The service authenticator and the bearer are both required, including for
// registration. Task checks never accept an employee or agent credential.
func (m *Manager) ResolveKnowledge(ctx context.Context, op string, in *auth.KnowledgeRequest) (*auth.KnowledgeGrant, error) {
	if in == nil || in.Service != knowledgeService {
		return nil, scopeDenied()
	}
	requested := Scope{Application: in.Application, Environment: in.Environment, Audience: in.Audience, Service: in.Service}
	var domain string
	for _, v := range m.Config.Knowledge {
		if v.Application == in.Application {
			domain = v.Domain
		}
	}
	svc := m.deployment(requested, domain)
	if svc == nil {
		return nil, scopeDenied()
	}
	if err := credential.RequireService(ctx, svc.ServiceDigest); err != nil {
		return nil, err
	}
	task := op == "delegate_knowledge_task" || op == "resolve_knowledge_task"
	confirm := op == "resolve_knowledge" && in.Purpose == "connect"
	if task && (in.Purpose != "publish" || !hexID.MatchString(in.Target)) || !task && in.Target != "" || !confirm && (in.ConnectionId != "" || in.Generation != 0) {
		return nil, agentBad()
	}
	if !task && !confirm && !(op == "resolve_knowledge" && in.Purpose == "human_read" || op == "resolve_knowledge_agent" && in.Purpose == agentPurpose) {
		return nil, scopeDenied()
	}
	var grant *auth.KnowledgeGrant
	err := m.Transaction(ctx, func(tx *gorm.DB) error {
		d, err := LoadDirectory(tx, domain, true)
		if err != nil {
			return err
		}
		var u *auth.User
		var s Scope
		var token *agentToken
		var job knowledgeTask
		switch op {
		case "resolve_knowledge", "delegate_knowledge_task":
			p, err := Current(ctx)
			if err != nil {
				return err
			}
			u, err = m.confirmSession(tx, p)
			if err != nil {
				return err
			}
			s = p.Session.Scope
			if confirm {
				if !requestNumber.MatchString(in.ConnectionId) || in.Generation < 1 {
					return agentBad()
				}
				token = &agentToken{}
				if err := locked(tx).First(token, "connection_id=? AND generation=? AND user_id=?", in.ConnectionId, in.Generation, u.Id).Error; err != nil {
					return requiredRow(err)
				}
				if token.Scope != s {
					return scopeDenied()
				}
			}
		case "resolve_knowledge_agent":
			id, ok := credential.Verified[agentIdentity](ctx)
			if !ok || id.domain != domain {
				return invalidPAT()
			}
			token = &agentToken{}
			if err := tx.First(token, "id=? AND domain=?", id.id, domain).Error; err != nil {
				return requiredRow(err)
			}
			s = token.Scope
			u = &auth.User{}
			if err := locked(tx).First(u, "id=? AND domain=?", token.UserID, domain).Error; err != nil {
				return requiredRow(err)
			}
		case "resolve_knowledge_task":
			id, ok := credential.Verified[taskIdentity](ctx)
			if !ok || id.domain != domain {
				return scopeDenied()
			}
			if err := locked(tx).First(&job, "id=? AND domain=?", id.id, domain).Error; err != nil {
				return requiredRow(err)
			}
			if job.Target != in.Target || !job.ExpiresAt.After(time.Now()) {
				return scopeDenied()
			}
			s = job.Scope
			u = &auth.User{}
			if err := locked(tx).First(u, "id=? AND domain=?", job.UserID, domain).Error; err != nil {
				return requiredRow(err)
			}
			if job.AccountVersion != u.SessionVersion {
				return scopeDenied()
			}
		default:
			return scopeDenied()
		}
		if domain != u.Domain || s.Application != requested.Application || s.Environment != requested.Environment || s.Audience != requested.Audience || s.Service != requested.Service {
			return scopeDenied()
		}
		if token != nil {
			grant, err = m.agentGrant(ctx, tx, d, u, token)
			if err != nil {
				return err
			}
			if !confirm {
				now := time.Now()
				result := tx.Model(token).Where("revoked_at IS NULL AND expires_at > ?", now).UpdateColumn("last_use_time", now)
				if result.Error != nil {
					return result.Error
				}
				if result.RowsAffected != 1 {
					return invalidPAT()
				}
			}
		} else {
			grant, err = m.knowledgeRights(ctx, tx, d, u, s, false)
			if err != nil {
				return err
			}
			if task {
				if !grant.CanPublish {
					return scopeDenied()
				}
				if op == "delegate_knowledge_task" {
					raw := "arm_task_" + rand.Text() + rand.Text()
					job = knowledgeTask{ID: rand.Text(), Digest: flowID(raw), Scope: s, Domain: domain, UserID: u.Id, AccountVersion: u.SessionVersion, Target: in.Target, Version: grant.Version, ExpiresAt: time.Now().Add(5 * time.Minute)}
					if err := tx.Where("expires_at <= ?", time.Now()).Delete(&knowledgeTask{}).Error; err != nil {
						return err
					}
					if err := tx.Create(&job).Error; err != nil {
						return err
					}
					grant.TaskToken = raw
				} else if job.Version != grant.Version {
					return scopeDenied()
				}
				grant.CredentialId = job.ID
				grant.Tools = nil
			} else {
				p, _ := Current(ctx)
				grant.CredentialId = p.Session.ID
				// The caller binds the session via CredentialId. Keep the rights
				// version comparable with the one pinned by the task delegation.
			}
		}
		if grant.Version == "" {
			return scopeDenied()
		}
		grant.RequestId = credential.RequestID(tx.Statement.Context)
		return record(tx, AuditEvent{Domain: u.Domain, ActorID: u.Id, EmployeeID: s.EmployeeID, CompanyID: s.CompanyID, Environment: s.Environment, Application: s.Application, TargetID: grant.CredentialId, Operation: op, Outcome: "success", Reason: in.Purpose, PolicyVersion: grant.Version, ConnectionID: grant.ConnectionId, Generation: grant.Generation})
	})
	if err != nil {
		if core.AsError(err) != nil {
			return nil, err
		}
		return nil, DBError(err)
	}
	return grant, nil
}
