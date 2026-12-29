# Multigravity Hub (`mgy hub`) 多機聚合接入指南

> 🌐 [简体中文](hub_guide.md) | **繁體中文** | [English](hub_guide_en.md) | [日本語](hub_guide_ja.md) | [Türkçe](hub_guide_tr.md)

**Multigravity Hub（`mgy hub`）** 可將同一區域網路內的多台電腦（例如主力 MacBook、Mac Mini、Windows 桌機、Linux 開發機）聚合為**單一統一閘道入口**——手機只需掃碼配對 Hub 一台，即可同畫面管理所有機器上的 Antigravity 對話、專案、審批與動態島進度，並共用 Hub 的單一永久專屬子網域（`https://<8位ID>.multigravity.app`）、E2EE 公網中繼與推播通道。

同時，被接入的普通 `mgy` 主機**仍完整保留獨立服務能力**：可照常單獨配對其他手機直連，互不干擾。

> **版本建議**：建議所有主機均升級至最新正式版 **`v1.4.0`**（執行 `mgy update`）。

> 獨立安裝時，以 `mgy update` 取得更新的正式版，以 `mgy update --beta` 取得測試版。較新的 Beta 不會自動降版，建議等待更新的正式版。手動降版前請先備份並檢查設定相容性。Homebrew 使用者請執行 `brew upgrade mgy`。

---

## 目錄

1. [架構與模式選擇：`mgy hub` vs 手機端多主機切換](#1-架構與模式選擇mgy-hub-vs-手機端多主機切換)
2. [推薦接入方式：普通 `mgy` + 6 位確認碼熱接入](#2-推薦接入方式普通-mgy--6-位確認碼熱接入)
3. [進階接入方式：`mgy node` 純子節點與共用密鑰自動探索](#3-進階接入方式mgy-node-純子節點與共用密鑰自動探索)
4. [日常管理指令速查](#4-日常管理指令速查)
5. [環境變數與資料檔案](#5-環境變數與資料檔案)
6. [安全模型與網路邊界](#6-安全模型與網路邊界)
7. [常見問題排查（FAQ）](#7-常見問題排查faq)

---

## 1. 架構與模式選擇：`mgy hub` vs 手機端多主機切換

```text
                       ┌──[LAN 認證權杖]──▶ 主機 A (普通 mgy，仍可單獨連手機)
手機 (iOS/Android/PWA) ─┼─[統一 E2EE 隧道]──▶ mgy hub (主力機或 NAS -headless)
                       └──[LAN 認證權杖]──▶ 主機 B (普通 mgy 或 mgy node)
```

Multigravity 提供兩種多機方案，可依場景選用或**疊加組合**：

| 比較維度 | `mgy hub`（伺服端區網聚合） | 手機端多閘道切換（App 端左右滑／頂部切換） |
| :--- | :--- | :--- |
| **網路拓撲** | 同一區域網路內的多台機器 | 跨網路、完全獨立的機器（家裡 / 公司 / 雲端伺服器） |
| **手機配對次數** | **僅配對 Hub 一台**（單一 QR Code 與推播通道） | 每台電腦各配對一次，資料與 E2EE 金鑰完全隔離 |
| **對話顯示方式** | **同畫面聚合**，自動標註 `[主機名]` 前綴，可用 `filter` 切換視角 | 每次顯示目前啟用的一台主機，左右輕掃標題瞬間切換 |
| **組合用法** | 家中區網用 `mgy hub` 聚合多台電腦；手機端再單獨綁定公司電腦，實現「家用叢集 ↔ 公司主機」一鍵切換 |

---

## 2. 推薦接入方式：普通 `mgy` + 6 位確認碼熱接入

這是**設定成本最低、且保留單機直連能力**的標準方式：所有電腦照常執行 `mgy`，無須背特殊子節點指令，也不用查詢區網 IP。

### 第一步：各台電腦正常啟動普通 `mgy`

在欲納入聚合的電腦（如 `MacMini`、`WinPC`）直接執行：

```bash
mgy
```

> 普通 `mgy` 預設啟用**被動區網探索**（僅回應區網 Hub 探針，不主動廣播，也不會在未經確認的情況下開放任何權限）。

### 第二步：於主控機或 NAS 啟動 `mgy hub`

- **主工作機兼任 Hub**（同時代理本機 Antigravity 與區網其他電腦）：
  ```bash
  mgy hub -name HomeHub
  ```
- **NAS / 常駐主機無頭 Hub**（本機不安裝 Antigravity，專責聚合、E2EE 中繼與推播出口）：
  ```bash
  mgy hub -headless -name HomeHub
  ```

`mgy hub` 啟動後會自動掃描區網（約 1.2 秒），並於看板列出探索到的普通 `mgy` 裝置：

```text
  ➜  Hub 模式:   無頭聚合 (Headless) (已存節點: 0 | 加入碼: 9K4M2P)
  ➜  區網探索:   掃到 2 台待配對 mgy 裝置（需 6 位確認碼）:
       • MacMini (http://192.168.50.99:58900)  [mgy hub pair MacMini]
       • WinPC   (http://192.168.50.18:58900)  [mgy hub pair WinPC]
```

若其他電腦稍後才啟動 `mgy`，隨時在 Hub 端重新掃描即可：

```bash
mgy hub scan
```

### 第三步：發起 6 位確認碼配對（僅首次）

#### 情境 A：目標機前景終端機可見（預設互動模式，類似 AirPlay 彈碼）

在 Hub 端依名稱或區網 IP 發起配對：

```bash
mgy hub pair MacMini
# 或直接指定 IP / URL（跨網段或未觸發廣播時）：
mgy hub pair 192.168.50.99
mgy hub pair http://192.168.50.99:58910 -name 客廳MacMini
```

1. `MacMini` 的 `mgy` 終端機會立即印出 **6 位一次性確認碼**（如 `A7K 9P2`，有效 2 分鐘，限試 3 次）；
2. 在 Hub 端提示輸入確認碼（支援空白與大小寫，如 `a7k9p2`）；
3. 驗證通過後，**目標機免重啟**立即熱生效：雙方持久化憑證並熱掛載推播／動態島轉送，之後重啟均自動重連。

#### 情境 B：目標機跑在背景 / `tmux` / 系統服務中

1. 在目標機執行：
   ```bash
   mgy pair -hub
   ```
   輸出 6 位確認碼與可直接複製的配對指令（支援 `-copy` 寫入剪貼簿、`-uri` 僅輸出裸碼）。
2. 在 Hub 端一步完成非互動配對：
   ```bash
   mgy hub pair http://192.168.50.99:58900 -code A7K9P2
   ```

### 第四步：手機掃碼連線 Hub

以手機 App 掃描 **Hub 終端機**上的配對 QR Code（或執行 `mgy pair`）即可。所有對話與專案將自動標註 `[MacMini]`、`[WinPC]` 前綴。

> **獨立直連相容**：已接入 Hub 的普通 `mgy` 仍可隨時單獨與另一支手機配對，與 Hub 並發執行、互不影響。

---

## 3. 進階接入方式：`mgy node` 純子節點與共用密鑰自動探索

若部分機器僅作為內網運算節點、**無須開啟獨立公網隧道或 QR Code**，可使用 `mgy node` 模式：

### 方式 A：使用 Hub 的 6 位加入碼

```bash
mgy node -hub http://192.168.50.10:58900 -code <6位加入碼> -name MacMini
```

### 方式 B：共用叢集密鑰（區網免 IP 自動探索加入）

適合多台常駐內網主機自動化部署（搭配 `systemd` / `launchd` / `tmux`）：

1. 在 Hub 端檢視叢集密鑰：
   ```bash
   mgy hub secret
   ```
2. 在子節點以相同密鑰啟動（同網段可省略 `-hub`，透過 UDP `58901` 交換不可逆指紋自動互認，明文密鑰不經網路傳輸）：
   ```bash
   mgy node -secret <HUB_CLUSTER_SECRET> -name MacMini
   # 或以環境變數注入：
   MGY_HUB_SECRET=<HUB_CLUSTER_SECRET> mgy node -name MacMini
   ```

### 方式 C：靜態節點清單（無廣播環境）

```bash
mgy hub -headless -no-discovery \
  -secret <SECRET> \
  -nodes M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
```

> **提示**：`mgy node` 預設關閉獨立公網隧道。若某個 `mgy node` 同時需要獨立直連，可設 `MGY_NODE_ENABLE_TUNNEL=1` 並執行 `mgy pair`。

---

## 4. 日常管理指令速查

### Hub 端管理

| 指令 | 說明 |
| :--- | :--- |
| `mgy hub [-headless] [-name 名稱]` | 啟動統一 Hub 閘道（自動掃描區網 `mgy` 裝置） |
| `mgy hub scan` | 主動掃描區網內執行中的普通 `mgy` 與節點裝置 |
| `mgy hub pair <名稱\|IP\|URL> [-code 碼] [-name 別名]` | 向區網普通 `mgy` 發起 6 位確認碼配對接入 |
| `mgy hub status` / `mgy hub nodes` | 檢視 Hub 狀態、已接入節點延遲／在線狀態及待配對裝置 |
| `mgy hub filter <all\|local\|節點名>` | 切換手機端檢視的聚合視角（即時通知用戶端重新整理） |
| `mgy hub remove <id\|名稱>` | 自 Hub 移除指定節點（支援離線編輯設定） |
| `mgy hub add <url> [-name 名稱] [-token 權杖]` | 手動新增靜態節點 |
| `mgy hub secret` | 檢視共用叢集密鑰與免互動加入指令 |

### 被接入普通 `mgy` 主機端管理

| 指令 | 說明 |
| :--- | :--- |
| `mgy pair -hub [-copy]` | 簽發 6 位區網 Hub 確認碼（適合背景／`tmux` 場景） |
| `mgy hub links` | 檢視目前已授權接入本機的所有 Hub（支援離線檢視） |
| `mgy hub unlink <hub_id\|名稱>` | 立即撤銷指定 Hub 對本機的授權（不影響已配對手機） |

*（若閘道未監聽於預設 `58900` 埠，上述所有子指令皆支援附加 `-port <連接埠號>`）*

---

## 5. 環境變數與資料檔案

### 常用環境變數（可寫入 `~/.multigravity/.env`）

| 環境變數 | 適用角色 | 說明 |
| :--- | :--- | :--- |
| `MGY_HUB_HEADLESS` | Hub | 設為 `1` 啟用無頭聚合模式（不檢查本機 Antigravity，適合 NAS） |
| `MGY_HUB_NAME` / `MGY_NODE_NAME` | Hub / Node | 顯示名稱（用於對話／專案 `[名稱]` 前綴，預設取主機名） |
| `MGY_HUB_SECRET` | Hub / Node | 叢集共用密鑰（僅供同密鑰 `mgy node` 自動探索） |
| `MGY_HUB_NODES` | Hub | 逗號分隔靜態節點清單，如 `M1=http://192.168.50.12:58900` |
| `MGY_HUB_URL` / `MGY_HUB_CODE` | Node | `mgy node` 目標 Hub 網址與 6 位加入碼 |
| `MGY_HUB_DISCOVERY_PORT` | 全部 | 區網 UDP 探索埠（預設 `58901`） |
| `MGY_DISABLE_DISCOVERY` | 全部 | 設為 `1` 完全關閉區網 UDP 探索與被動回應（等同 `-no-discovery`） |
| `MGY_NODE_ENABLE_TUNNEL` | Node | 設為 `1` 允許 `mgy node` 保留獨立公網穿透隧道 |

### 持久化設定檔（位於 `~/.multigravity/`，權限 `0600`）

- `hub_nodes.json`（Hub 端）：儲存已接入節點清單、專屬權杖、叢集密鑰與目前 `active_filter`。
- `hub_links.json`（被接入普通 `mgy` 端）：儲存已授權接入本機的所有 Hub 身分、URL 與獨立 `nodeToken`。
- `hub_node.json`（節點身分）：儲存本機穩定 `NodeID` 與 `mgy node` 連線資訊。

---

## 6. 安全模型與網路邊界

1. **普通 `mgy` 零預設越權**：被動探索僅回傳非敏感中繼資訊（`NodeID`、主機名、OS、連接埠、引擎健康狀態），**不開放任何 API 權限**；指定 `-host 127.0.0.1` 或 `-no-discovery` 時連探索回應也會完全關閉。
2. **僅限私有區域網路直連**：配對端點（`/api/v1/hub/pair-request`、`/api/v1/hub/pair-confirm`、`/api/v1/hub/verify`）強制驗證來源必為私網 IP 或本機迴環，拒絕一切經反向代理、Cloudflare Tunnel 或 E2EE 中繼轉送之請求（一律回傳 `403`）。
3. **防暴力破解與限流**：6 位確認碼採用 32 字元去混淆字集（32⁶ ≈ 10.7 億組合），有效 120 秒、**輸錯 3 次立即銷毀**；單一來源 IP 每分鐘限發起 2 次，且與發起方 `HubID` 綁定防止劫持。
4. **防 DHCP 換 IP 權杖竊取**：節點變更區網 IP 時，Hub **絕不直接傳送 `nodeToken`**，而是先發送隨機 `nonce` 要求目標機回傳 `HMAC-SHA256(nodeToken, nonce)` 證明持有密鑰後才更新 `BaseURL`。
5. **隨時可稽核與單向撤銷**：目標機隨時可透過 `mgy hub links` / `mgy hub unlink` 檢視或切斷任意 Hub 授權，且不影響本機直連手機。

---

## 7. 常見問題排查（FAQ）

- **`mgy hub` 啟動或 `mgy hub scan` 掃不到區網裡的其他 `mgy`？**
  1. 確認目標機執行最新正式版 `mgy`（`v1.4.0`），且未加上 `-host 127.0.0.1` 或 `-no-discovery`；
  2. 檢查兩台機器是否在同一個 L2 網段，路由器／公司 Wi-Fi 是否開啟 **AP 隔離**；
  3. 檢查 macOS「區域網路權限」或 Windows 防火牆是否放行 `mgy`（TCP `58900` 與 UDP `58901`），以及 Clash/Surge 等 TUN 代理是否攔截區網路由；
  4. 即使 UDP 廣播受阻，仍可直接按 IP 配對：`mgy hub pair 192.168.50.99`。

- **同一支手機同時配對 Hub 與其中某台普通 `mgy` 會怎樣？**
  兩邊皆可運作，但該普通 `mgy` 觸發推播時手機會收到**兩份通知**。建議同一支手機僅綁定 Hub；不同手機各自直連單台主機則互不干擾。

- **在公共 Wi-Fi 或公司內網中不想被區網掃到本機 `mgy`？**
  啟動時加 `-no-discovery`，或在 `~/.multigravity/.env` 設定 `MGY_DISABLE_DISCOVERY=1` 即可完全關閉區網探索回應。
