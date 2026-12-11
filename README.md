# Picsky

运行在服务器上的图片上传中间层与管理系统, 通过 WebUI 和 REST API 对用户提供服务.
图片写入外部存储后端; 远程分发模式使用对象存储或 CDN 直链, 本地分发模式由 Picsky 从驱动读取内容并通过 `/i` 路由对外分发.
Picsky 负责认证, 路径生成, 冲突检查, 元数据记录与 URL 返回.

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

## 架构概览

```mermaid
flowchart LR
    C[用户 / App / Web] -->|上传请求| M[Picsky 图片中间层]
    M -->|生成路径, 检查冲突| M
    M -->|记录元数据| D[(数据库)]
    M -->|上传文件| S[外部存储]
    M -->|返回公开 URL| C
    S --> CDN[CDN 分发域名]
    C -.->|远程分发: 读取图片, 不经过 Picsky| CDN
    C -->|本地分发: 请求分发路径| M
    M -->|驱动读取对象| S
```

## 主要能力

- 多用户与用户组: 权限位, 配额, 组内可用存储策略白名单.
- 多存储策略: 每个策略一个存储驱动, 一种分发模式 (`local` / `remote`), 一个魔法路径模板与多个分发域名.
- 魔法路径: 只由内容决定的路径模板, 例如 `{md5:2}/{md5}.{ext}`; 同一内容复用同一个对象键与 URL.
- 本地分发: WebDAV 驱动可经 Picsky 的 `/i` 路由分发, 分发路径可在站点设置中自定义; 默认分发域名为站点地址加分发路径, 也可配置自定义域名直接拼接记录路径.
- 分发域名别名: 每个策略可配置多个 "别名 + URL", 例如 `融合CDN -> https://cdn.yppp.net/image/`.
- 完整元数据: md5, sha256, sha512, 大小, 真实格式, 扩展名, 宽高, 原始文件名.
- 冲突检查与去重: 服务端对完整上传内容计算哈希, 同哈希复用已有对象与 URL, 不重复上传; 复用记录不占配额, 记录仍按用户隔离; 本地策略共用一套去重与魔法路径集合.
- WebUI: 上传, 图库, API 密钥, 管理后台; 全站骨架屏扫光加载态; 图库瀑布流支持滚动加载更多.
- OpenAPI: `/api/v1` 提供存储驱动, 可用存储策略与上传, 使用 `X-API-Key` 请求头认证; 密钥权限仅 "读取存储策略" 与可选 "上传".
- 注册与安全: 首个注册账号进入管理员组 (邮箱验证开启时在验证后生效); 可选邮箱验证, 开启时未验证账号使用只读组且验证邮件异步发送; 账号状态为正常, 未验证或封禁; 可选接入 Cap / Cloudflare Turnstile 人机验证 (默认关闭).
- 维护: 策略首次接入自动扫描已有文件 (非图片文件也记录路径), 维护任务队列支持手动执行与失败重试.

## 许可

见 [LICENSE](LICENSE).
