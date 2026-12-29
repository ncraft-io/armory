# Armory IAM 第 2C 阶段迁移与验收

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md#delivery) · [2A 与 2B 基线](Armory_IAM_第2A与2B阶段迁移与验收.md) · [服务契约](../../mojo/armory/auth/knowledge.mojo) · [授权实现](../../service-go/pkg/authing/knowledge.go) · [联合用例](../../service-go/pkg/authing-service/handlers/knowledge_joint_test.go)

## 先复验联合试点

在 Armory 根目录执行。`ARCKNOWLEDGE_SRC` 指向[独立 ArcKnowledge 仓库](https://git.xddigital.cn/xd/arcknowledge.git)中包含 `go.mod` 和 `service-go/cmd/api` 的 `src` 目录。ArcKnowledge 沿用原有 Go 模块标识。需要本机 Go、CGO、SQLite 驱动以及已固定版本的 Mojo 和 NCraft 模块。

```sh
python3 scripts/verify-iam-phase0.py
python3 scripts/verify-iam-2c.py --arcknowledge "$ARCKNOWLEDGE_SRC" --race
```

第一条在临时副本重建 Mojo、检查授权清单、比较生成结果并验证 Armory 三个 Go 模块。2C 交付时有 121 个 RPC、128 个 HTTP 绑定。后续清单和依赖版本见[3A 与 3B 迁移与验收](Armory_IAM_第3A与3B阶段迁移与验收.md)。第二条构建实际 ArcKnowledge API，启动本机回环服务，用 Armory 生成的 HTTP 路由和独立 SQLite 库验证。测试只用[共享样例](../../service-go/pkg/unitable-service/handlers/testdata/standards-cases.json)和临时原件。单独运行 `go test ./...` 时，未指定 `ARCKNOWLEDGE_API_BIN` 会跳过跨进程用例。

| 验收项 | 预期结果 |
|---|---|
| T09、T10　开通、确认、轮换和撤销 | 未确认不能调用，查看范围不会确认。新代次须单独确认。单撤不影响另一条，收回再开通后原凭据均失效 |
| T19　结构专业，项目 P | 人工查甲、乙、丁。两条独立连接分别查甲、丁。再限目录工具及丁，只能查丁。戊的“通用”主专业不参与授权 |
| T19　工具和用途 | 八项均经发现和直接调用验证。明确禁止表格后，发现只列七项，直接查表被拒。PAT 不能发布或换员工会话 |
| T20　资料及身份变化 | 引用不得跨通道、连接或代次。模型许可撤回、任职结束、资格变更和清单回退均不能通过旧引用回读。排序期间变更授权须丢弃本次结果 |
| T21　故障与重试 | 授权中断返回 503。写回前失联和两次写入失败均无回执。每次领取和写回均重核，恢复后同一请求只产生一份回执 |
| T22　追溯 | 通过请求号核对乙的 `model_not_permitted`，检查状态库中没有问题、条文正文、声明正文、个人令牌、会话令牌或服务密钥 |

## 启用顺序

1. 备份认证库与应用状态，先完成 2A 和 2B 迁移。停用试点旧入口。以本批次 Mojo 重新生成 API 和服务，配套升级 NCraft。Mojo 只允许在 `delegated` 下使用 `task` 凭据，NCraft 分开核验会话、PAT、任务和调用方服务证明。旧服务不能解释新增标记。
2. 为 ArcKnowledge 新登记一个应用部署。下例使用域 `d1`、应用 `docs`、环境 `prod`、受众 `files`，服务固定为 `arcknowledge.v1.Knowledge`。若已有同名部署，请使用独立应用编号并同步替换所有示例。不要改用旧试连令牌。配置员工、公司、有效任职及应用准入。
3. 为该部署独立生成高熵随机服务密钥，例如 32 个随机字节的十六进制编码。只向 ArcKnowledge 注入环境变量 `ARCKNOWLEDGE_ARMORY_KEY`。Armory 仅保存该字符串的 SHA-256 小写十六进制摘要，计算时不带换行。不得复用 JWT 密钥、用户密码或个人凭据。禁用代理对认证头和请求响应正文的记录。
4. 在 [authing.yaml](../../service-go/configs/authing.yaml) 的 `authing` 下配置部署。`knowledge` 默认空，每个应用只登记一次。涉及配置指纹变化时安排重新登录。

```yaml
authing:
  knowledge:
    - domain: d1
      application: docs
      environment: prod
      audience: files
      serviceDigest: "<替换为服务密钥的 64 位十六进制摘要>"
```

5. 在 Armory 的 `service-go` 运行下列命令。核对 `auth_agent_tokens.ceiling`、`auth_knowledge_tasks`、原有 MCP 成员及资格表。`SNAPSHOT` 格式沿用 [2B 资格导入](Armory_IAM_第2A与2B阶段迁移与验收.md#2b-受控查询)，按当前应用提供有期限、递增修订号的员工专业与项目。该文件来自受信业务来源。

```sh
go run ./cmd/auth-admin --config "$CONFIG" --command migrate
go run ./cmd/auth-admin --config "$CONFIG" --command sync-qualifications --qualification-file "$SNAPSHOT"
```

6. 以 `system:knowledge.docs` 登记 `system` 资源，归属上述应用和环境。登记 `read`、`search`、`mcp`、`publish` 及下表八个工具名。通过角色、策略和公司范围绑定分配必需动作。所有查阅要求 `read` 及相应工具，搜索类还需 `search`。委托另需 `mcp` 和有效 MCP 成员授权。预览与发布只授予具备目录查阅资格的发布人员，另需 `publish`。显式拒绝优先。
7. 管理员在同一入口的「MCP 授权」预览影响，追加验证后开通。员工在「我的 MCP」创建独立连接，可选更窄的工具、项目和版次。凭据仅展示一次。保存后点击「确认连接」，按代次用本人应用会话确认。查看范围可区分待确认、停用、无资料和当前可用范围。重新签发不得扩大原上限。收回授权由 Armory 撤销全部对应代次，ArcKnowledge 的历史连接记录不能单独放行。

## ArcKnowledge 部署

使用既有 `service-go/cmd/api` 的 `-iam-pilot` 选项。只允许回环监听，独立于旧工作台、云端模式、文件服务器和批处理入口。仅在受控本机使用，Armory 地址限 HTTPS 或本机回环 HTTP。不向外网暴露。网页打开 `http://127.0.0.1:8090/armory/iam/`，选择「员工工作台」和知识库应用。旧接口、云端生产索引和本地 stdio 适配器不在本试点内。

```sh
cd "$ARCKNOWLEDGE_SRC"
go run ./service-go/cmd/api -iam-pilot "$PILOT_CONFIG" -addr 127.0.0.1:8090
```

`PILOT_CONFIG` 示例。请用实际目录和服务地址替换示例值，状态库独占，原件与内容库仅授予只读权限。

```json
{
  "armory": "http://127.0.0.1:8080",
  "domain": "d1", "application": "docs", "environment": "prod", "audience": "files",
  "content": "/srv/knowledge/content.sqlite",
  "originals": "/srv/knowledge/originals",
  "manifest": "/srv/knowledge/manifest.json",
  "state": "/srv/knowledge/private/pilot.sqlite",
  "tools": ["search_standard","search_basis","search_table","read_basis",
            "trace_basis","get_original_page","compare_editions","verify_basis"]
}
```

内容库采用 ArcKnowledge 的 `revision`、`node` 结构，`PRAGMA user_version` 为 1 或 2。`revision.source_path` 相对于原件根目录。清单由发布方维护，采用同目录原子换文件。各版次 ID 与修订 ID 各自唯一，须与内容库的来源摘要、内容摘要和实际原件大小、指纹相符。任何变动均递增 `version`，同版本改写或回退返回 409。下例中的文件摘要须替换为真实值。

```json
{
  "version": 1, "domain": "d1", "application": "docs", "environment": "prod", "audience": "files",
  "required": ["1"],
  "editions": [{
    "id": "1", "number": "GB 001-2021", "edition": "2021", "title": "甲",
    "discipline": "结构", "applicableDisciplines": ["structure"],
    "companyId": "A", "projectId": "P", "revision": "r1",
    "sourceSHA256": "<原件摘要>", "contentSHA256": "<内容库修订摘要>",
    "licensed": true, "current": true, "modelAllowed": true,
    "expiresAt": "2030-01-01T00:00:00Z"
  }]
}
```

### 查阅与调用

工作台向 `POST /arcknowledge/workbench` 传 `{}` 发现工具，以 `{"name":"search_basis","arguments":{"query":"关键词"}}` 查阅。受控 Agent 向 `POST /arcknowledge/mcp` 发 JSON-RPC 请求，使用 `Authorization: Bearer <个人令牌>`，由客户端从私有存储注入。支持初始化、初始化通知、心跳、`tools/list`、`tools/call`。以实际发现返回的 `inputSchema` 为准。这个试点使用专用 PAT，不提供 OAuth 发现或同意流程。

| 工具 | 参数及返回边界 |
|---|---|
| `search_standard` | `query` 查可见目录、数量，最多列出 30 项 |
| `search_basis`、`search_table` | `query` 查条文与表格，在可见修订内按文本匹配与字符二元组余弦相似度排序，最多 8 项 |
| `read_basis`、`trace_basis` | `citationId` 回读原文或列出同一可见修订内的关联候选 |
| `get_original_page` | `citationId` 返回原件指纹、页码和区域，不提供整件下载 |
| `compare_editions` | `left`、`right` 为同一标准不同版次的同号依据引用 |
| `verify_basis` | `items` 每项含 `id`、`claim`、`citationIds`，仅核对当前引用可读性，语义支持和项目采用另行核实 |

公司、项目、适用专业交集、来源、有效期与版本共同限定召回。主专业和“通用”均不授予资格。模型处理还需逐版明确允许，并取当前权限、签发上限、确认范围、部署工具和用途的交集。先选修订再读节点，返回前重取当前授权并复核清单。服务失联时不使用旧结果。单进程缓存仅保存节点标识，期限 1 分钟。引用包含内容指纹和可见范围绑定，期限 10 分钟，重启失效。

### 确认、发布与审计

- `POST /arcknowledge/connections` 传 `connectionId` 和 `generation`，可加 `inspectOnly: true` 只读查询。应用只保存标识、绑定摘要和收窄范围。每次请求均须由 Armory 核验本人凭据及部署证明。仅在服务间调用 `/armory/auth/v1/knowledge:resolve_knowledge`、`resolve_knowledge_agent`、`delegate_knowledge_task`、`resolve_knowledge_task`。
- `POST /arcknowledge/preview` 传 `{}`，仅列出 `required` 中当前可见的版次。`POST /arcknowledge/publish` 带独立 `requestId` 与本次返回的 `preview`，清单缺项整单拒绝，预览过期需重算。从预览到签发期间授权版本变化时拒绝入队。进程内队列最多等待 8 项，单个工作协程仅持有针对该决定的五分钟委托。领取、写回以及写失败后的一次重试均重新判定。HTTP 请求等待回执，重启会丢失未写回的排队任务，调用方可重新预览并以原请求号重提。同员工同请求号同目标重放原回执，不同目标冲突。试点将正式发布决定及署名写入 `knowledge_receipt`，不执行云端入库、项目采用或外部发布。
- 客户端保留 `X-Request-ID`。授权人员按 `knowledge_access.request_id` 关联 `knowledge_exclusion` 中的版次和排除原因，结合 `armory_request`、`check_request` 回查 Armory。只给授权人员开放状态库。不要采集问题、资料正文、服务密钥及原始令牌。
- 401 表示凭据不适用或失效，403 表示无权、未确认或引用失效，409 要求重新取得当前结果，503 表示依赖不可用。回退时先停试点并关闭入口，保留撤销、清单版本、回执与审计。修正清单须发布更高版本。禁止用旧服务、旧快照或未过滤索引替代当前判定。
