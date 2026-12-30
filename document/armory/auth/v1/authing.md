
# 权限管理服务
[TOC]

## 整体说明
1.	字符串都为utf8格式;
1.	HTTP Headers:
	1.	Content-Type设置为：application/json
1.	DataTime格式参考RFC3339标准

## 错误处理
错误的具体信息将在error字段中返回。

### 错误码示例
```json
{
    "code": "400",
    "message": "Param Error"
}
```


### 状态码列表
| 状态码 | 说明 |
|---|---|
| 200 | 返回正常 |
| 400 | 参数错误 |
| 401 | 无access<br> key或key无效 |
| 500 | 服务器内部错误 |


## 判断当前用户权限；不能通过传入其他用户冒充身份。

### 请求路径
```http
POST /armory/auth/v1/access:check
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `resource` | `string` |  | 否 |  |  |
| `action` | `string` |  | 否 |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `allowed` | `boolean` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `policyIds` | `Array<string>` |  | N |  |


## 激活用户

### 请求路径
```http
POST /armory/auth/v1/activations
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `resetPassword` | `string` |  | N |  |
| `passcode` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 预览或停用选中的全部连接及代次。

### 请求路径
```http
POST /armory/auth/v1/agents:batch_revoke_agents
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `connectionIds` | `Array<string>` |  | N |  |
| `reason` | `string` |  | N |  |
| `preview` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `count` | `integer` | `Int64` | N |  |
| `preview` | `boolean` |  | N |  |


## 在隔离环境中使用个人凭据试连。

### 请求路径
```http
POST /armory/auth/v1/agents:probe
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tool` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `status` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |


## 另行授权并验证后导出。

### 请求路径
```http
POST /armory/auth/v1/audit:export_audit
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `actorId` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `operation` | `string` |  | N |  |
| `outcome` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `limit` | `integer` | `Int32` | N |  |
| `offset` | `integer` | `Int32` | N |  |
| `proof` | `string` |  | N |  |
| `channel` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `entries` | `Array<armory.auth.AuditEntry>` |  | N |  |
| `totals` | `Array<armory.auth.AuditTotal>` |  | N |  |
| `count` | `integer` | `Int64` | N |  |
| `retentionDays` | `integer` | `Int32` | N |  |
| `exportData` | `string` |  | N |  |


#### `armory.auth.AuditEntry`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `eventTime` | `string` | `Timestamp` | N |  |  |
| `actorId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `channel` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `operation` | `string` |  | N |  |
| `targetId` | `string` |  | N |  |
| `outcome` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `elapsedMs` | `integer` | `Int64` | N |  |
| `policyVersion` | `string` |  | N |  |
| `quotaUsed` | `integer` | `Int32` | N |  |
| `quotaLimit` | `integer` | `Int32` | N |  |


#### `armory.auth.AuditTotal`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `outcome` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `count` | `integer` | `Int64` | N |  |
| `lastTime` | `string` | `Timestamp` | N |  |  |
| `elapsedMs` | `integer` | `Int64` | N |  |


## 预览或清理到期且已投递的事件。

### 请求路径
```http
POST /armory/auth/v1/audit:purge_audit
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `beforeTime` | `string` | `Timestamp` | N |  |  |
| `proof` | `string` |  | N |  |
| `preview` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `count` | `integer` | `Int64` | N |  |
| `preview` | `boolean` |  | N |  |


## 按当前审计委派查询和统计。

### 请求路径
```http
POST /armory/auth/v1/audit:query_audit
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `actorId` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `operation` | `string` |  | N |  |
| `outcome` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `limit` | `integer` | `Int32` | N |  |
| `offset` | `integer` | `Int32` | N |  |
| `proof` | `string` |  | N |  |
| `channel` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `entries` | `Array<armory.auth.AuditEntry>` |  | N |  |
| `totals` | `Array<armory.auth.AuditTotal>` |  | N |  |
| `count` | `integer` | `Int64` | N |  |
| `retentionDays` | `integer` | `Int32` | N |  |
| `exportData` | `string` |  | N |  |


#### `armory.auth.AuditEntry`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `eventTime` | `string` | `Timestamp` | N |  |  |
| `actorId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `channel` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `operation` | `string` |  | N |  |
| `targetId` | `string` |  | N |  |
| `outcome` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `elapsedMs` | `integer` | `Int64` | N |  |
| `policyVersion` | `string` |  | N |  |
| `quotaUsed` | `integer` | `Int32` | N |  |
| `quotaLimit` | `integer` | `Int32` | N |  |


#### `armory.auth.AuditTotal`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `outcome` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `count` | `integer` | `Int64` | N |  |
| `lastTime` | `string` | `Timestamp` | N |  |  |
| `elapsedMs` | `integer` | `Int64` | N |  |


## 发起短时认证。

### 请求路径
```http
POST /armory/auth/v1/authentication:begin
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `user` | `string` |  | N |  |
| `type` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `method` | `string` |  | N |  |
| `deviceToken` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `nextFactor` | `string` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `purpose` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  |  |
| `methods` | `Array<string>` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


## 发起单个操作的追加验证。

### 请求路径
```http
POST /armory/auth/v1/authentication:begin_step_up
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `operation` | `string` |  | N |  |
| `target` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `challenge` | `string` |  | N |  |
| `requireTotp` | `boolean` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |


## 取消本人持有的认证流程。

### 请求路径
```http
POST /armory/auth/v1/authentication:cancel
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |


### 返回值

#### 返回对象
对象为空

## 一次性完成认证并签发会话。

### 请求路径
```http
POST /armory/auth/v1/authentication:complete
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `newPassword` | `string` |  | N |  |
| `destination` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 发送或重发当前流程的验证码。

### 请求路径
```http
POST /armory/auth/v1/authentication:send_code
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `channel` | `string` |  | N |  |
| `destination` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `nextFactor` | `string` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `purpose` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  |  |
| `methods` | `Array<string>` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


## 验证当前认证步骤。

### 请求路径
```http
POST /armory/auth/v1/authentication:verify
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `factor` | `string` |  | N |  |
| `secret` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `nextFactor` | `string` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `purpose` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  |  |
| `methods` | `Array<string>` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


## 验证并返回短时操作证明。

### 请求路径
```http
POST /armory/auth/v1/authentication:verify_step_up
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `challenge` | `string` |  | N |  |
| `password` | `string` |  | N |  |
| `otp` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `proof` | `string` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |


## 查询角色绑定（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/bindings
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.Binding>` |  |


#### `armory.auth.Binding`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


## 创建角色绑定（平台管理员）。

### 请求路径
```http
POST /armory/auth/v1/bindings
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


## 查询角色绑定（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/bindings/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


## 更新角色绑定（平台管理员）。

### 请求路径
```http
PUT /armory/auth/v1/bindings/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  | user 或 group |
| `roleId` | `string` |  | N |  |
| `resource` | `string` |  | N |  | 精确资源 ID 或 *；仍受策略和域限制 |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `source` | `string` |  | N |  |
| `delegationId` | `string` |  | N |  |
| `roleCeiling` | `Array<string>` |  | N |  |
| `proof` | `string` |  | N |  | 可选的提权操作证明，输入专用 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `includeDescendants` | `boolean` |  | N |  |
| `reason` | `string` |  | N |  |


## 删除角色绑定（平台管理员）。

### 请求路径
```http
DELETE /armory/auth/v1/bindings/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 停用策略并保留受限资源标记。

### 请求路径
```http
POST /armory/auth/v1/data_policies:disable
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `proof` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `draft` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `published` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `version` | `integer` | `Int64` | N |  |
| `enabled` | `boolean` |  | N |  |


#### `armory.auth.DataColumn`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `attributeId` | `string` |  | N |  |
| `attributeRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.DataExpression`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `op` | `string` |  | N |  |
| `args` | `Array<armory.auth.DataExpression>` |  | N |  |
| `left` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |
| `right` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |


#### `armory.auth.DataOperand`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `constant` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataPolicyDraft`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `columns` | `Array<armory.auth.DataColumn>` |  | N |  |
| `rules` | `Array<armory.auth.DataRule>` |  | N |  |
| `mapping` | `string` |  | N |  |
| `queries` | `Array<armory.auth.DataQuery>` |  | N |  |


#### `armory.auth.DataQuery`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `name` | `string` |  | N |  |
| `fields` | `Array<string>` |  | N |  |
| `parameter` | `string` |  | N |  |
| `relationKey` | `string` |  | N |  |
| `relatedTable` | `string` |  | N |  |
| `relatedFields` | `Array<string>` |  | N |  |
| `definitionDigest` | `string` |  | N |  |


#### `armory.auth.DataRule`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `deny` | `boolean` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
| `read` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `createFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


## 按编号读取草稿及最近发布版本。

### 请求路径
```http
POST /armory/auth/v1/data_policies:get
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `proof` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `draft` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `published` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `version` | `integer` | `Int64` | N |  |
| `enabled` | `boolean` |  | N |  |


#### `armory.auth.DataColumn`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `attributeId` | `string` |  | N |  |
| `attributeRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.DataExpression`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `op` | `string` |  | N |  |
| `args` | `Array<armory.auth.DataExpression>` |  | N |  |
| `left` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |
| `right` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |


#### `armory.auth.DataOperand`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `constant` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataPolicyDraft`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `columns` | `Array<armory.auth.DataColumn>` |  | N |  |
| `rules` | `Array<armory.auth.DataRule>` |  | N |  |
| `mapping` | `string` |  | N |  |
| `queries` | `Array<armory.auth.DataQuery>` |  | N |  |


#### `armory.auth.DataQuery`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `name` | `string` |  | N |  |
| `fields` | `Array<string>` |  | N |  |
| `parameter` | `string` |  | N |  |
| `relationKey` | `string` |  | N |  |
| `relatedTable` | `string` |  | N |  |
| `relatedFields` | `Array<string>` |  | N |  |
| `definitionDigest` | `string` |  | N |  |


#### `armory.auth.DataRule`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `deny` | `boolean` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
| `read` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `createFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


## 按当前权威事实试算草稿。

### 请求路径
```http
POST /armory/auth/v1/data_policies:preview
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `delegated` | `boolean` |  | N |  |
| `row` | `Array<armory.auth.DataSample>` |  | N |  |


#### `armory.auth.DataSample`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `value` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `allowed` | `boolean` |  | N |  |
| `visible` | `Array<string>` |  | N |  |
| `masked` | `Array<string>` |  | N |  |
| `reason` | `string` |  | N |  |
| `version` | `string` |  | N |  |


## 核对追加验证并发布数据策略。

### 请求路径
```http
POST /armory/auth/v1/data_policies:publish
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `proof` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `draft` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `published` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `version` | `integer` | `Int64` | N |  |
| `enabled` | `boolean` |  | N |  |


#### `armory.auth.DataColumn`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `attributeId` | `string` |  | N |  |
| `attributeRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.DataExpression`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `op` | `string` |  | N |  |
| `args` | `Array<armory.auth.DataExpression>` |  | N |  |
| `left` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |
| `right` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |


#### `armory.auth.DataOperand`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `constant` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataPolicyDraft`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `columns` | `Array<armory.auth.DataColumn>` |  | N |  |
| `rules` | `Array<armory.auth.DataRule>` |  | N |  |
| `mapping` | `string` |  | N |  |
| `queries` | `Array<armory.auth.DataQuery>` |  | N |  |


#### `armory.auth.DataQuery`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `name` | `string` |  | N |  |
| `fields` | `Array<string>` |  | N |  |
| `parameter` | `string` |  | N |  |
| `relationKey` | `string` |  | N |  |
| `relatedTable` | `string` |  | N |  |
| `relatedFields` | `Array<string>` |  | N |  |
| `definitionDigest` | `string` |  | N |  |


#### `armory.auth.DataRule`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `deny` | `boolean` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
| `read` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `createFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


## 校验并保存数据策略草稿。

### 请求路径
```http
POST /armory/auth/v1/data_policies:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `columns` | `Array<armory.auth.DataColumn>` |  | N |  |
| `rules` | `Array<armory.auth.DataRule>` |  | N |  |
| `mapping` | `string` |  | N |  |
| `queries` | `Array<armory.auth.DataQuery>` |  | N |  |


#### `armory.auth.DataColumn`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `attributeId` | `string` |  | N |  |
| `attributeRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.DataExpression`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `op` | `string` |  | N |  |
| `args` | `Array<armory.auth.DataExpression>` |  | N |  |
| `left` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |
| `right` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |


#### `armory.auth.DataOperand`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `constant` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataQuery`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `name` | `string` |  | N |  |
| `fields` | `Array<string>` |  | N |  |
| `parameter` | `string` |  | N |  |
| `relationKey` | `string` |  | N |  |
| `relatedTable` | `string` |  | N |  |
| `relatedFields` | `Array<string>` |  | N |  |
| `definitionDigest` | `string` |  | N |  |


#### `armory.auth.DataRule`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `deny` | `boolean` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
| `read` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `createFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `draft` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `published` | `armory.auth.DataPolicyDraft` |  | N |  | 受控表草稿。修订号用于并发检查，版本由发布事务分配。 |
| `version` | `integer` | `Int64` | N |  |
| `enabled` | `boolean` |  | N |  |


#### `armory.auth.DataColumn`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `attributeId` | `string` |  | N |  |
| `attributeRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.DataExpression`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `op` | `string` |  | N |  |
| `args` | `Array<armory.auth.DataExpression>` |  | N |  |
| `left` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |
| `right` | `armory.auth.DataOperand` |  | N |  | 属性键与规范常量必须二选一。 |


#### `armory.auth.DataOperand`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `key` | `string` |  | N |  |
| `constant` | `armory.auth.DataValue` |  | N |  | 带有明确类型和基数的常量。集合使用规范值字符串数组。 |


#### `armory.auth.DataPolicyDraft`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `columns` | `Array<armory.auth.DataColumn>` |  | N |  |
| `rules` | `Array<armory.auth.DataRule>` |  | N |  |
| `mapping` | `string` |  | N |  |
| `queries` | `Array<armory.auth.DataQuery>` |  | N |  |


#### `armory.auth.DataQuery`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `name` | `string` |  | N |  |
| `fields` | `Array<string>` |  | N |  |
| `parameter` | `string` |  | N |  |
| `relationKey` | `string` |  | N |  |
| `relatedTable` | `string` |  | N |  |
| `relatedFields` | `Array<string>` |  | N |  |
| `definitionDigest` | `string` |  | N |  |


#### `armory.auth.DataRule`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `policyId` | `string` |  | N |  |
| `deny` | `boolean` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
| `read` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `createFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |


#### `armory.auth.DataValue`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `valueType` | `string` |  | N |  |
| `many` | `boolean` |  | N |  |
| `values` | `Array<string>` |  | N |  |


## 平台管理员查询域内目录。

### 请求路径
```http
GET /armory/auth/v1/directory
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domains` | `Array<armory.auth.IdentityDomain>` |  | N |  |
| `units` | `Array<armory.auth.OrgUnit>` |  | N |  |
| `employees` | `Array<armory.auth.Employee>` |  | N |  |
| `positions` | `Array<armory.auth.Position>` |  | N |  |
| `assignments` | `Array<armory.auth.Assignment>` |  | N |  |
| `applications` | `Array<armory.auth.Application>` |  | N |  |
| `admissions` | `Array<armory.auth.Admission>` |  | N |  |
| `delegations` | `Array<armory.auth.Delegation>` |  | N |  |
| `attributes` | `Array<armory.auth.AttributeDefinition>` |  | N |  |


#### `armory.auth.Admission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Application`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Assignment`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.AttributeDefinition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


#### `armory.auth.Delegation`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


#### `armory.auth.Employee`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.IdentityDomain`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


#### `armory.auth.OrgUnit`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Position`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 登记或更新公司内的应用准入规则

### 请求路径
```http
POST /armory/auth/v1/directory/admissions:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


## 预览员工 MCP 资格及受影响的连接。

### 请求路径
```http
POST /armory/auth/v1/directory/agent_access:preview
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `enabled` | `boolean` |  | N |  |
| `maxDays` | `integer` | `Int32` | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `proof` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `expiresBefore` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `access` | `Array<armory.auth.AgentAccess>` |  | N |  |
| `connections` | `Array<armory.auth.AgentConnection>` |  | N |  |


#### `armory.auth.AgentAccess`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `enabled` | `boolean` |  | N |  |
| `maxDays` | `integer` | `Int32` | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |


#### `armory.auth.AgentConnection`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `status` | `string` |  | N |  |
| `template` | `string` |  | N |  |
| `expiresSoon` | `boolean` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


## 调整员工 MCP 资格或紧急吊销指定连接。

### 请求路径
```http
POST /armory/auth/v1/directory/agent_access:set
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `enabled` | `boolean` |  | N |  |
| `maxDays` | `integer` | `Int32` | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `proof` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `expiresBefore` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `access` | `Array<armory.auth.AgentAccess>` |  | N |  |
| `connections` | `Array<armory.auth.AgentConnection>` |  | N |  |


#### `armory.auth.AgentAccess`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `enabled` | `boolean` |  | N |  |
| `maxDays` | `integer` | `Int32` | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |


#### `armory.auth.AgentConnection`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `status` | `string` |  | N |  |
| `template` | `string` |  | N |  |
| `expiresSoon` | `boolean` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


## 签发当前员工的应用会话

### 请求路径
```http
POST /armory/auth/v1/directory/applications:enter
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 登记或更新独立应用部署，环境和目标服务固定

### 请求路径
```http
POST /armory/auth/v1/directory/applications:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 登记或更新任职，起始时间包含在内，终止时间不包含在内

### 请求路径
```http
POST /armory/auth/v1/directory/assignments:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


## 登记或更新应用负责维护的业务属性定义

### 请求路径
```http
POST /armory/auth/v1/directory/attributes:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


## 登记或更新指定员工的组织维护或应用授权上限

### 请求路径
```http
POST /armory/auth/v1/directory/delegations:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


## 登记或更新身份域与已验证登录别名策略

### 请求路径
```http
POST /armory/auth/v1/directory/domains:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


## 公司离岗

### 请求路径
```http
POST /armory/auth/v1/directory/employees:leave
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


## 登记或更新员工档案，离岗后保留历史关联

### 请求路径
```http
POST /armory/auth/v1/directory/employees:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


## 登记或更新部门岗位，不隐含管理权

### 请求路径
```http
POST /armory/auth/v1/directory/positions:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 预览变更影响范围

### 请求路径
```http
POST /armory/auth/v1/directory/scope:preview
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeIds` | `Array<string>` |  | N |  |
| `applications` | `Array<string>` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `assignmentIds` | `Array<string>` |  | N |  |
| `connectionIds` | `Array<string>` |  | N |  |
| `workItemIds` | `Array<string>` |  | N |  |


## 登记或更新组织节点，company 为公司根，department 为部门

### 请求路径
```http
POST /armory/auth/v1/directory/units:save
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


## 按批原子导入

### 请求路径
```http
POST /armory/auth/v1/directory/users:import
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `rows` | `Array<armory.auth.ImportRow>` |  | N |  |


#### `armory.auth.ImportRow`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `companyId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `conflicts` | `Array<armory.auth.ImportConflict>` |  | N |  |
| `count` | `integer` | `Int32` | N |  |
| `batchId` | `string` |  | N |  |


#### `armory.auth.ImportConflict`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `row` | `integer` | `Int32` | N |  |
| `field` | `string` |  | N |  |
| `reason` | `string` |  | N |  |


## 预检导入

### 请求路径
```http
POST /armory/auth/v1/directory/users:preview
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `rows` | `Array<armory.auth.ImportRow>` |  | N |  |


#### `armory.auth.ImportRow`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `companyId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `conflicts` | `Array<armory.auth.ImportConflict>` |  | N |  |
| `count` | `integer` | `Int32` | N |  |
| `batchId` | `string` |  | N |  |


#### `armory.auth.ImportConflict`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `row` | `integer` | `Int32` | N |  |
| `field` | `string` |  | N |  |
| `reason` | `string` |  | N |  |


## 按预览提交组织变更。

### 请求路径
```http
POST /armory/auth/v1/directory:apply_change
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `kind` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `targetId` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `version` | `string` |  | N |  |
| `reason` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `version` | `string` |  | N |  |
| `impact` | `armory.auth.ScopePreview` |  | N |  | 当前范围内受影响的员工、应用和角色 |
| `changeId` | `string` |  | N |  |


#### `armory.auth.ScopePreview`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeIds` | `Array<string>` |  | N |  |
| `applications` | `Array<string>` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `assignmentIds` | `Array<string>` |  | N |  |
| `connectionIds` | `Array<string>` |  | N |  |
| `workItemIds` | `Array<string>` |  | N |  |


## 查看指定时间的组织历史。

### 请求路径
```http
POST /armory/auth/v1/directory:history
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `at` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domains` | `Array<armory.auth.IdentityDomain>` |  | N |  |
| `units` | `Array<armory.auth.OrgUnit>` |  | N |  |
| `employees` | `Array<armory.auth.Employee>` |  | N |  |
| `positions` | `Array<armory.auth.Position>` |  | N |  |
| `assignments` | `Array<armory.auth.Assignment>` |  | N |  |
| `applications` | `Array<armory.auth.Application>` |  | N |  |
| `admissions` | `Array<armory.auth.Admission>` |  | N |  |
| `delegations` | `Array<armory.auth.Delegation>` |  | N |  |
| `attributes` | `Array<armory.auth.AttributeDefinition>` |  | N |  |


#### `armory.auth.Admission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Application`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Assignment`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.AttributeDefinition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


#### `armory.auth.Delegation`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


#### `armory.auth.Employee`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.IdentityDomain`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


#### `armory.auth.OrgUnit`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Position`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 查询本人委派范围内的组织和应用。

### 请求路径
```http
POST /armory/auth/v1/directory:managed
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `at` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domains` | `Array<armory.auth.IdentityDomain>` |  | N |  |
| `units` | `Array<armory.auth.OrgUnit>` |  | N |  |
| `employees` | `Array<armory.auth.Employee>` |  | N |  |
| `positions` | `Array<armory.auth.Position>` |  | N |  |
| `assignments` | `Array<armory.auth.Assignment>` |  | N |  |
| `applications` | `Array<armory.auth.Application>` |  | N |  |
| `admissions` | `Array<armory.auth.Admission>` |  | N |  |
| `delegations` | `Array<armory.auth.Delegation>` |  | N |  |
| `attributes` | `Array<armory.auth.AttributeDefinition>` |  | N |  |


#### `armory.auth.Admission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Application`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Assignment`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.AttributeDefinition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


#### `armory.auth.Delegation`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


#### `armory.auth.Employee`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.IdentityDomain`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


#### `armory.auth.OrgUnit`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Position`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 核对本次组织变更影响。

### 请求路径
```http
POST /armory/auth/v1/directory:preview_change
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `kind` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `targetId` | `string` |  | N |  |
| `assignmentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `version` | `string` |  | N |  |
| `reason` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `version` | `string` |  | N |  |
| `impact` | `armory.auth.ScopePreview` |  | N |  | 当前范围内受影响的员工、应用和角色 |
| `changeId` | `string` |  | N |  |


#### `armory.auth.ScopePreview`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeIds` | `Array<string>` |  | N |  |
| `applications` | `Array<string>` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `assignmentIds` | `Array<string>` |  | N |  |
| `connectionIds` | `Array<string>` |  | N |  |
| `workItemIds` | `Array<string>` |  | N |  |


## 查询用户

### 请求路径
```http
GET /armory/auth/v1/domains/{domain}/users
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `domain` | `string` |  |  |


#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 创建用户

### 请求路径
```http
POST /armory/auth/v1/domains/{domain}/users
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `domain` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 更新用户

### 请求路径
```http
PUT /armory/auth/v1/domains/{domain}/users/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `domain` | `string` |  |  |
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
对象为空

## 批量创建用户，任一失败整体回滚。

### 请求路径
```http
POST /armory/auth/v1/domains/{domain}/users:batch
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `domain` | `string` |  |  |


#### Body 请求对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 用户登出

### 请求路径
```http
POST /armory/auth/v1/domains/{domain}/users:logout
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `user` | `string` |  | 否 |  | user可以是用户ID，name, mail等唯一性字段 |


### 返回值

#### 返回对象
对象为空

## 查询用户组（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/groups
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.Group>` |  |


#### `armory.auth.Group`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 创建用户组（平台管理员）。

### 请求路径
```http
POST /armory/auth/v1/groups
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 查询用户组（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/groups/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 更新用户组（平台管理员）。

### 请求路径
```http
PUT /armory/auth/v1/groups/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `userIds` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 删除用户组（平台管理员）。

### 请求路径
```http
DELETE /armory/auth/v1/groups/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 为已授权的正式发布清单签发短时后台委托。

### 请求路径
```http
POST /armory/auth/v1/knowledge:delegate_knowledge_task
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `target` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `disciplines` | `Array<string>` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `version` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `credentialId` | `string` |  | N |  |
| `taskToken` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `canPublish` | `boolean` |  | N |  |
| `subjectId` | `string` |  | N |  |


## 核验工作台会话或确认本人连接。

### 请求路径
```http
POST /armory/auth/v1/knowledge:resolve_knowledge
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `target` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `disciplines` | `Array<string>` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `version` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `credentialId` | `string` |  | N |  |
| `taskToken` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `canPublish` | `boolean` |  | N |  |
| `subjectId` | `string` |  | N |  |


## 按当前个人凭据、工具和签发上限核对委托范围。

### 请求路径
```http
POST /armory/auth/v1/knowledge:resolve_knowledge_agent
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `target` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `disciplines` | `Array<string>` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `version` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `credentialId` | `string` |  | N |  |
| `taskToken` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `canPublish` | `boolean` |  | N |  |
| `subjectId` | `string` |  | N |  |


## 在后台任务领取、重试和写回前重新核验。

### 请求路径
```http
POST /armory/auth/v1/knowledge:resolve_knowledge_task
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `target` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `disciplines` | `Array<string>` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `version` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `credentialId` | `string` |  | N |  |
| `taskToken` | `string` |  | N |  |
| `requestId` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `canPublish` | `boolean` |  | N |  |
| `subjectId` | `string` |  | N |  |


## 当前用户身份。

### 请求路径
```http
GET /armory/auth/v1/me
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 查看本人 MCP 资格与连接代次。

### 请求路径
```http
GET /armory/auth/v1/me/agents
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `access` | `Array<armory.auth.AgentAccess>` |  | N |  |
| `connections` | `Array<armory.auth.AgentConnection>` |  | N |  |


#### `armory.auth.AgentAccess`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `enabled` | `boolean` |  | N |  |
| `maxDays` | `integer` | `Int32` | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |


#### `armory.auth.AgentConnection`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `status` | `string` |  | N |  |
| `template` | `string` |  | N |  |
| `expiresSoon` | `boolean` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


## 为独立 Agent 签发只读个人凭据。

### 请求路径
```http
POST /armory/auth/v1/me/agents:issue
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `requestId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `days` | `integer` | `Int32` | N |  |
| `proof` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `overlapSeconds` | `integer` | `Int32` | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connection` | `armory.auth.AgentConnection` |  | N |  | 本人的连接及单个签发代次。模板使用本地环境变量占位。 |
| `token` | `string` |  | N |  |
| `replayed` | `boolean` |  | N |  |


#### `armory.auth.AgentConnection`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `status` | `string` |  | N |  |
| `template` | `string` |  | N |  |
| `expiresSoon` | `boolean` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


## 立即吊销本人连接的所有代次。

### 请求路径
```http
POST /armory/auth/v1/me/agents:revoke
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |


### 返回值

#### 返回对象
对象为空

## 轮换本人连接的个人凭据。

### 请求路径
```http
POST /armory/auth/v1/me/agents:rotate
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `requestId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `days` | `integer` | `Int32` | N |  |
| `proof` | `string` |  | N |  |
| `connectionId` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `overlapSeconds` | `integer` | `Int32` | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connection` | `armory.auth.AgentConnection` |  | N |  | 本人的连接及单个签发代次。模板使用本地环境变量占位。 |
| `token` | `string` |  | N |  |
| `replayed` | `boolean` |  | N |  |


#### `armory.auth.AgentConnection`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `connectionId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `generation` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `purpose` | `string` |  | N |  |
| `tools` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `status` | `string` |  | N |  |
| `template` | `string` |  | N |  |
| `expiresSoon` | `boolean` |  | N |  |
| `projectIds` | `Array<string>` |  | N |  |
| `editionIds` | `Array<string>` |  | N |  |


## 终止本人所有会话并吊销全部个人凭据。

### 请求路径
```http
POST /armory/auth/v1/me/credentials:revoke_all
```


### 请求参数

### 返回值

#### 返回对象
对象为空

## 本人查看任职和当前可进入的应用。

### 请求路径
```http
GET /armory/auth/v1/me/directory
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domains` | `Array<armory.auth.IdentityDomain>` |  | N |  |
| `units` | `Array<armory.auth.OrgUnit>` |  | N |  |
| `employees` | `Array<armory.auth.Employee>` |  | N |  |
| `positions` | `Array<armory.auth.Position>` |  | N |  |
| `assignments` | `Array<armory.auth.Assignment>` |  | N |  |
| `applications` | `Array<armory.auth.Application>` |  | N |  |
| `admissions` | `Array<armory.auth.Admission>` |  | N |  |
| `delegations` | `Array<armory.auth.Delegation>` |  | N |  |
| `attributes` | `Array<armory.auth.AttributeDefinition>` |  | N |  |


#### `armory.auth.Admission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `subjectType` | `string` |  | N |  |
| `subjectId` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Application`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `ownerId` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `audience` | `string` |  | N |  |
| `service` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Assignment`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `positionId` | `string` |  | N |  |
| `isPrimary` | `boolean` |  | N |  |
| `duties` | `string` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.AttributeDefinition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `objectType` | `string` |  | N |  |
| `fieldKey` | `string` |  | N |  |
| `valueType` | `string` |  | N |  |
| `multi` | `boolean` |  | N |  |
| `allowedValues` | `Array<string>` |  | N |  |
| `authority` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `missing` | `string` |  | N |  |


#### `armory.auth.Delegation`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `roleIds` | `Array<string>` |  | N |  |
| `startTime` | `string` | `Timestamp` | N |  |  |
| `endTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `includeDescendants` | `boolean` |  | N |  |


#### `armory.auth.Employee`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `externalCode` | `string` |  | N |  |
| `leftTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.IdentityDomain`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |
| `allowEmail` | `boolean` |  | N |  |
| `allowPhone` | `boolean` |  | N |  |


#### `armory.auth.OrgUnit`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `parentId` | `string` |  | N |  |
| `sortOrder` | `integer` | `Int32` | N |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Position`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `departmentId` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  |


## 本人未读的站内安全提醒。

### 请求路径
```http
GET /armory/auth/v1/me/notices
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `notices` | `Array<armory.auth.SecurityNotice>` |  | N |  |
| `hasMore` | `boolean` |  | N |  |


#### `armory.auth.SecurityNotice`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |


## 标记本人已收到的单条站内通知为已读。

### 请求路径
```http
POST /armory/auth/v1/me/notices:read
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |


### 返回值

#### 返回对象
对象为空

## 核实联系方式或变更验证器。

### 请求路径
```http
POST /armory/auth/v1/me/security:begin
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `factor` | `string` |  | N |  |
| `proof` | `string` |  | N |  |
| `destination` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `flowId` | `string` |  | N |  |
| `nextFactor` | `string` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `purpose` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  |  |
| `methods` | `Array<string>` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


## 本人生成一次性恢复码并作废旧码。

### 请求路径
```http
POST /armory/auth/v1/me/security:recovery_codes
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `proof` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `codes` | `Array<string>` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |


## 列出本人的有效会话。

### 请求路径
```http
GET /armory/auth/v1/me/sessions
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessions` | `Array<armory.auth.SessionInfo>` |  | N |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


## 撤销本人单个或全部设备会话。

### 请求路径
```http
POST /armory/auth/v1/me/sessions:revoke
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `all` | `boolean` |  | N |  |


### 返回值

#### 返回对象
对象为空

## 变更用户密码

### 请求路径
```http
POST /armory/auth/v1/password_changes
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `oldPassword` | `string` |  | N |  |
| `newPassword` | `string` |  | N |  |


### 返回值

#### 返回对象
对象为空

## 查询策略（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/policies
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.Policy>` |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 创建策略（平台管理员）。

### 请求路径
```http
POST /armory/auth/v1/policies
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 查询策略（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/policies/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 更新策略（平台管理员）。

### 请求路径
```http
PUT /armory/auth/v1/policies/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 删除策略（平台管理员）。

### 请求路径
```http
DELETE /armory/auth/v1/policies/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 核对授权目录引用和策略版本。

### 请求路径
```http
POST /armory/auth/v1/policies:inspect
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `id` | `string` |  | N |  |
| `kind` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `compareRevision` | `integer` | `Int64` | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `revisions` | `Array<armory.auth.Policy>` |  | N |  |
| `references` | `Array<string>` |  | N |  |
| `changedFields` | `Array<string>` |  | N |  |
| `draft` | `armory.auth.Policy` |  | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 维护动作策略草稿、发布、停用或回退。

### 请求路径
```http
POST /armory/auth/v1/policies:revise
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `id` | `string` |  | N |  |
| `operation` | `string` |  | N |  |
| `policy` | `armory.auth.Policy` |  | N |  |  |
| `revision` | `integer` | `Int64` | N |  |
| `sourceRevision` | `integer` | `Int64` | N |  |
| `reason` | `string` |  | N |  |
| `draftRevision` | `integer` | `Int64` | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 独立授权的动作权限试算。

### 请求路径
```http
POST /armory/auth/v1/policies:simulate
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `domain` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `id` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `allowed` | `boolean` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `reason` | `string` |  | N |  |
| `policyIds` | `Array<string>` |  | N |  |


## 管理员根据人工核验工单签发短期恢复凭证。

### 请求路径
```http
POST /armory/auth/v1/recovery:approve
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `userId` | `string` |  | N |  |
| `caseId` | `string` |  | N |  |
| `proof` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `codes` | `Array<string>` |  | N |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |


## 查询资源目录（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/resources
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.Resource>` |  |


#### `armory.auth.Resource`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 创建资源目录（平台管理员）。

### 请求路径
```http
POST /armory/auth/v1/resources
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 查询资源目录（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/resources/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 更新资源目录（平台管理员）。

### 请求路径
```http
PUT /armory/auth/v1/resources/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `kind` | `string` |  | N |  | system、database、table、query、page、form |
| `application` | `string` |  | N |  |
| `actions` | `Array<string>` |  | N |  |
| `description` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


## 删除资源目录（平台管理员）。

### 请求路径
```http
DELETE /armory/auth/v1/resources/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 查询角色（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/roles
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.Role>` |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Role`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 创建角色（平台管理员）。

### 请求路径
```http
POST /armory/auth/v1/roles
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 查询角色（平台管理员）。

### 请求路径
```http
GET /armory/auth/v1/roles/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 更新角色（平台管理员）。

### 请求路径
```http
PUT /armory/auth/v1/roles/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `policies` | `Array<armory.auth.Policy>` |  | N |  | 保留协议字段；授权使用 policy_ids |
| `policyIds` | `Array<string>` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Permission`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `resource` | `string` |  | N |  |
| `action` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | Object type |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.Policy`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `effect` | `string` |  | N |  |
| `subjects` | `Array<armory.auth.Subject>` |  | N |  |
| `permissions` | `Array<armory.auth.Permission>` |  | N |  |
| `conditions` | `Array<armory.auth.Policy.Condition>` |  | N |  |
| `revision` | `integer` | `Int64` | N |  | 更新须携带读取时的修订号 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `disabled` | `boolean` |  | N |  |


#### `armory.auth.Policy.Condition`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `operator` | `string` |  | N |  |
| `key` | `string` |  | N |  |
| `values` | `Array<mojo.core.Value>` |  | N |  |
| `negated` | `boolean` |  | N |  | 仅 contains 允许显式逻辑否定 |


#### `armory.auth.Subject`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `type` | `string` |  | N |  | one of user,group,access_key |
| `domain` | `string` |  | N |  |
| `attributes` | `mojo.core.Object` |  | N |  | attributes of the subject for the policy, like: {department: "Finance"} |


#### `mojo.core.Value`
| type | format | description |
|---|---|---|
| `null` |  |  |
| `boolean` |  |  |
| `string` |  |  |
| `string` | `Bytes` | the format is: `b64.{base64 encoded bytes}` |
| `integer` | `Int64` |  |
| `number` | `Float64` |  |
| `mojo.core.Object` |  |  |
| `array` |  |  |


## 删除角色（平台管理员）。

### 请求路径
```http
DELETE /armory/auth/v1/roles/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 用户登录

### 请求路径
```http
POST /armory/auth/v1/sessions
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `string` |  | N |  |
| `captcha` | `string` |  | N |  |
| `password` | `string` |  | N |  |
| `otp` | `string` |  | N |  |
| `type` | `string` |  | N |  |
| `domain` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 轮换当前访问会话，旧 Token 随即失效。

### 请求路径
```http
POST /armory/auth/v1/sessions:refresh
```


### 请求参数

### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 重核目标公司并轮换当前应用会话。

### 请求路径
```http
POST /armory/auth/v1/sessions:switch_company
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `user` | `armory.auth.User` |  | N |  |  |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |


#### `armory.auth.SessionInfo`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `sessionId` | `string` |  | N |  |
| `device` | `string` |  | N |  |
| `current` | `boolean` |  | N |  |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `lastUseTime` | `string` | `Timestamp` | N |  |  |
| `expireTime` | `string` | `Timestamp` | N |  |  |
| `authenticationTime` | `string` | `Timestamp` | N |  |  |
| `strength` | `string` |  | N |  |
| `policyVersion` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `employeeId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |


#### `armory.auth.TOTP`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `secret` | `string` |  | N |  |
| `qrCode` | `string` |  | N |  | base64 encoded png image file |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 查询用户

### 请求路径
```http
GET /armory/auth/v1/users
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |
| `page_size` | `integer` | `Int32` | 否 |  | the page size for pagination request |
| `page_token` | `string` |  | 否 |  | the page token for pagination request, usually like "1", "2" ... |
| `skip` | `integer` | `Int32` | 否 |  | skip the first items count for the request |
| `filter` | `string` |  | 否 |  | the mojo expression for DB query |
| `order` | `mojo.core.Ordering` |  | 否 |  | setting the order field for result, like "name desc" |
| `field_mask` | `string` | `FieldMask` | 否 |  | control the fields which need to be retrieved |
| `unique` | `boolean` |  | 否 |  | make the fields which returns are unique, equals to "SELECT DISTINCT" in sql |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 创建用户

### 请求路径
```http
POST /armory/auth/v1/users
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 获取用户

### 请求路径
```http
GET /armory/auth/v1/users/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 更新用户

### 请求路径
```http
PUT /armory/auth/v1/users/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |


#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
对象为空

## 删除用户

### 请求路径
```http
DELETE /armory/auth/v1/users/{id}
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


### 返回值

#### 返回对象
对象为空

## 管理员设置禁用和锁定状态，同时撤销全部会话。

### 请求路径
```http
PUT /armory/auth/v1/users/{id}/status
```


### 请求参数

#### Path 参数
| 参数名 | 参数类型 | 格式类型 | 说明 |
|---|---|---|---|
| `id` | `string` |  |  |


#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `disabled` | `boolean` |  | 否 |  |  |
| `locked` | `boolean` |  | 否 |  |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 批量创建用户，任一失败整体回滚。

### 请求路径
```http
POST /armory/auth/v1/users:batch
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `domain` | `string` |  | 否 |  |  |


#### Body 请求对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


### 返回值

#### 返回对象
| type | description |
|---|---|
| `Array<armory.auth.User>` |  |


#### `armory.auth.User`
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `name` | `string` |  | N |  |
| `description` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `salt` | `string` |  | N |  | 密码盐 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `active` | `boolean` |  | N |  | 是否激活 |
| `otpSecret` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `updateTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |


## 用户登出

### 请求路径
```http
POST /armory/auth/v1/users:logout
```


### 请求参数

#### Query 参数
| 参数名 | 参数类型 | 格式类型 | 是否必须 | 默认值 | 说明 |
|---|---|---|---|---|---|
| `user` | `string` |  | 否 |  | user可以是用户ID，name, mail等唯一性字段 |


### 返回值

#### 返回对象
对象为空

## 本人领取工作项。

### 请求路径
```http
POST /armory/auth/v1/work_items:claim
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `itemId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `title` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `title` | `string` |  | N |  |
| `state` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `signature` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |
| `submitTime` | `string` | `Timestamp` | N |  |  |


## 查询本公司工作项。

### 请求路径
```http
POST /armory/auth/v1/work_items:get
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `itemId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `title` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `title` | `string` |  | N |  |
| `state` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `signature` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |
| `submitTime` | `string` | `Timestamp` | N |  |  |


## 发放工作项。

### 请求路径
```http
POST /armory/auth/v1/work_items:open
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `itemId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `title` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `title` | `string` |  | N |  |
| `state` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `signature` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |
| `submitTime` | `string` | `Timestamp` | N |  |  |


## 交回或收回已领取的工作项。

### 请求路径
```http
POST /armory/auth/v1/work_items:release
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `itemId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `title` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `title` | `string` |  | N |  |
| `state` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `signature` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |
| `submitTime` | `string` | `Timestamp` | N |  |  |


## 本人按原修订号提交并署名。

### 请求路径
```http
POST /armory/auth/v1/work_items:submit
```


### 请求参数

#### Body 请求对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `itemId` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `title` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |


### 返回值

#### 返回对象
| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `id` | `string` |  | N |  |
| `domain` | `string` |  | N |  |
| `companyId` | `string` |  | N |  |
| `application` | `string` |  | N |  |
| `environment` | `string` |  | N |  |
| `title` | `string` |  | N |  |
| `state` | `string` |  | N |  |
| `revision` | `integer` | `Int64` | N |  |
| `employeeId` | `string` |  | N |  |
| `userId` | `string` |  | N |  |
| `signature` | `string` |  | N |  |
| `conclusion` | `string` |  | N |  |
| `submitTime` | `string` | `Timestamp` | N |  |  |
