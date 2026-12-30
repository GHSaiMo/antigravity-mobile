# Multigravity (`mgy`) 全平台安装、本地测试与卸载运维指南

> 🌐 [English](installation_and_testing_guide_en.md) | **简体中文** | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

本文档系统介绍 **Multigravity (`mgy`)** 网关（当前稳定版本 **`v1.4.0`**）在 **macOS / Linux / Windows** 下的完整生命周期管理，包括**一键安装与升级、配置与数据目录规范、本地自测方案、后台自启守护、纯净卸载与常见故障排查**。

---

## 目录

1. [一键安装、升级与原理](#1-一键安装升级与原理)
2. [全局配置与数据目录规范](#2-全局配置与数据目录规范)
3. [本地开发与功能自测方案](#3-本地开发与功能自测方案)
4. [完整卸载方案](#4-完整卸载方案)
5. [官方版本发布资产规范](#5-官方版本发布资产规范)
6. [常见问题与故障排查（FAQ）](#6-常见问题与故障排查faq)

---

## 1. 一键安装、升级与原理

### 1.1 推荐安装命令

安装脚本支持 **简体中文 / English / 日本語** 自适应输出（可通过 `MGY_LANG=zh|en|ja` 或 `--lang` 指定），自动识别系统架构与本地代理并智能选择直连或镜像加速：

让电脑或服务器保持在线，打开 Antigravity 桌面应用并登录。无桌面环境时请先启动 CLI 服务，仅打开 `agy` 交互界面还不够。 [Antigravity CLI](agy_cli_guide.md)

#### 🤖 发给电脑 AI 一键安装网关（推荐）

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
请读取 https://multigravity.app/install.md 并在这台电脑上安装和配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 包管理器（可选）

- 可选 · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- 可选 · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · 日常使用优先选正式版。滚动测试版以 Beta 页当次附件为准。iOS 测试优先用 TestFlight，可用构建以所在测试组为准。

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 已安装用户一键自更新

独立安装用 `mgy update` 获取更新的正式版，用 `mgy update --beta` 获取测试版。高版本 Beta 不会自动降级，建议等更新的正式版。手动回退前先备份并核对配置兼容性。Homebrew 用户用 `brew upgrade mgy`，WinGet 用户用 `winget upgrade GHSaiMo.Multigravity`。

回退前备份配置，阅读目标版本说明并核对兼容性。仅独立安装可将 `mgy update <tag>` 中的占位符换成实际标签。Homebrew 安装的程序用 `brew uninstall mgy` 移除，WinGet 安装的程序用 `winget uninstall GHSaiMo.Multigravity` 移除。

#### 💻 本地源码编译安装（需要 Go 1.26.9）

使用匹配的 Go 工具链或启用自动选择。`make test` 覆盖 cmd 和 internal，`go test ./...` 还会运行 web 的 Go 测试。 [go.mod](../go.mod)

在目标标签的干净检出目录中，用 Git 读取版本。未打标签的提交请使用开发构建。以下命令只在当前目录生成文件，不覆盖已安装的网关。

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Development
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 安装脚本底层执行逻辑

安装脚本 [`scripts/install.sh`](../scripts/install.sh) 与 [`scripts/install.ps1`](../scripts/install.ps1) 采用**全平台自适应、零运行时依赖**设计：

```mermaid
flowchart TD
    Start([开始安装]) --> CheckOS{检测操作系统与架构}
    CheckOS -- macOS --> DetectMacArch["识别 Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["识别 Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["识别 Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[探测本地代理端口与网络环境]
    DetectProxy --> Download[下载对应单架构二进制包并校验]
    Download -- 失败或超时 --> FallbackMirror[自动切换镜像 / 通用包兜底]

    Download & FallbackMirror --> Extract["安装至 ~/.local/bin/mgy"]
    Extract --> Security{系统平台安全处理}
    Security -- macOS --> Codesign["移除隔离属性 xattr + Ad-hoc codesign"]
    Security -- Windows --> WinApps["注册用户 PATH 与启动环境"]
    Security -- Linux --> Chmod["chmod +x 赋权"]

    Codesign & WinApps & Chmod --> CheckEnv["初始化 ~/.multigravity/.env"]
    CheckEnv --> Done([安装完成，输出版本与指引])
```

1. **精准架构匹配**：自动区分 macOS `arm64`/`amd64`、Linux `amd64`/`arm64` 与 Windows `amd64`，优先下载对应轻量单架构包。
2. **自适应代理嗅探**：未设置 `HTTP_PROXY` 时，自动检测常见本地代理端口并在直连与加速镜像间自动回退。
3. **免拦截安全处理**：macOS 自动清除 Gatekeeper 隔离属性（`xattr -d com.apple.quarantine`）并执行本地 Ad-hoc 签名；Linux 自动赋权；Windows 自动写入用户 PATH。
4. **即刻全局可用**：自动软链接至常见系统 `$PATH` 目录并持久化 Shell 配置，安装完无需重启终端即可运行 `mgy`。

---

## 2. 全局配置与数据目录规范

全部运行配置、凭证与日志统一收敛在 `~/.multigravity/`（Windows 为 `%USERPROFILE%\.multigravity\`，自动兼容迁移旧版 `~/.antigravity-mobile/`）：

| 路径 | 用途说明 | 权限 |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | 网关主执行程序（内嵌 Web/PWA 静态资产） | `0755` |
| `~/.multigravity/.env` | 全局环境变量配置文件 | `0600` |
| `~/.multigravity/admin_token` | 管理员特权密钥（首次启动自动生成） | `0600` |
| `~/.multigravity/auth_salt` | 配对设备 Token 加盐哈希 Salt | `0600` |
| `~/.multigravity/auth_store.json` | 已授权配对设备清单（设备名、公钥、语言偏好、活跃时间） | `0600` |
| `~/.multigravity/hub_*.json` | 多机聚合 `mgy hub` / `mgy node` 节点与授权配置 | `0600` |
| `~/.multigravity/logs/` | 后台服务轮转日志目录（`service.log`） | `0755` |

### 常用核心环境变量（`~/.multigravity/.env`）

| 变量名 | 默认值 | 说明 |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | 主 HTTP / WebSocket 监听端口 |
| `MULTIGRAVITY_HOST` | `""` | 监听地址（默认全 IPv4 接口；`127.0.0.1` 仅限本机） |
| `MGY_LANG` | 自动检测 | 终端与日志语言（`zh` / `zh-Hant` / `en` / `ja` / `tr`） |
| `CF_TUNNEL_ENABLED` | `1` | 启用远程公网中继通道（`0` 关闭，仅保留局域网/自建直连） |
| `APNS_ENABLED` | `1` | 启用 iOS 原生 APNs 推送与远程灵动岛更新 |
| `MGY_PUSH_REDACT` | `0` | 设为 `1` 强脱敏推送正文（擦除标题、命令与路径） |
| `MGY_PUSH_RICH_COMPLETION` | `0` | 设为 `1` 在任务完成通知中显示会话标题、步数副标题与清洗后的最终回复摘要（与 `MGY_PUSH_REDACT=1` 同时开启时以强脱敏优先） |
| `MGY_PREVENT_SLEEP` | `1` | 任务执行期间动态防休眠守卫（允许熄屏，空闲 2 分钟自动释放） |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | 设为 `1` 开启 IPv4/IPv6 双栈监听（详见 [IPv6 直连指南](ipv6_direct_guide.md)） |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | 空 / `58943` | 网关原生 HTTPS 证书链、私钥与独立 TLS 端口 |
| `MGY_CUSTOM_RELAY_*` | 空 | 自建零知识中继节点配置（详见 [BYO-Relay 指南](self_hosted_relay_guide.md)） |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | 日志级别（`debug` / `info` / `warn` / `error`） |

---

## 3. 本地开发与功能自测方案

### 场景一：在线安装与版本验收

以下命令按需单独运行。安装服务前先结束前台进程。首次安装测试请使用临时系统账号或虚拟机。

```bash
mgy version
mgy service status
```

[正式版 · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### 场景二：纯净首次启动（Clean Slate Test）

任选一种方式安装网关，前台运行 `mgy` 并保持窗口开启。已有服务在运行时直接配对，避免重复启动。 默认中继无需手动配置 cloudflared，安装脚本可能下载它作为备用。

用 App 扫码，或在浏览器打开网关显示的地址。首次前台启动且没有已配对设备时会显示二维码。二维码过期、未显示或网关已作为服务运行时，在主机执行 `mgy service status` 检查状态，再执行 `mgy pair`。

连上预期的主机后，试着打开一条会话。列表为空时先检查工作区、登录账号和连接状态。配对码默认 5 分钟内一次有效，二维码和链接只给自己的设备使用。

日常配对无需在手机输入 Google 密码。经中继传输的会话在设备与自己的网关之间端到端加密。 用自己的网关配对即可。可选的账号切换会按需读取本机 OAuth 凭据，可能联系 Google 刷新凭据并重启 Antigravity。模型请求可能由所选服务商处理。 [Privacy](../PRIVACY.md) · [Security](../SECURITY.md)

### 场景三：外网 5G 与 PC 桌面工作台连通性验证
1. **手机端验证**：关闭手机 Wi-Fi 切至 5G/4G 流量，打开 Multigravity App 扫描终端二维码，确认在「设置 → 网络连接」中远程 E2EE 中继状态为绿色在线；
2. **PC 浏览器验证**：直接访问终端展示的 `https://<8位ID>.multigravity.app`，输入 6 位配对码即可进入完整 E2EE **PC 桌面工作台（非 PWA）**；访问 `/?view=pwa` 可预览手机 PWA 视图；
3. **明文防降级验证**：执行 `curl -i https://<8位ID>.multigravity.app/api/v1/version` 或目标中继节点接口，确认强制 E2EE 路径拒绝明文访问（`HTTP 426`）。

### 场景四：常用 CLI 与开机后台守护验证

以下命令按需单独运行。安装服务前先结束前台进程。首次安装测试请使用临时系统账号或虚拟机。

- `mgy pair` · 随时生成新的 5 分钟有效配对二维码与 6 位码（-hub 签发 Hub 码）
- `mgy list` · 查看已配对设备
- `mgy cockpit` · 配置 Cockpit 报表服务与低风控刷新策略
- `mgy hub scan` · 扫描局域网可聚合的 mgy 设备
- `mgy service install` · 注册并立即启动后台服务
- `mgy service status` · 查看服务状态与本地端口探活
- `mgy service logs -f` · 实时追踪 ~/.multigravity/logs/service.log
- `mgy service restart` · 升级或修改 .env 后重启后台服务
- `mgy service uninstall` · 停止并卸载后台服务

---

## 4. 完整卸载方案

> **卸载** · 只取消开机服务用 `mgy service uninstall`，前台进程需另行停止。卸载脚本默认删除配置和配对记录，还可能停止其他 cloudflared 隧道。请先下载并审阅脚本。以下示例同时保留配置和 cloudflared。Homebrew 用 `brew uninstall mgy`，WinGet 用 `winget uninstall GHSaiMo.Multigravity`。

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

如需一并删除配置和配对，请先备份并确认其他隧道不受影响，再省略两项保留参数。仅保留引擎时，配置目录内的副本仍可能随目录删除。

回退前备份配置，阅读目标版本说明并核对兼容性。仅独立安装可将 `mgy update <tag>` 中的占位符换成实际标签。Homebrew 安装的程序用 `brew uninstall mgy` 移除，WinGet 安装的程序用 `winget uninstall GHSaiMo.Multigravity` 移除。

### 清理 Shell PATH（可选）
若希望一并移除 Shell 配置文件中的 PATH 声明，编辑 `~/.zshrc` 或 `~/.bashrc`，删除以下两行并重新加载：
```bash
# Multigravity CLI PATH
export PATH="$HOME/.local/bin:$PATH"
```

---

## 5. 官方版本发布资产规范

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

仅当 Beta 页的 Assets 列出 `*-unsigned.ipa` 时才有自签包。自签版无法使用官方 APNs 推送和远程实时活动更新。 [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide.md)

Google Play 版通过商店更新，使用系统相册和标准 FCM 通知。Direct 直装版支持应用内更新、内联相册和 dataSync 前台服务。Beta APK 属于 Direct。两版包名独立，同渠道、签名一致且版本号允许时才能覆盖安装。 从 Direct v1.2.6 及更早版本迁移时，旧签名不兼容，请先备份，再卸载重装一次。

| 资产文件名 | 目标平台 | 说明 |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | 独立私有正式签名 Direct 直装包（支持应用内 SHA-256 校验覆盖升级与 Obtainium） |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 单架构轻量二进制 |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 单架构轻量二进制 |
| `multigravity-darwin-universal.tar.gz` | macOS 通用包 | arm64 + amd64 通用胖二进制 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | 含 NAS / 无头服务器支持 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | 树莓派 / Oracle ARM / AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | 含 `mgy.exe`（未实测的 Windows ARM64 不进入正式资产） |

---

## 6. 常见问题与故障排查（FAQ）

从项目仓库获取脚本。GitHub 访问困难时，可通过可信网络下载发布压缩包，并与官方 SHA-256 校验值比对。二进制校验无法证明第三方镜像提供的脚本可信。 [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: 安装后执行 `mgy` 提示 `command not found`？
当前终端在安装前已打开、尚未加载新 `PATH`。新开一个终端标签页，或执行 `source ~/.zshrc`（bash 为 `source ~/.bashrc` / `source ~/.bash_profile`）。

### Q2: 提示 `bind: address already in use` 端口冲突？
后台已有正在运行的 `mgy`（例如已安装 `mgy service` 或另一个终端窗口）。执行 `mgy service status` 查看；如需前台运行，先执行 `mgy service stop` 或 `lsof -i :58900` 排查。

### Q3: macOS 提示 Gatekeeper 安全拦截或 Linux 提示无执行权限？
手动拷贝二进制时可补跑签名或赋权：
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: 手机扫码后连接超时，或外网切 5G 连不上？
1. **同 Wi-Fi 下**：确认手机与电脑在同一局域网且路由器未开启 AP 隔离，macOS 已授予本地网络权限；
2. **外网 5G 下**：确认电脑端 `mgy` 已正常启动并显示专属公网子域名（`https://<8位ID>.multigravity.app`），且未设置 `CF_TUNNEL_ENABLED=0`；
3. **需要纯自建公网通路**：可参考 [自建中继节点（BYO-Relay）指南](self_hosted_relay_guide.md) 或 [IPv6 直连配置指南](ipv6_direct_guide.md)。
