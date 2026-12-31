# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <b>Bahasa Melayu</b></sub></p>

**Teruskan kerja dengan Antigravity apabila anda jauh dari meja.**

Multigravity ialah aplikasi pendamping bebas dan sumber terbuka bagi Google Antigravity di bawah lesen MIT. Semak perubahan pada telefon, luluskan arahan melalui skrin kunci atau Apple Watch dan pantau kuota lima jam serta mingguan dalam widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Versi stabil v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/ms.html) · [Kit Media](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Belum ada hos? Cuba mod demo luar talian dalam aplikasi mudah alih.

<p align="center">
  <img src="images/ms/hero.jpg" alt="Multigravity — Aplikasi Pendamping Mudah Alih Asli untuk Google Antigravity" width="760" />
</p>

## ⚡ Mula Pantas

**1.** Pastikan komputer atau pelayan dalam talian dengan aplikasi desktop Antigravity terbuka dan akaun dilog masuk. Pada hos tanpa antara muka grafik, mulakan pelayan CLI. Membuka antara muka interaktif `agy` sahaja tidak mencukupi. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Pilih satu kaedah pemasangan dan biarkan `mgy` berjalan di latar depan. Jika perkhidmatan sudah berjalan, teruskan ke pemadanan.

- **Minta AI Komputer Pasang (Disyorkan)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Baca https://multigravity.app/install.md dan pasang Multigravity (mgy) sebagai perkhidmatan latar belakang pada komputer ini, kemudian tunjukkan kod QR atau pautan gandingan kepada saya.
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

- Pilihan · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Pilihan · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Imbas kod QR dalam aplikasi atau buka alamat gerbang dalam pelayar. Kod muncul semasa pelancaran pertama di latar depan jika tiada peranti dipadankan. Jika kod tamat tempoh, tidak muncul atau perkhidmatan sedang berjalan, semak `mgy service status` kemudian jalankan `mgy pair` pada hos.

Buka perbualan pada hos yang betul. Jika senarai kosong, semak ruang kerja, akaun dan sambungan. Secara lalai, kod sah untuk sekali penggunaan dalam 5 minit. Rahsiakan kod QR dan pautan.

> Pemadanan tidak memerlukan kata laluan Google pada telefon. Sesi melalui geganti disulitkan hujung ke hujung antara peranti dan gerbang anda. [Keselamatan](SECURITY.md) · [Privasi](PRIVACY.md)

## ✨ Ciri Utama

Multigravity bersambung ke ruang kerja melalui LAN, Tailscale, IPv6 atau geganti yang boleh dihoskan sendiri. Gunakan terminal PTY, Git Commit / Push, suara dupleks penuh dan Dynamic Island. Antara muka dan pemberitahuan menyokong 20 bahasa.

https://github.com/user-attachments/assets/37d2d008-9788-4080-9147-0afcea886e17

<details>
<summary>Tangkapan skrin</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_01_home_apns.jpg" alt="Ringkasan Bersepadu & Pemberitahuan APNs Asli" /><br/><b>Ringkasan & Pemberitahuan APNs</b><br/><sub>Makluman kelulusan APNs asli, lencana status, tugas latar belakang & bar kuota 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_02_island_widget.jpg" alt="Dynamic Island & Widget Skrin Utama" /><br/><b>Dynamic Island & Widget</b><br/><sub>Status padat Dynamic Island + Widget Skrin Utama 4×4 untuk Kuota & Sembang Aktif</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_03_island_approval.jpg" alt="Kelulusan Satu Ketikan di Dynamic Island" /><br/><b>Kelulusan Dynamic Island</b><br/><sub>Tekan lama untuk kembangkan dan Benarkan atau Tolak arahan berisiko dari jauh</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_04_lockscreen_live.jpg" alt="Aktiviti Langsung Skrin Kunci & APNs" /><br/><b>Aktiviti Langsung Skrin Kunci</b><br/><sub>Penjejakan langkah langsung & butang interaktif Benarkan/Tolak bersama APNs asli</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_05_quota_accounts.jpg" alt="Kuota Langsung & Penukar Berbilang Akaun" /><br/><b>Akaun & Kuota</b><br/><sub>Meter kadar guna 5h / mingguan & pertukaran pantas akaun Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_06_token_history.jpg" alt="Sejarah Token & Peta Haba 20 Minggu" /><br/><b>Sejarah Token & Penggunaan</b><br/><sub>Peta haba 20 minggu, kadar hit cache & pecahan Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_07_model_picker.jpg" alt="Pemilih Model Dua Lajur Gemini 4 Neon" /><br/><b>Pemilih Model Dua Lajur</b><br/><sub>Pilih pantas Gemini 4 Neon (Extra/High), Orchestrator & Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_08_cmd_approval.jpg" alt="Pintu Kelulusan Keselamatan Arahan Pengeluaran" /><br/><b>Pintu Kelulusan Keselamatan</b><br/><sub>Ringkasan pra-semakan baca sahaja + pratonton arahan tepat dengan Benarkan/Tolak</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_09_swarm_hive.jpg" alt="Graf Sarang Piksel Swarm Asli" /><br/><b>Sarang Swarm Asli</b><br/><sub>Topologi sarang <code>/teamwork</code> bertaraf desktop, lebah piksel & papan kongsi langsung</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_10_plan_mermaid.jpg" alt="Semakan Pelan, Mermaid & Teruskan" /><br/><b>Semakan Pelan & Teruskan</b><br/><sub>Carta alir Mermaid luar talian + pelan pelaksanaan dengan butang Teruskan satu ketikan</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_11_workflow_subagents.jpg" alt="Sub-Ejen Selari dalam Aliran Kerja" /><br/><b>Aliran Kerja Berbilang Ejen</b><br/><sub>Kad status sub-ejen selari, kiraan langkah langsung & capaian butiran serta-merta</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ms/screen_12_changes_diff.jpg" alt="Perubahan Sesi & Semakan Code Diff" /><br/><b>Perubahan & Code Diff</b><br/><sub>Laci padat fail diubah dengan statistik baris & perbandingan diff kod sebaris</sub></td>
  </tr>
</table>

> Tangkapan skrin · Demo Mode · Antigravity 2.39.0

### 📱 Sokongan Asli Peranti Boleh Lipat iPhone Duo

Dibina khusus untuk **iPhone Duo** dan iOS 27.1+: skrin luaran yang padat memanfaatkan rel menegak sisi asli dan tajuk navigasi sembang di tengah; apabila dibuka rata, antara muka bertukar kepada ruang kerja dwi-panel berkadar dengan bar sisi 342pt serta bar atas mendatar seragam; dalam **postur Buku 90° (Book)**, pembahagi melekat tepat pada lipatan engsel fizikal melalui `ReservedRegion (.division)`, manakala `ChatSessionStore` mengekalkan strim aktif, draf dan kedudukan tatalan secara lancar merentasi peralihan lipat, buka dan putaran.

<p align="center">
  <img src="images/ms/duo_showcase.jpg" alt="Multigravity untuk iPhone Duo — Rel Skrin Luaran Padat dan Ruang Kerja Pisah Sejajar Lipatan dalam Postur Buku" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/ms/duo_01_inner_workflow.jpg" alt="iPhone Duo Dibuka: Ruang Kerja Dwi-Panel dengan Sub-Ejen Selari" /><br/><b>Skrin Terbuka · Sub-Ejen</b><br/><sub>Bar sisi 342pt + bar atas seragam: pantau sesi & kuota 5h di sebelah ejen selari</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ms/duo_02_inner_mermaid.jpg" alt="iPhone Duo Dibuka: Pelan Mermaid Luar Talian dan Butang Teruskan" /><br/><b>Skrin Terbuka · Pelan Mermaid</b><br/><sub>Semak rajah seni bina Mermaid gelap & metrik pada kanvas lebar, lalu ketik Teruskan</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ms/duo_03_inner_step_plan.jpg" alt="iPhone Duo Dibuka: Kad Pelan Langkah dan Pemasa Fokus Langsung" /><br/><b>Skrin Terbuka · Pelan Langkah</b><br/><sub>Senarai semak langkah bertaraf desktop, pemasa fokus & tugas latar belakang bersebelahan</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Ciri lain</summary>

- **Panel Pelancar Sembang Baharu Dua Keadaan & Penyegerakan Model Mengikut Akaun**: Bertukar lancar antara paparan Fokus Padat dan Teroka Luas dengan arahan slash tersemat, templat prompt, pelancar aliran kerja dan pintasan yang disegerakkan merentas peranti; menyegerakkan **pilihan model utama & sekunder bagi setiap akaun** di semua peranti anda.
- **Kad Pelan Langkah Bertaraf Desktop, KaTeX Luar Talian & Penyunting Skrin Penuh Atas Permintaan**: **Kad Pelan Langkah** asli, baris kemajuan `Working` boleh kembang, **penyunting skrin penuh atas permintaan tanpa kehilangan draf**, **mod isihan sembang**, **jeda tatalan automatik semasa tatalan manual**, **rangka pusingan sesi penuh, cache cakera tetingkap hujung** dan penyahkodan trajektori strim >64 MiB; penyorotan sintaks untuk 180+ bahasa, kod sebaris kontras tinggi dalam mod cerah (`#D97706`), perbezaan kod sebaris peringkat perkataan, **paparan formula matematik KaTeX luar talian (dengan `mhchem` & fon terbenam)**, pembaikan automatik Mermaid, **pratonton imej HD dua tahap**, **kad pratonton artifak HTML interaktif**, **MCP Apps (`ui://`) / Generative UI** mengikut tema dan pratonton PDF muatan malas.
- **Kad Keputusan Interaktif, Kebenaran Mengikut Sembang & Pratonton Diff Berisiko Tinggi**: Sokongan penuh `ask_question` pilihan tunggal & **berbilang pilihan**, kelulusan arahan berisiko tinggi dengan pengepala ringkasan dan pratonton diff boleh lipat, **penyematan kelulusan dalam Agent Inbox**, kelulusan tulis berskop, **penggantian mod kebenaran bagi setiap sembang** (`Review` / `Auto` / `Turbo` melalui ketik pusingan atau pemilih gelongsor), pembatalan kebenaran pemalam dan pengesahan ruang kerja tidak dipercayai dalam satu ketikan.
- **Kelulusan Pelan, Laci Cawangan `/btw`, Pelbagai Arahan Slash & Pengarkiban**: Pelaksanaan pelan satu ketikan dengan butang **Teruskan** (`Proceed`), **pengarkiban sembang**, percabangan Fork/Worktree, pemulihan kod terdahulu serta **pelbagai arahan `/slash` tersusun** dalam satu mesej; **laci cawangan `/btw` yang direka bentuk semula dengan struktur pokok** serta sisipan satu ketikan ke sembang utama, dan pil `/skill` dengan pratonton ketik.
- **Kitaran Hayat Aliran Kerja Dinamik (`run_workflow`)**: Mula pantas daripada templat aliran kerja terbina dalam; pintas skrip orkestrasi Python dengan kad kelulusan keselamatan; paparan langsung saluran paip peringkat, grid terkumpul sub-ejen selari yang memaparkan **model masa larian sebenar** setiap ejen, log terminal serta artifak JSON berstruktur. Ketik bar status sub-ejen aktif untuk terus masuk ke butirannya.
- **Papan Swarm & Terminal Langsung**: Papan kerjasama Swarm (`/swarm`) bertaraf desktop dengan penomboran halaman, **senarai bersarang Markdown penuh & butang terapung tatal ke bawah**, serta **sesi Swarm aktif diangkat ke atas dengan lencana lebah piksel beranimasi**; strim WebSocket terminal PTY asli, suis pelayan MCP dinamik, pengurusan penuh Memori Ejen (Agent Memories CRUD) dan kawalan sub-ejen pelayar.
- **Automasi Sejajar Desktop & Pusat Tugas Sejagat**: Cipta automasi merentas semua platform melalui **Cipta dengan Prompt** atau penyunting cron (dengan gelembung prompt tugas berjadual yang dilipat secara lalai dan dibuka dengan ketikan, sandaran imbasan setempat luar talian serta pencetus **Jalankan Sekarang**); pantau tugas latar belakang sejagat dengan aliran log terminal secara langsung.
- **Panggilan Suara Masa Nyata, Rencana Suara & Bacaan Audio**: Protokol suara masa nyata dupleks penuh Antigravity disokong pada semua platform (iOS menyertakan Pembatalan Gema Akustik / AEC peringkat perkakasan); rencana suara penstriman, bacaan audio jawapan, sari kata langsung, sampukan perbualan semula jadi dan kawalan kelajuan main balik.
- **Pecahan Konteks Masa Nyata, Ringkasan Token & Daya Pemprosesan**: Bar atas sembang memaparkan cincin penggunaan konteks masa nyata, **semakan Pecahan Konteks (Context Breakdown) dengan lompatan terus ke 3 langkah penggunaan tertinggi**, ringkasan token sesi, petunjuk ambang pemampatan dan kadar `TTFT / TPS`, berserta kad penyelamat automatik `/compact` satu ketikan apabila menghampiri had.
- **Widget Penuh Kuota & Sembang Aktif + Aktiviti Langsung CarPlay (iOS)**: Suit WidgetKit lengkap merangkumi `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) dan **`AgentStatusWidget` (Sembang Aktif `Small`–`Large`)** pada iPhone, iPad, StandBy, Widget CarPlay iOS 26 dan Desktop macOS — memaparkan baki 5h/7d masa nyata, kiraan detik tetapan semula, muat semula satu ketikan dan status berbilang sesi; papan pemuka CarPlay serta Smart Stack Apple Watch turut memaparkan langkah pelaksanaan langsung dua baris berkontras tinggi dan makluman kelulusan.
- **Pengurusan Kod & Ruang Kerja**: Penapisan projek dan sembang sebaris pada senarai utama, penciptaan ruang kerja setempat, **pengklonan repositori GitHub yang direka bentuk semula dengan pemilih direktori setempat, `mkdir`, kemajuan tak segerak & pendaftaran automatik**, carian teks penuh pantas merentas semua sembang (SQLite FTS5), eksport Markdown, semakan diff dalam **Perubahan** (`Changes`), `git status` pantas bercache + `Commit & Push` asli serta pengurusan cabang **Git**. Senarai sembang dan gelembung mesej secara automatik memaparkan **pil status GitHub PR masa nyata dan tetingkap butiran**, di samping arahan `/slash`, Panduan Petua & Gerak Isyarat serta papan kesihatan MCP/kemahiran.
- **Kursor Merentas Peranti & Peranti Perkakasan**: Enjin kursor Follow-Me menyelaraskan sesi aktif secara pintar antara desktop dengan telefon pintar. Integrasi perkakasan melalui `integrations/yoooclaw/` membolehkan butang tekan-untuk-bercakap (Push-to-Talk) boleh pakai menyuntik suara terus ke dalam sesi aktif.

</details>

## 📊 Multigravity: Widget Penjejak Kuota Google Antigravity iOS & Android (5 Jam & Mingguan)

Multigravity menyediakan **widget skrin utama dan skrin kunci natif** untuk **iOS** (`WidgetKit`: Skrin Kunci, Skrin Utama, StandBy, iPad, CarPlay dan Apple Watch) serta **Android**:

- **Pantau baki kuota 5 jam dan mingguan secara langsung:** Lihat peratusan baki Gemini dan Claude bersama undur masa tetapan semula serta penunjuk kadar penggunaan tanpa membuka aplikasi.
- **Makluman proaktif:** Terima pemberitahuan tolak dalam Bahasa Melayu apabila kuota rendah (`≤20%` / `≤5%`) dan apabila tetapan semula awal tersedia.
- **Seni bina utamakan setempat:** Dalam penggunaan lalai, get laluan `mgy` berhubung terus ke Antigravity pada komputer anda melalui LAN, Tailscale, IPv6 atau geganti tersulit hujung-ke-hujung (`mgy-e2ee-v1`) tanpa log masuk Google pada telefon. [Panduan Widget Kuota](https://multigravity.app/ms-quota-widget.html) · [Keselamatan & E2EE](https://multigravity.app/ms-security.html)

## 🔔 Multigravity: Kelulusan Skrin Kunci & Dynamic Island + Google Antigravity `/swarm`

Pantau tugas berbilang ejen `/swarm` Google Antigravity dan luluskan arahan terminal daripada **iPhone, iPad, Apple Watch dan Android** tanpa desktop jauh (VNC/RDP) atau SSH/tmux mudah alih:

- **Kelulusan satu ketikan pada Skrin Kunci, Dynamic Island & Apple Watch:** Pemberitahuan APNs/FCM tiba walaupun aplikasi di latar belakang; semak arahan dan diff lalu benarkan atau tolak tanpa terputus sambungan.
- **Paparan sarang `/swarm` natif (dwi-anak tetingkap pada iPad):** Lihat penyelaras, status semua worker selari dan lencana model sebenar, kemudian ketik untuk membuka transkrip mana-mana ejen.
- **Aliran jauh berterusan:** Host Sleep Guard menghalang komputer daripada tidur semasa tugas aktif dan geganti `mgy-e2ee-v1` mengekalkan sesi yang stabil antara Wi-Fi dan data mudah alih. [Panduan `/swarm` & Kelulusan](https://multigravity.app/ms-swarm-mobile.html) · [Aplikasi Rasmi vs Multigravity](https://multigravity.app/ms-mobile-guide.html)

## ❓ Soalan Lazim (FAQ)

**Bolehkah saya mematikan komputer?**

Ruang kerja setempat memerlukan hos dalam talian. Google Remote Agents boleh terus berjalan dalam awan semasa komputer dimatikan. Google Remote Control bersambung ke hos dalam talian melalui WebRTC yang disulitkan secara terus atau melalui geganti. [Remote Control](https://antigravity.google/docs/remote-control/)

**Perlukah saya log masuk ke Google pada telefon?**

Padankan peranti dengan gerbang sendiri. Pilihan pertukaran akaun boleh membaca kelayakan OAuth setempat, menghubungi Google untuk memperbaharuinya dan memulakan semula Antigravity. Penyedia model pilihan anda mungkin memproses permintaan.

Jika pemberitahuan diaktifkan, geganti memproses kandungan seketika sebelum dihantar oleh Apple atau Google. Penyamaran ketat dimatikan secara lalai. Tetapkan `MGY_PUSH_REDACT=1` atau matikan pemberitahuan. Perkhidmatan AI luaran dan webhook menerima data mengikut tetapan. [Keselamatan](SECURITY.md) · [Privasi](PRIVACY.md)

**Mengapa muat naik 100 MiB gagal apabila di luar rumah?**

Had lalai sambungan terus ialah 200 MiB setiap fail dan boleh diubah. Melalui geganti, hadnya 64 MiB atau nilai lebih rendah yang ditetapkan. Klien, jenis fail dan perkhidmatan destinasi mungkin mengenakan had tambahan.

**Versi mana yang patut saya gunakan?**

Pilih versi stabil untuk kegunaan harian. Semak fail ujian di halaman Beta. Untuk iOS, gunakan TestFlight. Ketersediaan bergantung pada kumpulan. [Versi stabil](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Tandatangan sendiri hanya tersedia jika Assets di halaman Beta menyenaraikan `*-unsigned.ipa`. Binaan ini tidak menerima pemberitahuan APNs rasmi atau kemas kini jauh Aktiviti Langsung.
- **Android** · Google Play mengurus kemas kini, menggunakan pemilih sistem dan pemberitahuan FCM standard. Direct menawarkan kemas kini dalam aplikasi, pemilih terbina dalam dan perkhidmatan dataSync di latar depan. APK Beta tergolong dalam Direct. Pakej berasingan. Kemas kini di tempat memerlukan saluran sama, tandatangan sepadan dan kod versi yang dibenarkan. Direct v1.2.6 dan versi lama mempunyai tandatangan berbeza. Buat sandaran sebelum menyahpasang dan memasang semula sekali.
- **Beta** · Pemanasan awal tetingkap lima jam dimatikan secara lalai. Apabila diaktifkan, permintaan yang dihantar mungkin menggunakan kuota.

## Google Antigravity Mobile & Remote Control Rasmi vs Multigravity

Perbandingan aplikasi asli. Akses turut bergantung pada rangkaian, rantau kedai dan dasar organisasi. · 2026-12-26

| Aspek | Google Antigravity Mobile (Rasmi) | Multigravity (Percuma · MIT Natif) |
| :--- | :--- | :--- |
| **Platform & OS** | iOS / iPadOS 26+ · Android 14+ (telefon, peranti boleh lipat, tablet; bahasa peranti) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 bahasa) |
| **Kawalan Jauh & Kelulusan** | Kelulusan, balasan pemberitahuan Android, perbezaan kod, pratonton localhost, imlak & Swarm; Remote Agents awan walaupun PC ditutup | Kelulusan satu ketik skrin kunci & Dynamic Island (APNs / FCM), Apple Watch 2 ketik, perbezaan kod, localhost & `/swarm` Hive |
| **Kuota & Alat Setempat** | [Gambaran Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widget kuota 5j/mingguan (akaun aktif setempat, sandaran atas permintaan, pertukaran automatik dimatikan secara lalai), hantar berjadual, PTY, Git Commit / Push & Live Voice |
| **Sambungan & Rantau** | Google Cloud / WebRTC tersulit; sekatan di EEA, UK & Switzerland; tiada Gemini Enterprise | Gerbang setempat `mgy` melalui LAN, Tailscale, IPv6 atau geganti `mgy-e2ee-v1` / hos sendiri; berfungsi di EEA, UK, Switzerland & Enterprise ([Perbandingan Penuh](https://multigravity.app/ms-mobile-guide.html)) |

Aplikasi asli Google tertakluk pada sekatan di EEA, UK dan Switzerland. Gemini Enterprise tidak disokong pada peranti mudah alih. Akaun Gemini Team dan Workspace bayar ikut penggunaan yang layak mungkin memerlukan kelulusan pentadbir. Web mempunyai syarat tersendiri. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Arahan CLI & Konfigurasi

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Versi stabil · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Pemasangan dan penyelesaian masalah](docs/installation_and_testing_guide_ms.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Bagi pemasangan kendiri, `mgy update` mencari versi stabil lebih baharu dan `mgy update --beta` versi ujian. Beta yang lebih baharu tidak diturunkan secara automatik. Tunggu versi stabil seterusnya atau sandarkan dan semak keserasian sebelum kembali secara manual. Untuk Homebrew gunakan `brew upgrade mgy`, dan untuk WinGet gunakan `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Gambaran Keseluruhan Seni Bina</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Geganti lalai tidak memerlukan konfigurasi cloudflared secara manual. Pemasang mungkin memuat turunnya sebagai sandaran.

```bash
mgy service install  # Daftar perkhidmatan latar belakang auto-mula asli (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Semak status perkhidmatan & log (menyokong start / stop / restart / logs -f / uninstall)
mgy pair             # Jana kod QR gandingan baharu (menyokong -copy / -uri / -hub bagi kod Hub 6 aksara)
mgy hub              # Jalankan Hub berbilang hos (mengimbas hos mgy LAN secara automatik; menyokong -headless)
mgy hub pair <name>  # Gandingkan hos mgy LAN yang dikesan dengan kod pengesahan 6 aksara
mgy cockpit          # Konfigurasi perkhidmatan pelaporan Cockpit dan token capaian
mgy cloudflare       # Konfigurasi terowong Cloudflare (alias: mgy cf)
mgy list             # Senaraikan peranti yang digandingkan
mgy help             # Paparkan senarai penuh arahan dan pilihan permulaan
```

- **Laluan Konfigurasi Lalai**: `~/.multigravity/.env` (memindahkan direktori lama `~/.antigravity-mobile/` secara automatik).
- **Dokumentasi Lanjutan**: Layari [Pusat Dokumentasi](docs/README.md) — termasuk [Panduan Integrasi & Penyelesaian Masalah Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Panduan Relay Hos Sendiri (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Panduan IPv6 Direct](docs/ipv6_direct_guide_en.md), [Panduan Hub Berbilang Hos](docs/hub_guide_en.md), [Panduan Pemasangan & Operasi](docs/installation_and_testing_guide_ms.md), [Panduan Binaan iOS](docs/ios_build_guide_en.md) dan [Nota Integrasi RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Nyahpasang</summary>

> **Nyahpasang** · Gunakan `mgy service uninstall` untuk membuang perkhidmatan permulaan sahaja. Hentikan proses latar depan secara berasingan. Secara lalai skrip memadam tetapan serta rekod pemadanan dan boleh menghentikan terowong cloudflared lain. Muat turun dan semak skrip dahulu. Contoh ini mengekalkan tetapan dan cloudflared. Untuk Homebrew gunakan `brew uninstall mgy`, dan untuk WinGet gunakan `winget uninstall GHSaiMo.Multigravity`.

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

## Bina daripada sumber dan sumbang

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Keselamatan](SECURITY.md) · [Privasi](PRIVACY.md)

Gunakan alatan Go yang sepadan atau aktifkan pemilihan automatik. `make test` menguji cmd dan internal. `go test ./...` turut merangkumi web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Kit Media](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Ekosistem Komuniti

Selain get laluan CLI rasmi `mgy` yang ringan, pembangun komuniti turut membina alat pendamping sumber terbuka secara bebas berasaskan [kontrak rasmi CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (oleh [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Penerangan #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Klien GUI & dulang sistem ringan untuk get laluan rasmi `mgy` (Tauri v2 + Rust + React). Ia menggunakan semula binari rasmi `mgy` dan direktori data `~/.multigravity` tanpa mengubah logik teras get laluan. Menyokong operasi di dulang sistem (melepaskan WebView secara automatik apabila tetingkap ditutup), penyeliaan proses tanpa tetingkap konsol dengan perlindungan proses yatim, pengambilalihan satu klik untuk instans luaran/perkhidmatan latar belakang, gandingan QR resolusi tinggi dengan status masa nyata, pembatalan peranti dalam talian/luar talian, log langsung yang disunting rapi, penyuntingan visual `.env` mengikut senarai dibenarkan, muat turun `mgy` satu klik (disahkan SHA-256), pecutan proksi/cermin serta penyetempatan penuh **20 bahasa** bagi antaramuka dan dulang sistem sepadan dengan `mgy` (termasuk susun atur RTL bagi bahasa Arab/Ibrani). Pakej tersedia untuk **Windows (x64)** (pemasang & mudah alih), **macOS (Apple Silicon)** (`.dmg`) dan **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Projek yang disenaraikan di atas diselenggara secara bebas oleh penyumbang komuniti dan bukan artifak keluaran rasmi repositori ini. Sila laporkan isu atau cadangan ciri secara terus di repositori projek berkenaan.

---

<a id="telegram-group"></a>
## 💬 Komuniti & Maklum Balas

### ✈️ Kumpulan Telegram (Global)

Sertai kumpulan Telegram rasmi kami di **[t.me/mgyapp](https://t.me/mgyapp)** untuk laporan pepijat, cadangan ciri baharu, perbincangan dan kemas kini keluaran!

<a id="wechat-group"></a>
### 💬 Kumpulan Pengguna WeChat

Imbas kod QR utama di bawah dalam WeChat untuk menambah kenalan, dan sertakan **`mgy`** dalam nota permintaan rakan supaya anda dijemput ke **Kumpulan Pengguna WeChat mgy**. Jika akaun ini tidak dapat ditambah, buka kod QR sandaran di bawah:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Kod QR Kumpulan WeChat Multigravity (nyatakan mgy untuk menyertai kumpulan)" width="260" />
</p>

<details>
  <summary>Tidak dapat ditambah? Paparkan kod QR WeChat sandaran</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Kod QR WeChat Sandaran Multigravity (nyatakan mgy untuk menyertai kumpulan)" width="260" /><br/>
    <sub>Jika akaun WeChat di atas tidak dapat ditambah, imbas kod QR sandaran ini dan sertakan <b>mgy</b> dalam nota permintaan.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Tajaan & Sokongan

**Multigravity** adalah percuma sepenuhnya, bersumber terbuka, bebas iklan dan tanpa sekatan bayaran bagi ciri teras. Jika ia menjimatkan masa dalam aliran kerja harian anda, pertimbangkan untuk membelanja pembangun secawan kopi di **Ko-fi** (PayPal / Visa / Mastercard, fi platform 0%) atau **Afdian** (WeChat Pay / Alipay) — semua tajaan disalurkan terus untuk menampung kos infrastruktur berterusan:

- 🌐 **Kolam geganti tanpa pengetahuan berbilang wilayah sejagat (`mgy-relay`)** & lebar jalur VPS
- 🔔 **Geganti pemberitahuan APNs**, infrastruktur Cloudflare & pengehosan domain laman web
- 🍎 **Keahlian tahunan Apple Developer Program** (untuk pengedaran rasmi di App Store & TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Sokong Multigravity di Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Taja Multigravity di Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Penghargaan

Perjalanan Multigravity daripada cetusan ilham awal hingga menjadi pendamping merentas platform yang menyeluruh tidak mungkin tercapai tanpa inspirasi, sokongan komuniti dan sumbangan rakan-rakan berikut:

- **[@k7airos](https://github.com/k7airos) (Akang · Pengasas komuniti Zaozao Jishi / 早早集市)**: Terima kasih kerana membina dan memupuk komuniti tempat bermulanya Multigravity pada September 2026 — daripada prototaip pertama dan keluaran sumber terbuka sulung hinggalah ujian lapangan awal serta perbincangan rangkaian. Akang juga menyumbangkan pull request komuniti yang pertama di repositori ini ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), membaiki peralihan kegagalan titik akhir selular-ke-Tailscale/VPN pada iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Penyokong dan penguji teras awal yang menyumbang idea reka bentuk utama bagi penyulitan E2EE pemberitahuan tolak dan hab pengagregatan berbilang nod (`mgy hub`), di samping audit mendalam terhadap seni bina Hub dan sempadan keselamatannya ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Penyokong dan pembangun bersama teras awal (menyumbang secara berterusan sejak PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), yang menghasilkan pelbagai siasatan pepijat dunia sebenar merentas platform ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) serta menerajui penambahbaikan kestabilan dan ciri utama — termasuk menghapuskan lengah menaip dalam perbualan panjang di iOS, mempertingkat Post-Compact Rehydration dengan penapis skop mengikut projek, pemapar/suis baca-sahaja Lifecycle Hooks, serta penyegerakan kebenaran pemberitahuan iOS dan pembaikan kad zombi Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), dsb.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Penyokong dan penguji teras awal yang membantu menyelesaikan isu persekitaran sebenar sejak November 2026 — membaiki ranap tab Pemalam pada mudah alih dan menambah sokongan indeks akaun SQLite Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — kemudian memperkukuh kebolehpercayaan bahagian belakang teras melibatkan data race Hub dan penghijrahan IP nod, pengisihan kuar Relay, ketekalan cache panel kuota, pengesanan tika mati Inspector serta pusingan log Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Penyumbang teras sumber terbuka yang melaksanakan penambahbaikan meluas merentasi keseluruhan tindanan, khususnya memperhalusi **pengalaman pengguna (UX) bahagian hadapan iOS dan perincian interaksi** — termasuk penyunting skrin penuh setempat berkaca kabur, sebutan `@` peka kursor, perlindungan henti tidak sengaja selepas penghantaran, pembaikan penatalan ke bawah, penggantian kebenaran bagi setiap sembang, terjemahan malas langkah/pemikiran semasa dikembangkan, gerak isyarat leret 120Hz untuk memaparkan cap masa mesej dan tempoh jawapan AI, penyusunan sembang seret-dan-lepas, keserasian iOS 18+, pengoptimuman pemaparan `@Observable` serta pemparameteran binaan tandatangan sendiri — sambil menyumbang besar kepada enjin draf segerak Roaming Drafts, sokongan API tersuai AI Assist, penyetempatan Desktop/Web serta pengukuhan keserempakan, keselamatan dan prestasi get laluan Go.

Kami juga amat menghargai **[semua penyumbang sumber terbuka](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** yang telah menyerahkan pull request, melaporkan pepijat, menambah baik dokumentasi dan terjemahan, atau berkongsi maklum balas dalam komuniti — setiap sumbangan menjadikan Multigravity lebih baik.

---

## 📄 Lesen

Projek ini dilesenkan di bawah [Lesen MIT](LICENSE). Laporan Issue dan Pull Request amat dialu-alukan!
