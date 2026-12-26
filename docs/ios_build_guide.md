# Multigravity iOS 原生应用本地构建与真机调试指南 🍎📱

> 🌐 **简体中文** | [繁體中文](ios_build_guide_zh_hant.md) | [English](ios_build_guide_en.md) | [日本語](ios_build_guide_ja.md) | [Türkçe](ios_build_guide_tr.md)

> [App Store](https://apps.apple.com/app/id6835508934) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
>
> 日常使用优先选正式版。滚动测试版以 Beta 页当次附件为准。iOS 测试优先用 TestFlight，可用构建以所在测试组为准。 仅当 Beta 页的 Assets 列出 `*-unsigned.ipa` 时才有自签包。自签版无法使用官方 APNs 推送和远程实时活动更新。

---

## 🛠️ 1. 环境准备要求

- **iOS 17.0+ · iPadOS 17.0+ · watchOS 11.0+**
- **Xcode** · 选用包含工程所需 Swift、iOS 和 watchOS SDK 的 Xcode 及匹配的 macOS。设备最低系统版本与编译所需 SDK 分开判断。

> **关于自签与推送权限**：使用个人免费 Apple ID 或非官方 Bundle ID 重签时，无法接收官方 APNs 远程推送与远程灵动岛更新（局域网/公网 E2EE 对话与前台体验完全正常）。如需自建 APNs 推送，可搭配付费开发者账号部署 [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md)。

---

## 📂 2. 工程目录结构

`Multigravity` · `ActivityExtension` · `ShareExtension` · `MultigravityWatch` · `MultigravityWatchWidgets`

```text
ios/
├── Multigravity.xcodeproj          # Multigravity + ActivityExtension + ShareExtension + watchOS
├── Info.plist                      # 主应用 Info.plist
├── ActivityExtension-Info.plist    # 灵动岛 / 锁屏实时活动 / 小组件扩展 Info.plist
├── Multigravity/                   # 主应用 SwiftUI 源码与资源
│   ├── Models/                     # 协议模型、会话状态、Live Activity 属性与小组件共享模型
│   ├── ViewModels/                 # 核心状态机、流式渲染与配额引擎
│   ├── Services/                   # E2EE 网络层、WS 长连接、语音通话与内置 Demo/ 离线演示数据
│   ├── Views/                      # 对话流、审批卡片、Swarm 蜂群、配额看板、设置与 iPhone Duo 布局
│   ├── Resources/                  # 离线 KaTeX/mhchem 资源与系统提示音效
│   └── Assets.xcassets/            # 应用图标与配色资产
├── ShareExtension/
├── MultigravityWatch/
├── MultigravityWatchWidgets/
└── ActivityExtension/              # WidgetKit & ActivityKit 扩展
    ├── AgentActivityView.swift     # 灵动岛 & 锁屏实时活动视图（含三档摘要隐私控制）
    ├── AgentStatusWidgetView.swift # 活跃对话监控小组件
    ├── QuotaWidgetView.swift       # 全尺寸 5h/7d 额度小组件（含 CarPlay / StandBy）
    └── Localizable.xcstrings       # String Catalog
```

---

## 🚀 3. 打开工程与 SPM 依赖解析

1. **打开工程**：
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **自动解析 Swift Package 依赖**：
   工程使用纯原生 **Swift Package Manager (SPM)**（无 CocoaPods / Carthage），仅引入相册多选库 **`ZLPhotoBrowser`**。Xcode 打开后会自动拉取；若网络中断，可在菜单栏手动执行 **File ➔ Packages ➔ Resolve Package Versions**。

---

## ✍️ 4. 一键参数化 Bundle ID 与配置签名

从 `v1.3.0` 起，工程已将主应用与扩展的 Bundle ID 统一参数化为 **`APP_BUNDLE_ID_BASE`**（默认 `com.ghsaimo.antigravity`），无需逐个 Target 手改：

1. 在 Xcode 左侧导航栏点击顶部的 **`Multigravity` 蓝底工程图标**；
2. 选中 **PROJECT ➔ Multigravity ➔ Build Settings**，搜索 **`APP_BUNDLE_ID_BASE`**，改为你的专属前缀（例如 `com.yourname.multigravity`）：
   - 主 Target `Multigravity` 会自动生效为 `$(APP_BUNDLE_ID_BASE)`；
   - 扩展 Target `ActivityExtension` 会自动生效为 `$(APP_BUNDLE_ID_BASE).ActivityExtension`。
   - `ShareExtension` → `$(APP_BUNDLE_ID_BASE).ShareExtension`
   - `MultigravityWatch` → `$(APP_BUNDLE_ID_BASE).watchkitapp`
   - `MultigravityWatchWidgets` → `$(APP_BUNDLE_ID_BASE).watchkitapp.widgets`
3. 逐一检查各嵌入目标的 Signing & Capabilities，选择自己的团队，并核对该团队可用的 App Groups、推送能力和描述文件。

---

## 📱 5. 真机连接与无线调试避坑

1. 使用数据线将 iPhone / iPad 连接 Mac，在手机端点击 **「信任此电脑」**；
2. 确认已在手机端开启 **设置 ➔ 隐私与安全性 ➔ 开发者模式**；
3. 在 Xcode 顶部设备栏选择你的真机。

> 🚨 **无线调试常见排错**：
> - 若 Mac 已插有线以太网且无线调试出现设备 `unavailable` 或 `RSD` 超时，建议先关闭 Mac 本机 Wi-Fi，避免双网卡引发 mDNS/Bonjour 非对称路由；
> - 确保系统代理（Clash / Surge 等）已绕过 `localhost`、`*.local`、`*.coredevice.local` 及内网网段（`192.168.0.0/16`、`10.0.0.0/8`、`172.16.0.0/12`）。

---

## 🔨 6. 本地构建与无头编译校验

### 方式 A：Xcode 图形界面安装真机
直接按 **`Cmd + R`** 编译并安装到手机。首次安装如提示「不受信任的开发者」，前往手机 **设置 ➔ 通用 ➔ VPN 与设备管理** 信任对应开发者证书即可。

### 方式 B：命令行无头编译校验（不触发签名，`/tmp` 隔离缓存）

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

终端输出 `** BUILD SUCCEEDED **` 即表示 iOS 工程编译通过。

---

## 🔑 7. 启动网关并扫码配对

让电脑或服务器保持在线，打开 Antigravity 桌面应用并登录。无桌面环境时请先启动 CLI 服务，仅打开 `agy` 交互界面还不够。 [CLI](agy_cli_guide.md)

任选一种方式安装网关，前台运行 `mgy` 并保持窗口开启。已有服务在运行时直接配对，避免重复启动。 [mgy](installation_and_testing_guide.md)

用 App 扫码，或在浏览器打开网关显示的地址。首次前台启动且没有已配对设备时会显示二维码。二维码过期、未显示或网关已作为服务运行时，在主机执行 `mgy service status` 检查状态，再执行 `mgy pair`。

连上预期的主机后，试着打开一条会话。列表为空时先检查工作区、登录账号和连接状态。配对码默认 5 分钟内一次有效，二维码和链接只给自己的设备使用。
