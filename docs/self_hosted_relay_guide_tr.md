# Multigravity (`mgy`) Kendi Sunucunuzda Relay (BYO-Relay) Rehberi

> 🌐 [简体中文](self_hosted_relay_guide.md) | [繁體中文](self_hosted_relay_guide_zh_hant.md) | [English](self_hosted_relay_guide_en.md) | [日本語](self_hosted_relay_guide_ja.md) | **Türkçe**

Tüm uzak Multigravity trafiğinizin **yalnızca kendi sunucunuz (VPS / bulut sunucu)** üzerinden akmasını istiyorsanız bu rehberde açıklanan yerleşik **BYO-Relay (Kendi Relay'ini Getir)** modunu kullanın.

- **Kod değişikliği ve mobil uygulama yeniden derlemesi gerekmez**: Resmi App Store, TestFlight ve GitHub Release derlemeleriyle doğrudan çalışır;
- **Cloudflare Worker dağıtıcısı gerekmez**: `mgy-relay` ikili dosyası çevrimdışı token imzalama alt komutuyla gelir;
- **Resmi relay'lerden tamamen bağımsız**: Yapılandırıldıktan sonra masaüstü `mgy` gateway'iniz resmi dağıtıcıyla iletişimi keser ve `cloudflared` indirmez; telefonunuz çevrimdışı olsa bile resmi relay havuzuna bağlanmaz;
- **Zorunlu sıfır bilgi E2EE (`mgy-e2ee-v1`)**: VPS'iniz yalnızca AES-256-GCM şifreli metin iletir; relay üzerinden gelen herhangi bir düz metin istek masaüstü gateway'iniz tarafından `HTTP 426` ile reddedilir.

> **Sürüm gereksinimleri**: Masaüstü gateway `mgy >= v1.2.8` ve iOS / Android uygulaması `>= v1.2.8` (en son kararlı **`v1.3.9`** önerilir).

> Bağımsız kurulumda `mgy update` daha yeni kararlı sürümü, `mgy update --beta` test sürümünü seçer. Yeni Beta otomatik olarak eski sürüme dönmez. Sonraki kararlı sürümü bekleyin veya elle dönüşten önce yedek alıp uyumluluğu kontrol edin. Homebrew için `brew upgrade mgy` kullanın.

---

## İçindekiler

1. [Mimari ve Ön Koşullar](#1-mimari-ve-ön-koşullar)
2. [Bölüm 1: Relay Sunucunuzu (VPS) Kurun](#2-bölüm-1-relay-sunucunuzu-vps-kurun)
3. [Bölüm 2: Masaüstü Gateway'ini (`mgy`) Yapılandırın](#3-bölüm-2-masaüstü-gatewayini-mgy-yapılandırın)
4. [Bölüm 3: Telefonunuzu ve Web İstemcisini Yapılandırın](#4-bölüm-3-telefonunuzu-ve-web-i%CC%87stemcisini-yapılandırın)
5. [Bölüm 4: Çoklu Bilgisayar, APNs Bildirimleri ve Gizlilik Sıkılaştırması](#5-bölüm-4-çoklu-bilgisayar-apns-bildirimleri-ve-gizlilik-sıkılaştırması)
6. [Bayraklar ve Ortam Değişkeni Başvurusu](#6-bayraklar-ve-ortam-değişkeni-başvurusu)
7. [Sorun Giderme (SSS)](#7-sorun-giderme-sss)

---

## 1. Mimari ve Ön Koşullar

### 1.1 Nasıl Çalışır?

```text
Telefonunuz (iOS / Android / Web)
   │  HTTPS / WSS (uygulama katmanı AES-256-GCM E2EE şifreli metin)
   ▼  Tünel alan adı: https://dev.example.com
Relay Sunucunuz (mgy-relay)
   ▲  Kontrol tüneli: wss://ctl.example.com/_mgy_tunnel (HMAC token doğrulama + yamux çoklama)
   │
Bilgisayarınız (mgy gateway) ──▶ Yerel Antigravity IDE / CLI
```

### 1.2 Gereksinimler

1. **Genel IP'ye sahip bir Linux VPS**: 1 vCPU / 512 MB RAM fazlasıyla yeterlidir (`mgy-relay` boşta ~10 MB RAM kullanır).
2. **VPS IP'nize yönlendirilmiş iki DNS kaydına sahip bir alan adı** (aşağıda `example.com` örnek olarak kullanılmıştır — kendi alan adınızla değiştirin):

| Rol | Örnek Alan Adı | DNS Kaydı | Amaç |
| :--- | :--- | :--- | :--- |
| **Kontrol adresi** | `ctl.example.com` | `A` → VPS IP'niz | Masaüstü `mgy` tünel girişi (`/_mgy_tunnel`) ve `/healthz` |
| **Tünel adresi** | `dev.example.com` | `A` → VPS IP'niz | Telefonunuzun ve eşleştirme QR kodunun kullandığı genel adres (veya birden fazla bilgisayar için joker `*.mgy.example.com`) |

> ⚠️ **İki farklı alan adı zorunludur**: `mgy-relay`, `MGY_RELAY_CONTROL_HOSTS` içindeki her alan adını otomatik olarak ayrılmış listesine ekler; bu nedenle **kontrol adresi ile tünel adresi aynı alan adı olamaz**.

3. **Güvenlik duvarı kuralları**: Gelen TCP **`443`** portuna (HTTPS/WSS trafiği) izin verin. Otomatik TLS sertifikaları için Caddy kullanıyorsanız TCP **`80`** portuna da izin verin.

---

## 2. Bölüm 1: Relay Sunucunuzu (VPS) Kurun

### 2.0 Önceden Derlenmiş Docker İmajı ile Hızlı Başlangıç (Önerilen)

Her sürümde çoklu mimari (`linux/amd64`, `linux/arm64`) resmi Docker imajları GitHub Container Registry üzerinde yayımlanır:

- **İmaj**: `ghcr.io/ghsaimo/mgy-relay` (kararlı sürümler için `:latest`, `:vX.Y.Z`, `:X.Y`; ön sürümler için `:beta`)
- **Konteyner varsayılanları**: minimal root-olmayan `scratch` imajı (`65532:65532`), yerleşik `HEALTHCHECK` (`mgy-relay healthcheck`), Caddy / Nginx / Traefik arkasında doğrudan kullanıma hazır `:8443` düz HTTP dinleyicisi.

1. 256 bitlik rastgele bir imzalama sırrı üretin:
   ```bash
   openssl rand -hex 32
   ```

2. Bir `docker-compose.yml` dosyası oluşturun:
   ```yaml
   services:
     mgy-relay:
       image: ghcr.io/ghsaimo/mgy-relay:latest
       container_name: mgy-relay
       restart: unless-stopped
       ports:
         # TLS sonlandırmayı sunucudaki Caddy / Nginx / Traefik ile yapıyorsanız yalnızca loopback'e bağlayın
         - "127.0.0.1:8443:8443"
       environment:
         # Yukarıda üretilen 64 karakterli hex sırrı buraya yazın
         MGY_RELAY_SIGNING_SECRET: "replace_with_your_64_hex_secret"
         # Kontrol alan adı (tünel alan adınızdan farklı olmalıdır)
         MGY_RELAY_CONTROL_HOSTS: "ctl.example.com"
         # İzin verilen tünel alan adı soneki (varsayılan .jiuge.space değerini MUTLAKA değiştirin; ayrılmamış tüm alan adlarına izin vermek için boş bırakın)
         MGY_RELAY_ALLOWED_SUFFIXES: ".example.com"
         # İsteğe bağlı: ters proxy olmadan doğrudan TLS sonlandırmak için sertifikaları bağlayıp bunları ayarlayın (ve ports olarak "443:8443" kullanın):
         # MGY_RELAY_TLS_CERT: "/certs/fullchain.pem"
         # MGY_RELAY_TLS_KEY: "/certs/privkey.pem"
   ```

3. Relay'i başlatın ve çevrimdışı gateway token'ı üretin (Cloudflare Worker gerekmez):
   ```bash
   docker compose up -d

   docker compose run --rm mgy-relay token \
     --domain dev.example.com \
     --endpoint wss://ctl.example.com/_mgy_tunnel
   ```

4. [Bölüm 2.3](#23-https-yapılandırması-birini-seçin)'teki gibi Caddy / Nginx ters proxy'sini `127.0.0.1:8443` adresine yönlendirin, `curl -s https://ctl.example.com/healthz` ile doğrulayın ve [Bölüm 2](#3-bölüm-2-masaüstü-gatewayini-mgy-yapılandırın)'ye geçin.
   - **Sonradan güncelleme**: `docker compose pull && docker compose up -d`

> Docker kullanmadan `systemd` ile tek ikili dosya çalıştırmayı tercih ediyorsanız aşağıdaki **2.1 – 2.6** bölümlerini izleyin.

---

### 2.1 `mgy-relay` Statik İkili Dosyasını Derleyin (Docker Olmadan)

Docker kullanmadan doğrudan sunucu kurulumunu tercih ediyorsanız `mgy-relay`'i kaynak koddan bağımsız statik bir Go ikilisi olarak derleyin (~7 MB, sıfır çalışma zamanı bağımlılığı). Yerel bilgisayarınızda çapraz derleyip VPS'inize yükleyebilir veya doğrudan VPS üzerinde derleyebilirsiniz:

```bash
git clone https://github.com/GHSaiMo/antigravity-mobile.git
cd antigravity-mobile

# Linux x86_64 sunucu:
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o mgy-relay ./cmd/relay

# ARM64 sunucular (Oracle ARM / Raspberry Pi / AWS Graviton) için:
# CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags="-s -w" -o mgy-relay ./cmd/relay
```

İkili dosyayı VPS'inizde `/opt/mgy-relay/mgy-relay` konumuna kurun:

```bash
sudo mkdir -p /opt/mgy-relay /etc/mgy-relay
sudo mv mgy-relay /opt/mgy-relay/mgy-relay
sudo chmod +x /opt/mgy-relay/mgy-relay
```

---

### 2.2 İmzalama Sırrı ve Yapılandırma Dosyası Oluşturun

VPS'inizde 256 bitlik rastgele bir sır üretin (çevrimdışı token'ları doğrulamak için kullanılır; gizli tutun):

```bash
openssl rand -hex 32
```

`/etc/mgy-relay/relay.env` dosyasını oluşturun (yalnızca root okuyabilmelidir):

```bash
sudo tee /etc/mgy-relay/relay.env > /dev/null <<'EOF'
# Yukarıda üretilen 64 karakterli hex sırrı buraya yazın
MGY_RELAY_SIGNING_SECRET=replace_with_your_64_hex_secret

# Kontrol alan adı (tünel alan adınızdan farklı olmalıdır)
MGY_RELAY_CONTROL_HOSTS=ctl.example.com

# İzin verilen tünel alan adı soneki (varsayılan .jiuge.space değerini MUTLAKA değiştirin; ayrılmamış tüm alan adlarına izin vermek için boş bırakın)
MGY_RELAY_ALLOWED_SUFFIXES=.example.com

# Dinleyici ayarları (2.3 bölümündeki Seçenek A veya Seçenek B'ye göre uyarlayın)
MGY_RELAY_LISTEN=127.0.0.1:8443
MGY_RELAY_TLS_CERT=
MGY_RELAY_TLS_KEY=
EOF

sudo chmod 600 /etc/mgy-relay/relay.env
```

> ⚠️ **Yaygın hata**: Varsayılan olarak `mgy-relay` izin verilen sonekleri `.jiuge.space`, kontrol adreslerini ise `relay.jiuge.space` ile sınırlar. Kendi alan adınız için **her iki değişkeni de mutlaka geçersiz kılmalısınız**, aksi halde gateway `403 domain_not_allowed` hatası alır.

---

### 2.3 HTTPS Yapılandırması (Birini Seçin)

#### Seçenek A (Önerilen, En Kolay): Caddy veya Nginx HTTP/TLS Proxy Arkasında

`/etc/mgy-relay/relay.env` içinde düz HTTP loopback dinleyicisini koruyun:

```env
MGY_RELAY_LISTEN=127.0.0.1:8443
MGY_RELAY_TLS_CERT=
MGY_RELAY_TLS_KEY=
```

- **Caddy ile (önerilen — otomatik HTTPS sertifika alma ve yenileme)**:

  `/etc/caddy/Caddyfile` dosyasına ekleyin:
  ```caddyfile
  ctl.example.com, dev.example.com {
      reverse_proxy 127.0.0.1:8443
  }
  ```
  Yeniden yükleyin: `sudo systemctl reload caddy`

- **Nginx ile**:

  > Nginx'in orijinal `Host` başlığını koruduğundan (`mgy-relay` tünelleri `Host` başlığına göre yönlendirir), WebSocket `Upgrade`/`Connection` başlıklarını ilettiğinden, yanıt tamponlamasını kapattığından ve uzun bir okuma zaman aşımı kullandığından emin olun.

  ```nginx
  map $http_upgrade $connection_upgrade {
      default upgrade;
      ''      close;
  }

  server {
      listen 443 ssl http2;
      server_name ctl.example.com dev.example.com;

      ssl_certificate     /path/to/fullchain.pem;
      ssl_certificate_key /path/to/privkey.pem;
      ssl_protocols       TLSv1.2 TLSv1.3;

      client_max_body_size 64m;

      location / {
          proxy_pass http://127.0.0.1:8443;
          proxy_http_version 1.1;

          proxy_set_header Host $host;
          proxy_set_header X-Real-IP $remote_addr;
          proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
          proxy_set_header X-Forwarded-Proto $scheme;

          # WSS tüneli ve akışlı yanıtlar için gerekli
          proxy_set_header Upgrade $http_upgrade;
          proxy_set_header Connection $connection_upgrade;
          proxy_buffering off;
          proxy_read_timeout 3600s;
          proxy_send_timeout 3600s;
      }
  }
  ```
  Test edip yeniden yükleyin: `sudo nginx -t && sudo systemctl reload nginx`

---

#### Seçenek B (Minimal, Ek Proxy Olmadan): Doğrudan 443 Portunda Dinleyin

VPS'inizde 443 portu boşsa ve hem `ctl.example.com` hem de `dev.example.com` (veya `acme.sh` / `certbot` ile alınmış `*.example.com` joker sertifikası) kapsayan bir TLS sertifikanız zaten varsa `/etc/mgy-relay/relay.env` dosyasını güncelleyin:

```env
MGY_RELAY_LISTEN=:443
MGY_RELAY_TLS_CERT=/etc/mgy-relay/fullchain.pem
MGY_RELAY_TLS_KEY=/etc/mgy-relay/privkey.pem
```

> İpucu: `acme.sh` ile sertifika yenilerken güncel sertifikaları otomatik uygulamak için `--reloadcmd "systemctl restart mgy-relay"` parametresini ayarlayın.

---

### 2.4 Bir `systemd` Servisi Oluşturun ve Başlatın

`/etc/systemd/system/mgy-relay.service` dosyasını oluşturun:

```bash
sudo tee /etc/systemd/system/mgy-relay.service > /dev/null <<'EOF'
[Unit]
Description=Multigravity Zero-Knowledge E2EE Tunnel Relay
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/mgy-relay/relay.env
ExecStart=/opt/mgy-relay/mgy-relay
Restart=always
RestartSec=2
LimitNOFILE=65536
Environment=GOMEMLIMIT=450MiB

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl daemon-reload
sudo systemctl enable --now mgy-relay
sudo systemctl status mgy-relay --no-pager
```

### 2.5 Relay Sunucusunu Doğrulayın

Herhangi bir makineden kontrol alan adınızdaki `/healthz` uç noktasını sorgulayın:

```bash
curl -s https://ctl.example.com/healthz
```

Beklenen çıktı:

```json
{"active_conns":0,"active_streams":0,"active_tunnels":0,"service":"mgy-relay","status":"ok","total_streams":0,"uptime_sec":12,"version":"1.2.0"}
```

---

### 2.6 Çevrimdışı Gateway Token'ı Üretin (Worker Gerekmez)

Aynı `MGY_RELAY_SIGNING_SECRET` ile VPS'inizde yerleşik `token` alt komutunu çalıştırın:

```bash
sudo bash -c '
  set -a
  source /etc/mgy-relay/relay.env
  set +a
  /opt/mgy-relay/mgy-relay token \
    --domain dev.example.com \
    --endpoint wss://ctl.example.com/_mgy_tunnel
'
```

Komut, imzalanmış `mgyr1.*` token'ını ve yapıştırmaya hazır 3 satırlık bir `.env` bloğunu yazdırır:

```env
# Gateway ~/.multigravity/.env dosyanıza ekleyin (BYO-Relay kendi barındırma modu):
MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
MGY_CUSTOM_RELAY_TOKEN=mgyr1.eyJ2IjoxLCJzaWQiOi....xxxxxxxx
MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
```

Bir sonraki adım için bu üç satırı kopyalayın.

---

## 3. Bölüm 2: Masaüstü Gateway'ini (`mgy`) Yapılandırın

### 3.1 Gateway Sürümünü Doğrulayın (`>= v1.2.8`)

Antigravity barındıran bilgisayarda çalıştırın:

```bash
mgy version
```

`v1.2.8` sürümünden eskiyse önce güncelleyin:

```bash
mgy update
```

### 3.2 BYO-Relay Ayarlarını `.env` Dosyasına Ekleyin

Gateway yapılandırma dosyasını açın (veya oluşturun):
- **macOS / Linux**: `~/.multigravity/.env`
- **Windows**: `%USERPROFILE%\.multigravity\.env`

Bölüm 2.6'da üretilen üç satırı yapıştırın:

```env
# Kendi barındırdığınız sıfır bilgi E2EE relay (BYO-Relay)
MGY_CUSTOM_RELAY_ENDPOINT=wss://ctl.example.com/_mgy_tunnel
MGY_CUSTOM_RELAY_TOKEN=mgyr1.eyJ2IjoxLCJzaWQiOi....xxxxxxxx
MGY_CUSTOM_RELAY_PUBLIC_URL=https://dev.example.com
```

> Notlar:
> - Hem `MGY_CUSTOM_RELAY_ENDPOINT` hem de `MGY_CUSTOM_RELAY_TOKEN` ayarlandığında `mgy` **otomatik olarak BYO-Relay moduna geçer**, resmi `dispatcher.multigravity.app` adresini atlar ve `cloudflared` kullanmaz (`CF_TUNNEL_ENABLED=0` ayarlamanız gerekmez).
> - `MGY_CUSTOM_RELAY_PUBLIC_URL` isteğe bağlıdır — belirtilmezse `mgy` token yükünden otomatik olarak `https://<domain>` türetir.

### 3.3 Gateway'i Yeniden Başlatın ve Günlükleri Kontrol Edin

- **Ön plan terminali**: Mevcut terminalde `Ctrl + C` tuşlarına basın, ardından çalıştırın:
  ```bash
  mgy
  ```
- **Arka plan servisi (`mgy service`)**:
  ```bash
  mgy service restart
  mgy service logs -f
  ```

Kendi barındırdığınız tünelin etkin olduğunu doğrulayan şu başlangıç ve günlük satırlarını kontrol edin:

```text
  ➜  Cloud Tunnel: Self-hosted E2EE relay active (https://dev.example.com | BYO-Relay)
```
```text
INFO ✅ [BYO-Relay] Kendi barındırdığınız E2EE relay tüneli bağlandı endpoint=wss://ctl.example.com/_mgy_tunnel url=https://dev.example.com
```

### 3.4 Uçtan Uca Doğrulama (Önerilen)

Herhangi bir makineden şu iki kontrolü çalıştırın:

```bash
# 1. active_tunnels değerinin 1 ve active_conns >= 1 olduğunu doğrulayın
curl -s https://ctl.example.com/healthz

# 2. Tünel alan adınıza düz metin istek gönderin; HTTP 426 e2ee_required dönmelidir
curl -i https://dev.example.com/api/v1/version
```

`{"error":"e2ee_required", ...}` gövdesiyle **`HTTP/2 426`** almak, tüm hattın (`İnternet → VPS'iniz → masaüstü gateway'iniz`) canlı olduğunu ve düz metin düşürme korumasının etkin olduğunu kanıtlar.

---

## 4. Bölüm 3: Telefonunuzu ve Web İstemcisini Yapılandırın

Telefonunuzda özel bir derleme veya kod değişikliği gerekmez. Resmi **iOS (App Store / TestFlight)** veya **Android (GitHub Release APK)** uygulamasını (`>= v1.2.8`) kullanın.

### 4.1 Senaryo A: İlk Kez Eşleştirme

1. Bilgisayarınızda `mgy pair` çalıştırın (veya `mgy` başlatıldığında yazdırılan QR kodu kullanın). QR kod halihazırda `https://dev.example.com`, LAN IP'niz ve gateway'inizin E2EE açık anahtarını içerir.
2. Telefonunuzda Multigravity'yi açın ve QR kodu tarayın.
3. Eşleştirme 1–2 saniyede tamamlanır — manuel relay URL girişi gerekmez.

### 4.2 Senaryo B: Zaten Eşleştirilmiş Bir Telefonu Taşıma

Telefonu kendi barındırdığınız alan adına şu iki yöntemden biriyle yeniden bağlayın:

- **Yöntem 1 (Önerilen, diğer eşleştirilmiş makineleri korur)**:
  1. Bilgisayarınızda `mgy pair` çalıştırın;
  2. Mobil uygulamada ana ekranın üstündeki makine adına dokunup **Makine Değiştir** menüsünü açın → **`+ Makine Ekle`** seçeneğine dokunun;
  3. Yeni QR kodu tarayın. Aynı gateway kimliğiyle eşleştiği için mevcut makine kaydınız kendi barındırdığınız relay URL'si ve E2EE kaydıyla yerinde güncellenir.
- **Yöntem 2 (Temiz sıfırlama)**:
  1. **Ayarlar → Cihaz Eşleştirme → Eşleştirmeyi Kaldır** yolunu izleyin;
  2. Bilgisayarınızda `mgy pair` çalıştırın;
  3. Sıfırdan eşleştirmek için QR kodu tarayın.

### 4.3 Mobil Trafiğin Sunucunuzu Kullandığını Doğrulayın

1. **Telefonunuzda Wi-Fi'ı kapatın ve 5G / 4G hücresel veriye geçin** (LAN doğrudan erişimini atlamak için);
2. Uygulamada bir sohbet açın veya mesaj gönderin;
3. VPS relay sayacınızı kontrol edin:
   ```bash
   curl -s https://ctl.example.com/healthz
   ```
   Mobil etkinliğinizle birlikte `total_streams` sayacının arttığını doğrulayın.

### 4.4 Otomatik Mobil Rota Önceliği

```text
① Yerel Wi-Fi LAN (aynı ağda milisaniye altı doğrudan bağlantı; sıfır VPS bant genişliği)
   ↓ Evden ayrılınca / 5G'ye geçince
② Kendi Barındırdığınız E2EE Relay (https://dev.example.com, uçtan uca AES-256-GCM şifreli)
```

> Mobil istemciler özel alan adlarını otomatik yalıtır: kendi alan adınızı kullanırken uygulama, VPS'inize geçici olarak ulaşılamasa bile **resmi `dispatcher.multigravity.app` havuz manifestini asla sorgulamaz**.

### 4.5 Web / PWA Erişimi

Relay üzerinde Web erişimini devre dışı bırakmadıysanız herhangi bir tarayıcıda `https://dev.example.com` adresini açın ve `mgy pair` komutunun ürettiği 6 karakterli eşleştirme kodunu girin (tüm tarayıcı trafiği de Web Crypto API üzerinden uçtan uca şifrelenir).

---

## 5. Bölüm 4: Çoklu Bilgisayar, APNs Bildirimleri ve Gizlilik Sıkılaştırması

### 5.1 Tek Bir VPS'i Birden Fazla Bilgisayar Arasında Paylaşma

Tek bir `mgy-relay` örneği Worker gerekmeden birden fazla bilgisayara hizmet verebilir:
1. `*.mgy.example.com` joker DNS kaydını VPS IP'nize yönlendirin ve bir joker TLS sertifikası yapılandırın;
2. `/etc/mgy-relay/relay.env` içinde `MGY_RELAY_ALLOWED_SUFFIXES=.mgy.example.com` ayarlayın;
3. Farklı `--domain` değerleriyle her bilgisayar için ayrı bir token üretin:
   ```bash
   # İş Mac'i
   /opt/mgy-relay/mgy-relay token --domain mac.mgy.example.com --endpoint wss://ctl.example.com/_mgy_tunnel
   # Ev Windows PC'si
   /opt/mgy-relay/mgy-relay token --domain win.mgy.example.com --endpoint wss://ctl.example.com/_mgy_tunnel
   ```
4. Her bilgisayarın 3 satırını kendi `~/.multigravity/.env` dosyasına ekleyin, `mgy`'yi yeniden başlatın ve telefonunuzda **`+ Makine Ekle`** ile her QR kodu tarayın.

### 5.2 APNs / FCM · Gizlilik

BYO-Relay oturumların aktarım yolunu belirler. Sistem bildirimleri, model sağlayıcıları, isteğe bağlı entegrasyonlar ve güncelleme kontrollerinin bağlantıları ayrıdır.

Bildirimler açıksa aktarıcı içeriği kısa süre işler ve Apple veya Google iletir. Sıkı maskeleme varsayılan olarak kapalıdır. `MGY_PUSH_REDACT=1` ayarlayın veya bildirimleri kapatın. Harici yapay zekâ ve webhook hizmetleri yapılandırdığınız verileri alır. [Gizlilik](../PRIVACY.md) · [APNs](../scripts/cloudflare-apns-worker/README.md)

| Politika | Ayar | Davranış |
| :--- | :--- | :--- |
| **Bildirimleri koru (varsayılan)** | *(yok)* | Durumsuz bildirim relay'i üzerinden kilit ekranı onayları ve Live Activity güncellemeleri (veritabanı yok, günlük yok) |
| **Bildirimleri koru + içeriği gizle (önerilen)** | `MGY_PUSH_REDACT=1` | Başlıkları, komutları, yolları ve makine adlarını temizler; yalnızca uyarı kategorisi ve sayısal ilerleme (örn. `3/5`) gönderir |
| APNs | `APNS_ENABLED=0` | APNs yolunu kapatır. Diğer hizmetler ağ istekleri gönderebilir. |

### 5.3 İsteğe Bağlı Güvenlik Sıkılaştırması (Masaüstü `.env`)

```env
# Yalnızca Yerel Uygulama modu: relay üzerinden Web/PWA kabuğunu kapatır ve /healthz üzerindeki statik e2ee_pub/host bilgisini gizler
MGY_RELAY_DISABLE_WEB=1

# Sıkı tekrar oynatma (replay) koruması: zaman damgası/req_id olmayan eski E2EE isteklerini reddeder (tüm uygulamalar >= v1.2.8 olduktan sonra açın)
MGY_E2EE_STRICT_REPLAY=1
```

### 5.4 İleri Düzey: Çoklu VPS Kendi Barındırdığınız Yük Devretme Havuzu

**Farklı bölgelerde birden fazla VPS düğümü** çalıştırıyor ve otomatik gecikme ölçümü ile yük devretme istiyorsanız [scripts/cloudflare-worker/worker.js](../scripts/cloudflare-worker/worker.js) dosyasını kendi ücretsiz Cloudflare hesabınıza (`RELAY_POLICY=prefer` ve `RELAY_POOL` ile) dağıtın, masaüstü `.env` dosyanızdan `MGY_CUSTOM_RELAY_*` satırlarını kaldırın ve şunu ayarlayın:

```env
CF_WORKER_URL=https://your-own-dispatcher.example.com
```

---

## 6. Bayraklar ve Ortam Değişkeni Başvurusu

### 6.1 Relay Sunucusu `mgy-relay` (VPS)

| Ortam Değişkeni | CLI Bayrağı | Varsayılan | Açıklama |
| :--- | :--- | :--- | :--- |
| `MGY_RELAY_SIGNING_SECRET` | — | *(zorunlu)* | `mgy-relay token` ile paylaşılan HMAC-SHA256 sırrı |
| `MGY_RELAY_LISTEN` | `-listen` | `:443` | Dinleme adresi; Caddy/Nginx arkasında `127.0.0.1:8443` kullanın |
| `MGY_RELAY_TLS_CERT` | `-tls-cert` | `/etc/mgy-relay/origin.crt` | Tam TLS sertifika zinciri yolu; **proxy arkasında düz HTTP için boş bırakın** |
| `MGY_RELAY_TLS_KEY` | `-tls-key` | `/etc/mgy-relay/origin.key` | TLS özel anahtar yolu |
| `MGY_RELAY_CONTROL_HOSTS` | `-control-hosts` | `relay.jiuge.space` | Virgülle ayrılmış kontrol alan adları (`/_mgy_tunnel` ve `/healthz`); **mutlaka değiştirin** |
| `MGY_RELAY_ALLOWED_SUFFIXES` | `-allowed-suffixes` | `.jiuge.space` | Virgülle ayrılmış izin verilen tünel alan adı sonekleri; **mutlaka değiştirin** (boş bırakılırsa ayrılmamış tüm alan adlarına izin verir) |
| `MGY_RELAY_RESERVED_HOSTS` | `-reserved-hosts` | `""` | Tünel alan adı olarak yasaklanacak ek virgülle ayrılmış alan adları |
| `MGY_RELAY_MAX_TUNNELS` | `-max-tunnels` | `10000` | Maksimum eşzamanlı gateway tüneli |
| `MGY_RELAY_MAX_STREAMS_PER_TUNNEL` | `-max-streams` | `64` | Tünel başına maksimum eşzamanlı HTTP/WS akışı |

### 6.2 Masaüstü Gateway `mgy` (`~/.multigravity/.env`)

| Ortam Değişkeni | Zorunlu | Örnek | Açıklama |
| :--- | :---: | :--- | :--- |
| `MGY_CUSTOM_RELAY_ENDPOINT` | Evet | `wss://ctl.example.com/_mgy_tunnel` | Kontrol WebSocket uç noktası (`https://ctl.example.com` otomatik olarak `wss://.../_mgy_tunnel` biçimine dönüştürülür) |
| `MGY_CUSTOM_RELAY_TOKEN` | Evet | `mgyr1.xxxx.yyyy` | `mgy-relay token` ile çevrimdışı imzalanmış token |
| `MGY_CUSTOM_RELAY_PUBLIC_URL` | Hayır | `https://dev.example.com` | Mobil/web istemciler için genel URL (belirtilmezse token `dom` alanından otomatik türetilir) |
| `MGY_PUSH_REDACT` | Hayır | `1` | Bildirim yüklerindeki hassas metinleri gizler |
| `APNS_ENABLED` | Hayır | `0` | Resmi APNs bildirim relay'ini tamamen kapatır |
| `MGY_RELAY_DISABLE_WEB` | Hayır | `1` | Relay üzerinden Web/PWA kabuğunu kapatır (yalnızca yerel uygulamalar) |

---

## 7. Sorun Giderme (SSS)

1. **Masaüstü günlükleri `403 domain_not_allowed` hatası mı gösteriyor?**
   - `/etc/mgy-relay/relay.env` dosyasını kontrol edin: `MGY_RELAY_ALLOWED_SUFFIXES` değerinin artık `.jiuge.space` olmadığından ve tünel alan adınızla eşleştiğinden (örn. `dev.example.com` için `.example.com`) emin olun.
   - Kontrol alan adını (`ctl.example.com`) tünel `--domain` değeri olarak **yeniden kullanmadığınızı** doğrulayın.

2. **Masaüstü günlükleri `401 invalid_token` hatası mı gösteriyor?**
   - `mgy-relay token` çalıştırılırken kullanılan `MGY_RELAY_SIGNING_SECRET`, çalışan `mgy-relay` servisiyle eşleşmiyordur veya `.env` dosyasına fazladan boşluk/satır sonu yapıştırılmıştır. Birebir aynı sırla token'ı yeniden üretip servisi yeniden başlatın.

3. **`https://dev.example.com` adresine erişince `503 {"error":"gateway_offline"}` mı dönüyor?**
   - DNS, TLS ve HTTP/TLS proxy'niz çalışıyor ancak masaüstü `mgy` henüz bağlı değil (veya bilgisayar uykuda/çevrimdışı).
   - Masaüstü günlüklerini (`mgy service logs -f`) ve VPS günlüklerini (`sudo journalctl -u mgy-relay -n 50 --no-pager`) inceleyin; `https://ctl.example.com/healthz` üzerinde `active_tunnels` değerinin `1` olduğunu doğrulayın.

4. **Nginx arkasında tünel her 60 saniyede bir kopuyor veya akışlı yanıtlar takılıyor mu?**
   - `location /` bloğunun `proxy_http_version 1.1;`, `Upgrade`/`Connection` başlıkları, `proxy_read_timeout 3600s;` ve `proxy_buffering off;` satırlarını içerdiğinden emin olun.
   - Ayrıca `proxy_set_header Host $host;` satırının bulunduğunu doğrulayın; aksi halde `mgy-relay` alan adınız yerine `127.0.0.1` görür ve `unknown_host` döndürür.

5. **`curl https://dev.example.com/api/v1/version` komutu `HTTP 426 e2ee_required` döndürüyor — bu bir hata mı?**
   - **Hayır — bu beklenen davranıştır!** Relay tünelinizin masaüstü gateway'inize ulaştığını ve zorunlu E2EE korumasının düz metin istekleri engellediğini kanıtlar. QR kod ile eşleştirdikten sonra mobil uygulama şifreli kanal üzerinden otomatik iletişim kurar.

6. **Daha sonra ücretsiz resmi relay havuzuna nasıl geri dönebilirim?**
   - `~/.multigravity/.env` dosyasındaki üç `MGY_CUSTOM_RELAY_*` satırını kaldırın veya yorum satırına alın, `mgy`'yi yeniden başlatın ve telefonunuzda bir kez `mgy pair` QR kodunu tarayın.
