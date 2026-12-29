# Armory IAM 第 3A 阶段组织与策略治理

[分阶段计划](Armory_身份与访问管理分阶段开发计划.md#delivery) · [治理协议](../../mojo/armory/auth/governance.mojo) · [目录](../../mojo/armory/auth/directory.mojo) · [接口清单](../../mojo/armory/auth/v1/authing.mojo) · [验收用例](../../service-go/pkg/authing-service/handlers/governance_test.go)

## 升级前核对

1. 备份身份库、现行角色和策略版本、未完成工作项、撤销记录与通知队列。停止不能识别新主体类型、部门范围和停用状态的旧实例。升级 API、控制台及全部授权执行端后才可开通新增能力。
2. 在 Armory 的 `service-go` 执行 `go run ./cmd/auth-admin --config "$CONFIG" --command migrate`。核对 `auth_directory_revision`、`auth_departure_notice`、`auth_policy_draft`、`auth_policy_revision` 和委派、绑定、策略新增列。已有员工、角色及有效版本保持原标识。
3. 旧环境首次快照前无法还原历史组织。迁移后请在维护窗口核对现有目录并保存，建立历史基准。目录维护、批量导入、离岗和提交组织调整均在同一事务保存快照。现有动作策略在更新前保留旧版，兼容创建、更新和新发布操作共同维护版本记录。旧版本没有可靠操作者信息时不补写操作者。

以下路径以 `/armory/auth/v1/` 为前缀。治理操作使用个人会话，应用会话和 PAT 不能替代。动作与数据限制分层生效。

## 组织和调任

| 入口 | 核对内容 |
|---|---|
| `POST directory:history` | 平台管理员传 `domain` 和 `at`，读取该时刻或之前最近一次组织快照。无历史记录时返回未找到 |
| `POST directory:managed` | 委派员工传空对象，按当前有效委派读取人员、岗位、任职和应用。本人目录 `me/directory` 提供有效委派 |
| `POST directory:preview_change` | 传组织操作，检查受影响员工、任职、角色、应用、连接和未交接工作项编号，取得 `version` |
| `POST directory:apply_change` | 使用同样参数、`version` 和非空 `reason`。服务在域锁内重新计算范围，冲突返回 409，成功返回 `changeId` |

平台管理员可提交以下操作。组织变更时应向员工和应用负责人说明变动范围及需要重新授予的权限。请勿在原因中填写口令、验证码或业务正文。

- `reorder` 要求 `targetId` 和 `sortOrder`，仅改变显示顺序。
- `merge` 要求来源 `departmentId` 与目标部门 `targetId`，同公司内移动下级部门、岗位和未结束的任职，停用原部门、原部门委派和对应准入。不能合并到自己或子树。不会将原部门的角色复制给目标部门。
- `transfer` 要求原任职 `assignmentId` 和目标岗位 `targetId`，`companyId` 始终是来源公司。同公司调任结束原任职并创建新任职。跨公司调任结束来源公司全部任职，创建新的员工档案和目标任职。若目标公司已有该用户有效员工档案，阻止重复建档。已在其他公司担任的无关职务不受影响。
- 合并和同公司调岗保守地收回受影响员工在该公司的个人授权、集合授权成员记录、委派、MCP 使用权、应用会话和待执行知识任务，使原业务资格过期。应用需复核资格并以更高修订号重新同步。跨公司调任以新的员工标识重新办理授权。
- 离岗和调任只释放 `claimed` 工作项，推进修订号，保留 `submitted` 的签名、结论和时间。`auth_departure_notice` 按变更号、员工、应用部署写入唯一记录。原有 `company_exit` 通知沿用同一变更号。外部应用消费时以记录 `id` 去重，业务处理落库成功后更新 `delivered_time`。本阶段不替外部应用执行任务重派。重复离岗或重放同一交接不能再次释放已经重新领取的事项。

示例请求先发至预览接口，提交时再带回预览返回的 `version`。

```json
{
  "kind": "transfer", "domain": "d1", "companyId": "A",
  "assignmentId": "employee-primary", "targetId": "review-position",
  "reason": "批准转岗"
}
```

## 委派与角色边界

- `organization` 可指定 `departmentId`，仅当 `includeDescendants=true` 时包括下级。部门级管理员可维护范围内的岗位和已有人员分工。开户、离岗和部门树维护须公司级或平台管理权限。不能替自己新增任职或改变自己在任岗位的可用性。
- `application` 固定应用、环境、公司和可转授角色列表，可再用部门缩小目标范围。不能超出任职、角色上限或授权给本人。跨部门兼职应显式指定获准任职。MCP 成员管理另核对该公司全部任职范围。
- `simulate` 仅授予指定应用与公司的试算能力，管理员也须另行取得。`audit_read`、`audit_export`、`audit_purge`、`risk` 逐项授予。管理委派只允许平台管理员向其他有效员工办理。
- 角色绑定支持 `user`、`employee`、`group`、`company`、`department` 和 `position`。仅部门主体可以包含下级。集合主体保存授予时有效的员工集合，同时每次访问核对当前成员关系、任职、应用准入与委派。人员新增及重新入职需要重新核对绑定。禁止通过自己编辑已获角色、关联策略或删除自身绑定来完成自批。

## 策略编辑、解释与回退

1. `POST policies:inspect` 传 `domain`、`kind`、`id`。`kind` 支持 `policy`、`role`、`group` 和 `resource`，返回引用标识，含待发布策略和已登记数据策略的依赖。策略返回按版本升序排列的 `revisions` 和单独的 `draft`。传入两个已发布版本 `revision`、`compareRevision` 可查差异字段。
2. `POST policies:revise` 传 `domain`、`id`、`operation`、`reason`、`revision` 和 `draftRevision`。后两项分别是已发布版本和草稿修订号，没有时为 0。`draft` 带 `policy` 并校验资源、动作、主体和条件，保存不影响现行授权。`publish` 使用刚核实的草稿。`disable` 停用生效策略。`rollback` 指定 `sourceRevision`，重新校验历史内容并以新版本发布。停用或回退前应先核对未发布草稿，成功后移除已核对的草稿。旧版本冲突须重新读取。
3. `POST policies:simulate` 传员工、公司、域、应用、环境、资源和动作。在已绑定的策略上可增加 `id` 和草稿 `revision` 比较拟发布结果。试算按目标员工当前条件返回命中策略和原因，不产生目标员工会话。受控资源仍要求数据策略，不得根据动作试算读取业务内容。
4. 兼容接口的直接动作策略更新仍需当前修订号，不能修改停用状态。旧客户端省略停用字段时无法恢复已停用的策略。历史记录不随回退或删除消失，旧策略编号禁止重新使用。回退程序前应停用新增入口，保留已撤销凭据、离岗记录、历史和交接回执，禁止旧实例忽略部门边界或停用状态。

## 复验

在 `service-go` 运行以下命令。

```sh
go test -mod=readonly -race -count=1 -run 'TestGovernance|TestDirectory|TestEmployment|TestArchive|TestRolesBindings|TestDelegatedGrants|TestOrganizationAuthority|TestPartTime|TestNoSelf|TestImportRollback' ./pkg/authing-service/handlers
```

验收覆盖双公司局部撤销、部门下级开关、角色和岗位绑定、调任预览过期、跨公司调任通知写入失败整批回滚、已签名事项保留、重复交接、独立试算、草稿冲突、版本差异、停用、回退和禁止自批。
