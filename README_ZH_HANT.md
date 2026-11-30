# Multigravity 📱✨

<p align="center">
  <a href="README.md">简体中文</a> &nbsp;|&nbsp; <b>繁體中文</b> &nbsp;|&nbsp; <a href="README_EN.md">English</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
</p>

> **Google Antigravity AI Agent 的全端行動與遠端伴侶。**  
> 隨時隨地，在 iPhone、iPhone Duo、iPad、Android 或手機瀏覽器上即時對話、審批決策、排程多代理工作流，並掌握上下文水位與額度消耗。  
> 
> *程式碼倉庫維持為 `antigravity-mobile`，產品對外正式品牌命名為 **Multigravity**，全域命令列工具為 **`mgy`**。*

[![Release](https://img.shields.io/github/v/release/GHSaiMo/antigravity-mobile?color=blue&style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![App Store](https://img.shields.io/badge/App%20Store-iOS%20Official-0D96F6?style=flat-square&logo=apple&logoColor=white)](https://apps.apple.com/app/id6835508934)
[![TestFlight](https://img.shields.io/badge/TestFlight-Public%20Beta-007AFF?style=flat-square&logo=apple&logoColor=white)](https://testflight.apple.com/join/YM7f4aSK)
[![Android](https://img.shields.io/badge/Android-APK%20Direct%20Install-3DDC84?style=flat-square&logo=android&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20NAS-FCC624?style=flat-square&logo=linux&logoColor=black)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%2B%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D6?style=flat-square&logo=windows&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Kotlin](https://img.shields.io/badge/Kotlin-1.9+-7F52FF?style=flat-square&logo=kotlin&logoColor=white)](https://kotlinlang.org)
[![Swift](https://img.shields.io/badge/Swift-6.0-F05138?style=flat-square&logo=swift&logoColor=white)](https://swift.org)
[![Go](https://img.shields.io/badge/Go-1.22+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![X](https://img.shields.io/badge/X-@MultigravityApp-000000?style=flat-square&logo=x&logoColor=white)](https://x.com/MultigravityApp)
[![Telegram](https://img.shields.io/badge/Telegram-@mgyapp-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/mgyapp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/zh/hero.jpg" alt="Multigravity —— Google Antigravity 的原生行動伴侶" width="760" />
</p>

<p align="center">
  🌐 <b>官網</b>：<a href="https://multigravity.app/">multigravity.app</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>：<a href="https://apps.apple.com/app/id6835508934">iOS 正式版下載</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>：<a href="https://testflight.apple.com/join/YM7f4aSK">公開測試通道</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">最新版 v1.3.0</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">微信用戶群</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">贊助支持</a>
</p>

> 🎉 **Multigravity（反重力智慧代理行動伴侶）iOS 版現已正式上架 Apple App Store！**  
> 無須本機編譯或自簽，直接前往 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)**（涵蓋台灣、香港、美國等 174 個國家／地區，完整支援台港道地**繁體中文**與零設定**離線展示模式**）；也可加入 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)** 搶先體驗最新建置。

https://github.com/user-attachments/assets/37360cde-3875-45bf-947e-7774e800094c

---

## ⚡ 快速開始

### 1. 安裝桌面／伺服器閘道 (`mgy`)

支援 **macOS (Apple Silicon / Intel)**、**Linux (x86_64 / NAS / 無頭伺服器)** 與 **Windows (x86_64)**，自動偵測本機代理並依網路環境切換 GitHub 直連或鏡像加速：

**macOS / Linux / Windows (Git Bash)：**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell)：**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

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

### 2. 安裝或開啟行動端／網頁端
- **iOS**：🎉 現已正式上架 Apple App Store，直接前往 **[App Store 下載 Multigravity](https://apps.apple.com/app/id6835508934)** 一鍵安裝（原生支援 **繁體中文 / 简体中文 / English / 日本語** 四語介面），也可加入 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)**，或至 [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) 下載 `Multigravity-v1.3.0-unsigned.ipa` 自簽側載（自行編譯可參考 [iOS 本機建置與實機除錯指南](docs/ios_build_guide.md)）。
- **Android**：前往 [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) 直接下載安裝 `Multigravity-v1.3.0.apk`（採用獨立私有簽章並內建 SHA-256 校驗應用內檢查更新，支援「設定 → 關於 → 版本」一鍵覆蓋升級與 [Obtainium](https://github.com/ImranR98/Obtainium) 訂閱；僅 `v1.2.6` 及更早版本須先解除安裝舊版一次）。
- **PC 網頁工作台／手機 PWA**：無須安裝 App，瀏覽器直接開啟終端機顯示的永久專屬子網域（`https://<8位ID>.multigravity.app`）即可於 PC 使用完整**桌面工作台（非 PWA）**或於手機加入主畫面（`/?view=pwa`），全程端對端加密且切節點免重新配對。

### 3. 啟動並掃描 QR Code 配對
```bash
mgy
```
閘道於前景啟動後自動接入多地域 E2EE 中繼池（**免下載 `cloudflared`**），並於終端機顯示**永久專屬公網子網域（`https://<8位ID>.multigravity.app`）**與一次性配對 QR Code，手機掃碼或 PC 瀏覽器輸入配對碼即可秒連。

---

## ✨ 重點特性

### 1. 四端一致的即時串流體驗、新對話啟動台與智慧輔助套件
- **四端全涵蓋、四語原生介面與一機多主機**：原生 **iOS**（SwiftUI / Swift 6，含 **iPhone Duo** 摺疊機與主畫面快捷操作）、原生 **Android**（Jetpack Compose Material 3，設定頁內建 5 檔即時語言切換）、零建置嵌入式 **PWA Web** 與**桌面工作台（`/`）**，全端支援**繁體中文 / 简体中文 / English / 日本語**四語自適應，支援**解耦多主機自由切換**及「設定 → 關於 → 主機更新」遠端一鍵自更新 `mgy` 閘道。
- **雙態「新對話啟動台（New Chat Launchpad）」與跨裝置快捷方式**：支援精簡聚焦 ↔ 探索展開雙態切換，一鍵發起常用斜線指令、提示詞範本與工作流並跨裝置同步置頂編排；支援**依帳號同步主／副模型偏好**一鍵快切。
- **智慧輔助套件（AI Assist）**：透過本機 Antigravity 原生介面無狀態執行（零額外對話、跨裝置同步），並支援**自訂 API Key、閘道 Provider 目錄與遠端 `/models` 即時拉取**；內建**智慧翻譯**（對話標題、大綱章節、**步驟／思考按展開懶翻譯防 Token 暴漲**、即時狀態與 iOS 動態島）、**下一步提示詞建議膠囊**（輕按填入、長按 1.5 秒直傳）與**長對話防失憶**（`/compact` 後原生 `PreInvocation` Hook 自動回灌上下文）。
- **桌面級步驟計畫卡片、離線 KaTeX 與按需全螢幕輸入**：原生重現步驟計畫卡片、**非破壞性按需全螢幕輸入框**、**對話排序模式**、可展開 `Working` 列、**手動捲動暫停自動跟隨**與超過 64 MiB 超大對話軌跡串流解碼；支援 180+ 語言離線語法高亮、高對比淺色行內程式碼（`#D97706`）、詞級行內 Diff、**全端離線 KaTeX（內建 `mhchem` 與本機字型）**、離線 Mermaid 自動修復、**可互動 HTML 產物預覽卡片**、**MCP Apps (`ui://`) / Generative UI** 與高密度 PDF 預覽。

### 2. 關鍵決策、Antigravity 2.36.0 原生能力與模型協同
- **原生互動卡片、單對話權限覆寫與高風險 Diff 預檢**：完整支援單選與多選 `ask_question`、帶摘要標頭與可折疊 Diff 預覽的高風險指令審批、**Agent Inbox 審批置頂**、限定工作區寫入授權、**單對話權限模式覆寫**（`Review` / `Auto` / `Turbo`）與未信任工作區一鍵授信。
- **完整對齊 Antigravity 2.36.0 原生生態**：支援 **Gemini 4 Neon**（含 `XHigh` 思考檔）、子選單分組的 **Orchestrator (Neon / Carbon / Argon)**、Hydrogen / Carbon / Claude 5.5 全系模型與即時額度池預覽；涵蓋**瀏覽器即時預覽（Live View）與觸控接管**、**遠端 SSH 主機管理**、**外掛市集檢索與 Plugin/MCP OAuth 閉環**、工作區程式碼搜尋、產物快照、Worktree PR 與 `agy CLI` 語音中繼狀態偵測。
- **方案放行、`/btw` 內收抽屜與多斜線指令**：支援一鍵 `Proceed`、對話封存／取消封存、Fork/Worktree 分叉、程式碼復原、單則訊息組合多條有序 `/slash` 指令，以及貼合卡片底部的 `/btw` 旁路抽屜。

### 3. 多代理工作流、Swarm 蜂群看板、終端機與自動化
- **動態工作流全生命週期 (`run_workflow`)**：內建常用範本快捷發起，攔截 Python 編排腳本並彈出安全審批卡，即時呈現階段流水線、顯示**真實執行模型**的並發子代理網格、終端機日誌與 JSON 產物。
- **Swarm 協作板與即時終端機**：桌面級 `/swarm` 蜂群協作板（分頁、完整 Markdown 巢狀清單、懸浮回底按鈕與運行中蜂群置頂）；原生接入 PTY 終端機 WebSocket 串流、MCP Server 開關熱更新與 Agent Memories 讀寫。
- **桌面級排程任務與背景任務中心**：三端支援用 Prompt 建立排程任務、詳情編輯、立即執行與啟停 Automations，並跨對話監控全域背景任務與即時日誌。

### 4. 全雙工即時語音與多模態輸入
- **即時語音通話、聽寫與朗讀**：全端支援 Antigravity 全雙工語音協定（iOS 啟用硬體級回聲消除 AEC）、原生串流語音聽寫、回覆語音朗讀與倍速播放。
- **多模態輸入與產出**：支援 `@` 上下文提及、相簿切換器與**橫向滑動多選（含邊緣自動捲動）**、影音（`≤200MB`）與一般檔案（`≤50MB`）的 **E2EE `req-bin2` 串流上傳**、**微信聊天紀錄 ZIP 離線封存與原生排版預覽**、iOS 文件掃描、AI 生圖與 7 款精選配色長圖海報分享。

### 5. 上下文水位拆解、閾值自動切號與額度儀表板
- **即時上下文水位拆解與速率**：頂部狀態列即時顯示上下文圓環、**Context Breakdown 佔比拆解與 Top 3 步驟直跳定位**、`TTFT / TPS` 生成速率，逼近上限時提供一鍵 `/compact` 救援卡片。
- **低風控額度刷新、備用重置額度、經典名著彩蛋與 Token 三視圖圖表**：即時監控 Claude / Gemini（5h & Weekly）、Argon 與唯讀**備用重置額度（Banked Quota Resets）**；主帳號直讀本機 LS、備用號零背景輪詢改採 **Cockpit Tools v1.5+** 10 分鐘冷卻懶載入；內建空閒安全自動切號、可滑動 **Token 歷史三視圖輪播**與**四語全球經典名著 Token 消耗彩蛋**。
- **全尺寸額度與活躍對話小工具 & CarPlay 即時步驟（iOS）**：涵蓋鎖定螢幕與主畫面全尺寸額度小工具、`AgentStatusWidget`、StandBy、iOS 26 CarPlay 與 Apple Watch 智慧疊放。

### 6. 零知識端對端加密、永久專屬子網域與動態島隱私控制
- **永久專屬子網域、多地域 E2EE 中繼池與免重配 SSO**：預設免 `cloudflared` 接入零知識多節點 VPS 中繼池，提供**永久專屬公網子網域（`https://<8位ID>.multigravity.app`）直達 PC 桌面工作台（非 PWA）**並內建中央 SSO 憑證保險箱與 503 自癒切節點免重配；同步支援 **[自建中繼（BYO-Relay）](docs/self_hosted_relay_guide.md)** 與 **[IPv6 直連（雙堆疊／原生 HTTPS）](docs/ipv6_direct_guide.md)**。
- **依裝置語言四語推播、動態島三檔隱私控制與安全守護**：iOS 原生 **APNs 推播、鎖定螢幕快捷審批與遠端動態島即時活動**（支援**全部顯示 / 鎖定時隱藏 / 全部隱藏**三檔摘要隱私控制與 30 秒智慧節流）與 Android **FCM**，依各配對裝置語系原生輸出 **繁體中文 / 简体中文 / English / 日本語**，支援 `MGY_PUSH_REDACT` 推播脫敏與工作期防休眠守衛。
- **零知識 E2EE v2 與本機優先安全架構**：內建 **E2EE v2**（ECDH P-256 + HKDF-SHA256 + AES-256-GCM + 防重放與 WS 序號保護），中繼明文直拒（HTTP 426），憑證存於系統 Keychain / EncryptedSharedPreferences。

---

## 🛠️ 常用 CLI 與設定

```bash
mgy                  # 前景啟動閘道並列印配對 QR Code
mgy service install  # 註冊開機自動背景常駐服務 (macOS launchd / Linux systemd / Windows 工作排程)
mgy service status   # 查看背景服務狀態與日誌 (支援 start / stop / restart / logs -f / uninstall)
mgy update           # 檢查並一鍵自更新 mgy 閘道 (可指定版本，如 mgy update v1.3.0)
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
- **核心環境變數**：`MULTIGRAVITY_PORT` (`58900`)、`CF_TUNNEL_ENABLED` (`1`)、`APNS_ENABLED` (`1`)、`MGY_PREVENT_SLEEP` (`1`)、`MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` 自動偵測)、`MULTIGRAVITY_LOG_LEVEL` (`info`)。
- **進階文件**：[自建中繼節點（BYO-Relay）指南](docs/self_hosted_relay_guide.md) · [IPv6 直連設定指南](docs/ipv6_direct_guide.md) · [多機聚合 Hub 指南](docs/hub_guide.md) · [安裝與維運指南](docs/installation_and_testing_guide.md) · [language_server RPC 說明](docs/ls_rpc_integration_notes.md)。

---

## 💬 社群與回饋

- ✈️ **Telegram 全球回饋群**：[t.me/mgyapp](https://t.me/mgyapp)（歡迎使用繁體中文、英文、日文交流回報）
- 𝕏 **官方帳號**：[@MultigravityApp](https://x.com/MultigravityApp)

<a id="wechat-group"></a>
### 💬 微信用戶群
<p align="center">
  <img src="images/wechat_group.jpg" alt="mgy 微信用戶群 QR Code" width="260" />
</p>

<a id="sponsor"></a>
### ☕ 贊助與支持
**Multigravity** 堅持免費開源、無廣告且核心功能不設付費牆，贊助將優先用於多地域零知識中繼節點、APNs 推播中繼、官網與 Apple Developer 年費維運。

<p align="center">
  <img src="images/wechat_sponsor.jpg" alt="微信贊賞碼" width="240" />
</p>

---

## 📄 開源授權

本專案採用 [MIT License](LICENSE) 開源授權，歡迎提交 Issue 與 Pull Request！
