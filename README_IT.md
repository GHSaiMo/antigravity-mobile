# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <b>Italiano</b> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Il compagno mobile e remoto full-stack per Google Antigravity AI Agent.**  
> Chat in tempo reale, approvazioni decisionali, workflow multi-agent, soglie di contesto e monitoraggio delle quote su iPhone, iPhone Duo, iPad, Android o browser mobile — ovunque e in qualsiasi momento.  
> ✨ **Punti di forza**: widget nativi **iOS e Android per quote 5h e settimanali**, **approvazioni con un tocco da Dynamic Island e schermata di blocco**, **Apple Watch autonoma (`v1.3.9`)** e **anteprima live localhost con selettore elementi da mobile** — 100% gratuito e open-source MIT in 20 lingue.  
> 🔒 **Ponte locale ufficiale ConnectRPC · Zero estrazione di credenziali**: il gateway locale in Go dialoga direttamente con il runtime ufficiale Antigravity sulla tua macchina tramite **ConnectRPC** locale — **senza mai estrarre token Google OAuth, senza mai fungere da proxy API e senza mai effettuare account pooling**. I percorsi tramite Relay impongono cifratura E2EE a conoscenza zero `mgy-e2ee-v1`, mentre il controllo opzionale delle quote per gli account secondari avviene solo su richiesta con caricamento lazy e zero polling in background.  
> 
> *Il repository si chiama `antigravity-mobile`, il marchio ufficiale del prodotto è **Multigravity** e lo strumento CLI globale è **`mgy`**.*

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
  <img src="images/it/hero.jpg" alt="Multigravity — Il compagno mobile nativo per Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Sito ufficiale</b>: <a href="https://multigravity.app/it.html">multigravity.app/it.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">Scarica per iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">Beta pubblica</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Scarica per Android</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Ultima versione v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Canale Beta</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">Gruppo WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Sostieni</a>
</p>

> 🎉 **Multigravity per iOS è ufficialmente disponibile sull'Apple App Store!**  
> Nessuna compilazione manuale né firma locale richiesta. Scarica direttamente dall'**[App Store](https://apps.apple.com/app/id6835508934)** (disponibile in 174 paesi e regioni, tra cui Italia, Svizzera e Stati Uniti; include una **Demo Mode offline** integrata senza alcuna configurazione) oppure unisciti alla **[Beta pubblica su TestFlight](https://testflight.apple.com/join/YM7f4aSK)** per provare in anteprima le ultime novità.

https://github.com/user-attachments/assets/57b8cbc6-64c2-4f97-a59f-db17f21d192c

---

## ⚡ Avvio rapido

### 1. Installa il gateway desktop / server (`mgy`)

Supporta **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / server headless)** e **Windows (x86_64)** con output nativo di installazione e disinstallazione in **English / 简体中文 / 日本語**. Rileva automaticamente i proxy locali e sceglie il download diretto da GitHub o mirror accelerati in base all'area geografica e alla raggiungibilità:

**Homebrew (macOS / Linux — consigliato):**
```bash
brew install GHSaiMo/tap/mgy
```

**Script in una riga (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Fallo installare al tuo AI Agent (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Oppure carica direttamente l'Agent Skill integrata: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Per gli utenti nella Cina continentale (Accelerazione tramite mirror)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Preferisci un'interfaccia grafica con icona nella barra di sistema?** Prova il companion desktop open-source mantenuto in modo indipendente dalla community **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (supporta Windows / macOS / Linux, interfaccia e tray in 20 lingue, gestisce il binario ufficiale `mgy` senza finestra console — [scopri di più](#community-ecosystem)).

### 2. Installa o apri il client mobile / Web
- **iOS**: 🎉 Rilasciato ufficialmente sull'Apple App Store! Installa con un tocco dall'**[App Store](https://apps.apple.com/app/id6835508934)** (interfaccia nativa in **20 lingue: 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), partecipa alla **[Beta pubblica TestFlight](https://testflight.apple.com/join/YM7f4aSK)** oppure installa via sideload l'ultima `Multigravity-*-unsigned.ipa` dal **[Canale Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** (l'IPA non firmato è disponibile solo nel canale Beta; la versione stabile iOS è distribuita tramite App Store; per compilare dai sorgenti consulta la [Guida alla compilazione locale iOS e debug su dispositivo](docs/ios_build_guide_en.md)).
- **Android**: 🎉 Disponibile ufficialmente su **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` in 177 paesi/regioni con Modalità Demo offline); oppure scarica `Multigravity-v1.3.9.apk` direttamente da [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (firmato con il nostro keystore privato di rilascio, con aggiornamenti in-app verificati via SHA-256 in **Impostazioni → Informazioni → Versione** e tracciamento tramite [Obtainium](https://github.com/ImranR98/Obtainium); chi utilizza `v1.2.7`–`v1.3.8` aggiorna direttamente sul posto, mentre chi usa `v1.2.6` o versioni precedenti deve disinstallare una sola volta prima di installare).
- **Web desktop PC / PWA mobile**: Nessuna app da installare. Apri il tuo sottodominio permanente dedicato (`https://<8hex>.multigravity.app`) mostrato nella console di `mgy` per usare il **Desktop Workbench completo (non-PWA)** su PC oppure aggiungi la PWA mobile (`/?view=pwa`) alla schermata Home — completamente protetta da E2EE e capace di seguire i cambi di nodo senza nuova associazione.
- **🧪 Canale Beta continuo (Anteprima / Sideload)**: Visita il **[Canale Beta GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** permanente per scaricare i binari gateway più recenti, l'APK Android Beta firmato con la stessa chiave e l'**IPA iOS non firmato**. Su desktop esegui `mgy update --beta` (o installa con `MGY_CHANNEL=beta`) per seguire le beta — gli utenti della versione stabile non vengono mai coinvolti e `mgy update` riporta al canale stabile in qualsiasi momento.

### 3. Avvia e scansiona il codice QR per associare
```bash
mgy
```
Avviato in primo piano, `mgy` si connette automaticamente al pool Relay E2EE multi-regione (**senza bisogno di `cloudflared`**), mostra il tuo **sottodominio permanente dedicato (`https://<8hex>.multigravity.app`)** e stampa un codice QR monouso da scansionare da smartphone o aprire nel browser PC.

- **Associare un secondo host / server Linux headless**: Esegui `mgy` sulla macchina aggiuntiva (oppure `mgy pair -uri` via SSH per ottenere un URI `agy://pair?...` su una sola riga). Nella lista chat dell'app mobile, **tieni premuto il titolo `Multigravity` in alto** per aprire il selettore host e tocca **Aggiungi host** — scansiona il codice QR, tocca **Inserisci o incolla il link di associazione** in basso per importare l'intero URI `agy://pair?...` con un solo tocco, oppure apri direttamente il deep link `agy://pair?...` senza disassociare l'host corrente.

---

## 🖼️ Galleria dell'interfaccia

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_01_home_apns.jpg" alt="Panoramica unificata e push APNs nativi" /><br/><b>Panoramica & Push APNs</b><br/><sub>Avvisi di approvazione APNs nativi, badge di stato, attività in background e barra quota 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_02_island_widget.jpg" alt="Dynamic Island e widget della schermata Home" /><br/><b>Dynamic Island & Widget</b><br/><sub>Stato compatto nella Dynamic Island + widget Home 4×4 Quote e chat attive</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_03_island_approval.jpg" alt="Approvazione con un tocco dalla Dynamic Island" /><br/><b>Approvazione Dynamic Island</b><br/><sub>Pressione prolungata per espandere e Consenti o Rifiuta comandi critici lontano dalla scrivania</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_04_lockscreen_live.jpg" alt="Live Activity su schermata di blocco e APNs" /><br/><b>Live Activity su blocco schermo</b><br/><sub>Avanzamento live dei passaggi e pulsanti Consenti/Rifiuta abbinati agli APNs nativi</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_05_quota_accounts.jpg" alt="Quote in tempo reale e selettore multi-account" /><br/><b>Account & Quote</b><br/><sub>Indicatori di consumo 5h / settimanale e passaggio rapido tra account Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_06_token_history.jpg" alt="Cronologia Token e heatmap di 20 settimane" /><br/><b>Cronologia Token & Spesa</b><br/><sub>Heatmap di 20 settimane, tasso di Cache Hit e ripartizione Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_07_model_picker.jpg" alt="Selettore modelli a doppia colonna Gemini 4 Neon" /><br/><b>Selettore modelli a 2 colonne</b><br/><sub>Scelta rapida di Gemini 4 Neon (Extra/High), Orchestrator e Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_08_cmd_approval.jpg" alt="Controllo di sicurezza per comandi critici in produzione" /><br/><b>Controllo approvazione comandi</b><br/><sub>Riepilogo preflight in sola lettura + anteprima esatta del comando con Consenti/Rifiuta</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_09_swarm_hive.jpg" alt="Grafo pixel nativo Swarm Hive" /><br/><b>Swarm Hive nativo</b><br/><sub>Topologia Hive <code>/teamwork</code> di livello desktop, api pixel e bacheca condivisa live</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_10_plan_mermaid.jpg" alt="Revisione del piano, Mermaid e Procedi" /><br/><b>Revisione piano & Procedi</b><br/><sub>Diagrammi di flusso Mermaid offline + piano di implementazione con tocco unico Procedi</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_11_workflow_subagents.jpg" alt="Sub-agent paralleli in workflow multi-agent" /><br/><b>Workflow multi-agent</b><br/><sub>Schede di stato dei sub-agent paralleli, contatori live dei passaggi e accesso rapido ai dettagli</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/it/screen_12_changes_diff.jpg" alt="Modifiche di sessione e revisione Diff del codice" /><br/><b>Modifiche & Code Diff</b><br/><sub>Pannello compatto dei file modificati con delta righe e Diff inline del codice</sub></td>
  </tr>
</table>

> *Tutti gli screenshot sopra sono acquisiti dalla **Demo Mode offline** integrata (interfaccia nativa italiana in tema scuro, allineata ai protocolli Antigravity 2.39.0 con Dynamic Island, Live Activity su schermata di blocco e widget Home iOS) — provala subito prima dell'associazione.*

### 📱 Supporto nativo per iPhone Duo pieghevole

Progettato su misura per **iPhone Duo** e iOS 27.1+: lo schermo esterno compatto sfrutta la barra verticale laterale nativa e il titolo di navigazione centrato; aprendolo in piano passa a un'area di lavoro proporzionale a due pannelli da 342 pt con barra superiore unificata; in **modalità Libro a 90°** il divisore si allinea esattamente alla piega fisica della cerniera tramite `ReservedRegion (.division)`, mentre `ChatSessionStore` conserva senza interruzioni flussi attivi, bozze e posizione di scorrimento durante ogni piegatura, apertura e rotazione.

<p align="center">
  <img src="images/it/duo_showcase.jpg" alt="Multigravity per iPhone Duo — Schermo esterno compatto e area di lavoro a due pannelli allineata alla cerniera in modalità Libro" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/it/duo_01_inner_workflow.jpg" alt="iPhone Duo aperto: workflow a due pannelli con sub-agent paralleli" /><br/><b>Aperto · Sub-Agent</b><br/><sub>Barra laterale 342 pt + barra unificata: segui sessioni globali e quota 5h accanto agli agent paralleli</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/it/duo_02_inner_mermaid.jpg" alt="iPhone Duo aperto: piano Mermaid offline e Procedi con un tocco" /><br/><b>Aperto · Piano Mermaid</b><br/><sub>Esamina diagrammi architetturali Mermaid scuri e metriche sull'ampia tela, poi tocca Procedi</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/it/duo_03_inner_step_plan.jpg" alt="iPhone Duo aperto: scheda piano passaggi e timer live" /><br/><b>Aperto · Piano passaggi</b><br/><sub>Checklist live di livello desktop, timer di avanzamento e attività in background affiancate</sub></td>
  </tr>
</table>

---

## ✨ Funzionalità principali

### 1. Streaming in tempo reale uniforme, Launchpad e suite AI Assist su tutte le piattaforme
- **4 superfici coperte, UI nativa in 20 lingue e Multi-Gateway disaccoppiato**: **iOS** nativo (SwiftUI / Swift 6, con adattamento pieghevole **iPhone Duo** e Azioni rapide della schermata Home), **Android** nativo (Jetpack Compose Material 3), **PWA Web** integrata senza build e **Desktop Workbench (`/`)** — con negoziazione automatica tra **20 lingue (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** e fallback pulito all'inglese, **cambio multi-host disaccoppiato** (scorrimento orizzontale sul titolo, selettore host centrato e avvisi di approvazione dagli host in background) e **auto-aggiornamento remoto del gateway `mgy` con un tocco** in **Impostazioni → Informazioni → Aggiornamenti host**.
- **Launchpad nuova chat a due stati e sincronizzazione modelli per account**: passa con fluidità da Focus compatto a Esplorazione estesa con comandi slash fissati, modelli di prompt, launcher di workflow e scorciatoie sincronizzate tra dispositivi; sincronizza **modello principale e secondario per singolo account** su tutti i tuoi dispositivi.
- **Suite AI Assist**: alimentata senza stato tramite RPC locale Antigravity (zero sessioni extra, interruttori sincronizzati tra dispositivi) con supporto a **chiavi API personalizzate, cataloghi provider del gateway e selezione remota `/models`**: **Traduzione intelligente** (titoli tradotti automaticamente, capitoli della struttura, **traduzione lazy di passaggi e ragionamento solo all'espansione per evitare sprechi di Token**, Live Focus e Live Activity iOS — disattivata di default sui dispositivi in inglese e rivolta dinamicamente a italiano, cinese semplificato/tradizionale, giapponese, turco o altre lingue di sistema), **Suggerimenti per il prompt successivo** (chip inline con tocco per inserire e barra di avanzamento a pressione prolungata di 1,2 s per inviare) e **Reidratazione post-`/compact`** (Hooks leggeri locali `PreInvocation` che ripristinano una sola volta il contesto recente dopo `/compact`).
- **Scheda piano passaggi di livello desktop, KaTeX offline e compositore a schermo intero su richiesta**: **Schede piano passaggi** native, righe di avanzamento espandibili `Working`, **compositore a schermo intero non distruttivo su richiesta**, **modalità di ordinamento chat**, **pausa dello scorrimento automatico durante lo scroll manuale**, **struttura completa dei turni, cache su disco della finestra finale** e decodifica streaming di traiettorie >64 MiB; evidenziazione sintattica per oltre 180 linguaggi, codice inline ad alto contrasto in modalità chiara (`#D97706`), Diff di codice parola per parola, **rendering matematico KaTeX offline (con `mhchem` e font inclusi)**, autoriparazione Mermaid, **anteprime immagini HD a due livelli**, **schede di anteprima HTML interattive**, **MCP Apps (`ui://`) / Generative UI** con tema iniettato e anteprime PDF con caricamento lazy.

### 2. Decisioni critiche, capacità Antigravity 2.39.0 e sinergia tra modelli
- **Schede decisionali interattive, permessi per conversazione e anteprima Diff ad alto rischio**: supporto completo a `ask_question` a scelta singola e **multipla**, approvazioni di comandi critici con intestazione riepilogativa e anteprime Diff comprimibili, **fissaggio delle approvazioni nella Agent Inbox**, autorizzazioni di scrittura mirate, **modalità di permesso per singola conversazione** (`Review` / `Auto` / `Turbo` tramite tocco ciclico o selettore scorrevole), revoca dei permessi plugin e autorizzazione con un clic per workspace non attendibili.
- **Parità completa con Antigravity 2.39.0**: supporto nativo per **Gemini 4 Neon** (livello `XHigh`), **Orchestrator (Neon / Carbon / Argon)** raggruppato in sottomenu, Hydrogen, Carbon e Claude 5.5 con quota del pool inline; in più **Browser Live View con controllo touch**, **gestione host SSH remoti**, **scoperta Marketplace e completamento OAuth di Plugin/MCP**, ricerca file e codice nel workspace, snapshot degli artefatti, PR su Worktree e rilevamento automatico del bridge vocale `agy CLI`.
- **Approvazione piani, cassetto incassato `/btw`, multi-slash e archiviazione**: esecuzione con un clic tramite `Procedi`, **archiviazione conversazioni**, ramificazione Fork/Worktree, rollback del codice e **più comandi `/slash` ordinati** nello stesso messaggio; **cassetto di ramo `/btw` ridisegnato con dorsale ad albero** e inserimento rapido nella chat principale, più pillole `/skill` con anteprima al tocco.

### 3. Workflow multi-agent, bacheca Swarm, terminale e automazioni
- **Ciclo di vita dinamico dei workflow (`run_workflow`)**: avvio rapido da modelli integrati; intercettazione degli script Python di orchestrazione con schede di approvazione di sicurezza; visualizzazione live di pipeline a fasi, griglie raggruppate di sub-agent paralleli con il **modello effettivamente in esecuzione** per ciascun agent, log di terminale e artefatti JSON strutturati. Tocca la barra di stato di un sub-agent attivo per aprire subito i dettagli.
- **Bacheca Swarm e terminale live**: bacheca di collaborazione Swarm (`/swarm`) di livello desktop con paginazione, **elenchi Markdown annidati e pulsante flottante per tornare in fondo**, più **sessioni Swarm attive portate in cima con badge animati ad api pixel**; stream WebSocket di terminale PTY nativo, attivazione dinamica dei server MCP, gestione CRUD delle Agent Memories e controlli dei sub-agent browser.
- **Automazioni allineate al desktop e Centro attività globale**: crea automazioni su tutte le piattaforme tramite **Crea con prompt** o editor cron (fumetti dei prompt delle attività pianificate compressi di default ed espandibili al tocco, backup di scansione locale offline e pulsante «Esegui ora»); monitora le attività globali in background con log di terminale in tempo reale.

### 4. Voce full-duplex in tempo reale e interazione multimodale
- **Chiamate vocali in tempo reale, dettatura e lettura vocale**: protocollo vocale full-duplex in tempo reale di Antigravity supportato su tutte le piattaforme (su iOS include cancellazione hardware dell'eco acustico / AEC); dettatura vocale in streaming, narrazione audio delle risposte, sottotitoli dal vivo, interruzione naturale durante il dialogo e velocità di riproduzione regolabile.
- **Input multimodali e artefatti**: supporto alle menzioni di contesto `@`, selettore album con **selezione multipla a trascinamento e scorrimento automatico sui bordi**, caricamento audio/video (`≤200 MB`, incluse note vocali `.amr`) e file generici (`≤50 MB`) su **streaming E2EE `req-bin2` con avanzamento reale e ritentativo idempotente**; **estrazione intelligente di archivi ZIP della cronologia WeChat, cache offline degli archivi e resa tipografica nativa**; popup unificato di selezione libera del testo su tutte le piattaforme; scansione documenti su iOS; generazione immagini AI; e condivisione in un clic di poster lunghi con 7 temi curati (tra cui Solarized Light, Nord, ecc.).

### 5. Analisi del contesto e dashboard delle quote
- **Analisi del contesto in tempo reale, riepilogo Token e throughput**: la barra superiore della chat mostra anelli live di utilizzo del contesto, **ispezione dettagliata del contesto con salti cliccabili ai 3 passaggi più onerosi**, riepilogo Token di sessione, soglie di compattazione e metriche `TTFT / TPS`, con schede di salvataggio automatico `/compact` in un tocco vicino al limite.
- **Aggiornamento quote a basso impatto, riserve di reset, easter egg letterario e grafici scorrevoli**: monitoraggio in tempo reale delle quote Claude / Gemini (5h e settimanale) e Argon con **riserve di reset quota** in sola lettura; l'account attivo legge direttamente dal LS locale, mentre gli account di riserva evitano qualsiasi polling in background usando un **aggiornamento lazy su richiesta ogni 10 minuti** tramite WebSocket locale di **Cockpit Tools v1.5+**. Supporta il **passaggio manuale tra i tuoi account** (nessun account pooling automatizzato), stime dinamiche di costi e quote, un **carosello scorrevole a 3 viste per la cronologia Token**, un **easter egg letterario mondiale sui Token in 5 lingue** e poster di report WYSIWYG.
- **Widget completi Quote e Chat attive + Live Activity CarPlay (iOS)**: suite WidgetKit completa con `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) e **`AgentStatusWidget` (Chat attive `Small`–`Large`)** su iPhone, iPad, StandBy, widget CarPlay iOS 26 e scrivania macOS — con saldi live 5h/7g, conto alla rovescia del reset, aggiornamento con un tocco e stato multi-sessione; la dashboard CarPlay e la Raccolta smart di Apple Watch mostrano inoltre passaggi attivi su due righe ad alto contrasto e avvisi di approvazione.

### 6. Ciclo di ingegneria mobile ed ecosistema hardware
- **Gestione codice e workspace**: filtro inline per progetti/chat nella lista principale, creazione di workspace locali, **clonazione repository GitHub ridisegnata con selettore cartella locale, `mkdir`, avanzamento asincrono e registrazione automatica**, ricerca full-text istantanea in tutte le conversazioni (SQLite FTS5), esportazione Markdown, Diff in `Modifiche`, `git status` veloce in cache + `Commit & Push` nativo e gestione rami Git. La lista chat e i fumetti mostrano automaticamente **pillole live sullo stato delle PR GitHub con popup di dettaglio**, insieme ai comandi `/slash`, alla guida a suggerimenti e gesti e alle bacheche di stato MCP / Skill.
- **Cursore cross-device e periferiche fisiche**: il motore Follow-Me arbitra in modo intelligente le sessioni attive tra desktop e mobile. L'integrazione hardware in `integrations/yoooclaw/` consente a pulsanti push-to-talk indossabili di inviare la voce direttamente nella sessione attiva.

### 7. E2EE a conoscenza zero, pool Relay multi-regione e notifiche push sicure
- **Sottodominio permanente dedicato, pool Relay E2EE multi-regione e SSO senza riassociazione**: si connette subito al pool Relay E2EE multi-VPS a conoscenza zero senza alcuna dipendenza da `cloudflared` (sondaggio RTT multicampione sensibile alle perdite, pinning con isteresi, verifica rapida al risveglio, failover automatico), esponendo il tuo **sottodominio permanente (`https://<8hex>.multigravity.app`) per l'accesso diretto al Desktop Workbench su PC (non-PWA)** con vault SSO centrale e autoriparazione 503 al cambio nodo; supporta anche **[BYO-Relay](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Direct (Dual-Stack / HTTPS nativo)](docs/ipv6_direct_guide_en.md)**, Wi-Fi LAN e Tailscale.
- **Push per dispositivo in 20 lingue, privacy Live Activity a 3 modalità, approvazioni su schermata di blocco e sentinella quote a 5 pool**: **APNs iOS nativo, approvazioni rapide su schermata di blocco e Live Activity** (con throttling di 30 s per gli APNs di routine e **privacy del riepilogo Live Activity a 3 modalità: Mostra tutto / Nascondi a schermo bloccato / Nascondi tutto**) e **FCM Android**, localizzati **per singolo dispositivo associato** in **20 lingue (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (con fallback pulito all'inglese); supporta **oscuramento delle notifiche push (`MGY_PUSH_REDACT`)**, preferenze personalizzabili, avvisi di attività bloccata, titoli distinti per gli avvisi critici, rimozione silenziosa delle notifiche già gestite sul desktop, tutti e 5 i pool di quota e prevenzione dello standby dell'host durante l'esecuzione delle attività.
- **E2EE v2 a conoscenza zero e sicurezza Local-First**: implementa **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM con protezione anti-replay e sequenza WebSocket), Force-E2EE e rifiuto rigoroso del testo in chiaro sui percorsi Relay (`HTTP 426`), con archiviazione su Keychain / EncryptedSharedPreferences, blacklist di percorsi sensibili e rate limiting WebSocket.

---

## 🏛️ Panoramica dell'architettura

```text
Client mobili (iOS / Android / PWA) ──[LAN / Tailscale / Relay E2EE a conoscenza zero / Cloudflare HTTPS]──▶ Gateway Go mgy ──▶ Core Antigravity (language_server)
```

| Livello | Componenti chiave | Descrizione |
| :--- | :--- | :--- |
| **Client mobili** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Interfaccia conversazionale completa, trasporto E2EE trasparente, chiamate vocali, bacheche workflow, audit di quote e Token |
| **Gateway locale (`mgy`)** | Binario Go singolo (`cmd/gateway` / `internal/`) | Rilevamento istanza auto-riparante, ponte Relay E2EE / WebSocket / ConnectRPC, ricerca FTS5, motore quote e notifiche push |
| **Remoto e hardware** | Relay a conoscenza zero (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Pool Relay E2EE multi-regione, fallback Cloudflare automatico, misura parallela della latenza, ponte vocale per dispositivi indossabili |

---

## 🛠️ Comandi CLI e configurazione

```bash
mgy                  # Avvia il gateway in primo piano e stampa il codice QR di associazione (italiano: mgy --lang it)
mgy service install  # Registra il servizio nativo in avvio automatico (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Controlla stato e log del daemon (supporta start / stop / restart / logs -f / uninstall)
mgy update           # Verifica e aggiorna automaticamente il gateway mgy (supporta versioni specifiche, es. mgy update v1.3.9)
mgy pair             # Genera un nuovo codice QR di associazione (supporta -copy / -uri / -hub per un codice Hub a 6 caratteri)
mgy hub              # Avvia l'Hub multi-host (scansiona automaticamente gli host mgy in LAN; supporta -headless)
mgy hub pair <name>  # Associa un host mgy rilevato in LAN con un codice di conferma a 6 caratteri
mgy cockpit          # Configura il servizio di reporting Cockpit e il relativo token di accesso
mgy cloudflare       # Configura il tunnel Cloudflare (alias: mgy cf)
mgy list             # Elenca i dispositivi associati
mgy clear all        # Revoca tutti i dispositivi associati (oppure: mgy clear <dev_id>)
mgy help             # Mostra l'elenco completo dei comandi e delle opzioni di avvio
```

- **Percorso di configurazione predefinito**: `~/.multigravity/.env` (migra automaticamente il vecchio percorso `~/.antigravity-mobile/`).
- **Variabili d'ambiente principali**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` impedisce lo standby durante le attività), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`, rilevamento automatico), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Documentazione avanzata**: Esplora il [Centro documentazione](docs/README.md) — tra cui la [Guida all'integrazione e risoluzione problemi Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), la [Guida al Relay self-hosted (BYO-Relay)](docs/self_hosted_relay_guide_en.md), la [Guida IPv6 Direct](docs/ipv6_direct_guide_en.md), la [Guida all'Hub multi-host](docs/hub_guide_en.md), la [Guida di installazione e gestione](docs/installation_and_testing_guide_en.md), la [Guida alla compilazione iOS](docs/ios_build_guide_en.md) e le [Note di integrazione RPC `language_server`](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Disinstallare completamente il gateway e rimuovere le configurazioni</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Supporta `--keep-config` per conservare la configurazione o `--keep-cf` per conservare il motore Cloudflare)*
</details>

---

## 💻 Compilazione dai sorgenti

```bash
make build          # Compila bin/mgy
make run            # Avvia un'istanza di test locale
make install-local  # Installa il binario in ~/.local/bin/mgy
make test           # Esegue i test unitari e di integrazione Go
```

---

## ⚖️ Confronto: modi per usare Google Antigravity da mobile

| Funzionalità | Antigravity Mobile e Web ufficiale | Desktop remoto (RDP / RustDesk / VNC) | Wrapper multi-agente di terze parti | **Multigravity (Compagno locale nativo · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **OS, dispositivi e regioni** | Richiede iOS 26+ / Android 14+ (niente tablet Android Wi-Fi); esclusi SEE, Regno Unito, Svizzera e Gemini Enterprise | Visualizzatore generico di schermo | Interfaccia wrapper separata (varia) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (telefoni e tablet, Google Play e APK firmato) e Web; funziona ovunque incl. UE/UK/CH/Enterprise** |
| **Lingue e AI Assist** | Interfaccia solo in inglese | Rispecchia l'interfaccia desktop | Dipende dal fornitore | **20 lingue native per UI e notifiche (incl. italiano) + traduzione on-demand AI Assist e suggerimenti prompt** |
| **Approvazioni da schermata di blocco e Dynamic Island** | Notifiche standard oscurate; niente Dynamic Island, Live Activities né widget | Nessuna (serve aprire il viewer) | Limitato / varia per piattaforma | **Consenti/Nega APNs su schermata di blocco, Dynamic Island dal vivo, Live Activities, CarPlay e watchOS autonomo (`v1.3.9`)** |
| **Quote 5h/7g, cache e multi-account** | Nessun widget quota 5h/7g, nessuna heatmap token, nessun cambio account | Solo finestra desktop | Spesso manca la sincronizzazione quote | **Indicatori 5 pool 5h/7g, widget nativi iOS/Android, heatmap 20 settimane, dettaglio contesto e cambio account** |
| **Strumenti Workbench avanzati** | Niente terminale PTY, Git Commit/Push, Fork/Rollback, Live Voice, `/btw` o upload audio/video/ZIP | GUI desktop completa (con zoom) | Sostituisce o incapsula harness / MCP / skills | **Terminale PTY, Git Commit & Push, Rollback/Fork, voce full-duplex, pannello `/btw`, Automazioni, media/ZIP 200MB e `/swarm` Hive** |
| **Architettura, Cloud vs Locale e privacy** | Closed-source via relay cloud Google e WebRTC; include Cloud Remote Agents a PC spento (Workspace disattivo di default) | Richiede sessione grafica aperta e relay commerciale | Dipende da API / backend di terze parti | **ConnectRPC self-hosted (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) senza esporre token OAuth; nessun re-login mobile al cambio account PC, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) e Hub** |
| **Licenza, costo e anteprima offline** | Gratuito (con Account Google); closed-source | Gratuito / A pagamento | Gratuito / Abbonamento | **100% Gratuito e open-source MIT, zero telemetria, nessun paywall, Modalità Demo offline da 5s integrata** |

## ❓ Domande frequenti (FAQ)

- **Google ha lanciato l'app ufficiale Antigravity Mobile — perché scegliere Multigravity (o usarle insieme)?**  
  Google ha rilasciato l'app nativa **Antigravity Mobile** nel dicembre 2026 (`iOS 26+` / `Android 14+`), ottima se vuoi eseguire **Remote Agents** nel cloud Google a laptop chiuso. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/it.html](https://multigravity.app/it.html)) la affianca senza conflitti come **workbench mobile local-first 100% gratuito e open-source MIT**, ideale se ti servono: disponibilità in **UE (SEE) / Regno Unito / Svizzera**, **Gemini Enterprise** o Workspace bloccati; supporto **iOS 17–25**, **Android 8–13**, **tablet Android** o installazione da [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 regioni) o APK firmato; **20 lingue native (incl. italiano, giapponese ed ebraico)** e traduzione AI; **approvazioni su Dynamic Island**, Live Activities e **widget quote 5h/7g iOS/Android**; **terminale PTY, Git Commit & Push, rollback codice, voce full-duplex, `/btw` e media/ZIP da 200MB** da smartphone; oppure **E2EE a conoscenza zero** verificabile su LAN, Tailscale, IPv6 o relay autogestito. *(Nota: le app store omonime "Antigravity" riguardano droni.)*
- **In cosa si differenzia Multigravity da `multigravity-pro` o da wrapper di terze parti come T3 Code?**  
  Multigravity è rigorosamente un **compagno mobile e remoto** (binario CLI `mgy`, sito ufficiale [multigravity.app/it.html](https://multigravity.app/it.html)) per il tuo IDE/CLI locale ufficiale Antigravity — **non** è un launcher desktop multi-profilo (`multigravity-pro`) e **non** è un harness di coding di terze parti. La tua istanza locale ufficiale di Antigravity esegue nativamente sulla tua macchina ogni chiamata ai modelli, ogni Skill, ogni server MCP e ogni worker `/swarm`.
- **Multigravity carica il mio codice sorgente o le credenziali Google su un cloud di terze parti?**  
  No. Multigravity non estrae alcun token di autenticazione Google e non inoltra le API Google. Tutte le conversazioni, i Diff e gli allegati restano tra il tuo telefono e il gateway locale `mgy` in esecuzione sul tuo computer. Le connessioni tramite Relay remoto impongono cifratura end-to-end (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; il traffico in chiaro viene respinto con HTTP 426). Il Relay push APNs opzionale (`push.multigravity.app`) è stateless e non conserva alcun database né log dei messaggi.
- **Posso provare Multigravity prima di installare il gateway desktop?**  
  Sì. Le versioni ufficiali sull'**[App Store iOS](https://apps.apple.com/app/id6835508934)** e su **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** includono una **Demo Mode offline** senza configurazione, così puoi esplorare subito l'interfaccia chat, le schede di approvazione, la topologia Hive `/swarm`, la revisione dei piani Mermaid e le dashboard di quote e Token prima di effettuare l'associazione.

---

<a id="community-ecosystem"></a>
## 🧩 Ecosistema della community

Oltre al leggero gateway CLI ufficiale `mgy`, gli sviluppatori della community realizzano strumenti companion open-source indipendenti basati sul [contratto ufficiale CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (di [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Presentazione #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Un client leggero con GUI e system tray per il gateway ufficiale `mgy` (Tauri v2 + Rust + React). Riutilizza il binario ufficiale `mgy` e la directory dati `~/.multigravity` senza modificare la logica principale del gateway. Supporta la permanenza nella tray (rilasciando automaticamente la WebView alla chiusura della finestra), supervisione dei processi senza finestra console con pulizia dei processi orfani, presa in carico con un clic di istanze esterne/servizi in background, abbinamento QR ad alta definizione con stato in tempo reale, revoca di dispositivi online/offline, log live oscurati, modifica visuale di `.env` con allowlist, download di `mgy` in un clic (verificato SHA-256), accelerazione via proxy/mirror e localizzazione completa in **20 lingue** per interfaccia e tray allineata a `mgy` (incluso layout RTL per arabo ed ebraico). Disponibile per **Windows (x64)** (installer e portatile), **macOS (Apple Silicon)** (`.dmg`) e **Linux (x64)** (`.deb` e `.AppImage`).

> ℹ️ I progetti elencati sono mantenuti in modo indipendente dai contributori della community e non sono artefatti ufficiali di questo repository. Per segnalazioni di bug o richieste di funzionalità, apri una Issue direttamente nel repository del progetto corrispondente.

---

<a id="telegram-group"></a>
## 💬 Comunità e feedback

### ✈️ Gruppo Telegram (Internazionale · EN / IT / JP)

Unisciti al nostro gruppo Telegram ufficiale **[t.me/mgyapp](https://t.me/mgyapp)** per segnalazioni di bug, proposte di funzionalità, discussioni e novità sui rilasci!

<a id="wechat-group"></a>
### 💬 Gruppo utenti WeChat

Scansiona prima il codice QR qui sotto in WeChat per aggiungere il contatto e scrivi **`mgy`** nella nota di richiesta amicizia per ricevere l'invito al **gruppo utenti WeChat mgy**. Se non riesci ad aggiungere questo account, apri il codice QR di riserva qui sotto:

<p align="center">
  <img src="images/wechat_group.jpg" alt="Codice QR gruppo WeChat Multigravity (indica mgy per l'invito al gruppo)" width="260" />
</p>

<details>
  <summary>Non riesci ad aggiungerlo? Mostra il codice QR WeChat di riserva</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Codice QR WeChat di riserva Multigravity (indica mgy per l'invito al gruppo)" width="260" /><br/>
    <sub>Se non riesci ad aggiungere il contatto sopra, scansiona questo codice di riserva indicando <b>mgy</b> nella richiesta.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Sostieni il progetto

**Multigravity** è completamente gratuito, open source, privo di pubblicità e senza alcun paywall sulle funzionalità principali. Se ti fa risparmiare tempo nel lavoro quotidiano, considera di offrire un caffè all'autore su **Ko-fi** (PayPal / Visa / Mastercard, 0% di commissione piattaforma) o **Afdian** (WeChat Pay / Alipay) — ogni contributo copre direttamente i costi continui di infrastruttura:

- 🌐 **Pool globale multi-regione di Relay a conoscenza zero (`mgy-relay`)** e traffico VPS
- 🔔 **Relay di notifiche push / APNs**, infrastruttura Cloudflare e hosting del dominio ufficiale
- 🍎 **Abbonamento annuale Apple Developer Program** (per la distribuzione ufficiale su App Store iOS e TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Sostieni Multigravity su Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Sostieni Multigravity su Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Ringraziamenti

Il percorso di Multigravity, dalla prima scintilla a un compagno multipiattaforma completo, non sarebbe stato possibile senza l'ispirazione, il supporto della comunità e i contributi dei seguenti partner:

- **[@k7airos](https://github.com/k7airos) (Akang · Fondatore della comunità Zaozao Jishi / 早早集市)**: Grazie per aver creato e fatto crescere la comunità in cui è nata l'idea di Multigravity nel settembre 2026 — dal primissimo prototipo e dal primo rilascio open source fino ai primi test sul campo e alle discussioni su accesso remoto e tunneling. Akang ha inoltre contribuito con la primissima pull request della comunità su questo repository ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), correggendo il failover di rete da cellulare a Tailscale/VPN su iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Sostenitore e tester chiave della prima ora che ha portato idee progettuali centrali per la cifratura E2EE delle notifiche push e l'hub di aggregazione multi-nodo (`mgy hub`), oltre ad audit approfonditi dell'architettura e dei confini di sicurezza dell'Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Sostenitore e co-costruttore chiave della prima ora (attivo con continuità dalla PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), autore di numerose analisi approfondite su bug reali multipiattaforma ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) e di miglioramenti decisivi per stabilità e funzionalità — tra cui l'eliminazione del lag di digitazione nelle lunghe chat iOS, il potenziamento della Post-Compact Rehydration con filtro per progetto, il visualizzatore/interruttore in sola lettura per Lifecycle Hooks e i fix per la sincronizzazione dei permessi di notifica e le schede zombie di Live Activity su iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), ecc.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Sostenitore e tester chiave della prima ora che ha contribuito al troubleshooting sul campo fin da novembre 2026 — risolvendo il crash della scheda Plugin su mobile e aggiungendo la compatibilità con l'indice account SQLite di Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — per poi rafforzare l'affidabilità del backend su data race dell'Hub e migrazione IP dei nodi, ordinamento delle sonde Relay, coerenza della cache del pannello quote, rilevamento di istanze inattive in Inspector e rotazione dei log su Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Contributore open source di primo piano che ha apportato miglioramenti estesi lungo l'intero stack, rifinendo in particolare l'**esperienza frontend iOS e i dettagli di interazione** — tra cui il compositore a schermo intero in loco effetto vetro satinato, le menzioni `@` sensibili al cursore, la protezione contro lo stop accidentale dopo l'invio, i fix del pulsante di ritorno in fondo, gli override dei permessi per conversazione, la traduzione lazy di passaggi e ragionamento all'espansione, lo swipe a 120 Hz per mostrare timestamp e durata delle risposte AI, il riordino delle conversazioni con drag-and-drop, la compatibilità con iOS 18+, le ottimizzazioni di rendering `@Observable` e la parametrizzazione delle build auto-firmate — contribuendo inoltre in modo determinante al motore cross-device Roaming Drafts, al supporto API personalizzate per AI Assist, alla localizzazione Desktop/Web e al consolidamento di concorrenza, sicurezza e prestazioni del gateway Go.

Un sincero ringraziamento va inoltre a **[tutti i contributori open source](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** che hanno inviato pull request, segnalato bug, migliorato documentazione e traduzioni o condiviso feedback nella comunità — ogni contributo aiuta Multigravity a crescere.

---

## 📄 Licenza

Questo progetto è distribuito sotto [Licenza MIT](LICENSE). Issue e Pull Request sono sempre benvenute!
