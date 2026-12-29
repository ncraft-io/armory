

type LogonUser {
    user: User @1

    token: String @2 @http.sensitive

    totp: TOTP @5 //< need user to set the totp app when the user login first time.

    session: SessionInfo @6
    device_token: String @7 @http.sensitive

    login_time: Timestamp @1000
}

type TOTP {
    secret: String @5 @http.sensitive
    qr_code: String @6 @http.sensitive //< base64 encoded png image file
}

/// 本人会话摘要，设备名称仅用于辨认。
type SessionInfo {
    session_id: String @1
    device: String @2
    current: Bool @3
    create_time: Timestamp @4
    last_use_time: Timestamp @5
    expire_time: Timestamp @6
    authentication_time: Timestamp @7
    strength: String @8
    policy_version: String @9
    company_id: String @10
    employee_id: String @11
    application: String @12
    environment: String @13
}
