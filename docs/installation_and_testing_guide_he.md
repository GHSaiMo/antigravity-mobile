# מדריך התקנה, בדיקה ותפעול של Multigravity (`mgy`)

> 🌐 [English](installation_and_testing_guide_en.md) | [简体中文](installation_and_testing_guide.md) | [繁體中文](installation_and_testing_guide_zh_hant.md) | [日本語](installation_and_testing_guide_ja.md) | [Türkçe](installation_and_testing_guide_tr.md) | [Tiếng Việt](installation_and_testing_guide_vi.md) | [한국어](installation_and_testing_guide_ko.md) | [Português (BR)](installation_and_testing_guide_pt_br.md) | [Русский](installation_and_testing_guide_ru.md) | [Español](installation_and_testing_guide_es.md) | [Deutsch](installation_and_testing_guide_de.md) | [Français](installation_and_testing_guide_fr.md) | [Bahasa Indonesia](installation_and_testing_guide_id.md) | [ไทย](installation_and_testing_guide_th.md) | [Italiano](installation_and_testing_guide_it.md) | [Polski](installation_and_testing_guide_pl.md) | [العربية](installation_and_testing_guide_ar.md) | [Українська](installation_and_testing_guide_uk.md) | **עברית** | [Bahasa Melayu](installation_and_testing_guide_ms.md)

מדריך זה מכסה את מחזור החיים המלא של שער שולחן העבודה והשרת **Multigravity (`mgy`)** (הגרסה היציבה הנוכחית: **`v1.4.0`**) במערכות **macOS, Linux ו־Windows**, כולל התקנה בשורה אחת ועדכון עצמי, מבנה ההגדרות, תהליכי אימות מקומיים, שירותי רקע, הסרה נקייה ופתרון תקלות.

---

## תוכן עניינים

1. [התקנה בשורה אחת, עדכון עצמי ואופן הפעולה](#1-התקנה-בשורה-אחת-עדכון-עצמי-ואופן-הפעולה)
2. [מבנה ההגדרות ותיקיית הנתונים](#2-מבנה-ההגדרות-ותיקיית-הנתונים)
3. [תרחישי אימות ובדיקה מקומית](#3-תרחישי-אימות-ובדיקה-מקומית)
4. [הסרה מלאה](#4-הסרה-מלאה)
5. [מטריצת קובצי הגרסה הרשמית](#5-מטריצת-קובצי-הגרסה-הרשמית)
6. [שאלות נפוצות ופתרון תקלות](#6-שאלות-נפוצות-ופתרון-תקלות)

---

## 1. התקנה בשורה אחת, עדכון עצמי ואופן הפעולה

### 1.1 פקודות התקנה מומלצות

שפת תסריט ההתקנה: English / 简体中文 / 日本語 · Bash <code dir="ltr">--lang en</code> · PowerShell <code dir="ltr">-Lang en</code> · <code dir="ltr">MGY_LANG</code>

יש להשאיר את המחשב או השרת מחובר לרשת עם חשבון פעיל באפליקציית Antigravity הפתוחה. במחשב ללא ממשק גרפי יש להפעיל את שרת ה־CLI. פתיחת הממשק האינטראקטיבי `agy` לבדה אינה מספיקה. [Antigravity CLI](agy_cli_guide_en.md)

#### 🤖 בקש מ-AI במחשב להתקין (מומלץ)

Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](../skills/multigravity-setup/SKILL.md)

```text
קרא את https://multigravity.app/install.md והתקן והגדר את Multigravity (mgy) כשירות רקע במחשב זה, והצג לי את קוד ה-QR או קישור הצימוד כדי לחבר את הטלפון.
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

#### 📦 מנהלי חבילות (אופציונלי)

- אופציונלי · macOS / Linux ([Homebrew](https://github.com/GHSaiMo/homebrew-tap))　<code dir="ltr">brew install GHSaiMo/tap/mgy</code>
- אופציונלי · Windows x64 ([WinGet](https://github.com/microsoft/winget-pkgs/tree/master/manifests/g/GHSaiMo/Multigravity))　<code dir="ltr">winget install GHSaiMo.Multigravity</code>

**[Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)** · לשימוש יומיומי מומלצת הגרסה היציבה. רשימת קובצי הבדיקה מופיעה בדף Beta. ב־iOS מומלץ להשתמש ב־TestFlight. הזמינות תלויה בקבוצת הבדיקה.

```bash
curl -fsSL https://raw.githubusercontent.com/GHSaiMo/antigravity-mobile/main/scripts/install.sh | bash -s -- --beta
```

```powershell
.\install.ps1 -Beta
```

#### 🔄 עדכון עצמי של התקנות קיימות

בהתקנה עצמאית <code dir="ltr">mgy update</code> מחפש גרסה יציבה חדשה יותר ו־<code dir="ltr">mgy update --beta</code> גרסת בדיקה. אין חזרה אוטומטית לגרסה ישנה. יש להמתין לגרסה היציבה הבאה או לגבות ולבדוק תאימות לפני חזרה ידנית. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew upgrade mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget upgrade GHSaiMo.Multigravity</code>.

יש לגבות את ההגדרות לפני חזרה לגרסה קודמת. עיינו בגרסת היעד וודאו תאימות. החליפו תג קיים ב־<code dir="ltr">mgy update &lt;tag&gt;</code> רק בהתקנות עצמאיות. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew uninstall mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget uninstall GHSaiMo.Multigravity</code>.

#### 💻 בנייה והתקנה מקוד המקור (דורש Go 1.26.9)

משתמשים בגרסת Go מתאימה או בבחירה אוטומטית. הפקודה <code dir="ltr">make test</code> בודקת את cmd ואת internal, והפקודה <code dir="ltr">go test ./...</code> כוללת גם את web. [go.mod](../go.mod)

בעותק נקי של התג הרצוי, הפיקו את מספר הגרסה מ־Git. בקומיטים ללא תג השתמשו בבניית פיתוח. פקודות אלו יוצרות קובץ בינארי מקומי מבלי להחליף את השער המותקן.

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
# בניית פיתוח
go build -o ./mgy-dev ./cmd/gateway
go test ./...
```

---

### 1.2 ארכיטקטורת תוכנת ההתקנה

```mermaid
flowchart TD
    Start(["התחלת ההתקנה"]) --> CheckOS{"זיהוי מערכת הפעלה וארכיטקטורת מעבד"}
    CheckOS -- macOS --> DetectMacArch["Apple Silicon (arm64) / Intel (amd64)"]
    CheckOS -- Linux --> DetectLinuxArch["Linux amd64 / arm64"]
    CheckOS -- Windows --> DetectWinArch["Windows x86_64"]

    DetectMacArch & DetectLinuxArch & DetectWinArch --> DetectProxy["בדיקת פרוקסי מקומי ורשת"]
    DetectProxy --> Download["הורדת קובץ בינארי לארכיטקטורה ואימותו"]
    Download -- תם הזמן או שגיאה --> FallbackMirror["מעבר אוטומטי למראה או לקובץ Universal"]

    Download & FallbackMirror --> Extract["התקנה אל ~/.local/bin/mgy"]
    Extract --> Security{"הגדרת אבטחת פלטפורמה"}
    Security -- macOS --> Codesign["הסרת הסגר xattr + חתימת Ad-hoc"]
    Security -- Windows --> WinApps["רישום PATH למשתמש"]
    Security -- Linux --> Chmod["chmod +x"]

    Codesign & WinApps & Chmod --> CheckEnv["אתחול ~/.multigravity/.env"]
    CheckEnv --> Done(["ההתקנה הושלמה"])
```

---

## 2. מבנה ההגדרות ותיקיית הנתונים

כל הגדרות השער, פרטי האימות והיומנים נשמרים ב־<code dir="ltr">~/.multigravity/</code> (ב־Windows ב־<code dir="ltr">%USERPROFILE%\.multigravity\</code>; התיקייה הישנה <code dir="ltr">~/.antigravity-mobile/</code> מועברת אוטומטית):

| נתיב | מטרה | הרשאות |
| :--- | :--- | :--- |
| `~/.local/bin/mgy` | קובץ בינארי מאוחד של השער (כולל קובצי Web/PWA מוטמעים) | `0755` |
| `~/.multigravity/.env` | הגדרת משתני סביבה גלובליים | `0600` |
| `~/.multigravity/admin_token` | אסימון מנהל סודי (נוצר אוטומטית בהפעלה הראשונה) | `0600` |
| `~/.multigravity/auth_salt` | מלח גיבוב סודי לאסימוני מכשירים מצומדים | `0600` |
| `~/.multigravity/auth_store.json` | מרשם המכשירים המורשים (שם, מפתח E2EE, שפה, פעילות) | `0600` |
| `~/.multigravity/hub_*.json` | מצב והרשאות עבור `mgy hub` / `mgy node` מרובה מארחים | `0600` |
| `~/.multigravity/logs/` | יומני שירות רקע עם תחלופה (`service.log`) | `0755` |

### משתני סביבה מרכזיים (<code dir="ltr">~/.multigravity/.env</code>)

| משתנה | ברירת מחדל | תיאור |
| :--- | :--- | :--- |
| `MULTIGRAVITY_PORT` | `58900` | פורט האזנה ראשי של HTTP / WebSocket |
| `MULTIGRAVITY_HOST` | `""` | כתובת קישור (ריק = כל ממשקי IPv4; `127.0.0.1` = לולאה מקומית בלבד) |
| `MGY_LANG` | אוטומטי | שפת ה־CLI והיומנים (`en` / `zh` / `zh-Hant` / `ja` / `tr`) |
| `CF_TUNNEL_ENABLED` | `1` | הפעלת ממסר ציבורי מרוחק (`0` משבית ממסר ענן לתצורות LAN/חיבור ישיר בלבד) |
| `APNS_ENABLED` | `1` | הפעלת התראות APNs מקוריות ב־iOS ועדכונים מרחוק של Live Activity |
| `MGY_PUSH_REDACT` | `0` | הגדירו `1` להסתרת כותרות, פקודות ונתיבים מתוכן התראות הדחיפה |
| `MGY_PUSH_RICH_COMPLETION` | `0` | הגדירו `1` להצגת כותרת השיחה, כותרת משנה עם מספר שלבים ותצוגה מקדימה נקייה של תשובת הסוכן האחרונה בהתראות סיום משימה (מושבת כאשר `MGY_PUSH_REDACT=1` פעיל) |
| `MGY_PREVENT_SLEEP` | `1` | מניעת שינה של המחשב בזמן ביצוע משימות (מאפשר כיבוי מסך; משתחרר לאחר 2 דקות חוסר פעילות) |
| `MULTIGRAVITY_ENABLE_IPV6` | `0` | הפעלת האזנה דו־שכבתית IPv4/IPv6 (ראו [מדריך IPv6 Direct](ipv6_direct_guide_en.md)) |
| `MGY_TLS_CERT` / `MGY_TLS_KEY` / `MGY_TLS_PORT` | ריק / `58943` | שרשרת תעודת HTTPS מקורית של השער, מפתח פרטי ופורט TLS ייעודי |
| `MGY_CUSTOM_RELAY_*` | ריק | הגדרות ממסר באירוח עצמי באפס ידיעה (ראו [מדריך BYO-Relay](self_hosted_relay_guide_en.md)) |
| `MULTIGRAVITY_LOG_LEVEL` | `info` | רמת פירוט היומנים (`debug` / `info` / `warn` / `error`) |

---

## 3. תרחישי אימות ובדיקה מקומית

### תרחיש 1: התקנה מקוונת נקייה ובדיקת גרסה

הריצו את הפקודות הבאות אחת־אחת לפי הצורך. עצרו את המופע שפועל בחזית לפני התקנת השירות. לבדיקת התקנה נקייה השתמשו בחשבון זמני או במכונה וירטואלית.

```bash
mgy version
mgy service status
```

[גרסה יציבה · v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta · version.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta)

### תרחיש 2: הפעלה ראשונה ממצב נקי

בוחרים שיטת התקנה אחת ומשאירים את <code dir="ltr">mgy</code> פועל בחזית. אם השירות כבר פועל, עוברים ישירות לצימוד. הממסר הרגיל אינו דורש הגדרה ידנית של cloudflared. תוכנת ההתקנה עשויה להוריד אותו לגיבוי.

סורקים את קוד ה־QR באפליקציה או פותחים בדפדפן את הכתובת שמציג השער. בהפעלה הראשונה בחזית יוצג קוד אם אין מכשירים מצומדים. אם הקוד פג, חסר או שהשירות פועל, בודקים במחשב המארח עם <code dir="ltr">mgy service status</code> ומריצים <code dir="ltr">mgy pair</code>.

פותחים שיחה במחשב הרצוי. אם הרשימה ריקה, בודקים את סביבת העבודה, החשבון והחיבור. כברירת מחדל הקוד חד־פעמי ותקף ל־5 דקות. אין לשתף את קוד ה־QR או את הקישור.

הצימוד אינו דורש סיסמת Google בטלפון. שיחות שעוברות דרך שרת ממסר מוצפנות מקצה לקצה בין המכשיר לשער שלכם. מצמדים את המכשיר לשער הפרטי. אפשרות החלפת החשבונות עשויה לקרוא פרטי זיהוי מקומיים של OAuth, לפנות ל־Google לרענון ולהפעיל מחדש את Antigravity. ספק המודל הנבחר עשוי לעבד את הבקשות. [פרטיות](../PRIVACY.md) · [אבטחה](../SECURITY.md)

### תרחיש 3: בדיקת רשת סלולרית 5G ושולחן העבודה בדפדפן המחשב
1. **בדיקת סלולר בנייד**: כבו את ה־Wi-Fi בטלפון (עברו ל־5G/4G), סרקו את קוד ה־QR באמצעות Multigravity וודאו שמחוון ממסר ה־E2EE המרוחק ירוק תחת **הגדרות ← רשת**;
2. **בדיקת דפדפן במחשב**: פתחו את <code dir="ltr">https://&lt;8hex&gt;.multigravity.app</code> בכל דפדפן שולחני והזינו את קוד הצימוד בן 6 התווים כדי להיכנס אל **Desktop Workbench המוצפן ב־E2EE (ללא PWA)** (הוסיפו <code dir="ltr">/?view=pwa</code> לתצוגה מקדימה של ממשק ה־PWA הנייד);
3. **בדיקת מניעת שנמוך לטקסט גלוי**: ודאו שבקשות לא מוצפנות לנקודות הקצה של הממסר נדחות (`HTTP 426`).

### תרחיש 4: פקודות CLI מרכזיות ושירות רקע בהפעלה אוטומטית

הריצו את הפקודות הבאות אחת־אחת לפי הצורך. עצרו את המופע שפועל בחזית לפני התקנת השירות. לבדיקת התקנה נקייה השתמשו בחשבון זמני או במכונה וירטואלית.

- `mgy pair` · יצירת קוד QR חדש ל־5 דקות וקוד בן 6 תווים (`-hub` לקוד Hub)
- `mgy list` · הצגת רשימת מכשירי הנייד והווב המצומדים
- `mgy cockpit` · הגדרת דיווח מכסות Cockpit ומדיניות רענון בסיכון נמוך
- `mgy hub scan` · גילוי מארחי `mgy` ב־LAN לאיחוד Hub מרובה מארחים
- `mgy service install` · רישום והפעלה של שירות הרקע
- `mgy service status` · בדיקת מצב השירות ובדיקת התקינות המקומית
- `mgy service logs -f` · מעקב חי אחר `~/.multigravity/logs/service.log`
- `mgy service restart` · הפעלה מחדש לאחר שדרוג או עריכת `.env`
- `mgy service uninstall` · עצירה והסרה של שירות הרקע

---

## 4. הסרה מלאה

> **הסרה** · להסרת שירות ההפעלה האוטומטית בלבד מריצים <code dir="ltr">mgy service uninstall</code>. עוצרים בנפרד תהליכים בחזית. כברירת מחדל התסריטים מוחקים הגדרות וצימודים ועלולים לעצור מנהרות cloudflared אחרות. מורידים ובודקים את התסריט לפני ההפעלה. הדוגמאות שומרות גם את ההגדרות וגם את cloudflared. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew uninstall mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget uninstall GHSaiMo.Multigravity</code>.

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

כדי להסיר גם את ההגדרות והצימודים, השמיטו את שני דגלי השמירה רק לאחר גיבוי ובדיקת מנהרות אחרות. שמירה על המנוע בלבד עשויה שלא לשמר עותק הנמצא בתוך תיקיית ההגדרות.

יש לגבות את ההגדרות לפני חזרה לגרסה קודמת. עיינו בגרסת היעד וודאו תאימות. החליפו תג קיים ב־<code dir="ltr">mgy update &lt;tag&gt;</code> רק בהתקנות עצמאיות. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew uninstall mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget uninstall GHSaiMo.Multigravity</code>.

### ניקוי משתנה PATH במעטפת (אופציונלי)
ערכו את <code dir="ltr">~/.zshrc</code> או <code dir="ltr">~/.bashrc</code> והסירו את השורות <code dir="ltr"># Multigravity CLI PATH</code> ו־<code dir="ltr">export PATH="$HOME/.local/bin:$PATH"</code> אם אין כלים אחרים המשתמשים ב־<code dir="ltr">~/.local/bin</code>.

---

## 5. מטריצת קובצי הגרסה הרשמית

**[v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/v1.4.0)** · 1 APK + 6 × `mgy` + `checksums.txt` · [release.yml](../.github/workflows/release.yml)

חתימה עצמית אפשרית רק אם `*-unsigned.ipa` מופיע ב־Assets בדף Beta. גרסאות בחתימה עצמית אינן מקבלות התראות APNs רשמיות או עדכונים מרחוק לפעילויות בזמן אמת. [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [iOS](ios_build_guide_en.md)

גרסת Google Play מתעדכנת דרך החנות ומשתמשת בבורר המערכת ובהתראות FCM רגילות. גרסת Direct כוללת עדכון ובורר תמונות בתוך האפליקציה ושירות חזית dataSync. קובץ Beta APK שייך ל־Direct. החבילות נפרדות. עדכון במקום דורש ערוץ זהה, חתימה תואמת וקוד גרסה מתאים. לגרסת Direct v1.2.6 ולגרסאות ישנות יותר חתימה שונה. יש לגבות לפני הסרה והתקנה מחדש פעם אחת.

| קובץ | פלטפורמת יעד | הערות |
| :--- | :--- | :--- |
| `Multigravity-v1.4.0.apk` | Android | גרסת Direct APK חתומה במפתח השחרור הפרטי שלנו (תומכת בעדכון SHA-256 בתוך האפליקציה וב־Obtainium) |
| `checksums.txt` | SHA-256 | `shasum -a 256 <file>` / `Get-FileHash -Algorithm SHA256 <file>` |
| `multigravity-darwin-arm64.tar.gz` | macOS Apple Silicon | קובץ בינארי לארכיטקטורה יחידה |
| `multigravity-darwin-amd64.tar.gz` | macOS Intel | קובץ בינארי לארכיטקטורה יחידה |
| `multigravity-darwin-universal.tar.gz` | macOS Universal | קובץ בינארי מאוחד arm64 + amd64 |
| `multigravity-linux-amd64.tar.gz` | Linux x86_64 | תמיכה במחשבי שולחן, NAS ושרתים ללא ממשק גרפי |
| `multigravity-linux-arm64.tar.gz` | Linux ARM64 | Raspberry Pi, Oracle ARM, AWS Graviton |
| `multigravity-windows-amd64.zip` | Windows x86_64 | מכיל את `mgy.exe` (גרסת Windows ARM64 שלא נבדקה הוחרגה במכוון) |

---

## 6. שאלות נפוצות ופתרון תקלות

הורידו תסריטים ממאגר הפרויקט. אם GitHub אינו זמין, הורידו את ארכיון הגרסה דרך חיבור מהימן והשוו את ערך ה־SHA-256 שלו לסכומי הביקורת הרשמיים. סכום ביקורת של קובץ בינארי אינו מאמת תסריט שהתקבל ממראת צד שלישי. [GitHub](https://github.com/GHSaiMo/antigravity-mobile/releases/latest)

### ש1: מתקבלת שגיאת `mgy: command not found` מיד לאחר ההתקנה?
פתחו לשונית מסוף חדשה או טענו מחדש את פרופיל המעטפת (<code dir="ltr">source ~/.zshrc</code> או <code dir="ltr">source ~/.bashrc</code>).

### ש2: מתקבלת שגיאת `bind: address already in use` בפורט `58900`?
מופע אחר של <code dir="ltr">mgy</code> (לרוב <code dir="ltr">mgy service</code>) כבר פועל. בדקו באמצעות <code dir="ltr">mgy service status</code> או <code dir="ltr">lsof -i :58900</code>, והריצו <code dir="ltr">mgy service stop</code> לפני ההפעלה בחזית.

### ש3: אזהרת Gatekeeper ב־macOS או סירוב הרשאה ב־Linux לאחר העתקה ידנית?
```bash
# macOS
xattr -d com.apple.quarantine ~/.local/bin/mgy
codesign -s - -f ~/.local/bin/mgy

# Linux
chmod +x ~/.local/bin/mgy
```

### ש4: צימוד QR בטלפון חורג מזמן הקצוב או שלא ניתן להתחבר דרך 5G סלולרי?
1. **באותה רשת Wi-Fi**: ודאו שבידוד לקוחות (AP isolation) בנתב כבוי ושניתנה הרשאת רשת מקומית (Local Network) ב־macOS;
2. **רשת סלולרית 5G**: ודאו ש־<code dir="ltr">mgy</code> פועל ומציג את תת־הדומיין הקבוע שלכם (<code dir="ltr">https://&lt;8hex&gt;.multigravity.app</code>) ללא <code dir="ltr">CF_TUNNEL_ENABLED=0</code>;
3. **נתיבי גישה מרחוק באירוח עצמי**: ראו [מדריך שרת Relay באירוח עצמי (BYO-Relay)](self_hosted_relay_guide_en.md) או [מדריך IPv6 Direct](ipv6_direct_guide_en.md).
