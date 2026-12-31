package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.util.L10n
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.buildJsonArray
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.put
import okhttp3.HttpUrl
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.TimeZone
import java.util.concurrent.CopyOnWriteArrayList
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong

/**
 * In-memory offline simulated gateway backing Android Demo Mode (1:1 architecture with iOS `DemoGateway`).
 * All requests targeting [BASE_URL] (`http://127.0.0.1:9`) are answered locally by [DemoModeInterceptor]
 * with zero network traffic leaving the device.
 */
object DemoGateway {
    const val HOST = "127.0.0.1"
    const val PORT = 9
    const val BASE_URL = "http://$HOST:$PORT"
    const val DEMO_DEVICE_ID = "demo-android-device"
    const val DEMO_TOKEN = "demo"

    @Volatile
    var isEnabled: Boolean = false

    fun isDemoUrl(url: HttpUrl): Boolean =
        url.host == HOST && url.port == PORT

    fun isDemoBaseUrl(raw: String?): Boolean {
        val clean = raw?.trim()?.trimEnd('/') ?: return false
        return clean.equals(BASE_URL, ignoreCase = true)
    }

    data class HttpResponseData(
        val statusCode: Int = 200,
        val contentType: String = "application/json; charset=utf-8",
        val body: String
    )

    private val lock = Any()
    private val revCounter = AtomicLong(100L)
    private val msgSeq = AtomicInteger(100)
    private val convSeq = AtomicInteger(10)
    private val demoCascadePermissions = HashMap<String, String>()

    fun setDemoCascadePermission(cascadeId: String, mode: String) {
        synchronized(lock) {
            val cid = cascadeId.trim()
            if (cid.isEmpty()) return
            val norm = mode.trim().lowercase()
            if (norm.isEmpty() || norm == "inherit" || norm == "global") {
                demoCascadePermissions.remove(cid)
            } else {
                demoCascadePermissions[cid] = norm
            }
        }
    }

    private val conversationListeners = CopyOnWriteArrayList<(String) -> Unit>()
    private val listListeners = CopyOnWriteArrayList<() -> Unit>()

    fun addConversationListener(listener: (String) -> Unit) {
        conversationListeners.addIfAbsent(listener)
    }

    fun removeConversationListener(listener: (String) -> Unit) {
        conversationListeners.remove(listener)
    }

    fun addListListener(listener: () -> Unit) {
        listListeners.addIfAbsent(listener)
    }

    fun removeListListener(listener: () -> Unit) {
        listListeners.remove(listener)
    }

    private fun notifyConversationMutated(cascadeId: String) {
        conversationListeners.forEach { runCatching { it(cascadeId) } }
    }

    private fun notifyListMutated() {
        listListeners.forEach { runCatching { it() } }
    }

    private data class DemoMessage(
        val id: String,
        val type: String, // "user", "agent", "tools"
        val role: String,
        val text: String,
        val timestamp: String,
        val modelName: String? = null,
        val toolCount: Int? = null,
        val toolNames: List<String>? = null,
        val focusText: String? = null
    )

    private data class DemoConversation(
        val id: String,
        var title: String,
        var workspaceName: String,
        var workspaceUri: String,
        var projectId: String? = null,
        var status: String, // "ACTION", "RUNNING", "IDLE"
        val branch: String,
        var pinned: Boolean,
        var needsInput: Boolean,
        var markedAsUnread: Boolean = false,
        var lastUserViewTime: String? = null,
        val hasSwarm: Boolean = false,
        val swarmWorkingCount: Int = 0,
        val swarmTotalMembers: Int = 0,
        val hasRunningTasks: Boolean = false,
        val runningTaskCount: Int = 0,
        val backgroundTaskCount: Int = 0,
        var stepCount: Int,
        var lastModifiedTime: String,
        val createdTime: String,
        val activeModel: String,
        val activeModelName: String,
        val usedTokens: Int,
        val messages: MutableList<DemoMessage>,
        var pendingInteraction: JsonObject? = null,
        var activePlan: JsonObject? = null
    )

    private data class DemoProject(
        val id: String,
        val name: String,
        var alias: String? = null,
        val uri: String,
        val path: String,
        var archived: Boolean = false
    )

    private var initializedLang: String? = null
    private val projects = mutableListOf<DemoProject>()
    private val conversations = LinkedHashMap<String, DemoConversation>()
    private var activeAccountId: String = "demo-ultra-1"
    private var demoUltraBankedRemaining: Int = 2
    private var demoUltraQuotaRestored: Boolean = false
    private var autoSwitchEnabled: Boolean = true
    private var autoSwitchThreshold: Double = 15.0
    private var warmupEnabled: Boolean = false
    private var warmupMode: String = "smart"
    private var warmupStart: String = "07:30"
    private var warmupEnd: String = "20:00"
    private var warmupSlots: List<String> = listOf("07:30", "12:35", "17:40")
    private var warmupMaxPerDay: Int = 2
    private var warmupTriggersToday: Int = 0
    private var warmupLastTriggerAt: Long = 0L
    private var warmupLastDurationMs: Long = 0L

    private fun currentLangKey(): String =
        when (L10n.currentLang) {
            L10n.AppLang.ZH_HANT -> "zh-Hant"
            L10n.AppLang.ZH -> "zh"
            L10n.AppLang.JA -> "ja"
            L10n.AppLang.TR -> "tr"
            L10n.AppLang.VI -> "vi"
            L10n.AppLang.KO -> "ko"
            L10n.AppLang.PT_BR -> "pt-BR"
            L10n.AppLang.RU -> "ru"
            L10n.AppLang.ES -> "es"
            L10n.AppLang.DE -> "de"
            L10n.AppLang.FR -> "fr"
            L10n.AppLang.ID -> "id"
            L10n.AppLang.TH -> "th"
            L10n.AppLang.IT -> "it"
            L10n.AppLang.PL -> "pl"
            L10n.AppLang.AR -> "ar"
            L10n.AppLang.UK -> "uk"
            L10n.AppLang.HE -> "he"
            L10n.AppLang.MS -> "ms"
            L10n.AppLang.EN -> "en"
        }

    private fun t(
        zh: String,
        en: String,
        ja: String = en,
        zhHant: String = zh,
        tr: String = en,
        vi: String = en,
        ko: String = en,
        ptBR: String = en,
        ru: String = en,
        es: String = en,
        de: String = en,
        fr: String = en,
        id: String = en,
        th: String = en,
        it: String = en,
        pl: String = en,
        ar: String = en,
        uk: String = en,
        he: String = en,
        ms: String = en
    ): String =
        when (currentLangKey()) {
            "zh" -> zh
            "zh-Hant" -> zhHant
            "ja" -> ja
            "tr" -> tr
            "vi" -> vi
            "ko" -> ko
            "pt-BR" -> ptBR
            "ru" -> ru
            "es" -> es
            "de" -> de
            "fr" -> fr
            "id" -> id
            "th" -> th
            "it" -> it
            "pl" -> pl
            "ar" -> ar
            "uk" -> uk
            "he" -> he
            "ms" -> ms
            else -> en
        }

    private fun isoNowOffset(minutesOffset: Long): String {
        val sdf = SimpleDateFormat("yyyy-MM-dd'T'HH:mm:ss'Z'", Locale.US)
        sdf.timeZone = TimeZone.getTimeZone("UTC")
        return sdf.format(Date(System.currentTimeMillis() + minutesOffset * 60_000L))
    }

    private fun dateOffsetDays(daysOffset: Int): String {
        val sdf = SimpleDateFormat("yyyy-MM-dd", Locale.US)
        return sdf.format(Date(System.currentTimeMillis() + daysOffset * 86_400_000L))
    }

    fun reset() {
        synchronized(lock) {
            initializedLang = null
            projects.clear()
            conversations.clear()
            activeAccountId = "demo-ultra-1"
            autoSwitchEnabled = true
            autoSwitchThreshold = 15.0
            warmupEnabled = false
            warmupMode = "smart"
            warmupStart = "07:30"
            warmupEnd = "20:00"
            warmupSlots = listOf("07:30", "12:35", "17:40")
            warmupMaxPerDay = 2
            warmupTriggersToday = 0
            warmupLastTriggerAt = 0L
            warmupLastDurationMs = 0L
            ensureSeededLocked()
        }
        notifyListMutated()
    }

    private fun ensureSeededLocked() {
        val lang = currentLangKey()
        if (conversations.isNotEmpty() && initializedLang == lang) return
        initializedLang = lang
        projects.clear()
        conversations.clear()

        projects.addAll(
            listOf(
                DemoProject(
                    id = "demo-proj-1",
                    name = "edge-auth-proxy",
                    uri = "file:///Users/dev/Projects/edge-auth-proxy",
                    path = "/Users/dev/Projects/edge-auth-proxy"
                ),
                DemoProject(
                    id = "demo-proj-2",
                    name = "realtime-sql-engine",
                    uri = "file:///Users/dev/Projects/realtime-sql-engine",
                    path = "/Users/dev/Projects/realtime-sql-engine"
                ),
                DemoProject(
                    id = "demo-proj-3",
                    name = "multigravity",
                    uri = "file:///Users/dev/Projects/multigravity",
                    path = "/Users/dev/Projects/multigravity"
                )
            )
        )

        // 1. Pinned approval conversation (Code Diff + Step Plan + Command Approval Card)
        conversations["demo-approval-01"] = DemoConversation(
            id = "demo-approval-01",
            title = t(
                zh = "重构 JWT 双密钥轮换与零停机 JWKS 缓存",
                zhHant = "重構 JWT 雙金鑰輪換與零停機 JWKS 快取",
                en = "Migrate JWT key rotation & zero-downtime JWKS cache",
                ja = "JWT 鍵ローテーションと無停止 JWKS キャッシュ移行",
                tr = "JWT çift anahtar rotasyonu ve kesintisiz JWKS önbelleği",
                ar = "تحديث تدوير مفاتيح JWT وذاكرة JWKS دون توقف",
                uk = "Ротація подвійних ключів JWT і кеш JWKS без простоїв",
                he = "העברת רוטציית מפתחות JWT ומטמון JWKS ללא השבתה",
                ms = "Migrasi putaran kunci JWT & cache JWKS tanpa henti"
            ),
            workspaceName = "edge-auth-proxy",
            workspaceUri = "file:///Users/dev/Projects/edge-auth-proxy",
            status = "ACTION",
            branch = "feat/jwks-rotation",
            pinned = true,
            needsInput = true,
            hasRunningTasks = true,
            runningTaskCount = 1,
            stepCount = 14,
            lastModifiedTime = isoNowOffset(-1),
            createdTime = isoNowOffset(-18),
            activeModel = "gemini-4-neon-high",
            activeModelName = "Gemini 4 Neon (High)",
            usedTokens = 38400,
            activePlan = buildJsonObject {
                put("anchorStepIndex", 1)
                put("doneCount", 3)
                put("totalCount", 4)
                put(
                    "items",
                    buildJsonArray {
                        add(buildJsonObject {
                            put("key", "1")
                            put("title", t("实现双密钥 JWKS 环形缓存", "Implement dual-key JWKS ring buffer", "デュアル鍵 JWKS リングバッファ実装", zhHant = "實作雙金鑰 JWKS 環形快取", tr = "Çift anahtarlı JWKS halka önbelleğini uygula", ar = "تنفيذ ذاكرة JWKS الدائرية بمفتاحين", uk = "Реалізувати кільцевий буфер JWKS із двома ключами", he = "יישום מאגר טבעתי כפול-מפתחות ל-JWKS", ms = "Laksana penimbal gelang JWKS dwikunci"))
                            put("status", "done")
                        })
                        add(buildJsonObject {
                            put("key", "2")
                            put("title", t("接入 singleflight 防缓存击穿锁", "Add singleflight refresh lock", "singleflight 更新ロックを追加", zhHant = "導入 singleflight 防快取擊穿鎖", tr = "singleflight yenileme kilidini ekle", ar = "إضافة قفل التحديث singleflight", uk = "Додати блокування оновлення singleflight", he = "הוספת נעילת רענון singleflight", ms = "Tambah kunci segar semula singleflight"))
                            put("status", "done")
                        })
                        add(buildJsonObject {
                            put("key", "3")
                            put("title", t("运行单元测试与竞态检测", "Verify unit tests & race detector", "単体テストと競合検出を検証", zhHant = "執行單元測試與競爭偵測", tr = "Birim testlerini ve race detector'ı doğrula", ar = "تشغيل اختبارات الوحدة وكشف السباق", uk = "Перевірити модульні тести й race detector", he = "אימות בדיקות יחידה וגלאי מרוצים", ms = "Sahkan ujian unit & pengesan perlumbaan"))
                            put("status", "done")
                        })
                        add(buildJsonObject {
                            put("key", "4")
                            put("title", t("执行预发环境密钥轮换冒烟测试", "Run staging migration smoke test", "ステージング移行スモークテスト実行", zhHant = "執行預發環境金鑰輪換冒煙測試", tr = "Staging anahtar rotasyonu smoke testini çalıştır", ar = "تشغيل اختبار الدخان لبيئة التجربة", uk = "Запустити smoke-тест ротації у staging", he = "הרצת בדיקת עשן להעברת מפתחות ב-staging", ms = "Jalankan ujian asap migrasi staging"))
                            put("status", "in_progress")
                        })
                    }
                )
            },
            messages = mutableListOf(
                DemoMessage(
                    id = "m-a1",
                    type = "user",
                    role = "user",
                    text = t(
                        zh = "重构 `internal/jwks/cache.go` 支持双密钥平滑轮换，保证切换期间在途 Token 零报错，并跑一遍预发验证脚本。",
                        zhHant = "重構 `internal/jwks/cache.go` 支援雙金鑰平滑輪換，確保切換期間在途 Token 零錯誤，並執行預發驗證腳本。",
                        en = "Refactor `internal/jwks/cache.go` to support dual-key rotation without dropping in-flight tokens, then run the staging verification script.",
                        ja = "`internal/jwks/cache.go` をリファクタして進行中トークンを落とさないデュアル鍵ローテーションに対応し、ステージング検証スクリプトを実行して。",
                        tr = "Geçiş sırasında aktif Token'ları düşürmeden çift anahtar rotasyonunu destekleyecek şekilde `internal/jwks/cache.go` dosyasını refaktör et, ardından staging doğrulama betiğini çalıştır.",
                        ar = "أعد هيكلة `internal/jwks/cache.go` لدعم تدوير المفتاحين دون إسقاط الرموز الجارية، ثم شغّل سكربت التحقق لبيئة التجربة.",
                        uk = "Перероби `internal/jwks/cache.go` для підтримки ротації двох ключів без відхилення активних токенів, а потім запусти скрипт перевірки staging.",
                        he = "שכתב את `internal/jwks/cache.go` כדי לתמוך ברוטציית שני מפתחות מבלי להפיל טוקנים פעילים, ולאחר מכן הרץ את סקריפט האימות של staging.",
                        ms = "Faktorkan semula `internal/jwks/cache.go` untuk menyokong putaran dwikunci tanpa menggugurkan token aktif, kemudian jalankan skrip pengesahan staging."
                    ),
                    timestamp = isoNowOffset(-16)
                ),
                DemoMessage(
                    id = "m-a2",
                    type = "tools",
                    role = "assistant",
                    text = "",
                    toolCount = 4,
                    toolNames = listOf("read_file", "edit_file", "run_command"),
                    focusText = t(
                        zh = "已更新 JWKS 缓存并通过 go test -race",
                        zhHant = "已更新 JWKS 快取並通過 go test -race",
                        en = "Updated JWKS ring buffer and passed go test -race",
                        ja = "JWKS キャッシュ更新＆go test -race 合格",
                        tr = "JWKS halka önbelleği güncellendi ve go test -race geçti",
                        ar = "تم تحديث ذاكرة JWKS واجتياز go test -race",
                        uk = "Оновлено кільцевий буфер JWKS і пройдено go test -race",
                        he = "מטמון JWKS עודכן ו-go test -race עבר בהצלחה",
                        ms = "Penimbal gelang JWKS dikemas kini dan lulus go test -race"
                    ),
                    timestamp = isoNowOffset(-9)
                ),
                DemoMessage(
                    id = "m-a3",
                    type = "agent",
                    role = "assistant",
                    modelName = "Gemini 4 Neon (High)",
                    text = t(
                        zh = "已完成 `internal/jwks/cache.go` 改造：在 15 分钟宽限期内同时保留**当前密钥**与**上一代密钥**，并用 `singleflight.Group` 合并并发回源请求。\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\n全部 42 项单元测试在 `go test -race ./...` 下通过（0 数据竞争）。请在下方的安全审批卡片中确认是否执行预发冒烟脚本。",
                        zhHant = "已完成 `internal/jwks/cache.go` 改造：在 15 分鐘寬限期內同時保留**目前金鑰**與**前一代金鑰**，並以 `singleflight.Group` 合併並行回源請求。\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\n全部 42 項單元測試已通過 `go test -race ./...`。請於下方安全審批卡片確認是否執行預發驗證腳本。",
                        en = "I refactored `internal/jwks/cache.go` to keep both the **active** and **previous** signing keys valid during the 15-minute grace window and serialized upstream JWKS fetches with `singleflight.Group`.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\nAll 42 unit tests pass under `go test -race ./...` (0 data races). Ready to run the staging smoke check once you approve below.",
                        ja = "`internal/jwks/cache.go` を更新し、15 分間の猶予期間中は**現行鍵**と**旧鍵**の両方を検証対象に保持、`singleflight.Group` で上流取得を直列化しました。\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\n全 42 件の単体テストが `go test -race ./...` で通過済みです。下の承認カードからステージング検証を実行できます。",
                        tr = "`internal/jwks/cache.go` dosyasını 15 dakikalık geçiş penceresinde hem **aktif** hem de **önceki** imzalama anahtarını geçerli tutacak şekilde refaktör ettim ve üst akış JWKS isteklerini `singleflight.Group` ile birleştirdim.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\n42 birim testinin tamamı `go test -race ./...` altında geçti (0 veri yarışı). Aşağıdan onayladığınızda staging smoke testini çalıştırmaya hazırım.",
                        ar = "تم تحديث `internal/jwks/cache.go` للاحتفاظ بكل من **المفتاح النشط** و**المفتاح السابق** صالحين خلال فترة السماح البالغة 15 دقيقة مع توحيد طلبات JWKS عبر `singleflight.Group`.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\nاجتازت جميع اختبارات الوحدة الـ 42 الفحص عبر `go test -race ./...` (0 تعارضات بيانات). يرجى الموافقة أدناه لتشغيل فحص بيئة التجربة.",
                        uk = "Я оновив `internal/jwks/cache.go`, щоб **активний** і **попередній** ключі підпису залишалися дійсними протягом 15-хвилинного вікна переходу, а запити JWKS об'єднувалися через `singleflight.Group`.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\nУсі 42 модульні тести пройдено з `go test -race ./...` (0 станів гонитви). Схваліть нижче, щоб запустити перевірку staging.",
                        he = "שכתבתי את `internal/jwks/cache.go` כך שגם **המפתח הפעיל** וגם **המפתח הקודם** יישארו תקפים בחלון חסד של 15 דקות, ואיחדתי בקשות JWKS מקבילות באמצעות `singleflight.Group`.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\nכל 42 בדיקות היחידה עברו תחת `go test -race ./...` (0 מרוצי נתונים). מוכן להריץ את בדיקת העשן ב-staging לאחר האישור למטה.",
                        ms = "Saya telah memfaktorkan semula `internal/jwks/cache.go` supaya kunci tandatangan **aktif** dan **sebelumnya** kekal sah sepanjang tetingkap tangguh 15 minit serta menyatukan permintaan JWKS dengan `singleflight.Group`.\n\n```diff\n- func (c *Cache) Verify(token string) (*Claims, error) {\n-     key := c.activeKey.Load()\n-     return verifyWithKey(token, key)\n+ func (c *Cache) Verify(token string) (*Claims, error) {\n+     if claims, err := verifyWithKey(token, c.activeKey.Load()); err == nil {\n+         return claims, nil\n+     }\n+     return verifyWithKey(token, c.previousKey.Load())\n }\n```\n\nSemua 42 ujian unit lulus di bawah `go test -race ./...` (0 perlumbaan data). Sedia menjalankan ujian asap staging sebaik anda luluskan di bawah."
                    ),
                    timestamp = isoNowOffset(-2)
                )
            ),
            pendingInteraction = buildJsonObject {
                put("type", "run_command")
                put("trajectoryId", "demo-approval-01")
                put("stepIndex", 14)
                put("title", t("执行预发 JWKS 轮换校验", "Run Staging JWKS Rotation Check", "ステージング JWKS ローテーション検証を実行", zhHant = "執行預發 JWKS 輪換驗證", tr = "Staging JWKS Rotasyon Kontrolünü Çalıştır", ar = "تشغيل فحص تدوير JWKS التجريبي", uk = "Запустити перевірку ротації JWKS у staging", he = "הרצת בדיקת רוטציית JWKS ב-staging", ms = "Jalankan Semakan Putaran JWKS Staging"))
                put("target", "./scripts/verify-jwks-rotation.sh --env staging --grace-window 15m")
                put("command", "./scripts/verify-jwks-rotation.sh --env staging --grace-window 15m")
                put(
                    "description",
                    t(
                        "向预发边缘节点发起无损密钥滚动探针，校验 1,000 并发请求 0 次 HTTP 401 报错。",
                        "Triggers a non-destructive key rollover probe against staging edge nodes and verifies 0 HTTP 401 errors across 1,000 concurrent requests.",
                        "ステージング環境に対して非破壊の鍵切替プローブを実行し、1,000 並列リクエストで HTTP 401 が 0 件であることを確認します。",
                        zhHant = "向預發邊緣節點發起無損金鑰滾動探針，驗證 1,000 並行請求 0 次 HTTP 401 錯誤。",
                        tr = "Staging uç düğümlerine zararsız bir anahtar geçiş probu gönderir ve 1.000 eşzamanlı istekte 0 HTTP 401 hatası oluştuğunu doğrular.",
                        ar = "يُشغّل فحص تدوير مفاتيح غير تدميري ضد عقد بيئة التجربة ويتحقق من 0 أخطاء HTTP 401 عبر 1,000 طلب متزامن.",
                        uk = "Запускає безпечну перевірку ротації ключів на вузлах staging і підтверджує 0 помилок HTTP 401 на 1 000 одночасних запитів.",
                        he = "מריץ בדיקת מעבר מפתחות לא-הרסנית מול צומתי staging ומאמת 0 שגיאות HTTP 401 לאורך 1,000 בקשות מקבילות.",
                        ms = "Menjalankan kuar putaran kunci tanpa gangguan pada nod pinggir staging dan mengesahkan 0 ralat HTTP 401 bagi 1,000 permintaan serentak."
                    )
                )
                put(
                    "approvalPreview",
                    buildJsonObject {
                        put("riskLevel", "medium")
                        put(
                            "riskReasons",
                            buildJsonArray {
                                add(JsonPrimitive(t("连接预发环境节点", "Connects to staging environment", "ステージング環境に接続", zhHant = "連線至預發環境節點", tr = "Staging ortamına bağlanır", ar = "يتصل ببيئة التجربة", uk = "Підключається до середовища staging", he = "מתחבר לסביבת staging", ms = "Menyambung ke persekitaran staging")))
                                add(JsonPrimitive(t("执行本地 Shell 脚本", "Executes shell script", "シェルスクリプトを実行", zhHant = "執行本機 Shell 腳本", tr = "Yerel kabuk betiği çalıştırır", ar = "ينفّذ سكربت صدفة محلي", uk = "Виконує локальний скрипт оболонки", he = "מריץ סקריפט מעטפת מקומי", ms = "Menjalankan skrip shell tempatan")))
                            }
                        )
                        put("cwd", "/Users/dev/Projects/edge-auth-proxy")
                    }
                )
                put("defaultOptionId", "1")
                put(
                    "options",
                    buildJsonArray {
                        add(buildJsonObject {
                            put("id", "1")
                            put("text", t("批准并执行", "Approve & Run", "承認して実行", zhHant = "核准並執行", tr = "Onayla ve Çalıştır", ar = "موافقة وتشغيل", uk = "Схвалити та запустити", he = "אישור והרצה", ms = "Luluskan & Jalankan"))
                            put("scope", 1)
                            put("is_default", true)
                        })
                        add(buildJsonObject {
                            put("id", "2")
                            put("text", t("拒绝", "Reject", "拒否", zhHant = "拒絕", tr = "Reddet", ar = "رفض", uk = "Відхилити", he = "דחייה", ms = "Tolak"))
                            put("isDeny", true)
                        })
                    }
                )
            }
        )

        // 2. AskQuestion interactive structured decision card
        conversations["demo-ask-02"] = DemoConversation(
            id = "demo-ask-02",
            title = t(
                zh = "选择灰度发布策略与回滚阈值（AskQuestion）",
                zhHant = "選擇灰度發布策略與回滾閾值（AskQuestion）",
                en = "Choose canary rollout strategy & rollback thresholds",
                ja = "カナリアリリース戦略とロールバック閾値の選定",
                tr = "Canary dağıtım stratejisi ve geri alma eşiklerini seç",
                ar = "اختيار استراتيجية الإطلاق التدريجي وحدود التراجع",
                uk = "Вибір стратегії canary-релізу та порогів відкату",
                he = "בחירת אסטרטגיית הפצה הדרגתית וספי שחזור",
                ms = "Pilih strategi pelancaran canary & ambang undur balik"
            ),
            workspaceName = "edge-auth-proxy",
            workspaceUri = "file:///Users/dev/Projects/edge-auth-proxy",
            status = "ACTION",
            branch = "release/v2.4",
            pinned = false,
            needsInput = true,
            stepCount = 8,
            lastModifiedTime = isoNowOffset(-4),
            createdTime = isoNowOffset(-25),
            activeModel = "claude-opus-5-5-high",
            activeModelName = "Claude Opus 5.5 (High)",
            usedTokens = 21900,
            messages = mutableListOf(
                DemoMessage(
                    id = "m-q1",
                    type = "user",
                    role = "user",
                    text = t(
                        "帮我生成 v2.4 边缘网关的灰度发布流水线配置。",
                        "Generate the v2.4 canary rollout pipeline config for our edge gateway.",
                        "エッジゲートウェイ v2.4 のカナリア配信パイプライン設定を作成して。",
                        zhHant = "幫我產生 v2.4 邊緣閘道的灰度發布流水線設定。",
                        tr = "Uç ağ geçidimiz için v2.4 canary dağıtım pipeline yapılandırmasını oluştur.",
                        ar = "أنشئ إعداد خط الإطلاق التدريجي لإصدار v2.4 لبوابة الحافة.",
                        uk = "Згенеруй конфігурацію canary-конвеєра v2.4 для нашого edge-шлюзу.",
                        he = "צור את תצורת צינור ההפצה ההדרגתית v2.4 עבור שער הקצה שלנו.",
                        ms = "Jana konfigurasi saluran paip pelancaran canary v2.4 bagi gerbang pinggir kita."
                    ),
                    timestamp = isoNowOffset(-24)
                ),
                DemoMessage(
                    id = "m-q2",
                    type = "agent",
                    role = "assistant",
                    modelName = "Claude Opus 5.5 (High)",
                    text = t(
                        "在写入 `.github/workflows/deploy-canary.yml` 之前，请确认本次发布的流量切分方案。",
                        "Before writing `.github/workflows/deploy-canary.yml`, please confirm your preferred canary traffic schedule below.",
                        "`.github/workflows/deploy-canary.yml` を生成する前に、希望するトラフィック切替ステップを選択してください。",
                        zhHant = "在寫入 `.github/workflows/deploy-canary.yml` 之前，請確認本次發布的流量切分方案。",
                        tr = "`.github/workflows/deploy-canary.yml` dosyasını yazmadan önce lütfen aşağıdan tercih ettiğiniz canary trafik geçiş planını onaylayın.",
                        ar = "قبل كتابة `.github/workflows/deploy-canary.yml`، يرجى تأكيد جدول توزيع حركة المرور التدريجي المفضل أدناه.",
                        uk = "Перед записом `.github/workflows/deploy-canary.yml` підтвердьте нижче бажаний графік перемикання трафіку.",
                        he = "לפני כתיבת `.github/workflows/deploy-canary.yml`, אשר למטה את לוח הזמנים המועדף להעברת התעבורה.",
                        ms = "Sebelum menulis `.github/workflows/deploy-canary.yml`, sila sahkan jadual peralihan trafik canary pilihan anda di bawah."
                    ),
                    timestamp = isoNowOffset(-4)
                )
            ),
            pendingInteraction = buildJsonObject {
                put("type", "ask_question")
                put("trajectoryId", "demo-ask-02")
                put("stepIndex", 8)
                put("title", t("灰度发布方案确认", "Confirm Rollout Strategy", "配信戦略の確認", zhHant = "灰度發布方案確認", tr = "Dağıtım Stratejisini Onayla", ar = "تأكيد استراتيجية الإطلاق", uk = "Підтвердження стратегії випуску", he = "אישור אסטרטגיית ההפצה", ms = "Sahkan Strategi Pelancaran"))
                put(
                    "questions",
                    buildJsonArray {
                        add(buildJsonObject {
                            put("question", t("请选择生产灰度切流节奏：", "Which canary traffic ramp should we configure?", "本番カナリア切替ステップを選択してください：", zhHant = "請選擇正式環境灰度切流節奏：", tr = "Üretim ortamı için hangi canary trafik geçişini yapılandıralım?", ar = "أي خطة تدرّج لحركة الإنتاج نعتمدها؟", uk = "Який графік canary-трафіку налаштувати?", he = "איזו תוכנית הדרגתית להעברת תעבורה נגדיר?", ms = "Apakah peningkatan trafik canary yang harus dikonfigurasikan?"))
                            put("isMultiSelect", false)
                            put("defaultOptionId", "A")
                            put(
                                "options",
                                buildJsonArray {
                                    add(buildJsonObject {
                                        put("id", "A")
                                        put("text", t("5% → 25% → 100%（推荐，自动监测 5xx）", "5% → 25% → 100% (Recommended, auto 5xx guard)", "5% → 25% → 100%（推奨・5xx 自動監視）", zhHant = "5% → 25% → 100%（推薦，自動監測 5xx）", tr = "%5 → %25 → %100 (Önerilen, otomatik 5xx korumalı)", ar = "تدرّج 5% ← 25% ← 100% (موصى به، حماية تلقائية ضد 5xx)", uk = "5% → 25% → 100% (Рекомендовано, автозахист від 5xx)", he = "5% ← 25% ← 100% (מומלץ, הגנת 5xx אוטומטית)", ms = "5% → 25% → 100% (Disyorkan, pengawal 5xx automatik)"))
                                        put("is_default", true)
                                    })
                                    add(buildJsonObject {
                                        put("id", "B")
                                        put("text", t("蓝绿一键全量切换 + 10 分钟热备回滚", "Blue/Green instant cutover with 10m warm rollback", "Blue/Green 一括切替＋10 分ウォームロールバック", zhHant = "藍綠一鍵全量切換 + 10 分鐘熱備回滾", tr = "Blue/Green anında geçiş + 10 dk sıcak geri alma", ar = "تبديل Blue/Green فوري مع تراجع ساخن خلال 10 دقائق", uk = "Миттєве перемикання Blue/Green + 10 хв гарячий відкат", he = "מעבר מיידי Blue/Green עם שחזור חם של 10 דקות", ms = "Peralihan segera Blue/Green dengan undur balik 10m"))
                                    })
                                    add(buildJsonObject {
                                        put("id", "C")
                                        put("text", t("先跑 24h 镜像流量压测再切流", "24h shadow traffic replay before live cutover", "24 時間シャドウ流量検証後に切替", zhHant = "先跑 24h 鏡像流量壓測再切流", tr = "Canlı geçiş öncesi 24 saat gölge trafik testi", ar = "إعادة تشغيل حركة ظل لمدة 24 ساعة قبل التحويل المباشر", uk = "24 год тіньового трафіку перед перемиканням", he = "הרצת תעבורת צל למשך 24 שעות לפני מעבר חי", ms = "Ulangan trafik bayangan 24 jam sebelum peralihan langsung"))
                                    })
                                }
                            )
                        })
                    }
                )
            }
        )

        // 3. Rich rendering showcase: LaTeX math + Markdown Table + Mermaid Flowchart
        conversations["demo-rich-03"] = DemoConversation(
            id = "demo-rich-03",
            title = t(
                zh = "向量化 Hash-Join 溢写架构与内存代价模型",
                zhHant = "向量化 Hash-Join 溢寫架構與記憶體代價模型",
                en = "Vectorized hash-join spill architecture & cost model",
                ja = "ベクトル化 Hash-Join スピル設計とコストモデル",
                tr = "Vektörize Hash-Join taşma mimarisi ve bellek maliyet modeli",
                ar = "معمارية تفريغ Hash-Join المتجهي ونموذج تكلفة الذاكرة",
                uk = "Архітектура скидання векторизованого Hash-Join і модель витрат",
                he = "ארכיטקטורת גלישה ל-Hash-Join וקטורי ומודל עלות זיכרון",
                ms = "Seni bina limpahan Hash-Join vektor & model kos memori"
            ),
            workspaceName = "realtime-sql-engine",
            workspaceUri = "file:///Users/dev/Projects/realtime-sql-engine",
            status = "IDLE",
            branch = "perf/hash-join-v2",
            pinned = false,
            needsInput = false,
            stepCount = 22,
            lastModifiedTime = isoNowOffset(-7),
            createdTime = isoNowOffset(-42),
            activeModel = "claude-opus-5-5-high",
            activeModelName = "Claude Opus 5.5 (High)",
            usedTokens = 61200,
            messages = mutableListOf(
                DemoMessage(
                    id = "m-r1",
                    type = "user",
                    role = "user",
                    text = t(
                        "对比 128 MB 算子内存预算下的 Grace Hash Join 与自适应分区溢写方案，给出代价公式和流程图。",
                        "Compare Grace Hash Join vs. Adaptive Partitioned Spill for our 128 MB operator budget and summarize the memory formula + pipeline diagram.",
                        "128 MB オペレータ予算での Grace Hash Join と適応型スピルを比較し、コスト式とパイプライン図をまとめて。",
                        zhHant = "比較 128 MB 運算子記憶體預算下的 Grace Hash Join 與自適應分區溢寫方案，給出代價公式與流程圖。",
                        tr = "128 MB operatör bellek bütçemiz için Grace Hash Join ile Uyarlamalı Bölümlü Taşma (Adaptive Partitioned Spill) yaklaşımını karşılaştır, bellek maliyet formülünü ve akış şemasını özetle.",
                        ar = "قارن بين Grace Hash Join والتفريغ المقسّم التكيفي لميزانية ذاكرة 128 MB، مع صيغة التكلفة ومخطط المسار.",
                        uk = "Порівняй Grace Hash Join та адаптивне партиційоване скидання для бюджету оператора 128 МБ, наведи формулу витрат пам'яті та схему конвеєра.",
                        he = "השווה בין Grace Hash Join לבין גלישה מחולקת אדפטיבית לתקציב זיכרון של \u2066128 MB\u2069, וסכם את נוסחת העלות ותרשים הצינור.",
                        ms = "Bandingkan Grace Hash Join dengan Limpahan Terpetak Suai bagi bajet memori pengendali 128 MB serta ringkaskan formula kos dan gambar rajah saluran paip."
                    ),
                    timestamp = isoNowOffset(-40)
                ),
                DemoMessage(
                    id = "m-r2",
                    type = "agent",
                    role = "assistant",
                    modelName = "Claude Opus 5.5 (High)",
                    text = t(
                        zh = "### 自适应分区溢写代价模型\n\n当构建端基数超过 L3 友好预算 \$M = 128\\text{ MiB}\$ 时，\$P\$ 个基数分区的总 I/O 代价满足：\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| 策略 | 峰值内存 | P99 延迟 | 溢写放大 |\n| :--- | :---: | :---: | :---: |\n| 传统 Grace Join | 128 MiB | 412 ms | 2.00x |\n| **自适应混合分区** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\n混合路径可将前 48 个热点分区常驻内存，P99 延迟降低 **59%**。",
                        zhHant = "### 自適應分區溢寫代價模型\n\n當建置端基數超過 L3 友善預算 \$M = 128\\text{ MiB}\$ 時，\$P\$ 個基數分區的總 I/O 代價滿足：\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| 策略 | 峰值記憶體 | P99 延遲 | 溢寫放大 |\n| :--- | :---: | :---: | :---: |\n| 傳統 Grace Join | 128 MiB | 412 ms | 2.00x |\n| **自適應混合分區** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\n混合路徑可將前 48 個熱點分區常駐記憶體，P99 延遲降低 **59%**。",
                        en = "### Adaptive Partitioned Spill Cost Model\n\nWhen build-side cardinality exceeds the L3-friendly budget \$M = 128\\text{ MiB}\$, total I/O cost across \$P\$ radix partitions satisfies:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| Strategy | Peak RAM | P99 Latency | Spill Amp. |\n| :--- | :---: | :---: | :---: |\n| Naive Grace Join | 128 MiB | 412 ms | 2.00x |\n| **Adaptive Hybrid** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\nThe hybrid path keeps the first 48 hot partitions resident in RAM, cutting P99 latency by **59%**.",
                        ja = "### 適応型パーティションスピル・コストモデル\n\nビルド側が \$M = 128\\text{ MiB}\$ を超える場合、\$P\$ 分割の総 I/O コストは次式で表されます：\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| 方式 | 最大メモリ | P99 レイテンシ | スピル倍率 |\n| :--- | :---: | :---: | :---: |\n| 従来 Grace Join | 128 MiB | 412 ms | 2.00x |\n| **適応型ハイブリッド** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\n上位 48 ホットパーティションをメモリに常駐させることで P99 レイテンシを **59%** 削減できました。",
                        tr = "### Uyarlamalı Bölümlü Taşma Maliyet Modeli\n\nBuild tarafı kardinalitesi L3 dostu \$M = 128\\text{ MiB}\$ bütçesini aştığında, \$P\$ radix bölümü üzerindeki toplam I/O maliyeti şunu sağlar:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| Strateji | Tepe RAM | P99 Gecikme | Taşma Çarpanı |\n| :--- | :---: | :---: | :---: |\n| Klasik Grace Join | 128 MiB | 412 ms | 2.00x |\n| **Uyarlamalı Hibrit** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Build Tarafını Tara] --> B{128 MiB içine sığar mı?}\n  B -->|Evet| C[Bellek İçi SIMD Probe]\n  B -->|Hayır| D[Radix Bölümleme P=64]\n  D --> E[Sıcak Bölümleri RAM'de Tut]\n  D --> F[Soğuk Kovaları NVMe'ye Taşır]\n```\n\nHibrit yol ilk 48 sıcak bölümü RAM'de tutarak P99 gecikmesini **%59** azaltır.",
                        ar = "### نموذج تكلفة التفريغ المقسّم التكيفي\n\nعندما يتجاوز حجم جدول البناء ميزانية الذاكرة \$M = 128\\text{ MiB}\$، فإن تكلفة الإدخال والإخراج الإجمالية عبر \$P\$ قسماً تتبع المعادلة:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| الاستراتيجية | ذروة RAM | تأخير P99 | تضخيم التفريغ |\n| :--- | :---: | :---: | :---: |\n| Grace Join تقليدي | \u2066128 MiB\u2069 | \u2066412 ms\u2069 | \u20662.00x\u2069 |\n| **هجين تكيفي** | **\u2066124 MiB\u2069** | **\u2066168 ms\u2069** | **\u20661.18x\u2069** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\nيُبقي المسار الهجين أول 48 قسماً نشطاً داخل RAM، مما يقلّص تأخير P99 بنسبة **59%**.",
                        uk = "### Модель витрат адаптивного партиційованого скидання\n\nКоли обсяг сторони побудови перевищує L3-бюджет \$M = 128\\text{ MiB}\$, сумарні витрати I/O для \$P\$ radix-партицій дорівнюють:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| Стратегія | Пік RAM | Затримка P99 | Підсилення скидання |\n| :--- | :---: | :---: | :---: |\n| Базовий Grace Join | 128 MiB | 412 ms | 2.00x |\n| **Адаптивний гібрид** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\nГібридний шлях тримає перші 48 гарячих партицій у RAM, знижуючи затримку P99 на **59%**.",
                        he = "### מודל עלות לגלישה מחולקת אדפטיבית\n\nכאשר גודל צד הבנייה חורג מתקציב הזיכרון \$M = 128\\text{ MiB}\$, עלות ה-I/O הכוללת על פני \$P\$ מחיצות מקיימת:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| אסטרטגיה | שיא RAM | השהיית P99 | הגברת גלישה |\n| :--- | :---: | :---: | :---: |\n| Grace Join בסיסי | \u2066128 MiB\u2069 | \u2066412 ms\u2069 | \u20662.00x\u2069 |\n| **היברידי אדפטיבי** | **\u2066124 MiB\u2069** | **\u2066168 ms\u2069** | **\u20661.18x\u2069** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\nהנתיב ההיברידי שומר את 48 המחיצות החמות הראשונות ב-RAM ומקטין את השהיית P99 ב-**59%**.",
                        ms = "### Model Kos Limpahan Terpetak Suai\n\nApabila saiz binaan melebihi bajet mesra-L3 \$M = 128\\text{ MiB}\$, jumlah kos I/O merentasi \$P\$ petak radix memenuhi:\n\n\$\$C_{\\text{spill}} = 2 \\cdot \\frac{|R| + |S|}{B} \\cdot \\left(1 - \\frac{M - P \\cdot B}{\\max(|R|, M)}\\right)\$\$\n\n| Strategi | Puncak RAM | Latensi P99 | Penggandaan Limpahan |\n| :--- | :---: | :---: | :---: |\n| Grace Join Asas | 128 MiB | 412 ms | 2.00x |\n| **Hibrid Suai** | **124 MiB** | **168 ms** | **1.18x** |\n\n```mermaid\nflowchart LR\n  A[Scan Build Side] --> B{Fits in 128 MiB?}\n  B -->|Yes| C[In-Memory SIMD Probe]\n  B -->|No| D[Radix Partition P=64]\n  D --> E[Keep Hot Partitions in RAM]\n  D --> F[Spill Cold Buckets to NVMe]\n```\n\nLaluan hibrid mengekalkan 48 petak panas pertama dalam RAM, mengurangkan latensi P99 sebanyak **59%**."
                    ),
                    timestamp = isoNowOffset(-7)
                )
            )
        )

        // 4. Swarm multi-agent running session
        conversations["demo-swarm-04"] = DemoConversation(
            id = "demo-swarm-04",
            title = t(
                zh = "跨端 E2EE 中继容灾联调审计 (/swarm)",
                zhHant = "跨端 E2EE 中繼容災聯調審計 (/swarm)",
                en = "Cross-platform E2EE relay failover audit (/swarm)",
                ja = "クロスプラットフォーム E2EE リレー障害切替監査 (/swarm)",
                tr = "Çoklu platform E2EE Relay yük devretme denetimi (/swarm)",
                ar = "تدقيق تجاوز أعطال مرحّل E2EE متعدد المنصات (/swarm)",
                uk = "Кросплатформний аудит резервування E2EE-ретранслятора (/swarm)",
                he = "ביקורת גיבוי ממסר E2EE חוצת-פלטפורמות (/swarm)",
                ms = "Audit alih gagal geganti E2EE merentas platform (/swarm)"
            ),
            workspaceName = "multigravity",
            workspaceUri = "file:///Users/dev/Projects/multigravity",
            status = "RUNNING",
            branch = "main",
            pinned = false,
            needsInput = false,
            hasSwarm = true,
            swarmWorkingCount = 2,
            swarmTotalMembers = 4,
            hasRunningTasks = true,
            runningTaskCount = 1,
            backgroundTaskCount = 1,
            stepCount = 31,
            lastModifiedTime = isoNowOffset(-14),
            createdTime = isoNowOffset(-55),
            activeModel = "gemini-4-neon-high",
            activeModelName = "Gemini 4 Neon (High)",
            usedTokens = 48700,
            messages = mutableListOf(
                DemoMessage(
                    id = "m-s1",
                    type = "user",
                    role = "user",
                    text = t(
                        "/swarm 并发检查 Go 网关、iOS 和 Android 在中继节点 503 时的自动降级切换逻辑。",
                        "/swarm Audit automatic relay failover across the Go gateway, iOS, and Android clients on HTTP 503.",
                        "/swarm HTTP 503 時のリレー自動フェイルオーバーを Go・iOS・Android で並列監査して。",
                        zhHant = "/swarm 並行檢查 Go 閘道、iOS 與 Android 在中繼節點 503 時的自動降級切換邏輯。",
                        tr = "/swarm HTTP 503 durumunda Go ağ geçidi, iOS ve Android istemcilerindeki otomatik Relay yük devretme mantığını paralel olarak denetle.",
                        ar = "/swarm دقّق التبديل التلقائي لمرحّل E2EE عبر بوابة Go وعملاء iOS وAndroid عند خطأ HTTP 503.",
                        uk = "/swarm Перевір автоматичне резервне перемикання ретранслятора в Go-шлюзі, iOS та Android за HTTP 503.",
                        he = "/swarm בדוק מעבר גיבוי אוטומטי של ממסר E2EE בשער Go ובלקוחות iOS ו-Android בעת שגיאת HTTP 503.",
                        ms = "/swarm Audit alih gagal geganti automatik merentasi gerbang Go, iOS dan Android apabila berlaku HTTP 503."
                    ),
                    timestamp = isoNowOffset(-52)
                ),
                DemoMessage(
                    id = "m-s2",
                    type = "agent",
                    role = "assistant",
                    modelName = "Gemini 4 Neon (High)",
                    text = t(
                        "已派出 3 个并发子代理分端审计：\n- **go-auditor**：验证 `relay_pool.go` 健康检查与熔断退避（已完成 ✅）\n- **ios-auditor**：检查 `NetworkTransport` 切换候选节点时 E2EE 密钥隔离（运行中…）\n- **android-auditor**：验证 `RelayPoolResolver` 单元测试覆盖率（运行中…）",
                        "Dispatched 3 parallel sub-agents across the stack:\n- **go-auditor**: Verified `relay_pool.go` circuit breaker & jitter backoff (Done ✅)\n- **ios-auditor**: Checking E2EE key isolation during `NetworkTransport` node failover (Running…)\n- **android-auditor**: Verifying `RelayPoolResolver` unit test coverage (Running…)",
                        "3 つの並列サブエージェントで監査を実行中：\n- **go-auditor**: `relay_pool.go` のサーキットブレーカー検証完了 ✅\n- **ios-auditor**: `NetworkTransport` ノード切替時の E2EE 鍵分離を確認中…\n- **android-auditor**: `RelayPoolResolver` テスト網羅率を確認中…",
                        zhHant = "已派出 3 個並行子智慧體分端審計：\n- **go-auditor**：驗證 `relay_pool.go` 健康檢查與熔斷退避（已完成 ✅）\n- **ios-auditor**：檢查 `NetworkTransport` 切換候選節點時 E2EE 金鑰隔離（執行中…）\n- **android-auditor**：驗證 `RelayPoolResolver` 單元測試覆蓋率（執行中…）",
                        tr = "Tüm katmanlarda 3 paralel Subagent görevlendirildi:\n- **go-auditor**: `relay_pool.go` devre kesici ve jitter bekleme doğrulandı (Tamamlandı ✅)\n- **ios-auditor**: `NetworkTransport` düğüm geçişinde E2EE anahtar izolasyonu inceleniyor (Çalışıyor…)\n- **android-auditor**: `RelayPoolResolver` birim test kapsamı doğrulanıyor (Çalışıyor…)",
                        ar = "تم إرسال 3 وكلاء فرعيين متوازيين عبر جميع الطبقات:\n- **go-auditor**: تم التحقق من قاطع الدائرة والتراجع العشوائي في `relay_pool.go` (مكتمل ✅)\n- **ios-auditor**: جارٍ فحص عزل مفاتيح E2EE أثناء تبديل عقد `NetworkTransport` (قيد التشغيل…)\n- **android-auditor**: جارٍ التحقق من تغطية اختبارات الوحدة في `RelayPoolResolver` (قيد التشغيل…)",
                        uk = "Запущено 3 паралельних субагенти по всьому стеку:\n- **go-auditor**: перевірено запобіжник і jitter-відкат у `relay_pool.go` (Готово ✅)\n- **ios-auditor**: перевірка ізоляції ключів E2EE під час перемикання вузлів `NetworkTransport` (Виконується…)\n- **android-auditor**: перевірка покриття модульних тестів `RelayPoolResolver` (Виконується…)",
                        he = "נשלחו 3 תת-סוכנים במקביל על פני כל השכבות:\n- **go-auditor**: אומת מנגנון circuit breaker והשהיית jitter ב-`relay_pool.go` (הושלם ✅)\n- **ios-auditor**: בודק בידוד מפתחות E2EE במעבר צמתים ב-`NetworkTransport` (פועל…)\n- **android-auditor**: מאמת כיסוי בדיקות יחידה ב-`RelayPoolResolver` (פועל…)",
                        ms = "3 subejen selari dikerahkan merentasi seluruh tindanan:\n- **go-auditor**: Mengesahkan pemutus litar & undur jitter `relay_pool.go` (Selesai ✅)\n- **ios-auditor**: Menyemak pengasingan kunci E2EE semasa alih gagal nod `NetworkTransport` (Berjalan…)\n- **android-auditor**: Mengesahkan liputan ujian unit `RelayPoolResolver` (Berjalan…)"
                    ),
                    timestamp = isoNowOffset(-14)
                )
            )
        )

        // 5. Clean completed debugging session
        conversations["demo-ws-05"] = DemoConversation(
            id = "demo-ws-05",
            title = t(
                zh = "修复弱网丢包场景下 WebSocket 偶发重连抖动",
                zhHant = "修復弱網丟包場景下 WebSocket 偶發重連抖動",
                en = "Fix flaky WebSocket reconnect under packet loss",
                ja = "パケットロス環境での WebSocket 再接続フラッピング修正",
                tr = "Paket kaybında kararsız WebSocket yeniden bağlanma düzeltmesi",
                ar = "إصلاح تذبذب إعادة اتصال WebSocket عند فقدان الحزم",
                uk = "Виправлення нестабільного перепідключення WebSocket за втрати пакетів",
                he = "תיקון התחברות מחדש לא יציבה של WebSocket בעת אובדן חבילות",
                ms = "Baiki sambungan semula WebSocket tidak stabil semasa kehilangan paket"
            ),
            workspaceName = "edge-auth-proxy",
            workspaceUri = "file:///Users/dev/Projects/edge-auth-proxy",
            status = "IDLE",
            branch = "fix/ws-backoff",
            pinned = false,
            needsInput = false,
            stepCount = 9,
            lastModifiedTime = isoNowOffset(-38),
            createdTime = isoNowOffset(-80),
            activeModel = "claude-sonnet-5.5",
            activeModelName = "Claude Sonnet 5.5",
            usedTokens = 14200,
            messages = mutableListOf(
                DemoMessage(
                    id = "m-w1",
                    type = "user",
                    role = "user",
                    text = t(
                        "排查移动端切换 5G/Wi-Fi 时 WebSocket 偶发触发双连接的问题。",
                        "Investigate duplicate WebSocket sockets occasionally spawning when switching between 5G and Wi-Fi.",
                        "5G と Wi-Fi の切替時に WebSocket 接続が二重に張られる問題を調査して。",
                        zhHant = "排查行動端切換 5G/Wi-Fi 時 WebSocket 偶發觸發雙連線的問題。",
                        tr = "5G ve Wi-Fi geçişleri sırasında zaman zaman çift WebSocket bağlantısı açılması sorununu incele.",
                        ar = "تحقّق من سبب إنشاء اتصالات WebSocket مكررة أحياناً عند التبديل بين 5G وWi-Fi.",
                        uk = "Досліди, чому під час перемикання між 5G і Wi-Fi інколи створюються дублікати з'єднань WebSocket.",
                        he = "בדוק מדוע נוצרים לעיתים חיבורי WebSocket כפולים במעבר בין 5G ל-Wi-Fi.",
                        ms = "Siasat sebab soket WebSocket berganda kadangkala dibuka semasa bertukar antara 5G dan Wi-Fi."
                    ),
                    timestamp = isoNowOffset(-78)
                ),
                DemoMessage(
                    id = "m-w2",
                    type = "agent",
                    role = "assistant",
                    modelName = "Claude Sonnet 5.5",
                    text = t(
                        "已定位根因：旧连接 `onFailure` 回调晚于新连接建立，导致误触发额外重连。引入单调递增的 `connectionGeneration` 令牌后，过时回调已 100% 过滤，压测 500 次网络切换零重影连接。",
                        "Root cause isolated: stale `onFailure` callbacks from the prior socket fired after the new socket connected. Guarding callbacks with a monotonic `connectionGeneration` counter eliminated duplicate sockets across 500 simulated handoffs.",
                        "旧ソケットの遅延 `onFailure` コールバックが新規接続後に発火していたのが原因でした。単調増加する `connectionGeneration` ガードを導入し、500 回の切替テストで重複接続ゼロを確認済みです。",
                        zhHant = "已定位根因：舊連線 `onFailure` 回呼晚於新連線建立，導致誤觸發額外重連。導入單調遞增的 `connectionGeneration` 權杖後，過時回呼已 100% 過濾，壓測 500 次網路切換零重影連線。",
                        tr = "Kök neden belirlendi: önceki soketten gelen gecikmiş `onFailure` geri çağrıları, yeni soket bağlandıktan sonra tetikleniyordu. Geri çağrıları monoton artan bir `connectionGeneration` sayacıyla koruyarak 500 simüle ağ geçişinde çift bağlantı sorunu tamamen giderildi.",
                        ar = "تم تحديد السبب الجذري: كانت استدعاءات `onFailure` المتأخرة من المقبس السابق تُطلق بعد اتصال المقبس الجديد. بحماية الاستدعاءات بعدّاد `connectionGeneration` تصاعدي، اختفت الاتصالات المكررة تماماً عبر 500 تبديل شبكة محاكى.",
                        uk = "Першопричину знайдено: застарілі виклики `onFailure` від попереднього сокета спрацьовували вже після підключення нового. Захист через монотонний лічильник `connectionGeneration` повністю усунув дублікати на 500 симульованих перемиканнях мережі.",
                        he = "סיבת השורש זוהתה: קריאות `onFailure` מאוחרות מהשקע הקודם הופעלו לאחר שהשקע החדש התחבר. הגנה באמצעות מונה `connectionGeneration` עולה מנעה לחלוטין חיבורים כפולים ב-500 מעברי רשת מדומים.",
                        ms = "Punca utama dikenal pasti: panggilan balik `onFailure` lama daripada soket terdahulu dicetuskan selepas soket baharu bersambung. Melindungi panggilan balik dengan pembilang `connectionGeneration` monotonik menghapuskan soket berganda merentas 500 pertukaran rangkaian simulasi."
                    ),
                    timestamp = isoNowOffset(-38)
                )
            )
        )
    }

    fun handle(method: String, url: HttpUrl, requestBody: String?): HttpResponseData {
        val path = url.encodedPath
        synchronized(lock) {
            ensureSeededLocked()
        }

        return when {
            path == "/healthz" -> jsonOk(buildJsonObject {
                put("status", "ok")
                put("version", "1.3.1")
                put("demo", true)
            })

            path == "/gateway/status" -> jsonOk(buildJsonObject {
                put("ok", true)
                put("connected", true)
                put("demo", true)
                put("version", "1.3.1")
                put("gatewayVersion", "1.3.1")
                put("os", "darwin")
                put("platform", "macos")
                put("hostname", t("演示模式（本地离线）", "Demo Mode (Offline)", "デモモード（オフライン）", zhHant = "演示模式（本機離線）", tr = "Demo Modu (Çevrimdışı)", vi = "Chế độ Demo (Ngoại tuyến)", ko = "데모 모드 (오프라인)", ptBR = "Modo Demo (Offline)", ru = "Демо-режим (офлайн)", es = "Modo Demo (sin conexión)", de = "Demo-Modus (Offline)", fr = "Mode Démo (Hors ligne)", id = "Mode Demo (Offline)", th = "โหมดสาธิต (ออฟไลน์)", it = "Modalità demo (offline)", pl = "Tryb demo (offline)", ar = "الوضع التجريبي (غير متصل)", uk = "Демо-режим (офлайн)", he = "מצב הדגמה (לא מקוון)", ms = "Mod Demo (Luar Talian)"))
                put("upstream", "antigravity")
                put("upstreamConnected", true)
                put("capabilities", buildJsonArray {
                    add(JsonPrimitive("e2ee"))
                    add(JsonPrimitive("swarm"))
                    add(JsonPrimitive("quota"))
                    add(JsonPrimitive("background_tasks"))
                })
            })

            path == "/gateway/projects" && method == "GET" -> {
                val includeArchived = url.queryParameter("include_archived") == "1" || url.queryParameter("include_archived") == "true"
                val archivedOnly = url.queryParameter("archived") == "only" || url.queryParameter("archived") == "true"
                val arr = synchronized(lock) {
                    buildJsonArray {
                        for (p in projects) {
                            if (archivedOnly && !p.archived) continue
                            if (!includeArchived && !archivedOnly && p.archived) continue
                            val count = conversations.values.count { it.workspaceUri == p.uri }
                            add(buildJsonObject {
                                put("id", p.id)
                                put("name", p.name)
                                p.alias?.let { put("alias", it) }
                                put("uri", p.uri)
                                put("path", p.path)
                                put("isWorkspace", true)
                                put("archived", p.archived)
                                put("sessionCount", count)
                                put("lastActive", isoNowOffset(-2))
                            })
                        }
                    }
                }
                HttpResponseData(200, body = arr.toString())
            }

            path == "/gateway/projects/archive" && method == "POST" -> {
                val obj = parseBody(requestBody)
                val targetId = obj?.get("id")?.jsonPrimitive?.contentOrNull?.trim().orEmpty()
                val archived = obj?.get("archived")?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull() ?: true
                synchronized(lock) {
                    projects.find { it.id == targetId }?.archived = archived
                }
                notifyListMutated()
                jsonOk(buildJsonObject {
                    put("ok", true)
                    put("id", targetId)
                    put("archived", archived)
                })
            }

            path == "/gateway/projects/alias" -> {
                val obj = parseBody(requestBody)
                val targetPath = obj?.get("path")?.jsonPrimitive?.contentOrNull.orEmpty()
                val alias = obj?.get("alias")?.jsonPrimitive?.contentOrNull?.trim()
                synchronized(lock) {
                    projects.find { it.path == targetPath || it.uri == targetPath }?.alias =
                        alias?.takeIf { it.isNotEmpty() }
                }
                notifyListMutated()
                jsonOk(buildJsonObject { put("ok", true) })
            }

            path.endsWith("/GetAllCascadeTrajectories") -> {
                val payload = synchronized(lock) { buildTrajectoriesJsonLocked() }
                jsonOk(payload)
            }

            path == "/gateway/cascade/messages" -> {
                val cid = url.queryParameter("cascadeId").orEmpty()
                val payload = synchronized(lock) { buildMessagesJsonLocked(cid) }
                jsonOk(payload)
            }

            path == "/gateway/cascade/new" -> {
                val obj = parseBody(requestBody)
                val wsUri = obj?.get("workspaceUri")?.jsonPrimitive?.contentOrNull.orEmpty()
                val newId = "demo-chat-${convSeq.incrementAndGet()}"
                val proj = synchronized(lock) {
                    val found = projects.find { it.uri == wsUri }
                    val now = isoNowOffset(0)
                    conversations[newId] = DemoConversation(
                        id = newId,
                        title = t("新演示对话", "New Demo Conversation", "新しいデモ会話", zhHant = "新演示對話", tr = "Yeni Demo Sohbeti", ar = "محادثة تجريبية جديدة", uk = "Новий демо-чат", he = "שיחת הדגמה חדשה", ms = "Sembang Demo Baharu"),
                        workspaceName = found?.name ?: "Chat",
                        workspaceUri = found?.uri ?: "",
                        status = "IDLE",
                        branch = "main",
                        pinned = false,
                        needsInput = false,
                        stepCount = 0,
                        lastModifiedTime = now,
                        createdTime = now,
                        activeModel = "gemini-4-neon-high",
                        activeModelName = "Gemini 4 Neon (High)",
                        usedTokens = 0,
                        messages = mutableListOf()
                    )
                    found
                }
                notifyListMutated()
                jsonOk(buildJsonObject {
                    put("cascadeId", newId)
                    put("trajectoryId", newId)
                    put("workspaceName", proj?.name ?: "Chat")
                })
            }

            path.endsWith("/SendUserCascadeMessage") -> {
                val obj = parseBody(requestBody)
                val cid = obj?.get("cascadeId")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("trajectoryId")?.jsonPrimitive?.contentOrNull
                    ?: "demo-approval-01"
                val userText = extractUserMessageText(obj)
                if (userText.isNotBlank()) {
                    synchronized(lock) {
                        val conv = conversations[cid] ?: conversations.values.firstOrNull()
                        if (conv != null) {
                            val now = isoNowOffset(0)
                            if (conv.messages.isEmpty()) {
                                conv.title = userText.take(42)
                            }
                            conv.messages.add(
                                DemoMessage(
                                    id = "m-u-${msgSeq.incrementAndGet()}",
                                    type = "user",
                                    role = "user",
                                    text = userText,
                                    timestamp = now
                                )
                            )
                            conv.messages.add(
                                DemoMessage(
                                    id = "m-a-${msgSeq.incrementAndGet()}",
                                    type = "agent",
                                    role = "assistant",
                                    modelName = conv.activeModelName,
                                    text = t(
                                        zh = "已收到你在离线演示模式下的指令：「$userText」。\n\n当前处于**本地离线演示模式**（零网络请求）。当你配对电脑端开源网关 `mgy` 后，你的消息会经零知识端到端加密（E2EE）实时下发到本机运行的 Google Antigravity 智能体并流式回传真实代码改动。",
                                        zhHant = "已收到你在離線展示模式下的指令：「$userText」。\n\n目前處於**本機離線展示模式**（零網路請求）。配對電腦端開源閘道 `mgy` 後，訊息將透過零知識端對端加密（E2EE）即時傳送至本機 Google Antigravity 代理。",
                                        en = "Received your prompt in Offline Demo Mode: \"$userText\".\n\nYou are exploring the **local offline sandbox** (zero network requests). Once paired with your desktop `mgy` gateway, prompts stream end-to-end encrypted directly to your local Google Antigravity agent.",
                                        ja = "オフラインデモモードでメッセージを受信しました：「$userText」。\n\n現在は**ローカルオフライン環境**（通信なし）です。PC のオープンソースゲートウェイ `mgy` とペアリングすると、E2EE 暗号化でローカルの Google Antigravity エージェントとリアルタイム連携できます。",
                                        tr = "Çevrimdışı Demo Modu'nda talimatınız alındı: \"$userText\".\n\nŞu anda **yerel çevrimdışı sanal alanı** keşfediyorsunuz (ağ isteği gönderilmez). Masaüstü `mgy` ağ geçidinizle eşleştirdiğinizde, istemleriniz uçtan uca şifreli (E2EE) olarak doğrudan yerel Google Antigravity agent'ınıza akar.",
                                        ar = "تم استلام رسالتك في وضع العرض غير المتصل: «$userText».\n\nأنت تتصفح حالياً **بيئة محاكاة محلية غير متصلة** (دون أي طلبات شبكة). بعد الاقتران ببوابة `mgy` على حاسوبك، تُبث أوامرك بتشفير طرف لطرف (E2EE) مباشرةً إلى وكيل Google Antigravity المحلي.",
                                        uk = "Отримано вашу команду в офлайн демо-режимі: «$userText».\n\nЗараз ви досліджуєте **локальну офлайн-пісочницю** (без мережевих запитів). Після підключення до настільного шлюзу `mgy` команди передаються з наскрізним шифруванням (E2EE) безпосередньо до локального агента Google Antigravity.",
                                        he = "ההוראה שלך התקבלה במצב ההדגמה הלא מקוון: «$userText».\n\nאתה מתנסה כעת ב**ארגז חול מקומי לא מקוון** (ללא בקשות רשת). לאחר צימוד לשער `mgy` במחשבך, ההודעות יוזרמו בהצפנה מקצה לקצה (E2EE) ישירות לסוכן Google Antigravity המקומי.",
                                        ms = "Arahan anda diterima dalam Mod Demo Luar Talian: \"$userText\".\n\nAnda sedang meneroka **kotak pasir luar talian tempatan** (sifar permintaan rangkaian). Sebaik digandingkan dengan gerbang desktop `mgy`, arahan distrim secara tersulit hujung ke hujung (E2EE) terus kepada ejen Google Antigravity tempatan anda."
                                    ),
                                    timestamp = now
                                )
                            )
                            conv.stepCount += 2
                            conv.lastModifiedTime = now
                            conv.status = "IDLE"
                        }
                    }
                    notifyConversationMutated(cid)
                    notifyListMutated()
                }
                jsonOk(buildJsonObject { put("ok", true) })
            }

            path == "/gateway/cascade/interaction" -> {
                val obj = parseBody(requestBody)
                val cid = obj?.get("cascadeId")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("trajectoryId")?.jsonPrimitive?.contentOrNull
                    ?: "demo-approval-01"
                val allow = obj?.get("allow")?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull() ?: true
                val optionId = obj?.get("optionId")?.jsonPrimitive?.contentOrNull
                val skipped = obj?.get("skipped")?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull() ?: false
                synchronized(lock) {
                    val conv = conversations[cid]
                    if (conv != null) {
                        val wasAsk = conv.pendingInteraction?.get("type")?.jsonPrimitive?.contentOrNull == "ask_question"
                        conv.pendingInteraction = null
                        conv.needsInput = false
                        conv.status = "IDLE"
                        conv.lastModifiedTime = isoNowOffset(0)
                        conv.stepCount += 1
                        val replyText = when {
                            skipped -> t("已跳过当前交互步骤。", "Skipped the pending interaction.", "保留中の操作をスキップしました。", zhHant = "已略過目前互動步驟。", tr = "Bekleyen etkileşim atlandı.", ar = "تم تخطي التفاعل المعلّق.", uk = "Пропущено очікувану дію.", he = "הפעולה הממתינה דולגה.", ms = "Interaksi tertunda dilangkau.")
                            wasAsk -> t(
                                "已按你选择的灰度方案更新 `.github/workflows/deploy-canary.yml`（含自动 5xx 熔断回滚与健康探针），随时可以提交合并。",
                                "Updated `.github/workflows/deploy-canary.yml` with your selected rollout schedule and automated 5xx rollback guards.",
                                "選択された配信戦略で `.github/workflows/deploy-canary.yml`（5xx 自動ロールバック付き）を更新しました。",
                                zhHant = "已依你選擇的灰度方案更新 `.github/workflows/deploy-canary.yml`（含自動 5xx 熔斷回滾與健康探針），隨時可提交合併。",
                                tr = "`.github/workflows/deploy-canary.yml` dosyası seçtiğiniz dağıtım planı ve otomatik 5xx geri alma korumalarıyla güncellendi.",
                                ar = "تم تحديث `.github/workflows/deploy-canary.yml` وفق خطة الإطلاق المختارة مع حماية التراجع التلقائي ضد 5xx.",
                                uk = "Оновлено `.github/workflows/deploy-canary.yml` відповідно до обраного графіка випуску та автозахисту від 5xx.",
                                he = "הקובץ `.github/workflows/deploy-canary.yml` עודכן עם לוח ההפצה שבחרת והגנות שחזור אוטומטיות ל-5xx.",
                                ms = "Mengemas kini `.github/workflows/deploy-canary.yml` dengan jadual pelancaran pilihan anda dan pengawal undur balik 5xx automatik."
                            )
                            allow && optionId != "deny" && optionId != "2" -> t(
                                "已批准并完成执行 `./scripts/verify-jwks-rotation.sh --env staging`：\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\n全部步骤已完成 ✅",
                                "Approved and completed `./scripts/verify-jwks-rotation.sh --env staging`:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nAll verification checks passed ✅",
                                "`./scripts/verify-jwks-rotation.sh --env staging` の実行が完了しました：\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nすべての検証項目に合格しました ✅",
                                zhHant = "已核准並完成執行 `./scripts/verify-jwks-rotation.sh --env staging`：\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\n全部步驟已完成 ✅",
                                tr = "`./scripts/verify-jwks-rotation.sh --env staging` onaylandı ve tamamlandı:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nTüm doğrulama kontrolleri geçti ✅",
                                ar = "تمت الموافقة واكتمل تنفيذ `./scripts/verify-jwks-rotation.sh --env staging`:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nاجتازت جميع فحوصات التحقق بنجاح ✅",
                                uk = "Схвалено та виконано `./scripts/verify-jwks-rotation.sh --env staging`:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nУсі перевірки успішно пройдено ✅",
                                he = "אושר והושלם `./scripts/verify-jwks-rotation.sh --env staging`:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nכל בדיקות האימות עברו בהצלחה ✅",
                                ms = "Diluluskan dan selesai menjalankan `./scripts/verify-jwks-rotation.sh --env staging`:\n\n```text\n[OK] Active + previous JWKS keys loaded (grace=15m)\n[OK] 1000/1000 concurrent requests returned HTTP 200 (0 errors)\n[OK] P99 verification latency: 1.4 ms\n```\n\nSemua semakan pengesahan lulus ✅"
                            )
                            else -> t(
                                "已按要求拒绝执行该预发脚本，本地代码更改保持不动，等待你的下一步指示。",
                                "Command rejected as requested. No staging script was executed; your local diff remains intact.",
                                "コマンド実行を拒否しました。ステージングスクリプトは実行せず、ローカル差分を保持しています。",
                                zhHant = "已依要求拒絕執行該預發腳本，本機程式碼變更維持不動，等待你的下一步指示。",
                                tr = "Komut isteğiniz üzerine reddedildi. Staging betiği çalıştırılmadı; yerel Diff değişiklikleriniz korundu.",
                                ar = "تم رفض تنفيذ الأمر حسب طلبك. لم يُشغّل سكربت التجربة، وبقيت تعديلاتك المحلية سليمة.",
                                uk = "Команду відхилено за вашим запитом. Скрипт staging не запускався; локальні зміни збережено.",
                                he = "הפקודה נדחתה לבקשתך. סקריפט ה-staging לא הופעל; השינויים המקומיים שלך נשמרו.",
                                ms = "Arahan ditolak seperti diminta. Tiada skrip staging dijalankan; perubahan tempatan anda kekal utuh."
                            )
                        }
                        conv.messages.add(
                            DemoMessage(
                                id = "m-i-${msgSeq.incrementAndGet()}",
                                type = "agent",
                                role = "assistant",
                                modelName = conv.activeModelName,
                                text = replyText,
                                timestamp = conv.lastModifiedTime
                            )
                        )
                    }
                }
                notifyConversationMutated(cid)
                notifyListMutated()
                jsonOk(buildJsonObject { put("ok", true) })
            }

            path.endsWith("/DeleteCascadeTrajectory") -> {
                val obj = parseBody(requestBody)
                val cid = obj?.get("cascadeId")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("trajectoryId")?.jsonPrimitive?.contentOrNull
                if (!cid.isNullOrBlank()) {
                    synchronized(lock) { conversations.remove(cid) }
                    notifyListMutated()
                }
                jsonOk(buildJsonObject { put("ok", true) })
            }

            path.endsWith("/UpdateConversationAnnotations") -> {
                val obj = parseBody(requestBody)
                val targetIds = buildList {
                    obj?.get("cascadeId")?.jsonPrimitive?.contentOrNull
                        ?.trim()
                        ?.takeIf { it.isNotEmpty() }
                        ?.let { add(it) }
                    (obj?.get("cascadeIds") as? JsonArray)?.forEach { el ->
                        el.jsonPrimitive.contentOrNull
                            ?.trim()
                            ?.takeIf { it.isNotEmpty() }
                            ?.let { add(it) }
                    }
                }.distinct()
                val ann = obj?.get("annotations")?.jsonObject
                if (targetIds.isNotEmpty() && ann != null) {
                    var mutated = false
                    synchronized(lock) {
                        for (cid in targetIds) {
                            val conv = conversations[cid] ?: continue
                            mutated = true
                            ann["pinned"]?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull()?.let { conv.pinned = it }
                            ann["markedAsUnread"]?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull()?.let { conv.markedAsUnread = it }
                            ann["lastUserViewTime"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let { conv.lastUserViewTime = it }
                            ann["title"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let { conv.title = it }
                            ann["projectId"]?.jsonPrimitive?.contentOrNull?.trim()?.let { pid ->
                                if (pid == "outside-of-project" || pid.isEmpty()) {
                                    conv.projectId = null
                                    conv.workspaceUri = ""
                                    conv.workspaceName = "Chat"
                                } else {
                                    conv.projectId = pid
                                    val targetProj = projects.find { it.id == pid }
                                    if (targetProj != null) {
                                        conv.workspaceUri = targetProj.uri
                                        conv.workspaceName = targetProj.alias ?: targetProj.name
                                    }
                                }
                            }
                        }
                    }
                    if (mutated) {
                        notifyListMutated()
                    }
                }
                jsonOk(buildJsonObject { put("ok", true) })
            }

            path == "/api/v1/cockpit/quotas" || path == "/api/v1/cockpit/refresh" -> {
                val payload = synchronized(lock) { buildQuotasJsonLocked() }
                jsonOk(payload)
            }

            path == "/api/v1/cockpit/switch" -> {
                val obj = parseBody(requestBody)
                val targetId = obj?.get("account_id")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("id")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("email")?.jsonPrimitive?.contentOrNull
                synchronized(lock) {
                    if (targetId == "demo-pro-2" || targetId == "ci.backup@example.com") {
                        activeAccountId = "demo-pro-2"
                    } else if (targetId == "demo-ultra-1" || targetId == "alex.dev@example.com") {
                        activeAccountId = "demo-ultra-1"
                    }
                }
                notifyListMutated()
                jsonOk(synchronized(lock) { buildQuotasJsonLocked() })
            }

            path == "/api/v1/cockpit/claim-banked-reset" -> {
                val obj = parseBody(requestBody)
                val resetId = obj?.get("reset_id")?.jsonPrimitive?.contentOrNull
                    ?: obj?.get("resetId")?.jsonPrimitive?.contentOrNull
                    ?: ""
                val ok = synchronized(lock) {
                    if (activeAccountId == "demo-ultra-1" && resetId == "demo-reset-ultra-all" && demoUltraBankedRemaining > 0 && !demoUltraQuotaRestored) {
                        demoUltraBankedRemaining -= 1
                        demoUltraQuotaRestored = true
                        true
                    } else {
                        false
                    }
                }
                if (!ok) {
                    HttpResponseData(
                        statusCode = 409,
                        body = buildJsonObject {
                            put("error", "This banked reset cannot be redeemed right now.")
                            put("code", "NOT_CLAIMABLE")
                        }.toString()
                    )
                } else {
                    notifyListMutated()
                    jsonOk(synchronized(lock) { buildQuotasJsonLocked() })
                }
            }

            path == "/api/v1/cockpit/auto-switch" -> {
                if (method == "POST" || method == "PUT") {
                    val obj = parseBody(requestBody)
                    synchronized(lock) {
                        obj?.get("enabled")?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull()?.let { autoSwitchEnabled = it }
                        obj?.get("threshold_percent")?.jsonPrimitive?.contentOrNull?.toDoubleOrNull()?.let { autoSwitchThreshold = it }
                    }
                }
                jsonOk(buildJsonObject {
                    put("cockpit_installed", true)
                    put("config", buildJsonObject {
                        put("enabled", autoSwitchEnabled)
                        put("target_bucket", "gemini_5h")
                        put("threshold_percent", autoSwitchThreshold)
                        put("wait_until_idle", true)
                        put("strategy", "highest_quota")
                    })
                    put("status", buildJsonObject {
                        put("state", if (autoSwitchEnabled) "watching" else "disabled")
                    })
                })
            }

            path == "/api/v1/cockpit/quota-warmup" -> {
                if (method == "POST" || method == "PUT") {
                    val obj = parseBody(requestBody)
                    synchronized(lock) {
                        obj?.get("enabled")?.jsonPrimitive?.contentOrNull?.toBooleanStrictOrNull()?.let { warmupEnabled = it }
                        obj?.get("mode")?.jsonPrimitive?.contentOrNull?.takeIf { it == "smart" || it == "scheduled" }?.let { warmupMode = it }
                        obj?.get("active_start")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let { warmupStart = it }
                        obj?.get("active_end")?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let { warmupEnd = it }
                        obj?.get("max_triggers_per_day")?.jsonPrimitive?.contentOrNull?.toIntOrNull()?.takeIf { it in 1..4 }?.let { warmupMaxPerDay = it }
                        (obj?.get("scheduled_times") as? JsonArray)?.mapNotNull { it.jsonPrimitive.contentOrNull?.takeIf { s -> s.isNotBlank() } }
                            ?.distinct()?.sorted()?.take(4)?.takeIf { it.isNotEmpty() }?.let { warmupSlots = it }
                    }
                }
                val st = when {
                    !warmupEnabled -> "disabled"
                    warmupTriggersToday >= warmupMaxPerDay -> "daily_cap_reached"
                    warmupLastTriggerAt > 0L -> "triggered"
                    else -> "watching"
                }
                jsonOk(buildJsonObject {
                    put("config", buildJsonObject {
                        put("enabled", warmupEnabled)
                        put("mode", warmupMode)
                        put("active_start", warmupStart)
                        put("active_end", warmupEnd)
                        put("scheduled_times", buildJsonArray { warmupSlots.forEach { add(JsonPrimitive(it)) } })
                        put("max_triggers_per_day", warmupMaxPerDay)
                        put("min_weekly_remaining_pct", 5.0)
                        put("model_id", "gemini-4-hydrogen-low")
                    })
                    put("status", buildJsonObject {
                        put("state", st)
                        put("triggers_today", warmupTriggersToday)
                        put("last_cleanup_ok", warmupLastTriggerAt > 0L)
                        if (warmupLastTriggerAt > 0L) {
                            put("last_trigger_at", warmupLastTriggerAt)
                            put("last_trigger_duration_ms", warmupLastDurationMs)
                            put("last_trigger_model", "gemini-4-hydrogen-low")
                        } else if (warmupMode == "scheduled" && warmupSlots.isNotEmpty()) {
                            put("next_check_hint", warmupSlots.first())
                        }
                    })
                })
            }

            path == "/api/v1/cockpit/quota-warmup/trigger" -> {
                synchronized(lock) {
                    warmupTriggersToday += 1
                    warmupLastTriggerAt = System.currentTimeMillis()
                    warmupLastDurationMs = 3180L
                }
                val st = if (!warmupEnabled) "disabled" else if (warmupTriggersToday >= warmupMaxPerDay) "daily_cap_reached" else "triggered"
                jsonOk(buildJsonObject {
                    put("config", buildJsonObject {
                        put("enabled", warmupEnabled)
                        put("mode", warmupMode)
                        put("active_start", warmupStart)
                        put("active_end", warmupEnd)
                        put("scheduled_times", buildJsonArray { warmupSlots.forEach { add(JsonPrimitive(it)) } })
                        put("max_triggers_per_day", warmupMaxPerDay)
                        put("min_weekly_remaining_pct", 5.0)
                        put("model_id", "gemini-4-hydrogen-low")
                    })
                    put("status", buildJsonObject {
                        put("state", st)
                        put("triggers_today", warmupTriggersToday)
                        put("last_trigger_at", warmupLastTriggerAt)
                        put("last_trigger_duration_ms", warmupLastDurationMs)
                        put("last_trigger_model", "gemini-4-hydrogen-low")
                        put("last_cleanup_ok", true)
                        put("last_manual", true)
                    })
                    put("trigger_result", buildJsonObject {
                        put("ok", true)
                        put("model_id", "gemini-4-hydrogen-low")
                        put("model_enum", "MODEL_PLACEHOLDER_M527")
                        put("duration_ms", warmupLastDurationMs)
                        put("cleanup_ok", true)
                    })
                })
            }

            path == "/api/v1/cockpit/tokens/history" -> jsonOk(buildTokenHistoryJson())

            path == "/gateway/models" -> jsonOk(buildJsonObject {
                put("models", buildJsonArray {
                    fun addModel(id: String, name: String, provider: String, tag: String? = "New") {
                        add(buildJsonObject {
                            put("id", id)
                            put("name", name)
                            put("displayName", name)
                            put("provider", provider)
                            put("supportsImages", true)
                            put("thinking", true)
                            if (tag != null) put("tag", tag)
                        })
                    }
                    addModel("gemini-4-neon-xhigh", "Gemini 4 Neon (XHigh)", "gemini")
                    addModel("gemini-4-neon-high", "Gemini 4 Neon (High)", "gemini")
                    addModel("gemini-4-neon-medium", "Gemini 4 Neon (Medium)", "gemini")
                    addModel("gemini-4-carbon-high", "Gemini 4 Carbon (High)", "gemini")
                    addModel("gemini-4-argon-high", "Gemini 4 Argon (High)", "gemini")
                    addModel("gemini-4-hydrogen-high", "Gemini 4 Hydrogen (High)", "gemini")
                    addModel("gemini-3.8-flash-high", "Gemini 3.8 Flash (High)", "gemini", tag = null)
                    addModel("claude-opus-5-5-high", "Claude Opus 5.5 (High)", "claude")
                    addModel("claude-opus-5-5-medium", "Claude Opus 5.5 (Medium)", "claude")
                    addModel("claude-opus-5-5-low", "Claude Opus 5.5 (Low)", "claude")
                    addModel("claude-sonnet-5-5-high", "Claude Sonnet 5.5 (High)", "claude")
                    addModel("claude-sonnet-5-5-medium", "Claude Sonnet 5.5 (Medium)", "claude")
                    addModel("gemini-pro-orchestrator-neon", "Orchestrator (Neon)", "orchestrator")
                })
                put("defaults", buildJsonObject {
                    put("gemini", "gemini-4-neon-high")
                    put("claude", "claude-opus-5-5-high")
                    put("orchestrator", "gemini-pro-orchestrator-neon")
                })
                put("live", true)
            })

            path == "/gateway/tasks/background" -> jsonOk(buildJsonObject {
                put("tasks", buildJsonArray {
                    add(buildJsonObject {
                        put("id", "demo-task-1")
                        put("cascadeId", "demo-swarm-04")
                        put("conversationTitle", conversations["demo-swarm-04"]?.title ?: "Swarm Audit")
                        put("workspaceName", "multigravity")
                        put("title", "go test -race ./internal/relay/...")
                        put("command", "go test -race ./internal/relay/...")
                        put("status", "running")
                        put("startedAt", isoNowOffset(-3))
                    })
                })
            })

            path.endsWith("/GetMcpServerStates") -> jsonOk(buildJsonObject {
                put("states", buildJsonArray {
                    add(buildJsonObject {
                        put("spec", buildJsonObject {
                            put("serverName", "github-mcp")
                        })
                        put("status", "MCP_SERVER_STATUS_CONNECTED")
                        put("tools", buildJsonArray {
                            add(buildJsonObject {
                                put("name", "search_issues")
                                put("serverName", "github-mcp")
                            })
                            add(buildJsonObject {
                                put("name", "create_pull_request")
                                put("serverName", "github-mcp")
                            })
                        })
                    })
                    add(buildJsonObject {
                        put("spec", buildJsonObject {
                            put("serverName", "postgres-readonly")
                        })
                        put("status", "MCP_SERVER_STATUS_CONNECTED")
                        put("tools", buildJsonArray {
                            add(buildJsonObject {
                                put("name", "explain_query")
                                put("serverName", "postgres-readonly")
                            })
                        })
                    })
                })
            })

            path.endsWith("/GetAllSkills") -> jsonOk(buildJsonObject {
                put("skills", buildJsonArray {
                    add(buildJsonObject {
                        put("name", "code-review")
                        put("description", t("安全与并发缺陷代码审查技能", "Security & concurrency code review skill", "セキュリティ・並行処理レビュー", zhHant = "安全與並行缺陷程式碼審查技能", tr = "Güvenlik ve eşzamanlılık kod inceleme Skill'i", ar = "مهارة مراجعة الشيفرة للأمان والتزامن", uk = "Навичка перевірки коду на безпеку й паралелізм", he = "מיומנות סקירת קוד לאבטחה ומקביליות", ms = "Kemahiran semakan kod keselamatan & keserentakan"))
                    })
                    add(buildJsonObject {
                        put("name", "release-checklist")
                        put("description", t("跨平台版本发布前检查清单", "Cross-platform pre-release audit checklist", "クロスプラットフォームリリース監査", zhHant = "跨平台版本發布前檢查清單", tr = "Çoklu platform sürüm öncesi denetim listesi", ar = "قائمة تدقيق ما قبل الإصدار متعددة المنصات", uk = "Кросплатформний чекліст перевірки перед релізом", he = "רשימת בדיקה טרום-שחרור חוצת-פלטפורמות", ms = "Senarai semak audit pra-keluaran merentas platform"))
                    })
                })
            })

            path == "/gateway/slash-commands" -> jsonOk(buildJsonObject {
                put("commands", buildJsonArray {
                    add(buildJsonObject {
                        put("name", "plan")
                        put("description", t("先制定分步计划再动手修改", "Plan step-by-step before editing", "編集前にステップ計画を作成", zhHant = "先制定分步計畫再動手修改", tr = "Düzenlemeden önce adım adım planla", ar = "ضع خطة خطوة بخطوة قبل التعديل", uk = "Складіть покроковий план перед редагуванням", he = "תכנן צעד-אחר-צעד לפני עריכה", ms = "Rancang langkah demi langkah sebelum menyunting"))
                    })
                    add(buildJsonObject {
                        put("name", "swarm")
                        put("description", t("启动多智能体并行协同审计", "Coordinate parallel sub-agents", "マルチエージェント並列監査", zhHant = "啟動多智慧體並行協同審計", tr = "Paralel Subagent ekibini koordine et", ar = "تنسيق وكلاء فرعيين متوازيين للتدقيق", uk = "Координуйте паралельних субагентів", he = "תאם תת-סוכנים מקבילים לביקורת", ms = "Selaras subejen selari untuk audit"))
                    })
                    add(buildJsonObject {
                        put("name", "compact")
                        put("description", t("压缩当前会话上下文窗口", "Compact conversation context window", "コンテキストウィンドウを圧縮", zhHant = "壓縮目前對話上下文視窗", tr = "Sohbet bağlam penceresini sıkıştır", ar = "ضغط نافذة سياق المحادثة الحالية", uk = "Стисніть контекстне вікно чату", he = "דחוס את חלון ההקשר של השיחה", ms = "Mampatkan tetingkap konteks sembang"))
                    })
                })
            })

            path == "/gateway/ai-assist/prefs" -> jsonOk(buildJsonObject {
                put("enabled", false)
                put("demo", true)
            })

            path == "/gateway/permissions" || path == "/gateway/cascade/permissions" -> {
                val parsed = runCatching { requestBody?.takeIf { it.isNotBlank() }?.let { Json.parseToJsonElement(it).jsonObject } }.getOrNull()
                val cid = parsed?.get("cascadeId")?.jsonPrimitive?.contentOrNull?.trim()
                    ?: url.queryParameter("cascadeId")?.trim().orEmpty()
                if (method == "POST" && parsed != null) {
                    val reqMode = parsed["mode"]?.jsonPrimitive?.contentOrNull?.trim()?.lowercase().orEmpty()
                    if (cid.isNotEmpty()) {
                        setDemoCascadePermission(cid, reqMode)
                    }
                }
                val overrideMode = synchronized(lock) { demoCascadePermissions[cid] }
                val effectiveMode = overrideMode ?: "strict"
                val preset = when (effectiveMode) {
                    "strict" -> "strict"
                    "default" -> "sandbox"
                    else -> "auto"
                }
                jsonOk(buildJsonObject {
                    put("ok", true)
                    put("preset", preset)
                    put("mode", effectiveMode)
                    put("effectiveMode", effectiveMode)
                    put("globalMode", "strict")
                    if (cid.isNotEmpty()) {
                        put("cascadeId", cid)
                        if (overrideMode != null) {
                            put("cascadeMode", overrideMode)
                            put("isCascadeOverride", true)
                        } else {
                            put("isCascadeOverride", false)
                        }
                    }
                    put("consolidatedPresets", true)
                })
            }

            path == "/gateway/plugins" -> jsonOk(buildJsonObject {
                put("plugins", buildJsonArray {})
                put(
                    "uiEntrypoints",
                    buildJsonArray {
                        for (ep in PluginUIEntrypointStore.demoEntrypoints()) {
                            add(
                                buildJsonObject {
                                    put("id", ep.id)
                                    put("kind", ep.kind)
                                    put("pluginId", ep.pluginId)
                                    put("pluginName", ep.pluginName)
                                    put("serverName", ep.serverName)
                                    put("toolName", ep.toolName)
                                    put("resourceUri", ep.resourceUri)
                                    put("sidecarId", ep.sidecarId)
                                    put("title", ep.title)
                                    put("description", ep.description)
                                    put("hasGlobal", ep.hasGlobal)
                                    put("hasAuxPane", ep.hasAuxPane)
                                    put("globalTitle", ep.globalTitle)
                                    put("auxPaneTitle", ep.auxPaneTitle)
                                    put("hideFloatingComposer", ep.hideFloatingComposer)
                                }
                            )
                        }
                    }
                )
            })
            path == "/gateway/mcp/app/launch" -> {
                val obj = parseBody(requestBody)
                val server = obj?.get("serverName")?.jsonPrimitive?.contentOrNull.orEmpty()
                val tool = obj?.get("toolName")?.jsonPrimitive?.contentOrNull.orEmpty()
                val resultJson = buildJsonObject {
                    put("content", buildJsonArray {
                        add(buildJsonObject {
                            put("type", "text")
                            put("text", "Demo MCP App launched ($server:$tool)")
                        })
                    })
                }.toString()
                jsonOk(buildJsonObject {
                    put("ok", true)
                    put("serverName", server)
                    put("toolName", tool)
                    put("callToolResultJson", resultJson)
                })
            }
            path == "/gateway/mcp/app/resource" -> jsonOk(buildJsonObject {
                put("ok", true)
                put("html", "<!doctype html><html><body>Demo MCP App</body></html>")
            })
            path == "/gateway/memories" -> jsonOk(buildJsonObject { put("memories", buildJsonArray {}) })
            path == "/gateway/terminals" -> jsonOk(buildJsonObject { put("terminals", buildJsonArray {}) })
            path == "/api/v1/auth/ws-ticket" -> jsonOk(buildJsonObject {
                put("ticket", "demo-offline-ticket")
                put("expires_in", 60)
            })

            else -> jsonOk(buildJsonObject { put("ok", true) })
        }
    }

    /** Direct snapshot helper for [StreamWebSocketClient] in Demo Mode (zero socket I/O). */
    fun streamPayloadJson(cascadeId: String): String {
        synchronized(lock) {
            ensureSeededLocked()
            return buildMessagesJsonLocked(cascadeId).toString()
        }
    }

    private fun buildTrajectoriesJsonLocked(): JsonObject {
        val archivedProjectIds = projects.asSequence()
            .filter { it.archived }
            .map { it.id.trim() }
            .filter { it.isNotEmpty() }
            .toSet()
        val projectIdByUri = HashMap<String, String>()
        if (archivedProjectIds.isNotEmpty()) {
            for (p in projects) {
                val uri = p.uri.trim()
                if (uri.isEmpty()) continue
                if (!projectIdByUri.containsKey(uri) || !p.archived) {
                    projectIdByUri[uri] = p.id
                }
            }
        }
        return buildJsonObject {
            put(
                "trajectorySummaries",
                buildJsonObject {
                    for ((id, c) in conversations) {
                        if (archivedProjectIds.isNotEmpty()) {
                            val rawPid = c.projectId?.trim().orEmpty()
                            if (rawPid != "outside-of-project") {
                                val effectivePid = if (rawPid.isNotEmpty()) rawPid else projectIdByUri[c.workspaceUri.trim()].orEmpty()
                                if (effectivePid.isNotEmpty() && archivedProjectIds.contains(effectivePid)) {
                                    continue
                                }
                            }
                        }
                        val rawStatus = when (c.status) {
                            "ACTION" -> "CASCADE_RUN_STATUS_WAITING_FOR_USER"
                            "RUNNING" -> "CASCADE_RUN_STATUS_RUNNING"
                            else -> "CASCADE_RUN_STATUS_IDLE"
                        }
                        put(
                            id,
                            buildJsonObject {
                                put("summary", c.title)
                                put("stepCount", c.stepCount)
                                put("lastModifiedTime", c.lastModifiedTime)
                                put("createdTime", c.createdTime)
                                put("trajectoryId", c.id)
                                put("status", rawStatus)
                                if (c.workspaceUri.isNotBlank()) {
                                    put(
                                        "workspaces",
                                        buildJsonArray {
                                            add(buildJsonObject {
                                                put("workspaceFolderAbsoluteUri", c.workspaceUri)
                                            })
                                        }
                                    )
                                }
                                put("annotations", buildJsonObject {
                                    put("pinned", c.pinned)
                                    put("markedAsUnread", c.markedAsUnread)
                                    c.lastUserViewTime?.takeIf { it.isNotBlank() }?.let { put("lastUserViewTime", it) }
                                    c.projectId?.takeIf { it.isNotBlank() }?.let { put("projectId", it) }
                                })
                                put("needsInput", c.needsInput)
                                put("workspaceName", c.workspaceName)
                                put("currentBranch", c.branch)
                                put("hasRunningTasks", c.hasRunningTasks)
                                put("runningTaskCount", c.runningTaskCount)
                                put("hasSwarm", c.hasSwarm)
                                put("swarmWorkingCount", c.swarmWorkingCount)
                                put("swarmTotalMembers", c.swarmTotalMembers)
                                put("backgroundTaskCount", c.backgroundTaskCount)
                            }
                        )
                    }
                }
            )
        }
    }

    private fun buildMessagesJsonLocked(cascadeId: String): JsonObject {
        val conv = conversations[cascadeId] ?: conversations.values.first()
        val rev = revCounter.incrementAndGet()
        return buildJsonObject {
            put("type", "init")
            put("rev", rev)
            put("cascadeId", conv.id)
            put("title", conv.title)
            put("status", conv.status)
            put("duration", "2m 14s")
            put("totalSteps", conv.stepCount)
            put("totalTools", 6)
            put("totalMessages", conv.messages.size)
            put("isFullSnapshot", true)
            if (conv.workspaceUri.isNotBlank()) put("workspaceUri", conv.workspaceUri)
            put("activeModel", conv.activeModel)
            put("activeModelName", conv.activeModelName)
            put("startedAt", conv.createdTime)
            put("contextMeter", buildJsonObject {
                put("usedTokens", conv.usedTokens)
                put("maxTokens", 200000)
                put("percentage", (conv.usedTokens * 100.0) / 200000.0)
            })
            conv.activePlan?.let { put("activePlan", it) }
            conv.pendingInteraction?.let { put("pendingInteraction", it) }
            put(
                "messages",
                buildJsonArray {
                    conv.messages.forEachIndexed { idx, m ->
                        add(buildJsonObject {
                            put("id", m.id)
                            put("stepIndex", idx)
                            put("type", m.type)
                            put("role", m.role)
                            put("text", m.text)
                            put("content", m.text)
                            put("timestamp", m.timestamp)
                            m.modelName?.let { put("modelName", it) }
                            m.toolCount?.let { put("toolCount", it) }
                            m.toolNames?.let { names ->
                                put("toolNames", buildJsonArray { names.forEach { add(JsonPrimitive(it)) } })
                            }
                            m.focusText?.let { put("focusText", it) }
                        })
                    }
                }
            )
        }
    }

    private fun buildQuotasJsonLocked(): JsonObject {
        val nowSec = System.currentTimeMillis() / 1000L
        val ultra = buildJsonObject {
            put("id", "demo-ultra-1")
            put("email", "alex.dev@example.com")
            put("name", t("主力号 (演示)", "Alex (Demo)", "メイン (デモ)", zhHant = "主力帳號 (演示)", tr = "Ana Hesap (Demo)", vi = "Tài khoản chính (Demo)", ko = "메인 계정 (데모)", ptBR = "Conta Principal (Demo)", ru = "Основной (Демо)", es = "Principal (Demo)", de = "Hauptkonto (Demo)", fr = "Principal (Démo)", id = "Utama (Demo)", th = "บัญชีหลัก (สาธิต)", it = "Principale (Demo)", pl = "Główne (Demo)", ar = "الرئيسي (تجريبي)", uk = "Основний (Демо)", he = "ראשי (הדגמה)", ms = "Utama (Demo)"))
            put("subscription_tier", "ULTRA")
            put("is_current", activeAccountId == "demo-ultra-1")
            put("gemini_5h", buildJsonObject {
                put("remaining_fraction", if (demoUltraQuotaRestored) 1.0 else 0.86)
                put("remaining_percent", if (demoUltraQuotaRestored) 100.0 else 86.0)
                put("reset_time", isoNowOffset(222))
                put("reset_friendly", "3h 42m")
            })
            put("gemini_weekly", buildJsonObject {
                put("remaining_fraction", if (demoUltraQuotaRestored) 1.0 else 0.74)
                put("remaining_percent", if (demoUltraQuotaRestored) 100.0 else 74.0)
                put("reset_time", isoNowOffset(5775))
                put("reset_friendly", "4d 0h")
            })
            put("claude_5h", buildJsonObject {
                put("remaining_fraction", if (demoUltraQuotaRestored) 1.0 else 0.62)
                put("remaining_percent", if (demoUltraQuotaRestored) 100.0 else 62.0)
                put("reset_time", isoNowOffset(138))
                put("reset_friendly", "2h 18m")
            })
            put("claude_weekly", buildJsonObject {
                put("remaining_fraction", if (demoUltraQuotaRestored) 1.0 else 0.81)
                put("remaining_percent", if (demoUltraQuotaRestored) 100.0 else 81.0)
                put("reset_time", isoNowOffset(6720))
                put("reset_friendly", "4d 16h")
            })
            put("banked_resets", buildJsonArray {
                if (demoUltraBankedRemaining > 0) {
                    add(buildJsonObject {
                        put("reset_id", "demo-reset-ultra-all")
                        put("display_label", t("额度重置卡", "Quota Reset", "クォータリセット", zhHant = "額度重設卡", tr = "Kota Sıfırlama", vi = "Đặt lại hạn mức", ko = "할당량 초기화", ptBR = "Redefinição de Cota", ru = "Сброс квоты", es = "Reinicio de cuota", de = "Kontingent-Reset", fr = "Réinitialisation du quota", id = "Reset Kuota", th = "รีเซ็ตโควตา", it = "Reset quota", pl = "Reset limitu", ar = "إعادة تعيين الحصة", uk = "Скидання квоти", he = "איפוס מכסה", ms = "Set Semula Kuota"))
                        put("expire_time", isoNowOffset(14L * 24L * 60L))
                        put("claimable", !demoUltraQuotaRestored)
                        if (demoUltraQuotaRestored) {
                            put("ineligible_reason", "USAGE_BELOW_THRESHOLD")
                        }
                        put("remaining_count", demoUltraBankedRemaining)
                        put("bucket_ids", buildJsonArray {
                            add(JsonPrimitive("gemini-5h"))
                            add(JsonPrimitive("gemini-weekly"))
                            add(JsonPrimitive("3p-5h"))
                            add(JsonPrimitive("3p-weekly"))
                        })
                    })
                }
            })
            put("updated_at", nowSec)
        }
        val pro = buildJsonObject {
            put("id", "demo-pro-2")
            put("email", "ci.backup@example.com")
            put("name", t("备用号 Pro (演示)", "Backup Pro (Demo)", "予備 Pro (デモ)", zhHant = "備用帳號 Pro (演示)", tr = "Yedek Pro (Demo)", vi = "Dự phòng Pro (Demo)", ko = "예비 Pro (데모)", ptBR = "Backup Pro (Demo)", ru = "Резервный Pro (Демо)", es = "Respaldo Pro (Demo)", de = "Backup Pro (Demo)", fr = "Secours Pro (Démo)", id = "Cadangan Pro (Demo)", th = "สำรอง Pro (สาธิต)", it = "Riserva Pro (Demo)", pl = "Zapasowe Pro (Demo)", ar = "احتياطي Pro (تجريبي)", uk = "Резервний Pro (Демо)", he = "גיבוי Pro (הדגמה)", ms = "Sandaran Pro (Demo)"))
            put("subscription_tier", "PRO")
            put("is_current", activeAccountId == "demo-pro-2")
            put("gemini_5h", buildJsonObject {
                put("remaining_fraction", 1.0)
                put("remaining_percent", 100.0)
                put("reset_time", isoNowOffset(300))
                put("reset_friendly", t("已就绪", "Ready", "準備完了", zhHant = "已就緒", tr = "Hazır", vi = "Sẵn sàng", ko = "준비됨", ptBR = "Pronto", ru = "Готово", es = "Listo", de = "Bereit", fr = "Prêt", id = "Siap", th = "พร้อมใช้งาน", it = "Pronto", pl = "Gotowe", ar = "جاهز", uk = "Готово", he = "מוכן", ms = "Sedia"))
            })
            put("gemini_weekly", buildJsonObject {
                put("remaining_fraction", 0.94)
                put("remaining_percent", 94.0)
                put("reset_time", isoNowOffset(8400))
                put("reset_friendly", "5d 20h")
            })
            put("claude_5h", buildJsonObject {
                put("remaining_fraction", 0.95)
                put("remaining_percent", 95.0)
                put("reset_time", isoNowOffset(290))
                put("reset_friendly", "4h 50m")
            })
            put("claude_weekly", buildJsonObject {
                put("remaining_fraction", 0.91)
                put("remaining_percent", 91.0)
                put("reset_time", isoNowOffset(8400))
                put("reset_friendly", "5d 20h")
            })
            put("banked_resets", buildJsonArray {
                add(buildJsonObject {
                    put("reset_id", "demo-reset-pro-all")
                    put("display_label", t("额度重置卡", "Quota Reset", "クォータリセット", zhHant = "額度重設卡", tr = "Kota Sıfırlama", vi = "Đặt lại hạn mức", ko = "할당량 초기화", ptBR = "Redefinição de Cota", ru = "Сброс квоты", es = "Reinicio de cuota", de = "Kontingent-Reset", fr = "Réinitialisation du quota", id = "Reset Kuota", th = "รีเซ็ตโควตา", it = "Reset quota", pl = "Reset limitu", ar = "إعادة تعيين الحصة", uk = "Скидання квоти", he = "איפוס מכסה", ms = "Set Semula Kuota"))
                    put("expire_time", isoNowOffset(9L * 24L * 60L))
                    put("claimable", false)
                    put("ineligible_reason", "USAGE_BELOW_THRESHOLD")
                    put("remaining_count", 1)
                    put("bucket_ids", buildJsonArray {
                        add(JsonPrimitive("gemini-5h"))
                        add(JsonPrimitive("gemini-weekly"))
                        add(JsonPrimitive("3p-5h"))
                        add(JsonPrimitive("3p-weekly"))
                    })
                })
            })
            put("updated_at", nowSec)
        }
        val current = if (activeAccountId == "demo-pro-2") pro else ultra
        return buildJsonObject {
            put("updated_at", nowSec)
            put("source", "demo_offline")
            put("cockpit_installed", true)
            put("current_account", current)
            put("accounts", buildJsonArray {
                add(ultra)
                add(pro)
            })
        }
    }

    private fun buildTokenHistoryJson(): JsonObject {
        val nowMs = System.currentTimeMillis()
        val daily = buildJsonArray {
            val weights = longArrayOf(420_000, 680_000, 510_000, 950_000, 1_120_000, 390_000, 840_000)
            for (d in -13..0) {
                val tot = weights[Math.floorMod(d, weights.size)]
                add(buildJsonObject {
                    put("date", dateOffsetDays(d))
                    put("total", tot)
                    put("input", (tot * 0.65).toLong())
                    put("output", (tot * 0.15).toLong())
                    put("cache_read", (tot * 0.20).toLong())
                    put("steps", (tot / 18_000).toInt().coerceAtLeast(6))
                    put("cost_usd", tot / 220_000.0)
                    put("models", buildJsonObject {
                        put("Gemini 4 Neon", (tot * 0.58).toLong())
                        put("Claude Opus 5.5", (tot * 0.42).toLong())
                    })
                })
            }
        }
        return buildJsonObject {
            put("updated_at", nowMs)
            put("summary", buildJsonObject {
                put("total_tokens", 12_480_000L)
                put("today_tokens", 840_000L)
                put("last_7d_tokens", 4_910_000L)
                put("this_month_tokens", 12_480_000L)
                put("this_month_cost_usd", 56.8)
                put("estimated_cost_usd", 56.8)
                put("estimated_cost_cny", 412.0)
                put("plan_tier", "ULTRA")
                put("active_days", 14)
                put("total_steps", 418)
            })
            put("daily_matrix", daily)
            put("model_summary", buildJsonArray {
                add(buildJsonObject {
                    put("model", "Gemini 4 Neon")
                    put("total", 7_240_000L)
                    put("steps", 246)
                    put("cost_usd", 28.4)
                })
                add(buildJsonObject {
                    put("model", "Claude Opus 5.5")
                    put("total", 5_240_000L)
                    put("steps", 172)
                    put("cost_usd", 28.4)
                })
            })
        }
    }

    private fun extractUserMessageText(obj: JsonObject?): String {
        if (obj == null) return ""
        obj["text"]?.jsonPrimitive?.contentOrNull?.takeIf { it.isNotBlank() }?.let { return it }
        val items = obj["items"] as? JsonArray ?: return ""
        return items.mapNotNull { el ->
            (el as? JsonObject)?.get("text")?.jsonPrimitive?.contentOrNull
        }.joinToString("\n").trim()
    }

    private fun parseBody(raw: String?): JsonObject? {
        if (raw.isNullOrBlank()) return null
        return runCatching { Json.parseToJsonElement(raw).jsonObject }.getOrNull()
    }

    private fun jsonOk(obj: JsonElement): HttpResponseData =
        HttpResponseData(statusCode = 200, body = obj.toString())
}
