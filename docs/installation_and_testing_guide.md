# Multigravity (`mgy`) 全平台安装、本地测试与卸载运维指南

> 🌐 **简体中文** | [繁體中文](installation_and_testing_guide_zh_hant.md) | [English](installation_and_testing_guide_en.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md)

本文档系统介绍 **Multigravity (`mgy`)** 网关（当前稳定版本 **`v1.3.0`**）在 **macOS / Linux / Windows** 下的完整生命周期管理，包括**一键安装与升级、配置与数据目录规范、本地自测方案、后台自启守护、纯净卸载与常见故障排查**。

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

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# 国内网络加速一键安装（免代理，默认推荐）
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

# 海外或已配置终端代理用户（GitHub 官方源）
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# 国内网络加速一键安装
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

# 海外或已配置终端代理用户（GitHub 官方源）
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

#### 🔄 已安装用户一键自更新
```bash
mgy update                  # 自动检测最新正式版并完成 SHA-256 校验覆盖升级
mgy update v1.3.0           # 指定安装某一版本（支持预发布版，重复拉取可加 -force）
mgy service restart         # 若使用后台服务模式，升级后重启生效
```
> 手机端亦可在 **设置 → 关于 → 宿主机更新** 中远程一键触发电脑端 `mgy` 自更新。

#### 💻 本地源码编译安装（需要 Go 1.26+）
```bash
# 推荐直接使用 Makefile（自动注入最新 Git Tag 版本号并完成 macOS Ad-hoc 签名）
make install-local

# 或手动构建：
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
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
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
which mgy
mgy version   # 预期输出 1.3.0（或当前最新正式版）
```

### 场景二：纯净首次启动（Clean Slate Test）
```bash
rm -rf ~/.multigravity
mgy
```
预期结果：
- 自动生成 `~/.multigravity/.env` 与 `admin_token`；
- 无需下载 `cloudflared`，自动接入多地域零知识 E2EE 中继节点池；
- 控制台醒目展示你的**永久专属公网子域名（`https://<8位ID>.multigravity.app`）**与一次性配对二维码。

### 场景三：外网 5G 与 PC 桌面工作台连通性验证
1. **手机端验证**：关闭手机 Wi-Fi 切至 5G/4G 流量，打开 Multigravity App 扫描终端二维码，确认在「设置 → 网络连接」中远程 E2EE 中继状态为绿色在线；
2. **PC 浏览器验证**：直接访问终端展示的 `https://<8位ID>.multigravity.app`，输入 6 位配对码即可进入完整 E2EE **PC 桌面工作台（非 PWA）**；访问 `/?view=pwa` 可预览手机 PWA 视图；
3. **明文防降级验证**：执行 `curl -i https://<8位ID>.multigravity.app/api/v1/version` 或目标中继节点接口，确认强制 E2EE 路径拒绝明文访问（`HTTP 426`）。

### 场景四：常用 CLI 与开机后台守护验证
```bash
mgy pair                   # 随时生成新的 5 分钟有效配对二维码与 6 位码（-hub 签发 Hub 码）
mgy list                   # 查看已配对设备
mgy clear all              # 解绑所有设备（或 mgy clear <dev_id>）
mgy cockpit                # 配置 Cockpit 报表服务与低风控刷新策略
mgy hub scan               # 扫描局域网可聚合的 mgy 设备

# 跨平台开机自启后台守护（macOS launchd / Linux systemd / Windows 任务计划，支持零管理员回退）
mgy service install        # 注册并立即启动后台服务
mgy service status         # 查看服务状态与本地端口探活
mgy service logs -f        # 实时追踪 ~/.multigravity/logs/service.log
mgy service restart        # 升级或修改 .env 后重启后台服务
mgy service uninstall      # 停止并卸载后台服务
```

---

## 4. 完整卸载方案

卸载脚本自动执行四步清理：停止后台守护与残留进程 → 移除 `mgy` 二进制及全局软链接 → 清理旧版残留 `cloudflared`（如有）→ 清空 `~/.multigravity` 配置与配对数据。

### 方法 A：一键在线彻底卸载（推荐）

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# 国内网络加速
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash

# GitHub 官方源
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

#### 🪟 Windows (PowerShell)
```powershell
# 国内网络加速
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex

# GitHub 官方源
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```

### 方法 B：使用本地卸载脚本与保留选项
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # 彻底卸载
./scripts/uninstall.sh --keep-config  # 保留 ~/.multigravity 配置以便重装
./scripts/uninstall.sh --keep-cf      # 保留旧版 cloudflared 二进制

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
.\scripts\uninstall.ps1 -KeepCloudflared
```

### 方法 C：手动命令行清理
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### 清理 Shell PATH（可选）
若希望一并移除 Shell 配置文件中的 PATH 声明，编辑 `~/.zshrc` 或 `~/.bashrc`，删除以下两行并重新加载：
```bash
# Multigravity CLI PATH
export PATH="$HOME/.local/bin:$PATH"
```

---

## 5. 官方版本发布资产规范

每次正式 Release（由 [`.github/workflows/release.yml`](../.github/workflows/release.yml) 自动构建）固定发布 **8 个经过校验的核心资产**：

| 资产文件名 | 目标平台 | 说明 |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | 独立私有正式签名 Direct 直装包（支持应用内 SHA-256 校验覆盖升级与 Obtainium） |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | 未签名 IPA（供自签侧载；官方正式版同步分发至 App Store & TestFlight） |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 单架构轻量二进制 |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 单架构轻量二进制 |
| `multigravity-darwin-universal.tar.gz` | macOS 通用包 | arm64 + amd64 通用胖二进制 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | 含 NAS / 无头服务器支持 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | 树莓派 / Oracle ARM / AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | 含 `mgy.exe`（未实测的 Windows ARM64 不进入正式资产） |

---

## 6. 常见问题与故障排查（FAQ）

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
