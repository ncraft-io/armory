package authing

import (
	"crypto/rand"
	"errors"
	"slices"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// DirectoryRevision is immutable. A snapshot is taken under the domain lock
// in the same transaction as each directory mutation. It contains no users,
// bearer credentials, business records or contact information.
type DirectoryRevision struct {
	ID                                   string    `gorm:"primaryKey;size:64"`
	Domain                               string    `gorm:"index;size:191"`
	ChangeTime                           time.Time `gorm:"index"`
	ActorID, Operation, TargetID, Reason string
	Snapshot                             []byte
}

func (DirectoryRevision) TableName() string { return "auth_directory_revision" }

type PolicyRevision struct {
	ID                      string `gorm:"primaryKey;size:191"`
	Revision                int64  `gorm:"primaryKey;autoIncrement:false"`
	Domain, ActorID, Reason string
	ChangeTime              time.Time
	Snapshot                []byte
}

func (PolicyRevision) TableName() string { return "auth_policy_revision" }

type PolicyDraft struct {
	ID              string `gorm:"primaryKey;size:191"`
	Domain, ActorID string
	Revision, Base  int64
	Snapshot        []byte
}

func (PolicyDraft) TableName() string { return "auth_policy_draft" }

// DepartureNotice is an immutable per-application receipt and delivery ledger.
// A downstream consumer must deduplicate on ID. The change_id groups all receivers.
type DepartureNotice struct {
	DispatchState
	ID                                                            string `gorm:"primaryKey;size:64"`
	ChangeID                                                      string `gorm:"size:64;index"`
	Domain, CompanyID, EmployeeID, Application, Environment, Kind string
	ReleaseCount                                                  int64
	HasManifest                                                   bool
	CreateTime                                                    time.Time
	DeliveredTime                                                 *time.Time
}

func (DepartureNotice) TableName() string { return "auth_departure_notice" }

func SnapshotDirectory(tx *gorm.DB, domain, op, target, reason, id string) error {
	d, err := LoadDirectory(tx, domain, false)
	if err != nil {
		return err
	}
	if !d.Managed() {
		return nil
	}
	data, err := jsoniter.Marshal(d.DirectorySnapshot)
	if err != nil {
		return err
	}
	if id == "" {
		id = rand.Text()
	}
	p, err := Current(tx.Statement.Context)
	if err != nil {
		return err
	}
	return tx.Create(&DirectoryRevision{ID: id, Domain: domain, ChangeTime: time.Now().UTC(), ActorID: p.User.Id, Operation: op, TargetID: target, Reason: reason, Snapshot: data}).Error
}

func DirectoryAt(tx *gorm.DB, domain string, at *core.Timestamp) (*auth.DirectorySnapshot, error) {
	if domain == "" || at == nil || !ValidPeriod(at, nil) || at.ToTime().After(time.Now()) {
		return nil, core.NewInvalidArgumentError("invalid date")
	}
	var row DirectoryRevision
	err := tx.Where("domain = ? AND change_time <= ?", domain, at.ToTime().UTC()).Order("change_time DESC, id DESC").First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, core.NewNotFoundError("no snapshot at this date")
	}
	if err != nil {
		return nil, DBError(err)
	}
	var out auth.DirectorySnapshot
	if jsoniter.Unmarshal(row.Snapshot, &out) != nil || len(out.Domains) != 1 || out.Domains[0].Id != domain {
		return nil, core.NewUnavailableError("invalid directory snapshot")
	}
	return &out, nil
}

// ReleaseClaims updates only unfinished work. A successful replay never opens
// the same item again after a successor has claimed it.
func ReleaseClaims(tx *gorm.DB, e *auth.Employee, change, kind string) error {
	if e.Id == "" || change == "" {
		return scopeDenied()
	}
	d, err := LoadDirectory(tx, e.Domain, true)
	if err != nil {
		return err
	}
	for _, app := range d.Applications {
		// Only notify deployments previously associated with this employee.
		var items []auth.WorkItem
		work := tx.Model(&auth.WorkItem{}).Where("domain=? AND employee_id=? AND company_id=? AND application=? AND environment=? AND state=?", e.Domain, e.Id, e.CompanyId, app.Id, app.Environment, "claimed")
		if err := work.Session(&gorm.Session{}).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "revision").Order("id").Find(&items).Error; err != nil {
			return err
		}
		n := int64(len(items))
		if n == 0 && len(d.AdmittedJobs(e, app)) == 0 {
			continue
		}
		r := &DepartureNotice{ID: fingerprint(change, e.Id, app.Id, app.Environment), ChangeID: change, Domain: e.Domain, CompanyID: e.CompanyId, EmployeeID: e.Id, Application: app.Id, Environment: app.Environment, Kind: kind, CreateTime: time.Now().UTC(), ReleaseCount: n, HasManifest: true}
		db := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(r)
		if db.Error != nil {
			return db.Error
		}
		if db.RowsAffected == 0 {
			continue
		}
		if n > 0 {
			released := make([]ReleasedClaim, len(items))
			for i, item := range items {
				released[i] = ReleasedClaim{NoticeID: r.ID, WorkID: item.Id, Revision: item.Revision + 1}
			}
			if err := tx.CreateInBatches(&released, 200).Error; err != nil {
				return err
			}
		}
		result := work.Updates(map[string]any{"state": "open", "employee_id": "", "user_id": "", "revision": gorm.Expr("revision + 1")})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != n {
			return core.NewAlreadyExistsError("work changed")
		}
	}
	return nil
}

func ScopeImpact(tx *gorm.DB, out *auth.ScopePreview, app string) error {
	if len(out.EmployeeIds) == 0 {
		return nil
	}
	q := tx.Model(&agentToken{}).Where("employee_id IN ? AND revoked_at IS NULL AND expires_at > ?", out.EmployeeIds, time.Now())
	w := tx.Model(&auth.WorkItem{}).Where("employee_id IN ? AND state=?", out.EmployeeIds, "claimed")
	if app != "" {
		q = q.Where("application=?", app)
		w = w.Where("application=?", app)
	}
	var connections, items []string
	if err := q.Distinct("connection_id").Order("connection_id").Pluck("connection_id", &connections).Error; err != nil {
		return err
	}
	if err := w.Order("id").Pluck("id", &items).Error; err != nil {
		return err
	}
	out.ConnectionIds = connections
	out.WorkItemIds = items
	return nil
}

// An explicit transfer never carries personal or group grants, model credentials,
// approvals or the previous business qualification to a different post.
func ResetEmploymentScope(tx *gorm.DB, e *auth.Employee, change string) error {
	if e.Id == "" {
		return scopeDenied()
	}
	if err := revokeAgent(tx, agentToken{Scope: Scope{EmployeeID: e.Id}}, false); err != nil {
		return err
	}
	if err := tx.Model(&agentMembership{}).Where("employee_id=?", e.Id).Updates(map[string]any{"enabled": false, "revision": gorm.Expr("revision + 1")}).Error; err != nil {
		return err
	}
	if err := tx.Where("employee_id=?", e.Id).Delete(&Session{}).Error; err != nil {
		return err
	}
	if err := tx.Where("employee_id=?", e.Id).Delete(&knowledgeTask{}).Error; err != nil {
		return err
	}
	if err := tx.Model(&auth.Delegation{}).Where("employee_id=?", e.Id).Update("disabled", true).Error; err != nil {
		return err
	}
	if err := tx.Model(&Qualification{}).Where("employee_id=?", e.Id).Update("expires_at", time.Now().UTC()).Error; err != nil {
		return err
	}
	if err := tx.Where("employee_id=?", e.Id).Delete(&GrantMember{}).Error; err != nil {
		return err
	}
	if err := tx.Where("employee_id=?", e.Id).Delete(&auth.Binding{}).Error; err != nil {
		return err
	}
	return ReleaseClaims(tx, e, change, "transfer")
}

// InDepartment applies a delegation to one department, not every department
// in which the employee happens to hold a concurrent appointment.
func (d *Directory) InDepartment(v *auth.Delegation, dep string) bool {
	if v.DepartmentId == "" {
		return true
	}
	chain := d.Ancestors(v.CompanyId, dep)
	return len(chain) > 1 && (dep == v.DepartmentId || v.IncludeDescendants && slices.Contains(chain, v.DepartmentId))
}
