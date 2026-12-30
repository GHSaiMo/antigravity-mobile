# Multigravity (`mgy`) 全平台安裝、本機測試與維運指南

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | **繁體中文** | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

本文件系統性介紹 **Multigravity (`mgy`)** 閘道（目前穩定版本 **`v1.4.0`**）於 **macOS / Linux / Windows** 的完整生命週期管理，涵蓋**一鍵安裝與升級、設定與資料目錄規範、本機自測方案、背景自啟服務、乾淨解除安裝與常見問題排查**。

---

## 目錄

1. [一鍵安裝、升級與原理](#1-一鍵安裝升級與原理)
2. [全域設定與資料目錄規範](#2-全域設定與資料目錄規範)
3. [本機開發與功能自測方案](#3-本機開發與功能自測方案)
4. [完整解除安裝方案](#4-完整解除安裝方案)
5. [官方版本發布資產規範](#5-官方版本發布資產規範)
6. [常見問題與故障排查（FAQ）](#6-常見問題與故障排查faq)

---

## 1. 一鍵安裝、升級與原理

### 1.1 推薦安裝指令

安裝腳本支援依語系自動切換輸出（可由 `MGY_LANG` 或 `--lang` 指定），自動偵測系統架構與本機代理並於 GitHub 直連或鏡像之間自動切換：

讓電腦或伺服器保持連線，開啟 Antigravity 桌面應用程式並登入。若無桌面環境，請先啟動 CLI 服務。只開啟 `agy` 互動介面還不夠。 [Antigravity CLI](agy_cli_guide_zh_hant.md)

#### 🤖 交給電腦 AI 一鍵安裝閘道（推薦）

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
請讀取 https://multigravity.app/install.md 並在這台電腦上安裝與設定 Multigravity (mgy) 為背景常駐服務，接著產生配對 QR 碼或連結讓我連線手機。
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 套件管理員（選用）

- 選用 · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- 選用 · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · 日常使用建議選正式版。滾動測試版以 Beta 頁面當次附件為準。iOS 測試優先使用 TestFlight，可用版本視測試群組而定。

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 已安裝用戶一鍵自更新

獨立安裝時，以 `mgy update` 取得更新的正式版，以 `mgy update --beta` 取得測試版。較新的 Beta 不會自動降版，建議等待更新的正式版。手動降版前請先備份並檢查設定相容性。Homebrew 使用者請執行 `brew upgrade mgy`，WinGet 使用者請執行 `winget upgrade GHSaiMo.Multigravity`。

降版前請備份設定，閱讀目標版本說明並確認相容性。僅獨立安裝可將 `mgy update <tag>` 中的預留位置換成實際標籤。透過 Homebrew 安裝的程式請以 `brew uninstall mgy` 移除，透過 WinGet 安裝的程式請以 `winget uninstall GHSaiMo.Multigravity` 移除。

#### 💻 本機原始碼編譯安裝（需要 Go 1.26.9）

使用相符的 Go 工具鏈或啟用自動選擇。`make test` 涵蓋 cmd 和 internal，`go test ./...` 也會執行 web 的 Go 測試。 [go.mod](../go.mod)

在目標標籤的乾淨工作目錄中，透過 Git 讀取版本。未標記的提交請使用開發建置。以下指令只在目前目錄產生檔案，不覆寫已安裝的閘道。

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Development
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 安裝腳本底層流程

```mermaid
flowchart TD
    Start([開始安裝]) --> CheckOS{偵測作業系統與架構}
    CheckOS -- macOS --> DetectMacArch["辨識 Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["辨識 Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["辨識 Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[偵測本機代理與網路環境]
    DetectProxy --> Download[下載對應單架構執行檔並驗證]
    Download -- 失敗或逾時 --> FallbackMirror[自動切換鏡像 / 通用包備援]

    Download & FallbackMirror --> Extract["安裝至 ~/.local/bin/mgy"]
    Extract --> Security{平台安全處理}
    Security -- macOS --> Codesign["移除隔離屬性 xattr + Ad-hoc codesign"]
    Security -- Windows --> WinApps["登錄使用者 PATH 與執行環境"]
    Security -- Linux --> Chmod["chmod +x 賦予執行權限"]

    Codesign & WinApps & Chmod --> CheckEnv["初始化 ~/.multigravity/.env"]
    CheckEnv --> Done([安裝完成，列印版本與說明])
```

---

## 2. 全域設定與資料目錄規範

所有設定、憑證與日誌皆集中存放於 `~/.multigravity/`（Windows 為 `%USERPROFILE%\.multigravity\`，自動相容遷移舊版 `~/.antigravity-mobile/`）：

| 路徑 | 用途說明 | 權限 |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | 閘道主執行檔（內嵌 Web/PWA 靜態資產） | `0755` |
| `~/.multigravity/.env` | 全域環境變數設定檔 | `0600` |
| `~/.multigravity/admin_token` | 管理員特權密鑰（首次啟動自動產生） | `0600` |
| `~/.multigravity/auth_salt` | 配對裝置權杖加鹽雜湊 Salt | `0600` |
| `~/.multigravity/auth_store.json` | 已授權配對裝置清單（裝置名、公鑰、語系偏好、活躍時間） | `0600` |
| `~/.multigravity/hub_*.json` | 多機聚合 `mgy hub` / `mgy node` 節點與授權設定 | `0600` |
| `~/.multigravity/logs/` | 背景服務輪轉日誌目錄（`service.log`） | `0755` |

### 常用核心環境變數（`~/.multigravity/.env`）

| 變數名 | 預設值 | 說明 |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | 主 HTTP / WebSocket 監聽連接埠 |
| `MULTIGRAVITY_HOST` | `""` | 監聽位址（預設全 IPv4 介面；`127.0.0.1` 僅限本機） |
| `MGY_LANG` | 自動偵測 | 終端機與日誌語系（`zh` / `zh-Hant` / `en` / `ja` / `tr`） |
| `CF_TUNNEL_ENABLED` | `1` | 啟用遠端公網中繼通道（設 `0` 僅保留區網／自建直連） |
| `APNS_ENABLED` | `1` | 啟用 iOS 原生 APNs 推播與遠端動態島更新 |
| `MGY_PUSH_REDACT` | `0` | 設為 `1` 強脫敏推播正文（擦除標題、指令與路徑） |
| `MGY_PUSH_RICH_COMPLETION` | `0` | 設為 `1` 在任務完成推播中顯示對話標題、步數副標題與清理後的最終回覆預覽（與 `MGY_PUSH_REDACT=1` 同時啟用時以強脫敏優先） |
| `MGY_PREVENT_SLEEP` | `1` | 任務執行期動態防休眠守衛（允許熄屏，閒置 2 分鐘自動釋放） |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | 設為 `1` 開啟 IPv4/IPv6 雙堆疊監聽（見 [IPv6 直連指南](ipv6_direct_guide_zh_hant.md)） |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | 空 / `58943` | 閘道原生 HTTPS 憑證鏈、私鑰與獨立 TLS 連接埠 |
| `MGY_CUSTOM_RELAY_*` | 空 | 自建零知識中繼設定（見 [BYO-Relay 指南](self_hosted_relay_guide_zh_hant.md)） |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | 日誌層級（`debug` / `info` / `warn` / `error`） |

---

## 3. 本機開發與功能自測方案

### 情境一：線上安裝與版本驗收

以下指令請視需要個別執行。安裝服務前請先結束前景程序。首次安裝測試請使用臨時系統帳號或虛擬機。

```bash
mgy version
mgy service status
```

[正式版 · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### 情境二：純淨首次啟動（Clean Slate Test）

選一種方式安裝閘道，在前景執行 `mgy` 並保持視窗開啟。服務已在執行時可直接配對。 預設中繼無須手動設定 cloudflared，安裝程式可能下載它作為備援。

用 App 掃描 QR 碼，或在瀏覽器開啟閘道顯示的網址。首次在前景啟動且尚無配對裝置時會顯示 QR 碼。若已逾時、未顯示或閘道以服務方式執行，請在主機執行 `mgy service status` 檢查狀態，再執行 `mgy pair`。

連上正確的主機後，試著開啟一則對話。若清單空白，請確認工作區、登入帳號和連線。配對碼預設 5 分鐘內限用一次，QR 碼與連結請僅在自己的裝置上使用。

一般配對無須在手機輸入 Google 密碼。經中繼傳送的對話會在裝置與自己的閘道之間進行端對端加密。 與自己的閘道配對即可。選用的帳號切換功能會視需要讀取本機 OAuth 憑證，可能連線至 Google 更新憑證並重新啟動 Antigravity。模型請求可能交由所選服務商處理。 [Privacy](../PRIVACY.md) · [Security](../SECURITY.md)

### 情境三：外網 5G 與 PC 桌面工作台連通性驗證
1. **手機端驗證**：關閉 Wi-Fi 切換至 5G/4G 行動網路，開啟 Multigravity App 掃碼，確認「設定 → 網路連線」顯示遠端 E2EE 中繼在線；
2. **PC 瀏覽器驗證**：於瀏覽器開啟 `https://<8位ID>.multigravity.app`，輸入 6 位配對碼即可使用完整 E2EE **PC 桌面工作台（非 PWA）**；開啟 `/?view=pwa` 可檢視手機 PWA 介面；
3. **明文防降級驗證**：測試明文存取業務介面回傳 `HTTP 426`。

### 情境四：常用 CLI 與開機背景常駐服務

以下指令請視需要個別執行。安裝服務前請先結束前景程序。首次安裝測試請使用臨時系統帳號或虛擬機。

- `mgy pair` · 產生新的 5 分鐘有效配對 QR Code 與 6 位碼（-hub 簽發 Hub 碼）
- `mgy list` · 查看已配對裝置
- `mgy cockpit` · 設定 Cockpit 報表服務與低風控更新策略
- `mgy hub scan` · 掃描區網內可聚合的 mgy 主機
- `mgy service install` · 註冊並立即啟動背景服務
- `mgy service status` · 查看服務狀態與本機探活
- `mgy service logs -f` · 即時追蹤 ~/.multigravity/logs/service.log
- `mgy service restart` · 升級或修改 .env 後重啟服務
- `mgy service uninstall` · 停止並移除背景服務

---

## 4. 完整解除安裝方案

> **解除安裝** · 若只要移除開機服務，請執行 `mgy service uninstall`，前景程序需另行停止。解除安裝指令碼預設會刪除設定及配對紀錄，也可能停止其他 cloudflared 通道。請先下載並檢閱指令碼。以下範例會同時保留設定與 cloudflared。Homebrew 請執行 `brew uninstall mgy`，WinGet 請執行 `winget uninstall GHSaiMo.Multigravity`。

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

如需同時刪除設定與配對，請先備份並確認其他通道不受影響，再省略兩項保留參數。只保留引擎時，設定位於同一目錄內的副本仍可能一併刪除。

降版前請備份設定，閱讀目標版本說明並確認相容性。僅獨立安裝可將 `mgy update <tag>` 中的預留位置換成實際標籤。透過 Homebrew 安裝的程式請以 `brew uninstall mgy` 移除，透過 WinGet 安裝的程式請以 `winget uninstall GHSaiMo.Multigravity` 移除。

### 清理 Shell PATH（選填）
若不再需要 `~/.local/bin`，可從 `~/.zshrc` 或 `~/.bashrc` 移除 `# Multigravity CLI PATH` 與 `export PATH="$HOME/.local/bin:$PATH"` 兩行。

---

## 5. 官方版本發布資產規範

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

只有 Beta 頁面的 Assets 列出 `*-unsigned.ipa` 時才提供自行簽署的安裝包。自行簽署的版本無法使用官方 APNs 推播和遠端即時動態更新。 [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_zh_hant.md)

Google Play 版由商店更新，使用系統相簿與標準 FCM 通知。Direct 直裝版提供 App 內更新、內嵌相簿和 dataSync 前景服務。Beta APK 屬於 Direct。兩者套件名稱不同，僅同一管道、簽章相符且版本號允許時才能覆蓋安裝。 從 Direct v1.2.6 或更舊版本移轉時，舊簽章不相容，請先備份，再解除安裝並重新安裝一次。

| 資產檔名 | 目標平台 | 說明 |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | 獨立私有正式簽章 Direct 直裝包（內建 SHA-256 校驗應用內更新與 Obtainium） |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 單架構輕量執行檔 |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 單架構輕量執行檔 |
| `multigravity-darwin-universal.tar.gz` | macOS 通用包 | arm64 + amd64 通用執行檔 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | 含 NAS / 無頭伺服器支援 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi / Oracle ARM / AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | 含 `mgy.exe`（未實測之 Windows ARM64 不進入正式發布） |

---

## 6. 常見問題與故障排查（FAQ）

請從專案儲存庫取得指令碼。無法存取 GitHub 時，可透過可信網路下載發行壓縮檔，並與官方 SHA-256 校驗值比對。執行檔校驗無法保證第三方鏡像提供的指令碼可信。 [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: 安裝後輸入 `mgy` 提示 `command not found`？
請新開終端機分頁，或執行 `source ~/.zshrc`（bash 為 `source ~/.bashrc`）。

### Q2: 提示 `bind: address already in use` 連接埠衝突？
背景已有執行中的 `mgy`（如已安裝 `mgy service`）。請先用 `mgy service status` 查看，或執行 `mgy service stop` 後再前景執行。

### Q3: macOS Gatekeeper 攔截或 Linux 權限不足？
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: 手機掃碼逾時或外網 5G 無法連線？
1. **同 Wi-Fi 下**：確認路由器未開啟 AP 隔離，且 macOS 已允許「區域網路權限」；
2. **外網 5G 下**：確認電腦端 `mgy` 已啟動並顯示專屬子網域（`https://<8位ID>.multigravity.app`），且未設 `CF_TUNNEL_ENABLED=0`；
3. **純自建外網方案**：參閱 [自建中繼節點（BYO-Relay）指南](self_hosted_relay_guide_zh_hant.md) 或 [IPv6 直連設定指南](ipv6_direct_guide_zh_hant.md)。
