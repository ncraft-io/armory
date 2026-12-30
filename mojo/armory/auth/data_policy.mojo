/// 带有明确类型和基数的常量。集合使用规范值字符串数组。
type DataValue {
    value_type: String @1
    many: Bool @2
    values: [String] @3
}

/// 属性键与规范常量必须二选一。
type DataOperand {
    key: String @1
    constant: DataValue @2
}

/// and、or、not 只使用 args，比对运算只使用 left 和 right。
type DataExpression {
    op: String @1
    args: [DataExpression] @2
    left: DataOperand @3
    right: DataOperand @4
}

/// 应用在指定资源登记的实际列，扩展字段必须引用已核实版本的属性。
type DataColumn {
    key: String @1
    value_type: String @2
    many: Bool @3
    attribute_id: String @4
    attribute_revision: Int64 @5
}

/// 仅在当前角色命中对应动作策略且行条件成立时应用字段约束。
type DataRule {
    policy_id: String @1
    deny: Bool @2
    when: DataExpression @3
    read: [String] @4
    hide: [String] @5
    mask: [String] @6
    filter_fields: [String] @7
    sort_fields: [String] @8
    create_fields: [String] @9
    update_fields: [String] @10
    export_fields: [String] @11
    stat_fields: [String] @12
    delete_rows: Bool @13 //< 当前行的独立删除权限，默认关闭
}

/// 只允许可重建的单表投影和可选的等值参数。关联须核验双方的行和字段。
type DataQuery {
    name: String @1
    fields: [String] @2
    parameter: String @3
    relation_key: String @4
    related_table: String @5
    related_fields: [String] @6
    definition_digest: String @7
}

/// 受控表草稿。修订号用于并发检查，版本由发布事务分配。
type DataPolicyDraft {
    policy_id: String @1
    domain: String @2
    application: String @3
    environment: String @4
    resource: String @5
    revision: Int64 @6
    columns: [DataColumn] @7
    rules: [DataRule] @8
    mapping: String @9
    queries: [DataQuery] @10
}

/// 当前草稿、最近发布的不可变副本和生效状态。
type DataPolicyState {
    draft: DataPolicyDraft @1
    published: DataPolicyDraft @2
    version: Int64 @3
    enabled: Bool @4
}

/// 指定一个已保存的策略和操作版本。
type DataPolicyTarget {
    policy_id: String @1
    revision: Int64 @2
    proof: String @3 @http.sensitive
}

/// 管理员提供的假设行，仅用于试算，绝不作为实际调用的事实。
type DataSample {
    key: String @1
    value: DataValue @2
}

/// 试算指定员工当前角色和任职对草稿的可见范围。
type DataPreviewInput {
    policy_id: String @1
    revision: Int64 @2
    employee_id: String @3
    delegated: Bool @4
    row: [DataSample] @5 @http.sensitive
}

/// 返回解释和字段名称，绝不返回真实记录值。
type DataPreview {
    allowed: Bool @1
    visible: [String] @2
    masked: [String] @3
    reason: String @4
    version: String @5
}
