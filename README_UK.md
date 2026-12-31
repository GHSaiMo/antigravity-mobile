# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <b>Українська</b> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**Продовжуйте працювати з Antigravity, навіть коли ви далеко від комп’ютера.**

Multigravity — незалежний застосунок для Google Antigravity з відкритим кодом за ліцензією MIT. Переглядайте зміни на телефоні, схвалюйте команди з екрана блокування чи Apple Watch і стежте за п’ятигодинною та тижневою квотами у віджеті.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / Стабільна версія v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/uk.html) · [Медіа-кіт](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> Ще немає хоста? Спробуйте автономний деморежим у застосунку.

<p align="center">
  <img src="images/uk/hero.jpg" alt="Multigravity — нативний мобільний супутник для Google Antigravity" width="760" />
</p>

## ⚡ Швидкий старт

**1.** Залиште комп’ютер або сервер у мережі, увійдіть у програму Antigravity на комп’ютері й не закривайте її. На хості без графічної оболонки запустіть сервер CLI. Самого інтерактивного режиму `agy` недостатньо. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** Оберіть один спосіб установлення й залиште `mgy` працювати на передньому плані. Якщо служба вже працює, перейдіть до сполучення.

- **Попросити ШІ на ПК встановити (Рекомендовано)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
Прочитайте https://multigravity.app/install.md та встановіть Multigravity (mgy) як фонову службу на цьому комп’ютері, а потім покажіть QR-код або посилання для сполучення.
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

- Опціонально · macOS / Linux (Homebrew)　`brew install GHSaiMo/tap/mgy`
- Опціонально · Windows x64 (WinGet)　`winget install GHSaiMo.Multigravity`

**3.** Відскануйте QR-код у застосунку або відкрийте адресу шлюзу в браузері. Під час першого запуску на передньому плані код з’явиться, якщо ще немає сполучених пристроїв. Якщо код прострочений, не з’явився або служба працює, перевірте `mgy service status` і виконайте `mgy pair` на хості.

Відкрийте розмову на потрібному хості. Якщо список порожній, перевірте робочу область, обліковий запис і з’єднання. Типово код одноразовий і діє 5 хвилин. Нікому не передавайте QR-код і посилання.

> Для сполучення не потрібен пароль Google на телефоні. Сеанси через ретранслятор захищені наскрізним шифруванням між пристроєм і вашим шлюзом. [Безпека](SECURITY.md) · [Приватність](PRIVACY.md)

## ✨ Основні можливості

Multigravity підключається до вашої робочої області через LAN, Tailscale, IPv6 або власний ретранслятор. Доступні термінал PTY, Git Commit / Push, повнодуплексний голосовий зв’язок і Dynamic Island. Інтерфейс та сповіщення підтримують 20 мов.

https://github.com/user-attachments/assets/16c49e3d-85ee-4ddd-8992-860f56218ddb

<details>
<summary>Знімки екрана</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_01_home_apns.jpg" alt="Єдиний огляд і нативні сповіщення APNs" /><br/><b>Огляд і сповіщення APNs</b><br/><sub>Нативні запити схвалення APNs, індикатори стану, фонові завдання та шкала 5h-квоти</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_02_island_widget.jpg" alt="Dynamic Island і віджети початкового екрана" /><br/><b>Dynamic Island і віджети</b><br/><sub>Компактний стан у Dynamic Island та віджет 4×4 для квот і активних чатів</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_03_island_approval.jpg" alt="Швидке схвалення з Dynamic Island" /><br/><b>Схвалення в Dynamic Island</b><br/><sub>Натисніть і утримуйте, щоб розгорнути й Дозволити або Відхилити ризиковану команду</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_04_lockscreen_live.jpg" alt="Live Activity на екрані блокування та APNs" /><br/><b>Live Activity на екрані блокування</b><br/><sub>Відстеження кроків наживо й інтерактивні кнопки Дозволити/Відхилити з APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_05_quota_accounts.jpg" alt="Квоти наживо та перемикач облікових записів" /><br/><b>Облікові записи та квоти</b><br/><sub>Шкали 5h / тижневого витрачання та миттєве перемикання між Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_06_token_history.jpg" alt="Історія токенів і теплокарта за 20 тижнів" /><br/><b>Історія токенів і витрати</b><br/><sub>Теплокарта за 20 тижнів, рівень влучань кешу та розбивка Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_07_model_picker.jpg" alt="Двоколонковий вибір моделей Gemini 4 Neon" /><br/><b>Двоколонковий вибір моделей</b><br/><sub>Швидкий вибір Gemini 4 Neon (Extra/High), Orchestrator та Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_08_cmd_approval.jpg" alt="Шлюз схвалення високоризикових продакшн-команд" /><br/><b>Шлюз схвалення безпеки</b><br/><sub>Попереднє зведення лише для читання й точний перегляд команди з Дозволити/Відхилити</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_09_swarm_hive.jpg" alt="Нативний піксельний граф вулика Swarm" /><br/><b>Нативний вулик Swarm</b><br/><sub>Топологія <code>/teamwork</code> рівня десктопу, піксельні бджоли та спільна дошка наживо</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_10_plan_mermaid.jpg" alt="Перегляд плану, діаграми Mermaid і Продовжити" /><br/><b>Перегляд плану та Продовжити</b><br/><sub>Офлайн-блок-схеми Mermaid і план реалізації з запуском Продовжити в один дотик</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_11_workflow_subagents.jpg" alt="Паралельні субагенти в робочих процесах" /><br/><b>Багатоагентні робочі процеси</b><br/><sub>Картки стану паралельних субагентів, лічильники кроків наживо та швидкий перехід</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/uk/screen_12_changes_diff.jpg" alt="Зміни сеансу та перегляд Code Diff" /><br/><b>Зміни сеансу та Diff</b><br/><sub>Компактна шухляда змінених файлів зі статистикою рядків і вбудованим code diff</sub></td>
  </tr>
</table>

> Знімки екрана · Demo Mode · Antigravity 2.39.0

### 📱 Нативна підтримка складаного iPhone Duo

Створено спеціально для **iPhone Duo** та iOS 27.1+: компактний зовнішній екран використовує нативну бокову вертикальну панель і центрований заголовок чату; у розкладеному вигляді інтерфейс переходить у пропорційний двопанельний робочий простір із бічною панеллю 342pt та єдиною горизонтальною верхньою панеллю; у **книжковому положенні 90° (Book)** розділювач точно прив'язується до фізичної лінії згину шарніра через `ReservedRegion (.division)`, а `ChatSessionStore` безперервно зберігає активний потік, чернетки й позицію прокручування під час складання, розкладання та повороту.

<p align="center">
  <img src="images/uk/duo_showcase.jpg" alt="Multigravity для iPhone Duo — вертикальна панель зовнішнього екрана та двопанельний простір із прив'язкою до згину в режимі Book" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/uk/duo_01_inner_workflow.jpg" alt="iPhone Duo розкладений: двопанельний робочий процес із паралельними субагентами" /><br/><b>Розкладений екран · Субагенти</b><br/><sub>Бічна панель 342pt і спільна верхня панель: стежте за чатами й 5h-квотою поруч із агентами</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/uk/duo_02_inner_mermaid.jpg" alt="iPhone Duo розкладений: офлайн-діаграма Mermaid і кнопка Продовжити" /><br/><b>Розкладений екран · План Mermaid</b><br/><sub>Переглядайте темні офлайн-схеми архітектури Mermaid та метрики на широкому полотні</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/uk/duo_03_inner_step_plan.jpg" alt="iPhone Duo розкладений: картка плану кроків і таймер фокусу наживо" /><br/><b>Розкладений екран · План кроків</b><br/><sub>Списки кроків рівня десктопу, таймер фокусу та фонові завдання пліч-о-пліч</sub></td>
  </tr>
</table>

</details>

<details>
<summary>Інші можливості</summary>

- **Двостанова панель нового чату та синхронізація моделей для кожного облікового запису**: плавно перемикайтеся між компактним режимом фокусу й розгорнутим режимом огляду із закріпленими slash-командами, шаблонами підказок, запускачами робочих процесів і синхронізованими між пристроями ярликами; синхронізує **основну й додаткову моделі для кожного облікового запису** між усіма пристроями.
- **Картка плану кроків рівня десктопу, офлайн-KaTeX і повноекранний редактор за запитом**: нативні **картки плану кроків**, розгортувані рядки прогресу `Working`, **недеструктивний повноекранний редактор за запитом**, **режими сортування чатів**, **пауза автопрокручування під час ручного прокручування**, **повний контур раундів сеансу, дискове кешування хвостового вікна** та потокове декодування траєкторій обсягом понад 64 MiB; підсвічування синтаксису для 180+ мов, висококонтрастний вбудований код у світлій темі (`#D97706`), пословний вбудований diff коду, **офлайн-рендеринг формул KaTeX (із `mhchem` та вбудованими шрифтами)**, автовідновлення Mermaid, **дворівневий HD-перегляд зображень**, **інтерактивні картки попереднього перегляду HTML-артефактів**, **MCP Apps (`ui://`) / Generative UI** з ін'єкцією теми та лінивий попередній перегляд PDF.
- **Інтерактивні картки рішень, дозволи для кожного чату та попередній перегляд високоризикових Diff**: повна підтримка одиночного й **множинного вибору `ask_question`**, схвалення високоризикових команд зі зведеним заголовком і згортуваним переглядом Diff, **закріплення запитів схвалення в Agent Inbox**, точкові дозволи на запис, **перевизначення режиму дозволів для кожного чату** (`Review` / `Auto` / `Turbo` циклічним дотиком або висувним вибірником), відкликання дозволів плагінів та авторизація недовірених робочих просторів в один дотик.
- **Схвалення планів, заглиблена шухляда `/btw`, кілька slash-команд та архівування**: запуск плану в один дотик кнопкою **Продовжити** (`Proceed`), **архівування чатів**, розгалуження через Fork/Worktree, відкат змін коду та **кілька впорядкованих `/slash`-команд** в одному повідомленні; оновлена **заглиблена шухляда гілок `/btw` із деревоподібною структурою** та миттєвим перенесенням у головний чат, а також пілюлі `/skill` із переглядом по дотику.
- **Динамічний життєвий цикл робочих процесів (`run_workflow`)**: швидкий запуск із вбудованих шаблонів; перехоплення Python-скриптів оркестрації картками схвалення безпеки; візуалізація конвеєрів етапів наживо, згруповані сітки паралельних субагентів із відображенням **фактичної активної моделі** кожного агента, логи термінала та структуровані JSON-артефакти. Торкніться смуги стану активного субагента, щоб миттєво перейти до його деталей.
- **Дошка Swarm і живий термінал**: дошка спільної роботи Swarm (`/swarm`) рівня десктопу з пагінацією, **повними вкладеними списками Markdown і плаваючою кнопкою прокручування донизу**, а також **підняттям активних сеансів Swarm догори з анімованими піксельними бджолами**; нативний WebSocket-потік PTY-термінала, динамічне перемикання серверів MCP, повне керування пам'яттю агента (Agent Memories CRUD) та керування браузерним субагентом.
- **Узгоджені з десктопом автоматизації та глобальний центр завдань**: створюйте автоматизації через **Створення за підказкою** або cron-редактор на всіх платформах (із типово згорнутими бульбашками підказок запланованих завдань, розгортанням по дотику, локальним офлайн-резервним скануванням та кнопкою **Запустити зараз**); стежте за глобальними фоновими завданнями з живим переглядом логів термінала.
- **Голосові дзвінки наживо, диктування й озвучування**: підтримка повнодуплексного голосового протоколу Antigravity на всіх платформах (на iOS — апаратне приглушення луни AEC); потокове голосове диктування, озвучування відповідей, живі субтитри, природне перебивання під час розмови та регулювання швидкості відтворення.
- **Розбір контексту наживо, підсумок токенів і пропускна здатність**: верхня панель чату показує кільця заповнення контексту наживо, **деталізацію контексту (Context Breakdown) із клікабельними переходами до 3 найбільш витратних кроків**, підсумок токенів сеансу, підказки порогу стиснення та показники `TTFT / TPS`, а також автоматичні рятівні картки `/compact` в один дотик при наближенні до ліміту.
- **Повнорозмірні віджети квот і активних чатів + CarPlay Live Activities (iOS)**: повний набір WidgetKit — `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) та **`AgentStatusWidget` (Активні чати `Small`–`Large`)** на iPhone, iPad, у режимі StandBy, віджетах iOS 26 CarPlay та на робочому столі macOS — із живими залишками 5h/7d, зворотним відліком до скидання, оновленням в один дотик і станом кількох сеансів; панель CarPlay і Smart Stack на Apple Watch також показують висококонтрастні дворядкові кроки виконання наживо та запити на схвалення.
- **Керування кодом і робочими просторами**: вбудована фільтрація проєктів і чатів на головному екрані, створення локальних робочих просторів, **оновлене клонування репозиторіїв GitHub із вибором локального каталогу, `mkdir`, асинхронним прогресом і автореєстрацією**, миттєвий повнотекстовий пошук по всіх чатах (SQLite FTS5), експорт у Markdown, перегляд diff у **Зміни** (`Changes`), кешований швидкий `git status` + нативний `Commit & Push` і керування гілками **Git**. Список чатів і бульбашки повідомлень автоматично показують **живі бейджі статусу GitHub PR та спливні картки деталей**, поруч із `/slash`-командами, Посібником порад і жестів та панелями стану MCP/навичок.
- **Міжпристрійний курсор і фізична периферія**: рушій Follow-Me розумно узгоджує активні сеанси між комп'ютером і смартфоном. Апаратна інтеграція через `integrations/yoooclaw/` дозволяє носимим кнопкам Push-to-Talk передавати голос безпосередньо в активний сеанс.

</details>

## 📊 Multigravity: віджети квот Google Antigravity для iOS та Android (5 год і тиждень)

Multigravity надає нативні **віджети головного екрана та екрана блокування** для **iOS** (`WidgetKit`: екран блокування, StandBy, iPad, CarPlay та ускладнення Apple Watch) і **Android**:

- **Контроль 5-годинного й тижневого лімітів наживо:** Відстежуйте залишок квот Gemini та Claude, зворотний відлік до скидання й індикатор темпу витрат без відкриття застосунку.
- **Проактивні сповіщення:** Отримуйте push-попередження про низький залишок (`≤20%` / `≤5%`) та ранні скидання українською мовою.
- **Локальна архітектура:** За замовчуванням шлюз `mgy` підключається напряму до Antigravity на вашому комп’ютері через LAN, Tailscale, IPv6 або ретранслятор із наскрізним шифруванням (`mgy-e2ee-v1`) — без входу в Google на телефоні. [Посібник із віджетів квот](https://multigravity.app/uk-quota-widget.html) · [Безпека та E2EE](https://multigravity.app/uk-security.html)

## 🔔 Multigravity: підтвердження команд з екрана блокування та Dynamic Island + Google Antigravity `/swarm`

Контролюйте мультиагентні завдання `/swarm` у Google Antigravity та підтверджуйте команди термінала з **iPhone, iPad, Apple Watch і Android** без віддаленого робочого столу (VNC/RDP) або мобільного SSH/tmux:

- **Підтвердження в один дотик на екрані блокування, Dynamic Island і Apple Watch:** Сповіщення APNs/FCM надходять навіть у фоні — переглядайте команду й diff та підтверджуйте або відхиляйте без розриву сесії.
- **Нативна карта `/swarm` (двопанельний режим на iPad):** Відображає координатора, статуси паралельних воркерів і реальні моделі з миттєвим переходом до будь-якого потоку.
- **Безперервна віддалена робота:** Host Sleep Guard запобігає засинанню комп’ютера під час активних завдань, а шифрований ретранслятор `mgy-e2ee-v1` зберігає з’єднання між Wi-Fi та мобільною мережею. [Посібник із `/swarm` і підтверджень](https://multigravity.app/uk-swarm-mobile.html) · [Офіційний застосунок vs Multigravity](https://multigravity.app/uk-mobile-guide.html)

## ❓ Часті запитання (FAQ)

**Чи можна вимкнути комп’ютер?**

Для локальної роботи хост має бути в мережі. Google Remote Agents можуть працювати в хмарі після вимкнення комп’ютера. Google Remote Control підключається до доступного хоста через зашифрований WebRTC напряму або через ретранслятор. [Remote Control](https://antigravity.google/docs/remote-control/)

**Чи треба входити в Google на телефоні?**

Сполучіть телефон зі своїм шлюзом. Додаткова функція перемикання облікових записів може читати локальні дані OAuth, оновлювати їх через Google і перезапускати Antigravity. Запити може обробляти обраний постачальник моделі.

Якщо сповіщення ввімкнено, ретранслятор короткочасно обробляє вміст перед доставкою через Apple або Google. Суворе приховування типово вимкнене. Задайте `MGY_PUSH_REDACT=1` або вимкніть сповіщення. Зовнішні сервіси ШІ та вебхуки отримують дані відповідно до налаштувань. [Безпека](SECURITY.md) · [Приватність](PRIVACY.md)

**Чому в дорозі не вдається надіслати файл на 100 MiB?**

Для прямого з’єднання типовий ліміт становить 200 MiB на файл, його можна змінити. Через ретранслятор діє менше значення з 64 MiB і заданого ліміту. Застосунок, тип файлу й зовнішній сервіс можуть мати додаткові обмеження.

**Яку версію обрати?**

На щодень обирайте стабільну версію. Файли тестових збірок дивіться на сторінці Beta. На iOS скористайтеся TestFlight. Доступність залежить від групи. [Стабільна версія](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · Самостійний підпис можливий, лише якщо в розділі Assets сторінки Beta є `*-unsigned.ipa`. Такі збірки не отримують офіційних сповіщень APNs і віддалених оновлень Live Activities.
- **Android** · Версія Google Play оновлюється через магазин, використовує системний вибір фото й стандартні сповіщення FCM. Direct має вбудовані оновлення, вибір фото та службу переднього плану dataSync. Beta APK належить до Direct. Пакети окремі. Для оновлення потрібні однаковий канал, сумісний підпис і допустимий код версії. У Direct v1.2.6 та старіших версіях інший підпис. Зробіть резервну копію, потім один раз видаліть і встановіть застосунок знову.
- **Beta** · Попередній запит для п’ятигодинного вікна типово вимкнено. Він може витрачати квоту.

## Офіційний Google Antigravity Mobile і Remote Control vs Multigravity

Порівняння нативних застосунків. Доступ також залежить від мережі, регіону магазину та правил організації. · 2026-12-26

| Критерій | Google Antigravity Mobile (Офіційний) | Multigravity (Безкоштовно · MIT Нативний) |
| :--- | :--- | :--- |
| **Платформи та ОС** | iOS / iPadOS 26+ · Android 14+ (телефони, складані, планшети; мова пристрою) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 мов) |
| **Віддалене керування та схвалення** | Схвалення, відповіді зі сповіщень Android, diff, перегляд localhost, диктування й Swarm; хмарні Remote Agents із вимкненим ПК | Схвалення з екрана блокування та Dynamic Island (APNs / FCM), Apple Watch, diff, localhost і `/swarm` Hive |
| **Квоти й локальні інструменти** | [Огляд Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | Віджети квот 5год/тиждень (активний локально, резервні за запитом, автоперемикання типово вимкнене), відкладене надсилання, PTY, Git Commit / Push і Live Voice |
| **Підключення та регіони** | Google Cloud / шифрований WebRTC; обмеження в ЄЕЗ, Великій Британії та Швейцарії; без Gemini Enterprise | Локальний шлюз `mgy` через LAN, Tailscale, IPv6 або ретранслятор `mgy-e2ee-v1` / власний; працює в ЄЕЗ, Великій Британії, Швейцарії та Enterprise ([Повне порівняння](https://multigravity.app/uk-mobile-guide.html)) |

Google обмежує нативні застосунки в ЄЕЗ, Великій Британії та Швейцарії. Gemini Enterprise на мобільних пристроях не підтримується. Для відповідних облікових записів Gemini Team і Workspace з оплатою за використання може знадобитися дозвіл адміністратора. Для вебверсії діють окремі умови. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ Команди CLI та налаштування

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[Стабільна версія · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Встановлення й діагностика](docs/installation_and_testing_guide_uk.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

Для окремої інсталяції `mgy update` шукає новішу стабільну версію, а `mgy update --beta` — тестову. Новіша Beta не повертається автоматично до старішої версії. Дочекайтеся нового стабільного випуску або зробіть резервну копію та перевірте сумісність перед ручним поверненням. Для Homebrew виконайте `brew upgrade mgy`, для WinGet — `winget upgrade GHSaiMo.Multigravity`.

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
<summary>🏛️ Огляд архітектури</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

Стандартний ретранслятор не потребує ручного налаштування cloudflared. Інсталятор може завантажити його про запас.

```bash
mgy service install  # Зареєструвати нативну фонову службу автозапуску (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # Перевірити стан служби та логи (підтримує start / stop / restart / logs -f / uninstall)
mgy pair             # Згенерувати новий QR-код сполучення (підтримує -copy / -uri / -hub для 6-значного коду Hub)
mgy hub              # Запустити мультихостовий Hub (автоматично сканує хости mgy у LAN; підтримує -headless)
mgy hub pair <name>  # Сполучити знайдений у LAN хост mgy за 6-значним кодом підтвердження
mgy cockpit          # Налаштувати сервіс звітів Cockpit і токен доступу
mgy cloudflare       # Налаштувати тунель Cloudflare (псевдонім: mgy cf)
mgy list             # Показати список сполучених пристроїв
mgy help             # Показати повний перелік команд і параметрів запуску
```

- **Типовий шлях конфігурації**: `~/.multigravity/.env` (автоматично переносить старий каталог `~/.antigravity-mobile/`).
- **Розширена документація**: Відкрийте [Центр документації](docs/README.md) — зокрема [Посібник з інтеграції та діагностики Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [Посібник із власного релею (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [Посібник із прямого IPv6](docs/ipv6_direct_guide_en.md), [Посібник із мультихостового Hub](docs/hub_guide_en.md), [Посібник зі встановлення та експлуатації](docs/installation_and_testing_guide_uk.md), [Посібник зі збирання iOS](docs/ios_build_guide_en.md) та [Нотатки щодо RPC `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>Видалення</summary>

> **Видалення** · Щоб прибрати лише службу автозапуску, виконайте `mgy service uninstall`. Процеси переднього плану зупиніть окремо. Типово скрипти видаляють налаштування й сполучення та можуть зупинити інші тунелі cloudflared. Спершу завантажте й перевірте скрипт. Приклади зберігають і налаштування, і cloudflared. Для Homebrew виконайте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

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

## Збирання та участь у проєкті

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [Безпека](SECURITY.md) · [Приватність](PRIVACY.md)

Використайте сумісну версію Go або автоматичний вибір. `make test` перевіряє cmd та internal, а `go test ./...` також охоплює web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [Медіа-кіт](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 Екосистема спільноти

Окрім офіційного легкого CLI-шлюзу `mgy`, розробники спільноти створюють незалежні open-source інструменти на основі офіційного [контракту CLI v1 `--json`](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (від [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [Огляд #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  Легкий GUI-клієнт із системним треєм для офіційного шлюзу `mgy` (Tauri v2 + Rust + React). Повністю повторно використовує офіційний виконуваний файл `mgy` і каталог даних `~/.multigravity`, не змінюючи ядро шлюзу. Підтримує роботу в треї (з автоматичним вивільненням WebView після закриття вікна), запуск без вікна консолі із захистом від «осиротілих» процесів, перехоплення зовнішніх екземплярів і фонових служб в один клік, HD QR-підключення зі статусом наживо, відкликання онлайн/офлайн-пристроїв, живі логи з маскуванням чутливих даних, візуальне редагування дозволених ключів `.env`, завантаження офіційного `mgy` в один клік (із перевіркою SHA-256), прискорення через проксі/дзеркала та повну локалізацію інтерфейсу й трею **20 мовами** синхронно з `mgy` (включно з RTL для арабської та івриту). Доступні збірки для **Windows (x64)** (інсталятор і portable), **macOS (Apple Silicon)** (`.dmg`) та **Linux (x64)** (`.deb` і `.AppImage`).

> ℹ️ Зазначені проєкти підтримуються учасниками спільноти незалежно та не є офіційними релізами цього репозиторію. З питаннями чи пропозиціями відкривайте Issue безпосередньо в репозиторії відповідного проєкту.

---

<a id="telegram-group"></a>
## 💬 Спільнота та зворотний зв'язок

### ✈️ Група Telegram (глобальна)

Приєднуйтеся до нашої офіційної групи Telegram **[t.me/mgyapp](https://t.me/mgyapp)** для повідомлень про помилки, пропозицій нових функцій, обговорень та новин про релізи!

<a id="wechat-group"></a>
### 💬 Група користувачів WeChat

Спочатку відскануйте QR-код нижче у WeChat, щоб додати контакт у друзі, і вкажіть **`mgy`** у примітці до запиту для запрошення до **групи користувачів WeChat для mgy**. Якщо цей акаунт не вдається додати, розгорніть резервний QR-код нижче:

<p align="center">
  <img src="images/wechat_group.jpg" alt="QR-код групи WeChat Multigravity (вкажіть mgy для запрошення в групу)" width="260" />
</p>

<details>
  <summary>Не вдається додати? Показати резервний QR-код WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="Резервний QR-код WeChat Multigravity (вкажіть mgy для запрошення в групу)" width="260" /><br/>
    <sub>Якщо основний акаунт вище не додається, відскануйте резервний QR-код і вкажіть <b>mgy</b> у запиті.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ Підтримка та спонсорство

**Multigravity** повністю безоплатний, із відкритим кодом, без реклами та без платних бар'єрів на базові можливості. Якщо застосунок заощаджує вам час у щоденній роботі, ви можете пригостити автора кавою на **Ko-fi** (PayPal / Visa / Mastercard, 0% комісії платформи) або **Afdian** (WeChat Pay / Alipay) — усі внески спрямовуються безпосередньо на покриття витрат на інфраструктуру:

- 🌐 **Глобальний мультирегіональний пул релеїв із нульовим розголошенням (`mgy-relay`)** та трафік VPS
- 🔔 **Релей push-сповіщень APNs**, інфраструктура Cloudflare і хостинг домену сайту
- 🍎 **Щорічна участь у програмі Apple Developer Program** (для офіційного розповсюдження через App Store і TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="Підтримати Multigravity на Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="Підтримати Multigravity на Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 Подяки

Шлях Multigravity від першої ідеї до повноцінного кросплатформного супутника став можливим завдяки натхненню, підтримці спільноти та внеску таких партнерів:

- **[@k7airos](https://github.com/k7airos) (Akang · засновник спільноти Zaozao Jishi / 早早集市)**: Дякуємо за створення й розвиток спільноти, у якій у вересні 2026 року народилася ідея Multigravity — від першого прототипу й стартового відкритого релізу до ранніх польових тестів та обговорень мережевої архітектури. Akang також зробив найперший community pull request у цьому репозиторії ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), виправивши перемикання між стільниковою мережею та Tailscale/VPN на iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: Ранній ключовий прихильник і тестувальник, який запропонував ключові ідеї проєктування E2EE для push-сповіщень і багатохостового центру агрегації (`mgy hub`), а також провів глибокий аудит архітектури та меж безпеки Hub ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: Ранній ключовий прихильник і співтворець (бере постійну участь починаючи з PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), який підготував низку ґрунтовних кросплатформних розслідувань реальних помилок ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) та реалізував важливі покращення стабільності й функціональності — зокрема усунення затримок введення у довгих чатах iOS, розширення Post-Compact Rehydration із фільтрацією за проєктами, переглядач і перемикач Lifecycle Hooks у режимі лише читання, а також синхронізацію дозволів сповіщень iOS та усунення «зомбі-карток» Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) тощо).
- **[@iamtmac](https://github.com/iamtmac) (39)**: Ранній ключовий прихильник і тестувальник, який допомагав розв'язувати реальні граничні випадки з листопада 2026 року — виправив збій вкладки «Плагіни» на мобільних пристроях і додав підтримку SQLite-індексу акаунтів Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — а згодом посилив надійність бекенду щодо гонок даних Hub і міграції IP вузлів, сортування зондів Relay, узгодженості кешу панелі квот, виявлення неактивних екземплярів в Inspector та ротації журналів у Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: Ключовий учасник open-source, який зробив масштабний внесок у весь стек і особливо відшліфував **UX і деталі взаємодії iOS-інтерфейсу** — зокрема повноекранний редактор на місці з ефектом матового скла, `@`-згадки з урахуванням курсора, захист від випадкової зупинки після надсилання, виправлення прокручування донизу, перевизначення дозволів для кожного чату, лінивий переклад кроків і міркувань при розгортанні, жест гортання 120Hz для перегляду часових міток і тривалості відповіді ШІ, сортування чатів перетягуванням, сумісність із iOS 18+, оптимізації рендерингу `@Observable` і параметризацію самопідписаного збирання — а також суттєво доклався до рушія синхронізованих чернеток Roaming Drafts, підтримки власного API для AI Assist, локалізації Desktop/Web та зміцнення паралелізму, безпеки й продуктивності Go-шлюзу.

Ми також щиро вдячні **[усім учасникам open-source спільноти](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)**, які надсилають Pull Request, повідомляють про помилки, покращують документацію та переклади або діляться відгуками — кожен внесок допомагає Multigravity ставати кращим.

---

## 📄 Ліцензія

Цей проєкт поширюється на умовах [ліцензії MIT](LICENSE). Будемо раді вашим Issue та Pull Request!
