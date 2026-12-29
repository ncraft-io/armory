# Armory IAM 第 0 阶段迁移与验收

2026-12-29 · [开发计划](Armory_身份与访问管理分阶段开发计划.md) · [原授权清单](Armory_IAM_现有接口授权清单.md) · [服务运维与授权示例](../../service-go/docs/auth-p0-p1.md)

第 0 阶段交付本地候选版本。账号登录、会话、角色和资源授权由 Armory 执行，Mojo 保证认证材料使用唯一请求体，NCraft 提供跨传输凭据验证和安全错误。**旧客户端须迁移后才能切流。** 未连接生产库，未发布依赖，也未开放员工流量。

## 1　版本和停用范围

| 对照 | 接口范围 | 切换要求 |
|---|---|---|
| 存量基础版 | Armory `d5485b2` 提交中的 Authing 有 10 个 RPC。各环境实际上线的构建、网关和共享身份须单独盘点 | 备份账号、旧凭据格式、授权和客户端清单，隔离旧实例 |
| 开发前 P0/P1 工作区 | Authing 39/47、Unitable 32/33、File 3/4，共 74 个 RPC、84 个 HTTP 绑定 | 旧 OpenAPI 在带域用户路径上还多写了 GET 和 DELETE 两项，服务没有注册，未计入 84 |
| 第 0 阶段候选 | Authing 39/44、Unitable 32/33、File 3/4，共 74 个 RPC、81 个 HTTP 绑定 | 3 个原 RPC 和 6 个 URL 退役，新增 3 个同用途 RPC 和 3 个 URL。其余入口由脚本逐个比对 |

下表 HTTP 路径共用 `/armory/auth/v1` 前缀。RPC 全名为 `/armory.auth.v1.Authing/<方法名>`。旧 HTTP 路径返回 404 或 405，旧 RPC 返回 `Unimplemented`。没有旧协议回退、重定向或查询串转换。

| 退役 RPC | 退役 HTTP 方法和两个路径 | 新 RPC 和 HTTP | JSON 正文字段 |
|---|---|---|---|
| `login` | POST `/users:login`、`/domains/{domain}/users:login` | `sign_in` · POST `/sessions` | `domain`、`user`、`type`、`password`、`otp`。保留 `captcha` 输入，当前未启用验证码校验 |
| `active_user` | POST `/users/{id}:active`、`/domains/{domain}/users/{id}:active` | `activate_account` · POST `/activations` | `domain`、`userId`、`resetPassword`、`passcode` |
| `update_password` | PUT `/users/{id}/passwords`、`/domains/{domain}/users/{id}/passwords` | `change_password` · POST `/password_changes` | `domain`、`userId`、`oldPassword`、`newPassword` |

HTTP 直接发送 [输入对象](../../mojo/armory/auth/credentials.mojo)，无需外层 `input`。gRPC 和 Go 客户端把对象放入请求的 `input` 字段。使用 `userId` 可避免 Mojo 按 `id` 推断持久化实体。生成的客户端、服务端及 [OpenAPI](../../openapi/armory/auth/v1/authing.yaml) 使用同一份绑定。

- 登录时不附带会话。`type` 留空时按 ID、用户名匹配，有歧义则拒绝，也可显式传 `id` 或 `name`。联系方式继续保留域内唯一约束。当前没有所有权验证记录，所有邮箱、手机号别名均暂停登录。
- 激活仅接受匹配本人和域的激活会话。其余受保护操作使用访问会话。HTTP 只读单个 `Authorization: Bearer …`，gRPC 只读单个 `authorization` metadata。拒绝重复值、URL 令牌、认证 Cookie 和旧凭据头。调用方自填的身份、字符串 context 键不能建立已验证身份。
- 平台管理员可管理账号与授权目录。业务访问仍须通过资源登记、同域、动作、有效绑定与策略检查，显式拒绝优先。例见[订单读权限配置](../../service-go/docs/auth-p0-p1.md#最小授权示例)。公司、岗位、授权委派上限和禁止自批提权的完整规则属于 1A。

## 2　迁移顺序

1. 冻结旧写入，记录真实版本及受影响调用方，备份身份库和授权目录。先在数据库副本上核对同域重复别名、管理员、旧共享账号和旧密码格式。未知映射保留待核，禁止按姓名合并或自动授予通配权限。
2. 按[离线工具说明](../../service-go/docs/auth-p0-p1.md#部署与迁移)执行 `migrate`。已有旧凭据时执行 `migrate-passwords`，未知格式引发整批回滚。对无法转换的账号单独执行 `reset-password`，再重跑转换。仅全新安装执行一次 `bootstrap-admin`。凭据由权限受限的文件提供。
3. 确认 `auth_audit_events` 和 `auth_audit_pending` 已存在，关闭自动迁移的实例也要检查。离线重置会删除 OTP、临时登录失败计数和会话，并要求重新激活。独立的 `disabled` 和 `locked` 标志保持原值。
4. 在隔离入口启动目标服务。逐项登记资源及动作，创建策略、角色，再把角色绑定到核准的用户或组。用普通员工、无业务授权的管理员、异域用户分别验证允许、拒绝、撤权和拒绝后无副作用。禁止用平台管理员例外恢复访问。
5. 迁移 SDK 和代理，关闭全部旧 HTTP 与 gRPC 入口。代理和接入日志也要排除查询串、正文、凭据头、Cookie。确认旧客户端调用失败、审计写入正常、监测待投递积压后再评估切流。仍需数据范围或字段约束的入口继续隔离。
6. 若验收失败，停止新流量和写入，保留审计记录，恢复匹配的数据库备份、程序和配置后在隔离环境复验。不要让旧程序直接读取转换后的密码或恢复已撤销的会话。

## 3　审计和故障行为

[事务审计](../../service-go/pkg/authing/audit.go)将事件和以同一事件 ID 为键的待投递记录一起写入。登录成功、登录失败计数、激活、密码变更、资料和状态变更、目录变更、会话撤销和离线变更均在对应事务中记录。认证或授权拒绝、`CheckAccess` 返回拒绝时也会记录。写入失败会拒绝请求，已在事务中的变更回滚。HTTP 解码失败和未注册路由在 endpoint 之前结束，不产生业务审计事件。

只记录服务端请求号、事件号、时间、已核验的操作者及域、操作、目标 ID、结果和原因码。未知操作者留空，不记录原始凭据、请求对象、行值或驱动错误。进入 endpoint 的失败响应可用 HTTP `X-Request-Id` 或 gRPC `x-request-id` 回查。HTTP 保留现有 envelope 配置。401、403、409、429、503 分别对应 `Unauthenticated`、`PermissionDenied`、`AlreadyExists`、`ResourceExhausted`、`Unavailable`。

当前交付到待投递表。外部消费者须按 `event_id` 幂等，确认下游持久化后再移除待投递项，保留原事件。本阶段没有启动外部投递、清理或跨实例配额任务。

## 4　可复现构建

工作区根目录采用 `Products/Mojo/mojo`、`Products/NCraft/ncraft` 和 `Products/NCraft/armory` 的相对布局。下列命令从 Armory 根目录运行。

```sh
python3 scripts/check-iam-phase0.py
python3 scripts/verify-iam-phase0.py
(cd ../../Mojo/mojo/go && go test -mod=readonly -count=1 ./pkg/compiler/openapi/generator/... ./pkg/compiler/ncraft/... ./pkg/compiler/cmd/commander ./pkg/mojo/http)
(cd ../ncraft/go && go test -race -mod=readonly -count=1 ./pkg/gokit/credential ./pkg/gokit/middleware ./pkg/gokit/transport/http ./pkg/ncraft/auth/jwt)
```

[入口检查](../../scripts/check-iam-phase0.py)读取原清单，核对 IDL、Protobuf、gRPC、HTTP 注册、客户端路径和 OpenAPI。持有迁移前工作区快照时可用 `--baseline --root <目录>` 复核 84 个绑定。[隔离验证](../../scripts/verify-iam-phase0.py)包含 Git 已跟踪及未忽略的新文件，关闭外部 go.work，在临时副本运行三个模块测试、再生成、比对、全量构建和服务端复测。可用 `--mojo` 和 `--ncraft` 指定源码目录。提交交付时应连同新文件一起纳入版本管理。

| 项目 | 本次记录 |
|---|---|
| 工具链 | darwin/arm64，Go 1.27.1，模块声明 Go 1.26.0，protoc 33.4，protoc-gen-go 1.32.0，protoc-gen-go-grpc 1.3.0 |
| 迁移前 CLI | 本机 `c7e1f59`，有本地改动。SHA-256 `7bcfe3d94888bc6cdd727f1ced769e01b0a1e7767991a526803b09791c3483a1` |
| 候选 CLI | Mojo `31ca14a` 加本次 M1 修改，`go build -mod=readonly -trimpath -o <临时路径> ./cmd/mojo`。SHA-256 `817b833826c5cb3bdfe6b9cbb128f88e2b94252226cd70958885058da83f56f0`。提交或工具链改变后重记 |
| 生成目标 | `mojo build -t api,go,service,client .`。HTTP 唯一正文、`@http.sensitive` 的嵌套传播、冲突编译错误、别名独立建模及安全解码均由 Mojo 生成 |
| Armory 模块 | 开发前 `go`、`service-go` 用 Mojo `c72bd9775f54`，`client-go` 用 `2ce9444c5839`。联调后 `go` 不变，`service-go` 引用本地 `../client-go` 跑双端测试，Go 选择 `2ce9444c5839`。服务端和客户端均使用 `../go` |
| NCraft | 原锁定 `8a4e4654d8e7`。`go` 和 `client-go` 继续使用该版本。`service-go` 用相对 replace 指向 `../../ncraft/go`，需要 `b791fa5` 加本次 N1、N3 修改。NCraft 自身使用 Mojo `c72bd9775f54`。发布后再换成正式版本并重测 |

迁移前用旧 CLI 再生成，已知差异为 Unitable 文档字段表位置。候选 CLI 另有 11 个通用模型的更新方法空值检查和注释变化。验证脚本单列现有模型与该文档的差异，对新建、删除或其他生成差异报错。此次未把这些无关变化同步到 Armory。

## 5　验收依据与后续边界

| 验收项 | 可执行依据 |
|---|---|
| 同一套 SDK 调用真实 HTTP 和 gRPC 测试服务，员工和管理员分别登录、读取本人、管理账号、激活、改密、撤销 | [双端契约](../../service-go/pkg/authing-service/handlers/contract_test.go)、[客户端正文](../../client-go/pkg/authing-client/contract_test.go) |
| 旧路由及旧方法停用，重复来源、伪造身份、错误 JSON 和损坏 gzip 被拒，响应与日志不带输入 | [HTTP](../../service-go/pkg/authing-service/handlers/contract_test.go)、[gRPC](../../service-go/pkg/authing-service/handlers/grpc_test.go) |
| 无授权管理员访问失败，显式授权后可读，员工撤权后立即失效 | [Unitable 操作](../../service-go/pkg/unitable-service/handlers/authorization_test.go)、[目录授权](../../service-go/pkg/authing-service/handlers/catalog_test.go) |
| 禁用、锁定、重复迁移、异常旧密码、待投递写入故障、失败计数与会话回滚 | [离线工具](../../service-go/cmd/auth-admin/main_test.go)、[事务故障测试](../../service-go/pkg/authing-service/handlers/audit_test.go) |
| 同域两家公司、异域对照、同专业员工、兼职、两类管理员、两条 Agent 连接与五个版次 | [固定样本](../../service-go/internal/testauth/testdata/iam0.json)、[样本测试](../../service-go/internal/testauth/isolation_test.go) |

**供 1A 评审的 v0 样例**　方法键使用完整 RPC 路径。`/armory.unitable.v1.Unitable/list_row` 校验 `table:crm.orders / row.read`，指定预定义查询时还须校验 `query:crm.visible_orders / run`。`/armory.file.v1.File/get_file` 的 GET、HEAD 和 gRPC 均校验 `system:files / read`，Range 沿用 GET。两者只接受访问会话。

`identity.v0` 取服务端已验证的用户、域、会话用途及版本。`decision.v0` 对应现有 `AccessDecision` 的资源、动作、允许标志、原因及策略 ID。`capability.v0` 仅表达动作校验。这些版本名用于评审，当前未增加线上协议字段。样本中张工本人可查甲、乙、丁，Agent 可查甲、丁。该结果是后续测试的预期值。组织任职、连接、行列限制和模型用途尚未在运行时执行。

上线前仍需确认实际客户端和工具清单、前端责任方、检索预过滤能力、试点时间以及目标数据库演练。本轮迁移和权限测试使用临时 SQLite。
