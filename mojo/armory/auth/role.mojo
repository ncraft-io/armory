
type Role {
    id: String @1
    name: String @2
    description: String @3

    domain: String @4


    policies: [Policy] @10 @db.ignore //< 保留协议字段；授权使用 policy_ids
    policy_ids: [String] @11 @db.json

    create_time: Timestamp @1000
    update_time: Timestamp @1001
}