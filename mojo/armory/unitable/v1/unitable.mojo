
/// 统一表单服务
@iam.protected
interface Unitable {
    /// 查询服务范围内的所有数据库及表单
    @http.get("/armory/unitable/v1/databases")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:unitable/discover")
    list_databases() -> [Database]

    /// 创建表单
    @entity("Table")
    @http.post("/armory/unitable/v1/databases/{database}/tables")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.database/table.create")
    create_table(database: String @1, table: Table @2 @http.body) -> Table

    /// 更新表单
    @entity("Table")
    @http.put("/armory/unitable/v1/databases/{database}/tables/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table_id/schema.update")
    update_table(database: String @1, table: Table @2 @http.body, id: String @3, force: Bool @4)

    /// 获取表单
    @entity("Table")
    @http.get("/armory/unitable/v1/databases/{database}/tables/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table_id/schema.read")
    get_table(database: String @1, id: String @2) -> Table

    /// 查询表单
    @entity("Table")
    @http.get("/armory/unitable/v1/databases/{database}/tables")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.database/table.list")
    list_tables(database: String @1) -> [Table]

    /// 删除表单
    @entity("Table")
    @http.delete("/armory/unitable/v1/databases/{database}/tables/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table_id/schema.delete")
    delete_table(database: String @1, id: String @2, force: Bool @3)

    /// 直接从数据库中同步指定的表
    @entity("Table")
    @http.post("/armory/unitable/v1/databases/{database}/tables/{id}:sync")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table_id/schema.update")
    sync_table(database: String @1, id: String @2) -> Table

    /// 在指定的表内创建列
    @entity("Column")
    @http.post("/armory/unitable/v1/databases/{database}/tables/{table}/columns")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    create_column(database: String @1, table: String @2, column: Column @3 @http.body) -> Column

    /// 在指定的表内更新列
    @entity("Column")
    @http.put("/armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    update_column(database: String @1, table: String @2, column: Column @3 @http.body, id: String @4)

    /// 在指定的表内获取列
    @entity("Column")
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.read")
    get_column(database: String @1, table: String @2, id: String @3) -> Column

    /// 在指定的表内删除列
    @entity("Column")
    @http.delete("/armory/unitable/v1/databases/{database}/tables/{table}/columns/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    delete_column(database: String @1, table: String @2, id: String @3)

    /// 在指定的表内查找列
    @entity("Column")
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/columns")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.read")
    list_columns(database: String @1, table: String @2) -> [Column]

    /// 在指定的表内批量创建列
    @entity("Column")
    @http.post("/armory/unitable/v1/databases/{database}/tables/{table}/columns:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    batch_create_columns(database: String @1, table: String @2, columns: [Column] @3 @http.body)

    /// 在指定的表内批量更新列
    @entity("Column")
    @http.put("/armory/unitable/v1/databases/{database}/tables/{table}/columns:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    batch_update_column(database: String @1, table: String @2, columns: [Column] @3 @http.body)

    /// 在指定的表内批量删除列
    @entity("Column")
    @http.delete("/armory/unitable/v1/databases/{database}/tables/{table}/columns:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/schema.update")
    batch_delete_column(database: String @1, table: String @2, ids: [String] @3)

    /// 在指定的表内新增数据
    @http.post("/armory/unitable/v1/databases/{database}/tables/{table}/rows")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.create")
    @iam.capabilities("rows,fields,mask,create")
    @iam.dynamic("unitable.columns.v2")
    create_row(database: String @1, table: String @2, row: Object @3 @http.body) -> Object

    /// 在指定的表内更新指定ID的数据
    @http.put("/armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.update")
    @iam.capabilities("rows,fields,mask,update")
    @iam.dynamic("unitable.columns.v2")
    update_row(database: String @1, table: String @2, id: String @3, row: Object @4 @http.body, update_mask: FieldMask @5)

    /// 在指定的表内获取某一行数据
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.read")
    @iam.capabilities("rows,fields,mask,filter,sort,count")
    @iam.dynamic("unitable.columns.v1")
    get_row(database: String @1, table: String @2, id: String @3) -> Object

    /// 在指定的表内获取某一行数据
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.read")
    @iam.capabilities("rows,fields,mask,filter,sort,count")
    @iam.dynamic("unitable.columns.v1")
    batch_get_row(database: String @1, table: String @2, ids: [String] @3) -> [Object]

    /// 删除指定某一行。受控表须提供当前正整数修订号，未受控表沿用无版本请求。
    @http.delete("/armory/unitable/v1/databases/{database}/tables/{table}/rows/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.delete")
    @iam.capabilities("rows,fields,mask,delete")
    delete_row(database: String @1, table: String @2, id: String @3, revision: Int64 @4)

    /// 查询行
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.read")
    @iam.capabilities("rows,fields,mask,filter,sort,count,query,relation")
    @iam.dynamic("unitable.columns.v2")
    list_row(database: String @1, //< specify the database name
             table: String @2, //< specify the table name
             query: String @3) //< specify the query expression loads form config file
             -> [Object]

    /// 查询行的相关字段的统计值
    /// 如果未设置stats字段，则检查columns中是否配置了statistical，如果有可以自动进行统计
    ///     对于文本类型，只统计 group 的 count
    ///     对于数字类型，则统计 count,sum,avg,max,min
    ///     对于时间类型，则统计时间范围，并可以按年、按月、按天、按小时进行count统计
    /// 如果设置了stats字段，则只按照stats字段的表达式进行统计
    ///     对于文本类型，支持 group text_field   ==>  count text_field group text_field
    ///     对于数字类型，支持 count number_field, sum number_field
    ///     对于时间类型，支持 range time_field, years time_field, months, days, hours
    /// 输出
    ///     基本输出
    ///         { "field_name": {"function_name": "value" }}
    ///     group函数
    ///         { "field_name": {"group_by": {"field_value1": {"count": value}, "field_value2": {"count": value}}
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows:stat")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.stat")
    @iam.capabilities("rows,fields,filter,count,aggregate")
    @iam.dynamic("unitable.columns.v2")
    get_row_stat(database: String @1, //< specify the database name
             table: String @2, //< specify the table name
             filter: String @3 //< additional filter expression
             stats: [String] @4) //< specify the statistics field expression, like `sum field`
             -> Object

    /// 导出行(实现不同的权限控制)
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows:export")
    @http.get("/armory/unitable/v1/databases/{database}/tables/{table}/rows:export/{filename}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.export")
    @iam.capabilities("rows,fields,mask,filter,sort,count,export")
    @iam.dynamic("unitable.columns.v2")
    export_row(database: String @1, table: String @2, filename: String @3) -> [Object]

    /// 批量创建行数据
    @http.post("/armory/unitable/v1/databases/{database}/tables/{table}/rows:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.create")
    @iam.capabilities("rows,fields,mask,create")
    @iam.dynamic("unitable.columns.v2")
    batch_create_rows(database: String @1,table: String @2, rows: [Object] @3 @http.body) -> [Object]

    /// 批量更新行数据
    @http.put("/armory/unitable/v1/databases/{database}/tables/{table}/rows:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.update")
    @iam.capabilities("rows,fields,mask,update")
    @iam.dynamic("unitable.columns.v2")
    batch_update_rows(database: String @1,table: String @2, rows: [Object] @4 @http.body, update_mask: FieldMask @5) -> [Object]

    /// 批量删除行。受控表按 ids 与 revisions 的顺序逐项配对，最多 100 项，任一失败整批回滚。
    @http.delete("/armory/unitable/v1/databases/{database}/tables/{table}/rows:batch")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.table/row.delete")
    @iam.capabilities("rows,fields,mask,delete")
    batch_delete_rows(database: String @1, table: String @2, ids: [String] @3, revisions: [Int64] @4)

    /// 保存数据库中的预定义查询；保存前验证 SQL、参数及结果列。
    @entity("DbQuery")
    @http.post("/armory/unitable/v1/databases/{database}/queries")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.database/query.create")
    create_db_query(database: String @1, query: DbQuery @2 @http.body) -> DbQuery

    /// 更新数据库查询；id 为查询名称或 database.name。
    @entity("DbQuery")
    @http.put("/armory/unitable/v1/databases/{database}/queries/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.query/update")
    update_db_query(database: String @1, id: String @2, query: DbQuery @3 @http.body)

    /// 获取查询定义；effective=true 时返回结合配置后实际生效的定义。
    @entity("DbQuery")
    @http.get("/armory/unitable/v1/databases/{database}/queries/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.query/read")
    get_db_query(database: String @1, id: String @2, effective: Bool @3) -> DbQuery

    /// 分页查询定义；effective=true 时先合并配置覆盖，再筛选、排序及分页。
    @entity("DbQuery")
    @http.get("/armory/unitable/v1/databases/{database}/queries")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.database/query.list")
    list_db_queries(database: String @1, effective: Bool @2) -> [DbQuery]

    /// 删除数据库中保存的查询，不影响配置文件。
    @entity("DbQuery")
    @http.delete("/armory/unitable/v1/databases/{database}/queries/{id}")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.query/delete")
    delete_db_query(database: String @1, id: String @2)

    /// 按名称执行预定义查询：数据库专属配置优先，其次全局配置，最后数据库定义。
    @http.post("/armory/unitable/v1/databases/{database}/queries/{id}:run")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("unitable.query/run")
    @iam.capabilities("rows,fields,mask,filter,sort,count,query,relation")
    @iam.dynamic("unitable.columns.v2")
    run_db_query(database: String @1, id: String @2, parameters: Object @3 @http.body) -> [Object]
}
