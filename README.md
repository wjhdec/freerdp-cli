# FreeRDP CLI

跨平台 RDP 连接管理器。Go + [MyGo](https://github.com/egoist/mygo) 原生 UI 做管理与配置中心，FreeRDP 做会话引擎。

支持平台：**Linux / macOS / Windows** 三个桌面平台（不包含 iOS / Android）。

- 分组即环境：全局 → 分组（可嵌套）→ 连接，逐字段继承，可随时覆盖或恢复继承
- 代理：SOCKS5 / HTTP CONNECT，在「设置 → 代理」tab 中管理，配置在分组上，组内连接自动继承
- 凭据：系统钥匙串优先；不可用时用主密码加密的本地密码库
- 会话：拉起原生 FreeRDP 窗口，进程状态、退出原因、重连和会话历史都有记录，可查看会话 stdout/stderr 日志并清理已结束会话
- 快捷方式：给连接生成桌面或启动菜单快捷方式，双击直接连接；只保存连接 ID，不保存密码
- 外观：跟随系统 / 浅色 / 深色，自绘控件统一从主题取色；可自定义界面字体、字号与整体缩放（含所有文字与控件）
- 导入导出：`.rdp` 文件、JSON 备份（导出不含密码）

## 架构

整个应用是**一个纯 Go 二进制**，没有 HTML、JavaScript、Bun、Vite，也不启动 WebView。
窗口界面由 MyGo 的 `ui` 包在 GPU 上绘制（Linux 用 OpenGL，macOS 用 Metal，Windows 用 Direct3D 11）。

```
main.go                  MyGo 生命周期 / 单实例 / 窗口
├── internal/desktop     原生 UI：状态 + View 函数 + 对话框
├── internal/api         业务入口，不依赖 UI 框架；通过 Observe 上报事件
├── internal/config      分层配置解析 + 来源追踪（纯函数，单测覆盖）
├── internal/store       SQLite（modernc，无 CGO）+ 手写迁移
├── internal/secret      钥匙串 + 主密码密码库（AES-GCM + scrypt）
├── internal/rdp         客户端探测 / 参数构建 / 进程监督 / 退出诊断
├── internal/proxy       SOCKS5、HTTP CONNECT、本地转发兜底
├── internal/shortcut    桌面 / 启动菜单快捷方式（只存连接 ID）
├── internal/cliargs     --connect 启动参数解析
└── internal/platform    数据目录、平台信息
```

`desktop.App` 保存界面状态，`View(*ui.Context)` 每帧根据状态构建界面。
后台结果通过 `window.Update` 回到 UI 线程；会话事件由 `api.Observe` 转成 `win.Update`。
业务层不 import `mygo`，因此命令行测试、单元测试和将来的其他界面都可以复用。

RDP 画面由 FreeRDP 在独立原生窗口中渲染。MyGo 窗口负责管理，不内嵌会话画面
（内嵌需要三套平台窗口代码，且 Wayland 下不可行）。

## 依赖

| 平台 | 安装 FreeRDP |
|---|---|
| Debian/Ubuntu | `sudo apt install freerdp3-x11` |
| Fedora | `sudo dnf install freerdp` |
| Arch | `sudo pacman -S freerdp` |
| macOS | `brew install freerdp`（二进制 `sdl-freerdp`） |
| Windows | 见下方「Windows 安装 wfreerdp」；退化为 `mstsc` 时不支持代理 |

开发环境：Go 1.27.3+、GTK 4.14+ 运行库
（Debian/Ubuntu：`sudo apt install libgtk-4-1`）。
原生 UI 不需要 WebKitGTK，也不需要 GTK/WebKit 开发包。

应用启动时会按顺序探测 `xfreerdp3`、`sdl-freerdp3`、`wlfreerdp3`、
`xfreerdp`、`sdl-freerdp`、`wlfreerdp`、`wfreerdp`，并执行
`--version` 确认输出里带 FreeRDP；找不到时还会扫描 `PATH` 里的
FreeRDP 客户端。也可以在「设置 → 客户端路径」手动指定任意路径。

### Linux 剪贴板（Wayland）

Wayland 会话下，SDL 客户端（`sdl-freerdp3` / `sdl-freerdp`）**低于 3.33.1**
的剪贴板有已知缺陷：它会在 cliprdr 通道线程里读 SDL 剪贴板，与合成器的
selection 竞争，表现为本地复制→远程粘贴空白/旧内容，或远程复制后剪贴板被
反复刷新。Debian 13 主仓库的 3.15.0 就属于这一类。

- 首选：升级到 backports 的 3.33.1+（`sudo apt install -t trixie-backports freerdp-x11 freerdp-sdl`），
  新二进制名为 `/usr/bin/xfreerdp`、`/usr/bin/sdl-freerdp`。
- 剪贴板最稳的是 X11 客户端（走 XWayland）：客户端路径填 `/usr/bin/xfreerdp`。
- 3.15 还存在 CVE-2026-109248（粘贴服务器复制的文件可能崩溃）；
  暂时可用 ExtraArgs `/clipboard:files-to:off` 关闭文件剪贴板。

### Windows 输入法

FreeRDP 的 SDL 客户端（`sdl-freerdp`）不实现 RDP 的输入法同步通道：按键在
本地 IME 处理之后才到达客户端，本地中文输入法会吞掉按键，表现为连接后只能
输入中文、切不到英文。设置项「连接时切换到英文输入法」（默认开启）会在启动
会话前把本地键盘布局切到英文，会话结束后恢复；连接期间输入法由远程系统管理。
仅 Windows 生效。

### Windows 安装 wfreerdp

官方仓库只发布源码包，Windows 二进制推荐用 MSYS2 的 UCRT64 仓库（当前 3.32.x）：

```powershell
# 1. 安装 MSYS2：https://www.msys2.org/
# 2. 在 MSYS2 UCRT64 终端里执行
pacman -Syu
pacman -S mingw-w64-ucrt-x86_64-freerdp
```

装完后二进制在：

```
C:\msys64\ucrt64\bin\wfreerdp.exe
C:\msys64\ucrt64\bin\sdl-freerdp.exe
```

两种接法任选其一：

- 把 `C:\msys64\ucrt64\bin` 加入 `PATH`，应用可自动探测；
- 或在「设置 → 客户端路径」里直接填 `C:\msys64\ucrt64\bin\wfreerdp.exe`。

验证：`C:\msys64\ucrt64\bin\wfreerdp.exe /version`。

> 注意：`mingw64` 仓库已不再提供该包，只有 `ucrt64` / `clang64`；
> Chocolatey 上的 `freerdp` 包已标记为 deprecated（停留在 3.3.0），不建议使用；
> winget / Scoop 目前都没有 FreeRDP 包。

## 开发

```bash
make deps                  # go mod download
make dev                   # mygo dev：Go 改动自动重编译并重启
make build                 # 构建并打包当前平台，产物在 build/
make build-windows         # 交叉编译 Windows amd64 → build/windows-amd64/
make build-linux           # 交叉编译 Linux amd64
make build-darwin          # 交叉编译 macOS universal .app（跳过 dmg）
make build-all             # 一次构建 Linux + Windows + macOS
make test                  # Go 单测（含 UI 无窗口测试）
make lint                  # golangci-lint
make doctor                # 检查 Go / GTK 4 / FreeRDP / makensis
make clean                 # 清理 build/、.mygo/
make help                  # 查看全部目标
```

等价的手工命令（不使用 make 时）：

```bash
go mod download
go tool mygo dev
go tool mygo build
go test ./...
golangci-lint run ./...
```

`mygo` CLI 作为 Go tool 固定在 `go.mod` 里，不需要 npm、Bun 或全局安装：

```go
tool github.com/egoist/mygo/cmd/mygo
```

### Git 版本与自动构建

推送任意 Git 标签到 GitHub 后，Actions 会分别构建 Windows amd64、Linux amd64
和 macOS Universal（Intel 与 Apple Silicon）。三平台全部成功后，工作流会创建
Release 并生成更新说明，将三个压缩包和 `SHA256SUMS` 上传到 Assets，同时保留
Actions Artifacts。macOS 产物为 .app，不含 DMG。

已有标签可在 Actions → Build desktop apps → Run workflow 中选择 `main`，
输入标签名（如 `v1.0.0`）重新构建。已有 Release 会保留原说明，同名附件不会
被覆盖，若有冲突，上传步骤会报错。发布任务需要 `contents: write` 权限。

例如，确认当前提交包含工作流后，可执行以下命令发布构建标签。

```bash
git tag v1.2.3
git push origin v1.2.3
```

本地 `make build` 和 CI 都会使用当前提交的版本标签（如 `v1.2.3` 或
`1.2.3-rc.1`），打包时去掉前缀 v。没有匹配的标签时使用 `mygo.json`
中的版本。窗口标题和 `--version` 会显示版本及 Git 短提交号，缺少提交时显示 dev。

应用配置在 `mygo.json`（名称、版本、包标识、Linux 桌面项）。图标是
`resources/icon.png`（1024×1024 PNG），`mygo build` 会生成各平台所需的尺寸。

### 界面测试

原生 UI 可以在没有窗口的情况下测试：`ui.NewTester` 渲染 View、按文字点击、
输入并断言界面内容。见 `internal/desktop/app_test.go`，覆盖首页、连接编辑器、
继承值展示、代理、设置和会话面板。

```bash
go test ./internal/desktop/...
```

## 数据位置

| 内容 | 路径 |
|---|---|
| 数据库 | `~/.config/freerdp-cli/freerdp.db` |
| 密码库 | `~/.config/freerdp-cli/vault.json` |
| 日志 | `~/.config/freerdp-cli/logs/freerdp-cli.log` |

Windows 为 `%APPDATA%\freerdp-cli`，macOS 为 `~/Library/Application Support/freerdp-cli`。
开发/测试可用 `FREERDP_CLI_HOME` 覆盖。

## 连接快捷方式

在左侧连接右键菜单或连接详情页点「快捷方式」，选择桌面或启动菜单即可生成。

- 双击快捷方式会启动 `freerdp-cli --connect <连接 ID>`；已有窗口时通过单实例锁转发参数，选中连接并自动连接
- 快捷方式只保存连接 ID，不保存密码；没有保存密码时仍会弹出密码框
- 也可以手动运行：`freerdp-cli --connect conn_<...>`

平台差异：

| 平台 | 生成物 | 说明 |
|---|---|---|
| Linux | `.desktop` | 桌面图标需要可执行权限；GNOME 若提示，右键选择「允许启动」 |
| Windows | `.lnk` | 通过 PowerShell 的 `WScript.Shell` 创建，不弹出控制台 |
| macOS | 小 `.app` 包装 | 复用主程序图标，启动时转到主 App 并传入参数 |

限制：

- 快捷方式绑定连接 ID：删除连接后失效；重新导入的连接只有在 ID 未冲突时才会复用
- 移动安装目录后需要重新创建快捷方式

## 日志

- **会话日志**：会话面板每行点「日志」，查看该次 FreeRDP 的 stdout/stderr；
  运行中的会话每秒刷新，结束后读取保存下来的输出。
- **应用日志**：设置 → 数据目录 → 「查看应用日志」，或直接打开
  `~/.config/freerdp-cli/logs/freerdp-cli.log`。
- 会话日志中的连接密码、代理密码和 `/p:`、`/proxy:` 参数都会脱敏。

## 安全约定

- 密码不进命令行：优先 `/args-from:stdin`，其次 0600 临时文件，最后才 `/p:` 并警告
- 日志与会话参数预览都会脱敏 `/p:` 和 `/proxy:` 中的密码
- 导出备份默认不含任何密文
- 主密码只用于包裹随机 DEK；DEK 仅驻留内存，锁定即清零
- 删除分组/连接/代理前弹出确认框，默认按钮是「取消」

## 打包与交叉编译

`mygo build` 一次产出目标平台的安装物，写入 `build/<os>-<arch>/`：

| 平台 | 产物 |
|---|---|
| Linux | 可执行文件 + desktop 文件 + 图标 + `.deb` + `install.sh` + PKGBUILD |
| Windows | `.exe` + NSIS 安装包（有 `makensis` 时） |
| macOS | `.app` + `.dmg`（dmg 需要 macOS） |

MyGo 不需要 cgo，所以可以在 Linux 上直接交叉编译：

```bash
make build-windows         # build/windows-amd64/FreeRDP CLI.exe
make build-windows-arm64   # Windows arm64
make build-linux           # Linux amd64
make build-linux-arm64     # Linux arm64
make build-darwin          # macOS universal .app（-skip-dmg）
make build-all             # Linux + Windows + macOS
```

等价的 mygo 命令：

```bash
go tool mygo build -platform windows/amd64
go tool mygo build -platform windows/arm64
go tool mygo build -platform darwin/universal -skip-dmg
go tool mygo build -platform linux/amd64,windows/amd64,darwin/universal -skip-dmg
```

说明：

- Windows 的 `.exe` 在 Linux/macOS 上可直接交叉编译；NSIS 安装包需要本机有
  `makensis`，没有时 mygo 会提示并只产出 `.exe`。
- macOS 的 `.app` 可交叉编译；`.dmg` 依赖 macOS 的 `hdiutil`，在 Linux 上请用
  `-skip-dmg` 或 `make build-darwin`。
- 交叉产出的 `.exe` / `.app` 未签名；发布前需要各自的签名流程。
