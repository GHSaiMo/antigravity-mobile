# Multigravity (`mgy`) 全平台安裝、本機測試與維運指南

> 🌐 [简体中文](installation_and_testing_guide.md) | **繁體中文** | [English](installation_and_testing_guide_en.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md)

本文件系統性介紹 **Multigravity (`mgy`)** 閘道（目前穩定版本 **`v1.3.0`**）於 **macOS / Linux / Windows** 的完整生命週期管理，涵蓋**一鍵安裝與升級、設定與資料目錄規範、本機自測方案、背景自啟服務、乾淨解除安裝與常見問題排查**。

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

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# GitHub 官方源（海外與台港推薦）
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

# 中國大陸鏡像加速源
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# GitHub 官方源
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

# 中國大陸鏡像加速源
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

#### 🔄 已安裝用戶一鍵自更新
```bash
mgy update                  # 自動檢查最新正式版並經 SHA-256 校驗覆蓋升級
mgy update v1.3.0           # 指定安裝特定版本（重複拉取可加 -force）
mgy service restart         # 若採背景服務模式，升級後重啟套用
```
> 手機端亦可在 **設定 → 關於 → 主機更新** 遠端一鍵觸發電腦端 `mgy` 自更新。

#### 💻 本機原始碼編譯安裝（需要 Go 1.26+）
```bash
# 建議直接使用 Makefile（自動注入最新 Git Tag 版本號並於 macOS 執行 Ad-hoc 簽章）
make install-local

# 或手動編譯：
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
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
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
which mgy
mgy version   # 預期輸出 1.3.0（或目前最新正式版）
```

### 情境二：純淨首次啟動（Clean Slate Test）
```bash
rm -rf ~/.multigravity
mgy
```
預期結果：自動產生 `~/.multigravity/.env` 與 `admin_token`、免下載 `cloudflared` 自動接入多地域 E2EE 中繼池，並於看板顯示**永久專屬公網子網域（`https://<8位ID>.multigravity.app`）**與一次性配對 QR Code。

### 情境三：外網 5G 與 PC 桌面工作台連通性驗證
1. **手機端驗證**：關閉 Wi-Fi 切換至 5G/4G 行動網路，開啟 Multigravity App 掃碼，確認「設定 → 網路連線」顯示遠端 E2EE 中繼在線；
2. **PC 瀏覽器驗證**：於瀏覽器開啟 `https://<8位ID>.multigravity.app`，輸入 6 位配對碼即可使用完整 E2EE **PC 桌面工作台（非 PWA）**；開啟 `/?view=pwa` 可檢視手機 PWA 介面；
3. **明文防降級驗證**：測試明文存取業務介面回傳 `HTTP 426`。

### 情境四：常用 CLI 與開機背景常駐服務
```bash
mgy pair                   # 產生新的 5 分鐘有效配對 QR Code 與 6 位碼（-hub 簽發 Hub 碼）
mgy list                   # 查看已配對裝置
mgy clear all              # 解除所有裝置配對（或 mgy clear <dev_id>）
mgy cockpit                # 設定 Cockpit 報表服務與低風控更新策略
mgy hub scan               # 掃描區網內可聚合的 mgy 主機

# 跨平台開機自啟背景服務（macOS launchd / Linux systemd / Windows 工作排程，支援零系統管理員權限備援）
mgy service install        # 註冊並立即啟動背景服務
mgy service status         # 查看服務狀態與本機探活
mgy service logs -f        # 即時追蹤 ~/.multigravity/logs/service.log
mgy service restart        # 升級或修改 .env 後重啟服務
mgy service uninstall      # 停止並移除背景服務
```

---

## 4. 完整解除安裝方案

### 方法 A：一鍵線上徹底解除安裝（推薦）
```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```
```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*（中國大陸環境可在 URL 前加上 `https://ghfast.top/`）*

### 方法 B：本機腳本與進階保留選項
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # 徹底解除安裝
./scripts/uninstall.sh --keep-config  # 保留 ~/.multigravity 設定目錄
./scripts/uninstall.sh --keep-cf      # 保留舊版 cloudflared 二進位檔

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
.\scripts\uninstall.ps1 -KeepCloudflared
```

### 方法 C：手動命令列清理
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### 清理 Shell PATH（選填）
若不再需要 `~/.local/bin`，可從 `~/.zshrc` 或 `~/.bashrc` 移除 `# Multigravity CLI PATH` 與 `export PATH="$HOME/.local/bin:$PATH"` 兩行。

---

## 5. 官方版本發布資產規範

每次正式 Release（由 [`.github/workflows/release.yml`](../.github/workflows/release.yml) 自動建置）固定發布 **8 個核心資產**：

| 資產檔名 | 目標平台 | 說明 |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | 獨立私有正式簽章 Direct 直裝包（內建 SHA-256 校驗應用內更新與 Obtainium） |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | 未簽章 IPA（供自簽側載；正式版同步上架 App Store & TestFlight） |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | 單架構輕量執行檔 |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | 單架構輕量執行檔 |
| `multigravity-darwin-universal.tar.gz` | macOS 通用包 | arm64 + amd64 通用執行檔 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | 含 NAS / 無頭伺服器支援 |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi / Oracle ARM / AWS Graviton 等 |
| `multigravity-windows-amd64.zip` | Windows x86_64 | 含 `mgy.exe`（未實測之 Windows ARM64 不進入正式發布） |

---

## 6. 常見問題與故障排查（FAQ）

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
