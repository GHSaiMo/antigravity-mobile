# Guida all’installazione, ai test e alla gestione di Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | **Italiano** | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Questa guida copre l’intero ciclo di vita del gateway desktop/server **Multigravity (`mgy`)** (versione stabile attuale: **`v1.4.0`**) su **macOS, Linux e Windows**: installazione in una riga e aggiornamenti automatici, struttura di configurazione, verifiche locali, servizi in background, disinstallazione pulita e risoluzione dei problemi.

---

## Indice

1. [Installazione in una riga, aggiornamenti automatici e funzionamento](#1-installazione-in-una-riga-aggiornamenti-automatici-e-funzionamento)
2. [Struttura delle directory di configurazione e dati](#2-struttura-delle-directory-di-configurazione-e-dati)
3. [Guida alla verifica e ai test locali](#3-guida-alla-verifica-e-ai-test-locali)
4. [Disinstallazione completa](#4-disinstallazione-completa)
5. [Matrice ufficiale degli asset di rilascio](#5-matrice-ufficiale-degli-asset-di-rilascio)
6. [FAQ e risoluzione dei problemi](#6-faq-e-risoluzione-dei-problemi)

---

## 1. Installazione in una riga, aggiornamenti automatici e funzionamento

### 1.1 Comandi di installazione consigliati

Lingue dello script di installazione: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Mantieni online il computer o server con l’app desktop Antigravity aperta e l’accesso effettuato. Su macchine senza interfaccia grafica avvia il server CLI. La sola interfaccia interattiva di `agy` non basta. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Fai installare all’IA del PC (Consigliato)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Leggi https://multigravity.app/install.md poi installa e configura Multigravity (mgy) come servizio in background su questo computer e mostrami il codice QR o il link di abbinamento.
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

#### 📦 Gestori di pacchetti (Opzionale)

- Opzionale · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Opzionale · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Per l’uso quotidiano scegli la stabile. Controlla i file disponibili sulla pagina Beta. Su iOS preferisci TestFlight. Le build variano in base al gruppo.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Aggiornamento automatico delle installazioni esistenti

Per installazioni autonome `mgy update` cerca una stabile più recente e `mgy update --beta` una beta. Una Beta più nuova non torna automaticamente indietro. Attendi la prossima stabile o esegui un backup e verifica la compatibilità prima del ripristino manuale. Con Homebrew usa `brew upgrade mgy` e con WinGet usa `winget upgrade GHSaiMo.Multigravity`.

Esegui il backup della configurazione prima di un ripristino. Controlla il rilascio di destinazione e verificane la compatibilità. Sostituisci `<tag>` con un tag esistente in `mgy update <tag>` solo sulle installazioni autonome. Con Homebrew usa `brew uninstall mgy` e con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Compilazione e installazione da sorgenti (richiede Go 1.26.9)

Usa gli strumenti Go compatibili o la selezione automatica. `make test` copre cmd e internal. `go test ./...` include anche web. [go.mod](../go.mod)

Su un checkout pulito del tag desiderato ricava la versione da Git. Usa una build di sviluppo sui commit privi di tag. Questi comandi generano un binario locale senza sovrascrivere il gateway già installato.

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
# Sviluppo
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Architettura dell’installer

```mermaid
flowchart TD
    Start(["Avvia installazione"]) --> CheckOS{"Rileva OS e architettura CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Verifica proxy locale e rete"]
    DetectProxy --> Download["Scarica e verifica il binario per singola architettura"]
    Download -- Timeout / Errore --> FallbackMirror["Fallback automatico su mirror / binario Universal"]

    Download & FallbackMirror --> Extract["Installa in ~/.local/bin/mgy"]
    Extract --> Security{"Configurazione sicurezza piattaforma"}
    Security -- macOS --> Codesign["Rimuovi quarantena xattr + firma ad-hoc"]
    Security -- Windows --> WinApps["Registra nel PATH utente"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Inizializza ~/.multigravity/.env"]
    CheckEnv --> Done(["Installazione completata"])
```

---

## 2. Struttura delle directory di configurazione e dati

Tutte le configurazioni, le credenziali e i log del gateway risiedono in `~/.multigravity/` (`%USERPROFILE%\.multigravity\` su Windows; migra automaticamente la vecchia cartella `~/.antigravity-mobile/`):

| Percorso | Scopo | Permessi |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Binario unificato del gateway (con risorse Web/PWA integrate) | `0755` |
| `~/.multigravity/.env` | Configurazione globale d’ambiente | `0600` |
| `~/.multigravity/admin_token` | Token segreto amministratore (generato automaticamente al primo avvio) | `0600` |
| `~/.multigravity/auth_salt` | Chiave hash con salt per i token dei dispositivi abbinati | `0600` |
| `~/.multigravity/auth_store.json` | Registro dei dispositivi autorizzati (nome, chiave E2EE, lingua, attività) | `0600` |
| `~/.multigravity/hub_*.json` | Stato e autorizzazioni multi-host `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Log rotativi del servizio in background (`service.log`) | `0755` |

### Variabili d’ambiente principali (`~/.multigravity/.env`)

| Variabile | Predefinito | Descrizione |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Porta principale di ascolto HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Indirizzo di ascolto (vuoto = tutte le interfacce IPv4; `127.0.0.1` = solo loopback) |
| `MGY_LANG` | auto | Lingua di CLI e log (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Abilita il relay pubblico remoto (`0` disattiva il relay cloud per configurazioni solo LAN/dirette) |
| `APNS_ENABLED` | `1` | Abilita notifiche push APNs native iOS e aggiornamenti remoti delle Attività in tempo reale |
| `MGY_PUSH_REDACT` | `0` | Imposta a `1` per oscurare titoli, comandi e percorsi dai contenuti delle notifiche push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Imposta a `1` per mostrare il titolo della conversazione, il sottotitolo con il conteggio passaggi e l’anteprima pulita della risposta finale nelle notifiche di completamento (soppresso se `MGY_PUSH_REDACT=1` è attivo) |
| `MGY_PREVENT_SLEEP` | `1` | Impedisce la sospensione per inattività durante le attività in corso (consente lo spegnimento schermo; si rilascia dopo 2 min di inattività) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Abilita l’ascolto dual-stack IPv4/IPv6 (vedi [Guida IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | vuoto / `58943` | Catena certificati HTTPS nativa del gateway, chiave privata e porta TLS dedicata |
| `MGY_CUSTOM_RELAY_*` | vuoto | Impostazioni per relay a conoscenza zero self-hosted (vedi [Guida BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Dettaglio dei log (`debug` / `info` / `warn` / `error`) |

---

## 3. Guida alla verifica e ai test locali

### Scenario 1: Installazione online pulita e verifica della versione

Esegui i comandi seguenti uno alla volta secondo necessità. Ferma l’istanza in primo piano prima di installare il servizio. Usa un account temporaneo o una macchina virtuale per verificare un’installazione da zero.

```bash
mgy version
mgy service status
```

[Versione stabile · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Scenario 2: Primo avvio da zero

Scegli un metodo di installazione e lascia `mgy` in esecuzione in primo piano. Se il servizio è già attivo, passa all’abbinamento. Il relay predefinito non richiede la configurazione manuale di cloudflared. Il programma di installazione può scaricarlo come riserva.

Scansiona il QR nell’app o apri nel browser l’indirizzo mostrato dal gateway. Al primo avvio in primo piano il codice appare se nessun dispositivo è abbinato. Se scade, non appare o il servizio è attivo, controlla `mgy service status` ed esegui `mgy pair` sull’host.

Apri una chat sull’host desiderato. Se l’elenco è vuoto, controlla area di lavoro, account e connessione. Per impostazione predefinita il codice vale una volta per 5 minuti. Mantieni privati QR e link.

Per l’abbinamento non occorre la password Google sul telefono. Le sessioni tramite relay sono cifrate end-to-end tra dispositivo e gateway personale. Abbina il telefono al tuo gateway. Il cambio account facoltativo può leggere le credenziali OAuth locali, rinnovarle tramite Google e riavviare Antigravity. Il fornitore del modello scelto può elaborare le richieste. [Privacy](../PRIVACY.md) · [Sicurezza](../SECURITY.md)

### Scenario 3: Verifica su rete mobile 5G e Desktop Workbench da PC
1. **Test su rete cellulare**: Disattiva il Wi-Fi sul telefono (usa 5G/4G), scansiona il codice QR con Multigravity e verifica che l’indicatore del relay E2EE remoto sia verde in **Impostazioni → Rete**;
2. **Test su browser PC**: Apri `https://<8hex>.multigravity.app` in qualsiasi browser desktop e inserisci il codice di abbinamento a 6 caratteri per accedere al **Desktop Workbench E2EE completo (non-PWA)** (aggiungi `/?view=pwa` per visualizzare in anteprima la vista PWA mobile);
3. **Verifica blocco downgrade in chiaro**: Controlla che le richieste non cifrate verso gli endpoint relay vengano rifiutate (`HTTP 426`).

### Scenario 4: Comandi CLI principali e servizio in background ad avvio automatico

Esegui i comandi seguenti uno alla volta secondo necessità. Ferma l’istanza in primo piano prima di installare il servizio. Usa un account temporaneo o una macchina virtuale per verificare un’installazione da zero.

- `mgy pair` · Genera un nuovo codice QR e un codice a 6 caratteri validi per 5 minuti (`-hub` per codice Hub)
- `mgy list` · Elenca i dispositivi mobili e web abbinati
- `mgy cockpit` · Configura il reporting delle quote Cockpit e la policy di aggiornamento a basso rischio
- `mgy hub scan` · Rileva gli host `mgy` in LAN per l’aggregazione Hub multi-host
- `mgy service install` · Registra e avvia il servizio in background
- `mgy service status` · Controlla stato del servizio e probe di salute locale
- `mgy service logs -f` · Segue in tempo reale `~/.multigravity/logs/service.log`
- `mgy service restart` · Riavvia dopo un aggiornamento o una modifica di `.env`
- `mgy service uninstall` · Arresta e rimuove il servizio in background

---

## 4. Disinstallazione completa

> **Disinstallazione** · Per rimuovere solo il servizio di avvio usa `mgy service uninstall`. Ferma a parte i processi in primo piano. Per impostazione predefinita gli script cancellano impostazioni e abbinamenti e possono interrompere altri tunnel cloudflared. Scarica e controlla lo script prima di eseguirlo. Gli esempi mantengono configurazione e cloudflared. Con Homebrew usa `brew uninstall mgy` e con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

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

Per rimuovere anche impostazioni e abbinamenti, ometti entrambi i flag di conservazione solo dopo aver eseguito un backup e controllato gli altri tunnel. Conservare il solo motore potrebbe non preservare una copia presente nella directory di configurazione.

Esegui il backup della configurazione prima di un ripristino. Controlla il rilascio di destinazione e verificane la compatibilità. Sostituisci `<tag>` con un tag esistente in `mgy update <tag>` solo sulle installazioni autonome. Con Homebrew usa `brew uninstall mgy` e con WinGet usa `winget uninstall GHSaiMo.Multigravity`.

### Ripulire il PATH della shell (Opzionale)
Modifica `~/.zshrc` o `~/.bashrc` e rimuovi le righe `# Multigravity CLI PATH` e `export PATH="$HOME/.local/bin:$PATH"` se nessun altro strumento utilizza `~/.local/bin`.

---

## 5. Matrice ufficiale degli asset di rilascio

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Puoi firmare il pacchetto solo se `*-unsigned.ipa` compare in Assets nella pagina Beta. Le build firmate da te non ricevono notifiche APNs ufficiali né aggiornamenti remoti delle Attività in tempo reale. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Google Play gestisce gli aggiornamenti, con selettore di sistema e notifiche FCM standard. Direct offre aggiornamenti interni, selettore integrato e servizio dataSync in primo piano. L’APK Beta è Direct. I pacchetti sono distinti. Per aggiornare servono lo stesso canale, firma compatibile e codice versione consentito. Direct v1.2.6 e precedenti hanno una firma diversa. Esegui un backup prima di disinstallare e reinstallare una volta.

| Asset | Piattaforma di destinazione | Note |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK di rilascio Direct firmato con la nostra chiave privata di rilascio (aggiornamento in-app verificato SHA-256 e supporto Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Binario a singola architettura |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Binario a singola architettura |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Binario universale combinato arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Supporto desktop, NAS e server senza interfaccia grafica |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contiene `mgy.exe` (Windows ARM64 non testato è escluso intenzionalmente) |

---

## 6. FAQ e risoluzione dei problemi

Scarica gli script dal repository del progetto. Se GitHub non è raggiungibile, scarica un archivio di rilascio tramite una connessione affidabile e confronta il suo SHA-256 con i checksum ufficiali. Il checksum di un binario non autentica uno script ottenuto da un mirror di terze parti. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### D1: Compare `mgy: command not found` subito dopo l’installazione?
Apri una nuova scheda del terminale o ricarica il profilo della shell (`source ~/.zshrc` oppure `source ~/.bashrc`).

### D2: Compare `bind: address already in use` sulla porta `58900`?
Un’altra istanza di `mgy` (spesso `mgy service`) è già in esecuzione. Verifica con `mgy service status` o `lsof -i :58900`, poi esegui `mgy service stop` prima di avviare in primo piano.

### D3: Avviso Gatekeeper su macOS o permesso negato su Linux dopo una copia manuale?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### D4: L’abbinamento QR dal telefono scade o la rete mobile 5G non si connette?
1. **Stessa rete Wi-Fi**: Verifica che l’isolamento AP del router sia disattivato e che su macOS sia concesso il permesso «Rete locale»;
2. **Rete mobile 5G**: Controlla che `mgy` sia in esecuzione e mostri il tuo sottodominio permanente (`https://<8hex>.multigravity.app`) senza `CF_TUNNEL_ENABLED=0`;
3. **Percorsi remoti self-hosted**: Consulta la [Guida al Relay self-hosted (BYO-Relay)](self_hosted_relay_guide_en.md) o la [Guida IPv6 Direct](ipv6_direct_guide_en.md).
