package authing

import (
	"context"
	"strings"
	"testing"
)

func TestChannelConfig(t *testing.T) {
	c := Config{FlowSeconds: 300, DisableOTP: true}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	if c.risk().MaxFailures != 5 || c.risk().LockSeconds != 900 {
		t.Fatal("incompatible baseline")
	}
	sms := Channel{Name: "sms", Provider: "test", Endpoint: "https://relay.example.invalid/v1/shipping", TokenEnv: "ARMORY_TEST_CHANNEL", Template: "verify", TTLSeconds: 90, MinIntervalSeconds: 15, HourlyLimit: 3, TotalPerHour: 6}
	c.Channels = []Channel{sms}
	c.SMSApplications = []SMSDeployment{{Domain: "d", Application: "app", Environment: "test"}}
	if err := c.validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(*Config){
		func(v *Config) { v.Channels = nil },
		func(v *Config) { v.Channels = append(v.Channels, sms) },
		func(v *Config) { v.Channels[0].Endpoint = "http://relay.example.invalid" },
		func(v *Config) { v.Channels[0].Endpoint = "https://relay.example.invalid/?token=secret" },
		func(v *Config) { v.Channels[0].MinIntervalSeconds = v.Channels[0].TTLSeconds },
		func(v *Config) { v.SMSApplications[0].Application = "*" },
		func(v *Config) { v.DisableOTP = false },
		func(v *Config) { v.Risk = &RiskPolicy{PasswordSMS: true} },
		func(v *Config) { v.Risk = &RiskPolicy{FailuresTOTP: 3, MaxFailures: 3} },
	} {
		copy := c
		copy.Channels = []Channel{sms}
		copy.SMSApplications = []SMSDeployment{c.SMSApplications[0]}
		bad(&copy)
		if err := copy.validate(); err == nil {
			t.Fatal("invalid configuration accepted")
		}
	}
	t.Setenv(sms.TokenEnv, "")
	err := (relaySender{}).Send(context.Background(), sms, DeliveryMessage{Code: "private-marker"})
	if err == nil || strings.Contains(err.Error(), "private-marker") {
		t.Fatal("relay accepted or exposed message without credentials")
	}
}
