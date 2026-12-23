# Multigravity (`mgy`) Kurulum, Test ve İşletim Rehberi

> 🌐 [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [English](installation_and_testing_guide_en.md) | [日本語](installation_and_testing_guide_ja.md) | **Türkçe**

Bu rehber, **macOS, Linux ve Windows** üzerinde **Multigravity (`mgy`)** masaüstü/sunucu gateway'inin (güncel kararlı sürüm: **`v1.3.0`**) tam yaşam döngüsünü kapsar: tek satırlık kurulum ve kendi kendini güncelleme, yapılandırma düzeni, yerel doğrulama akışları, arka plan servisleri, temiz kaldırma ve sorun giderme.

---

## İçindekiler

1. [Tek Satırlık Kurulum, Kendi Kendini Güncelleme ve Çalışma Mantığı](#1-tek-satırlık-kurulum-kendi-kendini-güncelleme-ve-çalışma-mantığı)
2. [Yapılandırma ve Veri Dizini Düzeni](#2-yapılandırma-ve-veri-dizini-düzeni)
3. [Yerel Doğrulama ve Test Senaryoları](#3-yerel-doğrulama-ve-test-senaryoları)
4. [Tam Kaldırma](#4-tam-kaldırma)
5. [Resmi Sürüm Paket Matrisi](#5-resmi-sürüm-paket-matrisi)
6. [Sıkça Sorulan Sorular ve Sorun Giderme](#6-sıkça-sorulan-sorular-ve-sorun-giderme)

---

## 1. Tek Satırlık Kurulum, Kendi Kendini Güncelleme ve Çalışma Mantığı

### 1.1 Önerilen Kurulum Komutları

Kurulum betikleri işletim sistemi/CPU mimarisini ve yerel proxy'leri otomatik algılar, gerektiğinde yansıya sorunsuz geçiş yapar (`mgy` gateway CLI çıktısı ise `MGY_LANG=tr` veya `--lang tr` ile yerel Türkçe dahil 5 dili destekler):

#### 🍎 macOS / 🐧 Linux / 🪟 Windows (Git Bash)
```bash
# Resmi GitHub kaynağı (küresel olarak önerilen)
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash

# Çin Anakarası yansı hızlandırması
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

#### 🪟 Windows (PowerShell / Windows Terminal)
```powershell
# Resmi GitHub kaynağı
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex

# Çin Anakarası yansı hızlandırması
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

#### 🔄 Mevcut Kurulumları Kendi Kendine Güncelleme
```bash
mgy update                  # SHA-256 doğrulamalı en son kararlı sürümü indirir
mgy update v1.3.0           # Belirli bir sürümü kurar (aynı etiketi yeniden indirmek için -force ekleyin)
mgy service restart         # Güncelleme sonrası arka plan servisini yeniden başlatır
```
> Uzaktan masaüstü gateway güncellemelerini doğrudan mobil uygulamada **Ayarlar → Hakkında → Ana Makine Güncellemeleri** altından da tetikleyebilirsiniz.

#### 💻 Kaynak Koddan Derleme ve Kurulum (Go 1.26+ Gerektirir)
```bash
# Önerilen: son Git etiket sürümünü otomatik gömer ve macOS'ta ad-hoc imzalar
make install-local

# Veya manuel derleyin:
# macOS / Linux
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o ~/.local/bin/mgy ./cmd/gateway
codesign -s - -f ~/.local/bin/mgy 2>/dev/null || true

# Windows (PowerShell)
go build -ldflags="-s -w -X 'main.Version=1.3.0'" -o "$HOME\.local\bin\mgy.exe" ./cmd/gateway
```

---

### 1.2 Kurulum Mimarisi

```mermaid
flowchart TD
    Start([Kurulumu Başlat]) --> CheckOS{İşletim Sistemi ve CPU Mimarisi}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy[Yerel Proxy ve Ağı Yokla]
    DetectProxy --> Download[Tek Mimari İkiliyi İndir ve Doğrula]
    Download -- Zaman Aşımı / Hata --> FallbackMirror[Otomatik Yansıya / Universal İkiliye Geç]

    Download & FallbackMirror --> Extract["~/.local/bin/mgy Konumuna Kur"]
    Extract --> Security{Platform Güvenlik Kurulumu}
    Security -- macOS --> Codesign["xattr karantinasını kaldır + Ad-hoc codesign"]
    Security -- Windows --> WinApps["Kullanıcı PATH Kaydını Ekle"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["~/.multigravity/.env Dosyasını Hazırla"]
    CheckEnv --> Done([Kurulum Tamamlandı])
```

---

## 2. Yapılandırma ve Veri Dizini Düzeni

Tüm gateway yapılandırması, kimlik bilgileri ve günlükler `~/.multigravity/` dizininde saklanır (Windows'ta `%USERPROFILE%\.multigravity\`; eski `~/.antigravity-mobile/` dizinini otomatik taşır):

| Yol | Amaç | İzinler |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Birleşik gateway ikili dosyası (gömülü Web/PWA varlıklarıyla) | `0755` |
| `~/.multigravity/.env` | Genel ortam yapılandırması | `0600` |
| `~/.multigravity/admin_token` | Yönetici gizli token'ı (ilk başlatmada otomatik üretilir) | `0600` |
| `~/.multigravity/auth_salt` | Eşleştirilmiş cihaz token'ları için tuzlu hash sırrı | `0600` |
| `~/.multigravity/auth_store.json` | Yetkili cihaz kaydı (ad, E2EE anahtarı, dil, etkinlik) | `0600` |
| `~/.multigravity/hub_*.json` | Çoklu makine `mgy hub` / `mgy node` durumu ve yetkileri | `0600` |
| `~/.multigravity/logs/` | Döngüsel arka plan servis günlükleri (`service.log`) | `0755` |

### Temel Ortam Değişkenleri (`~/.multigravity/.env`)

| Değişken | Varsayılan | Açıklama |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Ana HTTP / WebSocket dinleme portu |
| `MULTIGRAVITY_HOST` | `""` | Bağlama adresi (boş = tüm IPv4 arayüzleri; `127.0.0.1` = yalnızca loopback) |
| `MGY_LANG` | otomatik | CLI ve günlük dili (`tr` / `en` / `zh` / `zh-Hant` / `ja`; CLI'da `--lang tr` ile belirtilebilir) |
| `CF_TUNNEL_ENABLED` | `1` | Uzak genel relay'i etkinleştirir (`0` yalnızca LAN/doğrudan kurulumlar için bulut relay'i kapatır) |
| `APNS_ENABLED` | `1` | iOS yerel APNs bildirimlerini ve uzak Live Activity güncellemelerini etkinleştirir |
| `MGY_PUSH_REDACT` | `0` | Bildirim yüklerinden başlık, komut ve yolları gizlemek için `1` yapın |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Görev tamamlanma bildirimlerinde sohbet başlığı, adım sayısı alt başlığı ve temizlenmiş son yanıt önizlemesini göstermek için `1` yapın (`MGY_PUSH_REDACT=1` etkinse maskeleme önceliklidir) |
| `MGY_PREVENT_SLEEP` | `1` | Görev süresince boşta uyku koruması (ekran uykusuna izin verir; 2 dk boşta kalınca bırakır) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | IPv4/IPv6 çift yığın dinlemeyi etkinleştirir (bkz. [IPv6 Doğrudan Bağlantı Rehberi](ipv6_direct_guide_tr.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | boş / `58943` | Yerel gateway HTTPS sertifika zinciri, özel anahtar ve ayrı TLS portu |
| `MGY_CUSTOM_RELAY_*` | boş | Kendi barındırdığınız sıfır bilgi relay ayarları (bkz. [BYO-Relay Rehberi](self_hosted_relay_guide_tr.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Günlük ayrıntı düzeyi (`debug` / `info` / `warn` / `error`) |

---

## 3. Yerel Doğrulama ve Test Senaryoları

### Senaryo 1: Temiz Çevrimiçi Kurulum ve Sürüm Kontrolü
```bash
rm -f ~/.local/bin/mgy
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
which mgy
mgy version   # Beklenen: 1.3.0 (veya güncel en son kararlı sürüm)
```

### Senaryo 2: Sıfırdan İlk Çalıştırma
```bash
rm -rf ~/.multigravity
mgy --lang tr
```
Beklenen davranış:
- `~/.multigravity/.env` ve `admin_token` dosyalarını otomatik oluşturur;
- **`cloudflared` indirmeden** doğrudan çok bölgeli sıfır bilgi E2EE relay havuzuna bağlanır;
- **Kalıcı özel alt alan adınızı (`https://<8hex>.multigravity.app`)** ve tek kullanımlık eşleştirme QR kodunu yazdırır.

### Senaryo 3: 5G Hücresel ve PC Masaüstü Çalışma Alanı Kontrolü
1. **Mobil hücresel test**: Telefonunuzda Wi-Fi'ı kapatın (5G/4G kullanın), Multigravity ile QR kodu tarayın ve **Ayarlar → Ağ** altında uzak E2EE relay göstergesinin yeşil olduğunu doğrulayın;
2. **PC tarayıcı testi**: Herhangi bir masaüstü tarayıcıda `https://<8hex>.multigravity.app` adresini açın ve 6 karakterli eşleştirme kodunu girerek tam E2EE **Masaüstü Çalışma Alanına (PWA olmayan)** erişin (mobil PWA görünümünü önizlemek için `/?view=pwa` ekleyin);
3. **Düz metin düşürme kontrolü**: Relay uç noktalarına şifresiz isteklerin reddedildiğini (`HTTP 426`) doğrulayın.

### Senaryo 4: Temel CLI ve Otomatik Başlayan Arka Plan Servisi
```bash
mgy pair                   # Yeni 5 dakikalık QR ve 6 karakterli kod üretir (Hub kodu için -hub)
mgy list                   # Eşleştirilmiş mobil/web cihazlarını listeler
mgy clear all              # Tüm eşleştirilmiş cihazların yetkisini kaldırır (veya: mgy clear <dev_id>)
mgy cockpit                # Cockpit kota raporlama ve düşük riskli yenileme politikasını yapılandırır
mgy hub scan               # Çoklu makine Hub birleştirmesi için LAN mgy makinelerini keşfeder

# Yerel OS otomatik başlayan servisi (macOS launchd / Linux systemd / yönetici izni gerektirmeyen yedekli Windows Task Scheduler)
mgy service install        # Arka plan servisini kaydeder ve başlatır
mgy service status         # Servis durumunu ve yerel sağlık yoklamasını kontrol eder
mgy service logs -f        # ~/.multigravity/logs/service.log dosyasını canlı takip eder
mgy service restart        # Güncelleme veya .env düzenlemesi sonrası yeniden başlatır
mgy service uninstall      # Arka plan servisini durdurur ve kaldırır
```

---

## 4. Tam Kaldırma

### Seçenek A: Tek Satırlık Çevrimiçi Kaldırıcı (Önerilen)
```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```
```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Çin Anakarasında URL'nin başına `https://ghfast.top/` ekleyin.)*

### Seçenek B: Yerel Kaldırma Bayrakları
```bash
# macOS / Linux / Git Bash
./scripts/uninstall.sh                # Tam temiz kaldırma
./scripts/uninstall.sh --keep-config  # ~/.multigravity yapılandırma dizinini korur
./scripts/uninstall.sh --keep-cf      # Eski cloudflared ikili dosyasını korur

# Windows PowerShell
.\scripts\uninstall.ps1
.\scripts\uninstall.ps1 -KeepConfig
.\scripts\uninstall.ps1 -KeepCloudflared
```

### Seçenek C: Manuel Temizlik
```bash
mgy service uninstall 2>/dev/null || true
pkill -f mgy || true
rm -f ~/.local/bin/mgy /usr/local/bin/mgy /opt/homebrew/bin/mgy 2>/dev/null || true
rm -rf ~/.multigravity
```

### Kabuk PATH Temizliği (İsteğe Bağlı)
`~/.local/bin` dizinini kullanan başka aracınız yoksa `~/.zshrc` veya `~/.bashrc` dosyasını düzenleyip `# Multigravity CLI PATH` ve `export PATH="$HOME/.local/bin:$PATH"` satırlarını kaldırın.

---

## 5. Resmi Sürüm Paket Matrisi

[`.github/workflows/release.yml`](../.github/workflows/release.yml) tarafından oluşturulan her resmi sürüm **8 doğrulanmış paket** yayınlar:

| Paket | Hedef Platform | Notlar |
| :--- | :--- | :--- |
| `Multigravity-v<ver>.apk` | Android | Özel release anahtarımızla imzalı doğrudan sürüm APK'sı (uygulama içi SHA-256 güncelleyici ve Obtainium destekli) |
| `Multigravity-v<ver>-unsigned.ipa` | iOS | Sideload için imzasız IPA (resmi derlemeler App Store ve TestFlight üzerinden dağıtılır) |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Tek mimari ikili dosya |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Tek mimari ikili dosya |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Birleşik arm64 + amd64 fat ikili dosya |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Masaüstü, NAS ve headless sunucu desteği |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | `mgy.exe` içerir (test edilmemiş Windows ARM64 kasıtlı olarak hariç tutulmuştur) |

---

## 6. Sıkça Sorulan Sorular ve Sorun Giderme

### S1: Kurulumdan hemen sonra `mgy: command not found` hatası mı alıyorsunuz?
Yeni bir terminal sekmesi açın veya kabuk profilinizi yeniden yükleyin (`source ~/.zshrc` veya `source ~/.bashrc`).

### S2: `58900` portunda `bind: address already in use` hatası mı alıyorsunuz?
Başka bir `mgy` örneği (genellikle `mgy service`) zaten çalışıyordur. `mgy service status` veya `lsof -i :58900` ile kontrol edin ve ön planda başlatmadan önce `mgy service stop` çalıştırın.

### S3: Manuel kopyalama sonrası macOS Gatekeeper uyarısı veya Linux izin hatası mı alıyorsunuz?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### S4: Telefon QR eşleştirmesi zaman aşımına uğruyor veya 5G hücresel bağlanamıyor mu?
1. **Aynı Wi-Fi**: Yönlendirici AP yalıtımının kapalı olduğundan ve macOS Yerel Ağ izninin verildiğinden emin olun;
2. **5G Hücresel**: `mgy`'nin `CF_TUNNEL_ENABLED=0` olmadan çalıştığını ve kalıcı alt alan adınızı (`https://<8hex>.multigravity.app`) gösterdiğini doğrulayın;
3. **Kendi barındırdığınız uzak yollar**: Bkz. [Kendi Sunucunuzda Relay (BYO-Relay) Rehberi](self_hosted_relay_guide_tr.md) veya [IPv6 Doğrudan Bağlantı Rehberi](ipv6_direct_guide_tr.md).
