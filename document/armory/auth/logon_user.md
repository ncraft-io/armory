| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `deviceToken` | `string` |  | N |  |
| `loginTime` | `string` | `Timestamp` | N |  |  |
| `session` | `armory.auth.SessionInfo` |  | N |  | 本人会话摘要，设备名称仅用于辨认。 |
| `token` | `string` |  | N |  |
| `totp` | `armory.auth.TOTP` |  | N |  | need user to set the totp app when the user login first time. |
| `user` | `armory.auth.User` |  | N |  |  |
