# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <b>Tiếng Việt</b> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Tiếp tục công việc với Antigravity ngay cả khi rời bàn làm việc.**

Multigravity là ứng dụng đồng hành mã nguồn mở, độc lập với Google, được phát hành theo giấy phép MIT. Xem thay đổi mã trên điện thoại, duyệt lệnh từ màn hình khóa hoặc Apple Watch và theo dõi hạn mức 5 giờ và hằng tuần qua tiện ích.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Bản ổn định v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/vi.html) · [Bộ tư liệu](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Chưa có máy chủ? Hãy thử chế độ demo ngoại tuyến trong ứng dụng.

<p align="center">
  <img src="images/vi/hero.jpg" alt="Multigravity — Ứng dụng di động gốc cho Google Antigravity" width="760" />
</p>

## ⚡ Bắt đầu nhanh

**1.** Giữ máy tính hoặc máy chủ trực tuyến, mở ứng dụng Antigravity trên máy tính và đăng nhập. Nếu không có giao diện đồ họa, hãy chạy máy chủ CLI. Chỉ mở giao diện `agy` là chưa đủ. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Chọn một cách cài đặt. Chạy `mgy` ở cửa sổ hiện tại và giữ cửa sổ mở. Nếu dịch vụ đã chạy, chuyển sang ghép nối.

- **Nhờ AI máy tính cài nhanh (Đề xuất)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Hãy đọc https://multigravity.app/install.md rồi cài đặt Multigravity (mgy) làm dịch vụ chạy nền trên máy này và hiển thị mã QR hoặc liên kết ghép nối cho tôi.
```

- macOS / Linux / Git Bash · [install.sh](scripts/install.sh)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

- Windows x64 · [PowerShell](scripts/install.ps1) / [ZIP](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

- Tùy chọn · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Tùy chọn · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Quét mã QR bằng ứng dụng hoặc mở địa chỉ do cổng kết nối hiển thị trong trình duyệt. Lần chạy đầu ở cửa sổ hiện tại sẽ hiện mã nếu chưa có thiết bị ghép nối. Nếu mã hết hạn, không hiện hoặc dịch vụ đã chạy, kiểm tra `mgy service status` rồi chạy `mgy pair` trên máy chủ.

Mở cuộc trò chuyện trên đúng máy chủ. Nếu danh sách trống, kiểm tra không gian làm việc, tài khoản và kết nối. Theo mặc định, mã chỉ dùng một lần trong 5 phút. Giữ kín mã QR và liên kết.

> Khi ghép nối, bạn không cần nhập mật khẩu Google trên điện thoại. Phiên qua máy chủ chuyển tiếp được mã hóa đầu cuối giữa thiết bị và cổng của bạn. [Bảo mật](SECURITY.md) · [Quyền riêng tư](PRIVACY.md)

## ✨ Tính năng nổi bật

Multigravity kết nối với không gian làm việc qua LAN, Tailscale, IPv6 hoặc máy chủ chuyển tiếp tự quản. Hỗ trợ dòng lệnh PTY, Git Commit / Push, thoại song công và Dynamic Island. Giao diện và thông báo có 20 ngôn ngữ.

https://github.com/user-attachments/assets/26c0cf0f-f66d-4965-bad3-ea58ad906f60

<details>
<summary>Ảnh màn hình</summary>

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

> Ảnh màn hình · Demo Mode · Antigravity 2.36.0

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

</details>

<details>
<summary>Tính năng khác</summary>

- **Launchpad Trò chuyện mới 2 trạng thái & Đồng bộ mô hình theo tài khoản**: Chuyển mượt giữa chế độ Tập trung gọn và Khám phá mở rộng với lệnh gạch chéo ghim sẵn, mẫu prompt, trình chạy workflow và lối tắt đồng bộ đa thiết bị; đồng bộ **mô hình chính & phụ riêng theo từng tài khoản** trên mọi thiết bị.
- **Thẻ Kế hoạch bước chuẩn Desktop, KaTeX ngoại tuyến & Trình soạn thảo toàn màn hình theo nhu cầu**: **Thẻ Kế hoạch bước** gốc, dòng tiến độ `Working` mở rộng được, **trình soạn thảo toàn màn hình không làm mất nội dung đang nhập**, **chế độ sắp xếp hội thoại**, **tạm dừng tự cuộn khi cuộn tay**, **Dàn ý toàn phiên, bộ đệm đĩa cửa sổ cuối** và giải mã luồng trajectory >64 MiB; tô màu cú pháp 180+ ngôn ngữ, code diff chi tiết từng từ, **kết xuất toán học KaTeX ngoại tuyến (kèm `mhchem` & phông chữ nhúng)**, tự sửa Mermaid, **xem trước ảnh HD hai cấp**, **thẻ xem trước HTML tương tác**, **MCP Apps (`ui://`) / Generative UI** theo chủ đề và xem trước PDF tải lười.
- **Thẻ quyết định tương tác, Quyền theo từng hội thoại & Xem trước Diff rủi ro cao**: Hỗ trợ đầy đủ `ask_question` chọn đơn & **chọn nhiều**, phê duyệt lệnh rủi ro cao kèm tiêu đề tóm tắt & diff thu gọn được, **ghim phê duyệt Hộp thư đến Agent**, phê duyệt ghi theo phạm vi, **ghi đè chế độ quyền riêng từng hội thoại** (`Review` / `Auto` / `Turbo`), thu hồi quyền plugin và ủy quyền workspace một chạm.
- **Phê duyệt Kế hoạch, Ngăn nhánh `/btw`, Đa lệnh gạch chéo & Lưu trữ**: Chạm `Thực thi` (`Proceed`) chạy ngay, **lưu trữ hội thoại**, rẽ nhánh Fork/Worktree, hoàn tác mã nguồn và chạy **nhiều lệnh `/slash` theo thứ tự** trong một tin nhắn; **ngăn nhánh `/btw` thiết kế lại kèm xương sống cây** chèn một chạm về luồng chính và chạm xem trước thẻ `/skill`.
- **Vòng đời Workflow động (`run_workflow`)**: Khởi chạy nhanh từ mẫu dựng sẵn; chặn kịch bản điều phối Python bằng thẻ phê duyệt bảo mật; trực quan hóa từng giai đoạn pipeline, lưới sub-agent chạy song song hiển thị **mô hình thực chạy** của từng agent, nhật ký terminal và artifact JSON có cấu trúc. Chạm thanh trạng thái sub-agent đang chạy để nhảy thẳng vào chi tiết.
- **Bảng Swarm & Terminal trực tiếp**: Bảng cộng tác Swarm (`/swarm`) chuẩn desktop có phân trang, **danh sách Markdown lồng nhau đầy đủ & nút nổi cuộn xuống cuối**, cùng **phiên Swarm đang chạy nổi lên đầu với huy hiệu ong pixel động**; luồng terminal PTY WebSocket gốc, bật/tắt MCP Server động, quản lý Agent Memories CRUD và điều khiển browser sub-agent.
- **Tự động hóa đồng bộ Desktop & Trung tâm Tác vụ toàn cục**: Tạo tác vụ tự động qua **Tạo bằng Prompt** hoặc trình chỉnh cron trên mọi nền tảng (mặc định thu gọn bong bóng prompt định kỳ, chạm để mở rộng, sao lưu quét cục bộ ngoại tuyến và nút "Chạy ngay"); giám sát toàn bộ tác vụ nền kèm theo dõi log terminal trực tiếp.
- **Gọi thoại thời gian thực, Đọc chính tả & Đọc câu trả lời**: Hỗ trợ đầy đủ giao thức giọng nói song công thời gian thực của Antigravity trên mọi nền tảng (iOS tích hợp khử vọng âm phần cứng AEC); đọc chính tả dạng luồng, đọc to câu trả lời, phụ đề trực tiếp, ngắt lời tự nhiên và chỉnh tốc độ phát.
- **Phân rã Ngữ cảnh thời gian thực, Tóm tắt Token & Thông lượng**: Thanh trên cùng hiển thị vòng tỷ lệ ngữ cảnh trực tiếp, **phân rã ngữ cảnh với Top 3 bước tiêu thụ nhiều nhất có thể chạm để nhảy tới**, tóm tắt token phiên, gợi ý ngưỡng nén và tốc độ `TTFT / TPS`, kèm thẻ cứu trợ `/compact` một chạm khi tiệm cận giới hạn.
- **Bộ Widget Hạn mức & Phiên hoạt động đủ kích cỡ + CarPlay Live Activities (iOS)**: Bộ WidgetKit đầy đủ gồm `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) và **`AgentStatusWidget` (Phiên hoạt động `Small`–`Large`)** trên iPhone, iPad, StandBy, Widget CarPlay iOS 26 và macOS Desktop — hiển thị số dư 5 giờ/7 ngày, đếm ngược đặt lại từng giây, làm mới một chạm; CarPlay Dashboard và Apple Watch Smart Stack hiển thị bước thực thi 2 dòng độ tương phản cao cùng cảnh báo phê duyệt.
- **Quản lý Mã nguồn & Workspace**: Lọc nhanh dự án/cuộc trò chuyện ngay danh sách chính, tạo workspace cục bộ, **clone kho GitHub thiết kế mới có chọn thư mục cục bộ, tạo thư mục, tiến độ bất đồng bộ & tự đăng ký**, tìm kiếm toàn văn tức thì qua SQLite FTS5, xuất Markdown, xem diff `Changes`, `git status` đệm tốc độ cao + `Commit & Push` và quản lý nhánh gốc. Danh sách hội thoại và bong bóng chat tự động hiển thị **thẻ trạng thái GitHub PR thời gian thực & cửa sổ chi tiết**, cùng lệnh `/slash`, Hướng dẫn cử chỉ và bảng sức khỏe MCP/skill.
- **Con trỏ xuyên thiết bị & Phụ kiện vật lý**: Động cơ con trỏ Follow-Me điều phối thông minh phiên đang hoạt động giữa máy tính và điện thoại. Tích hợp phần cứng qua `integrations/yoooclaw/` cho phép nút nhấn-để-nói đeo tay truyền giọng nói thẳng vào phiên đang mở.

</details>

## 📊 Multigravity: Widget Theo dõi Hạn mức Google Antigravity iOS & Android (5 Giờ & Hàng Tuần)

Multigravity tích hợp sẵn **tiện ích theo dõi hạn mức trên Màn hình chính và Màn hình khóa** cho cả **iOS** (`WidgetKit`: Inline, Circular, Rectangular, StandBy, iPad, CarPlay, Apple Watch) và **Android**:

- **Theo dõi trực tiếp hạn mức 5 giờ và hàng tuần:** Xem tỷ lệ còn lại của Gemini và Claude kèm đồng hồ đếm ngược đặt lại và kim tốc độ tiêu thụ ngay trên màn hình.
- **Cảnh báo chủ động:** Nhận thông báo đẩy khi sắp hết hạn mức (mặc định `≤20%` / `≤5%`) và thông báo đặt lại sớm bằng tiếng Việt.
- **Kiến trúc ưu tiên cục bộ:** Ở chế độ mặc định, cổng `mgy` kết nối trực tiếp tới Antigravity trên máy tính của bạn qua LAN, Tailscale, IPv6 hoặc relay mã hóa đầu cuối `mgy-e2ee-v1`, không cần đăng nhập Google trên điện thoại. [Hướng dẫn Tiện ích Hạn mức](https://multigravity.app/vi-quota-widget.html) · [Bảo mật & E2EE](https://multigravity.app/vi-security.html)

## 🔔 Multigravity: Phê duyệt Lệnh Màn hình khóa & Dynamic Island + Giám sát Google Antigravity `/swarm`

Theo dõi tác vụ đa tác nhân `/swarm` của Google Antigravity và phê duyệt lệnh terminal từ **iPhone, iPad, Apple Watch và Android** mà không cần mở VNC/RDP hay SSH/tmux:

- **Phê duyệt một chạm trên Màn hình khóa, Dynamic Island & Apple Watch:** Nhận thông báo đẩy APNs/FCM tức thì khi tác nhân cần duyệt lệnh hoặc thay đổi mã nguồn, xem nhanh diff và cho phép hoặc từ chối ngay cả khi ứng dụng chạy nền.
- **Giao diện tổ ong `/swarm` gốc (chia đôi màn hình trên iPad):** Xem trạng thái từng worker song song (`working`, `waiting`, `stopped`) cùng nhãn mô hình thực tế và chạm để xem chi tiết từng luồng.
- **Duy trì kết nối ổn định:** Host Sleep Guard ngăn máy tính ngủ khi đang chạy tác vụ, còn relay mã hóa `mgy-e2ee-v1` giữ phiên làm việc liền mạch giữa Wi-Fi và 5G. [Hướng dẫn `/swarm` & Phê duyệt Màn hình khóa](https://multigravity.app/vi-swarm-mobile.html) · [So sánh Ứng dụng Chính thức vs Multigravity](https://multigravity.app/vi-mobile-guide.html)

## ❓ Câu hỏi thường gặp (FAQ)

**Tắt máy tính có được không?**

Không gian làm việc cục bộ cần máy chủ trực tuyến. Google Remote Agents có thể tiếp tục chạy trên đám mây khi máy tính tắt. Google Remote Control dùng WebRTC mã hóa để kết nối trực tiếp hoặc qua máy chủ chuyển tiếp tới máy đang trực tuyến. [Remote Control](https://antigravity.google/docs/remote-control/)

**Có cần đăng nhập Google trên điện thoại không?**

Chỉ cần ghép nối với cổng của bạn. Tính năng chuyển tài khoản tùy chọn có thể đọc thông tin OAuth cục bộ, liên hệ Google để làm mới và khởi động lại Antigravity. Nhà cung cấp mô hình đã chọn có thể xử lý yêu cầu.

Nếu bật thông báo, dịch vụ chuyển tiếp xử lý nội dung trong thời gian ngắn trước khi Apple hoặc Google gửi đi. Mặc định chưa bật chế độ ẩn nghiêm ngặt. Đặt `MGY_PUSH_REDACT=1` hoặc tắt thông báo. AI bên ngoài và webhook nhận dữ liệu theo cấu hình. [Bảo mật](SECURITY.md) · [Quyền riêng tư](PRIVACY.md)

**Vì sao không tải được tệp 100 MiB khi ra ngoài?**

Kết nối trực tiếp mặc định cho phép 200 MiB mỗi tệp, có thể điều chỉnh. Qua máy chủ chuyển tiếp, giới hạn là 64 MiB hoặc mức thấp hơn đã đặt. Ứng dụng, định dạng tệp và dịch vụ đích có thể giới hạn thêm.

**Nên dùng phiên bản nào?**

Dùng bản ổn định hằng ngày. Xem tệp của từng đợt thử nghiệm trên trang Beta. Với iOS, ưu tiên TestFlight. Bản khả dụng tùy nhóm. [Bản ổn định](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Chỉ có thể tự ký nếu mục Assets của Beta liệt kê `*-unsigned.ipa`. Bản tự ký thiếu thông báo APNs chính thức và cập nhật Hoạt động trực tiếp từ xa.
- **Android** · Bản Google Play cập nhật qua cửa hàng, dùng trình chọn ảnh hệ thống và thông báo FCM tiêu chuẩn. Direct có cập nhật trong ứng dụng, trình chọn tích hợp và dịch vụ chạy trước dataSync. APK Beta thuộc Direct. Hai gói độc lập, chỉ cập nhật đè khi cùng kênh, chữ ký tương thích và mã phiên bản cho phép. Direct v1.2.6 trở về trước có chữ ký khác. Hãy sao lưu rồi gỡ và cài lại một lần.
- **Beta** · Tính năng làm nóng hạn mức 5 giờ mặc định tắt. Khi bật sẽ gửi yêu cầu có thể tiêu tốn hạn mức.

## Google Antigravity Mobile & Remote Control Chính thức vs Multigravity (iPhone & Android)

So sánh ứng dụng di động gốc. Khả năng truy cập còn tùy vào mạng, khu vực cửa hàng và chính sách tổ chức. · 2026-12-26

| Tiêu chí | Google Antigravity Mobile (Chính thức) | Multigravity (Miễn phí · MIT Gốc) |
| :--- | :--- | :--- |
| **Nền tảng & OS** | iOS / iPadOS 26+ · Android 14+ (điện thoại, máy gập, máy tính bảng; ngôn ngữ thiết bị) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 ngôn ngữ) |
| **Điều khiển từ xa & phê duyệt** | Duyệt lệnh, trả lời từ thông báo Android, diff, xem trước localhost, nhập giọng nói & Swarm; Remote Agents đám mây khi tắt máy | Duyệt một chạm trên màn hình khóa & Dynamic Island (APNs / FCM), Apple Watch 2 chạm, diff, localhost & `/swarm` Hive |
| **Hạn mức & công cụ cục bộ** | [Tổng quan Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widget hạn mức 5h/tuần (tài khoản hiện tại cục bộ, dự phòng làm mới khi cần, chuyển tự động mặc định tắt), hẹn giờ gửi, PTY, Git Commit / Push & Live Voice |
| **Kết nối & khu vực** | Google Cloud / WebRTC mã hóa; hạn chế ở EEA, Anh, Thụy Sĩ; chưa hỗ trợ Gemini Enterprise | Gateway cục bộ `mgy` qua LAN, Tailscale, IPv6 hoặc relay `mgy-e2ee-v1` / tự host; dùng được tại EEA, Anh, Thụy Sĩ & Enterprise ([So sánh đầy đủ](https://multigravity.app/vi-mobile-guide.html)) |

Ứng dụng di động của Google bị hạn chế ở EEA, Anh và Thụy Sĩ, chưa hỗ trợ Gemini Enterprise. Tài khoản Gemini Team và Workspace tính phí theo mức dùng đủ điều kiện có thể cần quản trị viên cho phép. Bản web có điều kiện riêng. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Lệnh CLI & Cấu hình

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Bản ổn định · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Cài đặt và xử lý sự cố](docs/installation_and_testing_guide_vi.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Với bản cài độc lập, `mgy update` chọn bản ổn định mới hơn, `mgy update --beta` chọn bản thử nghiệm. Beta mới hơn không tự hạ cấp. Đợi bản ổn định mới hoặc sao lưu và kiểm tra tính tương thích trước khi hạ cấp thủ công. Homebrew dùng `brew upgrade mgy`, WinGet dùng `winget upgrade GHSaiMo.Multigravity`.

<details>
<summary>Beta · Bash / PowerShell</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1 -Beta
```

</details>

<details>
<summary>🏛️ Tổng quan kiến trúc</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Chuyển tiếp mặc định không cần cấu hình cloudflared thủ công. Trình cài đặt có thể tải về để dự phòng.

```bash
mgy service install  # Đăng ký dịch vụ nền tự khởi động (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Xem trạng thái & nhật ký dịch vụ (hỗ trợ start / stop / restart / logs -f / uninstall)
mgy pair             # Tạo mã QR ghép nối mới (hỗ trợ -copy / -uri / -hub cho mã Hub 6 ký tự)
mgy hub              # Khởi chạy Hub đa máy chủ (tự quét máy chủ mgy trong LAN; hỗ trợ -headless)
mgy hub pair <name>  # Ghép nối máy chủ mgy trong LAN bằng mã xác nhận 6 ký tự
mgy cockpit          # Cấu hình dịch vụ báo cáo Cockpit và access token
mgy cloudflare       # Cấu hình đường hầm Cloudflare (bí danh: mgy cf)
mgy list             # Liệt kê các thiết bị đã ghép nối
mgy help             # Hiển thị toàn bộ lệnh và tùy chọn khởi chạy
```

- **Đường dẫn cấu hình mặc định**: `~/.multigravity/.env` (tự động di chuyển từ `~/.antigravity-mobile/` cũ).
- **Tài liệu nâng cao**: Xem [Trung tâm Tài liệu](docs/README.md) — gồm [Hướng dẫn tích hợp Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Hướng dẫn tự vận hành Relay (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Hướng dẫn IPv6 Trực tiếp](docs/ipv6_direct_guide_en.md), [Hướng dẫn Hub đa máy chủ](docs/hub_guide_en.md), [Hướng dẫn Cài đặt & Vận hành](docs/installation_and_testing_guide_vi.md), [Hướng dẫn Build iOS](docs/ios_build_guide_en.md) và [Ghi chú tích hợp RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Gỡ cài đặt</summary>

> **Gỡ cài đặt** · Dùng `mgy service uninstall` để chỉ gỡ dịch vụ tự khởi động. Dừng riêng tiến trình đang chạy ở cửa sổ hiện tại. Theo mặc định, tập lệnh xóa cấu hình và ghép nối, có thể dừng các đường hầm cloudflared khác. Tải và đọc trước khi chạy. Các ví dụ giữ cả cấu hình và cloudflared. Homebrew dùng `brew uninstall mgy`, WinGet dùng `winget uninstall GHSaiMo.Multigravity`.

macOS / Linux / Git Bash · [uninstall.sh](scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

</details>

## Biên dịch và đóng góp

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Bảo mật](SECURITY.md) · [Quyền riêng tư](PRIVACY.md)

Dùng bộ công cụ Go phù hợp hoặc bật chọn tự động. `make test` kiểm tra cmd và internal. `go test ./...` kiểm tra cả web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Bộ tư liệu](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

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

### ✈️ Nhóm Telegram (Toàn cầu)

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
