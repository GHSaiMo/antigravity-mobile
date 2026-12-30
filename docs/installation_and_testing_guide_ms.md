# Panduan Pemasangan, Pengujian & Operasi Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | **Bahasa Melayu**

Panduan ini merangkumi keseluruhan kitaran hayat get laluan desktop/pelayan **Multigravity (`mgy`)** (keluaran stabil semasa: **`v1.4.0`**) merentas **macOS, Linux dan Windows**, termasuk pemasangan satu baris serta kemas kini kendiri, susun atur konfigurasi, aliran pengesahan setempat, perkhidmatan latar belakang, nyahpasang bersih dan penyelesaian masalah.

---

## Kandungan

1. [Pemasangan Satu Baris, Kemas Kini Kendiri & Cara Ia Berfungsi](#1-pemasangan-satu-baris-kemas-kini-kendiri--cara-ia-berfungsi)
2. [Susun Atur Konfigurasi & Direktori Data](#2-susun-atur-konfigurasi--direktori-data)
3. [Panduan Pengesahan & Pengujian Setempat](#3-panduan-pengesahan--pengujian-setempat)
4. [Nyahpasang Sepenuhnya](#4-nyahpasang-sepenuhnya)
5. [Matriks Aset Keluaran Rasmi](#5-matriks-aset-keluaran-rasmi)
6. [Soalan Lazim (FAQ) & Penyelesaian Masalah](#6-soalan-lazim-faq--penyelesaian-masalah)

---

## 1. Pemasangan Satu Baris, Kemas Kini Kendiri & Cara Ia Berfungsi

### 1.1 Arahan Pemasangan Disyorkan

Bahasa skrip pemasang: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Pastikan komputer atau pelayan dalam talian dengan aplikasi desktop Antigravity terbuka dan akaun dilog masuk. Pada hos tanpa antara muka grafik, mulakan pelayan CLI. Membuka antara muka interaktif `agy` sahaja tidak mencukupi. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Minta AI Komputer Pasang (Disyorkan)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Baca https://multigravity.app/install.md dan pasang Multigravity (mgy) sebagai perkhidmatan latar belakang pada komputer ini, kemudian tunjukkan kod QR atau pautan gandingan kepada saya.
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

#### 📦 Pengurus Pakej (Pilihan)

- Pilihan · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Pilihan · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Pilih versi stabil untuk kegunaan harian. Semak fail ujian di halaman Beta. Untuk iOS, gunakan TestFlight. Ketersediaan bergantung pada kumpulan.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Kemas Kini Kendiri Pemasangan Sedia Ada

Bagi pemasangan kendiri, `mgy update` mencari versi stabil lebih baharu dan `mgy update --beta` versi ujian. Beta yang lebih baharu tidak diturunkan secara automatik. Tunggu versi stabil seterusnya atau sandarkan dan semak keserasian sebelum kembali secara manual. Untuk Homebrew gunakan `brew upgrade mgy`, dan untuk WinGet gunakan `winget upgrade GHSaiMo.Multigravity`.

Sandarkan konfigurasi sebelum kembali ke versi terdahulu. Semak keluaran sasaran dan sahkan keserasian. Gantikan tag yang sedia ada dalam `mgy update <tag>` hanya pada pemasangan kendiri. Gunakan `brew uninstall mgy` bagi pemasangan Homebrew atau `winget uninstall GHSaiMo.Multigravity` bagi pemasangan WinGet.

#### 💻 Bina & Pasang daripada Sumber (Memerlukan Go 1.26.9)

Gunakan alatan Go yang sepadan atau aktifkan pemilihan automatik. `make test` menguji cmd dan internal. `go test ./...` turut merangkumi web. [go.mod](../go.mod)

Pada salinan bersih tag yang dikehendaki, peroleh versi daripada Git. Gunakan binaan pembangunan bagi komit tanpa tag. Arahan ini menghasilkan binari setempat tanpa menggantikan get laluan yang telah dipasang.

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
# Binaan pembangunan
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Seni Bina Pemasang

```mermaid
flowchart TD
    Start(["Mula Pemasangan"]) --> CheckOS{"Kesan OS & Seni Bina CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Semak Proksi Setempat & Rangkaian"]
    DetectProxy --> Download["Muat Turun Binari Seni Bina Tunggal & Sahkan"]
    Download -- Tamat Masa atau Ralat --> FallbackMirror["Beralih Automatik ke Cermin / Binari Universal"]

    Download & FallbackMirror --> Extract["Pasang ke ~/.local/bin/mgy"]
    Extract --> Security{"Tetapan Keselamatan Platform"}
    Security -- macOS --> Codesign["Buang kuarantin xattr + tandatangan ad-hoc"]
    Security -- Windows --> WinApps["Daftar PATH Pengguna"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Mulakan ~/.multigravity/.env"]
    CheckEnv --> Done(["Pemasangan Selesai"])
```

---

## 2. Susun Atur Konfigurasi & Direktori Data

Semua konfigurasi get laluan, kelayakan dan log disimpan di `~/.multigravity/` (`%USERPROFILE%\.multigravity\` pada Windows; direktori lama `~/.antigravity-mobile/` dipindahkan secara automatik):

| Laluan | Tujuan | Kebenaran |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Binari get laluan bersepadu (dengan aset Web/PWA terbenam) | `0755` |
| `~/.multigravity/.env` | Konfigurasi persekitaran sejagat | `0600` |
| `~/.multigravity/admin_token` | Token rahsia pentadbir (dijana automatik semasa pelancaran pertama) | `0600` |
| `~/.multigravity/auth_salt` | Rahsia cincangan bergaram bagi token peranti yang dipadankan | `0600` |
| `~/.multigravity/auth_store.json` | Daftar peranti dibenarkan (nama, kunci E2EE, bahasa, aktiviti) | `0600` |
| `~/.multigravity/hub_*.json` | Keadaan dan kebenaran `mgy hub` / `mgy node` berbilang hos | `0600` |
| `~/.multigravity/logs/` | Log perkhidmatan latar belakang berpusing (`service.log`) | `0755` |

### Pemboleh Ubah Persekitaran Teras (`~/.multigravity/.env`)

| Pemboleh Ubah | Lalai | Penerangan |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Port pendengaran utama HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Alamat ikatan (kosong = semua antara muka IPv4; `127.0.0.1` = gelung balik setempat sahaja) |
| `MGY_LANG` | auto | Bahasa CLI & log (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Aktifkan geganti awam jauh (`0` mematikan geganti awan untuk persediaan LAN/sambungan terus sahaja) |
| `APNS_ENABLED` | `1` | Aktifkan pemberitahuan tolak APNs asli iOS & kemas kini jauh Live Activity |
| `MGY_PUSH_REDACT` | `0` | Tetapkan kepada `1` untuk menyembunyikan tajuk, arahan dan laluan daripada muatan pemberitahuan tolak |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Tetapkan kepada `1` untuk memaparkan tajuk perbualan, sarikata bilangan langkah dan pratonton balasan akhir ejen yang telah dibersihkan pada pemberitahuan selesai tugas (disekat apabila `MGY_PUSH_REDACT=1` aktif) |
| `MGY_PREVENT_SLEEP` | `1` | Pencegahan tidur melahu semasa tugas berjalan (membenarkan tidur skrin; dilepaskan selepas 2 minit melahu) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Aktifkan pendengaran dwi-tindanan IPv4/IPv6 (lihat [Panduan IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | kosong / `58943` | Rantaian sijil HTTPS asli get laluan, kunci peribadi & port TLS khusus |
| `MGY_CUSTOM_RELAY_*` | kosong | Tetapan geganti tanpa pengetahuan hos sendiri (lihat [Panduan BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Tahap perincian log (`debug` / `info` / `warn` / `error`) |

---

## 3. Panduan Pengesahan & Pengujian Setempat

### Senario 1: Pemasangan Dalam Talian Baharu & Semakan Versi

Jalankan arahan berikut satu persatu mengikut keperluan. Hentikan proses latar depan sebelum memasang perkhidmatan. Gunakan akaun sementara atau mesin maya (VM) untuk ujian pemasangan bersih.

```bash
mgy version
mgy service status
```

[Versi stabil · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Senario 2: Pelancaran Pertama Bersih

Pilih satu kaedah pemasangan dan biarkan `mgy` berjalan di latar depan. Jika perkhidmatan sudah berjalan, teruskan ke pemadanan. Geganti lalai tidak memerlukan konfigurasi cloudflared secara manual. Pemasang mungkin memuat turunnya sebagai sandaran.

Imbas kod QR dalam aplikasi atau buka alamat gerbang dalam pelayar. Kod muncul semasa pelancaran pertama di latar depan jika tiada peranti dipadankan. Jika kod tamat tempoh, tidak muncul atau perkhidmatan sedang berjalan, semak `mgy service status` kemudian jalankan `mgy pair` pada hos.

Buka perbualan pada hos yang betul. Jika senarai kosong, semak ruang kerja, akaun dan sambungan. Secara lalai, kod sah untuk sekali penggunaan dalam 5 minit. Rahsiakan kod QR dan pautan.

Pemadanan tidak memerlukan kata laluan Google pada telefon. Sesi melalui geganti disulitkan hujung ke hujung antara peranti dan gerbang anda. Padankan peranti dengan gerbang sendiri. Pilihan pertukaran akaun boleh membaca kelayakan OAuth setempat, menghubungi Google untuk memperbaharuinya dan memulakan semula Antigravity. Penyedia model pilihan anda mungkin memproses permintaan. [Privasi](../PRIVACY.md) · [Keselamatan](../SECURITY.md)

### Senario 3: Semakan Data Selular 5G & Ruang Kerja Desktop PC
1. **Ujian selular mudah alih**: Matikan Wi-Fi pada telefon anda (gunakan 5G/4G), imbas kod QR dengan Multigravity dan pastikan penunjuk geganti E2EE jauh berwarna hijau di bawah **Tetapan → Rangkaian**;
2. **Ujian pelayar PC**: Buka `https://<8hex>.multigravity.app` dalam mana-mana pelayar desktop dan masukkan kod pemadanan 6 aksara untuk mengakses **Desktop Workbench (bukan PWA)** E2EE penuh (tambah `/?view=pwa` untuk pratonton paparan PWA mudah alih);
3. **Semakan penolakan teks biasa**: Sahkan bahawa permintaan tidak disulitkan ke titik akhir geganti ditolak (`HTTP 426`).

### Senario 4: CLI Teras & Perkhidmatan Latar Belakang Auto-Mula

Jalankan arahan berikut satu persatu mengikut keperluan. Hentikan proses latar depan sebelum memasang perkhidmatan. Gunakan akaun sementara atau mesin maya (VM) untuk ujian pemasangan bersih.

- `mgy pair` · Jana kod QR 5 minit baharu & kod 6 aksara (`-hub` untuk kod Hub)
- `mgy list` · Senaraikan peranti mudah alih/web yang dipadankan
- `mgy cockpit` · Konfigurasi pelaporan kuota Cockpit & dasar segar semula berisiko rendah
- `mgy hub scan` · Kesan hos `mgy` dalam LAN untuk pengagregatan Hub berbilang hos
- `mgy service install` · Daftar dan mulakan perkhidmatan latar belakang
- `mgy service status` · Semak status perkhidmatan dan ujian kesihatan setempat
- `mgy service logs -f` · Pantau `~/.multigravity/logs/service.log` secara langsung
- `mgy service restart` · Mulakan semula selepas menaik taraf atau menyunting `.env`
- `mgy service uninstall` · Hentikan dan buang perkhidmatan latar belakang

---

## 4. Nyahpasang Sepenuhnya

> **Nyahpasang** · Gunakan `mgy service uninstall` untuk membuang perkhidmatan permulaan sahaja. Hentikan proses latar depan secara berasingan. Secara lalai skrip memadam tetapan serta rekod pemadanan dan boleh menghentikan terowong cloudflared lain. Muat turun dan semak skrip dahulu. Contoh ini mengekalkan tetapan dan cloudflared. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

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

Untuk membuang tetapan dan rekod pemadanan juga, tinggalkan kedua-dua bendera pengekalan hanya selepas membuat sandaran dan menyemak terowong lain. Mengekalkan enjin sahaja mungkin tidak mengekalkan salinan di dalam direktori konfigurasi.

Sandarkan konfigurasi sebelum kembali ke versi terdahulu. Semak keluaran sasaran dan sahkan keserasian. Gantikan tag yang sedia ada dalam `mgy update <tag>` hanya pada pemasangan kendiri. Gunakan `brew uninstall mgy` bagi pemasangan Homebrew atau `winget uninstall GHSaiMo.Multigravity` bagi pemasangan WinGet.

### Bersihkan PATH Shell (Pilihan)
Sunting `~/.zshrc` atau `~/.bashrc` dan padam baris `# Multigravity CLI PATH` serta `export PATH="$HOME/.local/bin:$PATH"` jika tiada alat lain yang menggunakan `~/.local/bin`.

---

## 5. Matriks Aset Keluaran Rasmi

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Tandatangan sendiri hanya tersedia jika Assets di halaman Beta menyenaraikan `*-unsigned.ipa`. Binaan ini tidak menerima pemberitahuan APNs rasmi atau kemas kini jauh Aktiviti Langsung. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play mengurus kemas kini, menggunakan pemilih sistem dan pemberitahuan FCM standard. Direct menawarkan kemas kini dalam aplikasi, pemilih terbina dalam dan perkhidmatan dataSync di latar depan. APK Beta tergolong dalam Direct. Pakej berasingan. Kemas kini di tempat memerlukan saluran sama, tandatangan sepadan dan kod versi yang dibenarkan. Direct v1.2.6 dan versi lama mempunyai tandatangan berbeza. Buat sandaran sebelum menyahpasang dan memasang semula sekali.

| Aset | Platform Sasaran | Nota |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK keluaran Direct yang ditandatangani kunci keluaran peribadi kami (menyokong pengemas kini SHA-256 dalam aplikasi & Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Binari seni bina tunggal |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Binari seni bina tunggal |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Binari gabungan arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Sokongan desktop, NAS & pelayan tanpa kepala |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Mengandungi `mgy.exe` (Windows ARM64 yang belum diuji dikecualikan secara sengaja) |

---

## 6. Soalan Lazim (FAQ) & Penyelesaian Masalah

Dapatkan skrip daripada repositori projek. Jika GitHub tidak dapat dicapai, muat turun arkib keluaran melalui sambungan yang dipercayai dan bandingkan SHA-256 miliknya dengan jumlah semak rasmi. Jumlah semak binari tidak mengesahkan kesahihan skrip yang diperoleh daripada cermin pihak ketiga. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### S1: `mgy: command not found` sejurus selepas pemasangan?
Buka tab terminal baharu atau muat semula profil shell anda (`source ~/.zshrc` atau `source ~/.bashrc`).

### S2: `bind: address already in use` pada port `58900`?
Satu lagi tika `mgy` (selalunya `mgy service`) sedang berjalan. Semak dengan `mgy service status` atau `lsof -i :58900`, dan jalankan `mgy service stop` sebelum melancarkan di latar depan.

### S3: Amaran macOS Gatekeeper atau kebenaran ditolak pada Linux selepas salinan manual?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### S4: Pemadanan QR telefon tamat masa atau data selular 5G tidak dapat disambungkan?
1. **Wi-Fi yang sama**: Pastikan pengasingan AP penghala dimatikan dan kebenaran Rangkaian Setempat macOS diberikan;
2. **Data selular 5G**: Pastikan `mgy` sedang berjalan dan memaparkan subdomain kekal anda (`https://<8hex>.multigravity.app`) tanpa `CF_TUNNEL_ENABLED=0`;
3. **Laluan jauh hos sendiri**: Lihat [Panduan Relay Hos Sendiri (BYO-Relay)](self_hosted_relay_guide_en.md) atau [Panduan IPv6 Direct](ipv6_direct_guide_en.md).
