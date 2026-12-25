# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <b>Deutsch</b> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Der Full-Stack-Mobil- & Remote-Begleiter für den Google Antigravity AI Agent.**  
> Echtzeit-Chats, Entscheidungsfreigaben, Multi-Agent-Workflows, Kontext-Auslastung und Kontingent-Monitoring auf deinem iPhone, iPhone Duo, iPad, Android-Gerät oder im mobilen Browser — jederzeit und überall.  
> ✨ **Highlights**: Native **iOS- & Android-Widgets für 5h- & Wochenkontingente**, **Ein-Tipp-Freigaben über Dynamic Island & Sperrbildschirm**, **eigenständige Apple Watch-App (`v1.3.9`)** sowie **mobile Live-Vorschau für localhost inkl. Element-Picker** — 100 % kostenlos & MIT-Open-Source in 20 Sprachen.  
> 🔒 **Offizielle lokale ConnectRPC-Brücke · Keine Extraktion von Zugangsdaten**: Das lokale Go-Gateway kommuniziert direkt per lokalem **ConnectRPC** mit der offiziellen Antigravity-Runtime auf deinem eigenen Rechner — **extrahiert niemals Google-OAuth-Tokens, agiert niemals als API-Proxy und betreibt kein Account-Pooling**. Relay-Verbindungen erzwingen Zero-Knowledge-E2EE (`mgy-e2ee-v1`), und optionale Kontingent-Abfragen für Zweitkonten erfolgen rein bei Bedarf per Lazy-Load ohne Hintergrund-Polling.  
> 
> *Das Repository heißt `antigravity-mobile`, die offizielle Produktmarke ist **Multigravity**, und das globale CLI-Tool heißt **`mgy`**.*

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
  <img src="images/de/hero.jpg" alt="Multigravity — Der native Mobil-Begleiter für Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Website</b>: <a href="https://multigravity.app/de.html">multigravity.app/de.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">Für iOS laden</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">Öffentliche Beta</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Für Android laden</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Neueste Version v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Beta-Kanal</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">WeChat-Gruppe</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Unterstützen</a>
</p>

> 🎉 **Multigravity für iOS ist offiziell im Apple App Store verfügbar!**  
> Kein manuelles Kompilieren und kein Selbstsignieren nötig. Direkt aus dem **[App Store](https://apps.apple.com/app/id6835508934)** laden (verfügbar in 174 Ländern und Regionen, einschließlich Deutschland, Österreich, der Schweiz und den USA; inklusive sofort nutzbarem **Offline-Demo-Modus**) — oder tritt der **[öffentlichen TestFlight-Beta](https://testflight.apple.com/join/YM7f4aSK)** für Vorabversionen bei.

https://github.com/user-attachments/assets/fae53b66-1f58-4f8c-95a4-d66463e3ce33

---

## ⚡ Schnellstart

### 1. Desktop- / Server-Gateway (`mgy`) installieren

Unterstützt **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / Headless-Server)** und **Windows (x86_64)** mit nativer Installer- und Uninstaller-Ausgabe auf **English / 简体中文 / 日本語**. Erkennt lokale Proxys automatisch und wählt je nach Region und Erreichbarkeit direkten GitHub-Download oder beschleunigte Mirrors:

**Homebrew (macOS / Linux — empfohlen):**
```bash
brew install GHSaiMo/tap/mgy
```

**Einzeiler-Skript (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Installation durch deinen AI Agent (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Oder lade direkt die mitgelieferte Agent Skill: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Für Nutzer in Festlandchina (Mirror-Beschleunigung)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Bevorzugen Sie eine grafische Oberfläche und System-Tray?** Probieren Sie den unabhängig von der Community gepflegten Open-Source-Desktop-Begleiter **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (Windows / macOS / Linux, 20-sprachige Oberfläche & Tray, verwaltet das offizielle `mgy` ohne Konsolenfenster — [mehr erfahren](#community-ecosystem)).

### 2. Mobile- / Web-Client installieren oder öffnen
- **iOS**: 🎉 Offiziell im Apple App Store! Direkt per einem Tipp über den **[App Store](https://apps.apple.com/app/id6835508934)** installieren (native Oberfläche in **20 Sprachen: 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), der **[öffentlichen TestFlight-Beta](https://testflight.apple.com/join/YM7f4aSK)** beitreten oder die neueste `Multigravity-*-unsigned.ipa` aus dem **[Beta-Kanal](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** per Sideload installieren (unsignierte IPAs erscheinen nur im Beta-Kanal; stabiles iOS über den App Store; zum Selbstkompilieren siehe den [iOS Local Build & Device Debugging Guide](docs/ios_build_guide_en.md)).
- **Android**: 🎉 Offiziell bei **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** verfügbar (`v1.3.9` in 177 Ländern/Regionen inkl. Offline-Demo-Modus); oder lade `Multigravity-v1.3.9.apk` direkt aus den [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) herunter (signiert mit unserem privaten Release-Keystore, inklusive SHA-256-verifizierter In-App-Updates unter **Einstellungen → Über → Version** sowie [Obtainium](https://github.com/ImranR98/Obtainium)-Tracking; bestehende `v1.2.7`–`v1.3.8`-Installationen lassen sich direkt aktualisieren, bei `v1.2.6` oder älter ist einmalig eine vorherige Deinstallation nötig).
- **PC-Desktop-Web / Mobile-PWA**: Keine App-Installation nötig. Öffne einfach deine dauerhafte persönliche Subdomain (`https://<8hex>.multigravity.app`) aus der `mgy`-Konsole für die vollständige **Desktop-Workbench (Nicht-PWA)** am PC oder füge die mobile PWA (`/?view=pwa`) zum Home-Bildschirm hinzu — vollständig E2EE-verschlüsselt und mit automatischem Knotenwechsel ohne erneutes Koppeln.
- **🧪 Fortlaufender Beta-Kanal (Vorschau / Sideload)**: Über den festen Link **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** erhältst du stets das neueste Vorschau-Gateway, die gleich signierte Android-Beta-APK und die **unsignierte iOS-IPA**. Auf dem Desktop verfolgst du Betas mit `mgy update --beta` und kehrst mit `mgy update` jederzeit zur stabilen Version zurück.

### 3. Starten & QR-Code zum Koppeln scannen
```bash
mgy
```
Beim Start im Vordergrund verbindet sich `mgy` automatisch mit dem regionsübergreifenden E2EE-Relay-Pool (**kein `cloudflared` erforderlich**), zeigt deine **dauerhafte persönliche Subdomain (`https://<8hex>.multigravity.app`)** an und gibt einen Einmal-QR-Code zum Koppeln per Smartphone oder PC-Browser aus.

- **Zweiten Host / Headless-Linux-Server hinzufügen**: Starte `mgy` auf dem zusätzlichen Rechner (oder `mgy pair -uri` per SSH für eine einzeilige `agy://pair?...`-URI). Halte in der Gesprächsliste der Mobile-App **den oberen Titel `Multigravity` gedrückt**, um die Host-Auswahl zu öffnen, und tippe auf **Host hinzufügen** — scanne den QR-Code, tippe unten auf **Kopplungslink eingeben oder einfügen**, um die `agy://pair?...`-URI einzufügen, oder öffne den `agy://pair?...`-Link direkt, ohne den bestehenden Host zu entkoppeln.

---

## 🖼️ Oberflächengalerie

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

> *Alle obigen Screenshots stammen aus dem integrierten **Offline-Demo-Modus** (native deutsche Dark-Mode-Oberfläche, abgestimmt auf die Protokolle von Antigravity 2.36.0 mit iOS Dynamic Island, Sperrbildschirm-Live-Activities und Home-Bildschirm-Widgets) — direkt nach dem Start ohne Kopplung ausprobierbar.*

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

---

## ✨ Hauptfunktionen

### 1. Einheitliches Echtzeit-Streaming, Launchpad & AI-Assist-Suite auf allen Plattformen
- **4 Oberflächen, native 20-Sprachen-UI & entkoppeltes Multi-Gateway**: Natives **iOS** (SwiftUI / Swift 6 mit **iPhone-Duo**-Foldable-Anpassung & Home-Bildschirm-Schnellaktionen), natives **Android** (Jetpack Compose Material 3), eingebettete Zero-Build-**PWA Web** sowie die **Desktop-Workbench (`/`)** — automatische Sprachwahl über **20 Sprachen (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** mit sauberem Englisch-Fallback, **entkoppelter Multi-Host-Wechsel** (horizontales Wischen im Titel, zentrierter Host-Wähler & Freigabewarnungen inaktiver Hosts) und **Ein-Tipp-Fernupdate des `mgy`-Gateways** unter **Einstellungen → Über → Host-Updates**.
- **Zweistufiges New-Chat-Launchpad & Kontospezifische Modellsynchronisation**: Nahtloser Wechsel zwischen Kompakt-Fokus und Erweitertem Entdecken mit angehefteten Slash-Befehlen, Prompt-Vorlagen, Workflow-Startern und geräteübergreifend synchronisierten Kurzbefehlen; synchronisiert **Primär- und Sekundärmodell pro Konto** über alle Geräte.
- **AI-Assist-Suite**: Zustandslos über lokales Antigravity-RPC betrieben (keine zusätzlichen Chats, synchronisierte Schalter) mit Unterstützung für **eigene API-Keys, Gateway-Anbieterkataloge und Remote-`/models`-Auswahl**: **Intelligente Übersetzung** (automatisch übersetzte Titel, Gliederungskapitel, **Lazy-Übersetzung erst beim Aufklappen von Schritten/Denkvorgängen gegen Token-Explosion**, Live-Fokus & iOS Live Activities — auf englischen Geräten standardmäßig AUS und dynamisch auf Deutsch, Vereinfachtes/Traditionelles Chinesisch, Japanisch, Türkisch oder weitere Systemsprachen ausgerichtet), **Nächster-Prompt-Vorschläge** (Inline-Chip zum Antippen und 1,2s-Gedrückthalten-Fortschrittsbalken zum Senden) sowie **Post-`/compact`-Rehydrierung** (leichtgewichtiger lokaler `PreInvocation`-Hook zur einmaligen Kontextwiederherstellung nach `/compact`).
- **Desktop-reife Schrittplan-Karte, Offline-KaTeX & Vollbild-Editor bei Bedarf**: Native **Schrittplan-Karten**, aufklappbare `Working`-Fortschrittszeilen, **nicht-destruktiver Vollbild-Editor auf Abruf**, **Chat-Sortiermodi**, **automatisches Pausieren des Auto-Scrolls beim manuellen Scrollen**, **vollständige Turn-Gliederung, Tail-Window-Disk-Cache** und Streaming-Trajektorien-Dekodierung >64 MiB; Syntax-Highlighting für 180+ Sprachen, kontrastreicher Inline-Code im Hellmodus (`#D97706`), wortgenaue Inline-Code-Diffs, **Offline-KaTeX-Mathe-Rendering (mit `mhchem` & gebündelten Schriften)**, automatische Mermaid-Reparatur, **zweistufige HD-Bildvorschau**, **interaktive HTML-Artefakt-Karten**, themenangepasste **MCP Apps (`ui://`) / Generative UI** sowie Lazy-Load-PDF-Vorschau.

### 2. Kritische Entscheidungen, Antigravity-2.36.0-Funktionen & Modell-Synergie
- **Interaktive Entscheidungskarten, Chat-spezifische Berechtigungen & Hochrisiko-Diff-Vorschau**: Volle Unterstützung für Einfach- und **Mehrfachauswahl (`ask_question`)**, Hochrisiko-Befehlsfreigaben mit Zusammenfassungskopf & einklappbaren Diff-Vorschauen, **Anheften von Freigaben in der Agent Inbox**, bereichsbezogene Schreibfreigaben, **Berechtigungsmodi pro Chat** (`Review` / `Auto` / `Turbo` per Tipp-Wechsel & Slide-up-Wähler), Entzug von Plugin-Berechtigungen und Ein-Klick-Freigabe für nicht vertrauenswürdige Workspaces.
- **Volle Parität mit Antigravity 2.36.0**: Native Unterstützung für **Gemini 4 Neon** (`XHigh`-Aufwand), untermenügruppierten **Orchestrator (Neon / Carbon / Argon)**, Hydrogen, Carbon und Claude 5.5 mit direkter Pool-Kontingentanzeige; dazu **Browser-Live-Ansicht & Touch-Übernahme**, **Remote-SSH-Host-Verwaltung**, **Marketplace-Suche & Plugin-/MCP-OAuth-Abschluss**, Workspace-Datei-/Codesuche, Artefakt-Snapshots, Worktree-PRs und automatische `agy CLI`-Voice-Relay-Erkennung.
- **Planfreigaben, abgesetzter `/btw`-Drawer, Multi-Slash & Archivierung**: Ein-Klick-Ausführung via `Proceed`, **Chat-Archivierung**, Fork-/Worktree-Verzweigung, Code-Rollback und **mehrere geordnete `/slash`-Befehle** pro Nachricht; überarbeiteter **abgesetzter `/btw`-Zweig-Drawer mit Baumstruktur** und Ein-Tipp-Übernahme in den Hauptchat sowie Tipp-Vorschau für `/skill`-Pills.

### 3. Multi-Agent-Workflows, Swarm-Board, Terminal & Automatisierungen
- **Dynamischer Workflow-Lebenszyklus (`run_workflow`)**: Schnellstart aus integrierten Workflow-Vorlagen; Abfangen von Python-Orchestrierungsskripten per Sicherheits-Freigabekarte; Live-Visualisierung von Phasen-Pipelines, gruppierten parallelen Sub-Agent-Rastern inklusive **tatsächlich laufendem Modell** jedes Agents, Terminal-Logs und strukturierten JSON-Artefakten. Ein Tipp auf laufende Sub-Agent-Statusleisten springt direkt in die Details.
- **Swarm-Board & Live-Terminal**: Desktop-reifes Swarm-Kollaborationsboard (`/swarm`) mit Paginierung, **verschachtelten Markdown-Listen & schwebendem Nach-unten-Button** sowie **oben angepinnten aktiven Swarm-Sitzungen mit animierten Pixel-Bienen-Badges**; nativer PTY-Terminal-WebSocket-Stream, dynamisches Ein-/Ausschalten von MCP-Servern, Agent-Memories-CRUD und Browser-Sub-Agent-Steuerung.
- **Desktop-synchronisierte Automatisierungen & Globales Aufgaben-Center**: Erstelle Automatisierungen plattformübergreifend über **Per Prompt erstellen** oder Cron-Editor (standardmäßig eingeklappte Prompt-Blasen geplanter Aufgaben, per Tipp aufklappbar, lokales Offline-Scan-Backup und „Jetzt ausführen“-Auslöser); überwache globale Hintergrundaufgaben mit Live-Terminal-Log-Tailing.

### 4. Voll-Duplex-Echtzeitstimme & Multimodale Interaktion
- **Echtzeit-Sprachanrufe, Diktat & Vorlesen**: Voll-Duplex-Echtzeit-Sprachprotokoll von Antigravity auf allen Plattformen (unter iOS inklusive Hardware-Echounterdrückung / AEC); Streaming-Sprachdiktat, Audio-Vorlesen von Antworten, Live-Untertitel, natürliches Unterbrechen im Gespräch und variable Wiedergabegeschwindigkeit.
- **Multimodale Eingaben & Artefakte**: Unterstützt `@`-Kontextverweise, Albenwechsel mit **Wisch-Mehrfachauswahl & automatischem Rand-Scrolling**, Audio-/Video-Uploads (`≤200 MB`, inkl. `.amr`-Sprachnachrichten) und allgemeine Datei-Uploads (`≤50 MB`) über **Streaming-E2EE `req-bin2` mit echtem Fortschritt und idempotentem Wiederholen**; **intelligentes Entpacken von WeChat-Chatverlaufs-ZIPs, Offline-Archiv-Caching und native Typografie**; einheitliche plattformübergreifende freie Textauswahl; iOS-Dokumentenscanner; KI-Bildgenerierung; sowie Ein-Klick-Teilen von Langbild-Postern mit 7 kuratierten Themes (u. a. Solarized Light, Nord).

### 5. Kontextverteilung & Kontingent-Dashboard
- **Echtzeit-Kontextverteilung, Token-Zusammenfassung & Durchsatz**: Die obere Chat-Leiste zeigt Live-Kontextauslastungsringe, **Kontextverteilung mit anklickbaren Sprüngen zu den Top-3-Verbrauchsschritten**, Sitzungs-Token-Zusammenfassungen, Komprimierungsgrenzen sowie `TTFT / TPS`-Raten, ergänzt um automatische Ein-Tipp-`/compact`-Rettungskarten kurz vor dem Limit.
- **Schonende Kontingent-Aktualisierung, Reset-Reserven, Literatur-Easter-Egg & Wisch-Diagramme**: Live-Monitoring für Claude / Gemini (5h & Woche) und Argon mit schreibgeschützten **Kontingent-Reset-Reserven**; das aktive Konto liest direkt vom lokalen LS, während Zweitkonten ohne Hintergrund-Polling per **10-Minuten-Lazy-Refresh bei Bedarf** über den lokalen WebSocket von **Cockpit Tools v1.5+** abgefragt werden. Unterstützt **manuellen Wechsel zwischen eigenen Konten** (ohne automatisches Account-Pooling), dynamische Preis-/Kontingent-Schätzungen, wischbarem **3-Ansichten-Token-Verlaufskarussell**, **5-sprachigem Weltliteratur-Token-Easter-Egg** und WYSIWYG-Berichtspostern.
- **Vollständige Kontingent- & Aktive-Chats-Widgets + CarPlay Live Activities (iOS)**: Komplette WidgetKit-Suite mit `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) und **`AgentStatusWidget` (Aktive Chats `Small`–`Large`)** auf iPhone, iPad, StandBy, iOS-26-CarPlay-Widgets und macOS-Desktop — mit Live-5h/7d-Restwerten, laufenden Reset-Countdowns, Ein-Tipp-Refresh und Multi-Session-Status; CarPlay-Dashboard und Apple-Watch-Smart-Stapel zeigen zudem kontrastreiche zweizeilige Live-Ausführungsschritte und Freigabewarnungen.

### 6. Mobiler Engineering-Zyklus & Hardware-Ökosystem
- **Code- & Workspace-Verwaltung**: Inline-Filter für Projekte/Chats auf der Startliste, lokale Workspace-Erstellung, **überarbeitetes GitHub-Repo-Klonen mit lokalem Ordnerwähler, `mkdir`, asynchronem Fortschritt & automatischer Registrierung**, sofortige Volltextsuche über alle Chats (SQLite FTS5), Markdown-Export, `Changes`-Diffs, zwischengespeichertes schnelles `git status` + natives `Commit & Push` sowie Branch-Verwaltung. Chatliste und Sprechblasen zeigen automatisch **Live-GitHub-PR-Status-Pills und Detail-Popups**, ergänzt um `/slash`-Befehle, Tipps- & Gesten-Leitfaden und MCP-/Skill-Statusboards.
- **Geräteübergreifender Cursor & Physische Peripherie**: Die Follow-Me-Cursor-Engine stimmt aktive Sitzungen intelligent zwischen Desktop und Smartphone ab. Die Hardware-Integration unter `integrations/yoooclaw/` ermöglicht tragbaren Push-to-Talk-Tasten, Sprache direkt in den aktiven Chat einzuspeisen.

### 7. Zero-Knowledge-E2EE, Regionsübergreifender Relay-Pool & Sicheres Push
- **Dauerhafte Subdomain, Regionsübergreifender E2EE-Relay-Pool & SSO ohne Neukopplung**: Verbindet sich sofort ohne `cloudflared` mit dem Zero-Knowledge-Multi-VPS-E2EE-Relay-Pool (verlustbewusste Multi-Sample-RTT-Messung, Hysterese-Pinning, schneller Aufwach-Check, automatisches Failover) und stellt deine **dauerhafte Subdomain (`https://<8hex>.multigravity.app`) für den direkten Zugriff auf die PC-Desktop-Workbench (Nicht-PWA)** bereit — inklusive zentralem SSO-Tresor & 503-Selbstheilung bei Knotenwechseln; unterstützt außerdem **[BYO-Relay](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Direct (Dual-Stack / Natives HTTPS)](docs/ipv6_direct_guide_en.md)**, lokales WLAN und Tailscale.
- **Gerätespezifisches 20-Sprachen-Push, 3-Modi-Live-Activity-Privatsphäre, Sperrbildschirm-Freigaben & 5-Pool-Kontingentwächter**: Natives **iOS APNs, Sperrbildschirm-Schnellfreigaben & Live Activities** (mit 30s-Drosselung für Routine-APNs und **3-stufiger Live-Activity-Privatsphäre: Alle anzeigen / Im Sperrbildschirm ausblenden / Alle ausblenden**) sowie **Android FCM**, lokalisiert **pro gekoppeltem Gerät** in **20 Sprachen (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (mit sauberem Englisch-Fallback); unterstützt **Push-Schwärzung (`MGY_PUSH_REDACT`)**, anpassbare Benachrichtigungen, Warnungen bei hängenden Aufgaben, eigene Titel für Hochrisiko-Hinweise, lautloses Entfernen bereits am Desktop erledigter Banner, alle 5 Kontingent-Pools und Ruhezustandsschutz während aktiver Aufgaben.
- **Zero-Knowledge-E2EE v2 & Local-First-Sicherheit**: Implementiert **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM mit Replay- und WebSocket-Sequenzschutz), Force-E2EE sowie strikte Klartext-Ablehnung über Relay-Routen (`HTTP 426`), ergänzt durch Keychain-/EncryptedSharedPreferences-Speicherung, Sperrlisten sensibler Pfade und WebSocket-Rate-Limiting.

---

## 🏛️ Architekturübersicht

```text
Mobile Clients (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ mgy Go Gateway ──▶ Antigravity Core (language_server)
```

| Schicht | Kernkomponenten | Beschreibung |
| :--- | :--- | :--- |
| **Mobile Clients** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Vollständige Chat-UI, transparenter E2EE-Transport, Sprachanrufe, Workflow-Boards, Kontingent- & Token-Analysen |
| **Lokales Gateway (`mgy`)** | Einzelnes Go-Binary (`cmd/gateway` / `internal/`) | Selbstheilende Instanzerkennung, E2EE-Relay-/WS-/ConnectRPC-Brücke, FTS5-Suche, Kontingent- & Push-Engine |
| **Remote & Hardware** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Regionsübergreifender E2EE-Relay-Pool, automatischer Cloudflare-Fallback, parallele Latenzmessung, Wearable-Sprachbrücke |

---

## 🛠️ CLI-Befehle & Konfiguration

```bash
mgy                  # Gateway im Vordergrund starten und Kopplungs-QR-Code ausgeben (Deutsch: mgy --lang de)
mgy service install  # Nativen Autostart-Hintergrunddienst registrieren (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Daemon-Status & Logs prüfen (unterstützt start / stop / restart / logs -f / uninstall)
mgy update           # mgy-Gateway prüfen & selbst aktualisieren (unterstützt feste Versionen, z. B. mgy update v1.3.9)
mgy pair             # Neuen Kopplungs-QR-Code erzeugen (unterstützt -copy / -uri / -hub für 6-stelligen Hub-Code)
mgy hub              # Multi-Host-Hub starten (scannt LAN-mgy-Hosts automatisch; unterstützt -headless)
mgy hub pair <name>  # Erkannten LAN-mgy-Host mit 6-stelligem Bestätigungscode koppeln
mgy cockpit          # Cockpit-Reporting-Dienst und Zugriffstoken konfigurieren
mgy cloudflare       # Cloudflare-Tunnel konfigurieren (Alias: mgy cf)
mgy list             # Gekoppelte Geräte auflisten
mgy clear all        # Alle gekoppelten Geräte widerrufen (oder: mgy clear <dev_id>)
mgy help             # Vollständige Befehlsliste und Startoptionen anzeigen
```

- **Standard-Konfigurationspfad**: `~/.multigravity/.env` (migriert automatisch älteres `~/.antigravity-mobile/`).
- **Wichtige Umgebungsvariablen**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` verhindert Ruhezustand während aktiver Aufgaben), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`, automatische Erkennung), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Weiterführende Dokumentation**: Entdecke den [Dokumentations-Hub](docs/README.md) — darunter den [Antigravity CLI (`agy`) Integration & Troubleshooting Guide](docs/agy_cli_guide_en.md), [Self-Hosted Relay (BYO-Relay) Guide](docs/self_hosted_relay_guide_en.md), [IPv6 Direct Guide](docs/ipv6_direct_guide_en.md), [Multi-Host Hub Guide](docs/hub_guide_en.md), [Installation & Operations Guide](docs/installation_and_testing_guide_en.md), [iOS Build Guide](docs/ios_build_guide_en.md) sowie die [language_server RPC Notes](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Gateway vollständig deinstallieren & Konfigurationen bereinigen</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Unterstützt `--keep-config`, um die Konfiguration zu behalten, oder `--keep-cf`, um die Cloudflare-Engine zu behalten)*
</details>

---

## 💻 Aus dem Quellcode bauen

```bash
make build          # Kompiliert bin/mgy
make run            # Startet eine lokale Testinstanz
make install-local  # Installiert das Binary nach ~/.local/bin/mgy
make test           # Führt Go-Unit- und Integrationstests aus
```

---

## ⚖️ Vergleich: Möglichkeiten, Google Antigravity mobil zu nutzen

| Funktion | Offizielles Antigravity Mobile & Web | Remote-Desktop (RDP / RustDesk / VNC) | Multi-Agent-Wrapper von Drittanbietern | **Multigravity (Nativer lokaler Begleiter · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **OS-, Geräte- & Regionssupport** | Erfordert iOS 26+ / Android 14+ (keine Android-WLAN-Tablets); ohne EWR, UK, Schweiz & Gemini Enterprise | Generischer Bildschirm-Viewer | Eigene Wrapper-UI (variiert) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (Smartphones & Tablets, Google Play & signierte APK) & Web; weltweit nutzbar inkl. EU/UK/CH/Enterprise** |
| **Sprachen & KI-Assistenz** | Reine englische Benutzeroberfläche | Spiegelt Desktop-UI | Anbieterabhängig | **20 native UI- & Push-Sprachen (inkl. Deutsch) + integrierte AI-Assist-Übersetzung & Prompt-Vorschläge** |
| **Sperrbildschirm-Freigaben & Dynamic Island** | Redigierte Standard-Pushs; kein Dynamic Island, keine Live Activities, keine Widgets | Keine (Viewer muss geöffnet werden) | Eingeschränkt / plattformabhängig | **Native APNs-Sperrbildschirm-Freigabe, Dynamic-Island-Live-Schritte, Live Activities, CarPlay & eigenständiges watchOS (`v1.3.9`)** |
| **5h/7d-Kontingent, Cache & Multi-Account** | Keine 5h/7d-Widgets, keine Token-Heatmap, kein Kontowechsel | Nur Desktop-Fenster | Oft ohne Antigravity-Kontingent-Sync | **5-Pool-5h/7d-Anzeigen, native iOS/Android-Widgets, 20-Wochen-Heatmap, Kontext-Aufschlüsselung & Multi-Account-Wechsel** |
| **Power-User-Workbench** | Kein PTY-Terminal, kein Git Commit/Push, kein Fork/Rollback, kein Live Voice, kein `/btw`, keine Audio/Video/ZIP-Uploads | Volle Desktop-GUI (Pinch-to-Zoom) | Ersetzt oder kapselt Harness / MCP / Skills | **PTY-Terminal, Git Commit & Push, Rollback/Fork, Vollduplex-Sprache, `/btw`-Drawer, Automations, 200MB Medien/ZIP & `/swarm`-Hive** |
| **Architektur, Cloud vs. Lokal & Datenschutz** | Closed-Source Google-Cloud-Relay & WebRTC; inkl. Cloud Remote Agents bei geschlossenem Laptop (Workspace standardmäßig aus) | Erfordert grafische Host-Sitzung & Anbieter-Relay | Abhängig von externer API / Backend | **Self-Hosted ConnectRPC (macOS/Linux/NAS/Windows) + Zero-Knowledge-E2EE (`mgy-e2ee-v1`) ohne OAuth-Token-Zugriff; kein Mobile-Re-Login bei PC-Kontowechsel, LAN/Tailscale/IPv6/`mgy-relay`-Docker (`v1.3.9`) & Hub** |
| **Lizenz, Kosten & Offline-Vorschau** | Kostenlos (mit Google-Konto); Closed-Source | Kostenlos / Kostenpflichtig | Kostenlos / Abo | **100 % kostenlos & MIT-Open-Source, null Telemetrie, keine Paywalls, integrierter 5s-Offline-Demo-Modus** |

## ❓ FAQ

- **Google hat eine offizielle Antigravity-Mobile-App veröffentlicht — warum Multigravity wählen (oder beides kombinieren)?**  
  Google hat im Dezember 2026 die native App **Antigravity Mobile** (`iOS 26+` / `Android 14+`) gestartet — stark, wenn du vor allem Cloud **Remote Agents** bei zugeklapptem Laptop nutzt. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/de.html](https://multigravity.app/de.html)) ergänzt sie konfliktfrei als **100 % kostenlose, MIT-lizenzierte Local-First-Workbench**, wenn du Folgendes brauchst: Verfügbarkeit in **EU (EWR), Großbritannien & Schweiz**, für **Gemini Enterprise** oder restriktive Workspace-Konten; Support für **iOS 17–25**, **Android 8–13**, **Android-Tablets** oder Installation über [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 Regionen) bzw. signierte APK; **20 native Sprachen (inkl. Deutsch, Japanisch & Hebräisch)** & KI-Übersetzung; **Dynamic-Island-Freigaben**, Live Activities und **iOS/Android-5h/7d-Kontingent-Widgets**; mobiles **PTY-Terminal, Git Commit & Push, Code-Rollback, Vollduplex-Sprache, `/btw` und 200MB Medien/ZIP-Uploads**; oder auditierbares **Zero-Knowledge-E2EE** über LAN, Tailscale, IPv6 oder eigenes Relay. *(Hinweis: Gleichnamige „Antigravity“-Store-Apps gehören zu Drohnen.)*
- **Worin unterscheidet sich Multigravity von `multigravity-pro` oder Wrappern wie T3 Code?**  
  Multigravity ist strikt ein **Mobil- & Remote-Begleiter** (CLI-Binary `mgy`, offizielle Website [multigravity.app/de.html](https://multigravity.app/de.html)) für deine offizielle lokale Antigravity-IDE/CLI — es ist **kein** Desktop-Multi-Profil-Launcher (`multigravity-pro`) und **kein** Drittanbieter-Coding-Harness. Deine offizielle lokale Antigravity-Instanz führt jeden Modellaufruf, jedes Skill, jeden MCP-Server und jeden `/swarm`-Worker nativ auf deinem eigenen Rechner aus.
- **Lädt Multigravity meinen Quellcode oder meine Google-Zugangsdaten in eine Drittanbieter-Cloud hoch?**  
  Nein. Multigravity extrahiert keine Google-Auth-Tokens und fungiert nicht als API-Proxy für Google-APIs. Alle Unterhaltungen, Diffs und Anhänge bleiben zwischen deinem Smartphone und dem lokalen `mgy`-Gateway auf deinem eigenen Computer. Remote-Relay-Verbindungen erzwingen Ende-zu-Ende-Verschlüsselung (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; Klartext wird mit HTTP 426 abgelehnt). Das optionale APNs-Push-Relay (`push.multigravity.app`) ist zustandslos und speichert weder Datenbanken noch Nachrichtenprotokolle.
- **Kann ich Multigravity ausprobieren, bevor ich das Desktop-Gateway installiere?**  
  Ja. Sowohl die offizielle **[iOS-App-Store-Version](https://apps.apple.com/app/id6835508934)** als auch **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** enthalten einen sofort nutzbaren **Offline-Demo-Modus**, mit dem du die Chat-Oberfläche, Freigabekarten, die `/swarm`-Hive-Topologie, Mermaid-Planprüfungen sowie Kontingent- und Token-Dashboards direkt vor der Kopplung erkunden kannst.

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

### ✈️ Telegram-Gruppe (Global · EN / DE / JP)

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
