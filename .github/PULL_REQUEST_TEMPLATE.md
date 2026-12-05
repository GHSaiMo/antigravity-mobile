## Summary / 变更摘要

<!-- Describe what this PR changes and why in 2–4 concise bullet points. -->
<!-- 用 2–4 条简明要点说明本次改了什么、解决什么问题。 -->

- 
- 

Related Issue / 关联 Issue: <!-- e.g. Closes #45 / Refs #33 / N/A -->

## Change Type / 改动类型

- [ ] Bug fix / 缺陷修复
- [ ] Performance or gateway optimization / 性能或网关底层优化
- [ ] Localization or documentation / 多语言翻译润色或文档
- [ ] Test coverage / 单元测试补充
- [ ] Feature or UI enhancement (aligned in Issue #___) / 新功能或 UI 改进（已在 Issue 对齐）

## Scope & UI Intrusion Check / 粒度与 UI 侵入自检

- [ ] **Single focused module**: This PR addresses one clear module/issue, avoids bundling unrelated refactors or unaligned stacked rewrites, and excludes personal workflow/rule edits.（单模块聚焦提交，未夹带无关重构、未对齐大改或个人规则修改）
- [ ] **Opt-in defaults & scoping** (if adding a new mode/toggle): Defaults to OFF on fresh installs and does not leak extra controls into the classic UI.（新增进阶模式/开关默认关闭，未向经典界面泄漏额外入口）
- [ ] **UI Intrusion Tier** (select one / 请单选):
  - [ ] Zero UI intrusion (backend / gateway / transport / test only)（零 UI 侵入）
  - [ ] Implicit progressive enhancement (reuses existing views/gestures, zero extra clutter)（隐式渐进增强）
  - [ ] Explicit UI change — pre-aligned in Issue #___ and Light + Dark screenshots attached below（显式 UI 改动，已在 Issue 对齐并附深浅色截图）

## Security, Compatibility & Compliance / 安全、兼容与合规自检

- [ ] Does not weaken E2EE / `RelayGuardMiddleware` / workspace path allowlist, and introduces no proxy, credential extraction, or analytics/tracking SDK.（未削弱 E2EE 与路径安全，无反代/抽凭据或埋点追踪）
- [ ] Uses each platform's primary native stack (if lower-level/internal framework mechanisms are required, aligned in Issue #___), and enforces gesture/origin/callback safeguards on any WebView/JS bridges.（沿用主流原生技术栈，涉及底层/私有机制已在 Issue 对齐；WebView/JS 桥接具备手势、来源与回调兜底）
- [ ] Preserves backward compatibility with older gateways/clients on new protocol paths, keeps caches in system cache directories, and avoids synchronous disk scans on UI render threads.（新协议/发送路径具备向后兼容降级，缓存与 IO 不阻塞 UI 主线程）
- [ ] Keeps iOS 18.0+ compatibility (`#available(iOS 26.0, *)` for iOS 26+ APIs) and avoids magenta/fuchsia accent hues.（保持 iOS 18.0+ 向下兼容，未引入洋红/亮紫红配色）
- [ ] Keeps Android `direct` vs `play` isolation (no self-update, `REQUEST_INSTALL_PACKAGES`, or `READ_MEDIA_IMAGES` leaked into `src/main/` or `src/play/`) and commits no `.jks` / `local.properties` / secrets.（保持 Android 双变体隔离，未触碰签名或泄露密钥）

## Verification / 本地验证

<!-- Check the verifications you actually ran (see CONTRIBUTING.md). -->

- [ ] Go: `go vet ./... && go build ./... && go test ./...`
- [ ] Web / Worker: `python3 scripts/sync-web-i18n-gz.py --check && for f in web/js/*.js web/sw.js; do node --check "$f"; done && node --test web/i18n_test.mjs web/nav_sort_test.mjs web/media_render_test.mjs web/error_diagnostics_test.mjs`
- [ ] Android: `cd android && ./gradlew compileReleaseKotlin --no-daemon`
- [ ] iOS: unsigned `xcodebuild` build passed
- [ ] Added or updated unit tests for behavioral changes / 已补充或更新单测

### Screenshots / 截图（仅 UI 改动必填，请附深浅色对比）

<!-- Paste Light & Dark mode screenshots here if UI was modified. -->

## AI-Assisted Disclosure / AI 辅助声明

- [ ] Not AI-assisted / 纯手工编写
- [ ] AI-assisted — I have personally read, trimmed, and verified every changed line in this PR.（使用 AI 辅助编写，本人已逐行复核、精简并实测验证）
