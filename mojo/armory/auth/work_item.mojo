/// 员工工作台的独立工作项，提交后保存原始署名。
@entity
type WorkItem {
    id: String @1
    domain: String @2 @db.index
    company_id: String @3 @db.index
    application: String @4 @db.index
    environment: String @5
    title: String @6
    state: String @7
    revision: Int64 @8
    employee_id: String @9
    user_id: String @10
    signature: String @11
    conclusion: String @12
    submit_time: Timestamp @13
}

/// 发放、领取、交回和提交时核对工作项版本。
type WorkItemInput {
    item_id: String @1
    revision: Int64 @2
    title: String @3
    conclusion: String @4 @http.sensitive
}
