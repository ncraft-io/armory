/// 在指定域和资源范围内将主体绑定到角色。
@entity
type Binding {
    id: String @1
    domain: String @2 @db.index
    subject_id: String @3 @db.index
    subject_type: String @4 //< user 或 group
    role_id: String @5 @db.index
    resource: String @6 //< 精确资源 ID 或 *；仍受策略和域限制
    company_id: String @7
    employee_id: String @8
    application: String @9
    environment: String @10
    assignment_id: String @11
    start_time: Timestamp @12
    end_time: Timestamp @13
    source: String @14
    delegation_id: String @15
    role_ceiling: [String] @16 @db.json

    proof: String @17 @http.sensitive @db.ignore //< 可选的提权操作证明，输入专用

    create_time: Timestamp @1000
    update_time: Timestamp @1001
    include_descendants: Bool @18
    reason: String @19
}
