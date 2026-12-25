# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <b>Français</b> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Le compagnon mobile et distant full-stack pour Google Antigravity AI Agent.**  
> Chats en temps réel, validations de décisions, workflows multi-agents, jauges de contexte et suivi des quotas sur votre iPhone, iPhone Duo, iPad, Android ou navigateur mobile — partout, à tout moment.  
> ✨ **Points forts** : widgets natifs **iOS & Android pour les quotas 5h et hebdomadaires**, **approbations en un geste via Dynamic Island et écran verrouillé**, **Apple Watch autonome (`v1.3.9`)** et **aperçu en direct localhost avec sélecteur d'éléments sur mobile** — 100 % gratuit et open-source MIT en 20 langues.  
> 🔒 **Pont local officiel ConnectRPC · Zéro extraction d'identifiants** : le Gateway Go local communique directement avec le runtime officiel Antigravity sur votre propre machine via **ConnectRPC** local — **sans jamais extraire de jetons Google OAuth, sans jamais agir comme proxy API et sans mutualisation automatique de comptes (account pooling)**. Les trajets par relais imposent le chiffrement de bout en bout zéro connaissance `mgy-e2ee-v1`, et la consultation facultative des quotas de comptes de secours se fait uniquement à la demande en chargement paresseux, sans aucun polling d'arrière-plan.  
> 
> *Le dépôt s'appelle `antigravity-mobile`, la marque officielle du produit est **Multigravity** et l'outil CLI global est **`mgy`**.*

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
  <img src="images/fr/hero.jpg" alt="Multigravity — Le compagnon mobile natif pour Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Site officiel</b> : <a href="https://multigravity.app/fr.html">multigravity.app/fr.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b> : <a href="https://apps.apple.com/app/id6835508934">Télécharger sur iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b> : <a href="https://testflight.apple.com/join/YM7f4aSK">Bêta publique</a> &nbsp;·&nbsp; ▶ <b>Google Play</b> : <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Télécharger sur Android</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Dernière version v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Canal Bêta</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">Groupe WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Soutenir</a>
</p>

> 🎉 **Multigravity pour iOS est officiellement disponible sur l'Apple App Store !**  
> Aucune compilation manuelle ni auto-signature requise. Téléchargez directement depuis l'**[App Store](https://apps.apple.com/app/id6835508934)** (disponible dans 174 pays et régions, dont la France, le Canada, la Belgique, la Suisse et les États-Unis ; inclut un **mode démo hors ligne** prêt à l'emploi sans configuration), ou rejoignez la **[bêta publique TestFlight](https://testflight.apple.com/join/YM7f4aSK)** pour tester les toutes dernières avancées.

https://github.com/user-attachments/assets/2779bfd8-1fd5-46f2-bef0-b15a1cf7a08a

---

## ⚡ Démarrage rapide

### 1. Installer le Gateway bureau / serveur (`mgy`)

Prend en charge **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / serveurs sans écran)** et **Windows (x86_64)** avec des scripts d'installation et de désinstallation natifs en **English / 简体中文 / 日本語**. Détecte automatiquement les proxys locaux et choisit le téléchargement GitHub direct ou des miroirs accélérés selon votre région et la connectivité :

**Homebrew (macOS / Linux — recommandé) :**
```bash
brew install GHSaiMo/tap/mgy
```

**Script en une ligne (macOS / Linux / Windows Git Bash) :**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell) :**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Laisser votre agent IA l'installer (Antigravity / Claude Code / Cursor / Codex) :**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Ou chargez directement la compétence Agent Skill fournie : [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Pour les utilisateurs en Chine continentale (Accélération par miroir)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Vous préférez une interface graphique et la barre système ?** Essayez le compagnon bureau open-source maintenu indépendamment par la communauté **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (Windows / macOS / Linux, interface et barre système en 20 langues, pilote le binaire officiel `mgy` sans fenêtre de console — [en savoir plus](#community-ecosystem)).

### 2. Installer ou ouvrir le client mobile / Web
- **iOS** : 🎉 Disponible officiellement sur l'Apple App Store ! Installez-le en un geste depuis l'**[App Store](https://apps.apple.com/app/id6835508934)** (interface native en **20 langues : 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), rejoignez la **[bêta publique TestFlight](https://testflight.apple.com/join/YM7f4aSK)** ou installez par sideload la dernière archive `Multigravity-*-unsigned.ipa` depuis le **[Canal Bêta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** (l'IPA non signé est publié uniquement sur le canal Bêta ; la version stable iOS passe par l'App Store ; pour compiler depuis les sources, consultez le [Guide de compilation locale iOS et débogage sur appareil](docs/ios_build_guide_en.md)).
- **Android** : 🎉 Officiellement disponible sur **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` dans 177 pays/régions avec mode Démo hors ligne) ; ou téléchargez `Multigravity-v1.3.9.apk` directement depuis [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (signé avec notre keystore privé de publication, avec mises à jour intégrées vérifiées par SHA-256 dans **Paramètres → À propos → Version** et suivi via [Obtainium](https://github.com/ImranR98/Obtainium) ; les utilisateurs en `v1.2.7`–`v1.3.8` mettent à jour sur place, tandis que ceux en `v1.2.6` ou antérieur doivent désinstaller une seule fois au préalable).
- **Web bureau PC / PWA mobile** : Aucune application à installer. Ouvrez votre sous-domaine dédié permanent (`https://<8hex>.multigravity.app`) affiché dans la console `mgy` pour profiter du **Workbench bureau complet (hors PWA)** sur PC ou ajoutez la PWA mobile (`/?view=pwa`) à votre écran d'accueil — entièrement chiffrée E2EE et suivant automatiquement les changements de nœud sans réappairage.
- **🧪 Canal Bêta continu (Aperçu / Sideload)** : Consultez le lien permanent **[Canal Bêta GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** pour obtenir les derniers binaires de Gateway en avant-première, l'APK Android Bêta signé avec la même clé et l'**IPA iOS non signé**. Sur ordinateur, exécutez `mgy update --beta` (ou installez avec `MGY_CHANNEL=beta`) pour suivre les versions bêta — les utilisateurs de la branche stable ne sont jamais affectés, et `mgy update` permet de revenir à tout moment à la version stable.

### 3. Lancer et scanner le code QR pour appairer
```bash
mgy
```
Lancé au premier plan, `mgy` se connecte automatiquement au pool de relais E2EE multi-régions (**sans `cloudflared`**), affiche votre **sous-domaine dédié permanent (`https://<8hex>.multigravity.app`)** et imprime un code QR d'appairage à usage unique à scanner sur mobile ou à ouvrir sur navigateur PC.

- **Appairer un second hôte / serveur Linux sans écran** : Lancez `mgy` sur la machine supplémentaire (ou `mgy pair -uri` via SSH pour obtenir un lien `agy://pair?...` sur une seule ligne). Dans la liste des conversations de l'app mobile, **appuyez longuement sur le titre supérieur `Multigravity`** pour ouvrir le sélecteur d'hôtes et touchez **Ajouter un hôte** — scannez le code QR, touchez **Saisir ou coller le lien d'appairage** en bas pour importer l'URI complète `agy://pair?...` en un geste, ou ouvrez directement le lien profond `agy://pair?...` sans dissocier votre hôte existant.

---

## 🖼️ Galerie d'interfaces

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

> *Toutes les captures d'écran ci-dessus proviennent du **mode démo hors ligne** intégré (interface native française en mode sombre, alignée sur les protocoles d'Antigravity 2.36.0 avec Dynamic Island, Activités en direct sur écran verrouillé et widgets d'écran d'accueil iOS) — essayez-le immédiatement avant tout appairage.*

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

---

## ✨ Fonctionnalités clés

### 1. Streaming temps réel homogène, Launchpad et suite d'assistance IA sur toutes les plateformes
- **4 surfaces couvertes, interface native en 20 langues et Multi-Gateway découplé** : client natif **iOS** (SwiftUI / Swift 6, avec adaptation pliable **iPhone Duo** et Actions rapides d'écran d'accueil), client natif **Android** (Jetpack Compose Material 3), **PWA Web** embarquée sans étape de build et **Workbench bureau (`/`)** — avec négociation automatique parmi **20 langues (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (et repli propre vers l'anglais pour les autres régions), **bascule multi-hôtes découplée** (balayage horizontal sur le titre, sélecteur d'hôtes centré et alertes de validation pour les hôtes inactifs) ainsi que **mise à jour distante du Gateway `mgy` en un tap** dans **Paramètres → À propos → Mises à jour de l'hôte**.
- **Launchpad de nouveau chat à deux états et synchro des modèles par compte** : passez en douceur entre Focus compact et Exploration étendue avec commandes slash épinglées, modèles de prompts, lanceurs de workflows et raccourcis synchronisés entre appareils ; synchronise vos **modèles principal et secondaire par compte** sur tous vos terminaux.
- **Suite d'assistance IA** : alimentée sans état par le RPC local Antigravity (zéro session supplémentaire, réglages synchronisés entre appareils) avec prise en charge de **clés API personnalisées, catalogues de fournisseurs du Gateway et sélection distante `/models`** : **Traduction intelligente** (titres traduits automatiquement, chapitres de plan, **traduction paresseuse à la demande des étapes et réflexions au dépliage pour éviter toute explosion de tokens**, suivi en direct et Activités en direct iOS — désactivée par défaut sur les appareils en anglais et ciblant dynamiquement le français, le chinois simplifié/traditionnel, le japonais, le turc ou d'autres langues système), **Suggestions de prompt suivant** (puce intégrée avec tap pour insérer et barre de progression par appui maintenu 1,2 s pour envoyer) et **Réhydratation post-`/compact`** (hook local léger `PreInvocation` restaurant une seule fois le contexte récent après `/compact`).
- **Carte de plan d'étapes de niveau bureau, KaTeX hors ligne et éditeur plein écran à la demande** : **Cartes de plan d'étapes** natives, lignes de progression dépliables `En cours`, **éditeur plein écran non destructif à la demande**, **modes de tri des conversations**, **mise en pause du défilement automatique lors du scroll manuel**, **plan complet des tours, cache disque de fenêtre finale** et décodage de trajectoires en flux > 64 Mio ; coloration syntaxique pour plus de 180 langages, code en ligne à fort contraste en mode clair (`#D97706`), diffs de code au mot près, **rendu mathématique KaTeX hors ligne (avec `mhchem` et polices embarquées)**, réparation automatique Mermaid, **aperçus d'images HD à deux niveaux**, **cartes d'aperçu d'artefacts HTML interactifs**, **MCP Apps (`ui://`) / Generative UI** à thème injecté et aperçus PDF en chargement paresseux.

### 2. Décisions critiques, capacités d'Antigravity 2.36.0 et synergie de modèles
- **Cartes de décision interactives, permissions par conversation et aperçu diff à haut risque** : prise en charge complète de `ask_question` à choix unique et **choix multiples**, validations de commandes critiques avec en-tête récapitulatif et aperçus diff repliables, **épinglage des validations dans la boîte de réception Agent**, autorisations d'écriture ciblées, **surcharge du mode de permissions par conversation** (`Review` / `Auto` / `Turbo` par tap cyclique et sélecteur glissant), révocation des permissions de plugins et autorisation en un clic pour les Workspaces non approuvés.
- **Parité complète avec Antigravity 2.36.0** : prise en charge native de **Gemini 4 Neon** (effort `XHigh`), **Orchestrator (Neon / Carbon / Argon)** regroupé en sous-menu, Hydrogen, Carbon et Claude 5.5 avec affichage direct du quota de pool ; plus **Vue en direct du navigateur et prise en main tactile**, **gestion des hôtes SSH distants**, **découverte Marketplace et finalisation OAuth Plugins/MCP**, recherche de fichiers et de code dans le Workspace, instantanés d'artefacts, PR Worktree et détection automatique du relais vocal `agy CLI`.
- **Validation de plans, tiroir intégré `/btw`, multi-slash et archivage** : exécution en un clic via `Poursuivre`, **archivage des conversations**, embranchement Fork/Worktree, retour arrière du code et **plusieurs commandes `/slash` ordonnées** dans un même message ; **tiroir de branche `/btw` repensé avec arborescence** et insertion en un tap dans le chat principal, ainsi que puces `/skill` avec aperçu au toucher.

### 3. Workflows multi-agents, tableau Swarm, terminal et automatisations
- **Cycle de vie dynamique des workflows (`run_workflow`)** : démarrage rapide depuis des modèles intégrés ; interception des scripts d'orchestration Python par carte de validation de sécurité ; visualisation en direct des pipelines d'étapes, grilles de sous-agents concurrents affichant le **modèle réellement exécuté** par chaque agent, journaux de terminal et artefacts JSON structurés. Un tap sur les barres d'état des sous-agents actifs ouvre directement le détail.
- **Tableau Swarm et terminal en direct** : tableau de collaboration Swarm (`/swarm`) de niveau bureau avec pagination, **listes Markdown imbriquées et bouton flottant de retour en bas**, et **sessions Swarm actives remontées en tête avec badges d'abeilles pixel animées** ; flux WebSocket de terminal PTY natif, activation/désactivation dynamique des serveurs MCP, gestion CRUD des mémoires d'agent et contrôle des sous-agents navigateur.
- **Automatisations alignées sur le bureau et Centre global des tâches** : créez des automatisations sur toutes les plateformes via **Créer par prompt** ou l'éditeur cron (bulles de prompt des tâches planifiées repliées par défaut et dépliables au toucher, sauvegarde locale hors ligne par analyse et déclencheur « Exécuter maintenant ») ; suivez les tâches globales d'arrière-plan avec lecture en continu des journaux du terminal.

### 4. Voix temps réel full-duplex et interaction multimodale
- **Appels vocaux temps réel, dictée et narration** : protocole vocal temps réel full-duplex d'Antigravity pris en charge sur toutes les plateformes (annulation d'écho acoustique matérielle AEC incluse sur iOS) ; dictée vocale en flux, lecture audio des réponses, sous-titres en direct, interruption naturelle en cours de conversation et lecture à vitesse variable.
- **Entrées multimodales et artefacts** : prise en charge des mentions de contexte `@`, sélecteur d'albums avec **sélection multiple par glissement et défilement auto en bord d'écran**, envoi audio/vidéo (`≤ 200 Mo`, dont notes vocales `.amr`) et fichiers généraux (`≤ 50 Mo`) via **E2EE en flux `req-bin2` avec progression réelle et reprise idempotente** ; **extraction intelligente des archives ZIP d'historique WeChat, mise en cache hors ligne et rendu typographique natif** ; fenêtre unifiée de sélection libre de texte sur toutes les plateformes ; numérisation de documents iOS ; génération d'images IA ; et partage en un clic de longs posters avec 7 thèmes soignés (dont Solarized Light, Nord, etc.).

### 5. Répartition du contexte et tableau de bord des quotas
- **Répartition du contexte en temps réel, synthèse des tokens et débit** : la barre supérieure du chat affiche les anneaux d'utilisation du contexte en direct, l'**inspection de répartition du contexte avec saut cliquable vers les 3 étapes les plus consommatrices**, la synthèse des tokens de la session, les repères de plafond de compactage et les vitesses `TTFT / TPS`, complétés par des cartes de secours `/compact` en un tap à l'approche de la limite.
- **Actualisation des quotas à faible risque, réserves de réinitialisation, clin d'œil littéraire et graphiques glissables** : suivi en temps réel des quotas Claude / Gemini (5h et hebdomadaire) et Argon avec **réserves de réinitialisation de quota** en lecture seule ; le compte actif lit directement le LS local, tandis que les comptes de secours n'effectuent aucun polling d'arrière-plan grâce à une **actualisation paresseuse à la demande toutes les 10 minutes** via le WebSocket local de **Cockpit Tools v1.5+**. Prend en charge le **changement manuel entre vos propres comptes** (sans account pooling automatisé), l'estimation dynamique des coûts et quotas, un **carrousel d'historique des tokens à 3 vues** navigable par balayage, un **clin d'œil littéraire mondial sur les tokens en 5 langues** et des posters de rapport WYSIWYG.
- **Widgets complets Quotas et Chats actifs + Activités en direct CarPlay (iOS)** : suite WidgetKit complète couvrant `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) et **`AgentStatusWidget` (Chats actifs `Small`–`Large`)** sur iPhone, iPad, En veille (StandBy), widgets CarPlay iOS 26 et bureau macOS — affichant soldes 5h/7j en direct, comptes à rebours de réinitialisation, actualisation en un tap et état multi-sessions ; le tableau de bord CarPlay et la Pile intelligente Apple Watch affichent également sur deux lignes à fort contraste les étapes actives et alertes de validation.

### 6. Boucle d'ingénierie mobile et écosystème matériel
- **Gestion du code et des Workspaces** : filtrage en ligne par projet/chat sur la liste d'accueil, création de Workspaces locaux, **clonage de dépôts GitHub repensé avec sélecteur de dossier local, `mkdir`, progression asynchrone et enregistrement automatique**, recherche plein texte instantanée dans toutes les conversations (SQLite FTS5), export Markdown, diffs `Modifications`, `git status` rapide mis en cache + `Commit & Push` natif et gestion des branches. La liste des conversations et les bulles de chat affichent automatiquement des **badges d'état de PR GitHub en temps réel et des fenêtres de détail**, aux côtés des commandes `/slash`, du guide d'astuces et gestes et des tableaux de santé MCP / Skills.
- **Curseur inter-appareils et périphériques physiques** : le moteur Follow-Me arbitre intelligemment les sessions actives entre le bureau et le mobile. L'intégration matérielle via `integrations/yoooclaw/` permet à des boutons talkie-walkie portables d'injecter directement la voix dans la session active.

### 7. E2EE zéro connaissance, pool de relais multi-régions et notifications push sécurisées
- **Sous-domaine dédié permanent, pool de relais E2EE multi-régions et SSO sans réappairage** : se connecte immédiatement au pool de relais E2EE multi-VPS zéro connaissance sans aucune dépendance à `cloudflared` (sonde RTT multi-échantillons sensible aux pertes, épinglage à hystérésis, sonde rapide au réveil, bascule automatique), exposant votre **sous-domaine permanent (`https://<8hex>.multigravity.app`) pour accéder directement au Workbench bureau PC (hors PWA)** avec coffre SSO central et auto-réparation 503 lors des bascules de nœuds ; prend aussi en charge **[BYO-Relay](docs/self_hosted_relay_guide_en.md)**, **[IPv6 Direct (Double pile / HTTPS natif)](docs/ipv6_direct_guide_en.md)**, le Wi-Fi local (LAN) et Tailscale.
- **Notifications push par appareil en 20 langues, confidentialité Activité en direct à 3 modes, validations sur écran verrouillé et vigie de quotas 5 pools** : **APNs iOS natif, validations rapides sur écran verrouillé et Activités en direct** (avec régulation de 30 s pour les APNs de routine et **confidentialité du résumé d'Activité en direct à 3 modes : Tout afficher / Masquer verrouillé / Tout masquer**) et **FCM Android**, traduits **pour chaque appareil appairé** en **20 langues (`简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu`)** (avec repli propre vers l'anglais) ; prend en charge le **masquage des notifications push (`MGY_PUSH_REDACT`)**, les préférences de notification personnalisables, les alertes de tâche bloquée, des titres distincts pour les alertes à haut risque, le retrait silencieux des alertes déjà traitées sur le bureau, l'ensemble des 5 pools de quotas et la prévention de mise en veille de l'hôte pendant l'exécution des tâches.
- **E2EE v2 zéro connaissance et sécurité Local-First** : implémente **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM avec protection anti-rejeu et séquence WebSocket), Force-E2EE et rejet strict du texte en clair sur les routes relais (`HTTP 426`), avec stockage Keychain / EncryptedSharedPreferences, listes noires de chemins sensibles et limitation de débit WebSocket.

---

## 🏛️ Vue d'ensemble de l'architecture

```text
Clients mobiles (iOS / Android / PWA) ──[LAN / Tailscale / Relais E2EE zéro connaissance / Cloudflare HTTPS]──▶ Gateway Go mgy ──▶ Cœur Antigravity (language_server)
```

| Couche | Composants clés | Description |
| :--- | :--- | :--- |
| **Clients mobiles** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Interface conversationnelle complète, transport E2EE transparent, appels vocaux, tableaux de workflows, audits de quotas et tokens |
| **Gateway local (`mgy`)** | Binaire Go unique (`cmd/gateway` / `internal/`) | Découverte d'instance auto-réparatrice, pont relais E2EE / WebSocket / ConnectRPC, recherche FTS5, moteur de quotas et notifications push |
| **Distant et matériel** | Relais zéro connaissance (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Pool de relais E2EE multi-régions, repli Cloudflare automatique, mesure de latence concurrente, pont vocal pour périphériques portables |

---

## 🛠️ Commandes CLI et configuration

```bash
mgy                  # Démarre le Gateway au premier plan et affiche le code QR d'appairage (français : mgy --lang fr)
mgy service install  # Enregistre le service d'arrière-plan au démarrage (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Consulte l'état et les journaux du service (prend en charge start / stop / restart / logs -f / uninstall)
mgy update           # Vérifie et met à jour le Gateway mgy (accepte une version précise, ex. : mgy update v1.3.9)
mgy pair             # Génère un nouveau code QR d'appairage (options -copy / -uri / -hub pour un code Hub à 6 caractères)
mgy hub              # Lance le Hub multi-hôtes (détecte automatiquement les hôtes mgy en LAN ; prend en charge -headless)
mgy hub pair <name>  # Appaire un hôte mgy détecté en LAN avec un code de confirmation à 6 caractères
mgy cockpit          # Configure le service de rapport Cockpit et son jeton d'accès
mgy cloudflare       # Configure le tunnel Cloudflare (alias : mgy cf)
mgy list             # Liste les appareils appairés
mgy clear all        # Révoque tous les appareils appairés (ou : mgy clear <dev_id>)
mgy help             # Affiche la liste complète des commandes et options de démarrage
```

- **Chemin de configuration par défaut** : `~/.multigravity/.env` (migre automatiquement l'ancien dossier `~/.antigravity-mobile/`).
- **Variables d'environnement principales** : `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` empêche la mise en veille pendant les tâches), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`, détection automatique), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Documentation avancée** : Parcourez le [Centre de documentation](docs/README.md) — notamment le [Guide d'intégration et de dépannage Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), le [Guide du relais auto-hébergé (BYO-Relay)](docs/self_hosted_relay_guide_en.md), le [Guide IPv6 Direct](docs/ipv6_direct_guide_en.md), le [Guide du Hub multi-hôtes](docs/hub_guide_en.md), le [Guide d'installation et d'exploitation](docs/installation_and_testing_guide_en.md), le [Guide de compilation iOS](docs/ios_build_guide_en.md) et les [Notes d'intégration RPC `language_server`](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Désinstaller complètement le Gateway et nettoyer les configurations</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Prend en charge `--keep-config` pour conserver la configuration ou `--keep-cf` pour conserver le moteur Cloudflare)*
</details>

---

## 💻 Compiler depuis les sources

```bash
make build          # Compile bin/mgy
make run            # Lance une instance de test locale
make install-local  # Installe le binaire dans ~/.local/bin/mgy
make test           # Exécute les tests unitaires et d'intégration Go
```

---

## ⚖️ Comparaison : comment utiliser Google Antigravity sur mobile

| Capacité | Antigravity Mobile & Web officiel | Bureau à distance (RDP / RustDesk / VNC) | Wrappers multi-agents tiers | **Multigravity (Compagnon local natif · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **OS, appareils et régions** | Exige iOS 26+ / Android 14+ (pas de tablettes Android Wi-Fi) ; exclut EEE, Royaume-Uni, Suisse et Gemini Enterprise | Visionneuse d'écran générique | Interface wrapper distincte (variable) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (téléphones & tablettes, Google Play & APK signé) & Web ; disponible partout dont UE/UK/CH/Enterprise** |
| **Langues et AI Assist** | Interface uniquement en anglais | Miroir du bureau | Variable selon l'éditeur | **20 langues natives (UI et notifications, dont français) + traduction à la demande AI Assist et suggestions de prompts** |
| **Approbations verrouillées et Dynamic Island** | Alertes push masquées ; pas de Dynamic Island, Live Activities ni widgets | Aucune (ouverture de la visionneuse requise) | Limité / selon la plateforme | **Autoriser/Refuser APNs sur écran verrouillé, Dynamic Island en direct, Live Activities, CarPlay et watchOS autonome (`v1.3.9`)** |
| **Quotas 5h/7j, cache et multi-comptes** | Pas de widgets 5h/hebdo, de heatmap de tokens ni de changement de compte | Écran bureau uniquement | Synchronisation des quotas souvent absente | **Jauges 5 pools 5h/7j, widgets natifs iOS/Android, heatmap 20 semaines, détail du contexte et changement de comptes** |
| **Outils Workbench avancés** | Pas de terminal PTY, Git Commit/Push, Fork/Rollback, Live Voice, `/btw` ni d'envoi audio/vidéo/ZIP | Interface bureau complète (zoom requis) | Remplace ou encapsule harness / MCP / skills | **Terminal PTY, Git Commit & Push, Rollback/Fork, voix full-duplex, tiroir `/btw`, Automations, médias/ZIP 200 Mo et `/swarm` Hive** |
| **Architecture, Cloud vs Local et vie privée** | Code fermé via relais cloud Google & WebRTC ; inclut Cloud Remote Agents PC éteint (Workspace désactivé par défaut) | Session graphique ouverte & relais tiers requis | Dépend d'API / backend tiers | **ConnectRPC auto-hébergé (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) sans exposer les jetons OAuth ; sans re-login mobile au changement de compte PC, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) & Hub** |
| **Licence, coût et aperçu hors ligne** | Gratuit (compte Google requis) ; code fermé | Gratuit / Payant | Gratuit / Abonnement | **100 % Gratuit et open-source MIT, zéro télémétrie, aucun paywall, Mode Démo hors ligne intégré en 5 s** |

## ❓ FAQ

- **Google a lancé son app officielle Antigravity Mobile — pourquoi choisir Multigravity (ou utiliser les deux) ?**  
  Google a lancé son app native **Antigravity Mobile** en décembre 2026 (`iOS 26+` / `Android 14+`), idéale si vous exécutez surtout des **Remote Agents** dans le cloud Google ordinateur fermé. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/fr.html](https://multigravity.app/fr.html)) la complète sans conflit en tant que **workbench mobile local-first 100 % gratuit et open-source MIT**, indispensable si vous avez besoin de : la disponibilité dans **l'EEE (UE), au Royaume-Uni et en Suisse**, sur **Gemini Enterprise** ou un Workspace restreint ; la compatibilité **iOS 17–25**, **Android 8–13**, **tablettes Android** ou installation via [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 régions) ou APK signé ; **20 langues natives (dont le français, le japonais et l'hébreu)** et traduction IA ; **approbations Dynamic Island**, Live Activities et **widgets de quota 5h/7j iOS/Android** ; **terminal PTY, Git Commit & Push, retour arrière, voix full-duplex, `/btw` et médias/ZIP 200 Mo** sur mobile ; ou d'un **E2EE à connaissance nulle** auditable en LAN, Tailscale, IPv6 ou relais auto-hébergé. *(Note : les apps « Antigravity » dédiées aux drones sont sans rapport.)*
- **Quelle est la différence entre Multigravity, `multigravity-pro` et des surcouches tierces comme T3 Code ?**  
  Multigravity est strictement un **compagnon mobile et distant** (binaire CLI `mgy`, site officiel [multigravity.app/fr.html](https://multigravity.app/fr.html)) pour votre IDE/CLI local officiel Antigravity — ce n'est **ni** un lanceur bureau multi-profils (`multigravity-pro`) **ni** un harnais de codage tiers. Votre instance locale officielle d'Antigravity exécute nativement sur votre propre machine chaque appel de modèle, chaque Skill, chaque serveur MCP et chaque agent `/swarm`.
- **Multigravity envoie-t-il mon code source ou mes identifiants Google vers un cloud tiers ?**  
  Non. Multigravity n'extrait aucun jeton d'authentification Google et ne relaie pas les API Google. Toutes les conversations, diffs et pièces jointes restent entre votre téléphone et le Gateway local `mgy` qui tourne sur votre ordinateur. Les connexions par relais distant imposent un chiffrement de bout en bout (`mgy-e2ee-v1` : ECDH P-256 + HKDF-SHA256 + AES-256-GCM ; tout trafic en clair est rejeté avec HTTP 426). Le relais de push APNs facultatif (`push.multigravity.app`) est sans état et ne conserve ni base de données ni journal de messages.
- **Puis-je essayer Multigravity avant d'installer le Gateway bureau ?**  
  Oui. Les versions officielles sur l'**[App Store iOS](https://apps.apple.com/app/id6835508934)** et **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** incluent un **mode démo hors ligne** sans configuration, qui vous permet d'explorer immédiatement l'interface de chat, les cartes de validation, la topologie Hive `/swarm`, la revue de plans Mermaid ainsi que les tableaux de bord de quotas et de tokens avant tout appairage.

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

### ✈️ Groupe Telegram (International · EN / FR / JP)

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
