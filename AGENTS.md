# AGENTS.md

本文件是 Picsky 仓库的规则文件, 约束所有在本仓库中工作的代理与协作者.

## 项目概述

Picsky 是运行在服务器上的图片上传中间层与管理系统, 通过 WebUI 和 REST API 提供服务.
图片写入外部存储后端, 由外部 CDN 域名分发; 本服务不存储图片.

## 不可违背的约束

1. 接口与鉴权分离
   - 网页 API 固定使用 `/api/internal`, 仅接受会话 Cookie; OpenAPI 固定使用 `/api/v1`, 仅接受 `X-API-Key` 请求头.
   - 两套接口共用同一套业务 service 层, 不得复制业务逻辑或维护两套实现.
   - API 密钥只能在网页 API 中管理; 密钥权限仅 `drivers` (固定授予, 允许读取存储驱动与可用存储策略) 与 `upload` (创建时默认授予, 可取消).
2. 不新增图片本地存储能力
   - 禁止引入本地文件系统存储驱动.
   - 本地分发模式仍将对象写入外部存储, 仅由 Picsky 读取并分发, 不属于本地图片存储.
   - 临时缓冲文件只允许存在于上传处理期间, 必须在处理结束后删除.
3. 接口必须认证
   - 除健康检查, 登录, 注册与本地分发路由外, 所有接口必须认证.

## 目录结构

```text
Picsky/
|-- cmd/picsky/     服务入口 (main)
|-- internal/
|   |-- api/        原生 REST handler 与路由
|   |-- apperr/     API 错误码
|   |-- config/     环境变量配置
|   |-- clientip/    请求 IP 来源探测与解析
|   |-- crypto/     AES-256-GCM 凭据加密
|   |-- db/         数据库连接 (SQLite WAL / PostgreSQL)
|   |-- hashing/    单遍多哈希
|   |-- httpupload/  multipart 上传解析
|   |-- imgdetect/  魔数格式探测与尺寸解析
|   |-- logx/       日志
|   |-- middleware/ 认证与权限中间件
|   |-- model/      数据模型
|   |-- service/    业务逻辑 (上传, 图库, 策略, 用户组, 设置, 维护队列)
|   |-- spool/      上传缓冲 (内存 / 临时文件)
|   |-- storage/    适配器接口, 能力声明, 魔法路径渲染
|   |   |-- acgfaka/   异次元店铺系统驱动 (站点地址, 手动 Cookie 或账号登录, 仅上传)
|   |   |-- celine/    思琳中国驱动 (固定地址, 无配置, 仅上传)
|   |   |-- cloudreve/ Cloudreve v4 驱动 (账号密码登录, 上传)
|   |   |-- colorful/  彩虹外链网盘驱动 (站点地址, 公开上传, 仅上传)
|   |   |-- ftp/       FTP 驱动 (服务器地址, 远程目录, 被动模式, 依赖 MLSD)
|   |   |-- littlepan/ LittlePan 驱动 (站点地址, 公开上传与删除)
|   |   |-- metaso/    秘塔驱动 (固定地址与公开前缀, 无配置, 仅上传)
|   |   |-- nodeimage/ Nodeimage 驱动 (固定地址与 Token, 后端直链, 上传与删除)
|   |   |-- oneimg/    初春图床驱动 (站点地址与 Token, 可选存储桶, 上传与远端缩略图)
|   |   |-- s3/        S3 兼容驱动 (AWS SDK S3 模块, 本地 / 远程分发, 两种寻址方式)
|   |   |-- sobot/     Sobot 驱动 (固定租户, 无配置, 仅上传)
|   |   |-- telegraph/ Telegraph 图床驱动 (站点域名, 公开上传, 仅上传)
|   |   `-- webdav/    WebDAV 驱动 (本地 / 远程分发, 本地经 /i 读取)
|   `-- web/        go:embed 前端产物 (build/ 由 scripts/build.sh 生成)
|-- migrations/     数据库迁移与默认设置
|-- scripts/        构建脚本
|-- web/            前端工程 (独立 npm 项目, React + TypeScript + Vite + Tailwind CSS v4 + @cloudflare/kumo + ECharts, 产物输出 build/)
|   `-- public/     站点资源 (logo.svg 站点图标与桌面图标源文件, logo.png 无损栅格, logo.webp 质量 95)
|-- desktop/        Windows 托盘客户端 (Go + MyGo 原生 UI)
|   `-- src/
|       |-- components/ui/  Kumo 适配基元 (按钮, 输入, 弹层, 表格等)
|       |-- components/     业务组件 (DataTable, DatePicker, TagsInput, States, gallery/, upload/ 等)
|       |-- lib/utils.ts    类名合并 (Kumo cn)
|       |-- index.css       全局样式与 Kumo 语义令牌映射
|       `-- theme/          主题模式 (light / dark / system)
```

## 开发约定

- Git 提交身份: 用户名 `YeqingKy`, 邮箱 `me@yeqing.im`.
- GitHub Actions 容器工作流仅在 `vX.Y.Z` tag push 时构建并发布 `ghcr.io/yeqingky/picsky:<版本 tag>` 与 `latest`; 分支 push 与 PR 不构建; GHCR 认证使用 `GITHUB_TOKEN`.
- `gitea-mirror` 工作流在 push 与手动触发时把分支与 tag 镜像推送到 `https://git.ovh.im/yeqing/Picsky.git`, 使用机密 `GITEA_ACCESS_TOKEN` 认证, 失败重试 3 次.
- 不把 `README` 用作变更日志; 变更日志写入仓库根目录的 `CHANGELOG.md` 并随版本提交, 每次发布在文件顶部追加版本段落, 版本倒序排列; 未发布的修改写入顶部最新的 `vX.Y.Z-rc.N` 预发布段落, 不追加到已发布 tag 对应的版本段落; 版本数量较多或单文件过长时改用 `CHANGELOG/` 目录, 每个版本一个文件.
- 存储适配器必须声明能力 (`upload`, `delete`, `overwrite`, `stat`, `presign`, `multipart`) 与分发模式 (`local` / `remote`); 新增驱动不得假设后端支持删除或覆盖, 上层按能力降级. 驱动未声明 `delete` 时删除记录直接返回 403, 不删除记录与外部对象. 声明 `local` 的驱动必须同时声明 `read` 并实现 `storage.FileURLProvider`, 返回对象在后端的访问链接.
- `sobot` 驱动固定租户与上传地址, 无配置项, 只接受图片, 由后端返回直链 (`url_from_backend`), 只声明 `upload` 能力; 策略不配置分发域名, 记录 `rel_path` / `object_key` 取返回 URL 的路径.
- `celine` 驱动固定思琳中国上传地址与公开路径, 无鉴权与配置项, 只接受图片且仅支持 PNG / JPEG / GIF, 由后端返回直链 (`url_from_backend`), 只声明 `upload` 能力; 单文件上限 20,971,326 字节 (20 MiB 扣除 multipart 开销), 服务端会重编码图片并清理元数据, 记录的哈希与大小仍按原始上传内容计算.
- `metaso` 驱动固定秘塔上传地址与公开前缀, 无鉴权与配置项, 只接受图片, 由后端返回直链 (`url_from_backend`), 只声明 `upload` 能力; 请求体上限 200 MiB (209,715,200 字节), 驱动文件上限 209,715,000 字节 (扣除 multipart 开销), 超限请求不会提前返回 413, 而是收完整个请求后返回 `errCode` 500; 错误一律 HTTP 200 + `errCode`, 必须按 `errCode` 判定失败; 服务端会把图片转码为 WebP, 并把最长边超过 2048 px 的图片等比缩小到最长边 2048 px, 但图片响应仍声明 `image/png;charset=UTF-8`, 记录的尺寸, 哈希与大小按原始上传内容计算.
- `nodeimage` 驱动对接 Nodeimage: 无 `config`, `secrets` 只保存 `token`; 上传 `POST https://api.nodeimage.com/api/upload`, multipart 字段为 `image`, 请求头 `X-API-Key`; 响应包含 `image_id` 与 `links.direct`, 记录 `rel_path` / `object_key` 均保存 `image_id`, 记录 URL 使用后端直链; 删除 `DELETE https://api.nodeimage.com/api/v1/delete/{image_id}`, 404 `IMAGE_NOT_FOUND` 视为不存在; 声明 `upload`, `delete`, `url_from_backend`, 仅远程分发, 不支持扫描, 查询与本地分发; API 反向代理实测请求体上限为 50 MiB, 驱动文件上限为 52,427,776 字节, 支持 JPG / JPEG / PNG / GIF / WebP.
- `oneimg` 驱动对接初春图床 (OneImg): `config` 保存 `endpoint` 与可选 `bucket_id`, `secrets` 保存 `token`; 上传 `POST /api/upload/images`, multipart 字段为 `images[]`, 未选择存储桶时不发送 `bucket_id`, 后端返回的 `/uploads/...` 相对路径按站点地址补全为绝对直链; 声明 `upload`, `thumbnail`, `url_from_backend` 与 `url_prefix_override`; 策略可选配置分发域名, 配置默认域名时记录直链为默认域名拼接后端返回路径, 未配置时使用站点直链; 缩略图直链由原图同目录追加 `thumbnails/` 得到, 图库卡片与列表使用该地址, 查看器与详情使用原图; 初春 API 删除权限尚未完善, 当前不声明删除能力; 单文件上限与允许格式以实例 `/api/uploadConfig` 为准, 驱动不写死. 存储桶列表通过独立管理接口 `POST /admin/policies/buckets` 按需读取, 不并入策略详情或列表; 新建策略首次展开下拉框时请求, 编辑页加载后预取, 请求超时 15 秒, 站点地址或 Token 变化时清空已选存储桶; 远端查询失败只影响该字段提示, 不得阻塞页面其他数据.
- `colorful` 驱动对接彩虹外链网盘 5.6 的公开上传接口: `config` 保存 `endpoint`; 上传 `POST {endpoint}/api.php`, multipart 字段为 `file`, 文件名取魔法路径文件名; 站点必须开启上传 API, 无需登录; 响应 `code=0` 为成功, 优先使用 `viewurl` (inline), 缺失时回退 `downurl`; 只声明 `upload` 与 `url_from_backend`, 不支持扫描, 删除与分发域名.
- `littlepan` 驱动对接 LittlePan_v2 的公开上传接口: `config` 保存 `endpoint`; 上传 `POST {endpoint}/api.php`, multipart 字段 `file`, `format=json`, `show=0`; 无需登录; 响应 `code=0` 为成功, 优先使用 `viewurl`, 缺失时回退 `downurl`; 只声明 `upload` 与 `url_from_backend`, 不支持删除, 扫描, 状态查询与分发域名. 公开 API 的 DELETE 对已存在文件返回 5xx 且无授权模型; 前端删除依赖登录会话, CSRF 与 `$_SESSION['fileids']`, 只允许删除同一浏览器会话上传的文件, 无法由无状态 API 复用. 连接测试只上传探测图, 探测对象会保留.
- `telegraph` 驱动对接 Telegraph 图床公开上传接口: `config` 只保存站点域名 `endpoint`; 上传 `POST {endpoint}/upload`, multipart 字段 `file`, 无鉴权; 响应为 `[{"src":"/file/..."}]`, 驱动按域名将相对路径补全为绝对直链; 只声明 `upload` 与 `url_from_backend`, 仅远程分发; 不支持删除, 扫描, 查询与分发域名; 连接测试只上传探测图, 探测对象会保留. 上传请求携带浏览器 User-Agent, Origin, Referer 与 Sec-Fetch 头以通过 Cloudflare 基础浏览器校验; 收到 403 托管质询时返回明确错误, 需在 Cloudflare 关闭该域名的浏览器完整性检查或托管质询.
- `acgfaka` 驱动对接异次元店铺系统 (acg-faka): `config` 保存 `endpoint` 与 `auto_login` (`true` / `false`, 默认 `false`), `secrets` 保存 `cookie` (USER_SESSION 原值或完整 Cookie), 自动登录时另存 `username` / `password` / `cookie_expires`; 上传 `POST {endpoint}/user/api/ticket/upload?mime=image`, multipart 字段 `file`, 必须携带与站点同主机的 `Referer` 和 Cookie; 响应 `code=200` 时 `data.url` / `data.path` 为站点内相对路径, 驱动按站点地址补全为绝对直链; 只声明 `upload` 与 `url_from_backend`, 不支持扫描, 删除, 状态查询与分发域名. 单文件上限 10 MiB (10,485,760 字节), 仅支持 PNG / JPEG / WebP.
- `acgfaka` 自动登录使用 `POST /user/api/authentication/login` (账号支持用户名, 邮箱或手机号), 支持 `42001` 两步验证并通过 `POST /user/api/authentication/totp` 完成; 登录后调用 `POST /user/api/security/deviceSessions` 读取 `current=true` 的 `expires_time` 作为 Cookie 到期时间. 站点必须关闭登录人机验证, 否则只能手动填写 Cookie. 上传返回会话失效时使用保存的账号密码重新登录并重试一次, 刷新后的 Cookie 在进程内缓存供后续请求复用; 两步验证账号在 Cookie 过期后无法自动刷新, 需重新登录. 管理后台手动模式提供 Cookie 验证按钮, 自动登录模式登录后 Cookie 输入框只读.
- `cloudreve` 驱动对接 Cloudreve v4: `config` 保存 `endpoint`, `directory` (默认 `/picsky`), `auto_login` (`true` / `false`, 默认 `false`), `secrets` 保存账号邮箱, 密码与 `refresh_token` / `refresh_expires` / `access_expires`; 自动登录关闭时只显示手填 Refresh Token 并调用刷新接口显示两个到期时间, 开启时显示账号密码并强制登录获取 Refresh Token, 输入框只读; 开启自动登录后 Refresh Token 刷新失败可回退账号密码登录; 账号密码登录支持 2FA; 登录成功后保存 RefreshToken 并默认启用策略, 未登录可保存但必须禁用, 列表启用开关在有令牌时才可用. 登录响应缺少 `direct_link_batch_size` 或为 0 时拒绝登录; 上传通过创建目录, 上传会话, 分片与 `PUT /file/source` 直链接口完成, 只支持本机, relay 或 remote 中转策略, 其他存储策略明确报错; 驱动声明 `upload`, `stat`, `delete`, 由后端返回直链; 删除通过 `DELETE /file` 将对象移入 Cloudreve 回收站 (`skip_soft_delete: false`), 文件不存在或已在回收站视为已删除, 不做物理删除; 魔法路径默认 `{md5:2}/{md5}.{ext}`, 实际对象键为目录加魔法路径, 记录 `rel_path` 不含目录而 `object_key` 含目录.
- `ftp` 驱动对接 FTP 服务器目录: `config` 保存服务器地址 `endpoint` (主机或 `主机:端口`, 允许 `ftp://` 前缀, 端口缺省 21) 与远程目录 `directory` (留空表示根目录), `secrets` 保存 `username` / `password` (留空按 `anonymous` 登录); 每次操作新建控制连接, 统一被动模式 (优先 EPSV, 回退 PASV, 数据连接优先复用控制连接主机地址以兼容 NAT), 上传 `STOR` 并按需逐级 `MKD`, 查询优先 `SIZE` / `MDTM` 并退化为 MLSD, 删除 `DELE` 且 550 时用查询区分不存在与无权限; 列举与扫描预检依赖 `MLSD`, 不支持 RFC 3659 的服务器直接报错; 声明 `upload`, `delete`, `overwrite`, `stat`, `list`, `read`, `mkdir` 与 `local` / `remote` 两种分发模式; 本地分发通过 `FileURLProvider` 返回不含凭据的 `ftp://` 访问链接, 由 `/i` 读取 `RETR` 并分发, 远程分发由分发域名拼接; 不实现 FTPS.
- `webdav` 驱动声明 `local` 与 `remote` 两种分发模式. `remote` 保持由分发域名拼接直链; `local` 由 Picsky 的 `/i` 路由读取对象并分发, 驱动通过 `FileURLProvider` 返回 WebDAV 访问链接, 记录 URL 保存该访问链接, 对外 URL 仍按分发域名拼接. 本地分发读取走驱动的 `Read`, Picsky 不直接访问记录中的访问链接.
- `s3` 驱动对接 S3 兼容对象存储, 只使用 AWS SDK Go v2 的 `aws`, `credentials` 与 `service/s3` 模块, 不引入 `config` / `manager` 等上层模块. `config` 保存可选 `endpoint`, 可选 `region` (留空时以 `us-east-1` 参与签名), `bucket` 与必填 `path_style`; `path_style=true` 为 Path Style(路径), `false` 为 Virtual Hosted Style(虚拟主机); `secrets` 保存 `access_key` / `secret_key`. 声明 `upload`, `delete`, `overwrite`, `stat`, `list`, `read` 与 `local` / `remote` 两种分发模式; 本地分发通过 `FileURLProvider` 返回对象访问链接, 由 `/i` 读取 `GetObject`, 远程分发由分发域名拼接; 列举分页读取 `ListObjectsV2`, 扫描预检列举一个对象; 不使用预签名 URL.
- 由后端下发直链 (`url_from_backend`) 的驱动不支持扫描补录, 扫描接口必须拒绝; 存储策略列表不提供扫描补录按钮; 本地分发策略同样不支持扫描补录, 编辑页隐藏扫描标签, 后端接口拒绝请求; 可扫描驱动在创建任务前执行可选预检 (`storage.ScanChecker`), WebDAV 使用根目录 PROPFIND 校验凭据, FTP 使用远程目录 MLSD 校验凭据与目录, 预检失败不入队; 扫描任务最长运行 30 分钟.
- 魔法路径模板必须包含除 `{ext}` 外的至少一个变量 (`{md5}` / `{sha256}` / `{sha512}` / `{seq}` / `{uuid}`, 哈希变量可带 `:x` 截取前 x 位), 且必须以 `.{ext}` 结尾; `{seq}` 最多一个并只允许 `rename`, 使用策略级原子计数器分配并跨输出格式共享, 已有匹配路径与扫描补录参与初始化与对账; 删除图片且外部对象确认删除后序号写入释放队列, 策略开关 `reuse_released_seq` 控制是否按先进先出复用, 关闭时仍记录; 模板变化时重置计数器并清空队列; 未使用 `{seq}` 时冲突重命名追加 `-N`, 其他生成变量在重试中固定.
- 本地分发将存储路径与分发路径分离: `path_template` 仅决定对象存储路径 (`rel_path` / `object_key`), `distribution_template` 决定对外分发路径 `dist_path`; 分发模板默认 `/{policy_id}/{storage_path}`, 支持存储路径模板的变量并额外支持仅在分发模板可用的 `{policy_id}` 与 `{storage_path}`, 不强制以 `.{ext}` 结尾; 分发模板中的 `{seq}` 要求存储路径模板同时包含 `{seq}`; 迁移版本 24 为旧本地策略回填 `/{storage_path}`, 并将已有图片的 `dist_path` 回填为 `rel_path`.
- 冲突策略只使用 `rename` / `skip`; `overwrite` 是后端能力声明, 不作为冲突策略.
- 上传冲突检查与复核的 `Stat` 查询必须失败关闭: 仅超时错误重试, 最多 3 次 (含首次); 其他错误写入服务端日志并返回通用后端错误, 不得按对象不存在继续写入; 后端返回 `ErrNotFound` 时按路径空闲继续.
- 由 Picsky 管理存储路径的目录型驱动 (WebDAV / FTP / S3 / Cloudreve) 必须在 `Put` 前通过 `Stat` 检查同名对象: 不存在才写入, 已存在返回 `ErrObjectExists` 并拒绝覆盖; 查询超时最多尝试 3 次 (含首次), 其他错误记录服务端日志并对用户返回通用提示.
- 对外错误响应必须通过 `apperr.From` 归一; 所有 5xx 与 `backend_error` 对普通用户使用通用消息并移除 `Details`, 原始错误仍写服务端日志; 管理员请求 (任一管理权限) 返回未清洗的原始消息与 `Details` 便于排查.
- 访问日志不记录查询串; `/api/internal/health` 健康检查不写访问日志, 避免容器探针刷屏.
- 上传成功与失败都写入日志: 失败动作固定为 `upload_failed`, 目标类型为 `policy` 并带策略 ID, 详情包含 `stage`, `source`, `size`, `original_filename`, `error_code`, `status` 与截断后的原始错误; 预检, 请求解析与策略解析失败由 API 层记录, 服务层上传失败由 Upload 统一记录, 同一请求不得重复写入.
- 原生 multipart 上传必须在解析请求体前完成认证, 上传权限与限流预检; 所有 multipart 非文件字段值每项最多 4 KiB, 最多 64 项, 字段名和值合计最多 64 KiB.
- 上传哈希与去重必须由服务端对完整上传内容计算, 客户端始终上传完整文件; 不提供客户端秒传预检接口, 不接受或信任客户端提供的哈希; 去重命中同样占用上传带宽与上传速率额度, 这是预期行为.
- 非上传接口按路径限制 JSON 请求体 1 MiB, 不按 `Content-Type` 豁免; 携带请求体的非上传接口只接受 `application/json` (含 `application/*+json`), 其他媒体类型返回 415 `unsupported_media_type`; 上传接口按路径豁免并自行限额.
- Base64 JSON 上传必须在读取请求体前完成认证, 上传权限与限流预检, 并流式读取 `data` 直接解码到共用上传缓冲, 禁止在内存完整保留编码字符串或解码副本; 不限组仍受 2 GiB 单次硬上限约束, `data` 字段前后区段各最多 32 KiB, data URL 头最多 4 KiB, 解码缓冲遵循 `PICSKY_UPLOAD_MEMORY_LIMIT`.
- 单文件上限统一以字节存储并按 全局 -> 用户组 -> 存储驱动 判定, 取最严格的一级; 系统基线始终生效, 用户组与存储策略的上限都不能高于系统基线, 策略上限还不能高于驱动声明, 保存时后端返回 400 阻止绕过; 超限返回 `file_too_large`, `details.scope` 标明来源 (`global` / `group` / `driver`). 驱动可声明单对象体积上限 (`max_file_size_bytes`, `0` 表示不限), 驱动或策略级触发时 message 以 "此存储策略最大支持" 开头; Sobot 固定 50 MiB (52,428,800 字节), Celine 20,971,326 字节 (20 MiB 扣除 multipart 开销), Metaso 209,715,000 字节 (200 MiB 扣除 multipart 开销), Nodeimage 52,427,776 字节 (50 MiB 请求体扣除 multipart 开销), 异次元店铺系统 10,485,760 字节 (10 MiB), WebUI 以右下角 toast 提示.
- 驱动可声明支持的图片格式 (`formats`, 空表示不限); 上传在系统格式白名单后校验策略格式, 不匹配返回 `unsupported_format`; Celine 仅支持 `png` / `jpeg` / `gif`, 异次元店铺系统仅支持 `png` / `jpeg` / `webp`, Nodeimage 支持 `jpeg` / `png` / `gif` / `webp`; 前端压缩对受限策略自动改用 JPEG, 未压缩原图的格式不支持时直接提示失败且不发请求.
- OpenAPI `GET /api/v1/policies` 返回密钥用户的可用存储策略, `items` 含 `id`, `name`, `type`, `driver_label`, `hint`, `is_default`, `max_file_size`, 另含 `default_id`; 需要 `drivers` 权限.
- `GET /api/internal/policies` 返回 `global.max_file_size` (系统基线单文件上限, 0 表示不限), `group` (`id`, `name`, `max_file_size`, `null` 表示不额外限制, `concurrency_limit` 为用户组并发上传上限) 与 `items`; `items` 每项不含驱动 `type`, 含 `max_file_size` (策略级与驱动级上限的较小值, 0 表示不限); WebUI 按三级的较小非零值拦截, 未启用压缩时入队前拒绝超限文件, 启用压缩时在压缩后与上传前判定, 超限只 toast 提示并标记失败, 不发请求.
- 单文件上限输入框统一提供 B / KB / MB 单位并默认 MB, 接口与数据库只用字节; 切换单位按 1024 进制换算并向下取整 (10250 B 切到 KB 显示 10), 不能被 1024 整除的驱动上限以 B 为单位展示; `GET /api/internal/admin/policies/drivers` 返回 `global_max_file_size` 与 `drivers`.
- 未设置 `PICSKY_TEMP_DIR` 时, spool 可将处理期溢出文件写入系统临时目录, 但 `CleanupStale` 必须跳过目录扫描; 仅对应用专用且隔离的临时目录执行启动残留清理.
- `/upload` 跨用户复用只返回当前用户自己的新记录, 不返回其他用户的记录 ID, URL 或大小.
- 注册页启用注册邮箱域名白名单时, 邮箱字段由左侧本地部分输入框与右侧域名下拉框组成, 提交时拼接为完整邮箱; 未启用白名单时为完整邮箱输入框; 白名单域名由 `GET /site` 的 `registration_email_domains` 提供.
- 首个用户的计数, 分组与创建必须在进程内互斥串行, 避免并发注册同时进入管理员组; 该保护依赖单实例部署.
- 人机验证使用服务商 (Cap / Cloudflare Turnstile) 与三个独立开关: 注册, 登录, 密码找回; 上传不校验. 三个场景均关闭时公开配置不下发站点 Key; 邮箱验证开启时新注册账号状态为 `1` (未验证), 实际组为 `只读`, `restore_group_id` 保存验证后的目标组; 验证邮件经有界进程内队列异步发送, 验证后改为正常并恢复目标组. 未验证账号可登录与重发邮件但无上传等权限; 重发按账号每小时 3 次, 每来源 IP 每小时 10 次限流; 状态 `2` (封禁) 不可登录且使用只读组; `0` 为正常.
- 用户名去首尾空白后仅允许 1-64 位 ASCII 英文字母和数字; 邮箱写入, 登录, 找回与管理员邮箱搜索前统一去首尾空白并转小写; 登录只接受邮箱. 注册页用户名, 邮箱, 密码与确认密码校验提示显示在字段标签同行右侧; 用户名粘贴时过滤空格与非法字符, 邮箱输入自动转小写, 服务端仍须校验.
- 登录邮箱去首尾空白并转小写后最多 255 字节, 超长返回统一 401 与通用凭据错误且不写审计; 审计详情序列化后超过 16 KiB 时替换为截断标记, 上传审计中的原始文件名最多 255 字节.
- 不存在邮箱, 封禁账号与密码错误必须返回相同 401 与通用提示; 不存在账号仍执行 bcrypt cost 12 虚拟散列校验. 公开注册的有效请求在查重前执行 bcrypt cost 12, 新建与重复请求统一返回相同 202 与通用响应, 且不下发会话 cookie.
- 启用 TOTP 的登录使用两步流程: 首次请求校验邮箱/密码与人机验证并返回短时挑战; 前端在模态框自动提交动态口令, 挑战必须一次性消费并绑定来源 IP / User-Agent; 启用 TOTP 必须验证当前密码, 登录动态口令计数器需原子消费且不可重放.
- 登录限流, TOTP 挑战, 审计与上传记录统一使用 `client_ip_source` 解析的地址; 默认使用 `REMOTE_ADDR`, 只有可信反向代理会覆盖所选请求头且应用端口不对公网开放时才配置代理头.
- 进程内限流器最多保存 10000 个键; 表满且无过期项时拒绝新键; 表满时每个窗口最多全表扫描一次, 密码找回先检查来源 IP 键, 超限立即返回, 不再插入邮箱键.
- 会话 Cookie 在原生 TLS, HTTPS `site_url` 或 `X-Forwarded-Proto: https` 下必须设置 `Secure`; 反代场景要求可信代理覆盖该头且应用端口不对公网开放.
- 密码找回令牌必须限时, 一次性且绑定当前密码散列; 邮件链接只在 URL fragment 携带令牌, WebUI 立即清理地址栏并通过 POST body 提交; 重置密码与清除 TOTP 秘钥必须在同一事务中完成; 登录页仅在公开站点信息报告 SMTP 发信已配置时显示找回入口.
- 登录卡片只显示 "登录" 标题, 不显示副标题; 卡片底部仅居中显示 "注册新账号" 链接, 不显示 "还没有账号?" 前缀; 认证骨架与该布局一致.
- 所有可输入控件 (Input, Textarea, TagsInput, SizeInput) 聚焦时隐藏占位文字 (`focus:placeholder:text-transparent`), 失焦后恢复, 避免光标与提示文字重叠; 系统设置 "格式与大小" 页的格式标签输入不显示占位文字与格式数量预览, 单文件上限不显示当前值提示.
- 所有输入框聚焦高亮统一使用 Kumo Input 的 `1.5px` `ring-ring/50` 描边; 自定义输入容器 (SizeInput, TagsInput) 不得使用更厚的焦点环.
- 所有应用 HTTP 响应必须设置 `Referrer-Policy: no-referrer`; WebUI HTML 入口声明同等 meta 策略.
- 会话令牌必须绑定 `users.session_version`; 登出, 修改密码, 密码重置与管理员重置用户密码递增版本并吊销该账号的全部旧会话; Cookie 修改密码成功后为当前浏览器签发新会话.
- 第三方登录仅使用 OIDC 授权码流程 (Authorization Code) 并强制 PKCE (S256); 提供方在系统设置 (站点, 注册, 人机验证, 邮箱, 隐私, 格式与大小, 其他, 实验性功能) 的第三方登录标签按驱动式列表管理, 仅在实验性 OIDC 开关开启时显示; 支持多个条目, 每条独立配置可手工编辑的发现文档 JSON, 客户端 ID / 密钥, Scope, 用户信息 GJSON 映射与用户组映射; 发现文档支持从 URL 导入, 表单不显示帮助提示, 字段标签必须自解释; 客户端密钥加密存储且不回显, 未配置密钥时按公共客户端处理. OIDC 关闭时站点公开提供方为空, 登录 / 注册页与个人设置隐藏入口.
- 系统设置末尾提供实验性功能标签, 所有开关默认关闭; OIDC 开关关闭时隐藏第三方登录设置标签与所有 OIDC 入口; API 密钥开关关闭时隐藏侧边栏 API 密钥入口, 且 API 密钥管理与 OpenAPI 端点返回 404.
- 新建第三方登录应用必须先通过分配接口预留 ID, 回调地址在分配后立即以只读输入框显示; 未保存的分配到期作废, 再次新建必须分配新 ID; 已删除应用的 ID 永不复用. 分配令牌一次性消费, 校验失败不得创建提供方.
- OIDC 回调必须校验一次性 state (同时绑定 `HttpOnly` state cookie), nonce, ID Token 签名 / issuer / audience 与 UserInfo; 身份唯一键为 `(provider_id, sub)`, 已绑定身份优先, 未绑定但提供方邮箱已验证时按邮箱绑定已有账号; 仅 `allow_unbound` 开启时自动创建用户, 用户组映射仅首次登录生效; 自动创建用户 `password_hash` 为空, 不发送密码找回邮件.
- OIDC 回调地址由 `site_url` 与 API 前缀生成, 不使用请求 Host; `site_url` 为空时拒绝发起登录; 删除提供方时同步删除身份绑定, 删除用户时清理 `oidc_identities`; 登录页与注册页的第三方登录按钮组只在存在已启用提供方时显示, 每个按钮使用提供方图标与 "使用 <名称> 登录" 文案.
- 个人设置提供第三方账号绑定与解绑, 仅接受会话登录; 每个提供方最多绑定一个第三方账号; 没有本地密码且仅剩一个绑定关系时禁止解绑; 绑定入口只对已启用提供方显示, 绑定与解绑均写入审计.
- 维护任务 (队列) 必须幂等可重试, 已完成任务可手动重跑, 不得绕过权限与能力降级; 外部对象删除成功与失败都必须写入维护队列, 驱动必须校验删除响应; 失败的对象删除任务保留为 `failed`, 不自动重试也不自动清理, 必须由管理员手动重试或删除, 重试成功后释放 `{seq}`; 手动策略扫描必须立即创建任务并返回任务 ID, 由后台队列列举并持久化对象清单后读取解析, 前端通过任务状态接口查询状态; WebDAV 与 FTP 只是内部存储通道, 不得对外暴露.
- 内置用户组 (`管理员` / `只读`, 由 `groups.is_system` 标记) 的权限位固定, 不可删除, 不可设为默认组.
- 删除用户组时必须同时检查 `users.group_id` 与 `users.restore_group_id`, 避免验证或解封后恢复到已删除的用户组.
- 后台区域入口按任一管理权限位判定 (`view_all`, `delete_all`, `manage_policies`, `manage_users`, `manage_groups`, `manage_settings`, `view_logs`), 各管理接口仍按自身权限位校验; `/admin/stats` 只要求后台入口.
- 用户组权限委派必须是调用者当前有效权限的子集; 创建用户/改组, 创建/更新用户组与设置新用户默认组都校验此约束. 管理员更新或删除用户前也校验目标用户实际权限组, 未验证/封禁账号按 `restore_group_id` 判定, 超出调用者权限返回 403.
- 更新/删除用户组或覆盖其策略白名单前校验目标组当前权限, 超出调用者权限返回 403; 组 PATCH 未出现的字段保持不变, 显式 `null` 清除可空字段, 移除 `upload` 权限时自动清除配额与上传限额.
- 前端样式使用 Tailwind CSS v4 与 Kumo 语义令牌 (`bg-kumo-base`, `bg-kumo-canvas`, `bg-kumo-recessed`, `text-kumo-default`, `text-kumo-subtle`, `border-kumo-line`, `ring-kumo-focus` 等), `src/index.css` 只把旧应用令牌映射到 Kumo 令牌; 禁止硬编码色值与 CSS-in-JS.
- 表单字段与分组标题的帮助提示统一显示在标题右侧的问号图标, 支持悬浮, 聚焦与点击展示, 不在标题下方重复展示.
- 系统设置表单控件按字段内容限宽; 图片分发路径固定为 `/i`, 站点设置不提供修改入口; 站点地址变化时同步本地策略中等于旧默认域名的分发域名行; 人机验证关闭时隐藏配置字段, 服务地址仅在选择 Cap 时显示; 注册邮箱白名单按完整域名精确匹配, 留空时不限制; 列表输入复用 `TagsInput`.
- 保存系统设置时, SMTP 服务器, 端口或加密方式, 以及人机验证提供方或服务地址发生变化且未同时提交对应密钥时, 必须清空旧密钥; 端点未变化时不得误清空.
- UI 组件库为 `@cloudflare/kumo`: 业务界面复用 `src/components/ui/` 的 Kumo 适配层, 或直接使用 Kumo 组件与原语; 禁止引入 shadcn/ui, Radix UI, MUI, Emotion 与 CSS-in-JS; 业务组件放 `src/components/`; 在成熟专用库明显优于自研时可以引入其他组件库 (当前: 图片查看使用 `photoswipe`, 图表使用 Kumo Chart/ECharts); Kumo 界面图标使用 `@phosphor-icons/react`, 其余图标保持 lucide-react; 全局提示统一使用 Kumo Toasty (右下角), 业务代码从 `web/src/lib/toast.ts` 调用 (成功 3 秒, 信息 4 秒, 警告与错误 5 秒), 不直接调用 toast manager; 通知类型由 Kumo variant 着色.
- Kumo 样式由 `web/src/index.css` 引入 `@cloudflare/kumo/styles` 并通过 `@source` 扫描包产物; 主题切换同步 `data-mode` 与 `color-scheme`; Kumo 链接通过 `LinkProvider` 适配 React Router, 侧栏菜单使用 `href` 保持客户端路由; 图表使用 `ChartPalette` 生成亮/暗主题色; Kumo 分类色板只有 6 色, 策略分布环形图在超过 6 个策略时使用扩展亮/暗色板, 保持各扇区颜色不同.
- 表格统一用 `src/components/DataTable.tsx`, 日期选择统一用 `src/components/DatePicker.tsx`, 空/错状态统一用 `src/components/States.tsx`; 需要新交互时先扩展这些共享组件.
- 加载骨架必须贴合实际页面结构; 表格首屏与局部刷新复用 `DataTable` 的列定义, 表头和行高, 瀑布流骨架复用 `MasonryGrid` 排布; 已知页面不得用通用表单/卡片骨架替代真实布局.
- 对话框与侧边面板统一使用 Kumo Dialog: 弹窗内容超出时在面板内纵向滚动, 不得裁切表单或底部操作按钮; 侧边面板铺满视口高度.
- 存储策略分发域名列表的"别名"与"域名 URL"列名与"添加域名"按钮在顶部同行, 只显示一次; 桌面端拖动手柄排序且首项为默认, 删除首项后新的首项接替, 小屏幕纵向排列.
- 读取图片列表与详情时, 只要策略存在默认分发域名, 直链必须按当前默认域名加记录路径重新拼接: 本地分发使用 `dist_path`, 远程分发使用 `rel_path`; 不得直接返回记录保存的旧 URL; 修改或补配默认域名后已有记录立即生效; 无默认域名时回退记录 URL. 该规则适用于所有支持分发域名的驱动. 初春图床的域名说明显示在 "添加域名" 按钮下方, 仅在没有域名时显示, 添加首个域名后隐藏.
- 存储策略编辑页的对象键与域名 URL 对照表只在基本信息 / 分发域名标签下显示 (魔法路径已有实时预览, 不重复展示); 基本信息底部对所有驱动显示驱动能力徽标; 分发域名标签名为"分发域名"; 本地分发时魔法路径标签显示为"存储路径"且不展示域名 URL, 分发域名后显示"分发路径"标签并带独立预览; 冲突策略示例只使用默认分发域名.
- 存储策略编辑页操作按钮位于表单内容底部右侧, 不使用固定底栏; 导入与导出仅在基本信息标签显示, 保存按钮始终显示, 不显示返回列表按钮.
- 存储策略未保存时不显示连接测试按钮与准备提示; 保存进入编辑模式后在连接信息标签底部显示测试按钮.
- 存储策略的 `distribution` 字段取值为 `local` / `remote`, 创建时由驱动声明的分发模式中选择, 编辑时只读且不允许修改; 迁移版本 21 为旧策略回填 `remote`. `distribution_template` 仅本地分发使用, 远程分发必须为空; `path_template` 始终是存储路径模板.
- 存储策略的 `concurrency_limit` 是多并发上限, 默认 5, 取值 1-64; 同一策略同时执行的外部写入不超过该值. 存储路径选择与序号分配仍在策略路径锁内串行, 路径确定后释放锁, 写入阶段按上限并发; 相同内容的上传按去重集合串行, 等待者复用已完成记录; 同一目标路径在写入前按对象键锁复核, 避免并发覆盖; 迁移版本 22 新增该字段并为旧策略回填 5. 并发名额, 信号量, 内容锁与路径锁均为进程内内存状态, 不写入数据库.
- 用户组的 `concurrency_limit` 是多并发上限, 默认 3, 取值 1-10; 限制同一用户同时进行的上传请求数, 不区分存储策略. 超限的 `Preflight` 返回 429 `rate_limited`; 名额在响应结束时释放. `GET /api/internal/policies` 的 `group.concurrency_limit` 返回生效值. 并发计数与等待队列均为进程内内存状态, 不写入数据库.
- 上传页设置中的并发数量取值 1 到当前用户组上限, 保存在当前浏览器; 浏览器按该值维持同时在途的上传请求, 每完成一个即发起下一个. 服务端仍按存储策略的 `concurrency_limit` 对写入排队, 因此实际写入并发取用户上限与策略上限的较小值.
- 上传页的压缩与上传是两条独立队列: 图片加入列表后立即按列表顺序单线程压缩, 未开启自动上传时最多保留 20 张已压缩待上传的图片; 上传队列按列表顺序等待靠前图片压缩完成后上传, 后续图片不得插队; 上传成功后释放压缩副本.
- 创建策略的驱动下拉列表每项在名称后显示该驱动声明的分发模式徽标 (`本地` / `远程`), 只声明远程的驱动只显示远程; 驱动字段名为"存储驱动".
- 本地分发策略的默认分发域名由 `site_url` + 固定 `/i` 生成; 默认与自定义域名都直接在后面拼接记录 `dist_path`, 不再附加分发路径. 站点地址变化时, 后端把值等于旧默认域名的本地策略域名行更新为新默认值, 自定义域名保持不变.
- 本地分发策略共用一套内容去重与存储路径冲突集合, 上传串行化使用全局本地路径锁; 同内容上传到不同本地策略复用已有记录, 存储路径冲突按驱动冲突策略重命名. 本地记录 URL 保存驱动访问链接, 对外 URL 使用分发域名加 `dist_path`.
- `/i/*` 是本地分发的固定路由; 该路由只接受 `GET` / `HEAD`, 按记录 `dist_path` 查询本地策略记录并通过驱动 `Read` 返回内容, 找不到记录或对象时返回 404.
- 存储策略列表操作列不提供扫描补录按钮; 扫描补录只在编辑页的扫描标签执行, 本地分发策略隐藏该标签.
- 存储策略列表的 "分发方式" 列显示 `本地(1 个域名)` / `远程(2 个域名)`, 域名数量使用阿拉伯数字; 不显示默认或别名徽标; 悬浮提示按 `别名: URL` 每行一个列出全部域名.
- 存储策略列表每行最左侧为三横线拖拽把手, 拖动调整展示顺序并提交完整策略 ID 顺序到 `PATCH /api/internal/admin/policies`; 拖拽使用 dnd-kit, 行位移带过渡动画, 也可用上下方向键调整; 编辑页不提供排序输入, 新建策略默认追加到列表末尾.
- 存储策略列表的 "使用情况" 列显示该策略下 `kind=image` 的记录数, 点击跳转到 `/gallery?policy_id=<id>`, 由图库按策略筛选.
- 存储策略提示文字在基本信息中配置 (最长 500 字符); 上传页在策略选择器左侧显示信息图标, 悬浮或点击时以 Popover 展示, 留空不显示; 静态文案与 `aria-label` 必须使用 i18n key.
- 存储策略编辑页中开关类字段 (复用已释放的 `{seq}`, 扫描试运行) 统一标签与提示在左, 开关在右; 基本信息顺序为策略名称, 存储驱动, 分发模式, 单文件上限, 多并发上限, 提示文字; 启用策略开关位于列表操作列首项; 新建策略选择驱动时按驱动自动填入普通用户可见的简单提示, 仅当提示为空或仍为已知默认值时替换; 本地分发默认域名由前端在切换到本地模式时预填, 切回远程时移除站点分发路径行并保留自定义域名.
- Cloudreve 策略连接页只使用账号密码登录, 提供登录按钮; 账号密码需要关闭 Cloudreve 登录人机验证, 2FA 使用二级对话框输入动态口令; 登录成功或凭据变化时同步更新表单登录状态, 未登录保存时提交 `enabled=false`; 编辑页保留魔法路径标签.
- 图库删除记录成功后统一提示 "已删除图片" / "已删除选中的 N 条图片", 不区分外部对象已删除, 进入维护队列或保留; 外部对象状态只在维护队列查看.
- 图库筛选使用原始文件名, 格式与存储策略; 不提供开始时间和结束时间筛选; 仅存在筛选条件时渲染清空筛选按钮.
- 仪表盘最近上传只查询 `source` 为 `web` / `api` 的记录, 不包含扫描补录; 图库资产总数仍统计全部 `kind=image` 记录; `GET /images` 的 `source` 参数为逗号分隔的来源过滤, 仅接受 `web` / `api` / `scan`.
- 图库瀑布流多选模式下, 点击卡片任意位置切换选中状态, 不打开图片查看器; 左上角选中框保留, 点击它只切换一次.
- 图库图片查看器使用 `photoswipe`: 桌面端左侧大图 + 右侧 400px 信息栏, 移动端全屏图片 + 底部 "图片详情" 面板; 背景为模糊后的图库网页 (全屏 `backdrop-filter`), 不使用图片放大模糊; 预加载当前图片前面两张与后面两张 (共四张, 不含当前图); 信息栏加载态使用居中旋转圆环, 不使用骨架屏; 切换图片时保留上一张详情直到新数据到达, 避免加载态闪烁; PhotoSwipe 的右侧控件必须避让信息栏; 删除确认等 `AlertDialog` 层级必须高于查看器, 否则确认框不可见; 关闭后不得残留 `.pswp` 节点.
- 图库瀑布流卡片外层使用 `content-visibility: auto` 与 `contain-intrinsic-block-size`, 离屏卡片跳过布局与绘制; 不得卸载 `<img>` 节点, 避免滚动回看时重新加载.
- 弹层遮罩不使用 `backdrop-filter` 模糊, 只使用半透明背景与透明度动画; 全屏模糊会在图库上方每帧重算, 导致抽屉展开掉帧. 图片查看器背景例外: 按要求模糊图库网页, 使用全屏 `backdrop-filter`, 不叠加图片放大背景.
- `LazyImage` 的加载与失败状态必须绑定当前图片直链; 直链变化时应同步派生 `loading` 状态, 不依赖 effect 异步重置.
- 横向标签页统一使用 Kumo `Tabs` 的 segmented 小号样式 (`variant="segmented"` 配合 `size="sm"`), 不使用下划线样式; 页面不得自行实现标签焦点环或指针焦点逻辑. 当前标签在页面切换或容器缩放后必须自动滚入可视区域, 不得停留在左右渐隐遮罩下.
- 页面级操作默认显示在页面顶部右侧; 图库与用户管理页不显示页面标题, 操作按钮与筛选/搜索行右侧对齐; 仅系统设置与存储策略编辑的保存操作使用右下角固定操作栏, 操作栏顶部边线与左侧栏底部边线共线; 全局顶栏的压缩设置与上传设置仅在 `/upload` 页面显示, 主题与用户菜单保持在右上角.
- 所有页面标题下不显示副标题或说明文字; `PageHeader` 不提供 description 属性, 只接收标题, children 与 actions.
- 图库页不显示页面标题, 视图切换与多选操作与筛选输入框同一行右侧; 用户管理页不显示页面标题, 新建用户按钮与关键字搜索输入框同一行右侧.
- 所有外部图片必须设置 `referrerPolicy`: `LazyImage` 统一处理图库卡片, 列表与预览, PhotoSwipe 在 `contentLoadImage` 事件中设置动态创建的图片; 命中 Referrer 白名单时发送 Referer, 否则 `no-referrer`.
- `referrer_allowlist` 按行保存, 一行一个域名, 后端规范化并去重 (最多 100 个); 匹配使用域名后缀, 例如 `a.com` 命中 `x.a.com`; 留空表示全部禁止 Referer.
- 复制 HTML 格式时必须对 URL 与文件名执行 HTML 属性上下文转义; 其他复制格式保持各自的原始格式.
- 个人设置账户信息按昵称, 用户名, 邮箱, 用户组, 配额排列, 配额显示在账户信息卡中; 昵称标签, 输入框和保存按钮保持同行; 昵称与密码输入限宽.
- 仪表盘账户信息按姓名, 邮箱, 用户组, 上传并发排列, 不显示默认策略; 上传并发取可用策略接口返回的用户组并发上限.
- 个人设置的两步验证状态徽标与卡片标题同行, 启用状态使用成功色, 未启用使用描边徽标.
- 左侧导航使用 Kumo `Sidebar.Provider` / `Sidebar`; 展开宽度 240px, 收起栏宽 57px; 折叠按钮位于 `Sidebar.Footer` 左下角, 移动端入口位于顶栏; 收起时支持鼠标悬停临时展开, 悬停展开层位于顶栏之上, 品牌区只显示 `logo.svg`, 不显示文字与搜索框; 折叠与悬停展开时 logo, 导航图标与底部按钮图标位置保持不变; 侧栏固定铺满视口, 仅右侧主内容区域独立纵向滚动, 页面整体不随内容滚动; 顶栏与侧栏头部的下边框共线.
- 站点图标统一使用 `web/public/logo.svg`, 无损栅格为 `logo.png`, 质量 95 的 WebP 为 `logo.webp`; `web/index.html` 通过 `/logo.svg` 声明 favicon, 桌面客户端应用图标复用同一源文件.
- 前端验证顺序: `npm run typecheck` -> `npm run lint` -> `npm run format:check` -> `npm run build`.

## Windows 客户端

- 目录 `desktop/`, 仅支持 Windows; Go 1.27.4+ 与 MyGo v0.10.0 原生界面, 不使用 WebView/Tauri/网页前端.
- 只使用用户提供的服务地址与 API Key 调用 OpenAPI (`/api/v1`), 请求头 `X-API-Key`; 不复用网页会话. 存储策略通过 `GET /api/v1/policies` 读取并以下拉框选择, 不再手填策略 ID.
- 托盘与全局快捷键使用 MyGo `NewTray` 与 `GlobalShortcut`; 关闭窗口使用 MyGo 隐藏模式, 进程继续运行.
- 自动监听使用系统剪贴板变更通知, 禁止定时轮询解码剪贴板位图; 成功后把直链写回剪贴板并弹出系统通知 (只带 128px 缩略图, 点击打开直链); 超过 1 MiB 的图片上传结束后回收堆并归还工作集; 全局快捷键手动上传前必须本地校验是否为有效图片.
- 托盘左键打开窗口, 右键菜单提供自动上传开关, 上传配置与存储策略 (单配置时策略为一级, 多配置时配置为一级, 策略为二级), 立即上传与退出; 关闭窗口只隐藏.
- 快捷键通过点击按钮后直接按键录制, 不提供文本输入; 录制期间临时释放原全局快捷键, Esc 取消并恢复; 组合必须包含 Ctrl / Alt / Super 或使用 F1-F12.
- 开机自启使用登录启动项, 不使用 Windows SCM 服务: 服务运行在独立会话, 无法访问用户剪贴板与托盘.
- 配置文件位于 `%APPDATA%\com.yeqing.picsky.clipboard\settings.json`; API Key 仅保存在本机.
- 变更客户端后至少执行 `cd desktop && gofmt -w *.go && go vet ./... && go test ./...`; 发布安装包使用 `go tool mygo build -platform windows/amd64`.
- 客户端仅支持 Windows; 不支持在 Linux 直接运行. Linux/WSL 可交叉构建 Windows 版本, 不依赖 cgo; 生成安装包需要 NSIS.

## 构建与运行

后端 (Go 1.27.3):

```sh
go run ./cmd/picsky                  # 开发启动 (需 PICSKY_SECRET_KEY)
go build -o picsky ./cmd/picsky      # 构建二进制 (不内嵌前端时 WebUI 不可用)
go test ./...                        # 全部测试
go vet ./...
```

前端 (Node 24, 独立工程目录 web/):

```sh
cd web && npm install
cd web && npm run dev                # dev server, 代理 /api 到 127.0.0.1:5214
cd web && npm run build              # 产物输出 web/build/
cd web && npm run typecheck          # tsc --noEmit
cd web && npm run lint               # ESLint
cd web && npm run format:check       # Prettier 检查 (src/components/ui/ 已排除)
```

内嵌前端产物的完整构建 (前端 -> internal/web/build -> 二进制):

```sh
./scripts/build.sh                   # 等价于 npm build + 拷贝 + go build
PICSKY_VERSION=0.1.0 ./scripts/build.sh picsky
```

容器:

```sh
cp .env.example .env                 # 至少填写 PICSKY_SECRET_KEY (openssl rand -base64 32); 生产部署前请更换默认 PostgreSQL 密码
mkdir -p data postgres_data          # 应用数据目录需 uid 1000; PostgreSQL 数据目录按镜像中 postgres 用户 UID 设置
docker compose up -d                 # 生产: 使用 ghcr.io/yeqingky/picsky:latest + 编排内 PostgreSQL
docker compose -f docker-compose-dev.yml up -d --build   # 开发: 本地构建
```

Windows 客户端 (Go 1.27.4+, MyGo v0.10.0; 安装包需要 NSIS):

```sh
cd desktop
go tool mygo build -platform windows/amd64
```

Linux/WSL 交叉构建使用同一命令, 不需要 cgo; 产物位于 `build/windows-amd64/`.

生产编排使用 `ghcr.io/yeqingky/picsky:latest` 与 `postgres:18-alpine`, 宿主端口绑定 `127.0.0.1:5214:5214`, PostgreSQL 数据目录为 `./postgres_data`; 开发编排使用本地应用镜像与 `postgres:18-alpine`, 端口为 `5214:5214`, PostgreSQL 发布 `5432:5432`, PostgreSQL 数据目录为 `./data/postgres`. 两者将应用数据挂载到 `./data`; `.env.example` 中 PostgreSQL 默认密码为 `picsky`, 实际部署前必须更换. 默认使用 PostgreSQL, 设置 `PICSKY_DB_DRIVER=sqlite` 与 `PICSKY_DB_DSN=/data/picsky.db` 可切回单文件 SQLite.

运行要求: `PICSKY_SECRET_KEY` 必填 (32 字节 base64); 其余环境变量见 `.env.example`.
