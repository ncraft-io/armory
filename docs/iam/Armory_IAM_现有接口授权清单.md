# Armory IAM 现有接口授权清单

2026-12-29 · [分阶段开发计划](Armory_身份与访问管理分阶段开发计划.md) · [单页评审版](Armory_身份与访问管理分阶段开发计划.html#inventory)

> 本清单冻结于第 0 阶段开发前。新版本为 74 个 RPC、81 个 HTTP 绑定，变更见[迁移与验收](Armory_IAM_第0阶段迁移与验收.md)。

**74 个 RPC，84 个 HTTP 绑定。** 每行一个 RPC，同一方法的 HTTP 别名列在同一格。以 Armory `d5485b2` 及本地 P0/P1 工作区为基线，对照 Mojo 声明、Protobuf 方法和生成的 HTTP 路由。最后一栏是建议批次与验收重点，不表示已完成验收。

**使用方法**　把服务完整名与 RPC 名作为清单键。1B 统一核对每一行的 HTTP、gRPC、别名、匿名访问和拒绝原因。新增或移除任何一项都应生成差异。手写路由、代理、离线管理命令和后台任务另行登记。这份快照不作为运行时授权配置。

**迁移前例外**　[Manager.Decide](../../service-go/pkg/authing/authorization.go) 在读取资源前即放行平台管理员。下表的资源动作描述普通用户的检查，第 0 批须先取消该业务例外。表内的行、字段和文件归属约束都是后续验收目标。

## armory.auth.v1.Authing　39 个 RPC · 47 个 HTTP 绑定

[接口定义](../../mojo/armory/auth/v1/authing.mojo) · [HTTP 绑定](../../service-go/pkg/authing-service/svc/transport_http.go) · [鉴权入口](../../service-go/pkg/authing-service/handlers/middlewares.go)

另见[账号方法](../../service-go/pkg/authing-service/handlers/handlers.go)和[授权目录管理](../../service-go/pkg/authing-service/handlers/catalog.go)。除登录与激活外，其余方法先验证访问会话。

| RPC | HTTP 方法与路径 | 当前检查 | 建议批次与验收重点 |
|---|---|---|---|
| `create_user` | `POST /armory/auth/v1/users`<br>`POST /armory/auth/v1/domains/{domain}/users` | 平台管理员 | 1A 域内开户、验证联系方式 |
| `batch_create_users` | `POST /armory/auth/v1/users:batch`<br>`POST /armory/auth/v1/domains/{domain}/users:batch` | 平台管理员 | 1A 导入预检与整批回滚 |
| `update_user` | `PUT /armory/auth/v1/users/{id}`<br>`PUT /armory/auth/v1/domains/{domain}/users/{id}` | 本人或平台管理员，限资料字段 | 0 联系方式验证，1A 区分本人和受委派管理 |
| `active_user` | `POST /armory/auth/v1/users/{id}:active`<br>`POST /armory/auth/v1/domains/{domain}/users/{id}:active` | 匹配本人及域的激活会话 | 0 移除敏感查询参数，1B 仅限激活流程 |
| `get_user` | `GET /armory/auth/v1/users/{id}` | 本人或平台管理员 | 1A 管理范围，1B 本人安全资料 |
| `list_user` | `GET /armory/auth/v1/users`<br>`GET /armory/auth/v1/domains/{domain}/users` | 平台管理员 | 1A 限授权目录，3A 下级范围 |
| `delete_user` | `DELETE /armory/auth/v1/users/{id}` | 平台管理员，不允许删除管理员 | 1A 归档、撤销与署名保留 |
| `update_password` | `PUT /armory/auth/v1/users/{id}/passwords`<br>`PUT /armory/auth/v1/domains/{domain}/users/{id}/passwords` | 本人核对旧密码，平台管理员可重置非管理员 | 0 移除敏感查询参数，1B 区分改密与恢复 |
| `login` | `POST /armory/auth/v1/users:login`<br>`POST /armory/auth/v1/domains/{domain}/users:login` | 无需会话，校验账号凭据 | 0 移除敏感查询参数，1B 按阶段签发 |
| `logout` | `POST /armory/auth/v1/users:logout`<br>`POST /armory/auth/v1/domains/{domain}/users:logout` | 当前会话，若传身份须匹配本人 | 1B 退出当前设备，2A 不影响独立 PAT |
| `set_user_status` | `PUT /armory/auth/v1/users/{id}/status` | 平台管理员，不允许操作管理员 | 1A 独立锁定和停用，2A 全面撤销 |
| `refresh_session` | `POST /armory/auth/v1/sessions:refresh` | 当前访问会话 | 1B 原子轮换、重核任职与应用 |
| `get_current_user` | `GET /armory/auth/v1/me` | 当前访问会话 | 1B 安全资料和当前组织上下文 |
| `check_access` | `POST /armory/auth/v1/access:check` | 当前主体的资源动作判定 | 1B 保留本人检查，2B 另设受信数据判定 |
| `create_role` | `POST /armory/auth/v1/roles` | 平台管理员 | 1A 限可分配角色，3A 版本和引用 |
| `update_role` | `PUT /armory/auth/v1/roles/{id}` | 平台管理员 | 1A 限可分配角色，3A 版本和引用 |
| `get_role` | `GET /armory/auth/v1/roles/{id}` | 平台管理员 | 1A 限可分配角色，3A 版本和引用 |
| `list_roles` | `GET /armory/auth/v1/roles` | 平台管理员 | 1A 限可分配角色，3A 版本和引用 |
| `delete_role` | `DELETE /armory/auth/v1/roles/{id}` | 平台管理员 | 1A 限可分配角色，3A 版本和引用 |
| `create_policy` | `POST /armory/auth/v1/policies` | 平台管理员 | 1B 条件迁移，2B 类型与发布版本 |
| `update_policy` | `PUT /armory/auth/v1/policies/{id}` | 平台管理员 | 1B 条件迁移，2B 类型与发布版本 |
| `get_policy` | `GET /armory/auth/v1/policies/{id}` | 平台管理员 | 1B 条件迁移，2B 类型与发布版本 |
| `list_policies` | `GET /armory/auth/v1/policies` | 平台管理员 | 1B 条件迁移，2B 类型与发布版本 |
| `delete_policy` | `DELETE /armory/auth/v1/policies/{id}` | 平台管理员 | 1B 条件迁移，2B 类型与发布版本 |
| `create_binding` | `POST /armory/auth/v1/bindings` | 平台管理员 | 1A 公司、应用与有效期，3A 委派上限 |
| `update_binding` | `PUT /armory/auth/v1/bindings/{id}` | 平台管理员 | 1A 公司、应用与有效期，3A 委派上限 |
| `get_binding` | `GET /armory/auth/v1/bindings/{id}` | 平台管理员 | 1A 公司、应用与有效期，3A 委派上限 |
| `list_bindings` | `GET /armory/auth/v1/bindings` | 平台管理员 | 1A 公司、应用与有效期，3A 委派上限 |
| `delete_binding` | `DELETE /armory/auth/v1/bindings/{id}` | 平台管理员 | 1A 公司、应用与有效期，3A 委派上限 |
| `create_resource` | `POST /armory/auth/v1/resources` | 平台管理员 | 1A 应用登记，1B 核对方法清单 |
| `update_resource` | `PUT /armory/auth/v1/resources/{id}` | 平台管理员 | 1A 应用登记，1B 核对方法清单 |
| `get_resource` | `GET /armory/auth/v1/resources/{id}` | 平台管理员 | 1A 应用登记，1B 核对方法清单 |
| `list_resources` | `GET /armory/auth/v1/resources` | 平台管理员 | 1A 应用登记，1B 核对方法清单 |
| `delete_resource` | `DELETE /armory/auth/v1/resources/{id}` | 平台管理员 | 1A 应用登记，1B 核对方法清单 |
| `create_group` | `POST /armory/auth/v1/groups` | 平台管理员 | 1A 同域成员，3A 调任与撤权 |
| `update_group` | `PUT /armory/auth/v1/groups/{id}` | 平台管理员 | 1A 同域成员，3A 调任与撤权 |
| `get_group` | `GET /armory/auth/v1/groups/{id}` | 平台管理员 | 1A 同域成员，3A 调任与撤权 |
| `list_groups` | `GET /armory/auth/v1/groups` | 平台管理员 | 1A 同域成员，3A 调任与撤权 |
| `delete_group` | `DELETE /armory/auth/v1/groups/{id}` | 平台管理员 | 1A 同域成员，3A 调任与撤权 |

## armory.unitable.v1.Unitable　32 个 RPC · 33 个 HTTP 绑定

[接口定义](../../mojo/armory/unitable/v1/unitable.mojo) · [HTTP 绑定](../../service-go/pkg/unitable-service/svc/transport_http.go) · [鉴权入口](../../service-go/pkg/unitable-service/handlers/authorization.go)

资源缩写分别对应 `database:DB`、`table:DB.TABLE` 和 `query:DB.NAME`。动作按规范化后的实际资源解析，查询定义和运行权限分开。

| RPC | HTTP 方法与路径 | 当前检查 | 建议批次与验收重点 |
|---|---|---|---|
| `list_databases` | `GET /armory/unitable/v1/databases` | `system:unitable` · `discover` | 3B 按准入范围列目录 |
| `create_table` | `POST /armory/unitable/v1/databases/{database}/tables` | `database` · `table.create` | 3B 结构改动后重验字段与策略引用 |
| `update_table` | `PUT /armory/unitable/v1/databases/{database}/tables/{id}` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `get_table` | `GET /armory/unitable/v1/databases/{database}/tables/{id}` | `table` · `schema.read` | 3B 元数据目录与字段可见性 |
| `list_tables` | `GET /armory/unitable/v1/databases/{database}/tables` | `database` · `table.list` | 3B 元数据目录与字段可见性 |
| `delete_table` | `DELETE /armory/unitable/v1/databases/{database}/tables/{id}` | `table` · `schema.delete` | 3B 结构改动后重验字段与策略引用 |
| `sync_table` | `POST /armory/unitable/v1/databases/{database}/tables/{id}:sync` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `create_column` | `POST /armory/unitable/v1/databases/{database}/tables/{table}/columns` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `update_column` | `PUT /armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `get_column` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}` | `table` · `schema.read` | 3B 元数据目录与字段可见性 |
| `delete_column` | `DELETE /armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `list_columns` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/columns` | `table` · `schema.read` | 3B 元数据目录与字段可见性 |
| `batch_create_columns` | `POST /armory/unitable/v1/databases/{database}/tables/{table}/columns:batch` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `batch_update_column` | `PUT /armory/unitable/v1/databases/{database}/tables/{table}/columns:batch` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `batch_delete_column` | `DELETE /armory/unitable/v1/databases/{database}/tables/{table}/columns:batch` | `table` · `schema.update` | 3B 结构改动后重验字段与策略引用 |
| `create_row` | `POST /armory/unitable/v1/databases/{database}/tables/{table}/rows` | `table` · `row.create` | 3B 目标范围及初始字段 |
| `update_row` | `PUT /armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}` | `table` · `row.update` | 3B 原行、目标、字段和版本 |
| `get_row` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}` | `table` · `row.read` | 2B ID 直读与字段，3B 全量复测 |
| `batch_get_row` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/rows:batch` | `table` · `row.read` | 2B ID 直读与字段，3B 全量复测 |
| `delete_row` | `DELETE /armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}` | `table` · `row.delete` | 3B 原行、状态和版本 |
| `list_row` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/rows` | `table` · `row.read`，有预定义查询时加 `query` · `run` | 2B 行、字段与总数，3B 实际 SQL 映射 |
| `get_row_stat` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/rows:stat` | `table` · `row.stat` | 3B 聚合前行范围、分组与统计权限 |
| `export_row` | `GET /armory/unitable/v1/databases/{database}/tables/{table}/rows:export`<br>`GET /armory/unitable/v1/databases/{database}/tables/{table}/rows:export/{filename}` | `table` · `row.export` | 3B 两条路由、字段读与导出交集 |
| `batch_create_rows` | `POST /armory/unitable/v1/databases/{database}/tables/{table}/rows:batch` | `table` · `row.create` | 3B 目标范围及初始字段，整批回滚 |
| `batch_update_rows` | `PUT /armory/unitable/v1/databases/{database}/tables/{table}/rows:batch` | `table` · `row.update` | 3B 原行、目标、字段和版本，整批回滚 |
| `batch_delete_rows` | `DELETE /armory/unitable/v1/databases/{database}/tables/{table}/rows:batch` | `table` · `row.delete` | 3B 原行、状态和版本，整批回滚 |
| `create_db_query` | `POST /armory/unitable/v1/databases/{database}/queries` | `database` · `query.create` | 3B 定义权限、配置覆盖与变更复审 |
| `update_db_query` | `PUT /armory/unitable/v1/databases/{database}/queries/{id}` | `query` · `update` | 3B 定义权限、配置覆盖与变更复审 |
| `get_db_query` | `GET /armory/unitable/v1/databases/{database}/queries/{id}` | `query` · `read` | 3B 定义权限、配置覆盖与变更复审 |
| `list_db_queries` | `GET /armory/unitable/v1/databases/{database}/queries` | `database` · `query.list` | 3B 定义权限、配置覆盖与变更复审 |
| `delete_db_query` | `DELETE /armory/unitable/v1/databases/{database}/queries/{id}` | `query` · `delete` | 3B 定义权限、配置覆盖与变更复审 |
| `run_db_query` | `POST /armory/unitable/v1/databases/{database}/queries/{id}:run` | `query` · `run` | 3B 生效定义、底表、参数与结果列 |

## armory.file.v1.File　3 个 RPC · 4 个 HTTP 绑定

[接口定义](../../mojo/armory/file/v1/file.mojo) · [HTTP 绑定](../../service-go/pkg/file-service/svc/transport_http.go) · [鉴权入口](../../service-go/pkg/file-service/handlers/middlewares.go)

| RPC | HTTP 方法与路径 | 当前检查 | 建议批次与验收重点 |
|---|---|---|---|
| `get_file` | `GET /armory/file/v1/files/{name:.+}`<br>`HEAD /armory/file/v1/files/{name:.+}` | `system:files` · `read` | 3B 归属、预览与原件，含 Range 和 gRPC |
| `create_file` | `POST /armory/file/v1/files` | `system:files` · `write` | 3B 上传范围与附件归属 |
| `batch_create_file` | `POST /armory/file/v1/files:batch` | `system:files` · `write` | 3B 上传范围与附件归属，逐项验证 |
