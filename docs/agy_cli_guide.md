# Antigravity CLI (`agy`) 接入与排查指南

> 🌐 **简体中文** | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md)

**Multigravity (`mgy`)** 不仅支持桌面端 **Antigravity App** 与 **Antigravity IDE**，同样支持接入无界面 / 终端优先的 **Antigravity CLI (`agy`)**（涵盖 Windows、macOS 与 Linux）。

由于 CLI 的交互式终端与守护服务运行模式不同，很多用户在仅启动 `agy` 或 `agy --remote-control` 时，会遇到 **`mgy` 停在「等待 Antigravity 启动...」、手机能看到会话列表但点进去报「未启动 Antigravity」或「Gateway Error」**。本文给出完整原因说明、升级与接入步骤以及一键排查命令。

> **版本建议**：如需使用 `MGY_PREFER_TARGET=cli`（多实例共存时优先连接 CLI）及优化后的守护发现逻辑，请升级至 **`v1.3.1-beta.1`**（或后续 **`v1.3.1+`** 正式版）。

---

## 目录

1. [为什么直接跑 `agy` / `agy --remote-control` 连不上？](#1-为什么直接跑-agy--agy---remote-control-连不上)
2. [第一步：升级 `mgy` 到 `v1.3.1-beta.1`（或 `v1.3.1+`）](#2-第一步升级-mgy-到-v131-beta1或-v131)
3. [第二步：配置 `.env` 优先连接 CLI](#3-第二步配置-env-优先连接-cli)
4. [第三步：以守护模式启动 Antigravity CLI (`agy`)](#4-第三步以守护模式启动-antigravity-cli-agy)
5. [第四步：启动 `mgy` 并核对连接状态](#5-第四步启动-mgy-并核对连接状态)
6. [排查清单与现场诊断命令](#6-排查清单与现场诊断命令)
7. [附：后续切换正式版或回滚](#7-附后续切换正式版或回滚)

---

## 1. 为什么直接跑 `agy` / `agy --remote-control` 连不上？

1. **`agy --remote-control`（带横杠）≠ `agy remote-control start`（守护子命令）**
   - 直接在终端运行 `agy` 或 `agy --remote-control` / `agy -remote-control`，启动的是**交互式终端 TUI**（后者仅建立连向 Google 官方网页的云端反向隧道），**不会**启动本地 ConnectRPC `language_server` 守护服务，也不会写入 `daemon/` 描述文件。
   - `mgy` 需要的是**不带横杠的子命令** `agy remote-control start`（后台运行 `agy remote-control serve`）。
2. **为什么 `mgy` 显示「等待 Antigravity 启动...」，手机却能看到会话列表？**
   - `mgy` 对会话列表接口内置了**零 RPC 本地 SQLite 兜底**（直接读取本地 `conversation_summaries.db`），因此未连上上游引擎时也能展示会话标题列表；
   - 但点进具体会话查看消息正文或继续对话，必须通过在线的 `language_server` ConnectRPC 接口，未连上后端时就会返回 `503`（提示「电脑端 Antigravity 未打开或尚未连接」）或 `502`（提示「Gateway Error / 网络或网关异常」）。
3. **App 与 CLI 数据目录相互独立**
   - Antigravity App 数据目录：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI 数据目录：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
   - 两套会话与 `daemon/` 文件各自独立，同一台电脑同时装了 App 和 CLI 时，可通过 `.env` 控制 `mgy` 优先连接哪一侧。

> **Windows 权限一致性提醒**：请全程使用**同一个普通用户的普通权限 PowerShell** 运行 `agy` 与 `mgy`，不要一个用管理员权限、另一个用普通权限（Windows UAC 隔离会导致无法读取进程命令行或落到不同的用户目录）。

---

## 2. 第一步：升级 `mgy` 到 `v1.3.1-beta.1`（或 `v1.3.1+`）

先停掉当前正在运行的 `mgy`（若以背景服务运行执行 `mgy service stop`，前台终端直接 `Ctrl + C` 关闭），再执行升级：

### Windows（普通权限 PowerShell）

```powershell
# 强制升级到 v1.3.1-beta.1（自动下载、SHA-256 校验并替换 mgy.exe）
mgy update -force -version v1.3.1-beta.1

# 确认版本号已生效
mgy version
```

**如果拉取 GitHub / `checksums.txt` 超时**：
- **方式 A（本机有代理时）**：先为当前 PowerShell 指定代理端口（按实际端口替换，如 `7890` / `7897` / `10808`）再重试：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update -force -version v1.3.1-beta.1
  ```
- **方式 B（手动下载覆盖）**：
  1. 从 GitHub Releases 下载 `multigravity-windows-amd64.zip`：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.3.1-beta.1`
  2. 查看当前 `mgy.exe` 位置：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 解压出新的 `mgy.exe` 覆盖原文件。如果 `%USERPROFILE%\.local\bin\mgy.exe` 与 `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` 两处都存在，请一并覆盖。

### macOS / Linux

```bash
mgy update -force -version v1.3.1-beta.1
mgy version
```

*(若本机 `mgy` 通过 Homebrew 安装，可先用 `mgy update -force -version v1.3.1-beta.1` 或等待 `v1.3.1` 正式版发布后执行 `brew upgrade mgy`。)*

---

## 3. 第二步：配置 `.env` 优先连接 CLI

编辑 `mgy` 全局配置文件 `~/.multigravity/.env`（Windows 可在 PowerShell 执行 `notepad "$env:USERPROFILE\.multigravity\.env"`），加入：

```env
MGY_PREFER_TARGET=cli
```

- `MGY_PREFER_TARGET` 支持 `app` / `ide` / `cli`，从 **`v1.3.1-beta.1`** 起生效（`v1.3.0` 尚不支持该变量）。
- 如果同一台电脑同时装了 App 和 CLI，希望强制锁定仅读写 CLI 数据目录（或在 `v1.3.0` 上兼容使用），也可以一并配置：
  - **Windows**：`MGY_ANTIGRAVITY_DATA_DIR=C:\Users\<你的用户名>\.gemini\antigravity-cli`
  - **macOS / Linux**：`MGY_ANTIGRAVITY_DATA_DIR=/home/<你的用户名>/.gemini/antigravity-cli`（macOS 为 `/Users/<你的用户名>/.gemini/antigravity-cli`）

保存后重启 `mgy` 使其生效。

---

## 4. 第三步：以守护模式启动 Antigravity CLI (`agy`)

1. 先关闭此前通过 `agy` 或 `agy --remote-control` 打开的交互式终端窗口。
2. 如果在 Windows 上曾用管理员权限注册过任务，先在管理员窗口执行一次 `agy remote-control stop` 清理干净，再回到**普通权限 PowerShell** 执行：

```powershell
# 1. 停止旧的守护进程（如有）
agy remote-control stop

# 2. 启动 CLI 后台守护进程（注意：remote-control 前面没有横杠）
agy remote-control start

# 3. 确认守护进程运行正常
agy remote-control status
```

*(macOS / Linux 命令完全相同：`agy remote-control stop && agy remote-control start && agy remote-control status`。Linux 下对应 systemd 用户服务 `antigravity-cli-daemon.service`。)*

---

## 5. 第四步：启动 `mgy` 并核对连接状态

在同一个普通权限终端启动 `mgy`（若已安装后台服务则执行 `mgy service restart`）：

```powershell
mgy
```

查看启动看板的 **「目标实例」** 一行：

- **连接成功**：显示 `➜ 目标实例: 已连接 (PID xxxx, 端口 xxxxx)`，此时手机 App 刷新后即可正常点开并操作 CLI 会话。
- **语音功能说明**：在 `agy CLI`（`remote-control serve`）模式下，Google 上游默认禁用实时全双工语音通道（`/voice/ws` 返回 `404`），`mgy` 会自动探测并给出引导提示；移动端可正常使用**长按麦克风流式语音听写**或文字对话。

---

## 6. 排查清单与现场诊断命令

如果严格按上述步骤执行 `agy remote-control start` 后，`mgy` 仍然停在「等待 Antigravity 启动...」，可按以下两步定位：

### 6.1 采集现场信息（Windows PowerShell）

运行下面 3 条命令（发给排查人员前请注意遮掉可能出现的 `csrfToken`）：

```powershell
# 1. 检查 CLI daemon 描述文件是否已生成
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. 检查 agy / language_server 进程及完整命令行
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 检查上述进程实际监听的本地 TCP 端口
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(macOS / Linux 可用 `ls -la ~/.gemini/antigravity-cli/daemon` 与 `ps -eo pid,command | grep -E 'agy|language_server'` 排查。)*

### 6.2 无 `daemon/*.json` 时的前台 `--csrf_token` 自测兜底

如果第 1 条命令发现 `daemon` 目录为空（说明该版本 `agy` 未写描述文件且在内存中随机生成了 CSRF Token），但第 3 条命令确认 `agy` 已监听本地端口，可以尝试显式传入固定 `--csrf_token` 前台验证：

```powershell
# 窗口 1：停掉后台任务，改为前台显式传入固定 CSRF Token 启动
agy remote-control stop
agy --csrf_token=11111111-2222-3333-4444-555555555555 remote-control serve
```

保持窗口 1 开启，另开一个普通权限终端（窗口 2）运行 `mgy`，观察「目标实例」是否变为「已连接」。

---

## 7. 附：后续切换正式版或回滚

- **`v1.3.1` 正式版发布后切换回正式版**：
  ```powershell
  mgy update
  ```
- **如需回滚回 `v1.3.0`**：
  ```powershell
  mgy update -force -version v1.3.0
  ```
