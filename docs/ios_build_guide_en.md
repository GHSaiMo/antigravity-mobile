# Multigravity iOS Local Build & Device Debugging Guide 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | **English** | [日本語](ios_build_guide_ja.md) | [Türkçe](ios_build_guide_tr.md)

> 💡 **End users do not need to build from source**: Multigravity for iOS is officially live on the **[Apple App Store](https://apps.apple.com/app/id6835508934)** (with **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** and `Multigravity-v1.3.0-unsigned.ipa` in GitHub Releases). Follow this guide if you want to compile from source, customize the app, or debug on a physical device.

---

## 🛠️ 1. Prerequisites

- **macOS**: macOS Sequoia (15.0) or newer
- **Xcode**: Xcode 16.0+ (for `v1.3.0`, latest Xcode 26 / 27 is recommended for full Liquid Glass and **iPhone Duo** foldable SDK support)
- **Deployment Target**: **iOS 18.0+** (graceful iOS 18 fallbacks, iOS 26 Liquid Glass styling, and iOS 27.1+ iPhone Duo hinge-aware split layouts)
- **Device**: Physical iPhone / iPad (iOS 18.0+) or Xcode Simulator (iOS 18.0+)
- **Apple ID**: Works with a free personal Apple ID (7-day local debugging) or a paid Apple Developer Program membership

> **Note on self-signing & push notifications**: Re-signing with a free Apple ID or custom Bundle ID disables official remote APNs push and remote Live Activity updates (LAN/relay E2EE chat and foreground updates continue to work normally). To self-host APNs with your own paid Developer account, see [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md).

---

## 📂 2. Project Structure

The native iOS project lives under `ios/` with two targets — the main app and the Widget / Live Activity extension:

```text
ios/
├── Multigravity.xcodeproj          # Xcode project (Multigravity + ActivityExtension targets)
├── Info.plist                      # Main app Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / Live Activity / Widget extension Info.plist
├── Multigravity/                   # Main SwiftUI app source & assets
│   ├── Models/                     # Protocol models, session state, Live Activity & Widget shared models
│   ├── ViewModels/                 # Core state machines, streaming & quota engines
│   ├── Services/                   # E2EE networking, WebSocket, voice & offline Demo/ payloads
│   ├── Views/                      # Chat, approvals, Swarm hive, quotas, Settings & iPhone Duo layouts
│   ├── Resources/                  # Bundled offline KaTeX/mhchem & notification sounds
│   └── Assets.xcassets/            # AppIcon & color assets
└── ActivityExtension/              # WidgetKit & ActivityKit extension
    ├── AgentActivityView.swift     # Dynamic Island & Lock Screen Live Activity (with 3-mode privacy)
    ├── AgentStatusWidgetView.swift # Active Chats Home Screen widget
    ├── QuotaWidgetView.swift       # Full-size 5h/7d Quota widgets (incl. CarPlay & StandBy)
    └── Localizable.xcstrings       # 5-language String Catalog
```

---

## 🚀 3. Open Project & Resolve SPM Dependencies

1. **Open the workspace**:
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **Swift Package Manager (SPM)**:
   The project uses native SPM only (no CocoaPods or Carthage), with a single external package: **`ZLPhotoBrowser`**. Xcode resolves it automatically; if interrupted, click **File ➔ Packages ➔ Resolve Package Versions**.

---

## ✍️ 4. One-Setting Bundle ID (`APP_BUNDLE_ID_BASE`) & Signing

Starting in `v1.3.0`, both targets share a single parameterized build setting — **`APP_BUNDLE_ID_BASE`** (default: `com.ghsaimo.antigravity`) — so you never have to hunt down multiple identifiers:

1. Select the top-level blue **`Multigravity`** project icon in Xcode's Project Navigator;
2. Open **PROJECT ➔ Multigravity ➔ Build Settings**, search for **`APP_BUNDLE_ID_BASE`**, and replace it with your own unique reverse-DNS prefix (e.g., `com.yourname.multigravity`):
   - `Multigravity` resolves to `$(APP_BUNDLE_ID_BASE)`;
   - `ActivityExtension` resolves to `$(APP_BUNDLE_ID_BASE).ActivityExtension`.
3. Under **Signing & Capabilities** for both `Multigravity` and `ActivityExtension`:
   - Enable **Automatically manage signing** and select your **Team**;
   - *Free personal Apple ID only*: remove the `Push Notifications` capability if Xcode flags entitlement restrictions, and optionally remove `ActivityExtension` from Embed Foundation Extensions if you only need to debug the main app.

---

## 📱 5. Physical Device Setup & Wireless Debugging Tips

1. Connect your iPhone / iPad via USB and tap **Trust This Computer**;
2. Enable **Settings ➔ Privacy & Security ➔ Developer Mode** on iOS;
3. Select your physical device in Xcode's destination picker.

> 🚨 **Wireless debugging troubleshooting**:
> - If your Mac is connected via wired Ethernet and wireless debugging reports `unavailable` or `RSD` timeouts, turn off Mac Wi-Fi to avoid dual-NIC mDNS/Bonjour asymmetric routing;
> - Make sure system proxy tools (Clash, Surge, etc.) bypass `localhost`, `*.local`, `*.coredevice.local`, and private LAN subnets (`192.168.0.0/16`, `10.0.0.0/8`, `172.16.0.0/12`).

---

## 🔨 6. Build & Verification

### Option A: Run from Xcode
Press **`Cmd + R`** to compile and install on your device. On first launch with a personal certificate, trust your developer profile under **Settings ➔ General ➔ VPN & Device Management**.

### Option B: Headless CLI Verification (Unsigned, Clean `/tmp` DerivedData)

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

Seeing `** BUILD SUCCEEDED **` confirms the iOS project compiles cleanly.

---

## 🔑 7. Launch Gateway & Pair

1. Start the desktop gateway in your terminal:
   ```bash
   mgy
   ```
2. Open Multigravity on your iPhone (explore offline Demo Mode anytime, or tap **Scan QR Code** to scan the terminal QR code) to establish an end-to-end encrypted session in 1–2 seconds.
