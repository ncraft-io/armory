/// 经当前授权核验的记录附件。局部预览只返回独立预览件。
type RecordContent {
    record_id: String @1 @iam.field("file.record_id") //< 所属记录
    version: Int64 @2 @iam.field("file.version") //< 记录当前版次
    media_type: String @3 @iam.field("file.media_type") //< 本次返回文件的媒体类型
    size: Int64 @4 @iam.field("file.size") //< 本次返回的字节数
    url: String @5 @iam.field("file.url") //< 同一用途的相对地址，使用时重新核权
    content: Bytes @6 @iam.field("file.content") //< HTTP 为文件响应，RPC 在此返回内容
}
