# Armory IAM P0 发布、投递和回退演练

[3A 与 3B 迁移手册](Armory_IAM_第3A与3B阶段迁移与验收.md) · [交接规则](Armory_IAM_第3A阶段组织与策略治理.md) · [投递代码](../../service-go/pkg/dispatch) · [演练入口](../../scripts/verify-iam-p0.py)

后续依赖、数据库、工作台和告警配置见 [P1 接入与隔离验收](Armory_IAM_P1接入与隔离验收.md)。

## 版本和发布顺序

| 依赖 | Go 子模块的固定版本 |
|---|---|
| Mojo 编译和运行依赖 | `v0.1.1-0.20261229090811-d4a335912171`，供 NCraft 使用 |
| NCraft | `v0.0.0-20261229091056-fdad5885915d` |
| Mojo 和项目模板 | `v0.1.1-0.20261229091939-b9c6dea1ba53`，供 Armory 使用 |
| Armory 协议 | `v0.0.0-20261229113908-9bc42b6950df` |
| Armory 客户端 | `v0.0.0-20261229114052-08dc2b63ae3d` |

Mojo 的两个伪版本都以子模块标签 `go/v0.1.0` 为基准。保留该标签及标出的祖先提交。生产构建应关闭本地工作区，保留各模块的 `go.sum`。本次增加 2 个只允许个人会话访问的接口，合计 140 个 RPC、149 条 HTTP 路由。客户端须与新接口同步发布。原有应用接口保持兼容。

从 Armory 根目录复验。脚本只使用临时库和本机测试接收端，无需生产密钥或外部地址。

```sh
GOWORK=off python3 scripts/check-iam-phase0.py
GOWORK=off python3 scripts/verify-iam-phase0.py
GOWORK=off python3 scripts/verify-iam-p0.py --race
```

## 配置与调度

从 `service-go` 构建 `go build -mod=readonly -o auth-admin ./cmd/auth-admin`。冻结写入，保存数据库一致性副本，清点原有待投递记录及各业务接收方。先在副本执行 `migrate`、`check-conditions`，再运行上面的独立合成演练。有歧义的登录别名、无法等价转换的条件、未升级的数据执行端均应阻止切换。主库迁移和真实外发另行安排。

```sh
./auth-admin --config db.json --command migrate
./auth-admin --config db.json --command check-conditions
./auth-admin --config db.json --command delivery-status
```

投递路由单独存放在运维配置中。示例使用保留域名，实际接入须替换为经授权的 HTTPS 接收端。令牌从指定环境变量读取，按接收端分别配置。不得把凭据写入 URL、路由文件或命令行。审计接收端和通知中继必须获准处理整个实例的数据。应用路由严格匹配身份域、公司、应用和部署环境，无通配和默认转发。

```json
{
  "routes": [
    {"channel":"audit","url":"https://archive.example.invalid/v1/audit","tokenEnv":"IAM_AUDIT_KEY"},
    {"channel":"operator","url":"https://notify.example.invalid/v1/operator","tokenEnv":"IAM_OPERATOR_KEY"},
    {"channel":"email","url":"https://notify.example.invalid/v1/email","tokenEnv":"IAM_EMAIL_KEY"},
    {"channel":"phone","url":"https://notify.example.invalid/v1/phone","tokenEnv":"IAM_PHONE_KEY"},
    {"channel":"application","domain":"d1","companyId":"A","application":"desk","environment":"prod",
     "url":"https://desk.example.invalid/v1/handoff","tokenEnv":"IAM_DESK_A_KEY"}
  ]
}
```

接收端完成验收后，通过现有调度系统定期运行。建议每日检查一次即将到期的个人凭据，每分钟投递一批。`--limit` 按队列限制本轮领取数，范围 1 至 1000。命令执行一轮后退出。监控命令退出码和 `delivery-status`，对持续积压、停止重试、长时间未完成的离岗汇总报警。

```sh
./auth-admin --config db.json --command notify-agent-expiry
./auth-admin --config db.json --command deliver --routes routes.json --limit 100
./auth-admin --config db.json --command delivery-status
./auth-admin --config db.json --command retry-delivery --queue departure --delivery-id "$NOTICE_ID"
```

- 领取使用 60 秒租约。过期后可重新领取，旧进程不能覆盖新进程的结果。HTTP 超时 5 秒，拒绝重定向。投递失败按 5、10、20、40、80、160、320 秒退避，第 8 次失败停止自动重试。每次运行仅处理已到期记录，实际重试间隔还受调度周期影响。
- `Pending` 含未确认记录，`Ready` 为可领取数，`Stopped` 为已停止自动重试数。每队列最多展示 50 个失败样本，`DispatchDue` 是 Unix 秒，-1 表示停止。`no_route`、`missing_token` 先核对配置，`unconfirmed` 先核对持久化回执，`source_unavailable` 先查原事件或交接清单。不要手工删除积压记录。
- 修复后仅可对 `audit`、`notice`、`departure` 指定失败且未被领取的 ID 重新排队。操作留下审计。离岗汇总 `company_exit` 不单独重发，待各部署确认后自动完成。旧库只有汇总而无部署明细时保留待核对状态，不自动推断历史准入。

## 确认协议和业务边界

接收方可复用 [Receiver](../../service-go/pkg/dispatch/receiver.go)。在接收端数据库迁移 `dispatch.Commit`，为每条路由提供独立的令牌和事务回调，将返回的 HTTP Handler 挂到指定的 HTTPS 入口。回调和去重记录必须使用同一个 `tx`。应用如需再发消息，应在该事务写入自己的待发记录。外部供应商最终送达情况由对应中继跟踪。

1. Armory 发送 JSON POST，附带 `Authorization: Bearer …`、`Idempotency-Key: <channel>/<id>`。事件 ID 在重试时不变。接收方核验路由、令牌、消息编号和内容。相同键、相同内容直接返回已保存的结果，同键不同内容拒绝。
2. 业务事务成功提交后才返回 2xx 及不超过 1024 字节的 `{"key":"application/事件编号","committed":true}`。空响应、错误编号、仅受理未提交都保留待投递状态。发送方崩溃或响应丢失时可能重复发送。
3. 审计投递只发送身份域和既有审计字段。确认后仅删除 `auth_audit_pending` 中的引用。源事件仍受保留期、公司边界、清理权限和追加验证约束。归档接收端必须先持久化完整审计事件。
4. 邮件、电话及运维通知只发送通知类别和目标信息。个人安全通知在原事务内直接写入站内收件箱，旧积压由投递命令补齐。控制台「安全通知」或 `GET /armory/auth/v1/me/notices` 按最早优先读取最多 50 条未读记录，`POST /armory/auth/v1/me/notices:read` 接收 `{"id":"通知编号"}`。重复确认无副作用。应用会话和 PAT 无权读取。
5. 离岗或调任只释放未提交工作。`released` 只包含 `workId` 和释放后的 `revision`。应用在自己的事务内核对员工、部署及原修订号，按本地授权规则重派或放回待领池。旧交接若只有数量，`reconcile=true` 要求按业务历史核实后再确认。不得按当前负责人倒推旧任务。Armory 工作台由合资格接手人用自己的会话和新修订号领取并署名。原有签名、结论及后续领取不被重放覆盖。

## T23 和恢复边界

| 演练 | 必须满足的结果 |
|---|---|
| 合成旧库 | 基于 `ee4d9f5` 的账号字段和 `05d924e` 的旧队列，复制 SQLite 后执行离线工具。源文件摘要不变，副本完整性检查通过。重复迁移不重复提升密码代次 |
| 切换前阻断 | 同域登录别名冲突时启动失败且身份索引无半成品。旧条件不等价时整批回滚，受控表的旧读写及导出入口保持拒绝 |
| 审计和通知 | 丢失确认后重试只有一份归档，多进程竞争不会重复交付。未确认事件跳过清理，停止重试的记录可以按 ID 恢复 |
| 交接 | 重派失败同步回滚回执。接手人按新修订号领取，原员工不可再领，提交使用接手人身份 |
| 回退 | 冻结新写入、签发、队列领取、清理和导出，隔离不识别新限制的实例。以新版本重发历史策略，保持离岗、撤销、签名、新审计、已确认及未确认记录。复核拒绝路径后才恢复流量 |

本次演练覆盖合成数据和本地 HTTPS 模拟接收端。生产上线前仍需用获授权的脱敏存量副本核对真实身份映射和旧配置，在业务应用验证持久化、重派、收件与回执。不得通过恢复旧库来恢复权限。
