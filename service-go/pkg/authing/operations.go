package authing

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/go-kit/kit/endpoint"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

// The same identity, application and connection share a counter across all
// workers using this authentication database. Limits are per minute.
type OperationsConfig struct {
	Account       int `json:"account"`
	Application   int `json:"application"`
	Connection    int `json:"connection"`
	RetentionDays int `json:"retentionDays"`
}

func (c Config) operations() OperationsConfig {
	var o OperationsConfig
	if c.Operations != nil {
		o = *c.Operations
	}
	if o.RetentionDays == 0 {
		o.RetentionDays = 180
	}
	return o
}
func (o OperationsConfig) validate() error {
	for _, limit := range []int{o.Account, o.Application, o.Connection} {
		if limit < 0 || limit > 100000000 {
			return fmt.Errorf("invalid request limit")
		}
	}
	if o.RetentionDays < 1 || o.RetentionDays > 36500 {
		return fmt.Errorf("invalid audit retention")
	}
	return nil
}

type usageKey struct{}
type usage struct {
	start                                         time.Time
	subject, domain, channel, connection, version string
	generation                                    int64
	scope                                         Scope
	used, limit                                   int
}

func (m *Manager) observeTransport(next endpoint.Endpoint) endpoint.Endpoint {
	return TransportErrors(func(ctx context.Context, req any) (any, error) {
		stat := &usage{start: time.Now(), channel: "interactive", version: m.Config.version()}
		return next(context.WithValue(ctx, usageKey{}, stat), req)
	})
}

func enrichEvent(ctx context.Context, e *AuditEvent) {
	if s, _ := ctx.Value(usageKey{}).(*usage); s != nil {
		if e.ActorID == "" {
			e.ActorID = s.subject
		}
		if e.Domain == "" {
			e.Domain = s.domain
		}
		if e.CompanyID == "" && e.Application == "" {
			e.CompanyID, e.EmployeeID, e.Application, e.Environment = s.scope.CompanyID, s.scope.EmployeeID, s.scope.Application, s.scope.Environment
		}
		if e.Channel == "" {
			e.Channel = s.channel
		}
		if e.ConnectionID == "" {
			e.ConnectionID, e.Generation = s.connection, s.generation
		}
		if e.PolicyVersion == "" {
			e.PolicyVersion = s.version
		}
		e.QuotaUsed, e.QuotaLimit = int32(s.used), int32(s.limit)
		e.ElapsedMs = time.Since(s.start).Milliseconds()
	}
	if e.Channel == "" {
		e.Channel = "internal"
	}
}

func (m *Manager) checkUsage(ctx context.Context, method credential.Method) error {
	s, _ := ctx.Value(usageKey{}).(*usage)
	if s == nil {
		return core.NewUnavailableError("observation missing")
	}
	switch method.Credential {
	case "pat":
		id, ok := credential.Verified[agentIdentity](ctx)
		if !ok {
			return invalidPAT()
		}
		s.subject, s.domain, s.channel, s.connection, s.generation, s.scope = id.user, id.domain, "agent", id.connection, id.generation, id.scope
	case "task":
		id, ok := credential.Verified[taskIdentity](ctx)
		if !ok {
			return agentDenied()
		}
		s.subject, s.domain, s.channel, s.scope = id.user, id.domain, "task", id.scope
	case "session", "activation":
		p, err := Current(ctx)
		if err != nil {
			return err
		}
		s.subject, s.domain, s.scope = p.User.Id, p.User.Domain, p.Session.Scope
	default:
		// Failed password attempts and sends have separate pre-login quotas.
		return nil
	}
	o := m.Config.operations()
	if o.Account == 0 && o.Application == 0 && o.Connection == 0 {
		return nil
	}
	blocked := ""
	err := m.Transaction(ctx, func(tx *gorm.DB) error {
		for _, item := range []struct {
			kind, id string
			max      int
		}{{"account", s.subject, o.Account}, {"application", s.scope.Application, o.Application}, {"connection", s.connection, o.Connection}} {
			if item.id == "" || item.max == 0 {
				continue
			}
			key := fingerprint("request", s.domain, item.kind, item.id)
			n, err := credential.TakeQuota(tx, key, item.max, s.start, time.Minute)
			if err != nil && !core.IsResourceExhaustedError(err) {
				return err
			}
			if int64(n)*int64(s.limit) >= int64(s.used)*int64(item.max) {
				s.used, s.limit = n, item.max
			}
			if err != nil {
				blocked = item.kind
				// Deduplicate burst notifications across workers. Do not
				// deliver the identity of another application's users.
				_, notifyErr := credential.TakeQuota(tx, "notify/"+key, 1, s.start, time.Minute)
				if notifyErr == nil {
					if err := Notify(tx, s.subject, "rate_limited_"+item.kind, "inbox", s.subject); err != nil {
						return err
					}
				} else if !core.IsResourceExhaustedError(notifyErr) {
					return notifyErr
				}
				return record(tx, AuditEvent{Operation: method.Name, Outcome: "denied", Reason: "rate_limited_" + item.kind})
			}
		}
		return nil
	})
	if err != nil {
		return core.NewUnavailableError("quota unavailable")
	}
	if blocked != "" {
		return &recordedDenial{core.NewResourceExhaustedError("rate limited")}
	}
	return nil
}

func RecordScopedChange(tx *gorm.DB, operation, target string, scope Scope) error {
	return record(tx, AuditEvent{Operation: operation, TargetID: target, Outcome: "success", CompanyID: scope.CompanyID, EmployeeID: scope.EmployeeID, Application: scope.Application, Environment: scope.Environment})
}

// A company-wide grant can be narrowed by a filter. An application-bound
// grant can never be used to query the whole company. There is no admin bypass.
func canOperate(d *Directory, u *auth.User, kind, company, application string) bool {
	if company == "" || !d.Enabled() || u.Domain != d.Domains[0].Id {
		return false
	}
	app := FindID(d.Applications, application)
	if application != "" && app == nil {
		return false
	}
	for _, v := range d.Delegations {
		if v.DepartmentId != "" || v.IncludeDescendants || v.Application != "" && v.Application != application {
			continue
		}
		if d.Delegate(v, u.Id, kind, company, v.Application, v.Environment) {
			return true
		}
	}
	return false
}

func canManageAgent(d *Directory, u *auth.User, e *auth.Employee, app *auth.Application) bool {
	if e == nil || app == nil || u.Domain != e.Domain || app.Domain != u.Domain {
		return false
	}
	if u.IsAdmin {
		return true
	}
	if u.Id == e.UserId || app.Disabled {
		return false
	}
	jobs := d.Jobs(e)
	for _, v := range d.Delegations {
		if !d.Delegate(v, u.Id, "application", e.CompanyId, app.Id, app.Environment) {
			continue
		}
		if v.DepartmentId == "" {
			return true
		}
		if len(jobs) > 0 && !slices.ContainsFunc(jobs, func(job *auth.Assignment) bool { return !d.InDepartment(v, job.DepartmentId) }) {
			return true
		}
	}
	return false
}

// BatchRevokeAgents never accepts a partial match. Check every generation's
// company and deployment before modifying any one of them.
func (m *Manager) BatchRevokeAgents(ctx context.Context, in *auth.AgentBatch) (*auth.SecurityResult, error) {
	if in == nil || in.CompanyId == "" || in.Application == "" || len(in.ConnectionIds) == 0 || len(in.ConnectionIds) > 200 ||
		!slices.Contains([]string{"incident", "rotation", "departure", "maintenance"}, in.Reason) {
		return nil, agentBad()
	}
	ids := slices.Clone(in.ConnectionIds)
	slices.Sort(ids)
	for i, id := range ids {
		if !requestNumber.MatchString(id) || i > 0 && id == ids[i-1] {
			return nil, agentBad()
		}
	}
	out := &auth.SecurityResult{Preview: in.Preview}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		a := FindID(d.Applications, in.Application)
		if a == nil || !p.User.IsAdmin && !canOperate(d, p.User, "risk", in.CompanyId, in.Application) {
			return agentDenied()
		}
		var tokens []agentToken
		if err := locked(tx).Where("domain=? AND connection_id IN ?", p.User.Domain, ids).Order("connection_id,generation").Find(&tokens).Error; err != nil {
			return err
		}
		found := map[string]bool{}
		for _, t := range tokens {
			if t.CompanyID != in.CompanyId || t.Application != a.Id || t.Environment != a.Environment {
				return agentDenied()
			}
			found[t.ConnectionID] = true
		}
		if len(found) != len(ids) {
			return agentDenied()
		}
		now := time.Now()
		for _, t := range tokens {
			if t.RevokedAt != nil {
				continue
			}
			out.Count++
			if in.Preview {
				continue
			}
			q := tx.Model(&t).Where("revoked_at IS NULL").UpdateColumn("revoked_at", now)
			if q.Error != nil {
				return q.Error
			}
			if q.RowsAffected != 1 {
				return agentConflict()
			}
			if err := record(tx, AuditEvent{CompanyID: t.CompanyID, EmployeeID: t.EmployeeID, Application: t.Application, Environment: t.Environment, ConnectionID: t.ConnectionID, Generation: t.Generation, Operation: "batch_revoke_agents", TargetID: t.ID, Outcome: "success", Reason: in.Reason}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func auditRow(e AuditEvent) *auth.AuditEntry {
	return &auth.AuditEntry{Id: e.ID, RequestId: e.RequestID, EventTime: core.FromTime(e.OccurredAt), ActorId: e.ActorID, CompanyId: e.CompanyID, EmployeeId: e.EmployeeID, Application: e.Application, Environment: e.Environment, ConnectionId: e.ConnectionID, Generation: e.Generation, Operation: e.Operation, TargetId: e.TargetID, Channel: e.Channel, Reason: e.Reason, Outcome: e.Outcome, ElapsedMs: e.ElapsedMs, QuotaUsed: e.QuotaUsed, QuotaLimit: e.QuotaLimit, PolicyVersion: e.PolicyVersion}
}

func auditScope(tx *gorm.DB, domain, company, app string) *gorm.DB {
	q := tx.Model(&AuditEvent{}).Where("domain=? AND company_id=?", domain, company)
	if app != "" {
		q = q.Where("application=?", app)
	}
	return q
}

func (m *Manager) Audit(ctx context.Context, in *auth.AuditQuery, export bool) (*auth.AuditPage, error) {
	if in == nil || in.CompanyId == "" || in.Offset < 0 || in.Offset > 1000000 || in.Limit < 0 || in.Limit > 1000 || !ValidPeriod(in.StartTime, in.EndTime) || !export && in.Proof != "" {
		return nil, agentBad()
	}
	end := time.Now().UTC()
	if in.EndTime != nil {
		end = in.EndTime.ToTime()
	}
	start := end.AddDate(0, 0, -30)
	if in.StartTime != nil {
		start = in.StartTime.ToTime()
	}
	if !start.Before(end) || end.Sub(start) > 366*24*time.Hour {
		return nil, agentBad()
	}
	limit := int(in.Limit)
	if limit == 0 {
		limit = 100
	}
	out := &auth.AuditPage{RetentionDays: int32(m.Config.operations().RetentionDays)}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		if !canOperate(d, p.User, "audit_read", in.CompanyId, in.Application) {
			return agentDenied()
		}
		op := "query_audit"
		if export {
			op = "export_audit"
			if !canOperate(d, p.User, "audit_export", in.CompanyId, in.Application) {
				return agentDenied()
			}
			if err := m.consumeStep(tx, p, in.Proof, in.Application, op, in.CompanyId, ""); err != nil {
				return err
			}
		}
		q := auditScope(tx, p.User.Domain, in.CompanyId, in.Application).Where("occurred_at>=? AND occurred_at<?", start.UTC(), end.UTC())
		for _, pair := range [][2]string{{"actor_id = ?", in.ActorId}, {"employee_id = ?", in.EmployeeId}, {"connection_id = ?", in.ConnectionId}, {"operation = ?", in.Operation}, {"request_id = ?", in.RequestId}, {"outcome = ?", in.Outcome}, {"channel = ?", in.Channel}} {
			if len(pair[1]) > 191 {
				return agentBad()
			}
			if pair[1] != "" {
				q = q.Where(pair[0], pair[1])
			}
		}
		// Rank the already scoped events once. Keep the timestamp column intact
		// (SQLite returns MAX(timestamp) as text) and avoid one query per group.
		type total struct {
			Outcome, Reason string
			Count, Elapsed  int64
			OccurredAt      time.Time
		}
		ranked := q.Session(&gorm.Session{}).Select(`outcome, reason, occurred_at,
			COUNT(*) OVER (PARTITION BY outcome, reason) AS event_count,
			SUM(COALESCE(elapsed_ms, 0)) OVER (PARTITION BY outcome, reason) AS elapsed,
			ROW_NUMBER() OVER (PARTITION BY outcome, reason ORDER BY occurred_at DESC) AS position_in_group`)
		var rows []total
		if err := tx.Table("(?) AS ranked", ranked).
			Select("outcome, reason, occurred_at, event_count AS count, elapsed").
			Where("position_in_group = 1").Order("outcome, reason").Scan(&rows).Error; err != nil {
			return err
		}
		for _, r := range rows {
			out.Totals = append(out.Totals, &auth.AuditTotal{Outcome: r.Outcome, Reason: r.Reason, Count: r.Count, ElapsedMs: r.Elapsed, LastTime: core.FromTime(r.OccurredAt)})
			out.Count += r.Count
		}
		var entries []AuditEvent
		if err := q.Order("occurred_at DESC, id DESC").Limit(limit).Offset(int(in.Offset)).Find(&entries).Error; err != nil {
			return err
		}
		var lines []byte
		for _, e := range entries {
			row := auditRow(e)
			if export {
				raw, err := jsoniter.Marshal(row)
				if err != nil {
					return core.NewUnavailableError("audit export unavailable")
				}
				lines = append(lines, raw...)
				lines = append(lines, '\n')
			} else {
				out.Entries = append(out.Entries, row)
			}
		}
		out.ExportData = string(lines)
		return RecordScopedChange(tx, op, in.CompanyId, Scope{CompanyID: in.CompanyId, Application: in.Application})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (m *Manager) PurgeAudit(ctx context.Context, in *auth.AuditCleanup) (*auth.SecurityResult, error) {
	if in == nil || in.CompanyId == "" || in.BeforeTime == nil || !ValidPeriod(nil, in.BeforeTime) || in.Preview && in.Proof != "" {
		return nil, agentBad()
	}
	before := in.BeforeTime.ToTime().UTC()
	if before.After(time.Now().UTC().AddDate(0, 0, -m.Config.operations().RetentionDays)) {
		return nil, agentDenied()
	}
	out := &auth.SecurityResult{Preview: in.Preview}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, d *Directory) error {
		if !canOperate(d, p.User, "audit_purge", in.CompanyId, in.Application) {
			return agentDenied()
		}
		// Never orphan an unacknowledged outbox event, even in a cleanup.
		q := auditScope(tx, p.User.Domain, in.CompanyId, in.Application).Where("occurred_at < ? AND NOT EXISTS (SELECT 1 FROM auth_audit_pending AS ap WHERE ap.event_id=auth_audit_events.id)", before)
		if in.Preview {
			return q.Count(&out.Count).Error
		}
		if err := m.consumeStep(tx, p, in.Proof, in.Application, "purge_audit", in.CompanyId, ""); err != nil {
			return err
		}
		result := q.Delete(&AuditEvent{})
		if result.Error != nil {
			return result.Error
		}
		out.Count = result.RowsAffected
		return RecordScopedChange(tx, "purge_audit", in.CompanyId, Scope{CompanyID: in.CompanyId, Application: in.Application})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
