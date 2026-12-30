# Armory IAM 第 3A 与 3B 阶段迁移与验收

[开发计划](Armory_身份与访问管理分阶段开发计划.md#delivery) · [需求规格](Armory_身份与访问管理功能需求规格.md) · [上一阶段](Armory_IAM_第2C阶段迁移与验收.md)

当前版本的模块、通知路由、交接确认和 T23 演练见 [P0 发布与投递演练](Armory_IAM_P0发布与投递演练.md)。以下提交号保留为 3A 与 3B 的历史基线。

3A 与 3B 分开验收。管理后台沿用同源 `/armory/iam/`。第二个独立应用选择记录附件服务 File。Unitable 负责通用数据执行，ArcKnowledge 继续按 2C 的只读边界复验。下表中的接入说明包含配置、接口、示例和逐项测试。

| 范围 | 交付与限制 |
|---|---|
| [组织与策略治理](Armory_IAM_第3A阶段组织与策略治理.md) | 部门与下级委派、排序、合并、同域调任、岗位绑定、按时间查历史、离岗交接、角色与策略引用、草稿对比、独立试算及回退。历史从首个快照起算，外部应用依交接记录幂等重派 |
| [认证通道与恢复](Armory_IAM_第3A阶段认证通道与恢复.md) | 短信、邮件、设备与风险规则、重发和失败上限、验证器换机、更换手机、一次性恢复码及人工核验。管理员不能直接设置他人最终口令。默认不向外发送 |
| [审计与风险处置协议](../../mojo/armory/auth/audit.mojo) | 按公司和应用授权查询、统计、分页导出、保留与清理，按账号、应用和连接限额，批量停用指定连接的全部代次 |
| [Unitable 数据执行](Armory_IAM_第3B阶段数据执行.md) | 保留 v1 读路径，按表启用 v2 的事务写入、统计、导出、已审核查询与后台修订核对。[P2](Armory_IAM_P2受控删除与跨库验收.md) 支持 SQLite 与 PostgreSQL 普通实体表的按版本删除。任意 SQL、任意关联、去重、嵌套更新与结构变更保持关闭 |
| [File 独立应用接入](Armory_IAM_第3B阶段文件应用接入.md) | 同时校验任职、项目、专业、记录版次和用途。预览件单独审核，原件另行授权。使用独立只读本地目录，每件上限 32 MiB，未开放对象存储直链或动态预览 |

## 构建依赖与联合仓库

[协议模块](../../go/go.mod)、[客户端](../../client-go/go.mod)和[服务端](../../service-go/go.mod)通过 Go 伪版本和 `go.sum` 固定依赖。发布构建不需要相邻检出的 NCraft 或 Armory 子模块路径替换。第 0 阶段文档中的本地替换仅对应当时的联调环境。

| 组成 | 对应 Git 提交 |
|---|---|
| Mojo | `d4a335912171` 提供 IAM 编译和运行依赖，`b9c6dea1ba53` 更新新项目模板。Armory 的三个模块均使用后者 |
| NCraft | `fdad5885915d`，使用前述 Mojo 运行依赖 |
| Armory 协议 | `365ec9c6e226`，客户端和服务端共用 |
| Armory 客户端 | `e6b869311466`，服务端以此执行契约测试 |

新环境需要能取得上述提交或相同校验和的模块缓存。发布时先使 Mojo 和 NCraft 提交可用，再提供 Armory 的协议、客户端与服务端提交。保留上述提交的历史，改写提交后须重新解析伪版本和校验和。联调尚未发布的代码时可单独使用 Go 工作区。`scripts/verify-iam-phase0.py` 默认关闭外部工作区，以固定版本测试，再在隔离副本中用刚生成的协议和客户端复测。`--mojo` 和 `--ncraft` 用于显式指定候选源码。

## 升级顺序

1. 导出正在使用的接口清单、组织与角色、策略版本、任职和资格、连接代次与撤销状态、未完成任务和回执。备份认证库、业务库、文件清单和配置。先在隔离副本完成以下步骤。维护期间停止旧的签发、变更、后台执行和下载入口。
2. 同步 NCraft 的 `gokit/credential`、`gokit/scope` 和 `gokit/fileaccess`，用本次 Mojo 编译器从 IDL 生成 API、服务端、客户端和 IAM 清单。Mojo 校验预览和下载能力以及 HTTP 更新掩码。对照 2C 的清单运行 `go run ./cmd/iam-diff "$PREVIOUS_IAM" "$CURRENT_IAM"`，工作目录为 Mojo 的 `go`。核对 17 个新增 RPC 以及 `preview_agent_access`、`set_agent_access` 两个准入调整。后两者在服务端重验应用、环境、公司、部门与目标员工，委派人不能为自己开通。同步核对字段、能力与敏感信息标记。
3. 在 Armory 的 `service-go` 目录运行 `go run ./cmd/auth-admin --config "$CONFIG" --command migrate`。按分项文档核对表结构，以及 `auth_audit_events` 的连接、代次、通道、策略版本、配额和时长列。旧记录缺少的上下文不从现任关系反推。首份目录快照、业务表修订号回填、发布预览件、导入资格和文件清单分别办理。
4. 统一升级身份服务、应用、统一宿主和控制台。先验证原有密码与 TOTP、个人会话、MCP 连接撤销和 v1 读策略，再逐项开通委派、通道与风险规则。每张表单独审核并发布数据策略。缺少能力、实际结构有变化或旧执行端无法解释时，保持拒绝。
5. 按公司和应用分别检查管理员、受委派员工、审计员、普通员工与双公司员工的入口和直接调用结果。记录操作人、版本、请求号、结论及未开通能力。确认消息消费方能在持久化后确认投递，再开放清理权限。

## 审计、限额与批量停用

[配置](../../service-go/configs/authing.yaml) · [执行实现](../../service-go/pkg/authing/operations.go) · [后台页面](../../service-go/pkg/authing-service/handlers/console/audit.js) · [测试](../../service-go/pkg/authing-service/handlers/operations_test.go)

`authing.operations` 的 `account`、`application`、`connection` 分别是认证域内每分钟的请求上限，0 表示该维度不限。已认证请求按所具备的维度计数，连接换代共用额度。多实例通过同一认证库共享固定时间窗。超限返回 HTTP 429 或 gRPC ResourceExhausted，同一维度的同一计数键每分钟最多产生一次站内提醒。登录失败与验证码发送使用各自限制。`retentionDays` 默认 180 天，未启用自动删除。

以下入口均以 `POST /armory/auth/v1/` 调用，使用个人会话。审计员必须有当前公司的有效委派。指定应用的委派不能省略应用筛选或查询其他应用。平台管理员也需取得独立审计授权。双公司人员无唯一公司归属的个人登录事件不进入任一公司的查询。已解析的失败登录保留目标账号和已核定的任职，未认证的人不记作操作者。跨公司调整角色绑定时，在原范围记录 `withdraw_binding`，在新范围记录 `update_binding`。

| 路径 | 条件与结果 |
|---|---|
| `audit:query_audit` | 要求 `audit_read`，必填 `companyId`。可按 `application`、`employeeId`、`actorId`、`connectionId`、`operation`、`channel`、`outcome`、`requestId` 与时间过滤。区间为左闭右开，默认近 30 天，最多 366 天。默认每页 100 条，最多 1000 条。总数、原因分组、耗时和最近时间覆盖相同条件下的所有页 |
| `audit:export_audit` | 另需 `audit_export` 和一次性追加证明。`exportData` 只包含所选页的 JSONL，不返回凭据、请求正文或资料内容。连续导出应固定起止时间并逐页重新核验 |
| `audit:purge_audit` | 要求 `audit_purge`。以 `beforeTime` 和 `preview=true` 预览，实际清理另需一次性追加证明。不能跨越保留期，跳过仍在 `auth_audit_pending` 的记录。待投递记录由消费者确认后才可清理 |
| `agents:batch_revoke_agents` | 平台管理员或 `risk` 委派。填写 `companyId`、`application`、1 至 200 个不重复的 `connectionIds` 和原因 `incident`、`rotation`、`departure` 或 `maintenance`。先用 `preview=true` 预览。任一不存在或超范围则整批拒绝。计数为尚未撤销的代次，重复执行返回 0 |

导出和正式清理先调用 `BeginStepUp`，`operation` 分别填写 `export_audit` 或 `purge_audit`，`target` 为公司编号，`application` 与本次操作一致，`employeeId` 留空。证明只消费一次。查询示例可直接作为请求体使用。

```json
{"companyId":"A","application":"docs","operation":"probe_agent","channel":"agent","limit":50,"offset":0}
```

## 联合验收

在 Armory 根目录运行。再生成测试使用隔离副本，检查 138 个 RPC 和 147 个 HTTP 绑定，构建三个 Go 模块并再次执行服务测试。脚本单列既有 9 个旧模型模板差异和 Unitable 文档的参数顺序差异。角色绑定和策略模型已纳入严格检查。

```sh
python3 scripts/verify-iam-phase0.py
python3 scripts/verify-iam-2c.py --arcknowledge "$ARCKNOWLEDGE_SRC" --race
cd service-go
go test -mod=readonly -race -count=1 ./...
ARMORY_IAM_BROWSER_TEST=1 ARMORY_BROWSER_CHANNEL=chrome go test -mod=readonly -count=1 -v -run '^TestIAMAdminConsole$' ./pkg/authing-service/handlers
```

`ARCKNOWLEDGE_SRC` 指向[独立 ArcKnowledge 仓库](https://git.xddigital.cn/xd/arcknowledge.git)的 `src` 目录。浏览器测试需要 Node、可解析的 Playwright 和 Chrome，必要时设置 `NODE_PATH`。测试使用回环地址、临时库和注入的测试发送器。真实服务商送达、生产数据规模下的延迟和容量需按部署另验。

| 验收项 | 应取得的证据 |
|---|---|
| T01–T05、T13–T14 | 目录冲突与回滚、历史与预览、双公司隔离、兼职到期、委派边界、自批拒绝、策略命中与版本冲突 |
| T06–T11 | 登录及追加证明并发、旧码失效、换机与恢复、两条连接互不影响、单撤、批撤及重放、超额拒绝和提醒去重 |
| T12 | 生成前后清单一致，所有新增和变更入口有分类，无未映射、冲突或删除。按服务核对 HTTP 别名和 gRPC |
| T15–T18 | 单行和批量、零值和显式清空、未提交字段、拒绝后回读、改派与版本冲突、统计和导出、预定义查询、文件预览与下载分权、旧链接重新鉴权 |
| T19–T20 | 复跑 ArcKnowledge 实际进程，验证五份样本、八个只读工具、撤销后旧引用失效与排序中复核 |
| T21–T22 | 依赖故障、后台重放、审计写入失败、事务回滚、请求号关联、日志和导出脱敏。上线前按目标并发另测延迟、查询次数和拒绝率 |
| T23 | 在发布副本演练停用、旧客户端拒绝和回退，核对撤销、离岗、历史署名、授权版本及回执，记录未等价的旧配置 |

### 本地验收记录

- 本次在隔离副本用同一源码构建 Mojo。生成前后 `iam-diff` 结果为空，3 个 Go 模块和再生成后的服务端通过。与 2C 比较，新增 17 个 RPC，调整 2 个方法分类，删除、冲突和未映射各 0 个。抽查 `Review separately` 中的既有模型和文档差异时请勿直接用旧模板覆盖现行模型。
- [浏览器测试](../../scripts/test-iam-console.cjs)使用临时账号验证治理、委派、策略编辑、短信换号与重新登录、恢复码、按页导出审计和批量停用，并检查移动视口及浏览器存储。独立 ArcKnowledge 进程通过联合测试。均未接触生产账号或发送通道。
- [审计查询计数测试](../../service-go/pkg/authing-service/handlers/audit_cost_test.go)在临时 SQLite 中每组样本各取 512 条事件、每页 50 条。1 类和 32 类拒绝原因均实际读取审计表 2 次，分别用于汇总和分页。一次本机非竞态运行耗时约 3.83 ms 和 4.37 ms，包含授权检查和审计写入。次数不含目录查询、写操作或 GORM 编译子查询的回调。统计需要支持窗口函数的认证库。
- NCraft 的 `TestSharedQuota` 在两条数据库连接上并发申请同一计数键。每轮 12 次申请、限额 4，放行 4 次，拒绝 8 次，竞态模式连续 10 轮通过。另一计数键与下一时间窗正常，迟到请求不能倒退计数窗。按环境重新测量容量，不将本机数字作为生产指标。

在对应模块下执行下列测试可复核次数与并发行为。

```sh
# Armory service-go
go test -mod=readonly -count=1 -v -run '^TestAudit(PageQueryCount|TargetAndCompanyIsolation|TotalsUseScopedRowsBeforePaging)$' ./pkg/authing-service/handlers
# NCraft go
go test -mod=readonly -race -count=10 -run '^TestSharedQuota$' ./pkg/gokit/credential
# Mojo go
go test -mod=readonly -count=1 ./pkg/compiler/ncraft/gokit/generator/... ./pkg/compiler/ncraft/data ./cmd/iam-diff
```

## 回退

先冻结签发、发布、导出、清理和后台领取，停用新流量。保留撤销记录、已消费的证明与恢复码、离岗、重派、审核署名、文件版本、审计和待投递记录。动作策略用历史内容重新校验并发布新版本。受控表和文件继续保持受限，旧实例无法解释范围时隔离对应入口。不能通过恢复旧库、删除保护记录、改回公开目录或重新启用旧连接来回退。对照发布前清单逐项验证后再恢复服务。
