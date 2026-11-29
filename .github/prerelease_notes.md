> 🧪 **预发布测试版 / Pre-release Build (`v1.3.0-beta.2`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新及一键安装脚本均自动跳过预发布版，`v1.2.9` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update v1.3.0-beta.2`；测试完毕后运行 `mgy update` 即可切回最新正式版。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.0-beta.2.apk` 安装即可（`versionCode 49`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.0` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.0 (58)`；或下载下方 `Multigravity-v1.3.0-beta.2-unsigned.ipa` 自签侧载（自签版不包含官方远程 APNs 推送）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, and install scripts ignore pre-releases; `v1.2.9` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update v1.3.0-beta.2` to install this beta, or `mgy update` anytime to return to the latest stable release.
> - **Android**: download and install `Multigravity-v1.3.0-beta.2.apk` below (`versionCode 49`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.0 (58)`, or sideload `Multigravity-v1.3.0-beta.2-unsigned.ipa` attached below (self-signed builds do not receive official remote APNs push).

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.0-beta.2` 新增与优化（自 `v1.3.0-beta.1` 以来）

- 🏦 **只读「备用重置额度（Banked Quota Resets）」卡片（Gateway / iOS / Android / Web）**：
  - 全栈解析并透传上游 `RetrieveUserQuotaSummary` 返回的 `bankedResets`，在三端额度详情页只读展示备用重置卡数量、到期时间、覆盖模型池与不可用原因，且严格只读绝不代用户误触发领取。
- 🚀 **Antigravity 2.36.0 全栈对齐与语音中继自适应（Gateway / iOS / Android / Web · #29）**：
  - 对齐 Antigravity 2.36.0 全部 101 个核心 RPC 基线，修复 LaTeX/Shell 转义渲染、跳过态虚线图标、技能加载优先级、图片附件校验与语音交接同步；
  - 自动识别 `agy CLI remote-control serve` 等未启用 `/voice/*` 实时语音中继的后端，提供清晰的长按语音听写引导而不报异常错误（#29），并修复 iOS 语音排查气泡在宽屏/长文下的完整显示。
- 🌐 **智能翻译全端升级与自定义 API Key（Gateway / iOS / Android / Web · #27 / #28）**：
  - 新增**对话大纲章节标题自动翻译**，并统一四端「智能翻译」开关与零干扰界面；
  - 新增**按展开懒翻译执行步骤与思考过程**（隔离缓存、避免 Token 爆炸，#27）；
  - 支持**自定义 AI Assist API Key**、网关分发模型服务商目录与远程 `/models` 模型选择器，按来源安全隔离凭据槽位，并补齐 Android / Web 子页面对齐（#28）。
- 🛡️ **单会话权限覆盖与轻点循环快切（Gateway / iOS / Android / Web · #25）**：
  - 支持为单个会话独立覆盖 Agent 审核模式（跟随全局 / 严格审批 / 默认沙箱 / 智能自动 / 全自动），严格同步桌面端原生 annotations；
  - 权限胶囊升级为「轻点循环切换 + 长按滑选面板」，操作更顺手。
- ✍️ **输入框、iOS 聊天滚动、旁路对话与四语逐屏视觉打磨（iOS / Android / Web · #23 / #24 / #26）**：
  - **非破坏性按需全屏输入框**：支持原地展开/收起、光标感知 `@` 提及与发送后停止保护，Android / Web 同步对齐（#26）；
  - **iOS 键盘跟底与滚动体验重构**：监听 `UIScrollView.bounds` 收缩并按键盘动画曲线与时长同步上推 `contentOffset`，消除键盘弹起遮挡气泡与竞态；修复已在底部时误显回底按钮并收紧 8pt 判定阈值（#23）；
  - **旁路对话（`/btw`）与列表菜单收口**：移除旁路对话在客户端无对应逻辑的置顶、归档与重命名入口（仅保留删除与复制会话 ID）；隐藏无效收藏入口、长按菜单统一提供置顶与「复制会话 ID」；
  - **四语（简中 / 繁中 / English / 日本語）逐屏视觉与排版校准**：补齐 `v1.2.9` 后全部新界面的四语文案规范（含日语 AI Assist 入口行）、升级 iOS / Android 功能发现与模型气泡为不透明高对比边框样式、优化 Web 权限浮层与设置页排版；修复 iOS 原生 URL 分享至微信报错，参数化 `APP_BUNDLE_ID_BASE` 与 App Group 以简化自签构建（#24）。
- 🔧 **网关与稳定性加固（Go / Mobile / Web）**：
  - 上游截断对话轨迹时自动通过 `GetCascadeTrajectorySteps` 分页补全尾部步骤；修复排队图片消息晋升时重复发送；
  - 新增 Windows 零管理员权限自启回退、中继休眠/唤醒快速探活、本地裸路径自动链接，以及 `mgy update` 四语 Star 提示。
- 📦 **本测试版全端版本对齐**：iOS `1.3.0`（Build `58`）；Android `1.3.0-beta.2`（`versionCode 49`）；网关 `mgy` `1.3.0-beta.2`；Web / PWA Service Worker `v100`。

> *(以上均累计包含 `v1.3.0-beta.1` 的双排序模式、光标感知斜杠命令、错峰功能发现气泡与胶囊横滑修复。)*

---

## 🇺🇸 English Release Notes

### ✨ What's New in `v1.3.0-beta.2` (since `v1.3.0-beta.1`)

- 🏦 **Read-Only Banked Quota Reset Cards (Gateway / iOS / Android / Web)**:
  - Surfaces upstream `RetrieveUserQuotaSummary` `bankedResets` in the Quota Sheet across iOS, Android, and Web (remaining count, expiration, covered buckets, and eligibility status), strictly read-only without ever invoking reset claims automatically.
- 🚀 **Antigravity 2.36.0 Parity & Voice Relay Detection (Gateway / iOS / Android / Web · #29)**:
  - Aligned with Antigravity 2.36.0's 101-RPC baseline, including LaTeX/shell escaping fixes, dashed icons for skipped steps, skill precedence, image validation, and voice handoff sync;
  - Detects backends without `/voice/*` live voice relay (such as `agy CLI remote-control serve`) and surfaces clear hold-to-dictate guidance instead of raw errors (#29), with full-height visibility for the iOS voice troubleshoot bubble.
- 🌐 **Smart Translation Upgrades & Custom AI Assist API Keys (Gateway / iOS / Android / Web · #27 / #28)**:
  - Added **outline chapter title translation** and unified Smart Translation toggles across gateway, iOS, Android, and Web;
  - Added **lazy on-expand translation for tool steps and thinking blocks** with isolated caching to prevent token spikes (#27);
  - Added **custom API keys**, gateway-dispatched provider catalog, and remote `/models` picker with origin-isolated credential slots and full Android/Web subpage parity (#28).
- 🛡️ **Per-Conversation Permission Overrides & Cycle Picker (Gateway / iOS / Android / Web · #25)**:
  - Override Agent review mode per conversation (`Inherit / Strict / Default Sandbox / Auto / Turbo`), synced directly with desktop annotations;
  - Upgraded the permission chip to support tap-to-cycle and slide-up selection.
- ✍️ **Composer, iOS Keyboard/Scroll, Side-Question & 4-Locale UI Polish (iOS / Android / Web · #23 / #24 / #26)**:
  - **On-demand non-destructive fullscreen composer** with collapsed scroll fixes, cursor-aware `@` mentions, and post-send stop guard across iOS, Android, and Web (#26);
  - **iOS keyboard-synced bottom pinning & scroll hardening**: observes `UIScrollView.bounds` shrinkage and animates `contentOffset` along the system keyboard curve to eliminate bubble occlusion and settle races, plus fixes false bottom-stepper appearances (#23);
  - **Side-question (`/btw`) & list menu cleanup**: removed unsupported Pin, Archive, and Rename actions on side-question rows (keeping Delete and Copy Session ID); hid legacy starring in favor of Pin and added Copy Session ID;
  - **4-locale (`zh-Hans` / `zh-Hant` / `en` / `ja`) visual & layout polish**: aligned all post-`v1.2.9` copy across clients (including the canonical Japanese AI Assist row), made iOS/Android discovery & model tooltips opaque with crisp borders, polished Web permission popovers and Settings layout, fixed iOS URL sharing to WeChat via `UIActivityViewController`, and parameterized `APP_BUNDLE_ID_BASE` / App Group for easier self-signing (#24).
- 🔧 **Gateway & Reliability Hardening (Go / Mobile / Web)**:
  - Automatically pages missing tail steps via `GetCascadeTrajectorySteps` when upstream truncates trajectories, and prevents duplicate sends when promoting queued image messages;
  - Added Windows zero-admin autostart fallback, relay sleep/wake fast probe, bare local path auto-linking, and 4-locale post-update GitHub star hint.
- 📦 **Version Alignment**: iOS `1.3.0` (Build `58`), Android `1.3.0-beta.2` (`versionCode 49`), Gateway `mgy` `1.3.0-beta.2`, Web / PWA Service Worker `v100`.

> *(Includes all changes from `v1.3.0-beta.1`: conversation sort modes, cursor-aware slash commands, staggered discovery tooltips, and capsule horizontal scroll fixes.)*
