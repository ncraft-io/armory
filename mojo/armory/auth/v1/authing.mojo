/// 权限管理服务
@iam.protected
interface Authing {
    /// 创建用户
    @entity("User")
    @http.post("/armory/auth/v1/users")
    @http.post("/armory/auth/v1/domains/{domain}/users")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.create_user")
    create_user(domain: String @1
                user: User @2 @http.body) -> User

    /// 批量创建用户，任一失败整体回滚。
    @entity("User")
    @http.post("/armory/auth/v1/users:batch")
    @http.post("/armory/auth/v1/domains/{domain}/users:batch")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.batch_create_users")
    batch_create_users(domain: String @1
                       users: [User] @2 @http.body) -> [User]

    /// 更新用户
    @entity("User")
    @http.put("/armory/auth/v1/users/{id}")
    @http.put("/armory/auth/v1/domains/{domain}/users/{id}")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.update_user")
    update_user(domain: String @1
                id: String @2
                user: User @3 @http.body)

    /// 激活用户
    @http.post("/armory/auth/v1/activations")
    @iam.renamed_from("/armory.auth.v1.Authing/active_user")
    @iam.access("flow")
    @iam.credential("activation")
    @iam.requirement("auth.activate_account")
    activate_account(input: ActivateAccountInput @1 @http.body) -> LogonUser

    /// 获取用户
    @entity("User")
    @http.get("/armory/auth/v1/users/{id}")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.get_user")
    get_user(id: String @1) -> User

    /// 查询用户
    @entity("User")
    @http.get("/armory/auth/v1/users")
    @http.get("/armory/auth/v1/domains/{domain}/users")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_user")
    list_user(domain: String @1) -> [User]

    /// 删除用户
    @entity("User")
    @http.delete("/armory/auth/v1/users/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_user")
    delete_user(id: String @1)

    /// 变更用户密码
    @http.post("/armory/auth/v1/password_changes")
    @iam.renamed_from("/armory.auth.v1.Authing/update_password")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.change_password")
    change_password(input: ChangePasswordInput @1 @http.body)

    /// 用户登录
    @http.post("/armory/auth/v1/sessions")
    @iam.renamed_from("/armory.auth.v1.Authing/login")
    @iam.access("public")
    @iam.credential("none")
    @iam.requirement("auth.sign_in")
    sign_in(input: SignInInput @1 @http.body) -> LogonUser

    /// 用户登出
    @entity("User")
    @http.post("/armory/auth/v1/users:logout")
    @http.post("/armory/auth/v1/domains/{domain}/users:logout")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.logout")
    logout(user: String @1) //< user可以是用户ID，name, mail等唯一性字段

    /// 管理员设置禁用和锁定状态，同时撤销全部会话。
    @http.put("/armory/auth/v1/users/{id}/status")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.set_user_status")
    set_user_status(id: String @1, disabled: Bool @2, locked: Bool @3) -> User

    /// 轮换当前访问会话，旧 Token 随即失效。
    @http.post("/armory/auth/v1/sessions:refresh")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.refresh_session")
    refresh_session() -> LogonUser

    /// 当前用户身份。
    @http.get("/armory/auth/v1/me")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.get_current_user")
    get_current_user() -> User

    /// 判断当前用户权限；不能通过传入其他用户冒充身份。
    @http.post("/armory/auth/v1/access:check")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.check_access")
    check_access(resource: String @1, action: String @2) -> AccessDecision

    /// 创建角色（平台管理员）。
    @http.post("/armory/auth/v1/roles")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.create_role")
    create_role(role: Role @1 @http.body) -> Role

    /// 更新角色（平台管理员）。
    @http.put("/armory/auth/v1/roles/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.update_role")
    update_role(id: String @1, role: Role @2 @http.body) -> Role

    /// 查询角色（平台管理员）。
    @http.get("/armory/auth/v1/roles/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_role")
    get_role(id: String @1) -> Role

    /// 查询角色（平台管理员）。
    @http.get("/armory/auth/v1/roles")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_roles")
    list_roles(domain: String @1) -> [Role]

    /// 删除角色（平台管理员）。
    @http.delete("/armory/auth/v1/roles/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_role")
    delete_role(id: String @1)

    /// 创建策略（平台管理员）。
    @http.post("/armory/auth/v1/policies")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.create_policy")
    create_policy(policy: Policy @1 @http.body) -> Policy

    /// 更新策略（平台管理员）。
    @http.put("/armory/auth/v1/policies/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.update_policy")
    update_policy(id: String @1, policy: Policy @2 @http.body) -> Policy

    /// 查询策略（平台管理员）。
    @http.get("/armory/auth/v1/policies/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_policy")
    get_policy(id: String @1) -> Policy

    /// 查询策略（平台管理员）。
    @http.get("/armory/auth/v1/policies")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_policies")
    list_policies(domain: String @1) -> [Policy]

    /// 删除策略（平台管理员）。
    @http.delete("/armory/auth/v1/policies/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_policy")
    delete_policy(id: String @1)

    /// 创建角色绑定（平台管理员）。
    @http.post("/armory/auth/v1/bindings")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.create_binding")
    create_binding(binding: Binding @1 @http.body) -> Binding

    /// 更新角色绑定（平台管理员）。
    @http.put("/armory/auth/v1/bindings/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.update_binding")
    update_binding(id: String @1, binding: Binding @2 @http.body) -> Binding

    /// 查询角色绑定（平台管理员）。
    @http.get("/armory/auth/v1/bindings/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_binding")
    get_binding(id: String @1) -> Binding

    /// 查询角色绑定（平台管理员）。
    @http.get("/armory/auth/v1/bindings")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_bindings")
    list_bindings(domain: String @1) -> [Binding]

    /// 删除角色绑定（平台管理员）。
    @http.delete("/armory/auth/v1/bindings/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_binding")
    delete_binding(id: String @1)

    /// 创建资源目录（平台管理员）。
    @http.post("/armory/auth/v1/resources")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.create_resource")
    create_resource(resource: Resource @1 @http.body) -> Resource

    /// 更新资源目录（平台管理员）。
    @http.put("/armory/auth/v1/resources/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.update_resource")
    update_resource(id: String @1, resource: Resource @2 @http.body) -> Resource

    /// 查询资源目录（平台管理员）。
    @http.get("/armory/auth/v1/resources/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_resource")
    get_resource(id: String @1) -> Resource

    /// 查询资源目录（平台管理员）。
    @http.get("/armory/auth/v1/resources")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_resources")
    list_resources(domain: String @1) -> [Resource]

    /// 删除资源目录（平台管理员）。
    @http.delete("/armory/auth/v1/resources/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_resource")
    delete_resource(id: String @1)

    /// 创建用户组（平台管理员）。
    @http.post("/armory/auth/v1/groups")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.create_group")
    create_group(group: Group @1 @http.body) -> Group

    /// 更新用户组（平台管理员）。
    @http.put("/armory/auth/v1/groups/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.update_group")
    update_group(id: String @1, group: Group @2 @http.body) -> Group

    /// 查询用户组（平台管理员）。
    @http.get("/armory/auth/v1/groups/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_group")
    get_group(id: String @1) -> Group

    /// 查询用户组（平台管理员）。
    @http.get("/armory/auth/v1/groups")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.list_groups")
    list_groups(domain: String @1) -> [Group]

    /// 删除用户组（平台管理员）。
    @http.delete("/armory/auth/v1/groups/{id}")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.delete_group")
    delete_group(id: String @1)

    /// 登记或更新身份域与已验证登录别名策略
    @http.post("/armory/auth/v1/directory/domains:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_identity_domain")
    save_identity_domain(input: IdentityDomain @1 @http.body) -> IdentityDomain

    /// 登记或更新组织节点，company 为公司根，department 为部门
    @http.post("/armory/auth/v1/directory/units:save")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.save_org_unit")
    save_org_unit(input: OrgUnit @1 @http.body) -> OrgUnit

    /// 登记或更新员工档案，离岗后保留历史关联
    @http.post("/armory/auth/v1/directory/employees:save")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.save_employee")
    save_employee(input: Employee @1 @http.body) -> Employee

    /// 登记或更新部门岗位，不隐含管理权
    @http.post("/armory/auth/v1/directory/positions:save")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.save_position")
    save_position(input: Position @1 @http.body) -> Position

    /// 登记或更新任职，起始时间包含在内，终止时间不包含在内
    @http.post("/armory/auth/v1/directory/assignments:save")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.save_assignment")
    save_assignment(input: Assignment @1 @http.body) -> Assignment

    /// 登记或更新独立应用部署，环境和目标服务固定
    @http.post("/armory/auth/v1/directory/applications:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_application")
    save_application(input: Application @1 @http.body) -> Application

    /// 登记或更新公司内的应用准入规则
    @http.post("/armory/auth/v1/directory/admissions:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_admission")
    save_admission(input: Admission @1 @http.body) -> Admission

    /// 登记或更新指定员工的组织维护或应用授权上限
    @http.post("/armory/auth/v1/directory/delegations:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_delegation")
    save_delegation(input: Delegation @1 @http.body) -> Delegation

    /// 登记或更新应用负责维护的业务属性定义
    @http.post("/armory/auth/v1/directory/attributes:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_attribute_definition")
    save_attribute_definition(input: AttributeDefinition @1 @http.body) -> AttributeDefinition

    /// 平台管理员查询域内目录。
    @http.get("/armory/auth/v1/directory")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_directory")
    get_directory(domain: String @1) -> DirectorySnapshot

    /// 本人查看任职和当前可进入的应用。
    @http.get("/armory/auth/v1/me/directory")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.get_my_directory")
    get_my_directory() -> DirectorySnapshot

    /// 预览变更影响范围
    @http.post("/armory/auth/v1/directory/scope:preview")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.preview_scope")
    preview_scope(input: DirectoryScope @1 @http.body) -> ScopePreview

    /// 公司离岗
    @http.post("/armory/auth/v1/directory/employees:leave")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.leave_company")
    leave_company(input: CompanyExit @1 @http.body) -> Employee

    /// 预检导入
    @http.post("/armory/auth/v1/directory/users:preview")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.preview_users")
    preview_users(input: ImportBatch @1 @http.body) -> ImportReport

    /// 按批原子导入
    @http.post("/armory/auth/v1/directory/users:import")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.import_users")
    import_users(input: ImportBatch @1 @http.body) -> ImportReport

    /// 签发当前员工的应用会话
    @http.post("/armory/auth/v1/directory/applications:enter")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.enter_application")
    enter_application(input: ApplicationEntry @1 @http.body) -> LogonUser

    /// 发起短时认证。
    @http.post("/armory/auth/v1/authentication:begin")
    @iam.access("public")
    @iam.credential("none")
    @iam.requirement("auth.begin_authentication")
    begin_authentication(input: BeginAuthenticationInput @1 @http.body) -> AuthenticationStep

    /// 验证当前认证步骤。
    @http.post("/armory/auth/v1/authentication:verify")
    @iam.access("flow")
    @iam.credential("challenge")
    @iam.requirement("auth.verify_authentication")
    verify_authentication(input: VerifyAuthenticationInput @1 @http.body) -> AuthenticationStep

    /// 一次性完成认证并签发会话。
    @http.post("/armory/auth/v1/authentication:complete")
    @iam.access("flow")
    @iam.credential("challenge")
    @iam.requirement("auth.complete_authentication")
    complete_authentication(input: CompleteAuthenticationInput @1 @http.body) -> LogonUser

    /// 取消本人持有的认证流程。
    @http.post("/armory/auth/v1/authentication:cancel")
    @iam.access("flow")
    @iam.credential("challenge")
    @iam.requirement("auth.cancel_authentication")
    cancel_authentication(input: CancelAuthenticationInput @1 @http.body)

    /// 列出本人的有效会话。
    @http.get("/armory/auth/v1/me/sessions")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.get_my_sessions")
    get_my_sessions() -> SessionDirectory

    /// 本人未读的站内安全提醒。
    @http.get("/armory/auth/v1/me/notices")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.get_my_notices")
    get_my_notices() -> SecurityInbox

    /// 标记本人已收到的单条站内通知为已读。
    @http.post("/armory/auth/v1/me/notices:read")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.read_my_notice")
    read_my_notice(input: ReadNoticeInput @1 @http.body)

    /// 撤销本人单个或全部设备会话。
    @http.post("/armory/auth/v1/me/sessions:revoke")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.revoke_session")
    revoke_session(input: RevokeSessionInput @1 @http.body)

    /// 重核目标公司并轮换当前应用会话。
    @http.post("/armory/auth/v1/sessions:switch_company")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.switch_company")
    switch_company(input: ApplicationEntry @1 @http.body) -> LogonUser

    /// 发放工作项。
    @http.post("/armory/auth/v1/work_items:open")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:workbench/open")
    open_work_item(input: WorkItemInput @1 @http.body) -> WorkItem

    /// 本人领取工作项。
    @http.post("/armory/auth/v1/work_items:claim")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:workbench/claim")
    claim_work_item(input: WorkItemInput @1 @http.body) -> WorkItem

    /// 交回或收回已领取的工作项。
    @http.post("/armory/auth/v1/work_items:release")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:workbench/release")
    release_work_item(input: WorkItemInput @1 @http.body) -> WorkItem

    /// 本人按原修订号提交并署名。
    @http.post("/armory/auth/v1/work_items:submit")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:workbench/submit")
    submit_work_item(input: WorkItemInput @1 @http.body) -> WorkItem

    /// 查询本公司工作项。
    @http.post("/armory/auth/v1/work_items:get")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:workbench/get")
    get_work_item(input: WorkItemInput @1 @http.body) -> WorkItem

    /// 发起单个操作的追加验证。
    @http.post("/armory/auth/v1/authentication:begin_step_up")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.begin_step_up")
    begin_step_up(input: StepUpTarget @1 @http.body) -> StepUpChallenge

    /// 验证并返回短时操作证明。
    @http.post("/armory/auth/v1/authentication:verify_step_up")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.verify_step_up")
    verify_step_up(input: StepUpInput @1 @http.body) -> StepUpProof

    /// 预览员工 MCP 资格及受影响的连接。
    @http.post("/armory/auth/v1/directory/agent_access:preview")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.preview_agent_access")
    preview_agent_access(input: AgentAccessInput @1 @http.body) -> AgentDirectory

    /// 调整员工 MCP 资格或紧急吊销指定连接。
    @http.post("/armory/auth/v1/directory/agent_access:set")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.set_agent_access")
    set_agent_access(input: AgentAccessInput @1 @http.body) -> AgentDirectory

    /// 查看本人 MCP 资格与连接代次。
    @http.get("/armory/auth/v1/me/agents")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.list_my_agents")
    list_my_agents() -> AgentDirectory

    /// 为独立 Agent 签发只读个人凭据。
    @http.post("/armory/auth/v1/me/agents:issue")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.issue_agent")
    issue_agent(input: IssueAgentInput @1 @http.body) -> IssuedAgent

    /// 轮换本人连接的个人凭据。
    @http.post("/armory/auth/v1/me/agents:rotate")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.rotate_agent")
    rotate_agent(input: IssueAgentInput @1 @http.body) -> IssuedAgent

    /// 立即吊销本人连接的所有代次。
    @http.post("/armory/auth/v1/me/agents:revoke")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.revoke_agent")
    revoke_agent(input: RevokeAgentInput @1 @http.body)

    /// 终止本人所有会话并吊销全部个人凭据。
    @http.post("/armory/auth/v1/me/credentials:revoke_all")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.revoke_all_credentials")
    revoke_all_credentials()

    /// 在隔离环境中使用个人凭据试连。
    @http.post("/armory/auth/v1/agents:probe")
    @iam.access("self")
    @iam.credential("pat")
    @iam.requirement("auth.probe_agent")
    probe_agent(input: ProbeAgentInput @1 @http.body) -> AgentProbe

    /// 校验并保存数据策略草稿。
    @http.post("/armory/auth/v1/data_policies:save")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.save_data_policy")
    save_data_policy(input: DataPolicyDraft @1 @http.body) -> DataPolicyState

    /// 按编号读取草稿及最近发布版本。
    @http.post("/armory/auth/v1/data_policies:get")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.get_data_policy")
    get_data_policy(input: DataPolicyTarget @1 @http.body) -> DataPolicyState

    /// 按当前权威事实试算草稿。
    @http.post("/armory/auth/v1/data_policies:preview")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.preview_data_policy")
    preview_data_policy(input: DataPreviewInput @1 @http.body) -> DataPreview

    /// 核对追加验证并发布数据策略。
    @http.post("/armory/auth/v1/data_policies:publish")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.publish_data_policy")
    publish_data_policy(input: DataPolicyTarget @1 @http.body) -> DataPolicyState

    /// 停用策略并保留受限资源标记。
    @http.post("/armory/auth/v1/data_policies:disable")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.disable_data_policy")
    disable_data_policy(input: DataPolicyTarget @1 @http.body) -> DataPolicyState

    /// 核验工作台会话或确认本人连接。
    @http.post("/armory/auth/v1/knowledge:resolve_knowledge")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.resolve_knowledge")
    resolve_knowledge(input: KnowledgeRequest @1 @http.body) -> KnowledgeGrant

    /// 按当前个人凭据、工具和签发上限核对委托范围。
    @http.post("/armory/auth/v1/knowledge:resolve_knowledge_agent")
    @iam.access("self")
    @iam.credential("pat")
    @iam.requirement("auth.resolve_knowledge_agent")
    resolve_knowledge_agent(input: KnowledgeRequest @1 @http.body) -> KnowledgeGrant

    /// 为已授权的正式发布清单签发短时后台委托。
    @http.post("/armory/auth/v1/knowledge:delegate_knowledge_task")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.delegate_knowledge_task")
    delegate_knowledge_task(input: KnowledgeRequest @1 @http.body) -> KnowledgeGrant

    /// 在后台任务领取、重试和写回前重新核验。
    @http.post("/armory/auth/v1/knowledge:resolve_knowledge_task")
    @iam.access("delegated")
    @iam.credential("task")
    @iam.requirement("auth.resolve_knowledge_task")
    resolve_knowledge_task(input: KnowledgeRequest @1 @http.body) -> KnowledgeGrant

    /// 发送或重发当前流程的验证码。
    @http.post("/armory/auth/v1/authentication:send_code")
    @iam.access("flow")
    @iam.credential("challenge")
    @iam.requirement("auth.send_code")
    send_code(input: VerificationCodeInput @1 @http.body) -> AuthenticationStep

    /// 核实联系方式或变更验证器。
    @http.post("/armory/auth/v1/me/security:begin")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.begin_security_factor")
    begin_security_factor(input: SecurityFactorInput @1 @http.body) -> AuthenticationStep

    /// 本人生成一次性恢复码并作废旧码。
    @http.post("/armory/auth/v1/me/security:recovery_codes")
    @iam.access("self")
    @iam.credential("session")
    @iam.requirement("auth.issue_recovery_codes")
    issue_recovery_codes(input: RecoveryCodesInput @1 @http.body) -> RecoveryCodes

    /// 管理员根据人工核验工单签发短期恢复凭证。
    @http.post("/armory/auth/v1/recovery:approve")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.approve_recovery")
    approve_recovery(input: RecoveryApproval @1 @http.body) -> RecoveryCodes

    /// 查询本人委派范围内的组织和应用。
    @http.post("/armory/auth/v1/directory:managed")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.managed_directory")
    managed_directory(input: DirectoryMoment @1 @http.body) -> DirectorySnapshot

    /// 查看指定时间的组织历史。
    @http.post("/armory/auth/v1/directory:history")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.directory_history")
    directory_history(input: DirectoryMoment @1 @http.body) -> DirectorySnapshot

    /// 核对本次组织变更影响。
    @http.post("/armory/auth/v1/directory:preview_change")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.preview_directory_change")
    preview_directory_change(input: DirectoryChange @1 @http.body) -> DirectoryChangeResult

    /// 按预览提交组织变更。
    @http.post("/armory/auth/v1/directory:apply_change")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.apply_directory_change")
    apply_directory_change(input: DirectoryChange @1 @http.body) -> DirectoryChangeResult

    /// 核对授权目录引用和策略版本。
    @http.post("/armory/auth/v1/policies:inspect")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.inspect_catalog")
    inspect_catalog(input: CatalogInspection @1 @http.body) -> CatalogImpact

    /// 维护动作策略草稿、发布、停用或回退。
    @http.post("/armory/auth/v1/policies:revise")
    @iam.access("admin")
    @iam.credential("session")
    @iam.requirement("auth.revise_policy")
    revise_policy(input: PolicyChange @1 @http.body) -> Policy

    /// 独立授权的动作权限试算。
    @http.post("/armory/auth/v1/policies:simulate")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.simulate_policy")
    simulate_policy(input: PolicySimulation @1 @http.body) -> AccessDecision

    /// 按当前审计委派查询和统计。
    @http.post("/armory/auth/v1/audit:query_audit")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.query_audit")
    query_audit(input: AuditQuery @1 @http.body) -> AuditPage

    /// 另行授权并验证后导出。
    @http.post("/armory/auth/v1/audit:export_audit")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.export_audit")
    export_audit(input: AuditQuery @1 @http.body) -> AuditPage

    /// 预览或清理到期且已投递的事件。
    @http.post("/armory/auth/v1/audit:purge_audit")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.purge_audit")
    purge_audit(input: AuditCleanup @1 @http.body) -> SecurityResult

    /// 预览或停用选中的全部连接及代次。
    @http.post("/armory/auth/v1/agents:batch_revoke_agents")
    @iam.access("delegated")
    @iam.credential("session")
    @iam.requirement("auth.batch_revoke_agents")
    batch_revoke_agents(input: AgentBatch @1 @http.body) -> SecurityResult
}
