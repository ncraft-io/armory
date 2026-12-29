/// 文件服务
@iam.protected
interface File {
    /// 下载文件，支持 HTTP HEAD 和 Range 请求
    @http.get("/armory/file/v1/files/{name:.+}")
    @http.head("/armory/file/v1/files/{name:.+}")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:files/read")
    get_file(name: String @1) //< 文件名称
            -> BinaryFile

    /// 上传文件，采用http form的形式进行上传，返回文件元信息
    @http.post("/armory/file/v1/files")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:files/write")
    create_file(file: BinaryFile @1) //< 需要上传的文件
            -> BinaryFile

    /// 批量上传文件，采用http form的形式进行上传，返回文件元信息
    @http.post("/armory/file/v1/files:batch")
    @iam.access("resource")
    @iam.credential("session")
    @iam.requirement("system:files/write")
    batch_create_file(files: [BinaryFile] @1 @http.body) //< 需要上传的文件集
            -> [BinaryFile]

    /// 只读局部预览件，支持 HTTP HEAD 和 Range。
    @http.get("/armory/file/v1/records/{record_id}/versions/{version}/preview")
    @http.head("/armory/file/v1/records/{record_id}/versions/{version}/preview")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("file.preview")
    @iam.capabilities("rows,fields,preview")
    preview_file(record_id: String @1 @iam.field("file.record_id"), version: Int64 @2 @iam.field("file.version")) -> RecordContent

    /// 下载获准的该版记录原件，支持 HTTP HEAD 和 Range。
    @http.get("/armory/file/v1/records/{record_id}/versions/{version}/download")
    @http.head("/armory/file/v1/records/{record_id}/versions/{version}/download")
    @iam.access("resolver")
    @iam.credential("session")
    @iam.requirement("file.download")
    @iam.capabilities("rows,fields,download")
    download_file(record_id: String @1 @iam.field("file.record_id"), version: Int64 @2 @iam.field("file.version")) -> RecordContent
}
