/// 可授权资源目录；ID 必须与业务服务映射的规范资源标识一致。
@entity
type Resource {
    id: String @1
    name: String @2
    domain: String @3 @db.index
    kind: String @4 //< system、database、table、query、page、form
    application: String @5 @db.index
    actions: [String] @6 @db.json
    description: String @7
    environment: String @8

    create_time: Timestamp @1000
    update_time: Timestamp @1001
}
