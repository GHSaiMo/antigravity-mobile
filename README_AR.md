# Multigravity 📱✨

<p align="center">
  <a href="README.md">English</a> &nbsp;|&nbsp; <a href="README_ZH.md">简体中文</a> &nbsp;|&nbsp; <a href="README_ZH_HANT.md">繁體中文</a> &nbsp;|&nbsp; <a href="README_JA.md">日本語</a>
  <br />
  <sub><a href="README_TR.md">Türkçe</a> &nbsp;|&nbsp; <a href="README_VI.md">Tiếng Việt</a> &nbsp;|&nbsp; <a href="README_KO.md">한국어</a> &nbsp;|&nbsp; <a href="README_PT_BR.md">Português (BR)</a> &nbsp;|&nbsp; <a href="README_RU.md">Русский</a> &nbsp;|&nbsp; <a href="README_ES.md">Español</a> &nbsp;|&nbsp; <a href="README_DE.md">Deutsch</a> &nbsp;|&nbsp; <a href="README_FR.md">Français</a> &nbsp;|&nbsp; <a href="README_ID.md">Bahasa Indonesia</a> &nbsp;|&nbsp; <a href="README_TH.md">ไทย</a> &nbsp;|&nbsp; <a href="README_IT.md">Italiano</a> &nbsp;|&nbsp; <a href="README_PL.md">Polski</a> &nbsp;|&nbsp; <b>العربية</b> &nbsp;|&nbsp; <a href="README_UK.md">Українська</a> &nbsp;|&nbsp; <a href="README_HE.md">עברית</a> &nbsp;|&nbsp; <a href="README_MS.md">Bahasa Melayu</a></sub></p>

**تابع عملك في Antigravity حتى وأنت بعيد عن مكتبك.**

تطبيق Multigravity رفيق مستقل ومفتوح المصدر لـ Google Antigravity بترخيص MIT. راجع التغييرات على هاتفك ووافق على الأوامر من شاشة القفل أو Apple Watch وتابع حصة الساعات الخمس والحصة الأسبوعية عبر أداة الشاشة الرئيسية.

**iOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA**

[App Store](https://apps.apple.com/app/id6835508934) · [Google Play](https://play.google.com/store/apps/details?id=com.ghsaimo.multigravity) · [Direct APK / الإصدار المستقر v1.4.0](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK) · [multigravity.app](https://multigravity.app/ar.html) · [حقيبة الإعلام](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md)

> ليس لديك جهاز مضيف بعد؟ جرّب وضع العرض دون اتصال في تطبيق الهاتف.

<p align="center">
  <img src="images/ar/hero.jpg" alt="Multigravity — المرافق الأصلي على الجوال لتطبيق Google Antigravity" width="760" />
</p>

## ⚡ البدء السريع

**١.** أبقِ الكمبيوتر أو الخادم متصلاً بالشبكة وافتح تطبيق Antigravity المكتبي وسجّل الدخول. على جهاز دون واجهة رسومية شغّل خادم CLI. لا يكفي فتح واجهة `agy` التفاعلية وحدها. [Antigravity CLI](docs/agy_cli_guide_en.md)

**٢.** اختر طريقة تثبيت واحدة واترك `mgy` يعمل في الواجهة الأمامية. إن كانت الخدمة تعمل بالفعل فانتقل إلى الاقتران.

- **اطلب من AI الحاسوب التثبيت (موصى به)** · Antigravity / Claude Code / Cursor / Codex · [install.md](https://multigravity.app/install.md) / [SKILL.md](skills/multigravity-setup/SKILL.md)

```text
اقرأ https://multigravity.app/install.md وثبّت Multigravity (mgy) كخدمة خلفية على هذا الجهاز، ثم اعرض لي رمز QR أو رابط الإقران.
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

- اختياري · macOS / Linux (Homebrew)　<code dir="ltr">brew install GHSaiMo/tap/mgy</code>
- اختياري · Windows x64 (WinGet)　<code dir="ltr">winget install GHSaiMo.Multigravity</code>

**٣.** امسح رمز QR بالتطبيق أو افتح عنوان البوابة في المتصفح. يظهر الرمز عند التشغيل الأول في الواجهة الأمامية إذا لم يقترن أي جهاز. إن انتهت صلاحيته أو لم يظهر أو كانت الخدمة تعمل، تحقّق من <code dir="ltr">mgy service status</code> ثم شغّل <code dir="ltr">mgy pair</code> على المضيف.

افتح محادثة على المضيف المطلوب. إن كانت القائمة فارغة فتحقّق من مساحة العمل والحساب والاتصال. الرمز صالح افتراضيًا لمرة واحدة خلال 5 دقائق. احتفظ بالرمز والرابط لنفسك.

> لا يتطلب الاقتران إدخال كلمة مرور Google على الهاتف. الجلسات عبر خادم الترحيل مشفّرة من طرف إلى طرف بين جهازك وبوابتك. [الأمان](SECURITY.md) · [الخصوصية](PRIVACY.md)

## ✨ المزايا الرئيسية

يتصل Multigravity بمساحة عملك عبر LAN أو Tailscale أو IPv6 أو خادم ترحيل يمكنك استضافته. يوفّر طرفية PTY وGit Commit / Push وصوتًا متزامنًا في الاتجاهين وDynamic Island. تدعم الواجهة والإشعارات 20 لغة.

https://github.com/user-attachments/assets/8d38aa78-db70-48a4-b91d-fa2391a11a34

<details>
<summary>لقطات الشاشة</summary>

<table>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_01_home_apns.jpg" alt="نظرة عامة موحّدة وإشعارات APNs أصلية" /><br/><b>نظرة عامة وإشعارات APNs</b><br/><sub>تنبيهات موافقة APNs أصلية، شارات الحالة، مهام الخلفية وشريط حصة 5h</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_02_island_widget.jpg" alt="Dynamic Island وأدوات الشاشة الرئيسية" /><br/><b>Dynamic Island والأدوات</b><br/><sub>عرض مدمج للحالة في Dynamic Island مع أداة 4×4 للحصص والمحادثات النشطة</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_03_island_approval.jpg" alt="الموافقة الفورية من Dynamic Island" /><br/><b>موافقة Dynamic Island</b><br/><sub>اضغط مطولاً للتوسيع واختر سماح أو رفض للأوامر الحساسة بعيداً عن المكتب</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_04_lockscreen_live.jpg" alt="Live Activity على شاشة القفل مع APNs" /><br/><b>Live Activity على شاشة القفل</b><br/><sub>تتبّع لحظي للخطوات وأزرار سماح ورفض تفاعلية مقترنة بإشعارات APNs</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_05_quota_accounts.jpg" alt="الحصص المباشرة ومبدّل الحسابات المتعددة" /><br/><b>الحسابات والحصص</b><br/><sub>مؤشرات استهلاك 5h والأسبوعي وتبديل سريع بين حسابات Ultra وPro وFree</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_06_token_history.jpg" alt="سجل Token وخريطة حرارية لـ 20 أسبوعاً" /><br/><b>سجل Token والإنفاق</b><br/><sub>خريطة نشاط لـ 20 أسبوعاً، معدل Cache Hit وتفصيل Gemini 4 Neon وOpus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_07_model_picker.jpg" alt="منتقي النماذج ثنائي الأعمدة Gemini 4 Neon" /><br/><b>منتقي النماذج ثنائي الأعمدة</b><br/><sub>اختيار سريع لـ Gemini 4 Neon (Extra/High) وOrchestrator وClaude Opus 5.5</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_08_cmd_approval.jpg" alt="بوابة الأمان للموافقة على أوامر الإنتاج الحساسة" /><br/><b>بوابة الموافقة الأمنية</b><br/><sub>ملخص فحص أولي للقراءة فقط ومعاينة دقيقة للأمر مع خيارات السماح والرفض</sub></td>
  </tr>
  <tr>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_09_swarm_hive.jpg" alt="مخطط خلية Swarm الأصلي" /><br/><b>خلية Swarm الأصلية</b><br/><sub>طوبولوجيا خلية <code>/teamwork</code> بمستوى سطح المكتب ورسوم النحل واللوحة المشتركة</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_10_plan_mermaid.jpg" alt="مراجعة الخطة ومخطط Mermaid والمتابعة" /><br/><b>مراجعة الخطة والمتابعة</b><br/><sub>مخططات Mermaid دون اتصال وخطة التنفيذ مع زر متابعة بنقرة واحدة</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_11_workflow_subagents.jpg" alt="الوكلاء الفرعيون المتوازون في مسارات العمل" /><br/><b>مسارات عمل متعددة الوكلاء</b><br/><sub>بطاقات حالة الوكلاء الفرعيين المتوازين وعدّادات الخطوات المباشرة والانتقال الفوري</sub></td>
    <td align="center" valign="top" width="25%"><img src="images/ar/screen_12_changes_diff.jpg" alt="تغييرات الجلسة ومراجعة Diff للشيفرة" /><br/><b>التغييرات وCode Diff</b><br/><sub>درج مدمج للملفات المعدّلة مع إحصاءات الأسطر وفروقات Diff المضمّنة</sub></td>
  </tr>
</table>

> لقطات الشاشة · Demo Mode · Antigravity 2.39.0

### 📱 دعم أصلي للهاتف القابل للطي iPhone Duo

مصمّم خصيصاً لجهاز **iPhone Duo** ونظام iOS 27.1+: تعتمد الشاشة الخارجية المدمجة الشريط العمودي الجانبي الأصلي وعنوان المحادثة المتوسّط؛ وعند فتحه بالكامل يتحول إلى مساحة عمل مزدوجة متناسبة بعرض شريط جانبي 342pt وشريط علوي موحّد؛ وفي **وضع Book بزاوية 90°** يحاذي الفاصل خط المفصلة الفعلي بدقة عبر `ReservedRegion (.division)`، بينما يحفظ `ChatSessionStore` البث النشط والمسودات وموضع التمرير بسلاسة تامة أثناء الطي والفتح والتدوير.

<p align="center">
  <img src="images/ar/duo_showcase.jpg" alt="Multigravity لجهاز iPhone Duo — الشريط العمودي للشاشة الخارجية ومساحة العمل المزدوجة المحاذية للمفصلة في وضع Book" width="760" />
</p>

<table>
  <tr>
    <td align="center" valign="top" width="33%"><img src="images/ar/duo_01_inner_workflow.jpg" alt="iPhone Duo مفتوح: مساحة عمل ثنائية الأجزاء مع الوكلاء الفرعيين المتوازين" /><br/><b>مفتوح · الوكلاء الفرعيون</b><br/><sub>شريط جانبي 342pt وشريط علوي موحّد: تابع الجلسات وحصة 5h بجانب الوكلاء المتوازين</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ar/duo_02_inner_mermaid.jpg" alt="iPhone Duo مفتوح: مخطط Mermaid دون اتصال وزر متابعة" /><br/><b>مفتوح · خطة Mermaid</b><br/><sub>استعرض مخططات Mermaid المعمارية الداكنة والمقاييس على الشاشة العريضة ثم انقر متابعة</sub></td>
    <td align="center" valign="top" width="33%"><img src="images/ar/duo_03_inner_step_plan.jpg" alt="iPhone Duo مفتوح: بطاقة خطة الخطوات ومؤقّت التركيز المباشر" /><br/><b>مفتوح · خطة الخطوات</b><br/><sub>قوائم خطوات لحظية بمستوى سطح المكتب مع مؤقّت التركيز ومهام الخلفية جنباً إلى جنب</sub></td>
  </tr>
</table>

</details>

<details>
<summary>مزايا أخرى</summary>

**منصة إطلاق محادثة جديدة بحالتين ومزامنة النماذج لكل حساب**: بدّل بسلاسة بين وضع التركيز المدمج ووضع الاستكشاف الموسّع مع أوامر slash المثبتة وقوالب المطالبات ومشغّلات مسارات العمل والاختصارات المتزامنة بين الأجهزة؛ مع مزامنة **تفضيلات النموذج الأساسي والثانوي لكل حساب** عبر أجهزتك.

**بطاقة خطة الخطوات بمستوى سطح المكتب، وKaTeX دون اتصال، ومحرر ملء الشاشة عند الطلب**: **بطاقات خطة الخطوات** الأصلية، وصفوف التقدّم القابلة للتوسيع `Working`، و**محرر ملء الشاشة عند الطلب دون فقدان المسودة**، و**أوضاع فرز المحادثات**، و**إيقاف التمرير التلقائي عند التمرير اليدوي**، و**مخطط الجولات الكامل، والتخزين المؤقت المحلي للنافذة الأخيرة** وفك ترميز مسارات تتجاوز 64 MiB؛ وتلوين نحوي لأكثر من 180 لغة، وشيفرة مضمّنة عالية التباين في الوضع الفاتح (`#D97706`)، وفروقات Diff على مستوى الكلمة، و**عرض معادلات KaTeX الرياضية دون اتصال (مع `mhchem` والخطوط المدمجة)**، وإصلاح Mermaid التلقائي، و**معاينة الصور عالية الدقة بمستويين**، و**بطاقات معاينة HTML تفاعلية**، ودعم **MCP Apps (`ui://`) / Generative UI** المتكيّف مع السمة، ومعاينة PDF بالتحميل الكسول.

**بطاقات القرار التفاعلية، وصلاحيات كل محادثة، ومعاينة Diff عالية المخاطر**: دعم كامل لأداة `ask_question` بالاختيار الفردي و**المتعدد**، وموافقات الأوامر الحساسة مع ترويسة ملخص ومعاينة Diff قابلة للطي، و**تثبيت الموافقات في Agent Inbox**، وتراخيص الكتابة محددة النطاق، و**تخصيص وضع الصلاحيات لكل محادثة** (`Review` / `Auto` / `Turbo` بالتبديل الدوري أو المنتقي المنزلق)، وإلغاء صلاحيات الإضافات، وتفويض مساحات العمل غير الموثوقة بنقرة واحدة.

**اعتماد الخطط، ودرج `/btw` المتفرّع، والأوامر المتعددة، والأرشفة**: تنفيذ الخطط بنقرة واحدة عبر زر **متابعة** (`Proceed`)، و**أرشفة المحادثات**، والتفريع عبر Fork/Worktree، والتراجع عن التعديلات، وإرسال **عدة أوامر `/slash` مرتّبة** في رسالة واحدة؛ مع **درج الفروع الجانبية `/btw` المُعاد تصميمه ببنية شجرية** وإدراج فوري في المحادثة الرئيسية، وشارات `/skill` القابلة للمعاينة بنقرة.

**دورة حياة مسارات العمل الديناميكية (`run_workflow`)**: بدء سريع من القوالب المدمجة؛ اعتراض نصوص تنسيق Python ببطاقات موافقة أمنية؛ عرض مباشر لخطوط المراحل، وشبكات مجمّعة للوكلاء الفرعيين المتوازين تُظهر **النموذج الفعلي قيد التشغيل** لكل وكيل، وسجلات الطرفية ومخرجات JSON المنظمة. انقر على شريط حالة أي وكيل فرعي نشط للانتقال مباشرةً إلى تفاصيله.

**لوحة Swarm والطرفية المباشرة**: لوحة تعاون Swarm (`/swarm`) بمستوى سطح المكتب مع التصفح بالصفحات، و**قوائم Markdown المتداخلة وزر التمرير العائم للأسفل**، و**تثبيت جلسات Swarm النشطة في الأعلى مع شارات النحل المتحركة**؛ وبث WebSocket أصلي لطرفية PTY، وتبديل خوادم MCP ديناميكياً، وإدارة كاملة لذكريات الوكيل (Agent Memories CRUD)، وأدوات التحكم في وكيل المتصفح الفرعي.

**الأتمتة المتوافقة مع سطح المكتب ومركز المهام العام**: أنشئ المهام المؤتمتة على جميع المنصات عبر **الإنشاء بمطالبة** أو محرر cron (مع طي فقاعات مطالبات المهام المجدولة افتراضياً وتوسيعها بالنقر، ونسخة فحص محلي دون اتصال، وزر **تشغيل الآن**)؛ وراقب مهام الخلفية العامة مع متابعة سجلات الطرفية لحظياً.

**مكالمات صوتية لحظية، وإملاء، وقراءة صوتية**: دعم بروتوكول الصوت اللحظي ثنائي الاتجاه (Full-Duplex) لـ Antigravity على جميع المنصات (مع إلغاء صدى صوتي عتادي AEC على iOS)؛ وإملاء صوتي متدفق، وقراءة صوتية للردود، وترجمة نصية مباشرة، ومقاطعة طبيعية أثناء الحديث، والتحكم في سرعة التشغيل.

**تفصيل السياق اللحظي، وملخص Token، ومعدل التدفق**: يعرض الشريط العلوي للمحادثة حلقات استخدام السياق لحظياً، و**فحص توزيع السياق (Context Breakdown) مع قفز مباشر إلى أكثر 3 خطوات استهلاكاً**، وملخص Token للجلسة، وتنبيهات حد الضغط ومعدلات `TTFT / TPS`، مع بطاقات إنقاذ تلقائية لأمر `/compact` بنقرة واحدة عند الاقتراب من الحد.

**أدوات كاملة للحصص والمحادثات النشطة + Live Activity في CarPlay (iOS)**: حزمة WidgetKit كاملة تشمل `QuotaStatusWidget` (`Inline` / `Circular` / `Rectangular` / `Small`–`ExtraLarge`) إلى جانب **`AgentStatusWidget` (المحادثات النشطة `Small`–`Large`)** على iPhone وiPad وStandBy وأدوات iOS 26 CarPlay وسطح مكتب macOS — لعرض أرصدة 5h/7d اللحظية والعد التنازلي لإعادة التعيين والتحديث بنقرة وحالة الجلسات المتعددة؛ كما تعرض لوحة CarPlay وحزمة Apple Watch الذكية خطوات التنفيذ الحية عالية التباين وتنبيهات الموافقة.

**إدارة الشيفرة ومساحات العمل**: تصفية فورية للمشاريع والمحادثات من القائمة الرئيسية، وإنشاء مساحات عمل محلية، و**استنساخ مستودعات GitHub بتصميم محدّث مع منتقي مجلد محلي وأمر `mkdir` وتقدّم غير متزامن وتسجيل تلقائي**، وبحث نصي شامل وفوري عبر جميع المحادثات (SQLite FTS5)، وتصدير Markdown، ومراجعة Diff في **التغييرات** (`Changes`)، و`git status` سريع مع ذاكرة مؤقتة بالإضافة إلى `Commit & Push` أصلي وإدارة فروع **Branch** في **Git**. كما تعرض قائمة المحادثات وفقاعات الدردشة تلقائياً **شارات حالة GitHub PR اللحظية ونوافذ تفاصيلها**، إلى جانب أوامر `/slash` ودليل التلميحات والإيماءات ولوحات حالة MCP والمهارات.

**مؤشر عابر للأجهزة وملحقات عتادية**: ينسّق محرك Follow-Me الجلسات النشطة بذكاء بين سطح المكتب والجوال. كما يتيح التكامل العتادي عبر `integrations/yoooclaw/` للأزرار القابلة للارتداء (Push-to-Talk) حقن الصوت مباشرةً في الجلسة النشطة.

</details>

## 📊 Multigravity: أدوات تتبع حصص Google Antigravity لنظامي iOS و Android (5 ساعات وأسبوعيًا)

يوفر Multigravity **أدوات أصلية للشاشة الرئيسية وشاشة القفل** على **iOS** (`WidgetKit`: شاشة القفل و StandBy و iPad و CarPlay وواجهات Apple Watch) و **Android**:

- **متابعة مباشرة لحصة 5 ساعات والحصة الأسبوعية:** راقب النسبة المتبقية لـ Gemini و Claude مع عدّاد تنازلي لإعادة التعيين ومؤشر وتيرة الاستهلاك دون فتح التطبيق.
- **تنبيهات استباقية:** استلم إشعارات فورية باللغة العربية عند انخفاض الحصة (`≤20%` / `≤5%`) أو عند إعادة التعيين المبكر.
- **بنية محلية أولاً:** في الاستخدام الافتراضي تتصل بوابة `mgy` مباشرة بنسخة Antigravity على جهازك عبر LAN أو Tailscale أو IPv6 أو مرحّل مشفّر طرفاً لطرف (`mgy-e2ee-v1`) دون الحاجة لتسجيل الدخول إلى Google على الهاتف. [دليل أدوات الحصص](https://multigravity.app/ar-quota-widget.html) · [الأمان والتشفير E2EE](https://multigravity.app/ar-security.html)

## 🔔 Multigravity: موافقات شاشة القفل و Dynamic Island ومراقبة Google Antigravity `/swarm`

راقب مهام الوكلاء المتعددين `/swarm` في Google Antigravity ووافق على أوامر الطرفية من **iPhone و iPad و Apple Watch و Android** دون الحاجة لسطح مكتب بعيد (VNC/RDP) أو SSH/tmux:

- **موافقة بنقرة واحدة من شاشة القفل و Dynamic Island و Apple Watch:** تصل إشعارات APNs/FCM فوراً حتى في الخلفية؛ راجع الأمر والفروقات البرمجية ووافق أو ارفض دون انقطاع الجلسة.
- **واجهة `/swarm` الأصلية (عرض ثنائي الألواح على iPad):** اعرض حالة المنسّق وجميع الوكلاء المتوازين وأسماء النماذج الفعلية وانتقل مباشرة إلى محادثة أي وكيل.
- **استمرارية الاتصال عن بُعد:** يمنع Host Sleep Guard سكون الحاسوب أثناء تشغيل المهام، ويحافظ مرحّل `mgy-e2ee-v1` على استقرار الاتصال بين Wi-Fi وبيانات الجوال. [دليل `/swarm` والموافقات](https://multigravity.app/ar-swarm-mobile.html) · [مقارنة التطبيق الرسمي مع Multigravity](https://multigravity.app/ar-mobile-guide.html)

## ❓ الأسئلة الشائعة (FAQ)

**هل يمكنني إيقاف تشغيل الكمبيوتر؟**

تتطلب مساحة العمل المحلية مضيفًا متصلاً. يمكن لـ Google Remote Agents مواصلة العمل في السحابة مع إيقاف الكمبيوتر. يتصل Google Remote Control بمضيف متصل عبر WebRTC مشفّر مباشرة أو عبر خادم ترحيل. [Remote Control](https://antigravity.google/docs/remote-control/)

**هل يجب تسجيل الدخول إلى Google على الهاتف؟**

اقترن ببوابتك الخاصة. قد يقرأ تبديل الحسابات الاختياري بيانات اعتماد OAuth المحلية ويتصل بـ Google لتجديدها ويعيد تشغيل Antigravity. قد يعالج مزوّد النموذج المختار الطلبات.

عند تفعيل الإشعارات يعالج خادم الترحيل المحتوى لفترة وجيزة قبل تسليمه عبر Apple أو Google. الإخفاء الصارم معطّل افتراضيًا. اضبط <code dir="ltr">MGY_PUSH_REDACT=1</code> أو عطّل الإشعارات. تتلقى خدمات الذكاء الاصطناعي الخارجية وخطافات الويب البيانات وفق إعداداتك. [الأمان](SECURITY.md) · [الخصوصية](PRIVACY.md)

**لماذا يتعذر رفع ملف بحجم 100 MiB خارج المنزل؟**

الحد الافتراضي للاتصال المباشر هو 200 MiB لكل ملف ويمكن تعديله. عبر خادم الترحيل يُطبّق الحد الأصغر بين 64 MiB والقيمة المحددة. قد يفرض التطبيق أو نوع الملف أو الخدمة المستقبلة قيودًا إضافية.

**أي إصدار أستخدم؟**

استخدم الإصدار المستقر يوميًا. راجع صفحة Beta لمعرفة ملفات كل إصدار تجريبي. نوصي بـ TestFlight على iOS وتختلف الإصدارات المتاحة حسب المجموعة. [الإصدار المستقر](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [TestFlight](https://testflight.apple.com/join/YM7f4aSK)

- **iOS** · لا يتاح التوقيع الذاتي إلا إذا ظهر `*-unsigned.ipa` في قسم Assets بصفحة Beta. لا تتلقى هذه الإصدارات إشعارات APNs الرسمية أو تحديثات الأنشطة المباشرة عن بُعد.
- **Android** · تتحدث نسخة Google Play من المتجر وتستخدم منتقي النظام وإشعارات FCM القياسية. توفّر Direct تحديثات ومنتقي صور داخل التطبيق وخدمة dataSync في المقدمة. ينتمي ملف Beta APK إلى Direct. الحزمتان منفصلتان ويتطلب التحديث القناة نفسها وتوقيعًا متوافقًا ورمز إصدار مسموحًا. يختلف توقيع Direct v1.2.6 والإصدارات الأقدم. انسخ بياناتك احتياطيًا قبل إزالة التطبيق وإعادة تثبيته مرة واحدة.
- **Beta** · التهيئة المسبقة لنافذة الساعات الخمس معطلة افتراضيًا. تفعيلها يرسل طلبًا قد يستهلك جزءًا من الحصة.

## مقارنة Google Antigravity Mobile و Remote Control الرسمي مقابل Multigravity

تقارن هذه المعلومات التطبيقات الأصلية. يعتمد الوصول أيضًا على الشبكة ومنطقة المتجر وسياسة المؤسسة. · 2026-12-26

| الميزة | Google Antigravity Mobile (الرسمي) | Multigravity (مجاني · MIT أصلي) |
| :--- | :--- | :--- |
| **المنصات والأنظمة** | iOS / iPadOS 26+ · Android 14+ (هواتف وأجهزة قابلة للطي ولوحية؛ لغة الجهاز) | iOS 17+ · iPadOS 17+ · watchOS 11+ · Android 8.0+ · Web / PWA (20 لغة) |
| **التحكم عن بُعد والموافقات** | موافقات، رد من إشعارات Android، فروق الكود، معاينة localhost، إملاء وSwarm؛ Remote Agents سحابي مع إطفاء الحاسوب | موافقات بلمسة واحدة من شاشة القفل وDynamic Island (APNs / FCM)، وApple Watch، وفروق الكود، وlocalhost و`/swarm` Hive |
| **الحصص والأدوات المحلية** | [نظرة عامة Google](https://antigravity.google/docs/mobile/overview/) · [Workflows](https://antigravity.google/docs/mobile/workflows/) | أدوات حصص 5 ساعات/أسبوعية (الحساب النشط محليًا والاحتياطي عند الطلب والتبديل التلقائي معطّل افتراضيًا)، إرسال مجدول، PTY، وGit Commit / Push وصوت فوري |
| **الاتصال والمناطق** | Google Cloud / WebRTC مشفّر؛ قيود في المنطقة الاقتصادية الأوروبية والمملكة المتحدة وسويسرا؛ لا يدعم Gemini Enterprise | بوابة `mgy` محلية عبر LAN أو Tailscale أو IPv6 أو مرحّل `mgy-e2ee-v1` / ذاتي الاستضافة؛ يعمل في أوروبا وبريطانيا وسويسرا وEnterprise ([المقارنة الكاملة](https://multigravity.app/ar-mobile-guide.html)) |

تفرض Google قيودًا على تطبيقاتها الأصلية في المنطقة الاقتصادية الأوروبية والمملكة المتحدة وسويسرا. لا يتوفر Gemini Enterprise على الهاتف. قد تحتاج حسابات Gemini Team وحسابات Workspace المؤهلة بالدفع حسب الاستخدام إلى موافقة المشرف. للويب شروط منفصلة. [Google](https://antigravity.google/docs/mobile/overview/) · [Web](https://antigravity.google/docs/settings/)

## 🛠️ أوامر CLI والإعدادات

**macOS** · Apple Silicon / Intel / Universal　**Linux / NAS** · x86_64 / ARM64　**Windows** · x64

[الإصدار المستقر · checksums.txt](https://github.com/GHSaiMo/antigravity-mobile/releases/latest) · [التثبيت واستكشاف الأخطاء](docs/installation_and_testing_guide_ar.md) · [Beta](https://github.com/GHSaiMo/antigravity-mobile/releases/tag/beta) · [AI · mgy](skills/multigravity-setup/SKILL.md)

للتثبيت المستقل استخدم <code dir="ltr">mgy update</code> لإصدار مستقر أحدث و<code dir="ltr">mgy update --beta</code> لإصدار تجريبي. لا يعود إصدار Beta الأحدث تلقائيًا إلى إصدار أقدم. انتظر إصدارًا مستقرًا أحدث أو انسخ الإعدادات احتياطيًا وتحقق من التوافق قبل الرجوع يدويًا. استخدم <code dir="ltr">brew upgrade mgy</code> مع Homebrew أو <code dir="ltr">winget upgrade GHSaiMo.Multigravity</code> مع WinGet.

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
<summary>🏛️ نظرة عامة على المعمارية</summary>

```text
iOS / watchOS / Android / Web
  ↳ LAN · Tailscale · IPv6 · HTTPS
  ↳ Relay (mgy-e2ee-v1)
      → mgy → ConnectRPC → Antigravity
```

لا يحتاج الترحيل الافتراضي إلى إعداد cloudflared يدويًا. قد ينزّله برنامج التثبيت كخيار احتياطي.

```bash
mgy service install  # تسجيل خدمة خلفية تبدأ تلقائياً مع النظام (Windows Task Scheduler / macOS launchd / Linux systemd)
mgy service status   # فحص حالة الخدمة وسجلاتها (يدعم start / stop / restart / logs -f / uninstall)
mgy pair             # توليد رمز QR جديد للاقتران (يدعم -copy / -uri / -hub لرمز Hub من 6 خانات)
mgy hub              # تشغيل Hub لتجميع عدة مضيفين (يفحص تلقائياً مضيفي mgy في LAN؛ يدعم -headless)
mgy hub pair <name>  # اقتران مضيف mgy مكتشَف في LAN برمز تأكيد من 6 خانات
mgy cockpit          # تهيئة خدمة تقارير Cockpit ورمز الوصول الخاص بها
mgy cloudflare       # تهيئة نفق Cloudflare (الاختصار: mgy cf)
mgy list             # عرض قائمة الأجهزة المقترنة
mgy help             # عرض القائمة الكاملة للأوامر وخيارات التشغيل
```

**مسار الإعدادات الافتراضي**: <code dir="ltr">~/.multigravity/.env</code> (ينقل تلقائياً المسار القديم `~/.antigravity-mobile/`).

**التوثيق المتقدم**: تصفّح [مركز التوثيق](docs/README.md) — بما في ذلك [دليل تكامل واستكشاف أخطاء Antigravity CLI (`agy`)](docs/agy_cli_guide_en.md)، و[دليل خادم Relay المستضاف ذاتياً (BYO-Relay)](docs/self_hosted_relay_guide_en.md)، و[دليل IPv6 Direct](docs/ipv6_direct_guide_en.md)، و[دليل Hub متعدد المضيفين](docs/hub_guide_en.md)، و[دليل التثبيت والتشغيل](docs/installation_and_testing_guide_ar.md)، و[دليل بناء iOS المحلي](docs/ios_build_guide_en.md)، و[ملاحظات تكامل RPC لـ `language_server`](docs/ls_rpc_integration_notes.md).

</details>

<details>
<summary>إزالة التثبيت</summary>

> **إزالة التثبيت** · لإزالة خدمة بدء التشغيل فقط استخدم <code dir="ltr">mgy service uninstall</code> وأوقف عمليات المقدمة بشكل منفصل. تحذف البرامج النصية الإعدادات والاقترانات افتراضيًا وقد توقف أنفاق cloudflared أخرى. نزّل النص وراجعه أولاً. تُبقي الأمثلة على الإعدادات وcloudflared معًا. استخدم <code dir="ltr">brew uninstall mgy</code> مع Homebrew أو <code dir="ltr">winget uninstall GHSaiMo.Multigravity</code> مع WinGet.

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

## البناء من المصدر والمساهمة

[Go 1.26.9](go.mod) · [iOS / watchOS](docs/ios_build_guide_en.md) · [Android](android/docs/build_environment.md) · [RPC](docs/ls_rpc_integration_notes.md) · [CONTRIBUTING.md](CONTRIBUTING.md) · [الأمان](SECURITY.md) · [الخصوصية](PRIVACY.md)

استخدم أدوات Go المتوافقة أو فعّل الاختيار التلقائي. يختبر <code dir="ltr">make test</code> الحزمتين cmd وinternal ويشمل <code dir="ltr">go test ./...</code> أيضًا web.

```bash
make build
go test ./...
python3 scripts/check-docs.py
```

[@MultigravityApp](https://x.com/MultigravityApp) · [Telegram](https://t.me/mgyapp) · [حقيبة الإعلام](https://github.com/GHSaiMo/multigravity-media-kit/blob/main/README_EN.md) · [WeChat](#wechat-group) · [☕](#sponsor)

---

<a id="community-ecosystem"></a>
## 🧩 منظومة المجتمع

إلى جانب بوابة سطر الأوامر الرسمية الخفيفة `mgy`، طوّر مساهمو المجتمع أدوات مرافقة مستقلة مفتوحة المصدر بالاعتماد على [عقد CLI v1 `--json` الرسمي](docs/cli_json_contract.md):

- **[Multigravity Desktop](https://github.com/HelloWorldGitHub114/multigravity-desktop)** (بواسطة [@HelloWorldGitHub114](https://github.com/HelloWorldGitHub114) · MIT · [English README](https://github.com/HelloWorldGitHub114/multigravity-desktop/blob/main/README_EN.md) · [Releases](https://github.com/HelloWorldGitHub114/multigravity-desktop/releases/latest) · [استعراض #176](https://github.com/GHSaiMo/antigravity-mobile/discussions/176))  
  تطبيق واجهة رسومية وشريط نظام خفيف لبوابة `mgy` الرسمية (Tauri v2 + Rust + React)، يعيد استخدام الملف التنفيذي الرسمي `mgy` ومجلد البيانات `~/.multigravity` دون تعديل المنطق الأساسي للبوابة. يدعم البقاء في شريط النظام (مع تحرير WebView تلقائياً عند إغلاق النافذة)، وتشغيل البوابة دون نافذة سوداء مع منع العمليات اليتيمة، وتولّي إدارة المثيلات الخارجية أو خدمات الخلفية بنقرة واحدة، والاقتران برمز QR عالي الدقة مع تحديث الحالة فورياً، وإلغاء الأجهزة المتصلة وغير المتصلة، وعرض السجلات المباشرة مع إخفاء البيانات الحساسة، وتحرير ملف `.env` بصرياً وفق قائمة بيضاء، وتنزيل `mgy` بنقرة واحدة (مع التحقق بـ SHA-256)، وتسريع البروكسي والمرايا، بالإضافة إلى توطين كامل للواجهة وشريط النظام بـ **20 لغة** متطابقة مع `mgy` (بما في ذلك تخطيط RTL للعربية والعبرية). تتوفر حزم جاهزة لأنظمة **Windows (x64)** (مثبّت ونسخة محمولة)، و**macOS (Apple Silicon)** (`.dmg`)، و**Linux (x64)** (`.deb` و`.AppImage`).

> ℹ️ المشاريع المذكورة أعلاه تُدار بشكل مستقل من قِبل مطوّري المجتمع وليست إصدارات رسمية تابعة لهذا المستودع. يرجى فتح البلاغات أو اقتراحات المزايا مباشرةً في مستودع المشروع المعني.

---

<a id="telegram-group"></a>
## 💬 المجتمع والملاحظات

### ✈️ مجموعة Telegram (عالمية)

انضم إلى مجموعتنا الرسمية على Telegram **[t.me/mgyapp](https://t.me/mgyapp)** للإبلاغ عن الأخطاء، واقتراح المزايا، والمناقشات، ومتابعة أخبار الإصدارات الجديدة!

<a id="wechat-group"></a>
### 💬 مجموعة مستخدمي WeChat

امسح رمز QR الأساسي أدناه عبر WeChat لإضافة الصديق، واكتب **`mgy`** في ملاحظة طلب الصداقة لدعوتك إلى **مجموعة مستخدمي WeChat لتطبيق mgy**. وإذا تعذّرت إضافة هذا الحساب، افتح رمز QR الاحتياطي أدناه:

<p align="center">
  <img src="images/wechat_group.jpg" alt="رمز QR لمجموعة مستخدمي WeChat لتطبيق Multigravity (اكتب mgy للانضمام إلى المجموعة)" width="260" />
</p>

<details>
  <summary>تعذّرت الإضافة؟ اعرض رمز QR الاحتياطي لـ WeChat</summary>
  <p align="center">
    <img src="images/wechat_group_backup.jpg" alt="رمز QR الاحتياطي لـ WeChat لتطبيق Multigravity (اكتب mgy للانضمام إلى المجموعة)" width="260" /><br/>
    <sub>إذا تعذّرت إضافة الحساب أعلاه، امسح رمز QR الاحتياطي هذا واكتب <b>mgy</b> في ملاحظة الطلب.</sub>
  </p>
</details>

---

<a id="sponsor"></a>
## ☕ الدعم والرعاية

تطبيق **Multigravity** مجاني بالكامل، ومفتوح المصدر، وخالٍ من الإعلانات ودون أي جدران دفع على المزايا الأساسية. إذا وفّر عليك وقتاً في عملك اليومي، يمكنك دعم المؤلف بكوب قهوة عبر **Ko-fi** (PayPal / Visa / Mastercard برسوم منصة 0%) أو **Afdian** (WeChat Pay / Alipay) — وتُخصّص جميع المساهمات مباشرةً لتغطية تكاليف البنية التحتية المستمرة:

🌐 **مجموعة خوادم Relay العالمية متعددة المناطق صفرية المعرفة (`mgy-relay`)** والنطاق الترددي لخوادم VPS

🔔 **مرحّل إشعارات APNs الفورية**، وبنية Cloudflare، واستضافة النطاق الرسمي للموقع

🍎 **العضوية السنوية في Apple Developer Program** (للتوزيع الرسمي عبر App Store وTestFlight)

<p align="center">
  <a href="https://ko-fi.com/multigravity">
    <img src="https://img.shields.io/badge/Ko--fi-Buy_me_a_coffee-0D9488?style=for-the-badge&logo=ko-fi&logoColor=white" alt="ادعم Multigravity عبر Ko-fi" />
  </a>
  &nbsp;
  <a href="https://afdian.com/a/multigravity">
    <img src="https://img.shields.io/badge/Afdian-Sponsor_Multigravity-5E5CE6?style=for-the-badge" alt="ادعم Multigravity عبر Afdian" />
  </a>
  <br />
  <a href="https://ko-fi.com/multigravity">https://ko-fi.com/multigravity</a> &nbsp;·&nbsp; <a href="https://afdian.com/a/multigravity">https://afdian.com/a/multigravity</a>
</p>

---

<a id="acknowledgments"></a>
## 🙏 شكر وتقدير

لم تكن رحلة Multigravity من الفكرة الأولى إلى مرافق متكامل متعدد المنصات لتتحقق لولا إلهام ودعم ومساهمات الشركاء التاليين:

- **[@k7airos](https://github.com/k7airos) (Akang · مؤسس مجتمع Zaozao Jishi / 早早集市)**: شكراً لبناء ورعاية المجتمع الذي وُلدت فيه شرارة Multigravity في سبتمبر 2026 — بدءاً من النموذج الأولي والإصدار المفتوح الأول وحتى التجارب الميدانية المبكرة ونقاشات الشبكات. كما قدّم Akang أول طلب دمج مجتمعي في هذا المستودع ([#1](https://github.com/GHSaiMo/antigravity-mobile/pull/1)) لإصلاح تبديل المسار بين الشبكة الخلوية وTailscale/VPN على iOS.
- **[@tuzkil](https://github.com/tuzkil) (BBB)**: داعم ومختبر أساسي مبكر ساهم بأفكار تصميم محورية لتشفير E2EE لإشعارات الدفع ومركز التجميع متعدد العقد (`mgy hub`)، إلى جانب مراجعات معمّقة لمعمارية Hub وحدوده الأمنية ([#54](https://github.com/GHSaiMo/antigravity-mobile/issues/54)).
- **[@SKBL5694](https://github.com/SKBL5694) (Baitouxiang / 白头像)**: داعم وشريك بناء أساسي مبكر (يساهم باستمرار منذ طلب الدمج [#2](https://github.com/GHSaiMo/antigravity-mobile/pull/2))، قدّم العديد من التحقيقات المعمّقة للأخطاء الواقعية عبر المنصات ([#126](https://github.com/GHSaiMo/antigravity-mobile/issues/126)–[#128](https://github.com/GHSaiMo/antigravity-mobile/issues/128)) وقاد تحسينات محورية في الاستقرار والميزات — بما في ذلك القضاء على بطء الكتابة في المحادثات الطويلة على iOS، وتعزيز Post-Compact Rehydration مع تصفية النطاق لكل مشروع، وعارض ومفتاح Lifecycle Hooks للقراءة فقط، إضافة إلى مزامنة أذونات الإشعارات وإصلاح بطاقات Live Activity العالقة على iOS ([#4](https://github.com/GHSaiMo/antigravity-mobile/pull/4)، [#95](https://github.com/GHSaiMo/antigravity-mobile/pull/95)–[#100](https://github.com/GHSaiMo/antigravity-mobile/pull/100)، [#220](https://github.com/GHSaiMo/antigravity-mobile/pull/220)، [#222](https://github.com/GHSaiMo/antigravity-mobile/pull/222)، [#235](https://github.com/GHSaiMo/antigravity-mobile/pull/235)، وغيرها).
- **[@iamtmac](https://github.com/iamtmac) (39)**: داعم ومختبر أساسي مبكر ساعد في تشخيص الحالات الواقعية منذ نوفمبر 2026 — عبر إصلاح تعطل تبويب الإضافات على الهواتف وإضافة دعم فهرس حسابات SQLite في Cockpit Tools v1.4 ([#5](https://github.com/GHSaiMo/antigravity-mobile/pull/5)، [#6](https://github.com/GHSaiMo/antigravity-mobile/pull/6)) — ثم عزّز موثوقية الخلفية الأساسية في معالجة تعارضات البيانات في Hub وترحيل عناوين IP للعقد، وترتيب فحوصات Relay، وتناسق ذاكرة التخزين المؤقت للوحة الحصص، واكتشاف النسخ المتوقفة في Inspector وتدوير السجلات على Windows ([#224](https://github.com/GHSaiMo/antigravity-mobile/pull/224)–[#229](https://github.com/GHSaiMo/antigravity-mobile/pull/229)).
- **[@Miles0liu](https://github.com/Miles0liu) (Baiya)**: مساهم أساسي في المصدر المفتوح قدّم تحسينات واسعة عبر مختلف الطبقات، ولا سيما صقل **تجربة مستخدم واجهة iOS وتفاصيل التفاعل** — بما في ذلك محرر ملء الشاشة الموضعي بتأثير الزجاج المصنفر، وإشارات `@` الواعية لموضع المؤشر، وحماية منع الإيقاف العرضي بعد الإرسال، وإصلاحات التمرير للأسفل، وتخصيص صلاحيات كل محادثة، والترجمة الكسولة للخطوات والتفكير عند التوسيع، وإيماءة السحب بتردد 120Hz لإظهار الطوابع الزمنية ومدة رد الذكاء الاصطناعي، وإعادة ترتيب المحادثات بالسحب والإفلات، والتوافق مع iOS 18+، وتحسينات أداء `@Observable` وتخصيص إعدادات البناء الموقّع ذاتياً — بالإضافة إلى مساهمات كبيرة في محرك المسودات المتزامنة Roaming Drafts، ودعم API المخصّص لـ AI Assist، وتوطين واجهة Desktop/Web، وتقوية التزامن والأمان والأداء في بوابة Go.

كما نتقدّم بجزيل الشكر إلى **[جميع المساهمين في المصدر المفتوح](https://github.com/GHSaiMo/antigravity-mobile/graphs/contributors)** الذين قدّموا طلبات دمج أو أبلغوا عن أخطاء أو حسّنوا التوثيق والترجمات أو شاركوا ملاحظاتهم في المجتمع — فكل مساهمة ترتقي بـ Multigravity.

---

## 📄 الترخيص

يُوزّع هذا المشروع بموجب [رخصة MIT](LICENSE). نرحّب بجميع البلاغات (Issues) وطلبات الدمج (Pull Requests)!
