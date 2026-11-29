> 🧪 **预发布测试版 / Pre-release Build (`v1.3.0-beta.1`)**
>
> - 此版本仅供灰度内测与尝鲜体验，**不会推送给正式版用户**（`mgy update`、Android 应用内自动更新及一键安装脚本均自动跳过预发布版，`v1.2.9` 仍保持为 `Latest` 正式版）。
> - **网关更新至本测试版**：运行 `mgy update v1.3.0-beta.1`；测试完毕后运行 `mgy update` 即可切回最新正式版。
> - **Android 测试安装**：直接下载下方 `Multigravity-v1.3.0-beta.1.apk` 安装即可（`versionCode 47`，沿用与 `v1.2.7+` 相同的独立私有正式签名，可直接覆盖升级，后续亦可无缝升至 `v1.3.0` 正式版）。
> - **iOS 测试安装**：通过 **[TestFlight 公开测试链接](https://testflight.apple.com/join/YM7f4aSK)** 加入并安装 `1.3.0 (56)`；或下载下方 `Multigravity-v1.3.0-beta.1-unsigned.ipa` 自签侧载（自签版不包含官方远程 APNs 推送）。
>
> ---
>
> - This is a **Pre-release** build for grayscale testing and **will not be pushed to stable users** (`mgy update`, Android in-app updater, and install scripts ignore pre-releases; `v1.2.9` remains the `Latest` stable release).
> - **Gateway CLI**: run `mgy update v1.3.0-beta.1` to install this beta, or `mgy update` anytime to return to the latest stable release.
> - **Android**: download and install `Multigravity-v1.3.0-beta.1.apk` below (`versionCode 47`, signed with the same private release keystore as `v1.2.7+` for seamless in-place upgrades).
> - **iOS**: join via **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and install `1.3.0 (56)`, or sideload `Multigravity-v1.3.0-beta.1-unsigned.ipa` attached below (self-signed builds do not receive official remote APNs push).

---

## 🇨🇳 简体中文更新说明

### ✨ `v1.3.0-beta.1` 核心改动（自 `v1.2.9` 以来）

- 🗂️ **首页会话列表双排序模式与零侵入入口（Gateway / iOS / Android / Web）**：
  - 支持「**最近活跃**」（默认：`待审批 → 置顶 → 运行中 → 最后活跃时间`）与「**创建时间**」（稳定模式：`待审批 → 置顶 → 创建时间`，**多任务并行时不再因运行态或输出步骤上下跳动**）；
  - **首页零新增常驻按钮**：短按首页左上角齿轮照常打开设置，**长按齿轮（Web 同时支持右键）**即可弹出快捷菜单切换排序或打开设置；同时在「设置 → 外观与主题 → 会话排序」与 iOS/Android 既有项目筛选菜单底部提供入口，并在「使用技巧与快捷手势」中补充长按齿轮说明。
- ⚡ **光标感知斜杠命令与胶囊封装（iOS / Android / Web）**：
  - 即使输入框中已有文字，将光标移到最前面或中间补打 `/`（例如 `"/帮我..."`、`"/go帮我..."`、`"hello /pl world"`）均可实时呼出斜杠命令菜单；
  - 选中命令后仅精确剥离光标处的 `/xxx` 片段与多余水平空格，原位恢复光标并完整保留前后正文，命令自动封装为既有斜杠胶囊；自动避开输入法拼音组合态、URL（`https://`）、英文词组（`Go/Rust`）及已有 Unix 路径（`"/|Users/foo"`）。
- 💡 **全生命周期一次性错峰功能发现气泡（iOS / Android / Web）**：
  - 为隐藏高频交互新增轻量非模态深灰引导气泡：**仅在距首次使用满 24 小时后**且用户**从未主动触发过对应功能**时弹出，全生命周期最多 1 次（约 5.5 秒自动消失），并且严格错峰（单次会话最多一条，不与滑动卡片提示或底部模型长按提示同屏重叠）：
    - 首页首卡左下角文件夹/气泡图标（严格保持仅图标可点，避免误触文字）：`轻点图标按项目筛选`（iOS / Android）；
    - 首页左上角设置齿轮：`长按设置可切换会话排序`（iOS / Android / Web）；
    - 会话右上角工具按钮：`长按可快切 Agent 权限`（iOS / Android / Web），同时修正 Web 设置页中关于全局权限的旧文案。
- 🧭 **修复 `Continue` 出现时胶囊栏无法横移 & 主动作前置至 `➕` 右侧（iOS / Android / Web）**：
  - **iOS**：使用 UIKit 协调手势层替换模型 / Workflow / Commit 胶囊上独占的 SwiftUI 长按拖拽手势，长按触发前与外层横向 `ScrollView` 并发协作，彻底解决胶囊栏溢出时无法横向滑动的问题；
  - **Android**：将胶囊栏 `16dp` 左右内边距移入 `.horizontalScroll(...)` 内部，消除边缘截断；
  - **Web**：为模型胶囊补齐 `pointermove` 超阈值取消长按计时器，补充 `flex-shrink: 0` 与 `touch-action: pan-x`，并在左边缘右滑返回手势中排除胶囊栏；
  - 三端同步将 `Continue` 与 `Proceed` 前置到 `➕` 按钮紧右侧，异常中断或方案就绪时一屏直达，无需再向右滑找按钮。
- 🌍 **四语本地化同步**：上述全部新增入口、手势说明与引导文案均已补齐简体中文 / 繁體中文 / English / 日本語。
- 📦 **本测试版全端版本对齐**：iOS `1.3.0`（Build `56`）；Android `1.3.0-beta.1`（`versionCode 47`）；网关 `mgy` `1.3.0-beta.1`；Web / PWA Service Worker `v96`。

---

## 🇺🇸 English Release Notes

### ✨ What's New in `v1.3.0-beta.1` (since `v1.2.9`)

- 🗂️ **Conversation List Sort Modes with Zero-Clutter Controls (Gateway / iOS / Android / Web)**:
  - Switch between **Recently Active** (default: `Pending Action → Pinned → Running → Last Active`) and **Created Time** (stable mode: `Pending Action → Pinned → Created Time`, keeping parallel running tasks pinned in place without jumping as steps stream);
  - **Zero new header icons**: tap the top-left gear on Home to open Settings as usual, or **long-press it (right-click on Web)** to quickly toggle sort order; also available under **Settings → Appearance → Conversation Order**, at the bottom of the iOS/Android workspace filter menu, and documented in **Tips & Gestures**.
- ⚡ **Cursor-Aware Slash Commands & Capsule Wrapping (iOS / Android / Web)**:
  - Even with existing draft text, moving the cursor to the beginning or middle of the input and typing `/` (e.g., `"/help..."`, `"/go help..."`, `"hello /pl world"`) opens the slash command picker;
  - Selecting a command removes only the `/query` token at the cursor (plus redundant horizontal spaces), restores the cursor in place, preserves surrounding text, and wraps the command into the structured slash-command capsule bar while ignoring IME composition, URLs, `Go/Rust`, and Unix path continuations (`"/|Users/foo"`).
- 💡 **Staggered One-Time Lifecycle Discovery Tooltips (iOS / Android / Web)**:
  - Non-modal dark translucent tooltips shown **at most once in the app's lifetime**, **only ≥ 24 hours after first use** and only if the user hasn't already discovered the gesture, strictly staggered across sessions so tooltips never collide with each other, the card-swipe peek hint, or the model long-press tip:
    - Home first card bottom-left folder/chat icon (hit target stays strictly icon-only to prevent accidental taps): `Tap icon to filter by project` (iOS / Android);
    - Home top-left Settings gear: `Long-press Settings to sort chats` (iOS / Android / Web);
    - Chat top-right Tools button: `Long-press to switch Agent permissions` (iOS / Android / Web), plus corrected Web Settings copy for global permissions.
- 🧭 **Fixed Capsule Bar Horizontal Scrolling & Promoted `Continue` / `Proceed` Next to `➕` (iOS / Android / Web)**:
  - **iOS**: Replaced exclusive SwiftUI long-press-then-drag gestures on Model / Workflow / Commit chips with a UIKit-coordinated gesture overlay that cooperates smoothly with the horizontal `ScrollView` pan gesture until long-press engages;
  - **Android**: Moved `16dp` horizontal padding inside `.horizontalScroll(...)` for clean edge-to-edge scrolling;
  - **Web**: Cancelled model chip long-press timers on `pointermove > 10px`, added `flex-shrink: 0` and `touch-action: pan-x`, and excluded `.quick-actions-chips` from left-edge swipe-back;
  - Moved `Continue` and `Proceed` immediately to the right of `➕` across all clients so recovery and plan approval are immediately reachable without scrolling.
- 🌍 **4-Language Localization**: All new labels, gesture tips, and tooltips are localized in Simplified Chinese, Traditional Chinese, English, and Japanese.
- 📦 **Version Alignment**: iOS `1.3.0` (Build `56`), Android `1.3.0-beta.1` (`versionCode 47`), Gateway `mgy` `1.3.0-beta.1`, Web / PWA Service Worker `v96`.
