# دليل التثبيت والاختبار والتشغيل لـ Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | **العربية** | [Українська](installation_and_testing_guide_uk.md) | [עברית](installation_and_testing_guide_he.md) | [Bahasa Melayu](installation_and_testing_guide_ms.md)

يغطي هذا الدليل دورة الحياة الكاملة لبوابة سطح المكتب والخادم **Multigravity (`mgy`)** (الإصدار المستقر الحالي: **`v1.4.0`**) على أنظمة **macOS وLinux وWindows**، بما في ذلك التثبيت بسطر واحد والتحديث الذاتي، وبنية ملفات الإعدادات، وسيناريوهات التحقق المحلي، وخدمات الخلفية، وإزالة التثبيت النظيفة، واستكشاف الأخطاء وإصلاحها.

---

## جدول المحتويات

1. [التثبيت بسطر واحد والتحديث الذاتي وآلية العمل](#1-التثبيت-بسطر-واحد-والتحديث-الذاتي-وآلية-العمل)
2. [بنية الإعدادات ودليل البيانات](#2-بنية-الإعدادات-ودليل-البيانات)
3. [دليل التحقق والاختبار المحلي](#3-دليل-التحقق-والاختبار-المحلي)
4. [إزالة التثبيت بالكامل](#4-إزالة-التثبيت-بالكامل)
5. [مصفوفة ملفات الإصدار الرسمي](#5-مصفوفة-ملفات-الإصدار-الرسمي)
6. [الأسئلة الشائعة واستكشاف الأخطاء وإصلاحها](#6-الأسئلة-الشائعة-واستكشاف-الأخطاء-وإصلاحها)

---

## 1. التثبيت بسطر واحد والتحديث الذاتي وآلية العمل

### 1.1 أوامر التثبيت الموصى بها

لغة برنامج التثبيت: English / 简体中文 / 日本語 · Bash <code dir="ltr">--lang en</code> · PowerShell <code dir="ltr">-Lang en</code> · <code dir="ltr">MGY_LANG</code>

أبقِ الكمبيوتر أو الخادم متصلاً بالشبكة وافتح تطبيق Antigravity المكتبي وسجّل الدخول. على جهاز دون واجهة رسومية شغّل خادم CLI. لا يكفي فتح واجهة `agy` التفاعلية وحدها. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 اطلب من AI الحاسوب التثبيت (موصى به)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
اقرأ https://multigravity.app/install.md وثبّت Multigravity (mgy) كخدمة خلفية على هذا الجهاز، ثم اعرض لي رمز QR أو رابط الإقران.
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

#### 📦 مديرو الحزم (اختياري)

- اختياري · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　<code dir="ltr">brew install GHSaiMo/tap/mgy</code>
- اختياري · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　<code dir="ltr">winget install GHSaiMo.Multigravity</code>

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · استخدم الإصدار المستقر يوميًا. راجع صفحة Beta لمعرفة ملفات كل إصدار تجريبي. نوصي بـ TestFlight على iOS وتختلف الإصدارات المتاحة حسب المجموعة.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 التحديث الذاتي للتثبيتات القائمة

للتثبيت المستقل استخدم <code dir="ltr">mgy update</code> لإصدار مستقر أحدث و<code dir="ltr">mgy update --beta</code> لإصدار تجريبي. لا يعود إصدار Beta الأحدث تلقائيًا إلى إصدار أقدم. انتظر إصدارًا مستقرًا أحدث أو انسخ الإعدادات احتياطيًا وتحقق من التوافق قبل الرجوع يدويًا. استخدم <code dir="ltr">brew upgrade mgy</code> مع Homebrew أو <code dir="ltr">winget upgrade GHSaiMo.Multigravity</code> مع WinGet.

انسخ الإعدادات احتياطيًا قبل الرجوع إلى إصدار سابق. راجع الإصدار المستهدف وتحقّق من التوافق. لا تستبدل وسمًا موجودًا في <code dir="ltr">mgy update &lt;tag&gt;</code> إلا في التثبيتات المستقلة. استخدم <code dir="ltr">brew uninstall mgy</code> مع تثبيتات Homebrew أو <code dir="ltr">winget uninstall GHSaiMo.Multigravity</code> مع تثبيتات WinGet.

#### 💻 البناء والتثبيت من المصدر (يتطلب Go 1.26.9)

استخدم أدوات Go المتوافقة أو فعّل الاختيار التلقائي. يختبر <code dir="ltr">make test</code> الحزمتين cmd وinternal ويشمل <code dir="ltr">go test ./...</code> أيضًا web. [go.mod](../go.mod)

عند فحص نسخة نظيفة من الوسم المستهدف، استخرج رقم الإصدار من Git. استخدم بناء التطوير في الإيداعات غير الموسومة. تكتب هذه الأوامر ملفًا تنفيذيًا محليًا دون استبدال البوابة المثبّتة.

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
# بناء التطوير
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 معمارية برنامج التثبيت

```mermaid
flowchart TD
    Start(["بدء التثبيت"]) --> CheckOS{"اكتشاف نظام التشغيل ومعمارية المعالج"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["فحص الوكيل المحلي والشبكة"]
    DetectProxy --> Download["تنزيل الملف التنفيذي أحادي المعمارية والتحقق منه"]
    Download -- مهلة أو خطأ --> FallbackMirror["التبديل التلقائي إلى المرآة أو النسخة الشاملة"]

    Download & FallbackMirror --> Extract["التثبيت في ~/.local/bin/mgy"]
    Extract --> Security{"إعداد أمان النظام"}
    Security -- macOS --> Codesign["إزالة حجر xattr + توقيع Ad-hoc"]
    Security -- Windows --> WinApps["تسجيل PATH للمستخدم"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["تهيئة ~/.multigravity/.env"]
    CheckEnv --> Done(["اكتمل التثبيت"])
```

---

## 2. بنية الإعدادات ودليل البيانات

تُحفظ جميع إعدادات البوابة وبيانات الاعتماد والسجلات في <code dir="ltr">~/.multigravity/</code> (وعلى Windows في <code dir="ltr">%USERPROFILE%\.multigravity\</code>؛ مع ترحيل تلقائي من المسار القديم <code dir="ltr">~/.antigravity-mobile/</code>):

| المسار | الغرض | الصلاحيات |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | الملف التنفيذي الموحّد للبوابة (يتضمّن ملفات Web/PWA المدمجة) | `0755` |
| `~/.multigravity/.env` | إعدادات متغيرات البيئة العامة | `0600` |
| `~/.multigravity/admin_token` | رمز المدير السري (يُنشأ تلقائيًا عند أول تشغيل) | `0600` |
| `~/.multigravity/auth_salt` | سر التجزئة المملّحة لرموز الأجهزة المقترنة | `0600` |
| `~/.multigravity/auth_store.json` | سجل الأجهزة المصرح لها (الاسم، مفتاح E2EE، اللغة، النشاط) | `0600` |
| `~/.multigravity/hub_*.json` | حالة وتصاريح `mgy hub` / `mgy node` متعدد المضيفين | `0600` |
| `~/.multigravity/logs/` | سجلات الخدمة الخلفية الدوّارة (`service.log`) | `0755` |

### متغيرات البيئة الأساسية (<code dir="ltr">~/.multigravity/.env</code>)

| المتغير | القيمة الافتراضية | الوصف |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | منفذ الاستماع الرئيسي لـ HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | عنوان الربط (فارغ = جميع واجهات IPv4؛ `127.0.0.1` = الحلقة المحلية فقط) |
| `MGY_LANG` | تلقائي | لغة CLI والسجلات (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | تفعيل خادم الترحيل العام عن بُعد (`0` يعطّل الترحيل السحابي للشبكة المحلية أو الاتصال المباشر فقط) |
| `APNS_ENABLED` | `1` | تفعيل إشعارات APNs الأصلية لنظام iOS وتحديثات الأنشطة المباشرة عن بُعد |
| `MGY_PUSH_REDACT` | `0` | اضبطه على `1` لإخفاء العناوين والأوامر والمسارات من حمولات الإشعارات |
| `MGY_PUSH_RICH_COMPLETION` | `0` | اضبطه على `1` لعرض عنوان المحادثة وعدد الخطوات ومعاينة منقّحة لآخر رد من الوكيل في إشعارات اكتمال المهام (يتوقف عند تفعيل `MGY_PUSH_REDACT=1`) |
| `MGY_PREVENT_SLEEP` | `1` | منع سكون الجهاز أثناء تنفيذ المهام (يسمح بإطفاء الشاشة؛ يُطلق المنع بعد دقيقتين من الخمول) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | تفعيل الاستماع المزدوج IPv4/IPv6 (انظر [دليل IPv6 المباشر](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | فارغ / `58943` | سلسلة شهادة HTTPS الأصلية للبوابة والمفتاح الخاص ومنفذ TLS المخصّص |
| `MGY_CUSTOM_RELAY_*` | فارغ | إعدادات خادم الترحيل الصفري المستضاف ذاتيًا (انظر [دليل BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | مستوى تفصيل السجلات (`debug` / `info` / `warn` / `error`) |

---

## 3. دليل التحقق والاختبار المحلي

### السيناريو 1: التثبيت الجديد عبر الإنترنت والتحقق من الإصدار

نفّذ الأوامر التالية كلًّا على حدة حسب الحاجة. أوقف النسخة التي تعمل في المقدمة قبل تثبيت الخدمة. استخدم حسابًا مؤقتًا أو جهازًا افتراضيًا لاختبار التثبيت النظيف.

```bash
mgy version
mgy service status
```

[الإصدار المستقر · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### السيناريو 2: التشغيل الأول النظيف

اختر طريقة تثبيت واحدة واترك <code dir="ltr">mgy</code> يعمل في الواجهة الأمامية. إن كانت الخدمة تعمل بالفعل فانتقل إلى الاقتران. لا يحتاج الترحيل الافتراضي إلى إعداد cloudflared يدويًا. قد ينزّله برنامج التثبيت كخيار احتياطي.

امسح رمز QR بالتطبيق أو افتح عنوان البوابة في المتصفح. يظهر الرمز عند التشغيل الأول في الواجهة الأمامية إذا لم يقترن أي جهاز. إن انتهت صلاحيته أو لم يظهر أو كانت الخدمة تعمل، تحقّق من <code dir="ltr">mgy service status</code> ثم شغّل <code dir="ltr">mgy pair</code> على المضيف.

افتح محادثة على المضيف المطلوب. إن كانت القائمة فارغة فتحقّق من مساحة العمل والحساب والاتصال. الرمز صالح افتراضيًا لمرة واحدة خلال 5 دقائق. احتفظ بالرمز والرابط لنفسك.

لا يتطلب الاقتران إدخال كلمة مرور Google على الهاتف. الجلسات عبر خادم الترحيل مشفّرة من طرف إلى طرف بين جهازك وبوابتك. اقترن ببوابتك الخاصة. قد يقرأ تبديل الحسابات الاختياري بيانات اعتماد OAuth المحلية ويتصل بـ Google لتجديدها ويعيد تشغيل Antigravity. قد يعالج مزوّد النموذج المختار الطلبات. [الخصوصية](../PRIVACY.md) · [الأمان](../SECURITY.md)

### السيناريو 3: فحص شبكة 5G الخلوية ومنصة العمل على متصفح الحاسوب
1. **اختبار الشبكة الخلوية على الهاتف**: أوقف تشغيل Wi-Fi في هاتفك (استخدم 5G/4G)، وامسح رمز QR بتطبيق Multigravity، وتحقّق من تحوّل مؤشر الترحيل المشفّر E2EE إلى اللون الأخضر ضمن **الإعدادات ← الشبكة**؛
2. **اختبار متصفح الحاسوب**: افتح <code dir="ltr">https://&lt;8hex&gt;.multigravity.app</code> في أي متصفح مكتبي وأدخل رمز الاقتران المكوّن من 6 خانات للوصول إلى **منصة عمل سطح المكتب المشفّرة E2EE (غير PWA)** (أضف <code dir="ltr">/?view=pwa</code> لمعاينة واجهة PWA للهاتف)؛
3. **فحص رفض التراجع إلى النص غير المشفّر**: تأكّد من رفض الطلبات غير المشفّرة على نقاط نهاية الترحيل برمز الاستجابة (`HTTP 426`).

### السيناريو 4: أوامر CLI الأساسية وخدمة التشغيل التلقائي في الخلفية

نفّذ الأوامر التالية كلًّا على حدة حسب الحاجة. أوقف النسخة التي تعمل في المقدمة قبل تثبيت الخدمة. استخدم حسابًا مؤقتًا أو جهازًا افتراضيًا لاختبار التثبيت النظيف.

- `mgy pair` · توليد رمز QR جديد صالح لـ 5 دقائق ورمز من 6 خانات (`-hub` لرمز Hub)
- `mgy list` · عرض قائمة أجهزة الهاتف والويب المقترنة
- `mgy cockpit` · تهيئة تقارير حصص Cockpit وسياسة التحديث منخفضة المخاطر
- `mgy hub scan` · اكتشاف مضيفي `mgy` في الشبكة المحلية LAN لتجميع Hub متعدد المضيفين
- `mgy service install` · تسجيل وتشغيل خدمة الخلفية
- `mgy service status` · فحص حالة الخدمة وفحص الصحة المحلي
- `mgy service logs -f` · متابعة السجل `~/.multigravity/logs/service.log` لحظيًا
- `mgy service restart` · إعادة التشغيل بعد الترقية أو تعديل `.env`
- `mgy service uninstall` · إيقاف وإزالة خدمة الخلفية

---

## 4. إزالة التثبيت بالكامل

> **إزالة التثبيت** · لإزالة خدمة بدء التشغيل فقط استخدم <code dir="ltr">mgy service uninstall</code> وأوقف عمليات المقدمة بشكل منفصل. تحذف البرامج النصية الإعدادات والاقترانات افتراضيًا وقد توقف أنفاق cloudflared أخرى. نزّل النص وراجعه أولاً. تُبقي الأمثلة على الإعدادات وcloudflared معًا. استخدم <code dir="ltr">brew uninstall mgy</code> مع Homebrew أو <code dir="ltr">winget uninstall GHSaiMo.Multigravity</code> مع WinGet.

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

لإزالة الإعدادات والاقترانات أيضًا، لا تحذف خياري الاحتفاظ إلا بعد أخذ نسخة احتياطية والتحقق من الأنفاق الأخرى. قد لا يكفي الإبقاء على المحرك وحده للحفاظ على نسخة داخل مجلد الإعدادات.

انسخ الإعدادات احتياطيًا قبل الرجوع إلى إصدار سابق. راجع الإصدار المستهدف وتحقّق من التوافق. لا تستبدل وسمًا موجودًا في <code dir="ltr">mgy update &lt;tag&gt;</code> إلا في التثبيتات المستقلة. استخدم <code dir="ltr">brew uninstall mgy</code> مع تثبيتات Homebrew أو <code dir="ltr">winget uninstall GHSaiMo.Multigravity</code> مع تثبيتات WinGet.

### تنظيف متغير PATH في الصدفة (اختياري)
حرّر <code dir="ltr">~/.zshrc</code> أو <code dir="ltr">~/.bashrc</code> واحذف سطري <code dir="ltr"># Multigravity CLI PATH</code> و<code dir="ltr">export PATH="$HOME/.local/bin:$PATH"</code> إذا لم تكن هناك أدوات أخرى تستخدم <code dir="ltr">~/.local/bin</code>.

---

## 5. مصفوفة ملفات الإصدار الرسمي

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

لا يتاح التوقيع الذاتي إلا إذا ظهر `*-unsigned.ipa` في قسم Assets بصفحة Beta. لا تتلقى هذه الإصدارات إشعارات APNs الرسمية أو تحديثات الأنشطة المباشرة عن بُعد. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

تتحدث نسخة Google Play من المتجر وتستخدم منتقي النظام وإشعارات FCM القياسية. توفّر Direct تحديثات ومنتقي صور داخل التطبيق وخدمة dataSync في المقدمة. ينتمي ملف Beta APK إلى Direct. الحزمتان منفصلتان ويتطلب التحديث القناة نفسها وتوقيعًا متوافقًا ورمز إصدار مسموحًا. يختلف توقيع Direct v1.2.6 والإصدارات الأقدم. انسخ بياناتك احتياطيًا قبل إزالة التطبيق وإعادة تثبيته مرة واحدة.

| الملف | المنصة المستهدفة | ملاحظات |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | حزمة Direct APK موقّعة بمفتاح الإصدار الخاص بنا (تدعم التحديث داخل التطبيق بـ SHA-256 وObtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | ملف تنفيذي أحادي المعمارية |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | ملف تنفيذي أحادي المعمارية |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | ملف تنفيذي شامل يجمع arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | يدعم سطح المكتب وأجهزة NAS والخوادم دون واجهة رسومية |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi وOracle ARM وAWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | يحتوي على `mgy.exe` (تم استبعاد Windows ARM64 غير المختبر عمدًا) |

---

## 6. الأسئلة الشائعة واستكشاف الأخطاء وإصلاحها

احصل على البرامج النصية من مستودع المشروع. إذا كان GitHub غير متاح، نزّل أرشيف الإصدار عبر اتصال موثوق وقارن قيمة SHA-256 مع القيم الرسمية. لا يثبت التحقق من تجزئة الملف التنفيذي موثوقية برنامج نصي تم الحصول عليه من مرآة خارجية. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### س1: ظهور `mgy: command not found` بعد التثبيت مباشرة؟
افتح علامة تبويب طرفية جديدة أو أعد تحميل ملف تعريف الصدفة (<code dir="ltr">source ~/.zshrc</code> أو <code dir="ltr">source ~/.bashrc</code>).

### س2: ظهور `bind: address already in use` على المنفذ `58900`؟
هناك نسخة أخرى من <code dir="ltr">mgy</code> (غالبًا <code dir="ltr">mgy service</code>) قيد التشغيل بالفعل. افحص ذلك عبر <code dir="ltr">mgy service status</code> أو <code dir="ltr">lsof -i :58900</code>، ثم نفّذ <code dir="ltr">mgy service stop</code> قبل التشغيل في الواجهة الأمامية.

### س3: تحذير Gatekeeper على macOS أو رفض الصلاحية على Linux بعد النسخ اليدوي؟
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### س4: انتهاء مهلة اقتران QR على الهاتف أو تعذّر الاتصال عبر شبكة 5G الخلوية؟
1. **على شبكة Wi-Fi نفسها**: تأكّد من تعطيل عزل العملاء (AP isolation) في جهاز التوجيه ومنح إذن الشبكة المحلية (Local Network) في macOS؛
2. **شبكة 5G الخلوية**: تأكّد من أن <code dir="ltr">mgy</code> يعمل ويعرض نطاقك الفرعي الدائم (<code dir="ltr">https://&lt;8hex&gt;.multigravity.app</code>) دون ضبط <code dir="ltr">CF_TUNNEL_ENABLED=0</code>؛
3. **مسارات الوصول عن بُعد المستضافة ذاتيًا**: راجع [دليل خادم Relay المستضاف ذاتيًا (BYO-Relay)](self_hosted_relay_guide_en.md) أو [دليل IPv6 المباشر](ipv6_direct_guide_en.md).
