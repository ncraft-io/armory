package main

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/db"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/auth/jwt"
)

// Synthetic pre-IAM account columns (ee4d9f5) and pre-worker queues (05d924e).
// Only the disposable copy is ever passed to auth-admin.
func TestLegacySQLiteCutover(t *testing.T) {
	dir := t.TempDir()
	original, path := filepath.Join(dir, "source.db"), filepath.Join(dir, "copy.db")
	config, routes := filepath.Join(dir, "db.json"), filepath.Join(dir, "routes.json")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	open := func(file string) *db.DB {
		return db.New(&db.Config{Driver: db.SqliteDriverName, Dsn: file, DisableAutoMigrate: true})
	}
	source := open(original)
	name := source.DB.NamingStrategy.TableName("User")
	must(source.Exec("CREATE TABLE " + name + ` (id text PRIMARY KEY, name text, description text, domain text, password text, salt text, password_algorithm text, phone_number text, email_address text, nick_name text, active numeric, otp_secret text, is_admin numeric, login_time datetime, create_time datetime, update_time datetime, delete_time datetime)`).Error)
	empty := sha256.Sum256(nil)
	legacy := base64.StdEncoding.EncodeToString(append([]byte("synthetic-legacy-salt"), empty[:]...))
	for _, id := range []string{"u1", "u2"} {
		must(source.Exec("INSERT INTO "+name+" (id,name,domain,password,salt,active,is_admin) VALUES (?, 'legacy', 'd1', ?, '-salt', 1, 0)", id, legacy).Error)
	}
	must(source.Exec("CREATE TABLE auth_audit_pending (event_id text PRIMARY KEY, created_at datetime)").Error)
	must(source.Exec("INSERT INTO auth_audit_pending VALUES ('prior',CURRENT_TIMESTAMP)").Error)
	must(source.Exec("CREATE TABLE auth_notices (id text PRIMARY KEY,kind text,user_id text,channel text,destination text,employee_id text,created_at datetime,delivered_at datetime)").Error)
	must(source.Exec("INSERT INTO auth_notices VALUES ('old','new_device','u1','inbox','u1','',CURRENT_TIMESTAMP,NULL)").Error)
	pool, err := source.DB.DB()
	must(err)
	must(pool.Close())
	raw, err := os.ReadFile(original)
	must(err)
	before := sha256.Sum256(raw)
	must(os.WriteFile(path, raw, 0600))
	must(os.WriteFile(config, []byte(fmt.Sprintf(`{"db":{"driver":"sqlite","dsn":%q,"disableAutoMigrate":true}}`, path)), 0600))
	must(os.WriteFile(routes, []byte(`{"routes":[]}`), 0600))
	command := func(success bool, action string, args ...string) {
		t.Helper()
		argv := []string{"-test.run=^TestCommandHelper$", "--", "auth-admin", "--config", config, "--command", action}
		cmd := exec.Command(os.Args[0], append(argv, args...)...)
		cmd.Env = append(os.Environ(), "ARMORY_TEST_COMMAND=1")
		out, err := cmd.CombinedOutput()
		if strings.Contains(string(out), legacy) || strings.Contains(string(out), "synthetic-legacy") {
			t.Fatal("credential in output")
		}
		if (err == nil) != success {
			t.Fatalf("unexpected %s result: %v %s", action, err, out)
		}
	}
	command(true, "migrate")
	command(true, "migrate")
	copyDB := open(path)
	conn, err := copyDB.DB.DB()
	must(err)
	defer conn.Close()
	tx := copyDB.DB
	manager := func() error {
		_, e := authing.NewManager(copyDB, &jwt.JWT{Key: []byte(strings.Repeat("test-key", 8)), Config: &jwt.Config{}}, authing.Config{DisableOTP: true})
		return e
	}
	if manager() == nil {
		t.Fatal("ambiguous login identities accepted")
	}
	var n int64
	must(tx.Model(&authing.LoginIdentity{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("partial login index")
	}
	must(tx.Model(&auth.User{}).Where("id=?", "u2").UpdateColumn("name", "second").Error)
	must(manager())
	must(tx.Create(&authing.AuditEvent{ID: "prior", Operation: "previous"}).Error)
	must(tx.Create(&authing.Session{ID: "old", UserID: "u1", Purpose: "access"}).Error)
	command(true, "migrate-passwords")
	command(true, "migrate-passwords")
	command(true, "retire-shared", "--user-id", "u2")
	command(false, "deliver", "--routes", routes)
	command(true, "delivery-status")
	command(true, "retry-delivery", "--queue", "audit", "--delivery-id", "prior")
	command(true, "migrate")
	must(manager())
	var user auth.User
	must(tx.First(&user, "id=?", "u1").Error)
	if user.SessionVersion != 1 || user.PasswordAlgorithm != "argon2id" || user.Salt != "" || user.Password == legacy {
		t.Fatal("password migration not idempotent")
	}
	must(tx.Model(&authing.Session{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("old session revived")
	}
	must(tx.Model(&auth.User{}).Where("id=? AND disabled=?", "u2", true).Count(&n).Error)
	if n != 1 {
		t.Fatal("retired identity restored")
	}
	var pending authing.PendingEvent
	must(tx.First(&pending, "event_id=?", "prior").Error)
	if pending.DispatchAttempts != 0 || pending.DispatchError != "" {
		t.Fatal("retry did not reset prior event")
	}
	var notice authing.Notice
	must(tx.First(&notice, "id=?", "old").Error)
	if notice.DeliveredAt == nil || notice.ReadAt != nil {
		t.Fatal("legacy inbox lost")
	}
	var integrity string
	must(tx.Raw("PRAGMA integrity_check").Scan(&integrity).Error)
	raw, err = os.ReadFile(original)
	must(err)
	if integrity != "ok" || before != sha256.Sum256(raw) {
		t.Fatal("source changed or damaged copy")
	}
}
