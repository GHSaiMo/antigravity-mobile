# Multigravity (`mgy`) Kurulum, Test ve İşletim Rehberi

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | **Türkçe** | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Bu rehber, **macOS, Linux ve Windows** üzerinde **Multigravity (`mgy`)** masaüstü/sunucu gateway'inin (güncel kararlı sürüm: **`v1.4.0`**) tam yaşam döngüsünü kapsar: tek satırlık kurulum ve kendi kendini güncelleme, yapılandırma düzeni, yerel doğrulama akışları, arka plan servisleri, temiz kaldırma ve sorun giderme.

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

Bilgisayarı veya sunucuyu çevrimiçi tutun. Antigravity masaüstü uygulamasında oturum açın ve uygulamayı açık bırakın. Grafik arayüzü olmayan sistemlerde CLI sunucusunu başlatın. Yalnızca `agy` arayüzünü açmak yetmez. [Antigravity CLI](agy_cli_guide_tr.md)

#### 🤖 Masaüstü Yapay Zekasına Kurdur (Önerilen)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md adresini oku, bu makineye Multigravity (mgy) ağ geçidini arka plan servisi olarak kur ve yapılandır, ardından eşleştirme QR kodunu veya bağlantısını göster.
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

#### 📦 Paket Yöneticileri (İsteğe bağlı)

- İsteğe bağlı · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- İsteğe bağlı · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Günlük kullanım için kararlı sürümü seçin. Test dosyalarını Beta sayfasında kontrol edin. iOS için TestFlight kullanın. Sürümler gruba göre değişebilir.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Mevcut Kurulumları Kendi Kendine Güncelleme

Bağımsız kurulumda `mgy update` daha yeni kararlı sürümü, `mgy update --beta` test sürümünü seçer. Yeni Beta otomatik olarak eski sürüme dönmez. Sonraki kararlı sürümü bekleyin veya elle dönüşten önce yedek alıp uyumluluğu kontrol edin. Homebrew için `brew upgrade mgy`, WinGet için `winget upgrade GHSaiMo.Multigravity` kullanın.

Geri dönmeden önce ayarları yedekleyip sürüm notlarını ve uyumluluğu kontrol edin. Yalnızca bağımsız kurulumda `mgy update <tag>` içindeki etiketi geçerli bir etiketle değiştirin. Homebrew kurulumu için `brew uninstall mgy`, WinGet kurulumu için `winget uninstall GHSaiMo.Multigravity` kullanın.

#### 💻 Kaynak Koddan Derleme ve Kurulum (Go 1.26.9 Gerektirir)

Uygun Go araç zincirini veya otomatik seçimi kullanın. `make test` cmd ve internal paketlerini, `go test ./...` ayrıca web paketini sınar. [go.mod](../go.mod)

Hedef etiketteki temiz çalışma dizininde sürümü Git’ten alın. Etiketsiz kayıtlarda geliştirme derlemesi kullanın. Bu komutlar yüklü ağ geçidini değiştirmeden yerel bir dosya oluşturur.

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
# Development
go build -o ./mgy-dev ./cmd/gateway
go test ./...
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

Aşağıdaki komutları ihtiyaca göre ayrı çalıştırın. Hizmeti kurmadan önce ön plandaki işlemi durdurun. İlk kurulum testi için geçici kullanıcı veya sanal makine kullanın.

```bash
mgy version
mgy service status
```

[Kararlı sürüm · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Senaryo 2: Sıfırdan İlk Çalıştırma

Bir kurulum yöntemi seçin. `mgy` komutunu ön planda çalışır bırakın. Hizmet çalışıyorsa doğrudan eşleştirmeye geçin. Varsayılan aktarıcı için cloudflared elle yapılandırılmaz. Kurulum aracı yedek olarak indirebilir.

Uygulamada QR kodunu tarayın veya ağ geçidinin gösterdiği adresi tarayıcıda açın. İlk ön plan çalıştırmasında eşleşmiş cihaz yoksa kod görünür. Süresi dolduysa, görünmüyorsa veya hizmet çalışıyorsa ana makinede `mgy service status` ve ardından `mgy pair` çalıştırın.

Doğru makinede bir sohbet açın. Liste boşsa çalışma alanını, hesabı ve bağlantıyı kontrol edin. Kod varsayılan olarak 5 dakika ve tek kullanım için geçerlidir. Bağlantıyı ve QR kodunu gizli tutun.

Eşleştirme için telefonda Google parolanız gerekmez. Aktarıcıdan geçen oturumlar cihazınız ile ağ geçidiniz arasında uçtan uca şifrelenir. Kendi ağ geçidinizle eşleştirin. İsteğe bağlı hesap değiştirme özelliği yerel OAuth kimlik bilgilerini okuyabilir, yenilemek için Google’a bağlanabilir ve Antigravity’yi yeniden başlatabilir. İstekleri seçilen model sağlayıcısı işleyebilir. [Privacy](../PRIVACY.md) · [Security](../SECURITY.md)

### Senaryo 3: 5G Hücresel ve PC Masaüstü Çalışma Alanı Kontrolü
1. **Mobil hücresel test**: Telefonunuzda Wi-Fi'ı kapatın (5G/4G kullanın), Multigravity ile QR kodu tarayın ve **Ayarlar → Ağ** altında uzak E2EE relay göstergesinin yeşil olduğunu doğrulayın;
2. **PC tarayıcı testi**: Herhangi bir masaüstü tarayıcıda `https://<8hex>.multigravity.app` adresini açın ve 6 karakterli eşleştirme kodunu girerek tam E2EE **Masaüstü Çalışma Alanına (PWA olmayan)** erişin (mobil PWA görünümünü önizlemek için `/?view=pwa` ekleyin);
3. **Düz metin düşürme kontrolü**: Relay uç noktalarına şifresiz isteklerin reddedildiğini (`HTTP 426`) doğrulayın.

### Senaryo 4: Temel CLI ve Otomatik Başlayan Arka Plan Servisi

Aşağıdaki komutları ihtiyaca göre ayrı çalıştırın. Hizmeti kurmadan önce ön plandaki işlemi durdurun. İlk kurulum testi için geçici kullanıcı veya sanal makine kullanın.

- `mgy pair` · Yeni 5 dakikalık QR ve 6 karakterli kod üretir (Hub kodu için -hub)
- `mgy list` · Eşleştirilmiş mobil/web cihazlarını listeler
- `mgy cockpit` · Cockpit kota raporlama ve düşük riskli yenileme politikasını yapılandırır
- `mgy hub scan` · Çoklu makine Hub birleştirmesi için LAN mgy makinelerini keşfeder
- `mgy service install` · Arka plan servisini kaydeder ve başlatır
- `mgy service status` · Servis durumunu ve yerel sağlık yoklamasını kontrol eder
- `mgy service logs -f` · ~/.multigravity/logs/service.log dosyasını canlı takip eder
- `mgy service restart` · Güncelleme veya .env düzenlemesi sonrası yeniden başlatır
- `mgy service uninstall` · Arka plan servisini durdurur ve kaldırır

---

## 4. Tam Kaldırma

> **Kaldırma** · Yalnızca başlangıç hizmetini kaldırmak için `mgy service uninstall` çalıştırın. Ön plandaki işlemleri ayrıca durdurun. Betikler varsayılan olarak ayarları ve eşleştirmeleri siler, diğer cloudflared tünellerini durdurabilir. Önce indirip inceleyin. Örnekler hem ayarları hem cloudflared aracını korur. Homebrew için `brew uninstall mgy`, WinGet için `winget uninstall GHSaiMo.Multigravity` kullanın.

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

Ayar ve eşleştirmeleri de silmek için yedek aldıktan ve diğer tünelleri kontrol ettikten sonra iki koruma bayrağını da kaldırın. Yalnızca motoru korumak yapılandırma klasöründeki kopyayı saklamayabilir.

Geri dönmeden önce ayarları yedekleyip sürüm notlarını ve uyumluluğu kontrol edin. Yalnızca bağımsız kurulumda `mgy update <tag>` içindeki etiketi geçerli bir etiketle değiştirin. Homebrew kurulumu için `brew uninstall mgy`, WinGet kurulumu için `winget uninstall GHSaiMo.Multigravity` kullanın.

### Kabuk PATH Temizliği (İsteğe Bağlı)
`~/.local/bin` dizinini kullanan başka aracınız yoksa `~/.zshrc` veya `~/.bashrc` dosyasını düzenleyip `# Multigravity CLI PATH` ve `export PATH="$HOME/.local/bin:$PATH"` satırlarını kaldırın.

---

## 5. Resmi Sürüm Paket Matrisi

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Yalnızca Beta sayfasındaki Assets bölümünde `*-unsigned.ipa` varsa kendiniz imzalayabilirsiniz. Bu sürümlerde resmî APNs bildirimleri ve uzaktan Canlı Etkinlik güncellemeleri yoktur. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_tr.md)

Google Play sürümü mağazadan güncellenir, sistem seçicisini ve standart FCM bildirimlerini kullanır. Direct uygulama içi güncelleme, yerleşik seçici ve dataSync ön plan hizmeti sunar. Beta APK, Direct kanalındadır. Paketler ayrıdır. Mevcut kurulumun güncellenmesi aynı kanalı, uyumlu imzayı ve geçerli sürüm kodunu gerektirir. Direct v1.2.6 ve önceki sürümlerin imzası farklıdır. Önce yedek alın, sonra bir kez kaldırıp yeniden kurun.

| Paket | Hedef Platform | Notlar |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Özel release anahtarımızla imzalı doğrudan sürüm APK'sı (uygulama içi SHA-256 güncelleyici ve Obtainium destekli) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Tek mimari ikili dosya |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Tek mimari ikili dosya |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Birleşik arm64 + amd64 fat ikili dosya |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Masaüstü, NAS ve headless sunucu desteği |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | `mgy.exe` içerir (test edilmemiş Windows ARM64 kasıtlı olarak hariç tutulmuştur) |

---

## 6. Sıkça Sorulan Sorular ve Sorun Giderme

Betikleri proje deposundan alın. GitHub’a ulaşılamıyorsa arşivi güvenilir bir ağdan indirin ve resmî SHA-256 değerlerini karşılaştırın. İkili dosya doğrulaması üçüncü taraf aynadaki betiğin güvenilirliğini kanıtlamaz. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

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
