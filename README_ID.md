# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <b>Bahasa Indonesia</b> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Lanjutkan pekerjaan di Antigravity saat jauh dari meja kerja.**

Multigravity adalah aplikasi pendamping independen dan sumber terbuka berlisensi MIT untuk Google Antigravity. Tinjau perubahan dari ponsel, setujui perintah di layar terkunci atau Apple Watch, dan pantau kuota lima jam serta mingguan melalui widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Versi stabil v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/id.html) · [Kit Media](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Belum punya host? Coba mode demo luring di aplikasi seluler.

<p align="center">
  <img src="images/id/hero.jpg" alt="Multigravity — Pendamping Mobile Asli untuk Google Antigravity" width="760" />
</p>

## ⚡ Mulai Cepat

**1.** Pastikan komputer atau server tetap terhubung dengan aplikasi desktop Antigravity terbuka dan akun sudah masuk. Pada host tanpa antarmuka grafis, jalankan server CLI. Membuka antarmuka interaktif `agy` saja belum cukup. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Pilih satu cara pemasangan dan biarkan `mgy` berjalan di latar depan. Jika layanan sudah berjalan, langsung ke pemasangan perangkat.

- **Minta AI Desktop Memasang (Disarankan)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Baca https://multigravity.app/install.md lalu pasang dan konfigurasikan Multigravity (mgy) sebagai layanan latar belakang di komputer ini, kemudian tampilkan kode QR atau tautan penyandingan untuk ponsel saya.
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

- Opsional · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Opsional · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Pindai kode QR dengan aplikasi atau buka alamat yang ditampilkan gateway di peramban. Saat pertama kali berjalan di latar depan, kode muncul jika belum ada perangkat terpasang. Bila kedaluwarsa, tidak muncul, atau layanan sudah aktif, periksa `mgy service status` lalu jalankan `mgy pair` di host.

Buka percakapan pada host yang dituju. Jika daftar kosong, periksa ruang kerja, akun dan koneksi. Kode berlaku sekali selama 5 menit secara bawaan. Rahasiakan tautan dan kode QR.

> Pemasangan perangkat tidak memerlukan kata sandi Google di ponsel. Sesi yang melewati relai dienkripsi ujung ke ujung antara perangkat dan gateway Anda. [Keamanan](SECURITY.md) · [Privasi](PRIVACY.md)

## ✨ Fitur Utama

Multigravity terhubung ke ruang kerja melalui LAN, Tailscale, IPv6 atau relai yang dapat Anda kelola sendiri. Gunakan terminal PTY, Git Commit / Push, suara dupleks penuh dan Dynamic Island. Antarmuka dan notifikasi tersedia dalam 20 bahasa.

https://github.com/user-attachments/assets/b2465353-7c61-4a45-976f-8dcb974ddee8

<details>
<summary>Tangkapan layar</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_01_home_apns.jpg" alt="Ringkasan Terpadu & Push APNs Asli" /><br/><b>Ringkasan & Push APNs</b><br/><sub>Notifikasi persetujuan APNs asli, lencana status, tugas latar & bilah kuota 5 jam</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_02_island_widget.jpg" alt="Dynamic Island & Widget Layar Utama" /><br/><b>Dynamic Island & Widget</b><br/><sub>Status ringkas Dynamic Island + Widget Layar Utama 4×4 Kuota & Chat Aktif</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_03_island_approval.jpg" alt="Persetujuan Satu Ketuk di Dynamic Island" /><br/><b>Persetujuan Dynamic Island</b><br/><sub>Tekan lama untuk meluaskan lalu Izinkan atau Tolak perintah berisiko dari jauh</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_04_lockscreen_live.jpg" alt="Live Activity Layar Kunci & APNs" /><br/><b>Live Activity Layar Kunci</b><br/><sub>Pelacakan langkah langsung & tombol Izinkan/Tolak interaktif bersama APNs asli</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_05_quota_accounts.jpg" alt="Kuota Langsung & Pengalih Multi-Akun" /><br/><b>Akun & Kuota</b><br/><sub>Pengukur laju pakai 5 jam / mingguan & pindah akun Ultra / Pro / Gratis satu ketuk</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_06_token_history.jpg" alt="Peta Panas Riwayat Token 20 Minggu" /><br/><b>Riwayat Token & Biaya</b><br/><sub>Peta panas 20 minggu, rasio cache hit & rincian Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_07_model_picker.jpg" alt="Pemilih Model Dua Kolom Gemini 4 Neon" /><br/><b>Pemilih Model Dua Kolom</b><br/><sub>Geser cepat pilih Gemini 4 Neon (Extra/High), Orchestrator & Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_08_cmd_approval.jpg" alt="Gerbang Persetujuan Perintah Produksi Berisiko Tinggi" /><br/><b>Gerbang Persetujuan Keamanan</b><br/><sub>Ringkasan prapemeriksaan hanya-baca + pratinjau perintah persis dengan Izinkan/Tolak</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_09_swarm_hive.jpg" alt="Grafik Piksel Sarang Swarm Asli" /><br/><b>Sarang Swarm Asli</b><br/><sub>Topologi Sarang `/teamwork` setara desktop, lebah piksel & papan bersama langsung</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_10_plan_mermaid.jpg" alt="Tinjauan Rencana, Mermaid & Lanjutkan" /><br/><b>Tinjauan Rencana & Lanjutkan</b><br/><sub>Diagram alur Mermaid offline + rencana implementasi dengan satu ketuk Lanjutkan</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_11_workflow_subagents.jpg" alt="Subagent Multi-Agent Paralel" /><br/><b>Workflow Multi-Agent</b><br/><sub>Kartu status subagent paralel, penghitung langkah langsung & lompat detail instan</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/id/screen_12_changes_diff.jpg" alt="Perubahan Sesi & Tinjauan Diff Kode" /><br/><b>Perubahan Sesi & Diff</b><br/><sub>Laci ringkas file berubah dengan statistik selisih baris & diff kode inline</sub></td>
  </tr>
</table>

> Tangkapan layar · Demo Mode · Antigravity 2.36.0

### 📱 Dukungan Asli Layar Lipat iPhone Duo

Dirancang khusus untuk **iPhone Duo** dan iOS 27.1+: layar luar yang ringkas memanfaatkan bilah vertikal sisi kanan asli dengan judul navigasi chat terpusat; saat dibuka datar, antarmuka beralih mulus ke ruang kerja dua panel proporsional 342pt dengan bilah atas horizontal terpadu; pada **postur Buku 90°**, garis pemisah panel terkunci tepat di lipatan engsel fisik melalui `ReservedRegion (.division)`, sementara `ChatSessionStore` menjaga aliran streaming aktif, draf, dan posisi gulir tetap utuh saat dilipat, dibuka, maupun diputar.

<p align="center">
  <img src="images/id/duo_showcase.jpg" alt="Multigravity untuk iPhone Duo — Bilah Samping Layar Luar dan Ruang Kerja Dua Panel Postur Buku Selaras Engsel" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/id/duo_01_inner_workflow.jpg" alt="iPhone Duo Terbuka: Workflow Dua Panel dengan Subagent Paralel" /><br/><b>Terbuka 2 Panel · Subagent</b><br/><sub>Bilah samping 342pt + bilah atas terpadu: pantau sesi global & kuota 5 jam berdampingan dengan agent paralel</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/id/duo_02_inner_mermaid.jpg" alt="iPhone Duo Terbuka: Rencana Mermaid Offline dan Satu Ketuk Lanjutkan" /><br/><b>Terbuka 2 Panel · Rencana Mermaid</b><br/><sub>Tinjau diagram arsitektur Mermaid gelap offline & metrik di kanvas lebar, lalu ketuk Lanjutkan</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/id/duo_03_inner_step_plan.jpg" alt="iPhone Duo Terbuka: Kartu Rencana Langkah dan Pengatur Waktu Fokus Langsung" /><br/><b>Terbuka 2 Panel · Rencana Langkah</b><br/><sub>Daftar periksa langkah setara desktop, penghitung waktu fokus & tugas latar secara berdampingan</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Fitur lainnya</summary>

- **Launchpad Chat Baru Dua Keadaan & Sinkronisasi Model per Akun**: Beralih mulus antara mode Fokus Ringkas dan Jelajah Luas berisi perintah slash tersemat, template prompt, peluncur workflow, serta pintasan tersinkron lintas perangkat; menyinkronkan **preferensi model utama & sekunder per akun** di semua perangkat.
- **Kartu Rencana Langkah Setara Desktop, KaTeX Offline & Editor Layar Penuh Sesuai Kebutuhan**: **Kartu Rencana Langkah** asli, baris progres `Working` yang dapat diluaskan, **editor layar penuh non-destruktif sesuai kebutuhan**, **mode pengurutan percakapan**, **jeda otomatis gulir-ikut saat menggulir manual**, **Garis Besar Giliran sesi penuh, cache disk tail-window**, dan dekode trajektori streaming >64 MiB; penyorotan sintaks 180+ bahasa, kode inline kontras tinggi di mode terang (`#D97706`), diff kode inline tingkat kata, **render matematika KaTeX offline (dengan `mhchem` & font bawaan)**, perbaikan otomatis Mermaid, **pratinjau gambar HD dua tingkat**, **kartu pratinjau artifak HTML interaktif**, **MCP Apps (`ui://`) / Generative UI** bertema otomatis, serta pratinjau PDF lazy-load.
- **Kartu Keputusan Interaktif, Izin per Percakapan & Pratinjau Diff Berisiko Tinggi**: Dukungan penuh untuk pilihan tunggal & **pilihan ganda (`ask_question`)**, persetujuan perintah berisiko tinggi dengan tajuk ringkasan & pratinjau diff yang dapat diciutkan, **penyematan persetujuan di Agent Inbox**, persetujuan tulis terbatas cakupan, **override mode izin per percakapan** (`Review` / `Auto` / `Turbo` via ketuk berulang & pemilih geser ke atas), pencabutan izin plugin, serta otorisasi satu ketuk untuk workspace yang belum dipercaya.
- **Persetujuan Rencana, Laci Cabang `/btw`, Multi-Slash & Pengarsipan**: Eksekusi satu ketuk **Lanjutkan**, **pengarsipan percakapan**, percabangan Fork/Worktree, pengembalian kode (rollback), dan **beberapa perintah `/slash` berurutan** dalam satu pesan; **laci cabang `/btw` dan tulang pohon** yang dirancang ulang dengan penyisipan satu ketuk ke chat utama, serta chip `/skill` yang dapat diketuk untuk pratinjau.
- **Siklus Hidup Workflow Dinamis (`run_workflow`)**: Mulai cepat dari template workflow bawaan; cegat skrip orkestrasi Python dengan kartu persetujuan keamanan; visualisasi langsung pipeline tahapan, kisi subagent paralel berkelompok yang menampilkan **model runtime aktual** tiap agent, log terminal, dan artifak JSON terstruktur. Ketuk bilah status subagent yang sedang berjalan untuk langsung melompat ke detailnya.
- **Papan Swarm & Terminal Langsung**: Papan kolaborasi Swarm (`/swarm`) setara desktop dengan paginasi, **daftar bersarang Markdown penuh & tombol mengambang gulir ke bawah**, serta **sesi Swarm aktif yang otomatis naik ke atas dengan lencana lebah piksel beranimasi**; stream WebSocket terminal PTY asli, sakelar dinamis Server MCP, CRUD Memori Agent, dan kontrol subagent browser.
- **Otomasi Selaras Desktop & Pusat Tugas Global**: Buat otomasi lintas platform lewat **Buat dengan Prompt** atau editor cron (dengan gelembung prompt tugas terjadwal yang diciutkan secara default, ketuk untuk meluaskan, cadangan pemindaian lokal offline, dan pemicu "Jalankan Sekarang"); pantau tugas latar belakang global dengan pemantauan log terminal secara langsung.
- **Panggilan Suara Real-Time, Dikte & Narasi**: Protokol suara real-time full-duplex Antigravity didukung di seluruh platform (iOS menyertakan Peredam Gema Akustik / AEC tingkat perangkat keras); dikte suara streaming, narasi audio untuk jawaban, teks langsung, penyelaan percakapan alami, serta pemutaran multi-kecepatan.
- **Rincian Konteks Real-Time, Ringkasan Token & Kecepatan**: Bilah atas chat menampilkan cincin pemakaian konteks langsung, **inspeksi Rincian Konteks dengan lompatan klik ke 3 langkah pemakai terbesar**, ringkasan token sesi, petunjuk ambang ringkas, dan laju `TTFT / TPS`, disertai kartu penyelamat `/compact` satu ketuk otomatis saat mendekati batas.
- **Widget Kuota & Chat Aktif Semua Ukuran + Live Activities CarPlay (iOS)**: Paket WidgetKit lengkap mencakup `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) dan **`AgentStatusWidget` (Chat Aktif `Small`–`Large`)** di iPhone, iPad, StandBy, Widget CarPlay iOS 26, dan Desktop macOS — menampilkan sisa kuota 5 jam/7 hari langsung, hitung mundur reset real-time, segarkan satu ketuk, dan status multi-sesi; Dasbor CarPlay dan Smart Stack Apple Watch juga menampilkan langkah eksekusi langsung dua baris berkontras tinggi serta peringatan persetujuan.
- **Manajemen Kode & Workspace**: Filter proyek/chat inline pada daftar beranda, pembuatan workspace lokal, **kloning repositori GitHub rancangan ulang dengan pemilih direktori lokal, `mkdir`, progres asinkron & registrasi otomatis**, pencarian teks penuh instan lintas percakapan (SQLite FTS5), ekspor Markdown, diff `Perubahan` (`Changes`), `git status` cepat bercache + `Commit & Push` asli serta manajemen branch. Daftar percakapan dan gelembung chat otomatis menampilkan **lencana status PR GitHub real-time beserta popup detail**, berdampingan dengan perintah `/slash`, Panduan Tips & Gestur, dan papan kesehatan MCP/skill.
- **Kursor Lintas Perangkat & Periferal Fisik**: Mesin kursor Follow-Me menengahi sesi aktif secara cerdas antara desktop dan ponsel. Integrasi perangkat keras melalui `integrations/yoooclaw/` memungkinkan tombol push-to-talk wearable menyuntikkan suara langsung ke sesi yang aktif.

</details>

## 📊 Multigravity: Widget Pelacak Kuota Google Antigravity iOS & Android (5 Jam & Mingguan)

Multigravity menyediakan **widget layar utama dan layar kunci asli** untuk **iOS** (`WidgetKit`: Layar Kunci, Layar Utama, StandBy, iPad, CarPlay, Apple Watch) dan **Android**:

- **Pantau kuota 5 jam & mingguan secara langsung:** Lihat sisa persentase Gemini dan Claude lengkap dengan hitung mundur reset dan indikator laju pemakaian tanpa membuka aplikasi.
- **Notifikasi proaktif:** Terima peringatan push saat kuota menipis (`≤20%` / `≤5%`) dan saat reset lebih awal tersedia.
- **Arsitektur local-first:** Dalam pemakaian standar, gateway `mgy` terhubung langsung ke Antigravity di komputer Anda lewat LAN, Tailscale, IPv6, atau relay terenkripsi ujung-ke-ujung (`mgy-e2ee-v1`) tanpa perlu login Google di ponsel. [Panduan Widget Kuota](https://multigravity.app/id-quota-widget.html) · [Keamanan & E2EE](https://multigravity.app/id-security.html)

## 🔔 Multigravity: Persetujuan Layar Kunci & Dynamic Island + Google Antigravity `/swarm`

Pantau tugas multi-agen `/swarm` Google Antigravity dan setujui perintah terminal dari **iPhone, iPad, Apple Watch, dan Android** tanpa remote desktop (VNC/RDP) atau SSH/tmux:

- **Persetujuan satu ketukan di Layar Kunci, Dynamic Island & Apple Watch:** Notifikasi push APNs/FCM masuk meski aplikasi di latar belakang; tinjau perintah dan diff lalu izinkan atau tolak tanpa putus koneksi.
- **Tampilan Hive `/swarm` asli (dua panel di iPad):** Lihat status koordinator, seluruh worker paralel, serta badge model asli, dan ketuk untuk memeriksa riwayat tiap agen.
- **Sesi jarak jauh tetap aktif:** Host Sleep Guard mencegah komputer tidur saat tugas berjalan dan relay `mgy-e2ee-v1` menjaga koneksi tetap stabil saat berpindah Wi-Fi dan seluler. [Panduan `/swarm` & Persetujuan](https://multigravity.app/id-swarm-mobile.html) · [Aplikasi Resmi vs Multigravity](https://multigravity.app/id-mobile-guide.html)

## ❓ FAQ

**Bolehkah komputer dimatikan?**

Ruang kerja lokal memerlukan host yang aktif. Google Remote Agents bisa terus bekerja di cloud saat komputer mati. Google Remote Control terhubung ke host aktif dengan WebRTC terenkripsi secara langsung atau lewat relai. [Remote Control](https://antigravity.google/docs/remote-control/)

**Perlukah masuk ke Google di ponsel?**

Pasangkan dengan gateway Anda. Fitur opsional pergantian akun dapat membaca kredensial OAuth lokal, menghubungi Google untuk memperbaruinya dan memulai ulang Antigravity. Penyedia model pilihan Anda dapat memproses permintaan.

Jika diaktifkan, relai notifikasi memproses isi sebentar sebelum dikirim oleh Apple atau Google. Penyensoran ketat secara bawaan nonaktif. Atur `MGY_PUSH_REDACT=1` atau matikan notifikasi. AI eksternal dan webhook menerima data sesuai konfigurasi. [Keamanan](SECURITY.md) · [Privasi](PRIVACY.md)

**Mengapa unggahan 100 MiB gagal saat di luar rumah?**

Batas bawaan koneksi langsung adalah 200 MiB per berkas dan dapat diatur. Relai membatasi hingga 64 MiB atau nilai yang lebih rendah sesuai konfigurasi. Klien, jenis berkas, dan layanan tujuan bisa memberi batas tambahan.

**Versi mana yang sebaiknya dipakai?**

Pilih versi stabil untuk penggunaan sehari-hari. Lihat berkas pengujian yang tersedia di halaman Beta. Gunakan TestFlight untuk iOS. Ketersediaan bergantung pada grup. [Versi stabil](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Penandatanganan sendiri hanya tersedia jika Assets di halaman Beta memuat `*-unsigned.ipa`. Versi ini tidak menerima notifikasi APNs resmi atau pembaruan Live Activity jarak jauh.
- **Android** · Google Play mengelola pembaruan, memakai pemilih sistem dan notifikasi FCM standar. Direct menyediakan pembaruan dalam aplikasi, pemilih bawaan dan layanan latar depan dataSync. APK Beta termasuk Direct. Paket terpisah. Pembaruan di tempat memerlukan kanal sama, tanda tangan yang cocok, dan kode versi yang diizinkan. Direct v1.2.6 dan versi sebelumnya memiliki tanda tangan berbeda. Cadangkan sebelum mencopot dan memasang ulang satu kali.
- **Beta** · Pemanasan jendela lima jam secara bawaan nonaktif. Jika diaktifkan, fitur ini mengirim permintaan yang dapat menghabiskan kuota.

## Google Antigravity Mobile & Remote Control Resmi vs Multigravity

Perbandingan aplikasi asli. Akses juga bergantung pada jaringan, wilayah toko dan kebijakan organisasi. · 2026-12-26

| Aspek | Google Antigravity Mobile (Resmi) | Multigravity (Gratis · MIT Native) |
| :--- | :--- | :--- |
| **Platform & OS** | iOS / iPadOS 26+ · Android 14+ (ponsel, perangkat lipat, tablet; bahasa perangkat) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 bahasa) |
| **Kontrol Jarak Jauh & Persetujuan** | Persetujuan, balasan notifikasi Android, diff, pratinjau localhost, dikte & Swarm; Remote Agents cloud saat PC mati | Persetujuan satu ketuk layar kunci & Dynamic Island (APNs / FCM), Apple Watch 2 ketuk, diff, localhost & `/swarm` Hive |
| **Kuota & Alat Lokal** | [Ringkasan Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widget kuota 5j/mingguan (kuota aktif lokal, cadangan sesuai permintaan, pergantian otomatis bawaan nonaktif), kirim terjadwal, PTY, Git Commit / Push & Live Voice |
| **Koneksi & Wilayah** | Google Cloud / WebRTC terenkripsi; dibatasi di EEA, Britania Raya, Swiss; tanpa Gemini Enterprise | Gateway lokal `mgy` lewat LAN, Tailscale, IPv6 atau relay `mgy-e2ee-v1` / mandiri; tersedia di EEA, Britania Raya, Swiss & Enterprise ([Perbandingan Lengkap](https://multigravity.app/id-mobile-guide.html)) |

Aplikasi seluler Google dibatasi di EEA, Britania Raya dan Swiss. Gemini Enterprise belum didukung. Akun Gemini Team dan Workspace berbayar sesuai pemakaian yang memenuhi syarat mungkin memerlukan persetujuan admin. Web memiliki ketentuan tersendiri. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Perintah CLI & Konfigurasi

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Versi stabil · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Instalasi dan pemecahan masalah](docs/installation_and_testing_guide_id.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Untuk instalasi mandiri, `mgy update` mencari versi stabil lebih baru dan `mgy update --beta` mencari beta. Beta yang lebih baru tidak turun versi otomatis. Tunggu rilis stabil berikutnya atau cadangkan dan periksa kompatibilitas sebelum kembali secara manual. Untuk Homebrew gunakan `brew upgrade mgy`, dan untuk WinGet gunakan `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Ringkasan Arsitektur</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Relai bawaan tidak memerlukan konfigurasi manual cloudflared. Pemasang dapat mengunduhnya sebagai cadangan.

```bash
mgy service install  # Daftarkan layanan latar mulai otomatis asli (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Periksa status & log layanan (mendukung start / stop / restart / logs -f / uninstall)
mgy pair             # Buat kode QR pairing baru (mendukung -copy / -uri / -hub untuk kode Hub 6 karakter)
mgy hub              # Jalankan Hub multi-host (otomatis memindai host mgy LAN; mendukung -headless)
mgy hub pair <name>  # Pasangkan host mgy LAN yang ditemukan dengan kode konfirmasi 6 karakter
mgy cockpit          # Konfigurasikan layanan pelaporan Cockpit dan token akses
mgy cloudflare       # Konfigurasikan Cloudflare Tunnel (alias: mgy cf)
mgy list             # Tampilkan daftar perangkat terpasang
mgy help             # Tampilkan daftar perintah lengkap dan opsi peluncuran
```

- **Jalur Konfigurasi Default**: `~/.multigravity/.env` (otomatis memigrasikan `~/.antigravity-mobile/` lama).
- **Dokumentasi Lanjutan**: Jelajahi [Pusat Dokumentasi](docs/README.md) — termasuk [Panduan Integrasi & Pemecahan Masalah Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Panduan Relay Mandiri (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Panduan IPv6 Direct](docs/ipv6_direct_guide_en.md), [Panduan Hub Multi-Host](docs/hub_guide_en.md), [Panduan Pemasangan & Operasi](docs/installation_and_testing_guide_id.md), [Panduan Build iOS](docs/ios_build_guide_en.md), dan [Catatan Integrasi RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Pencopotan</summary>

> **Pencopotan** · Gunakan `mgy service uninstall` untuk menghapus layanan mulai otomatis saja. Hentikan proses latar depan secara terpisah. Secara bawaan skrip menghapus pengaturan dan pemasangan perangkat serta dapat menghentikan terowongan cloudflared lain. Unduh dan tinjau skrip dahulu. Contoh ini mempertahankan konfigurasi dan cloudflared. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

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

## Kompilasi dan kontribusi

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Keamanan](SECURITY.md) · [Privasi](PRIVACY.md)

Gunakan perangkat Go yang sesuai atau aktifkan pemilihan otomatis. `make test` menguji cmd dan internal, sedangkan `go test ./...` juga mencakup web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Kit Media](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Ekosistem Komunitas

Selain gateway CLI resmi `mgy` yang ringkas, pengembang komunitas juga membangun alat pendamping open-source independen di atas [kontrak resmi CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (oleh [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Detail #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Klien GUI & system tray ringan untuk gateway resmi `mgy` (Tauri v2 + Rust + React). Menggunakan langsung biner resmi `mgy` dan direktori data `~/.multigravity` tanpa mengubah logika inti gateway. Mendukung mode residen di system tray (otomatis melepas WebView saat jendela ditutup), pengelolaan proses tanpa jendela konsol beserta pencegahan proses yatim, pengambilalihan sekali klik untuk instans eksternal/layanan latar belakang, pairing QR resolusi tinggi dengan status langsung, pencabutan perangkat daring/luring, log langsung yang disensor, penyuntingan visual `.env` berbasis daftar izin, unduh `mgy` sekali klik (terverifikasi SHA-256), akselerasi proxy/mirror, serta lokalisasi penuh **20 bahasa** untuk antarmuka dan tray sejalan dengan `mgy` (termasuk tata letak RTL untuk bahasa Arab/Ibrani). Tersedia paket untuk **Windows (x64)** (installer & portabel), **macOS (Apple Silicon)** (`.dmg`), dan **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Proyek di atas dikelola secara independen oleh kontributor komunitas dan bukan artefak rilis resmi dari repositori ini. Silakan ajukan laporan bug atau saran fitur langsung di repositori proyek terkait.

---

<a id="telegram-group"></a>
## 💬 Komunitas & Masukan

### ✈️ Grup Telegram (Global)

Bergabunglah dengan grup Telegram resmi kami **[t.me/mgyapp](https://t.me/mgyapp)** untuk laporan bug, permintaan fitur, diskusi, dan info rilis terbaru!

<a id="wechat-group"></a>
### 💬 Grup Pengguna WeChat

Pindai kode QR utama di bawah ini di WeChat untuk menambahkan teman, lalu cantumkan **`mgy`** pada catatan permintaan pertemanan agar diundang ke **Grup Pengguna WeChat mgy**. Jika akun ini tidak dapat ditambahkan, buka kode QR cadangan di bawah:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Kode QR Grup WeChat Multigravity (tulis mgy untuk masuk grup)" width="260" />
</p>

<details>
  <summary>Tidak bisa ditambahkan? Lihat kode QR WeChat cadangan</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Kode QR WeChat Cadangan Multigravity (tulis mgy untuk masuk grup)" width="260" /><br/>
    <sub>Jika akun WeChat di atas tidak dapat ditambahkan, pindai kode QR cadangan ini dan tulis <b>mgy</b> pada catatan permintaan.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Dukung & Sponsor

**Multigravity** sepenuhnya gratis, open-source, bebas iklan, dan tanpa paywall pada fitur inti. Jika aplikasi ini menghemat waktu dalam alur kerja harian Anda, pertimbangkan untuk mentraktir kopi bagi pengembang di **Ko-fi** (PayPal / Visa / Mastercard, biaya platform 0%) atau **Afdian** (WeChat Pay / Alipay) — seluruh dukungan langsung digunakan untuk menanggung biaya infrastruktur berkelanjutan:

- 🌐 **Pool relay zero-knowledge multi-wilayah global (`mgy-relay`)** & bandwidth VPS
- 🔔 **Relay notifikasi push / APNs**, infrastruktur Cloudflare & hosting domain situs web
- 🍎 **Keanggotaan tahunan Apple Developer Program** (untuk distribusi resmi iOS App Store & TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Dukung Multigravity di Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Dukung Multigravity di Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Ucapan Terima Kasih

Perjalanan Multigravity dari percikan ide awal hingga menjadi pendamping lintas platform yang utuh tidak mungkin terwujud tanpa inspirasi, dukungan komunitas, dan kontribusi para mitra berikut:

- **[@k7airos](https://github.com/k7airos) (Akang · Pendiri komunitas Zaozao Jishi / 早早集市)**: Terima kasih telah membangun dan merawat komunitas tempat gagasan Multigravity pertama kali lahir pada September 2026 — mulai dari prototipe perdana dan rilis open-source pertama hingga pengujian lapangan awal dan diskusi jaringan. Akang juga menyumbangkan pull request komunitas pertama di repositori ini ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), yang memperbaiki failover endpoint seluler ke Tailscale/VPN pada iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Pendukung dan penguji inti sejak awal yang menyumbangkan gagasan desain utama untuk E2EE notifikasi push serta hub agregasi multi-node (`mgy hub`), sekaligus audit arsitektur dan batas keamanan Hub secara mendalam ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Pendukung dan pembangun bersama inti sejak awal (berkontribusi secara konsisten sejak PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), yang menyampaikan banyak investigasi bug lintas platform dari pemakaian nyata ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) serta memimpin peningkatan stabilitas dan fitur kunci — termasuk menghilangkan lag mengetik pada percakapan panjang di iOS, penyempurnaan Post-Compact Rehydration dengan filter cakupan per proyek, penampil/sakelar baca-saja Lifecycle Hooks, serta sinkronisasi izin notifikasi iOS dan perbaikan kartu zombi Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), dll.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Pendukung dan penguji inti sejak awal yang turut memecahkan kendala nyata sejak November 2026 — memperbaiki crash tab Plugin di seluler dan menambahkan dukungan indeks akun SQLite Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — lalu memperkuat keandalan backend inti pada data race Hub dan migrasi IP node, pengurutan probe Relay, konsistensi cache panel kuota, deteksi instans mati pada Inspector, serta rotasi log Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Kontributor inti open-source yang menghadirkan banyak penyempurnaan di seluruh lapisan stack, terutama dalam memoles **UX frontend iOS dan detail interaksi** — termasuk editor layar penuh in-place bergaya kaca buram, sebutan `@` sadar posisi kursor, pelindung tombol henti pasca-kirim, perbaikan penunjuk gulir-ke-bawah, override izin per percakapan, terjemahan langkah/proses berpikir secara lazy saat diluaskan, gestur geser 120Hz untuk melihat stempel waktu pesan dan durasi balasan AI, pengurutan percakapan drag-and-drop, kompatibilitas iOS 18+, optimasi rendering `@Observable`, serta parameterisasi build self-signing — di samping kontribusi besar pada mesin Roaming Drafts lintas perangkat, dukungan API Bantuan AI kustom, lokalisasi Desktop/Web, serta penguatan konkurensi, keamanan, dan performa gateway Go.

Kami juga sangat berterima kasih kepada **[seluruh kontributor open-source](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** yang telah mengirimkan pull request, melaporkan bug, menyempurnakan dokumentasi dan terjemahan, maupun berbagi masukan di komunitas — setiap kontribusi membantu menjadikan Multigravity semakin baik.

---

## 📄 Lisensi

Proyek ini dilisensikan di bawah [Lisensi MIT](LICENSE). Issue dan Pull Request sangat kami sambut!
