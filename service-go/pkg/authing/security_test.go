package authing_test

import (
	"context"
	"testing"
	"time"

	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/ncraft/go/pkg/ncraft/auth/jwt"
	"gorm.io/gorm"
)

func TestRejectUntrackedExpiredAndForeignTokens(t *testing.T) {
	m := testauth.New(t)
	u := testauth.User(t, m, "user", "domain", false, true)
	raw := testauth.Token(t, m, u, "access")
	if _, err := m.Authenticate(testauth.Context(raw), false); err != nil {
		t.Fatal(err)
	}
	claims, err := m.JWT.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, mutate := range []func(jwt.Token){
		func(v jwt.Token) { v.Set("purpose", "activation") }, func(v jwt.Token) { delete(v, "jti") }, func(v jwt.Token) { delete(v, "exp") },
		func(v jwt.Token) { v.SetIssuer("other") }, func(v jwt.Token) { v.SetSubject("other") },
		func(v jwt.Token) { v.SetExpirationTime(-time.Minute) },
	} {
		c := jwt.Token{}
		for k, v := range claims {
			c[k] = v
		}
		mutate(c)
		token, err := m.JWT.Generate(c)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = m.Authenticate(testauth.Context(token), false); err == nil {
			t.Fatal("invalid token accepted")
		}
	}
	if _, err = m.Authenticate(context.Background(), false); err == nil {
		t.Fatal("anonymous authentication")
	}
	if _, err = m.Authenticate(testauth.Context(raw+"bad"), false); err == nil {
		t.Fatal("invalid signature accepted")
	}
	if err = m.DB.Delete(&authing.Session{}, "user_id = ?", u.Id).Error; err != nil {
		t.Fatal(err)
	}
	if _, err = m.Authenticate(testauth.Context(raw), false); err == nil {
		t.Fatal("deleted session accepted")
	}
}
func TestBootstrapIsExplicitAndSingleUse(t *testing.T) {
	m := testauth.New(t)
	hash, err := auth.HashPassword("admin-password")
	if err != nil {
		t.Fatal(err)
	}
	for i, u := range []*auth.User{{Id: "first", Name: "first", Password: hash, PasswordAlgorithm: "argon2id"}, {Id: "second", Name: "second", Password: hash, PasswordAlgorithm: "argon2id"}} {
		err = m.DB.Transaction(func(tx *gorm.DB) error { return authing.BootstrapAdmin(tx, u) })
		if (i == 0) != (err == nil) {
			t.Fatalf("bootstrap %d: %v", i, err)
		}
	}
	var n int64
	if err = m.DB.Model(&auth.User{}).Where("is_admin = ?", true).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatal("multiple bootstrap admins")
	}
}

func TestInvalidInjectedManagerFailsClosed(t *testing.T) {
	for _, v := range []interface{}{nil, "invalid", &authing.Manager{DB: testauth.New(t).DB}} {
		if _, err := authing.FromOptions(map[string]interface{}{"security": v}); err == nil {
			t.Fatal("invalid manager accepted")
		}
	}
}
