# Multigravity Documentation Hub / 文档中心 / 文件中心 / ドキュメント一覧 / Dokümantasyon Merkezi

<p align="center">
  <a href="../README.md">English README</a> &nbsp;|&nbsp;
  <a href="../README_ZH.md">简体中文 README</a> &nbsp;|&nbsp;
  <a href="../README_ZH_HANT.md">繁體中文 README</a> &nbsp;|&nbsp;
  <a href="../README_JA.md">日本語 README</a>
  <br />
  <sub>
    <a href="../README_TR.md">Türkçe README</a> &nbsp;|&nbsp;
    <a href="../README_VI.md">Tiếng Việt README</a> &nbsp;|&nbsp;
    <a href="../README_KO.md">한국어 README</a> &nbsp;|&nbsp;
    <a href="../README_PT_BR.md">Português (BR) README</a> &nbsp;|&nbsp;
    <a href="../README_RU.md">Русский README</a> &nbsp;|&nbsp;
    <a href="../README_ES.md">Español README</a> &nbsp;|&nbsp;
    <a href="../README_DE.md">Deutsch README</a> &nbsp;|&nbsp;
    <a href="../README_FR.md">Français README</a> &nbsp;|&nbsp;
    <a href="../README_ID.md">Bahasa Indonesia README</a> &nbsp;|&nbsp;
    <a href="../README_TH.md">ไทย README</a> &nbsp;|&nbsp;
    <a href="../README_IT.md">Italiano README</a> &nbsp;|&nbsp;
    <a href="../README_PL.md">Polski README</a> &nbsp;|&nbsp;
    <a href="../README_AR.md">العربية README</a> &nbsp;|&nbsp;
    <a href="../README_UK.md">Українська README</a> &nbsp;|&nbsp;
    <a href="../README_HE.md">עברית README</a> &nbsp;|&nbsp;
    <a href="../README_MS.md">Bahasa Melayu README</a>
  </sub>
</p>

> Current stable release / 当前稳定版本 / 目前穩定版本 / 現行安定版 / Güncel kararlı sürüm：**`v1.3.0`** (Antigravity `2.36.0` baseline)

---

## 📚 User & Deployment Guides / 使用与部署指南（5 语种全覆盖）

| Guide / 指南 | 简体中文 | 繁體中文 | English | 日本語 | Türkçe |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **Installation, Testing & Operations**<br/>全平台安装、自测与运维 | [installation_and_testing_guide.md](installation_and_testing_guide.md) | [installation_and_testing_guide_zh_hant.md](installation_and_testing_guide_zh_hant.md) | [installation_and_testing_guide_en.md](installation_and_testing_guide_en.md) | [installation_and_testing_guide_ja.md](installation_and_testing_guide_ja.md) | [installation_and_testing_guide_tr.md](installation_and_testing_guide_tr.md) |
| **Self-Hosted Relay (BYO-Relay)**<br/>自建零知识中继节点 | [self_hosted_relay_guide.md](self_hosted_relay_guide.md) | [self_hosted_relay_guide_zh_hant.md](self_hosted_relay_guide_zh_hant.md) | [self_hosted_relay_guide_en.md](self_hosted_relay_guide_en.md) | [self_hosted_relay_guide_ja.md](self_hosted_relay_guide_ja.md) | [self_hosted_relay_guide_tr.md](self_hosted_relay_guide_tr.md) |
| **Self-Hosted Relay Without Port 80**<br/>无 80 端口自建中继（DNS-01 / 443 ALPN / 非标准端口 / 免费域名） | [self_hosted_relay_no_port80_guide.md](self_hosted_relay_no_port80_guide.md) | — | [self_hosted_relay_no_port80_guide_en.md](self_hosted_relay_no_port80_guide_en.md) | — | — |
| **IPv6 Direct Connection**<br/>IPv6 双栈与原生 HTTPS 直连 | [ipv6_direct_guide.md](ipv6_direct_guide.md) | [ipv6_direct_guide_zh_hant.md](ipv6_direct_guide_zh_hant.md) | [ipv6_direct_guide_en.md](ipv6_direct_guide_en.md) | [ipv6_direct_guide_ja.md](ipv6_direct_guide_ja.md) | [ipv6_direct_guide_tr.md](ipv6_direct_guide_tr.md) |
| **Multi-Host Aggregation (`mgy hub`)**<br/>多机局域网聚合 Hub | [hub_guide.md](hub_guide.md) | [hub_guide_zh_hant.md](hub_guide_zh_hant.md) | [hub_guide_en.md](hub_guide_en.md) | [hub_guide_ja.md](hub_guide_ja.md) | [hub_guide_tr.md](hub_guide_tr.md) |
| **Antigravity CLI (`agy`) Integration**<br/>Antigravity CLI (`agy`) 接入与排查 | [agy_cli_guide.md](agy_cli_guide.md) | [agy_cli_guide_zh_hant.md](agy_cli_guide_zh_hant.md) | [agy_cli_guide_en.md](agy_cli_guide_en.md) | [agy_cli_guide_ja.md](agy_cli_guide_ja.md) | [agy_cli_guide_tr.md](agy_cli_guide_tr.md) |
| **Power Tools Account Backend (`MGY_ACCOUNT_BACKEND`)**<br/>Power Tools 多账号切号后端配置 | [powertools_account_backend_guide.md](powertools_account_backend_guide.md) | — | [powertools_account_backend_guide_en.md](powertools_account_backend_guide_en.md) | — | — |
| **iOS Local Build & Device Debugging**<br/>iOS 本地构建与真机调试 | [ios_build_guide.md](ios_build_guide.md) | [ios_build_guide_zh_hant.md](ios_build_guide_zh_hant.md) | [ios_build_guide_en.md](ios_build_guide_en.md) | [ios_build_guide_ja.md](ios_build_guide_ja.md) | [ios_build_guide_tr.md](ios_build_guide_tr.md) |

---

## 🛠️ Developer & Infrastructure References / 开发与基础设施参考

| Document / 文档 | Scope / 说明 |
| :--- | :--- |
| [Privacy Policy (`PRIVACY.md`)](../PRIVACY.md) | 4-language privacy policy (English / 简体中文 / 繁體中文 / 日本語) |
| [language_server RPC Notes (`ls_rpc_integration_notes.md`)](ls_rpc_integration_notes.md) | Antigravity `2.36.0` RPC baseline (370 methods), contract tests & gateway integration notes |
| [Android Build Environment (`android/docs/build_environment.md`)](../android/docs/build_environment.md) | Android toolchain (`Gradle 9.7.1`, `AGP 9.3.1`, `Kotlin 2.2.10`, `API 36`) & `direct`/`play` flavors |
| [APNs Push Relay Worker (`scripts/cloudflare-apns-worker/README.md`)](../scripts/cloudflare-apns-worker/README.md) | Self-hosting the stateless Cloudflare Worker for iOS APNs & Live Activities |
| [Tunnel & Relay Dispatcher Worker (`scripts/cloudflare-worker/README.md`)](../scripts/cloudflare-worker/README.md) | Self-hosting the multi-VPS relay pool (`RELAY_POOL`) & Cloudflare Tunnel dispatcher |
| [YoooClaw Hardware Bridge (`integrations/yoooclaw/README.md`)](../integrations/yoooclaw/README.md) | Wearable push-to-talk hardware bridge integration for `mgy` |
| [Third-Party Web Vendors (`web/js/vendor/README.md`)](../web/js/vendor/README.md) | Bundled offline `jsQR` and `KaTeX` (`mhchem` + fonts) audit manifest |
