<p align="center">
  <img src="web/public/logo.png" width="80" height="80" alt="">
</p>

<h1 align="center">PicSky</h1>

<p align="center">
  基于Go的图床系统和图床客户端. <br>
</p>

<p align="center">
  <a href="https://pic.yeqing.net/">Demo</a>
</p>

<div align="center">

[![Stars](https://img.shields.io/github/stars/Yeqingky/Picsky?style=flat)](https://github.com/Yeqingky/Picsky)
[![Forks](https://img.shields.io/github/forks/Yeqingky/Picsky?style=flat)](https://github.com/Yeqingky/Picsky)
[![Release](https://img.shields.io/github/v/release/Yeqingky/Picsky?style=flat&sort=semver)](https://github.com/Yeqingky/Picsky/pkgs/container/picsky)
[![License](https://img.shields.io/github/license/Yeqingky/Picsky?style=flat)](https://mit-license.org/)

</div>

PicSky 是一个运行在服务器上的图床系统, 同时也是一个图床客户端. PicSky 未实现本地存储策略, 未来也不会实现.

支持两种分发方式:
- 本地 (标准的图床服务端/系统 由PicSky负责分发 将图床存储在后端驱动中)
- 远程 (标准的图床客户端 类PicList/PicGo 将图床上传到第三方图床或文件夹 由其他服务负责分发)

## 支持的存储策略

| 存储策略 | 分发方式 | 备注 |
| --- | --- | --- |
| WebDAV | 本地 / 远程 |  |
| S3 兼容 | 本地 / 远程 |  |
| FTP | 远程 |  |
| Cloudreve | 远程 | 支持账号密码或 Refresh Token 登录 |
| 初春图床 | 远程 | API Token 鉴权; 支持远端缩略图 |
| Nodeimage | 远程 | API Key 鉴权; 删除同步; 单文件上限约 50 MiB |
| 异次元店铺系统 | 远程 | Cookie 或账号密码登录; 仅 PNG / JPEG / WebP, 单文件上限 10 MiB |
| 彩虹外链网盘 | 远程 | 基于公开上传接口 |
| LittlePan | 远程 | 基于公开上传接口 |
| Telegraph | 远程 | 基于公开上传接口 |
| 秘塔 | 远程 | 随时失效; 服务端转 WebP; 单文件上限约 200 MiB |
| Sobot | 远程 | 随时失效; 单文件上限 50 MiB |
| 思琳中国 | 远程 | 随时失效; 仅 PNG / JPEG / GIF; 单文件上限约 20 MiB |

## Docker-Compose

```sh
cp .env.example .env                 # 必须填写 PICSKY_SECRET_KEY
mkdir -p data postgres_data
chown 1000:1000 ./data && chown 70:70 ./postgres_data && chmod 750 ./data ./postgres_data
docker compose up -d
```

访问 http://localhost:5214 . 部署在服务器上时, 建议使用 Nginx/Caddy 等反向代理; 不要直接将PicSky Http暴露的公网上.

## 本地开发

```sh
./scripts/build.sh                   # 前端 + 后端完整构建 (可选)
go run ./cmd/picsky                  # 后端, 默认监听 127.0.0.1:5214
cd web && npm run dev                # 前端 dev server, 代理 /api 到后端
```

## 主要能力

- 多用户与用户组: 权限位, 配额, 组内可用存储策略白名单.
- 多存储策略: 每个策略一个存储驱动, 一种分发模式 (`local` / `remote`), 一个存储路径模板与多个分发域名.
- 路径模板: 存储路径由内容决定, 例如 `{md5:2}/{md5}.{ext}`; 同一内容复用同一个对象键.
- 本地分发: WebDAV, FTP 与 S3 兼容驱动可经 Picsky 的固定 `/i` 路由分发; 分发路径模板默认 `/{policy_id}/{storage_path}`, 默认分发域名为站点地址加分发路径, 自定义域名直接拼接分发路径.
- 分发域名别名: 每个策略可配置多个 "别名 + URL", 例如 `融合CDN -> https://cdn.yppp.net/image/`.
- 完整元数据: md5, sha256, sha512, 大小, 真实格式, 扩展名, 宽高, 原始文件名.
- 冲突检查与去重: 服务端对完整上传内容计算哈希, 同哈希复用已有对象与 URL, 不重复上传; 复用记录不占配额, 记录仍按用户隔离; 本地策略共用一套去重与存储路径集合.
- WebUI: 上传, 图库, API 密钥, 管理后台; 全站骨架屏扫光加载态; 图库瀑布流支持滚动加载更多.
- OpenAPI: `/api/v1` 提供存储驱动, 可用存储策略与上传, 使用 `X-API-Key` 请求头认证; 密钥权限仅 "读取存储策略" 与可选 "上传".
- 注册与安全: 首个注册账号进入管理员组 (邮箱验证开启时在验证后生效); 可选邮箱验证, 开启时未验证账号使用只读组且验证邮件异步发送; 账号状态为正常, 未验证或封禁; 可选接入 Cap / Cloudflare Turnstile 人机验证 (默认关闭).
- 维护: 策略首次接入自动扫描已有文件 (非图片文件也记录路径), 维护任务队列支持手动执行与失败重试.

## TODO

- [ ] 支持 [ZFile](https://api.zfile.vip/) SFTP [LSKY-Pro](https://github.com/lsky-org/lsky-pro) [简单图床](https://github.com/icret/EasyImages2.0) [CloudFlare ImgBed](https://cfbed.sanyue.de/api/) [Telegram Bot](https://cfbed.sanyue.de/deployment/configuration.html)
- [-] 新增实验性功能; 将API密钥和OIDC移动至实验性功能
- [ ] 新增苹果实况照片(Live)

## 许可

见 [LICENSE](LICENSE).
