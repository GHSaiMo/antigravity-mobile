# Przewodnik instalacji, testowania i eksploatacji Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | **Polski** | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Ten przewodnik obejmuje pełny cykl życia bramki desktopowej/serwerowej **Multigravity (`mgy`)** (bieżące wydanie stabilne: **`v1.4.0`**) w systemach **macOS, Linux i Windows** — od instalacji jednym poleceniem i samoaktualizacji, przez strukturę konfiguracji, lokalną weryfikację i usługi w tle, po całkowite odinstalowanie i rozwiązywanie problemów.

---

## Spis treści

1. [Instalacja jednym poleceniem, samoaktualizacja i zasada działania](#1-instalacja-jednym-poleceniem-samoaktualizacja-i-zasada-działania)
2. [Struktura konfiguracji i katalogu danych](#2-struktura-konfiguracji-i-katalogu-danych)
3. [Scenariusze lokalnej weryfikacji i testów](#3-scenariusze-lokalnej-weryfikacji-i-testów)
4. [Całkowite odinstalowanie](#4-całkowite-odinstalowanie)
5. [Oficjalna matryca plików wydania](#5-oficjalna-matryca-plików-wydania)
6. [Najczęstsze pytania (FAQ) i rozwiązywanie problemów](#6-najczęstsze-pytania-faq-i-rozwiązywanie-problemów)

---

## 1. Instalacja jednym poleceniem, samoaktualizacja i zasada działania

### 1.1 Zalecane polecenia instalacji

Język skryptu instalacyjnego: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Pozostaw komputer lub serwer online z otwartą aplikacją Antigravity i aktywną sesją. Na maszynie bez interfejsu graficznego uruchom serwer CLI. Sam interfejs interaktywny `agy` nie wystarczy. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Zainstaluj przez AI na PC (Zalecane)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Przeczytaj https://multigravity.app/install.md i zainstaluj Multigravity (mgy) jako usługę działającą w tle na tym komputerze, a następnie pokaż mi kod QR lub link parowania.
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

#### 📦 Menedżery pakietów (Opcjonalnie)

- Opcjonalnie · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Opcjonalnie · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Na co dzień wybierz wersję stabilną. Pliki testowe znajdziesz na stronie Beta. Na iOS użyj TestFlight. Dostępne kompilacje zależą od grupy.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Samoaktualizacja istniejących instalacji

Przy samodzielnej instalacji `mgy update` szuka nowszej wersji stabilnej, a `mgy update --beta` testowej. Nowsza Beta nie wraca automatycznie do starszej wersji. Poczekaj na kolejne wydanie stabilne lub przed ręcznym powrotem zrób kopię i sprawdź zgodność. Dla Homebrew użyj `brew upgrade mgy`, a dla WinGet `winget upgrade GHSaiMo.Multigravity`.

Przed przywróceniem starszej wersji wykonaj kopię zapasową konfiguracji. Przejrzyj docelowe wydanie i sprawdź zgodność. W poleceniu `mgy update <tag>` podawaj istniejący tag wyłącznie w przypadku samodzielnych instalacji. Dla Homebrew użyj `brew uninstall mgy`, a dla WinGet `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Kompilacja i instalacja ze źródeł (wymaga Go 1.26.9)

Użyj odpowiednich narzędzi Go lub włącz automatyczny wybór. `make test` sprawdza cmd i internal, a `go test ./...` także web. [go.mod](../go.mod)

Na czystym pobraniu wybranego tagu pobierz numer wersji bezpośrednio z Git. Dla commitów bez tagu używaj kompilacji deweloperskiej. Poniższe polecenia zapisują lokalny plik binarny bez nadpisywania zainstalowanej bramki.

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
# Kompilacja deweloperska
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Architektura instalatora

```mermaid
flowchart TD
    Start(["Start instalacji"]) --> CheckOS{"Wykryj system i architekturę CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Sprawdź lokalne proxy i sieć"]
    DetectProxy --> Download["Pobierz binarny plik dla architektury i zweryfikuj"]
    Download -- Przekroczenie czasu lub błąd --> FallbackMirror["Automatyczne przełączenie na mirror / wersję Universal"]

    Download & FallbackMirror --> Extract["Zainstaluj w ~/.local/bin/mgy"]
    Extract --> Security{"Konfiguracja zabezpieczeń systemu"}
    Security -- macOS --> Codesign["Usuń kwarantannę xattr + podpis ad-hoc"]
    Security -- Windows --> WinApps["Dodaj do zmiennej PATH użytkownika"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Zainicjuj ~/.multigravity/.env"]
    CheckEnv --> Done(["Instalacja zakończona"])
```

---

## 2. Struktura konfiguracji i katalogu danych

Cała konfiguracja bramki, poświadczenia i logi znajdują się w `~/.multigravity/` (w systemie Windows: `%USERPROFILE%\.multigravity\`; starszy katalog `~/.antigravity-mobile/` jest migrowany automatycznie):

| Ścieżka | Przeznaczenie | Uprawnienia |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Zunifikowany plik binarny bramki (z wbudowanymi zasobami Web/PWA) | `0755` |
| `~/.multigravity/.env` | Globalna konfiguracja zmiennych środowiskowych | `0600` |
| `~/.multigravity/admin_token` | Tajny token administratora (generowany automatycznie przy pierwszym uruchomieniu) | `0600` |
| `~/.multigravity/auth_salt` | Sól kryptograficzna dla skrótów tokenów sparowanych urządzeń | `0600` |
| `~/.multigravity/auth_store.json` | Rejestr autoryzowanych urządzeń (nazwa, klucz E2EE, język, aktywność) | `0600` |
| `~/.multigravity/hub_*.json` | Stan i autoryzacje wielohostowego `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Rotowane logi demona (`service.log`) | `0755` |

### Główne zmienne środowiskowe (`~/.multigravity/.env`)

| Zmienna | Domyślna | Opis |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Główny port nasłuchu HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Adres powiązania (puste = wszystkie interfejsy IPv4; `127.0.0.1` = tylko pętla lokalna) |
| `MGY_LANG` | auto | Język CLI i logów (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Włącza zdalny publiczny przekaźnik (`0` wyłącza chmurowy przekaźnik dla sieci LAN/połączeń bezpośrednich) |
| `APNS_ENABLED` | `1` | Włącza natywne powiadomienia push APNs dla iOS oraz zdalne aktualizacje Live Activity |
| `MGY_PUSH_REDACT` | `0` | Ustaw `1`, aby ukrywać tytuły, polecenia i ścieżki w treści powiadomień push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Ustaw `1`, aby pokazywać tytuł rozmowy, podtytuł z liczbą kroków i oczyszczony podgląd końcowej odpowiedzi agenta w powiadomieniach o zakończeniu zadania (wyłączone, gdy aktywne jest `MGY_PUSH_REDACT=1`) |
| `MGY_PREVENT_SLEEP` | `1` | Zapobiega uśpieniu bezczynnego hosta w trakcie zadania (pozwala na wygaszenie ekranu; zwalnia po 2 min bezczynności) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Włącza nasłuch w podwójnym stosie IPv4/IPv6 (zob. [Przewodnik IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | puste / `58943` | Łańcuch certyfikatu HTTPS bramki, klucz prywatny i dedykowany port TLS |
| `MGY_CUSTOM_RELAY_*` | puste | Ustawienia własnego przekaźnika zero-knowledge (zob. [Przewodnik BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Poziom szczegółowości logów (`debug` / `info` / `warn` / `error`) |

---

## 3. Scenariusze lokalnej weryfikacji i testów

### Scenariusz 1: Czysta instalacja z sieci i sprawdzenie wersji

Uruchamiaj poniższe polecenia pojedynczo w miarę potrzeb. Przed zainstalowaniem usługi zatrzymaj instancję działającą na pierwszym planie. Do testu czystej instalacji użyj tymczasowego konta użytkownika lub maszyny wirtualnej.

```bash
mgy version
mgy service status
```

[Wersja stabilna · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Scenariusz 2: Pierwsze uruchomienie na czysto

Wybierz jeden sposób instalacji i pozostaw `mgy` na pierwszym planie. Jeżeli usługa już działa, przejdź do parowania. Domyślny przekaźnik nie wymaga ręcznej konfiguracji cloudflared. Instalator może pobrać go jako rozwiązanie zapasowe.

Zeskanuj kod QR w aplikacji lub otwórz w przeglądarce adres podany przez bramę. Przy pierwszym uruchomieniu na pierwszym planie kod pojawi się, jeśli nie ma sparowanych urządzeń. Jeśli wygasł, nie widać go lub działa usługa, sprawdź `mgy service status` i uruchom `mgy pair` na hoście.

Otwórz rozmowę na właściwym hoście. Jeśli lista jest pusta, sprawdź obszar roboczy, konto i połączenie. Kod domyślnie działa raz przez 5 minut. Nie udostępniaj kodu QR ani linku.

Parowanie nie wymaga hasła Google na telefonie. Sesje przez przekaźnik są szyfrowane od końca do końca między urządzeniem a Twoją bramą. Sparuj urządzenie ze swoją bramą. Opcjonalne przełączanie kont może odczytać lokalne dane OAuth, odświeżyć je przez Google i ponownie uruchomić Antigravity. Żądania może przetwarzać wybrany dostawca modelu. [Prywatność](../PRIVACY.md) · [Bezpieczeństwo](../SECURITY.md)

### Scenariusz 3: Test sieci komórkowej 5G i desktopowego panelu roboczego PC
1. **Test mobilnej sieci komórkowej**: Wyłącz Wi-Fi na telefonie (użyj 5G/4G), zeskanuj kod QR w Multigravity i sprawdź, czy wskaźnik zdalnego przekaźnika E2EE świeci na zielono w **Ustawienia → Sieć**;
2. **Test przeglądarki na PC**: Otwórz `https://<8hex>.multigravity.app` w dowolnej przeglądarce na komputerze i wpisz 6-znakowy kod parowania, aby uzyskać dostęp do pełnego szyfrowanego **Desktop Workbench (bez PWA)** (dopisz `/?view=pwa`, aby podejrzeć mobilny widok PWA);
3. **Kontrola degradacji do tekstu jawnego**: Sprawdź, czy nieszyfrowane żądania kierowane na punkty końcowe przekaźnika są odrzucane (`HTTP 426`).

### Scenariusz 4: Kluczowe polecenia CLI i usługa autostartu w tle

Uruchamiaj poniższe polecenia pojedynczo w miarę potrzeb. Przed zainstalowaniem usługi zatrzymaj instancję działającą na pierwszym planie. Do testu czystej instalacji użyj tymczasowego konta użytkownika lub maszyny wirtualnej.

- `mgy pair` · Generuje nowy 5-minutowy kod QR oraz 6-znakowy kod (dodaj `-hub` dla kodu Hub)
- `mgy list` · Wyświetla listę sparowanych urządzeń mobilnych i przeglądarek
- `mgy cockpit` · Konfiguruje raportowanie limitów Cockpit i politykę odświeżania niskiego ryzyka
- `mgy hub scan` · Wyszukuje hosty `mgy` w sieci LAN do agregacji w wielohostowym Hubie
- `mgy service install` · Rejestruje i uruchamia usługę działającą w tle
- `mgy service status` · Sprawdza stan usługi oraz lokalną sondę kondycji
- `mgy service logs -f` · Śledzi na żywo plik `~/.multigravity/logs/service.log`
- `mgy service restart` · Ponownie uruchamia usługę po aktualizacji lub edycji `.env`
- `mgy service uninstall` · Zatrzymuje i usuwa usługę w tle

---

## 4. Całkowite odinstalowanie

> **Odinstalowanie** · Aby usunąć tylko usługę autostartu, użyj `mgy service uninstall`. Procesy pierwszoplanowe zatrzymaj osobno. Domyślnie skrypty usuwają ustawienia i parowania oraz mogą zatrzymać inne tunele cloudflared. Pobierz i sprawdź skrypt. Przykłady zachowują ustawienia i cloudflared. Dla Homebrew użyj `brew uninstall mgy`, a dla WinGet `winget uninstall GHSaiMo.Multigravity`.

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

Aby usunąć również ustawienia i sparowania, pomiń obie flagi zachowywania dopiero po wykonaniu kopii zapasowej i sprawdzeniu pozostałych tuneli. Zachowanie samego silnika może nie zachować kopii umieszczonej wewnątrz katalogu konfiguracji.

Przed przywróceniem starszej wersji wykonaj kopię zapasową konfiguracji. Przejrzyj docelowe wydanie i sprawdź zgodność. W poleceniu `mgy update <tag>` podawaj istniejący tag wyłącznie w przypadku samodzielnych instalacji. Dla Homebrew użyj `brew uninstall mgy`, a dla WinGet `winget uninstall GHSaiMo.Multigravity`.

### Sprzątanie zmiennej PATH powłoki (Opcjonalnie)
Edytuj `~/.zshrc` lub `~/.bashrc` i usuń wiersze `# Multigravity CLI PATH` oraz `export PATH="$HOME/.local/bin:$PATH"`, jeśli żadne inne narzędzia nie korzystają z `~/.local/bin`.

---

## 5. Oficjalna matryca plików wydania

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Samodzielne podpisanie jest możliwe tylko wtedy, gdy w sekcji Assets wydania Beta widnieje `*-unsigned.ipa`. Takie kompilacje nie obsługują oficjalnych powiadomień APNs ani zdalnych aktualizacji Aktywności na żywo. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Wersja Google Play korzysta z aktualizacji sklepu, systemowego wyboru zdjęć i standardowych powiadomień FCM. Direct ma aktualizacje i wybór zdjęć w aplikacji oraz usługę pierwszoplanową dataSync. Beta APK należy do Direct. Pakiety są oddzielne. Aktualizacja wymaga tego samego kanału, zgodnego podpisu i dozwolonego kodu wersji. Direct v1.2.6 i starsze mają inny podpis. Zrób kopię zapasową przed jednorazowym odinstalowaniem i ponowną instalacją.

| Plik | Platforma docelowa | Uwagi |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Wydanie Direct APK podpisane prywatnym kluczem wydania (obsługa aktualizacji w aplikacji z SHA-256 i Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Plik binarny dla jednej architektury |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Plik binarny dla jednej architektury |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Połączony plik binarny fat arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Obsługa komputerów, NAS i serwerów headless |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Zawiera `mgy.exe` (nieprzetestowana wersja Windows ARM64 jest celowo wykluczona) |

---

## 6. Najczęstsze pytania (FAQ) i rozwiązywanie problemów

Pobieraj skrypty z repozytorium projektu. Jeśli GitHub jest niedostępny, pobierz archiwum wydania przez zaufane połączenie i porównaj jego sumę SHA-256 z oficjalnymi sumami kontrolnymi. Suma kontrolna pliku binarnego nie potwierdza autentyczności skryptu pobranego z zewnętrznego mirrora. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### P1: `mgy: command not found` tuż po instalacji?
Otwórz nową kartę terminala lub przeładuj profil powłoki (`source ~/.zshrc` albo `source ~/.bashrc`).

### P2: `bind: address already in use` na porcie `58900`?
Działa już inna instancja `mgy` (często `mgy service`). Sprawdź to poleceniem `mgy service status` lub `lsof -i :58900` i przed uruchomieniem na pierwszym planie wykonaj `mgy service stop`.

### P3: Ostrzeżenie macOS Gatekeeper lub odmowa dostępu w Linux po ręcznym skopiowaniu?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### P4: Parowanie kodem QR przekracza limit czasu lub sieć komórkowa 5G nie może się połączyć?
1. **Ta sama sieć Wi-Fi**: Upewnij się, że izolacja klientów AP w routerze jest wyłączona, a w macOS przyznano uprawnienie Sieć lokalna;
2. **Sieć komórkowa 5G**: Sprawdź, czy `mgy` działa i wyświetla Twoją stałą subdomenę (`https://<8hex>.multigravity.app`) bez ustawionego `CF_TUNNEL_ENABLED=0`;
3. **Własne trasy zdalne**: Zobacz [Przewodnik własnego Relay (BYO-Relay)](self_hosted_relay_guide_en.md) lub [Przewodnik IPv6 Direct](ipv6_direct_guide_en.md).
