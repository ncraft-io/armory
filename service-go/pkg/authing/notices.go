package authing

import (
	"context"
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
	DispatchState
	ID                                             string `gorm:"primaryKey;size:191"`
	Kind, UserID, Channel, Destination, EmployeeID string
	CreatedAt                                      time.Time
	DeliveredAt, ReadAt                            *time.Time
}

func (Notice) TableName() string { return "auth_notices" }
func Notify(tx *gorm.DB, user, kind, channel, destination string) error {
	notice := &Notice{ID: rand.Text(), Kind: kind, UserID: user, Channel: channel, Destination: destination}
	if channel == "inbox" {
		now := time.Now().UTC()
		notice.Destination = ""
		notice.DeliveredAt = &now
	}
	return tx.Create(notice).Error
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
	summary := &Notice{ID: change, Kind: "company_exit", EmployeeID: e.Id, UserID: e.UserId, Channel: "application"}
	var receivers int64
	if err := tx.Model(&DepartureNotice{}).Where("change_id=? AND employee_id=?", change, e.Id).Count(&receivers).Error; err != nil {
		return err
	}
	if receivers == 0 {
		// No application was admitted and no unfinished work was held.
		now := time.Now().UTC()
		summary.DeliveredAt = &now
	}
	return tx.Create(summary).Error
}

// Inbox is an account-level facility. Company and application sessions cannot
// discover activity in a user's other memberships.
func (m *Manager) Inbox(ctx context.Context) (*auth.SecurityInbox, error) {
	out := &auth.SecurityInbox{}
	err := m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		var rows []Notice
		if err := tx.Select("id", "kind", "created_at").Where("user_id = ? AND channel = ? AND delivered_at IS NOT NULL AND read_at IS NULL", p.User.Id, "inbox").Order("created_at, id").Limit(51).Find(&rows).Error; err != nil {
			return err
		}
		if len(rows) > 50 {
			out.HasMore = true
			rows = rows[:50]
		}
		for _, row := range rows {
			out.Notices = append(out.Notices, &auth.SecurityNotice{Id: row.ID, Kind: row.Kind, CreateTime: core.FromTime(row.CreatedAt)})
		}
		return nil
	})
	return out, err
}

func (m *Manager) ReadNotice(ctx context.Context, id string) error {
	if id == "" || len(id) > 191 {
		return agentBad()
	}
	return m.personalTransaction(ctx, func(tx *gorm.DB, p *Principal, _ *Directory) error {
		// Repeated and foreign IDs are indistinguishable to callers.
		r := tx.Model(&Notice{}).Where("user_id = ? AND channel = ? AND id = ? AND delivered_at IS NOT NULL AND read_at IS NULL", p.User.Id, "inbox", id).UpdateColumn("read_at", time.Now().UTC())
		if r.Error != nil || r.RowsAffected == 0 {
			return r.Error
		}
		return RecordChange(tx, "read_my_notice", id)
	})
}
