package dispatch

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

const maxAttempts = 8
const stopped int64 = -1

// All SQL identifiers are constants, never taken from the command line.
type queue struct {
	name                 string
	model                func() any
	id, created, pending string
}

var queues = []queue{
	{"audit", func() any { return &authing.PendingEvent{} }, "event_id", "created_at", "1=1"},
	{"notice", func() any { return &authing.Notice{} }, "id", "created_at", "delivered_at IS NULL AND channel <> 'application'"},
	{"departure", func() any { return &authing.DepartureNotice{} }, "id", "create_time", "delivered_time IS NULL"},
}

type job struct {
	ID               string
	DispatchAttempts int
	DispatchLease    string
}

func (q queue) rows(db *gorm.DB) *gorm.DB { return db.Model(q.model()).Where(q.pending) }
func (q queue) due(db *gorm.DB, now time.Time) *gorm.DB {
	return q.rows(db).Where("dispatch_due >= 0 AND dispatch_due <= ?", now.Unix())
}

func (q queue) claim(db *gorm.DB, j *job, now time.Time) (bool, error) {
	lease := rand.Text()
	r := q.due(db, now).Where(q.id+" = ? AND dispatch_lease = ? AND dispatch_attempts = ?", j.ID, j.DispatchLease, j.DispatchAttempts).UpdateColumns(map[string]any{
		"dispatch_lease": lease, "dispatch_due": now.Add(time.Minute).Unix(), "dispatch_attempts": j.DispatchAttempts + 1,
	})
	if r.Error != nil || r.RowsAffected != 1 {
		return false, r.Error
	}
	j.DispatchLease = lease
	j.DispatchAttempts++
	return true, nil
}

func (q queue) message(db *gorm.DB, id string) (Message, error) {
	m := Message{ID: id}
	switch q.name {
	case "audit":
		var event authing.AuditEvent
		if err := db.First(&event, "id=?", id).Error; err != nil {
			return m, err
		}
		m.Channel, m.AuditDomain, m.Audit = "audit", event.Domain, event.Entry()
	case "notice":
		var n authing.Notice
		if err := db.First(&n, "id=?", id).Error; err != nil {
			return m, err
		}
		m.Channel, m.Kind, m.UserID, m.Destination = n.Channel, n.Kind, n.UserID, n.Destination
		switch m.Channel {
		case "email", "phone", "operator", "inbox":
		default:
			return m, errors.New("unknown channel")
		}
	case "departure":
		var d authing.DepartureNotice
		if err := db.First(&d, "id=?", id).Error; err != nil {
			return m, err
		}
		m.Route = Route{"application", Deployment{d.Domain, d.CompanyID, d.Application, d.Environment}}
		m.EmployeeID, m.ChangeID, m.Kind, m.ReleaseCount = d.EmployeeID, d.ChangeID, d.Kind, d.ReleaseCount
		if err := db.Where("notice_id=?", d.ID).Order("work_id").Find(&m.Released).Error; err != nil {
			return m, err
		}
		// Pre-upgrade entries recorded a count only. Require the business owner
		// to reconcile its historical assignment log, never infer IDs from live work.
		m.Reconcile = !d.HasManifest && d.ReleaseCount > 0 && len(m.Released) == 0
		if !m.Reconcile && int64(len(m.Released)) != d.ReleaseCount {
			return m, errors.New("incomplete handoff")
		}
	}
	return m, nil
}

func (q queue) finish(db *gorm.DB, j job, now time.Time, code string) (bool, error) {
	owned := q.rows(db).Where(q.id+" = ? AND dispatch_lease = ?", j.ID, j.DispatchLease)
	changes := map[string]any{"dispatch_lease": "", "dispatch_error": code, "dispatch_due": 0}
	var r *gorm.DB
	if code != "" {
		due := now.Add(time.Second * time.Duration(5<<min(j.DispatchAttempts-1, 9))).Unix()
		if j.DispatchAttempts >= maxAttempts {
			due = stopped
		}
		changes["dispatch_due"] = due
		r = owned.UpdateColumns(changes)
	} else if q.name == "audit" {
		r = owned.Delete(&authing.PendingEvent{})
	} else {
		if q.name == "notice" {
			changes["delivered_at"] = now
		} else {
			changes["delivered_time"] = now
		}
		r = owned.UpdateColumns(changes)
	}
	return r.RowsAffected == 1, r.Error
}

type Report struct {
	Acknowledged, Failed, LostLease int
}

// Run is one bounded pass per queue. Scheduled invocations may overlap.
// Each attempt gets a fresh lease immediately before I/O. A crashed process
// leaves work eligible for redelivery with the same idempotency key.
func (w *Worker) Run(db *gorm.DB, limit int) (Report, error) {
	var out Report
	if limit < 1 || limit > 1000 {
		return out, errors.New("delivery limit must be 1..1000")
	}
	for _, q := range queues {
		var jobs []job
		if err := q.due(db, w.now()).Select(q.id + " AS id, dispatch_attempts, dispatch_lease").Order(q.created + ", " + q.id).Limit(limit).Scan(&jobs).Error; err != nil {
			return out, err
		}
		for _, j := range jobs {
			ok, err := q.claim(db, &j, w.now())
			if err != nil {
				return out, err
			}
			if !ok {
				continue
			}
			m, err := q.message(db, j.ID)
			code := ""
			if err != nil {
				code = "source_unavailable"
			} else if m.Channel != "inbox" {
				code = w.send(db.Statement.Context, m)
			}
			ok, err = q.finish(db, j, w.now().UTC(), code)
			if err != nil {
				return out, err
			}
			switch {
			case !ok:
				out.LostLease++
			case code != "":
				out.Failed++
			default:
				out.Acknowledged++
			}
		}
	}
	// Reconcile after individual commits. This also repairs a crash between the
	// last application receipt and its summary. Orphan legacy summaries stay open.
	err := db.Model(&authing.Notice{}).Where("channel=? AND kind=? AND delivered_at IS NULL", "application", "company_exit").
		Where("EXISTS (SELECT 1 FROM auth_departure_notice d WHERE d.change_id=auth_notices.id AND d.employee_id=auth_notices.employee_id AND d.kind=auth_notices.kind)").
		Where("NOT EXISTS (SELECT 1 FROM auth_departure_notice d WHERE d.change_id=auth_notices.id AND d.employee_id=auth_notices.employee_id AND d.delivered_time IS NULL)").
		UpdateColumn("delivered_at", w.now().UTC()).Error
	return out, err
}
