# Hướng dẫn Cài đặt, Kiểm thử và Vận hành Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | **Tiếng Việt** | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Tài liệu này hướng dẫn toàn bộ vòng đời vận hành của cổng kết nối máy tính/máy chủ **Multigravity (`mgy`)** (bản ổn định hiện tại: **`v1.4.0`**) trên **macOS, Linux và Windows**, bao gồm cài đặt một dòng và tự cập nhật, cấu trúc thư mục cấu hình, quy trình kiểm thử cục bộ, dịch vụ chạy nền, gỡ cài đặt sạch và xử lý sự cố.

---

## Mục lục

1. [Cài đặt một dòng, tự cập nhật và cơ chế hoạt động](#1-cài-đặt-một-dòng-tự-cập-nhật-và-cơ-chế-hoạt-động)
2. [Cấu trúc cấu hình và thư mục dữ liệu](#2-cấu-trúc-cấu-hình-và-thư-mục-dữ-liệu)
3. [Quy trình kiểm thử và xác minh cục bộ](#3-quy-trình-kiểm-thử-và-xác-minh-cục-bộ)
4. [Gỡ cài đặt hoàn toàn](#4-gỡ-cài-đặt-hoàn-toàn)
5. [Bảng danh mục tệp phát hành chính thức](#5-bảng-danh-mục-tệp-phát-hành-chính-thức)
6. [Câu hỏi thường gặp và xử lý sự cố](#6-câu-hỏi-thường-gặp-và-xử-lý-sự-cố)

---

## 1. Cài đặt một dòng, tự cập nhật và cơ chế hoạt động

### 1.1 Lệnh cài đặt khuyến nghị

Ngôn ngữ trình cài đặt: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Giữ máy tính hoặc máy chủ trực tuyến, mở ứng dụng Antigravity trên máy tính và đăng nhập. Nếu không có giao diện đồ họa, hãy chạy máy chủ CLI. Chỉ mở giao diện `agy` là chưa đủ. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Nhờ AI máy tính cài nhanh (Đề xuất)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Hãy đọc https://multigravity.app/install.md rồi cài đặt Multigravity (mgy) làm dịch vụ chạy nền trên máy này và hiển thị mã QR hoặc liên kết ghép nối cho tôi.
```

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows x64 (PowerShell / Windows Terminal)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 -OutFile .\install.ps1
.\install.ps1
```

#### 📦 Trình quản lý gói (Tùy chọn)

- Tùy chọn · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Tùy chọn · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Dùng bản ổn định hằng ngày. Xem tệp của từng đợt thử nghiệm trên trang Beta. Với iOS, ưu tiên TestFlight. Bản khả dụng tùy nhóm.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Tự cập nhật bản cài đặt hiện có

Với bản cài độc lập, `mgy update` chọn bản ổn định mới hơn, `mgy update --beta` chọn bản thử nghiệm. Beta mới hơn không tự hạ cấp. Đợi bản ổn định mới hoặc sao lưu và kiểm tra tính tương thích trước khi hạ cấp thủ công. Homebrew dùng `brew upgrade mgy`, WinGet dùng `winget upgrade GHSaiMo.Multigravity`.

Hãy sao lưu cấu hình trước khi hạ cấp, xem kỹ ghi chú bản phát hành đích và kiểm tra tính tương thích. Chỉ thay thẻ phiên bản hiện có vào `mgy update <tag>` trên bản cài độc lập. Với bản cài bằng Homebrew dùng `brew uninstall mgy`, còn bản cài bằng WinGet dùng `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Biên dịch và cài đặt từ mã nguồn (Cần Go 1.26.9)

Dùng bộ công cụ Go phù hợp hoặc bật chọn tự động. `make test` kiểm tra cmd và internal. `go test ./...` kiểm tra cả web. [go.mod](../go.mod)

Trên bản checkout sạch đúng thẻ phiên bản mong muốn, hãy lấy số phiên bản trực tiếp từ Git. Với commit chưa gắn thẻ, hãy dùng bản build phát triển. Các lệnh dưới đây xuất tệp thực thi cục bộ mà không ghi đè cổng kết nối đã cài sẵn.

```bash
# macOS / Linux
tag="$(git describe --tags --match 'v[0-9]*' --exact-match HEAD)" &&
  go build -ldflags="-s -w -X main.Version=${tag#v}" -o ./mgy ./cmd/gateway
```

```powershell
$tag = git describe --tags --match 'v[0-9]*' --exact-match HEAD
if ($LASTEXITCODE -ne 0) { throw "HEAD has no version tag" }
go build -ldflags="-s -w -X main.Version=$($tag.Substring(1))" -o .\mgy.exe ./cmd/gateway
```

```bash
# Bản phát triển
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Kiến trúc trình cài đặt

```mermaid
flowchart TD
    Start([Bắt đầu cài đặt]) --> CheckOS{"Nhận diện HĐH và kiến trúc CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Kiểm tra proxy cục bộ và kết nối mạng"]
    DetectProxy --> Download["Tải tệp thực thi đơn kiến trúc và xác minh"]
    Download -- Quá thời gian / Lỗi --> FallbackMirror["Tự động chuyển sang mirror / bản Universal"]

    Download & FallbackMirror --> Extract["Cài vào ~/.local/bin/mgy"]
    Extract --> Security{"Thiết lập bảo mật theo nền tảng"}
    Security -- macOS --> Codesign["Gỡ thuộc tính cách ly xattr + ký Ad-hoc"]
    Security -- Windows --> WinApps["Đăng ký biến PATH người dùng"]
    Security -- Linux --> Chmod["Cấp quyền chạy chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Khởi tạo ~/.multigravity/.env"]
    CheckEnv --> Done([Hoàn tất cài đặt])
```

---

## 2. Cấu trúc cấu hình và thư mục dữ liệu

Toàn bộ cấu hình, thông tin xác thực và nhật ký của cổng kết nối nằm trong `~/.multigravity/` (`%USERPROFILE%\.multigravity\` trên Windows; tự động di chuyển từ `~/.antigravity-mobile/` cũ):

| Đường dẫn | Mục đích | Quyền truy cập |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Tệp thực thi cổng kết nối hợp nhất (tích hợp sẵn tài nguyên Web/PWA) | `0755` |
| `~/.multigravity/.env` | Cấu hình biến môi trường toàn cục | `0600` |
| `~/.multigravity/admin_token` | Mã bí mật quản trị (tự tạo ở lần khởi chạy đầu tiên) | `0600` |
| `~/.multigravity/auth_salt` | Chuỗi muối băm cho mã thông báo thiết bị đã ghép nối | `0600` |
| `~/.multigravity/auth_store.json` | Sổ đăng ký thiết bị đã ủy quyền (tên, khóa E2EE, ngôn ngữ, hoạt động) | `0600` |
| `~/.multigravity/hub_*.json` | Trạng thái và ủy quyền đa máy chủ của `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Nhật ký dịch vụ nền xoay vòng tự động (`service.log`) | `0755` |

### Biến môi trường cốt lõi (`~/.multigravity/.env`)

| Biến | Mặc định | Mô tả |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Cổng lắng nghe HTTP / WebSocket chính |
| `MULTIGRAVITY_HOST` | `""` | Địa chỉ gắn kết (để trống = mọi giao diện IPv4; `127.0.0.1` = chỉ nội bộ loopback) |
| `MGY_LANG` | tự động | Ngôn ngữ CLI và nhật ký (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Bật máy chủ chuyển tiếp công cộng từ xa (`0` để tắt chuyển tiếp đám mây khi chỉ dùng LAN/kết nối trực tiếp) |
| `APNS_ENABLED` | `1` | Bật thông báo đẩy APNs gốc trên iOS và cập nhật Live Activity từ xa |
| `MGY_PUSH_REDACT` | `0` | Đặt `1` để ẩn tiêu đề, lệnh và đường dẫn khỏi nội dung thông báo đẩy |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Đặt `1` để hiển thị tiêu đề hội thoại, phụ đề số bước và bản xem trước phản hồi cuối đã làm sạch trên thông báo hoàn tất tác vụ (bị ẩn khi `MGY_PUSH_REDACT=1` đang bật) |
| `MGY_PREVENT_SLEEP` | `1` | Ngăn máy ngủ khi đang chạy tác vụ (vẫn cho tắt màn hình; tự giải phóng sau 2 phút nhàn rỗi) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Bật lắng nghe song song IPv4/IPv6 (xem [Hướng dẫn IPv6 trực tiếp](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | trống / `58943` | Chuỗi chứng chỉ HTTPS gốc của cổng, khóa riêng và cổng TLS riêng |
| `MGY_CUSTOM_RELAY_*` | trống | Cấu hình máy chủ chuyển tiếp tự vận hành không biết dữ liệu (xem [Hướng dẫn BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Mức độ chi tiết nhật ký (`debug` / `info` / `warn` / `error`) |

---

## 3. Quy trình kiểm thử và xác minh cục bộ

### Kịch bản 1: Cài đặt trực tuyến mới và kiểm tra phiên bản

Chạy riêng từng lệnh dưới đây khi cần. Dừng tiến trình đang chạy ở cửa sổ hiện tại trước khi cài đặt dịch vụ nền. Nên dùng tài khoản tạm hoặc máy ảo khi kiểm thử cài mới hoàn toàn.

```bash
mgy version
mgy service status
```

[Bản ổn định · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Kịch bản 2: Khởi chạy lần đầu từ trạng thái sạch

Chọn một cách cài đặt. Chạy `mgy` ở cửa sổ hiện tại và giữ cửa sổ mở. Nếu dịch vụ đã chạy, chuyển sang ghép nối. Chuyển tiếp mặc định không cần cấu hình cloudflared thủ công. Trình cài đặt có thể tải về để dự phòng.

Quét mã QR bằng ứng dụng hoặc mở địa chỉ do cổng kết nối hiển thị trong trình duyệt. Lần chạy đầu ở cửa sổ hiện tại sẽ hiện mã nếu chưa có thiết bị ghép nối. Nếu mã hết hạn, không hiện hoặc dịch vụ đã chạy, kiểm tra `mgy service status` rồi chạy `mgy pair` trên máy chủ.

Mở cuộc trò chuyện trên đúng máy chủ. Nếu danh sách trống, kiểm tra không gian làm việc, tài khoản và kết nối. Theo mặc định, mã chỉ dùng một lần trong 5 phút. Giữ kín mã QR và liên kết.

Khi ghép nối, bạn không cần nhập mật khẩu Google trên điện thoại. Phiên qua máy chủ chuyển tiếp được mã hóa đầu cuối giữa thiết bị và cổng của bạn. Chỉ cần ghép nối với cổng của bạn. Tính năng chuyển tài khoản tùy chọn có thể đọc thông tin OAuth cục bộ, liên hệ Google để làm mới và khởi động lại Antigravity. Nhà cung cấp mô hình đã chọn có thể xử lý yêu cầu. [Quyền riêng tư](../PRIVACY.md) · [Bảo mật](../SECURITY.md)

### Kịch bản 3: Kiểm tra mạng di động 5G và bàn làm việc web trên máy tính
1. **Kiểm thử mạng di động**: Tắt Wi-Fi trên điện thoại (dùng 5G/4G), quét mã QR bằng Multigravity và xác nhận đèn báo máy chủ chuyển tiếp E2EE từ xa chuyển xanh trong **Cài đặt → Mạng**;
2. **Kiểm thử trình duyệt máy tính**: Mở `https://<8hex>.multigravity.app` trên bất kỳ trình duyệt máy tính nào rồi nhập mã ghép nối 6 ký tự để truy cập đầy đủ **Bàn làm việc Desktop E2EE (không phải PWA)** (thêm `/?view=pwa` để xem trước giao diện PWA di động);
3. **Kiểm tra chặn hạ cấp văn bản thuần**: Xác nhận các yêu cầu không mã hóa gửi qua điểm cuối chuyển tiếp đều bị từ chối (`HTTP 426`).

### Kịch bản 4: Lệnh CLI cốt lõi và dịch vụ nền tự khởi động

Chạy riêng từng lệnh dưới đây khi cần. Dừng tiến trình đang chạy ở cửa sổ hiện tại trước khi cài đặt dịch vụ nền. Nên dùng tài khoản tạm hoặc máy ảo khi kiểm thử cài mới hoàn toàn.

- `mgy pair` · Tạo mã QR mới có hiệu lực 5 phút và mã 6 ký tự (`-hub` cho mã Hub)
- `mgy list` · Liệt kê các thiết bị di động/web đã ghép nối
- `mgy cockpit` · Cấu hình báo cáo hạn mức Cockpit và chính sách làm mới rủi ro thấp
- `mgy hub scan` · Quét các máy chủ mgy trong LAN để gom nhóm Hub đa máy chủ
- `mgy service install` · Đăng ký và khởi chạy dịch vụ nền tự động
- `mgy service status` · Kiểm tra trạng thái dịch vụ và tín hiệu sức khỏe cục bộ
- `mgy service logs -f` · Theo dõi trực tiếp tệp `~/.multigravity/logs/service.log`
- `mgy service restart` · Khởi động lại dịch vụ sau khi nâng cấp hoặc sửa `.env`
- `mgy service uninstall` · Dừng và gỡ bỏ dịch vụ chạy nền

---

## 4. Gỡ cài đặt hoàn toàn

> **Gỡ cài đặt** · Dùng `mgy service uninstall` để chỉ gỡ dịch vụ tự khởi động. Dừng riêng tiến trình đang chạy ở cửa sổ hiện tại. Theo mặc định, tập lệnh xóa cấu hình và ghép nối, có thể dừng các đường hầm cloudflared khác. Tải và đọc trước khi chạy. Các ví dụ giữ cả cấu hình và cloudflared. Homebrew dùng `brew uninstall mgy`, WinGet dùng `winget uninstall GHSaiMo.Multigravity`.

macOS / Linux / Git Bash · [uninstall.sh](../scripts/uninstall.sh)

```bash
curl -fsSLo uninstall.sh https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh
less uninstall.sh
bash ./uninstall.sh --keep-config --keep-cf
```

Windows PowerShell · [uninstall.ps1](../scripts/uninstall.ps1)

```powershell
Invoke-WebRequest https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 -OutFile .\uninstall.ps1
Get-Content .\uninstall.ps1
.\uninstall.ps1 -KeepConfig -KeepCloudflared
```

Nếu muốn xóa luôn cả cấu hình và danh sách ghép nối, chỉ bỏ hai cờ giữ lại sau khi đã sao lưu và kiểm tra các đường hầm khác. Chỉ giữ riêng công cụ lõi có thể không giữ lại bản sao nằm bên trong thư mục cấu hình.

Hãy sao lưu cấu hình trước khi hạ cấp, xem kỹ ghi chú bản phát hành đích và kiểm tra tính tương thích. Chỉ thay thẻ phiên bản hiện có vào `mgy update <tag>` trên bản cài độc lập. Với bản cài bằng Homebrew dùng `brew uninstall mgy`, còn bản cài bằng WinGet dùng `winget uninstall GHSaiMo.Multigravity`.

### Dọn dẹp biến PATH trong shell (Tùy chọn)
Mở `~/.zshrc` hoặc `~/.bashrc` rồi xóa hai dòng `# Multigravity CLI PATH` và `export PATH="$HOME/.local/bin:$PATH"` nếu không còn công cụ nào khác dùng `~/.local/bin`.

---

## 5. Bảng danh mục tệp phát hành chính thức

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Chỉ có thể tự ký nếu mục Assets của Beta liệt kê `*-unsigned.ipa`. Bản tự ký thiếu thông báo APNs chính thức và cập nhật Hoạt động trực tiếp từ xa. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Bản Google Play cập nhật qua cửa hàng, dùng trình chọn ảnh hệ thống và thông báo FCM tiêu chuẩn. Direct có cập nhật trong ứng dụng, trình chọn tích hợp và dịch vụ chạy trước dataSync. APK Beta thuộc Direct. Hai gói độc lập, chỉ cập nhật đè khi cùng kênh, chữ ký tương thích và mã phiên bản cho phép. Direct v1.2.6 trở về trước có chữ ký khác. Hãy sao lưu rồi gỡ và cài lại một lần.

| Tệp phát hành | Nền tảng đích | Ghi chú |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Bản APK phát hành Direct ký bằng khóa phát hành riêng (hỗ trợ tự cập nhật SHA-256 trong ứng dụng và Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Tệp thực thi đơn kiến trúc |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Tệp thực thi đơn kiến trúc |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Tệp thực thi hợp nhất arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Hỗ trợ máy tính bàn, NAS và máy chủ không màn hình |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Chứa `mgy.exe` (chủ đích không phát hành bản Windows ARM64 chưa kiểm thử) |

---

## 6. Câu hỏi thường gặp và xử lý sự cố

Hãy tải tập lệnh từ kho mã nguồn chính thức của dự án. Nếu không truy cập được GitHub, hãy tải gói phát hành qua đường truyền tin cậy rồi đối chiếu mã SHA-256 với tệp checksum chính thức. Mã kiểm tra của tệp thực thi không xác thực được tập lệnh tải từ mirror bên thứ ba. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: Báo lỗi `mgy: command not found` ngay sau khi cài đặt?
Hãy mở tab terminal mới hoặc tải lại cấu hình shell (`source ~/.zshrc` hoặc `source ~/.bashrc`).

### Q2: Báo lỗi `bind: address already in use` trên cổng `58900`?
Một tiến trình `mgy` khác (thường là `mgy service`) đang chạy. Kiểm tra bằng `mgy service status` hoặc `lsof -i :58900`, sau đó chạy `mgy service stop` trước khi khởi chạy ở cửa sổ hiện tại.

### Q3: Gặp cảnh báo Gatekeeper trên macOS hoặc lỗi từ chối quyền trên Linux sau khi sao chép thủ công?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: Quét QR ghép nối bị quá thời gian hoặc không kết nối được qua 5G di động?
1. **Cùng mạng Wi-Fi**: Đảm bảo router đã tắt tính năng cách ly máy khách (AP isolation) và macOS đã cấp quyền Mạng cục bộ (Local Network);
2. **Mạng di động 5G**: Kiểm tra `mgy` đang chạy, hiển thị tên miền phụ cố định (`https://<8hex>.multigravity.app`) và không đặt `CF_TUNNEL_ENABLED=0`;
3. **Đường truyền từ xa tự vận hành**: Xem [Hướng dẫn tự vận hành Relay (BYO-Relay)](self_hosted_relay_guide_en.md) hoặc [Hướng dẫn IPv6 trực tiếp](ipv6_direct_guide_en.md).
