/// 发起认证。服务端解析所属账号、部署、应用策略与认证目的。
type BeginAuthenticationInput {
    domain: String @1
    user: String @2 @http.sensitive
    type: String @3
    application: String @4
    environment: String @5
    employee_id: String @6
    purpose: String @7
    device: String @8
    method: String @9
    device_token: String @10 @http.sensitive
}

/// 各步骤仅接受本阶段需要的材料。
type VerifyAuthenticationInput {
    flow_id: String @1 @http.sensitive
    factor: String @2
    secret: String @3 @http.sensitive
}

/// 激活和受控恢复须设置新密码。
type CompleteAuthenticationInput {
    flow_id: String @1 @http.sensitive
    new_password: String @2 @http.sensitive
    destination: String @3 @http.sensitive
}

/// 主动取消未完成的认证。
type CancelAuthenticationInput {
    flow_id: String @1 @http.sensitive
}

/// 流程引用仅限验证、完成和取消，不能用于访问资源。
type AuthenticationStep {
    flow_id: String @1 @http.sensitive
    next_factor: String @2
    expire_time: Timestamp @3
    purpose: String @4
    totp: TOTP @5
    methods: [String] @6
}

/// 本人当前及其他有效会话。
type SessionDirectory {
    sessions: [SessionInfo] @1
}

/// 终止本人指定会话，或明确终止全部设备。
type RevokeSessionInput {
    session_id: String @1
    all: Bool @2
}

/// 本人的站内安全提醒，仅返回通知编号、类别与产生时间。
type SecurityNotice {
    id: String @1
    kind: String @2
    create_time: Timestamp @3
}

/// 先返回最早的 50 条未读通知。确认后可继续读取。
type SecurityInbox {
    notices: [SecurityNotice] @1
    has_more: Bool @2
}

/// 仅确认当前个人会话所属账号的单条通知。
type ReadNoticeInput {
    id: String @1
}
