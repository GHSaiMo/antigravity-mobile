# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <b>Polski</b> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Pełnostosowy mobilny i zdalny towarzysz dla Google Antigravity AI Agent.**  
> Czaty w czasie rzeczywistym, zatwierdzanie decyzji, wieloagentowe przepływy pracy, wskaźniki zapełnienia kontekstu i monitorowanie limitów na iPhonie, iPhonie Duo, iPadzie, Androidzie lub w przeglądarce mobilnej — zawsze i wszędzie.  
> ✨ **Najważniejsze funkcje**: natywne widżety **iOS i Android dla limitów 5h i tygodniowych**, **zatwierdzanie jednym stuknięciem z Dynamic Island i ekranu blokady**, **niezależna aplikacja Apple Watch (`v1.3.9`)** oraz **mobilny podgląd na żywo localhost z wyborem elementów** — 100% za darmo i MIT open-source w 20 językach.  
> 🔒 **Oficjalny lokalny mostek ConnectRPC · Zero wyciągania poświadczeń**: lokalna bramka Go rozmawia bezpośrednio z oficjalnym środowiskiem uruchomieniowym Antigravity na Twoim komputerze przez lokalne **ConnectRPC** — **nigdy nie wyodrębnia tokenów Google OAuth, nigdy nie działa jako proxy API i nigdy nie prowadzi pulowania kont (account pooling)**. Trasy przez Relay wymuszają szyfrowanie zero-knowledge E2EE `mgy-e2ee-v1`, a opcjonalne sprawdzanie limitów kont zapasowych odbywa się wyłącznie na żądanie (lazy-load) bez żadnego odpytywania w tle.  
> 
> *Nazwa repozytorium to `antigravity-mobile`, oficjalna marka produktu to **Multigravity**, a globalne narzędzie CLI to **`mgy`**.*

[![Release](https://img.shields.io/github/v/release/GHSaiMo/antigravity-mobile?color=blue&style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Beta Channel](https://img.shields.io/badge/Beta%20Channel-Pre--release-F59E0B?style=flat-square&logo=github)](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)
[![App Store](https://img.shields.io/badge/App%20Store-iOS%20Official-0D96F6?style=flat-square&logo=apple&logoColor=white)](https://apps.apple.com/app/id6835508934)
[![TestFlight](https://img.shields.io/badge/TestFlight-Public%20Beta-007AFF?style=flat-square&logo=apple&logoColor=white)](https://testflight.apple.com/join/YM7f4aSK)
[![Google Play](https://img.shields.io/badge/Google%20Play-Android%20Official-0F766E?style=flat-square&logo=googleplay&logoColor=white)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)
[![Android](https://img.shields.io/badge/Android-APK%20Direct%20Install-3DDC84?style=flat-square&logo=android&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Linux](https://img.shields.io/badge/Linux-x86__64%20%7C%20NAS-FCC624?style=flat-square&logo=linux&logoColor=black)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![macOS](https://img.shields.io/badge/macOS-Apple%20Silicon%20%2B%20Intel-000000?style=flat-square&logo=apple&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Windows](https://img.shields.io/badge/Windows-x86__64-0078D6?style=flat-square&logo=windows&logoColor=white)](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)
[![Kotlin](https://img.shields.io/badge/Kotlin-2.2+-7F52FF?style=flat-square&logo=kotlin&logoColor=white)](https://kotlinlang.org)
[![Swift](https://img.shields.io/badge/Swift-6.0-F05138?style=flat-square&logo=swift&logoColor=white)](https://swift.org)
[![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev)
[![X](https://img.shields.io/badge/X-@MultigravityApp-000000?style=flat-square&logo=x&logoColor=white)](https://x.com/MultigravityApp)
[![Telegram](https://img.shields.io/badge/Telegram-@mgyapp-26A5E4?style=flat-square&logo=telegram&logoColor=white)](https://t.me/mgyapp)
[![License](https://img.shields.io/badge/License-MIT-green?style=flat-square)](LICENSE)

<p align="center">
  <img src="images/pl/hero.jpg" alt="Multigravity — Natywny towarzysz mobilny dla Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Strona oficjalna</b>: <a href="https://multigravity.app/pl.html">multigravity.app/pl.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">Pobierz na iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">Publiczna Beta</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Pobierz na Androida</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Najnowsza wersja v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Kanał Beta</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">Grupa WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Wesprzyj</a>
</p>

> 🎉 **Multigravity na iOS jest już oficjalnie dostępny w Apple App Store!**  
> Bez ręcznej kompilacji ani samodzielnego podpisywania. Pobierz bezpośrednio z **[App Store](https://apps.apple.com/app/id6835508934)** (dostępny w 174 krajach i regionach, w tym w Polsce i USA; zawiera wbudowany **tryb offline Demo Mode** bez konfiguracji) albo dołącz do **[Publicznej Bety TestFlight](https://testflight.apple.com/join/YM7f4aSK)**, aby testować najnowsze wydania.

https://github.com/user-attachments/assets/9398a127-a7ad-4058-9d91-11bc7a4593d2

---

## ⚡ Szybki start

### 1. Zainstaluj bramkę desktopową / serwerową (`mgy`)

Obsługuje **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / serwery headless)** oraz **Windows (x86_64)** z natywnymi komunikatami instalatora i deinstalatora w językach **English / 简体中文 / 日本語**. Automatycznie wykrywa lokalne proxy i dobiera bezpośrednie pobieranie z GitHuba lub przyspieszone mirrory zależnie od regionu i łączności:

**Homebrew (macOS / Linux — zalecane):**
```bash
brew install GHSaiMo/tap/mgy
```

**Jednolinijkowy skrypt (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Pozwól swojemu agentowi AI zainstalować bramkę (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Lub załaduj bezpośrednio dołączoną umiejętność Agent Skill: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Dla użytkowników w Chinach kontynentalnych (Przyspieszenie przez mirror)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Wolisz interfejs graficzny i zasobnik systemowy?** Wypróbuj niezależnie rozwijaną przez społeczność aplikację desktopową open-source **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (Windows / macOS / Linux, interfejs i zasobnik w 20 językach, zarządza oficjalnym `mgy` bez okna konsoli — [dowiedz się więcej](#community-ecosystem)).

### 2. Zainstaluj lub otwórz klienta mobilnego / Web
- **iOS**: 🎉 Oficjalnie w Apple App Store! Zainstaluj jednym stuknięciem z **[App Store](https://apps.apple.com/app/id6835508934)** (natywny interfejs w **20 językach: 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), dołącz do **[Publicznej Bety TestFlight](https://testflight.apple.com/join/YM7f4aSK)** albo wgraj przez sideload najnowszy plik `Multigravity-*-unsigned.ipa` z **[Kanału Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** (niepodpisane IPA ukazuje się wyłącznie w kanale Beta; stabilny iOS trafia przez App Store; aby zbudować ze źródeł, zobacz [Przewodnik lokalnego budowania i debugowania iOS](docs/ios_build_guide_en.md)).
- **Android**: 🎉 Oficjalnie dostępne w **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` w 177 krajach/regionach z trybem Demo offline); albo pobierz `Multigravity-v1.3.9.apk` bezpośrednio z [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (podpisany naszym prywatnym kluczem wydawniczym, z wbudowanymi aktualizacjami w aplikacji weryfikowanymi przez SHA-256 w **Ustawienia → O aplikacji → Wersja** oraz obsługą [Obtainium](https://github.com/ImranR98/Obtainium); użytkownicy `v1.2.7`–`v1.3.8` aktualizują się bez odinstalowania, natomiast w `v1.2.6` i starszych wymagane jest jednorazowe wcześniejsze odinstalowanie).
- **Web na PC / mobilna PWA**: Bez instalowania aplikacji. Otwórz swoją stałą dedykowaną subdomenę (`https://<8hex>.multigravity.app`) wyświetloną w konsoli `mgy`, aby korzystać z pełnego **Desktop Workbench (nie-PWA)** na komputerze, lub dodaj mobilną PWA (`/?view=pwa`) do ekranu głównego — w pełni szyfrowaną E2EE i automatycznie podążającą za przełączeniami węzłów bez ponownego parowania.
- **🧪 Ciągły Kanał Beta (Podgląd / Sideload)**: Odwiedź stały **[Kanał Beta GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** po najnowsze testowe binaria bramki, podpisany tym samym kluczem APK Android Beta oraz **niepodpisane IPA na iOS**. Na komputerze uruchom `mgy update --beta` (lub zainstaluj z `MGY_CHANNEL=beta`), aby śledzić wersje beta — użytkownicy gałęzi stabilnej nie są nigdy dotknięci zmianami, a `mgy update` w każdej chwili przywraca wydanie stabilne.

### 3. Uruchom i zeskanuj kod QR, aby sparować
```bash
mgy
```
Uruchomiony na pierwszym planie `mgy` automatycznie łączy się z wieloregionową pulą Relay E2EE (**bez konieczności instalowania `cloudflared`**), wyświetla Twoją **stałą dedykowaną subdomenę (`https://<8hex>.multigravity.app`)** i drukuje jednorazowy kod QR do sparowania telefonu lub przeglądarki na PC.

- **Dodawanie drugiego hosta / serwera Linux headless**: Uruchom `mgy` na dodatkowej maszynie (lub `mgy pair -uri` przez SSH, aby uzyskać jednolinijkowy URI `agy://pair?...`). Na liście rozmów w aplikacji mobilnej **przytrzymaj górny tytuł `Multigravity`**, aby otworzyć selektor hostów, i stuknij **Dodaj hosta** — zeskanuj kod QR, stuknij **Wpisz lub wklej link parowania** na dole, aby jednym stuknięciem zaimportować pełny URI `agy://pair?...`, albo otwórz link głęboki `agy://pair?...` bezpośrednio bez rozparowywania bieżącego hosta.

---

## 🖼️ Galeria interfejsu

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_01_home_apns.jpg" alt="Zunifikowany przegląd i natywne powiadomienia APNs" /><br/><b>Przegląd & Push APNs</b><br/><sub>Natywne alerty zatwierdzeń APNs, odznaki statusu, zadania w tle i pasek limitu 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_02_island_widget.jpg" alt="Dynamic Island i widżety ekranu głównego" /><br/><b>Dynamic Island & Widżety</b><br/><sub>Kompaktowy status Dynamic Island + widżet 4×4 Limitów i aktywnych czatów</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_03_island_approval.jpg" alt="Zatwierdzanie jednym stuknięciem w Dynamic Island" /><br/><b>Zatwierdzanie Dynamic Island</b><br/><sub>Przytrzymaj, aby rozwinąć i kliknij Zezwól lub Odrzuć dla wrażliwych poleceń z dala od biurka</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_04_lockscreen_live.jpg" alt="Live Activity na ekranie blokady i APNs" /><br/><b>Live Activity na ekranie blokady</b><br/><sub>Śledzenie kroków na żywo i interaktywne Zezwól/Odrzuć sparowane z natywnym APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_05_quota_accounts.jpg" alt="Limity na żywo i przełącznik wielu kont" /><br/><b>Konta & Limity</b><br/><sub>Wskaźniki tempa zużycia 5h / tygodniowe i szybkie przełączanie kont Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_06_token_history.jpg" alt="Historia Tokenów i 20-tygodniowa mapa ciepła" /><br/><b>Historia Tokenów & Koszty</b><br/><sub>20-tygodniowa mapa ciepła, wskaźnik Cache Hit oraz podział Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_07_model_picker.jpg" alt="Dwukolumnowy selektor modeli Gemini 4 Neon" /><br/><b>Dwukolumnowy selektor modeli</b><br/><sub>Szybki wybór Gemini 4 Neon (Extra/High), Orchestrator i Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_08_cmd_approval.jpg" alt="Bramka bezpieczeństwa dla krytycznych poleceń produkcyjnych" /><br/><b>Bramka zatwierdzania poleceń</b><br/><sub>Podsumowanie preflight tylko do odczytu + dokładny podgląd polecenia z Zezwól/Odrzuć</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_09_swarm_hive.jpg" alt="Natywny wykres pikselowy Swarm Hive" /><br/><b>Natywny Swarm Hive</b><br/><sub>Desktopowa topologia Hive <code>/teamwork</code>, pikselowe pszczoły i współdzielona tablica na żywo</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_10_plan_mermaid.jpg" alt="Przegląd planu, Mermaid i Kontynuuj" /><br/><b>Przegląd planu & Kontynuuj</b><br/><sub>Schematy blokowe Mermaid offline + plan wdrożenia z jednym stuknięciem Kontynuuj</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_11_workflow_subagents.jpg" alt="Równolegli podagenci w przepływach wieloagentowych" /><br/><b>Przepływy wieloagentowe</b><br/><sub>Karty statusu równoległych podagentów, liczniki kroków na żywo i natychmiastowy podgląd</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/pl/screen_12_changes_diff.jpg" alt="Zmiany sesji i przegląd Diff kodu" /><br/><b>Zmiany sesji & Code Diff</b><br/><sub>Kompaktowa szuflada zmienionych plików z deltą linii i podglądem Diff inline</sub></td>
  </tr>
</table>

> *Wszystkie powyższe zrzuty ekranu pochodzą z wbudowanego **trybu offline Demo Mode** (natywny ciemny interfejs w języku polskim, zgodny z protokołami Antigravity 2.39.0 wraz z Dynamic Island, Live Activity na ekranie blokady i widżetami ekranu głównego iOS) — wypróbuj od razu przed parowaniem.*

### 📱 Natywne wsparcie dla składanego iPhone Duo

Zaprojektowane specjalnie dla **iPhone Duo** i iOS 27.1+: kompaktowy ekran zewnętrzny wykorzystuje natywny boczny pasek pionowy i wyśrodkowany tytuł nawigacji; rozłożenie na płasko przełącza aplikację w proporcjonalną dwupanelową przestrzeń roboczą 342 pt ze wspólnym górnym paskiem; w **trybie książki 90°** separator idealnie wyrównuje się do fizycznego zgięcia zawiasu przez `ReservedRegion (.division)`, a `ChatSessionStore` bezszwowo zachowuje aktywne strumienie, szkice i pozycję przewijania przy każdym składaniu, rozkładaniu i obrocie.

<p align="center">
  <img src="images/pl/duo_showcase.jpg" alt="Multigravity na iPhone Duo — Kompaktowy ekran zewnętrzny oraz przestrzeń robocza w trybie książki wyrównana do zawiasu" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/pl/duo_01_inner_workflow.jpg" alt="Rozłożony iPhone Duo: dwupanelowy przepływ pracy z równoległymi podagentami" /><br/><b>Rozłożony · Podagenci</b><br/><sub>Panel boczny 342 pt + wspólny górny pasek: śledź globalne sesje i limit 5h obok równoległych agentów</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/pl/duo_02_inner_mermaid.jpg" alt="Rozłożony iPhone Duo: plan Mermaid offline i przycisk Kontynuuj" /><br/><b>Rozłożony · Plan Mermaid</b><br/><sub>Przeglądaj ciemne diagramy architektury Mermaid i metryki na szerokim płótnie, a potem Kontynuuj</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/pl/duo_03_inner_step_plan.jpg" alt="Rozłożony iPhone Duo: karta planu kroków i licznik czasu na żywo" /><br/><b>Rozłożony · Plan kroków</b><br/><sub>Desktopowe listy kroków na żywo, liczniki czasu i zadania w tle wyświetlane obok siebie</sub></td>
  </tr>
</table>

---

## ✨ Najważniejsze funkcje

### 1. Spójny streaming w czasie rzeczywistym, Launchpad i pakiet AI Assist na wszystkich platformach
- **4 platformy, natywny interfejs w 20 językach i rozdzielony Multi-Gateway**: natywny **iOS** (SwiftUI / Swift 6, ze wsparciem składanego **iPhone Duo** i Szybkich akcji ekranu głównego), natywny **Android** (Jetpack Compose Material 3), wbudowana **PWA Web** bez etapu budowania oraz **Desktop Workbench (`/`)** — z automatyczną negocjacją **20 języków (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** i czystym powrotem do angielskiego, **niezależnym przełączaniem wielu hostów** (poziome przesunięcie po tytule, wyśrodkowany selektor hostów i alerty zatwierdzeń z hostów w tle) oraz **zdalną samoaktualizacją bramki `mgy` jednym stuknięciem** w **Ustawienia → O aplikacji → Aktualizacje hosta**.
- **Dwustanowy Launchpad nowego czatu i synchronizacja modeli na konto**: płynnie przełączaj między Kompaktowym Fokusem a Rozszerzoną Eksploracją z przypiętymi poleceniami slash, szablonami promptów, skrótami workflow i synchronizacją między urządzeniami; synchronizuje **główny i zapasowy model dla każdego konta** na wszystkich urządzeniach.
- **Pakiet AI Assist**: działa bezstanowo przez lokalne RPC Antigravity (zero dodatkowych sesji, przełączniki synchronizowane między urządzeniami) ze wsparciem dla **własnych kluczy API, katalogów dostawców bramki i zdalnego wyboru `/models`**: **Inteligentne tłumaczenie** (automatyczne tłumaczenie tytułów, rozdziałów spisu, **leniwe tłumaczenie kroków i rozumowania dopiero po rozwinięciu, chroniące przed skokiem zużycia Tokenów**, Live Focus i iOS Live Activity — domyślnie wyłączone na urządzeniach angielskich i dynamicznie dopasowane do polskiego, chińskiego uproszczonego/tradycyjnego, japońskiego, tureckiego lub innych języków systemu), **Podpowiedzi kolejnego promptu** (wbudowany chip ze stuknięciem do wstawienia i paskiem przytrzymania 1,2 s do wysłania) oraz **Rehydracja po `/compact`** (lekkie lokalne Hooks `PreInvocation` jednorazowo przywracające świeży kontekst po `/compact`).
- **Desktopowa karta planu kroków, offline KaTeX i pełnoekranowy edytor na żądanie**: natywne **Karty planu kroków**, rozwijane wiersze postępu `Working`, **niedestrukcyjny edytor pełnoekranowy na żądanie**, **tryby sortowania rozmów**, **wstrzymywanie auto-przewijania przy ręcznym przewijaniu**, **pełny konspekt tur, dyskowy cache końcowego okna** i strumieniowe dekodowanie trajektorii >64 MiB; podświetlanie składni ponad 180 języków, kontrastowy kod inline w trybie jasnym (`#D97706`), Diff kodu na poziomie słów, **offline rendering matematyki KaTeX (z `mhchem` i wbudowanymi czcionkami)**, autonaprawa Mermaid, **dwupoziomowy podgląd obrazów HD**, **interaktywne karty podglądu artefaktów HTML**, **MCP Apps (`ui://`) / Generative UI** z wstrzykniętym motywem oraz leniwy podgląd PDF.

### 2. Kluczowe decyzje, możliwości Antigravity 2.39.0 i synergia modeli
- **Interaktywne karty decyzji, uprawnienia na rozmowę i podgląd Diff wysokiego ryzyka**: pełna obsługa pojedynczego i **wielokrotnego wyboru `ask_question`**, zatwierdzenia ryzykownych poleceń z nagłówkiem podsumowania i zwijanym podglądem Diff, **przypinanie zatwierdzeń w Agent Inbox**, zakresowe zgody na zapis, **nadpisywanie trybu uprawnień dla konkretnego czatu** (`Review` / `Auto` / `Turbo` przez cykliczne stuknięcie lub wysuwany selektor), cofanie uprawnień wtyczek i jedno-kliknięciowa autoryzacja niezaufanych przestrzeni roboczych.
- **Pełna zgodność z Antigravity 2.39.0**: natywna obsługa **Gemini 4 Neon** (poziom `XHigh`), pogrupowanego w podmenu **Orchestrator (Neon / Carbon / Argon)**, Hydrogen, Carbon i Claude 5.5 z podglądem limitu puli inline; dodatkowo **podgląd przeglądarki na żywo z przejęciem dotykowym**, **zarządzanie zdalnymi hostami SSH**, **przeglądanie Marketplace i zamykanie przepływu OAuth dla Wtyczek/MCP**, wyszukiwanie plików i kodu w workspace, migawki artefaktów, PR na Worktree oraz automatyczne wykrywanie przekazywania głosu `agy CLI`.
- **Zatwierdzanie planów, wpuszczana szuflada `/btw`, multi-slash i archiwizacja**: uruchomienie jednym stuknięciem przez `Kontynuuj`, **archiwizacja rozmów**, rozgałęzianie Fork/Worktree, cofanie kodu i **wiele uporządkowanych poleceń `/slash`** w jednej wiadomości; przeprojektowana **wpuszczana szuflada gałęzi `/btw` z osią drzewa** i wstawianiem do głównego czatu jednym stuknięciem oraz podgląd pigułek `/skill`.

### 3. Przepływy wieloagentowe, tablica Swarm, terminal i automatyzacje
- **Dynamiczny cykl życia przepływów (`run_workflow`)**: szybki start z wbudowanych szablonów; przechwytywanie skryptów orkiestracji Python kartą zatwierdzenia bezpieczeństwa; wizualizacja na żywo potoków etapów, pogrupowane siatki równoległych podagentów z **faktycznie działającym modelem** każdego agenta, logi terminala i strukturalne artefakty JSON. Stuknięcie paska statusu działającego podagenta przenosi prosto do szczegółów.
- **Tablica Swarm i terminal na żywo**: desktopowej klasy tablica współpracy Swarm (`/swarm`) ze stronicowaniem, **zagnieżdżonymi listami Markdown i pływającym przyciskiem przewijania na dół** oraz **aktywnymi sesjami Swarm przypiętymi u góry z animowanymi odznakami pikselowych pszczół**; natywny strumień WebSocket terminala PTY, dynamiczne przełączanie serwerów MCP, CRUD dla pamięci agenta i sterowanie podagentami przeglądarki.
- **Automatyzacje zsynchronizowane z desktopem i Globalne centrum zadań**: twórz automatyzacje na wszystkich platformach przez **Utwórz za pomocą promptu** lub edytor cron (dymki promptów zaplanowanych zadań domyślnie zwinięte i rozwijane stuknięciem, lokalna kopia skanu offline i przycisk „Uruchom teraz”); monitoruj globalne zadania w tle z podglądem logów terminala na żywo.

### 4. Głos full-duplex w czasie rzeczywistym i interakcja multimodalna
- **Rozmowy głosowe na żywo, dyktowanie i lektor**: protokół głosowy full-duplex czasu rzeczywistego Antigravity na wszystkich platformach (na iOS ze sprzętową redukcją echa akustycznego / AEC); strumieniowe dyktowanie, odczyt audio odpowiedzi, napisy na żywo, naturalne przerywanie w trakcie rozmowy i regulowana prędkość odtwarzania.
- **Wejścia multimodalne i artefakty**: obsługa wzmianek kontekstu `@`, selektor albumów z **wielokrotnym zaznaczaniem przeciągnięciem i auto-przewijaniem przy krawędzi**, przesyłanie audio/wideo (`≤200 MB`, w tym nagrań głosowych `.amr`) oraz plików ogólnych (`≤50 MB`) przez **strumieniowe E2EE `req-bin2` z rzeczywistym postępem i idempotentnym ponawianiem**; **inteligentne rozpakowywanie archiwów ZIP historii czatów WeChat, lokalny cache offline i natywna typografia**; spójne okno swobodnego zaznaczania tekstu na wszystkich platformach; skaner dokumentów iOS; generowanie obrazów AI; oraz udostępnianie długich plakatów jednym stuknięciem w 7 dopracowanych motywach (m.in. Solarized Light, Nord).

### 5. Analiza kontekstu i panel limitów
- **Podział kontekstu na żywo, podsumowanie Tokenów i przepustowość**: górny pasek czatu pokazuje pierścienie zużycia kontekstu na żywo, **szczegółową inspekcję kontekstu z klikalnymi skokami do 3 najbardziej kosztownych kroków**, podsumowanie Tokenów sesji, wskazówki progu kompakcji i wskaźniki `TTFT / TPS`, uzupełnione automatycznymi kartami ratunkowymi `/compact` jednym stuknięciem blisko limitu.
- **Bezpieczne odświeżanie limitów, rezerwy odnowienia, literacki easter egg i przewijane wykresy**: monitorowanie na żywo limitów Claude / Gemini (5h i tygodniowych) oraz Argon z podglądem tylko do odczytu **rezerw odnowienia limitu**; aktywne konto odczytuje dane wprost z lokalnego LS, a konta zapasowe działają bez odpytywania w tle dzięki **leniwemu odświeżaniu na żądanie co 10 minut** przez lokalny WebSocket **Cockpit Tools v1.5+**. Obsługuje **ręczne przełączanie między własnymi kontami** (bez automatycznego pulowania kont), dynamiczne szacowanie kosztów i limitów, przesuwaną **karuzelę 3 widoków historii Tokenów**, **5-języczny literacki easter egg zużycia Tokenów** i plakaty raportów WYSIWYG.
- **Pełen zestaw widżetów Limitów i Aktywnych czatów + Live Activity w CarPlay (iOS)**: kompletny pakiet WidgetKit obejmujący `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) oraz **`AgentStatusWidget` (Aktywne czaty `Small`–`Large`)** na iPhonie, iPadzie, w trybie StandBy, widżetach CarPlay iOS 26 i na pulpicie macOS — z aktualnymi saldami 5h/7d, odliczaniem resetu, odświeżaniem jednym stuknięciem i statusem wielu sesji; panel CarPlay oraz Stos inteligentny Apple Watch wyświetlają dodatkowo wysokokontrastowe dwuwierszowe kroki na żywo i alerty zatwierdzeń.

### 6. Mobilna pętla inżynierska i ekosystem sprzętowy
- **Zarządzanie kodem i przestrzeniami roboczymi**: filtrowanie projektów/czatów w locie na liście głównej, tworzenie lokalnych przestrzeni roboczych, **przeprojektowane klonowanie repozytoriów GitHub z lokalnym wyborem katalogu, `mkdir`, asynchronicznym postępem i automatyczną rejestracją**, błyskawiczne wyszukiwanie pełnotekstowe we wszystkich rozmowach (SQLite FTS5), eksport Markdown, podgląd Diff w `Zmiany`, buforowany szybki `git status` + natywny `Commit & Push` oraz zarządzanie gałęziami Git. Lista czatów i dymki automatycznie wyświetlają **pigułki statusu PR GitHub na żywo z oknem szczegółów**, obok poleceń `/slash`, przewodnika wskazówek i gestów oraz paneli kondycji MCP / Skill.
- **Kursor między urządzeniami i akcesoria fizyczne**: silnik Follow-Me inteligentnie koordynuje aktywne sesje między komputerem a telefonem. Integracja sprzętowa w `integrations/yoooclaw/` pozwala noszonym przyciskom push-to-talk kierować głos prosto do aktywnej sesji.

### 7. Zero-Knowledge E2EE, wieloregionowa pula Relay i bezpieczne powiadomienia push
- **Stała dedykowana subdomena, wieloregionowa pula Relay E2EE i SSO bez ponownego parowania**: łączy się od razu z wielo-VPS-ową pulą Relay E2EE zero-knowledge bez zależności od `cloudflared` (wielopróbkowe pomiary RTT wrażliwe na straty pakietów, przypinanie z histerezą, szybki test po wybudzeniu, automatyczny failover), udostępniając Twoją **stałą subdomenę (`https://<8hex>.multigravity.app`) do bezpośredniego dostępu z PC Desktop Workbench (nie-PWA)** z centralnym sejfem SSO i samonaprawą 503 przy zmianie węzła; obsługuje też **[BYO-Relay](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Direct (Dual-Stack / natywny HTTPS)](docs/ipv6_direct_guide_en.md)**, Wi-Fi w sieci LAN i Tailscale.
- **Powiadomienia push na urządzenie w 20 językach, 3 tryby prywatności Live Activity, zatwierdzenia na ekranie blokady i strażnik 5 pul limitów**: natywny **iOS APNs, szybkie zatwierdzenia na ekranie blokady i Live Activity** (z 30-sekundowym ograniczaniem rutynowych APNs i **3 trybami prywatności podsumowania Live Activity: Pokaż wszystko / Ukryj na ekranie blokady / Ukryj wszystko**) oraz **Android FCM**, lokalizowane **oddzielnie dla każdego sparowanego urządzenia** w **20 językach (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (z czystym powrotem do angielskiego); wspiera **maskowanie treści push (`MGY_PUSH_REDACT`)**, personalizację powiadomień, alerty o zatrzymaniu zadania, odrębne tytuły alertów wysokiego ryzyka, ciche usuwanie powiadomień rozwiązanych już na desktopie, wszystkie 5 pul limitów oraz zapobieganie usypianiu hosta podczas wykonywania zadań.
- **Zero-Knowledge E2EE v2 i bezpieczeństwo Local-First**: wdraża **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM z ochroną przed powtórzeniami i numeracją sekwencji WebSocket), Force-E2EE oraz bezwzględne odrzucanie ruchu jawnego na trasach Relay (`HTTP 426`), z przechowywaniem w Keychain / EncryptedSharedPreferences, czarnymi listami wrażliwych ścieżek i ograniczaniem szybkości WebSocket.

---

## 🏛️ Przegląd architektury

```text
Klienci mobilni (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ Bramka Go mgy ──▶ Rdzeń Antigravity (language_server)
```

| Warstwa | Kluczowe komponenty | Opis |
| :--- | :--- | :--- |
| **Klienci mobilni** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Pełny interfejs konwersacyjny, przezroczysty transport E2EE, rozmowy głosowe, tablice workflow, audyty limitów i Tokenów |
| **Lokalna bramka (`mgy`)** | Pojedynczy plik binarny Go (`cmd/gateway` / `internal/`) | Samonaprawiające wykrywanie instancji, mostek Relay E2EE / WebSocket / ConnectRPC, wyszukiwanie FTS5, silnik limitów i push |
| **Zdalny dostęp i sprzęt** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Wieloregionowa pula Relay E2EE, automatyczny zapasowy Cloudflare, równoległy pomiar opóźnień, sprzętowy mostek głosowy |

---

## 🛠️ Polecenia CLI i konfiguracja

```bash
mgy                  # Uruchamia bramkę na pierwszym planie i wyświetla kod QR parowania (polski: mgy --lang pl)
mgy service install  # Rejestruje natywną usługę autostartu w tle (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Sprawdza status i logi demona (obsługuje start / stop / restart / logs -f / uninstall)
mgy update           # Sprawdza i aktualizuje bramkę mgy (obsługuje konkretne wersje, np. mgy update v1.3.9)
mgy pair             # Generuje nowy kod QR parowania (obsługuje -copy / -uri / -hub dla 6-znakowego kodu Hub)
mgy hub              # Uruchamia wielohostowy Hub (automatycznie skanuje hosty mgy w LAN; obsługuje -headless)
mgy hub pair <name>  # Paruje wykryty host mgy w LAN 6-znakowym kodem potwierdzenia
mgy cockpit          # Konfiguruje usługę raportowania Cockpit i jej token dostępu
mgy cloudflare       # Konfiguruje tunel Cloudflare (alias: mgy cf)
mgy list             # Wyświetla listę sparowanych urządzeń
mgy clear all        # Unieważnia wszystkie sparowane urządzenia (lub: mgy clear <dev_id>)
mgy help             # Wyświetla pełną listę poleceń i opcji uruchamiania
```

- **Domyślna ścieżka konfiguracji**: `~/.multigravity/.env` (automatycznie migruje starszy katalog `~/.antigravity-mobile/`).
- **Najważniejsze zmienne środowiskowe**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` zapobiega usypianiu podczas zadań), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`, automatyczne wykrywanie), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Zaawansowana dokumentacja**: Przejrzyj [Centrum dokumentacji](docs/README.md) — w tym [Przewodnik integracji i diagnostyki Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Przewodnik własnego Relay (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Przewodnik IPv6 Direct](docs/ipv6_direct_guide_en.md), [Przewodnik wielohostowego Hub](docs/hub_guide_en.md), [Przewodnik instalacji i eksploatacji](docs/installation_and_testing_guide_en.md), [Przewodnik budowania iOS](docs/ios_build_guide_en.md) oraz [Notatki integracji RPC `language_server`](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Całkowicie odinstaluj bramkę i wyczyść konfigurację</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Obsługuje `--keep-config`, aby zachować konfigurację, lub `--keep-cf`, aby zachować silnik Cloudflare)*
</details>

---

## 💻 Budowanie ze źródeł

```bash
make build          # Kompiluje bin/mgy
make run            # Uruchamia lokalną instancję testową
make install-local  # Instaluje plik binarny w ~/.local/bin/mgy
make test           # Uruchamia testy jednostkowe i integracyjne Go
```

---

## ⚖️ Porównanie: sposoby korzystania z Google Antigravity na telefonie

| Funkcja | Oficjalne Antigravity Mobile i Web | Pulpit zdalny (RDP / RustDesk / VNC) | Zewnętrzne wrappery wieloagentowe | **Multigravity (Natywny lokalny towarzysz · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **System, urządzenia i regiony** | Wymaga iOS 26+ / Android 14+ (brak tabletów Android Wi-Fi); bez EOG, UK, Szwajcarii i Gemini Enterprise | Ogólny podgląd strumienia ekranu | Osobny interfejs wrappera (zależnie od narzędzia) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (telefony i tablety, Google Play i podpisany APK) i Web; działa globalnie w tym UE/UK/Enterprise** |
| **Języki i AI Assist** | Interfejs wyłącznie po angielsku | Odbicie ekranu pulpitu | Zależnie od dostawcy | **20 natywnych języków UI i powiadomień (w tym polski) + leniwe tłumaczenie AI Assist i podpowiedzi promptów** |
| **Zatwierdzanie na ekranie blokady i Dynamic Island** | Standardowe powiadomienia z ukrytą treścią; brak Dynamic Island, Live Activities i widżetów | Brak (wymaga otwarcia podglądu) | Ograniczone / zależnie od platformy | **Natywne APNs Zezwól/Odrzuć na ekranie blokady, kroki na żywo w Dynamic Island, Live Activities, CarPlay i niezależny watchOS (`v1.3.9`)** |
| **Limity 5h/7d, cache i wiele kont** | Brak widżetów 5h/7d, mapy cieplnej tokenów i przełączania kont | Tylko okno na komputerze | Często brak synchronizacji limitów Antigravity | **Wskaźniki 5 pul 5h/7d, natywne widżety iOS/Android, mapa 20 tygodni, analiza kontekstu i szybka zmiana konta** |
| **Narzędzia Workbench dla zaawansowanych** | Brak terminala PTY, Git Commit/Push, Fork/cofania, Live Voice, `/btw` i wysyłania audio/wideo/ZIP | Pełne GUI pulpitu (wymaga powiększania) | Zastępuje lub opakowuje harness / MCP / skills | **Terminal PTY, Git Commit & Push, Cofanie/Fork, głos full-duplex, szuflada `/btw`, Automatyzacje, media/ZIP 200MB i `/swarm` Hive** |
| **Architektura, Chmura vs Lokalnie i prywatność** | Zamknięty kod, chmurowy relay Google i WebRTC; oferuje Cloud Remote Agents przy wyłączonym PC (Workspace domyślnie wyłączone) | Wymaga otwartej sesji graficznej i przekaźnika | Zależne od zewnętrznego API / backendu | **Lokalny self-hosted ConnectRPC (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) bez ujawniania tokenów OAuth; bez ponownego logowania przy zmianie konta na PC, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) i Hub** |
| **Licencja, koszt i podgląd offline** | Darmowe (z kontem Google); kod zamknięty | Darmowe / Płatne | Darmowe / Subskrypcja | **100% Darmowe i open-source MIT, zero telemetrii, bez paywalli, wbudowany 5-sekundowy tryb Demo offline** |

## ❓ FAQ

- **Google wydało oficjalną aplikację Antigravity Mobile — dlaczego wybrać Multigravity (lub używać obu razem)?**  
  W grudniu 2026 Google udostępniło natywne **Antigravity Mobile** (`iOS 26+` / `Android 14+`), świetne do chmurowych **Remote Agents** przy zamkniętym laptopie. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/pl.html](https://multigravity.app/pl.html)) bezkonfliktowo je uzupełnia jako **w 100% darmowy, open-source MIT mobilny workbench local-first**, gdy potrzebujesz: dostępu w **UE (EOG) / Wielkiej Brytanii / Szwajcarii**, na **Gemini Enterprise** lub w zablokowanym Workspace; wsparcia dla **iOS 17–25**, **Android 8–13**, **tabletów Android** lub instalacji z [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 regionów) albo bezpośredniego APK; **20 natywnych języków (w tym polskiego, japońskiego i hebrajskiego)** i tłumaczenia AI; **zatwierdzania w Dynamic Island**, Live Activities i **widżetów limitów 5h/7d na iOS i Androida**; **terminala PTY, Git Commit & Push, cofania zmian, głosu full-duplex, `/btw` i multimediów/ZIP do 200MB** na telefonie; lub audytowalnego **E2EE zero-knowledge** przez LAN, Tailscale, IPv6 albo własny relay. *(Uwaga: inne aplikacje „Antigravity” w sklepach należą do dronów.)*
- **Czym Multigravity różni się od `multigravity-pro` lub nakładek takich jak T3 Code?**  
  Multigravity to wyłącznie **mobilny i zdalny towarzysz** (binarka CLI `mgy`, oficjalna strona [multigravity.app/pl.html](https://multigravity.app/pl.html)) dla Twojego oficjalnego lokalnego IDE/CLI Antigravity — **nie** jest wieloprofilowym launcherem desktopowym (`multigravity-pro`) ani zewnętrznym środowiskiem kodowania. Twoja oficjalna lokalna instancja Antigravity wykonuje każde wywołanie modelu, każdy Skill, każdy serwer MCP i każdego workera `/swarm` natywnie na Twoim własnym komputerze.
- **Czy Multigravity wysyła mój kod źródłowy lub dane logowania Google do chmury osób trzecich?**  
  Nie. Multigravity nie pobiera tokenów uwierzytelniania Google i nie pośredniczy w wywołaniach API Google. Wszystkie rozmowy, podglądy Diff i załączniki pozostają między Twoim telefonem a lokalną bramką `mgy` działającą na Twoim komputerze. Zdalne połączenia przez Relay wymuszają szyfrowanie end-to-end (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; ruch nieszyfrowany jest odrzucany kodem HTTP 426). Opcjonalny przekaźnik push APNs (`push.multigravity.app`) jest bezstanowy i nie przechowuje baz danych ani logów wiadomości.
- **Czy mogę wypróbować Multigravity przed zainstalowaniem bramki na komputerze?**  
  Tak. Oficjalne wydania w **[iOS App Store](https://apps.apple.com/app/id6835508934)** i **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** zawierają niewymagający konfiguracji **tryb offline Demo Mode**, dzięki któremu jeszcze przed parowaniem możesz poznać interfejs czatu, karty zatwierdzeń, topologię Hive `/swarm`, przegląd planów Mermaid oraz panele limitów i Tokenów.

---

<a id="community-ecosystem"></a>
## 🧩 Ekosystem społeczności

Oprócz oficjalnej, lekkiej bramki CLI `mgy`, twórcy ze społeczności budują niezależne narzędzia towarzyszące open-source w oparciu o oficjalny [kontrakt CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (autor: [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Prezentacja #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Lekki klient GUI z ikoną w zasobniku systemowym dla oficjalnej bramki `mgy` (Tauri v2 + Rust + React). Korzysta bezpośrednio z oficjalnego pliku binarnego `mgy` i katalogu danych `~/.multigravity`, bez ingerencji w rdzeń bramki. Oferuje pracę w zasobniku (z automatycznym zwalnianiem WebView po zamknięciu okna), nadzór procesu bez okna konsoli z ochroną przed procesami osieroconymi, przejmowanie zewnętrznych instancji i usług w tle jednym kliknięciem, parowanie kodem QR w wysokiej rozdzielczości ze statusem na żywo, unieważnianie urządzeń online/offline, zanonimizowane logi na żywo, wizualną edycję dozwolonych kluczy `.env`, pobieranie `mgy` jednym kliknięciem (z weryfikacją SHA-256), akcelerację proxy/mirror oraz pełną lokalizację interfejsu i zasobnika w **20 językach** zgodną z `mgy` (w tym układ RTL dla arabskiego i hebrajskiego). Dostępne są pakiety dla **Windows (x64)** (instalator i wersja przenośna), **macOS (Apple Silicon)** (`.dmg`) oraz **Linux (x64)** (`.deb` i `.AppImage`).

> ℹ️ Powyższe projekty są rozwijane niezależnie przez społeczność i nie stanowią oficjalnych wydań tego repozytorium. Zgłoszenia błędów i propozycje funkcji kieruj bezpośrednio jako Issue w repozytorium odpowiedniego projektu.

---

<a id="telegram-group"></a>
## 💬 Społeczność i opinie

### ✈️ Grupa Telegram (Globalna · EN / PL / JP)

Dołącz do naszej oficjalnej grupy na Telegramie **[t.me/mgyapp](https://t.me/mgyapp)**, aby zgłaszać błędy, proponować funkcje, dyskutować i śledzić informacje o nowych wydaniach!

<a id="wechat-group"></a>
### 💬 Grupa użytkowników WeChat

Najpierw zeskanuj poniższy kod QR w WeChat, aby dodać kontakt do znajomych, i wpisz **`mgy`** w notatce do zaproszenia, aby otrzymać zaproszenie do **grupy użytkowników WeChat mgy**. Jeśli nie uda się dodać tego konta, rozwiń zapasowy kod QR poniżej:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Kod QR grupy WeChat Multigravity (wpisz mgy, aby dołączyć do grupy)" width="260" />
</p>

<details>
  <summary>Nie możesz dodać? Pokaż zapasowy kod QR WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Zapasowy kod QR WeChat Multigravity (wpisz mgy, aby dołączyć do grupy)" width="260" /><br/>
    <sub>Jeśli powyższego konta nie da się dodać, zeskanuj zapasowy kod QR i wpisz <b>mgy</b> w notatce.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Wsparcie i sponsoring

**Multigravity** jest w całości darmowy, open source, bez reklam i bez paywalli dla kluczowych funkcji. Jeśli oszczędza Twój czas w codziennej pracy, możesz postawić autorowi kawę w serwisie **Ko-fi** (PayPal / Visa / Mastercard, 0% prowizji platformy) lub **Afdian** (WeChat Pay / Alipay) — każda wpłata bezpośrednio pokrywa bieżące koszty infrastruktury:

- 🌐 **Globalna wieloregionowa pula Relay zero-knowledge (`mgy-relay`)** i transfer VPS
- 🔔 **Przekaźnik powiadomień push / APNs**, infrastruktura Cloudflare i utrzymanie oficjalnej domeny
- 🍎 **Roczne członkostwo Apple Developer Program** (do oficjalnej dystrybucji w iOS App Store i TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Wesprzyj Multigravity na Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Wesprzyj Multigravity na Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Podziękowania

Droga Multigravity od pierwszej iskry do pełnego wieloplatformowego towarzysza nie byłaby możliwa bez inspiracji, wsparcia społeczności i wkładu następujących partnerów:

- **[@k7airos](https://github.com/k7airos) (Akang · Założyciel społeczności Zaozao Jishi / 早早集市)**: Dziękujemy za zbudowanie i rozwijanie społeczności, w której we wrześniu 2026 roku narodził się pomysł Multigravity — od pierwszego prototypu i początkowego wydania open source po wczesne testy terenowe i dyskusje o zdalnym dostępie oraz tunelowaniu. Akang dostarczył również pierwszego społecznościowego pull requesta w tym repozytorium ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), naprawiając przełączanie awaryjne z sieci komórkowej na Tailscale/VPN na iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Wczesny kluczowy tester i sympatyk projektu, który wniósł kluczowe pomysły projektowe dotyczące szyfrowania E2EE powiadomień push oraz wielowęzłowego huba agregacji (`mgy hub`), a także dogłębne audyty architektury i granic bezpieczeństwa Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Wczesny kluczowy sympatyk i współtwórca (aktywnie zaangażowany od PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), autor licznych wnikliwych analiz rzeczywistych błędów międzyplatformowych ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) oraz kluczowych usprawnień stabilności i funkcji — w tym wyeliminowania opóźnień pisania w długich rozmowach na iOS, rozbudowy Post-Compact Rehydration o filtrowanie na poziomie projektu, przeglądarki i przełącznika Lifecycle Hooks w trybie tylko do odczytu oraz poprawek synchronizacji uprawnień powiadomień i „kart zombie” Live Activity na iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) i in.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Wczesny kluczowy tester i sympatyk, który pomagał diagnozować rzeczywiste przypadki brzegowe od listopada 2026 roku — naprawiając awarię zakładki Wtyczki na urządzeniach mobilnych i dodając obsługę indeksu kont SQLite w Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — a następnie wzmocnił niezawodność backendu w obszarze wyścigów danych Hub i migracji IP węzłów, sortowania sond Relay, spójności pamięci podręcznej panelu limitów, wykrywania nieaktywnych instancji w Inspectorze oraz rotacji logów w Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Kluczowy współtwórca open source odpowiedzialny za szeroko zakrojone usprawnienia w całym stosie, a szczególnie dopracowanie **UX i detali interakcji frontendu iOS** — w tym pełnoekranowego edytora w miejscu z efektem matowego szkła, wzmianek `@` świadomych pozycji kursora, ochrony przed przypadkowym zatrzymaniem po wysłaniu, poprawek przycisku przewijania na dół, nadpisywania uprawnień na rozmowę, leniwego tłumaczenia kroków i rozumowania po rozwinięciu, gestu 120 Hz odkrywającego znaczniki czasu i czas odpowiedzi AI, porządkowania rozmów metodą przeciągnij i upuść, zgodności z iOS 18+, optymalizacji renderowania `@Observable` oraz parametryzacji kompilacji samopodpisanych — a także znaczny wkład w wielourządzeniowy silnik Roaming Drafts, obsługę własnych API dla AI Assist, lokalizację Desktop/Web oraz wzmacnianie współbieżności, bezpieczeństwa i wydajności bramki Go.

Serdecznie dziękujemy także **[wszystkim współtwórcom open source](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**, którzy przesyłają Pull Requesty, zgłaszają błędy, ulepszają dokumentację i tłumaczenia lub dzielą się opiniami w społeczności — każdy wkład rozwija Multigravity.

---

## 📄 Licencja

Ten projekt jest udostępniany na [licencji MIT](LICENSE). Zgłoszenia Issue i Pull Requesty są mile widziane!
