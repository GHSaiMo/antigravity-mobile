# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <b>Italiano</b> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Continua a lavorare con Antigravity anche lontano dalla scrivania.**

Multigravity è un’app indipendente e open source con licenza MIT per Google Antigravity. Controlla le modifiche dal telefono, approva comandi dalla schermata di blocco o da Apple Watch e consulta le quote di cinque ore e settimanali in un widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Versione stabile v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/it.html) · [Media Kit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Non hai ancora un host? Prova la demo offline nell’app mobile.

<p align="center">
  <img src="images/it/hero.jpg" alt="Multigravity — Il compagno mobile nativo per Google Antigravity" width="760" />
</p>

## ⚡ Avvio rapido

**1.** Mantieni online il computer o server con l’app desktop Antigravity aperta e l’accesso effettuato. Su macchine senza interfaccia grafica avvia il server CLI. La sola interfaccia interattiva di `agy` non basta. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Scegli un metodo di installazione e lascia `mgy` in esecuzione in primo piano. Se il servizio è già attivo, passa all’abbinamento.

- **Fai installare all’IA del PC (Consigliato)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Leggi https://multigravity.app/install.md poi installa e configura Multigravity (mgy) come servizio in background su questo computer e mostrami il codice QR o il link di abbinamento.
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

- Opzionale · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Opzionale · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Scansiona il QR nell’app o apri nel browser l’indirizzo mostrato dal gateway. Al primo avvio in primo piano il codice appare se nessun dispositivo è abbinato. Se scade, non appare o il servizio è attivo, controlla `mgy service status` ed esegui `mgy pair` sull’host.

Apri una chat sull’host desiderato. Se l’elenco è vuoto, controlla area di lavoro, account e connessione. Per impostazione predefinita il codice vale una volta per 5 minuti. Mantieni privati QR e link.

> Per l’abbinamento non occorre la password Google sul telefono. Le sessioni tramite relay sono cifrate end-to-end tra dispositivo e gateway personale. [Sicurezza](SECURITY.md) · [Privacy](PRIVACY.md)

## ✨ Funzionalità principali

Multigravity accede al tuo ambiente via LAN, Tailscale, IPv6 o un relay che puoi ospitare. Include terminale PTY, Git Commit / Push, voce full duplex e Dynamic Island. Interfaccia e notifiche supportano 20 lingue.

https://github.com/user-attachments/assets/615dca81-b3dc-4f03-8950-02b90a320414

<details>
<summary>Schermate</summary>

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

> Schermate · Demo Mode · Antigravity 2.39.0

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

</details>

<details>
<summary>Altre funzioni</summary>

- **Launchpad nuova chat a due stati e sincronizzazione modelli per account**: passa con fluidità da Focus compatto a Esplorazione estesa con comandi slash fissati, modelli di prompt, launcher di workflow e scorciatoie sincronizzate tra dispositivi; sincronizza **modello principale e secondario per singolo account** su tutti i tuoi dispositivi.
- **Scheda piano passaggi di livello desktop, KaTeX offline e compositore a schermo intero su richiesta**: **Schede piano passaggi** native, righe di avanzamento espandibili `Working`, **compositore a schermo intero non distruttivo su richiesta**, **modalità di ordinamento chat**, **pausa dello scorrimento automatico durante lo scroll manuale**, **struttura completa dei turni, cache su disco della finestra finale** e decodifica streaming di traiettorie >64 MiB; evidenziazione sintattica per oltre 180 linguaggi, codice inline ad alto contrasto in modalità chiara (`#D97706`), Diff di codice parola per parola, **rendering matematico KaTeX offline (con `mhchem` e font inclusi)**, autoriparazione Mermaid, **anteprime immagini HD a due livelli**, **schede di anteprima HTML interattive**, **MCP Apps (`ui://`) / Generative UI** con tema iniettato e anteprime PDF con caricamento lazy.
- **Schede decisionali interattive, permessi per conversazione e anteprima Diff ad alto rischio**: supporto completo a `ask_question` a scelta singola e **multipla**, approvazioni di comandi critici con intestazione riepilogativa e anteprime Diff comprimibili, **fissaggio delle approvazioni nella Agent Inbox**, autorizzazioni di scrittura mirate, **modalità di permesso per singola conversazione** (`Review` / `Auto` / `Turbo` tramite tocco ciclico o selettore scorrevole), revoca dei permessi plugin e autorizzazione con un clic per workspace non attendibili.
- **Approvazione piani, cassetto incassato `/btw`, multi-slash e archiviazione**: esecuzione con un clic tramite `Procedi`, **archiviazione conversazioni**, ramificazione Fork/Worktree, rollback del codice e **più comandi `/slash` ordinati** nello stesso messaggio; **cassetto di ramo `/btw` ridisegnato con dorsale ad albero** e inserimento rapido nella chat principale, più pillole `/skill` con anteprima al tocco.
- **Ciclo di vita dinamico dei workflow (`run_workflow`)**: avvio rapido da modelli integrati; intercettazione degli script Python di orchestrazione con schede di approvazione di sicurezza; visualizzazione live di pipeline a fasi, griglie raggruppate di sub-agent paralleli con il **modello effettivamente in esecuzione** per ciascun agent, log di terminale e artefatti JSON strutturati. Tocca la barra di stato di un sub-agent attivo per aprire subito i dettagli.
- **Bacheca Swarm e terminale live**: bacheca di collaborazione Swarm (`/swarm`) di livello desktop con paginazione, **elenchi Markdown annidati e pulsante flottante per tornare in fondo**, più **sessioni Swarm attive portate in cima con badge animati ad api pixel**; stream WebSocket di terminale PTY nativo, attivazione dinamica dei server MCP, gestione CRUD delle Agent Memories e controlli dei sub-agent browser.
- **Automazioni allineate al desktop e Centro attività globale**: crea automazioni su tutte le piattaforme tramite **Crea con prompt** o editor cron (fumetti dei prompt delle attività pianificate compressi di default ed espandibili al tocco, backup di scansione locale offline e pulsante «Esegui ora»); monitora le attività globali in background con log di terminale in tempo reale.
- **Chiamate vocali in tempo reale, dettatura e lettura vocale**: protocollo vocale full-duplex in tempo reale di Antigravity supportato su tutte le piattaforme (su iOS include cancellazione hardware dell'eco acustico / AEC); dettatura vocale in streaming, narrazione audio delle risposte, sottotitoli dal vivo, interruzione naturale durante il dialogo e velocità di riproduzione regolabile.
- **Analisi del contesto in tempo reale, riepilogo Token e throughput**: la barra superiore della chat mostra anelli live di utilizzo del contesto, **ispezione dettagliata del contesto con salti cliccabili ai 3 passaggi più onerosi**, riepilogo Token di sessione, soglie di compattazione e metriche `TTFT / TPS`, con schede di salvataggio automatico `/compact` in un tocco vicino al limite.
- **Widget completi Quote e Chat attive + Live Activity CarPlay (iOS)**: suite WidgetKit completa con `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) e **`AgentStatusWidget` (Chat attive `Small`–`Large`)** su iPhone, iPad, StandBy, widget CarPlay iOS 26 e scrivania macOS — con saldi live 5h/7g, conto alla rovescia del reset, aggiornamento con un tocco e stato multi-sessione; la dashboard CarPlay e la Raccolta smart di Apple Watch mostrano inoltre passaggi attivi su due righe ad alto contrasto e avvisi di approvazione.
- **Gestione codice e workspace**: filtro inline per progetti/chat nella lista principale, creazione di workspace locali, **clonazione repository GitHub ridisegnata con selettore cartella locale, `mkdir`, avanzamento asincrono e registrazione automatica**, ricerca full-text istantanea in tutte le conversazioni (SQLite FTS5), esportazione Markdown, Diff in `Modifiche`, `git status` veloce in cache + `Commit & Push` nativo e gestione rami Git. La lista chat e i fumetti mostrano automaticamente **pillole live sullo stato delle PR GitHub con popup di dettaglio**, insieme ai comandi `/slash`, alla guida a suggerimenti e gesti e alle bacheche di stato MCP / Skill.
- **Cursore cross-device e periferiche fisiche**: il motore Follow-Me arbitra in modo intelligente le sessioni attive tra desktop e mobile. L'integrazione hardware in `integrations/yoooclaw/` consente a pulsanti push-to-talk indossabili di inviare la voce direttamente nella sessione attiva.

</details>

## 📊 Multigravity: Widget Quote Google Antigravity per iOS e Android (5 Ore e Settimanale)

Multigravity include **widget nativi per schermata Home e schermata di blocco** su **iOS** (`WidgetKit`: schermata di blocco, StandBy, iPad, CarPlay e complicazioni Apple Watch) e **Android**:

- **Quote a 5 ore e settimanali in tempo reale:** Controlla la percentuale residua di Gemini e Claude con conto alla rovescia del ripristino e indicatore del ritmo di consumo senza aprire l’app.
- **Avvisi proattivi:** Ricevi notifiche push in italiano per quota bassa (`≤20%` / `≤5%`) e ripristini anticipati.
- **Architettura local-first:** Nell’uso predefinito, il gateway `mgy` comunica direttamente con l’istanza Antigravity sul tuo computer tramite LAN, Tailscale, IPv6 o relay crittografato end-to-end (`mgy-e2ee-v1`), senza accesso Google sul telefono. [Guida Widget Quote](https://multigravity.app/it-quota-widget.html) · [Sicurezza & E2EE](https://multigravity.app/it-security.html)

## 🔔 Multigravity: Approvazioni Schermata di Blocco e Dynamic Island + Google Antigravity `/swarm`

Monitora le attività multi-agente `/swarm` di Google Antigravity e approva comandi da terminale su **iPhone, iPad, Apple Watch e Android** senza desktop remoto (VNC/RDP) né SSH/tmux mobile:

- **Approvazione con un tocco su Schermata di Blocco, Dynamic Island e Apple Watch:** Ricevi notifiche APNs/FCM anche in background, controlla comando e diff e consenti o nega senza disconnessioni.
- **Vista Hive `/swarm` nativa (doppio riquadro su iPad):** Visualizza il coordinatore, lo stato dei worker paralleli e i modelli reali in esecuzione, aprendo con un tocco la cronologia di qualsiasi agente.
- **Flusso remoto continuo:** Host Sleep Guard evita la sospensione del computer durante le attività in corso e il relay `mgy-e2ee-v1` mantiene stabile la sessione tra Wi-Fi e rete mobile. [Guida `/swarm` e Approvazioni](https://multigravity.app/it-swarm-mobile.html) · [App Ufficiale vs Multigravity](https://multigravity.app/it-mobile-guide.html)

## ❓ Domande frequenti (FAQ)

**Posso spegnere il computer?**

L’area di lavoro locale richiede un host online. Google Remote Agents può lavorare nel cloud a computer spento. Google Remote Control si collega all’host online con WebRTC cifrato direttamente o via relay. [Remote Control](https://antigravity.google/docs/remote-control/)

**Devo accedere a Google dal telefono?**

Abbina il telefono al tuo gateway. Il cambio account facoltativo può leggere le credenziali OAuth locali, rinnovarle tramite Google e riavviare Antigravity. Il fornitore del modello scelto può elaborare le richieste.

Se attivi le notifiche, il relay elabora brevemente il contenuto prima della consegna da parte di Apple o Google. L’oscuramento rigoroso è disattivato inizialmente. Imposta `MGY_PUSH_REDACT=1` o disattiva le notifiche. Servizi IA esterni e webhook ricevono i dati configurati. [Sicurezza](SECURITY.md) · [Privacy](PRIVACY.md)

**Perché fuori casa non riesco a inviare 100 MiB?**

La connessione diretta ha un limite configurabile di 200 MiB per file come valore iniziale. Via relay si applica il minore fra 64 MiB e il valore impostato. Client, tipo di file e servizio di destinazione possono imporre altri limiti.

**Quale versione uso?**

Per l’uso quotidiano scegli la stabile. Controlla i file disponibili sulla pagina Beta. Su iOS preferisci TestFlight. Le build variano in base al gruppo. [Versione stabile](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Puoi firmare il pacchetto solo se `*-unsigned.ipa` compare in Assets nella pagina Beta. Le build firmate da te non ricevono notifiche APNs ufficiali né aggiornamenti remoti delle Attività in tempo reale.
- **Android** · Google Play gestisce gli aggiornamenti, con selettore di sistema e notifiche FCM standard. Direct offre aggiornamenti interni, selettore integrato e servizio dataSync in primo piano. L’APK Beta è Direct. I pacchetti sono distinti. Per aggiornare servono lo stesso canale, firma compatibile e codice versione consentito. Direct v1.2.6 e precedenti hanno una firma diversa. Esegui un backup prima di disinstallare e reinstallare una volta.
- **Beta** · Il preriscaldamento della finestra di cinque ore è disattivato per impostazione predefinita. Se attivo invia una richiesta che può consumare quota.

## Google Antigravity Mobile e Remote Control Ufficiale vs Multigravity

Confronto tra app native. L’accesso dipende anche da rete, regione dello store e regole aziendali. · 2026-12-26

| Aspetto | Google Antigravity Mobile (Ufficiale) | Multigravity (Gratuito · MIT Nativo) |
| :--- | :--- | :--- |
| **Piattaforme e OS** | iOS / iPadOS 26+ · Android 14+ (telefoni, pieghevoli, tablet; lingua del dispositivo) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 lingue) |
| **Controllo remoto e approvazioni** | Approvazioni, risposte da notifiche Android, diff, anteprima localhost, dettatura e Swarm; Remote Agents cloud a PC spento | Approvazioni da schermata di blocco e Dynamic Island (APNs / FCM), Apple Watch in 2 tocchi, diff, localhost e `/swarm` Hive |
| **Quote e strumenti locali** | [Panoramica Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widget quote 5h/settimanali (account attivo locale, riserva su richiesta, cambio automatico disattivato di base), invio programmato, PTY, Git Commit / Push e Live Voice |
| **Connessione e regioni** | Google Cloud / WebRTC cifrato; limitazioni in SEE, Regno Unito e Svizzera; no Gemini Enterprise | Gateway locale `mgy` via LAN, Tailscale, IPv6 o relay `mgy-e2ee-v1` / self-hosted; funziona in SEE, Regno Unito, Svizzera ed Enterprise ([Confronto completo](https://multigravity.app/it-mobile-guide.html)) |

Le app native Google hanno limitazioni nello SEE, nel Regno Unito e in Svizzera. Gemini Enterprise non è supportato su mobile. Gli account idonei Gemini Team e Workspace a consumo possono richiedere l’autorizzazione dell’amministratore. Il Web ha condizioni proprie. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Comandi CLI e configurazione

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Versione stabile · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Installazione e diagnosi](docs/installation_and_testing_guide_it.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Per installazioni autonome `mgy update` cerca una stabile più recente e `mgy update --beta` una beta. Una Beta più nuova non torna automaticamente indietro. Attendi la prossima stabile o esegui un backup e verifica la compatibilità prima del ripristino manuale. Con Homebrew usa `brew upgrade mgy` e con WinGet usa `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Panoramica dell'architettura</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Il relay predefinito non richiede la configurazione manuale di cloudflared. Il programma di installazione può scaricarlo come riserva.

```bash
mgy service install  # Registra il servizio nativo in avvio automatico (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Controlla stato e log del daemon (supporta start / stop / restart / logs -f / uninstall)
mgy pair             # Genera un nuovo codice QR di associazione (supporta -copy / -uri / -hub per un codice Hub a 6 caratteri)
mgy hub              # Avvia l'Hub multi-host (scansiona automaticamente gli host mgy in LAN; supporta -headless)
mgy hub pair <name>  # Associa un host mgy rilevato in LAN con un codice di conferma a 6 caratteri
mgy cockpit          # Configura il servizio di reporting Cockpit e il relativo token di accesso
mgy cloudflare       # Configura il tunnel Cloudflare (alias: mgy cf)
mgy list             # Elenca i dispositivi associati
mgy help             # Mostra l'elenco completo dei comandi e delle opzioni di avvio
```

- **Percorso di configurazione predefinito**: `~/.multigravity/.env` (migra automaticamente il vecchio percorso `~/.antigravity-mobile/`).
- **Documentazione avanzata**: Esplora il [Centro documentazione](docs/README.md) — tra cui la [Guida all'integrazione e risoluzione problemi Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), la [Guida al Relay self-hosted (BYO-Relay)](docs/self_hosted_relay_guide_en.md), la [Guida IPv6 Direct](docs/ipv6_direct_guide_en.md), la [Guida all'Hub multi-host](docs/hub_guide_en.md), la [Guida di installazione e gestione](docs/installation_and_testing_guide_it.md), la [Guida alla compilazione iOS](docs/ios_build_guide_en.md) e le [Note di integrazione RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Disinstallazione</summary>

> **Disinstallazione** · Per rimuovere solo il servizio di avvio usa `mgy service uninstall`. Ferma a parte i processi in primo piano. Per impostazione predefinita gli script cancellano impostazioni e abbinamenti e possono interrompere altri tunnel cloudflared. Scarica e controlla lo script prima di eseguirlo. Gli esempi mantengono configurazione e cloudflared. Con Homebrew usa `brew uninstall mgy` e con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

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

## Compilazione e contributi

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Sicurezza](SECURITY.md) · [Privacy](PRIVACY.md)

Usa gli strumenti Go compatibili o la selezione automatica. `make test` copre cmd e internal. `go test ./...` include anche web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Media Kit](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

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

### ✈️ Gruppo Telegram (Internazionale)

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
