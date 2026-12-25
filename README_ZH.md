# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <b>简体中文</b> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **面向 Google Antigravity（反重力 IDE / CLI）的 MIT 开源免费全栈原生手机端伴侣（iOS / Android / Web）。**  
> 随时随地，在 iPhone、iPhone Duo、iPad、Android 或手机浏览器上实时对话、审批决策、调度多智能体工作流，并掌握上下文水位与配额消耗——电脑连外网时手机在国内**免代理直连**、**电脑切号手机免跟随切号**。  
> ✨ **核心亮点**：原生 **iOS / Android 5 小时与每周额度桌面小组件**、**灵动岛与锁屏一键审批**、**独立 Apple Watch 伴侣（`v1.3.9`）**，以及**手机端 localhost 前端实时预览与网页元素拾取** —— MIT 开源免费、20 语原生界面。  
> 🔒 **本机官方直连 · 零凭据提取**：本地 Go 网关通过官方本地 **ConnectRPC** 协议直连你电脑上运行的正版 Antigravity，**绝不提取 Google OAuth 凭据、非第三方 API 转发、不做账号池轮询**；远程链路强制 `mgy-e2ee-v1` 零知识端到端加密，可选多账号备用额度仅按需懒加载、不后台轮询。  
> 
> *代码仓库保持为 `antigravity-mobile`，产品对外正式品牌命名为 **Multigravity**，全局命令行工具为 **`mgy`**。*

[![Release](https://img.shields.io/github/v/release/GHSaiMo/antigravity-mobile?color=blue&style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Beta Channel](https://img.shields.io/badge/Beta%20Channel-Pre--release-F59E0B?style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
[![App Store](https://img.shields.io/badge/App%20Store-iOS%20Official-0D96F6?style=flat-square&logo=apple&logoColor=white)](https://apps.apple.com/app/id6835508934)
[![TestFlight](https://img.shields.io/badge/TestFlight-Public%20Beta-007AFF?style=flat-square&logo=apple&logoColor=white)](https://testflight.apple.com/join/YM7f4aSK)
[![Google Play](https://img.shields.io/badge/Google%20Play-Android%20Official-0F766E?style=flat-square&logo=googleplay&logoColor=white)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)
[![Android](https://img.shields.io/badge/Android-APK%20Direct%20Install-3DDC84?style=flat-square&logo=android&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20NAS-FCC624?style=flat-square&logo=linux&logoColor=black)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%2B%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D6?style=flat-square&logo=windows&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Kotlin](https://img.shields.io/badge/Kotlin-2.2+-7F52FF?style=flat-square&logo=kotlin&logoColor=white)](https://kotlinlang.org)
[![Swift](https://img.shields.io/badge/Swift-6.0-F05138?style=flat-square&logo=swift&logoColor=white)](https://swift.org)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![X](https://img.shields.io/badge/X-@MultigravityApp-000000?style=flat-square&logo=x&logoColor=white)](https://x.com/MultigravityApp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/zh/hero.jpg" alt="Multigravity —— Google Antigravity 的原生移动伴侣" width="760" />
</p>

<p align="center">
  🌐 <b>官网</b>：<a href="https://multigravity.app/zh.html">multigravity.app/zh.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>：<a href="https://apps.apple.com/app/id6835508934">iOS 正式版下载</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>：<a href="https://testflight.apple.com/join/YM7f4aSK">公开测试通道</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>：<a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Android 正式版下载</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">最新版 v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">测试版通道 (Beta)</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">微信 / QQ 用户群</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">赞助支持</a>
</p>

> 🎉 **反重力智能体移动伴侣 iOS 版现已正式上架 Apple App Store！**  
> 无需本地编译或自签，直接前往 **[App Store 下载 Multigravity](https://apps.apple.com/app/id6835508934)**（支持美区等海外 174 地区，中文系统自动展示简体中文介绍与展示图，并内置零配置**离线演示模式**）；想抢先体验最新公测版也可加入 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)**。

https://github.com/user-attachments/assets/4efff5ed-fe08-47ca-a999-93bfef2e124a

---

## ⚡ 极速开始

### 1. 安装桌面 / 服务器网关 (`mgy`)

支持 **macOS (Apple Silicon / Intel)**、**Linux (x86_64 / NAS / 无头服务器)** 与 **Windows (x86_64)**，安装/卸载脚本支持中/英/日三语自适应，自动探测本地代理并按网络环境智能切换直连或镜像加速节点：

**macOS / Linux / Windows (Git Bash)：**
```bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Homebrew（macOS / Linux）：**
```bash
brew install GHSaiMo/tap/mgy
```

**Windows (PowerShell)：**
```powershell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**让 AI Agent 帮你自动安装（Antigravity / Claude Code / Cursor / Codex）：**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>也可直接使用仓库内置 Skill：[`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🌐 海外或已配置终端代理用户（GitHub 官方源）</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **偏好图形界面 / 系统托盘？** 可选社区独立维护的开源桌面伴侣 **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（支持 Windows / macOS / Linux，20 语原生界面，无黑框托管官方 `mgy`，[查看介绍](#community-ecosystem)）。

### 2. 安装或打开移动端 / 网页端
- **iOS**：🎉 现已正式上架 Apple App Store，直接前往 **[App Store 下载 Multigravity](https://apps.apple.com/app/id6835508934)** 一键安装（支持简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu 20 语原生界面），也可通过 **[TestFlight 公开测试](https://testflight.apple.com/join/YM7f4aSK)** 抢先体验，或从 [Beta 测试版通道](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 下载最新 `Multigravity-*-unsigned.ipa` 自签侧载（正式版不再附带未签名 IPA；自行编译参考 [iOS 本地构建与真机调试指南](docs/ios_build_guide.md)）。
- **Android**：🎉 现已正式上架 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**（`v1.3.9`，覆盖海外 177 个国家/地区，内置离线演示模式）；国内或无 Play 环境可直接前往 [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) 直接下载安装 `Multigravity-v1.3.9.apk`（启用独立私有签名并内置 SHA-256 校验应用内检查更新，支持「设置 → 关于 → 版本」一键覆盖升级及 [Obtainium](https://github.com/ImranR98/Obtainium) 订阅；仅 `v1.2.6` 及更早老版本首次升级需先卸载旧版再安装一次）。
- **PC 网页工作台 / 手机 PWA**：无需安装 App，浏览器直接访问控制台显示的永久专属子域名（`https://<8位ID>.multigravity.app`）即可在 PC 使用完整**桌面工作台（非 PWA）**或在手机浏览器添加到主屏幕（`/?view=pwa`），全程端到端加密且切节点免重配。
- **🧪 常驻测试版通道（尝鲜 / 自签）**：访问永久入口 **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** 获取最新预览版网关、同私钥签名的 Android 测试版 APK 及 **iOS 未签名 IPA**；桌面网关也可执行 `mgy update --beta`（或首次安装 `MGY_CHANNEL=beta curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash`）追踪测试版，正式版用户完全不受影响，运行 `mgy update` 即可随时切回正式版。

### 3. 启动并扫码配对
```bash
mgy
```
网关前台启动后自动接入全球多地域 E2EE 中继节点池（**免下载 `cloudflared`**），并在控制台显示你的**永久专属公网子域名（`https://<8位ID>.multigravity.app`）**与一次性配对二维码，手机扫码或 PC 浏览器输入配对码即可秒连。

- **添加第 2 台及更多主机（含无头 Linux 服务器）**：在另一台电脑运行 `mgy`（或通过 SSH 执行 `mgy pair -uri` 输出纯单行 `agy://pair?...` 链接）后，在手机 App 会话列表**长按顶部 `Multigravity` 标题**呼出主机选择器并点**「添加主机」**——扫码、点底部**「手动输入或粘贴配对链接」**一键导入 `agy://pair?...`，或直接打开该深链即可追加配对，无需先解绑当前主机。

---

## 🖼️ 界面一览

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

> 以上截图均来自客户端内置**离线演示模式**（v1.3.0 原生深色中文界面，完整对齐 Antigravity 2.36.0 真实协议与系统级灵动岛 / 锁屏实时活动 / 主屏小组件），下载后未配对即可零配置直接体验。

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

---

## ✨ 重点特性

### 1. 全端一致的实时流式体验、新对话启动台与智能辅助套件
- **四端全覆盖、20 语原生适配与一机多主机**：原生 **iOS**（SwiftUI / Swift 6，含 **iPhone Duo** 折叠屏与主屏快捷操作）、原生 **Android**（Jetpack Compose Material 3）、零构建嵌入式 **PWA Web** 与**桌面工作台（`/`）**，全端支持**简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu** 20 语自适应（其他语种干净降级英文），支持**解耦多主机自由切换**（聊天标题左右轻扫切机、居中主机滑选器与后台主机审批微提醒）及「设置 → 关于 → 宿主机更新」远程一键自更新 `mgy` 网关。
- **双态新对话启动台（New Chat Launchpad）与跨设备快捷方式**：支持聚焦精简态 ↔ 探索展开态平滑切换，一键发起高频斜杠指令、提示词模板与工作流并支持自定义置顶和跨设备同步；支持**按账号同步主/副模型偏好**与一键快切。
- **智能辅助套件（AI Assist）**：通过本机 Antigravity 原生接口无状态执行（零额外会话、跨设备同步），并支持**自定义 API Key、网关 Provider 目录与远端 `/models` 实时拉取**；内置**智能翻译**（会话标题、大纲章节、**步骤/思考按展开懒翻译防 Token 暴涨**、实时状态与灵动岛，英文端默认关闭并支持多语目标动态适配）、**下一步提示词建议胶囊**（短按填入、长按 1.2 秒进度条防呆直发）与**长会话防失忆**（`/compact` 后原生 `PreInvocation` Hook 自动单次回灌上下文）。
- **桌面级步骤计划卡片、离线 KaTeX 数学公式与按需全屏输入**：四端原生复刻步骤计划卡片（Step Plan Card）、默认折叠思考过程的 `Working` 进度行、**非破坏性按需全屏输入框**、**会话排序模式**、**手动滚动暂停自动跟随**、**全量会话轮次大纲、尾部窗口磁盘缓存**与超 64 MiB 大轨迹流式解码；支持 180+ 语言离线高亮、高对比浅色行内代码（`#D97706`）、词级行内代码 Diff、**全端离线 KaTeX（含 `mhchem` 化学式与本地字体）**、离线 Mermaid 自动修复、**双级高清图**、**可交互 HTML 产物预览卡片**、全主题 Token 注入的 **MCP Apps (`ui://`) / Generative UI** 及高密度 PDF 懒加载预览。

### 2. 关键决策、Antigravity 2.36.0 原生能力与模型协同
- **原生交互卡片、单会话权限覆盖与高危 Diff 预检**：完整支持多选与多题决策（`ask_question`）、带摘要头与可折叠 Diff 预览的高危命令审批、**Agent Inbox 审批置顶**、限定范围写入审批、**单会话权限模式覆盖**（`Review` / `Auto` / `Turbo`，点按循环 + 上滑选单）、插件权限撤销以及未信任工作区一键授信。
- **全面对齐 Antigravity 2.36.0 原生生态**：原生支持 **Gemini 4 Neon**（含 `XHigh` 思考档）、收入子菜单的 **Orchestrator (Neon / Carbon / Argon)**、Hydrogen / Carbon / Claude 5.5 全系模型与选择器内直览池配额；完整支持 **浏览器实时预览（Live View）与触控接管**、**远程 SSH 主机管理**、**插件市场检索安装与 Plugin/MCP OAuth 闭环**、工作区代码/文件搜索、产物历史快照、Worktree PR 与 `agy CLI` 语音中继状态自动识别。
- **方案放行、`/btw` 内收抽屉、多斜杠指令与会话归档**：支持一键 `Proceed` 推进、**会话归档/取消归档**、Fork/Worktree 分叉、代码回滚、单条消息组合**多条有序 `/slash` 指令**；重构 **`/btw` 旁路内收抽屉与完整树形连线**并支持一键回插主对话；点击 `/skill` 徽章直达 `SKILL.md` 预览。

### 3. 多智能体工作流、蜂群看板、终端与自动化
- **动态工作流全生命周期 (`run_workflow`)**：内置常用模板快捷发起，精准拦截 Python 编排脚本并弹出安全审批卡，实时展示阶段流水线、按分组呈现且解析**真实运行模型**的并发子智能体网格、终端日志与 JSON 产物；单子代理运行时点击浮条即可一步直达详情。
- **蜂群看板与实时终端**：桌面级复刻蜂群协作板（`/swarm`），支持协作板分页、**完整 Markdown 嵌套列表与悬浮回底按钮**、**运行中 Swarm 蜂群置顶 + 像素蜜蜂动态标识**；原生接入 PTY 终端 WebSocket 实时交互流、MCP Server 开关热刷新、Agent Memories 增删改查与浏览器子智能体跳过/加白控制。
- **桌面级定时任务与后台任务中心**：三端支持**用 Prompt 创建定时任务**、详情查看、完整编辑、立即运行与启停 Automations（触发提示词气泡默认折叠且支持点按展开），跨会话监控全局后台任务并实时查看终端日志 Tail。

### 4. 全双工实时语音与多模态交互
- **实时语音通话、听写与朗读**：四端支持 Antigravity 全双工实时语音协议（iOS 启用硬件级回声消除 AEC），支持原生流式语音听写（Dictation）、回答语音朗读（Narration）、实时字幕、打断与倍速播放。
- **多模态输入与产出**：支持 `@` 上下文提及、微信式相册切换器与**横向滑动多选（含边缘自动滚动）**、音视频（`≤200MB`，含 `.amr` 语音）与常规文件（`≤50MB`）的 **E2EE `req-bin2` 流式进度上传与幂等重试**、**微信聊天记录 ZIP 智能识别、离线归档缓存与原生排版预览**、双端统一长按自由选词浮层、iOS 文稿扫描、AI 生图与 7 款精选皮肤（含 Solarized Light、Nord 等桌面配色）长图海报分享。

### 5. 上下文水位拆解与配额仪表盘
- **实时上下文水位拆解、Token 汇总与速率**：聊天顶栏实时展示上下文占用圆环、**上下文占用分布拆解（Context Breakdown）与 Top 3 步骤直跳定位**、会话 Token 汇总、压缩阈值提示及 `TTFT / TPS` 吐字速率，遇到上下文溢出自动升级为带「一键压缩 `/compact`」和「开启新会话」的救援卡片。
- **低风控配额刷新、备用重置额度、经典名著彩蛋与可滑动 Token 三视图图表**：实时监控 Claude / Gemini（5h & Weekly）及 Argon 额度并展示只读**备用重置额度（Banked Quota Resets）**；主号全程直读本地 LS，备用号零后台轮询、按需 10 分钟冷却懒加载（优先经 **Cockpit Tools v1.5+** 本地 WebSocket）；支持**手动切换本人名下账号**（不做账号池轮询）、动态模型定价与配额预估；内置支持满 1 小时自动刷新的可滑动 **Token 历史三视图轮播**（近 14 天每日柱状图、模型累计占比与 20 周热力图）、**五语全球经典名著 Token 消耗彩蛋**与成本报告海报分享。
- **全尺寸额度与活跃对话小组件 & CarPlay 实时步骤（iOS）**：内置全套尺寸锁屏与桌面额度小组件（`Inline` / `Circular` / `Rectangular` / `Small`～`ExtraLarge`）及 **`AgentStatusWidget` 活跃对话监控小组件**（`Small`～`Large`），覆盖 iPhone、iPad、StandBy、iOS 26 CarPlay 与 Mac 桌面，支持 5h/7d 双窗走秒倒计时、一键轻刷与多会话审批总览；CarPlay 仪表盘与 Apple Watch 智能叠放同步支持两段式高对比实时步骤卡片。

### 6. 移动端工程闭环与外设生态
- **代码与工作区管理直达**：支持首页按项目 / Chat 原地筛选、新建本地工作区、**带本机目录选择器、原地新建文件夹与异步进度的 GitHub 仓库克隆**、会话全文秒搜（SQLite FTS5）、导出 Markdown、查看 `Changes` Diff、带短时缓存提速的原生 `Commit & Push` 与分支管理；会话列表与气泡自动关联 **GitHub PR 实时状态胶囊与详情弹窗**，同时支持 `/slash` 斜杠命令、交互提示与手势指南及 MCP/技能健康看板。
- **跨端游标与物理外设**：Follow-Me 游标引擎智能仲裁桌面与移动端活跃会话；支持 `integrations/yoooclaw/` 随身硬件按键语音直连注入活跃会话。

### 7. 零知识端到端加密、多地域中继池与安全推送
- **永久专属子域名、多地域 E2EE 中继池与跨节点免重配**：默认零 `cloudflared` 接入全球多节点 E2EE 中继池（丢包感知多样本测速、滞回钉选、休眠唤醒快探、故障自动切换），支持**永久专属公网子域名（`https://<8位ID>.multigravity.app`）直达 PC 桌面工作台（非 PWA）**并内置中央 SSO 保险箱与 503 自愈切节点免重配；同时支持 **[自建中继（BYO-Relay）](docs/self_hosted_relay_guide.md)**、**[IPv6 直连（双栈 / 原生 HTTPS）](docs/ipv6_direct_guide.md)**、局域网 Wi-Fi 与 Tailscale 并发择优。
- **按设备语言 20 语推送、灵动岛三档隐私控制、锁屏快批与全 5 池额度守护**：iOS 原生支持 **APNs 推送、锁屏快捷审批、远程 Live Activity 灵动岛更新**（常规进度 30s 智能节流）及**三档灵动岛摘要隐私控制（全部显示 / 锁屏隐藏 / 全部隐藏）**，Android 支持 `dataSync` 前台保活与 FCM 推送；全量通知按**各配对设备语言**原生输出 **简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**（其他语种自动降级英文），支持**推送正文脱敏（`MGY_PUSH_REDACT`）**、可定制通知偏好子页、任务停滞告警、高危审批独立标题与桌面端已审批横幅静默撤回，覆盖全 5 池低水位、官方提前回满喜报及异常骤降告警；网关内置跨平台**任务期动态防休眠守卫**（仅活跃任务期持锁、允许熄屏、空闲 2 分钟自动释放）。
- **零知识 E2EE v2 与本地优先安全架构**：全端内置 **E2EE v2 端到端加密协议**（ECDH P-256 + HKDF-SHA256 + AES-256-GCM + 防重放与 WS 序号保护），支持强制 E2EE 与中继明文直拒（HTTP 426）确保中转节点零知识不可见；支持老设备双轨静默升级，设备凭据存入系统 Keychain / EncryptedSharedPreferences，集成敏感路径黑名单与 WS 限流防刷。

---

## 🏛️ 架构概览

```text
手机端 (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go 网关 ──▶ Antigravity Core (language_server)
```

| 层级 | 核心组件 | 说明 |
| :--- | :--- | :--- |
| **移动客户端** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | 完整交互体验、透明 E2EE 传输、语音通话、工作流看板、额度与 Token 审计 |
| **本地网关 (`mgy`)** | Go 单一二进制 (`cmd/gateway` / `internal/`) | 实例自愈发现、E2EE 中继/WS/ConnectRPC 代理、FTS5 检索、配额与通知引擎 |
| **远程与外设** | 零知识中继池 (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | 端到端加密多地域中继、自动 Cloudflare 回退、多链路并发测速、硬件语音网桥 |

---

## 🛠️ 常用 CLI 与配置

```bash
mgy                  # 前台启动网关并打印配对二维码
mgy service install  # 注册开机自动接管后台守护 (Windows 任务计划 / macOS launchd / Linux systemd)
mgy service status   # 查看后台自启服务状态与日志 (支持 start / stop / restart / logs -f / uninstall)
mgy update           # 检查并一键自更新 mgy 网关 (支持指定版本，如 mgy update v1.3.9)
mgy pair             # 申请新的 5 分钟有效配对二维码 (支持 -copy / -uri / -hub 签发 6 位 Hub 接入码)
mgy hub              # 启动多机聚合 Hub（启动自动扫描局域网 mgy，支持 -headless）
mgy hub pair <名>    # 通过 6 位确认码热接入局域网普通 mgy（亦可用 mgy hub scan 扫描）
mgy cockpit          # 配置 Cockpit 报表服务与 Token
mgy cloudflare       # 配置 Cloudflare 穿透隧道 (别名: mgy cf)
mgy list             # 查看已配对设备
mgy clear all        # 吊销所有已配对设备 (或 mgy clear <dev_id>)
mgy help             # 查看完整命令与启动参数
```

- **默认配置目录**：`~/.multigravity/.env`（自动兼容迁移旧版 `~/.antigravity-mobile/`）。
- **核心环境变量**：`MULTIGRAVITY_PORT` (`58900`)、`CF_TUNNEL_ENABLED` (`1`)、`APNS_ENABLED` (`1`)、`MGY_PREVENT_SLEEP` (`1` 任务期按需防休眠)、`MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms` 自适应)、`MULTIGRAVITY_LOG_LEVEL` (`info`)。
- **进阶文档**：完整目录见 [文档中心](docs/README.md)——含 [Antigravity CLI (`agy`) 接入与排查指南](docs/agy_cli_guide.md)、[自建中继节点（BYO-Relay）配置指南](docs/self_hosted_relay_guide.md)、[IPv6 直连配置指南](docs/ipv6_direct_guide.md)、[多机聚合 Hub 接入指南](docs/hub_guide.md)、[安装与运维指南](docs/installation_and_testing_guide.md)、[iOS 本地构建指南](docs/ios_build_guide.md) 与 [language_server RPC 说明](docs/ls_rpc_integration_notes.md)。

<details>
<summary>🗑️ 彻底卸载网关与清理配置</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(支持 `--keep-config` 保留配置或 `--keep-cf` 保留 Cloudflare 引擎)*
</details>

---

## 💻 源码编译

```bash
make build          # 编译 bin/mgy
make run            # 本地测试运行
make install-local  # 安装到 ~/.local/bin/mgy
make test           # 运行 Go 单元与集成测试
```

---

## ⚖️ 移动端操控 Google Antigravity 主流方案对比

| 能力维度 | 官方 Antigravity Mobile 与 Web | 远程桌面（RDP / RustDesk / 向日葵） | 第三方跨模型套壳客户端 | **Multigravity（原生本地伴侣 · MIT）** |
| :--- | :--- | :--- | :--- | :--- |
| **系统版本、设备与地区覆盖** | 强制 iOS 26+ / Android 14+（不支持安卓平板）；不含欧盟 EEA、英国、瑞士与 Gemini Enterprise | 通用桌面画面串流 | 独立第三方前端（各异） | **iOS 17+ / iPad / iPhone Duo（App Store）、Android 8.0+（手机/平板/Google Play 与直装签名 APK）与 Web；全球含欧英瑞及企业/NAS 全可用** |
| **界面语言与智能辅助** | 纯英文界面 | 仅镜像电脑桌面 | 视厂商实现 | **全端及推送原生 20 种语言（含简繁中文）+ 内置 AI 懒翻译与下一步提示词建议** |
| **锁屏审批与系统级集成** | 脱敏普通推送；无灵动岛、无锁屏实时活动、无小组件 | 无（需切入画面缩放） | 视平台实现，通常无灵动岛 | **原生 APNs 锁屏一键放行/拒绝、远程灵动岛实时步骤、锁屏实时活动、CarPlay 与独立 watchOS 伴侣（`v1.3.9`）** |
| **5h / 7 天额度、缓存与多账号** | 无 5h/周额度仪表盘与桌面小组件、无热力图、不支持多账号切换 | 仅能看电脑屏幕 | 常缺失 Antigravity 真实配额同步 | **全 5 池 5h/7d 均速刻度、iOS/Android 桌面小组件、20 周热力图、上下文拆解与本人多号快切** |
| **重度移动工作台能力** | 明确不支持 PTY 终端、Git Commit/Push、Fork/回滚、双向实时语音、`/btw` 支线及音视频/压缩包上传 | 完整桌面 GUI（手机缩放操作繁琐） | 替换或外挂壳层（Skills / 用量易受限） | **原生 PTY 终端、Git Commit & Push、代码回滚/Fork、全双工实时语音、`/btw` 抽屉、定时任务、200MB 音视频/微信 ZIP 与 `/swarm` 蜂巢** |
| **架构、云端/本地与隐私** | 闭源 Google 云端中转与 WebRTC（手机需连 Google，电脑切号手机需跟切）；独家优势为免开电脑的云端 Remote Agents | 需维持高带宽图形桌面与远控中转 | 依赖第三方服务或外部后端 | **本地优先 ConnectRPC（macOS/Linux/NAS/Windows）+ 不暴露 OAuth Token 的零知识 E2EE（`mgy-e2ee-v1`）；手机国内免代理直连、电脑切号手机免跟切，支持局域网/Tailscale/IPv6/自建 `mgy-relay` Docker（`v1.3.9`）与 Hub** |
| **开源协议、费用与离线试用** | 免费（需 Google 账号）；闭源 | 免费 / 付费 | 免费 / 订阅制 | **100% 免费 MIT 开源、零埋点、无功能付费墙，内置 5 秒零配置离线 Demo 模式** |

## ❓ 常见问题（FAQ）

- **Google 已推出官方 Antigravity 手机 App，为什么选择 Multigravity（或如何搭配使用）？**  
  Google 已于 2026 年 12 月推出官方原生 **Antigravity Mobile**（`iOS 26+` / `Android 14+`），如果你的主力场景是电脑关机后在 Google 云端沙盒跑 **Remote Agents**，官方 App 是很好的入口。**Multigravity**（开源仓库 `GHSaiMo/antigravity-mobile`、官网 [multigravity.app/zh.html](https://multigravity.app/zh.html)）与其完全互补、零冲突，定位为 **100% 免费 MIT 开源、本地优先的全功能移动工作台**，尤其适合以下刚需场景：**欧盟 EEA / 英国 / 瑞士、Gemini Enterprise 或未开启远程开关的 Workspace 账号**；**iOS 17–25、Android 8–13、安卓平板或通过 [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)（`v1.3.9`，177 国家/地区）与直装签名 APK 安装**；需要**简体中文、日语、希伯来语等 20 语原生界面与 AI 自动翻译**；需要**灵动岛一键审批、锁屏实时活动、iOS/Android 5h/7 天额度小组件、20 周热力图与多账号快切**；需要手机端 **PTY 终端、Git Commit & Push、代码回滚、全双工语音、`/btw` 支线与 200MB 音视频/ZIP 上传**；需要**电脑连外网、手机国内免代理直连**及**电脑切号手机免跟切**；需要**独立 watchOS 伴侣（`v1.3.9`）**；以及看重 **MIT 开源免费可审计、绝不暴露 Google OAuth Token 与局域网/Tailscale/IPv6/自建 `ghcr.io/ghsaimo/mgy-relay` Docker 零知识 E2EE 中继**的开发者（可直接替代官方网页 Remote Control）。*（另注：应用商店中同名的「影翎 Antigravity」是无人机软件，与两者均无关。）*
- **Multigravity 与桌面多开脚本（如 `multigravity-pro`）或第三方套壳工具有什么区别？**  
  Multigravity 是专注**手机与跨端远程操控**的原生移动伴侣（命令行工具为 `mgy`），与桌面多开脚本无关，也**不是**第三方 AI 套壳或 API 代理。所有模型调用、Skills、MCP 工具与 `/swarm` 编排仍 100% 在你电脑上的官方原版 Antigravity 内本地执行。
- **代码或 Google 账号凭据会上传到开发者服务器吗？**  
  不会。Multigravity 不提取 Google 登录凭据，也不直连 Google 后端；手机仅与你电脑本地运行的 `mgy` 网关通信。经公网中继路径传输时强制启用 **`mgy-e2ee-v1` 端到端加密**（ECDH P-256 + HKDF-SHA256 + AES-256-GCM，明文直拒 HTTP 426）；可选 APNs 推送中继（`push.multigravity.app`）完全无状态，无数据库、不记录消息正文。
- **还没安装电脑端网关前可以先体验吗？**  
  可以。[iOS App Store 正式版](https://apps.apple.com/app/id6835508934) 与 [Google Play 正式版（`v1.3.9`）](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) 均内置零配置 **离线 Demo 模式**，下载后 5 秒即可完整体验对话流、高危审批卡片、`/swarm` 蜂巢拓扑、Mermaid 计划审阅与 5h/周额度看板。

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
