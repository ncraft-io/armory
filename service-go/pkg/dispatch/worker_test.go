package dispatch

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	jsoniter "github.com/json-iterator/go"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func store(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "test.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(t, err)
	pool, err := db.DB()
	must(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	must(t, db.AutoMigrate(&authing.PendingEvent{}, &authing.AuditEvent{}, &authing.Notice{}, &authing.DepartureNotice{}, &authing.ReleasedClaim{}, &Commit{}))
	return db
}

func worker(t *testing.T, s *httptest.Server, route Route) *Worker {
	t.Helper()
	t.Setenv("ARMORY_TEST_OUTBOX", "test-only")
	raw, err := jsoniter.Marshal(map[string]any{"routes": []Endpoint{{route, s.URL, "ARMORY_TEST_OUTBOX"}}})
	must(t, err)
	w, err := New(raw)
	must(t, err)
	w.client.Transport = s.Client().Transport
	return w
}

func count(t *testing.T, db *gorm.DB, model any, want int64) {
	t.Helper()
	var n int64
	must(t, db.Model(model).Count(&n).Error)
	if n != want {
		t.Fatalf("%T count %d, expected %d", model, n, want)
	}
}

func TestAuditLostAck(t *testing.T) {
	db, archive := store(t), store(t)
	must(t, authing.RecordChange(db, "revoke", "sample"))
	route := Route{Channel: "audit"}
	receiver, err := Receiver(archive, route, "test-only", func(tx *gorm.DB, msg Message) error {
		if msg.Audit.Operation != "revoke" || msg.Audit.TargetId != "sample" || msg.Audit.EventTime == nil {
			return errors.New("bad audit")
		}
		return tx.Create(&authing.AuditEvent{ID: msg.ID, OccurredAt: msg.Audit.EventTime.ToTime(), Operation: msg.Audit.Operation}).Error
	})
	must(t, err)
	var calls atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			recorder := httptest.NewRecorder()
			receiver.ServeHTTP(recorder, r)
			fmt.Fprint(w, `{"key":"other","committed":true}`)
			return
		}
		receiver.ServeHTTP(w, r)
	}))
	defer s.Close()
	w := worker(t, s, route)
	now := time.Now()
	w.now = func() time.Time { return now }
	result, err := w.Run(db, 5)
	must(t, err)
	if result.Failed != 1 {
		t.Fatal(result)
	}
	count(t, archive, &authing.AuditEvent{}, 1)
	count(t, db, &authing.PendingEvent{}, 1)
	_, err = w.Run(db, 5)
	must(t, err)
	if calls.Load() != 1 {
		t.Fatal("ignored backoff")
	}
	now = now.Add(time.Minute)
	result, err = w.Run(db, 5)
	must(t, err)
	if result.Acknowledged != 1 {
		t.Fatal(result)
	}
	count(t, archive, &Commit{}, 1)
	count(t, archive, &authing.AuditEvent{}, 1)
	count(t, db, &authing.PendingEvent{}, 0)
	count(t, db, &authing.AuditEvent{}, 1)
}

func TestLeaseAndFailureRecovery(t *testing.T) {
	db := store(t)
	must(t, db.Create(&authing.Notice{ID: "n", Kind: "activation", Channel: "email", UserID: "u", Destination: "n@example.invalid"}).Error)
	q := queues[1]
	now := time.Now()
	old, second := job{ID: "n"}, job{ID: "n"}
	ok, err := q.claim(db, &old, now)
	must(t, err)
	if !ok {
		t.Fatal("claim")
	}
	ok, err = q.claim(db, &second, now)
	must(t, err)
	if ok {
		t.Fatal("double claim")
	}
	second = old
	now = now.Add(2 * time.Minute)
	ok, err = q.claim(db, &second, now)
	must(t, err)
	if !ok {
		t.Fatal("abandoned lease")
	}
	ok, err = q.finish(db, old, now, "")
	must(t, err)
	if ok {
		t.Fatal("stale ack")
	}
	must(t, checkFailure(Retry(db, "notice", "n")))
	ok, err = q.finish(db, second, now, "unavailable")
	must(t, err)
	if !ok {
		t.Fatal("failure not saved")
	}
	w, err := New([]byte(`{"routes":[]}`))
	must(t, err)
	w.now = func() time.Time { return now }
	for range maxAttempts {
		now = now.Add(time.Hour)
		_, err = w.Run(db, 5)
		must(t, err)
	}
	status, err := Inspect(db)
	must(t, err)
	raw, err := jsoniter.MarshalToString(status)
	must(t, err)
	if strings.Contains(raw, "example.invalid") || status[1].Stopped != 1 || status[1].Failures[0].DispatchAttempts != maxAttempts {
		t.Fatal(raw)
	}
	must(t, Retry(db, "notice", "n"))
	must(t, checkFailure(Retry(db, "notice", "n")))
	count(t, db, &authing.PendingEvent{}, 1)
}
func checkFailure(err error) error {
	if err == nil {
		return errors.New("unexpected success")
	}
	return nil
}

func TestHandoffAndReassignment(t *testing.T) {
	db, app := store(t), store(t)
	must(t, app.Exec("CREATE TABLE tasks (id TEXT PRIMARY KEY, owner TEXT, revision INTEGER, state TEXT)").Error)
	must(t, app.Exec("INSERT INTO tasks VALUES ('T','Aalice',2,'claimed'), ('S','Aalice',2,'submitted')").Error)
	route := Route{"application", Deployment{"d", "A", "docs", "prod"}}
	must(t, db.Create(&authing.Notice{ID: "change", Kind: "company_exit", Channel: "application", EmployeeID: "Aalice"}).Error)
	for _, environment := range []string{"prod", "test"} {
		d := authing.DepartureNotice{ID: environment, ChangeID: "change", Domain: "d", CompanyID: "A", Application: "docs", Environment: environment, EmployeeID: "Aalice", Kind: "company_exit", ReleaseCount: 1}
		must(t, db.Create(&d).Error)
		must(t, db.Create(&authing.ReleasedClaim{NoticeID: d.ID, WorkID: "T", Revision: 3}).Error)
	}
	var runs atomic.Int32
	receiver, err := Receiver(app, route, "test-only", func(tx *gorm.DB, m Message) error {
		if m.EmployeeID != "Aalice" || m.ReleaseCount != 1 || m.Reconcile {
			return errors.New("invalid scope")
		}
		item := m.Released[0]
		change := tx.Exec("UPDATE tasks SET owner=?,revision=? WHERE id=? AND owner=? AND state='claimed' AND revision=?", "Abob", item.Revision, item.WorkID, m.EmployeeID, item.Revision-1)
		if change.RowsAffected != 1 {
			return errors.New("stale task")
		}
		if runs.Add(1) == 1 {
			return errors.New("business rollback")
		}
		return change.Error
	})
	must(t, err)
	s := httptest.NewTLSServer(receiver)
	defer s.Close()
	w := worker(t, s, route)
	now := time.Now()
	w.now = func() time.Time { return now }
	report, err := w.Run(db, 10)
	must(t, err)
	if report.Failed != 2 || runs.Load() != 1 {
		t.Fatal(report, runs.Load())
	}
	count(t, app, &Commit{}, 0)
	now = now.Add(time.Minute)
	report, err = w.Run(db, 10)
	must(t, err)
	if report.Acknowledged != 1 || report.Failed != 1 {
		t.Fatal(report)
	}
	count(t, app, &Commit{}, 1)
	var n int64
	must(t, app.Raw("SELECT COUNT(*) FROM tasks WHERE (id='T' AND owner='Abob' AND revision=3) OR (id='S' AND owner='Aalice' AND revision=2)").Scan(&n).Error)
	if n != 2 {
		t.Fatal("incorrect handoff")
	}
	m, err := queues[2].message(db, "prod")
	must(t, err)
	if w.send(db.Statement.Context, m) != "" || runs.Load() != 2 {
		t.Fatal("duplicate mutation")
	}
	m.Released[0].Revision++
	if w.send(db.Statement.Context, m) == "" {
		t.Fatal("accepted conflicting payload")
	}
	count(t, db.Where("delivered_at IS NULL"), &authing.Notice{}, 1)
	// Acknowledging the second deployment permits completion after a restart.
	must(t, db.Model(&authing.DepartureNotice{}).Where("id=?", "test").Update("delivered_time", now).Error)
	_, err = w.Run(db, 10)
	must(t, err)
	count(t, db.Where("delivered_at IS NULL"), &authing.Notice{}, 0)
}

func TestRejectUnsafeRoutesAndRedirect(t *testing.T) {
	for _, url := range []string{"http://example.invalid", "https://x@example.invalid", "https://example.invalid/?access=secret", "https://example.invalid/#frag"} {
		_, err := New([]byte(fmt.Sprintf(`{"routes":[{"channel":"audit","url":%q,"tokenEnv":"TOK"}]}`, url)))
		must(t, checkFailure(err))
	}
	_, err := New([]byte(`{"routes":[{"channel":"application","url":"https://example.invalid","tokenEnv":"TOK"}]}`))
	must(t, checkFailure(err))
	var calls atomic.Int32
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		http.Redirect(w, r, "/second", http.StatusTemporaryRedirect)
	}))
	defer s.Close()
	route := Route{Channel: "phone"}
	w := worker(t, s, route)
	if w.send(t.Context(), Message{Route: route, ID: "n"}) != "rejected" || calls.Load() != 1 {
		t.Fatal("redirected")
	}
}

func TestConcurrentNoticeAndRestart(t *testing.T) {
	db, target := store(t), store(t)
	must(t, authing.Notify(db, "u", "contact_changed", "email", "person@example.invalid"))
	route := Route{Channel: "email"}
	var calls atomic.Int32
	storeNotice, err := Receiver(target, route, "test-only", func(tx *gorm.DB, m Message) error {
		calls.Add(1)
		return tx.Create(&authing.Notice{ID: m.ID, Channel: m.Channel, Kind: m.Kind, UserID: m.UserID, Destination: m.Destination}).Error
	})
	must(t, err)
	s := httptest.NewTLSServer(storeNotice)
	defer s.Close()
	w := worker(t, s, route)
	start := make(chan struct{})
	done := make(chan error, 6)
	for range cap(done) {
		go func() {
			<-start
			_, err := w.Run(db, 5)
			done <- err
		}()
	}
	close(start)
	for range cap(done) {
		must(t, <-done)
	}
	if calls.Load() != 1 {
		t.Fatal("multiple receiver transactions")
	}
	count(t, target, &authing.Notice{}, 1)
	count(t, db.Where("delivered_at IS NOT NULL"), &authing.Notice{}, 1)
	_, err = worker(t, s, route).Run(db, 1)
	must(t, err)
	if calls.Load() != 1 {
		t.Fatal("completed notice redelivered")
	}
}

func TestLegacyHandoffRequiresReconciliation(t *testing.T) {
	db := store(t)
	row := authing.DepartureNotice{ID: "a", ReleaseCount: 2}
	must(t, db.Create(&row).Error)
	m, err := queues[2].message(db, "a")
	must(t, err)
	if !m.Reconcile || len(m.Released) > 0 {
		t.Fatal("legacy claims fabricated")
	}
	row.ID = "b"
	row.HasManifest = true
	must(t, db.Create(&row).Error)
	_, err = queues[2].message(db, "b")
	must(t, checkFailure(err))
}

func TestMonitoringSnapshot(t *testing.T) {
	db := store(t)
	must(t, authing.Notify(db, "secret-person", "activation", "email", "person@example.invalid"))
	must(t, db.Create(&authing.Notice{ID: "exit", Kind: "company_exit", Channel: "application", EmployeeID: "secret-person", CreatedAt: time.Now().Add(-time.Hour)}).Error)
	var buf strings.Builder
	must(t, Metrics(db, &buf))
	data := buf.String()
	age := int64(0)
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, `armory_iam_delivery_oldest_seconds{queue="company_exit"} `) {
			_, err := fmt.Sscanf(line, `armory_iam_delivery_oldest_seconds{queue="company_exit"} %d`, &age)
			must(t, err)
		}
	}
	if age < 3599 || strings.Count(data, "\n") != 17 || strings.Contains(data, "person") || !strings.Contains(data, `armory_iam_delivery_pending{queue="notice"} 1`) || !strings.Contains(data, "armory_iam_delivery_collected_seconds") {
		t.Fatal("bad snapshot")
	}
}
