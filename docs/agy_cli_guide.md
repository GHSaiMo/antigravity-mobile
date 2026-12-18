# Antigravity CLI (`agy`) 接入与排查指南

> 🌐 **简体中文** | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md) | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** 不仅支持桌面端 **Antigravity App** 与 **Antigravity IDE**，同样支持接入无界面 / 终端优先的 **Antigravity CLI (`agy`)**（涵盖 Windows、macOS 与 Linux）。

> **版本要求**：自动托管启动（`mgy -cli` / `MGY_AUTO_START_CLI=1`）、`MGY_PREFER_TARGET=cli`、缺 `--csrf_token` 精准诊断、防双进程分脑提醒与 `MGY_UPSTREAM_CSRF_TOKEN` 兜底内置于 **`v1.3.1+`**；针对 **Antigravity CLI `v1.6.0+` 共享本地服务（`agy server` / `agy agentview` / `daemon/cli-server.json`）的零配置直连、免重启权限热重载与 `MGY_CLI_SERVER_MODE=local`** 已在最新版本完整适配。

---

## 目录

1. [为什么直接跑 `agy` / `agy remote-control start` 有时会连不上？](#1-为什么直接跑-agy--agy-remote-control-start-有时会连不上)
2. [第一步：升级 `mgy` 到 `v1.3.1+`](#2-第一步升级-mgy-到-v131)
3. [方案 A（推荐）：由 `mgy` 全自动托管启动 CLI（零手工参数）](#3-方案-a推荐由-mgy-全自动托管启动-cli零手工参数)
4. [方案 B：自行启动 `agy` 守护进程（外部独立托管，`mgy` 仅复用）](#4-方案-b自行启动-agy-守护进程外部独立托管mgy-仅复用)
5. [单机同时连接桌面客户端与 CLI（双上游模式 `mgy -dual`）](#5-单机同时连接桌面客户端与-cli双上游模式-mgy--dual)
6. [环境变量速查表](#6-环境变量速查表)
7. [验证连接状态与语音模式说明](#7-验证连接状态与语音模式说明)
8. [排查清单与现场诊断命令](#8-排查清单与现场诊断命令)

---

## 1. 为什么直接跑 `agy` / `agy remote-control start` 有时会连不上？

1. **`agy --remote-control`（带横杠）≠ 本地守护服务**
   - 直接运行 `agy` 或 `agy --remote-control` / `agy -remote-control` 启动的是**交互式终端 TUI**（后者仅建立连向 Google 官方网页的云端反向隧道），**不会**提供 `mgy` 所需的本地 ConnectRPC `language_server` 服务。
2. **旧版 `agy <= 1.5.x` 的 `agy remote-control start` 不写 `daemon/*.json`，而 `agy >= 1.6.0` 已原生写入 `daemon/cli-server.json`**
   - **Antigravity CLI `v1.6.0+`（推荐直接升级）**：新增了共享本地 CLI 服务（`agy server start` / `agy agentview`）与统一发现文件 `~/.gemini/antigravity-cli/daemon/cli-server.json`（含随机 `csrfToken`、`port`、`version` 与单实例锁 `cli-server.lock`）。无论是 `agy agentview`、`agy server start` 还是官方 `agy remote-control start`（涵盖 Windows / macOS / Linux 全平台），都会自动写入 `cli-server.json`，`mgy` 可直接零配置发现并复用这唯一单进程，实现**手机端 + 终端 Agent View + 官方网页端三端共享实时状态**，且移动端修改权限预设时由 `agy 1.6.0+` 热重载 `settings.json`，不会重启踢断终端会话。
   - **旧版 `agy <= 1.5.x`（尤其是 Windows 平台）**：`agy remote-control start` **不会**在 `~/.gemini/antigravity-cli/daemon/` 生成描述文件，且启动命令行也不含 `--csrf_token`（Token 仅在进程内存中）。此时可使用 `mgy` 内置的**全自动托管模式**（`mgy -cli` / `MGY_AUTO_START_CLI=1`）或手动传随机 `--csrf_token` 启动。
3. **为什么 `mgy` 还没连上，手机却能看到会话列表？**
   - `mgy` 对会话列表内置了**零 RPC 本地 SQLite 兜底**（直接读取 `conversation_summaries.db`），因此未连上上游时也能看到标题；但点进具体会话或发消息必须走在线 RPC，未连上后端时会提示 `503`（电脑端未连接）或 `502`（Gateway Error）。
4. **App 与 CLI 数据目录相互独立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
5. **严禁双开 `agy` 进程（防“分脑”风险与方案 A / B 选型）**
   - 在 Linux 无头服务器等环境下，如果原先已通过 `systemd --user` 或手动运行着不带 `--csrf_token` 的官方 `agy remote-control serve`（用于官方 Remote Control 网页端），在**未停止旧进程**的情况下直接开启 `MGY_AUTO_START_CLI=1`，`mgy` 会无法复用旧进程而再托管拉起**第 2 个** `agy` 实例。
   - 两个 `agy` 进程共用同一份 `~/.gemini/antigravity-cli/` 磁盘数据，但在内存中各自维护状态与云端句柄，会导致：
     - **移动端与官方网页端“分脑”**：一端新建、删除会话或发送消息后，另一端列表/状态不同步；
     - 云端远程句柄互相竞争，并额外多占约 200~900 MB 常驻内存。
   - **因此请务必只保留 1 个 `agy` 进程，按需在以下两种托管策略中二选一**：

| 维度 | 方案 A：`mgy` 唯一托管（最省事） | 方案 B：外部独立托管，`mgy` 仅复用（服务器长跑推荐） |
| :--- | :--- | :--- |
| 谁管理 `agy` 进程 | `mgy` 自动拉起并守护 | 系统服务（如 Linux `systemd --user`）独立守护 |
| `~/.multigravity/.env` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=1` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=0` |
| 移动端与官方网页端互通 | 实时互通（单进程） | 实时互通（单进程） |
| 升级 / 重启 `mgy` 的影响 | 会一并重启托管的 `agy` 子进程 | **不影响**正在运行的 `agy` 任务与官方网页端连接 |
| 关键前提 | 启动前**务必先停掉**外部旧 `agy <= 1.5.x` 服务（`agy 1.6.0+` 若外部已运行则会通过 `cli-server.json` 自动复用待命） | `agy 1.6.0+` 直接运行 `agy server start` / `agy remote-control start` 零配置复用；旧版 `<= 1.5.x` 需传入随机 `--csrf_token` |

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

> **准备工作（防双进程分脑）**：请确保已在本机执行过 `agy` 完成账号登录；如果此前运行过 `agy remote-control start`、手动 `agy remote-control serve` 或自建的 Linux `systemd --user` `agy` 服务，**务必先彻底停掉并禁用旧服务**（如 `agy remote-control stop` 或 `systemctl --user disable --now <旧服务名>`），确保全机只保留 `mgy` 托管的唯一 `agy` 进程。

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

## 4. 方案 B：自行启动 `agy` 守护进程（外部独立托管，`mgy` 仅复用）

如果你希望由系统服务独立管理唯一的 `agy` 进程而不交给 `mgy` 托管（**特别适合 Linux 无头服务器长跑场景**：由于 `mgy` 迭代高频，该方式在每次升级/重启 `mgy` 时**不会中断**正在执行的任务与官方 Remote Control 网页端连接），请先在 `~/.multigravity/.env` 中明确关闭自动托管并锁定 CLI 偏好：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=0
```

然后按你的平台环境选择以下方式启动唯一 `agy` 进程：

### 4.1 推荐：`agy v1.6.0+` 零配置直连（全平台自动生成 `daemon/cli-server.json`）

升级到 Antigravity CLI **`v1.6.0+`**（`agy update && agy --version`）后，Windows / macOS / Linux 全平台都会自动生成 `~/.gemini/antigravity-cli/daemon/cli-server.json`，**无需手动拼接 `--csrf_token`**，任选其一即可与 `mgy`、终端 `agy agentview` 共享唯一进程：

```bash
# 方式 1：纯本地共享 CLI 服务（无官方云端隧道，适合配合 agy agentview + mgy 使用）
agy server start
agy server status

# 方式 2：官方 Remote Control 常驻服务（同时连通官方网页端 + agy agentview + mgy）
agy remote-control stop
agy remote-control start
agy remote-control status
```

*(如果平时在终端直接运行 `agy agentview`，它也会自动拉起共享 CLI 服务并写入 `cli-server.json`，`mgy` 将自动发现并连接。)*

### 4.2 旧版 `agy <= 1.5.x` 不生成 `daemon/*.json` 的环境（手动 `--csrf_token` 兼容方案）

显式传入**随机生成的 UUID** 作为 `--csrf_token` 启动（避免使用固定的示例字符串，也无需把静态凭据落盘）：

- **Linux 持久化常驻（`systemd --user`，无头服务器推荐）**：

  先确认 `agy` 绝对路径（`command -v agy`，若在 `~/.local/bin/agy` 等位置请按实际路径替换下方 `ExecStart`），然后创建 `~/.config/systemd/user/agy-remote-control.service`：

  ```ini
  [Unit]
  Description=antigravity remote-control daemon
  After=network.target

  [Service]
  Type=simple
  ExecStart=/bin/sh -c 'exec /usr/local/bin/agy --csrf_token="$(cat /proc/sys/kernel/random/uuid)" remote-control serve'
  Restart=on-failure
  RestartSec=10s

  [Install]
  WantedBy=default.target
  ```

  利用 Linux 内核 `/proc/sys/kernel/random/uuid` 每次启动自动生成一次性随机 Token，无需落盘静态凭据。启用并验证服务：

  ```bash
  # 若此前有旧的 agy 进程，先停掉确保单进程运行
  agy remote-control stop 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now agy-remote-control.service
  systemctl --user status agy-remote-control.service

  # 可选：让用户级 systemd 服务在退出 SSH 登录后及开机时保持常驻
  loginctl enable-linger "$USER"
  ```

- **Windows（PowerShell，后台隐藏窗口运行）**：
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux（临时后台运行，重启后不会自启；Linux 服务器请优先用上方 `systemd --user`）**：
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

然后再启动 `mgy`（或 `mgy service restart`），`mgy` 会自动从进程命令行识别该随机 Token 并复用这一唯一 `agy` 进程完成握手。

---

## 5. 单机同时连接桌面客户端与 CLI（双上游模式 `mgy -dual`）

如果你在同一台电脑上**同时使用 Antigravity 桌面端（App/IDE）和 `agy CLI`**，希望手机端只扫一次码、一个入口就能同时看到并操作两边的全部会话，可开启单进程双上游模式（默认关闭，按需开启）：

### 启动方式

```bash
# 同时连接本机已运行的桌面端与外部 agy CLI
mgy -dual

# 同时连接桌面端，并由 mgy 自动托管启动唯一 agy CLI 守护进程
mgy -dual -cli

# 也可与多机 Hub 模式叠加（同时聚合本机桌面 + 本机 CLI + 局域网其他电脑）
mgy hub -dual
```

如需在常驻后台服务（`mgy service`）中默认启用，只需在 `~/.multigravity/.env` 中写入：

```env
MGY_DUAL_UPSTREAM=1
# 如需同时由 mgy 自动托管拉起 agy CLI，可一并开启：
# MGY_AUTO_START_CLI=1
```

### 核心行为说明

- **单进程零额外端口**：桌面端（`~/.gemini/antigravity`）与 CLI（`~/.gemini/antigravity-cli`）在同一个 `mgy` 进程内独立隔离并聚合，CLI 侧通过内存管道挂载，不额外占用系统端口、不弹防火墙提示。
- **清爽前缀与同目录无歧义**：单机双上游模式下，桌面端项目与会话保持原名（无冗余前缀），CLI 侧项目与会话自动带 `[CLI] ` 前缀；即使两边打开了同一个本地项目目录，新建对话与发消息也能精准路由到对应上游。
- **任一侧离线自动降级**：关闭桌面端或停掉 CLI 时，另一侧可正常对话、推送通知与查询实时额度，不会弹出离线报错条。
- **移动端零侵入**：iOS、Android 与 Web 端无需升级或修改配置，开箱即可在列表、搜索、项目新建与推送通知中直接看到两边会话。

---

## 6. 环境变量速查表

所有配置均写在 `~/.multigravity/.env`（Windows：`%USERPROFILE%\.multigravity\.env`），修改后重启 `mgy` / `mgy service restart` 生效：

| 环境变量 | 说明 | 示例值 |
| :--- | :--- | :--- |
| `MGY_DUAL_UPSTREAM` | 设为 `1` 开启单机双上游模式（同时连接桌面端与 `agy CLI`，等价 `-dual`，CLI 会话带 `[CLI] ` 前缀） | `1` / `0` |
| `MGY_AUTO_START_CLI` | 设为 `1` 开启 `mgy` 唯一托管启动并守护 `agy`（方案 A，等价 `-cli`；若外部已有健康 `agy 1.6.0+` 服务则自动待命复用）；设为 `0` 禁用自动拉起，仅复用外部独立托管的 `agy`（方案 B） | `1` / `0` |
| `MGY_CLI_SERVER_MODE` | 托管启动 `agy` 时使用的服务模式：`remote-control`（默认，启动 `agy remote-control serve`，兼容所有版本且 `1.6.0+` 同样供 `agy agentview` 复用）或 `local`（需 `agy 1.6.0+`，启动纯本地 `agy server run`，不建立官方云端隧道） | `remote-control` / `local` |
| `MGY_PREFER_TARGET` | 单上游模式下多实例共存时的目标偏好（`app` / `ide` / `cli`），同时影响零 RPC 会话列表目录偏好 | `cli` |
| `MGY_CLI_BINARY` | 显式指定 `agy` / `antigravity-cli` 可执行文件绝对路径（适合服务 `PATH` 精简时） | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | 强制锁定读取的数据目录（同一台电脑 App + CLI 共存且需严格隔离时） | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | 可选静态 CSRF 兜底（手动带 `--csrf_token` 启动但被 Windows UAC 隐藏命令行时） | `<你的UUID>` |

---

## 7. 验证连接状态与语音模式说明

查看 `mgy` 启动看板的 **「目标实例」** 一行：

- **双上游模式连接成功**：显示 `➜ 目标实例: 双上游 [Desktop: 已连接 (PID xxxx, 端口 xxxxx) | CLI: 已连接 (PID yyyy, 端口 yyyyy)]`（若其中一侧尚未启动，则对应侧显示 `等待 Antigravity 启动...`，另一侧仍正常工作）；

- **托管模式连接成功（单进程）**：显示 `➜ 目标实例: 已连接 (PID xxxx, 端口 xxxxx, 托管 CLI)`；
- **托管模式但检测到外部冲突进程**：看板会高亮提示 `⚠️ [双进程分脑警告]` 并列出外部旧 `agy` PID，请按提示停掉外部旧进程（方案 A）或改由外部带随机 `--csrf_token` 独立托管并设 `MGY_AUTO_START_CLI=0`（方案 B）；
- **外部模式连接成功（单进程复用）**：显示 `➜ 目标实例: 已连接 (PID xxxx, 端口 xxxxx)`；
- **找不到 `agy` 二进制**：显示 `未找到 agy CLI（请先安装 agy 或在 .env 中设置 MGY_CLI_BINARY）`；
- **检测到无 Token 的外部 `agy`（未开启自动托管）**：显示缺少 `--csrf_token` 提示并输出方案 A / B 防分脑引导。

> **语音功能说明**：在 `agy CLI`（`agy server` / `remote-control serve`）模式下，Google 上游默认禁用实时全双工语音通道（`/voice/ws` 返回 `404`），`mgy` 会自动探测并给出引导提示；移动端可正常使用**长按麦克风流式语音听写**或文字对话。

---

## 8. 排查清单与现场诊断命令

如果仍无法连接，可按以下两步快速定位：

### 8.1 采集现场信息（Windows PowerShell）

运行下面 3 条命令（分享结果前请遮蔽可能出现的 `csrfToken`）：

```powershell
# 1. 检查 CLI daemon 描述文件是否已生成
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. 检查 agy / language_server 进程及完整命令行
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 检查上述进程实际监听的本地 TCP 端口
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(macOS / Linux 可用 `ls -la ~/.gemini/antigravity-cli/daemon`（确认是否有 `cli-server.json`）、`agy server status` 与 `ps -eo pid,command | grep -E 'agy|language_server' | grep -v grep` 排查，同时确认全机只存在 **1 个** `agy server run` / `agy remote-control serve` 进程，避免双进程分脑。)*

### 8.2 前台直出日志验证（排查 `agy` 自身未登录或启动报错）

如果托管模式下看板长时间停留在「启动连接中」或日志提示子进程退出，可在终端直接前台运行一次查看 `agy` 原始报错（例如账号未登录、网络代理不通等）：

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux：`agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`。)*
