# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <b>简体中文</b> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**离开电脑，也能用手机接着处理 Antigravity 的任务。**

Multigravity 是独立开发、采用 MIT 许可的 Google Antigravity（反重力 IDE）开源免费全端伴侣，可替代官方网页 Remote Control，原生支持 iOS（App Store）/ iPadOS / Apple Watch / Android（Google Play & 签名 APK）/ Web。用手机查看代码改动，在锁屏或 Apple Watch 上审批命令，也能通过小组件查看 5 小时和每周额度。

**iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / 正式版 v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/zh.html) · [素材库](https://github.com/GHSaiMo/multigravity-media-kit)

> 还没有主机？打开手机 App 的离线演示即可试用。

<p align="center">
  <img src="images/zh/hero.jpg" alt="Multigravity —— Google Antigravity 的原生移动伴侣" width="760" />
</p>

## ⚡ 极速开始

**1.** 让电脑或服务器保持在线，打开 Antigravity 桌面应用并登录。无桌面环境时请先启动 CLI 服务，仅打开 `agy` 交互界面还不够。 [Antigravity CLI](docs/agy_cli_guide.md)

**2.** 任选一种方式安装网关，前台运行 `mgy` 并保持窗口开启。已有服务在运行时直接配对，避免重复启动。

- **发给电脑 AI 一键安装网关（推荐）** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
请读取 https://multigravity.app/install.md 并在这台电脑上安装和配置 Multigravity (mgy) 为后台常驻服务，然后生成配对二维码或链接让我连接手机。
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- 可选 · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- 可选 · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** 用 App 扫码，或在浏览器打开网关显示的地址。首次前台启动且没有已配对设备时会显示二维码。二维码过期、未显示或网关已作为服务运行时，在主机执行 `mgy service status` 检查状态，再执行 `mgy pair`。

连上预期的主机后，试着打开一条会话。列表为空时先检查工作区、登录账号和连接状态。配对码默认 5 分钟内一次有效，二维码和链接只给自己的设备使用。

> 日常配对无需在手机输入 Google 密码。经中继传输的会话在设备与自己的网关之间端到端加密。 [安全](SECURITY.md) · [隐私](PRIVACY.md)

## ✨ 重点特性

Multigravity 通过局域网、Tailscale、IPv6 或可自建的中继访问自己的工作区。支持 PTY 终端、Git 提交与推送、全双工语音和灵动岛，界面与通知支持 20 种语言。

https://github.com/user-attachments/assets/dc8c53d1-d073-4f67-8588-2b6677cc88f5

<details>
<summary>界面截图</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_01_home_apns.jpg" alt="全局视野与原生 APNs 推送" /><br/><b>全局视野与推送</b><br/><sub>原生 APNs 审批推送、状态徽标、后台任务与 5h 额度条</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_02_island_widget.jpg" alt="灵动岛与主屏 4x4 大组件" /><br/><b>灵动岛与主屏组件</b><br/><sub>紧凑灵动岛进度提醒 + 主屏 4×4 额度与活跃对话小组件</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_03_island_approval.jpg" alt="灵动岛展开一键审批" /><br/><b>灵动岛一键审批</b><br/><sub>长按展开灵动岛，离席无需开 App 直接允许或拒绝高危命令</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_04_lockscreen_live.jpg" alt="锁屏实时活动与推送" /><br/><b>锁屏实时活动</b><br/><sub>锁屏卡片实时追踪步骤与交互审批，与原生 APNs 推送联动</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_05_quota_accounts.jpg" alt="实时配额与账号切换" /><br/><b>账户与配额看板</b><br/><sub>5h / 每周额度均速刻度、Ultra / Pro / Free 本人账号手动切换</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_06_token_history.jpg" alt="Token 历史 20 周热力图" /><br/><b>Token 历史热力图</b><br/><sub>20 周活跃密度、缓存命中率与 Gemini 4 Neon 等各模型消耗明细</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_07_model_picker.jpg" alt="Gemini 4 Neon 双列选档" /><br/><b>双列模型选档</b><br/><sub>滑动直选 Gemini 4 Neon (Extra/High)、Orchestrator 与 Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_08_cmd_approval.jpg" alt="高危生产命令安全审批" /><br/><b>高危命令安全门禁</b><br/><sub>只读预检摘要 + 完整命令预览，细粒度授权或拒绝执行</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_09_swarm_hive.jpg" alt="Swarm 多智能体像素蜂巢拓扑" /><br/><b>Swarm 蜂群拓扑</b><br/><sub>桌面级 `/teamwork` 蜂巢视图、像素蜜蜂分工与协作板回放</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_10_plan_mermaid.jpg" alt="方案预览、Mermaid 与一键 Proceed" /><br/><b>方案与架构放行</b><br/><sub>离线 Mermaid 架构图与实施计划同屏预览，一键 Proceed</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_11_workflow_subagents.jpg" alt="动态多智能体工作流" /><br/><b>并行子代理工作流</b><br/><sub>并发 Sub-Agents 状态网格、进度追踪与独立会话穿透查看</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh/screen_12_changes_diff.jpg" alt="会话改动 Diff 审查" /><br/><b>代码改动审查</b><br/><sub>紧凑文件改动列表、增删行数统计与行级代码 Diff 直览</sub></td>
  </tr>
</table>

> 界面截图 · Demo Mode · Multigravity v1.3.0 · Antigravity 2.36.0

### 📱 iPhone Duo 折叠形态原生适配

针对 **iPhone Duo** 折叠形态与 iOS 27.1+ 特性做了全栈原生适配：合盖外屏自动启用侧边竖向工具栏与居中聊天标题；展开 180° 切换 342pt 比例双栏工作台并统一顶部导航；**Book 90° 半折姿态**基于 `ReservedRegion (.division)` 自动将分栏边界精准对齐物理折痕，同时通过 `ChatSessionStore` 在折叠 / 展开 / 旋转全过程中零中断保留活跃会话流与草稿状态。

<p align="center">
  <img src="images/zh/duo_showcase.jpg" alt="Multigravity for iPhone Duo —— 合盖竖轨与 Book 姿态物理折痕对齐双栏协同" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/zh/duo_01_inner_workflow.jpg" alt="iPhone Duo 展开双栏并发子代理工作流" /><br/><b>展开双栏 · 并行子代理</b><br/><sub>342pt 比例侧栏 + 统一顶栏，左览全局会话与 5h 配额、右控并行 Sub-Agents</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/zh/duo_02_inner_mermaid.jpg" alt="iPhone Duo 展开双栏离线 Mermaid 架构图与一键 Proceed" /><br/><b>展开双栏 · Mermaid 方案放行</b><br/><sub>宽幅内屏原生渲染离线暗黑 Mermaid 拓扑与指标表，审定后一键 Proceed</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/zh/duo_03_inner_step_plan.jpg" alt="iPhone Duo 展开双栏步骤清单卡与实时聚焦计时器" /><br/><b>展开双栏 · 步骤清单与计时</b><br/><sub>桌面 1:1 实时步骤清单、聚焦耗时计时与后台守护任务双栏同屏尽览</sub></td>
  </tr>
</table>

</details>

<details>
<summary>更多功能</summary>

- **双态新对话启动台（New Chat Launchpad）与跨设备快捷方式**：支持聚焦精简态 ↔ 探索展开态平滑切换，一键发起高频斜杠指令、提示词模板与工作流并支持自定义置顶和跨设备同步；支持**按账号同步主/副模型偏好**与一键快切。
- **桌面级步骤计划卡片、离线 KaTeX 数学公式与按需全屏输入**：四端原生复刻步骤计划卡片（Step Plan Card）、默认折叠思考过程的 `Working` 进度行、**非破坏性按需全屏输入框**、**会话排序模式**、**手动滚动暂停自动跟随**、**全量会话轮次大纲、尾部窗口磁盘缓存**与超 64 MiB 大轨迹流式解码；支持 180+ 语言离线高亮、高对比浅色行内代码（`#D97706`）、词级行内代码 Diff、**全端离线 KaTeX（含 `mhchem` 化学式与本地字体）**、离线 Mermaid 自动修复、**双级高清图**、**可交互 HTML 产物预览卡片**、全主题 Token 注入的 **MCP Apps (`ui://`) / Generative UI** 及高密度 PDF 懒加载预览。
- **原生交互卡片、单会话权限覆盖与高危 Diff 预检**：完整支持多选与多题决策（`ask_question`）、带摘要头与可折叠 Diff 预览的高危命令审批、**Agent Inbox 审批置顶**、限定范围写入审批、**单会话权限模式覆盖**（`Review` / `Auto` / `Turbo`，点按循环 + 上滑选单）、插件权限撤销以及未信任工作区一键授信。
- **方案放行、`/btw` 内收抽屉、多斜杠指令与会话归档**：支持一键 `Proceed` 推进、**会话归档/取消归档**、Fork/Worktree 分叉、代码回滚、单条消息组合**多条有序 `/slash` 指令**；重构 **`/btw` 旁路内收抽屉与完整树形连线**并支持一键回插主对话；点击 `/skill` 徽章直达 `SKILL.md` 预览。
- **动态工作流全生命周期 (`run_workflow`)**：内置常用模板快捷发起，精准拦截 Python 编排脚本并弹出安全审批卡，实时展示阶段流水线、按分组呈现且解析**真实运行模型**的并发子智能体网格、终端日志与 JSON 产物；单子代理运行时点击浮条即可一步直达详情。
- **蜂群看板与实时终端**：桌面级复刻蜂群协作板（`/swarm`），支持协作板分页、**完整 Markdown 嵌套列表与悬浮回底按钮**、**运行中 Swarm 蜂群置顶 + 像素蜜蜂动态标识**；原生接入 PTY 终端 WebSocket 实时交互流、MCP Server 开关热刷新、Agent Memories 增删改查与浏览器子智能体跳过/加白控制。
- **桌面级定时任务与后台任务中心**：三端支持**用 Prompt 创建定时任务**、详情查看、完整编辑、立即运行与启停 Automations（触发提示词气泡默认折叠且支持点按展开），跨会话监控全局后台任务并实时查看终端日志 Tail。
- **实时语音通话、听写与朗读**：四端支持 Antigravity 全双工实时语音协议（iOS 启用硬件级回声消除 AEC），支持原生流式语音听写（Dictation）、回答语音朗读（Narration）、实时字幕、打断与倍速播放。
- **实时上下文水位拆解、Token 汇总与速率**：聊天顶栏实时展示上下文占用圆环、**上下文占用分布拆解（Context Breakdown）与 Top 3 步骤直跳定位**、会话 Token 汇总、压缩阈值提示及 `TTFT / TPS` 吐字速率，遇到上下文溢出自动升级为带「一键压缩 `/compact`」和「开启新会话」的救援卡片。
- **全尺寸额度与活跃对话小组件 & CarPlay 实时步骤（iOS）**：内置全套尺寸锁屏与桌面额度小组件（`Inline` / `Circular` / `Rectangular` / `Small`～`ExtraLarge`）及 **`AgentStatusWidget` 活跃对话监控小组件**（`Small`～`Large`），覆盖 iPhone、iPad、StandBy、iOS 26 CarPlay 与 Mac 桌面，支持 5h/7d 双窗走秒倒计时、一键轻刷与多会话审批总览；CarPlay 仪表盘与 Apple Watch 智能叠放同步支持两段式高对比实时步骤卡片。
- **代码与工作区管理直达**：支持首页按项目 / Chat 原地筛选、新建本地工作区、**带本机目录选择器、原地新建文件夹与异步进度的 GitHub 仓库克隆**、会话全文秒搜（SQLite FTS5）、导出 Markdown、查看 `Changes` Diff、带短时缓存提速的原生 `Commit & Push` 与分支管理；会话列表与气泡自动关联 **GitHub PR 实时状态胶囊与详情弹窗**，同时支持 `/slash` 斜杠命令、交互提示与手势指南及 MCP/技能健康看板。
- **跨端游标与物理外设**：Follow-Me 游标引擎智能仲裁桌面与移动端活跃会话；支持 `integrations/yoooclaw/` 随身硬件按键语音直连注入活跃会话。

</details>

## 📊 Multigravity iOS / Android Google Antigravity 5 小时与每周额度小组件（桌面与锁屏）

Multigravity 原生提供 **iOS**（WidgetKit：锁屏单行/圆形/矩形、桌面 Small–ExtraLarge、待机显示 StandBy、iPad、CarPlay 与 Apple Watch 表盘组件）与 **Android**（桌面小组件）双端额度监控：

- **5 小时滚动窗与每周额度同屏直看：** 实时展示 Gemini 与 Claude 额度池剩余百分比、走秒级重置倒计时与消耗速率配速指针，离席也能避开突发限流。
- **主动预警推送：** 支持低额度预警（默认 `≤20%` 警告、`≤5%` 危急并附 60 分钟耗尽预计时间）、官方提前重置提醒与 Prompt Cache 命中率波动提示。
- **本地直连架构：** 日常聊天、审批与 5h/7d 额度小组件均由本机 `mgy` 网关直连已登录的桌面 Antigravity（支持局域网、Tailscale、IPv6 或 `mgy-e2ee-v1` 端到端加密中继），手机端无需登录 Google 账号。 [5h/7d 额度小组件与审批指南](https://multigravity.app/zh-quota-widget.html) · [安全与加密架构](https://multigravity.app/zh-security.html)

## 🔔 Multigravity 手机远程审批 Google Antigravity 终端命令（灵动岛不断连）与 `/swarm` 监控

离开工位时无需打开远程桌面（VNC/RDP）或手机 SSH/tmux，即可在 **iPhone、iPad、Apple Watch 和 Android** 上实现终端命令远程审批、切后台不断连推送与 `/swarm` 多智能体监控：

- **锁屏、灵动岛（Dynamic Island）与手表一键审批终端命令：** Agent 执行高危终端命令、修改文件或等待计划确认时，通过 APNs/FCM 立即推送到锁屏与灵动岛实时活动，切到微信或锁屏不中断任务，预览命令与代码 Diff 后一键批准或拒绝。
- **原生 `/swarm` 蜂巢多智能体看板（iPad 双栏分屏）：** 直观查看协调器与各并行子智能体状态（`working` / `waiting` / `stopped`）、真实模型标识（Gemini 4 Neon / Hydrogen / Carbon / Claude），点击任意节点穿透查看完整对话轨迹。
- **防休眠与断网重连：** 内置 Host Sleep Guard 防止电脑空闲休眠（屏幕可正常熄灭），配合局域网/公网自动切换与 `mgy-e2ee-v1` 端到端加密中继，通勤切换 Wi-Fi/5G 仍稳定续接。 [`/swarm` 监控与锁屏审批指南](https://multigravity.app/zh-swarm-mobile.html) · [官方 App / Remote Control 对比指南](https://multigravity.app/zh-mobile-guide.html)

## ❓ 常见问题（FAQ）

**电脑关机后还能继续吗？**

访问本地工作区需要主机在线。Google Remote Agents 可以在电脑关机后继续在云端执行任务。Google Remote Control 通过加密的 WebRTC 直连或中继到在线主机。 [Remote Control](https://antigravity.google/docs/remote-control/)

**手机需要登录 Google 吗？**

用自己的网关配对即可。可选的账号切换会按需读取本机 OAuth 凭据，可能联系 Google 刷新凭据并重启 Antigravity。模型请求可能由所选服务商处理。

开启系统通知后，推送中继会短暂处理通知内容，再交给 Apple 或 Google 投递。严格脱敏默认关闭，可设置 `MGY_PUSH_REDACT=1` 或关闭推送。外部 AI 和 Webhook 按配置接收相应内容。 [安全](SECURITY.md) · [隐私](PRIVACY.md)

**为什么在外面发不了 100 MiB 的视频？**

直连网关默认每个文件最多 200 MiB，可在网关配置。经中继时单文件上限为 64 MiB，配置更低时取较低值。客户端、文件类型和上游服务还可能有额外限制。

**正式版和测试版怎么选？**

日常使用优先选正式版。滚动测试版以 Beta 页当次附件为准。iOS 测试优先用 TestFlight，可用构建以所在测试组为准。 [正式版](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · 仅当 Beta 页的 Assets 列出 `*-unsigned.ipa` 时才有自签包。自签版无法使用官方 APNs 推送和远程实时活动更新。
- **Android** · Google Play 版通过商店更新，使用系统相册和标准 FCM 通知。Direct 直装版支持应用内更新、内联相册和 dataSync 前台服务。Beta APK 属于 Direct。两版包名独立，同渠道、签名一致且版本号允许时才能覆盖安装。 从 Direct v1.2.6 及更早版本迁移时，旧签名不兼容，请先备份，再卸载重装一次。
- **Beta** · 可选的 5 小时额度预热默认关闭，开启后会主动发起请求，可能消耗额度。

## Google Antigravity 官方 App / 网页 Remote Control vs Multigravity（iOS / 安卓）

以下比较原生移动端。实际可用性还取决于网络、商店地区和组织授权。 · 2026-12-26

| 对比项 | Google Antigravity Mobile（官方） | Multigravity（免费 · MIT 原生） |
| :--- | :--- | :--- |
| **支持系统与设备** | iOS / iPadOS 26+ · Android 14+（手机、折叠屏、平板；跟随设备语言） | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA（20 种语言） |
| **远程操作与审批** | 审批、Android 通知内回复、差异、localhost 预览、语音听写与 Swarm；电脑关机可走云端 Remote Agents | APNs / FCM 锁屏与灵动岛一键审批、Apple Watch 二步审批、代码差异、localhost 预览与 `/swarm` 蜂群看板 |
| **额度与本地工具链** | [Google 官方文档](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | 5h / 周额度桌面与锁屏小组件（当前账号本地直读、备用账号按需刷新、自动切号默认关闭）、定时发送、PTY 终端、Git Commit / Push 与实时语音 |
| **连接方式与地区限制** | Google 云端 / 加密 WebRTC；EEA、英国、瑞士受限，暂不支持 Gemini Enterprise | 本地 `mgy` 网关（LAN / Tailscale / IPv6 / `mgy-e2ee-v1` 或自建中继）；无地区与 Enterprise 限制（[完整对比](https://multigravity.app/zh-mobile-guide.html)） |

Google 原生移动端在欧洲经济区、英国和瑞士受限，暂不支持 Gemini Enterprise。符合条件的 Gemini Team 和按量付费 Workspace 账号可能需要管理员启用。网页版另有适用条件。 [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ 常用 CLI 与配置

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[正式版 · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [安装与排障](docs/installation_and_testing_guide.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

独立安装用 `mgy update` 获取更新的正式版，用 `mgy update --beta` 获取测试版。高版本 Beta 不会自动降级，建议等更新的正式版。手动回退前先备份并核对配置兼容性。Homebrew 用户用 `brew upgrade mgy`，WinGet 用户用 `winget upgrade GHSaiMo.Multigravity`。

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ 架构概览</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

默认中继无需手动配置 cloudflared，安装脚本可能下载它作为备用。

```bash
mgy service install  # 注册开机自动接管后台守护 (Windows 任务计划 / macOS launchd / Linux systemd)
mgy service status   # 查看后台自启服务状态与日志 (支持 start / stop / restart / logs -f / uninstall)
mgy pair             # 申请新的 5 分钟有效配对二维码 (支持 -copy / -uri / -hub 签发 6 位 Hub 接入码)
mgy hub              # 启动多机聚合 Hub（启动自动扫描局域网 mgy，支持 -headless）
mgy hub pair <名>    # 通过 6 位确认码热接入局域网普通 mgy（亦可用 mgy hub scan 扫描）
mgy cockpit          # 配置 Cockpit 报表服务与 Token
mgy cloudflare       # 配置 Cloudflare 穿透隧道 (别名: mgy cf)
mgy list             # 查看已配对设备
mgy help             # 查看完整命令与启动参数
```

- **默认配置目录**：`~/.multigravity/.env`（自动兼容迁移旧版 `~/.antigravity-mobile/`）。
- **进阶文档**：完整目录见 [文档中心](docs/README.md)——含 [Antigravity CLI (`agy`) 接入与排查指南](docs/agy_cli_guide.md)、[自建中继节点（BYO-Relay）配置指南](docs/self_hosted_relay_guide.md)、[IPv6 直连配置指南](docs/ipv6_direct_guide.md)、[多机聚合 Hub 接入指南](docs/hub_guide.md)、[安装与运维指南](docs/installation_and_testing_guide.md)、[iOS 本地构建指南](docs/ios_build_guide.md) 与 [language_server RPC 说明](docs/ls_rpc_integration_notes.md)。

</details>

<details>
<summary>卸载</summary>

> **卸载** · 只取消开机服务用 `mgy service uninstall`，前台进程需另行停止。卸载脚本默认删除配置和配对记录，还可能停止其他 cloudflared 隧道。请先下载并审阅脚本。以下示例同时保留配置和 cloudflared。Homebrew 用 `brew uninstall mgy`，WinGet 用 `winget uninstall GHSaiMo.Multigravity`。

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## 源码构建与贡献

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [安全](SECURITY.md) · [隐私](PRIVACY.md)

使用匹配的 Go 工具链或启用自动选择。`make test` 覆盖 cmd 和 internal，`go test ./...` 还会运行 web 的 Go 测试。

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [素材库](https://github.com/GHSaiMo/multigravity-media-kit) · [微信](#wechat-group) · [QQ](#qq-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 社区生态

除官方精简的 `mgy` 命令行网关外，社区开发者也基于官方 [CLI v1 `--json` 协议](docs/cli_json_contract.md) 构建了独立开源的伴生工具：

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [Releases 下载](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [详细介绍 #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176)）  
  面向官方 `mgy` 网关的轻量图形托盘客户端（Tauri v2 + Rust + React），完整复用官方 `mgy` 可执行文件与 `~/.multigravity` 数据目录，不修改网关核心逻辑。支持系统托盘常驻（关窗自动释放 WebView）、无黑框托管与防孤儿进程、外部实例/后台服务一键接管、高清扫码配对与实时回执、在线/离线设备吊销、脱敏实时日志、白名单 `.env` 可视化编辑、官方 `mgy` 一键下载（SHA-256 校验）与代理/镜像加速；同步支持与 `mgy` 一致的 **20 种语言**界面与系统托盘（含阿拉伯语 / 希伯来语 RTL 排版）；提供 **Windows (x64)** 安装包/便携包、**macOS (Apple Silicon)** `.dmg` 及 **Linux (x64)** `.deb` / `.AppImage`。

> ℹ️ 上述项目由社区开发者独立维护，不属于本仓库官方发布产物；使用问题、功能建议或反馈请直接前往对应项目仓库提交 Issue。

---

<a id="wechat-group"></a>
<a id="qq-group"></a>
## 💬 微信 / QQ 用户群

欢迎加入 **mgy 中文用户交流群**，交流使用心得、反馈建议或第一时间获取版本更新动态（微信优先扫码添加好友，**添加好友时备注 `mgy` 拉群**；如该微信添加不上，可展开下方备用微信二维码；QQ 群二维码永久有效，也可直接搜索群号 **`818276086`** 或点击 [一键加群](https://qm.qq.com/q/jBDwP8HVa8)）：

<table>
  <tr>
    <td align="center" valign="top" width="50%">
      <img src="images/wechat_group.jpg" alt="Multigravity 微信用户群二维码（添加好友时备注 mgy 拉群）" width="260" /><br/>
      <b>微信用户群</b><br/>
      <sub>优先扫码添加好友，添加好友时备注 <b>mgy</b> 拉群</sub>
      <details>
        <summary>添加不上？点此展开备用微信二维码</summary>
        <p align="center">
          <img src="images/wechat_group_backup.jpg" alt="Multigravity 微信用户群备用二维码（添加好友时备注 mgy 拉群）" width="260" /><br/>
          <sub>若上方微信添加不上，可扫码添加备用微信，备注 <b>mgy</b> 拉群</sub>
        </p>
      </details>
    </td>
    <td align="center" valign="top" width="50%">
      <img src="images/qq_group.jpg" alt="Multigravity QQ 用户群二维码（群号 818276086）" width="260" /><br/>
      <b>QQ 用户群 · <code>818276086</code></b><br/>
      <sub>QQ 扫一扫加入（永久有效 · <a href="https://qm.qq.com/q/jBDwP8HVa8">点击直达加群</a>）</sub>
    </td>
  </tr>
</table>

---

<a id="sponsor"></a>
## ☕ 赞助与支持

**Multigravity** 坚持免费开源、无广告且核心功能不设付费墙。如果它确实提升了你的日常开发效率，欢迎通过 **Ko-fi**（海外推荐，支持 PayPal / Visa / Mastercard，0% 平台抽成）或 **爱发电**（国内推荐，支持微信 / 支付宝）请作者喝杯咖啡——所有赞赏将优先用于分摊以下长期运维开支：

- 🌐 **全球多节点零知识中继池 (`mgy-relay`)** 与服务器带宽费用
- 🔔 **APNs / 推送服务**、Cloudflare 基础设施与官网域名运维
- 🍎 **Apple Developer 开发者年费**（用于 iOS App Store 正式分发与 TestFlight 公测）

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Support_Multigravity-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="在 Ko-fi 支持 Multigravity" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/%E7%88%B1%E5%8F%91%E7%94%B5_Afdian-%E6%94%AF%E6%8C%81_Multigravity-5E5CE6?style=for-the-badge" alt="在爱发电支持 Multigravity" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 致谢

Multigravity 从最初的灵感萌芽到如今的全端成型，离不开以下社区与伙伴的启发、陪伴与贡献：

- **[@k7airos](https://github.com/k7airos)（阿康 · 早早集市群主）**：感谢阿康搭建并维系的「早早集市」技术社区——2026 年 9 月，Multigravity 正是在群内围绕 Antigravity 与 AI 工具的日常交流中萌生想法、手搓出首个原生原型并完成首次开源，也在这里迎来了最早一批试用者与网络穿透方案的碰撞讨论；阿康本人还提交了本仓库的首个社区 PR（[#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)），修复了 iOS 蜂窝网络下自动切换 Tailscale/VPN 端点的关键路由问题。
- **[@tuzkil](https://github.com/tuzkil)（BBB）**：早期核心体验与支持者，贡献了推送通知 E2EE 以及多节点聚合网关（`mgy hub`）的核心设计思路，并深度参与了 Hub 架构与安全边界的审计反馈（[#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)）。
- **[@SKBL5694](https://github.com/SKBL5694)（白头像）**：早期核心体验与支持者（自仓库 [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2) 号 PR 起持续共建），在高频真实使用中输出了大量跨端深度问题定位（[#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)），并主导贡献了长会话打字卡顿根治、压缩后上下文恢复（Post-Compact Rehydration）增强与项目级过滤、只读 Lifecycle Hooks 检查器，以及 iOS 通知权限同步与灵动岛僵尸卡片治理等关键稳定性改进（[#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4)、[#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100)、[#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220)、[#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222)、[#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) 等）。
- **[@iamtmac](https://github.com/iamtmac)（39）**：早期核心体验与支持者，早在 2026 年 11 月即参与真实环境排障并贡献了插件 Tab 兼容性修复与 Cockpit Tools v1.4 SQLite 账号索引适配（[#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5)、[#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)），后续又持续深入底层，集中修复了 Hub 并发竞态与节点 IP 迁移覆盖、Relay 探测排序、额度面板缓存一致性、Inspector 进程失活判定及 Windows 日志轮转等一系列高价值边界问题（[#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)）。
- **[@Miles0liu](https://github.com/Miles0liu)（白牙）**：核心开源贡献者，对 Multigravity 全端演进尤其是 **iOS 前端交互与细节打磨** 做出了大量贡献——涵盖毛玻璃原地全屏输入框、光标级 `@` 提及与防误触停止保护、底部回弹与滚动定位修复、单会话权限模式覆盖、按需展开步骤/思考翻译、120Hz 左滑精确时间轨与 AI 回复耗时、会话拖拽排序，以及 iOS 18+ 向下兼容、`@Observable` 渲染优化与自签名工程支持；同时深度参与了跨端漫游草稿引擎、自定义 AI 助手 API、Desktop/Web 工作台本地化与 Go 网关并发安全及性能加固。

同样衷心感谢每一位为 Multigravity 提交代码、反馈问题、完善多语言文档或在社区分享经验的 **[全体开源贡献者](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**——正是大家的共同参与，让这个项目持续打磨、不断成长。

---

## 📄 开源许可证

本项目基于 [MIT License](LICENSE) 协议开源。欢迎提交 Issue 与 Pull Request！
