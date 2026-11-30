# Picsky

运行在服务器上的图片上传中间层与管理系统, 通过 WebUI 和 REST API 对用户提供服务.
图片只写入外部存储后端, 由对象存储或 CDN 域名对外分发; Picsky 负责认证, 路径生成, 冲突检查, 元数据记录与 URL 返回.

当前状态: 后端与 WebUI 已实现 (M1-M6 主体能力), 前端工程位于独立目录 `web/`, 构建产物由 `go:embed` 内嵌进单个二进制.

## 快速开始

```sh
cp .env.example .env                 # 至少填写 PICSKY_SECRET_KEY; 生产部署前请更换默认 PostgreSQL 密码
mkdir -p data postgres_data          # picsky 容器以 uid 1000 运行, PostgreSQL 数据目录需单独设置属主
docker compose up -d                 # 使用 ghcr.io/yeqingky/picsky:latest + 编排内 PostgreSQL
# 或本地构建
docker compose -f docker-compose-dev.yml up -d --build
```

数据目录 (挂载在宿主机):

| 宿主目录 | 容器内 | 用途 |
| --- | --- | --- |
| `./data` | `/data` | 上传处理期临时文件 (`/data/tmp`); 非 1000 用户请 `sudo chown 1000:1000 data` |
| `./postgres_data` | `/var/lib/postgresql` | PostgreSQL 数据; 镜像中的 `postgres` 用户默认 uid 70, 启动前按实际镜像确认并设置目录属主 (`sudo chown 70:70 postgres_data && sudo chmod 750 postgres_data`) |

容器编排默认使用 PostgreSQL (`PICSKY_DB_DRIVER=postgres`); 切回单文件 SQLite 时同时设置 `PICSKY_DB_DRIVER=sqlite` 与 `PICSKY_DB_DSN=/data/picsky.db`.

容器生产编排访问 `http://127.0.0.1:5214`; 开发编排与本机运行默认也使用 `http://127.0.0.1:5214`. 首个注册账号自动成为管理员.

本地开发 (不经容器, 默认 SQLite):

```sh
./scripts/build.sh                   # 前端 + 后端完整构建 (可选)
go run ./cmd/picsky                  # 后端, 默认监听 127.0.0.1:5214
cd web && npm run dev                # 前端 dev server, 代理 /api 到后端
```

## 核心约束

1. 不做图片本地存储
   - 不提供本地文件系统存储驱动.
   - 图片内容只写入外部存储后端.
   - 处理期间允许内存或临时文件缓冲, 上传结束后立即删除, 系统中不保留任何持久图片副本.
2. 不做公开访问
   - 中间层不提供公开的图片内容路由, 不承载图片分发, 不生成指向本服务的图片 URL.
   - 没有面向访客的图片内容入口: 不做分享页, 不做匿名读取.
   - 未认证入口只有登录, 注册与运维 `health`; 其余接口一律要求认证.
   - 返回给调用方的 URL 一律是外部存储或 CDN 的 URL.

## 架构概览

```mermaid
flowchart LR
    C[用户 / App / Web] -->|上传请求| M[Picsky 图片中间层]
    M -->|生成路径, 检查冲突| M
    M -->|记录元数据| D[(数据库)]
    M -->|上传文件| S[外部存储]
    M -->|返回公开 URL| C
    S --> CDN[CDN 分发域名]
    C -.->|读取图片, 不经过 Picsky| CDN
```

## 主要能力

- 多用户与用户组: 权限位, 配额, 组内可用存储策略白名单.
- 多存储策略: 每个策略一个存储后端, 一个魔法路径模板, 多个分发域名.
- 魔法路径: 只由内容决定的路径模板, 例如 `{md5:2}/{md5}.{ext}`; 同一内容复用同一个对象键与 URL.
- 分发域名别名: 每个策略可配置多个 "别名 + URL", 例如 `融合CDN -> https://cdn.yppp.net/image/`.
- 完整元数据: md5, sha256, sha512, 大小, 真实格式, 扩展名, 宽高, 原始文件名.
- 冲突检查与去重: 服务端对完整上传内容计算哈希, 同哈希复用已有对象与 URL, 不重复上传; 复用记录不占配额, 记录仍按用户隔离.
- WebUI: 上传, 图库, API 密钥, 管理后台; 全站骨架屏扫光加载态; 图库瀑布流支持滚动加载更多.
- OpenAPI: `/api/v1` 提供存储驱动, 可用存储策略与上传, 使用 `X-API-Key` 请求头认证; 密钥权限仅 "读取存储策略" 与可选 "上传".
- 注册与安全: 首个注册账号进入管理员组 (邮箱验证开启时在验证后生效); 可选邮箱验证, 开启时未验证账号使用只读组且验证邮件异步发送; 账号状态为正常, 未验证或封禁; 可选接入 Cap / Cloudflare Turnstile 人机验证 (默认关闭).
- 维护: 策略首次接入自动扫描已有文件 (非图片文件也记录路径), 维护任务队列支持手动执行与失败重试.

## Windows 客户端

`desktop/` 提供 Picsky Windows 原生托盘客户端 (Go + MyGo 原生 UI): 自动监听剪贴板图片上传并把直链写回剪贴板, 上传成功弹出带缩略图的通知; 支持可配置全局快捷键手动上传, 存储策略下拉切换; 左键托盘打开窗口, 右键菜单管理自动上传, 配置与策略切换以及退出. 使用用户填写的服务地址与 API Key 调用 OpenAPI, 可选登录后自动启动.

详见 [desktop/README.md](desktop/README.md).

## 许可

见 [LICENSE](LICENSE).
