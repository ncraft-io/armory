package handlers_test

import (
	"crypto/rand"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/gorm"
)

// Track reads of the audit table only. Directory checks and writes to the
// outbox are deliberately separate from the page and aggregate queries.
func TestAuditPageQueryCount(t *testing.T) {
	f := directoryFixture(t)
	operationGrant(t, f, "audit_read")
	var reads atomic.Int64
	count := func(tx *gorm.DB) {
		// GORM also runs callbacks while compiling the subquery.
		if !tx.DryRun && strings.Contains(tx.Statement.SQL.String(), "auth_audit_events") {
			reads.Add(1)
		}
	}
	check(t, f.m.DB.Callback().Row().After("gorm:row").Register("test:audit_rows", count))
	check(t, f.m.DB.Callback().Query().After("gorm:query").Register("test:audit_query", count))
	for _, groups := range []int{1, 32} {
		operation := fmt.Sprintf("sample_%d", groups)
		var events []authing.AuditEvent
		for i := range 512 {
			events = append(events, authing.AuditEvent{
				ID: rand.Text(), Domain: "d1", CompanyID: "A", Application: "docs", Operation: operation,
				Reason: fmt.Sprintf("class_%02d", i%groups), Outcome: "denied", OccurredAt: time.Now().UTC(),
			})
		}
		check(t, f.m.DB.CreateInBatches(events, 32).Error)
		reads.Store(0)
		start := time.Now()
		page, err := f.QueryAudit(f.bob, &pb.QueryAuditRequest{Input: &auth.AuditQuery{
			CompanyId: "A", Application: "docs", Operation: operation, Limit: 50,
		}})
		elapsed := time.Since(start)
		check(t, err)
		if page.Count != 512 || len(page.Entries) != 50 || len(page.Totals) != groups {
			t.Fatal("incorrect audit totals or page size")
		}
		t.Logf("events=512 groups=%d page=50 audit_reads=%d elapsed=%s", groups, reads.Load(), elapsed)
		if reads.Load() != 2 {
			t.Fatal("expected one aggregate and one page query per request")
		}
	}
}
