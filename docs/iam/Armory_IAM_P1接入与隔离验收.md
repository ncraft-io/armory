# Armory IAM P1 接入与隔离验收

[发布及回退基线](Armory_IAM_P0发布与投递演练.md) · [ArcKnowledge 原试点配置](Armory_IAM_第2C阶段迁移与验收.md) · [通道策略](Armory_IAM_第3A阶段认证通道与恢复.md) · [文件发布](Armory_IAM_第3B阶段文件应用接入.md)

## 版本与复验

| Go 模块 | 固定版本 |
|---|---|
| Mojo | `v0.1.1-0.20261229120918-44a769c0a4d6` |
| NCraft | `v0.0.0-20261229120659-3c05137541b1` |
| Armory API | `v0.0.0-20261229121001-f520b23e2ac3` |
| Armory 客户端 | `v0.0.0-20261229121032-2d1090c39a8e` |

在 Armory 根目录运行。生成验证需要 protoc 33.4、protoc-gen-go 1.32.0、protoc-gen-go-grpc 1.3.0 和 Go 1.26 以上。保持三个 Go 模块关闭工作区。任一生成文件变动都会导致校验失败，模型和文档也在检查范围内。[CI](../../.github/workflows/iam.yml) 在拉取请求或手动触发时复验，私有工作台跨仓测试留在本机。

```sh
export GOWORK=off
python3 scripts/verify-iam-phase0.py
ARMORY_IAM_CAPACITY=256 python3 scripts/verify-iam-p0.py --p1 --race
python3 scripts/verify-iam-postgres.py
```

如有配套 ArcKnowledge 源码，将 `ARC_SRC` 指向包含 `go.mod` 的 `src` 目录。PostgreSQL 验收要求普通用户可运行 16 以上的 `initdb`、`pg_ctl`，脚本在临时目录创建集群，仅开放私有 Unix 套接字，退出时关闭并清理。以下命令只使用合成修订、临时账号和本机服务。

```sh
python3 scripts/verify-iam-2c.py --arcknowledge "$ARC_SRC" --race
python3 scripts/verify-iam-postgres.py --arcknowledge "$ARC_SRC"
```

## 工作台与只读 MCP

按 2C 配置服务身份、员工范围、工具清单和发布清单。先备份 `state`。本地受控模式使用 `-iam <配置文件>` 或 `ARCKNOWLEDGE_IAM_CONFIG`，兼容 `-iam-pilot`。云端配置使用 `-config`，其中 `armory_iam` 对象沿用本地受控配置，去掉 `content`。指定顶层 `organization`、`database`、回环 `address` 和完整 HTTPS `origin`。反向代理保留 Host，外部只能访问受控进程。禁用对旧站点、原件目录和管理端的直接路由。未配置 IAM 的旧部署仍保持原行为，切换前必须核对进程启动参数。

- `/workbench` 和 `/login` 引导至统一查阅页。`/api/preview/search` 只接收 `query`，使用人工查阅权限。`/mcp` 与 `/arcknowledge/mcp` 共享只读权限、连接确认和撤销检查。旧的管理、裸文件和登录接口未挂载。编辑、加工和管理继续使用隔离的管理部署。
- 先按组织、项目、专业、版本、许可和模型范围筛选，再校验 PostgreSQL 已提交修订、节点索引及原件。`originals` 指向含 `<sha256>.pdf` 的只读 artifacts 目录，`revision` 使用修订 UUID。被替换、过期、未提交、索引不一致的修订无法进入查阅结果。单修订清单上限 32 MiB。检索在已授权修订内排序，大规模目录还需单独实测。
- `state` 使用独立持久化 SQLite 文件，每个文件只由一个实例写。发布任务最多 8 个，短期委托加密保存，最长 5 分钟，重启后复查认领和提交权限。完成或明确失败后出队，回执按请求 ID 去重。失联时用同一请求 ID 和有效预览重试。轮换 `ARCKNOWLEDGE_ARMORY_KEY` 前先排空任务，密钥不符的有效任务会阻止启动。

## 验证码通道

在 `authing.channels` 中保留已有风控与限额。每项都要指定 `ttlSeconds`、`minIntervalSeconds`、`hourlyLimit` 和 `totalPerHour`。直接适配使用固定 HTTPS 地址，不能填写 `endpoint`。密钥只从命名环境变量读取。

| 通道 | 必填映射 | 模板与受理条件 |
|---|---|---|
| `sms` / `twilio` | `accountEnv` 指向 AC 账号，`tokenEnv` 指向 Auth Token，`from` 为 MG 服务 SID，`template` 为 HX 内容 SID | 变量 `1` 传验证码。HTTP 201 且含消息 SID 和受理状态 |
| `email` / `sendgrid` | `from` 为已验证的发件地址，`tokenEnv` 指向 API Key，`template` 为 d- 动态模板 ID | 变量 `code`、`ttlSeconds`。HTTP 202 |

参考 [Twilio Messages](https://www.twilio.com/docs/messaging/api/message-resource) 和 [SendGrid Mail Send](https://www.twilio.com/docs/sendgrid/api-reference/mail-send/mail-send)。本机测试替换 HTTP 传输层，模拟受理、重定向、限流及失败。受理只表示服务商接受请求。实际到达、发件域名、签名与模板审核仍需在获授权的测试环境验收。超时不自动重发，故障时保留已有可用认证因子。

## PostgreSQL 业务数据与对象存储

- `dataDB.dbs` 中对应业务库使用 `driver: postgres` 和该库专用 DSN。认证库仍使用 SQLite。限定 public 普通表、单列 id 主键和登记字段。字符串集合用 JSONB 数组，时间用 UTC 秒精度文本。读操作使用可重复读快照，写操作检查组织、审批字段和版本，并在业务提交前重新确认权限。视图、继承、分区、生成列、行级安全策略或写入触发器不在适配范围。拒绝时勿回退到任意 SQL。跨库写入没有分布式提交保证，发生提交结果不明时先核对主键与版本。
- `file.provider` 继续使用 `records`。将原 `file.records.root` 替换成 `file.records.objects`，指定 `vendor` 为 `minio` 或 `s3`，提供 HTTPS `endpoint`、`region`、`bucketName` 和非空专用 `prefix`。仅允许读已存在的对象，禁用建桶和写入。只通过 `AWS_ACCESS_KEY_ID`、`AWS_SECRET_ACCESS_KEY` 和可选的 `AWS_SESSION_TOKEN` 注入只读权限。只有本机回环模拟端可以用 HTTP。
- 动态预览在记录中声明 `previewRegion`，使用 `x`、`y`、`width`、`height` 像素坐标。发布人用 NCraft `fileaccess.RenderPreview` 计算并审核结果，将 PNG 的 `sha256`、`size` 和 `mediaType` 写入 `preview`。允许 PNG/JPEG 原件，单件最多 32 MiB、1600 万像素，裁剪边长至多 2048 像素，不能覆盖整个原件。只需存放原件，客户端不能指定裁剪框。摘要不符、撤权或记录换版均拒绝交付。保留独立预览件时不配置 `previewRegion`。

## 运维与故障演练

[示例限额](../../deploy/iam/operations.example.yml) 按账号、应用、连接每分钟计数。零表示停用该维度，已有部署不会自动启用新限制。按业务流量调整后灰度，配置指纹变化要安排重新登录。压测面向真实鉴权后的 GetMySessions 端点，8 路并发、32 至 10000 个请求，账号限额设为请求数的一半。记录成功数、限流数、吞吐及 P50/P95/P99。跨分钟时计数器重置。此结果只用于本机回归。

内网采集服务 `/metrics`。另每分钟用 `auth-admin` 生成队列快照。将 `TEXTFILE_DIR` 指向 node_exporter 的专用采集目录，配置文件仅授予运维账号读取权限。失败时保留上一份快照让陈旧告警生效。

```sh
set -eu
tmp=$(mktemp "$TEXTFILE_DIR/armory.XXXXXX")
trap 'rm -f "$tmp"' EXIT
./auth-admin --config "$CONFIG" --command delivery-metrics > "$tmp"
chmod 0640 "$tmp"
mv "$tmp" "$TEXTFILE_DIR/armory.prom"
```

部署前执行 `promtool check rules deploy/iam/alerts.yml` 并按环境调整[告警规则](../../deploy/iam/alerts.yml)。为每个采集目标另配存活检测。指标只按接口、结果、通道和队列聚合。`company_exit` 是等待各部署回执的离岗汇总。汇总滞后时检查部署明细和旧数据的核对状态，不能直接重发汇总。

| 演练场景 | 通过条件与处置 |
|---|---|
| 丢失回执、租约超时、消费者重启 | 保留待投递记录，按原 ID 重试。先查 `delivery-status` 与接收方回执，按 P0 手册恢复 |
| 鉴权服务中断、权限变化、发布写入失败 | 不交付旧引用或未确认结果。恢复后重新验权，检查任务审计和唯一回执 |
| 通道拒绝、限流或超时 | 未受理的验证码不可用。检查模板、额度和服务商状态，不记录目标或验证码 |
| 错误版本、对象损坏、索引漂移 | 拒绝交付。核对摘要、登记字段与原件，重新发布递增版本，不绕过校验 |

回退时先暂停新流量与任务，保留状态库、回执及审计。恢复匹配版本的服务、策略和只读存储配置。新格式记录与旧进程不兼容时保持入口关闭，禁止直接切回未受控的工作台或静态文件服务。
