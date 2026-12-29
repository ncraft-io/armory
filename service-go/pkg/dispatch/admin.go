package dispatch

import (
	"errors"
	"time"

	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

// Summaries may wait on several deployment receipts. Observe their age
// independently, but never let a worker claim them for direct delivery.
var exitSummary = queue{"company_exit", func() any { return &authing.Notice{} }, "id", "created_at", "channel = 'application' AND delivered_at IS NULL"}

type Failure struct {
	ID               string
	DispatchAttempts int
	DispatchDue      int64
	DispatchError    string
}
type Status struct {
	Queue                   string
	Pending, Ready, Stopped int64
	Failures                []Failure
}

// Inspect exposes IDs and bounded reason codes only. A stopped row is never
// archived, acknowledged or bypassed by retention.
func Inspect(db *gorm.DB) ([]Status, error) {
	var result []Status
	for _, q := range queues {
		s := Status{Queue: q.name}
		if err := q.rows(db).Count(&s.Pending).Error; err != nil {
			return nil, err
		}
		if err := q.due(db, time.Now()).Count(&s.Ready).Error; err != nil {
			return nil, err
		}
		if err := q.rows(db).Where("dispatch_due = ?", stopped).Count(&s.Stopped).Error; err != nil {
			return nil, err
		}
		if err := q.rows(db).Select(q.id + " AS id, dispatch_attempts, dispatch_due, dispatch_error").Where("dispatch_error <> ''").Order("dispatch_due, " + q.id).Limit(50).Scan(&s.Failures).Error; err != nil {
			return nil, err
		}
		result = append(result, s)
	}
	summary := Status{Queue: exitSummary.name}
	if err := exitSummary.rows(db).Count(&summary.Pending).Error; err != nil {
		return nil, err
	}
	return append(result, summary), nil
}

func Retry(db *gorm.DB, name, id string) error {
	invalid := errors.New("no failed, unleased delivery matches the queue and ID")
	for _, q := range queues {
		if q.name != name || id == "" {
			continue
		}
		return db.Transaction(func(tx *gorm.DB) error {
			r := q.rows(tx).Where(q.id+" = ? AND dispatch_lease = '' AND dispatch_error <> ''", id).UpdateColumns(map[string]any{
				"dispatch_due": 0, "dispatch_error": "", "dispatch_attempts": 0,
			})
			if r.Error != nil {
				return r.Error
			}
			if r.RowsAffected != 1 {
				return invalid
			}
			return authing.RecordChange(tx, "retry_"+q.name, id)
		})
	}
	return invalid
}
