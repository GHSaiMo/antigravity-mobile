# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <b>Deutsch</b> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Arbeiten Sie auch unterwegs mit Antigravity weiter.**

Multigravity ist eine unabhängige, quelloffene Begleit-App für Google Antigravity unter der MIT-Lizenz. Prüfen Sie Änderungen am Smartphone, bestätigen Sie Befehle auf dem Sperrbildschirm oder der Apple Watch und sehen Sie das Fünf-Stunden- und Wochenkontingent im Widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Stabile Version v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/de.html) · [Medienkit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Noch kein Rechner verbunden? Probieren Sie den Offline-Demomodus der App aus.

<p align="center">
  <img src="images/de/hero.jpg" alt="Multigravity — Der native Mobil-Begleiter für Google Antigravity" width="760" />
</p>

## ⚡ Schnellstart

**1.** Lassen Sie den Rechner oder Server online und die Antigravity-Desktop-App mit angemeldetem Konto geöffnet. Starten Sie auf Rechnern ohne grafische Oberfläche den CLI-Server. Die interaktive Oberfläche von `agy` allein genügt nicht. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Wählen Sie eine Installationsmethode und lassen Sie `mgy` im Vordergrund laufen. Läuft der Dienst bereits, gehen Sie direkt zur Kopplung.

- **Desktop-KI installieren lassen (Empfohlen)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Lies https://multigravity.app/install.md und installiere Multigravity (mgy) als Hintergrunddienst auf diesem Computer, dann zeige mir den QR-Code oder Kopplungslink.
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

- Optional · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Optional · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Scannen Sie den QR-Code mit der App oder öffnen Sie die angezeigte Adresse im Browser. Beim ersten Start im Vordergrund erscheint ein Code, falls kein Gerät gekoppelt ist. Fehlt er, ist er abgelaufen oder läuft das Gateway als Dienst, prüfen Sie `mgy service status` und führen Sie auf dem Host `mgy pair` aus.

Öffnen Sie einen Chat auf dem gewünschten Host. Bei leerer Liste prüfen Sie Arbeitsbereich, Konto und Verbindung. Der Code gilt standardmäßig fünf Minuten und nur einmal. Halten Sie QR-Code und Link geheim.

> Zur Kopplung brauchen Sie am Smartphone kein Google-Passwort. Über das Relay laufende Sitzungen sind zwischen Gerät und eigenem Gateway Ende-zu-Ende-verschlüsselt. [Sicherheit](SECURITY.md) · [Datenschutz](PRIVACY.md)

## ✨ Hauptfunktionen

Multigravity erreicht Ihren Arbeitsbereich über LAN, Tailscale, IPv6 oder ein selbst betreibbares Relay. Nutzen Sie PTY-Terminal, Git Commit / Push, Vollduplex-Sprache und Dynamic Island. Oberfläche und Mitteilungen unterstützen 20 Sprachen.

https://github.com/user-attachments/assets/3471c236-1395-433b-8b04-08cf5d2398a2

<details>
<summary>Bildschirmfotos</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_01_home_apns.jpg" alt="Einheitliche Übersicht & natives APNs-Push" /><br/><b>Übersicht & APNs-Push</b><br/><sub>Native APNs-Freigabehinweise, Status-Badges, Hintergrundaufgaben & 5h-Kontingentbalken</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_02_island_widget.jpg" alt="Dynamic Island & Home-Bildschirm-Widgets" /><br/><b>Dynamic Island & Widgets</b><br/><sub>Kompakter Dynamic-Island-Status + 4×4-Widget für Kontingente & aktive Chats</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_03_island_approval.jpg" alt="Ein-Tipp-Freigabe in der Dynamic Island" /><br/><b>Dynamic-Island-Freigabe</b><br/><sub>Lang drücken zum Aufklappen und kritische Befehle mobil erlauben oder ablehnen</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_04_lockscreen_live.jpg" alt="Sperrbildschirm-Live-Activity & APNs" /><br/><b>Sperrbildschirm-Live-Activity</b><br/><sub>Live-Schrittverfolgung & interaktives Erlauben/Ablehnen gepaart mit nativem APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_05_quota_accounts.jpg" alt="Live-Kontingente & Multi-Konto-Umschalter" /><br/><b>Konten & Kontingente</b><br/><sub>5h- / Wochen-Verbrauchsanzeigen & Sofortwechsel zwischen Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_06_token_history.jpg" alt="Token-Verlauf 20-Wochen-Heatmap" /><br/><b>Token-Verlauf & Verbrauch</b><br/><sub>20-Wochen-Heatmap, Cache-Trefferquote & Aufschlüsselung Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_07_model_picker.jpg" alt="Zweispaltiger Gemini-4-Neon-Modellwähler" /><br/><b>Zweispaltiger Modellwähler</b><br/><sub>Schnellwahl für Gemini 4 Neon (Extra/High), Orchestrator & Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_08_cmd_approval.jpg" alt="Freigabe-Gate für kritische Produktionsbefehle" /><br/><b>Sicherheits-Freigabe-Gate</b><br/><sub>Schreibgeschützte Vorab-Zusammenfassung + exakte Befehlsvorschau mit Erlauben/Ablehnen</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_09_swarm_hive.jpg" alt="Nativer Swarm-Hive-Pixelgraph" /><br/><b>Nativer Swarm-Hive</b><br/><sub>Desktop-reife `/teamwork`-Hive-Topologie, Pixel-Bienen & geteiltes Live-Board</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_10_plan_mermaid.jpg" alt="Planprüfung, Mermaid & Proceed" /><br/><b>Planprüfung & Proceed</b><br/><sub>Offline-Mermaid-Flussdiagramme + Umsetzungsplan mit Ein-Tipp-Proceed</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_11_workflow_subagents.jpg" alt="Parallele Multi-Agent-Sub-Agents" /><br/><b>Multi-Agent-Workflows</b><br/><sub>Statuskarten paralleler Sub-Agents, Live-Schrittzähler & direkter Detail-Sprung</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/de/screen_12_changes_diff.jpg" alt="Sitzungsänderungen & Code-Diff-Review" /><br/><b>Änderungen & Code-Diff</b><br/><sub>Kompakter Drawer geänderter Dateien mit Zeilen-Delta & Inline-Code-Diffs</sub></td>
  </tr>
</table>

> Bildschirmfotos · Demo Mode · Antigravity 2.36.0

### 📱 Native iPhone-Duo-Foldable-Unterstützung

Gezielt für das **iPhone Duo** und iOS 27.1+ entwickelt: Das kompakte Außendisplay nutzt die native seitliche Navigationsleiste und den zentrierten Chat-Titel; flach aufgeklappt wechselt die App in einen proportionalen 342pt-Zweispalten-Workspace mit durchgehender oberer Kopfleiste; im **90°-Book-Modus** rastet der Trenner über `ReservedRegion (.division)` exakt auf der physischen Scharnierfalte ein, während `ChatSessionStore` laufende Streams, Entwürfe und Scroll-Positionen beim Falten, Aufklappen und Drehen nahtlos erhält.

<p align="center">
  <img src="images/de/duo_showcase.jpg" alt="Multigravity für iPhone Duo — Kompaktes Außendisplay und an der Falte ausgerichteter Book-Modus-Workspace" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/de/duo_01_inner_workflow.jpg" alt="iPhone Duo Aufgeklappt: Zweispalten-Workflow mit parallelen Sub-Agents" /><br/><b>Aufgeklappt · Sub-Agents</b><br/><sub>342pt-Seitenleiste + gemeinsame Kopfleiste: globale Chats & 5h-Kontingent neben parallelen Agents</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/de/duo_02_inner_mermaid.jpg" alt="iPhone Duo Aufgeklappt: Offline-Mermaid-Plan und Ein-Tipp-Proceed" /><br/><b>Aufgeklappt · Mermaid-Plan</b><br/><sub>Dunkle Offline-Mermaid-Architekturdiagramme & Kennzahlen im Breitbild prüfen und direkt starten</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/de/duo_03_inner_step_plan.jpg" alt="iPhone Duo Aufgeklappt: Schrittplan-Karte und Live-Fokus-Timer" /><br/><b>Aufgeklappt · Schrittplan</b><br/><sub>Desktop-reife Live-Checklisten, Fokus-Timer & Hintergrundaufgaben direkt nebeneinander</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Weitere Funktionen</summary>

- **Zweistufiges New-Chat-Launchpad & Kontospezifische Modellsynchronisation**: Nahtloser Wechsel zwischen Kompakt-Fokus und Erweitertem Entdecken mit angehefteten Slash-Befehlen, Prompt-Vorlagen, Workflow-Startern und geräteübergreifend synchronisierten Kurzbefehlen; synchronisiert **Primär- und Sekundärmodell pro Konto** über alle Geräte.
- **Desktop-reife Schrittplan-Karte, Offline-KaTeX & Vollbild-Editor bei Bedarf**: Native **Schrittplan-Karten**, aufklappbare `Working`-Fortschrittszeilen, **nicht-destruktiver Vollbild-Editor auf Abruf**, **Chat-Sortiermodi**, **automatisches Pausieren des Auto-Scrolls beim manuellen Scrollen**, **vollständige Turn-Gliederung, Tail-Window-Disk-Cache** und Streaming-Trajektorien-Dekodierung >64 MiB; Syntax-Highlighting für 180+ Sprachen, kontrastreicher Inline-Code im Hellmodus (`#D97706`), wortgenaue Inline-Code-Diffs, **Offline-KaTeX-Mathe-Rendering (mit `mhchem` & gebündelten Schriften)**, automatische Mermaid-Reparatur, **zweistufige HD-Bildvorschau**, **interaktive HTML-Artefakt-Karten**, themenangepasste **MCP Apps (`ui://`) / Generative UI** sowie Lazy-Load-PDF-Vorschau.
- **Interaktive Entscheidungskarten, Chat-spezifische Berechtigungen & Hochrisiko-Diff-Vorschau**: Volle Unterstützung für Einfach- und **Mehrfachauswahl (`ask_question`)**, Hochrisiko-Befehlsfreigaben mit Zusammenfassungskopf & einklappbaren Diff-Vorschauen, **Anheften von Freigaben in der Agent Inbox**, bereichsbezogene Schreibfreigaben, **Berechtigungsmodi pro Chat** (`Review` / `Auto` / `Turbo` per Tipp-Wechsel & Slide-up-Wähler), Entzug von Plugin-Berechtigungen und Ein-Klick-Freigabe für nicht vertrauenswürdige Workspaces.
- **Planfreigaben, abgesetzter `/btw`-Drawer, Multi-Slash & Archivierung**: Ein-Klick-Ausführung via `Proceed`, **Chat-Archivierung**, Fork-/Worktree-Verzweigung, Code-Rollback und **mehrere geordnete `/slash`-Befehle** pro Nachricht; überarbeiteter **abgesetzter `/btw`-Zweig-Drawer mit Baumstruktur** und Ein-Tipp-Übernahme in den Hauptchat sowie Tipp-Vorschau für `/skill`-Pills.
- **Dynamischer Workflow-Lebenszyklus (`run_workflow`)**: Schnellstart aus integrierten Workflow-Vorlagen; Abfangen von Python-Orchestrierungsskripten per Sicherheits-Freigabekarte; Live-Visualisierung von Phasen-Pipelines, gruppierten parallelen Sub-Agent-Rastern inklusive **tatsächlich laufendem Modell** jedes Agents, Terminal-Logs und strukturierten JSON-Artefakten. Ein Tipp auf laufende Sub-Agent-Statusleisten springt direkt in die Details.
- **Swarm-Board & Live-Terminal**: Desktop-reifes Swarm-Kollaborationsboard (`/swarm`) mit Paginierung, **verschachtelten Markdown-Listen & schwebendem Nach-unten-Button** sowie **oben angepinnten aktiven Swarm-Sitzungen mit animierten Pixel-Bienen-Badges**; nativer PTY-Terminal-WebSocket-Stream, dynamisches Ein-/Ausschalten von MCP-Servern, Agent-Memories-CRUD und Browser-Sub-Agent-Steuerung.
- **Desktop-synchronisierte Automatisierungen & Globales Aufgaben-Center**: Erstelle Automatisierungen plattformübergreifend über **Per Prompt erstellen** oder Cron-Editor (standardmäßig eingeklappte Prompt-Blasen geplanter Aufgaben, per Tipp aufklappbar, lokales Offline-Scan-Backup und „Jetzt ausführen“-Auslöser); überwache globale Hintergrundaufgaben mit Live-Terminal-Log-Tailing.
- **Echtzeit-Sprachanrufe, Diktat & Vorlesen**: Voll-Duplex-Echtzeit-Sprachprotokoll von Antigravity auf allen Plattformen (unter iOS inklusive Hardware-Echounterdrückung / AEC); Streaming-Sprachdiktat, Audio-Vorlesen von Antworten, Live-Untertitel, natürliches Unterbrechen im Gespräch und variable Wiedergabegeschwindigkeit.
- **Echtzeit-Kontextverteilung, Token-Zusammenfassung & Durchsatz**: Die obere Chat-Leiste zeigt Live-Kontextauslastungsringe, **Kontextverteilung mit anklickbaren Sprüngen zu den Top-3-Verbrauchsschritten**, Sitzungs-Token-Zusammenfassungen, Komprimierungsgrenzen sowie `TTFT / TPS`-Raten, ergänzt um automatische Ein-Tipp-`/compact`-Rettungskarten kurz vor dem Limit.
- **Vollständige Kontingent- & Aktive-Chats-Widgets + CarPlay Live Activities (iOS)**: Komplette WidgetKit-Suite mit `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) und **`AgentStatusWidget` (Aktive Chats `Small`–`Large`)** auf iPhone, iPad, StandBy, iOS-26-CarPlay-Widgets und macOS-Desktop — mit Live-5h/7d-Restwerten, laufenden Reset-Countdowns, Ein-Tipp-Refresh und Multi-Session-Status; CarPlay-Dashboard und Apple-Watch-Smart-Stapel zeigen zudem kontrastreiche zweizeilige Live-Ausführungsschritte und Freigabewarnungen.
- **Code- & Workspace-Verwaltung**: Inline-Filter für Projekte/Chats auf der Startliste, lokale Workspace-Erstellung, **überarbeitetes GitHub-Repo-Klonen mit lokalem Ordnerwähler, `mkdir`, asynchronem Fortschritt & automatischer Registrierung**, sofortige Volltextsuche über alle Chats (SQLite FTS5), Markdown-Export, `Changes`-Diffs, zwischengespeichertes schnelles `git status` + natives `Commit & Push` sowie Branch-Verwaltung. Chatliste und Sprechblasen zeigen automatisch **Live-GitHub-PR-Status-Pills und Detail-Popups**, ergänzt um `/slash`-Befehle, Tipps- & Gesten-Leitfaden und MCP-/Skill-Statusboards.
- **Geräteübergreifender Cursor & Physische Peripherie**: Die Follow-Me-Cursor-Engine stimmt aktive Sitzungen intelligent zwischen Desktop und Smartphone ab. Die Hardware-Integration unter `integrations/yoooclaw/` ermöglicht tragbaren Push-to-Talk-Tasten, Sprache direkt in den aktiven Chat einzuspeisen.

</details>

## 📊 Multigravity: iOS- & Android-Kontingent-Widgets für Google Antigravity (5h- & Wochenlimit)

Multigravity bietet native **Widgets für Start- und Sperrbildschirm** unter **iOS** (`WidgetKit`: Sperrbildschirm, StandBy, iPad, CarPlay und Apple-Watch-Komplikationen) sowie **Android**:

- **5-Stunden- und Wochenkontingent im Blick:** Verfolge Restprozentwerte für Gemini und Claude samt laufendem Reset-Countdown und Verbrauchsrate direkt auf dem Bildschirm.
- **Proaktive Push-Warnungen:** Erhalte deutschsprachige Warnungen bei niedrigem Kontingent (`≤20%` / `≤5%`) und vorzeitigen Resets.
- **Local-First-Architektur:** Im Standardbetrieb verbindet sich das `mgy`-Gateway direkt über LAN, Tailscale, IPv6 oder Ende-zu-Ende-verschlüsseltes Relay (`mgy-e2ee-v1`) mit deiner lokalen Antigravity-Instanz — ohne Google-Login auf dem Smartphone. [Leitfaden Kontingent-Widgets](https://multigravity.app/de-quota-widget.html) · [Sicherheit & E2EE](https://multigravity.app/de-security.html)

## 🔔 Multigravity: Sperrbildschirm- & Dynamic-Island-Freigaben + Google Antigravity `/swarm`

Überwache laufende Google-Antigravity-`/swarm`-Multi-Agent-Aufgaben und bestätige Terminal-Befehle auf **iPhone, iPad, Apple Watch und Android** ohne VNC/RDP oder mobiles SSH/tmux:

- **Ein-Tipp-Freigabe auf Sperrbildschirm, Dynamic Island & Apple Watch:** APNs/FCM-Benachrichtigungen treffen auch im Hintergrund zuverlässig ein — prüfe Befehl sowie Diff und tippe direkt auf Zulassen oder Ablehnen.
- **Native `/swarm`-Hive-Ansicht (iPad-Split-View):** Zeigt Koordinator, parallele Worker-Status (`working`, `waiting`, `stopped`) und echte Modell-Badges an; tippe jeden Worker für den vollständigen Verlauf an.
- **Unterbrechungsfreier Remote-Betrieb:** Host Sleep Guard verhindert den Ruhemodus während aktiver Aufgaben, und `mgy-e2ee-v1` hält die Verbindung bei WLAN-/Mobilfunkwechseln stabil. [`/swarm`- & Freigabe-Leitfaden](https://multigravity.app/de-swarm-mobile.html) · [Offizielle App vs. Multigravity](https://multigravity.app/de-mobile-guide.html)

## ❓ FAQ

**Kann ich den Rechner ausschalten?**

Der lokale Arbeitsbereich braucht einen erreichbaren Host. Google Remote Agents können bei ausgeschaltetem Rechner in der Cloud weiterlaufen. Google Remote Control verbindet sich über verschlüsseltes WebRTC direkt oder via Relay mit einem laufenden Host. [Remote Control](https://antigravity.google/docs/remote-control/)

**Muss ich mich am Smartphone bei Google anmelden?**

Koppeln Sie es mit Ihrem Gateway. Der optionale Kontowechsel kann lokale OAuth-Zugangsdaten lesen, sie bei Google erneuern und Antigravity neu starten. Der gewählte Modellanbieter kann Anfragen verarbeiten.

Bei aktivierten Mitteilungen verarbeitet das Push-Relay die Inhalte kurzzeitig vor der Zustellung durch Apple oder Google. Die strikte Maskierung ist standardmäßig aus. Setzen Sie `MGY_PUSH_REDACT=1` oder deaktivieren Sie Push. Externe KI-Dienste und Webhooks erhalten die konfigurierten Daten. [Sicherheit](SECURITY.md) · [Datenschutz](PRIVACY.md)

**Warum scheitert unterwegs ein Upload mit 100 MiB?**

Bei direkter Verbindung gilt ein einstellbares Standardlimit von 200 MiB pro Datei. Beim Relay gilt der niedrigere Wert aus 64 MiB und dem eingestellten Limit. App, Dateityp und Zieldienst können weitere Grenzen setzen.

**Welche Version soll ich nutzen?**

Verwenden Sie im Alltag die stabile Version. Die verfügbaren Testdateien finden Sie auf der Beta-Seite. Für iOS empfiehlt sich TestFlight. Die Verfügbarkeit hängt von der Gruppe ab. [Stabile Version](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Eine eigene Signatur ist nur möglich, wenn unter Assets der Beta `*-unsigned.ipa` aufgeführt ist. Selbst signierte Builds erhalten keine offiziellen APNs-Mitteilungen und keine Fernaktualisierungen für Live-Aktivitäten.
- **Android** · Google Play übernimmt Updates und nutzt die Systemauswahl und reguläre FCM-Mitteilungen. Direct bietet interne Updates, eine integrierte Auswahl und einen dataSync-Vordergrunddienst. Die Beta-APK gehört zu Direct. Getrennte Pakete erfordern für ein Update denselben Kanal, eine passende Signatur und einen zulässigen Versionscode. Direct v1.2.6 und älter haben eine andere Signatur. Sichern Sie die Daten vor der einmaligen Deinstallation und Neuinstallation.
- **Beta** · Das Vorwärmen des Fünf-Stunden-Fensters ist standardmäßig aus. Die dabei gesendete Anfrage kann Kontingent verbrauchen.

## Offizielles Google Antigravity Mobile & Remote Control vs. Multigravity

Vergleich der nativen Apps. Der Zugang hängt auch von Netzwerk, Store-Region und Organisationsrichtlinien ab. · 2026-12-26

| Vergleichspunkt | Google Antigravity Mobile (Offiziell) | Multigravity (Kostenlos · MIT Nativ) |
| :--- | :--- | :--- |
| **Plattformen & OS** | iOS / iPadOS 26+ · Android 14+ (Smartphones, Faltgeräte, Tablets; Gerätesprache) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 Sprachen) |
| **Fernsteuerung & Freigaben** | Freigaben, Antworten aus Android-Benachrichtigungen, Diffs, localhost-Vorschau, Diktat & Swarm; Cloud Remote Agents bei ausgeschaltetem PC | APNs / FCM Sperrbildschirm- & Dynamic-Island-Freigaben, Apple-Watch-Freigabe, Diffs, localhost-Vorschau & `/swarm`-Hive |
| **Kontingente & lokale Tools** | [Google-Übersicht](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | 5h-/Wochen-Kontingent-Widgets (aktives Konto lokal, weitere bei Bedarf, automatischer Wechsel standardmäßig aus), Zeitgesteuertes Senden, PTY, Git Commit / Push & Live Voice |
| **Verbindung & Regionen** | Google Cloud / verschlüsseltes WebRTC; Einschränkungen in EWR, UK & Schweiz; kein Gemini Enterprise | Lokales `mgy`-Gateway über LAN, Tailscale, IPv6 oder `mgy-e2ee-v1` / eigenes Relay; funktioniert in EWR, UK, Schweiz & Enterprise ([Vollständiger Vergleich](https://multigravity.app/de-mobile-guide.html)) |

Google schränkt seine nativen Apps im EWR, im Vereinigten Königreich und in der Schweiz ein. Gemini Enterprise wird mobil nicht unterstützt. Berechtigte Gemini-Team- und verbrauchsabhängig abgerechnete Workspace-Konten benötigen eventuell eine Adminfreigabe. Für das Web gelten eigene Bedingungen. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ CLI-Befehle & Konfiguration

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Stabile Version · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Installation und Fehlersuche](docs/installation_and_testing_guide_de.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Bei eigenständiger Installation sucht `mgy update` eine neuere stabile Version und `mgy update --beta` eine Beta. Ein automatisches Downgrade findet nicht statt. Warten Sie auf eine neuere stabile Version oder prüfen Sie vor dem manuellen Wechsel Sicherung und Kompatibilität. Bei Homebrew nutzen Sie `brew upgrade mgy`, bei WinGet `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Architekturübersicht</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Das Standard-Relay erfordert keine manuelle cloudflared-Konfiguration. Das Installationsskript kann cloudflared zur Absicherung herunterladen.

```bash
mgy service install  # Nativen Autostart-Hintergrunddienst registrieren (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Daemon-Status & Logs prüfen (unterstützt start / stop / restart / logs -f / uninstall)
mgy pair             # Neuen Kopplungs-QR-Code erzeugen (unterstützt -copy / -uri / -hub für 6-stelligen Hub-Code)
mgy hub              # Multi-Host-Hub starten (scannt LAN-mgy-Hosts automatisch; unterstützt -headless)
mgy hub pair <name>  # Erkannten LAN-mgy-Host mit 6-stelligem Bestätigungscode koppeln
mgy cockpit          # Cockpit-Reporting-Dienst und Zugriffstoken konfigurieren
mgy cloudflare       # Cloudflare-Tunnel konfigurieren (Alias: mgy cf)
mgy list             # Gekoppelte Geräte auflisten
mgy help             # Vollständige Befehlsliste und Startoptionen anzeigen
```

- **Standard-Konfigurationspfad**: `~/.multigravity/.env` (migriert automatisch älteres `~/.antigravity-mobile/`).
- **Weiterführende Dokumentation**: Entdecke den [Dokumentations-Hub](docs/README.md) — darunter den [Antigravity CLI (`agy`) Integration & Troubleshooting Guide](docs/agy_cli_guide_en.md), [Self-Hosted Relay (BYO-Relay) Guide](docs/self_hosted_relay_guide_en.md), [IPv6 Direct Guide](docs/ipv6_direct_guide_en.md), [Multi-Host Hub Guide](docs/hub_guide_en.md), [Installation & Operations Guide](docs/installation_and_testing_guide_de.md), [iOS Build Guide](docs/ios_build_guide_en.md) sowie die [language_server RPC Notes](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Deinstallation</summary>

> **Deinstallation** · Entfernen Sie nur den Autostartdienst mit `mgy service uninstall`. Beenden Sie Vordergrundprozesse separat. Die Skripte löschen standardmäßig Einstellungen und Kopplungen und können andere cloudflared-Tunnel stoppen. Laden und prüfen Sie zuerst das Skript. Diese Beispiele erhalten Einstellungen und cloudflared. Bei Homebrew nutzen Sie `brew uninstall mgy`, bei WinGet `winget uninstall GHSaiMo.Multigravity`.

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

## Selbst bauen und mitwirken

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Sicherheit](SECURITY.md) · [Datenschutz](PRIVACY.md)

Nutzen Sie die passende Go-Toolchain oder die automatische Auswahl. `make test` prüft cmd und internal, `go test ./...` zusätzlich web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Medienkit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Community-Ökosystem

Zusätzlich zum offiziellen schlanken `mgy`-CLI-Gateway entwickeln Community-Mitglieder unabhängige Open-Source-Begleitwerkzeuge auf Basis des offiziellen [CLI-v1-`--json`-Vertrags](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (von [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Vorstellung #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Ein schlanker GUI- und System-Tray-Client für das offizielle `mgy`-Gateway (Tauri v2 + Rust + React). Er nutzt direkt die offizielle `mgy`-Binärdatei und das Datenverzeichnis `~/.multigravity`, ohne die Kernlogik des Gateways zu verändern. Unterstützt Tray-Betrieb (automatische Freigabe von WebView beim Schließen), konsolenfreie Prozessverwaltung mit Schutz vor verwaisten Prozessen, Ein-Klick-Übernahme externer Instanzen/Hintergrunddienste, hochauflösendes QR-Pairing mit Live-Status, Widerruf von Online-/Offline-Geräten, bereinigte Live-Logs, visuelle `.env`-Bearbeitung über Allowlist, Ein-Klick-Download von `mgy` (SHA-256-geprüft), Proxy-/Mirror-Beschleunigung sowie vollständige **20-Sprachen**-Lokalisierung für Oberfläche und Tray passend zu `mgy` (inkl. RTL für Arabisch/Hebräisch). Verfügbar für **Windows (x64)** (Installer & Portable), **macOS (Apple Silicon)** (`.dmg`) und **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Die oben genannten Projekte werden unabhängig von Community-Entwicklern gepflegt und sind keine offiziellen Release-Artefakte dieses Repositories. Bitte melden Sie Fehler oder Funktionswünsche direkt im jeweiligen Projekt-Repository.

---

<a id="telegram-group"></a>
## 💬 Community & Feedback

### ✈️ Telegram-Gruppe (Global)

Tritt unserer offiziellen Telegram-Gruppe **[t.me/mgyapp](https://t.me/mgyapp)** für Fehlerberichte, Funktionswünsche, Diskussionen und Release-Neuigkeiten bei!

<a id="wechat-group"></a>
### 💬 WeChat-Nutzergruppe

Scanne zuerst den QR-Code unten in WeChat, um den Kontakt hinzuzufügen, und gib **`mgy`** als Hinweis in der Freundschaftsanfrage an, um in die **mgy-WeChat-Nutzergruppe** eingeladen zu werden. Falls das Hinzufügen nicht klappt, klappe unten den Ersatz-QR-Code auf:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Multigravity WeChat-Nutzergruppe QR-Code (Hinweis mgy für Gruppeneinladung)" width="260" />
</p>

<details>
  <summary>Hinzufügen nicht möglich? Ersatz-WeChat-QR-Code anzeigen</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Multigravity Ersatz-WeChat-QR-Code (Hinweis mgy für Gruppeneinladung)" width="260" /><br/>
    <sub>Falls der obige WeChat-Kontakt nicht hinzugefügt werden kann, scanne diesen Ersatz-Code und gib <b>mgy</b> als Hinweis an.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Unterstützen & Sponsoring

**Multigravity** ist komplett kostenlos, Open Source, werbefrei und ohne Paywalls bei den Kernfunktionen. Wenn es dir im Alltag Zeit spart, spendiere dem Autor gerne einen Kaffee auf **Ko-fi** (PayPal / Visa / Mastercard, 0 % Plattformgebühr) oder **Afdian** (WeChat Pay / Alipay) — jede Unterstützung fließt direkt in die laufenden Infrastrukturkosten:

- 🌐 **Globaler regionsübergreifender Zero-Knowledge-Relay-Pool (`mgy-relay`)** & VPS-Bandbreite
- 🔔 **APNs-/Push-Benachrichtigungs-Relay**, Cloudflare-Infrastruktur & Website-Domain-Hosting
- 🍎 **Jährliche Apple-Developer-Program-Mitgliedschaft** (für die offizielle iOS-App-Store- & TestFlight-Verteilung)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Multigravity auf Ko-fi unterstützen" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Multigravity auf Afdian unterstützen" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Danksagung

Die Entwicklung von Multigravity von der ersten Idee bis zum plattformübergreifenden Begleiter wäre ohne die Inspiration, Unterstützung und Beiträge der folgenden Community-Partner nicht möglich gewesen:

- **[@k7airos](https://github.com/k7airos) (Akang · Gründer der Community „Zaozao Jishi / 早早集市“)**: Vielen Dank für den Aufbau und die Pflege der Tech-Community, in der im September 2026 die Idee zu Multigravity entstand — vom allerersten nativen Prototyp und dem initialen Open-Source-Release bis hin zu frühen Praxistests und Diskussionen rund um Fernzugriff und Tunneling. Zudem hat Akang den allerersten Community-Pull-Request dieses Repositories ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)) beigesteuert und damit das automatische Failover auf Tailscale-/VPN-Endpunkte im iOS-Mobilfunknetz behoben.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Früher Kern-Unterstützer und Tester, der zentrale Designideen für Push-Benachrichtigungs-E2EE und den Multi-Node-Aggregations-Hub (`mgy hub`) einbrachte und tiefgehende Architektur- und Sicherheits-Audits für den Hub lieferte ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Früher Kern-Unterstützer und Mitgestalter (kontinuierlich dabei seit PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), der zahlreiche tiefgehende plattformübergreifende Fehleranalysen aus dem Praxisbetrieb beisteuerte ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) und maßgebliche Stabilitäts- und Funktionsverbesserungen umsetzte — darunter die Behebung von Eingabeverzögerungen in langen iOS-Gesprächen, erweiterte Post-Compact-Rehydration mit projektbezogenem Scope-Filter, den schreibgeschützten Lifecycle-Hooks-Viewer sowie die Synchronisierung von iOS-Benachrichtigungsberechtigungen und die Bereinigung von Live-Activity-Zombie-Karten ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) u. a.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Früher Kern-Unterstützer und Tester, der bereits ab November 2026 bei realen Fehlersuchen half — mit Fixes für den Absturz des mobilen Plugins-Tabs und Unterstützung für den Cockpit-Tools-v1.4-SQLite-Kontoindex ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — und später die Backend-Zuverlässigkeit bei Hub-Data-Races und Node-IP-Migration, Relay-Probe-Sortierung, Quota-Panel-Cache-Konsistenz, Inspector-Ausfallerkennung sowie Windows-Log-Rotation gezielt stärkte ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Zentraler Open-Source-Mitwirkender mit umfassenden Verbesserungen über den gesamten Stack, insbesondere beim Feinschliff von **iOS-Frontend-UX und Interaktionsdetails** — darunter der In-Place-Vollbild-Composer im Milchglas-Design, cursorbewusste `@`-Erwähnungen, Schutz vor versehentlichem Stopp nach dem Senden, präzise Korrekturen des Scroll-to-Bottom-Buttons, gesprächsspezifische Berechtigungsmodi, bedarfsgesteuerte Schritt-/Denkprozess-Übersetzung beim Aufklappen, 120-Hz-Wischgeste für sekundengenaue Zeitstempel und KI-Antwortdauer, Drag-and-Drop-Sortierung von Gesprächen, iOS-18+-Kompatibilität, `@Observable`-Rendering-Optimierungen sowie Parametrisierung für Self-Signing-Builds — und darüber hinaus maßgebliche Beiträge zur geräteübergreifenden Roaming-Drafts-Engine, zu benutzerdefinierten AI-Assist-APIs, zur Desktop-/Web-Lokalisierung sowie zur Nebenläufigkeits-, Sicherheits- und Performance-Härtung des Go-Gateways.

Ein herzlicher Dank gilt zudem **[allen Open-Source-Mitwirkenden](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**, die Pull Requests eingereicht, Fehler gemeldet, Dokumentation und Übersetzungen verbessert oder Feedback in der Community geteilt haben — jeder Beitrag macht Multigravity besser.

---

## 📄 Lizenz

Dieses Projekt steht unter der [MIT-Lizenz](LICENSE). Issues und Pull Requests sind herzlich willkommen!
