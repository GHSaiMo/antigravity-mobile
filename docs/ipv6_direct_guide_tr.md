# Multigravity (`mgy`) IPv6 Doğrudan Bağlantı Rehberi

> 🌐 [简体中文](ipv6_direct_guide.md) | [繁體中文](ipv6_direct_guide_zh_hant.md) | [English](ipv6_direct_guide_en.md) | [日本語](ipv6_direct_guide_ja.md) | **Türkçe**

Ev internetinizde, kampüs ağınızda, ofis intranetinizde veya bulut sunucunuzda **IPv6** varsa, Multigravity gateway üzerinde **IPv4/IPv6 çift yığın (dual-stack) dinlemeyi** (ve isteğe bağlı **harici proxy gerektirmeyen yerel HTTPS portunu**) etkinleştirebilirsiniz. Böylece telefonunuz 5G/4G veya IPv6 destekli herhangi bir ağ üzerinden bilgisayarınıza daha düşük gecikme ve daha yüksek aktarım hızıyla doğrudan bağlanabilir; yalnızca IPv4 destekleyen bir Wi-Fi ağına geçtiğinizde ise otomatik olarak resmi sıfır bilgi E2EE relay'ine geçiş yapar.

> **Sürüm gereksinimleri**: Masaüstü gateway `mgy >= v1.3.0` (ilk kez `v1.2.9-hotfix.1` ile eklendi ve artık tüm kararlı sürümlerde yerleşiktir). **Varsayılan olarak kapalıdır (yalnızca IPv4 `tcp4`)**, isteğe bağlı etkinleştirilir ve mevcut kullanıcıları etkilemez.  
> **Mobil uygulamalar**: iOS / Android, **DDNS + HTTPS** doğrudan bağlantılarıyla kutudan çıktığı gibi çalışır.

> Bağımsız kurulumda `mgy update` daha yeni kararlı sürümü, `mgy update --beta` test sürümünü seçer. Yeni Beta otomatik olarak eski sürüme dönmez. Sonraki kararlı sürümü bekleyin veya elle dönüşten önce yedek alıp uyumluluğu kontrol edin. Homebrew için `brew upgrade mgy` kullanın.

---

## İçindekiler

1. [Gateway'i Yükseltin](#1-gatewayi-yükseltin)
2. [Doğrudan Bağlantı Modunuzu Seçin](#2-doğrudan-bağlantı-modunuzu-seçin)
3. [Ön Koşullar: IPv6 ve Yönlendirici Güvenlik Duvarını Doğrulayın](#3-ön-koşullar-ipv6-ve-yönlendirici-güvenlik-duvarını-doğrulayın)
4. [Seçenek 1 (Önerilen): DDNS + Yerel Gateway HTTPS (Ek Proxy Yok)](#4-seçenek-1-önerilen-ddns--yerel-gateway-https-ek-proxy-yok)
5. [Seçenek 2: DDNS + HTTP/TLS Proxy (Caddy / Nginx / Lucky)](#5-seçenek-2-ddns--httptls-proxy-caddy--nginx--lucky)
6. [Seçenek 3: Tailscale / Özel LAN IPv6 Doğrudan Bağlantı](#6-seçenek-3-tailscale--özel-lan-ipv6-doğrudan-bağlantı)
7. [Mobil Uygulama Kurulumu ve Otomatik Yönlendirme Önceliği](#7-mobil-uygulama-kurulumu-ve-otomatik-yönlendirme-önceliği)
8. [İleri Düzey Seçenekler: Saf Doğrudan / Zorunlu E2EE / Otomatik Servis](#8-i%CC%87leri-düzey-seçenekler-saf-doğrudan--zorunlu-e2ee--otomatik-servis)
9. [CLI Bayrakları ve Ortam Değişkenleri Başvurusu](#9-cli-bayrakları-ve-ortam-değişkenleri-başvurusu)
10. [Sıkça Sorulan Sorular ve Sorun Giderme](#10-sıkça-sorulan-sorular-ve-sorun-giderme)

---

## 1. Gateway'i Yükseltin

`mgy` barındıran bilgisayarda aşağıdaki komutu çalıştırın:

```bash
# Kararlı sürüm · https://github.com/GHSaiMo/antigravity-mobile/releases/latest
mgy update

# Kurulu sürümü doğrulayın
mgy version
```

Yeni bayrakların kullanılabilir olduğunu doğrulayın:

```bash
mgy help | grep -E "ipv6|tls-"
```

`-ipv6`, `-tls-cert`, `-tls-key` ve `-tls-port` seçeneklerini görmelisiniz.

---

## 2. Doğrudan Bağlantı Modunuzu Seçin

| Mod | Kimler İçin İdeal? | Alan Adı ve TLS Sertifikası Gerekli mi? | Öneri |
| :--- | :--- | :--- | :--- |
| **Seçenek 1: DDNS + Yerel Gateway HTTPS** | Zaten bir alan adınız ve ACME sertifikanız var, Nginx/Caddy kurmak istemiyorsunuz | Evet (otomatik sıcak yenileme ile doğrudan `mgy` tarafından sunulur) | ⭐⭐⭐⭐⭐ En basit |
| **Seçenek 2: DDNS + Caddy / Nginx / Lucky** | Makinenizde, NAS'ta veya yönlendiricide zaten bir HTTP/TLS proxy çalıştırıyorsunuz | Proxy sunucunuz tarafından otomatik yönetilir | ⭐⭐⭐⭐⭐ Zaten proxy'niz varsa en iyisi |
| **Seçenek 3: Tailscale / Özel IPv6** | Tailscale mesh VPN kullanıyorsunuz veya yalnızca özel LAN IPv6 gerekiyor | Hayır (şifreli tünel veya yerel ağ) | ⭐⭐⭐⭐ Alan adı gerektirmeyen kurulum |

> **Yalın genel IPv6 adresi üzerinden şifresiz HTTP (örn. `http://[2408:...]:58900`) neden desteklenmez?**
> 1. **Güvenlik**: Genel internet üzerinden düz metin HTTP, cihaz Bearer token'larını ve sohbet verilerini aktarım sırasında açıkta bırakır;
> 2. **Platform politikaları**: Hem iOS App Transport Security (ATS) hem de Android şifresiz trafik güvenlik katmanı genel adreslere düz metin HTTP'yi engeller;
> 3. **Adres kararlılığı**: Ev internet sağlayıcısı IPv6 önekleri ve işletim sistemi gizlilik uzantıları dönemsel olarak değişir — bir DDNS alan adı (`AAAA` kaydı) kullanmak yeniden eşleştirme gerekmeden bağlantıları kararlı tutar.

---

## 3. Ön Koşullar: IPv6 ve Yönlendirici Güvenlik Duvarını Doğrulayın

### 3.1 Bilgisayarınızın Genel IPv6 Adresi Olup Olmadığını Kontrol Edin

- **macOS / Linux**:
  ```bash
  curl -6 -s https://api64.ipify.org && echo
  ```
- **Windows (PowerShell)**:
  ```powershell
  curl.exe -6 -s https://api64.ipify.org
  ```

Bu komut küresel bir unicast adresi (`2001:...`, `2408:...`, `2409:...`, `240e:...` veya `2606:...` gibi) yazdırıyorsa bilgisayarınızın genel IPv6 bağlantısı vardır.

### 3.2 Yönlendiricinizin IPv6 Güvenlik Duvarında Gelen Trafiğe İzin Verin

Çoğu ev yönlendiricisi ve ISS ONT cihazı varsayılan olarak bir **IPv6 Güvenlik Duvarı** etkinleştirir ve istenmeyen gelen TCP bağlantılarını engeller.

- **Önerilen uygulama**: Yönlendiricinizin IPv6 Güvenlik Duvarına **yalnızca HTTPS portunuz** için (örneğin Seçenek 1'de `58943` veya Seçenek 2'de proxy'nizin HTTPS portu) hedefli bir gelen TCP izin kuralı ekleyin. **HTTP portu `58900`'ü internete açmayın ve tüm IPv6 güvenlik duvarını kapatmayın.**
- **Ev ISS'lerinde 80 / 443 portlarından kaçının**: Birçok ev internet sağlayıcısı gelen TCP `80` ve `443` portlarını engeller. Varsayılan **`58943`** gibi yüksek bir port kullanın.

---

## 4. Seçenek 1 (Önerilen): DDNS + Yerel Gateway HTTPS (Ek Proxy Yok)

`mgy`, yerel CLI komutları (`mgy pair` / `list` / `clear`) ve Wi-Fi LAN erişimi için ana HTTP portunu (`58900`) olduğu gibi bırakırken, ayrı bir portta (varsayılan `58943`) doğrudan **yerel TLS 1.2+** sunabilir.

### Adım 1: DDNS AAAA Kaydı ve PEM Sertifikası Hazırlayın

- Alan adınızın **AAAA kaydını** (örn. `home.example.com`) bilgisayarınızın genel IPv6 adresine yönlendirmek için `ddns-go`, Lucky, yönlendirici DDNS'i veya DNS sağlayıcınızın API'sini kullanın.
- `acme.sh`, `certbot`, `ddns-go` veya Lucky ile ücretsiz bir Let's Encrypt / ZeroSSL sertifikası alın; iki PEM dosyası elde edersiniz:
  - Tam sertifika zinciri: `fullchain.pem` (**her zaman yalnızca yaprak sertifika olan `cert.pem` yerine tam zinciri kullanın**)
  - Özel anahtar: `privkey.pem`

### Adım 2: `~/.multigravity/.env` Dosyasını Düzenleyin

`~/.multigravity/.env` dosyasını (Windows'ta `%USERPROFILE%\.multigravity\.env`) açın veya oluşturun ve şunu ekleyin:

```env
# IPv4 / IPv6 çift yığın dinlemeyi etkinleştir
MULTIGRAVITY_ENABLE_IPV6=1

# Ayrı yerel HTTPS portunu etkinleştir (otomatik ACME sertifika sıcak yenileme destekli)
MGY_TLS_CERT=/path/to/fullchain.pem
MGY_TLS_KEY=/path/to/privkey.pem
MGY_TLS_PORT=58943

# İsteğe bağlı: DDNS alan adınızı doğrudan başlangıç bilgisinde göster
DDNS_HOST=home.example.com
```

Geçici olarak CLI bayraklarıyla da test edebilirsiniz:

```bash
mgy -ipv6 -tls-cert /path/to/fullchain.pem -tls-key /path/to/privkey.pem -tls-port 58943 -ddns home.example.com
```

### Adım 3: Gateway'i Yeniden Başlatın ve Başlangıç Bilgisini Kontrol Edin

`mgy` yeniden başlatıldıktan sonra başlangıç ekranında iki doğrulama satırı görünür:

```text
  ➜  Listen Stack: IPv4 / IPv6 dual-stack enabled (:58900 | Tailscale/proxy/DDNS direct ready)
  ➜  Native HTTPS: https://home.example.com:58943 (TLS 1.2+, auto-reload cert, listening on :58943)
```

### Adım 4: Dışarıdan IPv6 HTTPS Erişilebilirliğini Doğrulayın

Yönlendiricinizin IPv6 güvenlik duvarında gelen TCP `58943` portunu açtıktan sonra hücresel ağdan (5G/4G) veya başka bir IPv6 makineden test edin:

```bash
curl -6 -i https://home.example.com:58943/healthz
```

`{"status":"ok", ...}` gövdesiyle dönen bir `HTTP/2 200` (veya `HTTP/1.1 200`) yanıtı, IPv6 HTTPS doğrudan yolunuzun uçtan uca çalıştığını doğrular.

> **Otomatik sertifika yenileme**: `mgy`, her 30 saniyede bir sertifika/anahtar dosyasının değişiklik zamanını ve boyutunu kontrol eder ve yenilenen ACME sertifikalarını **gateway'i yeniden başlatmadan** sıcak olarak yükler. Yenileme sırasında dosya anlık olarak yarım yazılmışsa önceki geçerli sertifika güvenle korunur.

---

## 5. Seçenek 2: DDNS + HTTP/TLS Proxy (Caddy / Nginx / Lucky)

HTTPS sonlandırma ve otomatik sertifika yenileme için zaten Caddy, Nginx veya Lucky çalıştırıyorsanız trafiği `58900` portundaki `mgy` servisine yönlendirmeniz yeterlidir.

### Adım 1: Çift Yığın Dinlemenin Gerekli Olup Olmadığına Karar Verin

- **Proxy, `mgy` ile aynı bilgisayarda çalışıyorsa**: Doğrudan `http://127.0.0.1:58900` adresine yönlendirin — `MULTIGRAVITY_ENABLE_IPV6=1` bile gerekmez.
- **Proxy başka bir cihazda (yönlendirici / NAS) çalışıyor ve `mgy`'ye IPv6 üzerinden bağlanıyorsa**: `mgy` çalışan bilgisayardaki `~/.multigravity/.env` dosyasına şunu ekleyin:
  ```env
  MULTIGRAVITY_ENABLE_IPV6=1
  ```
  Ardından proxy hedefini `http://[<host-ipv6>]:58900` (veya makinenin LAN IPv4 adresi `http://<lan-ipv4>:58900`) olarak ayarlayın.

### Adım 2: Proxy Yapılandırma Örnekleri

> Multigravity canlı güncellemeleri ve olayları **WebSocket** üzerinden aktarır. Proxy sunucunuzun `Upgrade` / `Connection` başlıklarını ilettiğinden ve geniş bir okuma zaman aşımı kullandığından emin olun.

#### Caddy (Otomatik HTTPS + Yerel WebSocket Desteği)

```caddyfile
home.example.com:58943 {
    reverse_proxy 127.0.0.1:58900
}
```

#### Nginx

```nginx
server {
    listen [::]:58943 ssl http2;
    listen 58943 ssl http2;
    server_name home.example.com;

    ssl_certificate     /path/to/fullchain.pem;
    ssl_certificate_key /path/to/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    client_max_body_size 64m;

    location / {
        proxy_pass http://127.0.0.1:58900;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;

        # WebSocket ve canlı akış için gerekli
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection "upgrade";
        proxy_read_timeout 3600s;
        proxy_send_timeout 3600s;
        proxy_buffering off;
    }
}
```

#### Lucky (Yazılımsal Yönlendiriciler / NAS Üzerinde Popüler)

1. **Dynamic DNS** altında IPv6 DDNS (`AAAA` kaydı) ayarını yapın;
2. **SSL/TLS Certificates** altında alan adınız için bir ACME sertifikası alın;
3. Bir **Web Service** kuralı oluşturun:
   - Dinleme türü: `tcp6` (veya `tcp4` + `tcp6`), port: `58943` gibi yüksek bir port, **TLS** etkin;
   - Alt kural ön uç alan adı: `home.example.com`, arka uç adresi: `http://127.0.0.1:58900` (veya makinenizin LAN adresi);
   - Lucky kutudan çıktığı gibi WebSocket aktarımını destekler — kaydedip uygulayın.

---

## 6. Seçenek 3: Tailscale / Özel LAN IPv6 Doğrudan Bağlantı

Tailscale kullanıyorsanız ve Tailscale IPv6 adresi (`fd7a:115c:a1e0::/48`) ya da özel LAN ULA IPv6 adresi (`fc00::/7`) üzerinden bağlanmak istiyorsanız:

1. `~/.multigravity/.env` dosyasında çift yığın dinlemeyi etkinleştirin (veya yalnızca Tailscale IPv6 adresine bağlayın):
   ```env
   MULTIGRAVITY_ENABLE_IPV6=1
   # İsteğe bağlı: yalnızca Tailscale IPv6 arayüzüne bağlan:
   # MULTIGRAVITY_HOST=fd7a:115c:a1e0::xxxx
   ```
2. `mgy` servisini yeniden başlatın;
3. Mobil uygulamada **Özel Sunucu Adresi** alanına `http://[fd7a:115c:a1e0::xxxx]:58900` girin (veya Tailscale IPv4 `http://100.x.x.x:58900` / MagicDNS `http://your-host.tailxxxx.ts.net:58900` kullanmaya devam edin).

---

## 7. Mobil Uygulama Kurulumu ve Otomatik Yönlendirme Önceliği

1. Henüz eşleştirmediyseniz telefonunuzu her zamanki gibi `mgy` (veya `mgy pair`) tarafından yazdırılan QR kodu tarayarak eşleştirin;
2. Mobil uygulamada **Ayarlar → Ağ → Özel Sunucu Adresi** bölümünü açın;
3. HTTPS doğrudan URL'nizi girip kaydedin, örneğin:
   ```text
   https://home.example.com:58943
   ```
4. Ek bir anahtara gerek yoktur. Uygulama rotaları otomatik olarak şu sırayla seçer:

```text
1. Wi-Fi LAN Doğrudan (aynı Wi-Fi ağında en düşük gecikme)
   ↓ Evden ayrılınca / 5G hücresel ağa geçince
2. Özel Sunucu Adresi (IPv6 HTTPS doğrudan rotanız)
   ↓ Yalnızca IPv4 destekli ofis Wi-Fi'ında veya engelli ağda
3. Resmi Sıfır Bilgi E2EE Relay (kesintisiz otomatik geri dönüş)
```

---

## 8. İleri Düzey Seçenekler: Saf Doğrudan / Zorunlu E2EE / Otomatik Servis

### 8.1 Resmi Bulut Relay'i Devre Dışı Bırakma (Saf Kendi Doğrudan Modunuz)

Bulut relay yedeği olmadan yalnızca LAN + kendi IPv6 doğrudan yolunuzu kullanmak istiyorsanız `~/.multigravity/.env` dosyasına şunu ekleyin:

```env
CF_TUNNEL_ENABLED=0
```

> İpucu: Bağlandığınız her ağın güvenilir şekilde IPv6 desteklediğinden emin değilseniz `CF_TUNNEL_ENABLED=1` olarak bırakın. Etkin bırakmak doğrudan IPv6 rotanızın önceliğini asla düşürmez ve yalnızca IPv4 destekli Wi-Fi ağlarında otomatik yedekleme sağlar.

### 8.2 Proxy veya CDN Arkasında Sıfır Bilgi E2EE Zorunlu Kılma

Trafik üçüncü taraf bir proxy veya CDN üzerinden geçiyorsa ve bu katmanın düz metin yükleri hiç görmemesini istiyorsanız şunu ekleyin:

```env
MGY_FORCE_E2EE=1
```

Tüm harici / proxy üzerinden gelen istekler sıfır bilgi E2EE gerektirir (iOS ve Android `HTTP 426` yanıtını otomatik algılar ve şeffaf biçimde şifreli kanala yükseltir; yerel CLI ve LAN doğrudan bağlantıları etkilenmez).

### 8.3 `mgy service` Otomatik Başlayan Servisle Kullanım

- Ayarları `~/.multigravity/.env` içine yazdıysanız arka plan servisini yeniden başlatmanız yeterlidir:
  ```bash
  mgy service restart
  ```
- Kurulum sırasında `-ipv6` bayrağını doğrudan servis tanımına da işleyebilirsiniz:
  ```bash
  mgy service install -ipv6
  ```

---

## 9. CLI Bayrakları ve Ortam Değişkenleri Başvurusu

| CLI Bayrağı | Ortam Değişkeni (İlki Öncelikli) | Varsayılan | Açıklama |
| :--- | :--- | :--- | :--- |
| `-ipv6` | `MULTIGRAVITY_ENABLE_IPV6` / `MGY_ENABLE_IPV6` | `false` (`0`) | IPv4/IPv6 çift yığın dinlemeyi etkinleştirir (varsayılan yalnızca IPv4 `tcp4`) |
| `-host <addr>` | `MULTIGRAVITY_HOST` | `""` | Bağlama adresi; IPv6 adresi (`::`, `::1`, `[fd7a:...]`) vermek IPv6 dinlemeyi otomatik açar |
| `-port <port>` | `MULTIGRAVITY_PORT` | `58900` | Ana HTTP / WebSocket portu (yerel CLI, LAN ve HTTP/TLS proxy'ler için) |
| `-tls-cert <path>` | `MGY_TLS_CERT` / `MULTIGRAVITY_TLS_CERT` | `""` | Yerel HTTPS tam sertifika zinciri yolu (PEM); `-tls-key` ile birlikte verilmelidir |
| `-tls-key <path>` | `MGY_TLS_KEY` / `MULTIGRAVITY_TLS_KEY` | `""` | Yerel HTTPS özel anahtar yolu (PEM); ACME yenilemesinde otomatik yeniden yüklenir |
| `-tls-port <port>` | `MGY_TLS_PORT` / `MULTIGRAVITY_TLS_PORT` | `58943` | Ayrı yerel HTTPS dinleme portu (`-port` değerinden farklı olmalıdır) |
| `-ddns <domain>` | `DDNS_HOST` | `""` | Başlangıç bilgisi ve eşleştirme uç noktaları için genel DDNS alan adı |
| — | `CF_TUNNEL_ENABLED` | `1` | Varsayılan bulut relay tünelini kapatmak için `0` yapın |
| — | `MGY_FORCE_E2EE` | `0` | Tüm harici / proxy isteklerinde sıfır bilgi E2EE zorunlu kılmak için `1` yapın |

---

## 10. Sıkça Sorulan Sorular ve Sorun Giderme

1. **Yerel kontroller başarılı oluyor ama 5G üzerinden bağlanırken zaman aşımına mı uğruyor?**
   - Vakaların %90'ında bir **ONT veya yönlendirici IPv6 güvenlik duvarı** gelen paketleri düşürüyordur. Şunları doğrulayın:
     - ISS modeminiz/ONT cihazınız köprü modu yerine yönlendirici modundaysa onun IPv6 güvenlik duvarını da kontrol edin;
     - Yönlendiricinizin hedef portta (örn. `58943`) gelen TCP trafiğine izin verdiğini doğrulayın;
     - DDNS `AAAA` kaydınızın bilgisayarınızın **şu an etkin** genel IPv6 adresine çözümlendiğini doğrulayın (süresi dolmuş geçici gizlilik adresi veya yönlendiricinin kendi IPv6 adresi olmamalıdır).
2. **Mobil uygulama "SSL handshake failed" veya güvenilmeyen sertifika hatası mı veriyor?**
   - `MGY_TLS_CERT` değerinin yalnızca yaprak sertifika olan `cert.pem` yerine **tam sertifika zincirini (`fullchain.pem`)** gösterdiğinden emin olun;
   - Alan adının sertifikanın SAN/CN alanıyla eşleştiğini, `https://` kullandığını ve HTTP portu `58900` yerine TLS portunu (`58943` veya proxy portu) hedeflediğini doğrulayın.
3. **Mobil uygulama genel adreslerde şifresiz HTTP'ye izin verilmediğini mi söylüyor?**
   - Tasarım gereği (iOS ATS ve Android `LanCleartextSecurityInterceptor`) genel adreslerde düz metin HTTP yasaktır. Seçenek 1 veya Seçenek 2 ile HTTPS yapılandırın ve `https://` kullanın.
4. **`-tls-port` neden `-port` ile aynı (örn. ikisi de `58900`) olamaz?**
   - Ayrı bir HTTPS portu tutmak yerel CLI araçlarının (`mgy pair`, `mgy list`, `mgy clear`, `mgy service status`) ve LAN Wi-Fi HTTP erişiminin sorunsuz çalışmasını sağlar; aynı zamanda yönlendiricinizin IPv6 güvenlik duvarında yalnızca HTTPS portunu dışarı açmanıza olanak tanır.
5. **`-ipv6` etkinleştirildikten sonra IPv4 LAN ve `127.0.0.1` çalışmaya devam eder mi?**
   - Evet. `-host ""` veya `-host ::` ile Go standart bir **IPv4/IPv6 çift yığın soketi** açar; dolayısıyla `127.0.0.1`, `192.168.x.x` ve IPv6 istemcileri aynı anda bağlanabilir.
6. **Yalnızca IPv4 destekleyen ofis Wi-Fi'ında bağlantım kopar mı?**
   - `CF_TUNNEL_ENABLED` etkin (`1`) bırakıldığı sürece, özel IPv6 uç noktasına ulaşılamadığında mobil uygulama otomatik olarak resmi E2EE relay'ine geçer ve IPv6 geri geldiğinde tekrar doğrudan IPv6'ya döner.
