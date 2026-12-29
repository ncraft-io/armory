# Armory IAM 第 2A 与 2B 阶段迁移与验收

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md) · [1B 基线](Armory_IAM_第1B阶段迁移与验收.md) · [个人凭据](../../mojo/armory/auth/agent.mojo) · [数据策略](../../mojo/armory/auth/data_policy.mojo) · [接口](../../mojo/armory/auth/v1/authing.mojo) · [配置](../../service-go/configs/authing.yaml)

## 验收边界

| 入口 | 本期开放 | 仍然关闭 |
|---|---|---|
| 控制台 `/armory/iam/` | 「我的 MCP」「MCP 授权」「数据策略」和角色绑定追加验证 | 管理员代领个人令牌、通过试算读取业务原文 |
| 个人访问令牌（PAT） | 指定应用、环境、受众和服务上的隔离只读试连 | 登录、换会话、签发、签署、读取 Unitable 与真实资料 |
| Unitable 员工会话 | SQLite 试点表按 ID、批量和列表读取，按行投影、脱敏、筛选、排序与计数 | 受控表写入、结构变更、统计、关联、导出及同库不透明 SQL 执行和校验 |
| 模拟委托 | 用当前员工的权限叠加模型用途限制，验证 SQL、召回前筛选和缓存复核 | ArcKnowledge 生产索引、真实 MCP 工具、引用及附件交付，留给 2C |

## 部署顺序

1. 在隔离副本备份认证库、业务表、配置、现行版本和待投递事件。先完成 1B 的账号、任职、应用、准入和旧条件转换。用本次 Mojo 生成客户端及服务，和本次 NCraft 一起构建。所有宿主共享认证库与认证配置。升级前停掉旧服务的访问入口，旧实例无法识别新受控标记。
2. 在 `service-go` 运行迁移，`CONFIG` 指向副本的配置。复核 `auth_step_up`、`auth_agent_memberships`、`auth_agent_tokens`、`auth_data_policies`、`auth_data_releases`、`auth_application_qualifications` 及通知表。启动会检查所需表与关键列。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command migrate
go run ./cmd/auth-admin --config "$CONFIG" --command check-conditions
```

3. `authing.stepUpGrants` 和 `authing.stepUpExports` 默认关闭。需要保护角色分配、原有整表导出时显式开启，并先升级调用端。受控表始终禁止导出。开通或变更 MCP 资格、签发、换发和发布策略固定需要追加验证。`factors` 中的 `sensitive` 控制验证强度。配置指纹变化后旧会话和未完成流程失效，安排重新登录。
4. 授予独立动作权限，导入受信资格，再保存草稿。**首次保存会立即将该表标为受控，首次发布前拒绝读取。** 请先确认同库预定义 SQL 的影响，建议试点使用独立数据库。已有 `wholeResourceActions` 配置不能绕过该标记。
5. 回退时隔离试点表和凭据入口，停止写入，保全审计、撤销记录及待投递事件。按同一时点恢复配置、服务和库，核对后续撤销与离岗记录。禁止仅回退二进制后让旧版整表接口访问受控数据。

## 2A 个人凭据

1. 在同一身份域为目标部署登记 `system:mcp.<应用编号>`，类型为 `system`，动作 `probe`。通过动作策略、角色和绑定给员工授予该动作。确认员工有有效任职和应用准入。
2. 管理员在「MCP 授权」选择员工和应用，预览连接后开通。开通只赋予本人创建连接的资格。员工在「我的 MCP」分别为两个 Agent 创建连接。模板使用占位符 `${ARMORY_PAT}`，真实令牌只在初次领取时显示，服务端保存校验摘要。不要把明文写进 URL、配置仓库或日志。
3. 签发请求号为 16 至 96 位字母、数字、下划线或短横线。同一人重复提交相同请求号和参数只返回原代次状态及 `replayed`。参数冲突拒绝。若响应遗失，核对列表并撤销原连接后重新创建。有效期不得超过授权上限，最多 30 天。普通轮换只允许上一代重叠，至多 86400 秒，默认立即失效。
4. 试连调用 `POST /armory/auth/v1/agents:probe`，使用 Bearer PAT，按模板提交部署、受众、服务、`purpose=mcp_read` 与 `tool=probe`。成功返回 `200 / no_data`。分别核对无效凭据 401、权限不足 403、修订或请求冲突 409、缺少操作证明 428、授权服务不可用 503。503 不能当作空结果。
5. 单撤废止一条连接的所有代次，其他连接应仍可试连。退出浏览器保留 PAT。「全面撤销」同时撤销交互会话和 PAT。更新或收回资格、应用停用、离岗和账号停用后，恢复资格不会复活旧代次。
6. 定时调用下面的命令，给七日内到期的最新有效代次创建幂等的 `agent_expiry` 通知。控制台直接展示即将到期状态。实际投递需要部署调度和 `auth_notices` 的 `inbox` 消费者。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command notify-agent-expiry
```

### 追加验证

同一会话调用 `begin_step_up`、`verify_step_up` 后提交一次性 `proof`。校验密码及策略要求的 TOTP。证明最迟在验证后两分钟、原挑战到期或会话到期三者中最早的时刻失效。业务事务重核权限并消费证明。过期、跨对象或已消费的证明需要重新申请。

| 操作 | 目标 `target` |
|---|---|
| `issue_agent` | `requestId`，同时传 `employeeId` |
| `rotate_agent` | `connectionId`，同时传 `employeeId` |
| `set_agent_access` | 目标员工编号 |
| `grant_role` | `roleId@subjectType@subjectId@companyId@resource` |
| `publish_policy` | `policyId@revision`，使用当前草稿修订号 |
| `export_rows` | 完整表资源编号，证明通过 `X-Armory-Step-Up` 请求头或同名 gRPC 元数据提交 |

## 2B 受控查询

[可导入草稿](../../service-go/pkg/unitable-service/handlers/testdata/standards-policy.json)、[检索适配器共用样例](../../service-go/pkg/unitable-service/handlers/testdata/standards-cases.json)和[跨服务测试](../../service-go/pkg/unitable-service/handlers/data_scope_e2e_test.go)共用以下样例。接入其他环境时替换域、应用、资源、策略和项目编号。

1. 在域 `d` 为 `docs` 部署登记 `armory.unitable.v1.Unitable`，环境 `prod`。给公司 A 员工 `employee` 配置有效任职及准入。登记表资源 `table:test.scope_e2e`，通过角色绑定授予动作策略 `lookup`。它须明确允许该表的 `row.read`。仅有管理员身份或通配动作不足以命中字段规则。
2. 准备 SQLite 实表，支持 JSON 函数、物化 CTE、`pragma_table_list` 与 `pragma_table_xinfo`。`unitable.columns.v1` 要求 `id` 为唯一文本主键，`company_id` 和 `project_id` 为非空文本，`applicable_disciplines` 为存放非空字符串数组的文本列（Unitable `string`、`format=json`、`repeated=false`），`model_allowed` 为布尔列。样例还使用 `department_id`、`title`、`phone`。新列默认不返回。扩展列需登记同域、同部署和同表的属性，`authority=unitable`、`missing=deny`，类型、多值性、键和修订号都须一致。发布校验登记信息，读取时核验实际列、主键和别名，返回前再次核对表定义与授权版本。
3. 应用维护专业和项目资格。由受信同步程序在事务内调用 `SyncQualification`，或将下列数组写入受控文件并离线导入。替换有效期和修订号。每批最多 1000 条、4 MiB，任一条无效则整批回滚。修订号单调增加，显式空数组或过期的新版本可撤销资格。未包含的员工不受该批影响。客户端无法在请求中指定自己的资格。

```json
[
  {
    "domain": "d", "employeeId": "employee", "companyId": "A",
    "application": "docs", "environment": "prod", "revision": 1,
    "expiresAt": "2030-01-01T00:00:00Z",
    "disciplines": ["structure"], "projectIds": ["P"]
  }
]
```

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command sync-qualifications --qualification-file "$SNAPSHOT"
```

4. 在「数据策略」导入样例，校验、保存并重新读取。草稿支持同型比较、`and/or/not`、`contains` 与 `intersects`。常量使用带类型的字符串数组，集合排序去重。旧 `in`、`not_in`、`subset_of` 禁止在线使用。公司一致、项目包含、专业相交始终生效。模拟委托额外要求 `model_allowed=true`。缺少必要事实不能经否定放行。试算传入假设行，只返回可见与脱敏字段名及判定信息。
5. 按当前 `revision` 发布。每次保存、发布或停用都推进修订号。仅发布和停用推进 `version`，历史版本单独留存。修改草稿不会改动已生效版本，冲突时重新读取。停用后表仍受控，恢复需重新发布。回退策略时将已核实的历史内容作为新草稿重新发布。
6. 按行计算读取、隐藏、脱敏、筛选和排序权限。隐藏优先，脱敏只输出 `***`。筛选只接受最多 16 个以 `&&` 连接的单值比较。筛选和排序都要求在原可见行集合上有相应权限及明文读取权。按 ID 和批量读取要求可读主键。`CheckAccess` 对受控表返回 `data_scope_required`，旧布尔接口无法代替行级执行。

## 复验

| 用例 | 预期 |
|---|---|
| 结构专业、公司 A、项目 P 的员工 | 甲、乙、丁，共 3 条。乙属其他部门，隐藏手机号 |
| 同一员工模拟委托 | 甲、丁，共 2 条。乙未授权模型使用 |
| 跨公司、跨项目、不匹配专业或明确拒绝 | 对应行均不可见，按丙筛选为 0 条，按手机号筛选被拒 |
| 每页两条 | 两页总数均为 3，第二页仅丁，普通 HTTP、Envelope 与 gRPC 一致 |
| 资格修订、草稿变更、停用 | 旧资格摘要不能复用，未发布编辑不影响在线查询，停用后拒绝 |
| 旧客户端、错误映射、未经登记的列或能力 | 无法转为整表查询，未知字段不返回 |

从 Armory 仓库根目录运行下列命令。验证脚本在临时副本中构建 Mojo，检查 117 个 RPC 与 124 个 HTTP 绑定，测试并重建三个 Go 模块，核对重新生成的清单。原有 11 个模型模板和 Unitable 文档顺序差异单列复核。另在 NCraft 的 `go` 目录运行 `go test -race ./pkg/gokit/credential ./pkg/gokit/scope`。

```sh
python3 scripts/check-iam-phase0.py
python3 scripts/verify-iam-phase0.py
cd service-go
go test -race -mod=readonly -count=1 ./cmd/auth-admin ./pkg/authing ./pkg/authing-service/handlers ./pkg/unitable-service/handlers ./pkg/file-service/handlers
```

Mojo 将字段编号、嵌套路径、JSON 别名、类型、多值性、敏感标记和方法执行要求写入[私有字段清单](../../service-go/iam/fields)。未显式登记的静态字段默认关闭。当前试点通过动态列映射接入。使用 `iam-diff` 比较上个版本和候选版本，并检查静态字段引用。NCraft 的 `Plan.Candidates` 仅把许可后的投影交给下游，`Plan.Recheck` 要求最新决定和当前权威记录。无法在召回前应用完整条件的索引保持关闭。
