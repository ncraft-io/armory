/// 受信应用绑定部署和用途。员工身份始终由当前凭据确定。
type KnowledgeRequest {
    application: String @1
    environment: String @2
    audience: String @3
    service: String @4
    purpose: String @5
    connection_id: String @6
    generation: Int64 @7
    target: String @8
}

/// 仅供受信服务执行一次请求，版本不替代当前授权。
type KnowledgeGrant {
    employee_id: String @1
    company_id: String @2
    disciplines: [String] @3
    project_ids: [String] @4
    edition_ids: [String] @5
    tools: [String] @6
    version: String @7
    connection_id: String @8
    generation: Int64 @9
    credential_id: String @10
    task_token: String @11 @http.sensitive
    request_id: String @12
    domain: String @13
    can_publish: Bool @14
    subject_id: String @15
}
