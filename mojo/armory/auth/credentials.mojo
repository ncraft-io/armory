/// 登录材料。兼容入口与分步认证使用相同的验证策略。
type SignInInput {
    user: String @1
    captcha: String @4 @http.sensitive
    password: String @5 @http.sensitive
    otp: String @6 @http.sensitive
    type: String @7
    domain: String @8
}

/// 使用本人激活会话设置初始密码及验证码。
type ActivateAccountInput {
    domain: String @1
    user_id: String @2
    reset_password: String @3 @http.sensitive
    passcode: String @4 @http.sensitive
}

/// 本人改密需要旧密码，管理员重置受账号管理规则约束。
type ChangePasswordInput {
    domain: String @1
    user_id: String @2
    old_password: String @3 @http.sensitive
    new_password: String @4 @http.sensitive
}
