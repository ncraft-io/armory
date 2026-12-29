# Armory IAM 第 3B 阶段文件应用接入

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md#execution) · [File 契约](../../mojo/armory/file/v1/file.mojo) · [字段清单](../../service-go/iam/fields/armory.file.v1.File.json) · [文件适配器](../../service-go/pkg/file-service/handlers/records.go) · [集成测试](../../service-go/pkg/file-service/handlers/records_test.go)

## 第二个应用

用独立部署的 `armory.file.v1.File` 接入业务记录附件。员工须先进入对应公司和文件应用。记录编号及版次由业务系统提供。浏览器、下载链接、HTTP 客户端和 gRPC 客户端均不能指定公司、专业、项目或存储路径。

| 入口 | 必须同时具备 | 可以交付 |
|---|---|---|
| `preview_file` | `read`、`preview` 和该版本的独立预览件 | 已经审核的局部图片或文本 |
| `download_file` | `read`、`download`、`export` 和该版本的 `allowDownload=true` | 原件 |
| `get_file`、`create_file`、`batch_create_file` | 受控部署始终关闭 | 旧客户端不能按文件名访问，也不能覆盖已发布内容 |

两个接口均检查有效账号、应用会话、任职、入场资格、角色和策略。员工所属公司必须与记录相同，项目必须在当前资格内，批准查阅的专业必须与记录适用专业相交。记录及员工资格均须在有效期内。通用 `CheckAccess` 对 `system:files.<应用编号>` 只返回 `data_scope_required`，检查表面动作不会取得文件。

## 配置和导入

1. 先升级 NCraft 的 `gokit/fileaccess` 和 Mojo 的 `preview`、`download` 能力标注，再同步生成服务端和客户端。备份认证库，停旧入口。以下命令在 Armory 的 `service-go` 目录执行。`CONFIG` 指向隔离部署的认证库配置。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command migrate
```

2. 核对 `auth_file_records` 和 `auth_application_qualifications` 两表。样例应用在域 `d` 中，应用编号 `case`，环境 `test`，受众 `archive`。登记 `system:files.case` 资源，类型 `system`，动作 `read`、`preview`、`download`、`export`。分别通过角色和策略授予预览和原件访问。按 [2B 资格导入](Armory_IAM_第2A与2B阶段迁移与验收.md#2b-受控查询)准备员工快照，替换应用、公司、部门、修订号和有效期。测试员工在公司 A 有结构专业 `structure` 及项目 `P` 的资格。

3. 使用[独立配置](../../service-go/examples/file-records.yaml)替换本部署的整个 `file` 配置。`provider: records` 要求已有的本地独立私有目录，目录不可通过静态站点、共享卷或旧文件服务开放，运行账号只需读权限。禁止混入 `rootUrl`、`staticProvider` 或 `s3Provider`。旧版服务无法识别该 provider。未启用受控模式的服务拒绝两个新接口。

4. 业务系统在发布前准备完整原件及独立审核的预览件。预览仅允许 `text/plain`、`image/png`、`image/jpeg`，摘要不能与原件一致。是否裁剪和脱敏充分由业务发布人审核。对象文件直接以小写 SHA-256 十六进制摘要命名，无扩展名。下面是与[示例记录](../../service-go/examples/file-records.json)匹配的两个合成文件，可在空测试目录中生成。不要把生成命令用于已有资料目录。

```sh
OBJECTS=$(mktemp -d)
printf '%s' 'restricted full file' > "$OBJECTS/dc21135c0580fdd1e572587fe1fb293c59d9a622d7bbb399138da36dc9c0645f"
printf '%s' 'public crop' > "$OBJECTS/446eb513994ac982a5af5999db941e887ad00bb73fb2d622111c53c55faf0267"
printf '%s\n' "$OBJECTS"
```

5. 把 `file.records.root` 设置为输出的绝对路径。由受信发布方先写对象，再在事务中调用 `authing.SyncFileRecord` 或离线导入快照。两个导入文件均限制在 4 MiB 及 1000 条以内。整批中有未知字段、域或应用不符、同一记录重复、版本回退或对象映射不完整，整批回滚。漏列的记录不发生变更。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command sync-qualifications --qualification-file "$SNAPSHOT"
go run ./cmd/auth-admin --config "$CONFIG" --command sync-file-records --file-records examples/file-records.json
```

6. 发布新版本或变更范围、原件许可、预览件时递增 `version`。记录编号在部署内唯一，不可挪至其他公司。撤回时在相同快照格式中提供 `id`、`domain`、`application`、`environment`、`companyId`、更高的 `version` 和 `disabled=true`。保留撤回记录来阻止旧清单复活。回退服务时先隔离对象目录并关闭流量，保留最新授权、撤回和审计，禁止把原目录改为旧服务的存储目录。

## 交付与验收

- 样例 HTTP 路径为 `/armory/file/v1/records/A1/versions/1/preview` 及 `/armory/file/v1/records/A1/versions/1/download`。使用应用会话的 Bearer 头。链接只含编号、版本和用途。禁止把令牌放入 URL。
- GET、HEAD 和 Range 都先选中该用途的对象。普通 GET 返回对象字节，生成客户端以 `Accept: application/json` 请求无 Range 的 GET，取得与 gRPC 对应的 `RecordContent`。HEAD 和 Range 只披露当前获准对象的大小、区域和字节。
- 在请求入口、打开对象前、交付前分别重验。NCraft 完整校验字节数与摘要后才允许发送，最后一次授权与审计共用事务。中途改权、记录更新或原件被替换都不返回内容。当前实现每个对象最多 32 MiB，客户端还须遵守传输自己的消息上限。每次读取都在内存中校验获准对象，当前受控部署不提供超大文件分段存储适配、动态预览生成或 S3 直链。
- 按 `X-Request-ID` 核对审计表的记录编号、版次、操作、授权版本和结果。授权成功表示服务已验证交付资格，客户端收完所有字节仍取决于网络。

```sh
go test -race -mod=readonly -count=1 ./pkg/file-service/... ./cmd/auth-admin
```

在 NCraft 的 `go` 目录执行 `go test -race -mod=readonly -count=1 ./pkg/gokit/fileaccess`。验收覆盖拒绝未登记字段和能力、跨公司及专业项目、旧客户端绕行、真实生成客户端、预览与原件分权、链接回读、授权后更换记录、权限服务中断、损坏对象和撤回后的版本回放。
