package authing

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
)

type LoginIdentity struct {
	ID     string `gorm:"primaryKey;size:64"`
	UserID string `gorm:"index;size:128"`
}

func (LoginIdentity) TableName() string { return "auth_login_identities" }

type LoginAttempt struct {
	UserID      string `gorm:"primaryKey;size:128"`
	Failures    int
	LockedUntil time.Time
}

func (LoginAttempt) TableName() string { return "auth_login_attempts" }
func IdentityID(domain, kind, value string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(domain+"\x00"+kind+"\x00"+strings.ToLower(strings.TrimSpace(value)))))
}
func SyncIdentities(tx *gorm.DB, u *auth.User) error {
	if err := tx.Where("user_id = ?", u.Id).Delete(&LoginIdentity{}).Error; err != nil {
		return err
	}
	for kind, value := range map[string]string{"id": u.Id, "name": u.Name, "email": u.EmailAddress, "phone": u.PhoneNumber} {
		if value == "" {
			continue
		}
		key := IdentityID(u.Domain, kind, value)
		var existing LoginIdentity
		err := tx.First(&existing, "id = ?", key).Error
		if err == nil {
			return core.NewAlreadyExistsError("login identity already exists in domain")
		}
		if err != gorm.ErrRecordNotFound {
			return err
		}
		if err := tx.Create(&LoginIdentity{ID: key, UserID: u.Id}).Error; err != nil {
			return core.NewAlreadyExistsError("login identity already exists in domain")
		}
	}
	return nil
}

// BootstrapGuard serializes first-administrator creation across CLI processes.
type BootstrapGuard struct {
	ID string `gorm:"primaryKey;size:32"`
}

func (BootstrapGuard) TableName() string { return "auth_bootstrap" }
func BootstrapAdmin(tx *gorm.DB, u *auth.User) error {
	if err := tx.Create(&BootstrapGuard{ID: "initial-admin"}).Error; err != nil {
		return core.NewAlreadyExistsError("administrator bootstrap already completed")
	}
	var count int64
	if err := tx.Unscoped().Model(&auth.User{}).Where("is_admin = ?", true).Count(&count).Error; err != nil {
		return err
	}
	if count != 0 {
		return core.NewAlreadyExistsError("an administrator already exists")
	}
	u.IsAdmin = true
	return CreateAccount(tx, u)
}
