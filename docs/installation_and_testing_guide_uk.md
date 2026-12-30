# Посібник зі встановлення, тестування та експлуатації Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | **Українська** | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Цей посібник охоплює повний життєвий цикл десктопного та серверного шлюзу **Multigravity (`mgy`)** (поточний стабільний реліз: **`v1.4.0`**) на **macOS, Linux і Windows**: встановлення однією командою й самооновлення, структуру конфігурації, сценарії локальної перевірки, фонові служби, повне видалення та усунення несправностей.

---

## Зміст

1. [Встановлення однією командою, самооновлення та принцип роботи](#1-встановлення-однією-командою-самооновлення-та-принцип-роботи)
2. [Структура конфігурації та каталогу даних](#2-структура-конфігурації-та-каталогу-даних)
3. [Сценарії локальної перевірки та тестування](#3-сценарії-локальної-перевірки-та-тестування)
4. [Повне видалення](#4-повне-видалення)
5. [Офіційна матриця файлів релізу](#5-офіційна-матриця-файлів-релізу)
6. [Часті запитання (FAQ) та усунення несправностей](#6-часті-запитання-faq-та-усунення-несправностей)

---

## 1. Встановлення однією командою, самооновлення та принцип роботи

### 1.1 Рекомендовані команди встановлення

Мова інсталятора: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Залиште комп’ютер або сервер у мережі, увійдіть у програму Antigravity на комп’ютері й не закривайте її. На хості без графічної оболонки запустіть сервер CLI. Самого інтерактивного режиму `agy` недостатньо. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Попросити ШІ на ПК встановити (Рекомендовано)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Прочитайте https://multigravity.app/install.md та встановіть Multigravity (mgy) як фонову службу на цьому комп’ютері, а потім покажіть QR-код або посилання для сполучення.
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

#### 📦 Менеджери пакетів (Опціонально)

- Опціонально · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Опціонально · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · На щодень обирайте стабільну версію. Файли тестових збірок дивіться на сторінці Beta. На iOS скористайтеся TestFlight. Доступність залежить від групи.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Самооновлення наявних інсталяцій

Для окремої інсталяції `mgy update` шукає новішу стабільну версію, а `mgy update --beta` — тестову. Новіша Beta не повертається автоматично до старішої версії. Дочекайтеся нового стабільного випуску або зробіть резервну копію та перевірте сумісність перед ручним поверненням. Для Homebrew виконайте `brew upgrade mgy`, для WinGet — `winget upgrade GHSaiMo.Multigravity`.

Перед відкатом зробіть резервну копію конфігурації. Перегляньте цільовий реліз і перевірте сумісність. Підставляйте наявний тег у `mgy update <tag>` лише для окремих інсталяцій. Для Homebrew виконайте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Збирання та встановлення з вихідного коду (потрібен Go 1.26.9)

Використайте сумісну версію Go або автоматичний вибір. `make test` перевіряє cmd та internal, а `go test ./...` також охоплює web. [go.mod](../go.mod)

На чистій робочій копії потрібного тегу отримайте номер версії з Git. Для комітів без тегу використовуйте збірку для розробки. Ці команди створюють локальний виконуваний файл, не замінюючи встановлений шлюз.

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
# Збірка для розробки
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Архітектура інсталятора

```mermaid
flowchart TD
    Start(["Початок встановлення"]) --> CheckOS{"Визначення ОС і архітектури CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Перевірка локального проксі та мережі"]
    DetectProxy --> Download["Завантаження бінарного файлу та перевірка"]
    Download -- Тайм-аут або помилка --> FallbackMirror["Автоперехід на дзеркало / Universal-бінарник"]

    Download & FallbackMirror --> Extract["Встановлення в ~/.local/bin/mgy"]
    Extract --> Security{"Налаштування безпеки платформи"}
    Security -- macOS --> Codesign["Зняття карантину xattr + підпис ad-hoc"]
    Security -- Windows --> WinApps["Додавання до PATH користувача"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Ініціалізація ~/.multigravity/.env"]
    CheckEnv --> Done(["Встановлення завершено"])
```

---

## 2. Структура конфігурації та каталогу даних

Усі конфігурації шлюзу, облікові дані та журнали зберігаються в `~/.multigravity/` (у Windows — `%USERPROFILE%\.multigravity\`; застарілий каталог `~/.antigravity-mobile/` переноситься автоматично):

| Шлях | Призначення | Права доступу |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Єдиний виконуваний файл шлюзу (з вбудованими ресурсами Web/PWA) | `0755` |
| `~/.multigravity/.env` | Глобальна конфігурація змінних середовища | `0600` |
| `~/.multigravity/admin_token` | Секретний токен адміністратора (генерується автоматично під час першого запуску) | `0600` |
| `~/.multigravity/auth_salt` | Сіль хешування для токенів сполучених пристроїв | `0600` |
| `~/.multigravity/auth_store.json` | Реєстр авторизованих пристроїв (назва, ключ E2EE, локаль, активність) | `0600` |
| `~/.multigravity/hub_*.json` | Стан та авторизації мультихостового `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Журнали фонової служби з ротацією (`service.log`) | `0755` |

### Основні змінні середовища (`~/.multigravity/.env`)

| Змінна | Типово | Опис |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Основний порт прослуховування HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Адреса прив’язки (порожньо = усі інтерфейси IPv4; `127.0.0.1` = лише локальна петля) |
| `MGY_LANG` | авто | Мова CLI та журналів (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Увімкнути віддалений публічний ретранслятор (`0` вимикає хмарний ретранслятор для роботи лише в LAN/напряму) |
| `APNS_ENABLED` | `1` | Увімкнути нативні push-сповіщення APNs на iOS і віддалені оновлення Live Activity |
| `MGY_PUSH_REDACT` | `0` | Встановіть `1`, щоб приховувати заголовки, команди та шляхи у вмісті push-сповіщень |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Встановіть `1`, щоб показувати назву чату, підзаголовок із кількістю кроків та очищений фрагмент фінальної відповіді агента в сповіщеннях про завершення завдання (приглушується за активного `MGY_PUSH_REDACT=1`) |
| `MGY_PREVENT_SLEEP` | `1` | Запобігання засинанню хоста під час виконання завдань (дозволяє вимкнення екрана; вимикається через 2 хв простою) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Увімкнути подвійний стек прослуховування IPv4/IPv6 (див. [Посібник із прямого IPv6](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | порожньо / `58943` | Ланцюжок сертифікатів HTTPS шлюзу, приватний ключ та виділений порт TLS |
| `MGY_CUSTOM_RELAY_*` | порожньо | Налаштування власного ретранслятора з нульовим розголошенням (див. [Посібник із BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Деталізація журналювання (`debug` / `info` / `warn` / `error`) |

---

## 3. Сценарії локальної перевірки та тестування

### Сценарій 1: Свіже онлайн-встановлення та перевірка версії

Виконуйте наведені нижче команди окремо за потреби. Зупиніть процес на передньому плані перед встановленням служби. Для тестування чистого встановлення використовуйте тимчасовий обліковий запис або віртуальну машину.

```bash
mgy version
mgy service status
```

[Стабільна версія · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Сценарій 2: Перший запуск із чистого стану

Оберіть один спосіб установлення й залиште `mgy` працювати на передньому плані. Якщо служба вже працює, перейдіть до сполучення. Стандартний ретранслятор не потребує ручного налаштування cloudflared. Інсталятор може завантажити його про запас.

Відскануйте QR-код у застосунку або відкрийте адресу шлюзу в браузері. Під час першого запуску на передньому плані код з’явиться, якщо ще немає сполучених пристроїв. Якщо код прострочений, не з’явився або служба працює, перевірте `mgy service status` і виконайте `mgy pair` на хості.

Відкрийте розмову на потрібному хості. Якщо список порожній, перевірте робочу область, обліковий запис і з’єднання. Типово код одноразовий і діє 5 хвилин. Нікому не передавайте QR-код і посилання.

Для сполучення не потрібен пароль Google на телефоні. Сеанси через ретранслятор захищені наскрізним шифруванням між пристроєм і вашим шлюзом. Сполучіть телефон зі своїм шлюзом. Додаткова функція перемикання облікових записів може читати локальні дані OAuth, оновлювати їх через Google і перезапускати Antigravity. Запити може обробляти обраний постачальник моделі. [Приватність](../PRIVACY.md) · [Безпека](../SECURITY.md)

### Сценарій 3: Перевірка мобільної мережі 5G та десктопного вебпростору на ПК
1. **Тест мобільного зв’язку**: Вимкніть Wi-Fi на телефоні (перейдіть на 5G/4G), відскануйте QR-код у Multigravity та переконайтеся, що індикатор віддаленого ретранслятора E2EE став зеленим у розділі **Налаштування → Мережа**;
2. **Тест у браузері на ПК**: Відкрийте `https://<8hex>.multigravity.app` у будь-якому десктопному браузері та введіть 6-значний код сполучення, щоб відкрити повноцінний E2EE **Desktop Workbench (не PWA)** (додайте `/?view=pwa` для перегляду мобільної версії PWA);
3. **Перевірка захисту від переходу на відкритий текст**: Переконайтеся, що незашифровані запити до кінцевих точок ретранслятора відхиляються (`HTTP 426`).

### Сценарій 4: Основні команди CLI та фонова служба автозапуску

Виконуйте наведені нижче команди окремо за потреби. Зупиніть процес на передньому плані перед встановленням служби. Для тестування чистого встановлення використовуйте тимчасовий обліковий запис або віртуальну машину.

- `mgy pair` · Згенерувати новий 5-хвилинний QR-код і 6-значний код (`-hub` для коду Hub)
- `mgy list` · Показати список сполучених мобільних і вебпристроїв
- `mgy cockpit` · Налаштувати звітування квот Cockpit і політику оновлення з низьким ризиком
- `mgy hub scan` · Знайти хости `mgy` у LAN для мультихостової агрегації Hub
- `mgy service install` · Зареєструвати та запустити фонову службу
- `mgy service status` · Перевірити стан служби та локальну перевірку доступності
- `mgy service logs -f` · Стежити за `~/.multigravity/logs/service.log` наживо
- `mgy service restart` · Перезапустити службу після оновлення або редагування `.env`
- `mgy service uninstall` · Зупинити та видалити фонову службу

---

## 4. Повне видалення

> **Видалення** · Щоб прибрати лише службу автозапуску, виконайте `mgy service uninstall`. Процеси переднього плану зупиніть окремо. Типово скрипти видаляють налаштування й сполучення та можуть зупинити інші тунелі cloudflared. Спершу завантажте й перевірте скрипт. Приклади зберігають і налаштування, і cloudflared. Для Homebrew виконайте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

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

Щоб видалити також налаштування й сполучення, прибирайте обидва прапорці збереження лише після резервного копіювання та перевірки інших тунелів. Збереження самого рушія може не зберегти копію, що лежить у каталозі конфігурації.

Перед відкатом зробіть резервну копію конфігурації. Перегляньте цільовий реліз і перевірте сумісність. Підставляйте наявний тег у `mgy update <tag>` лише для окремих інсталяцій. Для Homebrew виконайте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

### Очищення PATH оболонки (Опціонально)
Відредагуйте `~/.zshrc` або `~/.bashrc` і видаліть рядки `# Multigravity CLI PATH` та `export PATH="$HOME/.local/bin:$PATH"`, якщо жодні інші утиліти не використовують `~/.local/bin`.

---

## 5. Офіційна матриця файлів релізу

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Самостійний підпис можливий, лише якщо в розділі Assets сторінки Beta є `*-unsigned.ipa`. Такі збірки не отримують офіційних сповіщень APNs і віддалених оновлень Live Activities. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Версія Google Play оновлюється через магазин, використовує системний вибір фото й стандартні сповіщення FCM. Direct має вбудовані оновлення, вибір фото та службу переднього плану dataSync. Beta APK належить до Direct. Пакети окремі. Для оновлення потрібні однаковий канал, сумісний підпис і допустимий код версії. У Direct v1.2.6 та старіших версіях інший підпис. Зробіть резервну копію, потім один раз видаліть і встановіть застосунок знову.

| Файл | Цільова платформа | Примітки |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Direct-реліз APK, підписаний нашим приватним ключем релізу (підтримується вбудоване оновлення з SHA-256 та Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Виконуваний файл для однієї архітектури |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Виконуваний файл для однієї архітектури |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Універсальний об’єднаний файл arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Підтримка десктопів, NAS і серверів без GUI |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Містить `mgy.exe` (нетестовану збірку Windows ARM64 навмисно виключено) |

---

## 6. Часті запитання (FAQ) та усунення несправностей

Беріть скрипти з репозиторію проєкту. Якщо GitHub недоступний, завантажте архів релізу через надійне з’єднання та звірте його SHA-256 з офіційними контрольними сумами. Контрольна сума бінарного файлу не підтверджує справжність скрипту, отриманого зі стороннього дзеркала. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### П1: Помилка `mgy: command not found` одразу після встановлення?
Відкрийте нову вкладку термінала або перезавантажте профіль оболонки (`source ~/.zshrc` чи `source ~/.bashrc`).

### П2: Помилка `bind: address already in use` на порту `58900`?
Інший екземпляр `mgy` (часто `mgy service`) уже запущено. Перевірте командою `mgy service status` або `lsof -i :58900` і перед запуском на передньому плані виконайте `mgy service stop`.

### П3: Попередження macOS Gatekeeper або відмова в доступі на Linux після ручного копіювання?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### П4: Сполучення за QR-кодом завершується тайм-аутом або немає з’єднання через мобільну мережу 5G?
1. **В одній мережі Wi-Fi**: Переконайтеся, що ізоляцію клієнтів AP на маршрутизаторі вимкнено, а в macOS надано дозвіл «Локальна мережа»;
2. **Мобільна мережа 5G**: Перевірте, що `mgy` запущений і показує ваш постійний піддомен (`https://<8hex>.multigravity.app`) без параметра `CF_TUNNEL_ENABLED=0`;
3. **Власні віддалені маршрути**: Див. [Посібник із власного релею (BYO-Relay)](self_hosted_relay_guide_en.md) або [Посібник із прямого IPv6](ipv6_direct_guide_en.md).
