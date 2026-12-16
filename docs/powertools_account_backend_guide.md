# Power Tools (`agy-powertools`) 多账号切号后端配置指南

Multigravity 网关除默认对接 **Cockpit Tools** 外，现已支持通过可插拔账号后端对接开源插件 **[Antigravity Power Tools (`WhiteBr1ck/agy-powertools`)](https://github.com/WhiteBr1ck/agy-powertools)** 作为多账号列表读取与一键切号后端。

该方案完全运行在宿主机 Go 网关层，**Web / Desktop Web / iOS / Android 客户端零改动、零新增按钮**，原有 `/api/v1/cockpit/*` 配额面板、一键切号与阈值自动切号均可无缝复用。

---

## 1. 后端选择与优先级规则

Multigravity 严格遵循**单活后端**策略（不会将 Cockpit Tools 与 Power Tools 的账号混池合并），由环境变量 `MGY_ACCOUNT_BACKEND` 控制：

| `MGY_ACCOUNT_BACKEND` 取值 | 行为说明 |
| :--- | :--- |
| 未设置 / `auto`（默认） | **固定优先级：`Cockpit Tools > Power Tools`**。<br/>• 仅安装 Cockpit Tools → 使用 Cockpit Tools。<br/>• 仅安装 Power Tools（未安装 Cockpit Tools）→ 自动启用 Power Tools。<br/>• **两者同时安装** → 默认仍走 Cockpit Tools，不会基于时间或进程猜测；如需改用 Power Tools，请显式配置 `MGY_ACCOUNT_BACKEND=powertools`。 |
| `powertools` | **强制仅使用 Power Tools**。即使本机残留 `~/.cockpit_tools` 目录，也不会回落到 Cockpit Tools，也不会修改 Cockpit Tools 的 `config.json`。 |
| `cockpit` | **强制仅使用 Cockpit Tools**，不会回落到 Power Tools。 |

> 提示：也支持等价环境变量名 `MULTIGRAVITY_ACCOUNT_BACKEND`（`MGY_ACCOUNT_BACKEND` 优先）。

---

## 2. 如何配置切换到 Power Tools

### 步骤 1：在桌面端 Power Tools 中完成多账号保存
先在 Antigravity 桌面端的 Power Tools 界面中登录并保存你的备用账号，确保本地生成了有效的账号清单文件：
- 默认数据目录：`~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json`
- 如自定义了 Power Tools 数据目录，可通过 `AGY_POWERTOOLS_DATA_DIR=/path/to/agy-powertools` 指定。

### 步骤 2：在网关 `.env` 中启用 `MGY_ACCOUNT_BACKEND=powertools`

编辑 Multigravity 网关的持久化配置文件（默认位于 `~/.multigravity/.env`，Windows 为 `%USERPROFILE%\.multigravity\.env`；如使用自定义 `MULTIGRAVITY_ENV` 或 `MULTIGRAVITY_DATA_DIR`，请编辑对应 `.env`）：

```bash
# 强制使用 Power Tools 作为多账号列表与切号后端
MGY_ACCOUNT_BACKEND=powertools

# （可选）仅当 Power Tools 数据目录不在默认路径时填写
# AGY_POWERTOOLS_DATA_DIR=/Users/yourname/.gemini/antigravity/plugin_data/agy-powertools
```

若只是临时测试，也可以在终端启动网关时通过环境变量传入：

```bash
MGY_ACCOUNT_BACKEND=powertools mgy
```

### 步骤 3：重启网关并验证状态

重启 `mgy` 网关（若使用后台服务则 `mgy service restart`），然后运行状态检查命令：

```bash
mgy cockpit status
```

看到如下输出即表示生效：
- `账号切换后端模式: MGY_ACCOUNT_BACKEND=powertools -> 当前生效: Power Tools`
- `已加载 N 个 Power Tools 账号（可切换备用号: M，系统凭据库就绪: true）`

随后打开手机端 / Web 端配额面板，即可直接查看 Power Tools 账号列表并一键切号（当前账号额度依然实时直读本地 Language Server）。

---

## 3. 工作原理与安全边界

Power Tools 不对外暴露本地 HTTP/WS 切号接口，Multigravity 严格遵循其开源存储与系统凭据库协议：

1. **零明文落盘 / 零凭据外泄**：
   - `accounts.json` 仅保存账号元数据（邮箱、别名、订阅档位、本地配额快照与 SHA-256 短指纹），不含任何 OAuth Token。
   - OAuth 凭据始终托管于操作系统原生凭据库，切号时仅在网关本机瞬时内存流转，绝不进入 API 响应、命令行参数（`argv`）或日志。
2. **各平台系统凭据库接入方式**：
   - **macOS**：读写登录钥匙串（`agy-powertools-account/<id>` ↔ `gemini/antigravity`）。短载荷走 `/usr/bin/security -i`（stdin），超过 3800 字节自动切换 JXA `Security.framework`（绕过 `security -i` 的 4096 字节行缓冲限制，并在新建项时附带 `/usr/bin/osascript`、`/usr/bin/security` 与 Google Team ID 分区 ACL `teamid:EQHXZ8M8AV`）。该升级路径同时惠及 Cockpit Tools 的 macOS 切号。
   - **Windows**：通过原生 `advapi32.dll`（`CredReadW` / `CredWriteW` / `CredFree`）直接读写 `agy-powertools:account:<id>` 与 `gemini:antigravity`（不依赖 PowerShell，不受 `ConstrainedLanguage` 策略阻断），并同步清理 `<userData>/credential-user-scope`。
   - **Linux**：通过 `secret-tool`（stdin 传参）读写 `service=agy-powertools-account username=<id>` 与 `service=gemini username=antigravity`（需已安装 `libsecret-tools` 且存在桌面密钥环会话）。
3. **防串号（Anti-Chimera）与状态同步**：
   - 切号前先校验 Power Tools 不存在进行中的 `pendingSwitch`、目标账号未被禁用（`disabled`）或隔离（`quarantined`）；
   - 在退出 Antigravity 前先预读并校验目标凭据的邮箱与 `credHash` 指纹，防止失败时误杀正在运行的桌面端；
   - 完全退出 Antigravity 与 `language_server` 后，先最佳努力备份当前活跃账号的更新后凭据（仅在邮箱匹配且无冲突时），再原样写入目标凭据并回读校验哈希；
   - 同步更新 `app_storage.json` 的 onboarding 键、`~/.gemini/jetski-standalone-oauth-token`（与 `agy` CLI 保持一致）以及 Power Tools 的 `accounts.json`（`activeId`、`lastUsedAtMs`、清除 `pendingSwitch`），保留别名、备注、分组、标签等全部原字段；
   - 重启 Antigravity 后通过 Language Server `GetUserStatus` 验证实际登录邮箱。
4. **零后台轮询风控**：
   - 与 Power Tools 一致，备用号配额来自本地快照并在重置时间（`resetTimeMs`）到期后本地归位为 `100%`，网关**绝不**直接轮询 Google API。
5. **独立分身模式隔离红线**：
   - 使用 `--profile` / `--antigravity-data-dir` / `MGY_STRICT_DATA_DIR=1` 时，系统级凭据库切号仍强制禁用（fail-closed 返回 `COCKPIT_PROFILE_ISOLATED`）。

---

## 4. 常见问题排查

| 现象 / 报错 | 原因与处理建议 |
| :--- | :--- |
| 两者都装了，但重启后仍是 Cockpit Tools | 默认 `auto` 模式下固定优先级为 `Cockpit Tools > Power Tools`。请确认 `~/.multigravity/.env` 中写入了 `MGY_ACCOUNT_BACKEND=powertools` 并已重启网关，可用 `mgy cockpit status` 确认。 |
| 提示「未检测到 Power Tools 账号数据」 | 确认 `~/.gemini/antigravity/plugin_data/agy-powertools/accounts.json` 存在且为普通文件（不支持符号链接），且已在桌面端 Power Tools 中至少保存 1 个账号；若路径非默认，设置 `AGY_POWERTOOLS_DATA_DIR`。 |
| 提示「写入系统凭据库失败」（`KEYCHAIN_WRITE_FAILED`） | **macOS**：确认电脑已解锁登录钥匙串（无头 SSH 会话下钥匙串锁定时会拒绝访问）；**Linux**：确认已安装 `secret-tool` 且运行在已解锁密钥环的桌面会话中。 |
| 提示「桌面端 Power Tools 正在执行账号切换」 | Power Tools 桌面端刚发起切号且 `pendingSwitch` 仍在 5 分钟保护窗口内，等待其重启完成后再重试即可。 |
| 某个备用号未显示在移动端列表或提示已隔离/禁用 | 在 Power Tools 中被标记为 `disabled`、`quarantined` 或无有效凭据（`hasCredential: false`）的备用号会被自动过滤，防止误切或触发自动切号死循环；请在桌面端 Power Tools 中重新启用或重新登录该账号。 |
| 想切回 Cockpit Tools | 将 `~/.multigravity/.env` 中的 `MGY_ACCOUNT_BACKEND` 删除（恢复 `auto`）或改为 `MGY_ACCOUNT_BACKEND=cockpit`，然后重启 `mgy`。 |
