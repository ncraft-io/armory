package hook

import (
	"context"
	"errors"
	"testing"

	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
)

func TestSQLHookClosedWithControlledData(t *testing.T) {
	m := testauth.New(t)
	cfg := &Config{Enable: true, Sqls: []string{"SELECT 1"}}
	run := func(sql string) {
		t.Helper()
		if err := (&SQLRunner{SQL: sql}).run(context.Background(), cfg, m); !errors.Is(err, errUnscoped) {
			t.Fatalf("unexpected hook result %v", err)
		}
	}
	run("unregistered")
	record := &authing.DataPolicyRecord{ID: "draft", Resource: "table:db.data"}
	if err := m.DB.Create(record).Error; err != nil {
		t.Fatal(err)
	}
	run("SELECT 1")
	if err := m.DB.Model(record).Update("enabled", true).Error; err != nil {
		t.Fatal(err)
	}
	run("SELECT 1")
}
