# Antigravity CLI (`agy`) 接入与排查指南

> 🌐 **简体中文** | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md) | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** 不仅支持桌面端 **Antigravity App** 与 **Antigravity IDE**，同样支持接入无界面 / 终端优先的 **Antigravity CLI (`agy`)**（涵盖 Windows、macOS 与 Linux）。

> **版本要求**：自动托管启动（`mgy -cli` / `MGY_AUTO_START_CLI=1`）、`MGY_PREFER_TARGET=cli`、缺 `--csrf_token` 精准诊断与 `MGY_UPSTREAM_CSRF_TOKEN` 兜底均已内置于 **`v1.3.1+`**。

---

## 目录

1. [为什么直接跑 `agy` / `agy remote-control start` 有时会连不上？](#1-为什么直接跑-agy--agy-remote-control-start-有时会连不上)
2. [第一步：升级 `mgy` 到 `v1.3.1+`](#2-第一步升级-mgy-到-v131)
3. [方案 A（推荐）：由 `mgy` 全自动托管启动 CLI（零手工参数）](#3-方案-a推荐由-mgy-全自动托管启动-cli零手工参数)
4. [方案 B：自行启动 `agy` 守护进程（手动管理生命周期）](#4-方案-b自行启动-agy-守护进程手动管理生命周期)
5. [环境变量速查表](#5-环境变量速查表)
6. [验证连接状态与语音模式说明](#6-验证连接状态与语音模式说明)
7. [排查清单与现场诊断命令](#7-排查清单与现场诊断命令)

---

## 1. 为什么直接跑 `agy` / `agy remote-control start` 有时会连不上？

1. **`agy --remote-control`（带横杠）≠ 本地守护服务**
   - 直接运行 `agy` 或 `agy --remote-control` / `agy -remote-control` 启动的是**交互式终端 TUI**（后者仅建立连向 Google 官方网页的云端反向隧道），**不会**提供 `mgy` 所需的本地 ConnectRPC `language_server` 服务。
2. **部分版本 `agy remote-control start` 不写 `daemon/*.json`，且 `csrf_token` 仅在内存中**
   - 桌面端 Antigravity 启动后会把本地端口与 `csrfToken` 写入 `~/.gemini/antigravity/daemon/{hub,ls}_*.json`，供 `mgy` 直接读取并握手。
   - 但在部分版本的 `agy` CLI（尤其是 Windows 平台）中，`agy remote-control start` **不会**在 `~/.gemini/antigravity-cli/daemon/` 生成描述文件，且启动命令行也不含 `--csrf_token`——它只在进程内存中随机生成 Token。外部进程既读不到文件也读不到内存，导致 `mgy` 无法完成握手验证。
   - 从 **`v1.3.1`** 起，`mgy` 会精准识别此类状态并提示原因，同时内置 **全自动托管模式**，自动以随机 UUID 拉起并守护 `agy remote-control serve`，彻底免去手动拼参数。
3. **为什么 `mgy` 还没连上，手机却能看到会话列表？**
   - `mgy` 对会话列表内置了**零 RPC 本地 SQLite 兜底**（直接读取 `conversation_summaries.db`），因此未连上上游时也能看到标题；但点进具体会话或发消息必须走在线 RPC，未连上后端时会提示 `503`（电脑端未连接）或 `502`（Gateway Error）。
4. **App 与 CLI 数据目录相互独立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）

> **Windows 权限一致性提醒**：请全程使用**同一个普通用户的普通权限 PowerShell** 运行 `agy` 与 `mgy`，不要一个用管理员权限、另一个用普通权限（Windows UAC 隔离会导致无法读取进程命令行或落到不同的用户目录）。

---

## 2. 第一步：升级 `mgy` 到 `v1.3.1+`

先停掉当前正在运行的 `mgy`（若以背景服务运行执行 `mgy service stop`，前台终端直接 `Ctrl + C` 关闭），再执行升级：

### Windows（普通权限 PowerShell）

```powershell
# 一键更新到最新版本（自动下载、SHA-256 校验并替换 mgy.exe）
mgy update

# 确认版本号已为 v1.3.1 或更高
mgy version
```

**如果拉取 GitHub / `checksums.txt` 超时**：
- **方式 1（本机有代理时）**：先为当前 PowerShell 指定代理端口（按实际端口替换，如 `7890` / `7897` / `10808`）再重试：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update
  ```
- **方式 2（手动下载覆盖）**：
  1. 前往 GitHub Releases 下载最新版 `multigravity-windows-amd64.zip`：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/latest`
  2. 查看当前 `mgy.exe` 位置：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 解压出新的 `mgy.exe` 覆盖原文件。如果 `%USERPROFILE%\.local\bin\mgy.exe` 与 `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` 两处都存在，请一并覆盖。

### macOS / Linux

```bash
mgy update
mgy version
```

*(若通过 Homebrew 安装，也可直接执行 `brew upgrade mgy`。)*

---

## 3. 方案 A（推荐）：由 `mgy` 全自动托管启动 CLI（零手工参数）

> **准备工作**：请确保已在本机执行过 `agy` 完成账号登录；如果此前运行过 `agy remote-control start`，建议先执行一次 `agy remote-control stop` 清理冗余的后台任务。

### 方式 1：前台一条命令直接启动

```powershell
mgy -cli
```

*(macOS / Linux 命令完全相同：`mgy -cli` 或 `mgy --cli`。)*

- 自动将本次运行目标设为优先连接 CLI（若未显式设置 `MGY_PREFER_TARGET`）；
- 自动生成随机加密 UUIDv4 作为 `--csrf_token`，静默拉起 `agy --csrf_token=<随机UUID> remote-control serve`（Windows 自动隐藏控制台黑框）；
- 子进程异常退出时自动按指数退避拉起，`mgy` 退出时优雅清理整个子进程树，不留孤儿进程。

### 方式 2：常驻后台 / 开机自启一条龙（配合 `mgy service`）

编辑 `~/.multigravity/.env`（Windows PowerShell 可运行 `notepad "$env:USERPROFILE\.multigravity\.env"`），加入两行：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=1
```

保存后直接运行 `mgy`，或重启后台自启服务即可：

```powershell
# 前台运行
mgy

# 或使用开机自启后台服务（系统拉起 mgy -> mgy 自动托管拉起 agy）
mgy service restart
```

> **提示**：如果仅配置 `MGY_AUTO_START_CLI=1`（不配置 `MGY_PREFER_TARGET=cli`），`mgy` 在桌面端 Antigravity App 运行时会保持待命、优先复用桌面端，仅在没有可用上游时自动托管拉起 CLI；若同时配置 `MGY_PREFER_TARGET=cli`，即使桌面端开着也会优先托管并连接 CLI（若已存在健康可连的外部 CLI 实例，则直接复用不重复拉起）。

---

## 4. 方案 B：自行启动 `agy` 守护进程（手动管理生命周期）

如果你希望自行控制 `agy` 进程而不交给 `mgy` 托管，可先在 `~/.multigravity/.env` 中配置 `MGY_PREFER_TARGET=cli`，然后按你的平台环境选择以下方式：

### 4.1 生成 `daemon/*.json` 的环境（常见于部分 Linux / macOS 版本）

```bash
agy remote-control stop
agy remote-control start
agy remote-control status
```

### 4.2 不生成 `daemon/*.json` 的环境（如当前 Windows `agy`）

显式传入**随机生成的 UUID** 作为 `--csrf_token` 启动（避免使用固定的示例字符串）：

- **Windows（PowerShell，后台隐藏窗口运行）**：
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux（后台运行）**：
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

然后再启动 `mgy`（或 `mgy service restart`），`mgy` 会自动从进程命令行识别该随机 Token 并完成握手。

---

## 5. 环境变量速查表

所有配置均写在 `~/.multigravity/.env`（Windows：`%USERPROFILE%\.multigravity\.env`），修改后重启 `mgy` / `mgy service restart` 生效：

| 环境变量 | 说明 | 示例值 |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | 开启 `mgy` 自动托管拉起与守护 `agy remote-control serve`（等价 `-cli`） | `1` |
| `MGY_PREFER_TARGET` | 多实例共存时的目标偏好（`app` / `ide` / `cli`），同时影响零 RPC 会话列表目录偏好 | `cli` |
| `MGY_CLI_BINARY` | 显式指定 `agy` / `antigravity-cli` 可执行文件绝对路径（适合服务 `PATH` 精简时） | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | 强制锁定读取的数据目录（同一台电脑 App + CLI 共存且需严格隔离时） | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | 可选静态 CSRF 兜底（手动带 `--csrf_token` 启动但被 Windows UAC 隐藏命令行时） | `<你的UUID>` |

---

## 6. 验证连接状态与语音模式说明

查看 `mgy` 启动看板的 **「目标实例」** 一行：

- **托管模式连接成功**：显示 `➜ 目标实例: 已连接 (PID xxxx, 端口 xxxxx, 托管 CLI)`；
- **外部模式连接成功**：显示 `➜ 目标实例: 已连接 (PID xxxx, 端口 xxxxx)`；
- **找不到 `agy` 二进制**：显示 `未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）`；
- **检测到无 Token 的外部 `agy`**：显示 `检测到 agy 未生成 daemon 文件且缺少 --csrf_token（建议运行 mgy -cli 或在 .env 配置 MGY_AUTO_START_CLI=1）`。

> **语音功能说明**：在 `agy CLI`（`remote-control serve`）模式下，Google 上游默认禁用实时全双工语音通道（`/voice/ws` 返回 `404`），`mgy` 会自动探测并给出引导提示；移动端可正常使用**长按麦克风流式语音听写**或文字对话。

---

## 7. 排查清单与现场诊断命令

如果仍无法连接，可按以下两步快速定位：

### 7.1 采集现场信息（Windows PowerShell）

运行下面 3 条命令（分享结果前请遮蔽可能出现的 `csrfToken`）：

```powershell
# 1. 检查 CLI daemon 描述文件是否已生成
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. 检查 agy / language_server 进程及完整命令行
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 检查上述进程实际监听的本地 TCP 端口
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(macOS / Linux 可用 `ls -la ~/.gemini/antigravity-cli/daemon` 与 `ps -eo pid,command | grep -E 'agy|language_server'` 排查。)*

### 7.2 前台直出日志验证（排查 `agy` 自身未登录或启动报错）

如果托管模式下看板长时间停留在「启动连接中」或日志提示子进程退出，可在终端直接前台运行一次查看 `agy` 原始报错（例如账号未登录、网络代理不通等）：

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux：`agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`。)*
