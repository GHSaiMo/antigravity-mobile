# Multigravity iOS 原生應用本機建置與實機除錯指南 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | **繁體中文** | [English](ios_build_guide_en.md) | [日本語](ios_build_guide_ja.md) | [Türkçe](ios_build_guide_tr.md)

> 💡 **一般用戶無須自行編譯**：iOS 版已正式上架 **[Apple App Store](https://apps.apple.com/app/id6835508934)**（並提供 **[TestFlight 公開測試](https://testflight.apple.com/join/YM7f4aSK)** 與 GitHub Releases 中的 `Multigravity-v1.3.0-unsigned.ipa`）。本指南面向希望從原始碼編譯、二次開發或自行重簽實機除錯的開發者。

---

## 🛠️ 1. 環境準備需求

- **作業系統**：macOS Sequoia (15.0) 或更新版本
- **開發工具**：Xcode 16.0+（目前 `v1.3.0` 建議使用最新 Xcode 26 / 27，以完整支援 Liquid Glass 視覺與 **iPhone Duo** 摺疊形態 SDK）
- **部署目標**：**iOS 18.0+**（自動相容 iOS 18 備援樣式、iOS 26 Liquid Glass 及 iOS 27.1+ iPhone Duo 摺痕分欄）
- **除錯裝置**：實體 iPhone / iPad（iOS 18.0+）或 Xcode Simulator（iOS 18.0+）
- **Apple ID**：支援個人免費 Apple 帳號（7 天效期本機除錯）或付費 Apple Developer Program 帳號

> **關於自簽與推播權限**：使用個人免費 Apple ID 或非官方 Bundle ID 重簽時，無法接收官方 APNs 遠端推播與遠端動態島更新（區網／公網 E2EE 對話與前景體驗完全正常）。如需自建 APNs 推播，可搭配付費開發者帳號部署 [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md)。

---

## 📂 2. 專案目錄結構

iOS 原生用戶端位於倉庫根目錄的 `ios/` 下，包含主 App 與 Widget/Live Activity 擴充兩個 Target：

```text
ios/
├── Multigravity.xcodeproj          # Xcode 主專案（含 Multigravity & ActivityExtension 雙 Target）
├── Info.plist                      # 主應用 Info.plist
├── ActivityExtension-Info.plist    # 動態島 / 鎖定螢幕即時活動 / 小工具擴充 Info.plist
├── Multigravity/                   # 主應用 SwiftUI 原始碼與資源
│   ├── Models/                     # 協定模型、對話狀態、Live Activity 屬性與小工具共用模型
│   ├── ViewModels/                 # 核心狀態機、串流算繪與額度引擎
│   ├── Services/                   # E2EE 網路層、WS 長連線、語音通話與內建 Demo/ 離線展示資料
│   ├── Views/                      # 對話流、審批卡片、Swarm 蜂群、額度看板、設定與 iPhone Duo 排版
│   ├── Resources/                  # 離線 KaTeX/mhchem 資源與提示音效
│   └── Assets.xcassets/            # 應用程式圖示與配色資產
└── ActivityExtension/              # WidgetKit & ActivityKit 擴充
    ├── AgentActivityView.swift     # 動態島 & 鎖定螢幕即時活動視圖（含三檔摘要隱私控制）
    ├── AgentStatusWidgetView.swift # 活躍對話監控小工具
    ├── QuotaWidgetView.swift       # 全尺寸 5h/7d 額度小工具（含 CarPlay / StandBy）
    └── Localizable.xcstrings       # 五語在地化字串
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
3. 分別於 `Multigravity` 與 `ActivityExtension` 的 **Signing & Capabilities** 勾選 **Automatically manage signing** 並選取你的 **Team**：
   - *免費個人 Apple ID*：若出現 Push Notifications / App Groups 權限錯誤，移除 `Push Notifications` 能力即可；僅需除錯主 App 時也可暫時自 Embed Foundation Extensions 移除 `ActivityExtension`。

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

1. 於電腦終端機啟動 Multigravity 閘道：
   ```bash
   mgy
   ```
2. 開啟手機上的 Multigravity App（可先體驗零設定離線 Demo 模式，或點擊 **「掃碼配對」** 掃描終端機 QR Code），1～2 秒即可建立端對端加密連線。
