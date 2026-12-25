# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <b>Русский</b> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub>
</p>


> **Полнофункциональный мобильный и удалённый компаньон для Google Antigravity AI Agent.**  
> Чаты в реальном времени, подтверждение решений, мультиагентные сценарии, индикатор заполнения контекста и мониторинг квот на iPhone, iPhone Duo, iPad, Android или в мобильном браузере — где угодно и когда угодно.  
> ✨ **Ключевые возможности**: нативные виджеты **iOS и Android для квот 5ч и на неделю**, **подтверждение в одно касание через Dynamic Island и экран блокировки**, **автономное приложение Apple Watch (`v1.3.9`)** и **мобильный живой предпросмотр localhost с выбором элементов** — 100% бесплатно и MIT open-source на 20 языках.  
> 🔒 **Официальный локальный мост ConnectRPC · Нулевое извлечение учётных данных**: локальный Go-шлюз общается напрямую с официальным рантаймом Antigravity на вашей машине по локальному **ConnectRPC** — **никогда не извлекает Google OAuth-токены, не работает как API-прокси и не выполняет пулинг аккаунтов (account pooling)**. Маршруты через релей принудительно используют сквозное шифрование с нулевым разглашением `mgy-e2ee-v1`, а опциональная проверка квот резервных аккаунтов выполняется лениво по запросу без фонового опроса.  
> 
> *Репозиторий называется `antigravity-mobile`, официальный бренд продукта — **Multigravity**, а глобальная CLI-утилита — **`mgy`**.*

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
  <img src="images/ru/hero.jpg" alt="Multigravity — нативный мобильный компаньон для Google Antigravity" width="760" />
</p>

<p align="center">
  🌐 <b>Сайт</b>: <a href="https://multigravity.app/ru.html">multigravity.app/ru.html</a> &nbsp;·&nbsp; 🍎 <b>App Store</b>: <a href="https://apps.apple.com/app/id6835508934">Скачать для iOS</a> &nbsp;·&nbsp; 🧪 <b>TestFlight</b>: <a href="https://testflight.apple.com/join/YM7f4aSK">Публичная бета</a> &nbsp;·&nbsp; ▶ <b>Google Play</b>: <a href="https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity">Скачать для Android</a> &nbsp;·&nbsp; 📦 <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/latest">Последний релиз v1.3.9</a> &nbsp;·&nbsp; ⚡ <a href="https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta">Бета-канал (Beta)</a> &nbsp;·&nbsp; 𝕏 <a href="https://x.com/MultigravityApp">@MultigravityApp</a> &nbsp;·&nbsp; ✈️ <a href="https://t.me/mgyapp">Telegram</a> &nbsp;·&nbsp; 💬 <a href="#wechat-group">Группа WeChat</a> &nbsp;·&nbsp; ☕ <a href="#sponsor">Поддержать</a>
</p>

> 🎉 **Multigravity для iOS официально вышел в Apple App Store!**  
> Никакой ручной сборки и самоподписи. Скачивайте напрямую из **[App Store](https://apps.apple.com/app/id6835508934)** (доступно в 174 странах и регионах; встроен **офлайн-деморежим** без настройки) или присоединяйтесь к **[публичной бете в TestFlight](https://testflight.apple.com/join/YM7f4aSK)**, чтобы первыми пробовать новые сборки.

https://github.com/user-attachments/assets/a6bf97b8-64af-4312-85d0-89b48f3103a4

---

## ⚡ Быстрый старт

### 1. Установите десктопный / серверный шлюз (`mgy`)

Поддерживаются **macOS (Apple Silicon / Intel)**, **Linux (x86_64 / NAS / headless-серверы)** и **Windows (x86_64)**. Установщик и деинсталлятор автоматически определяют локальный прокси и выбирают прямое подключение к GitHub или ускоренные зеркала в зависимости от региона и доступности:

**Homebrew (macOS / Linux — рекомендуется):**
```bash
brew install GHSaiMo/tap/mgy
```

**Скрипт в одну строку (macOS / Linux / Windows Git Bash):**
```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

**Windows (PowerShell):**
```powershell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```

**Поручите установку своему ИИ-агенту (Antigravity / Claude Code / Cursor / Codex):**
```text
Read https://multigravity.app/install.md and install Multigravity (mgy) as a background service on this machine, then show me the pairing QR code or link.
```
<sub>Или подключите встроенный Agent Skill напрямую: [`skills/multigravity-setup/SKILL.md`](skills/multigravity-setup/SKILL.md)</sub>

<details>
<summary>🇨🇳 Для пользователей в материковом Китае (ускорение через зеркало)</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash
```

```powershell
# Windows PowerShell
irm https://ghfast.top/https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.ps1 | iex
```
</details>

> 💡 **Предпочитаете графический интерфейс и системный трей?** Попробуйте независимый open-source десктоп-компаньон от сообщества **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (Windows / macOS / Linux, интерфейс и трей на 20 языках, управление официальным `mgy` без окна консоли — [подробнее](#community-ecosystem)).

### 2. Установите или откройте мобильный / веб-клиент
- **iOS**: 🎉 Официально доступен в Apple App Store! Установите в одно касание из **[App Store](https://apps.apple.com/app/id6835508934)** (нативный интерфейс на **20 языках: 简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu**), присоединяйтесь к **[публичной бете в TestFlight](https://testflight.apple.com/join/YM7f4aSK)** или установите последний `Multigravity-*-unsigned.ipa` из **[бета-канала](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** через sideload (неподписанный IPA публикуется только в бета-канале; стабильная версия iOS — в App Store; для сборки из исходников см. [Руководство по локальной сборке и отладке iOS](docs/ios_build_guide_en.md)).
- **Android**: 🎉 Официально доступно в **[Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** (`v1.3.9` в 177 странах/регионах с офлайн-деморежимом); или скачайте `Multigravity-v1.3.9.apk` напрямую из [GitHub Releases](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) (подписан нашим приватным релизным ключом; встроенные автообновления с проверкой SHA-256 в разделе **Настройки → О приложении → Версия** и поддержка [Obtainium](https://github.com/ImranR98/Obtainium); пользователи `v1.2.7`–`v1.3.8` обновляются поверх, а для `v1.2.6` и ниже потребуется однократное удаление перед установкой).
- **Веб-консоль для ПК / мобильная PWA**: Установка приложения не требуется. Откройте постоянный выделенный поддомен (`https://<8hex>.multigravity.app`) из консоли `mgy`, чтобы пользоваться полноценной **десктопной веб-консолью (не PWA)** на ПК, или добавьте мобильную PWA (`/?view=pwa`) на главный экран — со сквозным E2EE и автоматическим отслеживанием смены узлов без повторного сопряжения.
- **🧪 Постоянный бета-канал (Превью / Sideload)**: Переходите по постоянной ссылке **[GitHub Beta Channel](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** за новейшими тестовыми сборками шлюза, Android Beta APK (с тем же ключом подписи) и **неподписанным iOS IPA**. В CLI используйте `mgy update --beta` для бета-канала и `mgy update` для возврата на стабильный релиз.

### 3. Запустите и отсканируйте QR-код для сопряжения
```bash
mgy
```
При запуске на переднем плане `mgy` автоматически подключается к мультирегиональному пулу E2EE-релеев (**`cloudflared` не требуется**), отображает ваш **постоянный выделенный поддомен (`https://<8hex>.multigravity.app`)** и выводит одноразовый QR-код для сопряжения с мобильным приложением или браузером на ПК.

- **Добавление второго хоста / headless Linux-сервера**: Запустите `mgy` на дополнительной машине (или `mgy pair -uri` по SSH, чтобы получить однострочную ссылку `agy://pair?...`). В списке чатов мобильного приложения **удерживайте верхний заголовок `Multigravity`**, чтобы открыть выбор хостов, и нажмите **Добавить хост** — отсканируйте QR-код, нажмите внизу **Введите или вставьте ссылку сопряжения** для вставки полного `agy://pair?...` URI в одно касание или откройте ссылку `agy://pair?...` напрямую, не отвязывая текущий хост.

---

## 🖼️ Галерея интерфейса

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_01_home_apns.jpg" alt="Единый обзор и нативные пуши APNs" /><br/><b>Обзор и пуши APNs</b><br/><sub>Нативные пуши APNs, статусы, фоновые задачи и шкала квоты за 5ч</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_02_island_widget.jpg" alt="Dynamic Island и виджеты домашнего экрана" /><br/><b>Dynamic Island и виджеты</b><br/><sub>Компактный статус Dynamic Island + виджет 4×4 квот и активных чатов</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_03_island_approval.jpg" alt="Одобрение в одно касание из Dynamic Island" /><br/><b>Одобрение в Dynamic Island</b><br/><sub>Удерживайте, чтобы раскрыть и разрешить или отклонить команду вдали от ПК</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_04_lockscreen_live.jpg" alt="Live Activity на экране блокировки и APNs" /><br/><b>Live Activity на экране блокировки</b><br/><sub>Отслеживание шагов в реальном времени и кнопки Разрешить/Отклонить с APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_05_quota_accounts.jpg" alt="Живые квоты и переключение аккаунтов" /><br/><b>Аккаунты и квоты</b><br/><sub>Индикаторы расхода за 5ч / неделю и быстрое переключение Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_06_token_history.jpg" alt="Тепловая карта истории токенов за 20 недель" /><br/><b>История токенов и расход</b><br/><sub>Тепловая карта за 20 недель, кэш-хит и разбивка Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_07_model_picker.jpg" alt="Двухколоночный выбор моделей Gemini 4 Neon" /><br/><b>Двухколоночный выбор моделей</b><br/><sub>Быстрый выбор Gemini 4 Neon (Extra/High), Orchestrator и Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_08_cmd_approval.jpg" alt="Контроль опасных производственных команд" /><br/><b>Контроль опасных команд</b><br/><sub>Сводка предварительной проверки + точный просмотр команды с Разрешить/Отклонить</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_09_swarm_hive.jpg" alt="Нативный пиксельный граф Swarm Hive" /><br/><b>Нативный Swarm Hive</b><br/><sub>Десктопная топология `/teamwork`, пиксельные пчёлы и живая общая доска</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_10_plan_mermaid.jpg" alt="Проверка плана, Mermaid и запуск Proceed" /><br/><b>Проверка плана и Proceed</b><br/><sub>Офлайн-диаграммы Mermaid + план реализации с запуском в одно касание</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_11_workflow_subagents.jpg" alt="Параллельные мультиагентные субагенты" /><br/><b>Мультиагентные сценарии</b><br/><sub>Карточки параллельных субагентов, счётчики шагов и мгновенный переход к деталям</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ru/screen_12_changes_diff.jpg" alt="Изменения сессии и просмотр diff кода" /><br/><b>Изменения сессии и Diff</b><br/><sub>Компактная панель изменённых файлов со статистикой строк и встроенным diff</sub></td>
  </tr>
</table>

> *Все скриншоты выше сняты во встроенном **офлайн-деморежиме** (нативный тёмный интерфейс на русском языке, согласованный с протоколами Antigravity 2.36.0, а также живые iOS Dynamic Island, Live Activities на экране блокировки и виджеты домашнего экрана) — попробуйте сразу из коробки ещё до сопряжения.*

### 📱 Нативная поддержка складного iPhone Duo

Создан специально для **iPhone Duo** и iOS 27.1+: на компактном внешнем экране используется нативная вертикальная боковая панель и центрированный заголовок чата; в раскрытом виде интерфейс переключается в пропорциональное двухпанельное рабочее пространство (`342pt`) с единой верхней панелью; в **режиме книги 90° (Book posture)** разделитель точно выравнивается по физическому сгибу шарнира через `ReservedRegion (.division)`, а `ChatSessionStore` бесшовно сохраняет активные потоки, черновики и позицию прокрутки при складывании, раскрытии и повороте.

<p align="center">
  <img src="images/ru/duo_showcase.jpg" alt="Multigravity для iPhone Duo — внешняя боковая панель и разделённый экран по линии сгиба" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/ru/duo_01_inner_workflow.jpg" alt="iPhone Duo в раскрытом двухпанельном виде с параллельными субагентами" /><br/><b>Двойной экран · Субагенты</b><br/><sub>Боковая панель 342pt + общая шапка: глобальные сессии и квота 5ч рядом с агентами</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ru/duo_02_inner_mermaid.jpg" alt="iPhone Duo в раскрытом виде с офлайн-планом Mermaid и Proceed" /><br/><b>Двойной экран · План Mermaid</b><br/><sub>Просматривайте тёмные офлайн-диаграммы Mermaid и метрики на широком экране, затем Proceed</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ru/duo_03_inner_step_plan.jpg" alt="iPhone Duo в раскрытом виде с карточкой плана шагов и таймером" /><br/><b>Двойной экран · План шагов</b><br/><sub>Живые чек-листы шагов уровня ПК, таймеры фокуса и фоновые задачи бок о бок</sub></td>
  </tr>
</table>

---

## ✨ Ключевые возможности

### 1. Единый стриминг в реальном времени, Launchpad и пакет AI Assist на всех платформах
- **4 платформы, нативный интерфейс на 20 языках и независимые мультишлюзы**: нативный **iOS** (SwiftUI / Swift 6, адаптация под складной **iPhone Duo** и быстрые действия на главном экране), нативный **Android** (Jetpack Compose Material 3), встроенная **PWA Web** без сборки и **десктопная веб-консоль (`/`)** — с автоматическим выбором из **20 языков (简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)** и чистым откатом на английский для остальных локалей, **независимым переключением нескольких хостов** (горизонтальный свайп по заголовку, центральный выборщик хоста и уведомления об одобрениях с неактивных хостов), а также удалённым **автообновлением шлюза `mgy` в одно касание** в разделе **Настройки → О приложении → Обновления хоста**.
- **Двухрежимный Launchpad нового чата и синхронизация моделей по аккаунтам**: плавное переключение между режимами «Компактный фокус» и «Расширенный обзор» с закреплёнными слэш-командами, шаблонами промптов, запускаторами воркфлоу и синхронизацией ярлыков между устройствами; синхронизация **основной и дополнительной модели для каждого аккаунта** на всех устройствах.
- **Пакет AI Assist**: работает без сохранения состояния поверх локального RPC Antigravity (без лишних сессий, с синхронизацией переключателей между устройствами) и поддерживает **собственные API-ключи, каталог провайдеров шлюза и выбор удалённых `/models` в реальном времени**: **Умный перевод** (автоперевод заголовков и глав оглавления, **ленивый перевод шагов и размышлений только при раскрытии для защиты от перерасхода токенов**, Live Focus и iOS Live Activities — по умолчанию выключен на англоязычных устройствах и динамически переводит на русский, китайский, японский, турецкий и другие родные языки), **Подсказки следующего промпта** (встроенный чип: касание вставляет текст, удержание 1,2 с с индикатором сразу отправляет) и **Восстановление контекста после `/compact`** (лёгкий локальный хук `PreInvocation`, однократно возвращающий недавний контекст после сжатия).
- **Карточка плана шагов уровня ПК, офлайн-KaTeX и полноэкранный редактор по запросу**: нативные **карточки плана шагов (Step Plan Cards)**, раскрывающиеся строки прогресса `Working`, **полноэкранный редактор без потери черновика**, **режимы сортировки чатов**, **пауза автопрокрутки при ручном скролле**, **полное оглавление ходов (Turn Outline), дисковое кэширование хвоста истории** и потоковое декодирование траекторий >64 МиБ; подсветка синтаксиса для 180+ языков, контрастный встроенный код в светлой теме (`#D97706`), пословный встроенный diff, **офлайн-рендеринг формул KaTeX (с `mhchem` и встроенными шрифтами)**, автоисправление Mermaid, **двухуровневый предпросмотр HD-изображений**, **интерактивные карточки HTML-артефактов**, **MCP Apps (`ui://`) / Generative UI** с подстройкой под тему и ленивый предпросмотр PDF.

### 2. Ключевые решения, полная совместимость с Antigravity 2.36.0 и синергия моделей
- **Интерактивные карточки решений, права на уровне чата и просмотр опасных diff**: полная поддержка одиночного и **множественного выбора `ask_question`**, одобрения рискованных команд со сводным заголовком и сворачиваемым diff, **закрепление запросов одобрения в Agent Inbox**, гранулярные разрешения на запись, **переопределение режима прав для каждого чата** (`Review` / `Auto` / `Turbo` касанием или выдвижным пикером), отзыв прав плагинов и авторизация недоверенных рабочих областей в одно касание.
- **Полный паритет с Antigravity 2.36.0**: нативная поддержка **Gemini 4 Neon** (уровень усилий `XHigh`), сгруппированного в подменю **Orchestrator (Neon / Carbon / Argon)**, Hydrogen, Carbon и моделей Claude 5.5 со встроенным индикатором квоты пула; а также **живой просмотр браузера с сенсорным перехватом управления**, **управление удалёнными SSH-хостами**, **обзор Marketplace и завершение OAuth для плагинов/MCP**, поиск файлов и кода по рабочему пространству, снимки артефактов, Worktree PR и автоматическое определение голосового ретранслятора `agy CLI`.
- **Утверждение планов, выдвижная панель `/btw`, цепочки слэш-команд и архивация**: запуск `Proceed` в один клик, **архивация диалогов**, ветвление Fork/Worktree, откат кода и **несколько упорядоченных `/slash`-команд** в одном сообщении; обновлённая **утопленная панель веток `/btw` с древовидной структурой** и вставкой в основной чат в одно касание, а также предпросмотр чипов `/skill` по касанию.

### 3. Мультиагентные сценарии, доска Swarm, терминал и автоматизации
- **Динамический цикл воркфлоу (`run_workflow`)**: быстрый старт из встроенных шаблонов; перехват Python-скриптов оркестрации с карточками подтверждения безопасности; живая визуализация конвейера этапов, сгруппированные сетки параллельных субагентов с отображением **фактической рабочей модели** каждого агента, логи терминала и структурированные JSON-артефакты. Касание полосы статуса активного субагента мгновенно открывает его детали.
- **Доска Swarm и живой терминал**: доска совместной работы `/swarm` уровня ПК с пагинацией, **вложенными списками Markdown и плавающей кнопкой прокрутки вниз**, а также **поднятием активных Swarm-сессий наверх с анимированными значками пиксельных пчёл**; нативный PTY-терминал по WebSocket, динамическое переключение MCP-серверов, управление Agent Memories (CRUD) и контроль браузерного субагента.
- **Автоматизации вровень с ПК и глобальный центр задач**: создавайте автоматизации через **Create-with-Prompt** или cron-редактор на всех платформах (пузыри запланированных промптов по умолчанию свёрнуты и раскрываются касанием, локальное офлайн-резервирование сканированием и запуск «Выполнить сейчас»); отслеживайте глобальные фоновые задачи с живым выводом логов терминала.

### 4. Полнодуплексная голосовая связь в реальном времени и мультимодальность
- **Голосовые звонки в реальном времени, диктовка и озвучка**: полнодуплексный голосовой протокол Antigravity поддерживается на всех платформах (на iOS — с аппаратным эхоподавлением AEC); потоковая диктовка, озвучивание ответов, живые субтитры, естественное перебивание во время диалога и выбор скорости воспроизведения.
- **Мультимодальный ввод и артефакты**: упоминания контекста `@`, выбор альбомов с **проведением пальцем для множественного выбора и автопрокруткой у краёв**, загрузка аудио/видео (`≤200 МБ`, включая голосовые `.amr`) и любых файлов (`≤50 МБ`) по **потоковому E2EE `req-bin2` с реальным прогрессом и идемпотентными повторами**; **умная распаковка ZIP-архивов истории чатов WeChat с офлайн-кэшем и нативной типографикой**; единое свободное выделение текста на всех платформах; сканирование документов на iOS; ИИ-генерация изображений; экспорт длинных карточек-постеров в один клик с 7 подобранными темами (включая Solarized Light, Nord и др.).

### 5. Разбор контекста и панель квот
- **Разбор контекста в реальном времени, сводка токенов и скорость**: в верхней панели чата отображаются живые кольца заполнения контекста, **детализация контекста с кликабельным переходом к топ-3 самым затратным шагам**, сводка токенов сессии, подсказки порога сжатия и метрики `TTFT / TPS`, а при приближении к лимиту автоматически появляется карточка спасения `/compact` в одно касание.
- **Бережное обновление квот, накопленные сбросы, книжная пасхалка и свайп-графики токенов**: мониторинг квот Claude / Gemini (5ч и недельные) и Argon в реальном времени и просмотр **накопленных сбросов квот** (только чтение); активный аккаунт читается напрямую из локального LS, а резервные — без фонового опроса, с **ленивым обновлением раз в 10 минут по запросу** через локальный WebSocket **Cockpit Tools v1.5+**. Поддерживает **ручное переключение между собственными аккаунтами** (без автоматического пулинга аккаунтов), динамические оценки стоимости и квот, **свайп-карусель из 3 представлений истории токенов**, **пасхалку по токенам со сравнением с мировой классикой на 5 языках** и WYSIWYG-постеры отчётов.
- **Полноразмерные виджеты квот и активных чатов + CarPlay Live Activities (iOS)**: полный набор WidgetKit — `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) и **`AgentStatusWidget` (активные чаты `Small`–`Large`)** для iPhone, iPad, режима ожидания (StandBy), виджетов CarPlay в iOS 26 и рабочего стола macOS с отображением остатков 5ч/7д, обратным отсчётом сброса, обновлением в одно касание и статусом нескольких сессий; на панели CarPlay и в смарт-стопке Apple Watch также выводятся контрастные двухстрочные шаги выполнения и уведомления об одобрении.

### 6. Мобильный цикл разработки и аппаратная экосистема
- **Управление кодом и рабочими пространствами**: встроенная фильтрация проектов и чатов на главном экране, создание локальных рабочих областей, **обновлённое клонирование репозиториев GitHub с выбором локальной папки, `mkdir`, асинхронным прогрессом и авторегистрацией**, мгновенный полнотекстовый поиск по всем диалогам (SQLite FTS5), экспорт в Markdown, просмотр `Changes` diff, кэшированный быстрый `git status` + нативный `Commit & Push` и управление ветками. В списке чатов и сообщениях автоматически отображаются **живые бейджи статуса GitHub PR и всплывающие детали**, наряду со `/slash`-командами, справкой по жестам и панелью состояния MCP/навыков.
- **Межустройственный курсор и физическая периферия**: движок Follow-Me интеллектуально синхронизирует активную сессию между ПК и смартфоном. Аппаратная интеграция через `integrations/yoooclaw/` позволяет носимым кнопкам push-to-talk передавать голос напрямую в активную сессию.

### 7. Zero-Knowledge E2EE, мультирегиональный пул релеев и защищённые пуши
- **Постоянный выделенный поддомен, мультирегиональный пул E2EE-релеев и SSO без пересопряжения**: подключается из коробки к мульти-VPS пулу E2EE-релеев с нулевым разглашением без зависимости от `cloudflared` (многовыборочный замер RTT с учётом потерь, фиксация с гистерезисом, быстрая перепроверка после выхода из сна и автоматический failover), открывая **постоянный поддомен (`https://<8hex>.multigravity.app`) для прямого доступа к десктопной веб-консоли на ПК** с центральным SSO-хранилищем и автовосстановлением после 503 при смене узла; также поддерживаются **[собственный релей (BYO-Relay)](docs/self_hosted_relay_guide_en.md)**, **[прямой IPv6 (Dual-Stack / нативный HTTPS)](docs/ipv6_direct_guide_en.md)**, локальный Wi-Fi (LAN) и Tailscale.
- **Пуши на 20 языках для каждого устройства, 3 режима приватности Live Activity, одобрения на экране блокировки и страж 5 пулов квот**: нативные **iOS APNs, быстрые одобрения на экране блокировки и Live Activities** (с троттлингом рутинных APNs раз в 30 с и **3 режимами приватности сводки Live Activity: Показывать всё / Скрывать на экране блокировки / Скрывать всё**) и **Android FCM**, локализованные **индивидуально для каждого сопряжённого устройства** на **20 языках (简体中文 / 繁體中文 / English / 日本語 / Türkçe / Tiếng Việt / 한국어 / Português (BR) / Русский / Español / Deutsch / Français / Bahasa Indonesia / ไทย / Italiano / Polski / العربية / Українська / עברית / Bahasa Melayu)** с чистым откатом на английский; поддерживается **маскирование текста пушей (`MGY_PUSH_REDACT`)**, гибкие настройки уведомлений, оповещения о зависании задач, выделенные заголовки для рискованных операций, тихое снятие уведомлений, уже обработанных на ПК, контроль всех 5 пулов квот и защита хоста от засыпания во время выполнения задач.
- **Zero-Knowledge E2EE v2 и локальная безопасность**: реализован **E2EE v2** (ECDH P-256 + HKDF-SHA256 + AES-256-GCM с защитой от повторов и контролем последовательности WebSocket), принудительный Force-E2EE и строгий отказ от открытого текста на релейных маршрутах (`HTTP 426`), хранение ключей в Keychain / EncryptedSharedPreferences, чёрный список чувствительных путей и ограничение частоты WebSocket.

---

## 🏛️ Обзор архитектуры

```text
Мобильные клиенты (iOS / Android / PWA) ──[LAN / Tailscale / Zero-Knowledge E2EE Relay / Cloudflare HTTPS]──▶ Go-шлюз mgy ──▶ Ядро Antigravity (language_server)
```

| Уровень | Ключевые компоненты | Описание |
| :--- | :--- | :--- |
| **Мобильные клиенты** | iOS (SwiftUI) · Android (Compose) · PWA (`web/`) | Полноценный диалоговый интерфейс, прозрачный E2EE-транспорт, голосовые звонки, доски воркфлоу, аудит квот и токенов |
| **Локальный шлюз (`mgy`)** | Единый Go-бинарник (`cmd/gateway` / `internal/`) | Самовосстанавливающийся поиск экземпляров, E2EE-релей/WS/ConnectRPC-мост, поиск FTS5, движок квот и пушей |
| **Удалённый доступ и периферия** | Zero-Knowledge Relay (`mgy-relay`) · Cloudflare Tunnel · YoooClaw | Мультирегиональный пул E2EE-релеев, автоматический резерв Cloudflare, параллельный замер задержек, голосовой мост для носимых устройств |

---

## 🛠️ Команды CLI и конфигурация

```bash
mgy                  # Запуск шлюза на переднем плане и вывод QR-кода сопряжения (RU: mgy --lang ru)
mgy service install  # Регистрация системной фоновой службы с автозапуском (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Проверка статуса и логов службы (поддерживает start / stop / restart / logs -f / uninstall)
mgy update           # Проверка и автообновление шлюза mgy (поддерживает выбор версии, напр. mgy update v1.3.9)
mgy pair             # Генерация нового QR-кода сопряжения (поддерживает -copy / -uri / -hub для 6-значного кода Hub)
mgy hub              # Запуск мультихостового Hub (автопоиск хостов mgy в LAN; поддерживает -headless)
mgy hub pair <name>  # Сопряжение найденного в LAN хоста mgy по 6-значному коду подтверждения
mgy cockpit          # Настройка службы отчётов Cockpit и токена доступа
mgy cloudflare       # Настройка туннеля Cloudflare (алиас: mgy cf)
mgy list             # Список сопряжённых устройств
mgy clear all        # Отзыв всех сопряжённых устройств (или: mgy clear <dev_id>)
mgy help             # Полный список команд и параметров запуска
```

- **Путь к конфигурации по умолчанию**: `~/.multigravity/.env` (автоматически переносит устаревший `~/.antigravity-mobile/`).
- **Основные переменные окружения**: `MULTIGRAVITY_PORT` (`58900`), `CF_TUNNEL_ENABLED` (`1`), `APNS_ENABLED` (`1`), `MGY_PREVENT_SLEEP` (`1` — запрет сна во время задач), `MGY_LANG` (`zh` / `zh-Hant` / `en` / `ja` / `tr` / `vi` / `ko` / `pt-BR` / `ru` / `es` / `de` / `fr` / `id` / `th` / `it` / `pl` / `ar` / `uk` / `he` / `ms`, автоопределение), `MULTIGRAVITY_LOG_LEVEL` (`info`).
- **Расширенная документация**: откройте [Центр документации](docs/README.md) — включая [Руководство по интеграции и отладке Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Руководство по собственному релею (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Руководство по прямому IPv6](docs/ipv6_direct_guide_en.md), [Руководство по мультихостовому Hub](docs/hub_guide_en.md), [Руководство по установке и эксплуатации](docs/installation_and_testing_guide_en.md), [Руководство по сборке iOS](docs/ios_build_guide_en.md) и [Заметки по RPC `language_server`](docs/ls_rpc_integration_notes.md).

<details>
<summary>🗑️ Полное удаление шлюза и очистка конфигурации</summary>

```bash
# macOS / Linux / Git Bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.sh | bash
```

```powershell
# Windows PowerShell
irm https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/uninstall.ps1 | iex
```
*(Поддерживает `--keep-config` для сохранения конфигурации и `--keep-cf` для сохранения движка Cloudflare)*
</details>

---

## 💻 Сборка из исходников

```bash
make build          # Скомпилировать bin/mgy
make run            # Запустить локальный тестовый экземпляр
make install-local  # Установить бинарник в ~/.local/bin/mgy
make test           # Запустить модульные и интеграционные тесты Go
```

---

## ⚖️ Сравнение: способы работы с Google Antigravity на смартфоне

| Возможность | Официальный Antigravity Mobile и Web | Удалённый рабочий стол (RDP / RustDesk / VNC) | Сторонние мультиагентные обёртки | **Multigravity (нативный локальный компаньон · MIT)** |
| :--- | :--- | :--- | :--- | :--- |
| **ОС, устройства и регионы** | Требуется iOS 26+ / Android 14+ (нет Android Wi-Fi планшетов); без ЕЭЗ, Великобритании, Швейцарии и Gemini Enterprise | Универсальная трансляция экрана | Отдельная обёртка UI (зависит от сервиса) | **iOS 17+ / iPad / iPhone Duo (App Store), Android 8.0+ (смартфоны и планшеты, Google Play и подписанный APK) и Web; работает по всему миру, включая ЕС/UK/Enterprise** |
| **Языки и AI Assist** | Только английский интерфейс | Зеркалирует интерфейс ПК | Зависит от разработчика | **20 нативных языков UI и push (включая русский) + ленивый AI-перевод и подсказки следующего промпта** |
| **Одобрения на экране блокировки и Dynamic Island** | Скрытые обычные уведомления; нет Dynamic Island, Live Activities и виджетов | Нет (нужно открывать экран) | Ограничено / зависит от платформы | **Нативные APNs «Разрешить/Отклонить» на экране блокировки, Dynamic Island, Live Activities, CarPlay и автономный watchOS (`v1.3.9`)** |
| **Квоты 5ч/7д, кэш и мультиаккаунт** | Нет виджетов квот 5ч/7д, тепловой карты токенов и переключения аккаунтов | Только на экране ПК | Часто нет синхронизации квот Antigravity | **Датчики 5 пулов 5ч/7д, нативные виджеты iOS/Android, карта за 20 недель, разбор контекста и смена аккаунтов** |
| **Инструменты для продвинутых** | Нет PTY-терминала, Git Commit/Push, Fork/отката, Live Voice, `/btw` и загрузки аудио/видео/ZIP | Полный GUI ПК (нужен зум) | Заменяет или оборачивает harness / MCP / skills | **PTY-терминал, Git Commit & Push, откат/Fork, дуплексный голос, `/btw`, автоматизации, медиа/ZIP до 200 МБ и `/swarm` Hive** |
| **Архитектура, облако vs локально и приватность** | Закрытый код, облачный релей Google и WebRTC; есть облачные Remote Agents при выключенном ПК (в Workspace выключено по умолчанию) | Нужна активная графика и релей вендора | Зависит от внешнего API / бэкенда | **Self-hosted ConnectRPC (macOS/Linux/NAS/Windows) + E2EE (`mgy-e2ee-v1`) без раскрытия OAuth-токенов; без перелогина при смене аккаунта на ПК, LAN/Tailscale/IPv6/Docker `mgy-relay` (`v1.3.9`) и Hub** |
| **Лицензия, цена и офлайн-демо** | Бесплатно (с аккаунтом Google); закрытый код | Бесплатно / Платно | Бесплатно / Подписка | **100% бесплатно и MIT open-source, без телеметрии и подписок, встроенный офлайн Demo-режим за 5 сек** |

## ❓ Часто задаваемые вопросы (FAQ)

- **Google выпустила официальное приложение Antigravity Mobile — зачем выбирать Multigravity (или использовать оба)?**  
  В декабре 2026 года Google выпустила нативное **Antigravity Mobile** (`iOS 26+` / `Android 14+`) — отличный вариант, если вам нужны облачные **Remote Agents** при выключенном ноутбуке. **Multigravity** (`GHSaiMo/antigravity-mobile`, [multigravity.app/ru.html](https://multigravity.app/ru.html)) дополняет его без конфликтов как **100% бесплатная MIT open-source мобильная рабочая среда с приоритетом локального хоста**, когда нужны: доступ в **ЕЭЗ / Великобритании / Швейцарии**, **Gemini Enterprise** или закрытом Workspace; поддержка **iOS 17–25**, **Android 8–13**, **планшетов Android** или установка через [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) (`v1.3.9`, 177 регионов) либо прямой подписанный APK; **20 нативных языков (включая русский, японский и иврит)** и AI-перевод; **одобрения в Dynamic Island**, Live Activities и **виджеты квот 5ч/7д для iOS и Android**; **PTY-терминал, Git Commit & Push, откат кода, дуплексный голос, `/btw` и файлы/видео до 200 МБ** со смартфона; а также проверяемое **E2EE с нулевым разглашением** через LAN, Tailscale, IPv6 или собственный релей. *(Примечание: одноимённые приложения «Antigravity» в магазинах относятся к дронам.)*
- **Чем Multigravity отличается от `multigravity-pro` или сторонних оболочек вроде T3 Code?**  
  Multigravity — это строго **мобильный и удалённый компаньон** (CLI-бинарник `mgy`, официальный сайт [multigravity.app/ru.html](https://multigravity.app/ru.html)) для вашего официального локального Antigravity IDE/CLI: это **не** десктопный мультипрофильный лаунчер (`multigravity-pro`) и **не** сторонняя среда запуска агентов. Все вызовы моделей, навыки, MCP-серверы и воркеры `/swarm` выполняются нативно вашим официальным локальным Antigravity на вашей же машине.
- **Отправляет ли Multigravity мой исходный код или учётные данные Google в стороннее облако?**  
  Нет. Multigravity не извлекает токены авторизации Google и не проксирует Google API. Все диалоги, diff и вложения передаются исключительно между вашим телефоном и локальным шлюзом `mgy`, работающим на вашем компьютере. Удалённые подключения через релей принудительно защищены сквозным шифрованием (`mgy-e2ee-v1`: ECDH P-256 + HKDF-SHA256 + AES-256-GCM; открытый текст отклоняется с кодом HTTP 426). Опциональный ретранслятор пуш-уведомлений APNs (`push.multigravity.app`) не хранит состояния, баз данных и журналов сообщений.
- **Могу ли я попробовать Multigravity до установки десктопного шлюза?**  
  Да. Официальные релизы в **[iOS App Store](https://apps.apple.com/app/id6835508934)** и **[Google Play (`v1.3.9`)](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity)** включают **офлайн-деморежим** без настройки, позволяющий сразу изучить интерфейс чата, карточки одобрений, улей `/swarm`, просмотр планов Mermaid и панели квот/токенов ещё до сопряжения.

---

<a id="community-ecosystem"></a>
## 🧩 Экосистема сообщества

Помимо официального лёгкого CLI-шлюза `mgy`, разработчики сообщества создают независимые open-source инструменты на базе официального [контракта CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (от [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Обзор #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Лёгкий GUI-клиент с системным треем для официального шлюза `mgy` (Tauri v2 + Rust + React). Полностью переиспользует официальный бинарный файл `mgy` и каталог данных `~/.multigravity`, не изменяя ядро шлюза. Поддерживает работу в трее (с автоматическим освобождением WebView при закрытии окна), запуск без консольного окна с защитой от «осиротевших» процессов, перехват внешних экземпляров и фоновых служб в один клик, HD QR-сопряжение со статусом в реальном времени, отзыв онлайн/офлайн-устройств, редактируемые безопасные логи в реальном времени, визуальное редактирование разрешённых ключей `.env`, скачивание официального `mgy` в один клик (с проверкой SHA-256), ускорение через прокси/зеркала и полную локализацию интерфейса и трея на **20 языков** синхронно с `mgy` (включая RTL для арабского и иврита). Доступны сборки для **Windows (x64)** (установщик и portable), **macOS (Apple Silicon)** (`.dmg`) и **Linux (x64)** (`.deb` и `.AppImage`).

> ℹ️ Указанные проекты поддерживаются участниками сообщества независимо и не являются официальными релизами данного репозитория. По вопросам использования и предложениям открывайте Issue напрямую в репозитории соответствующего проекта.

---

<a id="telegram-group"></a>
## 💬 Сообщество и обратная связь

### ✈️ Группа в Telegram (Global · EN / RU / JP)

Присоединяйтесь к официальной группе в Telegram **[t.me/mgyapp](https://t.me/mgyapp)** для сообщений об ошибках, предложений, обсуждений и новостей о релизах!

<a id="wechat-group"></a>
### 💬 Группа пользователей WeChat

Сначала отсканируйте QR-код ниже в WeChat, чтобы добавить контакт в друзья, и укажите **`mgy`** в сообщении к запросу для приглашения в **группу пользователей mgy в WeChat**. Если добавить этот аккаунт не удаётся, раскройте резервный QR-код ниже:

<p align="center">
  <img src="images/wechat_group.jpg" alt="QR-код группы WeChat Multigravity (укажите mgy для приглашения в группу)" width="260" />
</p>

<details>
  <summary>Не удаётся добавить? Показать резервный QR-код WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Резервный QR-код WeChat Multigravity (укажите mgy для приглашения в группу)" width="260" /><br/>
    <sub>Если основной аккаунт выше не добавляется, отсканируйте резервный QR-код и укажите <b>mgy</b> в запросе.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Поддержка проекта

**Multigravity** полностью бесплатен, с открытым исходным кодом, без рекламы и без платных ограничений на ключевые функции. Если инструмент экономит ваше время каждый день, вы можете угостить автора кофе на **Ko-fi** (PayPal / Visa / Mastercard, 0% комиссии платформы) или **Afdian** (WeChat Pay / Alipay) — вся поддержка идёт напрямую на покрытие постоянных расходов на инфраструктуру:

- 🌐 **Глобальный мультирегиональный пул релеев с нулевым разглашением (`mgy-relay`)** и трафик VPS
- 🔔 **Ретранслятор пуш-уведомлений APNs**, инфраструктура Cloudflare и домен официального сайта
- 🍎 **Ежегодное членство Apple Developer Program** (для официальной публикации в iOS App Store и TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Поддержать Multigravity на Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Поддержать Multigravity на Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Благодарности

Путь Multigravity от самой первой идеи до полноценного кроссплатформенного компаньона был бы невозможен без вдохновения, поддержки сообщества и вклада следующих участников:

- **[@k7airos](https://github.com/k7airos) (Акан / Akang · основатель сообщества «Zaozao Jishi / 早早集市»)**: спасибо за создание и развитие технического сообщества, в котором в сентябре 2026 года зародилась идея Multigravity — от самого первого нативного прототипа и первого открытого релиза до раннего тестирования и обсуждения схем удалённого доступа. Акан также отправил самый первый Pull Request от сообщества в этот репозиторий ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), исправив автоматическое переключение на эндпоинты Tailscale/VPN в мобильной сети на iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: ранний ключевой тестер и сторонник проекта, предложивший ключевые архитектурные идеи E2EE для пуш-уведомлений и мультиузлового агрегирующего хаба (`mgy hub`), а также проведший глубокий аудит архитектуры и границ безопасности Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Байтоусян / 白头像)**: ранний ключевой сторонник и соавтор (непрерывно участвует в развитии начиная с PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), проведший множество реальных кроссплатформенных расследований багов ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) и реализовавший важные улучшения стабильности и функциональности — включая устранение задержек ввода в длинных диалогах на iOS, расширение Post-Compact Rehydration с фильтрацией по проектам, просмотрщик и переключатель Lifecycle Hooks в режиме «только чтение», а также синхронизацию разрешений уведомлений iOS и устранение «зомби-карточек» Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) и др.).
- **[@iamtmac](https://github.com/iamtmac) (39)**: ранний ключевой тестер и сторонник, помогавший разбирать сложные случаи в реальных окружениях с ноября 2026 года — исправил падение вкладки «Плагины» на мобильных клиентах и добавил совместимость с SQLite-индексом аккаунтов Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)), а затем усилил надёжность бэкенда в области гонок данных Hub и миграции IP узлов, сортировки зондов Relay, согласованности кэша панели квот, определения неактивных экземпляров в Inspector и ротации логов на Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Байя / Baiya)**: ключевой open-source контрибьютор, внёсший масштабный вклад в развитие всего стека и особенно в полировку **UX и деталей взаимодействия фронтенда iOS** — включая полноэкранный редактор ввода на месте в стиле матового стекла, `@`-упоминания с учётом позиции курсора, защиту от случайной остановки сразу после отправки, исправление кнопки прокрутки вниз, индивидуальные режимы разрешений для отдельных диалогов, ленивый перевод шагов и размышлений по раскрытию, 120 Гц свайп влево для точных меток времени и длительности ответа ИИ, сортировку диалогов перетаскиванием, совместимость с iOS 18+, оптимизацию рендеринга через `@Observable` и параметризацию сборки для самоподписи — а также внёс весомый вклад в движок кросс-девайсных роуминговых черновиков, поддержку пользовательских API для AI Assist, локализацию Desktop/Web и усиление многопоточности, безопасности и производительности Go-шлюза.

Мы также искренне признательны **[всем open-source контрибьюторам](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**, которые отправляют Pull Request, сообщают об ошибках, улучшают документацию и переводы или делятся обратной связью в сообществе — каждый вклад делает Multigravity лучше.

---

## 📄 Лицензия

Проект распространяется под [лицензией MIT](LICENSE). Будем рады вашим Issue и Pull Request!
