# Picsky (Windows 客户端)

Windows 桌面客户端: 监听剪贴板图片并上传到 Picsky OpenAPI, 成功后把直链写回剪贴板.

仅支持 Windows. 使用 Tauri 2 + Rust, 安装后常驻系统托盘.

## 功能

- 自动监听: 开启后每 300ms 检查剪贴板; 发现新图片立即上传, 成功后把返回的 URL 写回剪贴板.
- 快捷键上传: 默认 `F8`, 可在设置中修改. 按下后先读取并校验剪贴板是否为有效图片, 再上传.
- 托盘常驻: 左键点击托盘图标打开窗口; 右键菜单提供自动上传开关, 切换配置, 立即上传, 打开窗口与退出.
- 配置:
  - 多个上传配置 (服务地址 + API Key + 可选存储策略 ID), 托盘可切换当前配置.
  - 自动上传开关.
  - 全局快捷键.
  - 登录 Windows 后自动启动 (可选).
- 上传直链来自 Picsky OpenAPI: `POST /api/v1/upload`, 请求头 `X-API-Key`.

## 鉴权与接口

- 服务地址填 Picsky 站点根地址, 例如 `https://picsky.example.com`; 客户端自动拼接 `/api/v1`.
- API Key 在网页端 `API 密钥` 页创建, 仅创建时显示一次.
- 客户端只调用:
  - `GET /api/v1/drivers` 读取驱动清单 (设置页展示).
  - `POST /api/v1/upload` 上传 PNG, 可选 `policy_id`.
- 存储策略 ID 留空时由服务端使用默认策略. 切换 "配置" 即切换服务地址 / Key / 策略组合.

## 开发

要求:

- Windows 10/11
- Rust 1.90+
- Node 不需要 (界面为静态 HTML)
- Tauri 2 的 Windows 构建依赖 (WebView2, Microsoft C++ Build Tools)

`cargo tauri build` 必须在 Windows 上运行. WSL/Linux 执行时 Tauri 会尝试构建 Linux 版本并报 `libdbus-sys` / GTK / WebKit 依赖错误; 这不是客户端依赖缺失. 在 WSL/Linux 只能做 Windows 目标编译检查:

```sh
cd desktop/src-tauri
cargo check --tests --target x86_64-pc-windows-gnu
```

Windows 上开发与打包 (PowerShell / CMD):

```powershell
cd desktop\src-tauri
cargo install tauri-cli --version "^2"
cargo tauri dev
cargo tauri build
```

产物位于 `desktop/src-tauri/target/release/bundle/nsis/`; 安装包按当前用户安装到 `%LOCALAPPDATA%\Picsky`.

也可以通过 GitHub Actions 手动触发 `desktop-build` 工作流, 下载 `picsky-clipboard-windows` 构建产物, 无需本地 Windows 构建环境.

## 配置与行为

- 安装目录: `%LOCALAPPDATA%\Picsky`.
- 配置文件: `%APPDATA%\com.yeqing.picsky.clipboard\settings.json`; API Key 以明文保存在本机用户目录.
- 关闭按钮隐藏窗口, 进程继续在托盘运行; 退出使用托盘菜单 "退出".
- 自动上传开启时, 仅当剪贴板存在可解码的图片且内容哈希变化才上传, 避免重复上传同一内容.
- 成功后将 URL 写入剪贴板, 后续剪贴板不再包含图片, 不会触发循环上传.
- 上传快捷键与托盘 "立即上传剪贴板" 使用同一套本地图片校验.

## 开机自启说明

Windows 服务运行在独立会话中, 无法访问登录用户的剪贴板, 也不能显示托盘与窗口, 因此不使用 SCM 服务. 这里的 "自启动" 指登录 Windows 后自动启动托盘客户端, 由 `tauri-plugin-autostart` 管理, 可在设置中开关.

## 目录

```text
desktop/
|-- ui/                 静态设置界面 (HTML/CSS/JS)
`-- src-tauri/
    |-- src/
    |   |-- lib.rs      Tauri 装配, 命令, 快捷键
    |   |-- config.rs   配置读写
    |   |-- clipboard.rs 剪贴板轮询与上传调度
    |   |-- uploader.rs OpenAPI 请求
    |   |-- tray.rs     托盘图标与菜单
    |   `-- status.rs   最近状态
    |-- capabilities/   Tauri 权限
    |-- icons/          应用与托盘图标
    |-- tauri.conf.json
    `-- Cargo.toml
```
