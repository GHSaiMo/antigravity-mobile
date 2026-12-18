# Antigravity CLI (`agy`) Entegrasyon ve Sorun Giderme Rehberi

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md) | **Türkçe**

**Multigravity (`mgy`)** yalnızca **Antigravity App** ve **Antigravity IDE** ile değil, Windows, macOS ve Linux üzerinde terminal odaklı / headless **Antigravity CLI (`agy`)** ile de çalışır.

> **Sürüm Gereksinimi**: Otomatik yönetilen CLI başlatma (`mgy -cli` / `MGY_AUTO_START_CLI=1`), `MGY_PREFER_TARGET=cli`, `cli_missing_csrf` tanılaması, çift süreç ayrışma (split-brain) algılaması ve `MGY_UPSTREAM_CSRF_TOKEN` yedeği **`v1.3.1+`** sürümünde yerleşiktir. **Antigravity CLI `v1.6.0+` paylaşımlı yerel sunucu (`agy server` / `agy agentview` / `daemon/cli-server.json`)** sıfır yapılandırmalı keşfi, yeniden başlatmasız `settings.json` izin sıcak yüklemesi ve `MGY_CLI_SERVER_MODE=local` en güncel sürümde tam olarak desteklenir.

---

## İçindekiler

1. [Yalın `agy` veya `agy remote-control start` Neden Bazen Bağlanmaz?](#1-yalın-agy-veya-agy-remote-control-start-neden-bazen-bağlanmaz)
2. [Adım 1: `mgy` Aracını `v1.3.1+` Sürümüne Yükseltin](#2-adım-1-mgy-aracını-v131-sürümüne-yükseltin)
3. [Seçenek A (Önerilen): CLI'yı `mgy`'nin Otomatik Başlatıp Yönetmesine İzin Verin (Manuel Bayraksız)](#3-seçenek-a-önerilen-cliyı-mgynin-otomatik-başlatıp-yönetmesine-izin-verin-manuel-bayraksız)
4. [Seçenek B: `agy`'yi Harici Servisle Bağımsız Çalıştırın (`mgy` Yalnızca Yeniden Kullanır)](#4-seçenek-b-agyyi-harici-servisle-bağımsız-çalıştırın-mgy-yalnızca-yeniden-kullanır)
5. [Ortam Değişkenleri Hızlı Başvuru](#5-ortam-değişkenleri-hızlı-başvuru)
6. [Bağlantı Doğrulama ve Ses Modu Notları](#6-bağlantı-doğrulama-ve-ses-modu-notları)
7. [Sorun Giderme ve Tanılama Komutları](#7-sorun-giderme-ve-tanılama-komutları)

---

## 1. Yalın `agy` veya `agy remote-control start` Neden Bazen Bağlanmaz?

1. **`agy --remote-control` (tireli bayrak) ≠ yerel arka plan servisi (daemon)**
   - `agy` veya `agy --remote-control` / `agy -remote-control` çalıştırmak **etkileşimli bir terminal TUI'si** açar (`--remote-control` bayrağı yalnızca Google'ın web panosuna dışa dönük bir tünel açar). `mgy`'nin ihtiyaç duyduğu yerel ConnectRPC `language_server` servisini dışarı açmaz.
2. **Eski `agy <= 1.5.x` ile `agy >= 1.6.0` (`daemon/cli-server.json`) Farkı**
   - **Antigravity CLI `v1.6.0+` (önerilen)**: Paylaşımlı yerel CLI sunucusunu (`agy server start` / `agy agentview`) getirir ve Windows, macOS ve Linux genelinde hem `agy server start` hem de `agy remote-control start` için `~/.gemini/antigravity-cli/daemon/cli-server.json` dosyasını (yerel HTTP `port`, rastgele `csrfToken`, `version` ve tek örnek kilidi `cli-server.lock`) otomatik yayınlar. `mgy` bu tek süreci manuel `--csrf_token` olmadan otomatik keşfedip yeniden kullanır; mobil, terminal Agent View ve resmi Remote Control aynı canlı durumu paylaşır ve izin değişiklikleri süreci yeniden başlatmadan `settings.json` üzerinden sıcak yüklenir.
   - **Eski `agy <= 1.5.x` (özellikle Windows)**: `agy remote-control start`, `~/.gemini/antigravity-cli/daemon/` altına tanımlayıcı dosya yazmaz ve rastgele CSRF token'ını yalnızca bellekte tutar. Bu durumda `mgy`'nin **yerleşik yönetilen CLI modunu** (`mgy -cli` / `MGY_AUTO_START_CLI=1`) kullanın veya harici `agy`'yi rastgele `--csrf_token` ile başlatın.
3. **`mgy` bağlı değilken mobil uygulama sohbet listesini neden yine de görebiliyor?**
   - `mgy`, sohbet başlıkları için **sıfır-RPC yerel SQLite yedeği** (`conversation_summaries.db`) sağlar; mesajları açmak veya istem göndermek ise canlı bir RPC bağlantısı gerektirir (bağlı değilken `503` / `502` döner).
4. **App ve CLI için Ayrı Veri Dizinleri**
   - Antigravity App: `~/.gemini/antigravity/` (Windows: `%USERPROFILE%\.gemini\antigravity\`)
   - Antigravity CLI: `~/.gemini/antigravity-cli/` (Windows: `%USERPROFILE%\.gemini\antigravity-cli\`)
5. **Aynı Anda İki `agy` Süreci Çalıştırmaktan Kaçının (Split-Brain Önleme ve Seçenek A / B)**
   - Headless Linux sunucularda, resmi Remote Control web arayüzü için `systemd --user` veya elle başlatılmış `--csrf_token` içermeyen harici bir `agy remote-control serve` zaten çalışıyorsa, **eski süreci durdurmadan** `MGY_AUTO_START_CLI=1` açmak `mgy`'nin **2. bir** yönetilen `agy` süreci başlatmasına neden olur.
   - İki `agy` süreci diskte aynı `~/.gemini/antigravity-cli/` dizinini paylaşıp bellekte ayrı durum ve bulut tanıtıcıları tuttuğu için:
     - **Mobil ve resmi web arasında "split-brain" (ayrışma)** oluşur: bir tarafta oturum oluşturma, silme veya mesaj gönderme diğer tarafla senkronize olmaz;
     - Uzak tanıtıcı çakışması yaşanır ve fazladan ~200–900 MB RAM tüketilir.
   - **Makinede her zaman tek bir `agy` süreci çalışacak şekilde iki stratejiden birini seçin**:

| Ölçüt | Seçenek A: Yalnızca `mgy` Yönetimi (En Kolay) | Seçenek B: Harici Servis Yönetimi, `mgy` Yalnızca Yeniden Kullanır (Sunucular İçin Önerilen) |
| :--- | :--- | :--- |
| Süreç yöneticisi | `mgy` otomatik başlatır ve gözetler | İşletim sistemi servisi (örn. Linux `systemd --user`) bağımsız yönetir |
| `~/.multigravity/.env` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=1` | `MGY_PREFER_TARGET=cli`<br/>`MGY_AUTO_START_CLI=0` |
| Mobil & resmi web senkronu | Gerçek zamanlı senkron (tek süreç) | Gerçek zamanlı senkron (tek süreç) |
| `mgy` güncelleme / yeniden başlatma | Yönetilen `agy` alt süreci de yeniden başlar | Çalışan `agy` görevleri ve resmi web bağlantısı **kesintiye uğramaz** |
| Temel koşul | Başlamadan önce **eski harici `agy <= 1.5.x` servisini mutlaka durdurun** (`agy 1.6.0+` çalışıyorsa `cli-server.json` ile otomatik yeniden kullanılır) | `agy 1.6.0+` için doğrudan `agy server start` / `agy remote-control start` (bayraksız); `<= 1.5.x` için rastgele `--csrf_token` geçirilmelidir |

> **Windows UAC / Yetki Tutarlılığı**: Hem `agy` hem de `mgy` araçlarını **aynı Windows kullanıcı hesabı** altında **standart (Yönetici olmayan) bir PowerShell** içinde çalıştırın. Yönetici ve standart istemleri karıştırmak UAC yalıtımını tetikler; bu da süreç komut satırlarını gizleyebilir veya farklı kullanıcı profillerine yönlendirebilir.

---

## 2. Adım 1: `mgy` Aracını `v1.3.1+` Sürümüne Yükseltin

Önce çalışan herhangi bir `mgy` örneğini durdurun (arka plan servisi için `mgy service stop` veya ön planda `Ctrl + C`), ardından güncelleyin:

### Windows (Standart PowerShell)

```powershell
# En son sürüme güncelleyin (indirir, SHA-256 doğrular ve mgy.exe dosyasını değiştirir)
mgy update

# Sürümün v1.3.1 veya üzeri olduğunu doğrulayın
mgy version
```

**GitHub'dan indirme veya `checksums.txt` zaman aşımına uğrarsa**:
- **Yöntem 1 (yerel proxy ile)**: Mevcut PowerShell oturumunda `HTTPS_PROXY` değişkenini ayarlayın (portu kendi proxy'nize göre uyarlayın, örn. `7890` / `7897` / `10808`) ve yeniden deneyin:
  ```powershell
  $env:HTTPS_PROXY="http://127.0.0.1:7890"
  mgy update
  ```
- **Yöntem 2 (manuel değiştirme)**:
  1. GitHub Releases sayfasından en güncel `multigravity-windows-amd64.zip` dosyasını indirin:  
     `https://github.com/GHSaiMo/antigravity-mobile/releases/latest`
  2. Etkin `mgy.exe` konumunu bulun:
     ```powershell
     (Get-Command mgy).Source
     ```
  3. `mgy.exe` dosyasını çıkarın ve eski ikili dosyanın üzerine yazın. Hem `%USERPROFILE%\.local\bin\mgy.exe` hem de `%LOCALAPPDATA%\Microsoft\WindowsApps\mgy.exe` mevcutsa ikisini de güncelleyin.

### macOS / Linux

```bash
mgy update
mgy version
```

*(Homebrew ile kurduysanız `brew upgrade mgy` komutunu da çalıştırabilirsiniz.)*

---

## 3. Seçenek A (Önerilen): CLI'yı `mgy`'nin Otomatik Başlatıp Yönetmesine İzin Verin (Manuel Bayraksız)

> **Ön Koşul (Çift Süreç Ayrışmasını Önleme)**: `agy` üzerinden en az bir kez oturum açtığınızdan emin olun. Daha önce `agy remote-control start`, elle başlatılmış `agy remote-control serve` veya özel bir Linux `systemd --user` servisi kullandıysanız, **önce eski harici servisi tamamen durdurup devre dışı bırakın** (örn. `agy remote-control stop` veya `systemctl --user disable --now <eski-servis>`); böylece yalnızca `mgy`'nin yönettiği tek `agy` süreci çalışır.

### Mod 1: Tek Komutla Ön Planda Başlatma

```powershell
mgy -cli
```

*(macOS / Linux üzerinde aynıdır: `mgy -cli` veya `mgy --cli`.)*

- Bu çalıştırma için otomatik olarak CLI'yı tercih eder (`MGY_PREFER_TARGET` zaten ayarlı değilse);
- Kriptografik olarak rastgele bir UUIDv4 `--csrf_token` üretir ve `agy --csrf_token=<random-uuid> remote-control serve` komutunu sessizce başlatır (Windows'ta konsol penceresi gizlenir);
- Beklenmedik çıkışlarda alt süreci bekleme aralığıyla (backoff) otomatik yeniden başlatır ve `mgy` kapandığında alt süreç ağacını temiz bir şekilde sonlandırır.

### Mod 2: Kalıcı / Açılışta Otomatik Başlayan Servis (`mgy service` ile)

`~/.multigravity/.env` dosyasını açın (Windows PowerShell: `notepad "$env:USERPROFILE\.multigravity\.env"`) ve iki satır ekleyin:

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=1
```

Kaydedip `mgy` komutunu çalıştırın veya otomatik başlayan servisinizi yeniden başlatın:

```powershell
# Ön plan
mgy

# Veya arka plan otomatik servisi (işletim sistemi mgy'yi başlatır -> mgy, agy'yi başlatır ve gözetler)
mgy service restart
```

> **Not**: `MGY_PREFER_TARGET=cli` **olmadan** yalnızca `MGY_AUTO_START_CLI=1` ayarlarsanız, Antigravity Masaüstü Uygulaması çalışırken `mgy` beklemede kalır ve yalnızca sağlıklı bir üst akış (upstream) bulunmadığında yönetilen CLI'yı başlatır. `MGY_PREFER_TARGET=cli` ile `mgy`, Masaüstü Uygulaması açık olsa bile CLI'yı tercih eder (ve halihazırda sağlıklı bir harici CLI örneği varsa yenisini başlatmadan onu yeniden kullanır).

---

## 4. Seçenek B: `agy`'yi Harici Servisle Bağımsız Çalıştırın (`mgy` Yalnızca Yeniden Kullanır)

Tek bir `agy` arka plan servisini `mgy` yerine işletim sistemi servisiyle bağımsız yönetmek istiyorsanız (**uzun süre çalışan headless Linux sunucular için önerilir**: `mgy` sık güncellendiği için her güncelleme veya yeniden başlatmada devam eden `agy` görevleri ve resmi Remote Control web bağlantısı **kesilmez**), önce `~/.multigravity/.env` dosyasında otomatik başlatmayı açıkça kapatıp CLI tercihini sabitleyin:

```env
MGY_PREFER_TARGET=cli
MGY_AUTO_START_CLI=0
```

Ardından ortamınıza uygun yöntemle tek `agy` sürecini başlatın:

### 4.1 Önerilen: `agy v1.6.0+` Sıfır Yapılandırmalı Keşif (`daemon/cli-server.json`)

Antigravity CLI'yı **`v1.6.0+`** sürümüne yükselttikten (`agy update && agy --version`) sonra Windows, macOS ve Linux'ta `~/.gemini/antigravity-cli/daemon/cli-server.json` otomatik oluşturulur — **manuel `--csrf_token` gerekmez**:

```bash
# Mod 1: Yalnızca yerel paylaşımlı CLI sunucusu (Google bulut tüneli yok; agy agentview + mgy için ideal)
agy server start
agy server status

# Mod 2: Resmi Remote Control servisi (resmi web + agy agentview + mgy tek süreci paylaşır)
agy remote-control stop
agy remote-control start
agy remote-control status
```

*(Terminalde doğrudan `agy agentview` çalıştırmak da paylaşımlı sunucuyu başlatıp `cli-server.json` yazar ve `mgy` otomatik bağlanır.)*

### 4.2 Eski `agy <= 1.5.x` (`daemon/*.json` Yazmayan Derlemeler için Manuel `--csrf_token`)

`--csrf_token` üzerinden **yeni üretilmiş rastgele bir UUID** geçirin (statik örnek token'ları kullanmayın ve diske statik kimlik bilgisi yazmayın):

- **Linux Kalıcı Servis (`systemd --user`, headless sunucular için önerilen)**:

  Önce `agy` mutlak yolunu doğrulayın (`command -v agy`; örn. `~/.local/bin/agy` ise aşağıdaki `ExecStart` yolunu güncelleyin), ardından `~/.config/systemd/user/agy-remote-control.service` dosyasını oluşturun:

  ```ini
  [Unit]
  Description=antigravity remote-control daemon
  After=network.target

  [Service]
  Type=simple
  ExecStart=/bin/sh -c 'exec /usr/local/bin/agy --csrf_token="$(cat /proc/sys/kernel/random/uuid)" remote-control serve'
  Restart=on-failure
  RestartSec=10s

  [Install]
  WantedBy=default.target
  ```

  Bu yapılandırma her başlatmada Linux çekirdeğindeki `/proc/sys/kernel/random/uuid` kaynağından tek kullanımlık rastgele bir Token üretir ve diske statik bir gizli anahtar kaydetmez. Servisi etkinleştirip doğrulayın:

  ```bash
  # Tek süreç çalıştırmak için varsa önceki agy sürecini durdurun
  agy remote-control stop 2>/dev/null || true

  systemctl --user daemon-reload
  systemctl --user enable --now agy-remote-control.service
  systemctl --user status agy-remote-control.service

  # İsteğe bağlı: SSH çıkışından ve yeniden başlatmalardan sonra kullanıcı systemd servisinin canlı kalmasını sağlayın
  loginctl enable-linger "$USER"
  ```

- **Windows (PowerShell, gizli arka plan süreci)**:
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux (geçici arka plan süreci; yeniden başlatmada otomatik açılmaz — Linux sunucularda yukarıdaki `systemd --user` yöntemini tercih edin)**:
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

Ardından `mgy` başlatın (veya `mgy service restart` çalıştırın). `mgy`, süreç komut satırından rastgele `--csrf_token` değerini okur ve bu tek `agy` sürecini otomatik yeniden kullanır.

---

## 5. Ortam Değişkenleri Hızlı Başvuru

Bunları `~/.multigravity/.env` (Windows: `%USERPROFILE%\.multigravity\.env`) dosyasına ekleyin ve `mgy` / `mgy service restart` ile yeniden başlatın:

| Değişken | Açıklama | Örnek |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | `1`: tekil CLI sürecini `mgy` otomatik başlatır ve gözetler (Seçenek A, `-cli` ile aynı; sağlıklı bir harici `agy 1.6.0+` sunucusu zaten çalışıyorsa beklemede kalıp yeniden kullanır); `0`: otomatik başlatmayı kapatır, yalnızca harici yönetilen `agy` yeniden kullanılır (Seçenek B) | `1` / `0` |
| `MGY_CLI_SERVER_MODE` | `mgy` tarafından başlatılan CLI alt süreç modu: `remote-control` (varsayılan, `agy remote-control serve` çalıştırır; tüm sürümlerle uyumludur ve `1.6.0+` üzerinde `agy agentview` ile paylaşılır) veya `local` (`agy 1.6.0+` gerekir; Google bulut Remote Control tüneli olmadan yalnızca yerel `agy server run` başlatır) | `remote-control` / `local` |
| `MGY_PREFER_TARGET` | Birden fazla örnek birlikte çalışırken tercih edilen hedef (`app` / `ide` / `cli`); sıfır-RPC SQLite dizin sırasını da hizalar | `cli` |
| `MGY_CLI_BINARY` | `agy` / `antigravity-cli` için açık mutlak yol (arka plan servislerinde kısıtlı `PATH` varken yararlıdır) | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | Veri dizinini kesin olarak belirli bir yola sabitler | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | Harici başlatılan bir sürecin komut satırı Windows UAC tarafından gizleniyorsa isteğe bağlı statik CSRF yedeği | `<your-uuid>` |

---

## 6. Bağlantı Doğrulama ve Ses Modu Notları

`mgy` başlangıç bilgisindeki **Core Engine** satırını kontrol edin:

- **Yönetilen CLI bağlı (tek süreç)**: `➜ Ana Motor: Bağlandı (PID xxxx, Port xxxxx, Yönetilen CLI)`
- **Yönetilen CLI ile çakışan harici `agy` algılandı**: başlangıç panosu harici PID(ler) ile `⚠️ [Çift Süreç Ayrışma Uyarısı]` gösterir; eski harici süreci durdurmanız (Seçenek A) veya rastgele `--csrf_token` + `MGY_AUTO_START_CLI=0` ile harici yönetime geçmeniz (Seçenek B) gerekir
- **Harici örnek bağlı (tek süreç yeniden kullanımı)**: `➜ Ana Motor: Bağlandı (PID xxxx, Port xxxxx)`
- **İkili dosya bulunamadı**: `agy CLI bulunamadı (agy'yi kurun veya .env içinde MGY_CLI_BINARY ayarlayın)`
- **Harici `agy` CSRF token'ı eksik (otomatik başlatma kapalı)**: eksik `--csrf_token` uyarısını ve Seçenek A / B çift süreç önleme rehberini gösterir

> **Ses Modu Notu**: `agy CLI` (`agy server` / `remote-control serve`) altında Google'ın üst akış arka ucu tam çift yönlü canlı sesi devre dışı bırakır (`/voice/ws` isteği `404` döner). `mgy` bunu otomatik algılar ve mobil istemcileri bunun yerine **basılı tutarak akışlı sesli dikte** veya metin sohbeti kullanmaya yönlendirir.

---

## 7. Sorun Giderme ve Tanılama Komutları

### 7.1 Yerel Tanılama Verisi Toplama (Windows PowerShell)

Şu 3 komutu çalıştırın (paylaşmadan önce tüm `csrfToken` değerlerini maskeleyin):

```powershell
# 1. CLI daemon keşif dosyalarının oluşturulup oluşturulmadığını kontrol edin
dir "$env:USERPROFILE\.gemini\antigravity-cli\daemon" -ErrorAction SilentlyContinue

# 2. agy / language_server süreçlerini ve tam komut satırlarını inceleyin
Get-CimInstance Win32_Process | Where-Object { $_.Name -match 'agy|language_server|antigravity' } | Select-Object ProcessId,Name,CommandLine | Format-List

# 3. Bu süreçlerin şu anda dinlediği yerel TCP portlarını kontrol edin
Get-NetTCPConnection -State Listen -ErrorAction SilentlyContinue | Where-Object { $_.OwningProcess -in (Get-Process -Name agy,antigravity-cli,*language_server* -ErrorAction SilentlyContinue).Id } | Select-Object LocalAddress,LocalPort,OwningProcess
```

*(macOS / Linux üzerinde `ls -la ~/.gemini/antigravity-cli/daemon` (`cli-server.json` varlığını kontrol edin), `agy server status` ve `ps -eo pid,command | grep -E 'agy|language_server' | grep -v grep` komutlarını çalıştırın; ayrışmayı önlemek için yalnızca **tek bir** `agy server run` / `agy remote-control serve` sürecinin çalıştığını doğrulayın.)*

### 7.2 Ön Plan Çıktı Kontrolü (`agy` Oturum Açma veya Başlatma Hatalarını Teşhis Etme)

Yönetilen mod "başlatılıyor ve bağlanıyor" durumunda kalıyorsa veya tekrarlanan çıkışlar günlüğe yazılıyorsa, ham çıktıyı görmek için (örn. eksik oturum veya proxy hataları) `agy` komutunu bir kez ön planda çalıştırın:

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux: `agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`.)*
