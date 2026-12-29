/// 身份域与已验证登录别名策略
@entity
type IdentityDomain {
    id: String @1
    name: String @2
    disabled: Bool @3
    allow_email: Bool @4
    allow_phone: Bool @5
}

/// 组织节点，company 为公司根，department 为部门
@entity
type OrgUnit {
    id: String @1
    domain: String @2 @db.index
    name: String @3
    kind: String @4
    company_id: String @5 @db.index
    parent_id: String @6
    sort_order: Int32 @7
    disabled: Bool @8
}

/// 员工档案，离岗后保留历史关联
@entity
type Employee {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    user_id: String @4 @db.index
    external_code: String @5
    left_time: Timestamp @6
}

/// 部门岗位，不隐含管理权
@entity
type Position {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    department_id: String @4
    name: String @5
    disabled: Bool @6
}

/// 任职，起始时间包含在内，终止时间不包含在内
@entity
type Assignment {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    employee_id: String @4 @db.index
    department_id: String @5
    position_id: String @6
    is_primary: Bool @7
    duties: String @8
    start_time: Timestamp @9
    end_time: Timestamp @10
}

/// 独立应用部署，环境和目标服务固定
@entity
type Application {
    id: String @1
    domain: String @2 @db.index
    name: String @3
    owner_id: String @4
    environment: String @5
    audience: String @6
    service: String @7
    disabled: Bool @8
}

/// 公司内的应用准入规则
@entity
type Admission {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    application: String @4 @db.index
    environment: String @5
    subject_type: String @6
    subject_id: String @7
    start_time: Timestamp @8
    end_time: Timestamp @9
    disabled: Bool @10
}

/// 指定员工的组织维护或应用授权上限
@entity
type Delegation {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    employee_id: String @4 @db.index
    kind: String @5
    application: String @6 @db.index
    environment: String @7
    role_ids: [String] @8 @db.json
    start_time: Timestamp @9
    end_time: Timestamp @10
    disabled: Bool @11
    department_id: String @12
    include_descendants: Bool @13
}

/// 应用负责维护的业务属性定义
@entity
type AttributeDefinition {
    id: String @1
    domain: String @2 @db.index
    application: String @3 @db.index
    environment: String @4
    object_type: String @5
    field_key: String @6
    value_type: String @7
    multi: Bool @8
    allowed_values: [String] @9 @db.json
    authority: String @10
    revision: Int64 @11
    missing: String @12
}

/// 可见的目录和应用范围
type DirectorySnapshot {
    domains: [IdentityDomain] @1
    units: [OrgUnit] @2
    employees: [Employee] @3
    positions: [Position] @4
    assignments: [Assignment] @5
    applications: [Application] @6
    admissions: [Admission] @7
    delegations: [Delegation] @8
    attributes: [AttributeDefinition] @9
}

/// 选择本人有效员工和应用环境
type ApplicationEntry {
    employee_id: String @1
    application: String @2
    environment: String @3
}

/// 按组织或员工预览有效准入和角色
type DirectoryScope {
    domain: String @1
    company_id: String @2
    department_id: String @3
    employee_id: String @4
    application: String @5
    environment: String @6
}

/// 当前范围内受影响的员工、应用和角色
type ScopePreview {
    employee_ids: [String] @1
    applications: [String] @2
    role_ids: [String] @3
    assignment_ids: [String] @4
    connection_ids: [String] @5
    work_item_ids: [String] @6
}

/// 终止指定员工在公司的任职
type CompanyExit {
    employee_id: String @1
}

/// 待激活用户和可选员工档案
type ImportRow {
    user: User @1
    company_id: String @2
    external_code: String @3
}

/// 一个事务内处理同域的一批账号
type ImportBatch {
    domain: String @1
    rows: [ImportRow] @2
}

/// 行号从一开始，指出冲突类型
type ImportConflict {
    row: Int32 @1
    field: String @2
    reason: String @3
}

/// 预检或提交结果，不返回凭据
type ImportReport {
    conflicts: [ImportConflict] @1
    count: Int32 @2
    batch_id: String @3
}
