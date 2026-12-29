package handlers_test

import (
	"bytes"
	"context"
	"errors"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-kit/kit/log"
	"github.com/gorilla/mux"
	jsoniter "github.com/json-iterator/go"
	"github.com/mojo-lang/mojo/go/pkg/mojo/core"
	"github.com/ncraft-io/armory/go/pkg/armory/auth"
	pb "github.com/ncraft-io/armory/go/pkg/armory/auth/v1"
	"github.com/ncraft-io/armory/service-go/internal/testauth"
	"github.com/ncraft-io/armory/service-go/pkg/authing"
	"github.com/ncraft-io/armory/service-go/pkg/authing-service/svc"
	"github.com/pquerna/otp/totp"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type channelRecorder struct {
	messages []authing.DeliveryMessage
	fail     bool
}

func (r *channelRecorder) Send(_ context.Context, _ authing.Channel, msg authing.DeliveryMessage) error {
	r.messages = append(r.messages, msg)
	if r.fail {
		return errors.New("provider failure " + msg.Code + " " + msg.Destination)
	}
	return nil
}
func configureChannels(t *testing.T, m *authing.Manager) *channelRecorder {
	t.Helper()
	for _, name := range []string{"email", "sms"} {
		m.Config.Channels = append(m.Config.Channels, authing.Channel{Name: name, Provider: "injected", Template: "verify", TTLSeconds: 90, MinIntervalSeconds: 15, HourlyLimit: 3, TotalPerHour: 20})
	}
	check(t, m.DB.Model(&auth.User{}).Where("id=?", "alice").Updates(map[string]any{"email_address": "alias@example.test", "phone_number": "+15555550123", "phone_verified": true}).Error)
	r := new(channelRecorder)
	m.Sender = r
	return r
}
func signChannel(t *testing.T, m *authing.Manager, user string) context.Context {
	t.Helper()
	login, err := m.Login(anonymous, "d1", user, "name", "test-password", "")
	check(t, err)
	return testauth.Context(login.Token)
}
func contactProof(t *testing.T, e svc.Endpoints, ctx context.Context, op, target, otp string) string {
	t.Helper()
	v, err := e.BeginStepUp(ctx, &pb.BeginStepUpRequest{Input: &auth.StepUpTarget{Operation: op, Target: target}})
	check(t, err)
	proof, err := e.VerifyStepUp(ctx, &pb.VerifyStepUpRequest{Input: &auth.StepUpInput{Challenge: v.Challenge, Password: "test-password", Otp: otp}})
	check(t, err)
	return proof.Proof
}
func startFactor(t *testing.T, e svc.Endpoints, ctx context.Context, factor, otp string) *auth.AuthenticationStep {
	t.Helper()
	proof := contactProof(t, e, ctx, "security_factor", factor, otp)
	next, err := e.BeginSecurityFactor(ctx, &pb.BeginSecurityFactorRequest{Input: &auth.SecurityFactorInput{Proof: proof, Factor: factor}})
	check(t, err)
	return next
}
func sendChannel(e svc.Endpoints, flow, channel string) error {
	_, err := e.SendCode(anonymous, &pb.SendCodeRequest{Input: &auth.VerificationCodeInput{FlowId: flow, Channel: channel}})
	return err
}
func clearSendInterval(t *testing.T, m *authing.Manager) {
	t.Helper()
	check(t, m.DB.Model(&authing.Delivery{}).Where("user_id=?", "alice").UpdateColumn("create_time", time.Now().Add(-time.Minute)).Error)
}
func TestChannelAddressBoundAndResend(t *testing.T) {
	m, e, _, _ := fixture(t)
	sender := configureChannels(t, m)
	alice := signChannel(t, m, "alice")
	f := startFactor(t, e, alice, "verify_email", "")
	if f.NextFactor != "email" {
		t.Fatal("missing address step")
	}
	denied(t, sendChannel(e, f.FlowId, "sms"))
	check(t, sendChannel(e, f.FlowId, "email"))
	if err := sendChannel(e, f.FlowId, "email"); !core.IsResourceExhaustedError(err) {
		t.Fatal("missing interval", err)
	}
	if len(sender.messages) != 1 {
		t.Fatal("extra delivery")
	}
	old := sender.messages[0]
	_, err := verify(e, f.FlowId, "email", "x")
	denied(t, err)
	clearSendInterval(t, m)
	check(t, sendChannel(e, f.FlowId, "email"))
	newest := sender.messages[1]
	if old.Code == newest.Code || newest.Destination != "alias@example.test" || newest.Purpose != "verify_email" {
		t.Fatal("resend target changed or reused code")
	}
	_, err = verify(e, f.FlowId, "email", old.Code)
	denied(t, err)
	var stored authing.Flow
	check(t, m.DB.First(&stored, "purpose=?", "verify_email").Error)
	if stored.Attempts != 2 {
		t.Fatalf("lost cumulative failures: %d", stored.Attempts)
	}
	_, err = verify(e, f.FlowId, "email", newest.Code)
	check(t, err)
	_, err = verify(e, f.FlowId, "email", newest.Code)
	denied(t, err)
	got, err := finish(e, f.FlowId)
	check(t, err)
	if got.Token != "" || !got.User.EmailVerified {
		t.Fatal("email verified without binding or granted a session")
	}
	f = startFactor(t, e, alice, "verify_email", "")
	clearSendInterval(t, m)
	check(t, sendChannel(e, f.FlowId, "email"))
	clearSendInterval(t, m)
	if err := sendChannel(e, f.FlowId, "email"); !core.IsResourceExhaustedError(err) {
		t.Fatal("hourly quota bypass")
	}
	check(t, m.DB.Model(&auth.User{}).Where("id=?", "alice").Updates(map[string]any{"email_address": "changed@example.test", "email_verified": false}).Error)
	_, err = verify(e, f.FlowId, "email", sender.messages[2].Code)
	denied(t, err)
}

func TestChannelFailureExpiryAndFallback(t *testing.T) {
	m, e, _, _ := fixture(t)
	sender := configureChannels(t, m)
	m.Config.Risk = &authing.RiskPolicy{PasswordSMS: true}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id=?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	first := begin(t, e, "alice")
	f, err := verify(e, first.FlowId, "password", "test-password")
	check(t, err)
	if f.NextFactor != "sms" || !slices.Contains(f.Methods, "totp") {
		t.Fatal("incorrect alternatives")
	}
	denied(t, sendChannel(e, f.FlowId, "email"))
	check(t, sendChannel(e, f.FlowId, "sms"))
	check(t, m.DB.Model(&authing.SecurityCode{}).Where("channel=?", "sms").Update("expires_at", time.Now().Add(-time.Minute)).Error)
	_, err = verify(e, f.FlowId, "sms", sender.messages[0].Code)
	denied(t, err)
	clearSendInterval(t, m)
	sender.fail = true
	err = sendChannel(e, f.FlowId, "sms")
	last := sender.messages[1]
	if !core.IsUnavailableError(err) || strings.Contains(err.Error(), last.Code) || strings.Contains(err.Error(), last.Destination) {
		t.Fatal("provider failure leaked or fell through")
	}
	_, err = verify(e, f.FlowId, "sms", last.Code)
	denied(t, err)
	_, err = finish(e, f.FlowId)
	denied(t, err)
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	_, err = verify(e, f.FlowId, "totp", code)
	check(t, err)
	session, err := finish(e, f.FlowId)
	check(t, err)
	if session.Session.Strength != "password_totp" {
		t.Fatal("failure downgraded strong login")
	}
	var events []authing.AuditEvent
	var deliveries []authing.Delivery
	check(t, m.DB.Find(&events).Error)
	check(t, m.DB.Find(&deliveries).Error)
	data, err := jsoniter.MarshalToString([]any{events, deliveries})
	check(t, err)
	for _, secret := range []string{last.Code, last.Destination, f.FlowId, session.Token, key.Secret()} {
		if strings.Contains(data, secret) {
			t.Fatal("sensitive event")
		}
	}
	if !strings.Contains(data, "provider_failed") {
		t.Fatal("missing status")
	}
	m.Config.DisableOTP = false
	required := begin(t, e, "alice")
	next, err := verify(e, required.FlowId, "password", "test-password")
	check(t, err)
	if next.NextFactor != "totp" {
		t.Fatal("MFA bypass")
	}
	denied(t, sendChannel(e, next.FlowId, "email"))
	denied(t, sendChannel(e, next.FlowId, "sms"))
}
func TestChannelSMSOnlyExplicitDeployment(t *testing.T) {
	f := directoryFixture(t)
	sender := configureChannels(t, f.m)
	f.m.Config.SMSApplications = []authing.SMSDeployment{{Domain: "d1", Environment: "prod", Application: "docs"}}
	start := func(app string) *auth.AuthenticationStep {
		step, err := f.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{User: "alice", Domain: "d1", Method: "sms", EmployeeId: "Aalice", Application: app, Environment: "prod"}})
		check(t, err)
		check(t, sendChannel(f.Endpoints, step.FlowId, "sms"))
		return step
	}
	wrong := start("unknown")
	if len(sender.messages) != 0 {
		t.Fatal("unregistered deployment sent SMS")
	}
	step := start("docs")
	if len(sender.messages) != 1 {
		t.Fatal("missing SMS")
	}
	code := sender.messages[0].Code
	_, err := verify(f.Endpoints, wrong.FlowId, "sms", code)
	denied(t, err)
	var successful atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if _, err := verify(f.Endpoints, step.FlowId, "sms", code); err == nil {
				successful.Add(1)
			}
		})
	}
	wg.Wait()
	if successful.Load() != 1 {
		t.Fatal("SMS was not single use")
	}
	out, err := finish(f.Endpoints, step.FlowId)
	check(t, err)
	if out.Session.Strength != "sms" || out.Session.Application != "docs" {
		t.Fatal("wrong scope or strength")
	}
	_, err = f.IssueRecoveryCodes(testauth.Context(out.Token), &pb.IssueRecoveryCodesRequest{})
	denied(t, err)
}

func recoveryBegin(t *testing.T, e svc.Endpoints, method string) *auth.AuthenticationStep {
	t.Helper()
	f, err := e.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", Purpose: "recovery", Method: method}})
	check(t, err)
	if f.NextFactor != method || f.Purpose != "" || f.Totp != nil {
		t.Fatal("identity disclosure")
	}
	return f
}
func TestChannelRecoveryGrantBoundAndOneUse(t *testing.T) {
	m, e, adminToken, aliceToken := fixture(t)
	alice, admin := testauth.Context(aliceToken), testauth.Context(adminToken)
	issue := func() *auth.RecoveryCodes {
		proof := contactProof(t, e, alice, "issue_recovery_codes", "alice", "")
		in := &pb.IssueRecoveryCodesRequest{Input: &auth.RecoveryCodesInput{Proof: proof}}
		codes, err := e.IssueRecoveryCodes(alice, in)
		check(t, err)
		if len(codes.Codes) != 8 {
			t.Fatal("missing codes")
		}
		_, err = e.IssueRecoveryCodes(alice, in)
		denied(t, err)
		return codes
	}
	old, current := issue(), issue()
	f := recoveryBegin(t, e, "recovery_code")
	_, err := verify(e, f.FlowId, "recovery_code", old.Codes[0])
	denied(t, err)
	manual := recoveryBegin(t, e, "manual")
	_, err = verify(e, manual.FlowId, "manual", current.Codes[0])
	denied(t, err)
	caseID := "TICKET-001"
	request := &pb.ApproveRecoveryRequest{Input: &auth.RecoveryApproval{UserId: "alice", CaseId: caseID}}
	_, err = e.ApproveRecovery(alice, request)
	denied(t, err)
	request.Input.Proof = contactProof(t, e, admin, "approve_recovery", "alice@"+caseID, "")
	codes, err := e.ApproveRecovery(admin, request)
	check(t, err)
	if len(codes.Codes) != 1 || codes.ExpireTime == nil || slices.Contains(current.Codes, codes.Codes[0]) {
		t.Fatal("manual approval exposed backup codes")
	}
	_, err = verify(e, f.FlowId, "recovery_code", codes.Codes[0])
	denied(t, err)
	_, err = e.ChangePassword(admin, &pb.ChangePasswordRequest{Input: &auth.ChangePasswordInput{UserId: "alice", Domain: "d1", NewPassword: "other-password"}})
	denied(t, err)
	state, err := verify(e, manual.FlowId, "manual", codes.Codes[0])
	check(t, err)
	if state.NextFactor != "complete" || state.Purpose != "recovery" {
		t.Fatal("manual recovery changed purpose")
	}
	_, err = e.GetCurrentUser(alice, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.GetCurrentUser(testauth.Context(state.FlowId), &pb.GetCurrentUserRequest{})
	denied(t, err)
	complete := &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: manual.FlowId, NewPassword: "updated-password"}}
	out, err := e.CompleteAuthentication(anonymous, complete)
	check(t, err)
	if out.Token != "" || out.Session != nil {
		t.Fatal("recovery issued a session")
	}
	_, err = e.CompleteAuthentication(anonymous, complete)
	denied(t, err)
	manual = recoveryBegin(t, e, "manual")
	_, err = verify(e, manual.FlowId, "manual", codes.Codes[0])
	denied(t, err)
	f = recoveryBegin(t, e, "recovery_code")
	_, err = verify(e, f.FlowId, "recovery_code", current.Codes[0])
	check(t, err)
	replay := recoveryBegin(t, e, "recovery_code")
	_, err = verify(e, replay.FlowId, "recovery_code", current.Codes[0])
	denied(t, err)
	_, err = e.SetUserStatus(admin, &pb.SetUserStatusRequest{Id: "alice", Disabled: true})
	check(t, err)
	complete.Input.FlowId = f.FlowId
	_, err = e.CompleteAuthentication(anonymous, complete)
	denied(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id=? AND disabled=?", "alice", true).First(&auth.User{}).Error)
	var persisted []authing.RecoveryCode
	var events []authing.AuditEvent
	check(t, m.DB.Find(&events).Error)
	check(t, m.DB.Find(&persisted).Error)
	payload, err := jsoniter.MarshalToString([]any{events, persisted})
	check(t, err)
	for _, raw := range []string{current.Codes[0], codes.Codes[0], aliceToken, request.Input.Proof, "updated-password"} {
		if strings.Contains(payload, raw) {
			t.Fatal("recovery secret retained")
		}
	}
}

func TestChannelTOTPReplacementAndDeviceRisk(t *testing.T) {
	m, e, _, token := fixture(t)
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id=?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	old, err := totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	alice := testauth.Context(token)
	f := startFactor(t, e, alice, "replace_totp", old)
	if f.GetTotp().GetQrCode() == "" || f.GetTotp().GetSecret() != "" {
		t.Fatal("unexpected setup material")
	}
	var stored authing.Flow
	check(t, m.DB.First(&stored, "purpose=?", "replace_totp").Error)
	var u auth.User
	check(t, m.DB.First(&u, "id=?", "alice").Error)
	if u.OtpSecret != key.Secret() {
		t.Fatal("unconfirmed binding")
	}
	_, err = finish(e, f.FlowId)
	denied(t, err)
	code, err := totp.GenerateCode(stored.PendingSecret, time.Now())
	check(t, err)
	next, err := verify(e, f.FlowId, "totp", code)
	check(t, err)
	if next.Totp != nil {
		t.Fatal("binding secret shown twice")
	}
	out, err := finish(e, f.FlowId)
	check(t, err)
	if out.Token != "" {
		t.Fatal("replacement issued session")
	}
	_, err = e.GetCurrentUser(alice, &pb.GetCurrentUserRequest{})
	denied(t, err)
	check(t, m.DB.First(&u, "id=?", "alice").Error)
	if u.OtpSecret != stored.PendingSecret {
		t.Fatal("replacement not saved")
	}
	m.Config.Risk = &authing.RiskPolicy{NewDeviceTOTP: true, DeviceSeconds: 600, ReauthenticateSeconds: 60}
	f = begin(t, e, "alice")
	state, err := verify(e, f.FlowId, "password", "test-password")
	check(t, err)
	if state.NextFactor != "totp" {
		t.Fatal("new device bypassed TOTP")
	}
	_, err = verify(e, f.FlowId, "totp", code)
	denied(t, err)
	code, err = totp.GenerateCode(stored.PendingSecret, time.Now().Add(30*time.Second))
	check(t, err)
	_, err = verify(e, f.FlowId, "totp", code)
	check(t, err)
	out, err = finish(e, f.FlowId)
	check(t, err)
	if out.DeviceToken == "" || out.Session.Strength != "password_totp" {
		t.Fatal("no device recognition")
	}
	// A matching display label is not a device proof.
	same := begin(t, e, "alice")
	state, err = verify(e, same.FlowId, "password", "test-password")
	check(t, err)
	if state.NextFactor != "totp" {
		t.Fatal("trusted display label")
	}
	known, err := e.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", DeviceToken: out.DeviceToken}})
	check(t, err)
	state, err = verify(e, known.FlowId, "password", "test-password")
	check(t, err)
	if state.NextFactor != "complete" {
		t.Fatal("did not recognize bound device")
	}
	login, err := finish(e, known.FlowId)
	check(t, err)
	check(t, m.DB.Model(&authing.Session{}).Where("id=?", login.Session.SessionId).UpdateColumn("authentication_time", time.Now().Add(-time.Hour)).Error)
	_, err = e.GetCurrentUser(testauth.Context(login.Token), &pb.GetCurrentUserRequest{})
	denied(t, err)
}

func TestChannelRiskLockout(t *testing.T) {
	m, e, _, _ := fixture(t)
	m.Config.Risk = &authing.RiskPolicy{MaxFailures: 3, LockSeconds: 90, FailuresTOTP: 1}
	bad := begin(t, e, "alice")
	_, err := verify(e, bad.FlowId, "password", "incorrect")
	denied(t, err)
	step := begin(t, e, "alice")
	next, err := verify(e, step.FlowId, "password", "test-password")
	check(t, err)
	if next.NextFactor != "totp" {
		t.Fatal("failed-login escalation bypassed")
	}
	for range 2 {
		_, err = verify(e, next.FlowId, "totp", "bad")
		denied(t, err)
	}
	var failures authing.LoginAttempt
	check(t, m.DB.First(&failures, "user_id=?", "alice").Error)
	if time.Until(failures.LockedUntil) < time.Minute {
		t.Fatal("missing risk lock")
	}
	deniedFlow := begin(t, e, "alice")
	_, err = verify(e, deniedFlow.FlowId, "password", "test-password")
	denied(t, err)
}

func TestChannelPhoneChangeAtomic(t *testing.T) {
	library := setupKnowledge(t)
	m, e := library.m, library.Endpoints
	sender := configureChannels(t, m)
	m.Config.Risk = &authing.RiskPolicy{NewDeviceTOTP: true}
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "test", AccountName: "alice"})
	check(t, err)
	check(t, m.DB.Model(&auth.User{}).Where("id=?", "alice").UpdateColumn("otp_secret", key.Secret()).Error)
	code, err := totp.GenerateCode(key.Secret(), time.Now())
	check(t, err)
	result, err := m.Login(anonymous, "d1", "alice", "name", "test-password", code)
	check(t, err)
	alice := testauth.Context(result.Token)
	library.alice = alice
	pat := library.issue(t, readTools, nil)
	grant := &pb.ResolveKnowledgeAgentRequest{Input: &auth.KnowledgeRequest{Application: "docs", Environment: "prod", Audience: "files", Service: knowledgeName, Purpose: "mcp_read"}}
	_, err = e.ResolveKnowledgeAgent(library.trusted(pat.Token), grant)
	check(t, err)
	const before = "+15555550123"
	const after = "+15555550124"
	const wrong = "+15555550125"
	_, err = e.UpdateUser(alice, &pb.UpdateUserRequest{Id: "alice", Domain: "d1", User: &auth.User{PhoneNumber: after}})
	denied(t, err)
	stepCode, err := totp.GenerateCode(key.Secret(), time.Now().Add(30*time.Second))
	check(t, err)
	proof := contactProof(t, e, alice, "security_factor", "verify_phone", stepCode)
	step, err := e.BeginSecurityFactor(alice, &pb.BeginSecurityFactorRequest{Input: &auth.SecurityFactorInput{Factor: "verify_phone", Proof: proof, Destination: after}})
	check(t, err)
	send := func(addr string) error {
		_, err := e.SendCode(anonymous, &pb.SendCodeRequest{Input: &auth.VerificationCodeInput{FlowId: step.FlowId, Channel: "sms", Destination: addr}})
		return err
	}
	denied(t, send(wrong))
	check(t, send(after))
	if len(sender.messages) != 1 || sender.messages[0].Destination != after {
		t.Fatal("phone substitution")
	}
	_, err = verify(e, step.FlowId, "sms", sender.messages[0].Code)
	check(t, err)
	done := func(value string) error {
		_, err := e.CompleteAuthentication(anonymous, &pb.CompleteAuthenticationRequest{Input: &auth.CompleteAuthenticationInput{FlowId: step.FlowId, Destination: value}})
		return err
	}
	denied(t, done(wrong))
	denied(t, done(""))
	assertNumber := func(want string) {
		var user auth.User
		check(t, m.DB.First(&user, "id=?", "alice").Error)
		if !user.PhoneVerified || user.PhoneNumber != want {
			t.Fatal("phone changed without authority")
		}
	}
	assertNumber(before)
	check(t, done(after))
	assertNumber(after)
	var n int64
	check(t, m.DB.Model(&authing.Notice{}).Where("kind=? AND destination=?", "contact_changed", before).Count(&n).Error)
	if n != 1 {
		t.Fatal("old contact not notified")
	}
	_, err = e.GetCurrentUser(alice, &pb.GetCurrentUserRequest{})
	denied(t, err)
	_, err = e.ResolveKnowledgeAgent(library.trusted(pat.Token), grant)
	denied(t, err)
	known, err := e.BeginAuthentication(anonymous, &pb.BeginAuthenticationRequest{Input: &auth.BeginAuthenticationInput{Domain: "d1", User: "alice", DeviceToken: result.DeviceToken}})
	check(t, err)
	next, err := verify(e, known.FlowId, "password", "test-password")
	check(t, err)
	if next.NextFactor != "totp" {
		t.Fatal("old device survived phone replacement")
	}
}

func TestChannelTransportRedaction(t *testing.T) {
	_, e, _, _ := fixture(t)
	r := mux.NewRouter()
	var logs bytes.Buffer
	svc.RegisterHttpHandler(r, e, nil, log.NewLogfmtLogger(&logs))
	const marker = "private-marker"
	for _, path := range []string{"authentication:send_code", "authentication:verify", "me/security:begin", "me/security:recovery_codes", "recovery:approve"} {
		req := httptest.NewRequest("POST", "/armory/auth/v1/"+path+"?destination="+marker, strings.NewReader(`{"flowId":"private-marker","proof":"private-marker"}`))
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != 400 || strings.Contains(logs.String()+w.Body.String(), marker) {
			t.Fatalf("unsafe HTTP failure at %s (%d)", path, w.Code)
		}
	}
	rpc := pb.NewAuthingClient(grpcFixture(t, e))
	_, err := rpc.SendCode(anonymous, &pb.SendCodeRequest{Input: &auth.VerificationCodeInput{FlowId: marker, Destination: marker, Channel: "sms"}})
	if status.Code(err) != codes.Unauthenticated || strings.Contains(err.Error(), marker) {
		t.Fatal("unsafe RPC failure")
	}
}
