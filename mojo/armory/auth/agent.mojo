/// 申请与当前会话、应用、操作和目标绑定的短时验证。
type StepUpTarget {
    application: String @1
    operation: String @2
    target: String @3
    employee_id: String @4
}

/// 追加验证要求。流程和完成证明均不能用于登录。
type StepUpChallenge {
    challenge: String @1 @http.sensitive
    require_totp: Bool @2
    expire_time: Timestamp @3
}

/// 本人提交当前密码，并按策略同时验证动态码。
type StepUpInput {
    challenge: String @1 @http.sensitive
    password: String @2 @http.sensitive
    otp: String @3 @http.sensitive
}

/// 短时一次性证明。
type StepUpProof {
    proof: String @1 @http.sensitive
    expire_time: Timestamp @2
}

/// 管理员为应用成员开通或收回个人 MCP 使用权。
type AgentAccessInput {
    employee_id: String @1
    application: String @2
    environment: String @3
    enabled: Bool @4
    max_days: Int32 @5
    revision: Int64 @6
    proof: String @7 @http.sensitive
    connection_id: String @8
    expires_before: Timestamp @9
}

/// 应用成员的使用资格，独立于资料权限。
type AgentAccess {
    employee_id: String @1
    company_id: String @2
    application: String @3
    environment: String @4
    enabled: Bool @5
    max_days: Int32 @6
    revision: Int64 @7
    audience: String @8
    service: String @9
    purpose: String @10
    tools: [String] @11
}

/// 本人的连接及单个签发代次。模板使用本地环境变量占位。
type AgentConnection {
    connection_id: String @1
    name: String @2
    generation: Int64 @3
    employee_id: String @4
    company_id: String @5
    application: String @6
    environment: String @7
    purpose: String @8
    tools: [String] @9
    create_time: Timestamp @10
    expire_time: Timestamp @11
    last_use_time: Timestamp @12
    status: String @13
    template: String @14
    expires_soon: Bool @15
    project_ids: [String] @16
    edition_ids: [String] @17
}

/// 本人连接或管理员在目标员工范围内的预览。
type AgentDirectory {
    access: [AgentAccess] @1
    connections: [AgentConnection] @2
}

/// 新建使用本人任职。换发指定连接和当前代次，保留原用途和工具上限。
type IssueAgentInput {
    request_id: String @1
    application: String @2
    environment: String @3
    employee_id: String @4
    name: String @5
    purpose: String @6
    tools: [String] @7
    days: Int32 @8
    proof: String @9 @http.sensitive
    connection_id: String @10
    generation: Int64 @11
    overlap_seconds: Int32 @12
    project_ids: [String] @13
    edition_ids: [String] @14
}

/// 只有首次成功领取时包含令牌。重试只返回同一代次的状态。
type IssuedAgent {
    connection: AgentConnection @1
    token: String @2 @http.sensitive
    replayed: Bool @3
}

/// 本人立即撤销单个连接的全部代次。
type RevokeAgentInput {
    connection_id: String @1
}

/// 试连只接受隔离工具，实际使用权和范围由服务端核对。
type ProbeAgentInput {
    application: String @1
    environment: String @2
    audience: String @3
    service: String @4
    purpose: String @5
    tool: String @6
}

/// 仅返回试连状态，不提供真实资料。
type AgentProbe {
    status: String @1
    connection_id: String @2
    generation: Int64 @3
}
