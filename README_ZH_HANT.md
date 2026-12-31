# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <b>繁體中文</b> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**離開電腦，也能用手機繼續處理 Antigravity 的工作。**

Multigravity 是獨立開發、採用 MIT 授權的 Google Antigravity 開源夥伴。用手機檢視程式碼變更，在鎖定畫面或 Apple Watch 上核准指令，透過小工具掌握 5 小時和每週額度。

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / 正式版 v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/zh-hant.html) · [素材庫](https://github.com/GHSaiMo/multigravity-media-kit)

> 還沒有主機？在手機 App 開啟離線示範即可體驗。

<p align="center">
  <img src="images/zh_hant/hero.jpg" alt="Multigravity —— Google Antigravity 的原生行動伴侶" width="760" />
</p>

## ⚡ 快速開始

**1.** 讓電腦或伺服器保持連線，開啟 Antigravity 桌面應用程式並登入。若無桌面環境，請先啟動 CLI 服務。只開啟 `agy` 互動介面還不夠。 [Antigravity CLI](docs/agy_cli_guide_zh_hant.md)

**2.** 選一種方式安裝閘道，在前景執行 `mgy` 並保持視窗開啟。服務已在執行時可直接配對。

- **傳給電腦 AI 一鍵安裝閘道（推薦）** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
請讀取 https://multigravity.app/install.md 並在這台電腦上安裝與設定 Multigravity (mgy) 為背景常駐服務，然後產生配對 QR Code 或連結讓我連接手機。
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- 選用 · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- 選用 · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** 用 App 掃描 QR 碼，或在瀏覽器開啟閘道顯示的網址。首次在前景啟動且尚無配對裝置時會顯示 QR 碼。若已逾時、未顯示或閘道以服務方式執行，請在主機執行 `mgy service status` 檢查狀態，再執行 `mgy pair`。

連上正確的主機後，試著開啟一則對話。若清單空白，請確認工作區、登入帳號和連線。配對碼預設 5 分鐘內限用一次，QR 碼與連結請僅在自己的裝置上使用。

> 一般配對無須在手機輸入 Google 密碼。經中繼傳送的對話會在裝置與自己的閘道之間進行端對端加密。 [安全性](SECURITY.md) · [隱私權](PRIVACY.md)

## ✨ 重點特性

Multigravity 可透過區域網路、Tailscale、IPv6 或自架中繼存取自己的工作區。支援 PTY 終端機、Git 提交與推送、全雙工語音和動態島，介面與通知支援 20 種語言。

https://github.com/user-attachments/assets/b6ec2b56-41e7-4b98-92f7-d3c037ed17da

<details>
<summary>介面截圖</summary>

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

> 介面截圖 · Demo Mode · Multigravity v1.3.0 · Antigravity 2.36.0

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

</details>

<details>
<summary>更多功能</summary>

- **雙態「新對話啟動台（New Chat Launchpad）」與跨裝置快捷方式**：支援精簡聚焦 ↔ 探索展開雙態切換，一鍵發起常用斜線指令、提示詞範本與工作流並跨裝置同步置頂編排；支援**依帳號同步主／副模型偏好**一鍵快切。
- **桌面級步驟計畫卡片、離線 KaTeX 與按需全螢幕輸入**：原生重現步驟計畫卡片、**非破壞性按需全螢幕輸入框**、**對話排序模式**、可展開 `Working` 列、**手動捲動暫停自動跟隨**與超過 64 MiB 超大對話軌跡串流解碼；支援 180+ 語言離線語法高亮、高對比淺色行內程式碼（`#D97706`）、詞級行內 Diff、**全端離線 KaTeX（內建 `mhchem` 與本機字型）**、離線 Mermaid 自動修復、**雙級高畫質圖**、**可互動 HTML 產物預覽卡片**、**MCP Apps (`ui://`) / Generative UI** 與高密度 PDF 懶載入預覽。
- **原生互動卡片、單對話權限覆寫與高風險 Diff 預檢**：完整支援單選與多選 `ask_question`、帶摘要標頭與可折疊 Diff 預覽的高風險指令審批、**Agent Inbox 審批置頂**、限定工作區寫入授權、**單對話權限模式覆寫**（`Review` / `Auto` / `Turbo`）與未信任工作區一鍵授信。
- **方案放行、`/btw` 內收抽屜與多斜線指令**：支援一鍵 `Proceed`、對話封存／取消封存、Fork/Worktree 分叉、程式碼復原、單則訊息組合多條有序 `/slash` 指令，以及貼合卡片底部的 `/btw` 旁路抽屜；點按 `/skill` 徽章直達 `SKILL.md` 預覽。
- **動態工作流全生命週期 (`run_workflow`)**：內建常用範本快捷發起，攔截 Python 編排腳本並彈出安全審批卡，即時呈現階段流水線、顯示**真實執行模型**的並發子代理網格、終端機日誌與 JSON 產物。
- **Swarm 協作板與即時終端機**：桌面級 `/swarm` 蜂群協作板（分頁、完整 Markdown 巢狀清單、懸浮回底按鈕與運行中蜂群置頂）；原生接入 PTY 終端機 WebSocket 串流、MCP Server 開關熱更新與 Agent Memories 讀寫。
- **桌面級排程任務與背景任務中心**：三端支援用 Prompt 建立排程任務、詳情編輯、立即執行與啟停 Automations，並跨對話監控全域背景任務與即時日誌。
- **即時語音通話、聽寫與朗讀**：全端支援 Antigravity 全雙工語音協定（iOS 啟用硬體級回聲消除 AEC）、原生串流語音聽寫、回覆語音朗讀與倍速播放。
- **即時上下文水位拆解與速率**：頂部狀態列即時顯示上下文圓環、**Context Breakdown 佔比拆解與 Top 3 步驟直跳定位**、`TTFT / TPS` 生成速率，逼近上限時提供一鍵 `/compact` 救援卡片。
- **全尺寸額度與活躍對話小工具 & CarPlay 即時步驟（iOS）**：涵蓋鎖定螢幕與主畫面全尺寸額度小工具、`AgentStatusWidget`、StandBy、iOS 26 CarPlay 與 Apple Watch 智慧疊放。
- **程式碼與工作區管理直達**：支援首頁依專案／Chat 原地篩選、新建本機工作區、**附本機目錄選擇器、原地新建資料夾與非同步進度的 GitHub 倉庫 Clone**、對話全文秒搜（SQLite FTS5）、匯出 Markdown、查看 `Changes` Diff、快取加速 `git status` 與原生 `Commit & Push`／分支管理；對話清單與氣泡自動關聯 **GitHub PR 即時狀態膠囊與詳情彈窗**，並內建 `/slash` 斜線指令、操作提示手勢指南與 MCP／技能健康看板。
- **跨端游標與實體外設**：Follow-Me 游標引擎智慧仲裁桌面與行動端活躍對話；支援 `integrations/yoooclaw/` 隨身硬體按鍵語音直連注入活躍對話。

</details>

## 📊 Multigravity iOS / Android Google Antigravity 5 小時與每週額度小工具（桌面與鎖定畫面）

Multigravity 原生提供 **iOS**（WidgetKit：鎖定畫面、主畫面 Small–ExtraLarge、待機模式 StandBy、iPad、CarPlay 與 Apple Watch 錶面）與 **Android**（主畫面小工具）雙端額度追蹤：

- **5 小時滾動窗與每週額度即時掌握：** 並排顯示 Gemini 與 Claude 額度剩餘百分比、倒數計時與消耗配速指針，避免離席誤觸限額。
- **主動額度提醒：** 支援低額度推播預警（預設 `≤20%` 警告、`≤5%` 危急並附預估耗盡時間）與提前重置通知。
- **本機優先信任架構：** 日常對話、審批與額度小工具皆由本機 `mgy` 閘道直接連線已登入的 Antigravity（支援區網、Tailscale、IPv6 或 `mgy-e2ee-v1` 端對端加密中繼），手機端免登入 Google 帳號。 [額度小工具與審批指南](https://multigravity.app/zh-hant-quota-widget.html) · [安全與加密架構](https://multigravity.app/zh-hant-security.html)

## 🔔 Multigravity 鎖定畫面與動態島一鍵審批 Google Antigravity 指令與 `/swarm` 監控

離開電腦桌時不需開遠端桌面或手機 SSH/tmux，即可透過 **iPhone、iPad、Apple Watch 與 Android** 持續監控 Google Antigravity `/swarm` 任務並遠端審批終端指令：

- **鎖定畫面、Dynamic Island 即時動態與手錶一鍵審批：** 透過 APNs/FCM 推播接收高風險終端指令與 Diff 預覽，切換 App 或鎖定螢幕不斷線，免開主畫面即可核准或拒絕。
- **原生 `/swarm` 蜂巢拓樸（支援 iPad 雙欄與摺疊機）：** 即時檢視主協調器與所有平行 Worker 進度、實際模型標籤，點擊即可深入檢視任一子任務軌跡。
- **主機防休眠與跨網續連：** 任務進行中自動防止電腦閒置休眠，搭配區網與 `mgy-e2ee-v1` 加密中繼，行動網路切換也能穩定接續。 [`/swarm` 監控與鎖定畫面審批指南](https://multigravity.app/zh-hant-swarm-mobile.html) · [官方 App 與 Multigravity 比較](https://multigravity.app/zh-hant-mobile-guide.html)

## ❓ 常見問題（FAQ）

**電腦關機後還能繼續嗎？**

存取本機工作區需要主機保持連線。Google Remote Agents 可在電腦關機後繼續在雲端執行。Google Remote Control 透過加密的 WebRTC 直接或經中繼連至線上主機。 [Remote Control](https://antigravity.google/docs/remote-control/)

**手機需要登入 Google 嗎？**

與自己的閘道配對即可。選用的帳號切換功能會視需要讀取本機 OAuth 憑證，可能連線至 Google 更新憑證並重新啟動 Antigravity。模型請求可能交由所選服務商處理。

開啟系統通知後，推播中繼會短暫處理通知內容，再由 Apple 或 Google 傳送。嚴格遮蔽預設關閉，可設定 `MGY_PUSH_REDACT=1` 或停用推播。外部 AI 和 Webhook 會依設定接收相應內容。 [安全性](SECURITY.md) · [隱私權](PRIVACY.md)

**為什麼在外面傳不了 100 MiB 的影片？**

直連閘道預設每個檔案上限為 200 MiB，可自行調整。經中繼時每個檔案上限為 64 MiB，若設定更低則以較低值為準。用戶端、檔案類型及上游服務也可能另有限制。

**正式版與測試版怎麼選？**

日常使用建議選正式版。滾動測試版以 Beta 頁面當次附件為準。iOS 測試優先使用 TestFlight，可用版本視測試群組而定。 [正式版](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · 只有 Beta 頁面的 Assets 列出 `*-unsigned.ipa` 時才提供自行簽署的安裝包。自行簽署的版本無法使用官方 APNs 推播和遠端即時動態更新。
- **Android** · Google Play 版由商店更新，使用系統相簿與標準 FCM 通知。Direct 直裝版提供 App 內更新、內嵌相簿和 dataSync 前景服務。Beta APK 屬於 Direct。兩者套件名稱不同，僅同一管道、簽章相符且版本號允許時才能覆蓋安裝。 從 Direct v1.2.6 或更舊版本移轉時，舊簽章不相容，請先備份，再解除安裝並重新安裝一次。
- **Beta** · 選用的 5 小時額度預熱預設關閉，開啟後會主動發出請求，可能消耗額度。

## Google Antigravity 官方 App / Remote Control vs Multigravity（iOS / Android）

以下比較原生行動應用程式。實際可用性也取決於網路、商店地區與組織授權。 · 2026-12-26

| 比較項目 | Google Antigravity Mobile（官方） | Multigravity（免費 · MIT 原生） |
| :--- | :--- | :--- |
| **支援系統與裝置** | iOS / iPadOS 26+ · Android 14+（手機、摺疊裝置、平板；跟隨裝置語言） | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA（20 種語言） |
| **遠端操作與審批** | 核准、Android 通知回覆、差異檢視、localhost 預覽、語音聽寫與 Swarm；電腦關機可用雲端 Remote Agents | APNs / FCM 鎖屏與動態島一鍵核准、Apple Watch 二步審批、程式碼差異、localhost 預覽與 `/swarm` 蜂群看板 |
| **額度與本機工具鏈** | [Google 官方文件](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | 5h / 每週額度小工具（目前帳號本機讀取、備用帳號按需重新整理、自動切換預設停用）、定時發送、PTY 終端、Git Commit / Push 與即時語音 |
| **連線方式與地區限制** | Google 雲端 / 加密 WebRTC；EEA、英國、瑞士受限，尚未支援 Gemini Enterprise | 本機 `mgy` 閘道（LAN / Tailscale / IPv6 / `mgy-e2ee-v1` 或自建中繼）；支援 EEA、英國、瑞士與 Enterprise（[完整對比](https://multigravity.app/zh-hant-mobile-guide.html)） |

Google 原生行動版在歐洲經濟區、英國和瑞士受限，尚未支援 Gemini Enterprise。符合資格的 Gemini Team 和按用量計費的 Workspace 帳號可能需要管理員啟用。網頁版另有適用條件。 [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ 常用 CLI 與設定

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[正式版 · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [安裝與疑難排解](docs/installation_and_testing_guide_zh_hant.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

獨立安裝時，以 `mgy update` 取得更新的正式版，以 `mgy update --beta` 取得測試版。較新的 Beta 不會自動降版，建議等待更新的正式版。手動降版前請先備份並檢查設定相容性。Homebrew 使用者請執行 `brew upgrade mgy`，WinGet 使用者請執行 `winget upgrade GHSaiMo.Multigravity`。

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ 架構概覽</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

預設中繼無須手動設定 cloudflared，安裝程式可能下載它作為備援。

```bash
mgy service install  # 註冊開機自動背景常駐服務 (macOS launchd / Linux systemd / Windows 工作排程)
mgy service status   # 查看背景服務狀態與日誌 (支援 start / stop / restart / logs -f / uninstall)
mgy pair             # 產生新的 5 分鐘配對 QR Code (支援 -copy / -uri / -hub 6 碼 Hub 接入碼)
mgy hub              # 啟動多機聚合 Hub（自動掃描區網 mgy，支援 -headless）
mgy hub pair <名稱>  # 透過 6 碼確認碼接入區網普通 mgy（亦可用 mgy hub scan 掃描）
mgy cockpit          # 設定 Cockpit 報表服務與 Token
mgy cloudflare       # 設定 Cloudflare 穿透隧道 (別名: mgy cf)
mgy list             # 查看已配對裝置
mgy help             # 查看完整指令與啟動參數
```

- **預設設定目錄**：`~/.multigravity/.env`（自動相容遷移舊版 `~/.antigravity-mobile/`）。
- **進階文件**：完整索引見 [文件中心](docs/README.md)——含 [Antigravity CLI (`agy`) 接入與排查指南](docs/agy_cli_guide_zh_hant.md) · [自建中繼節點（BYO-Relay）指南](docs/self_hosted_relay_guide_zh_hant.md) · [IPv6 直連設定指南](docs/ipv6_direct_guide_zh_hant.md) · [多機聚合 Hub 指南](docs/hub_guide_zh_hant.md) · [安裝與維運指南](docs/installation_and_testing_guide_zh_hant.md) · [iOS 本機建置指南](docs/ios_build_guide_zh_hant.md) · [language_server RPC 說明](docs/ls_rpc_integration_notes.md)。

</details>

<details>
<summary>解除安裝</summary>

> **解除安裝** · 若只要移除開機服務，請執行 `mgy service uninstall`，前景程序需另行停止。解除安裝指令碼預設會刪除設定及配對紀錄，也可能停止其他 cloudflared 通道。請先下載並檢閱指令碼。以下範例會同時保留設定與 cloudflared。Homebrew 請執行 `brew uninstall mgy`，WinGet 請執行 `winget uninstall GHSaiMo.Multigravity`。

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## 從原始碼建置與參與開發

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_zh_hant.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [安全性](SECURITY.md) · [隱私權](PRIVACY.md)

使用相符的 Go 工具鏈或啟用自動選擇。`make test` 涵蓋 cmd 和 internal，`go test ./...` 也會執行 web 的 Go 測試。

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [素材庫](https://github.com/GHSaiMo/multigravity-media-kit) · [微信](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 社群生態

除官方精簡的 `mgy` 命令列閘道外，社群開發者也基於官方 [CLI v1 `--json` 協定](docs/cli_json_contract.md) 打造了獨立開源的伴生工具：

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)**（by [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [Releases 下載](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [詳細介紹 #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176)）  
  專為官方 `mgy` 閘道設計的輕量圖形系統匣用戶端（Tauri v2 + Rust + React），完整複用官方 `mgy` 執行檔與 `~/.multigravity` 資料目錄，不修改閘道核心邏輯。支援系統匣常駐（關窗自動釋放 WebView）、無黑框託管與防孤兒程序、外部實例／背景服務一鍵接管、高解析度掃碼配對與即時回執、線上／離線裝置撤銷、脫敏即時日誌、白名單 `.env` 視覺化編輯、官方 `mgy` 一鍵下載（SHA-256 驗證）與代理／鏡像加速；同步支援與 `mgy` 一致的 **20 種語言**介面與系統匣（含阿拉伯語／希伯來語 RTL 排版）；提供 **Windows (x64)** 安裝包／可攜版、**macOS (Apple Silicon)** `.dmg` 及 **Linux (x64)** `.deb` / `.AppImage`。

> ℹ️ 上述專案由社群開發者獨立維護，不屬於本倉庫官方發布產物；使用問題、功能建議或回饋請直接前往對應專案倉庫提交 Issue。

---

## 💬 社群與回饋

- ✈️ **Telegram 全球回饋群**：[t.me/mgyapp](https://t.me/mgyapp)（歡迎全球用戶以任意語言交流回報）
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
