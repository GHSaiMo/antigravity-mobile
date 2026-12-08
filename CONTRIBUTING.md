# Contributing to Multigravity

<p align="center">
  <a href="#english">English</a> &nbsp;|&nbsp;
  <a href="#zh-hans">简体中文</a>
</p>

---

<a id="english"></a>
## English

Thank you for your interest in contributing to **Multigravity** (`antigravity-mobile`)!  
Bug reports, fixes, localization improvements, documentation updates, and focused pull requests are always welcome.

Because `main` ships directly to active daily users across **iOS (App Store), Android, Web/PWA, and the Go CLI (`mgy`)**, every merged PR carries real production, store-review, and security maintenance responsibility. Reviewing the boundaries below before coding helps your PR land cleanly without rework.

### 1. Repository Map

| Path | Description |
| :--- | :--- |
| `cmd/gateway/` | Local `mgy` gateway CLI entrypoint, updater, pairing, and runtime bootstrap |
| `cmd/relay/` | Self-hostable zero-knowledge E2EE relay server binary |
| `internal/` | Go gateway core (`proxy`, `e2ee`, `tunnel`, `relay`, `cockpit`, `notifier`, `auth`, `hub`, `updater`, etc.) |
| `ios/` | Native SwiftUI iOS / iPadOS app (`Multigravity`), Live Activity & Home Screen Widget extensions (iOS 18.0+) |
| `android/` | Native Kotlin + Jetpack Compose Android app (`direct` & `play` flavors, `compileSdk = 36`, `minSdk = 26`) |
| `web/` | Embedded Web Desktop Workbench & Mobile PWA (vanilla HTML/CSS/JS — no bundler step) |
| `scripts/` | Installers (`install.sh`, `install.ps1`), self-hosted relay helpers, and stateless APNs Worker |
| `skills/` | Bundled Agent Skills (`skills/multigravity-setup/SKILL.md`) |
| `docs/` | Multi-language installation, iOS build, Hub, IPv6, and self-hosted relay guides |

### 2. Design Principles & Hard Boundaries

Please review these before writing code so your PR can be merged smoothly without rework:

1. **Low-Intrusion UI, Opt-In Defaults & Cross-Client Alignment**
   - Multigravity is a high-frequency mobile companion where simplicity and predictability matter more than exposing every desktop toggle.
   - Follow a three-tier check: prefer **(1) zero-UI fixes** in the gateway/transport/data layer, then **(2) implicit progressive enhancement** reusing existing views/gestures. Any **(3) explicit UI addition** (new visible buttons, toolbar items, banners, pills, modals, layout/composer rewrites, or changed navigation/gestures) **must be aligned in an Issue first** with light + dark screenshots/mockups.
   - **Default-OFF (Opt-In) for Advanced Modes**: New workbench-style layouts, heavy interactive modes, or changes to default behavior should stay **off by default** on fresh installs so existing workflows remain undisturbed until explicitly enabled.
   - **Strict Feature-Toggle Scoping**: Controls, actions, or panels belonging to an opt-in mode must stay strictly gated behind that toggle; turning it off should preserve the classic UX and code path without leaking extra buttons into the default interface.
   - **Clean Settings & Cross-Client Parity**: Group related configuration into subpages rather than stacking technical switches at the top level of Settings. For core user-facing switches or interaction patterns, aim for consistent alignment across **iOS, Android, and Web** (or document the compatibility and follow-up plan when landing one platform first).
2. **Visual, Localization & Compatibility Consistency**
   - Avoid magenta / fuchsia / neon-purple accent colors (e.g., `#BF5AF2`, `#9333EA`, `#A855F7`, `#EC4899`, SwiftUI `.purple` / `.pink`); stick to Indigo, Blue, Teal/Cyan, Amber, Emerald, and Slate tones that work cleanly in both dark and light modes.
   - Multigravity supports an expanding set of locales. When adding user-facing strings, please update **all currently supported locales** (check the active locale files below, or clearly note any missing translations in your PR description) while keeping translation data decoupled from source code:
     - **Web**: `web/i18n/*.json` (run `python3 scripts/sync-web-i18n-gz.py` afterwards to sync `.json.gz`; do not inline dictionaries back into JS files).
     - **Android**: `android/app/src/main/assets/i18n/*.json` (do not hardcode translation tables into Kotlin files).
     - **iOS**: `ios/Multigravity/Localizable.xcstrings` (preserve Apple's native `.xcstrings` format and existing keys).
   - Keep **iOS 18.0+** compatibility intact: guard iOS 26/27-only APIs (such as Liquid Glass) with `#available(iOS 26.0, *)` and provide graceful fallbacks.
3. **Native Stack Consistency & Long-Term Maintainability**
   - Prefer each platform's primary declarative/native stack: **SwiftUI** on iOS, **Jetpack Compose** on Android, and **vanilla zero-bundler HTML/CSS/JS** on Web.
   - To keep OS upgrades and long-term maintenance manageable, please avoid unilaterally introducing large legacy-framework bridge layers or hooking into framework-internal/private views, delegates, or behaviors. If a specific performance or UX need genuinely calls for lower-level or internal mechanisms, **align on the trade-offs and alternatives in an Issue first** before writing code.
4. **Android Flavor Isolation (`direct` vs `play`)**
   - `direct` (`com.antigravity.mobile`): GitHub Releases / sideload build — owns in-app self-update, `REQUEST_INSTALL_PACKAGES`, and inline photo-grid media permissions (`android/app/src/direct/`).
   - `play` (`com.ghsaimo.multigravity`): Google Play build — strictly **zero** self-update code, zero `REQUEST_INSTALL_PACKAGES`, and zero `READ_MEDIA_IMAGES` permissions (`android/app/src/play/`, uses permission-less Android Photo Picker).
   - Never move self-update logic or restricted storage/media permissions into `android/app/src/main/` or `android/app/src/play/`, and never commit signing keystores (`*.jks`, `*.keystore`) or `android/local.properties`.
5. **Security, Backward Compatibility & Stability Boundaries**
   - **Local-First Privacy & Product Scope**: Never weaken `RelayGuardMiddleware` / E2EE guarantees, weaken workspace path allowlists (`.env`, SSH keys, credential stores), log sensitive payloads, or introduce third-party proxy / OAuth credential extraction, analytics, tracking, or ad SDKs. Multigravity focuses on deep native parity with **Google Antigravity IDE / `agy` CLI** — open an Issue first before proposing major architectural changes, new cross-device state machines, or integrations with unrelated coding agents.
   - **Bridge & Sandbox Safety**: Any WebView/JS bridge or cross-boundary capability (clipboard, native dialogs, navigation, subframe isolation, etc.) must enforce explicit user-gesture/origin checks, rate limits, and guaranteed callback/lifecycle cleanup so malformed or third-party content cannot abuse host privileges, spoof UI, or crash the host runtime.
   - **Version Compatibility & Graceful Fallback**: When adding new protocol fields, headers, or optimized client/gateway paths, gate them behind explicit capability checks or safe fallbacks so newer clients and older gateways degrade cleanly without silent data loss.
   - **Persistence, Caching & Multi-Host Parity**: Persistent queues/schedulers should handle crashes safely and distinguish retryable vs. non-retryable failures; local caches should reside in system cache directories with deduplication and bounded eviction, avoid synchronous disk scans on the UI render thread, and stream large media instead of buffering whole files in memory; gateway API changes should also consider multi-host **Hub** (`internal/hub/`) forwarding and aggregation where applicable.

### 3. Local Verification Before Opening a PR

Run the checks matching the directories you changed (these mirror `.github/workflows/ci.yml`):

#### Go Gateway / Relay (`cmd/`, `internal/`)
Requires Go matching `go.mod`.
```bash
go vet ./...
go build ./...
go test ./...
# Fast local iteration (skips real-time backoff/supervision, live network, large fixtures, and git subprocess tests):
go test -short ./...
```
> **Cross-platform note**: CI runs full `go test ./...` on both Ubuntu Linux and Windows (`windows-latest`). Avoid hardcoding macOS-only paths or relying on a real `~/.gemini` or `%USERPROFILE%` directory in tests — use `testutil.TempHome(t)` (or `testutil.SetHome(t, dir)`) from `internal/testutil`, which isolates `HOME`, `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, and XDG directories together.

#### Web / PWA (`web/`) & Cloudflare APNs Worker (`scripts/cloudflare-apns-worker/`)
Requires Node.js (and Python 3 if editing `web/i18n/*.json`).
```bash
python3 scripts/sync-web-i18n-gz.py --check
for f in web/js/*.js web/sw.js; do node --check "$f"; done
node --test web/i18n_test.mjs web/nav_sort_test.mjs web/media_render_test.mjs web/error_diagnostics_test.mjs
# If modifying the APNs Worker:
node --test scripts/cloudflare-apns-worker/worker.test.mjs
```

#### Android (`android/`)
Requires JDK 17 (Temurin) and Android SDK 36.
```bash
cd android
./gradlew compileReleaseKotlin --no-daemon
# Optional unit tests for both flavors:
./gradlew testDirectDebugUnitTest testPlayDebugUnitTest --no-daemon
```

#### iOS (`ios/`)
Requires macOS with Xcode (unsigned build is sufficient; see [docs/ios_build_guide.md](docs/ios_build_guide.md) for physical device testing):
```bash
xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO
```

### 4. PR Scope, Size & AI-Assisted Discipline

- **Direct PR vs. Issue First**:
  - **Direct PRs welcome**: isolated bug fixes with tests, localization polish, docs, unit tests, and small zero-UI performance fixes.
  - **Open an Issue first**: new cross-client protocols or sync/state engines, explicit UI/layout/composer changes, framework-internal/low-level bridge workarounds, changes touching E2EE/auth/relay/signing, or any PR exceeding **~500–800 lines** of core logic.
- **One PR = One Focused Module**: Do not bundle unrelated refactors, security changes, protocol rewrites, and UI redesigns into one mega-PR or an unaligned multi-PR stack. Split distinct concerns into separate focused PRs so each can be reviewed, verified, and merged quickly — for example:
  1. Backend performance / parsing fixes (zero UI intrusion — fastest to land);
  2. New gateway APIs, state engines, or schedulers (with unit tests and Hub parity);
  3. A single scoped client UI or Settings refinement (aligned in an Issue with Light & Dark screenshots).
  Unaligned oversized PRs may be asked to split into small independent PRs or respectfully closed.
- **Keep Feature PRs Clean**: Do not include unrelated edits to `CONTRIBUTING.md` or personal local AI/workflow rules inside feature PRs.
- **AI-Assisted Contributions**: Using AI coding tools is welcome, provided **you personally read, trim, and verify every line** before opening a PR. Please disclose AI assistance in the PR template and avoid submitting unreviewed multi-thousand-line AI outputs or speculative abstractions for the maintainer to audit.
- **Commit style & PR description**: Conventional Commits (`fix(ios): ...`, `feat(gateway): ...`, `docs: ...`) are appreciated. Explain *what* changed, *why*, and *how you verified it*, attach Light & Dark screenshots for UI changes, reference related Issues (`Fixes #123`), and double-check `git diff` so `.env`, tokens, pairing URLs, or keystores are never staged.

### 5. Merge Criteria & Maintainer Policy

Passing CI (`build`, `web`, `android`, `ios`) is **necessary, not sufficient**. Merge decisions are evaluated on five criteria:

1. **Atomic & Reviewable**: Single clear scope, minimal blast radius, clean diff.
2. **Product & UI Alignment**: Respects Multigravity's local-first, low-intrusion, opt-in mobile design.
3. **Security & Store Compliance**: Zero regression in E2EE, bridge/sandbox safety, backward compatibility, iOS 18+ support, or Android `play` compliance.
4. **Verification Evidence**: Green CI, focused unit tests for logic changes, and Light & Dark screenshots for UI changes.
5. **Long-Term Maintainability**: The maintainer must be able to understand, debug, and support the code across OS upgrades and production incidents.

Accepted PRs are typically merged via **Squash and merge** so `main` stays linear and cleanly revertible. For larger PRs that combine valuable fixes with out-of-scope or high-maintenance modules, the maintainer may ask you to split out the clean subset—or, with clear explanation and full `Co-authored-by` credit, selectively integrate the aligned modules onto `main` and summarize what was merged, what was deferred, and how to split future contributions.

### 6. Bug Reports & Good First Contributions

- **Reporting bugs**: Please include OS / app version, `mgy` version, reproduction steps, and sanitized logs (redact any pairing tokens or subdomains; `v1.3.1+` supports one-tap sanitized diagnostic export by long-pressing the Settings icon on the home screen).
- **Great places to start**: Reproducible bug fixes, localization polish across supported languages, documentation clarifications, and unit tests for gateway/client edge cases.

---

<a id="zh-hans"></a>
## 简体中文

感谢你关注并参与 **Multigravity**（`antigravity-mobile`）开源共建！欢迎提交 Bug 反馈、修复补丁、多语言润色、文档改进与高质量 Pull Request。

由于 `main` 分支直接面向 **iOS（App Store）、Android、Web 工作台与 Go 网关（`mgy`）**的日常活跃用户，每一次合并都意味着长期的线上维护、商店审核与安全责任。动手前先核对以下边界，能大幅减少返工与沟通成本。

### 1. 仓库目录导览

| 目录 | 职责说明 |
| :--- | :--- |
| `cmd/gateway/` | 本地网关 `mgy` 命令行入口、配对、自更新与启动引导 |
| `cmd/relay/` | 可自托管的零知识端到端加密（E2EE）中继服务端 |
| `internal/` | Go 网关核心逻辑（`proxy`、`e2ee`、`tunnel`、`relay`、`cockpit`、`notifier`、`auth`、`hub`、`updater` 等） |
| `ios/` | 原生 SwiftUI iOS / iPadOS 客户端、灵动岛 Live Activity 与桌面小组件扩展（兼容 iOS 18.0+） |
| `android/` | 原生 Kotlin + Jetpack Compose 客户端（`direct` / `play` 双变体，`compileSdk = 36`，`minSdk = 26`） |
| `web/` | 内嵌 PC 桌面工作台与移动 PWA（原生 HTML/CSS/JS，无前端构建步骤） |
| `scripts/` | 安装脚本（`install.sh`、`install.ps1`）、自建中继脚本与无状态 APNs Worker |
| `skills/` | 内置 Agent Skills（`skills/multigravity-setup/SKILL.md`） |
| `docs/` | 多语言安装测试、iOS 编译、Hub、IPv6 与自建中继文档 |

### 2. 设计原则与核心边界

提 PR 前请先确认以下约定，能大幅减少返工与 Review 往返：

1. **低侵入 UI、默认保守（Opt-In）与跨端对齐**
   - 遵循三级侵入顺序：优先 **(1) 零 UI 侵入**（在网关/传输/数据层解决），其次 **(2) 隐式渐进增强**（复用既有组件与手势，不增加视觉噪音）；任何 **(3) 显式 UI 改动**（新增可见按钮、常驻胶囊、横幅、弹窗、设置项，或重写输入栏/主列表布局与手势）**必须先开 Issue 对齐方案并附深浅色截图再写代码**。
   - **进阶模式与重度交互默认关闭**：新增工作台类布局、进阶交互或变更默认行为的功能，在全新安装下原则上保持**默认关闭**、由用户按需手动开启，避免未经对齐就改变既有用户的默认体验。
   - **开关作用域严格隔离**：归属于某一可选模式的配套操作、按钮或面板，应严格受对应开关门控；关闭时保持完整经典路径与经典界面，不向默认界面泄漏额外入口。
   - **一级设置页克制与三端对齐**：同类配置优先收敛至二级子页，避免一级设置页持续堆叠；面向核心体验的新增开关或交互形态，建议统筹考虑 **iOS / Android / Web** 三端一致性（单端先行时请在 PR 中说明其余端的兼容与对齐思路）。
2. **视觉、多语言与版本兼容**
   - **避免使用洋红 / 亮紫红 / 玫红配色**（如 `#BF5AF2`、`#9333EA`、`#A855F7`、`#EC4899`、SwiftUI `.purple` / `.pink`），优先使用暗/浅双模式协调的靛蓝、蓝、青绿、琥珀、翠绿与中性灰。
   - 仓库持续扩充多语言支持。新增用户可见文案时，请尽量同步覆盖**当前仓库已支持的全部语种**（实际语种列表以各端本地化目录为准，或在 PR 中注明待补语种），并保持翻译数据与业务代码解耦：
     - **Web**：`web/i18n/*.json`（修改后运行 `python3 scripts/sync-web-i18n-gz.py` 同步 `.json.gz`，勿将字典写回 JS 源码）；
     - **Android**：`android/app/src/main/assets/i18n/*.json`（勿硬编码进 Kotlin 源码）；
     - **iOS**：`ios/Multigravity/Localizable.xcstrings`（保持原生 `.xcstrings` 结构与既有词条）。
   - 保持 **iOS 18.0+** 向下兼容：涉及 iOS 26/27 新特性（如 Liquid Glass）必须用 `#available(iOS 26.0, *)` 隔离并提供降级表现。
3. **技术栈一致性与长期可维护性**
   - 优先沿用各端主流原生技术栈：iOS 优先使用纯 **SwiftUI**、Android 优先使用 **Jetpack Compose**、Web 保持零打包原生 **HTML/CSS/JS**。
   - 考虑到后续系统大版本升级与长期维护的便利性，请避免未经讨论就引入大段老一代框架桥接，或触及框架内部私有视图、私有代理/行为拦截等非标准手段；如因性能或交互限制确需采用底层或内部机制，**请先在 Issue 中说明收益、替代方案与维护代价，达成一致后再实现**。
4. **Android 双 Flavor 严格隔离（`direct` 与 `play`）**
   - `direct`（`com.antigravity.mobile`）：GitHub Releases 直装版，包含应用内自更新、`REQUEST_INSTALL_PACKAGES` 与内联相册网格权限（`android/app/src/direct/`）。
   - `play`（`com.ghsaimo.multigravity`）：Google Play 合规版，**严禁包含任何自更新代码、`REQUEST_INSTALL_PACKAGES` 或 `READ_MEDIA_IMAGES` 权限**（`android/app/src/play/`，使用系统免权限 Photo Picker）。
   - 请勿将自更新或广域媒体权限泄漏到 `android/app/src/main/` 或 `android/app/src/play/`，也不要提交任何签名密钥（`*.jks`、`*.keystore`）或 `android/local.properties`。
5. **安全、向后兼容与稳定性边界**
   - **本地优先隐私与产品范围**：严禁削弱 `RelayGuardMiddleware` / E2EE 强制加密、放宽工作区路径安全校验（`.env`、SSH 密钥、凭证库）、打印敏感正文日志，或引入任何第三方反代/提取 OAuth 凭据、埋点统计、行为追踪与广告 SDK。项目聚焦于 **Google Antigravity IDE / `agy` CLI** 的原生深度移动体验，重大架构变更、新跨端状态机或非 Antigravity 生态集成请先在 Issue 讨论。
   - **桥接与沙箱边界**：涉及 WebView / JS 桥接或跨边界能力暴露（如剪贴板、系统弹窗、外部跳转、子帧隔离等），须具备明确的用户手势/来源校验、频控及完整的回调生命周期兜底，防止异常或第三方内容越权调用、伪造界面或引发宿主崩溃。
   - **跨版本兼容与优雅降级**：客户端与网关之间新增协议字段、请求头或优化发送路径时，应做好能力探测或向后兼容回退，确保新旧版本混连时无损降级，不出现静默丢数据或功能不可用。
   - **持久化、缓存与多机一致**：涉及磁盘持久化或后台任务/队列调度时，应考虑异常中断恢复与可重试/不可重试错误区分；本地缓存应落在系统缓存目录并做好去重与容量上限控制，避免在 UI 渲染主线程做同步磁盘扫描，大体积媒体优先流式读写；新增或调整网关接口时，如涉及多机 **Hub**（`internal/hub/`）场景，请同步评估远程节点转发与聚合行为。

### 3. 提交 PR 前的本地校验命令

请按修改范围在本地执行对应校验（与 `.github/workflows/ci.yml` 保持一致）：

#### Go 网关 / 中继（`cmd/`、`internal/`）
需安装与 `go.mod` 一致的 Go 版本：
```bash
go vet ./...
go build ./...
go test ./...
# 本地快速回归迭代（跳过实时退避/守护轮询、联网探测、超大夹具与 git 子进程集成测试）：
go test -short ./...
```
> **跨平台提示**：GitHub CI 会在 Ubuntu Linux 与 Windows（`windows-latest`）上运行全量 `go test ./...`。单测请勿写死 macOS 专属路径或依赖本机真实 `~/.gemini` / `%USERPROFILE%` 目录，需要隔离家目录时统一使用 `internal/testutil` 提供的 `testutil.TempHome(t)`（或 `testutil.SetHome(t, dir)`），一次性隔离 `HOME`、`USERPROFILE`、`APPDATA`、`LOCALAPPDATA` 与 XDG 目录。

#### Web / PWA（`web/`）与 APNs Worker（`scripts/cloudflare-apns-worker/`）
需安装 Node.js（修改 `web/i18n/*.json` 时需 Python 3）：
```bash
python3 scripts/sync-web-i18n-gz.py --check
for f in web/js/*.js web/sw.js; do node --check "$f"; done
node --test web/i18n_test.mjs web/nav_sort_test.mjs web/media_render_test.mjs web/error_diagnostics_test.mjs
# 若修改了 APNs Worker：
node --test scripts/cloudflare-apns-worker/worker.test.mjs
```

#### Android（`android/`）
需安装 JDK 17（Temurin）与 Android SDK 36：
```bash
cd android
./gradlew compileReleaseKotlin --no-daemon
# 可选：运行双变体单元测试
./gradlew testDirectDebugUnitTest testPlayDebugUnitTest --no-daemon
```

#### iOS（`ios/`）
需 macOS 与 Xcode（无签名编译校验即可，真机联调详见 [iOS 本地编译指南](docs/ios_build_guide.md)）：
```bash
xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO
```

### 4. PR 粒度、体积与 AI 辅助开发规范

- **直接提 PR vs 先开 Issue 对齐**：
  - **欢迎直接提 PR**：单点明确 Bug 修复（附单测）、多语言翻译润色、文档与排障改进、补充单测、小体积零 UI 侵入性能优化。
  - **必须先开 Issue 对齐**：新跨端协议或持久化同步状态机、显式 UI 布局/输入栏/手势改版、涉及框架底层/私有机制的变通方案、触碰 E2EE/认证/中继/签名核心逻辑，或核心业务源码净增超过 **~500–800 行**（不含纯翻译/生成文件）的 PR。
- **一 PR 一模块，避免未对齐的“全家桶”大 PR**：不要把安全改动、底层重构、新协议与 UI 大改打包进单个 PR 或未事先对齐的多 PR 堆栈。建议按模块拆分为独立小 PR，便于快速评审与精准合入，例如：
  1. 后端底层性能 / 解析修复（零 UI 侵入，评审最快）；
  2. 新后端接口 / 状态或调度能力（附单测及必要的 Hub 适配）；
  3. 前端单一交互或设置改版（先 Issue 对齐，附深浅色对比截图）。
  未经对齐的超大 PR，维护者有权要求拆分为独立小 PR 或礼貌关闭。
- **保持功能 PR 范围纯净**：请勿在功能 PR 中夹带对 `CONTRIBUTING.md` 或个人本地工作流/AI 规则文件的无关修改。
- **AI 辅助开发的自审义务**：欢迎使用 AI 编程工具，但提交者必须**亲自逐行复核、精简并实测验证所有改动**，在 PR 模板中如实勾选 AI 辅助声明，切勿把未经筛选的数千/上万行 AI 生成代码或过度抽象直接抛给维护者审计。
- **提交规范与脱敏自查**：推荐使用 Conventional Commits（`fix(ios): ...`、`feat(gateway): ...`、`docs: ...`）；PR 正文写清改动目的、验证方式并关联 Issue（`Fixes #123`），UI 改动附深浅色对比截图；提交前务必核对 `git diff`，不误提交 `.env`、配对 Token、专属子域名或私有密钥。

### 5. 合并依据与维护策略

通过四端 CI（`build`、`web`、`android`、`ios`）是**必要条件，而非充分条件**。维护者按以下 5 条依据决定是否合并：

1. **单主题且可评审**：改动聚焦、影响面可控、Diff 清晰易读。
2. **契合产品与低侵入 UI 方向**：符合本地优先、默认保守（Opt-In）与移动端零冗余心智负担的产品定位。
3. **安全、兼容与合规零退化**：不削弱 E2EE 与桥接安全边界，保持新旧版本兼容、iOS 18+ 支持及 Android `play` 变体合规隔离。
4. **验证证据充分**：四端 CI 全绿，逻辑变更附对应单测，UI 变更附深浅色截图。
5. **维护者可长期接手**：在后续系统升级与线上排障中，维护者必须能在短时间内看懂并独立维护该段代码。

**合并方式**：
- 通过评审的 PR 默认采用 **Squash and merge** 合入，保持 `main` 历史线性且支持一键无损 `git revert`。
- 对于同时包含高价值改动与待商榷/高维护风险模块的较大 PR，维护者可能要求拆出独立子项重提；或在说明理由并完整保留 `Co-authored-by` 署名的前提下，按模块选择性吸收已对齐部分合入 `main`，并在原 PR 中反馈已合入清单、未合入原因与后续拆 PR 建议。

### 6. 反馈 Bug 与适合上手的贡献方向

- **反馈 Bug**：请注明系统/App 版本、`mgy` 网关版本、复现步骤与脱敏日志（`v1.3.1+` 支持在 App 首页长按设置图标一键导出脱敏诊断日志）。
- **推荐上手方向**：可复现的单点 Bug 修复、多语言翻译打磨、排障文档补全以及网关/客户端边界场景单元测试。
