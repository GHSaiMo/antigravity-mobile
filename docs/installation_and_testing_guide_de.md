# Multigravity (`mgy`) Installations-, Test- und Betriebshandbuch

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | **Deutsch** | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Dieses Handbuch deckt den gesamten Lebenszyklus des Desktop-/Server-Gateways **Multigravity (`mgy`)** (aktuelle stabile Version: **`v1.4.0`**) unter **macOS, Linux und Windows** ab — einschließlich Einzeiler-Installation und Selbst-Updates, Konfigurationsstruktur, lokaler Testabläufe, Hintergrunddienste, sauberer Deinstallation und Fehlerbehebung.

---

## Inhaltsverzeichnis

1. [Einzeilige Installation, Selbst-Updates und Funktionsweise](#1-einzeilige-installation-selbst-updates-und-funktionsweise)
2. [Struktur von Konfiguration und Datenverzeichnis](#2-struktur-von-konfiguration-und-datenverzeichnis)
3. [Leitfaden für lokale Verifizierung und Tests](#3-leitfaden-für-lokale-verifizierung-und-tests)
4. [Vollständige Deinstallation](#4-vollständige-deinstallation)
5. [Offizielle Release-Asset-Matrix](#5-offizielle-release-asset-matrix)
6. [FAQ und Fehlerbehebung](#6-faq-und-fehlerbehebung)

---

## 1. Einzeilige Installation, Selbst-Updates und Funktionsweise

### 1.1 Empfohlene Installationsbefehle

Installationsskript-Sprachen: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Lassen Sie den Rechner oder Server online und die Antigravity-Desktop-App mit angemeldetem Konto geöffnet. Starten Sie auf Rechnern ohne grafische Oberfläche den CLI-Server. Die interaktive Oberfläche von `agy` allein genügt nicht. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Desktop-KI installieren lassen (Empfohlen)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Lies https://multigravity.app/install.md und installiere Multigravity (mgy) als Hintergrunddienst auf diesem Computer, dann zeige mir den QR-Code oder Kopplungslink.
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

#### 📦 Paketmanager (Optional)

- Optional · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Optional · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Verwenden Sie im Alltag die stabile Version. Die verfügbaren Testdateien finden Sie auf der Beta-Seite. Für iOS empfiehlt sich TestFlight. Die Verfügbarkeit hängt von der Gruppe ab.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Selbst-Update bestehender Installationen

Bei eigenständiger Installation sucht `mgy update` eine neuere stabile Version und `mgy update --beta` eine Beta. Ein automatisches Downgrade findet nicht statt. Warten Sie auf eine neuere stabile Version oder prüfen Sie vor dem manuellen Wechsel Sicherung und Kompatibilität. Bei Homebrew nutzen Sie `brew upgrade mgy`, bei WinGet `winget upgrade GHSaiMo.Multigravity`.

Sichern Sie die Konfiguration vor einem Rollback. Prüfen Sie das Ziel-Release und dessen Kompatibilität. Ersetzen Sie `<tag>` in `mgy update <tag>` nur bei eigenständigen Installationen durch ein vorhandenes Tag. Bei Homebrew nutzen Sie `brew uninstall mgy`, bei WinGet `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Aus dem Quellcode bauen und installieren (erfordert Go 1.26.9)

Nutzen Sie die passende Go-Toolchain oder die automatische Auswahl. `make test` prüft cmd und internal, `go test ./...` zusätzlich web. [go.mod](../go.mod)

Leiten Sie auf einem sauberen Checkout des gewünschten Tags die Version aus Git ab. Nutzen Sie für ungetaggte Commits einen Entwicklungs-Build. Diese Befehle erzeugen eine lokale Binärdatei, ohne das installierte Gateway zu überschreiben.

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
# Entwicklung
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Installationsarchitektur

```mermaid
flowchart TD
    Start(["Installation starten"]) --> CheckOS{"Betriebssystem & CPU-Architektur erkennen"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Lokalen Proxy & Netzwerk prüfen"]
    DetectProxy --> Download["Einzelarchitektur-Binary laden & prüfen"]
    Download -- Zeitüberschreitung / Fehler --> FallbackMirror["Automatischer Fallback auf Mirror / Universal-Binary"]

    Download & FallbackMirror --> Extract["Nach ~/.local/bin/mgy installieren"]
    Extract --> Security{"Plattform-Sicherheit einrichten"}
    Security -- macOS --> Codesign["xattr-Quarantäne entfernen + Ad-hoc-Codesign"]
    Security -- Windows --> WinApps["Benutzer-PATH registrieren"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["~/.multigravity/.env initialisieren"]
    CheckEnv --> Done(["Installation abgeschlossen"])
```

---

## 2. Struktur von Konfiguration und Datenverzeichnis

Sämtliche Gateway-Konfigurationen, Zugangsdaten und Protokolle liegen unter `~/.multigravity/` (unter Windows `%USERPROFILE%\.multigravity\`; ältere `~/.antigravity-mobile/`-Verzeichnisse werden automatisch migriert):

| Pfad | Zweck | Rechte |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Einheitliche Gateway-Binärdatei (mit eingebetteten Web-/PWA-Assets) | `0755` |
| `~/.multigravity/.env` | Globale Umgebungskonfiguration | `0600` |
| `~/.multigravity/admin_token` | Geheimer Admin-Token (beim ersten Start automatisch erzeugt) | `0600` |
| `~/.multigravity/auth_salt` | Gesalzener Hash-Schlüssel für gekoppelte Geräte-Tokens | `0600` |
| `~/.multigravity/auth_store.json` | Verzeichnis autorisierter Geräte (Name, E2EE-Schlüssel, Sprache, Aktivität) | `0600` |
| `~/.multigravity/hub_*.json` | Multi-Host-Status und Autorisierungen für `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Rotierende Hintergrunddienst-Protokolle (`service.log`) | `0755` |

### Zentrale Umgebungsvariablen (`~/.multigravity/.env`)

| Variable | Standard | Beschreibung |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Primärer HTTP-/WebSocket-Lauschport |
| `MULTIGRAVITY_HOST` | `""` | Bind-Adresse (leer = alle IPv4-Schnittstellen; `127.0.0.1` = nur Loopback) |
| `MGY_LANG` | auto | CLI- und Protokollsprache (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Öffentliches Fern-Relay aktivieren (`0` deaktiviert das Cloud-Relay für reine LAN-/Direktverbindungen) |
| `APNS_ENABLED` | `1` | Natives iOS-APNs-Push und Fernaktualisierungen für Live-Aktivitäten aktivieren |
| `MGY_PUSH_REDACT` | `0` | Auf `1` setzen, um Titel, Befehle und Pfade aus Push-Nutzdaten zu entfernen |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Auf `1` setzen, um bei Abschluss-Pushs Gesprächstitel, Schrittzähler-Untertitel und bereinigte Vorschau der letzten Agent-Antwort anzuzeigen (bei aktivem `MGY_PUSH_REDACT=1` unterdrückt) |
| `MGY_PREVENT_SLEEP` | `1` | Verhindert Ruhezustand während laufender Aufgaben (Bildschirm-Ruhezustand bleibt erlaubt; gibt nach 2 Min. Leerlauf wieder frei) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Dual-Stack-Lauschen für IPv4/IPv6 aktivieren (siehe [IPv6-Direct-Leitfaden](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | leer / `58943` | Native HTTPS-Zertifikatskette des Gateways, privater Schlüssel und eigener TLS-Port |
| `MGY_CUSTOM_RELAY_*` | leer | Einstellungen für ein selbst gehostetes Zero-Knowledge-Relay (siehe [BYO-Relay-Leitfaden](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Protokoll-Ausführlichkeit (`debug` / `info` / `warn` / `error`) |

---

## 3. Leitfaden für lokale Verifizierung und Tests

### Szenario 1: Frische Online-Installation und Versionsprüfung

Führen Sie die folgenden Befehle bei Bedarf einzeln aus. Beenden Sie die Vordergrundinstanz, bevor Sie den Hintergrunddienst installieren. Nutzen Sie für einen frischen Installationstest ein Wegwerf-Konto oder eine VM.

```bash
mgy version
mgy service status
```

[Stabile Version · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Szenario 2: Sauberer Erststart

Wählen Sie eine Installationsmethode und lassen Sie `mgy` im Vordergrund laufen. Läuft der Dienst bereits, gehen Sie direkt zur Kopplung. Das Standard-Relay erfordert keine manuelle cloudflared-Konfiguration. Das Installationsskript kann cloudflared zur Absicherung herunterladen.

Scannen Sie den QR-Code mit der App oder öffnen Sie die angezeigte Adresse im Browser. Beim ersten Start im Vordergrund erscheint ein Code, falls kein Gerät gekoppelt ist. Fehlt er, ist er abgelaufen oder läuft das Gateway als Dienst, prüfen Sie `mgy service status` und führen Sie auf dem Host `mgy pair` aus.

Öffnen Sie einen Chat auf dem gewünschten Host. Bei leerer Liste prüfen Sie Arbeitsbereich, Konto und Verbindung. Der Code gilt standardmäßig fünf Minuten und nur einmal. Halten Sie QR-Code und Link geheim.

Zur Kopplung brauchen Sie am Smartphone kein Google-Passwort. Über das Relay laufende Sitzungen sind zwischen Gerät und eigenem Gateway Ende-zu-Ende-verschlüsselt. Koppeln Sie es mit Ihrem Gateway. Der optionale Kontowechsel kann lokale OAuth-Zugangsdaten lesen, sie bei Google erneuern und Antigravity neu starten. Der gewählte Modellanbieter kann Anfragen verarbeiten. [Datenschutz](../PRIVACY.md) · [Sicherheit](../SECURITY.md)

### Szenario 3: Mobilfunk-5G- und PC-Desktop-Workbench-Prüfung
1. **Mobilfunktest**: Deaktivieren Sie am Smartphone das WLAN (nutzen Sie 5G/4G), scannen Sie den QR-Code mit Multigravity und prüfen Sie unter **Einstellungen → Netzwerk**, dass die Fern-E2EE-Relay-Anzeige grün leuchtet;
2. **PC-Browsertest**: Öffnen Sie `https://<8hex>.multigravity.app` in einem beliebigen Desktop-Browser und geben Sie den 6-stelligen Kopplungscode ein, um auf die vollständige E2EE-**Desktop-Workbench (ohne PWA)** zuzugreifen (hängen Sie `/?view=pwa` an, um die mobile PWA-Ansicht vorzuschauen);
3. **Klartext-Downgrade-Prüfung**: Stellen Sie sicher, dass unverschlüsselte Anfragen an Relay-Endpunkte abgelehnt werden (`HTTP 426`).

### Szenario 4: Kern-CLI und automatisch startender Hintergrunddienst

Führen Sie die folgenden Befehle bei Bedarf einzeln aus. Beenden Sie die Vordergrundinstanz, bevor Sie den Hintergrunddienst installieren. Nutzen Sie für einen frischen Installationstest ein Wegwerf-Konto oder eine VM.

- `mgy pair` · Neuen 5-Minuten-QR-Code und 6-stelligen Code erzeugen (`-hub` für Hub-Code)
- `mgy list` · Gekoppelte Mobil-/Web-Geräte auflisten
- `mgy cockpit` · Cockpit-Kontingentmeldung und risikoarme Aktualisierungsrichtlinie konfigurieren
- `mgy hub scan` · LAN-`mgy`-Hosts für die Multi-Host-Hub-Aggregation suchen
- `mgy service install` · Hintergrunddienst registrieren und starten
- `mgy service status` · Dienststatus und lokale Gesundheitsprüfung anzeigen
- `mgy service logs -f` · `~/.multigravity/logs/service.log` live mitverfolgen
- `mgy service restart` · Nach einem Update oder Bearbeiten von `.env` neu starten
- `mgy service uninstall` · Hintergrunddienst stoppen und entfernen

---

## 4. Vollständige Deinstallation

> **Deinstallation** · Entfernen Sie nur den Autostartdienst mit `mgy service uninstall`. Beenden Sie Vordergrundprozesse separat. Die Skripte löschen standardmäßig Einstellungen und Kopplungen und können andere cloudflared-Tunnel stoppen. Laden und prüfen Sie zuerst das Skript. Diese Beispiele erhalten Einstellungen und cloudflared. Bei Homebrew nutzen Sie `brew uninstall mgy`, bei WinGet `winget uninstall GHSaiMo.Multigravity`.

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

Um auch Einstellungen und Kopplungen zu entfernen, lassen Sie beide Erhaltungs-Flags erst weg, nachdem Sie eine Sicherung erstellt und andere Tunnel geprüft haben. Das alleinige Beibehalten der Engine bewahrt eine Kopie im Konfigurationsverzeichnis unter Umständen nicht auf.

Sichern Sie die Konfiguration vor einem Rollback. Prüfen Sie das Ziel-Release und dessen Kompatibilität. Ersetzen Sie `<tag>` in `mgy update <tag>` nur bei eigenständigen Installationen durch ein vorhandenes Tag. Bei Homebrew nutzen Sie `brew uninstall mgy`, bei WinGet `winget uninstall GHSaiMo.Multigravity`.

### Shell-PATH aufräumen (Optional)
Bearbeiten Sie `~/.zshrc` oder `~/.bashrc` und entfernen Sie die Zeilen `# Multigravity CLI PATH` sowie `export PATH="$HOME/.local/bin:$PATH"`, sofern keine anderen Werkzeuge `~/.local/bin` verwenden.

---

## 5. Offizielle Release-Asset-Matrix

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Eine eigene Signatur ist nur möglich, wenn unter Assets der Beta `*-unsigned.ipa` aufgeführt ist. Selbst signierte Builds erhalten keine offiziellen APNs-Mitteilungen und keine Fernaktualisierungen für Live-Aktivitäten. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play übernimmt Updates und nutzt die Systemauswahl und reguläre FCM-Mitteilungen. Direct bietet interne Updates, eine integrierte Auswahl und einen dataSync-Vordergrunddienst. Die Beta-APK gehört zu Direct. Getrennte Pakete erfordern für ein Update denselben Kanal, eine passende Signatur und einen zulässigen Versionscode. Direct v1.2.6 und älter haben eine andere Signatur. Sichern Sie die Daten vor der einmaligen Deinstallation und Neuinstallation.

| Datei | Zielplattform | Hinweise |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Direct-Release-APK, signiert mit unserem privaten Release-Schlüssel (In-App-SHA-256-Updater & Obtainium unterstützt) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Einzelarchitektur-Binary |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Einzelarchitektur-Binary |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Kombiniertes arm64- + amd64-Universal-Binary |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Unterstützung für Desktop, NAS und Headless-Server |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Enthält `mgy.exe` (ungetestetes Windows ARM64 wird bewusst nicht angeboten) |

---

## 6. FAQ und Fehlerbehebung

Beziehen Sie Skripte direkt aus dem Projekt-Repository. Ist GitHub nicht erreichbar, laden Sie ein Release-Archiv über eine vertrauenswürdige Verbindung herunter und vergleichen Sie dessen SHA-256 mit den offiziellen Prüfsummen. Eine Binary-Prüfsumme beglaubigt kein Skript von einem Drittanbieter-Mirror. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### F1: Direkt nach der Installation erscheint `mgy: command not found`?
Öffnen Sie einen neuen Terminal-Tab oder laden Sie Ihr Shell-Profil neu (`source ~/.zshrc` oder `source ~/.bashrc`).

### F2: `bind: address already in use` auf Port `58900`?
Eine weitere `mgy`-Instanz (häufig `mgy service`) läuft bereits. Prüfen Sie dies mit `mgy service status` oder `lsof -i :58900` und führen Sie vor dem Start im Vordergrund `mgy service stop` aus.

### F3: macOS-Gatekeeper-Warnung oder Linux-Berechtigungsfehler nach manuellem Kopieren?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### F4: QR-Kopplung am Smartphone läuft in ein Timeout oder 5G-Mobilfunk verbindet nicht?
1. **Gleiches WLAN**: Stellen Sie sicher, dass die AP-Isolierung im Router deaktiviert ist und die macOS-Berechtigung „Lokales Netzwerk“ erteilt wurde;
2. **5G-Mobilfunk**: Prüfen Sie, ob `mgy` läuft und Ihre dauerhafte Subdomain (`https://<8hex>.multigravity.app`) ohne `CF_TUNNEL_ENABLED=0` anzeigt;
3. **Selbst gehostete Fernverbindungen**: Siehe [Leitfaden für selbst gehostetes Relay (BYO-Relay)](self_hosted_relay_guide_en.md) oder [IPv6-Direct-Leitfaden](ipv6_direct_guide_en.md).
