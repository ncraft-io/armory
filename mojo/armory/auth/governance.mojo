/// 按指定时间查看组织快照。
type DirectoryMoment {
    domain: String @1
    at: Timestamp @2
}

/// 转岗、合并和排序在同一份预览范围内提交。
type DirectoryChange {
    kind: String @1
    domain: String @2
    company_id: String @3
    department_id: String @4
    target_id: String @5
    assignment_id: String @6
    sort_order: Int32 @7
    version: String @8
    reason: String @9
}

/// 预览只给出影响标识，提交后同时返回变更编号。
type DirectoryChangeResult {
    version: String @1
    impact: ScopePreview @2
    change_id: String @3
}

/// 列举对象引用，查看或比较策略版本。
type CatalogInspection {
    domain: String @1
    id: String @2
    kind: String @3
    revision: Int64 @4
    compare_revision: Int64 @5
}

/// 修改策略前核对引用和历史。
type CatalogImpact {
    revisions: [Policy] @1
    references: [String] @2
    changed_fields: [String] @3
    draft: Policy @4
}

/// 按现行版本和草稿修订号编辑、发布、停用或回退动作策略。
type PolicyChange {
    domain: String @1
    id: String @2
    operation: String @3
    policy: Policy @4
    revision: Int64 @5
    source_revision: Int64 @6
    reason: String @7
    draft_revision: Int64 @8
}

/// 试算只返回授权解释，不能换取凭据或读取业务数据。
type PolicySimulation {
    domain: String @1
    employee_id: String @2
    company_id: String @3
    application: String @4
    environment: String @5
    resource: String @6
    action: String @7
    id: String @8
    revision: Int64 @9
}
