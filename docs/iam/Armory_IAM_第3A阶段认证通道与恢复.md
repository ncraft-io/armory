# Armory IAM 第 3A 阶段认证通道与恢复

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md#delivery) · [认证协议](../../mojo/armory/auth/authentication.mojo) · [通道协议](../../mojo/armory/auth/channels.mojo) · [通道实现](../../service-go/pkg/authing/channels.go) · [验收用例](../../service-go/pkg/authing-service/handlers/channels_test.go)

## 部署顺序

1. 升级同一认证域下的所有实例及 NCraft 配额实现。先备份认证库与配置，在 `service-go` 用 `go run ./cmd/auth-admin --config "$CONFIG" --command migrate` 迁移。检查 `auth_flows`、`auth_sessions` 的新增字段和 `auth_known_devices`、`auth_recovery_codes`、`auth_security_codes`、`auth_deliveries`、`ncraft_credential_quota`。关闭旧签发、个人资料写入和管理员代改密码入口后再切换。
2. 默认为原有密码与 TOTP 策略，未配置发送通道时不发送。包括旧版登录在内的所有请求均遵守适用的认证下限。配置指纹变化会使旧会话和未完成的流程失效。先核对人群的可用方式，安排验证器绑定及备用恢复码，再开启新设备、异常登录、管理员 MFA 等要求。对已经激活且缺少合规方式的用户，只能经恢复流程重新绑定，不能自动降级。
3. 在 `authing` 下按需合并以下字段。通道服务商使用组织控制的 HTTPS 中继，密钥仅通过 `tokenEnv` 指向的环境变量注入。地址和模板均为示例，须替换。中继不得记录请求、响应正文或鉴权头。

```yaml
authing:
  channels:
    - name: sms
      provider: company
      template: verify-phone
      endpoint: https://relay.example.invalid/v1/send
      tokenEnv: ARMORY_SMS_RELAY_KEY
      ttlSeconds: 180
      minIntervalSeconds: 60
      hourlyLimit: 5
      totalPerHour: 1000
    - name: email
      provider: company
      template: verify-email
      endpoint: https://relay.example.invalid/v1/send
      tokenEnv: ARMORY_EMAIL_RELAY_KEY
      ttlSeconds: 180
      minIntervalSeconds: 60
      hourlyLimit: 5
      totalPerHour: 1000
  risk:
    adminTOTP: true
    newDeviceTOTP: true
    failuresTOTP: 2
    maxFailures: 5
    lockSeconds: 900
    deviceSeconds: 604800
    reauthenticateSeconds: 3600
    passwordSMS: false
  smsApplications: []
```

| 配置 | 行为 |
|---|---|
| `ttlSeconds`、`minIntervalSeconds` | 验证码期限 30–600 秒，且不得超过流程剩余时间。两次发送至少间隔 1 秒，间隔须小于码的有效期 |
| `hourlyLimit`、`totalPerHour` | 每通道按账号和送达地址分别限流，另按应用以及通道总量计数。使用认证数据库中共享的 NCraft 固定小时窗口，服务商失败也计入次数 |
| `maxFailures`、`lockSeconds` | 默认 5 次、900 秒，允许 1–5 次和 1–86400 秒。重发不重置流程或账号累计失败次数。登录及追加验证共享账号失败记录 |
| `failuresTOTP` | 0 表示关闭。启用值须低于锁定阈值。达到阈值发出风险通知，要求额外 TOTP，登录完成前再次核验 |
| `newDeviceTOTP`、`deviceSeconds` | 新设备必须完成密码及 TOTP。强认证后签发随机识别凭证，服务端只存摘要，默认 7 天，允许 60 秒至 30 天。设备名称只用于显示。新设备和锁定通知进入 `auth_notices` |
| `reauthenticateSeconds` | 0 表示沿用会话有效期。可设 30–86400 秒。轮换会话不能延长原始认证时间 |
| `passwordSMS` | 开启后对符合密码登录条件的员工追加已验证手机号的短信码，已绑定 TOTP 时可改用 TOTP。平台或策略指定 TOTP 时不允许改用短信。邮件仅核实地址 |
| `smsApplications` | 仅在平台允许普通密码、未要求密码加短信、无冲突的密码规则且域、应用、环境精确匹配时可单独使用短信。管理员、无有效员工、未验证手机号或风险升级时禁止。必须显式给出 `domain`、`application`、`environment`，默认空清单 |

中继接收 `POST` JSON，字段为 `id`、`provider`、`channel`、`template`、`purpose`、`destination`、`code`、`ttlSeconds`，鉴权为 Bearer。禁止重定向，超时 5 秒。中继应按 `id` 去重。2xx 表示中继受理，最终到达用户设备需运营方另核。其余结果拒绝使用新码。发送记录只保留标识、通道、用途、服务商、时间和状态。发送前先作废旧码，送达后仅允许最新一代生效，延迟响应无法恢复旧码。匿名单短信入口不暴露用户是否存在，已通过初验的入口区分限流和发送故障。中继不可用时，客户端只能改用同等或更强的已绑定选项，或进入受控恢复。

## 客户端与恢复边界

所有路径均以 `/armory/auth/v1/` 开头。敏感信息只在受保护的请求或响应正文传递。个人安全操作第一步用本人个人会话和一次性追加证明，后续认证流程使用独立的 `flowId`，不携带会话、PAT 或任务令牌。

- `authentication:begin` 默认密码，明确允许单短信的应用可传 `method=sms` 及 `application`、`environment`、`employeeId`。返回的 `methods` 表示本阶段可选途径。`deviceToken` 可随下一次发起请求提交，控制台仅在当前页面内存保留。凭据不能单独访问业务资源。实际强度为 `password`、`password_totp`、`password_sms` 或 `sms`。
- 仅当 `nextFactor` 为 `sms` 或 `email` 时向 `authentication:send_code` 提交 `flowId` 和 `channel`。使用最新收到的八位码调用 `authentication:verify`。邮件、短信及 TOTP 不能跨用途使用。重发、验证、完成、换机和恢复均禁止无条件自动重试。
- 个人安全入口 `me/security:begin` 使用 `security_factor` 追加证明，`target` 等于 `verify_email`、`verify_phone`、`replace_totp` 或 `remove_totp`。核对现有地址时服务端取值。已验证手机号不能直接修改或清空。更换手机时在开始、发码、完成三次请求传相同的新 `destination`，中间状态只存带密钥的地址摘要。完成前旧手机号保持有效。提交时再次核对原号码和唯一性，新号生效同时通知原号码，撤销原会话、设备识别、旧恢复凭据和个人令牌。
- 绑定或换机只返回一次新二维码，先验证新设备动态码，再调用 `authentication:complete`，原绑定在完成前有效。已绑定的用户更改验证方式、领取恢复码或办理人工核验必须验证原 TOTP。管理员、强制 TOTP 或依赖新设备及风险升级策略时不能直接解绑。换机、解绑均撤销会话和个人凭据。
- `me/security:recovery_codes` 使用 `issue_recovery_codes` 追加证明，目标为本人 ID。返回 8 个一次性恢复码，1 年有效，重新生成后旧组全部失效。管理员无法查看。人工核验由同域平台管理员对已核实的普通员工办理。`recovery:approve` 使用 `approve_recovery` 追加证明，目标为 `用户ID@工单编号`。工单编号限 8–96 位字母、数字、下划线或短横线。人工证据在受控工单系统保管，Armory 仅关联工单编号。返回一枚 10 分钟有效的独立凭证，应通过核实后的安全渠道交给本人。管理员不能通过旧改密接口直接指定他人的正式密码。
- 恢复时 `purpose=recovery`，`method=recovery_code` 或 `manual`。首次核验成功即消费凭证、撤销受影响的会话与委托并发出通知。按要求扫描新的 TOTP 二维码，验证后用 `authentication:complete` 提交 `newPassword`。完成后不签发会话，必须重新登录。管理员锁定、停用、已失效流程或旧码不能被恢复绕过。
- 回退时隔离旧实例，保留撤销、已消费凭据及配额记录，核对操作审计和通知。不能把备份中的旧身份状态、手机号或令牌直接恢复为有效。

## 本地复验

```sh
cd service-go
go test -race -count=1 -run 'TestChannel|TestFlowState|TestOTPConsumed|TestEnrollmentAndRecovery|TestSensitive|TestGeneratedClients|TestAgent|TestStepUp|TestKnowledgeTrust' ./pkg/authing-service/handlers
```

测试使用临时 SQLite 和注入式 `CodeSender`，不向真实号码或邮箱投递。覆盖重发累计失败、限流、过期、通道不可用、强度下限、单短信应用范围、跨用途拒绝、并发消费、换号前后旧会话与 PAT 失效、新设备、工单及一次性恢复、换机、锁定和 HTTP/gRPC 敏感错误。接入实际服务商后还需在获授权的测试目标上验证受理、真实送达、延迟及退信。
