
type User {
    id: String @1
    name: String @2
    description: String @3
    domain: String @4

    password: String @5 @http.sensitive //< 创建时提交密码材料，服务端存储 Argon2id；响应不返回
    salt: String @6 @http.sensitive //< 密码盐
    password_algorithm: String @7 //< 服务端管理，argon2id

    phone_number: String @10
    email_address: String @11

    nick_name: String @13

    email_verified: Bool @14
    phone_verified: Bool @15

    active: Bool @20 //< 是否激活
    otp_secret: String @21 @http.sensitive

    disabled: Bool @22 //< 管理员禁用账号
    locked: Bool @23 //< 管理员锁定账号

    is_admin: Bool @25 //< 平台管理员，仅离线初始化设置
    session_version: Int64 @26 //< 服务端会话版本，响应不返回

    login_time: Timestamp @30 //< 用户最近的登录时间

    create_time: Timestamp @1000
    update_time: Timestamp @1001
    delete_time: db.DeleteTime @1002 //< 是否删除
}
