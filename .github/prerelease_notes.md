> 🧪 **预发布测试版 / Pre-release Build (`v1.3.1-beta.1`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新、Homebrew Tap、WinGet 与一键安装脚本均自动跳过预发布版，`v1.3.0` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update v1.3.1-beta.1`；测试完毕后运行 `mgy update` 即可切回最新正式版。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.1-beta.1.apk` 安装即可（`versionCode 54`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.1` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.1 (66)`；或下载下方 `Multigravity-v1.3.1-beta.1-unsigned.ipa` 自签侧载（自签版不包含官方远程 APNs 推送）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, Homebrew Tap, WinGet, and install scripts ignore pre-releases; `v1.3.0` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update v1.3.1-beta.1` to install this beta, or `mgy update` anytime to return to the latest stable release.
> - **Android**: download and install `Multigravity-v1.3.1-beta.1.apk` below (`versionCode 54`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.1 (66)`, or sideload `Multigravity-v1.3.1-beta.1-unsigned.ipa` attached below (self-signed builds do not receive official remote APNs push).

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.1-beta.1` 核心新增与改进（自 `v1.3.0` 以来）

- 🛡️ **Antigravity 2.37.0 协议对齐、低额度提示与核心安全加固（Gateway / iOS / Android / Web）**：
  - 完整对齐 **Antigravity 2.37.0** 协议基线：支持 `FetchAdminControls` 企业策略校验与市场禁用提示、`MCP AppView` 内联 `<agent-embed>`、`Permission.ApprovalScopeFilter`、Unicode 字素安全截断、Swarm 增量缓存与 Weak ETag，并统一全端 `<=20%` 低额度警告与折叠模型胶囊红色提醒点；
  - 保留 Enterprise/Teams/Workspace 5 小时配额，统一配额告警器与实时配额面板口径并持久化主号 Gemini Weekly 基线；
  - 全面加固 E2EE HTTP/WS、Hub 路由与守护进程发现：大文件跳过压缩释放峰值内存、Bearer/Cookie/Query 设备绑定、防 Hub >8 MiB 响应截断、全栈敏感凭据脱敏、修复竞态与多实例健康守护进程粘性（#33），并停止在 macOS `Antigravity.app` 创建旧 Electron 软链。
- 📡 **三态 VPN 感知局域网路由、网络诊断中心与 4 跳链路探测（Gateway / iOS / Android / Web）**：
  - **三态 VPN 感知路由（iOS / Android）**：升级为「Wi-Fi 直连 / 蜂窝+VPN / 纯蜂窝」三态策略；蜂窝网络开启 Tailscale Subnet Router / WireGuard 等内网 VPN 时，经 1.0s 快速探活与 `gateway_id` 校验即可直连内网 RFC1918 网关，且不拖慢普通代理 VPN；同步增强 Cloudflare 530/1033 自动恢复与云端活跃路由同步；
  - **友好错误诊断与现场日志导出**：全端上线 **4 跳链路探测**、独立网络状态诊断子页、分层故障排查指引与脱敏现场日志一键导出/复制。
- 🎬 **视频附件上传、文件 ETag 实时重验与语音/斜杠命令升级（Gateway / iOS / Android / Web）**：
  - **大视频附件上传**：支持局域网直连最高 200MB / 中继最高 64MB 视频上传，iOS/Android 内置自适应压缩与轨道安全保护；
  - **文档下载路径级 ETag 重验**：`/api/v1/files/raw` 改用 `private, no-cache` 与规范路径哈希 ETag，移动端实现条件请求 304 秒开与覆写自动刷新；
  - **流式语音听写与 `/btw` / 斜杠命令修复**：升级全端流式语音听写（发送前自动 `stopAndFlush`、多句状态机、Web 16kHz 重采样与日语假名拼接）；修复 `/btw` 携带图片/文件/`@contextItems`、合成 `/workflow`、Hub 多节点斜杠命令作用域路由及工作流模板草稿追加。
- 🧭 **聊天进场滚动与阅读书签重构、引导体验精简与全端四语打磨（Gateway / iOS / Android / Web）**：
  - 全端重构为**单写入者进场滚动与实时阅读书签状态机**（有手动书签则原子恢复，否则稳居底部；iOS 采用 iOS 18 原生 `defaultScrollAnchor(.bottom, for: .initialOffset)`，彻底消除进场文字乱飞与反复跳动）；同步修复 iOS 工具/纯思考批次分类自愈及文档下载遮罩误唤起；
  - 精简移动端首次引导页与手动命令动画，内置 `multigravity-setup` Agent 接入技能默认以**后台服务**部署；`mgy update` 新增 **Homebrew / WinGet** 包管理器感知，加固 `checksums.txt` 拉取与 Windows 代理探测；
  - 完成四语（简中 / 繁中 / 英文 / 日文）P0/P1 专项审计修复、Android 图像解码安全加固、Play 专属应用内评分以及 Web PWA 缓存升级至 `v110`。
- 📦 **本测试版全端版本对齐**：iOS `1.3.1`（Build `66`）；Android `1.3.1-beta.1`（`versionCode 54`）；网关 `mgy` `1.3.1-beta.1`；Web / PWA Service Worker `v110`。

---

## 🇺🇸 English Release Notes

### ✨ What's New in `v1.3.1-beta.1` (since `v1.3.0`)

- 🛡️ **Antigravity 2.37.0 Parity, Low-Quota Cues & Security Hardening (Gateway / iOS / Android / Web)**:
  - Aligned with the **Antigravity 2.37.0** protocol baseline: `FetchAdminControls` enforcement & admin-disabled marketplace banners, inline `<agent-embed>` for MCP AppView, `Permission.ApprovalScopeFilter`, grapheme-safe truncation, Swarm incremental caching with weak ETag, and unified `<=20%` low-quota warnings with collapsed model-chip red indicator dots;
  - Preserved 5h quotas for Enterprise/Teams/Workspace tiers, unified quota alerter with the live quota panel, and persisted active Gemini Weekly baselines;
  - Hardened E2EE HTTP/WS, Hub routing, and daemon discovery: skip compression for >8 MiB / precompressed media, bind Bearer/Cookie/query tokens to `deviceID`, prevent Hub >8 MiB response truncation, harden full-stack log secret redaction, fix data races & sticky healthy daemon selection (#33), and stop creating legacy Electron symlinks in macOS `Antigravity.app`.
- 📡 **3-State VPN-Aware LAN Routing, Network Diagnostics & 4-Hop Link Probe (Gateway / iOS / Android / Web)**:
  - **3-state VPN-aware routing (iOS / Android)**: upgraded to Direct Wi-Fi / Cellular + VPN / Plain Cellular; probe-verified RFC1918 LAN endpoints over cellular VPNs (e.g., Tailscale Subnet Router / WireGuard) connect directly with a 1.0s probe timeout, 60s failure cooldown, and `gateway_id` verification without stalling ordinary proxy VPNs; also added automatic recovery from Cloudflare 530/1033 with active cloud route sync;
  - **Friendly diagnostics & field log export**: added a **4-hop link probe**, dedicated Network Status diagnostics subpage, actionable troubleshooting guides, and one-tap redacted diagnostic log export across iOS, Android, and Web.
- 🎬 **Video Uploads, Path-Scoped ETag Revalidation & Dictation / Slash Command Fixes (Gateway / iOS / Android / Web)**:
  - **Video attachments**: enabled up to 200MB direct / 64MB relay video uploads with mobile adaptive compression and safe reader/writer track guards;
  - **Path-scoped ETag cache revalidation**: switched `/api/v1/files/raw` to `private, no-cache` with canonical resolved path hash ETags so mobile conditional requests reuse unchanged files instantly via 304 and refresh overwritten files cleanly;
  - **Streaming dictation & `/btw` / slash commands**: upgraded streaming voice dictation across all clients (`stopAndFlush` before send, multi-sentence state machine, 16kHz Web resampling, Japanese Kana CJK join), fixed `/btw` images/files/`@contextItems`, synthetic `/workflow`, Hub multi-node scoped `/gateway/slash-commands`, and clean draft appending for workflow templates.
- 🧭 **Single-Writer Chat Entry Scroll & Reading Bookmarks, Simplified Onboarding & 4-Language Polish (Gateway / iOS / Android / Web)**:
  - Unified chat entry positioning into a deterministic **single-writer bottom / manual reading bookmark state machine** (iOS adopts native iOS 18 `defaultScrollAnchor(.bottom, for: .initialOffset)`, eliminating flying focus text and retry jumps); fixed iOS tools/thinking-only batch classification with cache self-healing and stale download overlay resurrection;
  - Streamlined mobile onboarding copy & layout, defaulted the bundled `multigravity-setup` Agent Skill to background service mode, made `mgy update` **Homebrew & WinGet** aware, and hardened checksums fetching and Windows proxy detection;
  - Resolved post-`v1.3.0` P0/P1 audit findings across all 4 languages (`zh-Hans` / `zh-Hant` / `en` / `ja`), hardened Android image decode safety & Play-only In-App Review, and bumped Web / PWA cache to `v110`.
- 📦 **Version Alignment**: iOS `1.3.1` (Build `66`), Android `1.3.1-beta.1` (`versionCode 54`), Gateway `mgy` `1.3.1-beta.1`, Web / PWA Service Worker `v110`.
