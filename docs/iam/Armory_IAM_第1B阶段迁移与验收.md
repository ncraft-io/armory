# Armory IAM 第 1B 阶段迁移与验收

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md) · [1A 目录接入](Armory_IAM_第1A阶段迁移与验收.md) · [认证协议](../../mojo/armory/auth/authentication.mojo) · [全部接口](../../mojo/armory/auth/v1/authing.mojo) · [配置样例](../../service-go/configs/authing.yaml)

## 开放范围

员工在 Authing 同源页面 `/armory/iam/` 分步登录，选择公司和应用，按权限领取、交回和提交工作项。在「登录设备」查看认证方式及时间，刷新、退出指定会话或退出全部设备。页面仅在内存保留登录凭据。另一个标签页登录或退出会通知当前页面，清空原身份、目录、预览、应用凭据并取消进行中的请求。服务端撤销以会话表和账号版本为准。

当前工作项由 [Armory 工作台](../../service-go/pkg/authing-service/handlers/workbench.go) 自行存储并执行事务。其他业务系统仍需在自己的事务中重核领取人、任职、权限和版本。没有迁移外部历史结论，也没有投递真实短信或邮件。PAT、跨对象追加验证和通用数据范围按后续阶段接入。

**动作检查不能证明可以读取数据。** `CheckAccess` 只预览本人动作权限。对企业员工会话，File 读写、Unitable 的 `row.*` 和预定义查询 `run` 默认禁止执行。仅在确认该部署对应资源可以整项访问、无需按行、字段、附件归属或用途过滤后，才可在 `authing.wholeResourceActions` 逐项登记精确的 `domain`、`company`、`application`、`environment`、`resource` 和 `action`。不接受空值或通配。登记后仍须通过相同的准入和策略检查。带查询的列表需同时满足表和查询要求。仍需数据限制时保留空清单，待 2B 或 3B 对应路径验收。未登记域的旧部署保留已有无应用资源的动作授权。

## 部署和迁移

1. 先在数据库副本演练。停止旧写入并备份账号、角色、条件、历史署名、会话、审计和待投递记录。使用本次 Mojo 构建生成器，服务端与相邻的 NCraft Go 模块一起构建。Authing、File、Unitable 及统一宿主须连接同一认证库，使用相同的 JWT 和 `authing` 配置。不要混用不同认证配置的实例。
2. 在 `service-go` 目录运行下列命令，`CONFIG` 指向该副本的配置。未完成第 0 阶段的旧密码迁移或首次初始化时，先按[第 0 阶段说明](Armory_IAM_第0阶段迁移与验收.md)办理。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command migrate
go run ./cmd/auth-admin --config "$CONFIG" --command check-conditions
```

3. 审查预检输出的策略 ID。旧 `in` 转为 `contains`，`not_in` 转为 `contains` 并设置 `negated=true`。离线工具排序去重并核对命中、未命中和否定。遇到 `subset_of`、非字符串常量、未知键、空值或不支持的限制时停止，由策略维护者按原语义处理并重跑。不得移除限制来通过校验。
4. 在同一副本执行转换并复查。转换前的策略保存在 `auth_policy_backup_s07`。转换、修订号、审计和待投递记录在同一事务中更新。重复预检应无待转换项。启动时检查表、关键列及现存策略，遗留条件会阻止服务接流量。在线编辑仅接受已登记的固定字符串键和 `eq`、`ne`、`contains`，否定仅用于成员判断。缺失事实拒绝。更新策略需回传读取到的 `revision`，冲突后重新读取。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command migrate-conditions
go run ./cmd/auth-admin --config "$CONFIG" --command check-conditions
```

5. 按 1A 说明核实个人账号、员工、任职和应用。对已确认的非管理员共享账号逐一运行下列命令。该操作禁用账号、撤销会话和委派，保留历史身份，普通账号解锁与启用无法恢复其写入。不要从共享署名推断个人。对仍在办理的工作项由获授权的调度员交回并重新领取。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command retire-shared --user-id "$SHARED_ID"
```

6. 分别启动独立服务、统一宿主，按下述步骤验收后再切换生产。配置版本变更后旧流程和会话会失效，须重新登录。回退时停写，留存新增审计、业务提交与待投递记录，恢复同一时点的库、配置、二进制和客户端，在隔离环境核账后恢复流量。退役名单及已撤销会话须重新核对，避免恢复旧写入口。

## 认证和会话

[认证配置](../../service-go/pkg/authing/config.go)默认要求密码及 TOTP。`flowSeconds` 默认 300 秒，可在 30 至 900 秒之间设置。流程引用与域、账号版本、部署、员工、用途、已完成因素、策略版本、尝试次数及截止时间关联。5 次验证失败后该流程失效，账号累计 5 次失败锁定 15 分钟。验证码按账号和时间步消费，新旧入口共用消费记录。只在激活或受控恢复时展示待确认的二维码，确认并完成流程后才写入账号。

`factors` 按域、公司、应用、角色和用途叠加，允许方法取交集。`password` 表示仅密码，`password_totp` 表示密码与动态码。登录最低要求也适用于激活、恢复及个人改密。冲突配置阻止启动。确需允许部分账号仅用密码时，可参考以下例子。部署前核实所有强制 TOTP 的员工已完成绑定，平台管理员应始终使用强验证。

```yaml
authing:
  disableOTP: true
  policyVersion: "example-1"
  factors:
    - domain: staff
      purpose: activation
      allowed: [password_totp]
    - domain: staff
      purpose: recovery
      allowed: [password_totp]
    - domain: staff
      application: desk-prod
      company: A
      allowed: [password_totp]
    - domain: staff
      purpose: sensitive
      allowed: [password_totp]
  wholeResourceActions: []
```

以下路径以 `/armory/auth/v1/` 为前缀。HTTP 将输入对象直接放在 JSON 正文。使用生成的 Go 客户端时按请求类型设置 `Input`。流程引用、密码、动态码和重设材料不可放进 URL、日志或跟踪标签。

| 操作 | 接口和核对项 |
| --- | --- |
| 发起 | `POST authentication:begin` 传入 `domain`、`user`、可选的 `type` 和 `device`。针对具体应用再传 `employeeId`、`application` 和 `environment`。初始响应仅给流程引用、下一步和期限 |
| 验证 | `POST authentication:verify` 传入 `flowId`、`factor`、`secret`。先验证 `password`，再按服务端返回的 `nextFactor` 验证 `totp`。流程请求不携带 Bearer |
| 完成或取消 | `POST authentication:complete` 只接受已验证完成的 `flowId`。激活、恢复或敏感改密另传 `newPassword`。恢复及改密后须重新登录。`POST authentication:cancel` 使未完成的流程失效 |
| 兼容 | 第 0 阶段的 `POST sessions` 和 `POST activations` 复用相同流程。激活凭据只能进入激活入口，不能访问普通接口。更早已退役的 URL 继续拒绝 |
| 公司和应用 | 个人会话调用 `POST directory/applications:enter`。同一应用和环境内以应用会话调用 `POST sessions:switch_company`。两者都传目标员工、应用和环境。原认证强度不足时重新走应用登录。切换成功后旧应用会话失效 |
| 设备 | `GET me/sessions` 返回有效会话。`POST me/sessions:revoke` 传本人 `sessionId` 或 `all=true`。`POST sessions:refresh` 轮换会话，保留原认证时间、强度及作用域。公司离岗只影响该员工范围，停用账号撤销全部会话 |

已激活但未绑定验证器的账号无法通过强验证。核实身份后，由离线管理员使用 `reset-password` 和受保护的 `--password-file` 发起受控恢复。重设不会解除锁定或停用。确保恢复策略要求本人重新绑定 TOTP，避免以宽松配置替代绑定。

## 工作台复验

1. 登记应用，例如 `desk-prod`，服务为 `armory.auth.v1.Authing`，填写环境和独立受众。为同一公司两名有效员工配置准入，创建资源 `system:workbench`，类型为 `system`，指定同一域、应用和环境。当前资源 ID 与工作项 ID 均需全局唯一。
2. 在资源、策略、角色和绑定接口中分别授予调度员 `open/get/release`、员工 `get/claim/submit`。`release` 可以交回他人未提交的工作项，只授予有调度职责的人员。`get` 可以查看同公司同应用内指定编号的工作项，不适用于要求按项目或专业过滤的记录。
3. 分别使用独立浏览器上下文进入「员工工作台」。调度员发放工作项，员工甲领取。员工乙不能重复领取或替甲提交。调度员交回后乙重新领取，甲的旧页面提交返回冲突。乙提交后检查员工 ID、用户 ID、署名快照和版本。离岗后原结论及署名保持不变。
4. 工作项接口使用 `POST work_items:{action}`，其中 `action` 取 `open`、`get`、`claim`、`release` 或 `submit`。领取、交回、提交回传原 `revision`。服务端在写事务内重查会话、任职、应用、动作、领取人及状态。客户端不能指定署名。普通动作放行记录先于业务分派，工作项变更与成功审计同事务。审计中的 `allowed` 仅代表通过动作检查。按请求号关联后续成功、冲突或拒绝事件。

## 自动验证

从 Armory 根目录执行。校验脚本沿用最初文件名，同时覆盖 1A 和 1B。按 1A 清单计算，本阶段新增 12 个 Authing RPC 和 12 个 HTTP 绑定。Unitable 的 32 个方法更新了授权声明。合计 102 个 RPC、109 个 HTTP 绑定，无移除、冲突或未映射项。运行时使用生成的 `svc/iam.go`，评审使用 [JSON 清单](../../service-go/iam/)。Mojo 拒绝受管服务的未分类方法。NCraft 在共享 endpoint 处理认证和授权，独立及统一宿主在监听前检查依赖。

```sh
python3 scripts/check-iam-phase0.py
python3 scripts/verify-iam-phase0.py
(cd service-go && go test -race -mod=readonly -count=1 ./pkg/authing ./pkg/authing-service/handlers ./pkg/unitable-service/handlers ./pkg/file-service/handlers ./cmd/auth-admin)
(cd ../ncraft/go && go test -race -mod=readonly -count=1 ./pkg/gokit/credential ./pkg/gokit/middleware ./pkg/gokit/transport/http ./pkg/ncraft/auth/jwt)
(cd ../../Mojo/mojo/go && go test -mod=readonly -count=1 ./pkg/compiler/mojo/mpm ./pkg/compiler/ncraft/... ./pkg/compiler/openapi/generator/... ./pkg/compiler/cmd/commander ./cmd/iam-diff ./pkg/mojo/http)
```

[认证、会话及工作项测试](../../service-go/pkg/authing-service/handlers/steps_test.go)覆盖重复完成、验证码重用、首次绑定、恢复、跨公司撤销、旧版本冲突、共享账号退役与转换回滚。[客户端契约测试](../../service-go/pkg/authing-service/handlers/contract_test.go)通过实际 HTTP 和 gRPC 调用同一组接口。再生成脚本单列 11 个既有模型模板差异和 Unitable 文档表格顺序差异。新生成、缺失或其他内容变化会使复验失败。SQLite 认证测试使用临时库和单连接。生产数据库的并发锁、压力与升级回退还须在目标部署副本复验。
