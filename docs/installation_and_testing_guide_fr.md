# Guide d’installation, de test et d’exploitation de Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | **Français** | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Ce guide couvre l’ensemble du cycle de vie de la passerelle bureau/serveur **Multigravity (`mgy`)** (version stable actuelle : **`v1.4.0`**) sur **macOS, Linux et Windows** : installation en une ligne et mises à jour automatiques, organisation de la configuration, procédures de vérification locale, services d’arrière-plan, désinstallation propre et dépannage.

---

## Table des matières

1. [Installation en une ligne, mises à jour automatiques et fonctionnement](#1-installation-en-une-ligne-mises-à-jour-automatiques-et-fonctionnement)
2. [Arborescence de configuration et de données](#2-arborescence-de-configuration-et-de-données)
3. [Manuel de vérification et de test en local](#3-manuel-de-vérification-et-de-test-en-local)
4. [Désinstallation complète](#4-désinstallation-complète)
5. [Matrice officielle des fichiers de version](#5-matrice-officielle-des-fichiers-de-version)
6. [FAQ et dépannage](#6-faq-et-dépannage)

---

## 1. Installation en une ligne, mises à jour automatiques et fonctionnement

### 1.1 Commandes d’installation recommandées

Langues du script d’installation : English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Gardez votre ordinateur ou serveur en ligne et votre session ouverte dans l’application de bureau Antigravity. Sur une machine sans interface graphique, lancez le serveur CLI. La seule interface interactive `agy` ne suffit pas. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Installer via l’IA du bureau (Recommandé)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Lisez https://multigravity.app/install.md puis installez et configurez Multigravity (mgy) en tant que service d'arrière-plan sur cet ordinateur, et affichez-moi le code QR ou le lien de jumelage.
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

#### 📦 Gestionnaires de paquets (Facultatif)

- Facultatif · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Facultatif · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Préférez la version stable au quotidien. Consultez les fichiers disponibles sur la page Beta. Sur iOS, privilégiez TestFlight. Les versions proposées varient selon le groupe.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Mise à jour automatique des installations existantes

Pour une installation autonome, `mgy update` recherche une version stable plus récente et `mgy update --beta` une bêta. Une bêta plus récente ne revient pas automatiquement en arrière. Attendez la prochaine version stable ou sauvegardez et vérifiez la compatibilité avant un retour manuel. Avec Homebrew, utilisez `brew upgrade mgy` ; avec WinGet, utilisez `winget upgrade GHSaiMo.Multigravity`.

Sauvegardez la configuration avant tout retour en arrière. Vérifiez la version cible et sa compatibilité. Remplacez `<tag>` par une étiquette existante dans `mgy update <tag>` uniquement sur les installations autonomes. Avec Homebrew, utilisez `brew uninstall mgy` ; avec WinGet, utilisez `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Compiler et installer depuis les sources (nécessite Go 1.26.9)

Utilisez la chaîne d’outils Go adaptée ou activez la sélection automatique. `make test` couvre cmd et internal. `go test ./...` inclut web. [go.mod](../go.mod)

Sur un dépôt propre positionné sur l’étiquette souhaitée, dérivez la version depuis Git. Utilisez une compilation de développement sur les commits sans étiquette. Ces commandes créent un binaire local sans remplacer la passerelle déjà installée.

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
# Développement
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Architecture de l’installateur

```mermaid
flowchart TD
    Start(["Démarrer l'installation"]) --> CheckOS{"Détecter l'OS et l'architecture CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Sonder le proxy local et le réseau"]
    DetectProxy --> Download["Télécharger et vérifier le binaire mono-architecture"]
    Download -- Délai dépassé / Erreur --> FallbackMirror["Bascule auto vers miroir / binaire universel"]

    Download & FallbackMirror --> Extract["Installer dans ~/.local/bin/mgy"]
    Extract --> Security{"Configuration de sécurité plateforme"}
    Security -- macOS --> Codesign["Retirer la quarantaine xattr + signature ad-hoc"]
    Security -- Windows --> WinApps["Enregistrer le PATH utilisateur"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Initialiser ~/.multigravity/.env"]
    CheckEnv --> Done(["Installation terminée"])
```

---

## 2. Arborescence de configuration et de données

L’ensemble de la configuration, des identifiants et des journaux de la passerelle réside dans `~/.multigravity/` (`%USERPROFILE%\.multigravity\` sous Windows ; migre automatiquement l’ancien dossier `~/.antigravity-mobile/`) :

| Chemin | Rôle | Permissions |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Binaire unifié de la passerelle (avec ressources Web/PWA embarquées) | `0755` |
| `~/.multigravity/.env` | Configuration globale d’environnement | `0600` |
| `~/.multigravity/admin_token` | Jeton secret administrateur (généré automatiquement au premier lancement) | `0600` |
| `~/.multigravity/auth_salt` | Secret de hachage salé pour les jetons d’appareils associés | `0600` |
| `~/.multigravity/auth_store.json` | Registre des appareils autorisés (nom, clé E2EE, langue, activité) | `0600` |
| `~/.multigravity/hub_*.json` | État et autorisations multi-hôtes `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Journaux rotatifs du service d’arrière-plan (`service.log`) | `0755` |

### Variables d’environnement essentielles (`~/.multigravity/.env`)

| Variable | Valeur par défaut | Description |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Port principal d’écoute HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Adresse d’écoute (vide = toutes les interfaces IPv4 ; `127.0.0.1` = boucle locale uniquement) |
| `MGY_LANG` | auto | Langue du CLI et des journaux (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Activer le relais public distant (`0` désactive le relais cloud pour les installations strictement LAN/directes) |
| `APNS_ENABLED` | `1` | Activer les notifications push APNs natives iOS et les mises à jour à distance des Activités en direct |
| `MGY_PUSH_REDACT` | `0` | Régler sur `1` pour masquer les titres, commandes et chemins dans les notifications push |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Régler sur `1` pour afficher le titre de la conversation, le sous-titre du nombre d’étapes et un aperçu nettoyé de la réponse finale lors des notifications de fin de tâche (désactivé lorsque `MGY_PUSH_REDACT=1` est actif) |
| `MGY_PREVENT_SLEEP` | `1` | Empêche la mise en veille inactive pendant une tâche (l’écran peut s’éteindre ; relâche après 2 min d’inactivité) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Activer l’écoute double pile IPv4/IPv6 (voir le [Guide IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | vide / `58943` | Chaîne de certificats HTTPS native de la passerelle, clé privée et port TLS dédié |
| `MGY_CUSTOM_RELAY_*` | vide | Paramètres d’un relais zéro connaissance auto-hébergé (voir le [Guide BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Verbosité des journaux (`debug` / `info` / `warn` / `error`) |

---

## 3. Manuel de vérification et de test en local

### Scénario 1 : Installation fraîche en ligne et vérification de version

Exécutez les commandes suivantes séparément selon vos besoins. Arrêtez l’instance au premier plan avant d’installer le service. Utilisez un compte jetable ou une machine virtuelle pour tester une installation vierge.

```bash
mgy version
mgy service status
```

[Version stable · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Scénario 2 : Premier lancement à neuf

Choisissez une méthode d’installation et laissez `mgy` tourner au premier plan. Si le service est déjà actif, passez au jumelage. Le relais par défaut ne demande aucune configuration manuelle de cloudflared. Le programme d’installation peut le télécharger en secours.

Scannez le QR code avec l’application ou ouvrez l’adresse de la passerelle dans votre navigateur. Au premier lancement au premier plan, un code apparaît si aucun appareil n’est associé. Si le code a expiré, manque ou si le service est actif, vérifiez `mgy service status` puis lancez `mgy pair` sur l’hôte.

Ouvrez une conversation sur le bon hôte. Si la liste est vide, vérifiez l’espace de travail, le compte et la connexion. Le code est à usage unique et valable cinq minutes par défaut. Gardez le QR code et le lien confidentiels.

Le jumelage ne demande pas votre mot de passe Google sur le téléphone. Les sessions qui passent par le relais sont chiffrées de bout en bout entre votre appareil et votre passerelle. Associez le téléphone à votre passerelle. Le changement facultatif de compte peut lire les identifiants OAuth locaux, les renouveler auprès de Google et redémarrer Antigravity. Le fournisseur du modèle choisi peut traiter vos requêtes. [Confidentialité](../PRIVACY.md) · [Sécurité](../SECURITY.md)

### Scénario 3 : Vérification sur réseau mobile 5G et poste de travail PC
1. **Test sur réseau cellulaire** : Désactivez le Wi-Fi sur votre téléphone (utilisez la 5G/4G), scannez le QR code avec Multigravity et vérifiez que l’indicateur de relais E2EE distant passe au vert dans **Réglages → Réseau** ;
2. **Test sur navigateur PC** : Ouvrez `https://<8hex>.multigravity.app` dans n’importe quel navigateur de bureau et saisissez le code de jumelage à 6 caractères pour accéder au **poste de travail bureau E2EE complet (hors PWA)** (ajoutez `/?view=pwa` pour prévisualiser la vue PWA mobile) ;
3. **Vérification anti-dégradation en clair** : Vérifiez que les requêtes non chiffrées vers les points de terminaison relais sont rejetées (`HTTP 426`).

### Scénario 4 : Commandes CLI principales et service d’arrière-plan au démarrage

Exécutez les commandes suivantes séparément selon vos besoins. Arrêtez l’instance au premier plan avant d’installer le service. Utilisez un compte jetable ou une machine virtuelle pour tester une installation vierge.

- `mgy pair` · Génère un nouveau code QR et un code à 6 caractères valables 5 minutes (`-hub` pour un code Hub)
- `mgy list` · Liste les appareils mobiles et Web associés
- `mgy cockpit` · Configure la remontée de quotas Cockpit et la politique d’actualisation à faible risque
- `mgy hub scan` · Détecte les hôtes `mgy` sur le réseau local pour l’agrégation Hub multi-hôtes
- `mgy service install` · Enregistre et démarre le service d’arrière-plan
- `mgy service status` · Vérifie l’état du service et la sonde de santé locale
- `mgy service logs -f` · Suit en continu `~/.multigravity/logs/service.log`
- `mgy service restart` · Redémarre après une mise à jour ou une modification de `.env`
- `mgy service uninstall` · Arrête et supprime le service d’arrière-plan

---

## 4. Désinstallation complète

> **Désinstallation** · Pour retirer uniquement le service de démarrage, utilisez `mgy service uninstall`. Arrêtez séparément les processus au premier plan. Par défaut, les scripts effacent réglages et jumelages et peuvent interrompre d’autres tunnels cloudflared. Téléchargez et examinez le script. Ces exemples conservent les réglages et cloudflared. Avec Homebrew, utilisez `brew uninstall mgy` ; avec WinGet, utilisez `winget uninstall GHSaiMo.Multigravity`.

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

Pour supprimer également les réglages et les jumelages, omettez les deux options de conservation uniquement après avoir effectué une sauvegarde et vérifié vos autres tunnels. Conserver le moteur seul ne garantit pas la préservation d’une copie située dans le répertoire de configuration.

Sauvegardez la configuration avant tout retour en arrière. Vérifiez la version cible et sa compatibilité. Remplacez `<tag>` par une étiquette existante dans `mgy update <tag>` uniquement sur les installations autonomes. Avec Homebrew, utilisez `brew uninstall mgy` ; avec WinGet, utilisez `winget uninstall GHSaiMo.Multigravity`.

### Nettoyer le PATH du shell (Facultatif)
Modifiez `~/.zshrc` ou `~/.bashrc` et supprimez les lignes `# Multigravity CLI PATH` et `export PATH="$HOME/.local/bin:$PATH"` si aucun autre outil n’utilise `~/.local/bin`.

---

## 5. Matrice officielle des fichiers de version

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

La signature personnelle est possible uniquement si `*-unsigned.ipa` figure sous Assets sur la page Beta. Ces versions ne reçoivent ni notifications APNs officielles ni mises à jour à distance des Activités en direct. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

La version Google Play se met à jour via la boutique et utilise le sélecteur système et les notifications FCM standard. Direct propose les mises à jour dans l’application, un sélecteur intégré et un service dataSync au premier plan. L’APK Beta relève de Direct. Ces paquets distincts exigent le même canal, une signature compatible et un code de version autorisé pour une mise à jour sur place. La signature de Direct v1.2.6 et des versions antérieures diffère. Sauvegardez vos données avant de désinstaller puis réinstaller une fois.

| Fichier | Plateforme cible | Remarques |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | APK Direct signé avec notre clé de publication privée (mise à jour intégrée avec vérification SHA-256 et compatibilité Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Binaire mono-architecture |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Binaire mono-architecture |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Binaire universel combinant arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Prise en charge bureau, NAS et serveur sans interface graphique |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Contient `mgy.exe` (Windows ARM64 non testé est volontairement exclu) |

---

## 6. FAQ et dépannage

Récupérez les scripts depuis le dépôt du projet. Si GitHub est inaccessible, téléchargez une archive de version via une connexion fiable et comparez son empreinte SHA-256 aux sommes de contrôle officielles. La somme de contrôle d’un binaire n’authentifie pas un script obtenu depuis un miroir tiers. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1 : `mgy: command not found` juste après l’installation ?
Ouvrez un nouvel onglet de terminal ou rechargez votre profil shell (`source ~/.zshrc` ou `source ~/.bashrc`).

### Q2 : `bind: address already in use` sur le port `58900` ?
Une autre instance de `mgy` (souvent `mgy service`) est déjà en cours d’exécution. Vérifiez avec `mgy service status` ou `lsof -i :58900`, puis exécutez `mgy service stop` avant de lancer la passerelle au premier plan.

### Q3 : Avertissement Gatekeeper sur macOS ou accès refusé sous Linux après une copie manuelle ?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4 : Le jumelage QR sur téléphone expire ou la connexion en 5G échoue ?
1. **Même réseau Wi-Fi** : Assurez-vous que l’isolation AP du routeur est désactivée et que l’autorisation « Réseau local » est accordée sous macOS ;
2. **Réseau mobile 5G** : Vérifiez que `mgy` tourne et affiche votre sous-domaine permanent (`https://<8hex>.multigravity.app`) sans `CF_TUNNEL_ENABLED=0` ;
3. **Accès distant auto-hébergé** : Consultez le [Guide du relais auto-hébergé (BYO-Relay)](self_hosted_relay_guide_en.md) ou le [Guide IPv6 Direct](ipv6_direct_guide_en.md).
