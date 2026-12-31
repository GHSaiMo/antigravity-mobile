# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <b>Polski</b> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Pracuj z Antigravity także z dala od biurka.**

Multigravity to niezależna aplikacja dla Google Antigravity z otwartym kodem na licencji MIT. Sprawdzaj zmiany na telefonie, zatwierdzaj polecenia na ekranie blokady lub Apple Watch i śledź limity pięciogodzinne i tygodniowe w widżecie.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Wersja stabilna v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/pl.html) · [Zestaw medialny](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Nie masz jeszcze hosta? Wypróbuj tryb demonstracyjny offline w aplikacji.

<p align="center">
  <img src="images/pl/hero.jpg" alt="Multigravity — Natywny towarzysz mobilny dla Google Antigravity" width="760" />
</p>

## ⚡ Szybki start

**1.** Pozostaw komputer lub serwer online z otwartą aplikacją Antigravity i aktywną sesją. Na maszynie bez interfejsu graficznego uruchom serwer CLI. Sam interfejs interaktywny `agy` nie wystarczy. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Wybierz jeden sposób instalacji i pozostaw `mgy` na pierwszym planie. Jeżeli usługa już działa, przejdź do parowania.

- **Zainstaluj przez AI na PC (Zalecane)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Przeczytaj https://multigravity.app/install.md i zainstaluj Multigravity (mgy) jako usługę działającą w tle na tym komputerze, a następnie pokaż mi kod QR lub link parowania.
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

- Opcjonalnie · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Opcjonalnie · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Zeskanuj kod QR w aplikacji lub otwórz w przeglądarce adres podany przez bramę. Przy pierwszym uruchomieniu na pierwszym planie kod pojawi się, jeśli nie ma sparowanych urządzeń. Jeśli wygasł, nie widać go lub działa usługa, sprawdź `mgy service status` i uruchom `mgy pair` na hoście.

Otwórz rozmowę na właściwym hoście. Jeśli lista jest pusta, sprawdź obszar roboczy, konto i połączenie. Kod domyślnie działa raz przez 5 minut. Nie udostępniaj kodu QR ani linku.

> Parowanie nie wymaga hasła Google na telefonie. Sesje przez przekaźnik są szyfrowane od końca do końca między urządzeniem a Twoją bramą. [Bezpieczeństwo](SECURITY.md) · [Prywatność](PRIVACY.md)

## ✨ Najważniejsze funkcje

Multigravity łączy się z obszarem roboczym przez LAN, Tailscale, IPv6 lub własny przekaźnik. Oferuje terminal PTY, Git Commit / Push, dwukierunkową rozmowę głosową i Dynamic Island. Interfejs i powiadomienia obsługują 20 języków.

https://github.com/user-attachments/assets/cf27b112-5909-475d-9a91-ad13a531be84

<details>
<summary>Zrzuty ekranu</summary>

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

> Zrzuty ekranu · Demo Mode · Antigravity 2.39.0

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

</details>

<details>
<summary>Więcej funkcji</summary>

- **Dwustanowy Launchpad nowego czatu i synchronizacja modeli na konto**: płynnie przełączaj między Kompaktowym Fokusem a Rozszerzoną Eksploracją z przypiętymi poleceniami slash, szablonami promptów, skrótami workflow i synchronizacją między urządzeniami; synchronizuje **główny i zapasowy model dla każdego konta** na wszystkich urządzeniach.
- **Desktopowa karta planu kroków, offline KaTeX i pełnoekranowy edytor na żądanie**: natywne **Karty planu kroków**, rozwijane wiersze postępu `Working`, **niedestrukcyjny edytor pełnoekranowy na żądanie**, **tryby sortowania rozmów**, **wstrzymywanie auto-przewijania przy ręcznym przewijaniu**, **pełny konspekt tur, dyskowy cache końcowego okna** i strumieniowe dekodowanie trajektorii >64 MiB; podświetlanie składni ponad 180 języków, kontrastowy kod inline w trybie jasnym (`#D97706`), Diff kodu na poziomie słów, **offline rendering matematyki KaTeX (z `mhchem` i wbudowanymi czcionkami)**, autonaprawa Mermaid, **dwupoziomowy podgląd obrazów HD**, **interaktywne karty podglądu artefaktów HTML**, **MCP Apps (`ui://`) / Generative UI** z wstrzykniętym motywem oraz leniwy podgląd PDF.
- **Interaktywne karty decyzji, uprawnienia na rozmowę i podgląd Diff wysokiego ryzyka**: pełna obsługa pojedynczego i **wielokrotnego wyboru `ask_question`**, zatwierdzenia ryzykownych poleceń z nagłówkiem podsumowania i zwijanym podglądem Diff, **przypinanie zatwierdzeń w Agent Inbox**, zakresowe zgody na zapis, **nadpisywanie trybu uprawnień dla konkretnego czatu** (`Review` / `Auto` / `Turbo` przez cykliczne stuknięcie lub wysuwany selektor), cofanie uprawnień wtyczek i jedno-kliknięciowa autoryzacja niezaufanych przestrzeni roboczych.
- **Zatwierdzanie planów, wpuszczana szuflada `/btw`, multi-slash i archiwizacja**: uruchomienie jednym stuknięciem przez `Kontynuuj`, **archiwizacja rozmów**, rozgałęzianie Fork/Worktree, cofanie kodu i **wiele uporządkowanych poleceń `/slash`** w jednej wiadomości; przeprojektowana **wpuszczana szuflada gałęzi `/btw` z osią drzewa** i wstawianiem do głównego czatu jednym stuknięciem oraz podgląd pigułek `/skill`.
- **Dynamiczny cykl życia przepływów (`run_workflow`)**: szybki start z wbudowanych szablonów; przechwytywanie skryptów orkiestracji Python kartą zatwierdzenia bezpieczeństwa; wizualizacja na żywo potoków etapów, pogrupowane siatki równoległych podagentów z **faktycznie działającym modelem** każdego agenta, logi terminala i strukturalne artefakty JSON. Stuknięcie paska statusu działającego podagenta przenosi prosto do szczegółów.
- **Tablica Swarm i terminal na żywo**: desktopowej klasy tablica współpracy Swarm (`/swarm`) ze stronicowaniem, **zagnieżdżonymi listami Markdown i pływającym przyciskiem przewijania na dół** oraz **aktywnymi sesjami Swarm przypiętymi u góry z animowanymi odznakami pikselowych pszczół**; natywny strumień WebSocket terminala PTY, dynamiczne przełączanie serwerów MCP, CRUD dla pamięci agenta i sterowanie podagentami przeglądarki.
- **Automatyzacje zsynchronizowane z desktopem i Globalne centrum zadań**: twórz automatyzacje na wszystkich platformach przez **Utwórz za pomocą promptu** lub edytor cron (dymki promptów zaplanowanych zadań domyślnie zwinięte i rozwijane stuknięciem, lokalna kopia skanu offline i przycisk „Uruchom teraz”); monitoruj globalne zadania w tle z podglądem logów terminala na żywo.
- **Rozmowy głosowe na żywo, dyktowanie i lektor**: protokół głosowy full-duplex czasu rzeczywistego Antigravity na wszystkich platformach (na iOS ze sprzętową redukcją echa akustycznego / AEC); strumieniowe dyktowanie, odczyt audio odpowiedzi, napisy na żywo, naturalne przerywanie w trakcie rozmowy i regulowana prędkość odtwarzania.
- **Podział kontekstu na żywo, podsumowanie Tokenów i przepustowość**: górny pasek czatu pokazuje pierścienie zużycia kontekstu na żywo, **szczegółową inspekcję kontekstu z klikalnymi skokami do 3 najbardziej kosztownych kroków**, podsumowanie Tokenów sesji, wskazówki progu kompakcji i wskaźniki `TTFT / TPS`, uzupełnione automatycznymi kartami ratunkowymi `/compact` jednym stuknięciem blisko limitu.
- **Pełen zestaw widżetów Limitów i Aktywnych czatów + Live Activity w CarPlay (iOS)**: kompletny pakiet WidgetKit obejmujący `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) oraz **`AgentStatusWidget` (Aktywne czaty `Small`–`Large`)** na iPhonie, iPadzie, w trybie StandBy, widżetach CarPlay iOS 26 i na pulpicie macOS — z aktualnymi saldami 5h/7d, odliczaniem resetu, odświeżaniem jednym stuknięciem i statusem wielu sesji; panel CarPlay oraz Stos inteligentny Apple Watch wyświetlają dodatkowo wysokokontrastowe dwuwierszowe kroki na żywo i alerty zatwierdzeń.
- **Zarządzanie kodem i przestrzeniami roboczymi**: filtrowanie projektów/czatów w locie na liście głównej, tworzenie lokalnych przestrzeni roboczych, **przeprojektowane klonowanie repozytoriów GitHub z lokalnym wyborem katalogu, `mkdir`, asynchronicznym postępem i automatyczną rejestracją**, błyskawiczne wyszukiwanie pełnotekstowe we wszystkich rozmowach (SQLite FTS5), eksport Markdown, podgląd Diff w `Zmiany`, buforowany szybki `git status` + natywny `Commit & Push` oraz zarządzanie gałęziami Git. Lista czatów i dymki automatycznie wyświetlają **pigułki statusu PR GitHub na żywo z oknem szczegółów**, obok poleceń `/slash`, przewodnika wskazówek i gestów oraz paneli kondycji MCP / Skill.
- **Kursor między urządzeniami i akcesoria fizyczne**: silnik Follow-Me inteligentnie koordynuje aktywne sesje między komputerem a telefonem. Integracja sprzętowa w `integrations/yoooclaw/` pozwala noszonym przyciskom push-to-talk kierować głos prosto do aktywnej sesji.

</details>

## 📊 Multigravity: Widżety Limitów Google Antigravity dla iOS i Androida (5h i Tygodniowy)

Multigravity udostępnia natywne **widżety ekranu głównego i ekranu blokady** na **iOS** (`WidgetKit`: ekran blokady, StandBy, iPad, CarPlay oraz komplikacje Apple Watch) i **Android**:

- **Podgląd limitów 5h i tygodniowych na żywo:** Sprawdzaj pozostały procent pul Gemini i Claude, odliczanie do resetu oraz tempo zużycia bez otwierania aplikacji.
- **Proaktywne powiadomienia push:** Otrzymuj po polsku alerty o niskim limicie (`≤20%` / `≤5%`) i wcześniejszych resetach.
- **Model local-first:** W domyślnym użyciu brama `mgy` łączy się bezpośrednio z lokalnym Antigravity na Twoim komputerze przez LAN, Tailscale, IPv6 lub przekaźnik z szyfrowaniem end-to-end (`mgy-e2ee-v1`) — bez logowania Google na telefonie. [Przewodnik po Widżetach Limitów](https://multigravity.app/pl-quota-widget.html) · [Bezpieczeństwo i E2EE](https://multigravity.app/pl-security.html)

## 🔔 Multigravity: Zatwierdzanie z Ekranu Blokady i Dynamic Island + Google Antigravity `/swarm`

Monitoruj wieloagentowe zadania `/swarm` Google Antigravity i zatwierdzaj polecenia terminala z **iPhone’a, iPada, Apple Watcha i Androida** bez pulpitu zdalnego (VNC/RDP) ani mobilnego SSH/tmux:

- **Zatwierdzanie jednym stuknięciem z ekranu blokady, Dynamic Island i Apple Watcha:** Powiadomienia APNs/FCM docierają również w tle — przejrzyj polecenie oraz diff i zatwierdź lub odrzuć bez zrywania sesji.
- **Natywna mapa `/swarm` (widok dwupanelowy na iPadzie):** Sprawdzaj koordynatora, status równoległych workerów oraz rzeczywiste etykiety modeli i przechodź jednym stuknięciem do wybranego wątku.
- **Ciągłość pracy zdalnej:** Host Sleep Guard blokuje uśpienie komputera podczas aktywnych zadań, a szyfrowany przekaźnik `mgy-e2ee-v1` utrzymuje połączenie między Wi-Fi a siecią komórkową. [Przewodnik `/swarm` i Zatwierdzania](https://multigravity.app/pl-swarm-mobile.html) · [Oficjalna Aplikacja vs Multigravity](https://multigravity.app/pl-mobile-guide.html)

## ❓ FAQ

**Czy mogę wyłączyć komputer?**

Lokalny obszar roboczy wymaga hosta online. Google Remote Agents mogą działać w chmurze po wyłączeniu komputera. Google Remote Control łączy się z hostem online przez szyfrowane WebRTC bezpośrednio lub przez przekaźnik. [Remote Control](https://antigravity.google/docs/remote-control/)

**Czy muszę logować się do Google na telefonie?**

Sparuj urządzenie ze swoją bramą. Opcjonalne przełączanie kont może odczytać lokalne dane OAuth, odświeżyć je przez Google i ponownie uruchomić Antigravity. Żądania może przetwarzać wybrany dostawca modelu.

Przy włączonych powiadomieniach przekaźnik krótko przetwarza treść przed dostarczeniem przez Apple lub Google. Ścisłe ukrywanie treści jest domyślnie wyłączone. Ustaw `MGY_PUSH_REDACT=1` lub wyłącz powiadomienia. Zewnętrzne usługi AI i webhooki otrzymują dane zgodnie z konfiguracją. [Bezpieczeństwo](SECURITY.md) · [Prywatność](PRIVACY.md)

**Dlaczego poza domem nie mogę wysłać pliku 100 MiB?**

Przy połączeniu bezpośrednim domyślny limit to 200 MiB na plik i można go zmienić. Przez przekaźnik obowiązuje niższa z wartości — 64 MiB lub ustawiony limit. Aplikacja, typ pliku i usługa docelowa mogą mieć dodatkowe ograniczenia.

**Której wersji używać?**

Na co dzień wybierz wersję stabilną. Pliki testowe znajdziesz na stronie Beta. Na iOS użyj TestFlight. Dostępne kompilacje zależą od grupy. [Wersja stabilna](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Samodzielne podpisanie jest możliwe tylko wtedy, gdy w sekcji Assets wydania Beta widnieje `*-unsigned.ipa`. Takie kompilacje nie obsługują oficjalnych powiadomień APNs ani zdalnych aktualizacji Aktywności na żywo.
- **Android** · Wersja Google Play korzysta z aktualizacji sklepu, systemowego wyboru zdjęć i standardowych powiadomień FCM. Direct ma aktualizacje i wybór zdjęć w aplikacji oraz usługę pierwszoplanową dataSync. Beta APK należy do Direct. Pakiety są oddzielne. Aktualizacja wymaga tego samego kanału, zgodnego podpisu i dozwolonego kodu wersji. Direct v1.2.6 i starsze mają inny podpis. Zrób kopię zapasową przed jednorazowym odinstalowaniem i ponowną instalacją.
- **Beta** · Wstępne uruchomienie pięciogodzinnego okna jest domyślnie wyłączone. Po włączeniu wysyła żądanie, które może zużyć część limitu.

## Oficjalne Google Antigravity Mobile i Remote Control vs Multigravity

Porównanie aplikacji natywnych. Dostęp zależy również od sieci, regionu sklepu i zasad organizacji. · 2026-12-26

| Kryterium | Google Antigravity Mobile (Oficjalna) | Multigravity (Darmowa · MIT Natywna) |
| :--- | :--- | :--- |
| **Platformy i OS** | iOS / iPadOS 26+ · Android 14+ (telefony, składane, tablety; język urządzenia) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 języków) |
| **Zdalne sterowanie i zatwierdzanie** | Zatwierdzanie, odpowiedzi z powiadomień Android, diff, podgląd localhost, dyktowanie i Swarm; chmurowe Remote Agents przy wyłączonym PC | Zatwierdzanie jednym stuknięciem z ekranu blokady i Dynamic Island (APNs / FCM), Apple Watch, diff, localhost i `/swarm` Hive |
| **Limity i narzędzia lokalne** | [Przegląd Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widżety limitów 5h/tygodniowych (aktywne konto lokalnie, zapasowe na żądanie, automatyczne przełączanie domyślnie wyłączone), wysyłka zaplanowana, PTY, Git Commit / Push i Live Voice |
| **Połączenie i regiony** | Google Cloud / szyfrowany WebRTC; ograniczenia w EOG, Wielkiej Brytanii i Szwajcarii; brak Gemini Enterprise | Lokalna bramka `mgy` przez LAN, Tailscale, IPv6 lub przekaźnik `mgy-e2ee-v1` / własny; działa w EOG, Wielkiej Brytanii, Szwajcarii i Enterprise ([Pełne porównanie](https://multigravity.app/pl-mobile-guide.html)) |

Aplikacje natywne Google mają ograniczenia w EOG, Wielkiej Brytanii i Szwajcarii. Gemini Enterprise nie jest obsługiwany na urządzeniach mobilnych. Uprawnione konta Gemini Team i Workspace rozliczane za użycie mogą wymagać zgody administratora. Wersja WWW ma osobne warunki. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Polecenia CLI i konfiguracja

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Wersja stabilna · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Instalacja i diagnostyka](docs/installation_and_testing_guide_pl.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Przy samodzielnej instalacji `mgy update` szuka nowszej wersji stabilnej, a `mgy update --beta` testowej. Nowsza Beta nie wraca automatycznie do starszej wersji. Poczekaj na kolejne wydanie stabilne lub przed ręcznym powrotem zrób kopię i sprawdź zgodność. Dla Homebrew użyj `brew upgrade mgy`, a dla WinGet `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Przegląd architektury</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Domyślny przekaźnik nie wymaga ręcznej konfiguracji cloudflared. Instalator może pobrać go jako rozwiązanie zapasowe.

```bash
mgy service install  # Rejestruje natywną usługę autostartu w tle (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Sprawdza status i logi demona (obsługuje start / stop / restart / logs -f / uninstall)
mgy pair             # Generuje nowy kod QR parowania (obsługuje -copy / -uri / -hub dla 6-znakowego kodu Hub)
mgy hub              # Uruchamia wielohostowy Hub (automatycznie skanuje hosty mgy w LAN; obsługuje -headless)
mgy hub pair <name>  # Paruje wykryty host mgy w LAN 6-znakowym kodem potwierdzenia
mgy cockpit          # Konfiguruje usługę raportowania Cockpit i jej token dostępu
mgy cloudflare       # Konfiguruje tunel Cloudflare (alias: mgy cf)
mgy list             # Wyświetla listę sparowanych urządzeń
mgy help             # Wyświetla pełną listę poleceń i opcji uruchamiania
```

- **Domyślna ścieżka konfiguracji**: `~/.multigravity/.env` (automatycznie migruje starszy katalog `~/.antigravity-mobile/`).
- **Zaawansowana dokumentacja**: Przejrzyj [Centrum dokumentacji](docs/README.md) — w tym [Przewodnik integracji i diagnostyki Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Przewodnik własnego Relay (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Przewodnik IPv6 Direct](docs/ipv6_direct_guide_en.md), [Przewodnik wielohostowego Hub](docs/hub_guide_en.md), [Przewodnik instalacji i eksploatacji](docs/installation_and_testing_guide_pl.md), [Przewodnik budowania iOS](docs/ios_build_guide_en.md) oraz [Notatki integracji RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Odinstalowanie</summary>

> **Odinstalowanie** · Aby usunąć tylko usługę autostartu, użyj `mgy service uninstall`. Procesy pierwszoplanowe zatrzymaj osobno. Domyślnie skrypty usuwają ustawienia i parowania oraz mogą zatrzymać inne tunele cloudflared. Pobierz i sprawdź skrypt. Przykłady zachowują ustawienia i cloudflared. Dla Homebrew użyj `brew uninstall mgy`, a dla WinGet `winget uninstall GHSaiMo.Multigravity`.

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

## Kompilacja i współtworzenie

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Bezpieczeństwo](SECURITY.md) · [Prywatność](PRIVACY.md)

Użyj odpowiednich narzędzi Go lub włącz automatyczny wybór. `make test` sprawdza cmd i internal, a `go test ./...` także web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Zestaw medialny](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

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

### ✈️ Grupa Telegram (Globalna)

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
