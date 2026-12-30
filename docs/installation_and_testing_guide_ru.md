# Руководство по установке, тестированию и эксплуатации Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | **Русский** | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

Это руководство охватывает полный жизненный цикл настольного и серверного шлюза **Multigravity (`mgy`)** (текущая стабильная версия: **`v1.4.0`**) на **macOS, Linux и Windows**: установку одной командой и самообновление, структуру каталогов и конфигурации, сценарии локальной проверки, фоновые службы, полное удаление и устранение неполадок.

---

## Содержание

1. [Установка одной командой, самообновление и принцип работы](#1-установка-одной-командой-самообновление-и-принцип-работы)
2. [Структура конфигурации и каталога данных](#2-структура-конфигурации-и-каталога-данных)
3. [Сценарии локальной проверки и тестирования](#3-сценарии-локальной-проверки-и-тестирования)
4. [Полное удаление](#4-полное-удаление)
5. [Таблица официальных артефактов релиза](#5-таблица-официальных-артефактов-релиза)
6. [Частые вопросы и устранение неполадок](#6-частые-вопросы-и-устранение-неполадок)

---

## 1. Установка одной командой, самообновление и принцип работы

### 1.1 Рекомендуемые команды установки

Языки установщика: English / 简体中文 / 日本語 · Bash `--lang en` · PowerShell `-Lang en` · `MGY_LANG`

Оставьте компьютер или сервер в сети. Войдите в настольное приложение Antigravity и не закрывайте его. На машине без графической оболочки запустите сервер CLI. Одного интерактивного режима `agy` недостаточно. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 Попросить ИИ на ПК установить (Рекомендуем)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
Прочитай https://multigravity.app/install.md и установи Multigravity (mgy) как фоновую службу на этом компьютере, затем покажи QR-код или ссылку для сопряжения с телефоном.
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

#### 📦 Пакетные менеджеры (Опционально)

- Опционально · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　`brew install GHSaiMo/tap/mgy`
- Опционально · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　`winget install GHSaiMo.Multigravity`

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · Для повседневной работы выбирайте стабильную версию. Состав тестовых сборок смотрите на странице Beta. На iOS используйте TestFlight. Доступность зависит от группы.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 Самообновление существующей установки

Для отдельной установки `mgy update` ищет более новую стабильную версию, а `mgy update --beta` — тестовую. Автоматического отката с более новой Beta нет. Дождитесь следующей стабильной версии или перед ручным откатом сделайте резервную копию и проверьте совместимость. Для Homebrew используйте `brew upgrade mgy`, для WinGet — `winget upgrade GHSaiMo.Multigravity`.

Перед откатом сделайте резервную копию конфигурации, изучите целевой релиз и проверьте совместимость. Подставлять существующий тег в `mgy update <tag>` следует только при отдельной установке. Для установок через Homebrew используйте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

#### 💻 Сборка и установка из исходного кода (требуется Go 1.26.9)

Используйте подходящую версию Go или включите автоматический выбор. `make test` проверяет cmd и internal, а `go test ./...` также охватывает web. [go.mod](../go.mod)

На чистом дереве нужного тега извлеките версию из Git. Для коммитов без тега используйте отладочную сборку. Эти команды собирают локальный бинарный файл и не заменяют установленный шлюз.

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
# Сборка для разработки
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 Архитектура установщика

```mermaid
flowchart TD
    Start([Начало установки]) --> CheckOS{"Определение ОС и архитектуры CPU"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["Проверка локального прокси и сети"]
    DetectProxy --> Download["Загрузка бинарного файла под архитектуру и проверка"]
    Download -- Таймаут / Ошибка --> FallbackMirror["Автопереход на зеркало / универсальную сборку"]

    Download & FallbackMirror --> Extract["Установка в ~/.local/bin/mgy"]
    Extract --> Security{"Настройка безопасности ОС"}
    Security -- macOS --> Codesign["Снятие карантина xattr + Ad-hoc подпись"]
    Security -- Windows --> WinApps["Добавление в пользовательский PATH"]
    Security -- Linux --> Chmod["Права на выполнение chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["Инициализация ~/.multigravity/.env"]
    CheckEnv --> Done([Установка завершена])
```

---

## 2. Структура конфигурации и каталога данных

Все настройки, учётные данные и журналы шлюза хранятся в `~/.multigravity/` (`%USERPROFILE%\.multigravity\` на Windows; устаревший каталог `~/.antigravity-mobile/` переносится автоматически):

| Путь | Назначение | Права |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | Единый бинарный файл шлюза (со встроенными ресурсами Web/PWA) | `0755` |
| `~/.multigravity/.env` | Глобальная конфигурация переменных окружения | `0600` |
| `~/.multigravity/admin_token` | Секретный токен администратора (создаётся при первом запуске) | `0600` |
| `~/.multigravity/auth_salt` | Секретная соль хеширования для токенов привязанных устройств | `0600` |
| `~/.multigravity/auth_store.json` | Реестр авторизованных устройств (имя, ключ E2EE, язык, активность) | `0600` |
| `~/.multigravity/hub_*.json` | Состояние и авторизации мультихостового `mgy hub` / `mgy node` | `0600` |
| `~/.multigravity/logs/` | Ротируемые журналы фоновой службы (`service.log`) | `0755` |

### Основные переменные окружения (`~/.multigravity/.env`)

| Переменная | По умолчанию | Описание |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | Основной порт прослушивания HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | Адрес привязки (пусто = все интерфейсы IPv4; `127.0.0.1` = только локальный loopback) |
| `MGY_LANG` | авто | Язык CLI и журналов (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | Включить удалённый публичный ретранслятор (`0` отключает облачный ретранслятор для работы только по LAN/напрямую) |
| `APNS_ENABLED` | `1` | Включить нативные push-уведомления APNs на iOS и удалённые обновления Live Activities |
| `MGY_PUSH_REDACT` | `0` | Установите `1`, чтобы скрывать заголовки, команды и пути в push-уведомлениях |
| `MGY_PUSH_RICH_COMPLETION` | `0` | Установите `1`, чтобы показывать в уведомлении о завершении задачи название беседы, число шагов и очищенный предпросмотр итогового ответа (отключается при `MGY_PUSH_REDACT=1`) |
| `MGY_PREVENT_SLEEP` | `1` | Предотвращение перехода в сон при выполнении задач (гашение экрана разрешено; снимается через 2 мин простоя) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | Включить прослушивание в режиме dual-stack IPv4/IPv6 (см. [Руководство по прямому IPv6](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | пусто / `58943` | Нативная цепочка HTTPS-сертификатов шлюза, приватный ключ и выделенный TLS-порт |
| `MGY_CUSTOM_RELAY_*` | пусто | Настройки собственного ретранслятора с нулевым разглашением (см. [Руководство по BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | Уровень детализации логов (`debug` / `info` / `warn` / `error`) |

---

## 3. Сценарии локальной проверки и тестирования

### Сценарий 1: Чистая онлайн-установка и проверка версии

Выполняйте следующие команды по отдельности по мере необходимости. Перед установкой службы остановите экземпляр, запущенный на переднем плане. Для проверки чистой установки используйте временную учётную запись или виртуальную машину.

```bash
mgy version
mgy service status
```

[Стабильная версия · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### Сценарий 2: Первый запуск с чистого листа

Выберите один способ установки и оставьте `mgy` работать на переднем плане. Если служба уже запущена, переходите к сопряжению. Для стандартного ретранслятора не нужно вручную настраивать cloudflared. Установщик может загрузить его как запасной вариант.

Отсканируйте QR-код в приложении или откройте в браузере адрес, который показывает шлюз. При первом запуске на переднем плане код появится, если нет привязанных устройств. Если код истёк, не виден или шлюз работает как служба, выполните на хосте `mgy service status` и затем `mgy pair`.

Откройте беседу на нужной машине. Если список пуст, проверьте рабочую область, аккаунт и подключение. По умолчанию код одноразовый и действует 5 минут. Никому не передавайте QR-код и ссылку.

При сопряжении вводить пароль Google на телефоне не требуется. Сеансы через ретранслятор защищены сквозным шифрованием между устройством и вашим шлюзом. Выполните сопряжение со своим шлюзом. При переключении аккаунтов приложение может читать локальные данные OAuth, обновлять их через Google и перезапускать Antigravity. Запросы может обрабатывать выбранный поставщик модели. [Конфиденциальность](../PRIVACY.md) · [Безопасность](../SECURITY.md)

### Сценарий 3: Проверка мобильной сети 5G и веб-интерфейса для ПК
1. **Проверка по мобильной сети**: Отключите Wi-Fi на телефоне (оставьте 5G/4G), отсканируйте QR-код в Multigravity и убедитесь, что индикатор удалённого ретранслятора E2EE горит зелёным в разделе **Настройки → Сеть**;
2. **Проверка в браузере на ПК**: Откройте `https://<8hex>.multigravity.app` в любом настольном браузере и введите 6-значный код сопряжения, чтобы открыть полнофункциональный **Desktop Workbench с E2EE (не PWA)** (добавьте `/?view=pwa` для предпросмотра мобильного PWA);
3. **Проверка запрета незашифрованных запросов**: Убедитесь, что незашифрованные обращения к эндпоинтам ретранслятора отклоняются с кодом `HTTP 426`.

### Сценарий 4: Основные команды CLI и фоновая служба автозапуска

Выполняйте следующие команды по отдельности по мере необходимости. Перед установкой службы остановите экземпляр, запущенный на переднем плане. Для проверки чистой установки используйте временную учётную запись или виртуальную машину.

- `mgy pair` · Создать новый QR-код и 6-значный код на 5 минут (`-hub` для кода Hub)
- `mgy list` · Показать список сопряжённых мобильных и веб-устройств
- `mgy cockpit` · Настроить отчёты квот Cockpit и щадящую политику обновления
- `mgy hub scan` · Найти хосты mgy в локальной сети для объединения в мультихостовый Hub
- `mgy service install` · Зарегистрировать и запустить фоновую службу
- `mgy service status` · Проверить состояние службы и локальную проверку доступности
- `mgy service logs -f` · Следить за журналом `~/.multigravity/logs/service.log` в реальном времени
- `mgy service restart` · Перезапустить службу после обновления или редактирования `.env`
- `mgy service uninstall` · Остановить и удалить фоновую службу

---

## 4. Полное удаление

> **Удаление** · Чтобы убрать только службу автозапуска, выполните `mgy service uninstall`. Процессы переднего плана остановите отдельно. По умолчанию скрипты удаляют настройки и сопряжения и могут остановить другие туннели cloudflared. Сначала скачайте и прочтите скрипт. В примерах сохраняются и настройки, и cloudflared. Для Homebrew используйте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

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

Чтобы удалить также настройки и сопряжения, убирайте оба флага сохранения только после резервного копирования и проверки других туннелей. Сохранение только движка может не сохранить копию внутри каталога конфигурации.

Перед откатом сделайте резервную копию конфигурации, изучите целевой релиз и проверьте совместимость. Подставлять существующий тег в `mgy update <tag>` следует только при отдельной установке. Для установок через Homebrew используйте `brew uninstall mgy`, для WinGet — `winget uninstall GHSaiMo.Multigravity`.

### Очистка PATH в оболочке (Опционально)
Отредактируйте `~/.zshrc` или `~/.bashrc` и удалите строки `# Multigravity CLI PATH` и `export PATH="$HOME/.local/bin:$PATH"`, если другие инструменты не используют `~/.local/bin`.

---

## 5. Таблица официальных артефактов релиза

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

Самостоятельная подпись возможна, только если в разделе Assets на странице Beta есть `*-unsigned.ipa`. Такие сборки не получают официальные уведомления APNs и удалённые обновления Live Activities. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

Версия Google Play обновляется через магазин, использует системный выбор фото и стандартные уведомления FCM. В Direct есть встроенные обновления, выбор фото и служба переднего плана dataSync. Beta APK относится к Direct. Пакеты разные. Обновление поверх возможно в одном канале при совместимых подписи и коде версии. У Direct v1.2.6 и более ранних версий другая подпись. Сначала сделайте резервную копию, затем один раз удалите и переустановите приложение.

| Файл | Целевая платформа | Примечания |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | Прямой релизный APK, подписанный нашим приватным ключом релиза (поддержка встроенного обновления с проверкой SHA-256 и Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | Бинарный файл для одной архитектуры |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | Бинарный файл для одной архитектуры |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | Объединённый универсальный бинарный файл arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | Поддержка ПК, NAS и серверов без графической оболочки |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | Содержит `mgy.exe` (непротестированная сборка Windows ARM64 намеренно исключена) |

---

## 6. Частые вопросы и устранение неполадок

Скачивайте скрипты из репозитория проекта. Если GitHub недоступен, загрузите архив релиза по доверенному соединению и сверьте его SHA-256 с официальными контрольными суммами. Контрольная сумма бинарного файла не подтверждает подлинность скрипта, полученного со стороннего зеркала. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### Q1: Ошибка `mgy: command not found` сразу после установки?
Откройте новую вкладку терминала или перезагрузите профиль оболочки (`source ~/.zshrc` или `source ~/.bashrc`).

### Q2: Ошибка `bind: address already in use` на порту `58900`?
Другой экземпляр `mgy` (обычно `mgy service`) уже запущен. Проверьте с помощью `mgy service status` или `lsof -i :58900` и выполните `mgy service stop` перед запуском на переднем плане.

### Q3: Предупреждение Gatekeeper в macOS или отказ в доступе в Linux после ручного копирования?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### Q4: Истекает время QR-сопряжения на телефоне или не работает подключение по 5G?
1. **Одна сеть Wi-Fi**: Убедитесь, что на роутере отключена изоляция клиентов (AP isolation), а на macOS выдано разрешение доступа к локальной сети;
2. **Мобильная сеть 5G**: Проверьте, что `mgy` запущен, показывает ваш постоянный поддомен (`https://<8hex>.multigravity.app`) и не задано `CF_TUNNEL_ENABLED=0`;
3. **Собственные удалённые маршруты**: См. [Руководство по собственному релею (BYO-Relay)](self_hosted_relay_guide_en.md) или [Руководство по прямому IPv6](ipv6_direct_guide_en.md).
