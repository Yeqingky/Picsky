# Picsky (Windows 客户端)

Windows 原生桌面客户端: 监听剪贴板图片并上传到 Picsky OpenAPI, 成功后把直链写回剪贴板.

仅支持 Windows, 使用 Rust + Iced 原生界面; 不使用 WebView/Tauri/网页前端.

## 功能

- 自动监听: 开启后检查剪贴板图片; 发现新图片立即上传, 成功后把返回 URL 写回剪贴板.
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
- Rust 1.90+ (MSVC toolchain)
- Visual Studio 2022 Build Tools, 勾选 "使用 C++ 的桌面开发" 与 Windows SDK
- NSIS (仅生成安装包时需要)
- Linux 交叉构建需要 mingw-w64 (`x86_64-w64-mingw32-gcc`) 与 NSIS

Windows 上开发与打包 (PowerShell / CMD):

```powershell
cd desktop
cargo run --release
cargo build --release
makensis installer.nsi
```

WSL/Linux 交叉构建 Windows 版本:

```sh
cd desktop
cargo build --release --target x86_64-pc-windows-gnu
makensis -DEXE_PATH=target/x86_64-pc-windows-gnu/release/Picsky.exe -DICON_PATH=icons/icon.ico installer.nsi
```

Linux 原生构建 (不带 Windows 目标) 不受支持; 只做编译检查可执行 `cargo check --tests --target x86_64-pc-windows-gnu`.

安装包产物: `desktop/Picsky-0.1.0-x64-setup.exe`; 按当前用户安装到 `%LOCALAPPDATA%\Picsky`.

也可以通过 GitHub Actions 手动触发 `desktop-build` 工作流, 下载 `picsky-windows` 构建产物.

## 配置与行为

- 安装目录: `%LOCALAPPDATA%\Picsky`.
- 配置文件: `%APPDATA%\com.yeqing.picsky.clipboard\settings.json`; API Key 以明文保存在本机用户目录.
- 关闭窗口隐藏到托盘, 进程继续运行; 退出使用托盘菜单 "退出".
- 自动上传开启时, 仅当剪贴板存在可解码的图片且内容哈希变化才上传, 避免重复上传同一内容.
- 成功后将 URL 写入剪贴板, 后续剪贴板不再包含图片, 不会触发循环上传.
- 上传快捷键与托盘 "立即上传剪贴板" 使用同一套本地图片校验.
- 快捷键被其他程序占用时, 其余配置仍会保存, 设置页单独显示错误; 换一个组合即可.

## 开机自启说明

Windows 服务运行在独立会话中, 无法访问登录用户的剪贴板, 也不能显示托盘与窗口, 因此不使用 SCM 服务. 这里的 "自启动" 指登录 Windows 后自动启动托盘客户端, 使用当前用户注册表启动项, 可在设置中开关.

## 目录

```text
desktop/
|-- src/
|   |-- main.rs       入口与单实例
|   |-- app.rs        Iced 原生界面与状态
|   |-- platform.rs   托盘菜单与全局快捷键
|   |-- autostart.rs  登录自启
|   |-- config.rs     配置读写
|   |-- clipboard.rs  剪贴板轮询与上传调度
|   |-- uploader.rs   OpenAPI 请求
|   `-- status.rs     最近状态
|-- icons/            应用与托盘图标
|-- resources.rc      Windows 资源 (图标)
|-- installer.nsi     NSIS 安装包脚本
`-- Cargo.toml
```
