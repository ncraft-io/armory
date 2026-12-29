package authing

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/db"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/pkg/model"
	"github.com/ncraft-io/ncraft/go/pkg/gokit/credential"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/auth/jwt"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/config"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type Manager struct {
	Sender CodeSender
	DB     *gorm.DB
	JWT    *jwt.JWT
	Config Config
}

var defaultOnce sync.Once
var defaultManager *Manager
var defaultError error

// Default fails closed. No configuration or JWT exception can disable auth.
func Default() (*Manager, error) {
	defaultOnce.Do(func() {
		cfg := Config{}
		if config.Get("authing").Null() || config.ScanFrom(&cfg, "authing") != nil {
			defaultError = fmt.Errorf("invalid authing configuration")
			return
		}
		j := jwt.NewJWT()
		if j == nil || len(j.Key) < 32 {
			defaultError = fmt.Errorf("authing requires enabled JWT with a key of at least 32 bytes")
			return
		}
		defaultManager, defaultError = NewManager(model.GetDB(), j, cfg)
	})
	return defaultManager, defaultError
}

// NewManager accepts an owned-by-caller DB; all servers must share its auth data.
func NewManager(database *db.DB, j *jwt.JWT, cfg Config) (*Manager, error) {
	if database == nil || database.DB == nil || j == nil || len(j.Key) < 32 {
		return nil, fmt.Errorf("invalid auth database or JWT key")
	}
	if cfg.FlowSeconds == 0 {
		cfg.FlowSeconds = 300
	}
	if cfg.PolicyVersion == "" {
		cfg.PolicyVersion = "1"
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if cfg.SessionSeconds == 0 {
		cfg.SessionSeconds = 3600
	}
	if cfg.ActivationSeconds == 0 {
		cfg.ActivationSeconds = 600
	}
	if cfg.SessionSeconds < 60 || cfg.SessionSeconds > 86400 || cfg.ActivationSeconds < 60 || cfg.ActivationSeconds > 900 {
		return nil, fmt.Errorf("invalid auth session lifetime")
	}
	m := &Manager{DB: database.DB.Session(&gorm.Session{Logger: logger.Default.LogMode(logger.Silent)}), JWT: j, Config: cfg}
	if database.Config == nil || !database.Config.DisableAutoMigrate {
		if err := Migrate(database); err != nil {
			return nil, err
		}
	}
	// Do not accept traffic on a partially migrated installation.
	for _, table := range schema() {
		if !m.DB.Migrator().HasTable(table) {
			return nil, fmt.Errorf("authentication schema missing; run auth-admin migrate")
		}
	}
	for _, field := range []struct {
		model any
		name  string
	}{
		{&Flow{}, "OriginalDigest"}, {&Flow{}, "RecoverActive"}, {&Flow{}, "AllowTOTP"}, {&Flow{}, "DeviceDigest"}, {&Flow{}, "ContactDigest"}, {&Flow{}, "OwnerSession"}, {&Session{}, "DeviceDigest"},
		{&auth.Delegation{}, "DepartmentId"}, {&auth.Binding{}, "IncludeDescendants"}, {&auth.Policy{}, "Disabled"},
		{&Notice{}, "ReadAt"}, {&Notice{}, "DispatchDue"}, {&DepartureNotice{}, "DispatchDue"}, {&PendingEvent{}, "DispatchDue"},
		{&AuditEvent{}, "Channel"}, {&AuditEvent{}, "ConnectionID"}, {&AuditEvent{}, "QuotaLimit"},
		{&agentToken{}, "Ceiling"}, {&agentToken{}, "MembershipRevision"}, {&agentToken{}, "Digest"}, {&stepUpRecord{}, "Verified"},
		{&DataPolicyRecord{}, "Published"}, {&DataPolicyRecord{}, "Database"}, {&Qualification{}, "ExpiresAt"},
		{&auth.User{}, "EmailVerified"}, {&auth.User{}, "PhoneVerified"},
		{&auth.Binding{}, "RoleCeiling"}, {&auth.Resource{}, "Environment"}, {&Session{}, "EmployeeID"},
		{&auth.Policy{}, "Revision"}, {&Session{}, "PolicyVersion"}, {&Session{}, "AuthenticationTime"}, {&Session{}, "Strength"}, {&Session{}, "Challenge"},
	} {
		if !m.DB.Migrator().HasColumn(field.model, field.name) {
			return nil, fmt.Errorf("authentication schema incomplete; run auth-admin migrate")
		}
	}
	// Idempotently index pre-existing accounts. Duplicate aliases require an operator
	// to resolve them; startup must not silently pick a different account.
	err := m.DB.Transaction(func(tx *gorm.DB) error {
		var policies []*auth.Policy
		if err := tx.Find(&policies).Error; err != nil {
			return err
		}
		for _, p := range policies {
			if err := ValidatePolicy(p); err != nil {
				return fmt.Errorf("policy %s needs offline validation; run auth-admin --command check-conditions", p.Id)
			}
		}
		var users []*auth.User
		if err := tx.Find(&users).Error; err != nil {
			return err
		}
		for _, u := range users {
			if err := SyncIdentities(tx, u); err != nil {
				return err
			}
		}
		if err := tx.Where("expires_at < ?", time.Now()).Delete(&Flow{}).Error; err != nil {
			return err
		}
		if err := tx.Where("expires_at < ?", time.Now()).Delete(&UsedOTP{}).Error; err != nil {
			return err
		}
		return tx.Where("expires_at < ? OR policy_version IS NULL OR policy_version <> ?", time.Now(), m.Config.version()).Delete(&Session{}).Error
	})
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *Manager) Transaction(ctx context.Context, f func(*gorm.DB) error) error {
	return m.DB.WithContext(credential.WithRequestID(ctx)).Transaction(f)
}

// Migrate is explicitly invoked by auth-admin for installations disabling automatic DDL.
func Migrate(database *db.DB) error {
	return database.AutoMigrate(schema()...)
}

func schema() []interface{} {
	return append([]interface{}{
		&credential.Quota{}, &fileRecord{}, &DirectoryRevision{}, &PolicyRevision{}, &PolicyDraft{}, &DepartureNotice{}, &ReleasedClaim{},
		&SecurityCode{}, &RecoveryCode{}, &KnownDevice{}, &Delivery{},
		&stepUpRecord{}, &agentMembership{}, &agentToken{}, &knowledgeTask{},
		&auth.User{}, &auth.Role{}, &auth.Policy{}, &auth.Binding{}, &auth.Resource{}, &auth.Group{},
		&Session{}, &LoginIdentity{}, &LoginAttempt{}, &BootstrapGuard{}, &AuditEvent{}, &PendingEvent{},
		&auth.IdentityDomain{}, &auth.OrgUnit{}, &auth.Employee{}, &auth.Position{}, &auth.Assignment{},
		&auth.Application{}, &auth.Admission{}, &auth.Delegation{}, &auth.AttributeDefinition{}, &GrantMember{}, &Notice{}, &Flow{}, &UsedOTP{}, &Recovery{}, &auth.WorkItem{}, &PolicyBackup{}, &RetiredIdentity{},
	}, dataSchema()...)
}
