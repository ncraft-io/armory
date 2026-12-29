// Package testauth provides isolated, temporary authentication fixtures.
package testauth

import (
	"context"
	"google.golang.org/grpc/metadata"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mojo-lang/mojo/go/pkg/mojo/db"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/auth/jwt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func New(t *testing.T) *authing.Manager {
	t.Helper()
	database, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "auth.db")), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := database.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { pool.Close() })
	j := &jwt.JWT{Key: []byte(strings.Repeat("test-key", 8)), Config: &jwt.Config{}}
	m, err := authing.NewManager(&db.DB{DB: database}, j, authing.Config{DisableOTP: true})
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func User(t *testing.T, m *authing.Manager, id, domain string, admin, active bool) *auth.User {
	t.Helper()
	password, err := auth.HashPassword("test-password")
	if err != nil {
		t.Fatal(err)
	}
	u := &auth.User{Id: id, Name: id, Domain: domain, Password: password, PasswordAlgorithm: "argon2id", IsAdmin: admin, Active: active, SessionVersion: 1}
	if err = m.DB.Transaction(func(tx *gorm.DB) error { return authing.CreateAccount(tx, u) }); err != nil {
		t.Fatal(err)
	}
	return u
}
func Token(t *testing.T, m *authing.Manager, u *auth.User, purpose string) string {
	t.Helper()
	v, err := m.Issue(m.DB, u, purpose)
	if err != nil {
		t.Fatal(err)
	}
	return v.Token
}
func Context(token string) context.Context {
	return metadata.NewIncomingContext(context.Background(), metadata.Pairs("authorization", "Bearer "+token))
}
func Principal(t *testing.T, m *authing.Manager, u *auth.User) context.Context {
	t.Helper()
	ctx, err := m.Authenticate(Context(Token(t, m, u, "access")), false)
	if err != nil {
		t.Fatal(err)
	}
	return ctx
}
