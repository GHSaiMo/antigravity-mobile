package com.antigravity.mobile.data.service

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.AttachmentFile
import com.antigravity.mobile.data.model.GatewayRuntimeState
import com.antigravity.mobile.data.model.ModelOption
import com.antigravity.mobile.data.model.ModelsResponse
import kotlinx.serialization.encodeToString
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File
import java.util.concurrent.ConcurrentHashMap

class Phase2PerformanceAndCacheTest {

    @get:Rule
    val tempFolder = TemporaryFolder()

    @Before
    fun resetRuntimeState() {
        GatewayRuntimeState.sync(null, emptyList())
    }

    @Test
    fun largeJsonCachesMigrateFromSharedPrefsToCacheFilesAndRemoveLegacyKeys() {
        val root = tempFolder.newFolder("cache-migration")
        val fakeCtx = TestAppContext(root)
        val seedConversations = """[{"id":"c-1","title":"Hello"}]"""
        val seedProjects = """[{"id":"p-1","name":"Multigravity"}]"""
        val seedMcp = """[{"name":"github","status":"connected"}]"""
        val seedSkills = """[{"name":"perf-audit"}]"""
        val seedCatalog = JsonConfig.instance.encodeToString(
            ModelsResponse(
                live = true,
                models = listOf(ModelOption(id = "gemini-4-neon", name = "Gemini 4 Neon", provider = "gemini"))
            )
        )

        fakeCtx.standardPrefs.edit()
            .putString("cached_conversations_json", seedConversations)
            .putString("cached_projects_json", seedProjects)
            .putString("cached_mcp_servers_json", seedMcp)
            .putString("cached_skills_json", seedSkills)
            .putString("cached_model_catalog_json", seedCatalog)
            .apply()

        val prefs = PreferencesManager(fakeCtx)

        // All 5 getters read the migrated payloads seamlessly
        assertEquals(seedConversations, prefs.cachedConversationsJson)
        assertEquals(seedProjects, prefs.cachedProjectsJson)
        assertEquals(seedMcp, prefs.cachedMcpServersJson)
        assertEquals(seedSkills, prefs.cachedSkillsJson)
        assertEquals(1, prefs.cachedModelCatalog?.models?.size)

        // Migration runs off-Main on PreferencesManager's single-threaded disk executor; wait for completion.
        val jsonDir = CacheManager.jsonCacheDirFor(fakeCtx, GatewayRuntimeState.activeStorageNamespace.trim())
        val expectedFiles = listOf("conversations.json", "projects.json", "mcp_servers.json", "skills.json", "model_catalog.json")
        val legacyKeys = listOf(
            "cached_conversations_json",
            "cached_projects_json",
            "cached_mcp_servers_json",
            "cached_skills_json",
            "cached_model_catalog_json"
        )
        val deadline = System.currentTimeMillis() + 3000L
        while (System.currentTimeMillis() < deadline) {
            val allMigrated = expectedFiles.all { File(jsonDir, it).exists() } &&
                legacyKeys.all { fakeCtx.standardPrefs.getString(it, null) == null }
            if (allMigrated) break
            Thread.sleep(10L)
        }

        // Legacy SharedPreferences keys are cleaned up so agy_standard_prefs.xml stays tiny
        for (k in legacyKeys) {
            assertNull("Legacy key $k should be removed after migration", fakeCtx.standardPrefs.getString(k, null))
        }

        // Dedicated CacheManager JSON files now exist and survive a fresh PreferencesManager instance
        for (name in expectedFiles) {
            assertTrue("Expected cache file $name to exist", File(jsonDir, name).exists())
        }

        val reloaded = PreferencesManager(fakeCtx)
        assertEquals(seedConversations, reloaded.cachedConversationsJson)
        assertEquals(seedProjects, reloaded.cachedProjectsJson)
        assertEquals(seedMcp, reloaded.cachedMcpServersJson)
        assertEquals(seedSkills, reloaded.cachedSkillsJson)
        assertEquals("gemini-4-neon", reloaded.cachedModelCatalog?.models?.single()?.id)
    }

    @Test
    fun debouncedDraftWritesAreImmediatelyReadableAndPersistOnFlush() {
        val root = tempFolder.newFolder("debounced-drafts")
        val fakeCtx = TestAppContext(root)
        val prefs = PreferencesManager(fakeCtx)

        prefs.setDraftText("conv-alpha", "hello world")
        // Immediately readable from in-memory map even before debounce elapses
        assertEquals("hello world", prefs.getDraftText("conv-alpha"))
        assertTrue(prefs.hasDraft("conv-alpha"))

        // Explicit flush persists immediately to SharedPreferences
        prefs.flushPendingDraftWrites()
        val reloaded = PreferencesManager(fakeCtx)
        assertEquals("hello world", reloaded.getDraftText("conv-alpha"))

        // Clearing removes synchronously from both memory and prefs
        reloaded.clearDraftText("conv-alpha")
        assertEquals("", reloaded.getDraftText("conv-alpha"))
        assertFalse(reloaded.hasDraft("conv-alpha"))
        val reloadedAfterClear = PreferencesManager(fakeCtx)
        assertEquals("", reloadedAfterClear.getDraftText("conv-alpha"))
    }

    @Test
    fun draftFileSafeKeyIndexTracksSaveLoadAndClearWithoutMainThreadFileProbes() {
        val root = tempFolder.newFolder("draft-files-index")
        val fakeCtx = TestAppContext(root)
        val prefs = PreferencesManager(fakeCtx)
        val cascadeId = "cascade/test:123"

        assertFalse(prefs.hasDraftFiles(cascadeId))

        val localFile = File(root, "notes.md").apply { writeText("draft content") }
        val attachment = AttachmentFile(
            id = "att-1",
            name = "notes.md",
            size = localFile.length(),
            localPath = localFile.absolutePath,
            mimeType = "text/markdown"
        )
        prefs.saveDraftFiles(cascadeId, listOf(attachment))
        assertTrue(prefs.hasDraftFiles(cascadeId))
        val loaded = prefs.loadDraftFiles(cascadeId)
        assertEquals(1, loaded.size)
        assertEquals("notes.md", loaded.single().name)

        prefs.clearDraftFiles(cascadeId)
        assertFalse(prefs.hasDraftFiles(cascadeId))
        assertTrue(prefs.loadDraftFiles(cascadeId).isEmpty())
    }

    @Test
    fun sharedOkHttpClientReusesSingleConnectionPoolAndDispatcher() {
        val derivedA = SharedOkHttpClient.newBuilder()
            .connectTimeout(12, java.util.concurrent.TimeUnit.SECONDS)
            .build()
        val derivedB = SharedOkHttpClient.newBuilder()
            .readTimeout(45, java.util.concurrent.TimeUnit.SECONDS)
            .build()

        assertSame(SharedOkHttpClient.connectionPool, derivedA.connectionPool)
        assertSame(SharedOkHttpClient.connectionPool, derivedB.connectionPool)
        assertSame(SharedOkHttpClient.dispatcher, derivedA.dispatcher)
        assertSame(SharedOkHttpClient.dispatcher, derivedB.dispatcher)
        assertNotNull(SharedOkHttpClient.root)
    }

    private class TestAppContext(private val rootDir: File) : ContextWrapper(null) {
        private val prefsMap = ConcurrentHashMap<String, InMemorySharedPreferences>()
        val standardPrefs: InMemorySharedPreferences
            get() = getSharedPreferences("agy_standard_prefs", MODE_PRIVATE) as InMemorySharedPreferences

        override fun getApplicationContext(): Context = this

        override fun getFilesDir(): File = File(rootDir, "files").apply { mkdirs() }

        override fun getCacheDir(): File = File(rootDir, "cache").apply { mkdirs() }

        override fun getSharedPreferences(name: String, mode: Int): SharedPreferences {
            return prefsMap.computeIfAbsent(name) { InMemorySharedPreferences() }
        }
    }

    private class InMemorySharedPreferences : SharedPreferences {
        private val store = ConcurrentHashMap<String, Any>()

        override fun getAll(): MutableMap<String, *> = HashMap(store)
        override fun getString(key: String?, defValue: String?): String? =
            if (key == null) defValue else (store[key] as? String) ?: defValue
        @Suppress("UNCHECKED_CAST")
        override fun getStringSet(key: String?, defValues: MutableSet<String>?): MutableSet<String>? =
            if (key == null) defValues else (store[key] as? Set<String>)?.toMutableSet() ?: defValues
        override fun getInt(key: String?, defValue: Int): Int =
            if (key == null) defValue else (store[key] as? Int) ?: defValue
        override fun getLong(key: String?, defValue: Long): Long =
            if (key == null) defValue else (store[key] as? Long) ?: defValue
        override fun getFloat(key: String?, defValue: Float): Float =
            if (key == null) defValue else (store[key] as? Float) ?: defValue
        override fun getBoolean(key: String?, defValue: Boolean): Boolean =
            if (key == null) defValue else (store[key] as? Boolean) ?: defValue
        override fun contains(key: String?): Boolean = key != null && store.containsKey(key)
        override fun edit(): SharedPreferences.Editor = InMemoryEditor(store)
        override fun registerOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
        override fun unregisterOnSharedPreferenceChangeListener(listener: SharedPreferences.OnSharedPreferenceChangeListener?) {}
    }

    private class InMemoryEditor(private val store: ConcurrentHashMap<String, Any>) : SharedPreferences.Editor {
        private val pending = LinkedHashMap<String, Any?>()
        private var clearAll = false

        override fun putString(key: String?, value: String?): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = value
        }
        override fun putStringSet(key: String?, values: MutableSet<String>?): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = values?.toSet()
        }
        override fun putInt(key: String?, value: Int): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = value
        }
        override fun putLong(key: String?, value: Long): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = value
        }
        override fun putFloat(key: String?, value: Float): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = value
        }
        override fun putBoolean(key: String?, value: Boolean): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = value
        }
        override fun remove(key: String?): SharedPreferences.Editor = apply {
            if (key != null) pending[key] = null
        }
        override fun clear(): SharedPreferences.Editor = apply { clearAll = true }
        override fun commit(): Boolean {
            apply()
            return true
        }
        override fun apply() {
            if (clearAll) store.clear()
            for ((k, v) in pending) {
                if (v == null) store.remove(k) else store[k] = v
            }
            pending.clear()
            clearAll = false
        }
    }
}
