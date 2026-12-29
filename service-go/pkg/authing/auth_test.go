package authing

import (
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

func TestTOTPVerification(t *testing.T) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "armory-test", AccountName: "test"})
	if err != nil {
		t.Fatal(err)
	}
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	if err != nil || !totp.Validate(code, key.Secret()) {
		t.Fatal("OTP round trip failed")
	}
}
