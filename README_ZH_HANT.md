# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <b>繁體中文</b> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Google Antigravity AI Agent 的全端行動與遠端伴侶。**  
> 隨時隨地，在 iPhone、iPhone Duo、iPad、Android 或手機瀏覽器上即時對話、審批決策、排程多代理工作流，並掌握上下文水位與額度消耗。  
> ✨ **核心亮點**：原生 **iOS / Android 5 小時與每週額度桌面小工具**、**動態島與鎖定畫面一鍵審批**、**獨立 Apple Watch 伴侶（`v1.3.9`）**，以及**手機端 localhost 前端即時預覽與網頁元素選取** —— MIT 開源免費、20 語原生介面。  
> 🔒 **本機官方直連 · 零憑證擷取**：本機 Go 閘道透過官方本機 **ConnectRPC** 協定直連你電腦上執行的正版 Antigravity，**絕不擷取 Google OAuth 憑證、非第三方 API 轉發、不做帳號池輪詢**；遠端鏈路強制 `mgy-e2ee-v1` 零知識端對端加密，選用多帳號備用額度僅按需懶載入、不背景輪詢。  
> 
> *程式碼倉庫維持為 `antigravity-mobile`，產品對外正式品牌命名為 **Multigravity**，全域命令列工具為 **`mgy`**。*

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
[![Telegram](https://img.shields.io/badge/Telegram-@mgyapp-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/mgyapp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/zh_hant/hero.jpg" alt="Multigravity —— Google Antigravity 的原生行動伴侶" width="760" />
</p>

<p align="center">
  🌐 <b>官網</b>：<a href="https://multigravity.app/zh-hant.html">multigravity.app/zh-hant.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>：<a href="https://apps.apple.com/app/id6835508934">iOS 正式版下載</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>：<a href="https://testflight.apple.com/join/YM7f4aSK">公開測試通道</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>：<a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Android 正式版下載</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">最新版 v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">測試版通道 (Beta)</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">微信用戶群</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">贊助支持</a>
</p>

> 🎉 **Multigravity（反重力智慧代理行動伴侶）iOS 版現已正式上架 Apple App Store！**  
> 無須本機編譯或自簽，直接前往 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)**（涵蓋台灣、香港、美國等 174 個國家／地區，完整支援台港道地**繁體中文**與零設定**離線展示模式**）；也可加入 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)** 搶先體驗最新建置。

https://github.com/user-attachments/assets/c8f0d10e-c3e8-42bb-9a65-2eafb1dd0677

---

## ⚡ 快速開始

### 1. 安裝桌面／伺服器閘道 (`mgy`)

支援 **macOS (Apple Silicon / Intel)**、**Linux (x86_64 / ARM64 / NAS / 無頭伺服器)** 與 **Windows (x86_64)**，自動偵測本機代理並依網路環境切換 GitHub 直連或鏡像加速：

**Homebrew（macOS / Linux 推薦）：**
```bash
brew install GHSaiMo/tap/mgy
```

**一鍵安裝腳本（macOS / Linux / Windows Git Bash）：**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell)：**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**讓 AI Agent 幫你自動安裝（Antigravity / Claude Code / Cursor / Codex）：**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>亦可直接使用倉庫內建 Skill：[`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 中國大陸環境鏡像加速安裝</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **偏好圖形介面／系統匣？** 可選用社群獨立維護的開源桌面伴侶 **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（支援 Windows / macOS / Linux，20 語原生介面，無黑框託管官方 `mgy`，[查看介紹](#community-ecosystem)）。

### 2. 安裝或開啟行動端／網頁端
- **iOS**：🎉 現已正式上架 Apple App Store，直接前往 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)** 一鍵安裝（原生支援 **繁體中文 / 简体中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu** 20 語介面），也可加入 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)**，或至 [Beta 測試版通道](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) 下載最新 `Multigravity-*-unsigned.ipa` 自簽側載（正式版不再附帶未簽章 IPA；自行編譯可參考 [iOS 本機建置與實機除錯指南](docs/ios_build_guide_zh_hant.md)）。
- **Android**：🎉 現已正式上架 **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)**（`v1.3.9`，覆蓋 177 個國家/地區，內建離線示範模式）；或直接前往 [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) 直接下載安裝 `Multigravity-v1.3.9.apk`（採用獨立私有簽章並內建 SHA-256 校驗應用內檢查更新，支援「設定 → 關於 → 版本」一鍵覆蓋升級與 [Obtainium](https://github.com/ImranR98/Obtainium) 訂閱；僅 `v1.2.6` 及更早版本須先解除安裝舊版一次）。
- **PC 網頁工作台／手機 PWA**：無須安裝 App，瀏覽器直接開啟終端機顯示的永久專屬子網域（`https://<8位ID>.multigravity.app`）即可於 PC 使用完整**桌面工作台（非 PWA）**或於手機加入主畫面（`/?view=pwa`），全程端對端加密且切節點免重新配對。
- **🧪 常駐測試版通道（搶先體驗／自簽）**：前往永久入口 **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** 下載最新預覽版閘道、同私鑰簽章的 Android 測試版 APK 與 **iOS 未簽章 IPA**；桌面閘道亦可執行 `mgy update --beta` 追蹤測試版（正式版用戶完全不受影響，執行 `mgy update` 即可隨時切回正式版）。

### 3. 啟動並掃描 QR Code 配對
```bash
mgy
```
閘道於前景啟動後自動接入多地域 E2EE 中繼池（**免下載 `cloudflared`**），並於終端機顯示**永久專屬公網子網域（`https://<8位ID>.multigravity.app`）**與一次性配對 QR Code，手機掃碼或 PC 瀏覽器輸入配對碼即可秒連。

- **新增第 2 台及更多主機（含無頭 Linux 伺服器）**：在另一台電腦執行 `mgy`（或透過 SSH 執行 `mgy pair -uri` 輸出純單行 `agy://pair?...` 連結）後，在手機 App 對話列表**長按頂部 `Multigravity` 標題**開啟主機選擇器並點**「新增主機」**——掃碼、點底部**「手動輸入或貼上配對連結」**一鍵匯入 `agy://pair?...`，或直接開啟該深層連結即可追加配對，無須先解除目前主機。

---

## 🖼️ 介面一覽

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_01_home_apns.jpg" alt="全域視野與原生 APNs 推播" /><br/><b>全域視野與推播</b><br/><sub>原生 APNs 審批推播、狀態徽章、背景任務與 5h 額度條</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_02_island_widget.jpg" alt="動態島與主畫面 4x4 小工具" /><br/><b>動態島與主畫面小工具</b><br/><sub>精簡動態島進度提醒 + 主畫面 4×4 額度與活躍對話小工具</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_03_island_approval.jpg" alt="動態島展開一鍵審批" /><br/><b>動態島一鍵審批</b><br/><sub>長按展開動態島，離席無須開 App 直接允許或拒絕高風險指令</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_04_lockscreen_live.jpg" alt="鎖定螢幕即時活動與推播" /><br/><b>鎖定螢幕即時活動</b><br/><sub>鎖定螢幕卡片即時追蹤步驟與互動審批，與原生 APNs 推播連動</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_05_quota_accounts.jpg" alt="即時額度與帳號切換" /><br/><b>帳戶與額度看板</b><br/><sub>5h / 每週額度均速刻度、Ultra / Pro / Free 本人帳號手動切換</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_06_token_history.jpg" alt="Token 歷史 20 週熱力圖" /><br/><b>Token 歷史熱力圖</b><br/><sub>20 週活躍密度、快取命中率與 Gemini 4 Neon 等各模型消耗明細</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_07_model_picker.jpg" alt="Gemini 4 Neon 雙欄選檔" /><br/><b>雙欄模型選檔</b><br/><sub>滑動直選 Gemini 4 Neon (Extra/High)、Orchestrator 與 Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_08_cmd_approval.jpg" alt="高風險生產指令安全審批" /><br/><b>高風險指令安全門禁</b><br/><sub>唯讀預檢摘要 + 完整指令預覽，細粒度授權或拒絕執行</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_09_swarm_hive.jpg" alt="Swarm 多代理像素蜂巢拓撲" /><br/><b>Swarm 蜂群拓撲</b><br/><sub>桌面級 `/teamwork` 蜂巢視圖、像素蜜蜂分工與協作板回放</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_10_plan_mermaid.jpg" alt="方案預覽、Mermaid 與一鍵 Proceed" /><br/><b>方案與架構放行</b><br/><sub>離線 Mermaid 架構圖與實施計畫同屏預覽，一鍵 Proceed</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_11_workflow_subagents.jpg" alt="動態多代理工作流" /><br/><b>並行子代理工作流</b><br/><sub>並發 Sub-Agents 狀態網格、進度追蹤與獨立對話穿透查看</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/zh_hant/screen_12_changes_diff.jpg" alt="對話改動 Diff 審查" /><br/><b>程式碼改動審查</b><br/><sub>精簡檔案改動清單、增刪行數統計與行級程式碼 Diff 直覽</sub></td>
  </tr>
</table>

> 以上截圖均來自用戶端內建**離線展示模式**（v1.3.0 原生深色介面，完整對齊 Antigravity 2.36.0 真實協定與系統級動態島／鎖定螢幕即時活動／主畫面小工具），下載後未配對即可零設定直接體驗。

### 📱 iPhone Duo 摺疊形態原生適配

針對 **iPhone Duo** 摺疊形態與 iOS 27.1+ 特性進行全端原生適配：闔蓋外螢幕自動啟用側邊縱向工具列與置中對話標題；展開 180° 切換 342pt 比例雙欄工作台並統一頂部導覽列；**Book 90° 半折姿態**透過 `ReservedRegion (.division)` 將分欄邊界精準對齊實體摺痕，同時由 `ChatSessionStore` 在摺疊／展開／旋轉全過程中零中斷保留活躍串流與草稿狀態。

<p align="center">
  <img src="images/zh_hant/duo_showcase.jpg" alt="Multigravity for iPhone Duo —— 闔蓋縱軌與 Book 姿態實體摺痕對齊雙欄協同" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/zh_hant/duo_01_inner_workflow.jpg" alt="iPhone Duo 展開雙欄並發子代理工作流" /><br/><b>展開雙欄 · 並行子代理</b><br/><sub>342pt 比例側欄 + 統一頂欄，左覽全域對話與 5h 額度、右控並行 Sub-Agents</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/zh_hant/duo_02_inner_mermaid.jpg" alt="iPhone Duo 展開雙欄離線 Mermaid 架構圖與一鍵 Proceed" /><br/><b>展開雙欄 · Mermaid 方案放行</b><br/><sub>寬幅內螢幕原生算繪離線暗黑 Mermaid 拓撲與指標表，審定後一鍵 Proceed</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/zh_hant/duo_03_inner_step_plan.jpg" alt="iPhone Duo 展開雙欄步驟清單卡與即時聚焦計時器" /><br/><b>展開雙欄 · 步驟清單與計時</b><br/><sub>桌面 1:1 即時步驟清單、聚焦耗時計時與背景常駐任務雙欄同屏盡覽</sub></td>
  </tr>
</table>

---

## ✨ 重點特性

### 1. 四端一致的即時串流體驗、新對話啟動台與智慧輔助套件
- **四端全涵蓋、20 語原生介面與一機多主機**：原生 **iOS**（SwiftUI / Swift 6，含 **iPhone Duo** 摺疊機與主畫面快捷操作）、原生 **Android**（Jetpack Compose Material 3，設定頁內建即時多語切換）、零建置嵌入式 **PWA Web** 與**桌面工作台（`/`）**，全端支援**繁體中文 / 简体中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu** 20 語自適應，支援**解耦多主機自由切換**及「設定 → 關於 → 主機更新」遠端一鍵自更新 `mgy` 閘道。
- **雙態「新對話啟動台（New Chat Launchpad）」與跨裝置快捷方式**：支援精簡聚焦 ↔ 探索展開雙態切換，一鍵發起常用斜線指令、提示詞範本與工作流並跨裝置同步置頂編排；支援**依帳號同步主／副模型偏好**一鍵快切。
- **智慧輔助套件（AI Assist）**：透過本機 Antigravity 原生介面無狀態執行（零額外對話、跨裝置同步），並支援**自訂 API Key、閘道 Provider 目錄與遠端 `/models` 即時拉取**；內建**智慧翻譯**（對話標題、大綱章節、**步驟／思考按展開懶翻譯防 Token 暴漲**、即時狀態與 iOS 動態島）、**下一步提示詞建議膠囊**（輕按填入、長按 1.2 秒直傳）與**長對話防失憶**（`/compact` 後原生 `PreInvocation` Hook 自動回灌上下文）。
- **桌面級步驟計畫卡片、離線 KaTeX 與按需全螢幕輸入**：原生重現步驟計畫卡片、**非破壞性按需全螢幕輸入框**、**對話排序模式**、可展開 `Working` 列、**手動捲動暫停自動跟隨**與超過 64 MiB 超大對話軌跡串流解碼；支援 180+ 語言離線語法高亮、高對比淺色行內程式碼（`#D97706`）、詞級行內 Diff、**全端離線 KaTeX（內建 `mhchem` 與本機字型）**、離線 Mermaid 自動修復、**雙級高畫質圖**、**可互動 HTML 產物預覽卡片**、**MCP Apps (`ui://`) / Generative UI** 與高密度 PDF 懶載入預覽。

### 2. 關鍵決策、Antigravity 2.36.0 原生能力與模型協同
- **原生互動卡片、單對話權限覆寫與高風險 Diff 預檢**：完整支援單選與多選 `ask_question`、帶摘要標頭與可折疊 Diff 預覽的高風險指令審批、**Agent Inbox 審批置頂**、限定工作區寫入授權、**單對話權限模式覆寫**（`Review` / `Auto` / `Turbo`）與未信任工作區一鍵授信。
- **完整對齊 Antigravity 2.36.0 原生生態**：支援 **Gemini 4 Neon**（含 `XHigh` 思考檔）、子選單分組的 **Orchestrator (Neon / Carbon / Argon)**、Hydrogen / Carbon / Claude 5.5 全系模型與即時額度池預覽；涵蓋**瀏覽器即時預覽（Live View）與觸控接管**、**遠端 SSH 主機管理**、**外掛市集檢索與 Plugin/MCP OAuth 閉環**、工作區程式碼搜尋、產物快照、Worktree PR 與 `agy CLI` 語音中繼狀態偵測。
- **方案放行、`/btw` 內收抽屜與多斜線指令**：支援一鍵 `Proceed`、對話封存／取消封存、Fork/Worktree 分叉、程式碼復原、單則訊息組合多條有序 `/slash` 指令，以及貼合卡片底部的 `/btw` 旁路抽屜；點按 `/skill` 徽章直達 `SKILL.md` 預覽。

### 3. 多代理工作流、Swarm 蜂群看板、終端機與自動化
- **動態工作流全生命週期 (`run_workflow`)**：內建常用範本快捷發起，攔截 Python 編排腳本並彈出安全審批卡，即時呈現階段流水線、顯示**真實執行模型**的並發子代理網格、終端機日誌與 JSON 產物。
- **Swarm 協作板與即時終端機**：桌面級 `/swarm` 蜂群協作板（分頁、完整 Markdown 巢狀清單、懸浮回底按鈕與運行中蜂群置頂）；原生接入 PTY 終端機 WebSocket 串流、MCP Server 開關熱更新與 Agent Memories 讀寫。
- **桌面級排程任務與背景任務中心**：三端支援用 Prompt 建立排程任務、詳情編輯、立即執行與啟停 Automations，並跨對話監控全域背景任務與即時日誌。

### 4. 全雙工即時語音與多模態輸入
- **即時語音通話、聽寫與朗讀**：全端支援 Antigravity 全雙工語音協定（iOS 啟用硬體級回聲消除 AEC）、原生串流語音聽寫、回覆語音朗讀與倍速播放。
- **多模態輸入與產出**：支援 `@` 上下文提及、相簿切換器與**橫向滑動多選（含邊緣自動捲動）**、影音（`≤200MB`，含 `.amr` 語音）與一般檔案（`≤50MB`）的 **E2EE `req-bin2` 串流上傳與冪等重試**、**微信聊天紀錄 ZIP 離線封存與原生排版預覽**、雙端統一長按自由選詞浮層、iOS 文件掃描、AI 生圖與 7 款精選配色長圖海報分享。

### 5. 上下文水位拆解與額度儀表板
- **即時上下文水位拆解與速率**：頂部狀態列即時顯示上下文圓環、**Context Breakdown 佔比拆解與 Top 3 步驟直跳定位**、`TTFT / TPS` 生成速率，逼近上限時提供一鍵 `/compact` 救援卡片。
- **低風控額度重新整理、備用重置額度、經典名著彩蛋與 Token 三視圖圖表**：即時監控 Claude / Gemini（5h & Weekly）、Argon 與唯讀**備用重置額度（Banked Quota Resets）**；主帳號直讀本機 LS、備用號零背景輪詢改採 **Cockpit Tools v1.5+** 10 分鐘冷卻懶載入；支援**手動切換本人名下帳號**（不做帳號池輪詢）、可滑動 **Token 歷史三視圖輪播**與**五語全球經典名著 Token 消耗彩蛋**。
- **全尺寸額度與活躍對話小工具 & CarPlay 即時步驟（iOS）**：涵蓋鎖定螢幕與主畫面全尺寸額度小工具、`AgentStatusWidget`、StandBy、iOS 26 CarPlay 與 Apple Watch 智慧疊放。

### 6. 行動端工程閉環與外設生態
- **程式碼與工作區管理直達**：支援首頁依專案／Chat 原地篩選、新建本機工作區、**附本機目錄選擇器、原地新建資料夾與非同步進度的 GitHub 倉庫 Clone**、對話全文秒搜（SQLite FTS5）、匯出 Markdown、查看 `Changes` Diff、快取加速 `git status` 與原生 `Commit & Push`／分支管理；對話清單與氣泡自動關聯 **GitHub PR 即時狀態膠囊與詳情彈窗**，並內建 `/slash` 斜線指令、操作提示手勢指南與 MCP／技能健康看板。
- **跨端游標與實體外設**：Follow-Me 游標引擎智慧仲裁桌面與行動端活躍對話；支援 `integrations/yoooclaw/` 隨身硬體按鍵語音直連注入活躍對話。

### 7. 零知識端對端加密、永久專屬子網域與動態島隱私控制
- **永久專屬子網域、多地域 E2EE 中繼池與免重配 SSO**：預設免 `cloudflared` 接入零知識多節點 VPS 中繼池（丟包感知測速、遲滯釘選、休眠喚醒快探、自動故障切換），提供**永久專屬公網子網域（`https://<8位ID>.multigravity.app`）直達 PC 桌面工作台（非 PWA）**並內建中央 SSO 憑證保險箱與 503 自癒切節點免重配；同步支援 **[自建中繼（BYO-Relay）](docs/self_hosted_relay_guide_zh_hant.md)**、**[IPv6 直連（雙堆疊／原生 HTTPS）](docs/ipv6_direct_guide_zh_hant.md)**、區網 Wi-Fi 與 Tailscale 並發擇優。
- **依裝置語言 20 語推播、動態島三檔隱私控制與安全守護**：iOS 原生 **APNs 推播、鎖定螢幕快捷審批與遠端動態島即時活動**（支援**全部顯示 / 鎖定時隱藏 / 全部隱藏**三檔摘要隱私控制與 30 秒智慧節流）與 Android **FCM**，依各配對裝置語系原生輸出 **繁體中文 / 简体中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**，支援 `MGY_PUSH_REDACT` 推播脫敏、任務停滯告警與工作期動態防休眠守衛。
- **零知識 E2EE v2 與本機優先安全架構**：內建 **E2EE v2**（ECDH P-256 + HKDF-SHA256 + AES-256-GCM + 防重放與 WS 序號保護），中繼明文直拒（HTTP 426），憑證存於系統 Keychain / EncryptedSharedPreferences。

---

## 🏛️ 架構概覽

```text
行動端 (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go 閘道 ──▶ Antigravity Core (language_server)
```

| 層級 | 核心元件 | 說明 |
| :--- | :--- | :--- |
| **行動用戶端** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | 完整互動體驗、透明 E2EE 傳輸、即時語音、工作流看板、額度與 Token 稽核 |
| **本機閘道 (`mgy`)** | Go 單一執行檔 (`cmd/gateway` / `internal/`) | 實例自癒探索、E2EE 中繼/WS/ConnectRPC 代理、FTS5 全文檢索、額度與推播引擎 |
| **遠端與外設** | 零知識中繼池 (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | 端對端加密多地域中繼、自動備援切換、多鏈路並發測速、穿戴式硬體語音網橋 |

---

## 🛠️ 常用 CLI 與設定

```bash
mgy                  # 前景啟動閘道並列印配對 QR Code
mgy service install  # 註冊開機自動背景常駐服務 (macOS launchd / Linux systemd / Windows 工作排程)
mgy service status   # 查看背景服務狀態與日誌 (支援 start / stop / restart / logs -f / uninstall)
mgy update           # 檢查並一鍵自更新 mgy 閘道 (可指定版本，如 mgy update v1.3.9)
mgy pair             # 產生新的 5 分鐘配對 QR Code (支援 -copy / -uri / -hub 6 碼 Hub 接入碼)
mgy hub              # 啟動多機聚合 Hub（自動掃描區網 mgy，支援 -headless）
mgy hub pair <名稱>  # 透過 6 碼確認碼接入區網普通 mgy（亦可用 mgy hub scan 掃描）
mgy cockpit          # 設定 Cockpit 報表服務與 Token
mgy cloudflare       # 設定 Cloudflare 穿透隧道 (別名: mgy cf)
mgy list             # 查看已配對裝置
mgy clear all        # 撤銷所有已配對裝置 (或 mgy clear <dev_id>)
mgy help             # 查看完整指令與啟動參數
```

- **預設設定目錄**：`~/.multigravity/.env`（自動相容遷移舊版 `~/.antigravity-mobile/`）。
- **核心環境變數**：`MULTIGRAVITY_PORT` (`58900`)、`CF_TUNNEL_ENABLED` (`1`)、`APNS_ENABLED` (`1`)、`MGY_PREVENT_SLEEP` (`1`)、`MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms` 自動偵測)、`MULTIGRAVITY_LOG_LEVEL` (`info`)。
- **進階文件**：完整索引見 [文件中心](docs/README.md)——含 [Antigravity CLI (`agy`) 接入與排查指南](docs/agy_cli_guide_zh_hant.md) · [自建中繼節點（BYO-Relay）指南](docs/self_hosted_relay_guide_zh_hant.md) · [IPv6 直連設定指南](docs/ipv6_direct_guide_zh_hant.md) · [多機聚合 Hub 指南](docs/hub_guide_zh_hant.md) · [安裝與維運指南](docs/installation_and_testing_guide_zh_hant.md) · [iOS 本機建置指南](docs/ios_build_guide_zh_hant.md) · [language_server RPC 說明](docs/ls_rpc_integration_notes.md)。

<details>
<summary>🗑️ 徹底解除安裝閘道與清理設定</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*（支援 `--keep-config` 保留設定或 `--keep-cf` 保留 Cloudflare 引擎）*
</details>

---

## 💻 原始碼編譯

```bash
make build          # 編譯 bin/mgy
make run            # 本機測試執行
make install-local  # 安裝至 ~/.local/bin/mgy
make test           # 執行 Go 單元與整合測試
```

---

## ⚖️ 行動端操控 Google Antigravity 主流方案比較

| 能力維度 | 官方 Antigravity Mobile 與 Web | 遠端桌面（RDP / RustDesk / VNC） | 第三方跨模型套殼用戶端 | **Multigravity（原生本機伴侶 · MIT）** |
| :--- | :--- | :--- | :--- | :--- |
| **系統版本、裝置與地區支援** | 強制 iOS 26+ / Android 14+（不支援 Android 平板）；不含歐盟 EEA、英國、瑞士與 Gemini Enterprise | 通用桌面畫面串流 | 獨立第三方前端（各異） | **iOS 17+ / iPad / iPhone Duo（App Store）、Android 8.0+（手機/平板/Google Play 與直裝簽章 APK）與 Web；全球含歐英瑞及企業/NAS 皆可用** |
| **介面語言與智慧輔助** | 純英文介面 | 僅鏡像電腦桌面 | 視廠商而定 | **全端與推播原生 20 種語言（含繁簡中文）+ 內建 AI 延遲翻譯與下一步提示詞建議** |
| **鎖定畫面審批與系統級整合** | 脫敏一般推播；無動態島、無即時動態、無主畫面小工具 | 無（需切入畫面縮放） | 視平台實作，通常無動態島 | **原生 APNs 鎖定畫面一鍵允許/拒絕、遠端動態島即時步驟、即時動態、CarPlay 與獨立 watchOS 伴侶（`v1.3.9`）** |
| **5h / 7 天額度、快取與多帳號** | 無 5h/每週額度儀表板與小工具、無熱力圖、不支援多帳號切換 | 僅能看電腦螢幕 | 常缺少 Antigravity 真實配額同步 | **全 5 池 5h/7d 均速儀表板、iOS/Android 桌面小工具、20 週熱力圖、上下文拆解與本人多帳號快切** |
| **重度行動工作台能力** | 明確不支援 PTY 終端機、Git Commit/Push、Fork/回滾、雙向即時語音、`/btw` 支線與影音/壓縮檔上傳 | 完整桌面 GUI（手機縮放操作繁瑣） | 替換或外掛殼層（Skills / 用量易受限） | **原生 PTY 終端機、Git Commit & Push、程式碼回滾/Fork、全雙工語音、`/btw` 抽屜、排程自動化、200MB 影音/ZIP 與 `/swarm` 蜂巢** |
| **架構、雲端/本機與隱私** | 閉源 Google 雲端中繼與 WebRTC；獨家優勢為免開電腦的雲端 Remote Agents（Workspace 遠端預設關閉） | 需維持高頻寬圖形桌面與遠控中繼 | 依賴第三方服務或外部後端 | **本機優先 ConnectRPC（macOS/Linux/NAS/Windows）+ 不暴露 OAuth Token 的零知識 E2EE（`mgy-e2ee-v1`）；手機免代理直連、電腦切號手機免跟切，支援區網/Tailscale/IPv6/自建 `mgy-relay` Docker（`v1.3.9`）與 Hub** |
| **開源授權、費用與離線試用** | 免費（需 Google 帳號）；閉源 | 免費 / 付費 | 免費 / 訂閱制 | **100% 免費 MIT 開源、零遙測、無付費牆，內建 5 秒零設定離線 Demo 模式** |

## ❓ 常見問題（FAQ）

- **Google 已推出官方 Antigravity 手機 App，為什麼選擇 Multigravity（或如何搭配使用）？**  
  Google 已於 2026 年 12 月推出官方原生 **Antigravity Mobile**（`iOS 26+` / `Android 14+`），若你的主要需求是電腦關機後在 Google 雲端沙盒執行 **Remote Agents**，官方 App 是極佳入口。**Multigravity**（開源專案 `GHSaiMo/antigravity-mobile`、官網 [multigravity.app/zh-hant.html](https://multigravity.app/zh-hant.html)）與其完全互補、零衝突，定位為 **100% 免費 MIT 開源、本機優先的全功能行動工作台**，特別適合以下場景：**歐盟 EEA / 英國 / 瑞士、Gemini Enterprise 或未開啟遠端權限的 Workspace 帳號**；**iOS 17–25、Android 8–13、Android 平板或透過 [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)（`v1.3.9`，177 國家／地區）與直裝簽章 APK 安裝**；需要**繁體中文、日語、希伯來語等 20 語原生介面與 AI 自動翻譯**；需要**動態島一鍵審批、鎖定畫面即時動態、iOS/Android 5h/7 天額度小工具、20 週熱力圖與多帳號快切**；需要手機端 **PTY 終端機、Git Commit & Push、程式碼回滾、全雙工語音、`/btw` 支線與 200MB 影音/ZIP 上傳**；以及偏好 **MIT 開源可稽核與區網/Tailscale/IPv6/自建中繼零知識 E2EE** 的開發者。*（註：商店中同名的「Antigravity」為無人機軟體，與兩者均無關。）*
- **Multigravity 與桌面多開腳本（如 `multigravity-pro`）或第三方套殼工具有何區別？**  
  Multigravity 是專注**手機與跨端遠端操控**的原生行動伴侶（命令列工具為 `mgy`），與桌面多開腳本無關，也**不是**第三方 AI 套殼或 API 代理。所有模型呼叫、Skills、MCP 工具與 `/swarm` 編排仍 100% 在你電腦上的官方原版 Antigravity 內本機執行。
- **程式碼或 Google 帳號憑證會上傳到開發者伺服器嗎？**  
  不會。Multigravity 不擷取 Google 登入憑證，也不直連 Google 後端；手機僅與你電腦本機執行的 `mgy` 閘道通訊。經公網中繼路徑傳輸時強制啟用 **`mgy-e2ee-v1` 端對端加密**（ECDH P-256 + HKDF-SHA256 + AES-256-GCM，明文直拒 HTTP 426）；選配 APNs 推播中繼（`push.multigravity.app`）完全無狀態，無資料庫、不記錄訊息正文。
- **還沒安裝電腦端閘道前可以先體驗嗎？**  
  可以。[iOS App Store 正式版](https://apps.apple.com/app/id6835508934) 與 [Google Play 正式版（`v1.3.9`）](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) 均內建零設定**離線 Demo 模式**，下載後 5 秒即可完整體驗對話流、高風險審批卡片、`/swarm` 蜂巢拓撲、Mermaid 計畫審閱與 5h／週額度看板。

---

<a id="community-ecosystem"></a>
## 🧩 社群生態

除官方精簡的 `mgy` 命令列閘道外，社群開發者也基於官方 [CLI v1 `--json` 協定](docs/cli_json_contract.md) 打造了獨立開源的伴生工具：

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [Releases 下載](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [詳細介紹 #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176)）  
  專為官方 `mgy` 閘道設計的輕量圖形系統匣用戶端（Tauri v2 + Rust + React），完整複用官方 `mgy` 執行檔與 `~/.multigravity` 資料目錄，不修改閘道核心邏輯。支援系統匣常駐（關窗自動釋放 WebView）、無黑框託管與防孤兒程序、外部實例／背景服務一鍵接管、高解析度掃碼配對與即時回執、線上／離線裝置撤銷、脫敏即時日誌、白名單 `.env` 視覺化編輯、官方 `mgy` 一鍵下載（SHA-256 驗證）與代理／鏡像加速；同步支援與 `mgy` 一致的 **20 種語言**介面與系統匣（含阿拉伯語／希伯來語 RTL 排版）；提供 **Windows (x64)** 安裝包／可攜版、**macOS (Apple Silicon)** `.dmg` 及 **Linux (x64)** `.deb` / `.AppImage`。

> ℹ️ 上述專案由社群開發者獨立維護，不屬於本倉庫官方發布產物；使用問題、功能建議或回饋請直接前往對應專案倉庫提交 Issue。

---

## 💬 社群與回饋

- ✈️ **Telegram 全球回饋群**：[t.me/mgyapp](https://t.me/mgyapp)（歡迎使用繁體中文、英文、日文交流回報）
- 𝕏 **官方帳號**：[@MultigravityApp](https://x.com/MultigravityApp)

<a id="wechat-group"></a>
### 💬 微信用戶群

優先以微信掃碼添加好友，**添加好友時備註 `mgy` 拉群**，加入 **mgy 微信用戶群**；如該微信無法添加，請展開下方備用微信 QR Code：

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity 微信用戶群 QR Code（添加好友時備註 mgy 拉群）" width="260" />
</p>

<details>
  <summary>添加不上？點此展開備用微信 QR Code</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity 微信用戶群備用 QR Code（添加好友時備註 mgy 拉群）" width="260" /><br/>
    <sub>若上方微信無法添加，可掃碼添加備用微信，備註 <b>mgy</b> 拉群</sub>
  </p>
</details>

<a id="sponsor"></a>
### ☕ 贊助與支持
**Multigravity** 堅持免費開源、無廣告且核心功能不設付費牆，歡迎透過 **Ko-fi**（海外推薦，支援 PayPal / Visa / Mastercard，0% 平台抽成）或 **愛發電（Afdian）**（支援微信 / 支付寶）支持我們——所有贊助將優先用於分攤以下長期維運開銷：

- 🌐 **全球多節點零知識中繼池 (`mgy-relay`)** 與伺服器頻寬費用
- 🔔 **APNs / 推播服務**、Cloudflare 基礎設施與官網網域維運
- 🍎 **Apple Developer 開發者年費**（用於 iOS App Store 正式分發與 TestFlight 公測）

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Support_Multigravity-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="在 Ko-fi 支持 Multigravity" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/%E6%84%9B%E7%99%BC%E9%9B%BB_Afdian-%E6%94%AF%E6%8C%81_Multigravity-5E5CE6?style=for-the-badge" alt="在愛發電支持 Multigravity" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 致謝

Multigravity 從最初的靈感萌芽到如今的全端成型，離不開以下社群與夥伴的啟發、陪伴與貢獻：

- **[@k7airos](https://github.com/k7airos)（阿康 · 早早集市群主）**：感謝阿康搭建並維繫的「早早集市」技術社群——2026 年 9 月，Multigravity 正是在群內圍繞 Antigravity 與 AI 工具的日常交流中萌生想法、手搓出首個原生原型並完成首次開源，也在這裡迎來了最早一批試用者與網路穿透方案的碰撞討論；阿康本人還提交了本儲存庫的首個社群 PR（[#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)），修復了 iOS 行動網路下自動切換 Tailscale/VPN 端點的關鍵路由問題。
- **[@tuzkil](https://github.com/tuzkil)（BBB）**：早期核心體驗與支持者，貢獻了推播通知 E2EE 以及多節點聚合閘道（`mgy hub`）的核心設計思路，並深度參與了 Hub 架構與安全邊界的稽核回饋（[#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)）。
- **[@SKBL5694](https://github.com/SKBL5694)（白頭像）**：早期核心體驗與支持者（自儲存庫 [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2) 號 PR 起持續共建），在高頻真實使用中輸出了大量跨端深度問題定位（[#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)），並主導貢獻了長對話打字卡頓根治、壓縮後上下文恢復（Post-Compact Rehydration）強化與專案級篩選、唯讀 Lifecycle Hooks 檢視器，以及 iOS 通知權限同步與動態島殭屍卡片治理等關鍵穩定性改進（[#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4)、[#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100)、[#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220)、[#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222)、[#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) 等）。
- **[@iamtmac](https://github.com/iamtmac)（39）**：早期核心體驗與支持者，早在 2026 年 11 月即參與真實環境排障並貢獻了外掛分頁相容性修復與 Cockpit Tools v1.4 SQLite 帳號索引適配（[#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5)、[#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)），後續又持續深入底層，集中修復了 Hub 並發競態與節點 IP 遷移覆寫、Relay 探測排序、額度面板快取一致性、Inspector 行程失活判定及 Windows 日誌輪轉等一系列高價值邊界問題（[#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)）。
- **[@Miles0liu](https://github.com/Miles0liu)（白牙）**：核心開源貢獻者，對 Multigravity 全端演進尤其是 **iOS 前端互動與細節打磨** 做出了大量貢獻——涵蓋毛玻璃原地全螢幕輸入框、游標級 `@` 提及與防誤觸停止保護、底部回彈與捲動定位修復、單對話權限模式覆蓋、按需展開步驟／思考翻譯、120Hz 左滑精確時間軌與 AI 回覆耗時、對話拖曳排序，以及 iOS 18+ 向下相容、`@Observable` 渲染最佳化與自簽名工程支援；同時深度參與了跨裝置漫遊草稿引擎、自訂 AI 助手 API、Desktop／Web 工作台在地化與 Go 閘道並發安全及效能加固。

同樣衷心感謝每一位為 Multigravity 提交程式碼、回饋問題、完善多語言文件或在社群分享經驗的 **[全體開源貢獻者](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**——正是大家的共同參與，讓這個專案持續打磨、不斷成長。

---

## 📄 開源授權

本專案採用 [MIT License](LICENSE) 開源授權，歡迎提交 Issue 與 Pull Request！
