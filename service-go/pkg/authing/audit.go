package authing

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"gorm.io/gorm"
)

// AuditEvent stores identifiers and bounded codes only. Never serialize
// requests, responses, credentials, SQL, or underlying errors into this table.
type AuditEvent struct {
	Channel, ConnectionID, PolicyVersion            string
	Generation, ElapsedMs                           int64
	QuotaUsed, QuotaLimit                           int32
	ID                                              string    `gorm:"primaryKey;size:64"`
	RequestID                                       string    `gorm:"index;size:64"`
	OccurredAt                                      time.Time `gorm:"index"`
	EmployeeID, CompanyID, Application, Environment string
	ActorID                                         string
	Domain                                          string
	Operation                                       string
	TargetID                                        string
	Outcome                                         string
	Reason                                          string
}

func (AuditEvent) TableName() string { return "auth_audit_events" }

// PendingEvent references an immutable event. Consumers must deduplicate by
// EventID and remove this row only after durable acknowledgement.
type PendingEvent struct {
	DispatchState
	EventID   string    `gorm:"primaryKey;size:64"`
	CreatedAt time.Time `gorm:"index"`
}

func (PendingEvent) TableName() string { return "auth_audit_pending" }

func record(tx *gorm.DB, event AuditEvent) error {
	return recordForAccount(tx, event, "")
}

// An unsuccessful login can identify a targeted account without authenticating
// an actor. Only the authentication flow can supply that resolved account ID.
func recordForAccount(tx *gorm.DB, event AuditEvent, subject string) error {
	ctx := credential.WithRequestID(tx.Statement.Context)
	event.RequestID = credential.RequestID(ctx)
	if actor, err := Current(ctx); err == nil {
		event.ActorID = actor.User.Id
		if event.CompanyID == "" && event.Application == "" {
			event.EmployeeID, event.CompanyID, event.Application, event.Environment = actor.Session.EmployeeID, actor.Session.CompanyID, actor.Session.Application, actor.Session.Environment
		}
		event.Domain = actor.User.Domain
	}
	enrichEvent(ctx, &event)
	// Bind personal security events at event time only. A dual-employment
	// login must not expose the other company's activity to either auditor.
	if subject == "" {
		subject = event.ActorID
	}
	if event.Domain != "" && event.CompanyID == "" && subject != "" && event.Application == "" {
		switch event.Operation {
		case "sign_in", "send_code", "verify_authentication", "recovery", "issue_recovery_codes", "change_password", "begin_security_factor", "reset_password", "logout", "revoke_all_credentials":
			var employees []auth.Employee
			if err := tx.Select("id", "company_id").Where("domain = ? AND user_id = ? AND left_time IS NULL", event.Domain, subject).Limit(2).Find(&employees).Error; err != nil {
				return core.NewUnavailableError("audit unavailable")
			}
			if len(employees) == 1 {
				event.CompanyID, event.EmployeeID = employees[0].CompanyId, employees[0].Id
			}
		}
	}
	event.ID = rand.Text()
	event.OccurredAt = time.Now().UTC()
	if err := tx.Create(&event).Error; err != nil {
		return core.NewUnavailableError("audit unavailable")
	}
	if err := tx.Create(&PendingEvent{EventID: event.ID, CreatedAt: event.OccurredAt}).Error; err != nil {
		return core.NewUnavailableError("audit unavailable")
	}
	return nil
}

// RecordChange must be called on the transaction performing the mutation.
func RecordChange(tx *gorm.DB, operation, target string) error {
	return record(tx, AuditEvent{Operation: operation, TargetID: target, Outcome: "success"})
}

func Mutate(db *gorm.DB, operation, target string, fn func(*gorm.DB) error) error {
	return db.Transaction(func(tx *gorm.DB) error {
		if err := fn(tx); err != nil {
			return err
		}
		return RecordChange(tx, operation, target)
	})
}

// A rejected verification can update lockout counters. Its denial is
// committed with the counter, so observation must not duplicate the event.
type recordedDenial struct{ error }

func (d *recordedDenial) Unwrap() error { return d.error }
func VerificationDenied() error {
	return &recordedDenial{core.NewUnauthenticatedError("invalid credentials or account unavailable")}
}

func RecordDenial(tx *gorm.DB, operation string, u *auth.User) error {
	return record(tx, AuditEvent{Operation: operation, Domain: u.Domain, TargetID: u.Id, Outcome: "denied", Reason: "unauthenticated"})
}

// Resolver handles dynamic resource extraction from the typed request.
type Resolver func(context.Context, *Manager, string, any) error

func (m *Manager) Enforcement(resolve Resolver) (*credential.Enforcement, error) {
	if m == nil || m.DB == nil || m.JWT == nil || len(m.JWT.Key) < 32 {
		return nil, core.NewUnavailableError("security provider unavailable")
	}
	database, err := m.DB.DB()
	if err != nil {
		return nil, err
	}
	if err = database.Ping(); err != nil {
		return nil, err
	}
	if err = m.Config.validate(); err != nil {
		return nil, err
	}
	return &credential.Enforcement{
		Check: func(method credential.Method) error {
			if (method.Credential == "task") != (method.RPC == "/armory.auth.v1.Authing/resolve_knowledge_task") {
				return fmt.Errorf("invalid task boundary for %s", method.RPC)
			}
			if (method.Credential == "pat") != (method.RPC == "/armory.auth.v1.Authing/probe_agent" || method.RPC == "/armory.auth.v1.Authing/resolve_knowledge_agent") {
				return fmt.Errorf("invalid PAT boundary for %s", method.RPC)
			}
			switch method.Access {
			case "resolver":
				fileRule := (method.RPC == "/armory.file.v1.File/preview_file" && method.Requirement == "file.preview") || (method.RPC == "/armory.file.v1.File/download_file" && method.Requirement == "file.download")
				unitableRule := strings.HasPrefix(method.RPC, "/armory.unitable.v1.Unitable/") && strings.HasPrefix(method.Requirement, "unitable.")
				if resolve == nil || !(fileRule || unitableRule) {
					return fmt.Errorf("unresolved action for %s", method.RPC)
				}
			case "resource":
			default:
				if method.Requirement != "auth."+method.Name {
					return fmt.Errorf("unregistered requirement %s", method.RPC)
				}
			}
			return nil
		},
		VerifyTask: m.authenticateTask,
		VerifyPAT: func(ctx context.Context, method credential.Method, req any) (context.Context, error) {
			return m.AuthenticatePAT(ctx, req)
		},
		Verify: func(ctx context.Context, method credential.Method, req any) (context.Context, error) {
			if method.Credential == "challenge" {
				var ref string
				switch in := req.(type) {
				case *pb.SendCodeRequest:
					ref = in.GetInput().GetFlowId()
				case *pb.VerifyAuthenticationRequest:
					ref = in.GetInput().GetFlowId()
				case *pb.CompleteAuthenticationRequest:
					ref = in.GetInput().GetFlowId()
				case *pb.CancelAuthenticationRequest:
					ref = in.GetInput().GetFlowId()
				default:
					return ctx, invalidFlow()
				}
				if ref == "" || len(ref) > 128 {
					return ctx, invalidFlow()
				}
				var count int64
				if err := m.DB.WithContext(ctx).Model(&Flow{}).Where("id = ? AND legacy = ? AND expires_at > ? AND attempts < ? AND policy_version = ?", flowID(ref), false, time.Now(), m.Config.risk().MaxFailures, m.Config.version()).Count(&count).Error; err != nil {
					return ctx, DBError(err)
				}
				if count != 1 {
					return ctx, invalidFlow()
				}
				return ctx, nil
			}
			return m.Authenticate(ctx, method.Credential == "activation")
		},
		Authorize: func(ctx context.Context, method credential.Method, req any) error {
			if err := m.checkUsage(ctx, method); err != nil {
				return err
			}
			if method.Credential == "task" || method.Credential == "pat" || method.Credential == "none" || method.Credential == "challenge" {
				return nil
			}
			p, err := Current(ctx)
			if err != nil {
				return err
			}
			if method.Credential == "activation" {
				if p.Session.Purpose != "activation" {
					return invalidFlow()
				}
				return nil
			}
			if p.Session.Application != "" {
				if method.Access == "resource" || method.Access == "resolver" {
					if method.RPC != "/"+p.Session.Service+"/"+method.Name {
						return core.NewPermissionDeniedError("wrong service")
					}
				} else {
					switch method.Name {
					case "resolve_knowledge", "delegate_knowledge_task", "begin_step_up", "verify_step_up", "get_current_user", "get_my_sessions", "revoke_session", "switch_company", "check_access", "logout", "refresh_session":
					default:
						return core.NewPermissionDeniedError("personal session required")
					}
				}
			}
			switch method.Access {
			case "admin":
				_, err := RequireAdmin(ctx)
				return err
			case "self", "delegated":
				return nil // handler verifies subject and delegation against stored objects
			case "resource":
				id, action, _ := strings.Cut(method.Requirement, "/")
				if id == "system:workbench" && p.Session.EmployeeID == "" {
					return core.NewPermissionDeniedError("employee session required")
				}
				err = m.Require(ctx, id, action)
			case "resolver":
				err = resolve(ctx, m, method.Requirement, req)
			default:
				return core.NewPermissionDeniedError("method unavailable")
			}
			if err != nil {
				return err
			}
			// A failed decision audit must stop a write before dispatch.
			return m.Transaction(ctx, func(tx *gorm.DB) error {
				return record(tx, AuditEvent{Operation: method.Name, TargetID: method.Requirement, Outcome: "allowed", Reason: "policy_allow"})
			})
		},
		Observe: func(ctx context.Context, method credential.Method, response any, failure error) (observed error) {
			if stat, _ := ctx.Value(usageKey{}).(*usage); stat != nil {
				defer func() {
					if observed != nil {
						failure = observed
					}
					observeDecision(method.Name, stat.start, failure)
				}()
			}
			if method.Name == "probe_agent" {
				return nil
			}
			if decision, ok := response.(*auth.AccessDecision); ok && decision != nil && !decision.Allowed {
				failure = core.NewPermissionDeniedError("permission denied")
			}
			var committed *recordedDenial
			if errors.As(failure, &committed) {
				return nil
			}
			if failure == nil {
				if method.Name != "check_access" {
					return nil
				}
				return m.Transaction(ctx, func(tx *gorm.DB) error {
					return record(tx, AuditEvent{Operation: method.Name, TargetID: method.Requirement, Outcome: "success", Reason: "allowed"})
				})
			}
			return credential.ObserveFailure(ctx, failure, func(ctx context.Context, f credential.Failure) error {
				return m.Transaction(ctx, func(tx *gorm.DB) error {
					return record(tx, AuditEvent{Operation: method.Name, TargetID: method.Requirement, Outcome: "denied", Reason: f.Reason})
				})
			})
		},
		Transport: m.observeTransport,
	}, nil
}
