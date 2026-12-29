package authing

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

// WholeResourceAction is an explicit deployment declaration that no row,
// field, attachment or purpose filtering is needed for this one operation.
// It cannot grant access: company, admission and policy are still required.
type WholeResourceAction struct {
	Domain      string `json:"domain"`
	Company     string `json:"company"`
	Application string `json:"application"`
	Environment string `json:"environment"`
	Resource    string `json:"resource"`
	Action      string `json:"action"`
}

type KnowledgeService struct {
	Domain        string `json:"domain"`
	Application   string `json:"application"`
	Environment   string `json:"environment"`
	Audience      string `json:"audience"`
	ServiceDigest string `json:"serviceDigest"`
}

type Config struct {
	Operations           *OperationsConfig     `json:"operations,omitempty"`
	Channels             []Channel             `json:"channels,omitempty"`
	Risk                 *RiskPolicy           `json:"risk,omitempty"`
	SMSApplications      []SMSDeployment       `json:"smsApplications,omitempty"`
	Knowledge            []KnowledgeService    `json:"knowledge,omitempty"`
	StepUpGrants         bool                  `json:"stepUpGrants"`
	StepUpExports        bool                  `json:"stepUpExports"`
	WholeResourceActions []WholeResourceAction `json:"wholeResourceActions"`
	DisableOTP           bool                  `json:"disableOTP"`
	SessionSeconds       int                   `json:"sessionSeconds"`
	ActivationSeconds    int                   `json:"activationSeconds"`
	FlowSeconds          int                   `json:"flowSeconds"`
	PolicyVersion        string                `json:"policyVersion"`
	Factors              []FactorRule          `json:"factors"`
}

// Each matching rule narrows the available methods; it never relaxes a minimum.
type FactorRule struct {
	Domain      string   `json:"domain"`
	Company     string   `json:"company"`
	Application string   `json:"application"`
	Role        string   `json:"role"`
	Purpose     string   `json:"purpose"`
	Allowed     []string `json:"allowed"`
}

const (
	passwordOnly = "password"
	passwordOTP  = "password_totp"
)

func (c Config) version() string {
	b, _ := jsoniter.Marshal(c)
	return fmt.Sprintf("%s-%x", c.PolicyVersion, sha256.Sum256(b))
}

func (c Config) validate() error {
	if err := c.operations().validate(); err != nil {
		return err
	}
	if err := c.validateRisk(); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, svc := range c.Knowledge {
		if svc.Domain == "" || svc.Application == "" || svc.Environment == "" || svc.Audience == "" || !hexID.MatchString(svc.ServiceDigest) || seen[svc.Application] {
			return fmt.Errorf("invalid knowledge service")
		}
		seen[svc.Application] = true
	}
	if c.FlowSeconds < 30 || c.FlowSeconds > 900 || len(c.PolicyVersion) > 64 {
		return fmt.Errorf("invalid authentication flow configuration")
	}
	for _, a := range c.WholeResourceActions {
		for _, v := range []string{a.Domain, a.Company, a.Application, a.Environment, a.Resource, a.Action} {
			if v == "" || v == "*" {
				return fmt.Errorf("whole resource action requires a concrete deployment, company, resource and action")
			}
		}
	}
	for _, r := range c.Factors {
		if len(r.Allowed) == 0 || !slices.Contains([]string{"", "login", "activation", "recovery", "sensitive"}, r.Purpose) {
			return fmt.Errorf("invalid authentication rule")
		}
		for _, v := range r.Allowed {
			if v != passwordOnly && v != passwordOTP {
				return fmt.Errorf("unknown authentication method")
			}
		}
		if !c.DisableOTP && !slices.Contains(r.Allowed, passwordOTP) {
			return fmt.Errorf("authentication methods conflict with platform")
		}
		for _, other := range c.Factors {
			if r.Domain != "" && other.Domain != "" && r.Domain != other.Domain || r.Company != "" && other.Company != "" && r.Company != other.Company || r.Application != "" && other.Application != "" && r.Application != other.Application || r.Purpose != "" && other.Purpose != "" && r.Purpose != "login" && other.Purpose != "login" && r.Purpose != other.Purpose {
				continue
			}
			if !slices.ContainsFunc(r.Allowed, func(v string) bool { return slices.Contains(other.Allowed, v) }) {
				return fmt.Errorf("conflicting authentication requirements")
			}
		}
	}
	return nil
}

// Login rules are a floor for activation, recovery and password changes.
func (m *Manager) strength(tx *gorm.DB, u *auth.User, scope Scope, purpose string) (string, error) {
	weak, strong := m.Config.DisableOTP && !(u.IsAdmin && m.Config.risk().AdminTOTP), true
	var roles map[string]bool
	for _, r := range m.Config.Factors {
		if r.Domain != "" && r.Domain != u.Domain || r.Company != "" && r.Company != scope.CompanyID || r.Application != "" && r.Application != scope.Application || r.Purpose != "" && r.Purpose != "login" && r.Purpose != purpose {
			continue
		}
		if r.Role != "" {
			if roles == nil {
				roles = map[string]bool{}
				d, err := LoadDirectory(tx, u.Domain, false)
				if err != nil {
					return "", err
				}
				var bindings []*auth.Binding
				if err := tx.Where("domain = ?", u.Domain).Find(&bindings).Error; err != nil {
					return "", err
				}
				for _, b := range bindings {
					if d.Managed() {
						e, a, jobs := d.Resolve(u, scope)
						ok, err := d.Matches(tx, b, e, a, jobs)
						if err != nil {
							return "", err
						}
						if ok {
							roles[b.RoleId] = true
						}
					} else if b.SubjectType == "user" && b.SubjectId == u.Id {
						roles[b.RoleId] = true
					} else if b.SubjectType == "group" {
						var g auth.Group
						if err := tx.Where("domain = ? AND id = ?", u.Domain, b.SubjectId).Find(&g).Error; err != nil {
							return "", err
						}
						if slices.Contains(g.UserIds, u.Id) {
							roles[b.RoleId] = true
						}
					}
				}
			}
			if !roles[r.Role] {
				continue
			}
		}
		weak = weak && slices.Contains(r.Allowed, passwordOnly)
		strong = strong && slices.Contains(r.Allowed, passwordOTP)
	}
	if weak {
		return passwordOnly, nil
	}
	if strong {
		return passwordOTP, nil
	}
	return "", invalidFlow()
}

// The compatibility route must not bypass a stricter sensitive-operation rule.
func (m *Manager) CheckPasswordChange(tx *gorm.DB, p *Principal) error {
	minimum, err := m.strength(tx, p.User, p.Session.Scope, "sensitive")
	if err != nil {
		return err
	}
	if minimum == passwordOTP && (p.Session.Strength != passwordOTP || time.Since(p.Session.AuthenticationTime) > time.Duration(m.Config.FlowSeconds)*time.Second) {
		return invalidFlow()
	}
	return nil
}

func (m *Manager) checkStrength(tx *gorm.DB, u *auth.User, s Scope, proof Proof) error {
	if proof.PolicyVersion != m.Config.version() || proof.AuthenticationTime.IsZero() {
		return invalidFlow()
	}
	level, err := m.strength(tx, u, s, "login")
	if err != nil {
		return err
	}
	risk := m.Config.risk()
	if risk.ReauthenticateSeconds > 0 && time.Since(proof.AuthenticationTime) > time.Duration(risk.ReauthenticateSeconds)*time.Second {
		return invalidFlow()
	}
	if proof.Strength == passwordOTP {
		return nil
	}
	if level != passwordOnly {
		return invalidFlow()
	}
	if risk.NewDeviceTOTP {
		known, err := m.knownDevice(tx, u, proof.DeviceDigest)
		if err != nil {
			return err
		}
		if !known {
			return invalidFlow()
		}
	}
	if risk.PasswordSMS {
		if proof.Strength != passwordSMS || !u.PhoneVerified || u.PhoneNumber == "" {
			return invalidFlow()
		}
	} else if proof.Strength != passwordOnly && !(proof.Strength == smsOnly && m.Config.smsAllowed(u, s)) {
		return invalidFlow()
	}
	return nil
}
