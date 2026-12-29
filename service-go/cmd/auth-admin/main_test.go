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
)

func TestCommandHelper(t *testing.T) {
	if os.Getenv("ARMORY_TEST_COMMAND") != "1" {
		return
	}
	os.Args = os.Args[3:]
	main()
}

func TestOfflineMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "accounts.db")
	config := filepath.Join(dir, "config.json")
	password := filepath.Join(dir, "credential")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(config, []byte(fmt.Sprintf(`{"db":{"driver":"sqlite","dsn":%q,"disableAutoMigrate":true}}`, path)), 0600))
	must(os.WriteFile(password, []byte("offline-marker\n"), 0600))
	command := func(success bool, action string, args ...string) {
		t.Helper()
		argv := []string{"-test.run=^TestCommandHelper$", "--", "auth-admin", "--config", config, "--command", action}
		cmd := exec.Command(os.Args[0], append(argv, args...)...)
		cmd.Env = append(os.Environ(), "ARMORY_TEST_COMMAND=1")
		out, err := cmd.CombinedOutput()
		if strings.Contains(string(out), "offline-marker") || strings.Contains(string(out), "legacy-marker") {
			t.Fatal("secret in command output")
		}
		if (err == nil) != success {
			t.Fatalf("%s: %v, %s", action, err, out)
		}
	}
	command(true, "migrate")
	command(true, "migrate")
	command(true, "bootstrap-admin", "--domain", "a", "--name", "admin", "--password-file", password)
	command(false, "bootstrap-admin", "--domain", "a", "--name", "duplicate", "--password-file", password)
	database := db.New(&db.Config{Driver: db.SqliteDriverName, Dsn: path})
	pool, err := database.DB.DB()
	must(err)
	defer pool.Close()
	tx := database.DB
	digest := sha256.Sum256(nil)
	valid := &auth.User{Id: "a", Name: "legacy", Domain: "a", Salt: "old", Password: base64.StdEncoding.EncodeToString(append([]byte("legacy-markerold"), digest[:]...))}
	broken := &auth.User{Id: "b", Name: "broken", Domain: "b", Password: "unknown", Disabled: true, Locked: true, Active: true, OtpSecret: "otp-marker"}
	must(tx.Create(valid).Error)
	must(tx.Create(broken).Error)
	must(tx.Create(&authing.Session{ID: "old", UserID: "b", Purpose: "access"}).Error)
	load := func(id string) *auth.User { var u auth.User; must(tx.First(&u, "id = ?", id).Error); return &u }
	command(false, "migrate-passwords")
	if load("a").Password != valid.Password {
		t.Fatal("legacy migration did not roll back")
	}
	command(true, "reset-password", "--user-id", "b", "--password-file", password)
	u := load("b")
	if !u.Disabled || !u.Locked || u.Active || u.OtpSecret != "" || !u.CheckPassword("offline-marker") {
		t.Fatal("recovery changed independent account state")
	}
	command(true, "migrate-passwords")
	command(true, "migrate-passwords")
	if u = load("a"); !u.CheckPassword("legacy-marker") || u.Salt != "" || u.SessionVersion != 1 {
		t.Fatal("legacy migration not idempotent")
	}
	var count int64
	must(tx.Model(&authing.Session{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("stale sessions")
	}
	must(tx.Model(&authing.AuditEvent{}).Where("operation IN ?", []string{"bootstrap_admin", "reset_password", "migrate_password"}).Count(&count).Error)
	if count != 3 {
		t.Fatal("missing offline audit")
	}
}

// The import is a single transaction, including audit records. An invalid
// later row must not replace a previously effective qualification.
func TestQualificationImport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "iam.db")
	cfg := filepath.Join(dir, "config.json")
	snapshot := filepath.Join(dir, "qualifications.json")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(cfg, []byte(fmt.Sprintf(`{"db":{"driver":"sqlite","dsn":%q,"disableAutoMigrate":true}}`, path)), 0600))
	dbConn := db.New(&db.Config{Driver: db.SqliteDriverName, Dsn: path})
	pool, err := dbConn.DB.DB()
	must(err)
	defer pool.Close()
	must(authing.Migrate(dbConn))
	for _, record := range []any{
		&auth.IdentityDomain{Id: "d"},
		&auth.Employee{Id: "e", Domain: "d", CompanyId: "A"},
		&auth.Application{Id: "docs", Domain: "d", Environment: "prod", Service: "armory.unitable.v1.Unitable"},
	} {
		must(dbConn.DB.Create(record).Error)
	}
	run := func(ok bool, command string, flags ...string) {
		t.Helper()
		args := []string{"-test.run=^TestCommandHelper$", "--", "auth-admin", "--config", cfg, "--command", command}
		cmd := exec.Command(os.Args[0], append(args, flags...)...)
		cmd.Env = append(os.Environ(), "ARMORY_TEST_COMMAND=1")
		out, err := cmd.CombinedOutput()
		if ok != (err == nil) || strings.Contains(string(out), "private-discipline") {
			t.Fatalf("%s failed, success expected %t, err %v", command, ok, err)
		}
	}
	load := func(ok bool, rows ...string) {
		t.Helper()
		must(os.WriteFile(snapshot, []byte("["+strings.Join(rows, ",")+"]"), 0600))
		run(ok, "sync-qualifications", "--qualification-file", snapshot)
	}
	row := `{"domain":"d","employeeId":"e","companyId":"A","application":"docs","environment":"prod","revision":1,"expiresAt":"2030-01-01T00:00:00Z","projectIds":["P","P"],"disciplines":["private-discipline"]}`
	next := strings.Replace(row, `"revision":1`, `"revision":2`, 1)
	load(true, row)
	load(false, next, strings.Replace(row, `"employeeId":"e"`, `"employeeId":"bad"`, 1))
	load(false, strings.Replace(next, `"projectIds"`, `"unknown"`, 1))
	load(false, strings.Replace(next, `["P","P"]`, `null`, 1))
	var current authing.Qualification
	must(dbConn.DB.First(&current).Error)
	var n int64
	must(dbConn.DB.Model(&authing.AuditEvent{}).Where("operation = ?", "sync_qualification").Count(&n).Error)
	if current.Revision != 1 || len(current.ProjectIDs) != 1 || n != 1 {
		t.Fatal("partial import or audit")
	}
	load(true, strings.Replace(next, `["P","P"]`, `[]`, 1))
	must(dbConn.DB.First(&current).Error)
	if current.Revision != 2 || current.ProjectIDs == nil || len(current.ProjectIDs) != 0 {
		t.Fatal("withdrawal failed")
	}
	run(true, "notify-agent-expiry")
}
