# Multigravity (`mgy`) 自建中繼節點（BYO-Relay）設定指南

> 🌐 [简体中文](self_hosted_relay_guide.md) | **繁體中文** | [English](self_hosted_relay_guide_en.md) | [日本語](self_hosted_relay_guide_ja.md) | [Türkçe](self_hosted_relay_guide_tr.md)

如果你想讓 Multigravity 的公網中繼流量**完全走自己的伺服器（VPS／雲端主機）**，可透過本指南啟用內建的 **BYO-Relay（Bring Your Own Relay）自託管中繼模式**。

- **無須修改程式碼、無須重新打包手機 App**：直接使用官方 App Store / TestFlight / GitHub Release 安裝包即可；
- **無須部署 Cloudflare Worker 調度器**：中繼程式 `mgy-relay` 內建離線 Token 簽發指令；
- **徹底脫離官方中繼**：設定後電腦端 `mgy` 不再連線官方調度器，也不下載 `cloudflared`，手機端斷線時亦不會回撥官方節點池；
- **強制零知識端對端加密（`mgy-e2ee-v1`）**：即使經過公網中繼，你的 VPS 也僅轉發 AES-256-GCM 密文，任何明文請求皆會被電腦端閘道直接拒絕（`HTTP 426`）。

> **版本要求**：電腦端閘道 `mgy >= v1.2.8`、手機端 iOS / Android App `>= v1.2.8`（建議使用最新正式版 **`v1.4.0`**）。

> 獨立安裝時，以 `mgy update` 取得更新的正式版，以 `mgy update --beta` 取得測試版。較新的 Beta 不會自動降版，建議等待更新的正式版。手動降版前請先備份並檢查設定相容性。Homebrew 使用者請執行 `brew upgrade mgy`。

---

## 目錄

1. [整體架構與準備工作](#1-整體架構與準備工作)
2. [第一部分：設定自己的中繼伺服器（VPS）](#2-第一部分設定自己的中繼伺服器vps)
3. [第二部分：設定電腦端閘道（`mgy`）](#3-第二部分設定電腦端閘道mgy)
4. [第三部分：設定手機端與 Web 端](#4-第三部分設定手機端與-web-端)
5. [第四部分：多台電腦、APNs 推播與隱私進階](#5-第四部分多台電腦apns-推播與隱私進階)
6. [參數與環境變數速查表](#6-參數與環境變數速查表)
7. [常見問題排查（FAQ）](#7-常見問題排查faq)

---

## 1. 整體架構與準備工作

### 1.1 連線原理

```text
你的手機 (iOS / Android / Web)
   │  HTTPS / WSS（應用層 AES-256-GCM 端對端密文）
   ▼  存取隧道網域：https://dev.example.com
你的中繼伺服器 (mgy-relay)
   ▲  控制網域反向長連線：wss://ctl.example.com/_mgy_tunnel（HMAC Token 鑑權 + yamux 多工）
   │
你的電腦 (mgy 閘道) ──▶ 本機 Antigravity IDE / CLI
```

### 1.2 準備清單

1. **一台具備公網 IP 的 Linux 伺服器（VPS）**：最低 1 核 512MB 記憶體即可（`mgy-relay` 閒置記憶體僅約 10 MB）。
2. **一個自有網域，並設定兩筆 DNS 解析紀錄**（以下以 `example.com` 示範，請替換為你的實際網域）：

| 網域角色 | 範例網域 | DNS 紀錄 | 用途 |
| :--- | :--- | :--- | :--- |
| **控制網域** | `ctl.example.com` | `A` 紀錄 → 你的 VPS IP | 供電腦端 `mgy` 建立反向隧道與健康檢查 `/healthz` |
| **隧道網域** | `dev.example.com` | `A` 紀錄 → 你的 VPS IP | 供手機端連線與掃碼配對；若有多台電腦可直接設泛解析 `*.mgy.example.com` |

> ⚠️ **必須準備兩個不同網域**：`mgy-relay` 會自動將控制網域（`MGY_RELAY_CONTROL_HOSTS`）列為保留主機，**禁止控制網域與隧道公網網域同名**。

3. **伺服器防火牆放行**：放行 TCP **`443`**（HTTPS/WSS 業務流量）；若使用 Caddy 自動申請憑證，同時放行 TCP **`80`**。

---

## 2. 第一部分：設定自己的中繼伺服器（VPS）

### 2.0 使用官方預先建置 Docker 映像快速部署（推薦）

每次發版皆會自動建置並推送多架構（`linux/amd64`、`linux/arm64`）官方映像至 GitHub Container Registry，免除手動建置 Go 環境編譯，後續升級也只需一行指令：

- **映像位址**：`ghcr.io/ghsaimo/mgy-relay`（正式版標籤 `:latest`、`:vX.Y.Z`、`:X.Y`；測試版標籤 `:beta`）
- **容器預設配置**：極簡無 Root `scratch` 映像（UID `65532`），內建 `HEALTHCHECK`（`mgy-relay healthcheck`），預設純 HTTP 監聽 `:8443`（開箱銜接 Caddy / Nginx / Traefik 反向代理）。

1. 產生一組 256-bit 隨機簽章密鑰：
   ```bash
   openssl rand -hex 32
   ```

2. 建立 `docker-compose.yml`：
   ```yaml
   services:
     mgy-relay:
       image: ghcr.io/ghsaimo/mgy-relay:latest
       container_name: mgy-relay
       restart: unless-stopped
       ports:
         # 由主機 Caddy / Nginx / Traefik 終止 HTTPS 時，僅綁定本機迴路即可
         - "127.0.0.1:8443:8443"
       environment:
         # 替換為上面產生的 64 位隨機十六進位密鑰
         MGY_RELAY_SIGNING_SECRET: "替換成你的64位隨機密鑰"
         # 控制網域（必須與隧道網域不同）
         MGY_RELAY_CONTROL_HOSTS: "ctl.example.com"
         # 允許接入的隧道網域後綴（務必覆蓋預設值 .jiuge.space；留空則允許任意非保留網域）
         MGY_RELAY_ALLOWED_SUFFIXES: ".example.com"
         # 選填：若不經反代而由容器直接終止 TLS，可掛載憑證並啟用下方設定（並將 ports 改為 "443:8443"）：
         # MGY_RELAY_TLS_CERT: "/certs/fullchain.pem"
         # MGY_RELAY_TLS_KEY: "/certs/privkey.pem"
   ```

3. 啟動服務並直接透過容器簽發離線閘道 Token（免 Worker）：
   ```bash
   docker compose up -d

   docker compose run --rm mgy-relay token \
     --domain dev.example.com \
     --endpoint wss://ctl.example.com/_mgy_tunnel
   ```

4. 參考下方 [第 2.3 節](#23-設定-https二選一) 設定 Caddy / Nginx 反向代理指向 `127.0.0.1:8443`，以 `curl -s https://ctl.example.com/healthz` 確認就緒後，即可直接跳至 [第二部分](#3-第二部分設定電腦端閘道mgy)。
   - **後續一鍵升級**：`docker compose pull && docker compose up -d`

> 若偏好不使用 Docker、直接在主機以 `systemd` 執行單一執行檔，請依下方 **2.1 – 2.6 節**操作。

---

### 2.1 編譯 `mgy-relay` 單一執行檔（非 Docker 裸機部署）

若不使用 Docker，亦可從原始碼編譯中繼伺服端 `mgy-relay`（Go 靜態編譯約 7 MB，零外部依賴）。你可在**本機交叉編譯後上傳至 VPS**，或直接在 VPS 上編譯：

```bash
git clone https://github.com/GHSaiMo/antigravity-mobile.git
cd antigravity-mobile

# Linux x86_64 伺服器：
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o mgy-relay ./cmd/relay

# 若為 ARM64 伺服器（Oracle ARM / Raspberry Pi / AWS Graviton），改用：
# CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o mgy-relay ./cmd/relay
```

將編譯完成的 `mgy-relay` 放置於 VPS 的 `/opt/mgy-relay/mgy-relay` 並賦予執行權限：

```bash
sudo mkdir -p /opt/mgy-relay /etc/mgy-relay
sudo mv mgy-relay /opt/mgy-relay/mgy-relay
sudo chmod +x /opt/mgy-relay/mgy-relay
```

---

### 2.2 產生簽章密鑰並建立設定檔

在 VPS 上產生一組 256-bit 隨機密鑰（供中繼伺服端與離線 Token 雙向驗證，請妥善保管）：

```bash
openssl rand -hex 32
```

建立設定檔 `/etc/mgy-relay/relay.env`（僅 root 可讀）：

```bash
sudo tee /etc/mgy-relay/relay.env > /dev/null <<'EOF'
# 替換為上面產生的 64 位隨機十六進位密鑰
MGY_RELAY_SIGNING_SECRET=替換成你的64位隨機密鑰

# 控制網域（必須與隧道網域不同）
MGY_RELAY_CONTROL_HOSTS=ctl.example.com

# 允許接入的隧道網域後綴（務必覆蓋預設值 .jiuge.space；留空則允許任意非保留網域）
MGY_RELAY_ALLOWED_SUFFIXES=.example.com

# 預設監聽設定（依 2.3 節所選方案調整）
MGY_RELAY_LISTEN=127.0.0.1:8443
MGY_RELAY_TLS_CERT=
MGY_RELAY_TLS_KEY=
EOF

sudo chmod 600 /etc/mgy-relay/relay.env
```

> ⚠️ **常見坑點**：`mgy-relay` 預設 `MGY_RELAY_ALLOWED_SUFFIXES` 為 `.jiuge.space`，預設 `MGY_RELAY_CONTROL_HOSTS` 為 `relay.jiuge.space`。自建時**務必改寫為自己的網域**，否則電腦連線會回報 `403 domain_not_allowed`。

---

### 2.3 設定 HTTPS（二選一）

#### 方案 A（推薦，最省心）：置於 Caddy / Nginx 反向代理之後

維持 `/etc/mgy-relay/relay.env` 的本機純 HTTP 監聽設定不變：

```env
MGY_RELAY_LISTEN=127.0.0.1:8443
MGY_RELAY_TLS_CERT=
MGY_RELAY_TLS_KEY=
```

- **使用 Caddy（強烈推薦，自動簽發與續期 HTTPS 憑證）**：

  於 `/etc/caddy/Caddyfile` 加入：
  ```caddyfile
  ctl.example.com, dev.example.com {
      reverse_proxy 127.0.0.1:8443
  }
  ```
  重載生效：`sudo systemctl reload caddy`

- **使用 Nginx（已有 Nginx 環境）**：

  > 務必保留原始 `Host` 標頭（`mgy-relay` 依 `Host` 路由流量）、開啟 WebSocket Upgrade、關閉回應緩衝並調大逾時時間。

  ```nginx
  map $http_upgrade $connection_upgrade {
      default upgrade;
      ''      close;
  }

  server {
      listen 443 ssl http2;
      server_name ctl.example.com dev.example.com;

      ssl_certificate     /path/to/fullchain.pem;
      ssl_certificate_key /path/to/privkey.pem;
      ssl_protocols       TLSv1.2 TLSv1.3;

      client_max_body_size 64m;

      location / {
          proxy_pass http://127.0.0.1:8443;
          proxy_http_version 1.1;

          proxy_set_header Host $host;
          proxy_set_header X-Real-IP $remote_addr;
          proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
          proxy_set_header X-Forwarded-Proto $scheme;

          # 反向隧道 WSS 與串流對話必需
          proxy_set_header Upgrade $http_upgrade;
          proxy_set_header Connection $connection_upgrade;
          proxy_buffering off;
          proxy_read_timeout 3600s;
          proxy_send_timeout 3600s;
      }
  }
  ```
  檢查並重載：`sudo nginx -t && sudo systemctl reload nginx`

---

#### 方案 B（極致精簡，免裝反代）：`mgy-relay` 直接監聽 443

若 VPS 上沒有其他 Web 服務佔用 443 埠，且已以 `acme.sh` 或 `certbot` 簽好同時涵蓋 `ctl.example.com` 與 `dev.example.com`（或萬用字元 `*.example.com`）的憑證，只需修改 `/etc/mgy-relay/relay.env`：

```env
MGY_RELAY_LISTEN=:443
MGY_RELAY_TLS_CERT=/etc/mgy-relay/fullchain.pem
MGY_RELAY_TLS_KEY=/etc/mgy-relay/privkey.pem
```

> 提示：使用 `acme.sh` 續期時可加上 `--reloadcmd "systemctl restart mgy-relay"` 自動套用新憑證。

---

### 2.4 設定 `systemd` 背景常駐並啟動

建立服務檔 `/etc/systemd/system/mgy-relay.service`：

```bash
sudo tee /etc/systemd/system/mgy-relay.service > /dev/null <<'EOF'
[Unit]
Description=Multigravity Zero-Knowledge E2EE Reverse Relay
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/mgy-relay/relay.env
ExecStart=/opt/mgy-relay/mgy-relay
Restart=always
RestartSec=2
LimitNOFILE=65536
Environment=GOMEMLIMIT=450MiB

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now mgy-relay
sudo systemctl status mgy-relay --no-pager
```

### 2.5 驗證中繼伺服端已就緒

在任意機器請求控制網域的 `/healthz`：

```bash
curl -s https://ctl.example.com/healthz
```

看到如下 JSON 即代表伺服端與 HTTPS 均設定完成：

```json
{"active_conns":0,"active_streams":0,"active_tunnels":0,"service":"mgy-relay","status":"ok","total_streams":0,"uptime_sec":12,"version":"1.2.0"}
```

---

### 2.6 離線簽發接入 Token（免 Worker）

於 VPS 上執行內建的 `token` 子指令，為你的電腦簽發一張永久有效的離線簽章權杖：

```bash
sudo bash -c '
  set -a
  source /etc/mgy-relay/relay.env
  set +a
  /opt/mgy-relay/mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com/_mgy_tunnel
'
```

終端機將輸出簽章 Token 與可直接貼上的 3 行電腦端環境變數：

```env
# Add to your gateway ~/.multigravity/.env (BYO-Relay self-hosted mode):
MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
MGY_CUSTOM_RELAY_TOKEN=mgyr1.eyJ2IjoxLCJzaWQiOi....xxxxxxxx
MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
```

---

## 3. 第二部分：設定電腦端閘道（`mgy`）

### 3.1 確認閘道版本 `>= v1.2.8`（建議 `v1.4.0`）

```bash
mgy version
```

若版本過舊，先一鍵升級：

```bash
mgy update
```

### 3.2 寫入自建中繼設定

開啟（或新建）電腦端設定檔：
- **macOS / Linux**：`~/.multigravity/.env`
- **Windows**：`%USERPROFILE%\.multigravity\.env`

貼上第 2.6 節產生的 3 行並儲存：

```env
# 自建零知識 E2EE 中繼（BYO-Relay）
MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
MGY_CUSTOM_RELAY_TOKEN=mgyr1.eyJ2IjoxLCJzaWQiOi....xxxxxxxx
MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
```

> 說明：
> - 只要同時設定 `MGY_CUSTOM_RELAY_ENDPOINT` 與 `MGY_CUSTOM_RELAY_TOKEN`，`mgy` 便會**自動進入 BYO-Relay 模式**，不再連線官方 `dispatcher.multigravity.app`，也不下載 `cloudflared`（無須額外設定 `CF_TUNNEL_ENABLED=0`）。
> - `MGY_CUSTOM_RELAY_PUBLIC_URL` 可省略，閘道會自動從 Token 內解析出 `https://dev.example.com`。

### 3.3 重啟閘道並確認日誌

- **前景終端機**：按 `Ctrl + C` 停止後重新執行 `mgy`；
- **背景服務（`mgy service`）**：
  ```bash
  mgy service restart
  mgy service logs -f
  ```

看到啟動看板顯示以下提示即表示連線成功：

```text
  ➜  Cloud Tunnel: Self-hosted E2EE relay active (https://dev.example.com | BYO-Relay)
```

### 3.4 端對端自測（強烈推薦）

```bash
# 1. 確認 active_tunnels 變為 1 且 active_conns >= 1
curl -s https://ctl.example.com/healthz

# 2. 以明文直接存取隧道業務介面，預期必須回傳 HTTP 426（證明隧道已通且強制 E2EE 生效）
curl -i https://dev.example.com/api/v1/version
```

第 2 條指令回傳 **`HTTP/2 426`** 與 `{"error":"e2ee_required", ...}` 即代表全鏈路暢通且明文防降級保護已啟動！

---

## 4. 第三部分：設定手機端與 Web 端

手機端**無須重新編譯或修改程式碼**，直接使用官方 App Store / TestFlight / GitHub Release 版本（`>= v1.2.8`）即可。

### 4.1 情境 A：全新安裝／尚未配對過的手機

1. 電腦端執行 `mgy pair`（或直接使用啟動時列印的 QR Code），其中已自動嵌入 `https://dev.example.com`、區網位址與 E2EE 公鑰；
2. 開啟手機端 Multigravity App 掃描 QR Code；
3. 1～2 秒完成配對，**無須手動輸入任何中繼網址**。

### 4.2 情境 B：已配對官方中繼的手機遷移至自建中繼

任選以下兩種方式之一：

- **方式一（推薦，保留其他主機紀錄）**：
  1. 電腦端執行 `mgy pair`；
  2. 手機首頁點擊頂部主機名稱展開切換面板 → 點擊 **「+ 新增主機」**；
  3. 掃描新 QR Code，同一台電腦會自動原地更新為自建中繼位址與 E2EE 網域。
- **方式二（徹底重置）**：
  1. 手機進入 **設定 → 裝置配對 → 解除裝置配對**；
  2. 電腦端執行 `mgy pair` 後重新掃碼。

### 4.3 驗證手機確實走你的自建伺服器

1. **關閉手機 Wi-Fi，改用 5G / 4G 行動網路**；
2. 在 App 內開啟任意對話或傳送訊息；
3. 查詢 VPS 狀態 `curl -s https://ctl.example.com/healthz`，確認 `total_streams` 隨手機操作即時遞增。

### 4.4 手機端自動路由優先順序

```text
① 區網直連（同一 Wi-Fi 下毫秒級直連，不消耗 VPS 流量）
   ↓ 離開家中 / 切換至 5G 行動網路
② 你的自建 E2EE 中繼（https://dev.example.com，全程 AES-256-GCM 端對端加密）
```

> 手機端已對自訂網域做隔離：使用自有網域時，即使 VPS 暫時離線，手機也**絕不會向官方 `dispatcher.multigravity.app` 查詢節點池**。

### 4.5 Web / PWA 端

若未關閉中繼 Web 頁面，直接在瀏覽器開啟 `https://dev.example.com` 並輸入 `mgy pair` 產生的 6 位配對碼即可（同樣全程透過瀏覽器 Web Crypto API 端對端加密）。

---

## 5. 第四部分：多台電腦、APNs 推播與隱私進階

### 5.1 一台 VPS 同時服務多台電腦

1. 於網域 DNS 新增泛解析 `*.mgy.example.com` → VPS IP，並配置萬用字元憑證；
2. `/etc/mgy-relay/relay.env` 設定 `MGY_RELAY_ALLOWED_SUFFIXES=.mgy.example.com`；
3. 為每台電腦以不同 `--domain` 分別簽發獨立 Token：
   ```bash
   /opt/mgy-relay/mgy-relay token --domain mac.mgy.example.com --endpoint wss://ctl.example.com/_mgy_tunnel
   /opt/mgy-relay/mgy-relay token --domain win.mgy.example.com --endpoint wss://ctl.example.com/_mgy_tunnel
   ```
4. 分別寫入各台電腦的 `~/.multigravity/.env`，重啟後用手機 **「+ 新增主機」** 逐一掃碼即可。

### 5.2 APNs / FCM · 隱私權

自架中繼只決定對話的中繼路徑。系統通知、模型服務、選用整合與更新檢查各有獨立的網路路徑。

開啟系統通知後，推播中繼會短暫處理通知內容，再由 Apple 或 Google 傳送。嚴格遮蔽預設關閉，可設定 `MGY_PUSH_REDACT=1` 或停用推播。外部 AI 和 Webhook 會依設定接收相應內容。 [隱私權](../PRIVACY.md) · [APNs](../scripts/cloudflare-apns-worker/README.md)

| 策略 | 設定項 | 效果 |
| :--- | :--- | :--- |
| **保留推播（預設）** | 無須設定 | 支援鎖定螢幕審批與動態島即時更新；推播中繼無資料庫、不落盤 |
| **保留推播 + 強脫敏（推薦）** | `MGY_PUSH_REDACT=1` | 擦除對話標題、指令原文、路徑與主機名，僅送出通知類別與純數字進度（如 `3/5`） |
| APNs | `APNS_ENABLED=0` | 關閉 APNs 路徑。其他服務仍可能發出網路請求。 |

### 5.3 其他可選安全加固（電腦端 `.env`）

```env
# 純原生 App 隱私模式：於中繼網域關閉 Web/PWA 入口，並隱藏 /healthz 的公鑰與主機資訊
MGY_RELAY_DISABLE_WEB=1

# 嚴格防重放模式：確認所有已配對手機皆為 v1.2.8+ 後可開啟
MGY_E2EE_STRICT_REPLAY=1
```

### 5.4 進階：多台自建 VPS 組成測速容災池

若你擁有多台不同地區的 VPS，可將倉庫內 [scripts/cloudflare-worker/worker.js](../scripts/cloudflare-worker/worker.js) 部署至個人免費 Cloudflare 帳號（設定 `RELAY_POLICY=prefer` 與 `RELAY_POOL`），於電腦端 `.env` 移除 `MGY_CUSTOM_RELAY_*` 並改配：

```env
CF_WORKER_URL=https://你的自訂worker網域
```

---

## 6. 參數與環境變數速查表

### 6.1 伺服端 `mgy-relay`（VPS）

| 環境變數 | 命令列參數 | 預設值 | 說明 |
| :--- | :--- | :--- | :--- |
| `MGY_RELAY_SIGNING_SECRET` | — | *(必填)* | HMAC-SHA256 簽章密鑰，須與 `mgy-relay token` 一致 |
| `MGY_RELAY_LISTEN` | `-listen` | `:443` | 監聽位址；置於 Caddy/Nginx 後請填 `127.0.0.1:8443` |
| `MGY_RELAY_TLS_CERT` | `-tls-cert` | `/etc/mgy-relay/origin.crt` | TLS 完整憑證鏈路徑；**留空即啟用純 HTTP 模式**（供反代使用） |
| `MGY_RELAY_TLS_KEY` | `-tls-key` | `/etc/mgy-relay/origin.key` | TLS 私鑰路徑 |
| `MGY_RELAY_CONTROL_HOSTS` | `-control-hosts` | `relay.jiuge.space` | 控制網域清單（逗號分隔）；**自建必改** |
| `MGY_RELAY_ALLOWED_SUFFIXES` | `-allowed-suffixes` | `.jiuge.space` | 允許註冊的隧道網域後綴（逗號分隔）；**自建必改**，顯式留空則允許任意非保留網域 |
| `MGY_RELAY_RESERVED_HOSTS` | `-reserved-hosts` | `""` | 額外禁止作為隧道網域的主機名（逗號分隔） |
| `MGY_RELAY_MAX_TUNNELS` | `-max-tunnels` | `10000` | 最大並發閘道隧道數 |
| `MGY_RELAY_MAX_STREAMS_PER_TUNNEL` | `-max-streams` | `64` | 單條隧道最大並發 HTTP/WS 串流數 |

### 6.2 電腦端 `mgy` 閘道（`~/.multigravity/.env`）

| 環境變數 | 必填 | 範例 | 說明 |
| :--- | :---: | :--- | :--- |
| `MGY_CUSTOM_RELAY_ENDPOINT` | 是 | `wss://ctl.example.com/_mgy_tunnel` | 控制網域反連位址（填 `https://ctl.example.com` 亦會自動補齊） |
| `MGY_CUSTOM_RELAY_TOKEN` | 是 | `mgyr1.xxxx.yyyy` | 由 `mgy-relay token` 簽發的離線權杖 |
| `MGY_CUSTOM_RELAY_PUBLIC_URL` | 否 | `https://dev.example.com` | 手機／Web 存取的公網網址（留空時由 Token 自動推導） |
| `MGY_PUSH_REDACT` | 否 | `1` | 推播強脫敏（選填） |
| `APNS_ENABLED` | 否 | `0` | 關閉官方 APNs 推播轉發（選填） |
| `MGY_RELAY_DISABLE_WEB` | 否 | `1` | 於中繼關閉 Web/PWA 入口，僅允許原生 App（選填） |

---

## 7. 常見問題排查（FAQ）

1. **電腦端日誌報 `403 domain_not_allowed`？**
   - 檢查 VPS 上 `/etc/mgy-relay/relay.env` 的 `MGY_RELAY_ALLOWED_SUFFIXES` 是否仍為預設的 `.jiuge.space`，或未涵蓋你的隧道網域後綴；
   - 確認未將**控制網域**與**隧道網域**設為同一個網域。
2. **電腦端日誌報 `401 invalid_token`？**
   - 簽發 Token 的 `MGY_RELAY_SIGNING_SECRET` 與執行中 `mgy-relay` 不一致，或貼入 `.env` 時夾帶多餘空白／換行，確認一致後重新簽發並重啟。
3. **存取 `https://dev.example.com` 回傳 `503 {"error":"gateway_offline"}`？**
   - DNS、HTTPS 與反代均已暢通，但電腦端 `mgy` 尚未連上 VPS（或電腦休眠／離線）。請檢查 `mgy service logs -f`、VPS 的 `sudo journalctl -u mgy-relay -n 50 --no-pager` 及 `https://ctl.example.com/healthz` 的 `active_tunnels`。
4. **經 Nginx 反代後每 60 秒斷線或串流卡頓？**
   - 確認 `location /` 已配置 `proxy_http_version 1.1;`、`Upgrade`/`Connection` 標頭、`proxy_read_timeout 3600s;`、`proxy_buffering off;` 及 `proxy_set_header Host $host;`。
5. **直接用 `curl` 存取 `https://dev.example.com/api/v1/version` 回傳 `HTTP 426 e2ee_required` 是錯誤嗎？**
   - **不是錯誤，而是正常的安全防護！** 代表中繼已連通本機閘道並成功阻擋明文降級，手機 App 掃碼後會自動走 E2EE 通道。
6. **之後想切回官方免費中繼池怎麼操作？**
   - 刪除或註解 `~/.multigravity/.env` 中的 `MGY_CUSTOM_RELAY_*` 三行設定，重啟 `mgy`，再用手機掃一次 `mgy pair` QR Code 即可無損切回。
