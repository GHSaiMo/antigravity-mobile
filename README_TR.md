# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><b>Türkçe</b> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Masanızdan uzaktayken Antigravity ile çalışmaya devam edin.**

Multigravity, Google Antigravity için bağımsız geliştirilen MIT lisanslı açık kaynaklı bir yardımcıdır. Değişiklikleri telefondan inceleyin, kilit ekranından veya Apple Watch üzerinden komutları onaylayın ve beş saatlik ve haftalık kotaları araç takımından izleyin.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Kararlı sürüm v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/tr.html) · [Medya Kiti](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Henüz sunucunuz yok mu? Mobil uygulamada çevrimdışı demo modunu deneyin.

<p align="center">
  <img src="images/tr/hero.jpg" alt="Multigravity — Google Antigravity için Yerel Mobil Yardımcı" width="760" />
</p>

## ⚡ Hızlı Başlangıç

**1.** Bilgisayarı veya sunucuyu çevrimiçi tutun. Antigravity masaüstü uygulamasında oturum açın ve uygulamayı açık bırakın. Grafik arayüzü olmayan sistemlerde CLI sunucusunu başlatın. Yalnızca `agy` arayüzünü açmak yetmez. [Antigravity CLI](docs/agy_cli_guide_tr.md)

**2.** Bir kurulum yöntemi seçin. `mgy` komutunu ön planda çalışır bırakın. Hizmet çalışıyorsa doğrudan eşleştirmeye geçin.

- **Masaüstü AI ile Kur (Önerilen)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
https://multigravity.app/install.md adresini oku, bu bilgisayara Multigravity (mgy) aracını arka plan servisi olarak kurup yapılandır, ardından telefonumu bağlayabilmem için eşleştirme QR kodunu veya bağlantısını göster.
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

- İsteğe bağlı · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- İsteğe bağlı · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Uygulamada QR kodunu tarayın veya ağ geçidinin gösterdiği adresi tarayıcıda açın. İlk ön plan çalıştırmasında eşleşmiş cihaz yoksa kod görünür. Süresi dolduysa, görünmüyorsa veya hizmet çalışıyorsa ana makinede `mgy service status` ve ardından `mgy pair` çalıştırın.

Doğru makinede bir sohbet açın. Liste boşsa çalışma alanını, hesabı ve bağlantıyı kontrol edin. Kod varsayılan olarak 5 dakika ve tek kullanım için geçerlidir. Bağlantıyı ve QR kodunu gizli tutun.

> Eşleştirme için telefonda Google parolanız gerekmez. Aktarıcıdan geçen oturumlar cihazınız ile ağ geçidiniz arasında uçtan uca şifrelenir. [Güvenlik](SECURITY.md) · [Gizlilik](PRIVACY.md)

## ✨ Temel Özellikler

Multigravity çalışma alanınıza LAN, Tailscale, IPv6 veya kendiniz barındırabileceğiniz aktarıcı üzerinden bağlanır. PTY terminali, Git Commit / Push, tam çift yönlü ses ve Dynamic Island sunar. Arayüz ve bildirimler 20 dili destekler.

https://github.com/user-attachments/assets/8fb24af5-3260-4ddb-83d0-80b25ef2a307

<details>
<summary>Ekran görüntüleri</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_01_home_apns.jpg" alt="Birleşik Genel Bakış ve Yerel APNs Bildirimleri" /><br/><b>Genel Bakış ve APNs Bildirimleri</b><br/><sub>Yerel APNs onay uyarıları, durum rozetleri, arka plan görevleri ve 5 saatlik kota çubuğu</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_02_island_widget.jpg" alt="Dynamic Island ve Ana Ekran Araç Takımları" /><br/><b>Dynamic Island ve Widget'lar</b><br/><sub>Kompakt Dynamic Island durumu + 4×4 Kota ve Aktif Sohbetler Ana Ekran Widget'ı</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_03_island_approval.jpg" alt="Dynamic Island Tek Dokunuşla Onay" /><br/><b>Dynamic Island Onayı</b><br/><sub>Uzun basarak genişletin ve masa dışındayken yüksek riskli komutları Onayla / Reddet ile yönetin</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_04_lockscreen_live.jpg" alt="Kilit Ekranı Live Activity ve APNs" /><br/><b>Kilit Ekranı Live Activity</b><br/><sub>Yerel APNs ile eşleşen canlı adım takibi ve etkileşimli Onayla/Reddet kontrolleri</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_05_quota_accounts.jpg" alt="Canlı Kotalar ve Çoklu Hesap Değiştirici" /><br/><b>Hesap ve Kotalar</b><br/><sub>5 saatlik / haftalık tüketim göstergeleri ve tek dokunuşla Ultra / Pro / Free hesap geçişi</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_06_token_history.jpg" alt="Token Geçmişi 20 Haftalık Isı Haritası" /><br/><b>Token Geçmişi ve Kullanım</b><br/><sub>20 haftalık ısı haritası, önbellek isabet oranı ve Gemini 4 Neon / Opus 5.5 dağılımı</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_07_model_picker.jpg" alt="Çift Sütunlu Gemini 4 Neon Model Seçici" /><br/><b>Çift Sütunlu Model Seçici</b><br/><sub>Gemini 4 Neon (Extra/High), Orchestrator ve Claude Opus 5.5 arasında kaydırarak seçim</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_08_cmd_approval.jpg" alt="Yüksek Riskli Üretim Komutu Onayı" /><br/><b>Güvenlik Onay Kapısı</b><br/><sub>Salt okunur ön kontrol özeti + Onayla/Reddet ile tam komut önizlemesi</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_09_swarm_hive.jpg" alt="Yerel Swarm Hive Piksel Grafiği" /><br/><b>Yerel Swarm Hive</b><br/><sub>Masaüstü kalitesinde `/teamwork` Hive topolojisi, piksel arılar ve canlı ortak pano</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_10_plan_mermaid.jpg" alt="Plan İnceleme, Mermaid ve Proceed" /><br/><b>Plan İnceleme ve Proceed</b><br/><sub>Çevrimdışı Mermaid akış şemaları + tek dokunuşla Proceed içeren uygulama planı</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_11_workflow_subagents.jpg" alt="Paralel Çoklu Ajan Alt Ajanları" /><br/><b>Çoklu Ajan İş Akışları</b><br/><sub>Paralel alt ajan durum kartları, canlı adım sayıları ve anında detaya inme</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/tr/screen_12_changes_diff.jpg" alt="Oturum Değişiklikleri ve Kod Diff İncelemesi" /><br/><b>Oturum Değişiklikleri ve Diff</b><br/><sub>Satır farkı istatistikleri ve satır içi kod diff'leriyle kompakt değişen dosyalar çekmecesi</sub></td>
  </tr>
</table>

> Ekran görüntüleri · Demo Mode · Multigravity v1.3.0 · Antigravity 2.36.0

### 📱 Yerel iPhone Duo Katlanabilir Ekran Desteği

**iPhone Duo** ve iOS 27.1+ için özel olarak tasarlandı: kompakt kapak ekranı yerel sağ dikey rayı ve ortalanmış sohbet gezinme başlığını benimser; tamamen açıldığında birleşik yatay üst çubukla orantılı 342pt çift bölmeli çalışma alanına geçer; **90° Kitap duruşunda** bölme çizgisi `ReservedRegion (.division)` aracılığıyla doğrudan fiziksel menteşe kat izine hizalanır; `ChatSessionStore` ise katlama, açma ve döndürme geçişlerinde aktif akışları, taslakları ve kaydırma konumunu kesintisiz korur.

<p align="center">
  <img src="images/tr/duo_showcase.jpg" alt="iPhone Duo için Multigravity — Kompakt Kapak Rayı ve Kitap Duruşunda Kat İzine Hizalı Bölünmüş Çalışma Alanı" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/tr/duo_01_inner_workflow.jpg" alt="iPhone Duo Açık Çift Bölmeli Paralel Alt Ajan İş Akışı" /><br/><b>Açık Bölünmüş Ekran · Alt Ajanlar</b><br/><sub>342pt kenar çubuğu + birleşik üst çubuk: paralel ajanlarla birlikte genel oturumları ve 5 saatlik kotayı izleyin</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/tr/duo_02_inner_mermaid.jpg" alt="iPhone Duo Açık Çevrimdışı Mermaid Planı ve Tek Dokunuşla Proceed" /><br/><b>Açık Bölünmüş Ekran · Mermaid Planı</b><br/><sub>Geniş tuvalde çevrimdışı koyu Mermaid mimari diyagramlarını ve metrikleri inceleyip Proceed ile devam edin</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/tr/duo_03_inner_step_plan.jpg" alt="iPhone Duo Açık Adım Planı Kartı ve Canlı Odak Zamanlayıcısı" /><br/><b>Açık Bölünmüş Ekran · Adım Planı</b><br/><sub>Masaüstüyle birebir canlı adım kontrol listeleri, geçen odak süresi ve arka plan görevleri yan yana</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Diğer özellikler</summary>

- **İki Durumlu Yeni Sohbet Launchpad ve Hesap Bazlı Model Senkronizasyonu**: Sabitlenmiş slash komutları, istem şablonları, iş akışı başlatıcıları ve cihazlar arası senkronize kısayollarla Kompakt Odak ile Genişletilmiş Keşif görünümleri arasında akıcı geçiş yapın; **hesap başına birincil ve ikincil model tercihlerini** cihazlar arasında senkronize eder.
- **Masaüstüyle Birebir Adım Planı Kartı, Çevrimdışı KaTeX ve İsteğe Bağlı Tam Ekran Düzenleyici**: Yerel **Adım Planı Kartları**, genişletilebilir `Working` ilerleme satırları, **tahribatsız isteğe bağlı tam ekran düzenleyici**, **sohbet sıralama modları**, **manuel kaydırmada otomatik takibi duraklatma**, **tam oturum Tur Özeti, kuyruk penceresi disk önbelleklemesi** ve >64 MiB akış yörüngesi çözümlemesi; 180+ dilde sözdizimi renklendirme, yüksek kontrastlı açık tema satır içi kodu (`#D97706`), kelime düzeyinde satır içi kod diff'leri, **çevrimdışı KaTeX matematik oluşturma (`mhchem` ve gömülü yazı tipleriyle)**, Mermaid otomatik onarım, **çift kademeli HD görsel önizlemeleri**, **etkileşimli HTML artifact önizleme kartları**, tema enjekte edilmiş **MCP Apps (`ui://`) / Generative UI** ve tembel yüklenen PDF önizlemeleri.
- **Etkileşimli Karar Kartları, Sohbet Bazlı İzinler ve Yüksek Riskli Diff Önizlemesi**: Tekli ve **çoklu seçimli `ask_question`**, özet başlıkları ve daraltılabilir diff önizlemeleriyle yüksek riskli komut onayları, **Agent Inbox onay sabitleme**, kapsamlı yazma onayları, **sohbet bazlı izin modu geçersiz kılmaları** (dokunarak döngü veya alttan açılan seçici ile `Review` / `Auto` / `Turbo`), eklenti izin iptali ve güvenilmeyen çalışma alanları için tek tıkla yetkilendirme.
- **Plan Onayları, `/btw` Gömülü Çekmecesi, Çoklu Slash ve Arşivleme**: Tek tıkla `Proceed` yürütme, **sohbet arşivleme**, Fork/Worktree dallanması, kod geri alma ve mesaj başına **birden fazla sıralı `/slash` komutu**; tek dokunuşla ana sohbete aktarma destekli yenilenmiş **`/btw` gömülü dal çekmecesi ve ağaç omurgası** ile dokunarak önizlenebilen `/skill` rozetleri.
- **Dinamik İş Akışı Yaşam Döngüsü (`run_workflow`)**: Dahili iş akışı şablonlarıyla hızlı başlangıç; Python orkestrasyon betiklerini güvenlik onay kartlarıyla yakalama; aşama boru hatlarının canlı görselleştirilmesi, her ajanın **gerçek çalışma zamanı modelini** gösteren gruplanmış eşzamanlı alt ajan ızgaraları, terminal günlükleri ve yapılandırılmış JSON artifact'ları. Çalışan alt ajan durum çubuklarına dokunarak doğrudan detaylara geçin.
- **Swarm Panosu ve Canlı Terminal**: Sayfalama, **tam Markdown iç içe listeler ve kayan alta inme düğmesi** içeren masaüstü kalitesinde Swarm iş birliği panosu (`/swarm`) ve **animasyonlu piksel arı rozetleriyle üste taşınan aktif Swarm oturumları**; yerel PTY terminal WebSocket akışı, dinamik MCP Sunucu anahtarları, Agent Memories CRUD ve tarayıcı alt ajan kontrolleri.
- **Masaüstüyle Hizalı Otomasyonlar ve Genel Görev Merkezi**: Tüm platformlarda **İstemle Oluştur (Create-with-Prompt)** veya cron düzenleyici ile otomasyonlar oluşturun (varsayılan olarak daraltılmış zamanlanmış görev istem balonları, dokunarak genişletme, çevrimdışı yerel tarama yedeği ve "Şimdi Çalıştır" tetikleyicileriyle); genel arka plan görevlerini canlı terminal günlük akışıyla izleyin.
- **Gerçek Zamanlı Sesli Aramalar, Dikte ve Sesli Okuma**: Tüm platformlarda desteklenen Antigravity tam çift yönlü gerçek zamanlı ses protokolü (iOS donanım düzeyinde Akustik Yankı Giderme / AEC içerir); akışlı sesli dikte, yanıtların sesli anlatımı, canlı altyazılar, konuşma kesme (interruption) ve çoklu hızda oynatma.
- **Gerçek Zamanlı Bağlam Dağılımı, Token Özeti ve Verim**: Sohbet üst çubuğu canlı bağlam kullanım halkalarını, **tıklanabilir İlk 3 tüketici adım atlamalı Bağlam Dağılımı incelemesini**, oturum token özetlerini, sıkıştırma tavan ipuçlarını ve `TTFT / TPS` hızlarını gösterir; sınıra yaklaşıldığında otomatik tek dokunuşlu `/compact` kurtarma kartları sunar.
- **Tam Boyutlu Kota ve Aktif Sohbetler Widget'ları + CarPlay Live Activity (iOS)**: iPhone, iPad, StandBy, iOS 26 CarPlay Widget'ları ve macOS Masaüstü genelinde `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) ve **`AgentStatusWidget` (Aktif Sohbetler `Small`–`Large`)** kapsayan eksiksiz WidgetKit paketi — canlı 5s/7g bakiyeleri, geri sayım sayaçları, tek dokunuşla yenileme ve çoklu oturum durumu gösterir; CarPlay Kontrol Paneli ve Apple Watch Smart Stack ayrıca yüksek kontrastlı iki satırlı canlı yürütme adımlarını ve onay uyarılarını gösterir.
- **Kod ve Çalışma Alanı Yönetimi**: Ana listede satır içi proje/sohbet filtreleme, yerel çalışma alanı oluşturma, **yerel dizin seçici, klasör oluşturma (mkdir), eşzamansız ilerleme ve otomatik kayıt destekli yenilenmiş GitHub repo klonlama**, sohbetler arası anlık tam metin araması (SQLite FTS5), Markdown dışa aktarımı, `Changes` diff görünümü, önbellekli hızlı `git status` + yerel `Commit & Push` ve dal (branch) yönetimi. Sohbet listesi ve sohbet balonları otomatik olarak **gerçek zamanlı GitHub PR durum rozetleri ve detay açılır pencereleri** gösterir; `/slash` komutları, İpuçları ve Hareketler Rehberi ile MCP/Skill sağlık panoları da dahildir.
- **Cihazlar Arası İmleç ve Fiziksel Çevre Birimleri**: Follow-Me imleç motoru, masaüstü ve mobil arasında aktif oturumları akıllıca koordine eder. `integrations/yoooclaw/` donanım entegrasyonu sayesinde giyilebilir bas-konuş düğmeleri sesi doğrudan aktif oturuma aktarabilir.

</details>

## 📊 Multigravity iOS ve Android Google Antigravity Kota Takip Widget’ları (5 Saatlik ve Haftalık Limit)

Multigravity, hem **iOS** (`WidgetKit`: Kilit Ekranı, Ana Ekran, StandBy, iPad, CarPlay ve Apple Watch komplikasyonları) hem de **Android** için yerel **5 saatlik ve haftalık kota takip widget’ları** sunar:

- **Canlı 5 saatlik ve haftalık havuz takibi:** Gemini ve Claude kalan yüzdelerini, sıfırlama geri sayımlarını ve tüketim hızı göstergelerini uygulamayı açmadan izleyin.
- **Akıllı düşük kota uyarıları:** Varsayılan `≤20%` uyarı / `≤5%` kritik bildirimleri ve erken sıfırlama uyarılarını Türkçe alın.
- **Yerel öncelikli güvenlik:** Varsayılan kullanımda `mgy` ağ geçidi doğrudan bilgisayarınızdaki Antigravity örneğine LAN, Tailscale, IPv6 veya `mgy-e2ee-v1` uçtan uca şifreli aktarım ile bağlanır; telefonda Google şifresi gerekmez. [Kota Widget Rehberi](https://multigravity.app/tr-quota-widget.html) · [Güvenlik ve E2EE](https://multigravity.app/tr-security.html)

## 🔔 Multigravity Kilit Ekranı ve Dynamic Island Onayları + Google Antigravity `/swarm` İzleme

Bilgisayar başından ayrıldığınızda uzak masaüstü (VNC/RDP) veya SSH/tmux açmadan **iPhone, iPad, Apple Watch ve Android** üzerinden `/swarm` çoklu ajan görevlerini izleyin ve terminal komutlarını onaylayın:

- **Kilit Ekranı, Dynamic Island ve Apple Watch tek dokunuşla onay:** Bir ajan kabuk komutu veya dosya değişikliği için izin istediğinde APNs/FCM bildirimi anında ulaşır; arka planda kopma olmadan farkı inceleyip onaylayın veya reddedin.
- **Yerel `/swarm` petek görünümü (iPad çift bölmeli):** Tüm paralel çalışan ajanların durumunu ve gerçek model etiketlerini görün, tek dokunuşla herhangi bir ajanın konuşmasına geçin.
- **Kesintisiz uzaktan akış:** Host Sleep Guard görev sürerken bilgisayarın uykuya geçmesini engeller; `mgy-e2ee-v1` şifreli aktarım Wi-Fi ve mobil veri geçişlerinde oturumu korur. [`/swarm` ve Kilit Ekranı Onay Rehberi](https://multigravity.app/tr-swarm-mobile.html) · [Resmî Uygulama vs Multigravity](https://multigravity.app/tr-mobile-guide.html)

## ❓ SSS

**Bilgisayarı kapatabilir miyim?**

Yerel çalışma alanı için ana makine çevrimiçi olmalıdır. Google Remote Agents bilgisayar kapalıyken bulutta çalışabilir. Google Remote Control, çevrimiçi makineye şifreli WebRTC ile doğrudan veya aktarıcı üzerinden bağlanır. [Remote Control](https://antigravity.google/docs/remote-control/)

**Telefonda Google oturumu açmam gerekiyor mu?**

Kendi ağ geçidinizle eşleştirin. İsteğe bağlı hesap değiştirme özelliği yerel OAuth kimlik bilgilerini okuyabilir, yenilemek için Google’a bağlanabilir ve Antigravity’yi yeniden başlatabilir. İstekleri seçilen model sağlayıcısı işleyebilir.

Bildirimler açıksa aktarıcı içeriği kısa süre işler ve Apple veya Google iletir. Sıkı maskeleme varsayılan olarak kapalıdır. `MGY_PUSH_REDACT=1` ayarlayın veya bildirimleri kapatın. Harici yapay zekâ ve webhook hizmetleri yapılandırdığınız verileri alır. [Güvenlik](SECURITY.md) · [Gizlilik](PRIVACY.md)

**Dışarıdayken 100 MiB dosyayı neden yükleyemiyorum?**

Doğrudan bağlantıda dosya başına varsayılan sınır 200 MiB ve ayarlanabilir. Aktarıcıda üst sınır 64 MiB veya daha düşük yapılandırılmış değerdir. İstemci, dosya türü ve üst hizmet ek sınırlar koyabilir.

**Hangi sürümü kullanmalıyım?**

Günlük kullanım için kararlı sürümü seçin. Test dosyalarını Beta sayfasında kontrol edin. iOS için TestFlight kullanın. Sürümler gruba göre değişebilir. [Kararlı sürüm](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Yalnızca Beta sayfasındaki Assets bölümünde `*-unsigned.ipa` varsa kendiniz imzalayabilirsiniz. Bu sürümlerde resmî APNs bildirimleri ve uzaktan Canlı Etkinlik güncellemeleri yoktur.
- **Android** · Google Play sürümü mağazadan güncellenir, sistem seçicisini ve standart FCM bildirimlerini kullanır. Direct uygulama içi güncelleme, yerleşik seçici ve dataSync ön plan hizmeti sunar. Beta APK, Direct kanalındadır. Paketler ayrıdır. Mevcut kurulumun güncellenmesi aynı kanalı, uyumlu imzayı ve geçerli sürüm kodunu gerektirir. Direct v1.2.6 ve önceki sürümlerin imzası farklıdır. Önce yedek alın, sonra bir kez kaldırıp yeniden kurun.
- **Beta** · Beş saatlik kota için ön ısıtma varsayılan olarak kapalıdır. Açılması kota tüketebilecek bir istek gönderir.

## Resmî Google Antigravity Mobile ve Remote Control vs Multigravity

Yerel mobil uygulamalar karşılaştırılıyor. Erişim ağınıza, mağaza bölgesine ve kuruluşunuzun kurallarına da bağlıdır. · 2026-12-26

| Özellik | Google Antigravity Mobile (Resmî) | Multigravity (Ücretsiz · MIT Yerel) |
| :--- | :--- | :--- |
| **Platformlar ve OS** | iOS / iPadOS 26+ · Android 14+ (telefon, katlanabilir, tablet; cihaz dili) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 dil) |
| **Uzaktan Kontrol ve Onaylar** | Onaylar, Android bildirimlerinden yanıt, farklar, localhost önizleme, dikte ve Swarm; PC kapalıyken bulut Remote Agents | APNs / FCM kilit ekranı ve Dynamic Island tek dokunuş onay, Apple Watch 2 dokunuş onay, farklar, localhost ve `/swarm` Hive |
| **Kotalar ve Yerel Araçlar** | [Google Genel Bakış](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | 5s / haftalık kota widget’ları (etkin hesap yerel, yedekler istek üzerine, otomatik geçiş varsayılan kapalı), zamanlı gönderim, PTY, Git Commit / Push ve Live Voice |
| **Bağlantı ve Bölgeler** | Google Cloud / şifreli WebRTC; AEA, Birleşik Krallık ve İsviçre kısıtlı; Gemini Enterprise yok | Yerel `mgy` ağ geçidi (LAN, Tailscale, IPv6 veya `mgy-e2ee-v1` / kendi röleniz); AEA, Birleşik Krallık, İsviçre ve Enterprise uyumlu ([Tam Karşılaştırma](https://multigravity.app/tr-mobile-guide.html)) |

Google’ın mobil uygulamaları AEA, Birleşik Krallık ve İsviçre’de kısıtlıdır. Gemini Enterprise desteklenmez. Uygun Gemini Team ve kullandıkça ödemeli Workspace hesapları yönetici onayı gerektirebilir. Web koşulları ayrıdır. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ CLI Komutları ve Yapılandırma

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Kararlı sürüm · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Kurulum ve sorun giderme](docs/installation_and_testing_guide_tr.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Bağımsız kurulumda `mgy update` daha yeni kararlı sürümü, `mgy update --beta` test sürümünü seçer. Yeni Beta otomatik olarak eski sürüme dönmez. Sonraki kararlı sürümü bekleyin veya elle dönüşten önce yedek alıp uyumluluğu kontrol edin. Homebrew için `brew upgrade mgy`, WinGet için `winget upgrade GHSaiMo.Multigravity` kullanın.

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
<summary>🏛️ Mimari Genel Bakış</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Varsayılan aktarıcı için cloudflared elle yapılandırılmaz. Kurulum aracı yedek olarak indirebilir.

```bash
mgy service install  # Yerel otomatik başlayan arka plan servisini kaydeder (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Servis durumunu ve günlükleri inceler (start / stop / restart / logs -f / uninstall destekler)
mgy pair             # Yeni eşleştirme QR kodu üretir (-copy / -uri / 6 karakterli Hub kodu için -hub destekler)
mgy hub              # Çoklu makine Hub'ını başlatır (LAN üzerindeki mgy makinelerini otomatik tarar; -headless destekler)
mgy hub pair <ad>    # Keşfedilen bir LAN mgy makinesini 6 karakterli onay koduyla eşleştirir
mgy cockpit          # Cockpit raporlama servisini ve erişim token'ını yapılandırır
mgy cloudflare       # Cloudflare tünelini yapılandırır (kısayol: mgy cf)
mgy list             # Eşleştirilmiş cihazları listeler
mgy help             # Tüm komut listesini ve başlangıç seçeneklerini gösterir
```

- **Varsayılan Yapılandırma Yolu**: `~/.multigravity/.env` (eski `~/.antigravity-mobile/` dizinini otomatik taşır).
- **İleri Düzey Dokümantasyon**: [Dokümantasyon Merkezine](docs/README.md) göz atın — [Antigravity CLI (`agy`) Entegrasyon ve Sorun Giderme Rehberi](docs/agy_cli_guide_tr.md), [Kendi Sunucunuzda Relay (BYO-Relay) Rehberi](docs/self_hosted_relay_guide_tr.md), [IPv6 Doğrudan Bağlantı Rehberi](docs/ipv6_direct_guide_tr.md), [Çoklu Makine Hub Rehberi](docs/hub_guide_tr.md), [Kurulum, Test ve İşletim Rehberi](docs/installation_and_testing_guide_tr.md), [iOS Yerel Derleme Rehberi](docs/ios_build_guide_tr.md) ve [language_server RPC Notları](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Kaldırma</summary>

> **Kaldırma** · Yalnızca başlangıç hizmetini kaldırmak için `mgy service uninstall` çalıştırın. Ön plandaki işlemleri ayrıca durdurun. Betikler varsayılan olarak ayarları ve eşleştirmeleri siler, diğer cloudflared tünellerini durdurabilir. Önce indirip inceleyin. Örnekler hem ayarları hem cloudflared aracını korur. Homebrew için `brew uninstall mgy`, WinGet için `winget uninstall GHSaiMo.Multigravity` kullanın.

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

## Kaynaktan derleme ve katkı

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_tr.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Güvenlik](SECURITY.md) · [Gizlilik](PRIVACY.md)

Uygun Go araç zincirini veya otomatik seçimi kullanın. `make test` cmd ve internal paketlerini, `go test ./...` ayrıca web paketini sınar.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Medya Kiti](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Topluluk Ekosistemi

Resmi hafif `mgy` CLI gateway'ine ek olarak, topluluk geliştiricileri resmi [CLI v1 `--json` sözleşmesi](docs/cli_json_contract.md) üzerine bağımsız açık kaynaklı yardımcı araçlar geliştirmektedir:

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** ([@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Tanıtım #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Resmi `mgy` gateway'i için hafif GUI ve sistem tepsisi istemcisi (Tauri v2 + Rust + React). Çekirdek gateway mantığını değiştirmeden resmi `mgy` yürütülebilir dosyasını ve `~/.multigravity` veri dizinini doğrudan kullanır. Sistem tepsisinde çalışma (pencere kapatıldığında WebView belleğini otomatik serbest bırakma), konsol penceresi olmadan süreç yönetimi ve yetim süreç temizliği, harici örnek/arka plan servislerini tek tıkla devralma, yüksek çözünürlüklü QR eşleştirme ve canlı bildirim, çevrimiçi/çevrimdışı cihaz iptali, maskelenmiş canlı günlükler, izin listeli görsel `.env` düzenleyici, SHA-256 doğrulamalı tek tık `mgy` indirme, vekil/ayna hızlandırma ile `mgy` ile eşleşen **20 dilde** arayüz ve tepsi desteği (Arapça/İbranice RTL dahil) sunar. **Windows (x64)** kurulum/taşınabilir paket, **macOS (Apple Silicon)** `.dmg` ve **Linux (x64)** `.deb` / `.AppImage` sürümleri mevcuttur.

> ℹ️ Burada listelenen projeler topluluk geliştiricileri tarafından bağımsız olarak sürdürülür ve bu deponun resmi sürüm çıktısı değildir. Sorun bildirimleri veya özellik istekleri için lütfen doğrudan ilgili proje deposunda Issue açın.

---

<a id="telegram-group"></a>
## 💬 Topluluk ve Geri Bildirim

### ✈️ Telegram Grubu (Global)

Hata bildirimleri, özellik istekleri, tartışmalar ve sürüm duyuruları için resmi Telegram grubumuz **[t.me/mgyapp](https://t.me/mgyapp)** kanalına katılın — tüm dillerde mesajlarınız memnuniyetle karşılanır!

<a id="wechat-group"></a>
### 💬 WeChat Kullanıcı Grubu

**mgy WeChat Kullanıcı Grubuna** davet edilmek için önce aşağıdaki QR kodu WeChat ile tarayıp arkadaş ekleyin ve istek notuna **`mgy`** yazın. Bu hesap eklenemezse aşağıdaki yedek QR kodu açın:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity WeChat Kullanıcı Grubu QR Kodu (gruba katılmak için mgy yazın)" width="260" />
</p>

<details>
  <summary>Eklenemiyor mu? Yedek WeChat QR kodunu göster</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity Yedek WeChat QR Kodu (gruba katılmak için mgy yazın)" width="260" /><br/>
    <sub>Yukarıdaki hesap eklenemezse bu yedek QR kodu tarayın ve istek notuna <b>mgy</b> yazın.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Destek ve Sponsorluk

**Multigravity** tamamen ücretsiz, açık kaynaklı, reklamsızdır ve temel özelliklerde hiçbir ödeme duvarı yoktur. Günlük iş akışınızda size zaman kazandırıyorsa **Ko-fi** (PayPal / Visa / Mastercard, %0 platform komisyonu) veya **Afdian** (WeChat Pay / Alipay) üzerinden projeye destek olabilirsiniz — tüm destekler doğrudan süregelen altyapı giderlerini karşılamak için kullanılır:

- 🌐 **Küresel çok bölgeli sıfır bilgi relay havuzu (`mgy-relay`)** ve VPS bant genişliği
- 🔔 **APNs / anlık bildirim relay'i**, Cloudflare altyapısı ve web sitesi alan adı barındırması
- 🍎 **Apple Developer Program yıllık üyeliği** (resmi iOS App Store ve TestFlight dağıtımı için)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Support_Multigravity-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Ko-fi üzerinden Multigravity'ye destek ol" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Afdian üzerinden Multigravity'ye destek ol" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Teşekkürler

Multigravity'nin ilk kıvılcımdan bugünkü çok platformlu yol arkadaşına uzanan yolculuğu, aşağıdaki toplulukların ve katkı sahiplerinin ilhamı, desteği ve emekleri olmadan mümkün olmazdı:

- **[@k7airos](https://github.com/k7airos) (Akang · "Zaozao Jishi / 早早集市" topluluğunun kurucusu)**: Eylül 2026'da Multigravity fikrinin filizlendiği teknoloji topluluğunu kurup yaşattığı için teşekkürler — ilk yerel prototip ve ilk açık kaynak sürümden, erken dönem gerçek testlere ve uzaktan ağ erişimi tartışmalarına kadar her adım bu toplulukta şekillendi. Akang ayrıca bu deponun ilk topluluk Pull Request'ini ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)) göndererek iOS hücresel ağında Tailscale/VPN uç noktalarına otomatik geçiş sorununu çözdü.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Erken dönem temel destekçi ve test kullanıcısı olarak anlık bildirim E2EE tasarımı ve çoklu düğüm birleştirme hub'ı (`mgy hub`) için temel tasarım fikirlerine öncülük etti; ayrıca Hub mimarisi ve güvenlik sınırlarına yönelik kapsamlı denetim geri bildirimleri sundu ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Erken dönem temel destekçi ve ortak geliştirici (PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)'den bu yana kesintisiz katkı sunuyor); gerçek kullanımda çok sayıda derinlemesine çapraz platform hata analizi paylaştı ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) ve iOS uzun sohbetlerde yazma gecikmesinin giderilmesi, proje bazlı kapsam filtreli Post-Compact Rehydration iyileştirmeleri, salt okunur Lifecycle Hooks görüntüleyicisi/anahtarı ile iOS bildirim izni eşitleme ve Live Activity zombi kart düzeltmeleri gibi kritik kararlılık geliştirmelerine öncülük etti ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) vb.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Erken dönem temel destekçi ve test kullanıcısı olarak Kasım 2026'dan itibaren gerçek ortam sorunlarının giderilmesine katkı sundu — mobil Eklentiler sekmesi çökmesini çözdü ve Cockpit Tools v1.4 SQLite hesap dizini desteğini ekledi ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — ardından Hub veri yarışları ve düğüm IP geçişi, Relay yoklama sıralaması, kota paneli önbellek tutarlılığı, Inspector ölü örnek tespiti ve Windows günlük döndürme konularında çekirdek arka uç güvenilirliğini güçlendirdi ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Tüm katmanlarda, özellikle de **iOS önyüz kullanıcı deneyimi ve etkileşim detaylarının inceltilmesinde** büyük emek veren temel açık kaynak katkı sahibi — buzlu cam görünümlü yerinde tam ekran yazı alanı, imleç konumuna duyarlı `@` bahsetmeleri, gönderim sonrası yanlışlıkla durdurma koruması, en alta kaydırma düğmesi düzeltmeleri, sohbet bazlı izin modu geçersiz kılmaları, yalnızca açıldığında çalışan adım/düşünce çevirisi, 120Hz sola kaydırma ile saniye hassasiyetinde zaman damgası ve yapay zekâ yanıt süresi, sürükle-bırak sohbet sıralama, iOS 18+ geriye dönük uyumluluğu, `@Observable` çizim iyileştirmeleri ve kendi imzalı derleme parametreleri dâhil; ayrıca cihazlar arası dolaşan taslak motoru, özel AI Assist API desteği, Desktop/Web yerelleştirmesi ve Go ağ geçidinde eşzamanlılık, güvenlik ile performans güçlendirmelerine de yoğun katkı sağladı.

Ayrıca Pull Request gönderen, hata bildiren, dokümantasyon ile çevirileri geliştiren veya toplulukta geri bildirim paylaşan **[tüm açık kaynak katkı sahiplerine](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** içtenlikle teşekkür ederiz — her katkı Multigravity'yi daha ileri taşıyor.

---

## 📄 Lisans

Bu proje [MIT Lisansı](LICENSE) altında lisanslanmıştır. Issue ve Pull Request'leriniz memnuniyetle karşılanır!
