# Picsky (Windows 客户端)

Windows 原生桌面客户端: 监听剪贴板图片并上传到 Picsky OpenAPI, 成功后把直链写回剪贴板.

使用 Go 1.27.4+ 与 MyGo v0.10.0 原生 UI; 不使用 WebView, Tauri 或浏览器前端.

## 功能

- 自动监听: 开启后检查剪贴板图片; 发现新图片立即上传, 成功后把返回 URL 写回剪贴板, 并弹出带缩略图的上传成功通知; 点击通知打开直链.
- 快捷键上传: 默认 `F8`; 点击快捷键按钮后直接按下组合键录制, 不需要手动输入. 按下后先读取并校验剪贴板是否为有效图片, 再上传.
- 托盘常驻: 左键点击托盘图标打开窗口; 右键菜单提供自动上传开关, 切换配置, 立即上传, 打开窗口与退出.
- 配置:
  - 多个上传配置 (服务地址 + API Key + 存储策略), 存储策略从服务端返回的可用策略中选择.
  - 自动上传开关.
  - 全局快捷键.
  - 登录 Windows 后自动启动 (可选).
- 上传直链来自 Picsky OpenAPI: `POST /api/v1/upload`, 请求头 `X-API-Key`.

## 鉴权与接口

- 服务地址填 Picsky 站点根地址, 例如 `https://picsky.example.com`; 客户端自动拼接 `/api/v1`.
- API Key 在网页端 `API 密钥` 页创建, 仅创建时显示一次.
- 客户端只调用:
  - `GET /api/v1/policies` 读取当前配置可用的存储策略, 用于下拉选择.
  - `POST /api/v1/upload` 上传 PNG, 可选 `policy_id`.
- 存储策略选择 "默认策略" 时不发送 `policy_id`, 由服务端按用户默认策略或组内第一个可用策略决定.
- 托盘菜单在只有单个配置时直接列出存储策略; 存在多个配置时先选配置, 再选该配置的存储策略.

## 开发

要求:

- Go 1.27.4+
- MyGo CLI 作为 Go 工具固定在 `go.mod` 中; 使用 `go tool mygo` 调用
- 仅在 Windows 上运行; 在 Linux/WSL 可交叉构建 Windows 版本
- 生成 Windows 安装包需要 NSIS

开发运行:

```sh
cd desktop
go tool mygo dev
```

编译检查与测试:

```sh
cd desktop
gofmt -w *.go
go vet ./...
go test ./...
```

构建 Windows 版本与安装包:

```sh
cd desktop
go tool mygo build -platform windows/amd64
```

产物:

- `build/windows-amd64/Picsky.exe`
- `build/windows-amd64/picsky-setup-0.1.0-amd64.exe`

Linux/WSL 交叉构建同样使用上述命令, 不需要 cgo; 由 Go 直接生成 Windows 可执行文件, 由 NSIS 生成安装包. 运行 `go tool mygo build` 前确保 `makensis` 在 `PATH` 中.

安装包按当前用户安装到 `%LOCALAPPDATA%\Programs\Picsky`.

## 配置与行为

- 配置文件: `%APPDATA%\com.yeqing.picsky.clipboard\settings.json`; API Key 以明文保存在本机用户目录.
- 设置环境变量 `PICSKY_CLIENT_CONFIG` 可指向其他配置文件, 便于开发与测试隔离.
- 首次运行显示窗口; 之后启动隐藏到托盘.
- 关闭窗口隐藏到托盘, 进程继续运行; 退出使用托盘菜单 "退出".
- 上传成功时弹出 Windows 通知, 含缩略图与直链; 同时把直链写入剪贴板.
- 自动上传开启时, 使用系统剪贴板变更通知触发检查, 仅当内容哈希变化才上传, 避免重复上传同一内容.
- 通知只携带 128px 缩略图; 超过 1 MiB 的图片上传结束后回收堆并归还工作集, 常驻内存不随上传次数增长.
- 成功后将 URL 写入剪贴板, 后续剪贴板不再包含图片, 不会触发循环上传.
- 上传快捷键与托盘 "立即上传剪贴板" 使用同一套本地图片校验.
- 快捷键录制期间会临时释放原全局快捷键; 按 Esc 取消并恢复原组合.
- 快捷键被其他程序占用时不会保存, 设置页单独显示错误; 换一个组合即可.
- 录制的组合必须包含 Ctrl, Alt 或 Super, 或使用 F1-F12, 避免拦截普通输入.

## 开机自启说明

Windows 服务运行在独立会话中, 无法访问登录用户的剪贴板, 也不能显示托盘与窗口, 因此不使用 SCM 服务. 这里的 "自启动" 指登录 Windows 后自动启动托盘客户端, 使用 `mygo.App.SetOpenAtLogin` 注册当前用户启动项, 可在设置中开关, 卸载时由安装器删除.

## 目录

```text
desktop/
|-- main.go        入口, 单实例, 窗口/托盘/快捷键/上传调度
|-- ui.go          MyGo 原生界面
|-- config.go      配置读写
|-- uploader.go    OpenAPI 请求
|-- hash.go        剪贴板图片哈希
|-- mygo.json      MyGo 应用配置
`-- resources/     应用图标与托盘图标
```
