package authing

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"

	"gorm.io/gorm"
)

func (m *Manager) identity(ctx context.Context, domain, identifier, kind string) (*auth.User, error) {
	var policy auth.IdentityDomain
	if err := m.DB.WithContext(ctx).Where("id = ?", domain).Take(&policy).Error; err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, DBError(err)
	}
	if policy.Disabled {
		return nil, core.NewUnauthenticatedError("invalid credentials")
	}
	kinds := []string{"id", "name"}
	if policy.AllowEmail {
		kinds = append(kinds, "email")
	}
	if policy.AllowPhone {
		kinds = append(kinds, "phone")
	}
	if kind != "" {
		if !slices.Contains(kinds, kind) {
			return nil, core.NewInvalidArgumentError("invalid login type")
		}
		kinds = []string{kind}
	}
	keys := []string{}
	for _, k := range kinds {
		keys = append(keys, IdentityID(domain, k, identifier))
	}
	var ids []LoginIdentity
	if err := m.DB.WithContext(ctx).Where("id IN ?", keys).Find(&ids).Error; err != nil {
		return nil, DBError(err)
	}
	matchesIdentity := func(u *auth.User) bool {
		for _, k := range kinds {
			value := map[string]string{"id": u.Id, "name": u.Name, "email": u.EmailAddress, "phone": u.PhoneNumber}[k]
			if value == "" || k == "email" && !u.EmailVerified || k == "phone" && !u.PhoneVerified {
				continue
			}
			if IdentityID(domain, k, value) == IdentityID(domain, k, identifier) {
				return true
			}
		}
		return false
	}
	userID := ""
	for _, v := range ids {
		var candidate auth.User
		if err := m.DB.WithContext(ctx).Select("id", "name", "email_address", "phone_number", "email_verified", "phone_verified").First(&candidate, "id = ? AND domain = ?", v.UserID, domain).Error; err != nil {
			return nil, DBError(err)
		}
		if !matchesIdentity(&candidate) {
			continue
		}
		if userID != "" && v.UserID != userID {
			return nil, core.NewUnauthenticatedError("invalid credentials")
		}
		userID = v.UserID
	}
	if userID == "" {
		return nil, core.NewUnauthenticatedError("invalid credentials")
	}

	var u auth.User
	if err := m.DB.WithContext(ctx).First(&u, "id = ? AND domain = ?", userID, domain).Error; err != nil {
		return nil, DBError(err)
	}
	if !matchesIdentity(&u) {
		return nil, invalidFlow()
	}
	return &u, nil
}

func validProfile(u *auth.User) error {
	if strings.TrimSpace(u.Name) == "" || len(u.Name) > 128 || len(u.Domain) > 128 || len(u.EmailAddress) > 256 || len(u.PhoneNumber) > 64 || strings.ContainsRune(u.Domain, '\x00') {
		return core.NewInvalidArgumentError("invalid user profile")
	}
	return nil
}

// CreateAccount is also used by the explicit offline bootstrap command.
func CreateAccount(tx *gorm.DB, u *auth.User) error {
	if err := validProfile(u); err != nil {
		return err
	}
	var count int64
	if err := tx.Unscoped().Model(&auth.User{}).Where("id = ?", u.Id).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return core.NewAlreadyExistsError("user id already exists")
	}
	if err := tx.Create(u).Error; err != nil {
		return err
	}
	if err := SyncIdentities(tx, u); err != nil {
		return err
	}
	if !u.Active {
		if err := ActivationNotice(tx, u); err != nil {
			return err
		}
	}
	op := "create_user"
	if u.IsAdmin {
		op = "bootstrap_admin"
	}
	return RecordChange(tx, op, u.Id)
}
