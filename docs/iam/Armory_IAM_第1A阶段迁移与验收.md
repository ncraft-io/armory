# Armory IAM 第 1A 阶段迁移与验收

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md) · [第 0 阶段迁移](Armory_IAM_第0阶段迁移与验收.md) · [目录协议](../../mojo/armory/auth/directory.mojo) · [管理接口](../../mojo/armory/auth/v1/authing.mojo) · [清单](../../service-go/iam/)

## 上线前先确认

**登记身份域立即启用企业准入。** 在该域内，个人登录会话不再直接授予业务数据访问。已登记的应用和有效任职必须同时匹配，旧的无范围绑定不再生效。没有登记身份域的旧部署仍可使用第 0 阶段无应用资源的授权路径。历史上已标注应用的资源必须先核实部署和环境。禁用域会拒绝登录和现有会话，不能将禁用作为回退手段。

1. 在隔离数据库副本上备份并核对现有账号、外部编号、组织、应用部署、资源、策略和绑定。先停旧写入。按第 0 阶段说明执行 `auth-admin --command migrate`。关闭自动迁移时也要升级表和列。新安装用 `bootstrap-admin` 初始化唯一的首位平台管理员，平台身份本身没有业务读权限。
2. Authing、File 和 Unitable 使用同一认证库、兼容的密钥配置以及本次 NCraft 代码。`service-go/go.mod` 使用相邻的 `../../ncraft/go`。本地以当前 Mojo 源码构建，不依赖全局 CLI 版本。管理入口为 Authing 同源的 `/armory/iam/`，无需另起前端服务。页面资源允许匿名读取，所有数据通过受保护的生成接口访问，会话仅放在页面内存。
3. 用平台账号在「组织与任职」登记身份域，ID 对应存量 `User.domain`。先创建公司根节点，再建部门和岗位。公司根的公司 ID 等于节点 ID，部门必须有同公司上级。员工以独立 ID 关联用户和公司，同一人可在不同公司任职，同名员工不会合并。任职使用同公司的有效部门和岗位，开始时间必填，结束时间可空，时间区间左闭右开。兼岗可并行，主岗或同岗位的任职不可重叠。
4. 在「应用与准入」登记部署。每个环境使用独立的应用 ID，指定同域负责人、受众和目标服务，例如 `armory.file.v1.File` 或 `armory.unitable.v1.Unitable`。环境、目标服务和受众不可就地改写。为公司、部门及下级、组或个人登记准入规则，均以公司为边界。通过已有资源接口将 `application` 和 `environment` 登记到具体资源，按原授权目录配置策略和角色。当前资源 ID 全局唯一，若两个部署使用相同规范资源 ID，须隔离资源目录，不能让两者共用同一条记录。
5. 在「授权范围」按公司、部门、员工和应用预览当前涉及的员工、任职、应用与角色，再调整组织或办理离岗。预览用于核对当前范围，完整历史调任及交接试算在后续阶段。新建角色绑定须指定公司和应用环境。个人绑定由服务端核实员工 ID，可限定任职。组绑定逐一核对当前成员并记录员工 ID，移出组即时失效，新成员和再入职员工须重新授权。更新绑定时省略由服务端产生的 `source` 和 `roleCeiling`。
6. 完成下述验收后再决定切换。需要回退时停止写入，保留审计及待投递记录，恢复匹配的数据库备份、服务、客户端和配置，隔离验证后再恢复流量。不要通过删除域记录恢复旧权限。

## 导入、验证与通知

在「账号与导入」逐批粘贴表格。列顺序为登录名、初始密码、姓名、邮箱、手机、公司 ID、外部员工编号。每批 1 到 100 行。使用可信终端并保护剪贴板。预检和提交均在服务端核对账号 ID、域内登录名、邮箱、手机号、公司内外部编号及重复行。`conflicts` 按 1 起始行号提供字段和原因，不含原文密码。仅有 `batchId` 时视为已提交。预检不占用编号，正式提交重新检查。每批使用独立事务，任一写入失败回滚该批账号、别名、员工、通知和审计。已成功批次不会随下一批失败撤销。

新账号通过激活会话设置密码，按配置绑定 TOTP。管理端可停用、锁定、解锁、恢复及归档。个人中心支持激活、资料和密码修改、查看联系方式状态及当前任职和可用应用。个人归档保留历史 ID，再入职须核实身份、分配新员工 ID 并重办任职与授权。公司离岗只处理对应员工，终止其有效任职、撤销对应会话和管理委派、停用该公司的个人准入，重试不会重复生成交接通知。

登录默认使用 ID 和登录名。新联系方式进入待验证，旧渠道收到变更通知任务。普通资料接口不可直接修改验证标志。域策略允许且运营人员已独立核实归属后，可在 `service-go` 下执行以下离线操作。文件应只含刚核实的联系方式，值必须与当前账号完全匹配。

```sh
go run ./cmd/auth-admin --command verify-contact --config "$CONFIG" \
  --user-id "$USER_ID" --contact-kind email --contact-file "$VERIFIED_CONTACT_FILE"
```

手机使用 `phone`。未核实时保持待验证。多个账号命中时须显式传递登录 `type`。`auth_notices` 存储激活、原渠道变更和公司离岗的投递任务，不存储密码、OTP 或 Token。激活任务优先使用邮箱，其次手机，缺少渠道则交运营人员。外部渠道须按通知 ID 幂等投递并更新 `delivered_at`，限制对目的地址的访问。当前没有邮件、短信或业务交接消费者，入队不能证明本人已收到。初始凭据需通过既有受控渠道交给本人。

## 应用会话与最小委派

- 先调用 `GET /armory/auth/v1/me/directory` 查看本人任职和准入。使用个人会话向 `POST /armory/auth/v1/directory/applications:enter` 提交 `{"employeeId":"A-alice","application":"files-prod","environment":"prod"}`。响应携带独立应用会话。认证和授权均检查当前关系，任职过期无需定时清理。刷新不改变该范围。应用会话不能用来管理目录、替换员工或申请其他应用。
- `organization` 仅可在被委派的公司维护部门、员工、岗位和任职及办理离岗，不能变更自身资格。`application` 委派仅在本人仍有有效任职和应用准入时生效。受托人通过 `create_binding` 提交 `delegationId`，只能分配指定范围内的角色和明确资源。不能自批、向含自己的组授权、跨公司或使用未实现的委派类别。只有平台管理员可登记委派。委派操作可通过 API 办理，管理页的全域视图只向平台管理员开放。
- 受控属性按应用、对象、字段登记权威来源、类型、是否多值、取值范围和版本。缺失处理只接受 `deny`。同一键不得直接改写类型或多值含义。业务事实由应用维护，后续阶段接入策略求值。
- NCraft 仅从已核验身份记录目标服务、受众和环境。`credential.ForwardHTTP` 返回新请求头，`ForwardGRPC` 替换出站 metadata，仅允许认证头和本地请求号。调用方须通过可信服务注册表选择相应端点。禁止将入站头整体透传给下游。

## 复验与清单

第 1A 阶段新增 16 个 Authing RPC 和 16 个 HTTP 绑定。Authing 为 55/60，Unitable 为 32/33，File 为 3/4，合计 90/97。Mojo 的 `@iam.protected` 开启清单生成。每个方法声明访问类别、凭据、执行要求及可选的旧 RPC 全名。`service-go/iam/*.json` 的 `version` 为清单格式版本。手写静态页面单独测试。当前仍由服务中间件执行校验，第 1B 阶段再接入自动装配和启动核对。

以下命令从 Armory 根目录执行。最后一条用于和留存的上版清单目录进行差异审查，路径使用绝对路径。第 0 阶段没有机器清单，首轮由入口脚本按冻结清单逐项比对。清单工具区分新增、移除、显式改名、绑定或要求变更、冲突及未映射，冲突或未映射返回非零。

```sh
python3 scripts/check-iam-phase0.py
python3 scripts/verify-iam-phase0.py
(cd service-go && go test -race -mod=readonly -count=1 ./pkg/authing ./pkg/authing-service/handlers ./cmd/auth-admin)
(cd ../ncraft/go && go test -race -mod=readonly -count=1 ./pkg/gokit/credential ./pkg/gokit/middleware ./pkg/gokit/transport/http ./pkg/ncraft/auth/jwt)
(cd ../../Mojo/mojo/go && go test -mod=readonly -count=1 ./pkg/compiler/mojo/mpm ./pkg/compiler/ncraft/... ./pkg/compiler/openapi/generator/... ./pkg/compiler/cmd/commander ./cmd/iam-diff ./pkg/mojo/http)
CURRENT_IAM="$PWD/service-go/iam"
(cd ../../Mojo/mojo/go && go run ./cmd/iam-diff "$PREVIOUS_IAM" "$CURRENT_IAM")
```

[目录验收测试](../../service-go/pkg/authing-service/handlers/directory_test.go)覆盖双公司、同岗不同员工、离岗幂等、再次入职、跨域、部门改挂、主岗重叠、兼职到期、委派上限、组授权、应用环境、归档、导入回滚和联系方式核验。[传输契约测试](../../service-go/pkg/authing-service/handlers/contract_test.go)使用生成的 HTTP 和 gRPC 客户端。数据库测试使用临时 SQLite，部署前还需在目标数据库副本核对 DDL、并发事务和现有数据。
