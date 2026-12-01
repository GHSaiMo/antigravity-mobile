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

1. **Low-Intrusion UI (Keep Mobile Clean)**
   - Multigravity is a high-frequency mobile companion where simplicity and predictability matter more than exposing every desktop toggle.
   - If a problem can be solved silently in the gateway/data layer or via existing gestures/views, do not add new visible buttons, banners, pills, modals, or settings rows.
   - For any feature that adds visible UI elements or changes core navigation, please open an issue to align on the design first.
2. **Visual & Localization Consistency**
   - Avoid magenta / fuchsia / neon-purple accent colors (e.g., `#BF5AF2`, `#9333EA`, `#A855F7`, `#EC4899`, SwiftUI `.purple` / `.pink`); stick to Indigo, Blue, Teal/Cyan, Amber, Emerald, and Slate tones that work cleanly in both dark and light modes.
   - The app supports 4 locales (**English**, **简体中文**, **繁體中文**, **日本語**). When adding user-facing strings, please update all 4 locales (or clearly note missing translations in your PR description).
   - Keep **iOS 18.0+** compatibility intact: guard iOS 26/27-only APIs (such as Liquid Glass) with `#available(iOS 26.0, *)` and provide graceful fallbacks.
3. **Android Flavor Isolation (`direct` vs `play`)**
   - `direct` (`com.antigravity.mobile`): GitHub Releases / sideload build — owns in-app self-update, `REQUEST_INSTALL_PACKAGES`, and inline photo-grid media permissions (`android/app/src/direct/`).
   - `play` (`com.ghsaimo.multigravity`): Google Play build — strictly **zero** self-update code, zero `REQUEST_INSTALL_PACKAGES`, and zero `READ_MEDIA_IMAGES` permissions (`android/app/src/play/`, uses permission-less Android Photo Picker).
   - Never move self-update logic or restricted storage/media permissions into `android/app/src/main/` or `android/app/src/play/`, and never commit signing keystores (`*.jks`, `*.keystore`) or `android/local.properties`.
4. **Local-First Privacy & Product Scope**
   - Do not introduce third-party analytics, tracking, or ad SDKs.
   - Multigravity focuses on deep native parity with **Google Antigravity IDE / `agy` CLI**. Please open an issue before proposing major architectural changes or integrations with unrelated coding agents.

### 3. Local Verification Before Opening a PR

Run the checks matching the directories you changed (these mirror `.github/workflows/ci.yml`):

#### Go Gateway / Relay (`cmd/`, `internal/`)
Requires Go matching `go.mod`.
```bash
go vet ./...
go build ./...
go test ./...
```
> **Cross-platform note**: CI runs on Ubuntu Linux. Avoid hardcoding macOS-only paths or relying on a real `~/.gemini` directory in tests — use `t.Setenv("HOME", t.TempDir())`.

#### Web / PWA (`web/`) & Cloudflare APNs Worker (`scripts/cloudflare-apns-worker/`)
Requires Node.js.
```bash
for f in web/js/*.js web/sw.js; do node --check "$f"; done
node --test web/media_render_test.mjs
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
Requires macOS with Xcode (unsigned build check — no signing certificate required; see [iOS Build Guide](docs/ios_build_guide_en.md) for device debugging):
```bash
xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO
```

### 4. Pull Request Guidelines

- **Keep PRs focused**: One bug fix or feature per PR; avoid mixing unrelated refactors or formatting churn.
- **Commit style**: Conventional Commits are appreciated (e.g., `fix(ios): ...`, `feat(gateway): ...`, `docs: ...`).
- **PR description**: Explain *what* changed, *why*, and *how you verified it*. Include before/after screenshots for UI changes and reference any related issue (`Fixes #123`).
- **Never commit secrets**: Double-check `git diff` so `.env`, tokens, pairing URLs, or keystores are never staged.

### 5. Bug Reports & Good First Contributions

- **Reporting bugs**: Please include OS / app version, `mgy` version, reproduction steps, and sanitized logs (redact any pairing tokens or subdomains).
- **Great places to start**: Reproducible bug fixes, i18n polish across the 4 languages, documentation clarifications, and unit tests for gateway/client edge cases.

---

<a id="zh-hans"></a>
## 简体中文

感谢你关注并参与 **Multigravity**（`antigravity-mobile`）开源共建！欢迎提交 Bug 反馈、修复补丁、多语言润色、文档改进与高质量 Pull Request。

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
| `docs/` | 四语安装测试、iOS 编译、Hub、IPv6 与自建中继文档 |

### 2. 设计原则与核心边界

提 PR 前请先确认以下约定，能大幅减少返工与 Review 往返：

1. **低侵入 UI 原则（保持移动端简洁）**
   - 能通过网关/数据层静默修复，或复用既有组件与手势渐进增强解决的问题，**尽量不新增可见按钮、常驻胶囊、横幅、弹窗或多余设置项**。
   - 如需改动主聊天页、输入栏或新增显式 UI 入口，建议先开 Issue 对齐方案再动手。
2. **视觉、多语言与版本兼容**
   - **避免使用洋红 / 亮紫红 / 玫红配色**（如 `#BF5AF2`、`#9333EA`、`#A855F7`、`#EC4899`、SwiftUI `.purple` / `.pink`），优先使用暗/浅双模式协调的靛蓝、蓝、青绿、琥珀、翠绿与中性灰。
   - 客户端覆盖四语（**简体中文**、**繁體中文**、**English**、**日本語**），新增界面文案请尽量同步补齐四语（或在 PR 中注明待补语种）。
   - 保持 **iOS 18.0+** 向下兼容：涉及 iOS 26/27 新特性（如 Liquid Glass）必须用 `#available(iOS 26.0, *)` 隔离并提供降级表现。
3. **Android 双 Flavor 严格隔离（`direct` 与 `play`）**
   - `direct`（`com.antigravity.mobile`）：GitHub Releases 直装版，包含应用内自更新、`REQUEST_INSTALL_PACKAGES` 与内联相册网格权限（`android/app/src/direct/`）。
   - `play`（`com.ghsaimo.multigravity`）：Google Play 合规版，**严禁包含任何自更新代码、`REQUEST_INSTALL_PACKAGES` 或 `READ_MEDIA_IMAGES` 权限**（`android/app/src/play/`，使用系统免权限 Photo Picker）。
   - 请勿将自更新或广域媒体权限泄漏到 `android/app/src/main/` 或 `android/app/src/play/`，也不要提交任何签名密钥（`*.jks`、`*.keystore`）或 `android/local.properties`。
4. **本地优先隐私与产品边界**
   - 严禁引入第三方统计、行为追踪或广告 SDK。
   - 项目聚焦于 **Google Antigravity IDE / `agy` CLI** 的原生深度移动体验；涉及重大架构变更或非 Antigravity 生态集成请先在 Issue 讨论。

### 3. 提交 PR 前的本地校验命令

请按修改范围在本地执行对应校验（与 `.github/workflows/ci.yml` 保持一致）：

#### Go 网关 / 中继（`cmd/`、`internal/`）
需安装与 `go.mod` 一致的 Go 版本：
```bash
go vet ./...
go build ./...
go test ./...
```
> **跨平台提示**：GitHub CI 运行在 Ubuntu Linux 上。单测请勿写死 macOS 专属路径或依赖本机真实 `~/.gemini` 目录，需要 HOME 时统一使用 `t.Setenv("HOME", t.TempDir())`。

#### Web / PWA（`web/`）与 APNs Worker（`scripts/cloudflare-apns-worker/`）
需安装 Node.js：
```bash
for f in web/js/*.js web/sw.js; do node --check "$f"; done
node --test web/media_render_test.mjs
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

### 4. PR 与反馈建议

- **聚焦单一目标**：一个 PR 专注解决一个 Bug 或功能点，避免夹带无关格式化改动。
- **提交信息风格**：推荐使用 Conventional Commits（如 `fix(ios): ...`、`feat(gateway): ...`、`docs: ...`）。
- **PR 说明**：写清改动目的、验证方式并关联对应 Issue（`Fixes #123`）；涉及 UI 改动请附前后对比截图。
- **脱敏自查**：提交前请核对 `git diff`，确保不误提交 `.env`、配对 Token、专属子域名或私有密钥。
