# Multigravity (`mgy`) IPv6 直連設定指南

> 🌐 [简体中文](ipv6_direct_guide.md) | **繁體中文** | [English](ipv6_direct_guide_en.md) | [日本語](ipv6_direct_guide_ja.md) | [Türkçe](ipv6_direct_guide_tr.md)

如果你所在的家用寬頻、校園網路、企業內網或雲端主機具備 **IPv6**，可以透過本指南為 Multigravity 閘道開啟 **IPv4/IPv6 雙堆疊監聽**（以及選配的**免反向代理原生 HTTPS 連接埠**），讓手機在 5G/4G 或其他支援 IPv6 的網路下直接連線至你的電腦，獲得更低延遲與更高頻寬；當手機切換至無 IPv6 的 Wi-Fi 環境時，仍會自動退回官方零知識 E2EE 中繼，無縫不中斷。

> **適用版本**：閘道 `mgy >= v1.3.0`（最早於 `v1.2.9-hotfix.1` 引入，現已完整內建於正式版），**預設維持純 IPv4 (`tcp4`) 關閉狀態**，按需手動開啟，對現有用戶零影響。  
> **手機端**：iOS / Android 無須額外設定即可直接使用 **DDNS + HTTPS** 方式直連。

> 獨立安裝時，以 `mgy update` 取得更新的正式版，以 `mgy update --beta` 取得測試版。較新的 Beta 不會自動降版，建議等待更新的正式版。手動降版前請先備份並檢查設定相容性。Homebrew 使用者請執行 `brew upgrade mgy`。

---

## 目錄

1. [先升級閘道](#1-先升級閘道)
2. [三種直連方式怎麼選](#2-三種直連方式怎麼選)
3. [前置檢查：確認電腦與路由器 IPv6 可用](#3-前置檢查確認電腦與路由器-ipv6-可用)
4. [方式一（推薦）：DDNS + 閘道原生 HTTPS（免反代）](#4-方式一推薦ddns--閘道原生-https免反代)
5. [方式二：DDNS + 反向代理（Caddy / Nginx / Lucky）](#5-方式二ddns--反向代理caddy--nginx--lucky)
6. [方式三：Tailscale / 區網私網 IPv6 直連](#6-方式三tailscale--區網私網-ipv6-直連)
7. [手機端設定與自動路由優先順序](#7-手機端設定與自動路由優先順序)
8. [進階選項：關閉預設中繼 / 強制 E2EE / 背景自啟服務](#8-進階選項關閉預設中繼--強制-e2ee--背景自啟服務)
9. [參數與環境變數速查表](#9-參數與環境變數速查表)
10. [常見問題排查（FAQ）](#10-常見問題排查faq)

---

## 1. 先升級閘道

在執行 `mgy` 的電腦終端機執行：

```bash
# 正式版 · https://github.com/GHSaiMo/antigravity-mobile/releases/latest
mgy update

# 查看目前版本號
mgy version
```

驗證新參數已就緒：

```bash
mgy help | grep -E "ipv6|tls-"
```

看到 `-ipv6`、`-tls-cert`、`-tls-key`、`-tls-port` 即表示版本正確。

---

## 2. 三種直連方式怎麼選

| 方式 | 適用場景 | 是否需要網域與憑證 | 推薦程度 |
| :--- | :--- | :--- | :--- |
| **方式一：DDNS + 閘道原生 HTTPS** | 已有網域與 ACME 憑證，不想額外安裝 Nginx/Caddy | 需要（單一處理程序直出，自動熱重載憑證） | ⭐⭐⭐⭐⭐ 最簡潔 |
| **方式二：DDNS + Caddy / Nginx / Lucky 反代** | 家中 NAS、軟路由或本機原本就在執行反代與自動簽憑證 | 由反向代理自動申請與續期 | ⭐⭐⭐⭐⭐ 已有反代首選 |
| **方式三：Tailscale / 私網 IPv6** | 已建置 Tailscale 異地組網，或僅在區網內使用私網 IPv6 | 不需要（走加密隧道或區網） | ⭐⭐⭐⭐ 零網域方案 |

> **為何不支援「無網域無憑證的公網裸 IPv6 明文 HTTP」（如 `http://[2408:...]:58900`）？**
> 1. **安全考量**：公網明文 HTTP 會直接暴露裝置認證權杖（Bearer Token）與對話內容；
> 2. **系統限制**：iOS 系統級 ATS 與 Android 安全攔截器皆預設禁止對公網位址發送明文 HTTP；
> 3. **位址穩定性**：家用寬頻 IPv6 前綴與系統暫時隱私位址會定期輪換，裸 IP 配對過一兩天就會失聯，使用 DDNS 網域（AAAA 紀錄）才能長期穩定。

---

## 3. 前置檢查：確認電腦與路由器 IPv6 可用

### 3.1 檢查電腦是否取得公網 IPv6

- **macOS / Linux**：
  ```bash
  curl -6 -s https://api64.ipify.org && echo
  ```
- **Windows (PowerShell)**：
  ```powershell
  curl.exe -6 -s https://api64.ipify.org
  ```

若輸出類似 `2001:...`、`2408:...`、`2409:...`、`240e:...` 等全域單播位址，表示電腦已具備公網 IPv6。

### 3.2 路由器 IPv6 防火牆放行（最常見卡點）

家用數據機與路由器預設啟用 **IPv6 防火牆**，會阻擋外部主動連入電腦的 TCP 連線。

- **安全做法**：於路由器的「IPv6 防火牆 / 通訊規則 / 入站規則」中，**僅放行目標連接埠的 TCP 入站流量**（例如方式一的 `58943`，或方式二反代的 HTTPS 連接埠），**切勿放行 `58900`，也不要整台關閉防火牆**。
- **避開 80 / 443**：家用寬頻業者常見封鎖入站 `80` 與 `443` 埠，建議使用高位連接埠（如預設的 **`58943`**）。

---

## 4. 方式一（推薦）：DDNS + 閘道原生 HTTPS（免反代）

無須部署任何反向代理。`mgy` 會在獨立連接埠（預設 `58943`）啟用原生 **TLS 1.2+**，同時保留原本 `58900` HTTP 連接埠供本機 CLI（`mgy pair` / `list` / `clear`）與 Wi-Fi 區網使用。

### 步驟 1：準備 DDNS（AAAA 紀錄）與 PEM 憑證

- 使用 `ddns-go`、Lucky、路由器內建 DDNS 或網域商 API，將你的網域（例如 `home.example.com`）的 **AAAA 紀錄** 動態指向電腦的公網 IPv6。
- 使用 `acme.sh`、`certbot`、`ddns-go` 或 Lucky 申請免費 Let's Encrypt / ZeroSSL 憑證，取得兩個 PEM 檔案：
  - 完整憑證鏈：`fullchain.pem`（**務必使用完整鏈，不可只用單張 `cert.pem`**）
  - 私鑰：`privkey.pem`

### 步驟 2：寫入 `~/.multigravity/.env`

開啟（或新建）設定檔 `~/.multigravity/.env`（Windows 位於 `%USERPROFILE%\.multigravity\.env`），加入：

```env
# 開啟 IPv4 / IPv6 雙堆疊監聽
MULTIGRAVITY_ENABLE_IPV6=1

# 啟用獨立原生 HTTPS 連接埠（支援 ACME 憑證自動熱重載，續期免重啟 mgy）
MGY_TLS_CERT=/path/to/fullchain.pem
MGY_TLS_KEY=/path/to/privkey.pem
MGY_TLS_PORT=58943

# 選填：填寫 DDNS 網域，方便啟動看板直接顯示完整網址
DDNS_HOST=home.example.com
```

也可直接以命令列參數暫時測試：

```bash
mgy -ipv6 -tls-cert /path/to/fullchain.pem -tls-key /path/to/privkey.pem -tls-port 58943 -ddns home.example.com
```

### 步驟 3：重啟閘道並確認啟動看板

重啟 `mgy` 後，終端機看板會顯示兩行確認提示：

```text
  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (:58900 | Tailscale/proxy/DDNS direct ready)
  ➜  Native HTTPS: https://home.example.com:58943 (TLS 1.2+, auto-reload cert, listening on :58943)
```

### 步驟 4：自測公網 IPv6 HTTPS 連通性

於路由器放行 TCP `58943` 入站後，改用手機 5G/4G 行動網路或其他具備 IPv6 的機器執行：

```bash
curl -6 -i https://home.example.com:58943/healthz
```

回傳 `HTTP/2 200`（或 `HTTP/1.1 200`）與 `{"status":"ok", ...}` 即代表公網 IPv6 HTTPS 直連已打通。

> **關於憑證自動續期**：`mgy` 每 30 秒自動檢查憑證檔修改時間與大小，當 `acme.sh` / `certbot` 續期覆寫憑證後會自動熱重載，**無須重啟閘道**；即便寫入瞬間檔案短暫不完整，也會安全保留舊憑證不中斷連線。

---

## 5. 方式二：DDNS + 反向代理（Caddy / Nginx / Lucky）

若你已使用 Caddy、Nginx 或 Lucky 負責網域反向代理與自動簽發憑證，直接將後端轉送至 `mgy` 的 `58900` 連接埠即可。

### 步驟 1：決定是否開啟雙堆疊監聽

- **反向代理與 `mgy` 位於同一台電腦**：直接轉送至 `http://127.0.0.1:58900` 即可，無須開啟 `MULTIGRAVITY_ENABLE_IPV6=1`。
- **反向代理位於路由器 / NAS 等另一台裝置，需透過 IPv6 存取電腦上的 `mgy`**：在電腦的 `~/.multigravity/.env` 開啟：
  ```env
  MULTIGRAVITY_ENABLE_IPV6=1
  ```
  後端再指向 `http://[電腦IPv6]:58900`（或同區網下的 `http://電腦區網IPv4:58900`）。

### 步驟 2：常見反向代理設定參考

> Multigravity 使用 **WebSocket** 推播即時串流與事件，反向代理必須正確轉發 `Upgrade` / `Connection` 標頭並調大讀取逾時。

#### Caddy（最省心，內建自動 HTTPS + WebSocket 原生透傳）

```caddyfile
home.example.com:58943 {
    reverse_proxy 127.0.0.1:58900
}
```

#### Nginx

```nginx
server {
    listen [::]:58943 ssl http2;
    listen 58943 ssl http2;
    server_name home.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:58900;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # WebSocket 與即時串流輸出必需
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}
```

#### Lucky（軟路由 / NAS 常用工具）

1. 在 Lucky「動態網域」設定公網 IPv6 DDNS（AAAA 紀錄）；
2. 在 Lucky「SSL/TLS 憑證」申請對應網域憑證；
3. 在 Lucky「Web 服務」新增規則：
   - 監聽類型勾選 `tcp6`（或 `tcp4` + `tcp6`），連接埠填高位埠（如 `58943`），啟用 **TLS**；
   - 新增子規則，前端網域填 `home.example.com`，後端位址填 `http://127.0.0.1:58900`（或跨裝置區網位址）；
   - Lucky 預設支援 WebSocket 透傳，儲存即生效。

---

## 6. 方式三：Tailscale / 區網私網 IPv6 直連

若已使用 Tailscale，想透過 Tailscale IPv6（`fd7a:115c:a1e0::/48`）或區網 ULA IPv6（`fc00::/7`）直連：

1. 在電腦 `~/.multigravity/.env` 開啟雙堆疊監聽（或僅綁定 Tailscale IPv6）：
   ```env
   MULTIGRAVITY_ENABLE_IPV6=1
   # 如希望閘道僅綁定於 Tailscale IPv6 介面，也可直接指定：
   # MULTIGRAVITY_HOST=fd7a:115c:a1e0::xxxx
   ```
2. 重啟 `mgy`；
3. 手機端於「自訂伺服器位址」填入 `http://[fd7a:115c:a1e0::xxxx]:58900`（亦可繼續使用 Tailscale IPv4 `http://100.x.x.x:58900` 或 MagicDNS `http://你的主機名稱.tailxxxx.ts.net:58900`）。

---

## 7. 手機端設定與自動路由優先順序

1. 若尚未配對，先用手機掃描 `mgy` 啟動時（或 `mgy pair`）產生的 QR Code 完成配對；
2. 開啟手機端 **設定 → 網路連線 → 自訂伺服器位址**；
3. 填入你的 HTTPS 直連位址並儲存，例如：
   ```text
   https://home.example.com:58943
   ```
4. 無須任何額外開關，手機端會自動依序智慧選路：

```text
① Wi-Fi 區網直連（同 Wi-Fi 下毫秒級延遲，優先命中）
   ↓ 離開家中 / 切換 5G 行動網路
② 自訂伺服器位址（你的 IPv6 HTTPS 直連，高頻寬低延遲）
   ↓ 遇到無 IPv6 的公司 Wi-Fi / 防火牆阻擋
③ 官方零知識 E2EE 中繼（自動無縫備援，絕不中斷）
```

---

## 8. 進階選項：關閉預設中繼 / 強制 E2EE / 背景自啟服務

### 8.1 僅走自建 IPv6 直連（關閉預設雲端中繼）

若不需要官方中繼備援，可在 `~/.multigravity/.env` 加入：

```env
CF_TUNNEL_ENABLED=0
```

> 建議：除非確認外出使用的所有網路皆穩定支援 IPv6，否則維持預設 `1` 不會降低 IPv6 直連優先順序，且能在純 IPv4 Wi-Fi 下自動備援。

### 8.2 在自有反向代理 / CDN 後強制疊加零知識 E2EE

若流量經過第三方反向代理或 CDN，希望中轉端完全無法看見明文內容，可開啟：

```env
MGY_FORCE_E2EE=1
```

開啟後，所有外部或反代流量都必須走端對端加密通道（iOS / Android 會自動辨識 `HTTP 426` 並無縫切換 E2EE，本機 CLI 與區網直連不受影響）。

### 8.3 搭配 `mgy service` 開機背景自啟

- 若參數已寫入 `~/.multigravity/.env`，執行一次重啟即可套用：
  ```bash
  mgy service restart
  ```
- 若希望將 `-ipv6` 直接寫入背景服務啟動參數，安裝服務時可附帶 `-ipv6`：
  ```bash
  mgy service install -ipv6
  ```

---

## 9. 參數與環境變數速查表

| 命令列參數 | 環境變數（前者優先） | 預設值 | 說明 |
| :--- | :--- | :--- | :--- |
| `-ipv6` | `MULTIGRAVITY_ENABLE_IPV6` / `MGY_ENABLE_IPV6` | `false` (`0`) | 開啟 IPv4/IPv6 雙堆疊監聽；預設僅監聽 IPv4 (`tcp4`) |
| `-host <位址>` | `MULTIGRAVITY_HOST` | `""` | 指定綁定位址；直接填 IPv6（如 `::`、`::1`、`[fd7a:...]`）會自動啟用 IPv6 監聽 |
| `-port <連接埠>` | `MULTIGRAVITY_PORT` | `58900` | 主 HTTP / WebSocket 監聽連接埠（供本機 CLI、區網與反代使用） |
| `-tls-cert <路徑>` | `MGY_TLS_CERT` / `MULTIGRAVITY_TLS_CERT` | `""` | 原生 HTTPS 完整憑證鏈路徑（PEM），須與 `-tls-key` 同時設定 |
| `-tls-key <路徑>` | `MGY_TLS_KEY` / `MULTIGRAVITY_TLS_KEY` | `""` | 原生 HTTPS 私鑰路徑（PEM），支援 ACME 續期自動熱重載 |
| `-tls-port <連接埠>` | `MGY_TLS_PORT` / `MULTIGRAVITY_TLS_PORT` | `58943` | 原生 HTTPS 獨立監聽連接埠（不可與 `-port` 相同） |
| `-ddns <網域>` | `DDNS_HOST` | `""` | 公網 DDNS 網域，用於看板顯示與配對端點 |
| — | `CF_TUNNEL_ENABLED` | `1` | 設為 `0` 可關閉預設雲端中繼，僅保留本機／區網／自建直連 |
| — | `MGY_FORCE_E2EE` | `0` | 設為 `1` 強制所有外部／反代流量走零知識 E2EE |

---

## 10. 常見問題排查（FAQ）

1. **電腦本機測試正常，但手機切 5G 連線逾時？**
   - 九成原因是**數據機或路由器的 IPv6 防火牆**阻擋入站連線，請逐一確認：
     - 若數據機為路由模式（非橋接），數據機本身也有一層 IPv6 防火牆需要放行；
     - 路由器 IPv6 防火牆是否已放行目標 TCP 連接埠（如 `58943`）；
     - DDNS 的 `AAAA` 紀錄是否指向電腦**目前實際生效**的公網 IPv6（而非已過期的暫時隱私位址或路由器自身的 IPv6）。
2. **手機提示「SSL 交握失敗」或憑證不受信任？**
   - 確認 `MGY_TLS_CERT` 指向**完整憑證鏈 `fullchain.pem`**（缺少中繼憑證會導致手機 TLS 驗證失敗）；
   - 確認網域名稱符合憑證 SAN / CN，且協定前綴為 `https://`、連接埠為 TLS 埠（`58943` 或反代埠），而非 HTTP 埠 `58900`。
3. **手機提示「公網位址不支援明文 HTTP」？**
   - 手機端基於安全策略（iOS ATS / Android 安全攔截器）禁止公網明文 HTTP，請依方式一或方式二設定 HTTPS 並以 `https://` 連線。
4. **為什麼 `-tls-port` 不能與 `-port` 相同（例如都設為 `58900`）？**
   - 保持獨立 HTTPS 連接埠可讓本機 `mgy pair` / `list` / `clear`、`mgy service status` 健康檢查及區網 HTTP 零干擾運作，同時在路由器防火牆中僅開放 HTTPS 連接埠即可。
5. **開啟 `-ipv6` 後，原本的 IPv4 區網與 `127.0.0.1` 還能連嗎？**
   - 可以。未指定單一 IPv6 位址（`-host ""` 或 `-host ::`）時，Go 閘道會綁定標準 **IPv4/IPv6 雙堆疊 Socket**，`127.0.0.1`、`192.168.x.x` 與 IPv6 可同時運作。
6. **在沒有 IPv6 的公司 Wi-Fi 下會斷線嗎？**
   - 只要未設定 `CF_TUNNEL_ENABLED=0`，手機偵測到 IPv6 自訂位址不可達時會自動無縫切換至官方 E2EE 中繼，切回 5G 或有 IPv6 網路後再自動切回直連。
