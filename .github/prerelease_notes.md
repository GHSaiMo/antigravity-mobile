> 🧪 **预发布测试版 / Pre-release Build (`v1.3.0-beta.3`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新及一键安装脚本均自动跳过预发布版，`v1.2.9` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update v1.3.0-beta.3`；测试完毕后运行 `mgy update` 即可切回最新正式版。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.0-beta.3.apk` 安装即可（`versionCode 52`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.0` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.0 (61)`；或下载下方 `Multigravity-v1.3.0-beta.3-unsigned.ipa` 自签侧载（自签版不包含官方远程 APNs 推送）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, and install scripts ignore pre-releases; `v1.2.9` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update v1.3.0-beta.3` to install this beta, or `mgy update` anytime to return to the latest stable release.
> - **Android**: download and install `Multigravity-v1.3.0-beta.3.apk` below (`versionCode 52`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.0 (61)`, or sideload `Multigravity-v1.3.0-beta.3-unsigned.ipa` attached below (self-signed builds do not receive official remote APNs push).

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.0-beta.3` 新增与优化（自 `v1.3.0-beta.2` 以来）

- 🛡️ **低风控配额刷新架构：主号直读本地 LS + 备用号零后台轮询与 10 分钟懒加载（Gateway / iOS / Android / Web）**：
  - **彻底停掉 `mgy` 后台自动定时刷备用号**：网关不再每 10 分钟后台轮询备用号、不再自动拉起 Cockpit Tools，并移除 `mgy` 自己直连 Google 上游的兜底逻辑；当前主号额度全程直读本地 Antigravity Language Server（零额外上游请求）；
  - **按需懒加载 + 手动刷新双模式**：备用号仅在用户点开「实时配额」面板时触发一次懒加载（网关统一 **10 分钟冷却防抖**，支持 `COCKPIT_LAZY_REFRESH_COOLDOWN_SEC` 自定义，避免反复开关面板刷请求），或在点击手动刷新按钮时立即刷新；
  - **优先走 Cockpit Tools v1.5+ 本地 WebSocket 自动化通道**：仅串行刷新健康备用账号（自动跳过当前主号与已禁用/封禁号，不顺带触发 Codex/Kiro 等其他平台），即便用户在 Cockpit Tools 中关闭后台自动刷新（`auto_refresh_minutes = -1`）仍可正常按需更新；
  - **`mgy cockpit` 向导默认引导设为 `-1`**：新增 `mgy cockpit auto-refresh <off|-1|分钟数>` 快捷命令与状态诊断，Cockpit Tools 自身后台刷新频率完全交由用户自主决定；
  - **三端统一对齐**：iOS / Android / Web 统一在打开配额面板实时 Tab 时静默触发 `mode=lazy`、手动点刷新走 `mode=manual`，并按网关 `refresh_status` 消除无谓等待；修复 Android 打开面板与切号后直接触发全量强刷的问题。
- 🎙️ **iOS 长按语音听写松手收尾修复（iOS）**：
  - 保持 `VoiceModeButton` 在按住听写期间持续挂载，修复松手后状态偶发未正常结束的问题。
- 💬 **简体中文「社区与反馈」直连官方微信群页 & 影子审计默认关闭（Gateway / iOS / Android / Web）**：
  - 当前界面语言为简体中文（`zh-Hans`）时，设置页「社区与反馈」右侧显示 `微信群` 并直连官网独立二维码页 `https://multigravity.app/wechat`（iOS 通过应用内 Safari 面板打开，无需跳出 App；繁中 / 英文 / 日文保持 `Telegram`）；
  - 缓存连续未命中影子审计模式默认改为关闭（`off`），减少日常额外开销，可按需开启。
- 📱 **XHigh 胶囊视觉统一、Android 列表卡片收紧与 Demo 视觉打磨（iOS / Android / Web）**：
  - 统一三端 XHigh 模型胶囊底色为标准品牌浅底（移除偏暗的深色渐变底，保留流光边框与微光）；收紧 Android 会话列表卡片高度与间距，提升单屏信息密度；同步刷新 `v1.3.0` 三语演示数据与英文 ROI 卡片排版。
- 📦 **本测试版全端版本对齐**：iOS `1.3.0`（Build `61`）；Android `1.3.0-beta.3`（`versionCode 52`）；网关 `mgy` `1.3.0-beta.3`；Web / PWA Service Worker `v103`。

> *(以上均累计包含 `v1.3.0-beta.2` 与 `v1.3.0-beta.1` 的全部特性：只读备用重置额度卡片、Antigravity 2.36.0 对齐与语音中继检测、大纲标题与按展开懒翻译、自定义 AI Assist API Key、单会话权限覆盖、按需全屏输入框、iOS 键盘同步跟底、双排序模式与四语逐屏视觉打磨。)*

---

## 🇺🇸 English Release Notes

### ✨ What's New in `v1.3.0-beta.3` (since `v1.3.0-beta.2`)

- 🛡️ **Low-Risk Quota Refresh Architecture: Local LS for Active Account + Zero Background Polling & 10-Min Lazy Refresh for Backups (Gateway / iOS / Android / Web)**:
  - **Removed background backup polling in `mgy`**: the gateway no longer polls backup accounts on a 10-minute timer, no longer auto-launches Cockpit Tools, and no longer falls back to direct Google API calls from `mgy`; the active account always reads directly from the local Antigravity Language Server with zero extra upstream requests;
  - **On-demand lazy + explicit manual modes**: backup accounts only refresh when opening the live Quota tab (protected by a **10-minute gateway-wide cooldown**, configurable via `COCKPIT_LAZY_REFRESH_COOLDOWN_SEC`, to prevent repeated sheet opens from hammering upstream) or when tapping the manual refresh button;
  - **Cockpit Tools v1.5+ local WebSocket automation first**: serially refreshes only eligible backup accounts (skipping the active account plus disabled/forbidden accounts, and never triggering unrelated platforms like Codex/Kiro), continuing to work seamlessly even when Cockpit Tools' own `auto_refresh_minutes` is set to `-1` (disabled);
  - **`mgy cockpit` wizard now guides users to `-1` by default**: added `mgy cockpit auto-refresh <off|-1|minutes>` and status diagnostics while leaving Cockpit Tools' own refresh schedule entirely up to the user;
  - **Cross-client parity**: iOS, Android, and Web all send `mode=lazy` on opening the live Quota tab and `mode=manual` on explicit refresh, honoring `refresh_status` to eliminate idle polling waits; fixed Android triggering full forced refreshes on sheet open and post-switch.
- 🎙️ **iOS Hold-to-Dictate Release Fix (iOS)**:
  - Kept `VoiceModeButton` mounted throughout hold-to-dictate gestures so releasing always stops recording cleanly.
- 💬 **Simplified Chinese WeChat Community Link & Shadow Audit Default Off (Gateway / iOS / Android / Web)**:
  - When the UI language is Simplified Chinese (`zh-Hans`), **Settings → Community & Feedback** now displays `微信群` and links directly to the standalone WeChat QR page at `https://multigravity.app/wechat` (opened in-app via `SafariWebViewSheet` on iOS); Traditional Chinese, English, and Japanese continue routing to `Telegram`;
  - Cache-miss shadow audit mode now defaults to `off` unless explicitly enabled.
- 📱 **XHigh Chip Fill Parity, Android Card Spacing & Demo Polish (iOS / Android / Web)**:
  - Unified the XHigh model chip background fill across iOS, Android, and Web to match standard model chips (removing the darker cosmic gradient while keeping the animated shimmer rim); tightened Android conversation list card height and vertical spacing, and refreshed `v1.3.0` trilingual demo payloads and English ROI card layout.
- 📦 **Version Alignment**: iOS `1.3.0` (Build `61`), Android `1.3.0-beta.3` (`versionCode 52`), Gateway `mgy` `1.3.0-beta.3`, Web / PWA Service Worker `v103`.

> *(Includes all changes from `v1.3.0-beta.2` and `v1.3.0-beta.1`: read-only Banked Quota Reset cards, Antigravity 2.36.0 parity & voice relay detection, outline/lazy step translation, custom AI Assist API keys, per-conversation permission overrides, non-destructive fullscreen composer, keyboard-synced iOS scroll pinning, conversation sort modes, and 4-locale visual QA.)*
