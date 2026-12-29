package authing

import (
	"crypto/rand"
	"time"

	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Notice is a transactional delivery queue. Credentials never enter this table.
// A worker acknowledges delivery using ID as its idempotency key.
type Notice struct {
	ID                                             string `gorm:"primaryKey;size:191"`
	Kind, UserID, Channel, Destination, EmployeeID string
	CreatedAt                                      time.Time
	DeliveredAt                                    *time.Time
}

func (Notice) TableName() string { return "auth_notices" }
func Notify(tx *gorm.DB, user, kind, channel, destination string) error {
	return tx.Create(&Notice{ID: rand.Text(), Kind: kind, UserID: user, Channel: channel, Destination: destination}).Error
}
func ActivationNotice(tx *gorm.DB, u *auth.User) error {
	channel, to := "operator", u.Id
	if u.EmailAddress != "" {
		channel, to = "email", u.EmailAddress
	} else if u.PhoneNumber != "" {
		channel, to = "phone", u.PhoneNumber
	}
	return Notify(tx, u.Id, "activation", channel, to)
}

// VerifyContact is restricted to the offline operator after proof of ownership.
// Exact matching prevents a stale verification from approving a changed value.
func VerifyContact(tx *gorm.DB, id, kind, expected string) error {
	var u auth.User
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&u, "id = ?", id).Error; err != nil {
		return err
	}
	if expected == "" || !((kind == "email" && expected == u.EmailAddress) || (kind == "phone" && expected == u.PhoneNumber)) {
		return core.NewInvalidArgumentError("contact does not match")
	}
	if err := tx.Model(&u).UpdateColumn(kind+"_verified", true).Error; err != nil {
		return err
	}
	return RecordChange(tx, "verify_"+kind, id)
}
func EndEmployment(tx *gorm.DB, e *auth.Employee) error {
	if e.LeftTime != nil {
		return nil
	}
	change := rand.Text()
	if err := CloseEmployment(tx, e, change); err != nil {
		return err
	}
	return SnapshotDirectory(tx, e.Domain, "leave_company", e.Id, "", change)
}

// CloseEmployment is shared by departures and cross-company transfers. The
// caller records one directory snapshot after all changes have completed.
func CloseEmployment(tx *gorm.DB, e *auth.Employee, change string) error {
	if e.LeftTime != nil || change == "" {
		return agentBad()
	}
	if err := ReleaseClaims(tx, e, change, "company_exit"); err != nil {
		return err
	}
	e.LeftTime = core.Now()
	if err := tx.Model(e).UpdateColumn("left_time", e.LeftTime).Error; err != nil {
		return err
	}
	var jobs []*auth.Assignment
	if err := tx.Where("employee_id = ?", e.Id).Find(&jobs).Error; err != nil {
		return err
	}
	for _, job := range jobs {
		if job.EndTime != nil && !job.EndTime.ToTime().After(e.LeftTime.ToTime()) {
			continue
		}
		// Future appointments never begin once their parent employment has
		// ended. Preserve the scheduled interval for the historical record.
		if job.StartTime != nil && !job.StartTime.ToTime().Before(e.LeftTime.ToTime()) {
			continue
		}
		if err := tx.Model(job).UpdateColumn("end_time", e.LeftTime).Error; err != nil {
			return err
		}
	}
	if err := tx.Model(&auth.Delegation{}).Where("employee_id = ?", e.Id).Update("disabled", true).Error; err != nil {
		return err
	}
	if err := tx.Model(&auth.Admission{}).Where("domain = ? AND company_id = ? AND subject_type = ? AND subject_id = ?", e.Domain, e.CompanyId, "user", e.UserId).Update("disabled", true).Error; err != nil {
		return err
	}
	if e.Id == "" {
		return agentBad()
	}
	if err := revokeAgent(tx, agentToken{Scope: Scope{EmployeeID: e.Id}}, false); err != nil {
		return err
	}
	if err := tx.Where("employee_id = ?", e.Id).Delete(&Session{}).Error; err != nil {
		return err
	}
	return tx.Create(&Notice{ID: change, Kind: "company_exit", EmployeeID: e.Id, UserID: e.UserId, Channel: "application"}).Error
}
