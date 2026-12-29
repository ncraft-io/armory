| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `content` | `string` | `Bytes` | N |  | HTTP 为文件响应，RPC 在此返回内容 |
| `mediaType` | `string` |  | N |  | 本次返回文件的媒体类型 |
| `recordId` | `string` |  | N |  | 所属记录 |
| `size` | `integer` | `Int64` | N |  | 本次返回的字节数 |
| `url` | `string` |  | N |  | 同一用途的相对地址，使用时重新核权 |
| `version` | `integer` | `Int64` | N |  | 记录当前版次 |
