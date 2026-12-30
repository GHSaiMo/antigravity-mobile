# Panduan Pemasangan, Pengujian, dan Operasi Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | **Bahasa Indonesia** | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Panduan ini mencakup seluruh siklus hidup gateway desktop/server **Multigravity (`mgy`)** (rilis stabil saat ini: **`v1.4.0`**) di **macOS, Linux, dan Windows**, termasuk pemasangan satu baris dan pembaruan mandiri, struktur konfigurasi, alur verifikasi lokal, layanan latar belakang, pencopotan bersih, serta pemecahan masalah.

---

## Daftar Isi

1. [Pemasangan Satu Baris, Pembaruan Mandiri, dan Cara Kerja](#1-pemasangan-satu-baris-pembaruan-mandiri-dan-cara-kerja)
2. [Struktur Direktori Konfigurasi dan Data](#2-struktur-direktori-konfigurasi-dan-data)
3. [Panduan Verifikasi dan Pengujian Lokal](#3-panduan-verifikasi-dan-pengujian-lokal)
4. [Pencopotan Menyeluruh](#4-pencopotan-menyeluruh)
5. [Matriks Berkas Rilis Resmi](#5-matriks-berkas-rilis-resmi)
6. [FAQ dan Pemecahan Masalah](#6-faq-dan-pemecahan-masalah)

---

## 1. Pemasangan Satu Baris, Pembaruan Mandiri, dan Cara Kerja

### 1.1 Perintah Pemasangan yang Disarankan

Bahasa skrip pemasangan: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Pastikan komputer atau server tetap terhubung dengan aplikasi desktop Antigravity terbuka dan akun sudah masuk. Pada host tanpa antarmuka grafis, jalankan server CLI. Membuka antarmuka interaktif `agy` saja belum cukup. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Minta AI Desktop Memasang (Disarankan)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Baca https://multigravity.app/install.md lalu pasang dan konfigurasikan Multigravity (mgy) sebagai layanan latar belakang di komputer ini, kemudian tampilkan kode QR atau tautan penyandingan untuk ponsel saya.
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

#### 📦 Pengelola Paket (Opsional)

- Opsional · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Opsional · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Pilih versi stabil untuk penggunaan sehari-hari. Lihat berkas pengujian yang tersedia di halaman Beta. Gunakan TestFlight untuk iOS. Ketersediaan bergantung pada grup.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Pembaruan Mandiri untuk Instalasi yang Ada

Untuk instalasi mandiri, `mgy update` mencari versi stabil lebih baru dan `mgy update --beta` mencari beta. Beta yang lebih baru tidak turun versi otomatis. Tunggu rilis stabil berikutnya atau cadangkan dan periksa kompatibilitas sebelum kembali secara manual. Untuk Homebrew gunakan `brew upgrade mgy`, dan untuk WinGet gunakan `winget upgrade GHSaiMo.Multigravity`.

Cadangkan konfigurasi sebelum kembali ke versi lama. Periksa rilis tujuan dan pastikan kompatibilitasnya. Ganti `<tag>` dengan tag yang ada pada `mgy update <tag>` hanya untuk instalasi mandiri. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Kompilasi dan Pasang dari Kode Sumber (Memerlukan Go 1.26.9)

Gunakan perangkat Go yang sesuai atau aktifkan pemilihan otomatis. `make test` menguji cmd dan internal, sedangkan `go test ./...` juga mencakup web. [go.mod](../go.mod)

Pada checkout bersih di tag yang diinginkan, ambil versi dari Git. Gunakan build pengembangan pada commit tanpa tag. Perintah ini membuat biner lokal tanpa menimpa gateway yang terpasang.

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
# Pengembangan
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Arsitektur Pemasang

```mermaid
flowchart TD
    Start(["Mulai Pemasangan"]) --> CheckOS{"Deteksi OS & Arsitektur CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Periksa Proxy Lokal & Jaringan"]
    DetectProxy --> Download["Unduh Biner Arsitektur Tunggal & Verifikasi"]
    Download -- Habis Waktu / Galat --> FallbackMirror["Beralih Otomatis ke Mirror / Biner Universal"]

    Download & FallbackMirror --> Extract["Pasang ke ~/.local/bin/mgy"]
    Extract --> Security{"Pengaturan Keamanan Platform"}
    Security -- macOS --> Codesign["Hapus karantina xattr + Ad-hoc codesign"]
    Security -- Windows --> WinApps["Daftarkan PATH Pengguna"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Inisialisasi ~/.multigravity/.env"]
    CheckEnv --> Done(["Pemasangan Selesai"])
```

---

## 2. Struktur Direktori Konfigurasi dan Data

Seluruh konfigurasi gateway, kredensial, dan log disimpan di `~/.multigravity/` (`%USERPROFILE%\.multigravity\` pada Windows; secara otomatis memigrasikan `~/.antigravity-mobile/` lama):

| Jalur | Kegunaan | Izin |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Biner gateway terpadu (dengan aset Web/PWA tertanam) | `0755` |
| `~/.multigravity/.env` | Konfigurasi lingkungan global | `0600` |
| `~/.multigravity/admin_token` | Token rahasia admin (otomatis dibuat saat peluncuran pertama) | `0600` |
| `~/.multigravity/auth_salt` | Rahasia hash bergaram untuk token perangkat tersanding | `0600` |
| `~/.multigravity/auth_store.json` | Daftar perangkat terotorisasi (nama, kunci E2EE, bahasa, aktivitas) | `0600` |
| `~/.multigravity/hub_*.json` | Status dan otorisasi multi-host `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Log layanan latar belakang berotasi (`service.log`) | `0755` |

### Variabel Lingkungan Inti (`~/.multigravity/.env`)

| Variabel | Bawaan | Keterangan |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Port dengar utama HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Alamat ikat (kosong = semua antarmuka IPv4; `127.0.0.1` = loopback saja) |
| `MGY_LANG` | otomatis | Bahasa CLI dan log (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Aktifkan relai publik jarak jauh (`0` menonaktifkan relai cloud untuk jaringan LAN/langsung saja) |
| `APNS_ENABLED` | `1` | Aktifkan push APNs asli iOS dan pembaruan Live Activity jarak jauh |
| `MGY_PUSH_REDACT` | `0` | Setel ke `1` untuk menyensor judul, perintah, dan jalur dari muatan push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Setel ke `1` untuk menampilkan judul percakapan, subjudul jumlah langkah, dan pratinjau bersih balasan akhir agen pada notifikasi selesai tugas (dinonaktifkan saat `MGY_PUSH_REDACT=1` aktif) |
| `MGY_PREVENT_SLEEP` | `1` | Mencegah mode tidur sistem saat tugas berjalan (layar tetap boleh tidur; dilepas setelah 2 menit menganggur) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Aktifkan pendengaran dual-stack IPv4/IPv6 (lihat [Panduan IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | kosong / `58943` | Rantai sertifikat HTTPS asli gateway, kunci privat, dan port TLS khusus |
| `MGY_CUSTOM_RELAY_*` | kosong | Pengaturan relai zero-knowledge mandiri (lihat [Panduan BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Tingkat rincian log (`debug` / `info` / `warn` / `error`) |

---

## 3. Panduan Verifikasi dan Pengujian Lokal

### Skenario 1: Pemasangan Daring Baru dan Pemeriksaan Versi

Jalankan perintah berikut satu per satu sesuai kebutuhan. Hentikan instans latar depan sebelum memasang layanan. Gunakan akun sementara atau mesin virtual (VM) untuk menguji pemasangan baru.

```bash
mgy version
mgy service status
```

[Versi stabil · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Skenario 2: Jalankan Pertama Kali dari Awal

Pilih satu cara pemasangan dan biarkan `mgy` berjalan di latar depan. Jika layanan sudah berjalan, langsung ke pemasangan perangkat. Relai bawaan tidak memerlukan konfigurasi manual cloudflared. Pemasang dapat mengunduhnya sebagai cadangan.

Pindai kode QR dengan aplikasi atau buka alamat yang ditampilkan gateway di peramban. Saat pertama kali berjalan di latar depan, kode muncul jika belum ada perangkat terpasang. Bila kedaluwarsa, tidak muncul, atau layanan sudah aktif, periksa `mgy service status` lalu jalankan `mgy pair` di host.

Buka percakapan pada host yang dituju. Jika daftar kosong, periksa ruang kerja, akun dan koneksi. Kode berlaku sekali selama 5 menit secara bawaan. Rahasiakan tautan dan kode QR.

Pemasangan perangkat tidak memerlukan kata sandi Google di ponsel. Sesi yang melewati relai dienkripsi ujung ke ujung antara perangkat dan gateway Anda. Pasangkan dengan gateway Anda. Fitur opsional pergantian akun dapat membaca kredensial OAuth lokal, menghubungi Google untuk memperbaruinya dan memulai ulang Antigravity. Penyedia model pilihan Anda dapat memproses permintaan. [Privasi](../PRIVACY.md) · [Keamanan](../SECURITY.md)

### Skenario 3: Pemeriksaan Seluler 5G dan Ruang Kerja Desktop PC
1. **Pengujian seluler ponsel**: Matikan Wi-Fi di ponsel Anda (gunakan 5G/4G), pindai kode QR dengan Multigravity, lalu pastikan indikator relai E2EE jarak jauh berwarna hijau di **Pengaturan → Jaringan**;
2. **Pengujian peramban PC**: Buka `https://<8hex>.multigravity.app` di peramban desktop mana pun dan masukkan kode penyandingan 6 karakter untuk mengakses **Desktop Workbench E2EE lengkap (non-PWA)** (tambahkan `/?view=pwa` untuk mempratinjau tampilan PWA seluler);
3. **Pemeriksaan penurunan ke teks biasa**: Pastikan permintaan tak terenkripsi ke titik akhir relai ditolak (`HTTP 426`).

### Skenario 4: CLI Inti dan Layanan Latar Belakang Mulai Otomatis

Jalankan perintah berikut satu per satu sesuai kebutuhan. Hentikan instans latar depan sebelum memasang layanan. Gunakan akun sementara atau mesin virtual (VM) untuk menguji pemasangan baru.

- `mgy pair` · Buat kode QR dan kode 6 karakter baru yang berlaku 5 menit (`-hub` untuk kode Hub)
- `mgy list` · Tampilkan daftar perangkat seluler/web yang tersanding
- `mgy cockpit` · Konfigurasikan pelaporan kuota Cockpit dan kebijakan penyegaran berisiko rendah
- `mgy hub scan` · Pindai host `mgy` di LAN untuk agregasi Hub multi-host
- `mgy service install` · Daftarkan dan mulai layanan latar belakang
- `mgy service status` · Periksa status layanan dan pemeriksaan kesehatan lokal
- `mgy service logs -f` · Pantau `~/.multigravity/logs/service.log` secara langsung
- `mgy service restart` · Mulai ulang setelah pembaruan atau pengubahan `.env`
- `mgy service uninstall` · Hentikan dan hapus layanan latar belakang

---

## 4. Pencopotan Menyeluruh

> **Pencopotan** · Gunakan `mgy service uninstall` untuk menghapus layanan mulai otomatis saja. Hentikan proses latar depan secara terpisah. Secara bawaan skrip menghapus pengaturan dan pemasangan perangkat serta dapat menghentikan terowongan cloudflared lain. Unduh dan tinjau skrip dahulu. Contoh ini mempertahankan konfigurasi dan cloudflared. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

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

Untuk turut menghapus pengaturan dan penyandingan, hilangkan kedua tanda retensi hanya setelah membuat cadangan dan memeriksa terowongan lain. Mempertahankan mesin saja mungkin tidak menyimpan salinan yang berada di dalam direktori konfigurasi.

Cadangkan konfigurasi sebelum kembali ke versi lama. Periksa rilis tujuan dan pastikan kompatibilitasnya. Ganti `<tag>` dengan tag yang ada pada `mgy update <tag>` hanya untuk instalasi mandiri. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

### Bersihkan PATH Shell (Opsional)
Sunting `~/.zshrc` atau `~/.bashrc` lalu hapus baris `# Multigravity CLI PATH` dan `export PATH="$HOME/.local/bin:$PATH"` jika tidak ada alat lain yang memakai `~/.local/bin`.

---

## 5. Matriks Berkas Rilis Resmi

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Penandatanganan sendiri hanya tersedia jika Assets di halaman Beta memuat `*-unsigned.ipa`. Versi ini tidak menerima notifikasi APNs resmi atau pembaruan Live Activity jarak jauh. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play mengelola pembaruan, memakai pemilih sistem dan notifikasi FCM standar. Direct menyediakan pembaruan dalam aplikasi, pemilih bawaan dan layanan latar depan dataSync. APK Beta termasuk Direct. Paket terpisah. Pembaruan di tempat memerlukan kanal sama, tanda tangan yang cocok, dan kode versi yang diizinkan. Direct v1.2.6 dan versi sebelumnya memiliki tanda tangan berbeda. Cadangkan sebelum mencopot dan memasang ulang satu kali.

| Berkas | Platform Target | Catatan |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK rilis Direct yang ditandatangani kunci rilis privat kami (mendukung pembaru SHA-256 dalam aplikasi & Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Biner arsitektur tunggal |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Biner arsitektur tunggal |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Biner gabungan arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Dukungan desktop, NAS, dan server tanpa layar |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Berisi `mgy.exe` (Windows ARM64 yang belum diuji sengaja dikecualikan) |

---

## 6. FAQ dan Pemecahan Masalah

Ambil skrip dari repositori proyek. Jika GitHub tidak dapat diakses, unduh arsip rilis melalui koneksi tepercaya dan bandingkan SHA-256 dengan checksum resmi. Checksum biner tidak memverifikasi keaslian skrip yang diambil dari mirror pihak ketiga. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### T1: Muncul `mgy: command not found` tepat setelah pemasangan?
Buka tab terminal baru atau muat ulang profil shell Anda (`source ~/.zshrc` atau `source ~/.bashrc`).

### T2: Muncul `bind: address already in use` pada port `58900`?
Instans `mgy` lain (sering kali `mgy service`) sudah berjalan. Periksa dengan `mgy service status` atau `lsof -i :58900`, lalu jalankan `mgy service stop` sebelum menjalankannya di latar depan.

### T3: Peringatan Gatekeeper macOS atau izin ditolak di Linux setelah menyalin manual?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### T4: Penyandingan QR ponsel kehabisan waktu atau seluler 5G tidak bisa terhubung?
1. **Wi-Fi yang sama**: Pastikan isolasi AP router nonaktif dan izin Jaringan Lokal macOS telah diberikan;
2. **Seluler 5G**: Pastikan `mgy` sedang berjalan dan menampilkan subdomain permanen Anda (`https://<8hex>.multigravity.app`) tanpa `CF_TUNNEL_ENABLED=0`;
3. **Jalur jarak jauh mandiri**: Lihat [Panduan Relay Mandiri (BYO-Relay)](self_hosted_relay_guide_en.md) atau [Panduan IPv6 Direct](ipv6_direct_guide_en.md).
