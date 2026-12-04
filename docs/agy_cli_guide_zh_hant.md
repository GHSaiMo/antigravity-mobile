# Antigravity CLI (`agy`) 接入與排查指南

> 🌐 [简体中文](agy_cli_guide.md) | **繁體中文** | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md) | [Türkçe](agy_cli_guide_tr.md)

**Multigravity (`mgy`)** 不僅支援桌面端 **Antigravity App** 與 **Antigravity IDE**，同樣支援接入無介面／終端優先的 **Antigravity CLI (`agy`)**（涵蓋 Windows、macOS 與 Linux）。

> **版本需求**：自動託管啟動（`mgy -cli` / `MGY_AUTO_START_CLI=1`）、`MGY_PREFER_TARGET=cli`、缺少 `--csrf_token` 精準診斷、防雙行程分腦提醒與 `MGY_UPSTREAM_CSRF_TOKEN` 備援皆已內建於 **`v1.3.1+`**。

---

## 目錄

1. [為什麼直接執行 `agy` / `agy remote-control start` 有時連不上？](#1-為什麼直接執行-agy--agy-remote-control-start-有時連不上)
2. [第一步：將 `mgy` 升級至 `v1.3.1+`](#2-第一步將-mgy-升級至-v131)
3. [方案 A（推薦）：由 `mgy` 全自動託管啟動 CLI（免手動參數）](#3-方案-a推薦由-mgy-全自動託管啟動-cli免手動參數)
4. [方案 B：自行啟動 `agy` 守護行程（外部獨立託管，`mgy` 僅複用）](#4-方案-b自行啟動-agy-守護行程外部獨立託管mgy-僅複用)
5. [環境變數速查表](#5-環境變數速查表)
6. [確認連線狀態與語音模式說明](#6-確認連線狀態與語音模式說明)
7. [排查清單與現場診斷指令](#7-排查清單與現場診斷指令)

---

## 1. 為什麼直接執行 `agy` / `agy remote-control start` 有時連不上？

1. **`agy --remote-control`（帶連字號）≠ 本機守護服務**
   - 直接執行 `agy` 或 `agy --remote-control` / `agy -remote-control` 啟動的是**互動式終端 TUI**（後者僅建立連向 Google 官方網頁的雲端反向隧道），**不會**提供 `mgy` 所需的本機 ConnectRPC `language_server` 服務。
2. **部分版本 `agy remote-control start` 不寫出 `daemon/*.json`，且 `csrf_token` 僅存於記憶體**
   - 桌面端 Antigravity 啟動後會將本機連接埠與 `csrfToken` 寫入 `~/.gemini/antigravity/daemon/{hub,ls}_*.json`，供 `mgy` 直接讀取並握手。
   - 但在部分版本的 `agy` CLI（尤其是 Windows 平台）中，`agy remote-control start` **不會**在 `~/.gemini/antigravity-cli/daemon/` 產生描述檔，且啟動命令列也不含 `--csrf_token`——它只在行程記憶體中隨機產生 Token。外部行程既讀不到檔案也讀不到記憶體，導致 `mgy` 無法通過驗證。
   - 自 **`v1.3.1`** 起，`mgy` 會精準辨識此狀態並提示原因，同時內建 **全自動託管模式**，自動以隨機 UUID 啟動並守護 `agy remote-control serve`，徹底省去手動輸入參數。
3. **為什麼 `mgy` 尚未連線，手機卻能看到對話清單？**
   - `mgy` 對對話清單內建了**零 RPC 本機 SQLite 備援**（直接讀取 `conversation_summaries.db`），因此未連上上游時仍能列出標題；但點進具體對話或傳送訊息必須走線上 RPC，未連上後端時會回傳 `503`（電腦端未連線）或 `502`（Gateway Error）。
4. **App 與 CLI 資料目錄各自獨立**
   - Antigravity App：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
5. **嚴禁雙開 `agy` 行程（防「分腦」風險與方案 A / B 選型）**
   - 在 Linux 無頭伺服器等環境下，若原先已透過 `systemd --user` 或手動執行著不帶 `--csrf_token` 的官方 `agy remote-control serve`（用於官方 Remote Control 網頁端），在**未停止舊行程**的情況下直接開啟 `MGY_AUTO_START_CLI=1`，`mgy` 會無法複用舊行程而再託管啟動**第 2 個** `agy` 實例。
   - 兩個 `agy` 行程共用同一份 `~/.gemini/antigravity-cli/` 磁碟資料，但在記憶體中各自維護狀態與雲端控制代碼，會導致：
     - **手機端與官方網頁端「分腦」**：一端新增、刪除對話或傳送訊息後，另一端清單／狀態不同步；
     - 雲端遠端句柄互相競爭，並額外多佔約 200~900 MB 常駐記憶體。
   - **因此請務必只保留 1 個 `agy` 行程，依需求於以下兩種託管策略中二選一**：

| 維度 | 方案 A：`mgy` 唯一託管（最省事） | 方案 B：外部獨立託管，`mgy` 僅複用（伺服器長跑推薦） |
| :--- | :--- | :--- |
| 誰管理 `agy` 行程 | `mgy` 自動啟動並守護 | 系統服務（如 Linux `systemd --user`）獨立守護 |
| `~/.multigravity/.env` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=1` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=0` |
| 手機端與官方網頁端互通 | 即時互通（單行程） | 即時互通（單行程） |
| 升級／重啟 `mgy` 的影響 | 會一併重啟託管的 `agy` 子行程 | **不影響**正在執行的 `agy` 任務與官方網頁端連線 |
| 關鍵前提 | 啟動前**務必先停掉**外部舊 `agy` 服務 | 啟動外部 `agy` 時需傳入隨機 `--csrf_token` |

> **Windows 權限一致性提醒**：請全程使用**同一位一般使用者的一般權限 PowerShell** 執行 `agy` 與 `mgy`，切勿一個用系統管理員權限、另一個用一般權限（Windows UAC 隔離會導致無法讀取行程命令列或落入不同的使用者目錄）。

---

## 2. 第一步：將 `mgy` 升級至 `v1.3.1+`

先停止目前正在執行的 `mgy`（若以背景服務運作執行 `mgy service stop`，前景視窗直接按 `Ctrl + C` 關閉），再執行更新：

### Windows（一般權限 PowerShell）

```powershell
# 一鍵更新至最新版本（自動下載、SHA-256 驗證並替換 mgy.exe）
mgy update

# 確認版本號已為 v1.3.1 或更高
mgy version
```

**若下載 GitHub / `checksums.txt` 逾時**：
- **方式 1（本機有代理時）**：先為目前 PowerShell 指定代理連接埠（依實際連接埠修改，如 `7890` / `7897` / `10808`）後重試：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update
  ```
- **方式 2（手動下載覆蓋）**：
  1. 前往 GitHub Releases 下載最新版 `multigravity-windows-amd64.zip`：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/latest`
  2. 查詢目前 `mgy.exe` 位置：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 解壓縮出新的 `mgy.exe` 覆蓋原檔。若 `%USERPROFILE%\.local\bin\mgy.exe` 與 `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` 兩處皆存在，請一併覆蓋。

### macOS / Linux

```bash
mgy update
mgy version
```

*（若透過 Homebrew 安裝，亦可直接執行 `brew upgrade mgy`。）*

---

## 3. 方案 A（推薦）：由 `mgy` 全自動託管啟動 CLI（免手動參數）

> **準備工作（防雙行程分腦）**：請確認已在本機執行過 `agy` 完成帳號登入；若先前曾執行 `agy remote-control start`、手動 `agy remote-control serve` 或自建的 Linux `systemd --user` `agy` 服務，**務必先徹底停止並停用舊服務**（如 `agy remote-control stop` 或 `systemctl --user disable --now <舊服務名>`），確保全機僅保留 `mgy` 託管的唯一 `agy` 行程。

### 方式 1：前景一行指令直接啟動

```powershell
mgy -cli
```

*（macOS / Linux 指令完全相同：`mgy -cli` 或 `mgy --cli`。）*

- 自動將本次執行目標設為優先連線 CLI（若未顯式設定 `MGY_PREFER_TARGET`）；
- 自動產生隨機加密 UUIDv4 作為 `--csrf_token`，靜默啟動 `agy --csrf_token=<隨機UUID> remote-control serve`（Windows 自動隱藏主控台黑窗）；
- 子行程異常結束時自動按指數退避重啟，`mgy` 退出時優雅回收整個子行程樹，不殘留孤兒行程。

### 方式 2：常駐背景／開機自啟一條龍（搭配 `mgy service`）

編輯 `~/.multigravity/.env`（Windows PowerShell 可執行 `notepad "$env:USERPROFILE\.multigravity\.env"`），加入兩行：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=1
```

儲存後直接執行 `mgy`，或重新啟動背景服務即可：

```powershell
# 前景執行
mgy

# 或使用開機自啟背景服務（系統啟動 mgy -> mgy 自動託管啟動 agy）
mgy service restart
```

> **提示**：若僅設定 `MGY_AUTO_START_CLI=1`（未設定 `MGY_PREFER_TARGET=cli`），`mgy` 在桌面端 Antigravity App 執行中會保持待命並優先複用桌面端，僅在沒有可用上游時自動託管啟動 CLI；若同時設定 `MGY_PREFER_TARGET=cli`，即使桌面端開啟也會優先託管並連線 CLI（若已存在健康可連的外部 CLI 實例，則直接複用不重複啟動）。

---

## 4. 方案 B：自行啟動 `agy` 守護行程（外部獨立託管，`mgy` 僅複用）

若希望由系統服務獨立管理唯一的 `agy` 行程而不交由 `mgy` 託管（**特別適合 Linux 無頭伺服器長跑場景**：由於 `mgy` 迭代頻率高，此方式在每次升級／重啟 `mgy` 時**不會中斷**正在執行的任務與官方 Remote Control 網頁端連線），請先在 `~/.multigravity/.env` 中明確關閉自動託管並鎖定 CLI 偏好：

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=0
```

接著依平台環境選擇以下方式啟動唯一 `agy` 行程：

### 4.1 會產生 `daemon/*.json` 的環境（常見於部分 Linux / macOS 版本）

```bash
agy remote-control stop
agy remote-control start
agy remote-control status
```

### 4.2 不產生 `daemon/*.json` 的環境（如 Linux 無頭伺服器 `systemd` / 目前 Windows `agy`）

顯式帶入**隨機產生的 UUID** 作為 `--csrf_token` 啟動（請勿長期使用公開範例固定字串，也無需將靜態憑證落盤）：

- **Linux 持久化常駐（`systemd --user`，無頭伺服器推薦）**：

  先確認 `agy` 絕對路徑（`command -v agy`，若位於 `~/.local/bin/agy` 等路徑請依實際位置替換下方 `ExecStart`），再建立 `~/.config/systemd/user/agy-remote-control.service`：

  ```ini
  [Unit]
  Description=antigravity remote-control daemon
  After=network.target

  [Service]
  Type=simple
  ExecStart=/bin/sh -c 'exec /usr/local/bin/agy --csrf_token="$(cat /proc/sys/kernel/random/uuid)" remote-control serve'
  Restart=on-failure
  RestartSec=10s

  [Install]
  WantedBy=default.target
  ```

  利用 Linux 核心 `/proc/sys/kernel/random/uuid` 在每次啟動時自動產生一次性隨機 Token，無需將靜態憑證寫入磁碟。啟用並驗證服務：

  ```bash
  # 若先前有舊的 agy 行程，先停掉確保單行程執行
  agy remote-control stop 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now agy-remote-control.service
  systemctl --user status agy-remote-control.service

  # 可選：允許使用者級 systemd 服務在登出 SSH 後與開機時持續常駐
  loginctl enable-linger "$USER"
  ```

- **Windows（PowerShell，背景隱藏視窗啟動）**：
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux（臨時背景啟動，重啟後不會自啟；Linux 伺服器請優先使用上方 `systemd --user`）**：
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

接著啟動 `mgy`（或 `mgy service restart`），`mgy` 會自動從行程命令列擷取該隨機 Token 並複用此唯一 `agy` 行程完成握手。

---

## 5. 環境變數速查表

所有設定皆寫在 `~/.multigravity/.env`（Windows：`%USERPROFILE%\.multigravity\.env`），修改後重新啟動 `mgy` / `mgy service restart` 生效：

| 環境變數 | 說明 | 範例值 |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | 設為 `1` 開啟 `mgy` 唯一託管啟動並守護 `agy remote-control serve`（方案 A，等同 `-cli`）；設為 `0` 停用自動啟動，僅複用外部獨立託管的 `agy`（方案 B） | `1` / `0` |
| `MGY_PREFER_TARGET` | 多實例共存時的目標偏好（`app` / `ide` / `cli`），亦同步影響零 RPC 對話清單目錄偏好 | `cli` |
| `MGY_CLI_BINARY` | 顯式指定 `agy` / `antigravity-cli` 可執行檔絕對路徑（適合服務 `PATH` 精簡時） | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | 強制鎖定讀取的資料目錄（同一台電腦 App + CLI 共存且需嚴格隔離時） | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | 可選靜態 CSRF 備援（手動帶 `--csrf_token` 啟動但被 Windows UAC 隱藏命令列時） | `<你的UUID>` |

---

## 6. 確認連線狀態與語音模式說明

檢視 `mgy` 啟動看板的 **「目標實例」** 一行：

- **託管模式連線成功（單行程）**：顯示 `➜ 目標實例: 已連線 (PID xxxx, 連接埠 xxxxx, 託管 CLI)`；
- **託管模式但偵測到外部衝突行程**：看板會醒目提示 `⚠️ [雙行程分腦警告]` 並列出外部舊 `agy` PID，請依提示停掉外部舊行程（方案 A）或改由外部帶隨機 `--csrf_token` 獨立託管並設 `MGY_AUTO_START_CLI=0`（方案 B）；
- **外部模式連線成功（單行程複用）**：顯示 `➜ 目標實例: 已連線 (PID xxxx, 連接埠 xxxxx)`；
- **找不到 `agy` 執行檔**：顯示 `未找到 agy CLI（請先安裝 agy 或在 .env 中設定 MGY_CLI_BINARY）`；
- **偵測到無 Token 的外部 `agy`（未開啟自動託管）**：顯示缺少 `--csrf_token` 提示並輸出方案 A / B 防分腦引導。

> **語音功能說明**：在 `agy CLI`（`remote-control serve`）模式下，Google 上游預設停用即時全雙工語音通道（`/voice/ws` 回傳 `404`），`mgy` 會自動偵測並提示；手機端可正常使用**長按麥克風串流語音聽寫**或文字對話。

---

## 7. 排查清單與現場診斷指令

若仍無法連線，可依以下兩步快速定位：

### 7.1 擷取現場資訊（Windows PowerShell）

執行以下 3 行指令（分享結果前請遮蔽可能出現的 `csrfToken`）：

```powershell
# 1. 檢查 CLI daemon 描述檔是否已產生
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. 檢查 agy / language_server 行程與完整命令列
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 檢查上述行程實際監聽的本機 TCP 連接埠
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*（macOS / Linux 可用 `ls -la ~/.gemini/antigravity-cli/daemon` 與 `ps -eo pid,command | grep -E 'agy|language_server' | grep -v grep` 排查，並確認全機只存在 **1 個** `agy remote-control serve` 行程，避免雙行程分腦。）*

### 7.2 前景直出日誌驗證（排查 `agy` 自身未登入或啟動錯誤）

若託管模式下長時間停在「啟動連線中」或日誌顯示子行程退出，可在終端直接前景執行一次查看 `agy` 原始錯誤訊息（如帳號尚未登入、網路代理異常等）：

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*（macOS / Linux：`agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`。）*
