# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <b>Tiếng Việt</b> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Ứng dụng đồng hành di động & điều khiển từ xa toàn diện cho Google Antigravity AI Agent.**  
> Trò chuyện thời gian thực, phê duyệt quyết định, điều phối luồng đa tác tử, theo dõi mức ngữ cảnh và giám sát hạn mức trên iPhone, iPhone Duo, iPad, Android hoặc trình duyệt di động — mọi lúc, mọi nơi.  
> ✨ **Điểm nổi bật**: widget gốc trên **iOS & Android theo dõi hạn mức 5 giờ và hàng tuần**, **phê duyệt một chạm qua Dynamic Island & màn hình khóa**, **ứng dụng Apple Watch độc lập (`v1.3.9`)** và **xem trước localhost trực tiếp cùng công cụ chọn phần tử trên di động** — miễn phí 100% & mã nguồn mở MIT với 20 ngôn ngữ.  
> 🔒 **Cầu nối ConnectRPC cục bộ chính thức · Không thu thập thông tin đăng nhập**: Gateway Go cục bộ giao tiếp trực tiếp với runtime Antigravity chính thức đang chạy trên máy bạn qua **ConnectRPC** cục bộ — **tuyệt đối không trích xuất token Google OAuth, không hoạt động như API proxy và không gộp/xoay vòng nhóm tài khoản (account pooling)**. Đường truyền relay bắt buộc mã hóa đầu-cuối không biết dữ liệu (`mgy-e2ee-v1`), còn kiểm tra hạn mức tài khoản dự phòng tùy chọn chỉ tải theo yêu cầu (lazy-load), không thăm dò nền.  
> 
> *Kho mã nguồn giữ tên `antigravity-mobile`, thương hiệu sản phẩm chính thức là **Multigravity**, và công cụ dòng lệnh toàn cục là **`mgy`**.*

[![Release](https://img.shields.io/github/v/release/GHSaiMo/antigravity-mobile?color=blue&style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Beta Channel](https://img.shields.io/badge/Beta%20Channel-Pre--release-F59E0B?style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
[![App Store](https://img.shields.io/badge/App%20Store-iOS%20Official-0D96F6?style=flat-square&logo=apple&logoColor=white)](https://apps.apple.com/app/id6835508934)
[![TestFlight](https://img.shields.io/badge/TestFlight-Public%20Beta-007AFF?style=flat-square&logo=apple&logoColor=white)](https://testflight.apple.com/join/YM7f4aSK)
[![Google Play](https://img.shields.io/badge/Google%20Play-Android%20Official-0F766E?style=flat-square&logo=googleplay&logoColor=white)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)
[![Android](https://img.shields.io/badge/Android-APK%20Direct%20Install-3DDC84?style=flat-square&logo=android&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20NAS-FCC624?style=flat-square&logo=linux&logoColor=black)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%2B%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D6?style=flat-square&logo=windows&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Kotlin](https://img.shields.io/badge/Kotlin-2.2+-7F52FF?style=flat-square&logo=kotlin&logoColor=white)](https://kotlinlang.org)
[![Swift](https://img.shields.io/badge/Swift-6.0-F05138?style=flat-square&logo=swift&logoColor=white)](https://swift.org)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![X](https://img.shields.io/badge/X-@MultigravityApp-000000?style=flat-square&logo=x&logoColor=white)](https://x.com/MultigravityApp)
[![Telegram](https://img.shields.io/badge/Telegram-@mgyapp-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/mgyapp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/vi/hero.jpg" alt="Multigravity — Ứng dụng di động gốc cho Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Trang chủ</b>: <a href="https://multigravity.app/vi.html">multigravity.app/vi.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">Tải cho iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">Bản Beta công khai</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Tải cho Android</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Bản mới nhất v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Kênh Beta</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">Nhóm WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Ủng hộ</a>
</p>

> 🎉 **Multigravity cho iOS đã chính thức lên kệ Apple App Store!**  
> Không cần tự biên dịch hay tự ký ứng dụng. Tải trực tiếp từ **[App Store](https://apps.apple.com/app/id6835508934)** (khả dụng tại 174 quốc gia và vùng lãnh thổ bao gồm Mỹ & Việt Nam; tích hợp sẵn **Chế độ Demo ngoại tuyến** không cần thiết lập); hoặc tham gia **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)** để trải nghiệm sớm các bản dựng mới nhất.

https://github.com/user-attachments/assets/fd2f8abb-2e07-4434-9896-4ad378228c4d

---

## ⚡ Bắt đầu nhanh

### 1. Cài đặt Gateway máy tính / máy chủ (`mgy`)

Hỗ trợ **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / Máy chủ Headless)** và **Windows (x86_64)**. Script cài đặt & gỡ cài đặt tự động dò proxy cục bộ và chọn kết nối GitHub trực tiếp hoặc mirror tăng tốc theo vùng mạng:

**Homebrew (macOS / Linux — khuyến nghị):**
```bash
brew install GHSaiMo/tap/mgy
```

**Lệnh cài một dòng (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Nhờ AI Agent tự cài giúp bạn (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Hoặc nạp trực tiếp Agent Skill đi kèm: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Dành cho người dùng tại Trung Quốc đại lục (Mirror tăng tốc)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Ưa thích giao diện đồ họa / khay hệ thống?** Bạn có thể dùng công cụ đồng hành mã nguồn mở do cộng đồng duy trì độc lập **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (hỗ trợ Windows / macOS / Linux, giao diện & khay hệ thống 20 ngôn ngữ, quản lý `mgy` chính thức không hiện cửa sổ console — [xem chi tiết](#community-ecosystem)).

### 2. Cài đặt hoặc mở ứng dụng Di động / Web
- **iOS**: 🎉 Đã phát hành chính thức trên Apple App Store! Cài đặt một chạm qua **[App Store](https://apps.apple.com/app/id6835508934)** (giao diện gốc **20 ngôn ngữ: Tiếng Việt / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), tham gia **[TestFlight Public Beta](https://testflight.apple.com/join/YM7f4aSK)**, hoặc sideload `Multigravity-*-unsigned.ipa` mới nhất từ **[Kênh Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** (IPA chưa ký chỉ phát hành ở kênh Beta; bản iOS ổn định qua App Store; xem [Hướng dẫn build iOS cục bộ](docs/ios_build_guide_en.md) nếu tự biên dịch từ mã nguồn).
- **Android**: 🎉 Đã phát hành chính thức trên **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` tại 177 quốc gia/vùng lãnh thổ, tích hợp Chế độ Demo ngoại tuyến); hoặc tải trực tiếp `Multigravity-v1.3.9.apk` từ [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (ký bằng release keystore cố định, tích hợp kiểm tra & tự cập nhật xác thực SHA-256 trong **Cài đặt → Giới thiệu → Phiên bản** và hỗ trợ [Obtainium](https://github.com/ImranR98/Obtainium); người dùng `v1.2.7`–`v1.3.8` nâng cấp đè trực tiếp, bản `v1.2.6` trở về trước cần gỡ cài đặt một lần trước).
- **Web máy tính / PWA di động**: Không cần cài đặt app. Mở tên miền phụ cố định (`https://<8hex>.multigravity.app`) hiển thị trên console `mgy` để dùng **Bàn làm việc Desktop (không phải PWA)** trên PC hoặc thêm **PWA di động (`/?view=pwa`)** ra Màn hình chính — mã hóa E2EE toàn trình và tự bám theo chuyển đổi nút relay mà không cần ghép nối lại.
- **🧪 Kênh Beta cố định (Trải nghiệm sớm / Sideload)**: Truy cập liên kết cố định **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** để tải bản gateway thử nghiệm mới nhất, Android Beta APK ký cùng khóa và **iOS IPA chưa ký**. Trên máy tính, chạy `mgy update --beta` để theo dõi bản beta và `mgy update` để quay lại bản ổn định bất cứ lúc nào.

### 3. Khởi chạy & Quét mã QR để ghép nối
```bash
mgy
```
Khi chạy ở foreground, `mgy` tự động kết nối vào cụm relay E2EE đa vùng (**không cần `cloudflared`**), hiển thị **tên miền phụ riêng cố định (`https://<8hex>.multigravity.app`)** và in mã QR ghép nối dùng một lần cho điện thoại hoặc trình duyệt máy tính.

- **Thêm máy chủ thứ 2 / máy chủ Linux không màn hình**: Chạy `mgy` trên máy bổ sung (hoặc `mgy pair -uri` qua SSH để in liên kết `agy://pair?...` một dòng). Trong danh sách hội thoại của ứng dụng di động, **nhấn giữ tiêu đề `Multigravity` ở trên cùng** để mở bộ chọn máy chủ và nhấn **Thêm máy chủ** — quét mã QR, nhấn **Nhập hoặc dán liên kết ghép nối** ở bên dưới để dán toàn bộ URI `agy://pair?...`, hoặc mở trực tiếp liên kết `agy://pair?...` mà không cần hủy ghép nối máy hiện tại.

---

## 🖼️ Thư viện giao diện

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_01_home_apns.jpg" alt="Tổng quan hợp nhất & Thông báo APNs gốc" /><br/><b>Tổng quan & APNs gốc</b><br/><sub>Cảnh báo phê duyệt APNs, huy hiệu trạng thái, tác vụ nền & thanh hạn mức 5 giờ</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_02_island_widget.jpg" alt="Dynamic Island & Widget Màn hình chính" /><br/><b>Dynamic Island & Widget</b><br/><sub>Dynamic Island thu gọn + Widget 4×4 theo dõi Hạn mức & Phiên đang chạy</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_03_island_approval.jpg" alt="Phê duyệt một chạm trên Dynamic Island" /><br/><b>Phê duyệt Dynamic Island</b><br/><sub>Nhấn giữ mở rộng để Cho phép hoặc Từ chối lệnh rủi ro cao khi rời bàn</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_04_lockscreen_live.jpg" alt="Live Activity Màn hình khóa & APNs" /><br/><b>Live Activity Màn hình khóa</b><br/><sub>Theo dõi bước thực thi trực tiếp & nút Cho phép/Từ chối cùng APNs gốc</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_05_quota_accounts.jpg" alt="Hạn mức trực tiếp & Chuyển đổi đa tài khoản" /><br/><b>Tài khoản & Hạn mức</b><br/><sub>Thanh đo hạn mức 5 giờ / tuần & chuyển tài khoản Ultra / Pro / Free một chạm</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_06_token_history.jpg" alt="Biểu đồ nhiệt Lịch sử Token 20 tuần" /><br/><b>Lịch sử & Chi tiêu Token</b><br/><sub>Biểu đồ nhiệt 20 tuần, tỷ lệ hit cache & phân bổ Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_07_model_picker.jpg" alt="Bộ chọn mô hình hai cột Gemini 4 Neon" /><br/><b>Bộ chọn mô hình hai cột</b><br/><sub>Chọn nhanh Gemini 4 Neon (Extra/High), Orchestrator & Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_08_cmd_approval.jpg" alt="Phê duyệt lệnh Production rủi ro cao" /><br/><b>Cổng phê duyệt bảo mật</b><br/><sub>Tóm tắt tiền kiểm chỉ đọc + xem trước lệnh chính xác kèm Cho phép/Từ chối</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_09_swarm_hive.jpg" alt="Đồ thị Tổ Ong Swarm Hive gốc" /><br/><b>Tổ Ong Swarm Hive gốc</b><br/><sub>Cấu trúc `/teamwork` chuẩn desktop, ong pixel & bảng cộng tác trực tiếp</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_10_plan_mermaid.jpg" alt="Duyệt kế hoạch, Mermaid & Thực thi" /><br/><b>Duyệt kế hoạch & Thực thi</b><br/><sub>Sơ đồ Mermaid ngoại tuyến + kế hoạch triển khai kèm nút Thực thi một chạm</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_11_workflow_subagents.jpg" alt="Đa tác tử song song" /><br/><b>Luồng Đa Tác Tử</b><br/><sub>Thẻ trạng thái sub-agent song song, đếm bước trực tiếp & mở xem ngay</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/vi/screen_12_changes_diff.jpg" alt="Thay đổi phiên & Xem Code Diff" /><br/><b>Thay đổi & Code Diff</b><br/><sub>Ngăn danh sách tệp thay đổi gọn gàng kèm thống kê dòng & code diff trực tiếp</sub></td>
  </tr>
</table>

> *Tất cả ảnh chụp màn hình trên đều được chụp từ **Chế độ Demo ngoại tuyến** tích hợp sẵn (giao diện Tiếng Việt nền tối gốc, đồng bộ giao thức Antigravity 2.36.0 kèm Dynamic Island, Live Activity Màn hình khóa & Widget Màn hình chính) — trải nghiệm ngay lập tức trước khi ghép nối.*

### 📱 Hỗ trợ màn hình gập gốc cho iPhone Duo

Thiết kế chuyên biệt cho **iPhone Duo** và iOS 27.1+: màn hình ngoài gọn gàng dùng thanh dọc bên phải cùng tiêu đề căn giữa chuẩn gốc; khi mở phẳng lập tức chuyển sang không gian làm việc hai cột tỷ lệ `342pt` với thanh tiêu đề ngang thống nhất; ở **tư thế Book 90°**, vạch chia hai cột tự khớp chính xác vào nếp gấp vật lý qua `ReservedRegion (.division)`, đồng thời `ChatSessionStore` bảo toàn luồng tin nhắn, bản nháp và vị trí cuộn mượt mà qua mọi thao tác gập, mở và xoay màn hình.

<p align="center">
  <img src="images/vi/duo_showcase.jpg" alt="Multigravity cho iPhone Duo — Màn hình ngoài & Tư thế Book khớp nếp gấp" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/vi/duo_01_inner_workflow.jpg" alt="iPhone Duo mở phẳng hai cột với Sub-Agents song song" /><br/><b>Mở hai cột · Sub-Agents</b><br/><sub>Thanh bên 342pt + thanh trên hợp nhất: theo dõi toàn phiên & hạn mức 5g cùng lúc</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/vi/duo_02_inner_mermaid.jpg" alt="iPhone Duo mở phẳng duyệt sơ đồ Mermaid ngoại tuyến" /><br/><b>Mở hai cột · Sơ đồ Mermaid</b><br/><sub>Duyệt sơ đồ kiến trúc Mermaid nền tối & chỉ số trên màn rộng, chạm Thực thi ngay</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/vi/duo_03_inner_step_plan.jpg" alt="iPhone Duo mở phẳng thẻ Kế hoạch bước & Đồng hồ tập trung" /><br/><b>Mở hai cột · Kế hoạch bước</b><br/><sub>Danh sách bước trực tiếp chuẩn desktop, bộ đếm thời gian & tác vụ nền song song</sub></td>
  </tr>
</table>

---

## ✨ Tính năng nổi bật

### 1. Truyền phát thời gian thực đồng nhất, Launchpad & Bộ trợ lý AI trên mọi nền tảng
- **Phủ 4 bề mặt, Giao diện gốc 20 ngôn ngữ & Đa Gateway tách biệt**: **iOS** gốc (SwiftUI / Swift 6, hỗ trợ màn hình gập **iPhone Duo** & Thao tác nhanh Màn hình chính), **Android** gốc (Jetpack Compose Material 3), **PWA Web** nhúng không cần build và **Bàn làm việc Desktop (`/`)** — tự động nhận diện **20 ngôn ngữ (Tiếng Việt / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)** với fallback Tiếng Anh sạch sẽ, **chuyển đổi đa máy chủ tách biệt** (vuốt ngang tiêu đề, bộ chọn trượt giữa màn hình & cảnh báo phê duyệt máy chủ nền) và **tự cập nhật gateway `mgy` từ xa một chạm** trong **Cài đặt → Giới thiệu → Cập nhật máy chủ**.
- **Launchpad Trò chuyện mới 2 trạng thái & Đồng bộ mô hình theo tài khoản**: Chuyển mượt giữa chế độ Tập trung gọn và Khám phá mở rộng với lệnh gạch chéo ghim sẵn, mẫu prompt, trình chạy workflow và lối tắt đồng bộ đa thiết bị; đồng bộ **mô hình chính & phụ riêng theo từng tài khoản** trên mọi thiết bị.
- **Bộ Trợ lý AI (AI Assist Suite)**: Vận hành không trạng thái qua Antigravity RPC cục bộ (không tạo thêm phiên dư, đồng bộ công tắc đa thiết bị), hỗ trợ **API key tùy chỉnh, danh mục provider gateway và chọn `/models` từ xa trực tiếp**: **Dịch thông minh** (tự dịch tiêu đề, mục lục dàn ý, **dịch lười khi mở rộng bước/suy luận tránh bùng nổ token**, Live Focus & iOS Live Activities), **Gợi ý Prompt tiếp theo** (thẻ nội tuyến chạm để điền và giữ 1,2 giây kèm thanh tiến độ để gửi ngay) và **Khôi phục ngữ cảnh sau `/compact`** (hook `PreInvocation` cục bộ gọn nhẹ).
- **Thẻ Kế hoạch bước chuẩn Desktop, KaTeX ngoại tuyến & Trình soạn thảo toàn màn hình theo nhu cầu**: **Thẻ Kế hoạch bước** gốc, dòng tiến độ `Working` mở rộng được, **trình soạn thảo toàn màn hình không làm mất nội dung đang nhập**, **chế độ sắp xếp hội thoại**, **tạm dừng tự cuộn khi cuộn tay**, **Dàn ý toàn phiên, bộ đệm đĩa cửa sổ cuối** và giải mã luồng trajectory >64 MiB; tô màu cú pháp 180+ ngôn ngữ, code diff chi tiết từng từ, **kết xuất toán học KaTeX ngoại tuyến (kèm `mhchem` & phông chữ nhúng)**, tự sửa Mermaid, **xem trước ảnh HD hai cấp**, **thẻ xem trước HTML tương tác**, **MCP Apps (`ui://`) / Generative UI** theo chủ đề và xem trước PDF tải lười.

### 2. Phê duyệt trọng yếu, Tương thích toàn diện Antigravity 2.36.0 & Phối hợp mô hình
- **Thẻ quyết định tương tác, Quyền theo từng hội thoại & Xem trước Diff rủi ro cao**: Hỗ trợ đầy đủ `ask_question` chọn đơn & **chọn nhiều**, phê duyệt lệnh rủi ro cao kèm tiêu đề tóm tắt & diff thu gọn được, **ghim phê duyệt Hộp thư đến Agent**, phê duyệt ghi theo phạm vi, **ghi đè chế độ quyền riêng từng hội thoại** (`Review` / `Auto` / `Turbo`), thu hồi quyền plugin và ủy quyền workspace một chạm.
- **Đầy đủ tính năng Antigravity 2.36.0**: Hỗ trợ gốc **Gemini 4 Neon** (mức suy luận `XHigh`), **Orchestrator (Neon / Carbon / Argon)** nhóm menu con, Hydrogen, Carbon và Claude 5.5 kèm hạn mức nhóm trực tiếp; bổ sung **Xem trực tiếp Trình duyệt & tiếp quản cảm ứng**, **quản lý máy chủ SSH từ xa**, **khám phá Marketplace & hoàn tất OAuth Plugin/MCP**, tìm kiếm tệp/mã nguồn workspace, ảnh chụp artifact, Worktree PR và tự nhận diện chuyển tiếp giọng nói `agy CLI`.
- **Phê duyệt Kế hoạch, Ngăn nhánh `/btw`, Đa lệnh gạch chéo & Lưu trữ**: Chạm `Thực thi` (`Proceed`) chạy ngay, **lưu trữ hội thoại**, rẽ nhánh Fork/Worktree, hoàn tác mã nguồn và chạy **nhiều lệnh `/slash` theo thứ tự** trong một tin nhắn; **ngăn nhánh `/btw` thiết kế lại kèm xương sống cây** chèn một chạm về luồng chính và chạm xem trước thẻ `/skill`.

### 3. Luồng Đa Tác Tử, Bảng Swarm, Terminal & Tự động hóa
- **Vòng đời Workflow động (`run_workflow`)**: Khởi chạy nhanh từ mẫu dựng sẵn; chặn kịch bản điều phối Python bằng thẻ phê duyệt bảo mật; trực quan hóa từng giai đoạn pipeline, lưới sub-agent chạy song song hiển thị **mô hình thực chạy** của từng agent, nhật ký terminal và artifact JSON có cấu trúc. Chạm thanh trạng thái sub-agent đang chạy để nhảy thẳng vào chi tiết.
- **Bảng Swarm & Terminal trực tiếp**: Bảng cộng tác Swarm (`/swarm`) chuẩn desktop có phân trang, **danh sách Markdown lồng nhau đầy đủ & nút nổi cuộn xuống cuối**, cùng **phiên Swarm đang chạy nổi lên đầu với huy hiệu ong pixel động**; luồng terminal PTY WebSocket gốc, bật/tắt MCP Server động, quản lý Agent Memories CRUD và điều khiển browser sub-agent.
- **Tự động hóa đồng bộ Desktop & Trung tâm Tác vụ toàn cục**: Tạo tác vụ tự động qua **Tạo bằng Prompt** hoặc trình chỉnh cron trên mọi nền tảng (mặc định thu gọn bong bóng prompt định kỳ, chạm để mở rộng, sao lưu quét cục bộ ngoại tuyến và nút "Chạy ngay"); giám sát toàn bộ tác vụ nền kèm theo dõi log terminal trực tiếp.

### 4. Giọng nói thời gian thực song công & Tương tác đa phương thức
- **Gọi thoại thời gian thực, Đọc chính tả & Đọc câu trả lời**: Hỗ trợ đầy đủ giao thức giọng nói song công thời gian thực của Antigravity trên mọi nền tảng (iOS tích hợp khử vọng âm phần cứng AEC); đọc chính tả dạng luồng, đọc to câu trả lời, phụ đề trực tiếp, ngắt lời tự nhiên và chỉnh tốc độ phát.
- **Đầu vào đa phương thức & Artifact**: Hỗ trợ nhắc ngữ cảnh `@`, bộ chọn album **vuốt để chọn nhiều & tự cuộn mép**, tải lên âm thanh/video (`≤200MB`, gồm cả tệp thoại `.amr`) và tệp thông thường (`≤50MB`) qua **luồng E2EE `req-bin2` có tiến độ thực & thử lại bất biến**; **giải nén ZIP lịch sử chat WeChat thông minh, đệm ngoại tuyến & hiển thị kiểu chữ gốc**; chọn văn bản tự do thống nhất; quét tài liệu iOS; tạo ảnh AI; và xuất poster ảnh dài một chạm với 7 chủ đề tinh tuyển (Solarized Light, Nord, v.v.).

### 5. Phân rã Ngữ cảnh & Bảng điều khiển Hạn mức
- **Phân rã Ngữ cảnh thời gian thực, Tóm tắt Token & Thông lượng**: Thanh trên cùng hiển thị vòng tỷ lệ ngữ cảnh trực tiếp, **phân rã ngữ cảnh với Top 3 bước tiêu thụ nhiều nhất có thể chạm để nhảy tới**, tóm tắt token phiên, gợi ý ngưỡng nén và tốc độ `TTFT / TPS`, kèm thẻ cứu trợ `/compact` một chạm khi tiệm cận giới hạn.
- **Làm mới hạn mức an toàn, Thẻ đặt lại dự trữ, Trứng phục sinh Sách kinh điển & Biểu đồ Token trượt ngang**: Theo dõi thời gian thực hạn mức Claude / Gemini (5 giờ & Tuần) và Argon kèm **Thẻ đặt lại hạn mức dự trữ** chỉ đọc; tài khoản chính đọc trực tiếp từ LS cục bộ, tài khoản dự phòng không thăm dò nền mà **làm mới lười 10 phút theo yêu cầu** qua WebSocket cục bộ **Cockpit Tools v1.5+**. Hỗ trợ **chuyển đổi thủ công giữa các tài khoản của chính bạn** (không có account pooling tự động), ước tính chi phí/hạn mức động, **băng chuyền Lịch sử Token 3 góc nhìn**, **Trứng phục sinh Sách kinh điển đa ngôn ngữ** và xuất poster báo cáo WYSIWYG.
- **Bộ Widget Hạn mức & Phiên hoạt động đủ kích cỡ + CarPlay Live Activities (iOS)**: Bộ WidgetKit đầy đủ gồm `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) và **`AgentStatusWidget` (Phiên hoạt động `Small`–`Large`)** trên iPhone, iPad, StandBy, Widget CarPlay iOS 26 và macOS Desktop — hiển thị số dư 5 giờ/7 ngày, đếm ngược đặt lại từng giây, làm mới một chạm; CarPlay Dashboard và Apple Watch Smart Stack hiển thị bước thực thi 2 dòng độ tương phản cao cùng cảnh báo phê duyệt.

### 6. Chu trình Kỹ thuật Di động & Hệ sinh thái Phần cứng
- **Quản lý Mã nguồn & Workspace**: Lọc nhanh dự án/cuộc trò chuyện ngay danh sách chính, tạo workspace cục bộ, **clone kho GitHub thiết kế mới có chọn thư mục cục bộ, tạo thư mục, tiến độ bất đồng bộ & tự đăng ký**, tìm kiếm toàn văn tức thì qua SQLite FTS5, xuất Markdown, xem diff `Changes`, `git status` đệm tốc độ cao + `Commit & Push` và quản lý nhánh gốc. Danh sách hội thoại và bong bóng chat tự động hiển thị **thẻ trạng thái GitHub PR thời gian thực & cửa sổ chi tiết**, cùng lệnh `/slash`, Hướng dẫn cử chỉ và bảng sức khỏe MCP/skill.
- **Con trỏ xuyên thiết bị & Phụ kiện vật lý**: Động cơ con trỏ Follow-Me điều phối thông minh phiên đang hoạt động giữa máy tính và điện thoại. Tích hợp phần cứng qua `integrations/yoooclaw/` cho phép nút nhấn-để-nói đeo tay truyền giọng nói thẳng vào phiên đang mở.

### 7. E2EE không biết dữ liệu, Cụm Relay đa vùng & Thông báo đẩy bảo mật
- **Tên miền phụ riêng cố định, Cụm Relay E2EE đa vùng & SSO không cần ghép lại**: Kết nối sẵn tới cụm relay E2EE đa máy chủ không biết dữ liệu mà không cần `cloudflared` (đo RTT đa mẫu có tính mất gói, ghim nút chống nhảy, dò nhanh khi máy thức dậy, tự chuyển dự phòng), cấp **tên miền phụ cố định (`https://<8hex>.multigravity.app`) truy cập trực tiếp Bàn làm việc Desktop trên PC** kèm SSO tập trung & tự hồi phục 503 khi đổi nút; hỗ trợ thêm **[Tự vận hành Relay (BYO-Relay)](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Trực tiếp](docs/ipv6_direct_guide_en.md)**, LAN Wi-Fi và Tailscale.
- **Thông báo đẩy 20 ngôn ngữ theo từng thiết bị, Bảo mật Live Activity 3 chế độ, Phê duyệt Màn hình khóa & Bảo vệ toàn bộ 5 nhóm hạn mức**: **iOS APNs, Phê duyệt nhanh Màn hình khóa & Live Activities** (giảm tần suất APNs thường 30 giây và **3 chế độ bảo mật tóm tắt Live Activity: Hiện tất cả / Ẩn khi khóa / Ẩn tất cả**) cùng **Android FCM**, tự bản địa hóa **theo từng thiết bị ghép nối** bằng **20 ngôn ngữ (Tiếng Việt / English / 简体中文 / 繁體中文 / 日本語 / Türkçe / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)**; hỗ trợ **ẩn nội dung thông báo (`MGY_PUSH_REDACT`)**, tùy chỉnh nhận thông báo, cảnh báo tác vụ treo, tự xóa thông báo đã xử lý trên máy tính và chống máy chủ tự ngủ khi tác vụ đang chạy.
- **E2EE v2 không biết dữ liệu & Bảo mật ưu tiên cục bộ**: Triển khai **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM chống phát lại & bảo vệ thứ tự khung WebSocket), ép buộc E2EE và từ chối tuyệt đối văn bản thuần qua relay (`HTTP 426`), lưu trữ qua Keychain / EncryptedSharedPreferences, danh sách chặn đường dẫn nhạy cảm và giới hạn tốc độ WebSocket.

---

## 🏛️ Tổng quan kiến trúc

```text
Ứng dụng Di động (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go Gateway ──▶ Antigravity Core (language_server)
```

| Tầng | Thành phần cốt lõi | Mô tả |
| :--- | :--- | :--- |
| **Ứng dụng khách** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Giao diện hội thoại đầy đủ, truyền tải E2EE trong suốt, gọi thoại, bảng workflow, kiểm toán hạn mức & token |
| **Gateway cục bộ (`mgy`)** | Một tệp nhị phân Go (`cmd/gateway` / `internal/`) | Tự khám phá & tự hồi phục tiến trình, proxy E2EE relay/WS/ConnectRPC, tìm kiếm FTS5, động cơ hạn mức & thông báo |
| **Từ xa & Phần cứng** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Cụm relay E2EE đa vùng, dự phòng Cloudflare tự động, dò độ trễ đồng thời, cầu nối giọng nói phần cứng đeo tay |

---

## 🛠️ Lệnh CLI & Cấu hình

```bash
mgy                  # Khởi chạy gateway foreground và in mã QR ghép nối (Tiếng Việt: mgy --lang vi)
mgy service install  # Đăng ký dịch vụ nền tự khởi động (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Xem trạng thái & nhật ký dịch vụ (hỗ trợ start / stop / restart / logs -f / uninstall)
mgy update           # Kiểm tra & tự cập nhật mgy gateway (hỗ trợ chỉ định bản, vd: mgy update v1.3.9)
mgy pair             # Tạo mã QR ghép nối mới (hỗ trợ -copy / -uri / -hub cho mã Hub 6 ký tự)
mgy hub              # Khởi chạy Hub đa máy chủ (tự quét máy chủ mgy trong LAN; hỗ trợ -headless)
mgy hub pair <name>  # Ghép nối máy chủ mgy trong LAN bằng mã xác nhận 6 ký tự
mgy cockpit          # Cấu hình dịch vụ báo cáo Cockpit và access token
mgy cloudflare       # Cấu hình đường hầm Cloudflare (bí danh: mgy cf)
mgy list             # Liệt kê các thiết bị đã ghép nối
mgy clear all        # Thu hồi toàn bộ thiết bị đã ghép nối (hoặc: mgy clear <dev_id>)
mgy help             # Hiển thị toàn bộ lệnh và tùy chọn khởi chạy
```

- **Đường dẫn cấu hình mặc định**: `~/.multigravity/.env` (tự động di chuyển từ `~/.antigravity-mobile/` cũ).
- **Biến môi trường cốt lõi**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` chống ngủ máy trong lúc chạy tác vụ), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms` tự nhận diện), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Tài liệu nâng cao**: Xem [Trung tâm Tài liệu](docs/README.md) — gồm [Hướng dẫn tích hợp Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Hướng dẫn tự vận hành Relay (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Hướng dẫn IPv6 Trực tiếp](docs/ipv6_direct_guide_en.md), [Hướng dẫn Hub đa máy chủ](docs/hub_guide_en.md), [Hướng dẫn Cài đặt & Vận hành](docs/installation_and_testing_guide_en.md), [Hướng dẫn Build iOS](docs/ios_build_guide_en.md) và [Ghi chú tích hợp RPC `language_server`](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Gỡ cài đặt hoàn toàn Gateway & dọn cấu hình</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Hỗ trợ `--keep-config` để giữ cấu hình hoặc `--keep-cf` để giữ công cụ Cloudflare)*
</details>

---

## 💻 Biên dịch từ mã nguồn

```bash
make build          # Biên dịch bin/mgy
make run            # Chạy bản thử nghiệm cục bộ
make install-local  # Cài đặt tệp nhị phân vào ~/.local/bin/mgy
make test           # Chạy toàn bộ unit test và integration test Go
```

---

## ⚖️ So sánh các cách dùng Google Antigravity trên điện thoại

| Khả năng | Antigravity Mobile & Web chính thức | Điều khiển màn hình từ xa (RDP / RustDesk / VNC) | Công cụ bọc Đa-Agent bên thứ ba | **Multigravity (Ứng dụng gốc cục bộ · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **HĐH, Thiết bị & Khu vực** | Bắt buộc iOS 26+ / Android 14+ (không hỗ trợ tablet Android Wi-Fi); trừ EEA, Anh, Thụy Sĩ & Gemini Enterprise | Trình xem màn hình chung | Giao diện bọc tách biệt (tùy hãng) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (điện thoại & tablet, Google Play & APK ký sẵn) & Web; dùng toàn cầu gồm EEA/UK/Enterprise** |
| **Ngôn ngữ & AI Assist** | Chỉ giao diện tiếng Anh | Phản chiếu giao diện máy tính | Tùy nhà cung cấp | **20 ngôn ngữ gốc (có Tiếng Việt) cho UI & thông báo + AI Assist dịch lười & gợi ý lệnh tiếp theo** |
| **Phê duyệt màn hình khóa & Dynamic Island** | Thông báo đẩy ẩn chi tiết; không có Dynamic Island, Live Activities hay widget màn hình chính | Không (phải mở trình xem màn hình) | Hạn chế / tùy nền tảng | **Phê duyệt APNs 1 chạm ngoài màn hình khóa, Dynamic Island trực tiếp, Live Activities, CarPlay & watchOS độc lập (`v1.3.9`)** |
| **Hạn mức 5g/7 ngày, Cache & Đa tài khoản** | Không có widget hạn mức 5g/tuần, biểu đồ nhiệt token hay chuyển đổi nhiều tài khoản | Chỉ xem trên màn hình PC | Thường thiếu đồng bộ hạn mức Antigravity | **Đồng hồ 5 nhóm 5g/7 ngày, widget gốc iOS/Android, bản đồ nhiệt 20 tuần, phân tích Ngữ cảnh & chuyển nhanh nhiều tài khoản** |
| **Công cụ Workbench nâng cao** | Không có PTY terminal, Git Commit/Push, Fork/Hoàn tác, Live Voice, `/btw`, hay tải lên âm thanh/video/ZIP | GUI máy tính đầy đủ (phải phóng to thu nhỏ) | Thay thế hoặc bọc harness / MCP / skills | **PTY terminal, Git Commit & Push, Hoàn tác/Fork, gọi thoại song công, ngăn `/btw`, Automations, tải 200MB media/ZIP & `/swarm` Hive** |
| **Kiến trúc, Đám mây vs Cục bộ & Quyền riêng tư** | Mã nguồn đóng, relay đám mây Google & WebRTC; có Remote Agents đám mây chạy khi tắt máy (Workspace mặc định tắt) | Cần giữ phiên đồ họa & relay hãng | Phụ thuộc API / backend bên thứ ba | **ConnectRPC tự host (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) không lộ token OAuth; giữ ghép nối khi đổi tài khoản PC, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) & Hub** |
| **Giấy phép, Chi phí & Dùng thử ngoại tuyến** | Miễn phí (cần tài khoản Google); mã nguồn đóng | Miễn phí / Trả phí | Miễn phí / Thuê bao | **Miễn phí 100% & mã nguồn mở MIT, không theo dõi, không khóa tính năng, có Chế độ Demo ngoại tuyến 5 giây** |

## ❓ Câu hỏi thường gặp (FAQ)

- **Google đã ra mắt ứng dụng Antigravity Mobile chính thức — tại sao nên chọn Multigravity (hoặc dùng song song cả hai)?**  
  Google đã phát hành **Antigravity Mobile** chính thức vào tháng 12/2026 (`iOS 26+` / `Android 14+`), rất tiện nếu bạn chủ yếu chạy **Remote Agents** trên đám mây Google khi gập laptop. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/vi.html](https://multigravity.app/vi.html)) bổ trợ hoàn hảo và không xung đột như một **bàn làm việc di động mã nguồn mở MIT 100% miễn phí, ưu tiên cục bộ**, dành cho khi bạn cần: dùng tại **EEA / Anh / Thụy Sĩ**, **Gemini Enterprise** hoặc Workspace bị khóa remote; hỗ trợ **iOS 17–25**, **Android 8–13**, **máy tính bảng Android** hoặc cài qua [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 khu vực) hay APK ký sẵn; **20 ngôn ngữ gốc (có Tiếng Việt, tiếng Nhật & tiếng Do Thái)** & dịch tự động AI; **Dynamic Island phê duyệt 1 chạm**, Live Activities và **widget hạn mức 5g/7 ngày cho iOS & Android**; **PTY terminal, Git Commit & Push, hoàn tác mã, thoại song công, `/btw` và tải 200MB media/ZIP** trên điện thoại; hoặc **E2EE không biết trước** qua LAN, Tailscale, IPv6 hay relay tự dựng. *(Lưu ý: app "Antigravity" khác trên cửa hàng là phần mềm drone không liên quan.)*
- **Multigravity khác gì với `multigravity-pro` hay các wrapper bên thứ ba như T3 Code?**  
  Multigravity hoàn toàn là **ứng dụng đồng hành di động & điều khiển từ xa** (CLI `mgy`, trang chủ [multigravity.app/vi.html](https://multigravity.app/vi.html)) dành cho Antigravity IDE/CLI cục bộ chính thức của bạn — **không phải** trình khởi chạy đa hồ sơ desktop (`multigravity-pro`) và **không phải** coding harness bên thứ ba. Mọi lời gọi mô hình, skill, MCP server và worker `/swarm` đều chạy nguyên bản trên Antigravity chính thức tại máy bạn.
- **Multigravity có tải mã nguồn hay thông tin đăng nhập Google của tôi lên đám mây bên thứ ba không?**  
  Không. Multigravity không trích xuất token xác thực Google và không proxy Google API. Toàn bộ hội thoại, code diff và tệp đính kèm chỉ truyền trực tiếp giữa điện thoại của bạn và gateway `mgy` chạy trên máy tính cá nhân. Đường truyền relay từ xa bắt buộc mã hóa đầu-cuối (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; từ chối văn bản thuần bằng HTTP 426). Relay đẩy APNs tùy chọn (`push.multigravity.app`) hoàn toàn không trạng thái và không lưu cơ sở dữ liệu hay nhật ký tin nhắn.
- **Tôi có thể dùng thử Multigravity trước khi cài gateway máy tính không?**  
  Có. Cả bản phát hành chính thức trên **[iOS App Store](https://apps.apple.com/app/id6835508934)** và **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** đều tích hợp sẵn **Chế độ Demo ngoại tuyến** không cần cấu hình, giúp bạn khám phá giao diện chat, thẻ phê duyệt, tổ ong `/swarm`, sơ đồ Mermaid và bảng hạn mức/token ngay lập tức trước khi ghép nối.

---

<a id="community-ecosystem"></a>
## 🧩 Hệ sinh thái cộng đồng

Bên cạnh gateway CLI `mgy` gọn nhẹ chính thức, các lập trình viên cộng đồng cũng xây dựng các công cụ đồng hành mã nguồn mở độc lập dựa trên [giao thức CLI v1 `--json`](docs/cli_json_contract.md) chính thức:

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (bởi [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Giới thiệu #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Ứng dụng giao diện đồ họa & khay hệ thống gọn nhẹ cho gateway `mgy` chính thức (Tauri v2 + Rust + React), tái sử dụng nguyên vẹn tệp thực thi `mgy` và thư mục dữ liệu `~/.multigravity` mà không chỉnh sửa lõi gateway. Hỗ trợ chạy nền ở khay hệ thống (tự giải phóng WebView khi đóng cửa sổ), quản lý tiến trình không cửa sổ đen kèm chống tiến trình mồ côi, tiếp quản một chạm tiến trình ngoài/dịch vụ nền, ghép nối mã QR sắc nét kèm trạng thái trực tiếp, thu hồi thiết bị trực tuyến/ngoại tuyến, nhật ký trực tiếp đã che thông tin nhạy cảm, trình chỉnh sửa `.env` trực quan theo danh sách trắng, tải `mgy` một chạm (xác thực SHA-256), tăng tốc proxy/mirror và hỗ trợ đủ **20 ngôn ngữ** cho giao diện lẫn khay hệ thống đồng bộ với `mgy` (gồm bố cục RTL cho tiếng Ả Rập/Do Thái). Có sẵn gói cài đặt cho **Windows (x64)** (installer & portable), **macOS (Apple Silicon)** (`.dmg`) và **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Các dự án trên do cộng đồng duy trì độc lập và không phải bản phát hành chính thức của kho mã này. Mọi báo lỗi hoặc góp ý tính năng vui lòng gửi Issue trực tiếp tại kho dự án tương ứng.

---

<a id="telegram-group"></a>
## 💬 Cộng đồng & Góp ý

### ✈️ Nhóm Telegram (Toàn cầu · EN / VI / JP)

Tham gia nhóm Telegram chính thức **[t.me/mgyapp](https://t.me/mgyapp)** để báo lỗi, đề xuất tính năng, thảo luận và cập nhật phiên bản mới — chào đón mọi người dùng toàn cầu!

<a id="wechat-group"></a>
### 💬 Nhóm người dùng WeChat

Ưu tiên quét mã QR bên dưới bằng WeChat để kết bạn và ghi chú **`mgy`** khi gửi lời mời để được mời vào **Nhóm người dùng WeChat mgy**. Nếu không thể kết bạn tài khoản này, hãy mở mã QR dự phòng bên dưới:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Mã QR nhóm WeChat Multigravity (ghi chú mgy để vào nhóm)" width="260" />
</p>

<details>
  <summary>Không thể kết bạn? Xem mã QR WeChat dự phòng</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Mã QR WeChat dự phòng Multigravity (ghi chú mgy để vào nhóm)" width="260" /><br/>
    <sub>Nếu không thể kết bạn tài khoản phía trên, hãy quét mã QR dự phòng này và ghi chú <b>mgy</b> khi gửi lời mời.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Ủng hộ & Tài trợ

**Multigravity** hoàn toàn miễn phí, mã nguồn mở, không quảng cáo và không khóa tính năng cốt lõi. Nếu dự án giúp bạn tiết kiệm thời gian mỗi ngày, bạn có thể mời tác giả một tách cà phê qua **Ko-fi** (PayPal / Visa / Mastercard, 0% phí nền tảng) hoặc **Afdian** (WeChat Pay / Alipay) — toàn bộ khoản ủng hộ được dùng trực tiếp để duy trì hạ tầng vận hành:

- 🌐 **Cụm relay E2EE không biết dữ liệu đa vùng toàn cầu (`mgy-relay`)** & băng thông VPS
- 🔔 **Relay thông báo đẩy APNs**, hạ tầng Cloudflare & tên miền trang chủ
- 🍎 **Phí thành viên Apple Developer Program hằng năm** (duy trì phân phối chính thức trên iOS App Store & TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Ủng hộ Multigravity trên Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logo=afdian&logoColor=white" alt="Ủng hộ Multigravity trên Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Lời cảm ơn

Hành trình của Multigravity từ tia lửa ý tưởng ban đầu đến một ứng dụng đồng hành đa nền tảng hoàn chỉnh sẽ không thể thành hiện thực nếu thiếu nguồn cảm hứng, sự đồng hành và đóng góp của các cộng đồng cùng những người bạn sau:

- **[@k7airos](https://github.com/k7airos) (A Khang / Akang · Người sáng lập cộng đồng «Zaozao Jishi / 早早集市»)**: Cảm ơn anh đã xây dựng và nuôi dưỡng cộng đồng công nghệ nơi Multigravity khởi nguồn vào tháng 9/2026 — từ nguyên mẫu gốc đầu tiên, lần phát hành mã nguồn mở đầu tiên cho đến những người thử nghiệm sớm nhất và các cuộc trao đổi sôi nổi về giải pháp kết nối mạng từ xa. A Khang cũng chính là người gửi Pull Request cộng đồng đầu tiên của kho mã nguồn này ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), khắc phục lỗi tự động chuyển sang điểm cuối Tailscale/VPN khi dùng mạng di động trên iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Người ủng hộ và thử nghiệm nòng cốt từ giai đoạn đầu, đóng góp ý tưởng thiết kế cốt lõi cho mã hóa đầu cuối E2EE của thông báo đẩy và trung tâm hợp nhất đa nút (`mgy hub`), đồng thời tham gia đánh giá chuyên sâu về kiến trúc và ranh giới bảo mật của Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Người ủng hộ và đồng xây dựng nòng cốt từ giai đoạn đầu (đóng góp liên tục từ PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), thực hiện nhiều phân tích lỗi thực tế chuyên sâu đa nền tảng ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) và dẫn dắt hàng loạt cải tiến quan trọng về tính năng lẫn độ ổn định — bao gồm xử lý triệt để tình trạng giật lag khi gõ ở hội thoại dài trên iOS, nâng cấp Post-Compact Rehydration kèm bộ lọc phạm vi theo dự án, trình xem/công tắc chỉ đọc Lifecycle Hooks, cùng đồng bộ quyền thông báo iOS và xử lý thẻ zombie Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), v.v.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Người ủng hộ và thử nghiệm nòng cốt từ giai đoạn đầu, đồng hành xử lý sự cố thực tế ngay từ tháng 11/2026 — sửa lỗi văng tab Plugin trên di động và bổ sung tương thích chỉ mục tài khoản SQLite của Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — đồng thời tiếp tục gia cố độ tin cậy tầng backend qua loạt bản sửa về data race của Hub và chuyển dịch IP nút, sắp xếp thăm dò Relay, tính nhất quán cache bảng hạn mức, phát hiện phiên bản chết trong Inspector và xoay vòng nhật ký trên Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Bạch Nha / Baiya)**: Cộng tác viên mã nguồn mở nòng cốt với nhiều đóng góp lớn trên toàn hệ thống, đặc biệt trong việc trau chuốt **trải nghiệm giao diện và chi tiết tương tác ở frontend iOS** — bao gồm khung soạn thảo toàn màn hình tại chỗ hiệu ứng kính mờ, gợi ý `@` theo đúng vị trí con trỏ, cơ chế chống bấm nhầm dừng ngay sau khi gửi, sửa lỗi nút cuộn xuống cuối trang, ghi đè chế độ quyền riêng cho từng cuộc hội thoại, dịch theo yêu cầu các bước/suy luận khi mở rộng, vuốt trái 120Hz xem mốc thời gian từng giây và thời lượng phản hồi AI, kéo-thả sắp xếp hội thoại, đảm bảo tương thích ngược iOS 18+, tối ưu hiển thị `@Observable` và tham số hóa bản build tự ký — đồng thời đóng góp sâu rộng vào bộ đồng bộ bản nháp xuyên thiết bị (Roaming Drafts), hỗ trợ API tùy chỉnh cho AI Assist, bản địa hóa Desktop/Web cũng như gia cố đồng thời, bảo mật và hiệu năng cho Go gateway.

Chúng tôi cũng xin gửi lời cảm ơn chân thành đến **[tất cả cộng tác viên mã nguồn mở](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** đã gửi Pull Request, báo cáo lỗi, hoàn thiện tài liệu đa ngôn ngữ và chia sẻ góp ý trong cộng đồng — mỗi đóng góp đều giúp Multigravity ngày càng tốt hơn.

---

## 📄 Giấy phép

Dự án được phát hành theo [Giấy phép MIT](LICENSE). Rất hoan nghênh mọi Issue và Pull Request!
