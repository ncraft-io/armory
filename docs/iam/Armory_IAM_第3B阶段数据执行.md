# 第 3B 阶段 · Unitable 受控执行

对应[开发计划的执行路径](Armory_身份与访问管理分阶段开发计划.md#execution)与[需求规格](Armory_身份与访问管理功能需求规格.md)的 A07、T15–T18。本文说明 Unitable 适配器。File 使用独立的文件归属与访问决定。

## 接入步骤

1. 在应用环境注册 `armory.unitable.v1.Unitable`，为员工配置准入、有效任职和应用资格。受控行必须有公司、项目、适用专业和模型用途字段。专业与项目范围来自可信导入的 `authing.SyncQualification`，缺失、过期或撤销均关闭访问。
2. 先注册 `table:数据库.表` 与动作。表的 `row.read` 和各项操作需登记在同一条允许策略上，数据规则通过 `policyId` 绑定。额外权限不会自动赋给只读规则。对授权策略的改动要一并复核已发布的数据策略。
3. 在管理控制台的数据范围草稿中选择执行版本。`unitable.columns.v1` 保留已有读路径。启用 v2 时按真实表结构登记列、字段动作和受控查询，试算只验证读取。首次保存就保护该表，二次验证并发布后按正式快照执行。停用后继续拒绝，不回退到整表授权。
4. 上线前用实际账号核对下表，记录未开放的能力。业务库限定 SQLite 或 [PostgreSQL 普通实体表](Armory_IAM_P1接入与隔离验收.md)，元数据、物理列和已登记策略列必须一致。其他方言、视图、受控表结构修改、自由 SQL、任意关联、嵌套更新和去重暂未开放。

| 入口 | 额外动作与约束 |
| --- | --- |
| 列表、直读、批读 | 同一行条件先于计数、分页和投影，读取、隐藏、强制脱敏、筛选和排序逐行决定。筛选和排序各需明文读取和各自的许可。 |
| 新建、批量新建 | `row.create` 与 `createFields`。服务端分配字符串 ID、初始修订 1、当前公司，并在有对应列时写入当前审核人与 `draft`。 |
| 更新、批量更新 | `row.update` 与 `updateFields`。原行和目标行都须通过字段与业务检查。项目、适用专业、模型用途、部门和系统列不能通过普通更新改写。 |
| [单条、批量删除](Armory_IAM_P2受控删除与跨库验收.md) | `row.delete` 与 `deleteRows`。只删除符合当前策略的原行，要求明文可读的 ID 和当前正整数修订。任意一项失败整批回滚。 |
| 导出 | `row.export` 与 `exportFields` 和读取取交集，JSON 与 XLSX 同一投影，保留脱敏，未交付的列不生成表头。开启 `StepUpExports` 时还需一次绑定该表的 `export_rows` 证明。 |
| 统计 | `row.stat` 与 `statFields`。仅支持明文单值，`count/min/max` 与数值 `sum/avg`，分组键还需筛选权。例 `sum revision group department_id`。最多 1000 组。 |
| 预定义查询 | `query:数据库.名称` 的 `run` 加底表 `row.read`。两处入口共用已发布模板和实际生效定义校验。 |
| 后台核对 | 独立登记 `row.hook`，仅允许已提交且当前可见的单条 ID 和修订核对。 |

## 字段与提交

新建、更新和删除都要求可明文读取 `id` 和 `revision`，后者为整数。现有表由业务方按真实版本回填正整数，并让所有业务状态修改、审核改派与发布同时推进修订。有 `status` 或 `reviewer_id` 的表必须登记这些列，并只允许当前审核人修改草稿。没有这两列的表仅可承载无需对应状态检查的业务。新增物理列默认没有授权，动态列需要同表、同应用的属性登记及版本。

```json
{
  "policyId": "review",
  "read": ["id", "revision", "title"],
  "mask": ["phone"],
  "filterFields": ["title"],
  "createFields": ["title", "phone", "project_id", "applicable_disciplines", "model_allowed"],
  "updateFields": ["title", "phone"],
  "exportFields": ["id", "phone"],
  "statFields": ["revision"]
}
```

更新仍以 Object 为主体。示例 `{"revision":7,"title":"","phone":null}` 可附 `update_mask=title,phone`。旧客户端缺省掩码时，实际出现的键定义修改集合，排除 `id` 与 `revision`。零、空字符串与 false 保留，显式 null 清空可空列，缺省键不变。若提供掩码，须和规范化后的提交字段逐一相等，重复别名、未知字段、嵌套路径、空掩码与漏项均拒绝。批量更新每行带 ID 和修订，若提供掩码则每行共用同一掩码。

每批最多 100 行。授权库先取得 SQLite 写保留锁，在业务事务中逐行核对、按 ID 和修订条件更新、核对影响行数并回读，提交前复核会话和决定摘要。任何一项失败整批回滚。旧修订返回版本冲突，重新读取后按当前身份重试。受控写入拒绝触发器和生成列，不触发旧 SQL 事件。跨文件部署只在业务库写业务记录，授权库持有锁，不能用该路径协调两个数据库的持久化副作用。

## 预定义查询、关联与任务

在草稿 `queries` 中登记 `name`、`fields` 和 `definitionDigest`。管理员用 `handlers.DataQueryDigest` 对配置覆盖后、ID 已规范化的 `unitable.DbQuery` 计算摘要。生效定义必须严格为 `SELECT id, title FROM items` 这一形式，按登记的字段顺序与真实表名比对。可选一个同名字符串参数，如 `WHERE title = ?`，需登记 `parameter` 与筛选权。`RunDbQuery` 使用参数对象，`ListRow(query=...)` 使用同名 HTTP 参数。执行器仅构造受限查询，不执行定义中的原始文本。参数、投影、SQL 或定义版本变化都要复审。

可在模板中指定 `relationKey`、`relatedTable` 和包含 `id` 的 `relatedFields`。明文关联键必须出现在投影中。目标表需在同库独立授权，最多 100 个关联 ID，在同一事务内受限批读。只为可见的目标生成 `related`，返回前复核两张表和查询定义。

可信服务调用 `handlers.NewRevisionTask` 可将只读核对函数交给进程内工作线程。任务最长两分钟，固定申请时的员工、应用、表、行、版本和决定摘要。每次执行前后复核，重复核对不写业务数据。工作线程只得到成功或失败，不能指定 SQL、账户或字段。旧定时 SQL 无法证明依赖表范围，部署内存在任一数据策略标记时即关闭，包括草稿和停用状态。未受控部署限 SQLite 授权库与独立数据连接、配置中明确登记的 SQL。

## 回归定位

- `service-go/pkg/unitable-service/handlers/operations_e2e_test.go` 通过真实服务端点覆盖发布、跨公司、定义漂移、关联、导出、统计、改派、重新领取、发布后写入拒绝、批量回滚、后台任务和撤权。
- `service-go/pkg/hook/sql_test.go` 验证未登记 SQL 与存在受控标记的部署。`data_scope_e2e_test.go` 保留 2B 读路径回归。
- NCraft 的 `go/pkg/gokit/scope/operations_test.go` 验证导出与筛选排序分权、统计、零值、目标越界、修订冲突和整批回滚。Mojo 的 `go/pkg/compiler/ncraft/data/iam_fields_test.go` 验证声明能力及未知能力拒绝。
