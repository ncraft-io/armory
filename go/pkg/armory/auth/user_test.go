package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"

	jsoniter "github.com/json-iterator/go"
)

func TestPasswordAndLegacyMigration(t *testing.T) {
	hash, err := HashPassword("credential-value")
	if err != nil {
		t.Fatal(err)
	}
	u := &User{Password: hash, PasswordAlgorithm: "argon2id"}
	if !u.CheckPassword("credential-value") || u.CheckPassword("wrong") {
		t.Fatal("password verification failed")
	}
	if strings.Contains(hash, "credential-value") {
		t.Fatal("plaintext in stored hash")
	}
	hash2, _ := HashPassword("credential-value")
	if hash == hash2 {
		t.Fatal("salt reused")
	}
	u.Password = "$argon2id$v=19$m=999999999,t=2,p=1$bad$bad"
	if u.CheckPassword("credential-value") {
		t.Fatal("unbounded profile accepted")
	}
	old := &User{Salt: "legacy-salt", Password: base64.StdEncoding.EncodeToString(sha256.New().Sum([]byte("credential-valuelegacy-salt")))}
	if old.CheckPassword("credential-value") {
		t.Fatal("legacy online authentication enabled")
	}
	recovered, err := old.LegacyCredential()
	if err != nil || recovered != "credential-value" {
		t.Fatal("legacy migration failed", err)
	}
	old.Password, _ = HashPassword(recovered)
	old.PasswordAlgorithm = "argon2id"
	old.Salt = ""
	if !old.CheckPassword("credential-value") {
		t.Fatal("migrated credential not usable")
	}
	old.OtpSecret = "secret"
	old.SessionVersion = 7
	b, err := jsoniter.Marshal(PublicUser(old))
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"password", "salt", "otpSecret", "sessionVersion"} {
		if strings.Contains(string(b), field) {
			t.Fatalf("private field %s in %s", field, b)
		}
	}
}
