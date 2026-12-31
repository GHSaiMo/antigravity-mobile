# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <b>Français</b> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Continuez à travailler avec Antigravity loin de votre bureau.**

Multigravity est une application indépendante et open source sous licence MIT pour Google Antigravity. Relisez les modifications sur votre téléphone, validez les commandes depuis l’écran verrouillé ou l’Apple Watch et consultez vos quotas sur cinq heures et sur la semaine dans un widget.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Version stable v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/fr.html) · [Kit média](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Pas encore de machine connectée ? Essayez la démo hors ligne dans l’application.

<p align="center">
  <img src="images/fr/hero.jpg" alt="Multigravity — Le compagnon mobile natif pour Google Antigravity" width="760" />
</p>

## ⚡ Démarrage rapide

**1.** Gardez votre ordinateur ou serveur en ligne et votre session ouverte dans l’application de bureau Antigravity. Sur une machine sans interface graphique, lancez le serveur CLI. La seule interface interactive `agy` ne suffit pas. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Choisissez une méthode d’installation et laissez `mgy` tourner au premier plan. Si le service est déjà actif, passez au jumelage.

- **Installer via l’IA du bureau (Recommandé)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Lisez https://multigravity.app/install.md puis installez et configurez Multigravity (mgy) en tant que service d'arrière-plan sur cet ordinateur, et affichez-moi le code QR ou le lien de jumelage.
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

- Facultatif · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Facultatif · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Scannez le QR code avec l’application ou ouvrez l’adresse de la passerelle dans votre navigateur. Au premier lancement au premier plan, un code apparaît si aucun appareil n’est associé. Si le code a expiré, manque ou si le service est actif, vérifiez `mgy service status` puis lancez `mgy pair` sur l’hôte.

Ouvrez une conversation sur le bon hôte. Si la liste est vide, vérifiez l’espace de travail, le compte et la connexion. Le code est à usage unique et valable cinq minutes par défaut. Gardez le QR code et le lien confidentiels.

> Le jumelage ne demande pas votre mot de passe Google sur le téléphone. Les sessions qui passent par le relais sont chiffrées de bout en bout entre votre appareil et votre passerelle. [Sécurité](SECURITY.md) · [Confidentialité](PRIVACY.md)

## ✨ Fonctionnalités clés

Multigravity accède à votre espace de travail par LAN, Tailscale, IPv6 ou un relais que vous pouvez héberger. Profitez du terminal PTY, de Git Commit / Push, de la voix en duplex intégral et de Dynamic Island. L’interface et les notifications existent en 20 langues.

https://github.com/user-attachments/assets/8db0ff13-0961-4d71-b477-e2aeac150484

<details>
<summary>Captures d’écran</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_01_home_apns.jpg" alt="Vue d'ensemble unifiée et push APNs natif" /><br/><b>Accueil & Push APNs</b><br/><sub>Alertes de validation APNs natives, badges d'état, tâches d'arrière-plan et barre de quota 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_02_island_widget.jpg" alt="Dynamic Island et widgets d'écran d'accueil" /><br/><b>Dynamic Island & Widgets</b><br/><sub>Statut compact Dynamic Island + widget d'accueil 4×4 Quotas et chats actifs</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_03_island_approval.jpg" alt="Validation en un tap depuis Dynamic Island" /><br/><b>Validation Dynamic Island</b><br/><sub>Appui long pour déplier et Autoriser ou Refuser les commandes critiques loin du bureau</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_04_lockscreen_live.jpg" alt="Activité en direct sur écran verrouillé et APNs" /><br/><b>Activité écran verrouillé</b><br/><sub>Suivi d'étapes en direct et actions Autoriser/Refuser associées aux pushs APNs natifs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_05_quota_accounts.jpg" alt="Quotas en direct et sélecteur multi-comptes" /><br/><b>Comptes & Quotas</b><br/><sub>Jauges de rythme 5h / hebdo et bascule en un tap entre comptes Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_06_token_history.jpg" alt="Historique des tokens et carte de chaleur 20 semaines" /><br/><b>Historique & Dépenses</b><br/><sub>Carte de chaleur 20 semaines, taux de cache et ventilation Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_07_model_picker.jpg" alt="Sélecteur de modèles double colonne Gemini 4 Neon" /><br/><b>Sélecteur double colonne</b><br/><sub>Choix rapide de Gemini 4 Neon (Extra/High), Orchestrator et Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_08_cmd_approval.jpg" alt="Portail de validation pour commandes critiques en production" /><br/><b>Validation de sécurité</b><br/><sub>Résumé préalable en lecture seule + aperçu exact de la commande avec Autoriser/Refuser</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_09_swarm_hive.jpg" alt="Graphe pixel Swarm Hive natif" /><br/><b>Swarm Hive natif</b><br/><sub>Topologie Hive <code>/teamwork</code> de niveau bureau, abeilles pixel et tableau partagé en direct</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_10_plan_mermaid.jpg" alt="Revue de plan, Mermaid et Poursuivre" /><br/><b>Revue de plan & Poursuivre</b><br/><sub>Organigrammes Mermaid hors ligne + plan d'implémentation avec bouton Poursuivre</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_11_workflow_subagents.jpg" alt="Sous-agents parallèles multi-agents" /><br/><b>Workflows multi-agents</b><br/><sub>Cartes d'état des sous-agents parallèles, compteurs d'étapes et accès direct aux détails</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/fr/screen_12_changes_diff.jpg" alt="Modifications de session et revue de diff de code" /><br/><b>Modifications & Diff</b><br/><sub>Tiroir compact des fichiers modifiés avec delta de lignes et diffs de code en ligne</sub></td>
  </tr>
</table>

> Captures d’écran · Demo Mode · Antigravity 2.36.0

### 📱 Prise en charge native de l'iPhone Duo pliable

Conçu sur mesure pour l'**iPhone Duo** et iOS 27.1+ : l'écran externe compact adopte la barre verticale latérale native et le titre de navigation centré ; le dépliage à plat bascule vers un espace de travail double volet proportionnel de 342 pt avec barre supérieure unifiée ; en **posture Livre 90°**, le séparateur s'aligne exactement sur le pli physique de la charnière via `ReservedRegion (.division)`, tandis que `ChatSessionStore` préserve sans couture les flux actifs, les brouillons et la position de défilement lors de chaque pliage, dépliage et rotation.

<p align="center">
  <img src="images/fr/duo_showcase.jpg" alt="Multigravity pour iPhone Duo — Écran externe compact et espace de travail double volet aligné sur la charnière en posture Livre" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/fr/duo_01_inner_workflow.jpg" alt="iPhone Duo déplié : workflow double volet avec sous-agents parallèles" /><br/><b>Déplié · Sous-agents</b><br/><sub>Volet latéral 342 pt + barre unifiée : suivez chats globaux et quota 5h face aux agents parallèles</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/fr/duo_02_inner_mermaid.jpg" alt="iPhone Duo déplié : plan Mermaid hors ligne et bouton Poursuivre" /><br/><b>Déplié · Plan Mermaid</b><br/><sub>Examinez les diagrammes d'architecture Mermaid sombres et métriques en grand format, puis Poursuivez</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/fr/duo_03_inner_step_plan.jpg" alt="iPhone Duo déplié : carte de plan d'étapes et minuteur en direct" /><br/><b>Déplié · Plan d'étapes</b><br/><sub>Listes d'étapes en direct, minuteurs d'exécution et tâches d'arrière-plan côte à côte</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Autres fonctions</summary>

- **Launchpad de nouveau chat à deux états et synchro des modèles par compte** : passez en douceur entre Focus compact et Exploration étendue avec commandes slash épinglées, modèles de prompts, lanceurs de workflows et raccourcis synchronisés entre appareils ; synchronise vos **modèles principal et secondaire par compte** sur tous vos terminaux.
- **Carte de plan d'étapes de niveau bureau, KaTeX hors ligne et éditeur plein écran à la demande** : **Cartes de plan d'étapes** natives, lignes de progression dépliables `En cours`, **éditeur plein écran non destructif à la demande**, **modes de tri des conversations**, **mise en pause du défilement automatique lors du scroll manuel**, **plan complet des tours, cache disque de fenêtre finale** et décodage de trajectoires en flux > 64 Mio ; coloration syntaxique pour plus de 180 langages, code en ligne à fort contraste en mode clair (`#D97706`), diffs de code au mot près, **rendu mathématique KaTeX hors ligne (avec `mhchem` et polices embarquées)**, réparation automatique Mermaid, **aperçus d'images HD à deux niveaux**, **cartes d'aperçu d'artefacts HTML interactifs**, **MCP Apps (`ui://`) / Generative UI** à thème injecté et aperçus PDF en chargement paresseux.
- **Cartes de décision interactives, permissions par conversation et aperçu diff à haut risque** : prise en charge complète de `ask_question` à choix unique et **choix multiples**, validations de commandes critiques avec en-tête récapitulatif et aperçus diff repliables, **épinglage des validations dans la boîte de réception Agent**, autorisations d'écriture ciblées, **surcharge du mode de permissions par conversation** (`Review` / `Auto` / `Turbo` par tap cyclique et sélecteur glissant), révocation des permissions de plugins et autorisation en un clic pour les Workspaces non approuvés.
- **Validation de plans, tiroir intégré `/btw`, multi-slash et archivage** : exécution en un clic via `Poursuivre`, **archivage des conversations**, embranchement Fork/Worktree, retour arrière du code et **plusieurs commandes `/slash` ordonnées** dans un même message ; **tiroir de branche `/btw` repensé avec arborescence** et insertion en un tap dans le chat principal, ainsi que puces `/skill` avec aperçu au toucher.
- **Cycle de vie dynamique des workflows (`run_workflow`)** : démarrage rapide depuis des modèles intégrés ; interception des scripts d'orchestration Python par carte de validation de sécurité ; visualisation en direct des pipelines d'étapes, grilles de sous-agents concurrents affichant le **modèle réellement exécuté** par chaque agent, journaux de terminal et artefacts JSON structurés. Un tap sur les barres d'état des sous-agents actifs ouvre directement le détail.
- **Tableau Swarm et terminal en direct** : tableau de collaboration Swarm (`/swarm`) de niveau bureau avec pagination, **listes Markdown imbriquées et bouton flottant de retour en bas**, et **sessions Swarm actives remontées en tête avec badges d'abeilles pixel animées** ; flux WebSocket de terminal PTY natif, activation/désactivation dynamique des serveurs MCP, gestion CRUD des mémoires d'agent et contrôle des sous-agents navigateur.
- **Automatisations alignées sur le bureau et Centre global des tâches** : créez des automatisations sur toutes les plateformes via **Créer par prompt** ou l'éditeur cron (bulles de prompt des tâches planifiées repliées par défaut et dépliables au toucher, sauvegarde locale hors ligne par analyse et déclencheur « Exécuter maintenant ») ; suivez les tâches globales d'arrière-plan avec lecture en continu des journaux du terminal.
- **Appels vocaux temps réel, dictée et narration** : protocole vocal temps réel full-duplex d'Antigravity pris en charge sur toutes les plateformes (annulation d'écho acoustique matérielle AEC incluse sur iOS) ; dictée vocale en flux, lecture audio des réponses, sous-titres en direct, interruption naturelle en cours de conversation et lecture à vitesse variable.
- **Répartition du contexte en temps réel, synthèse des tokens et débit** : la barre supérieure du chat affiche les anneaux d'utilisation du contexte en direct, l'**inspection de répartition du contexte avec saut cliquable vers les 3 étapes les plus consommatrices**, la synthèse des tokens de la session, les repères de plafond de compactage et les vitesses `TTFT / TPS`, complétés par des cartes de secours `/compact` en un tap à l'approche de la limite.
- **Widgets complets Quotas et Chats actifs + Activités en direct CarPlay (iOS)** : suite WidgetKit complète couvrant `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) et **`AgentStatusWidget` (Chats actifs `Small`–`Large`)** sur iPhone, iPad, En veille (StandBy), widgets CarPlay iOS 26 et bureau macOS — affichant soldes 5h/7j en direct, comptes à rebours de réinitialisation, actualisation en un tap et état multi-sessions ; le tableau de bord CarPlay et la Pile intelligente Apple Watch affichent également sur deux lignes à fort contraste les étapes actives et alertes de validation.
- **Gestion du code et des Workspaces** : filtrage en ligne par projet/chat sur la liste d'accueil, création de Workspaces locaux, **clonage de dépôts GitHub repensé avec sélecteur de dossier local, `mkdir`, progression asynchrone et enregistrement automatique**, recherche plein texte instantanée dans toutes les conversations (SQLite FTS5), export Markdown, diffs `Modifications`, `git status` rapide mis en cache + `Commit & Push` natif et gestion des branches. La liste des conversations et les bulles de chat affichent automatiquement des **badges d'état de PR GitHub en temps réel et des fenêtres de détail**, aux côtés des commandes `/slash`, du guide d'astuces et gestes et des tableaux de santé MCP / Skills.
- **Curseur inter-appareils et périphériques physiques** : le moteur Follow-Me arbitre intelligemment les sessions actives entre le bureau et le mobile. L'intégration matérielle via `integrations/yoooclaw/` permet à des boutons talkie-walkie portables d'injecter directement la voix dans la session active.

</details>

## 📊 Multigravity : Widgets de Quota Google Antigravity iOS & Android (5 Heures et Hebdomadaire)

Multigravity propose des **widgets natifs d’écran d’accueil et d’écran verrouillé** sur **iOS** (`WidgetKit` : écran verrouillé, En veille, iPad, CarPlay et complications Apple Watch) ainsi que sur **Android** :

- **Suivi en direct des quotas 5h et hebdomadaires :** Visualisez les pourcentages restants Gemini et Claude, le compte à rebours de réinitialisation et le rythme de consommation sans ouvrir l’app.
- **Alertes proactives :** Recevez des notifications push en français en cas de quota faible (`≤20%` / `≤5%`) ou de réinitialisation anticipée.
- **Modèle local-first :** En usage standard, la passerelle `mgy` communique directement avec votre instance Antigravity locale via LAN, Tailscale, IPv6 ou relais chiffré de bout en bout (`mgy-e2ee-v1`), sans connexion Google sur le téléphone. [Guide Widgets de Quota](https://multigravity.app/fr-quota-widget.html) · [Sécurité & E2EE](https://multigravity.app/fr-security.html)

## 🔔 Multigravity : Approbations Écran Verrouillé & Dynamic Island + Google Antigravity `/swarm`

Suivez vos tâches multi-agents `/swarm` Google Antigravity et validez les commandes terminal depuis **iPhone, iPad, Apple Watch et Android** sans bureau distant (VNC/RDP) ni SSH/tmux mobile :

- **Approbation en un geste depuis l’écran verrouillé, Dynamic Island et Apple Watch :** Recevez des alertes APNs/FCM même en arrière-plan, consultez la commande et le diff, puis autorisez ou refusez sans coupure.
- **Vue ruche `/swarm` native (double volet sur iPad) :** Inspectez le coordinateur, chaque worker parallèle et les modèles réellement utilisés, et ouvrez n’importe quel fil d’exécution en un toucher.
- **Continuité à distance :** Host Sleep Guard empêche la mise en veille de l’hôte pendant les tâches actives et le relais `mgy-e2ee-v1` maintient la session entre Wi-Fi et 5G. [Guide `/swarm` & Approbations](https://multigravity.app/fr-swarm-mobile.html) · [App Officielle vs Multigravity](https://multigravity.app/fr-mobile-guide.html)

## ❓ FAQ

**Puis-je éteindre mon ordinateur ?**

L’espace de travail local nécessite un hôte en ligne. Google Remote Agents peut continuer dans le cloud lorsque l’ordinateur est éteint. Google Remote Control se connecte à un hôte en ligne par WebRTC chiffré, directement ou par relais. [Remote Control](https://antigravity.google/docs/remote-control/)

**Dois-je me connecter à Google sur le téléphone ?**

Associez le téléphone à votre passerelle. Le changement facultatif de compte peut lire les identifiants OAuth locaux, les renouveler auprès de Google et redémarrer Antigravity. Le fournisseur du modèle choisi peut traiter vos requêtes.

Si les notifications sont activées, le relais traite brièvement le contenu avant sa remise par Apple ou Google. Le masquage strict est désactivé par défaut. Réglez `MGY_PUSH_REDACT=1` ou coupez les notifications. Les services d’IA externes et les webhooks reçoivent les données configurées. [Sécurité](SECURITY.md) · [Confidentialité](PRIVACY.md)

**Pourquoi l’envoi de 100 MiB échoue-t-il en déplacement ?**

En direct, la limite réglable est de 200 MiB par fichier par défaut. Avec un relais, le maximum est de 64 MiB ou la limite configurée si elle est inférieure. Le client, le type de fichier et le service destinataire peuvent imposer d’autres limites.

**Quelle version utiliser ?**

Préférez la version stable au quotidien. Consultez les fichiers disponibles sur la page Beta. Sur iOS, privilégiez TestFlight. Les versions proposées varient selon le groupe. [Version stable](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · La signature personnelle est possible uniquement si `*-unsigned.ipa` figure sous Assets sur la page Beta. Ces versions ne reçoivent ni notifications APNs officielles ni mises à jour à distance des Activités en direct.
- **Android** · La version Google Play se met à jour via la boutique et utilise le sélecteur système et les notifications FCM standard. Direct propose les mises à jour dans l’application, un sélecteur intégré et un service dataSync au premier plan. L’APK Beta relève de Direct. Ces paquets distincts exigent le même canal, une signature compatible et un code de version autorisé pour une mise à jour sur place. La signature de Direct v1.2.6 et des versions antérieures diffère. Sauvegardez vos données avant de désinstaller puis réinstaller une fois.
- **Beta** · Le préchauffage de la fenêtre de cinq heures est désactivé par défaut. Son activation envoie une requête qui peut consommer du quota.

## Google Antigravity Mobile & Remote Control Officiel vs Multigravity

Comparaison des applications natives. L’accès dépend aussi du réseau, de la région de la boutique et des règles de votre organisation. · 2026-12-26

| Critère | Google Antigravity Mobile (Officiel) | Multigravity (Gratuit · MIT Natif) |
| :--- | :--- | :--- |
| **Plateformes & OS** | iOS / iPadOS 26+ · Android 14+ (téléphones, pliables, tablettes ; langue de l’appareil) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 langues) |
| **Contrôle à distance & validations** | Validations, réponses depuis notifications Android, diffs, aperçu localhost, dictée et Swarm ; Remote Agents cloud PC éteint | Validations écran verrouillé & Dynamic Island (APNs / FCM), Apple Watch en 2 taps, diffs, aperçu localhost & `/swarm` Hive |
| **Quotas & outils locaux** | [Aperçu Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Widgets de quota 5h/hebdo (compte actif local, autres à la demande, basculement auto désactivé par défaut), envoi programmé, PTY, Git Commit / Push & Live Voice |
| **Connexion & régions** | Google Cloud / WebRTC chiffré ; restrictions dans l’EEE, au Royaume-Uni et en Suisse ; pas de Gemini Enterprise | Passerelle locale `mgy` via LAN, Tailscale, IPv6 ou relais `mgy-e2ee-v1` / auto-hébergé ; utilisable dans l’EEE, UK, Suisse et Enterprise ([Comparatif complet](https://multigravity.app/fr-mobile-guide.html)) |

Les applications natives de Google sont soumises à des restrictions dans l’EEE, au Royaume-Uni et en Suisse. Gemini Enterprise n’est pas pris en charge sur mobile. Les comptes Gemini Team et Workspace facturés à l’usage éligibles peuvent nécessiter l’accord d’un administrateur. Le Web a ses propres conditions. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Commandes CLI et configuration

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Version stable · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Installation et dépannage](docs/installation_and_testing_guide_fr.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Pour une installation autonome, `mgy update` recherche une version stable plus récente et `mgy update --beta` une bêta. Une bêta plus récente ne revient pas automatiquement en arrière. Attendez la prochaine version stable ou sauvegardez et vérifiez la compatibilité avant un retour manuel. Avec Homebrew, utilisez `brew upgrade mgy` ; avec WinGet, utilisez `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Vue d'ensemble de l'architecture</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Le relais par défaut ne demande aucune configuration manuelle de cloudflared. Le programme d’installation peut le télécharger en secours.

```bash
mgy service install  # Enregistre le service d'arrière-plan au démarrage (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Consulte l'état et les journaux du service (prend en charge start / stop / restart / logs -f / uninstall)
mgy pair             # Génère un nouveau code QR d'appairage (options -copy / -uri / -hub pour un code Hub à 6 caractères)
mgy hub              # Lance le Hub multi-hôtes (détecte automatiquement les hôtes mgy en LAN ; prend en charge -headless)
mgy hub pair <name>  # Appaire un hôte mgy détecté en LAN avec un code de confirmation à 6 caractères
mgy cockpit          # Configure le service de rapport Cockpit et son jeton d'accès
mgy cloudflare       # Configure le tunnel Cloudflare (alias : mgy cf)
mgy list             # Liste les appareils appairés
mgy help             # Affiche la liste complète des commandes et options de démarrage
```

- **Chemin de configuration par défaut** : `~/.multigravity/.env` (migre automatiquement l'ancien dossier `~/.antigravity-mobile/`).
- **Documentation avancée** : Parcourez le [Centre de documentation](docs/README.md) — notamment le [Guide d'intégration et de dépannage Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), le [Guide du relais auto-hébergé (BYO-Relay)](docs/self_hosted_relay_guide_en.md), le [Guide IPv6 Direct](docs/ipv6_direct_guide_en.md), le [Guide du Hub multi-hôtes](docs/hub_guide_en.md), le [Guide d'installation et d'exploitation](docs/installation_and_testing_guide_fr.md), le [Guide de compilation iOS](docs/ios_build_guide_en.md) et les [Notes d'intégration RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Désinstallation</summary>

> **Désinstallation** · Pour retirer uniquement le service de démarrage, utilisez `mgy service uninstall`. Arrêtez séparément les processus au premier plan. Par défaut, les scripts effacent réglages et jumelages et peuvent interrompre d’autres tunnels cloudflared. Téléchargez et examinez le script. Ces exemples conservent les réglages et cloudflared. Avec Homebrew, utilisez `brew uninstall mgy` ; avec WinGet, utilisez `winget uninstall GHSaiMo.Multigravity`.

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

## Compilation et contributions

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Sécurité](SECURITY.md) · [Confidentialité](PRIVACY.md)

Utilisez la chaîne d’outils Go adaptée ou activez la sélection automatique. `make test` couvre cmd et internal. `go test ./...` inclut web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Kit média](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Écosystème communautaire

En complément de la passerelle CLI officielle et légère `mgy`, des développeurs de la communauté créent des outils compagnons open-source indépendants basés sur le [contrat officiel CLI v1 `--json`](docs/cli_json_contract.md) :

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (par [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Présentation #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Un client léger avec interface graphique et icône dans la barre système pour la passerelle officielle `mgy` (Tauri v2 + Rust + React). Il réutilise le binaire officiel `mgy` et le répertoire `~/.multigravity` sans modifier le cœur de la passerelle. Il propose la résidence dans la barre système (libération automatique du WebView à la fermeture), la supervision sans fenêtre de console avec nettoyage des processus orphelins, la reprise en un clic d'instances externes ou de services en arrière-plan, l'appairage QR haute définition avec retour en direct, la révocation d'appareils en ligne/hors ligne, les journaux en direct anonymisés, l'édition visuelle de `.env` sur liste autorisée, le téléchargement de `mgy` en un clic (vérifié par SHA-256), l'accélération par proxy/miroir ainsi que la localisation complète en **20 langues** de l'interface et du menu système alignée sur `mgy` (y compris RTL pour l'arabe et l'hébreu). Disponible pour **Windows (x64)** (installateur & portable), **macOS (Apple Silicon)** (`.dmg`) et **Linux (x64)** (`.deb` & `.AppImage`).

> ℹ️ Les projets listés ci-dessus sont maintenus indépendamment par la communauté et ne constituent pas des livrables officiels de ce dépôt. Pour tout bug ou suggestion, veuillez ouvrir une Issue directement sur le dépôt du projet concerné.

---

<a id="telegram-group"></a>
## 💬 Communauté et retours

### ✈️ Groupe Telegram (International)

Rejoignez notre groupe Telegram officiel **[t.me/mgyapp](https://t.me/mgyapp)** pour signaler des bugs, proposer des fonctionnalités, échanger et suivre les actualités des versions !

<a id="wechat-group"></a>
### 💬 Groupe d'utilisateurs WeChat

Scannez d'abord le code QR ci-dessous dans WeChat pour ajouter ce contact et indiquez **`mgy`** dans votre demande d'ami afin d'être invité au **groupe d'utilisateurs WeChat mgy**. Si l'ajout échoue, dépliez le code QR de secours ci-dessous :

<p align="center">
  <img src="images/wechat_group.jpg" alt="Code QR du groupe WeChat Multigravity (indiquez mgy pour rejoindre le groupe)" width="260" />
</p>

<details>
  <summary>Impossible d'ajouter ? Afficher le code QR WeChat de secours</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Code QR WeChat de secours Multigravity (indiquez mgy pour rejoindre le groupe)" width="260" /><br/>
    <sub>Si le compte ci-dessus ne peut pas être ajouté, scannez ce code de secours en indiquant <b>mgy</b> dans la demande.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Soutenir le projet

**Multigravity** est entièrement gratuit, open source, sans publicité et sans aucun paywall sur ses fonctionnalités essentielles. S'il vous fait gagner du temps au quotidien, vous pouvez offrir un café à l'auteur sur **Ko-fi** (PayPal / Visa / Mastercard, 0 % de frais de plateforme) ou **Afdian** (WeChat Pay / Alipay) — l'intégralité des soutiens sert directement à couvrir les frais d'infrastructure courants :

- 🌐 **Pool mondial multi-régions de relais zéro connaissance (`mgy-relay`)** et débit VPS
- 🔔 **Relais de notifications push / APNs**, infrastructure Cloudflare et hébergement du domaine officiel
- 🍎 **Adhésion annuelle à l'Apple Developer Program** (pour la distribution officielle sur l'App Store iOS et TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Soutenir Multigravity sur Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Soutenir Multigravity sur Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Remerciements

Le parcours de Multigravity, d'une première étincelle jusqu'à un compagnon multiplateforme complet, n'aurait pas été possible sans l'inspiration, le soutien communautaire et les contributions des partenaires suivants :

- **[@k7airos](https://github.com/k7airos) (Akang · Fondateur de la communauté Zaozao Jishi / 早早集市)** : Merci d'avoir bâti et fait vivre la communauté dans laquelle l'idée de Multigravity a germé en septembre 2026 — du tout premier prototype et de la première publication open source jusqu'aux tests terrain initiaux et aux échanges autour de l'accès distant et du tunneling. Akang a également soumis la toute première pull request communautaire de ce dépôt ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), corrigeant le basculement réseau cellulaire vers Tailscale/VPN sur iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)** : Soutien et testeur clé de la première heure ayant apporté des idées d'architecture majeures pour le chiffrement E2EE des notifications push et le hub d'agrégation multi-nœuds (`mgy hub`), ainsi que des audits approfondis de l'architecture et des frontières de sécurité du Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)** : Soutien et co-constructeur clé de la première heure (impliqué en continu depuis la PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), auteur de nombreuses investigations terrain multiplateformes ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) et d'améliorations majeures de stabilité et de fonctionnalités — dont l'élimination de la latence de saisie dans les longues conversations iOS, l'enrichissement de Post-Compact Rehydration avec filtrage par projet, la visionneuse/interrupteur Lifecycle Hooks en lecture seule, ainsi que la synchronisation des permissions de notification et la résolution des cartes zombies Live Activity sur iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235), etc.).
- **[@iamtmac](https://github.com/iamtmac) (39)** : Soutien et testeur clé de la première heure ayant aidé à diagnostiquer des cas réels dès novembre 2026 — corrigeant le plantage de l'onglet Plugins sur mobile et ajoutant la compatibilité avec l'index de comptes SQLite de Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — avant de renforcer durablement la fiabilité backend autour des courses de données Hub et de la migration d'IP des nœuds, du tri des sondes Relay, de la cohérence du cache du panneau de quotas, de la détection d'instances mortes dans Inspector et de la rotation des journaux sous Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)** : Contributeur open source majeur ayant apporté de vastes améliorations sur l'ensemble de la pile, en particulier pour peaufiner l'**ergonomie frontend et les détails d'interaction iOS** — dont l'éditeur plein écran sur place en verre dépoli, les mentions `@` sensibles au curseur, la protection contre l'arrêt accidentel après envoi, les correctifs du bouton de retour en bas, les surcharges de permissions par conversation, la traduction paresseuse des étapes et réflexions au dépliage, le balayage 120 Hz révélant l'horodatage et la durée de réponse IA, le réordonnancement des conversations par glisser-déposer, la compatibilité iOS 18+, les optimisations de rendu `@Observable` et la paramétrisation des builds auto-signés — tout en contribuant fortement au moteur de brouillons synchronisés multi-appareils (Roaming Drafts), à la prise en charge d'API personnalisées pour l'assistance IA, à la localisation Desktop/Web ainsi qu'au durcissement de la concurrence, de la sécurité et des performances du Gateway Go.

Nous remercions également chaleureusement **[l'ensemble des contributeurs open source](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** qui ont soumis des pull requests, signalé des bugs, enrichi la documentation et les traductions ou partagé leurs retours dans la communauté — chaque contribution fait progresser Multigravity.

---

## 📄 Licence

Ce projet est publié sous [licence MIT](LICENSE). Les issues et pull requests sont les bienvenues !
