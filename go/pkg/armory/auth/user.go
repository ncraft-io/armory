package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// HashPassword protects the credential supplied by the client. Existing clients
// may continue supplying their MD5 credential; this function never pre-hashes it.
func HashPassword(password string) (string, error) {
	if len(password) < 8 || len(password) > 1024 {
		return "", fmt.Errorf("password must contain 8 to 1024 bytes")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	enc := base64.RawStdEncoding
	return "$argon2id$v=19$m=19456,t=2,p=1$" + enc.EncodeToString(salt) + "$" + enc.EncodeToString(key), nil
}

func (x *User) CheckPassword(password string) bool {
	if x == nil || len(password) > 1024 || x.PasswordAlgorithm != "argon2id" {
		return false
	}
	p := strings.Split(x.Password, "$")
	// Accept only our bounded profile; stored parameters cannot exhaust memory.
	if len(p) != 6 || p[1] != "argon2id" || p[2] != "v=19" || p[3] != "m=19456,t=2,p=1" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(p[4])
	if err != nil || len(salt) != 16 {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(p[5])
	if err != nil || len(want) != 32 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, 2, 19*1024, 1, 32)
	return subtle.ConstantTimeCompare(want, got) == 1
}

// LegacyCredential recovers only the historical malformed SHA256 storage format.
// It is for the explicit offline migration, never for authenticating a request.
func (x *User) LegacyCredential() (string, error) {
	if x == nil || (x.PasswordAlgorithm != "" && x.PasswordAlgorithm != "md5") || x.Salt == "" {
		return "", fmt.Errorf("unsupported legacy credential")
	}
	b, err := base64.StdEncoding.DecodeString(x.Password)
	empty := sha256.Sum256(nil)
	if err != nil || len(b) <= len(empty)+len(x.Salt) || subtle.ConstantTimeCompare(b[len(b)-32:], empty[:]) != 1 {
		return "", fmt.Errorf("invalid legacy credential")
	}
	payload := string(b[:len(b)-32])
	if !strings.HasSuffix(payload, x.Salt) {
		return "", fmt.Errorf("invalid legacy salt")
	}
	return strings.TrimSuffix(payload, x.Salt), nil
}

// PublicUser is an allowlist. Authentication material never enters a response.
func PublicUser(x *User) *User {
	if x == nil {
		return nil
	}
	return &User{Id: x.Id, Name: x.Name, Description: x.Description, Domain: x.Domain,
		EmailVerified: x.EmailVerified, PhoneVerified: x.PhoneVerified, PhoneNumber: x.PhoneNumber, EmailAddress: x.EmailAddress, NickName: x.NickName,
		Active: x.Active, Disabled: x.Disabled, Locked: x.Locked, IsAdmin: x.IsAdmin,
		LoginTime: x.LoginTime, CreateTime: x.CreateTime, UpdateTime: x.UpdateTime}
}
