/// 为指定流程发送或重发验证码，送达地址由服务端确定。
type VerificationCodeInput {
    flow_id: String @1 @http.sensitive
    channel: String @2
    destination: String @3 @http.sensitive
}

/// 本人追加验证后开始核对联系方式或变更验证器。
type SecurityFactorInput {
    factor: String @1
    proof: String @2 @http.sensitive
    destination: String @3 @http.sensitive
}

/// 本人重新生成恢复码。
type RecoveryCodesInput {
    proof: String @1 @http.sensitive
}

/// 仅本次返回。人工核验返回独立的短时凭证。
type RecoveryCodes {
    codes: [String] @1 @http.sensitive
    expire_time: Timestamp @2
}

/// 经授权的人工核验，关联核验工单。
type RecoveryApproval {
    user_id: String @1
    case_id: String @2
    proof: String @3 @http.sensitive
}
