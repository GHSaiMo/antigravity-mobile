# Multigravity Hub (`mgy hub`) Çoklu Makine Birleştirme Rehberi

> 🌐 [简体中文](hub_guide.md) | [繁體中文](hub_guide_zh_hant.md) | [English](hub_guide_en.md) | [日本語](hub_guide_ja.md) | **Türkçe**

**Multigravity Hub (`mgy hub`)**, aynı LAN üzerindeki birden fazla bilgisayarı (örneğin birincil MacBook'unuz, Mac Mini, Windows masaüstü ve Linux iş istasyonunuz) **tek bir birleşik gateway giriş noktası** arkasında toplar; böylece telefonunuz yalnızca Hub ile bir kez eşleşerek tüm makinelerdeki sohbetleri, projeleri, onayları ve Live Activity akışlarını yönetebilir ve Hub'ın tek kalıcı alt alan adını (`https://<8hex>.multigravity.app`), E2EE relay tünelini ve anlık bildirim kanalını paylaşır.

Aynı zamanda Hub'a bağlı her sıradan `mgy` makinesi **tüm bağımsız gateway işlevselliğini korur**: başka bir telefon hiçbir çakışma olmadan o bilgisayarla doğrudan eşleşip bağlanabilir.

> **Önerilen sürüm**: Katılan tüm makineleri en son kararlı sürüm olan **`v1.4.0`** sürümüne güncelleyin (`mgy update`).

> Bağımsız kurulumda `mgy update` daha yeni kararlı sürümü, `mgy update --beta` test sürümünü seçer. Yeni Beta otomatik olarak eski sürüme dönmez. Sonraki kararlı sürümü bekleyin veya elle dönüşten önce yedek alıp uyumluluğu kontrol edin. Homebrew için `brew upgrade mgy` kullanın.

---

## İçindekiler

1. [Mimari ve Mod Seçimi: `mgy hub` ve Uygulama İçi Çoklu Makine Geçişi](#1-mimari-ve-mod-seçimi-mgy-hub-ve-uygulama-i%CC%87çi-çoklu-makine-geçişi)
2. [Önerilen Kurulum: Standart `mgy` + 6 Karakterli Onay Kodu](#2-önerilen-kurulum-standart-mgy--6-karakterli-onay-kodu)
3. [İleri Düzey Kurulum: Özel `mgy node` ve Paylaşılan Küme Sırrı](#3-i%CC%87leri-düzey-kurulum-özel-mgy-node-ve-paylaşılan-küme-sırrı)
4. [Günlük CLI Başvuru Tablosu](#4-günlük-cli-başvuru-tablosu)
5. [Ortam Değişkenleri ve Kalıcı Dosyalar](#5-ortam-değişkenleri-ve-kalıcı-dosyalar)
6. [Güvenlik Modeli ve Ağ Sınırları](#6-güvenlik-modeli-ve-ağ-sınırları)
7. [Sıkça Sorulan Sorular ve Sorun Giderme](#7-sıkça-sorulan-sorular-ve-sorun-giderme)

---

## 1. Mimari ve Mod Seçimi: `mgy hub` ve Uygulama İçi Çoklu Makine Geçişi

```text
                           ┌──[LAN Auth Token]──▶ Makine A (standart mgy; bağımsız çalışmaya devam eder)
Telefon (iOS/Android/PWA)  ┼─[Tek E2EE Relay]───▶ mgy hub (ana makine veya NAS -headless)
                           └──[LAN Auth Token]──▶ Makine B (standart mgy veya mgy node)
```

Multigravity, **birlikte de kullanılabilen** iki tamamlayıcı çoklu makine deseni sunar:

| Boyut | `mgy hub` (Sunucu Tarafı LAN Birleştirme) | Uygulama İçi Çoklu Makine Geçişi (Başlık Kaydırma / Seçici) |
| :--- | :--- | :--- |
| **Ağ Topolojisi** | Aynı LAN üzerindeki birden fazla bilgisayar | Farklı ağlardaki bağımsız bilgisayarlar (Ev / Ofis / Bulut) |
| **Telefon Eşleştirmeleri** | **Hub ile tek seferlik eşleştirme** (tek QR kod ve bildirim kanalı) | Her bilgisayarı bağımsız eşleştirin (yalıtılmış veri ve E2EE anahtarları) |
| **Sohbet Görünümü** | `[MakineAdı]` ön ekleri ve `filter` geçişiyle **birleşik ekran** | Aynı anda tek aktif makine; anında geçmek için başlık çubuğunu kaydırın |
| **Birleşik Kullanım** | Evdeki iş istasyonlarını tek bir `mgy hub` altında toplayın, ardından ofis bilgisayarınızı mobil uygulamaya ayrı bağlayarak "Ev Kümesi ↔ Ofis Makinesi" arasında geçiş yapın |

---

## 2. Önerilen Kurulum: Standart `mgy` + 6 Karakterli Onay Kodu

Bu yöntem, **bağımsız erişimi koruyan en zahmetsiz yoldur**: her bilgisayar özel çalışan bayrakları veya manuel IP araması gerektirmeden standart `mgy` çalıştırır.

### Adım 1: Her İş İstasyonunda Standart `mgy` Başlatın

Birleştirmek istediğiniz her makinede (örn. `MacMini`, `WinPC`) şunu çalıştırın:

```bash
mgy
```

> Standart `mgy`, varsayılan olarak **pasif LAN keşfini** etkinleştirir — yalnızca LAN Hub yoklamalarına yanıt verir, istenmeyen yayın trafiği göndermez ve açık onay olmadan asla API erişimi vermez.

### Adım 2: Ana Makinenizde veya NAS'ta `mgy hub` Başlatın

- **Hub görevi gören birincil iş istasyonu** (yerel Antigravity + LAN makinelerine hizmet verir):
  ```bash
  mgy hub -name HomeHub
  ```
- **Headless Hub olarak 7/24 açık NAS / Linux sunucu** (yerel Antigravity gerektirmez; birleştirici, E2EE tüneli ve bildirim relay'i olarak çalışır):
  ```bash
  mgy hub -headless -name HomeHub
  ```

Başlatıldığında `mgy hub`, LAN'ı otomatik tarar (~1,2 sn) ve keşfedilen `mgy` makinelerini doğrudan başlangıç bilgisinde listeler:

```text
  ➜  Hub Mode:      Headless (Saved nodes: 0 | Join code: 9K4M2P)
  ➜  LAN Discovery: Found 2 mgy hosts ready to pair (6-char code required):
       • MacMini (http://192.168.50.99:58900)  [mgy hub pair MacMini]
       • WinPC   (http://192.168.50.18:58900)  [mgy hub pair WinPC]
```

Başka bir makine `mgy`'yi daha sonra başlatırsa, Hub üzerinden istediğiniz zaman yeni bir tarama tetikleyebilirsiniz:

```bash
mgy hub scan
```

### Adım 3: Tek Kullanımlık 6 Karakterli Onay Koduyla Eşleştirin (Yalnızca İlk Seferde)

#### Senaryo A: Hedef Terminal Görünür Durumda (Etkileşimli AirPlay Tarzı Akış)

Hub üzerinden makine adı veya LAN IP'si ile eşleştirmeyi başlatın:

```bash
mgy hub pair MacMini
# Veya açık bir IP / URL belirtin (alt ağlar arasında veya UDP yayını engelliyken yararlıdır):
mgy hub pair 192.168.50.99
mgy hub pair http://192.168.50.99:58910 -name LivingRoomMini
```

1. `MacMini` terminali anında **6 karakterli tek kullanımlık bir onay kodu** yazdırır (örn. `A7K 9P2`, 2 dakika geçerli, en fazla 3 deneme);
2. Kodu Hub istemine girin (boşluklar ve büyük/küçük harf yok sayılır, örn. `a7k9p2`);
3. Doğrulandıktan sonra bağlantı **hedef makineyi yeniden başlatmadan anında etkinleşir**: her iki taraf da kimlik bilgilerini kalıcı olarak kaydeder ve sonraki yeniden başlatmalarda otomatik yeniden bağlanır.

#### Senaryo B: Hedef Arka Planda / `tmux` / Sistem Servisinde Çalışıyor

1. Hedef makinede şunu çalıştırın:
   ```bash
   mgy pair -hub
   ```
   Bu komut 6 karakterli bir kod ve kopyalamaya hazır eşleştirme komutu yazdırır (`-copy` panoya kopyalar, `-uri` yalnızca kodu verir).
2. Hub üzerinde etkileşimsiz eşleştirmeyi tek adımda tamamlayın:
   ```bash
   mgy hub pair http://192.168.50.99:58900 -code A7K9P2
   ```

### Adım 4: Telefonunuzu Hub ile Eşleştirin

**Hub** tarafından gösterilen QR kodu tarayın (veya Hub üzerinde `mgy pair` çalıştırın). Bağlı makinelerdeki tüm oturumlar ve çalışma alanları otomatik olarak `[MacMini]`, `[WinPC]` vb. ön eklerle görünür.

> **Bağımsız çalışma uyumluluğu**: Hub'a bağlı standart bir `mgy` makinesi, Hub ile çakışmadan başka bir telefonla doğrudan eşleşmeye devam edebilir (o makinede `mgy pair` ile).

---

## 3. İleri Düzey Kurulum: Özel `mgy node` ve Paylaşılan Küme Sırrı

**Kendi genel relay tüneline veya başlangıç QR koduna ihtiyaç duymayan** özel LAN çalışan makineleri için `mgy node` kullanın:

### Yöntem A: 6 Karakterli Hub Katılım Kodu

`mgy hub` başlangıç bilgisinde gösterilen katılım komutunu kopyalayın (ilk katılımdan sonra kimlik bilgileri kalıcı olarak saklanır):

```bash
mgy node -hub http://192.168.50.10:58900 -code <JOIN_CODE> -name MacMini
```

### Yöntem B: Paylaşılan Küme Sırrı (IP Girmeden Otomatik LAN Keşfi)

`systemd` / `launchd` / `tmux` ile yönetilen 7/24 açık LAN kümeleri için idealdir:

1. Hub üzerindeki küme sırrını görüntüleyin:
   ```bash
   mgy hub secret
   ```
2. Çalışan düğümleri aynı sırla başlatın (aynı alt ağda `-hub` atlanabilir; eşler UDP `58901` üzerinden geri döndürülemez parmak izleri paylaşır, düz metin sır asla ağdan geçmez):
   ```bash
   mgy node -secret <HUB_CLUSTER_SECRET> -name MacMini
   # Veya ortam değişkeniyle:
   MGY_HUB_SECRET=<HUB_CLUSTER_SECRET> mgy node -name MacMini
   ```

### Yöntem C: Statik Düğüm Listesi (Yayın Olmadan / VLAN'lar Arası)

```bash
mgy hub -headless -no-discovery \
  -secret <SECRET> \
  -nodes M1=http://192.168.50.12:58900,M2=http://192.168.50.13:58900
```

> **İpucu**: `mgy node` varsayılan olarak kendi genel tünelini kapatır. Bir düğümün bağımsız uzaktan erişime de ihtiyacı varsa `MGY_NODE_ENABLE_TUNNEL=1` ayarlayın ve `mgy pair` çalıştırın.

---

## 4. Günlük CLI Başvuru Tablosu

### Hub Komutları

| Komut | Açıklama |
| :--- | :--- |
| `mgy hub [-headless] [-name Ad]` | Birleşik Hub gateway'ini başlatır (LAN `mgy` makinelerini otomatik tarar) |
| `mgy hub scan` | LAN üzerindeki standart `mgy` ve düğüm örneklerini aktif olarak tarar |
| `mgy hub pair <ad\|IP\|URL> [-code KOD] [-name TakmaAd]` | Bir LAN standart `mgy` makinesini 6 karakterli kodla eşleştirir |
| `mgy hub status` / `mgy hub nodes` | Hub durumunu, bağlı düğüm gecikme/sağlık durumunu ve keşfedilen makineleri gösterir |
| `mgy hub filter <all\|local\|node>` | Mobil birleşik görünümü değiştirir (istemcilere canlı yenileme gönderir) |
| `mgy hub remove <id\|ad>` | Bir düğümü Hub'dan kaldırır (çevrimdışı da çalışır) |
| `mgy hub add <url> [-name Ad] [-token Token]` | Manuel olarak statik düğüm ekler |
| `mgy hub secret` | Paylaşılan küme sırrını ve etkileşimsiz katılım komutunu gösterir |

### Bağlı Standart `mgy` Makine Komutları

| Komut | Açıklama |
| :--- | :--- |
| `mgy pair -hub [-copy]` | 6 karakterli LAN Hub onay kodu üretir (servis / `tmux` makineleri için) |
| `mgy hub links` | Bu makineye erişim yetkisi olan tüm Hub'ları listeler (çevrimdışı çalışır) |
| `mgy hub unlink <hub_id\|ad>` | Bir Hub'ın yetkisini anında iptal eder (doğrudan eşleştirilmiş telefonlara dokunmaz) |

*(Gateway varsayılan `58900` portu dışında çalışıyorsa herhangi bir alt komuta `-port <port>` ekleyin.)*

---

## 5. Ortam Değişkenleri ve Kalıcı Dosyalar

### Yaygın Ortam Değişkenleri (`~/.multigravity/.env`)

| Değişken | Geçerli Olduğu Yer | Açıklama |
| :--- | :--- | :--- |
| `MGY_HUB_HEADLESS` | Hub | Headless birleştirme için `1` yapın (yerel Antigravity kontrolünü atlar; NAS için idealdir) |
| `MGY_HUB_NAME` / `MGY_NODE_NAME` | Hub / Düğüm | `[Ad]` ön eklerinde kullanılan görünen ad (varsayılan: hostname) |
| `MGY_HUB_SECRET` | Hub / Düğüm | Dokunmadan `mgy node` otomatik keşfi için paylaşılan küme sırrı |
| `MGY_HUB_NODES` | Hub | Virgülle ayrılmış statik düğüm listesi, örn. `M1=http://192.168.50.12:58900` |
| `MGY_HUB_URL` / `MGY_HUB_CODE` | Düğüm | `mgy node` için hedef Hub URL'si ve 6 karakterli katılım kodu |
| `MGY_HUB_DISCOVERY_PORT` | Tümü | LAN UDP keşif portu (varsayılan `58901`) |
| `MGY_DISABLE_DISCOVERY` | Tümü | LAN UDP keşfini ve pasif yanıtları tamamen kapatmak için `1` yapın (`-no-discovery`) |
| `MGY_NODE_ENABLE_TUNNEL` | Düğüm | Bir `mgy node` örneğinin kendi genel tünelini de açık tutması için `1` yapın |

### Kalıcı Durum Dosyaları (`~/.multigravity/`, izin `0600`)

- `hub_nodes.json` (Hub tarafı): bağlı düğüm kaydı, düğüm bazlı token'lar, küme sırrı ve `active_filter`.
- `hub_links.json` (standart `mgy` tarafı): yetkili Hub kimlikleri, URL'ler ve bağımsız `nodeToken` değerleri.
- `hub_node.json` (düğüm kimliği): kalıcı `NodeID` ve `mgy node` bağlantı bilgileri.

---

## 6. Güvenlik Modeli ve Ağ Sınırları

1. **Varsayılan Olarak Yetkisiz Erişim Yok**: Pasif keşif yalnızca hassas olmayan üst verileri (`NodeID`, makine adı, işletim sistemi, port, sağlık durumu) döndürür — asla API erişimi sağlamaz. `-host 127.0.0.1` ile dinlemek veya `-no-discovery` geçmek keşif yanıtlarını tamamen kapatır.
2. **Sıkı Özel LAN Kaynak Zorunluluğu**: Eşleştirme ve doğrulama uç noktaları (`/api/v1/hub/pair-request`, `/api/v1/hub/pair-confirm`, `/api/v1/hub/verify`) kesinlikle doğrudan özel LAN veya loopback kaynak IP'si gerektirir; proxy, Cloudflare Tunnel veya E2EE relay üzerinden gelen istekleri `HTTP 403` ile reddeder.
3. **Kaba Kuvvet ve Hız Sınırı Koruması**: 6 karakterli karıştırılmayan alfanümerik kodlar (32⁶ ≈ 1,07 milyar kombinasyon), 120 sn geçerlilik, 3 başarısız denemede anında iptal, IP başına dakikada en fazla 2 eşleştirme isteği ve istek yapan `HubID`'ye bağlılık.
4. **DHCP IP Değişikliği Ele Geçirme Koruması**: Eşleştirilmiş bir düğümün LAN IP'si değiştiğinde Hub **`nodeToken` değerini asla yeni IP'ye doğrudan göndermez** — `BaseURL` bilgisini güncellemeden önce rastgele bir `nonce` gönderir ve `/api/v1/hub/verify` üzerinden `HMAC-SHA256(nodeToken, nonce)` doğrulaması yapar.
5. **Denetlenebilir ve Tek Yönlü İptal Edilebilir**: Hedef makineler, doğrudan eşleştirilmiş mobil cihazları etkilemeden `mgy hub links` / `mgy hub unlink` ile diledikleri zaman herhangi bir Hub yetkisini inceleyebilir veya iptal edebilir.

---

## 7. Sıkça Sorulan Sorular ve Sorun Giderme

- **`mgy hub` veya `mgy hub scan` LAN üzerindeki diğer `mgy` makinelerini bulamıyor mu?**
  1. Hedef makinelerin `-host 127.0.0.1` veya `-no-discovery` olmadan en güncel kararlı `mgy` (`v1.4.0`) sürümünü çalıştırdığından emin olun;
  2. Her iki makinenin aynı L2 alt ağında olduğunu ve yönlendirici/ofis Wi-Fi **AP Isolation (İstemci Yalıtımı)** ayarının kapalı olduğunu doğrulayın;
  3. macOS **Yerel Ağ** izninin veya Windows Güvenlik Duvarının `mgy` uygulamasına (TCP `58900` ve UDP `58901`) izin verdiğini doğrulayın ve TUN proxy araçlarının (Clash/Surge) LAN rotalarını yönlendirip yönlendirmediğini kontrol edin;
  4. UDP yayını engelli olsa bile doğrudan IP ile eşleştirme yapabilirsiniz: `mgy hub pair 192.168.50.99`.

- **Aynı telefon hem Hub ile hem de Hub'a bağlı standart bir `mgy` makinesiyle eşleşirse ne olur?**
  Her iki bağlantı da çalışır, ancak o standart makineden gelen bildirimler **iki kez** iletilir (biri doğrudan, biri Hub üzerinden). Tek bir telefonu yalnızca Hub ile eşleştirin; farklı telefonların tekil makinelere doğrudan bağlanması birbirini etkilemez.

- **Herkese açık Wi-Fi veya kurumsal ağlarda yerel `mgy` örneğimi LAN keşfinden nasıl gizlerim?**
  `-no-discovery` bayrağıyla başlatın veya `~/.multigravity/.env` dosyasına `MGY_DISABLE_DISCOVERY=1` ekleyin.
