# Armory P0 / P1 认证与授权

本页已更新到 IAM 第 0 阶段。升级前先核对[协议变化、构建版本和隔离验收](../../docs/iam/Armory_IAM_第0阶段迁移与验收.md)。

P0/P1 提供完整的账号生命周期、可撤销会话，以及用户/用户组 → 角色 → 策略 → 资源的操作授权。行级数据范围、字段读写/脱敏、业务状态权限和 Web 管理界面属于后续 P2/P3，不应把本版本的 `allowed` 当作这些细粒度权限已经执行。

## 部署与迁移

所有 Authing、Unitable、File 实例必须共享认证数据库及 JWT 密钥。会话改为数据库中的 `auth_sessions`，以便会话撤销和账号更新在同一事务完成；Authing 不再使用旧 Redis 用户缓存。Redis 可继续用于其他组件。

配置示例见 `configs/authing.yaml`、`configs/jwt.yaml`。`JWT_KEY` 必须至少 32 字节，由部署环境提供。密钥缺失、JWT 未启用、会话查询失败均拒绝受保护请求；Authing 的 Start 会检查配置。URL exceptions、ignoreTime 不能绕过 Armory 的会话校验。访问会话默认一小时，激活会话默认十分钟。登录成功需要密码；启用 OTP 时，已激活用户同时需要 TOTP。失败五次锁定十五分钟，激活过程的 OTP 失败也计入锁定。

升级流程（命令在 `service-go` 模块执行）：

1. 备份数据库、核对既有 isAdmin 账号是否确实应有平台管理权，并停止旧版本写入。不要混跑旧认证版本，否则旧入口仍可绕过授权，且旧代码无法验证 Argon2id。
2. 构建离线管理工具：`go build -o bin/auth-admin ./cmd/auth-admin`。
3. 显式迁移：`bin/auth-admin --config /secure/armory.yaml --command migrate`。普通启动遵循 `db.disableAutoMigrate`；此命令是操作者显式发起的 DDL。
4. 旧账号执行：`bin/auth-admin --config /secure/armory.yaml --command migrate-passwords`。它只识别旧的 `base64(密码材料 + salt + SHA256(empty))` 格式，在事务内转换为 Argon2id、清空盐并撤销会话；不会打印密码材料。遇到未知格式整批回滚，需要离线重置相关账号。
5. 新安装执行：`bin/auth-admin --config /secure/armory.yaml --command bootstrap-admin --domain example --name admin --password-file /secure/admin-credential`。只允许在没有管理员时初始化；账号首次登录仍需激活、重设密码并绑定 OTP。凭据文件存放客户端会提交的密码材料，权限应限制为操作者可读，不要把密码放到命令行参数或版本库。
6. 恢复账号：`bin/auth-admin --config /secure/armory.yaml --command reset-password --user-id USER_ID --password-file /secure/new-credential`。该操作清除 OTP 和登录失败计数，撤销会话并要求重新激活。账号原有的停用、管理员锁定状态保持不变，恢复登录前须另行处理。
7. 在隔离环境启动新版本，先登记资源并配置策略、角色、绑定，验证读写边界后再切流。旧 Token 无服务端会话记录，必须重新登录。旧 `Role.policies` 嵌套字段不再作为授权来源，应通过管理 API 建立策略并填写 `policyIds`。

启动时会为既有账号建立域内登录别名索引；同域重复用户名、邮箱、手机号（忽略大小写和首尾空格）会导致初始化失败，需先清理冲突。账号 ID 不允许复用，删除后对应别名可重新注册。登录只匹配 ID 和用户名，存在歧义时拒绝。可显式传 `type=id` 或 `type=name`。邮箱和手机号仅占用域内唯一索引，等待后续所有权验证。

密码输入沿用已有客户端的密码材料约定：原客户端提交 MD5 时迁移后继续提交相同材料。服务端使用随机盐的 Argon2id，不再接受旧算法在线登录。创建和修改密码要求输入 8–1024 字节。不要把迁移后存储值作为登录密码提交。

## 会话和账号 API

基础路径仍是 `/armory/auth/v1`。HTTP 使用 `Authorization: Bearer TOKEN`；gRPC 使用 `authorization: Bearer TOKEN` metadata。每次只允许一个凭据，拒绝 URL 凭据、认证 Cookie、旧 `bearer_token` metadata 和重复来源。HTTP 错误沿用配置的 envelope 风格，gRPC 返回对应的 Unauthenticated / PermissionDenied 等状态。

- 只有 `SignIn` 接受匿名请求。未激活账号的 Token 只允许调用本人的 `ActivateAccount`。登录、激活、改密分别使用 `POST /sessions`、`POST /activations`、`POST /password_changes`，直接发送输入对象作为 JSON 正文。
- 用户可读取/编辑自己的资料；读取他人、列表、创建、批量创建、删除、设置状态必须是平台管理员。
- `UpdateUser` 是资料 PUT，只允许 description、nickName、phoneNumber、emailAddress；这些字段允许清空。ID、登录名和域不可修改，路径和请求体 ID 必须一致。密码、OTP、isAdmin、状态、时间及 sessionVersion 不接受通用资料更新。
- 平台管理员只能通过离线初始化设置；线上创建/更新不能自提权。平台管理员不能通过在线接口删除、禁用或重置其他平台管理员。
- `PUT /users/{id}/status?disabled=true&locked=false` 设置账号状态，并撤销该用户所有会话；重新启用不恢复旧会话。管理员解除锁定时也清除登录失败计数。
- `GET /me` 返回当前用户的安全资料；所有账号响应均不包含 password、salt、passwordAlgorithm、otpSecret、sessionVersion。
- `POST /sessions:refresh` 轮换当前访问会话；旧 Token 立即失效。`Logout` 只撤销当前会话；修改密码、管理员重置、状态修改、删除账号撤销全部会话。
- 用户创建使用严格 INSERT；重复 ID/登录别名报错。批量创建最多 100 人，任一失败整体回滚。

## 资源目录及权限语义

平台管理员通过 `roles`、`policies`、`bindings`、`resources`、`groups` 的 POST/GET/PUT/DELETE 管理授权。集合 GET 支持 `domain` 和分页（默认 100、最多 500、按 ID 排序）；通用 filter/order/fieldMask/unique 暂不支持，传入会明确拒绝。更新使用完整对象 PUT，空的 policyIds/userIds 可以清除关联。域不可变；引用对象必须存在于同域。删除被引用的角色、策略、资源、用户组前需先移除关联。

注册资源拥有全局唯一的规范 ID，归属于一个 domain。P1 的 domain 是身份/授权域；共享物理表内的租户行隔离尚未提供。`application` 为资源分类，可用作策略条件。包括平台管理员在内，业务访问都需要同域已登记的资源、动作和有效授权。没有匹配授权时拒绝。

| 资源 ID | 可用操作 | 业务入口 |
|---|---|---|
| `system:unitable` | `discover` | 数据库目录 |
| `database:DB` | `table.list`、`table.create`、`query.list`、`query.create` | 数据库内的表/查询目录和创建 |
| `table:DB.TABLE` | `schema.read`、`schema.update`、`schema.delete` | 表、字段定义；sync 使用 schema.update |
| `table:DB.TABLE` | `row.read`、`row.create`、`row.update`、`row.delete`、`row.export`、`row.stat` | 数据读写、批量操作、导出和统计 |
| `query:DB.NAME` | `read`、`update`、`delete`、`run` | 预定义查询定义和执行 |
| `system:files` | `read`、`write` | 下载（包括 HEAD/Range）和上传；附件关联记录权限留到 P2 |
| `page:ID`、`form:ID` | 应用显式登记的动作 | 业务应用通过 CheckAccess 接入 |

动作互相独立：row.read 不包含导出和统计，数据操作不包含修改表结构。列表目录权限允许查看该数据库的完整元数据目录，因此应谨慎授予；P1 不对元数据列表做逐项过滤。查询 SQL 的创建和更新属于高权限操作，执行权不能自动推出 SQL 定义管理权。`ListRow(query=...)` 同时要求表的 row.read 和查询的 run；`RunDbQuery` 要求查询的 run。

资源/动作匹配只支持精确值或整个 `*`，不支持前缀通配。Binding 的 resource 再限制该角色适用的资源；即使写 `*`，也不能跨域或访问未登记资源。Policy.subjects 可进一步限制主体，但不会独立授予权限。多角色的允许取并集；任一匹配的显式 deny 优先。策略条件全部 AND，只支持 eq/ne/in/not_in，值为字符串，属性键为 subject.id/name/domain 和 resource.id/domain/kind/application。不支持的行/字段条件及 attributes 会被拒绝，不能静默当作无条件允许。

策略、角色、用户组、绑定从数据库实时求值，不把权限固化到 Token，也不使用会过期的权限缓存。角色修改和撤权对后续请求立即生效；已经执行中的请求不保证撤回。

## 最小授权示例

以下 JSON 按顺序 POST 到相应集合，需携带平台管理员 Token。`alice-id` 应替换为 example 域的实际用户 ID。

`POST /armory/auth/v1/resources`

```json
{"id":"table:crm.orders","name":"订单","domain":"example","kind":"table","application":"sales","actions":["schema.read","row.read","row.create","row.update","row.delete","row.export","row.stat"]}
```

`POST /armory/auth/v1/policies`

```json
{"id":"orders-reader","domain":"example","effect":"allow","permissions":[{"resource":"table:crm.orders","action":"row.read"},{"resource":"table:crm.orders","action":"schema.read"}]}
```

`POST /armory/auth/v1/roles`

```json
{"id":"sales-reader","name":"销售只读","domain":"example","policyIds":["orders-reader"]}
```

`POST /armory/auth/v1/bindings`

```json
{"id":"alice-sales","domain":"example","subjectType":"user","subjectId":"alice-id","roleId":"sales-reader","resource":"table:crm.orders"}
```

用户携带自己的 Token 调用 `POST /armory/auth/v1/access:check?resource=table:crm.orders&action=row.read` 得到 allowed=true；row.update 和 row.export 得到 false。CheckAccess 不接受要冒充的用户 ID。更改资源 URL、直接调 API 或使用 gRPC 不会跳过服务端判定。其他服务可使用再生成的 `client-go/pkg/authing-client` 的 CheckAccess；该服务仍须在自己的业务入口执行判定，不能只依赖前端按钮隐藏。

## 事务审计

`auth_audit_events` 存放身份管理变更、登录、撤销和拒绝事件。`auth_audit_pending` 用同一事件 ID 记录待投递项。两次写入与对应的身份变更同事务提交，任一失败都会回滚。采用手工 DDL 时应先运行 `auth-admin --command migrate`。两个表缺失时不能初始化认证管理器。当前没有启动外部投递进程。

## 验证

分别在 `go`、`service-go`、`client-go` 执行 `go test ./...`；在 service-go 执行 `go build ./cmd/...`。测试覆盖：Argon2id/旧凭据转换、HTTP/gRPC、匿名批量创建、他人密码修改、激活 Token、TOTP、会话轮换/撤销、敏感字段过滤、域边界、显式拒绝、用户组撤权、表单读写分权、严格新增和查询/导出绕过。测试使用临时 SQLite，不连接部署数据库。
