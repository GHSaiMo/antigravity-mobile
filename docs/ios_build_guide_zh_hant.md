# Multigravity iOS 原生應用本機建置與實機除錯指南 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | **繁體中文** | [English](ios_build_guide_en.md) | [日本語](ios_build_guide_ja.md) | [Türkçe](ios_build_guide_tr.md)

> [App Store](https://apps.apple.com/app/id6835508934) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
>
> 日常使用建議選正式版。滾動測試版以 Beta 頁面當次附件為準。iOS 測試優先使用 TestFlight，可用版本視測試群組而定。 只有 Beta 頁面的 Assets 列出 `*-unsigned.ipa` 時才提供自行簽署的安裝包。自行簽署的版本無法使用官方 APNs 推播和遠端即時動態更新。

---

## 🛠️ 1. 環境準備需求

- **iOS 17.0+ · iPadOS 17.0+ · watchOS 11.0+**
- **Xcode** · 選用含專案所需 Swift、iOS 與 watchOS SDK 的 Xcode 和相容的 macOS。裝置的最低系統版本與建置所需 SDK 須分開判斷。

> **關於自簽與推播權限**：使用個人免費 Apple ID 或非官方 Bundle ID 重簽時，無法接收官方 APNs 遠端推播與遠端動態島更新（區網／公網 E2EE 對話與前景體驗完全正常）。如需自建 APNs 推播，可搭配付費開發者帳號部署 [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md)。

---

## 📂 2. 專案目錄結構

`Multigravity` · `ActivityExtension` · `ShareExtension` · `MultigravityWatch` · `MultigravityWatchWidgets`

```text
ios/
├── Multigravity.xcodeproj          # Multigravity + ActivityExtension + ShareExtension + watchOS
├── Info.plist                      # 主應用 Info.plist
├── ActivityExtension-Info.plist    # 動態島 / 鎖定螢幕即時活動 / 小工具擴充 Info.plist
├── Multigravity/                   # 主應用 SwiftUI 原始碼與資源
│   ├── Models/                     # 協定模型、對話狀態、Live Activity 屬性與小工具共用模型
│   ├── ViewModels/                 # 核心狀態機、串流算繪與額度引擎
│   ├── Services/                   # E2EE 網路層、WS 長連線、語音通話與內建 Demo/ 離線展示資料
│   ├── Views/                      # 對話流、審批卡片、Swarm 蜂群、額度看板、設定與 iPhone Duo 排版
│   ├── Resources/                  # 離線 KaTeX/mhchem 資源與提示音效
│   └── Assets.xcassets/            # 應用程式圖示與配色資產
├── ShareExtension/
├── MultigravityWatch/
├── MultigravityWatchWidgets/
└── ActivityExtension/              # WidgetKit & ActivityKit 擴充
    ├── AgentActivityView.swift     # 動態島 & 鎖定螢幕即時活動視圖（含三檔摘要隱私控制）
    ├── AgentStatusWidgetView.swift # 活躍對話監控小工具
    ├── QuotaWidgetView.swift       # 全尺寸 5h/7d 額度小工具（含 CarPlay / StandBy）
    └── Localizable.xcstrings       # String Catalog
```

---

## 🚀 3. 開啟專案與 SPM 套件解析

1. **開啟專案**：
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **自動解析 Swift Package 依賴**：
   專案採純原生 **Swift Package Manager (SPM)**（無 CocoaPods / Carthage），僅引入相簿多選套件 **`ZLPhotoBrowser`**。若網路中斷，可於選單手動執行 **File ➔ Packages ➔ Resolve Package Versions**。

---

## ✍️ 4. 一鍵參數化 Bundle ID 與設定簽章

自 `v1.3.0` 起，專案已將主應用與擴充的 Bundle ID 統一參數化為 **`APP_BUNDLE_ID_BASE`**（預設 `com.ghsaimo.antigravity`），無須逐一修改多個 Target：

1. 在 Xcode 左側導覽列點擊頂部的 **`Multigravity` 藍色專案圖示**；
2. 切換至 **PROJECT ➔ Multigravity ➔ Build Settings**，搜尋 **`APP_BUNDLE_ID_BASE`** 並改為你的專屬前綴（例如 `com.yourname.multigravity`）：
   - 主 Target `Multigravity` 自動套用為 `$(APP_BUNDLE_ID_BASE)`；
   - 擴充 Target `ActivityExtension` 自動套用為 `$(APP_BUNDLE_ID_BASE).ActivityExtension`。
   - `ShareExtension` → `$(APP_BUNDLE_ID_BASE).ShareExtension`
   - `MultigravityWatch` → `$(APP_BUNDLE_ID_BASE).watchkitapp`
   - `MultigravityWatchWidgets` → `$(APP_BUNDLE_ID_BASE).watchkitapp.widgets`
3. 逐一檢查各內嵌目標的 Signing & Capabilities，選擇自己的團隊，並確認團隊可用的 App Groups、推播能力與描述檔。

---

## 📱 5. 實機連線與無線除錯排雷

1. 以傳輸線連接 iPhone / iPad 至 Mac，於手機點選 **「信任這部電腦」**；
2. 確認已開啟 **設定 ➔ 隱私權與安全性 ➔ 開發者模式**；
3. 於 Xcode 頂部裝置選單切換至實體裝置。

> 🚨 **無線除錯常見排查**：
> - 若 Mac 已連接有線乙太網路且無線除錯出現 `unavailable` 或 `RSD` 逾時，建議關閉 Mac Wi-Fi 避免雙網卡造成 mDNS/Bonjour 非對稱路由；
> - 確認系統代理（Clash / Surge 等）已排除 `localhost`、`*.local`、`*.coredevice.local` 及區域網段（`192.168.0.0/16`、`10.0.0.0/8`、`172.16.0.0/12`）。

---

## 🔨 6. 本機建置與無頭編譯驗證

### 方式 A：Xcode 圖形介面一鍵安裝
按下 **`Cmd + R`** 即可編譯並安裝至手機。首次安裝若提示「不受信任的開發者」，前往 **設定 ➔ 一般 ➔ VPN 與裝置管理** 信任憑證即可。

### 方式 B：終端機無頭編譯驗證（免簽章，隔離 `/tmp` 快取）

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

終端機輸出 `** BUILD SUCCEEDED **` 即表示 iOS 專案編譯完全正常。

---

## 🔑 7. 啟動閘道並掃碼配對

讓電腦或伺服器保持連線，開啟 Antigravity 桌面應用程式並登入。若無桌面環境，請先啟動 CLI 服務。只開啟 `agy` 互動介面還不夠。 [CLI](agy_cli_guide_zh_hant.md)

選一種方式安裝閘道，在前景執行 `mgy` 並保持視窗開啟。服務已在執行時可直接配對。 [mgy](installation_and_testing_guide_zh_hant.md)

用 App 掃描 QR 碼，或在瀏覽器開啟閘道顯示的網址。首次在前景啟動且尚無配對裝置時會顯示 QR 碼。若已逾時、未顯示或閘道以服務方式執行，請在主機執行 `mgy service status` 檢查狀態，再執行 `mgy pair`。

連上正確的主機後，試著開啟一則對話。若清單空白，請確認工作區、登入帳號和連線。配對碼預設 5 分鐘內限用一次，QR 碼與連結請僅在自己的裝置上使用。
