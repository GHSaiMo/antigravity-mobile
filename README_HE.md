# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <a href="README_AR.md">العربية</a> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <b>עברית</b> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**אפשר להמשיך לעבוד עם Antigravity גם הרחק משולחן העבודה.**

‏Multigravity היא אפליקציה עצמאית בקוד פתוח ברישיון MIT עבור Google Antigravity. אפשר לעיין בשינויים בטלפון, לאשר פקודות ממסך הנעילה או מ־Apple Watch ולעקוב בווידג׳ט אחר מכסות לחמש שעות ולשבוע.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / גרסה יציבה v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/he.html) · [ערכת מדיה](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> עדיין אין מחשב מארח? אפשר לנסות את מצב ההדגמה הלא מקוון באפליקציה.

<p align="center">
  <img src="images/he/hero.jpg" alt="Multigravity — האפליקציה הנלווית הנייטיב לנייד עבור Google Antigravity" width="760" />
</p>

## ⚡ התחלה מהירה

**1.** יש להשאיר את המחשב או השרת מחובר לרשת עם חשבון פעיל באפליקציית Antigravity הפתוחה. במחשב ללא ממשק גרפי יש להפעיל את שרת ה־CLI. פתיחת הממשק האינטראקטיבי `agy` לבדה אינה מספיקה. [Antigravity CLI](docs/agy_cli_guide_en.md)

**2.** בוחרים שיטת התקנה אחת ומשאירים את `mgy` פועל בחזית. אם השירות כבר פועל, עוברים ישירות לצימוד.

- **בקש מ-AI במחשב להתקין (מומלץ)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
קרא את https://multigravity.app/install.md והתקן והגדר את Multigravity (mgy) כשירות רקע במחשב זה, והצג לי את קוד ה-QR או קישור הצימוד כדי לחבר את הטלפון.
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

- אופציונלי · macOS / Linux (Homebrew)　<code dir="ltr">brew install GHSaiMo/tap/mgy</code>
- אופציונלי · Windows x64 (WinGet)　<code dir="ltr">winget install GHSaiMo.Multigravity</code>

**3.** סורקים את קוד ה־QR באפליקציה או פותחים בדפדפן את הכתובת שמציג השער. בהפעלה הראשונה בחזית יוצג קוד אם אין מכשירים מצומדים. אם הקוד פג, חסר או שהשירות פועל, בודקים במחשב המארח עם <code dir="ltr">mgy service status</code> ומריצים <code dir="ltr">mgy pair</code>.

פותחים שיחה במחשב הרצוי. אם הרשימה ריקה, בודקים את סביבת העבודה, החשבון והחיבור. כברירת מחדל הקוד חד־פעמי ותקף ל־5 דקות. אין לשתף את קוד ה־QR או את הקישור.

> הצימוד אינו דורש סיסמת Google בטלפון. שיחות שעוברות דרך שרת ממסר מוצפנות מקצה לקצה בין המכשיר לשער שלכם. [אבטחה](SECURITY.md) · [פרטיות](PRIVACY.md)

## ✨ תכונות עיקריות

‏Multigravity מתחבר לסביבת העבודה דרך LAN, ‏Tailscale, ‏IPv6 או ממסר באירוח עצמי. אפשר להשתמש במסוף PTY, לבצע Git Commit / Push, לשוחח בקול דו־כיווני בו־זמנית ולהשתמש ב־Dynamic Island. הממשק וההתראות זמינים ב־20 שפות.

https://github.com/user-attachments/assets/74d9eab4-2e62-4234-a7e2-613eff5b9830

<details>
<summary>צילומי מסך</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_01_home_apns.jpg" alt="סקירה מאוחדת והתראות APNs מקוריות" /><br/><b>סקירה והתראות APNs</b><br/><sub>בקשות אישור ב-APNs מקורי, תגי סטטוס, משימות רקע וסרגל מכסה 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_02_island_widget.jpg" alt="Dynamic Island ווידג'טים למסך הבית" /><br/><b>Dynamic Island ווידג'טים</b><br/><sub>מצב קומפקטי ב-Dynamic Island ווידג'ט 4×4 למכסות ושיחות פעילות</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_03_island_approval.jpg" alt="אישור מהיר מתוך Dynamic Island" /><br/><b>אישור ב-Dynamic Island</b><br/><sub>לחיצה ארוכה להרחבה ובחירה ב-אפשר או דחייה לפקודות רגישות מרחוק</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_04_lockscreen_live.jpg" alt="Live Activity במסך הנעילה עם APNs" /><br/><b>Live Activity במסך הנעילה</b><br/><sub>מעקב שלבים חי וכפתורי אפשר/דחייה אינטראקטיביים יחד עם APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_05_quota_accounts.jpg" alt="מכסות חיות ומחליף חשבונות מרובים" /><br/><b>חשבונות ומכסות</b><br/><sub>מדי צריכה 5h ושבועיים ומעבר מהיר בין חשבונות Ultra / Pro / Free</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_06_token_history.jpg" alt="היסטוריית טוקנים ומפת חום ל-20 שבועות" /><br/><b>היסטוריית טוקנים וצריכה</b><br/><sub>מפת חום ל-20 שבועות, שיעור Cache Hit ופילוח Gemini 4 Neon / Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_07_model_picker.jpg" alt="בורר מודלים דו-עמודתי Gemini 4 Neon" /><br/><b>בורר מודלים דו-עמודתי</b><br/><sub>בחירה מהירה של Gemini 4 Neon (Extra/High), Orchestrator ו-Claude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_08_cmd_approval.jpg" alt="שער אישור אבטחה לפקודות ייצור רגישות" /><br/><b>שער אישור אבטחה</b><br/><sub>תקציר בדיקה לקריאה בלבד ותצוגה מדויקת של הפקודה עם אפשר/דחייה</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_09_swarm_hive.jpg" alt="גרף כוורת Swarm מקורי" /><br/><b>כוורת Swarm מקורית</b><br/><sub>טופולוגיית כוורת <code>/teamwork</code> ברמת שולחן עבודה, דבורי פיקסל ולוח משותף חי</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_10_plan_mermaid.jpg" alt="סקירת תוכנית, תרשים Mermaid והמשך" /><br/><b>סקירת תוכנית והמשך</b><br/><sub>תרשימי Mermaid לא מקוונים ותוכנית ביצוע עם כפתור המשך בנגיעה אחת</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_11_workflow_subagents.jpg" alt="תת-סוכנים מקביליים בתהליכי עבודה" /><br/><b>תהליכי עבודה מרובי סוכנים</b><br/><sub>כרטיסי סטטוס לתת-סוכנים מקביליים, מוני שלבים חיים ומעבר מיידי לפרטים</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/he/screen_12_changes_diff.jpg" alt="שינויי הסשן וסקירת Code Diff" /><br/><b>שינויים ו-Code Diff</b><br/><sub>מגירה קומפקטית של קבצים ששונו עם סטטיסטיקת שורות ו-Diff מוטמע</sub></td>
  </tr>
</table>

> צילומי מסך · Demo Mode · Antigravity 2.39.0

### 📱 תמיכה נייטיב במכשיר המתקפל iPhone Duo

נבנה במיוחד עבור **iPhone Duo** ו-iOS 27.1+: המסך החיצוני הקומפקטי מאמץ את הסרגל האנכי הנייטיב וכותרת שיחה ממורכזת; בפתיחה מלאה הממשק עובר לסביבת עבודה מפוצלת ופרופורציונלית עם סרגל צד ברוחב 342pt וסרגל עליון אופקי אחיד; וב-**מצב ספר (Book) בזווית 90°** המחיצה נצמדת בדיוק לקו הקיפול הפיזי באמצעות `ReservedRegion (.division)`, בעוד `ChatSessionStore` שומר בצורה חלקה על הזרם הפעיל, הטיוטות ומיקום הגלילה לאורך קיפול, פתיחה וסיבוב.

<p align="center">
  <img src="images/he/duo_showcase.jpg" alt="Multigravity ל-iPhone Duo — סרגל מסך חיצוני וסביבת עבודה מפוצלת מיושרת לציר הקיפול במצב Book" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/he/duo_01_inner_workflow.jpg" alt="iPhone Duo פתוח: מסך מפוצל עם תת-סוכנים מקביליים" /><br/><b>מסך פתוח · תת-סוכנים</b><br/><sub>סרגל צד 342pt וסרגל עליון מאוחד: עקבו אחר שיחות ומכסת 5h לצד סוכנים מקביליים</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/he/duo_02_inner_mermaid.jpg" alt="iPhone Duo פתוח: תוכנית Mermaid לא מקוונת וכפתור המשך" /><br/><b>מסך פתוח · תוכנית Mermaid</b><br/><sub>סקרו תרשימי ארכיטקטורה כהים של Mermaid ומדדים על הקנבס הרחב והקישו המשך</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/he/duo_03_inner_step_plan.jpg" alt="iPhone Duo פתוח: כרטיס תוכנית שלבים וטיימר מיקוד חי" /><br/><b>מסך פתוח · תוכנית שלבים</b><br/><sub>רשימות שלבים חיות ברמת שולחן עבודה, טיימר מיקוד ומשימות רקע זה לצד זה</sub></td>
  </tr>
</table>

</details>

<details>
<summary>תכונות נוספות</summary>

**מסך פתיחת צ'אט חדש דו-מצבי וסנכרון מודלים לפי חשבון**: מעבר חלק בין מצב מיקוד קומפקטי למצב גילוי מורחב עם פקודות slash מוצמדות, תבניות פרומפטים, מפעילי תהליכי עבודה וקיצורי דרך מסונכרנים בין מכשירים; מסנכרן **העדפות מודל ראשי ומשני לכל חשבון** בכל המכשירים.

**כרטיס תוכנית שלבים ברמת שולחן עבודה, KaTeX לא מקוון ועורך מסך מלא לפי דרישה**: **כרטיסי תוכנית שלבים** מקוריים, שורות התקדמות `Working` מתרחבות, **עורך מסך מלא לפי דרישה ללא איבוד טיוטה**, **מצבי מיון שיחות**, **השהיית גלילה אוטומטית בגלילה ידנית**, **מתאר סבבים מלא לסשן, מטמון דיסק לחלון האחרון** ופענוח זרמי מסלולים מעל 64 MiB; הדגשת תחביר ל-180+ שפות, קוד מוטמע בניגודיות גבוהה במצב בהיר (`#D97706`), השוואת Diff ברמת מילה, **רינדור נוסחאות מתמטיות KaTeX לא מקוון (כולל `mhchem` וגופנים מובנים)**, תיקון אוטומטי לתרשימי Mermaid, **תצוגת תמונות HD דו-שלבית**, **כרטיסי תצוגה מקדימה אינטראקטיביים ל-HTML**, תמיכה ב-**MCP Apps (`ui://`) / Generative UI** בהתאמה לערכת הנושא ותצוגה מקדימה בטעינה עצלה ל-PDF.

**כרטיסי החלטה אינטראקטיביים, הרשאות לכל שיחה ותצוגת Diff בסיכון גבוה**: תמיכה מלאה ב-`ask_question` בבחירה יחידה ו-**מרובה**, אישורי פקודות בסיכון גבוה עם כותרת תקציר ותצוגת Diff מתקפלת, **הצמדת בקשות אישור ב-Agent Inbox**, אישורי כתיבה ממוקדי טווח, **דריסת מצב הרשאות לכל שיחה** (`Review` / `Auto` / `Turbo` במחזור בלחיצה או בבורר נגלל), שלילת הרשאות לתוספים ואישור סביבות עבודה לא מהימנות בלחיצה אחת.

**אישור תוכניות, מגירת `/btw` מסתעפת, פקודות slash מרובות וארכוב**: הפעלת תוכנית בנגיעה אחת בכפתור **המשך** (`Proceed`), **ארכוב שיחות**, פיצול דרך Fork/Worktree, שחזור שינויי קוד ושליחת **מספר פקודות `/slash` מסודרות** בהודעה אחת; **מגירת ענפי `/btw` מחודשת במבנה עץ** עם הכנסה מיידית לשיחה הראשית, ותגי `/skill` עם תצוגה מקדימה בנגיעה.

**מחזור חיים דינמי של תהליכי עבודה (`run_workflow`)**: התחלה מהירה מתבניות מובנות; יירוט סקריפטי תזמור ב-Python עם כרטיסי אישור אבטחה; תצוגה חיה של צנרות שלבים, רשתות מקובצות של תת-סוכנים מקביליים המציגות את **המודל הפעיל בפועל** של כל סוכן, לוגים מהטרמינל ותוצרי JSON מובנים. הקישו על סרגל הסטטוס של תת-סוכן פעיל למעבר מיידי לפרטיו.

**לוח Swarm וטרמינל חי**: לוח שיתוף פעולה Swarm (`/swarm`) ברמת שולחן עבודה עם דפדוף, **רשימות Markdown מקוננות מלאות וכפתור גלילה צף לתחתית**, ו-**הקפצת סשנים פעילים של Swarm לראש הרשימה עם תגי דבורי פיקסל מונפשים**; זרם WebSocket מקורי לטרמינל PTY, הפעלה וכיבוי דינמיים של שרתי MCP, ניהול מלא של זיכרונות סוכן (Agent Memories CRUD) ושליטה בתת-סוכן הדפדפן.

**אוטומציות תואמות שולחן עבודה ומרכז משימות גלובלי**: צרו אוטומציות בכל הפלטפורמות באמצעות **יצירה באמצעות פרומפט** או עורך cron (עם בועות פרומפט של משימות מתוזמנות המכווצות כברירת מחדל ונפתחות בנגיעה, גיבוי סריקה מקומית לא מקוון וכפתור **הפעל עכשיו**); עקבו אחר משימות רקע גלובליות עם צפייה חיה בלוגים מהטרמינל.

**שיחות קוליות בזמן אמת, הכתבה והקראה**: תמיכה מלאה בפרוטוקול הקול הדו-כיווני (Full-Duplex) של Antigravity בכל הפלטפורמות (ב-iOS כולל ביטול הד אקוסטי בחומרה AEC); הכתבה קולית זורמת, הקראת תשובות, כתוביות חיות, קטיעה טבעית באמצע הדיבור ושליטה במהירות ההשמעה.

**פירוט הקשר בזמן אמת, סיכום טוקנים ותפוקה**: הסרגל העליון בצ'אט מציג טבעות ניצול הקשר בזמן אמת, **בדיקת פירוט הקשר (Context Breakdown) עם קפיצה ישירה ל-3 השלבים הצרכניים ביותר**, סיכום טוקנים לסשן, התראות סף דחיסה וקצבי `TTFT / TPS`, לצד כרטיסי חילוץ אוטומטיים של `/compact` בנגיעה אחת בהתקרבות למגבלה.

**ווידג'טים מלאים למכסות ושיחות פעילות + פעילויות בזמן אמת ב-CarPlay (iOS)**: חבילת WidgetKit שלמה הכוללת את `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) ואת **`AgentStatusWidget` (שיחות פעילות `Small`–`Large`)** ב-iPhone, iPad, מצב StandBy, ווידג'טים של iOS 26 CarPlay ושולחן העבודה של macOS — עם יתרות 5h/7d חיות, ספירה לאחור לאיפוס, רענון בנגיעה אחת וסטטוס ריבוי סשנים; לוח CarPlay ו-Smart Stack ב-Apple Watch מציגים אף הם שלבי ביצוע חיים דו-שורתיים בניגודיות גבוהה והתראות אישור.

**ניהול קוד וסביבות עבודה**: סינון מיידי של פרויקטים ושיחות במסך הראשי, יצירת סביבות עבודה מקומיות, **שכפול מאגרי GitHub בעיצוב מחודש עם בורר תיקייה מקומית, `mkdir`, התקדמות א-סינכרונית ורישום אוטומטי**, חיפוש טקסט מלא מיידי בכל השיחות (SQLite FTS5), ייצוא ל-Markdown, סקירת Diff בלשונית **שינויים** (`Changes`), פקודת `git status` מהירה עם מטמון לצד `Commit & Push` מקורי וניהול ענפי **Git**. רשימת השיחות ובועות הצ'אט מציגות אוטומטית **תגי סטטוס חיים של GitHub PR וחלונות פרטים**, לצד פקודות `/slash`, מדריך טיפים ומחוות ולוחות בריאות MCP ומיומנויות.

**סמן חוצה-מכשירים ואביזרי חומרה**: מנוע Follow-Me מתאם בחוכמה סשנים פעילים בין שולחן העבודה לנייד. אינטגרציית החומרה דרך `integrations/yoooclaw/` מאפשרת לכפתורי Push-to-Talk לבישים להזריק דיבור ישירות לסשן הפעיל.

</details>

## 📊 Multigravity: יישומוני מעקב מכסות ל־Google Antigravity ב־iOS ו־Android (5 שעות ושבועי)

Multigravity כולל **יישומונים מקוריים למסך הבית ולמסך הנעילה** ב־**iOS** (`WidgetKit`: מסך נעילה, StandBy, iPad, CarPlay ו־Apple Watch) וב־**Android**:

- **מעקב חי אחר מכסת 5 שעות ומכסה שבועית:** צפו באחוזים הנותרים של Gemini ו־Claude, בספירה לאחור לאיפוס ובקצב הצריכה בלי לפתוח את האפליקציה.
- **התראות יזומות:** קבלו התראות דחיפה בעברית על מכסה נמוכה (`≤20%` / `≤5%`) ועל איפוס מוקדם.
- **תפיסה מקומית תחילה:** בשימוש רגיל, שער `mgy` מתחבר ישירות ל־Antigravity במחשב שלכם דרך LAN, Tailscale, IPv6 או ממסר מוצפן מקצה לקצה (`mgy-e2ee-v1`) ללא כניסה לחשבון Google בטלפון. [מדריך יישומוני מכסות](https://multigravity.app/he-quota-widget.html) · [אבטחה ו־E2EE](https://multigravity.app/he-security.html)

## 🔔 Multigravity: אישורי מסך נעילה ו־Dynamic Island + ניטור Google Antigravity `/swarm`

עקבו אחר משימות מרובות־סוכנים `/swarm` של Google Antigravity ואשרו פקודות מסוף מ־**iPhone, iPad, Apple Watch ו־Android** ללא שולחן עבודה מרוחק (VNC/RDP) או SSH/tmux:

- **אישור בהקשה אחת ממסך הנעילה, Dynamic Island ו־Apple Watch:** התראות APNs/FCM מגיעות גם כשהאפליקציה ברקע — בדקו את הפקודה וה־diff ואשרו או דחו בלי ניתוקים.
- **תצוגת `/swarm` מקורית (תצוגה מפוצלת ב־iPad):** עקבו אחר המתאם, סטטוס כל סוכן מקבילי ותגי המודלים בפועל, והיכנסו לכל שיחה בהקשה אחת.
- **עבודה רציפה מרחוק:** Host Sleep Guard מונע שינה של המחשב בזמן משימות פעילות, וממסר `mgy-e2ee-v1` שומר על חיבור יציב במעבר בין Wi-Fi לסלולר. [מדריך `/swarm` ואישורים](https://multigravity.app/he-swarm-mobile.html) · [האפליקציה הרשמית מול Multigravity](https://multigravity.app/he-mobile-guide.html)

## ❓ שאלות נפוצות (FAQ)

**האם אפשר לכבות את המחשב?**

גישה לסביבה המקומית דורשת מחשב מארח מחובר. Google Remote Agents יכולים להמשיך בענן כשהמחשב כבוי. Google Remote Control מתחבר למחשב פעיל באמצעות WebRTC מוצפן ישירות או דרך ממסר. [Remote Control](https://antigravity.google/docs/remote-control/)

**האם צריך להיכנס לחשבון Google בטלפון?**

מצמדים את המכשיר לשער הפרטי. אפשרות החלפת החשבונות עשויה לקרוא פרטי זיהוי מקומיים של OAuth, לפנות ל־Google לרענון ולהפעיל מחדש את Antigravity. ספק המודל הנבחר עשוי לעבד את הבקשות.

אם ההתראות פעילות, הממסר מעבד את התוכן לזמן קצר לפני המסירה דרך Apple או Google. הסתרה מחמירה כבויה כברירת מחדל. אפשר להגדיר <code dir="ltr">MGY_PUSH_REDACT=1</code> או לכבות התראות. שירותי AI חיצוניים ו־Webhooks מקבלים נתונים בהתאם להגדרות. [אבטחה](SECURITY.md) · [פרטיות](PRIVACY.md)

**למה העלאת קובץ של 100 MiB נכשלת מחוץ לבית?**

בחיבור ישיר מגבלת ברירת המחדל היא 200 MiB לקובץ וניתן לשנותה. דרך ממסר חלה המגבלה הנמוכה מבין 64 MiB והערך שהוגדר. היישום, סוג הקובץ והשירות המקבל עשויים להוסיף מגבלות.

**באיזו גרסה כדאי להשתמש?**

לשימוש יומיומי מומלצת הגרסה היציבה. רשימת קובצי הבדיקה מופיעה בדף Beta. ב־iOS מומלץ להשתמש ב־TestFlight. הזמינות תלויה בקבוצת הבדיקה. [גרסה יציבה](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · חתימה עצמית אפשרית רק אם `*-unsigned.ipa` מופיע ב־Assets בדף Beta. גרסאות בחתימה עצמית אינן מקבלות התראות APNs רשמיות או עדכונים מרחוק לפעילויות בזמן אמת.
- **Android** · גרסת Google Play מתעדכנת דרך החנות ומשתמשת בבורר המערכת ובהתראות FCM רגילות. גרסת Direct כוללת עדכון ובורר תמונות בתוך האפליקציה ושירות חזית dataSync. קובץ Beta APK שייך ל־Direct. החבילות נפרדות. עדכון במקום דורש ערוץ זהה, חתימה תואמת וקוד גרסה מתאים. לגרסת Direct v1.2.6 ולגרסאות ישנות יותר חתימה שונה. יש לגבות לפני הסרה והתקנה מחדש פעם אחת.
- **Beta** · החימום המוקדם לחלון של חמש שעות כבוי כברירת מחדל. הפעלתו שולחת בקשה שעשויה לצרוך מכסה.

## Google Antigravity Mobile ו־Remote Control הרשמי מול Multigravity

ההשוואה עוסקת באפליקציות המותקנות במכשיר. הגישה תלויה גם ברשת, באזור החנות ובמדיניות הארגון. · 2026-12-26

| יכולת | Google Antigravity Mobile (רשמי) | Multigravity (חינמי · MIT מקורי) |
| :--- | :--- | :--- |
| **פלטפורמות ומערכות** | iOS / iPadOS 26+ · Android 14+ (טלפונים, מתקפלים וטאבלטים; שפת המכשיר) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 שפות) |
| **שליטה מרחוק ואישורים** | אישורים, מענה מהתראות Android, השוואת קוד, תצוגת localhost, הכתבה ו־Swarm; Remote Agents בענן גם כשהמחשב כבוי | אישור בנגיעה ממסך הנעילה ומ־Dynamic Island (APNs / FCM), Apple Watch, השוואת קוד, localhost ו־`/swarm` Hive |
| **מכסות וכלים מקומיים** | [סקירת Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | יישומוני מכסת 5 שעות/שבועית (מכסה פעילה מקומית, נוספות לפי דרישה, החלפה אוטומטית כבויה כברירת מחדל), שליחה מתוזמנת, PTY, Git Commit / Push ושיחה קולית |
| **חיבור ואזורים** | Google Cloud / WebRTC מוצפן; הגבלות באזור הכלכלי האירופי, בריטניה ושווייץ; ללא Gemini Enterprise | שער `mgy` מקומי דרך LAN, Tailscale, IPv6 או ממסר `mgy-e2ee-v1` / אירוח עצמי; זמין באירופה, בריטניה, שווייץ ו־Enterprise ([השוואה מלאה](https://multigravity.app/he-mobile-guide.html)) |

האפליקציות של Google מוגבלות באזור הכלכלי האירופי, בבריטניה ובשווייץ. אין תמיכה בנייד ב־Gemini Enterprise. חשבונות Gemini Team ו־Workspace זכאים בחיוב לפי שימוש עשויים להזדקק לאישור מנהל. לאתר תנאים נפרדים. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ פקודות CLI והגדרות

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[גרסה יציבה · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [התקנה ופתרון בעיות](docs/installation_and_testing_guide_he.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

בהתקנה עצמאית <code dir="ltr">mgy update</code> מחפש גרסה יציבה חדשה יותר ו־<code dir="ltr">mgy update --beta</code> גרסת בדיקה. אין חזרה אוטומטית לגרסה ישנה. יש להמתין לגרסה היציבה הבאה או לגבות ולבדוק תאימות לפני חזרה ידנית. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew upgrade mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget upgrade GHSaiMo.Multigravity</code>.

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
<summary>🏛️ סקירת ארכיטקטורה</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

הממסר הרגיל אינו דורש הגדרה ידנית של cloudflared. תוכנת ההתקנה עשויה להוריד אותו לגיבוי.

```bash
mgy service install  # רישום שירות רקע מקורי בהפעלה אוטומטית (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # בדיקת מצב השירות והלוגים (תומך ב-start / stop / restart / logs -f / uninstall)
mgy pair             # יצירת קוד QR חדש לצימוד (תומך ב--copy / -uri / -hub לקוד Hub בן 6 תווים)
mgy hub              # הפעלת Hub מרובה מארחים (סורק אוטומטית מארחי mgy ב-LAN; תומך ב--headless)
mgy hub pair <name>  # צימוד מארח mgy שאותר ב-LAN באמצעות קוד אימות בן 6 תווים
mgy cockpit          # הגדרת שירות הדיווח Cockpit ואסימון הגישה
mgy cloudflare       # הגדרת מנהרת Cloudflare (קיצור: mgy cf)
mgy list             # הצגת רשימת המכשירים המצומדים
mgy help             # הצגת רשימת הפקודות המלאה ואפשרויות ההפעלה
```

**נתיב הגדרות ברירת מחדל**: <code dir="ltr">~/.multigravity/.env</code> (מעביר אוטומטית את הנתיב הישן `~/.antigravity-mobile/`).

**תיעוד מתקדם**: עיינו ב-[מרכז התיעוד](docs/README.md) — כולל [מדריך שילוב ופתרון תקלות ל-Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md), [מדריך שרת Relay באירוח עצמי (BYO-Relay)](docs/self_hosted_relay_guide_en.md), [מדריך IPv6 Direct](docs/ipv6_direct_guide_en.md), [מדריך Hub מרובה מארחים](docs/hub_guide_en.md), [מדריך התקנה ותפעול](docs/installation_and_testing_guide_he.md), [מדריך בניית iOS מקומית](docs/ios_build_guide_en.md) ו-[הערות אינטגרציית RPC של `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>הסרה</summary>

> **הסרה** · להסרת שירות ההפעלה האוטומטית בלבד מריצים <code dir="ltr">mgy service uninstall</code>. עוצרים בנפרד תהליכים בחזית. כברירת מחדל התסריטים מוחקים הגדרות וצימודים ועלולים לעצור מנהרות cloudflared אחרות. מורידים ובודקים את התסריט לפני ההפעלה. הדוגמאות שומרות גם את ההגדרות וגם את cloudflared. בהתקנת Homebrew משתמשים ב־<code dir="ltr">brew uninstall mgy</code>, ובהתקנת WinGet ב־<code dir="ltr">winget uninstall GHSaiMo.Multigravity</code>.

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

## בנייה מהמקור ותרומה לפרויקט

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [אבטחה](SECURITY.md) · [פרטיות](PRIVACY.md)

משתמשים בגרסת Go מתאימה או בבחירה אוטומטית. הפקודה <code dir="ltr">make test</code> בודקת את cmd ואת internal, והפקודה <code dir="ltr">go test ./...</code> כוללת גם את web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [ערכת מדיה](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 אקוסיסטם הקהילה

לצד שער ה-CLI הרשמי והקל `mgy`, מפתחים מהקהילה בנו כלי עזר עצמאיים בקוד פתוח על גבי [חוזה CLI v1 `--json` הרשמי](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (מאת [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [הצגה #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  לקוח גרפי קל עם מגש מערכת עבור שער `mgy` הרשמי (Tauri v2 + Rust + React). עושה שימוש מלא בקובץ הבינארי הרשמי `mgy` ובתיקיית הנתונים `~/.multigravity` מבלי לשנות את ליבת השער. תומך בפעולה רציפה במגש המערכת (עם שחרור אוטומטי של WebView בעת סגירת החלון), ניהול תהליכים ללא חלון מסוף ומניעת תהליכים יתומים, השתלטות בלחיצה אחת על מופעים חיצוניים או שירותי רקע, צימוד QR ברזולוציה גבוהה עם חיווי בזמן אמת, ביטול גישה למכשירים מקוונים/לא מקוונים, יומנים חיים מושחרים, עריכה חזותית של `.env` לפי רשימת היתרים, הורדת `mgy` בלחיצה אחת (מאומתת SHA-256), האצת פרוקסי/מראות ולוקליזציה מלאה של הממשק ומגש המערכת ב-**20 שפות** בהתאמה ל-`mgy` (כולל פריסת RTL לעברית וערבית). זמין בחבילות מוכנות ל-**Windows (x64)** (התקנה וגרסה ניידת), **macOS (Apple Silicon)** (`.dmg`) ו-**Linux (x64)** (`.deb` ו-`.AppImage`).

> ℹ️ הפרויקטים המפורטים כאן מתוחזקים באופן עצמאי על ידי תורמים מהקהילה ואינם תוצרי שחרור רשמיים של מאגר זה. לדיווח על תקלות או הצעות לשיפור, אנא פתחו Issue ישירות במאגר הפרויקט הרלוונטי.

---

<a id="telegram-group"></a>
## 💬 קהילה ומשוב

### ✈️ קבוצת Telegram (גלובלית)

הצטרפו לקבוצת ה-Telegram הרשמית שלנו **[t.me/mgyapp](https://t.me/mgyapp)** לדיווחי באגים, בקשות לתכונות חדשות, דיונים ועדכוני גרסאות!

<a id="wechat-group"></a>
### 💬 קבוצת משתמשי WeChat

סרקו תחילה את קוד ה-QR הראשי למטה ב-WeChat כדי להוסיף כחבר, וציינו **`mgy`** בהערת בקשת החברות כדי לקבל הזמנה אל **קבוצת משתמשי WeChat של mgy**. אם לא ניתן להוסיף חשבון זה, פתחו את קוד ה-QR החלופי למטה:

<p align="center">
  <img src="images/wechat_group.jpg" alt="קוד QR לקבוצת משתמשי WeChat של Multigravity (ציינו mgy להצטרפות לקבוצה)" width="260" />
</p>

<details>
  <summary>לא מצליחים להוסיף? הצגת קוד QR חלופי ב-WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="קוד QR חלופי ב-WeChat עבור Multigravity (ציינו mgy להצטרפות לקבוצה)" width="260" /><br/>
    <sub>אם לא ניתן להוסיף את החשבון למעלה, סרקו קוד QR חלופי זה וציינו <b>mgy</b> בהערת הבקשה.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ תמיכה וחסות

**Multigravity** חינמי לחלוטין, בקוד פתוח, ללא פרסומות וללא חומות תשלום על תכונות ליבה. אם הוא חוסך לכם זמן בעבודה היומיומית, תוכלו להזמין את המפתח לקפה ב-**Ko-fi** (PayPal / Visa / Mastercard עם 0% עמלת פלטפורמה) או ב-**Afdian** (WeChat Pay / Alipay) — כל התמיכה מופנית ישירות לכיסוי עלויות התשתית השוטפות:

🌐 **מערך שרתי ה-Relay הרב-אזורי הגלובלי באפס ידיעה (`mgy-relay`)** ותעבורת VPS

🔔 **ממסר התראות APNs**, תשתית Cloudflare ואחסון הדומיין של האתר הרשמי

🍎 **חברות שנתית ב-Apple Developer Program** (להפצה רשמית ב-App Store וב-TestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="תמכו ב-Multigravity דרך Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="תמכו ב-Multigravity דרך Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 תודות

המסע של Multigravity מהרעיון הראשוני ועד לאפליקציה נלווית מלאה חוצת-פלטפורמות לא היה מתאפשר ללא ההשראה, תמיכת הקהילה והתרומות של השותפים הבאים:

- **[@k7airos](https://github.com/k7airos) (Akang · מייסד קהילת Zaozao Jishi / 早早集市)**: תודה על הקמת וטיפוח הקהילה שבה נולד הניצוץ הראשון של Multigravity בספטמבר 2026 — החל מאב-הטיפוס הראשון והשחרור הפתוח הראשוני ועד לבדיקות השטח המוקדמות ודיוני הרשתות. Akang גם תרם את ה-Pull Request הקהילתי הראשון במאגר זה ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)), שתיקן מעבר חיבור בין רשת סלולרית ל-Tailscale/VPN ב-iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: תומך ובודק ליבה מוקדם שתרם רעיונות תכנון מרכזיים להצפנת E2EE בהתראות Push ולרכזת צבירת המארחים (`mgy hub`), לצד ביקורות עומק על ארכיטקטורת ה-Hub וגבולות האבטחה שלה ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: תומך ושותף בנייה מרכזי מהשלבים הראשונים (תורם ברציפות מאז PR [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2)), שסיפק שורה של חקירות עומק לתקלות חוצות-פלטפורמות מהשימוש היומיומי ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) והוביל שיפורי יציבות ויכולות מרכזיים — כולל פתרון איטיות ההקלדה בשיחות ארוכות ב-iOS, שדרוג Post-Compact Rehydration עם סינון היקף לפי פרויקט, מציג ומתג לקריאה בלבד עבור Lifecycle Hooks, וכן סנכרון הרשאות התראות ב-iOS וטיפול בכרטיסי זומבי של Live Activity ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4), [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100), [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220), [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222), [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235) ועוד).
- **[@iamtmac](https://github.com/iamtmac) (39)**: תומך ובודק ליבה מוקדם שסייע באיתור מקרי קצה מהשטח כבר בנובמבר 2026 — תיקן את קריסת לשונית התוספים במובייל והוסיף תמיכה באינדקס חשבונות SQLite של Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5), [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — ובהמשך חיזק את אמינות הליבה בשרת סביב מרוצי נתונים ב-Hub והגירת IP של צמתים, מיון בדיקות Relay, עקביות מטמון לוח המכסות, זיהוי מופעים מתים ב-Inspector ורוטציית יומנים ב-Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: תורם ליבה בקוד פתוח שביצע שיפורים נרחבים לאורך כל הסטאק, ובעיקר ליטש את **חוויית המשתמש ופרטי האינטראקציה בממשק ה-iOS** — כולל עורך המסך המלא במקום באפקט זכוכית חלבית, אזכורי `@` מודעי סמן, הגנה מעצירה שגויה לאחר שליחה, תיקוני גלילה לתחתית, דריסת הרשאות לכל שיחה, תרגום עצל של שלבים וחשיבה בעת פתיחה, מחוות החלקה ב-120Hz לחשיפת חותמות זמן ומשך תשובת ה-AI, סידור שיחות בגרירה ושחרור, תאימות ל-iOS 18+, אופטימיזציות רינדור ל-`@Observable` והתאמת פרמטרים לבנייה בחתימה עצמית — תוך תרומה משמעותית גם למנוע הטיוטות המסונכרנות Roaming Drafts, לתמיכה ב-API מותאם אישית ב-AI Assist, ללוקליזציית Desktop/Web ולחיזוק המקביליות, האבטחה והביצועים של שער ה-Go.

אנו מודים מקרב לב גם **[לכל תורמי הקוד הפתוח](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** שהגישו Pull Requests, דיווחו על באגים, שיפרו תיעוד ותרגומים או שיתפו משוב בקהילה — כל תרומה הופכת את Multigravity לטובה יותר.

---

## 📄 רישיון

פרויקט זה מופץ תחת [רישיון MIT](LICENSE). נשמח לקבל דיווחים (Issues) ובקשות משיכה (Pull Requests)!
