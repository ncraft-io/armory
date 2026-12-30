| field | type | format | required | default | description |
|---|---|---|---|---|---|
| `createFields` | `Array<string>` |  | N |  |
| `deleteRows` | `boolean` |  | N |  | 当前行的独立删除权限，默认关闭 |
| `deny` | `boolean` |  | N |  |
| `exportFields` | `Array<string>` |  | N |  |
| `filterFields` | `Array<string>` |  | N |  |
| `hide` | `Array<string>` |  | N |  |
| `mask` | `Array<string>` |  | N |  |
| `policyId` | `string` |  | N |  |
| `read` | `Array<string>` |  | N |  |
| `sortFields` | `Array<string>` |  | N |  |
| `statFields` | `Array<string>` |  | N |  |
| `updateFields` | `Array<string>` |  | N |  |
| `when` | `armory.auth.DataExpression` |  | N |  | and、or、not 只使用 args，比对运算只使用 left 和 right。 |
