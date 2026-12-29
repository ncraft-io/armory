| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `active` | `boolean` |  | N |  | 是否激活 |
| `createTime` | `string` | `Timestamp` | N |  |  |
| `deleteTime` | `string` | `Timestamp` | N |  | 是否删除 |
| `description` | `string` |  | N |  |
| `disabled` | `boolean` |  | N |  | 管理员禁用账号 |
| `domain` | `string` |  | N |  |
| `emailAddress` | `string` |  | N |  |
| `emailVerified` | `boolean` |  | N |  |
| `id` | `string` |  | N |  |
| `isAdmin` | `boolean` |  | N |  | 平台管理员，仅离线初始化设置 |
| `locked` | `boolean` |  | N |  | 管理员锁定账号 |
| `loginTime` | `string` | `Timestamp` | N |  | 用户最近的登录时间 |
| `name` | `string` |  | N |  |
| `nickName` | `string` |  | N |  |
| `otpSecret` | `string` |  | N |  |
| `password` | `string` |  | N |  | 创建时提交密码材料，服务端存储 Argon2id；响应不返回 |
| `passwordAlgorithm` | `string` |  | N |  | 服务端管理，argon2id |
| `phoneNumber` | `string` |  | N |  |
| `phoneVerified` | `boolean` |  | N |  |
| `salt` | `string` |  | N |  | 密码盐 |
| `sessionVersion` | `integer` | `Int64` | N |  | 服务端会话版本，响应不返回 |
| `updateTime` | `string` | `Timestamp` | N |  |  |
