# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <b>Русский</b> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Продолжайте работу с Antigravity вдали от компьютера.**

Multigravity — независимое приложение для Google Antigravity с открытым кодом под лицензией MIT. Проверяйте изменения с телефона, подтверждайте команды на экране блокировки или Apple Watch и следите за пятичасовой и недельной квотами в виджете.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Стабильная версия v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/ru.html) · [Медиа-кит](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Нет подключённого компьютера? Откройте автономный деморежим в приложении.

<p align="center">
  <img src="images/ru/hero.jpg" alt="Multigravity — нативный мобильный компаньон для Google Antigravity" width="760" />
</p>

## ⚡ Быстрый старт

**1.** Оставьте компьютер или сервер в сети. Войдите в настольное приложение Antigravity и не закрывайте его. На машине без графической оболочки запустите сервер CLI. Одного интерактивного режима `agy` недостаточно. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Выберите один способ установки и оставьте `mgy` работать на переднем плане. Если служба уже запущена, переходите к сопряжению.

- **Попросить ИИ на ПК установить (Рекомендуем)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Прочитай https://multigravity.app/install.md и установи Multigravity (mgy) как фоновую службу на этом компьютере, затем покажи QR-код или ссылку для сопряжения с телефоном.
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

- Опционально · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Опционально · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Отсканируйте QR-код в приложении или откройте в браузере адрес, который показывает шлюз. При первом запуске на переднем плане код появится, если нет привязанных устройств. Если код истёк, не виден или шлюз работает как служба, выполните на хосте `mgy service status` и затем `mgy pair`.

Откройте беседу на нужной машине. Если список пуст, проверьте рабочую область, аккаунт и подключение. По умолчанию код одноразовый и действует 5 минут. Никому не передавайте QR-код и ссылку.

> При сопряжении вводить пароль Google на телефоне не требуется. Сеансы через ретранслятор защищены сквозным шифрованием между устройством и вашим шлюзом. [Безопасность](SECURITY.md) · [Конфиденциальность](PRIVACY.md)

## ✨ Ключевые возможности

Multigravity подключается к вашей рабочей области через LAN, Tailscale, IPv6 или собственный ретранслятор. Доступны терминал PTY, Git Commit / Push, полнодуплексная голосовая связь и Dynamic Island. Интерфейс и уведомления поддерживают 20 языков.

https://github.com/user-attachments/assets/24dbf8dd-7a2f-48d6-9d6f-27ec19b69ada

<details>
<summary>Снимки экрана</summary>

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

> Снимки экрана · Demo Mode · Antigravity 2.36.0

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

</details>

<details>
<summary>Другие возможности</summary>

- **Двухрежимный Launchpad нового чата и синхронизация моделей по аккаунтам**: плавное переключение между режимами «Компактный фокус» и «Расширенный обзор» с закреплёнными слэш-командами, шаблонами промптов, запускаторами воркфлоу и синхронизацией ярлыков между устройствами; синхронизация **основной и дополнительной модели для каждого аккаунта** на всех устройствах.
- **Карточка плана шагов уровня ПК, офлайн-KaTeX и полноэкранный редактор по запросу**: нативные **карточки плана шагов (Step Plan Cards)**, раскрывающиеся строки прогресса `Working`, **полноэкранный редактор без потери черновика**, **режимы сортировки чатов**, **пауза автопрокрутки при ручном скролле**, **полное оглавление ходов (Turn Outline), дисковое кэширование хвоста истории** и потоковое декодирование траекторий >64 МиБ; подсветка синтаксиса для 180+ языков, контрастный встроенный код в светлой теме (`#D97706`), пословный встроенный diff, **офлайн-рендеринг формул KaTeX (с `mhchem` и встроенными шрифтами)**, автоисправление Mermaid, **двухуровневый предпросмотр HD-изображений**, **интерактивные карточки HTML-артефактов**, **MCP Apps (`ui://`) / Generative UI** с подстройкой под тему и ленивый предпросмотр PDF.
- **Интерактивные карточки решений, права на уровне чата и просмотр опасных diff**: полная поддержка одиночного и **множественного выбора `ask_question`**, одобрения рискованных команд со сводным заголовком и сворачиваемым diff, **закрепление запросов одобрения в Agent Inbox**, гранулярные разрешения на запись, **переопределение режима прав для каждого чата** (`Review` / `Auto` / `Turbo` касанием или выдвижным пикером), отзыв прав плагинов и авторизация недоверенных рабочих областей в одно касание.
- **Утверждение планов, выдвижная панель `/btw`, цепочки слэш-команд и архивация**: запуск `Proceed` в один клик, **архивация диалогов**, ветвление Fork/Worktree, откат кода и **несколько упорядоченных `/slash`-команд** в одном сообщении; обновлённая **утопленная панель веток `/btw` с древовидной структурой** и вставкой в основной чат в одно касание, а также предпросмотр чипов `/skill` по касанию.
- **Динамический цикл воркфлоу (`run_workflow`)**: быстрый старт из встроенных шаблонов; перехват Python-скриптов оркестрации с карточками подтверждения безопасности; живая визуализация конвейера этапов, сгруппированные сетки параллельных субагентов с отображением **фактической рабочей модели** каждого агента, логи терминала и структурированные JSON-артефакты. Касание полосы статуса активного субагента мгновенно открывает его детали.
- **Доска Swarm и живой терминал**: доска совместной работы `/swarm` уровня ПК с пагинацией, **вложенными списками Markdown и плавающей кнопкой прокрутки вниз**, а также **поднятием активных Swarm-сессий наверх с анимированными значками пиксельных пчёл**; нативный PTY-терминал по WebSocket, динамическое переключение MCP-серверов, управление Agent Memories (CRUD) и контроль браузерного субагента.
- **Автоматизации вровень с ПК и глобальный центр задач**: создавайте автоматизации через **Create-with-Prompt** или cron-редактор на всех платформах (пузыри запланированных промптов по умолчанию свёрнуты и раскрываются касанием, локальное офлайн-резервирование сканированием и запуск «Выполнить сейчас»); отслеживайте глобальные фоновые задачи с живым выводом логов терминала.
- **Голосовые звонки в реальном времени, диктовка и озвучка**: полнодуплексный голосовой протокол Antigravity поддерживается на всех платформах (на iOS — с аппаратным эхоподавлением AEC); потоковая диктовка, озвучивание ответов, живые субтитры, естественное перебивание во время диалога и выбор скорости воспроизведения.
- **Разбор контекста в реальном времени, сводка токенов и скорость**: в верхней панели чата отображаются живые кольца заполнения контекста, **детализация контекста с кликабельным переходом к топ-3 самым затратным шагам**, сводка токенов сессии, подсказки порога сжатия и метрики `TTFT / TPS`, а при приближении к лимиту автоматически появляется карточка спасения `/compact` в одно касание.
- **Полноразмерные виджеты квот и активных чатов + CarPlay Live Activities (iOS)**: полный набор WidgetKit — `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) и **`AgentStatusWidget` (активные чаты `Small`–`Large`)** для iPhone, iPad, режима ожидания (StandBy), виджетов CarPlay в iOS 26 и рабочего стола macOS с отображением остатков 5ч/7д, обратным отсчётом сброса, обновлением в одно касание и статусом нескольких сессий; на панели CarPlay и в смарт-стопке Apple Watch также выводятся контрастные двухстрочные шаги выполнения и уведомления об одобрении.
- **Управление кодом и рабочими пространствами**: встроенная фильтрация проектов и чатов на главном экране, создание локальных рабочих областей, **обновлённое клонирование репозиториев GitHub с выбором локальной папки, `mkdir`, асинхронным прогрессом и авторегистрацией**, мгновенный полнотекстовый поиск по всем диалогам (SQLite FTS5), экспорт в Markdown, просмотр `Changes` diff, кэшированный быстрый `git status` + нативный `Commit & Push` и управление ветками. В списке чатов и сообщениях автоматически отображаются **живые бейджи статуса GitHub PR и всплывающие детали**, наряду со `/slash`-командами, справкой по жестам и панелью состояния MCP/навыков.
- **Межустройственный курсор и физическая периферия**: движок Follow-Me интеллектуально синхронизирует активную сессию между ПК и смартфоном. Аппаратная интеграция через `integrations/yoooclaw/` позволяет носимым кнопкам push-to-talk передавать голос напрямую в активную сессию.

</details>

## 📊 Multigravity: виджеты квот Google Antigravity для iOS и Android (5 часов и неделя)

Multigravity включает нативные **виджеты главного экрана и экрана блокировки** для **iOS** (`WidgetKit`: экран блокировки, StandBy, iPad, CarPlay и циферблаты Apple Watch) и **Android**:

- **Контроль 5-часового и недельного лимитов:** Отслеживайте остаток квот Gemini и Claude, обратный отсчёт до сброса и индикатор темпа расхода без открытия приложения.
- **Умные уведомления:** Получайте push-предупреждения о низком остатке (`≤20%` / `≤5%`) и раннем сбросе квот на русском языке.
- **Локальная архитектура:** В стандартном режиме шлюз `mgy` напрямую подключается к запущенному Antigravity на вашем компьютере через LAN, Tailscale, IPv6 или ретранслятор со сквозным шифрованием (`mgy-e2ee-v1`) — вход в Google на телефоне не требуется. [Гид по виджетам квот](https://multigravity.app/ru-quota-widget.html) · [Безопасность и E2EE](https://multigravity.app/ru-security.html)

## 🔔 Multigravity: подтверждение команд с экрана блокировки и Dynamic Island + Google Antigravity `/swarm`

Контролируйте многоагентные задачи `/swarm` в Google Antigravity и подтверждайте терминальные команды с **iPhone, iPad, Apple Watch и Android** без удалённого рабочего стола (VNC/RDP) или SSH/tmux:

- **Подтверждение в одно касание на экране блокировки, Dynamic Island и Apple Watch:** Push-уведомления APNs/FCM приходят даже в фоне, позволяя посмотреть команду и diff и нажать «Разрешить» или «Отклонить» без разрыва сессии.
- **Нативная карта `/swarm` (двухпанельный режим на iPad):** Отображает координатор, статусы всех параллельных воркеров и реальные модели (Gemini 4 Neon, Hydrogen, Carbon, Claude) с быстрым переходом в любой поток.
- **Непрерывная удалённая работа:** Host Sleep Guard удерживает компьютер от сна во время выполнения задач, а `mgy-e2ee-v1` обеспечивает устойчивое соединение при смене Wi-Fi и мобильной сети. [Гид по `/swarm` и подтверждениям](https://multigravity.app/ru-swarm-mobile.html) · [Официальное приложение vs Multigravity](https://multigravity.app/ru-mobile-guide.html)

## ❓ Часто задаваемые вопросы (FAQ)

**Можно ли выключить компьютер?**

Для локальной работы хост должен быть в сети. Google Remote Agents могут продолжать работу в облаке при выключенном компьютере. Google Remote Control подключается к работающему хосту по зашифрованному WebRTC напрямую или через ретранслятор. [Remote Control](https://antigravity.google/docs/remote-control/)

**Нужно ли входить в Google с телефона?**

Выполните сопряжение со своим шлюзом. При переключении аккаунтов приложение может читать локальные данные OAuth, обновлять их через Google и перезапускать Antigravity. Запросы может обрабатывать выбранный поставщик модели.

При включённых уведомлениях сервис пересылки кратковременно обрабатывает содержимое перед доставкой через Apple или Google. Строгое скрытие данных по умолчанию выключено. Задайте `MGY_PUSH_REDACT=1` или отключите уведомления. Внешние ИИ-сервисы и вебхуки получают данные согласно настройкам. [Безопасность](SECURITY.md) · [Конфиденциальность](PRIVACY.md)

**Почему вне дома не отправляется файл на 100 MiB?**

При прямом подключении по умолчанию разрешено 200 MiB на файл, лимит настраивается. Через ретранслятор действует меньшее из двух значений — 64 MiB или заданный лимит. Возможны дополнительные ограничения клиента, типа файла и внешнего сервиса.

**Какую версию выбрать?**

Для повседневной работы выбирайте стабильную версию. Состав тестовых сборок смотрите на странице Beta. На iOS используйте TestFlight. Доступность зависит от группы. [Стабильная версия](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Самостоятельная подпись возможна, только если в разделе Assets на странице Beta есть `*-unsigned.ipa`. Такие сборки не получают официальные уведомления APNs и удалённые обновления Live Activities.
- **Android** · Версия Google Play обновляется через магазин, использует системный выбор фото и стандартные уведомления FCM. В Direct есть встроенные обновления, выбор фото и служба переднего плана dataSync. Beta APK относится к Direct. Пакеты разные. Обновление поверх возможно в одном канале при совместимых подписи и коде версии. У Direct v1.2.6 и более ранних версий другая подпись. Сначала сделайте резервную копию, затем один раз удалите и переустановите приложение.
- **Beta** · Прогрев пятичасового окна по умолчанию выключен. При включении отправляется запрос, который может расходовать квоту.

## Официальный Google Antigravity Mobile и Remote Control vs Multigravity

Сравниваются мобильные приложения. Доступ также зависит от сети, региона магазина и правил организации. · 2026-12-26

| Параметр | Google Antigravity Mobile (Официальный) | Multigravity (Бесплатно · MIT Нативный) |
| :--- | :--- | :--- |
| **Платформы и ОС** | iOS / iPadOS 26+ · Android 14+ (телефоны, складные устройства, планшеты; язык устройства) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 языков) |
| **Удалённое управление и подтверждения** | Подтверждения, ответы из уведомлений Android, diff, предпросмотр localhost, диктовка и Swarm; облачные Remote Agents при выключенном ПК | Подтверждения с экрана блокировки и Dynamic Island (APNs / FCM), Apple Watch, diff, localhost и `/swarm` Hive |
| **Квоты и локальные инструменты** | [Обзор Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Виджеты квот 5ч/неделя (активная квота локально, резервные по запросу, автопереключение выключено по умолчанию), отложенная отправка, PTY, Git Commit / Push и Live Voice |
| **Подключение и регионы** | Google Cloud / шифрованный WebRTC; ограничения в ЕЭЗ, Великобритании и Швейцарии; без Gemini Enterprise | Локальный шлюз `mgy` по LAN, Tailscale, IPv6 или релею `mgy-e2ee-v1` / собственному релею; работает в ЕЭЗ, Великобритании, Швейцарии и Enterprise ([Полное сравнение](https://multigravity.app/ru-mobile-guide.html)) |

В ЕЭЗ, Великобритании и Швейцарии для мобильных приложений Google действуют ограничения. Gemini Enterprise не поддерживается. Для подходящих аккаунтов Gemini Team и Workspace с оплатой по факту может потребоваться разрешение администратора. У веб-версии свои условия. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Команды CLI и конфигурация

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Стабильная версия · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Установка и диагностика](docs/installation_and_testing_guide_ru.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Для отдельной установки `mgy update` ищет более новую стабильную версию, а `mgy update --beta` — тестовую. Автоматического отката с более новой Beta нет. Дождитесь следующей стабильной версии или перед ручным откатом сделайте резервную копию и проверьте совместимость. Для Homebrew используйте `brew upgrade mgy`, для WinGet — `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Обзор архитектуры</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Для стандартного ретранслятора не нужно вручную настраивать cloudflared. Установщик может загрузить его как запасной вариант.

```bash
mgy service install  # Регистрация системной фоновой службы с автозапуском (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Проверка статуса и логов службы (поддерживает start / stop / restart / logs -f / uninstall)
mgy pair             # Генерация нового QR-кода сопряжения (поддерживает -copy / -uri / -hub для 6-значного кода Hub)
mgy hub              # Запуск мультихостового Hub (автопоиск хостов mgy в LAN; поддерживает -headless)
mgy hub pair <name>  # Сопряжение найденного в LAN хоста mgy по 6-значному коду подтверждения
mgy cockpit          # Настройка службы отчётов Cockpit и токена доступа
mgy cloudflare       # Настройка туннеля Cloudflare (алиас: mgy cf)
mgy list             # Список сопряжённых устройств
mgy help             # Полный список команд и параметров запуска
```

- **Путь к конфигурации по умолчанию**: `~/.multigravity/.env` (автоматически переносит устаревший `~/.antigravity-mobile/`).
- **Расширенная документация**: откройте [Центр документации](docs/README.md) — включая [Руководство по интеграции и отладке Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Руководство по собственному релею (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Руководство по прямому IPv6](docs/ipv6_direct_guide_en.md), [Руководство по мультихостовому Hub](docs/hub_guide_en.md), [Руководство по установке и эксплуатации](docs/installation_and_testing_guide_ru.md), [Руководство по сборке iOS](docs/ios_build_guide_en.md) и [Заметки по RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Удаление</summary>

> **Удаление** · Чтобы убрать только службу автозапуска, выполните `mgy service uninstall`. Процессы переднего плана остановите отдельно. По умолчанию скрипты удаляют настройки и сопряжения и могут остановить другие туннели cloudflared. Сначала скачайте и прочтите скрипт. В примерах сохраняются и настройки, и cloudflared. Для Homebrew используйте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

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

## Сборка и участие в проекте

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Безопасность](SECURITY.md) · [Конфиденциальность](PRIVACY.md)

Используйте подходящую версию Go или включите автоматический выбор. `make test` проверяет cmd и internal, а `go test ./...` также охватывает web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Медиа-кит](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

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

### ✈️ Группа в Telegram (Global)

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
