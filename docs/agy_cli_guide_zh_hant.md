# Antigravity CLI (`agy`) 接入與排查指南

> 🌐 [简体中文](agy_cli_guide.md) | **繁體中文** | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md)

**Multigravity (`mgy`)** 不僅支援桌面端 **Antigravity App** 與 **Antigravity IDE**，同樣支援接入無介面／終端優先的 **Antigravity CLI (`agy`)**（涵蓋 Windows、macOS 與 Linux）。

由於 CLI 的互動式終端與背景守護服務運作模式不同，許多使用者在僅啟動 `agy` 或 `agy --remote-control` 時，會遇到 **`mgy` 停在「等待 Antigravity 啟動...」、手機看得到對話清單但點進去卻提示「未啟動 Antigravity」或「Gateway Error」**。本文提供完整原理解析、升級與設定步驟以及現場診斷指令。

> **版本建議**：如需使用 `MGY_PREFER_TARGET=cli`（多實例共存時優先連線 CLI）以及強化的守護行程探索邏輯，請升級至 **`v1.3.1-beta.1`**（或後續 **`v1.3.1+`** 正式版）。

---

## 目錄

1. [為什麼直接執行 `agy` / `agy --remote-control` 連不上？](#1-為什麼直接執行-agy--agy---remote-control-連不上)
2. [第一步：將 `mgy` 升級至 `v1.3.1-beta.1`（或 `v1.3.1+`）](#2-第一步將-mgy-升級至-v131-beta1或-v131)
3. [第二步：設定 `.env` 優先連線 CLI](#3-第二步設定-env-優先連線-cli)
4. [第三步：以背景守護模式啟動 Antigravity CLI (`agy`)](#4-第三步以背景守護模式啟動-antigravity-cli-agy)
5. [第四步：啟動 `mgy` 並確認連線狀態](#5-第四步啟動-mgy-並確認連線狀態)
6. [排查清單與現場診斷指令](#6-排查清單與現場診斷指令)
7. [附：後續切回正式版或回滾版本](#7-附後續切回正式版或回滾版本)

---

## 1. 為什麼直接執行 `agy` / `agy --remote-control` 連不上？

1. **`agy --remote-control`（帶連字號參數）≠ `agy remote-control start`（守護子指令）**
   - 直接在終端執行 `agy` 或 `agy --remote-control` / `agy -remote-control`，啟動的是**互動式終端 TUI**（後者僅建立連向 Google 官方網頁的雲端反向隧道），**不會**啟動本機 ConnectRPC `language_server` 守護服務，也不會寫入 `daemon/` 描述檔。
   - `mgy` 需要的是**不帶連字號的子指令** `agy remote-control start`（於背景執行 `agy remote-control serve`）。
2. **為什麼 `mgy` 顯示「等待 Antigravity 啟動...」，手機卻能看到對話清單？**
   - `mgy` 對對話清單介面內建了**零 RPC 本機 SQLite 備援**（直接讀取本機 `conversation_summaries.db`），因此尚未連上上游引擎時仍可顯示對話標題；
   - 但點進具體對話查看訊息內容或發送新訊息時，必須走線上 `language_server` ConnectRPC 介面，未連上後端就會回傳 `503`（提示「電腦端 Antigravity 未開啟或尚未連線」）或 `502`（提示「Gateway Error／網路或閘道異常」）。
3. **App 與 CLI 資料目錄各自獨立**
   - Antigravity App 資料目錄：`~/.gemini/antigravity/`（Windows：`%USERPROFILE%\.gemini\antigravity\`）
   - Antigravity CLI 資料目錄：`~/.gemini/antigravity-cli/`（Windows：`%USERPROFILE%\.gemini\antigravity-cli\`）
   - 兩套對話與 `daemon/` 檔案互不共用；同一台電腦同時安裝 App 與 CLI 時，可透過 `.env` 指定 `mgy` 優先連線哪一側。

> **Windows 權限一致性提醒**：請全程使用**同一位一般使用者的一般權限 PowerShell** 執行 `agy` 與 `mgy`，切勿一個用系統管理員權限、另一個用一般權限（Windows UAC 隔離會導致無法讀取行程命令列或落入不同的使用者目錄）。

---

## 2. 第一步：將 `mgy` 升級至 `v1.3.1-beta.1`（或 `v1.3.1+`）

先停止目前正在執行的 `mgy`（若以背景服務運作執行 `mgy service stop`，前景視窗直接按 `Ctrl + C` 關閉），接著執行升級：

### Windows（一般權限 PowerShell）

```powershell
# 強制升級至 v1.3.1-beta.1（自動下載、SHA-256 驗證並替換 mgy.exe）
mgy update -force -version v1.3.1-beta.1

# 確認版本號已更新
mgy version
```

**若下載 GitHub / `checksums.txt` 逾時**：
- **方式 A（本機有代理時）**：先為目前 PowerShell 指定代理連接埠（依實際連接埠修改，如 `7890` / `7897` / `10808`）後重試：
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update -force -version v1.3.1-beta.1
  ```
- **方式 B（手動下載覆寫）**：
  1. 前往 GitHub Releases 下載 `multigravity-windows-amd64.zip`：  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.3.1-beta.1`
  2. 查詢目前 `mgy.exe` 路徑：
     ```powershell
     (Get-Command mgy).Source
     ```
  3. 解壓縮出新的 `mgy.exe` 覆蓋原檔。若 `%USERPROFILE%\.local\bin\mgy.exe` 與 `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` 兩處皆存在，請一併覆蓋。

### macOS / Linux

```bash
mgy update -force -version v1.3.1-beta.1
mgy version
```

*（若本機 `mgy` 是透過 Homebrew 安裝，可先以 `mgy update -force -version v1.3.1-beta.1` 測試，或待 `v1.3.1` 正式版推出後執行 `brew upgrade mgy`。）*

---

## 3. 第二步：設定 `.env` 優先連線 CLI

編輯 `mgy` 全域設定檔 `~/.multigravity/.env`（Windows 可在 PowerShell 執行 `notepad "$env:USERPROFILE\.multigravity\.env"`），加入：

```env
MGY_PREFER_TARGET=cli
```

- `MGY_PREFER_TARGET` 支援 `app` / `ide` / `cli`，自 **`v1.3.1-beta.1`** 起正式支援（`v1.3.0` 尚未支援此環境變數）。
- 若同一台電腦同時安裝了 App 與 CLI，想強制鎖定僅讀寫 CLI 資料目錄（或在 `v1.3.0` 相容使用），亦可一併加上：
  - **Windows**：`MGY_ANTIGRAVITY_DATA_DIR=C:\Users\<你的使用者名稱>\.gemini\antigravity-cli`
  - **macOS / Linux**：`MGY_ANTIGRAVITY_DATA_DIR=/home/<你的使用者名稱>/.gemini/antigravity-cli`（macOS 為 `/Users/<你的使用者名稱>/.gemini/antigravity-cli`）

儲存後重新啟動 `mgy` 套用設定。

---

## 4. 第三步：以背景守護模式啟動 Antigravity CLI (`agy`)

1. 先關閉先前透過 `agy` 或 `agy --remote-control` 開啟的互動式終端視窗。
2. 若在 Windows 上曾以系統管理員權限註冊過排程任務，請先在管理員視窗執行一次 `agy remote-control stop` 清除乾淨，再回到**一般權限 PowerShell** 執行：

```powershell
# 1. 停止舊的背景守護行程（如有）
agy remote-control stop

# 2. 啟動 CLI 背景守護服務（注意：remote-control 前面沒有連字號）
agy remote-control start

# 3. 確認守護服務正常運作
agy remote-control status
```

*（macOS / Linux 指令完全相同：`agy remote-control stop && agy remote-control start && agy remote-control status`。Linux 上對應 systemd 使用者服務 `antigravity-cli-daemon.service`。）*

---

## 5. 第四步：啟動 `mgy` 並確認連線狀態

在同一個一般權限終端啟動 `mgy`（若已安裝背景服務則執行 `mgy service restart`）：

```powershell
mgy
```

觀察啟動看板的 **「目標實例」** 一行：

- **連線成功**：顯示 `➜ 目標實例: 已連線 (PID xxxx, 連接埠 xxxxx)`，此時手機 App 重新整理即可正常開啟並操作 CLI 對話。
- **語音功能說明**：在 `agy CLI`（`remote-control serve`）模式下，Google 上游預設停用即時全雙工語音通道（`/voice/ws` 回傳 `404`），`mgy` 會自動偵測並提示；手機端可正常使用**長按麥克風串流語音聽寫**或文字對話。

---

## 6. 排查清單與現場診斷指令

若嚴格依上述步驟執行 `agy remote-control start` 後，`mgy` 仍停在「等待 Antigravity 啟動...」，請依以下兩步排查：

### 6.1 擷取現場資訊（Windows PowerShell）

執行以下 3 行指令（分享結果前請注意遮蔽可能出現的 `csrfToken`）：

```powershell
# 1. 檢查 CLI daemon 描述檔是否已產生
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. 檢查 agy / language_server 行程與完整命令列
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. 檢查上述行程實際監聽的本機 TCP 連接埠
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*（macOS / Linux 可用 `ls -la ~/.gemini/antigravity-cli/daemon` 與 `ps -eo pid,command | grep -E 'agy|language_server'` 檢查。）*

### 6.2 無 `daemon/*.json` 時的前景 `--csrf_token` 測試備援

若第 1 行指令顯示 `daemon` 目錄為空（表示該版本 `agy` 未寫出描述檔，且於記憶體隨機產生 CSRF Token），但第 3 行能看到 `agy` 已監聽本機連接埠，可嘗試顯式帶入固定 `--csrf_token` 前景測試：

```powershell
# 視窗 1：停止背景任務，改以前景顯式帶入固定 CSRF Token 啟動
agy remote-control stop
agy --csrf_token=11111111-2222-3333-4444-555555555555 remote-control serve
```

保持視窗 1 開啟，另開一個一般權限終端（視窗 2）執行 `mgy`，觀察「目標實例」是否立即轉為「已連線」。

---

## 7. 附：後續切回正式版或回滾版本

- **`v1.3.1` 正式版推出後切回正式版**：
  ```powershell
  mgy update
  ```
- **如需回滾回 `v1.3.0`**：
  ```powershell
  mgy update -force -version v1.3.0
  ```
