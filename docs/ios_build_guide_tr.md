# Multigravity iOS Yerel Derleme ve Cihaz Hata Ayıklama Rehberi 🍎📱

> 🌐 [简体中文](ios_build_guide.md) | [繁體中文](ios_build_guide_zh_hant.md) | [English](ios_build_guide_en.md) | [日本語](ios_build_guide_ja.md) | **Türkçe**

> 💡 **Son kullanıcıların kaynak koddan derlemesi gerekmez**: iOS için Multigravity resmi olarak **[Apple App Store](https://apps.apple.com/app/id6835508934)** üzerinde yayındadır (**[TestFlight Herkese Açık Beta](https://testflight.apple.com/join/YM7f4aSK)** ve GitHub Releases içindeki `Multigravity-v1.3.0-unsigned.ipa` ile birlikte). Uygulamayı kaynak koddan derlemek, özelleştirmek veya fiziksel cihazda hata ayıklamak istiyorsanız bu rehberi izleyin.

---

## 🛠️ 1. Ön Koşullar

- **macOS**: macOS Sequoia (15.0) veya üzeri
- **Xcode**: Xcode 16.0+ (`v1.3.0` için tam Liquid Glass ve **iPhone Duo** katlanabilir ekran SDK desteği adına en güncel Xcode 26 / 27 önerilir)
- **Dağıtım Hedefi (Deployment Target)**: **iOS 18.0+** (zarif iOS 18 geri dönüşleri, iOS 26 Liquid Glass stili ve iOS 27.1+ iPhone Duo menteşe duyarlı bölünmüş düzenler)
- **Cihaz**: Fiziksel iPhone / iPad (iOS 18.0+) veya Xcode Simulator (iOS 18.0+)
- **Apple ID**: Ücretsiz kişisel Apple ID (7 günlük yerel hata ayıklama) veya ücretli Apple Developer Program üyeliği ile çalışır

> **Kendi kendine imzalama ve anlık bildirimler hakkında not**: Ücretsiz bir Apple ID veya özel Bundle ID ile yeniden imzalamak, resmi uzak APNs bildirimlerini ve uzak Live Activity güncellemelerini devre dışı bırakır (LAN/relay E2EE sohbeti ve ön plan güncellemeleri normal çalışmaya devam eder). Kendi ücretli Geliştirici hesabınızla APNs barındırmak için bkz. [scripts/cloudflare-apns-worker/](../scripts/cloudflare-apns-worker/README.md).

---

## 📂 2. Proje Yapısı

Yerel iOS projesi `ios/` altında iki hedefle yer alır — ana uygulama ve Widget / Live Activity uzantısı:

```text
ios/
├── Multigravity.xcodeproj          # Xcode projesi (Multigravity + ActivityExtension hedefleri)
├── Info.plist                      # Ana uygulama Info.plist
├── ActivityExtension-Info.plist    # Dynamic Island / Live Activity / Widget uzantısı Info.plist
├── Multigravity/                   # Ana SwiftUI uygulama kaynak kodu ve varlıkları
│   ├── Models/                     # Protokol modelleri, oturum durumu, Live Activity ve Widget paylaşılan modelleri
│   ├── ViewModels/                 # Temel durum makineleri, akış ve kota motorları
│   ├── Services/                   # E2EE ağ, WebSocket, ses ve çevrimdışı Demo/ verileri
│   ├── Views/                      # Sohbet, onaylar, Swarm hive, kotalar, Ayarlar ve iPhone Duo düzenleri
│   ├── Resources/                  # Gömülü çevrimdışı KaTeX/mhchem ve bildirim sesleri
│   └── Assets.xcassets/            # AppIcon ve renk varlıkları
└── ActivityExtension/              # WidgetKit ve ActivityKit uzantısı
    ├── AgentActivityView.swift     # Dynamic Island ve Kilit Ekranı Live Activity (3 modlu gizlilik ile)
    ├── AgentStatusWidgetView.swift # Aktif Sohbetler Ana Ekran widget'ı
    ├── QuotaWidgetView.swift       # Tam boyutlu 5s/7g Kota widget'ları (CarPlay ve StandBy dahil)
    └── Localizable.xcstrings       # 5 dilli String Catalog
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
3. Hem `Multigravity` hem `ActivityExtension` için **Signing & Capabilities** altında:
   - **Automatically manage signing** seçeneğini etkinleştirin ve **Team** seçin;
   - *Yalnızca ücretsiz kişisel Apple ID*: Xcode yetkilendirme kısıtlaması bildirirse `Push Notifications` özelliğini kaldırın ve yalnızca ana uygulamada hata ayıklayacaksanız isteğe bağlı olarak `ActivityExtension` öğesini Embed Foundation Extensions bölümünden çıkarın.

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

1. Terminalinizde masaüstü gateway'ini başlatın:
   ```bash
   mgy
   ```
2. iPhone'unuzda Multigravity'yi açın (istediğiniz zaman çevrimdışı Demo Modunu keşfedebilir veya terminaldeki QR kodu taramak için **QR Kod Tara** seçeneğine dokunabilirsiniz) ve 1–2 saniye içinde uçtan uca şifreli oturum kurun.
