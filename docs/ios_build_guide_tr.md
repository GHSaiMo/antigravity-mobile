# Multigravity iOS Yerel Derleme ve Cihaz Hata Ayıklama Rehberi 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | [English](ios_build_guide_en.md) | [日本語](ios_build_guide_ja.md) | **Türkçe**

> [App Store](https://apps.apple.com/app/id6835508934) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
>
> Günlük kullanım için kararlı sürümü seçin. Test dosyalarını Beta sayfasında kontrol edin. iOS için TestFlight kullanın. Sürümler gruba göre değişebilir. Yalnızca Beta sayfasındaki Assets bölümünde `*-unsigned.ipa` varsa kendiniz imzalayabilirsiniz. Bu sürümlerde resmî APNs bildirimleri ve uzaktan Canlı Etkinlik güncellemeleri yoktur.

---

## 🛠️ 1. Ön Koşullar

- **iOS 17.0+ · iPadOS 17.0+ · watchOS 11.0+**
- **Xcode** · Projenin gerektirdiği Swift, iOS ve watchOS SDK’larını içeren bir Xcode ve uyumlu macOS kullanın. Cihazların minimum işletim sistemi ile derleme SDK’sı ayrı gereksinimlerdir.

> **Kendi kendine imzalama ve anlık bildirimler hakkında not**: Ücretsiz bir Apple ID veya özel Bundle ID ile yeniden imzalamak, resmi uzak APNs bildirimlerini ve uzak Live Activity güncellemelerini devre dışı bırakır (LAN/relay E2EE sohbeti ve ön plan güncellemeleri normal çalışmaya devam eder). Kendi ücretli Geliştirici hesabınızla APNs barındırmak için bkz. [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md).

---

## 📂 2. Proje Yapısı

`Multigravity` · `ActivityExtension` · `ShareExtension` · `MultigravityWatch` · `MultigravityWatchWidgets`

```text
ios/
├── Multigravity.xcodeproj          # Multigravity + ActivityExtension + ShareExtension + watchOS
├── Info.plist                      # Ana uygulama Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / Live Activity / Widget uzantısı Info.plist
├── Multigravity/                   # Ana SwiftUI uygulama kaynak kodu ve varlıkları
│   ├── Models/                     # Protokol modelleri, oturum durumu, Live Activity ve Widget paylaşılan modelleri
│   ├── ViewModels/                 # Temel durum makineleri, akış ve kota motorları
│   ├── Services/                   # E2EE ağ, WebSocket, ses ve çevrimdışı Demo/ verileri
│   ├── Views/                      # Sohbet, onaylar, Swarm hive, kotalar, Ayarlar ve iPhone Duo düzenleri
│   ├── Resources/                  # Gömülü çevrimdışı KaTeX/mhchem ve bildirim sesleri
│   └── Assets.xcassets/            # AppIcon ve renk varlıkları
├── ShareExtension/
├── MultigravityWatch/
├── MultigravityWatchWidgets/
└── ActivityExtension/              # WidgetKit ve ActivityKit uzantısı
    ├── AgentActivityView.swift     # Dynamic Island ve Kilit Ekranı Live Activity (3 modlu gizlilik ile)
    ├── AgentStatusWidgetView.swift # Aktif Sohbetler Ana Ekran widget'ı
    ├── QuotaWidgetView.swift       # Tam boyutlu 5s/7g Kota widget'ları (CarPlay ve StandBy dahil)
    └── Localizable.xcstrings       # String Catalog
```

---

## 🚀 3. Projeyi Açın ve SPM Bağımlılıklarını Çözümleyin

1. **Projeyi açın**:
   ```bash
   open ios/Multigravity.xcodeproj
   ```
2. **Swift Package Manager (SPM)**:
   Proje yalnızca yerel SPM kullanır (CocoaPods veya Carthage yoktur) ve tek bir harici pakete sahiptir: **`ZLPhotoBrowser`**. Xcode bunu otomatik çözümler; kesintiye uğrarsa **File ➔ Packages ➔ Resolve Package Versions** seçeneğine tıklayın.

---

## ✍️ 4. Tek Ayarlı Bundle ID (`APP_BUNDLE_ID_BASE`) ve İmzalama

`v1.3.0` sürümünden itibaren her iki hedef tek bir parametreli derleme ayarını paylaşır — **`APP_BUNDLE_ID_BASE`** (varsayılan: `com.ghsaimo.antigravity`) — böylece birden fazla tanımlayıcı aramanız gerekmez:

1. Xcode Proje Gezgini'nde en üstteki mavi **`Multigravity`** proje simgesini seçin;
2. **PROJECT ➔ Multigravity ➔ Build Settings** bölümünü açın, **`APP_BUNDLE_ID_BASE`** arayın ve kendi benzersiz ters-DNS ön ekinizle değiştirin (örn. `com.adiniz.multigravity`):
   - `Multigravity`, `$(APP_BUNDLE_ID_BASE)` olarak çözümlenir;
   - `ActivityExtension`, `$(APP_BUNDLE_ID_BASE).ActivityExtension` olarak çözümlenir.
   - `ShareExtension` → `$(APP_BUNDLE_ID_BASE).ShareExtension`
   - `MultigravityWatch` → `$(APP_BUNDLE_ID_BASE).watchkitapp`
   - `MultigravityWatchWidgets` → `$(APP_BUNDLE_ID_BASE).watchkitapp.widgets`
3. Tüm gömülü hedeflerde Signing & Capabilities bölümünden ekibinizi seçip desteklenen App Groups, bildirim yetkileri ve profilleri kontrol edin.

---

## 📱 5. Fiziksel Cihaz Kurulumu ve Kablosuz Hata Ayıklama İpuçları

1. iPhone / iPad cihazınızı USB ile bağlayın ve **Bu Bilgisayara Güven (Trust This Computer)** seçeneğine dokunun;
2. iOS üzerinde **Ayarlar ➔ Gizlilik ve Güvenlik ➔ Geliştirici Modu** seçeneğini açın;
3. Xcode hedef seçicisinden fiziksel cihazınızı seçin.

> 🚨 **Kablosuz hata ayıklama sorun giderme**:
> - Mac'iniz kablolu Ethernet ile bağlıysa ve kablosuz hata ayıklama `unavailable` veya `RSD` zaman aşımı bildiriyorsa, çift ağ kartı kaynaklı asimetrik mDNS/Bonjour yönlendirmesini önlemek için Mac Wi-Fi'ını kapatın;
> - Sistem proxy araçlarının (Clash, Surge vb.) `localhost`, `*.local`, `*.coredevice.local` ve özel LAN alt ağlarını (`192.168.0.0/16`, `10.0.0.0/8`, `172.16.0.0/12`) atladığından emin olun.

---

## 🔨 6. Derleme ve Doğrulama

### Seçenek A: Xcode Üzerinden Çalıştırma
Cihazınızda derleyip kurmak için **`Cmd + R`** tuşlarına basın. Kişisel sertifikayla ilk açılışta **Ayarlar ➔ Genel ➔ VPN ve Aygıt Yönetimi** altından geliştirici profilinize güvenin.

### Seçenek B: Headless CLI Doğrulaması (İmzasız, Temiz `/tmp` DerivedData)

```bash
DEVELOPER_DIR=/Applications/Xcode.app/Contents/Developer xcodebuild \
  -project ios/Multigravity.xcodeproj \
  -scheme Multigravity \
  -destination 'generic/platform=iOS' \
  -derivedDataPath /tmp/mgy-ios-dd \
  clean build CODE_SIGN_IDENTITY="" CODE_SIGNING_REQUIRED=NO CODE_SIGNING_ALLOWED=NO && \
  rm -rf /tmp/mgy-ios-dd
```

`** BUILD SUCCEEDED **` çıktısını görmek iOS projesinin temiz şekilde derlendiğini doğrular.

---

## 🔑 7. Gateway'i Başlatın ve Eşleştirin

Bilgisayarı veya sunucuyu çevrimiçi tutun. Antigravity masaüstü uygulamasında oturum açın ve uygulamayı açık bırakın. Grafik arayüzü olmayan sistemlerde CLI sunucusunu başlatın. Yalnızca `agy` arayüzünü açmak yetmez. [CLI](agy_cli_guide_tr.md)

Bir kurulum yöntemi seçin. `mgy` komutunu ön planda çalışır bırakın. Hizmet çalışıyorsa doğrudan eşleştirmeye geçin. [mgy](installation_and_testing_guide_tr.md)

Uygulamada QR kodunu tarayın veya ağ geçidinin gösterdiği adresi tarayıcıda açın. İlk ön plan çalıştırmasında eşleşmiş cihaz yoksa kod görünür. Süresi dolduysa, görünmüyorsa veya hizmet çalışıyorsa ana makinede `mgy service status` ve ardından `mgy pair` çalıştırın.

Doğru makinede bir sohbet açın. Liste boşsa çalışma alanını, hesabı ve bağlantıyı kontrol edin. Kod varsayılan olarak 5 dakika ve tek kullanım için geçerlidir. Bağlantıyı ve QR kodunu gizli tutun.
