# Multigravity iOS Local Build & Device Debugging Guide 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | **English** | [日本語](ios_build_guide_ja.md) | [Türkçe](ios_build_guide_tr.md)

> [App Store](https://apps.apple.com/app/id6835508934) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
>
> Use Stable for everyday work. Check the rolling Beta release for available builds. For iOS tests, use TestFlight. Availability varies by group. Self-signing is available only if Beta Assets lists `*-unsigned.ipa`. Self-signed builds lack official APNs push and remote Live Activity updates.

---

## 🛠️ 1. Prerequisites

- **iOS 17.0+ · iPadOS 17.0+ · watchOS 11.0+**
- **Xcode** · Use a macOS and Xcode combination with SDKs for the project’s Swift, iOS and watchOS targets. Deployment minimums describe supported devices, not the required SDK.

> **Note on self-signing & push notifications**: Re-signing with a free Apple ID or custom Bundle ID disables official remote APNs push and remote Live Activity updates (LAN/relay E2EE chat and foreground updates continue to work normally). To self-host APNs with your own paid Developer account, see [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md).

---

## 📂 2. Project Structure

`Multigravity` · `ActivityExtension` · `ShareExtension` · `MultigravityWatch` · `MultigravityWatchWidgets`

```text
ios/
├── Multigravity.xcodeproj          # Multigravity + ActivityExtension + ShareExtension + watchOS
├── Info.plist                      # Main app Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / Live Activity / Widget extension Info.plist
├── Multigravity/                   # Main SwiftUI app source & assets
│   ├── Models/                     # Protocol models, session state, Live Activity & Widget shared models
│   ├── ViewModels/                 # Core state machines, streaming & quota engines
│   ├── Services/                   # E2EE networking, WebSocket, voice & offline Demo/ payloads
│   ├── Views/                      # Chat, approvals, Swarm hive, quotas, Settings & iPhone Duo layouts
│   ├── Resources/                  # Bundled offline KaTeX/mhchem & notification sounds
│   └── Assets.xcassets/            # AppIcon & color assets
├── ShareExtension/
├── MultigravityWatch/
├── MultigravityWatchWidgets/
└── ActivityExtension/              # WidgetKit & ActivityKit extension
    ├── AgentActivityView.swift     # Dynamic Island & Lock Screen Live Activity (with 3-mode privacy)
    ├── AgentStatusWidgetView.swift # Active Chats Home Screen widget
    ├── QuotaWidgetView.swift       # Full-size 5h/7d Quota widgets (incl. CarPlay & StandBy)
    └── Localizable.xcstrings       # String Catalog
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

Starting in `v1.3.0`, the app and embedded targets share a single parameterized build setting — **`APP_BUNDLE_ID_BASE`** (default: `com.ghsaimo.antigravity`) — so you never have to hunt down multiple identifiers:

1. Select the top-level blue **`Multigravity`** project icon in Xcode's Project Navigator;
2. Open **PROJECT ➔ Multigravity ➔ Build Settings**, search for **`APP_BUNDLE_ID_BASE`**, and replace it with your own unique reverse-DNS prefix (e.g., `com.yourname.multigravity`):
   - `Multigravity` resolves to `$(APP_BUNDLE_ID_BASE)`;
   - `ActivityExtension` resolves to `$(APP_BUNDLE_ID_BASE).ActivityExtension`.
   - `ShareExtension` → `$(APP_BUNDLE_ID_BASE).ShareExtension`
   - `MultigravityWatch` → `$(APP_BUNDLE_ID_BASE).watchkitapp`
   - `MultigravityWatchWidgets` → `$(APP_BUNDLE_ID_BASE).watchkitapp.widgets`
3. Check Signing & Capabilities for every embedded target. Select your team and verify the App Groups, push and provisioning profiles it supports.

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

Keep your computer or server online with the Antigravity desktop app open and signed in. For a headless host, start the CLI server. Opening the `agy` terminal interface alone is insufficient. [CLI](agy_cli_guide_en.md)

Choose one installer. Run `mgy` in the foreground and leave it running. If the service is already running, skip to pairing. [mgy](installation_and_testing_guide_en.md)

Scan the QR code in the app or open the address printed by the gateway in a browser. The first foreground launch shows a code when no device is paired. If it expires or the gateway runs as a service, check `mgy service status` and run `mgy pair` on the host.

Open a chat on the expected host. If the list is empty, check the workspace, account and connection. Keep pairing links and QR codes private. Each works once for five minutes by default.
