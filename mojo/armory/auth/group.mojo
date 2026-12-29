/// 同一域内的用户组。
@entity
type Group {
    id: String @1
    name: String @2
    domain: String @3 @db.index
    user_ids: [String] @4 @db.json
    description: String @5
    create_time: Timestamp @1000
    update_time: Timestamp @1001
}
