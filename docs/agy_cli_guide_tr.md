# Antigravity CLI (`agy`) Entegrasyon ve Sorun Giderme Rehberi

> 🌐 [简体中文](agy_cli_guide.md) | [繁體中文](agy_cli_guide_zh_hant.md) | [English](agy_cli_guide_en.md) | [日本語](agy_cli_guide_ja.md) | **Türkçe**

**Multigravity (`mgy`)** yalnızca **Antigravity App** ve **Antigravity IDE** ile değil, Windows, macOS ve Linux üzerinde terminal odaklı / headless **Antigravity CLI (`agy`)** ile de çalışır.

> **Sürüm Gereksinimi**: Otomatik yönetilen CLI başlatma (`mgy -cli` / `MGY_AUTO_START_CLI=1`), `MGY_PREFER_TARGET=cli`, `cli_missing_csrf` tanılaması ve `MGY_UPSTREAM_CSRF_TOKEN` yedeği **`v1.3.1+`** sürümünde yerleşiktir.

---

## İçindekiler

1. [Yalın `agy` veya `agy remote-control start` Neden Bazen Bağlanmaz?](#1-yalın-agy-veya-agy-remote-control-start-neden-bazen-bağlanmaz)
2. [Adım 1: `mgy` Aracını `v1.3.1+` Sürümüne Yükseltin](#2-adım-1-mgy-aracını-v131-sürümüne-yükseltin)
3. [Seçenek A (Önerilen): CLI'yı `mgy`'nin Otomatik Başlatıp Yönetmesine İzin Verin (Manuel Bayraksız)](#3-seçenek-a-önerilen-cliyı-mgynin-otomatik-başlatıp-yönetmesine-izin-verin-manuel-bayraksız)
4. [Seçenek B: `agy`'yi Kendiniz Çalıştırın (Manuel Süreç Yönetimi)](#4-seçenek-b-agyyi-kendiniz-çalıştırın-manuel-süreç-yönetimi)
5. [Ortam Değişkenleri Hızlı Başvuru](#5-ortam-değişkenleri-hızlı-başvuru)
6. [Bağlantı Doğrulama ve Ses Modu Notları](#6-bağlantı-doğrulama-ve-ses-modu-notları)
7. [Sorun Giderme ve Tanılama Komutları](#7-sorun-giderme-ve-tanılama-komutları)

---

## 1. Yalın `agy` veya `agy remote-control start` Neden Bazen Bağlanmaz?

1. **`agy --remote-control` (tireli bayrak) ≠ yerel arka plan servisi (daemon)**
   - `agy` veya `agy --remote-control` / `agy -remote-control` çalıştırmak **etkileşimli bir terminal TUI'si** açar (`--remote-control` bayrağı yalnızca Google'ın web panosuna dışa dönük bir tünel açar). `mgy`'nin ihtiyaç duyduğu yerel ConnectRPC `language_server` servisini dışarı açmaz.
2. **Bazı `agy` derlemeleri (özellikle Windows'ta) `daemon/*.json` yazmaz ve `csrf_token` değerini bellekte tutar**
   - Antigravity Masaüstü, yerel portunu ve `csrfToken` bilgisini `~/.gemini/antigravity/daemon/{hub,ls}_*.json` dosyalarına yazar; böylece `mgy` otomatik olarak keşfedip kimlik doğrulayabilir.
   - Ancak bazı `agy` CLI derlemelerinde (özellikle Windows'ta) `agy remote-control start`, `~/.gemini/antigravity-cli/daemon/` altına **hiçbir** tanımlayıcı dosya yazmaz ve komut satırında `--csrf_token` geçirmez — yalnızca süreç belleğinde rastgele bir token üretir ve harici gateway'ler bunu okuyamaz.
   - **`v1.3.1`** sürümünden itibaren `mgy` bu durumu net bir tanılama mesajıyla algılar ve `agy --csrf_token=<random-uuid> remote-control serve` komutunu otomatik başlatan **yerleşik yönetilen CLI modu** sunar.
3. **`mgy` bağlı değilken mobil uygulama sohbet listesini neden yine de görebiliyor?**
   - `mgy`, sohbet başlıkları için **sıfır-RPC yerel SQLite yedeği** (`conversation_summaries.db`) sağlar; mesajları açmak veya istem göndermek ise canlı bir RPC bağlantısı gerektirir (bağlı değilken `503` / `502` döner).
4. **App ve CLI için Ayrı Veri Dizinleri**
   - Antigravity App: `~/.gemini/antigravity/` (Windows: `%USERPROFILE%\.gemini\antigravity\`)
   - Antigravity CLI: `~/.gemini/antigravity-cli/` (Windows: `%USERPROFILE%\.gemini\antigravity-cli\`)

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

> **Ön Koşul**: `agy` üzerinden en az bir kez oturum açtığınızdan emin olun. Daha önce `agy remote-control start` çalıştırdıysanız, fazladan boşta bir arka plan görevi bırakmamak için bir kez `agy remote-control stop` çalıştırın.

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

## 4. Seçenek B: `agy`'yi Kendiniz Çalıştırın (Manuel Süreç Yönetimi)

`agy` arka plan servisini bağımsız yönetmeyi tercih ediyorsanız, `~/.multigravity/.env` dosyasına `MGY_PREFER_TARGET=cli` ekleyin ve derlemenize uygun yöntemi seçin:

### 4.1 `daemon/*.json` Yazan Derlemeler (Bazı Linux / macOS Derlemelerinde Yaygın)

```bash
agy remote-control stop
agy remote-control start
agy remote-control status
```

### 4.2 `daemon/*.json` Yazmayan Derlemeler (örn. Mevcut Windows `agy`)

`--csrf_token` üzerinden **yeni üretilmiş rastgele bir UUID** geçirin (statik örnek token'ları yeniden kullanmaktan kaçının):

- **Windows (PowerShell, gizli arka plan süreci)**:
  ```powershell
  agy remote-control stop
  Start-Process -WindowStyle Hidden agy -ArgumentList "--csrf_token=$([guid]::NewGuid())", "remote-control", "serve"
  ```
- **macOS / Linux (arka plan)**:
  ```bash
  agy remote-control stop
  nohup agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve >/dev/null 2>&1 &
  ```

Ardından `mgy` başlatın (veya `mgy service restart` çalıştırın). `mgy`, süreç komut satırından `--csrf_token` değerini okur ve otomatik bağlanır.

---

## 5. Ortam Değişkenleri Hızlı Başvuru

Bunları `~/.multigravity/.env` (Windows: `%USERPROFILE%\.multigravity\.env`) dosyasına ekleyin ve `mgy` / `mgy service restart` ile yeniden başlatın:

| Değişken | Açıklama | Örnek |
| :--- | :--- | :--- |
| `MGY_AUTO_START_CLI` | Rastgele bir UUID ile `agy remote-control serve` sürecini otomatik başlatır ve gözetler (`-cli` ile aynı) | `1` |
| `MGY_PREFER_TARGET` | Birden fazla örnek birlikte çalışırken tercih edilen hedef (`app` / `ide` / `cli`); sıfır-RPC SQLite dizin sırasını da hizalar | `cli` |
| `MGY_CLI_BINARY` | `agy` / `antigravity-cli` için açık mutlak yol (arka plan servislerinde kısıtlı `PATH` varken yararlıdır) | `C:\Users\Alice\.local\bin\agy.exe` |
| `MGY_ANTIGRAVITY_DATA_DIR` | Veri dizinini kesin olarak belirli bir yola sabitler | `C:\Users\Alice\.gemini\antigravity-cli` |
| `MGY_UPSTREAM_CSRF_TOKEN` | Harici başlatılan bir sürecin komut satırı Windows UAC tarafından gizleniyorsa isteğe bağlı statik CSRF yedeği | `<your-uuid>` |

---

## 6. Bağlantı Doğrulama ve Ses Modu Notları

`mgy` başlangıç bilgisindeki **Core Engine** satırını kontrol edin:

- **Yönetilen CLI bağlı**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx, Managed CLI)`
- **Harici örnek bağlı**: `➜ Core Engine: Connected (PID xxxx, Port xxxxx)`
- **İkili dosya bulunamadı**: `agy CLI not found (install agy or set MGY_CLI_BINARY in .env)`
- **Harici `agy` CSRF token'ı eksik**: `agy running without daemon files or --csrf_token (use mgy -cli or set MGY_AUTO_START_CLI=1 in .env)`

> **Ses Modu Notu**: `agy CLI` (`remote-control serve`) altında Google'ın üst akış arka ucu tam çift yönlü canlı sesi devre dışı bırakır (`/voice/ws` isteği `404` döner). `mgy` bunu otomatik algılar ve mobil istemcileri bunun yerine **basılı tutarak akışlı sesli dikte** veya metin sohbeti kullanmaya yönlendirir.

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

*(macOS / Linux üzerinde `ls -la ~/.gemini/antigravity-cli/daemon` ve `ps -eo pid,command | grep -E 'agy|language_server'` komutlarını çalıştırın.)*

### 7.2 Ön Plan Çıktı Kontrolü (`agy` Oturum Açma veya Başlatma Hatalarını Teşhis Etme)

Yönetilen mod "başlatılıyor ve bağlanıyor" durumunda kalıyorsa veya tekrarlanan çıkışlar günlüğe yazılıyorsa, ham çıktıyı görmek için (örn. eksik oturum veya proxy hataları) `agy` komutunu bir kez ön planda çalıştırın:

```powershell
agy remote-control stop
agy --csrf_token=$([guid]::NewGuid()) remote-control serve
```

*(macOS / Linux: `agy --csrf_token="$(uuidgen | tr '[:upper:]' '[:lower:]')" remote-control serve`.)*
