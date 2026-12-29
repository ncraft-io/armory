/// 仅查询当前获委派的公司和应用。时间区间左闭右开。
type AuditQuery {
    company_id: String @1
    application: String @2
    employee_id: String @3
    actor_id: String @4
    connection_id: String @5
    request_id: String @6
    operation: String @7
    outcome: String @8
    start_time: Timestamp @9
    end_time: Timestamp @10
    limit: Int32 @11
    offset: Int32 @12
    proof: String @13 @http.sensitive
    channel: String @14
}

/// 安全审计仅包含标识、分类、结果和时长
type AuditEntry {
    id: String @1
    request_id: String @2
    event_time: Timestamp @3
    actor_id: String @4
    employee_id: String @5
    company_id: String @6
    application: String @7
    environment: String @8
    channel: String @9
    connection_id: String @10
    generation: Int64 @11
    operation: String @12
    target_id: String @13
    outcome: String @14
    reason: String @15
    elapsed_ms: Int64 @16
    policy_version: String @17
    quota_used: Int32 @18
    quota_limit: Int32 @19
}

/// 在已授权的相同筛选范围内汇总
type AuditTotal {
    outcome: String @1
    reason: String @2
    count: Int64 @3
    last_time: Timestamp @4
    elapsed_ms: Int64 @5
}

/// 分页结果与独立导出的审计数据
type AuditPage {
    entries: [AuditEntry] @1
    totals: [AuditTotal] @2
    count: Int64 @3
    retention_days: Int32 @4
    export_data: String @5 @http.sensitive
}

/// 清理已过保留期并已投递的记录
type AuditCleanup {
    company_id: String @1
    application: String @2
    before_time: Timestamp @3
    proof: String @4 @http.sensitive
    preview: Bool @5
}

/// 选中的连接及其全部代次一起失效
type AgentBatch {
    company_id: String @1
    application: String @2
    connection_ids: [String] @3
    reason: String @4
    preview: Bool @5
}

/// 预览或实际变更的数量
type SecurityResult {
    count: Int64 @1
    preview: Bool @2
}
