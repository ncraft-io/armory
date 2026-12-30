# Armory IAM P2 受控删除与跨库验收

[开发计划](Armory_身份与访问管理分阶段开发计划.md) · [需求规格 A07.02、T15–T18](Armory_身份与访问管理功能需求规格.md) · [3B 数据执行](Armory_IAM_第3B阶段数据执行.md) · [P1 数据库配置](Armory_IAM_P1接入与隔离验收.md)

## 启用条件

仅对已发布 `unitable.columns.v2` 的表开放按版本删除。已有数据策略的 `deleteRows` 默认为关闭。无需改动 IAM 库结构。业务表必须有字符串主键 `id` 和整数 `revision`，存量行按实际版本回填正整数。所有会修改行的业务入口都要推进版本，包括改派和发布。不要复用已删除的 ID 与版本组合。

1. 为目标表登记 `row.delete`。在同一条允许策略中授予该表的 `row.read` 和 `row.delete`。其他角色的独立删除动作无法补足此规则。
2. 在管理后台的“数据策略”中为匹配行设置“删除整行”，核对条件、字段和拒绝规则。示例只展示单条规则，`review` 应替换为对应策略编号。

   ```json
   {"policyId":"review","read":["id","revision"],"deleteRows":true}
   ```

   显式拒绝删除可用 `{"deny":true,"deleteRows":true}`，不会单独阻断读取。无操作限制的整行拒绝仍然优先。只读、更新、隐藏字段或通过读取试算都不会授予删除权。
3. 保存草稿，完成追加验证并发布。实际请求必须使用有效的员工应用会话，个人凭据和后台只读核对任务均不能执行。公司、项目和专业按当前资格校验。行中如有 `status` 或 `reviewer_id`，必须登记并分别满足草稿、本人审核条件。ID 与版本必须可见且未脱敏。

## 请求与失败处理

沿用 [Unitable IDL](../../mojo/armory/unitable/v1/unitable.mojo) 的两个 DELETE 路由。示例以 `/armory/unitable/v1/databases/test/tables/reviews` 为前缀，请求没有正文。

| 操作 | HTTP 后缀 | gRPC 请求 |
|---|---|---|
| 单条 | `/rows/a?revision=7` | `DeleteRowRequest` 的 `id` 和 `revision` |
| 批量 | `/rows:batch?ids=b&ids=a&revisions=2&revisions=7` | `BatchDeleteRowsRequest` 的 `ids` 和 `revisions` |

批量按下标配对，示例对应 b 的版本 2 和 a 的版本 7。每批 1 到 100 项，ID 不能重复。HTTP 逐项重复参数名，版本使用十进制正整数。保留 64 位精度，避免先转为 JavaScript 浮点数。受控表拒绝漏传、长度不符、重复标量、混合编码和额外参数。未受控表沿用无版本接口，非零单条版本和非空批量版本不会被静默丢弃。

- 在同一业务事务内按 ID 排序核对原始行，PostgreSQL 加行锁。删除条件同时匹配 ID 和版本，每次必须恰好影响一行。提交前再次核对表定义、会话和授权摘要。受控写入不执行旧 SQL 钩子。拒绝触发器、生成列和指向目标表的外键等可能引发隐式变更的结构。
- 缺失和无权行统一拒绝。对已授权但版本过期的行返回 `AlreadyExists`，重新读取、核对身份和版本后再决定是否重试。任一项失败回滚整个业务批次，没有部分成功清单。
- 每次调用操作一个业务库。IAM 授权库使用 SQLite，业务库可为 SQLite 或 PostgreSQL。两库间没有分布式提交保证。连接中断导致提交结果不明时，先核对目标 ID 与修订，避免盲目重放。
- 收回删除权限时，先移除允许规则中的 `deleteRows` 并重新发布，再收回对应动作。若需立即停止该表所有访问，可停用数据策略。授权回退不会恢复已删除数据，恢复需使用业务备份。

## 本机复验

在 Armory 根目录执行，所需工具见 [P1 说明](Armory_IAM_P1接入与隔离验收.md)。使用合成数据，PostgreSQL 由脚本临时初始化，只监听私有 Unix 套接字。

```sh
export GOWORK=off
python3 scripts/verify-iam-phase0.py
python3 scripts/verify-iam-p0.py --race --p1 --p2
python3 scripts/verify-iam-postgres.py
```

| 验收 | 核对项 |
|---|---|
| API 和生成 | IAM 字段清单声明 `delete`，保持 140 个 RPC 和 149 条 HTTP 绑定。HTTP、gRPC 保持 ID 与 64 位版本配对。 |
| 业务数据 | 两种数据库运行同一组 `TestDataOperations`。覆盖跨公司、项目与专业不符、状态、改派、资格变更、撤权、单条与批量成功、冲突及缺失回滚。对失败批次核对行数并以原版本重试。 |
| 执行器 | 在 NCraft 的 `go` 目录运行 `go test -race ./pkg/gokit/scope`，覆盖未授权、隐藏与脱敏、整行拒绝、触发器、级联外键和事务要求。 |
| 管理后台 | 在已配置 Node、Playwright 与浏览器的 `service-go` 环境运行 `ARMORY_IAM_BROWSER_TEST=1 go test -count=1 -run '^TestIAMAdminConsole$' ./pkg/authing-service/handlers`，核对编辑与导入。 |

### 2026-12-30 本机记录

使用 Go 1.27.1、protoc 33.4、SQLite 和 PostgreSQL 18.4。P0、P1、P2 合计 39 项 IAM 测试在竞态检测下通过。两种业务库的 `TestDataOperations/versioned_delete` 均通过。首轮全量测试后重新生成 API、服务和客户端，文件无差异。NCraft 执行器竞态检测和 Chrome 管理后台验收通过。使用当前 IDL 在临时目录生成 Java 和 Feign，Maven 验证通过 6 项测试。[旧版 Java 快照](../../java/README.md) 保持历史协议。

本次 Armory 服务端固定的模块如下。Mojo 模板与 NCraft 运行时先引用含删除能力的 Mojo 提交 `e4ad986`，Armory 再使用已更新模板的编译器。

| 模块 | 版本 |
|---|---|
| Mojo | `v0.1.1-0.20261230021350-2b8e2df35007` |
| NCraft | `v0.0.0-20261230021054-eb64d5f37867` |
| Armory API | `v0.0.0-20261230021420-02311b21f0d8` |
| Armory Go 客户端 | `v0.0.0-20261230021449-ed2b2b44737d` |
