/// 当前用户对资源操作的判定结果；不包含行级或字段级授权。
type AccessDecision {
    allowed: Bool @1
    resource: String @2
    action: String @3
    reason: String @4
    policy_ids: [String] @5
}
