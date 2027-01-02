package com.antigravity.mobile.data.service

import android.content.Context
import android.content.SharedPreferences
import com.antigravity.mobile.data.model.SwarmBannerHideRecord
import com.antigravity.mobile.data.model.SwarmBannerVisibilityPolicy
import com.antigravity.mobile.data.model.SwarmBrief
import org.json.JSONObject

class SwarmBannerVisibilityStore private constructor(
    private val prefs: SharedPreferences
) {
    private val lock = Any()
    private val records = LinkedHashMap<String, SwarmBannerHideRecord>()

    init {
        loadFromPrefs()
    }

    private fun loadFromPrefs() {
        val raw = prefs.getString(STORAGE_KEY, null)?.takeIf { it.isNotBlank() } ?: return
        try {
            val obj = JSONObject(raw)
            val keys = obj.keys()
            while (keys.hasNext()) {
                val cid = keys.next().trim()
                if (cid.isEmpty()) continue
                val entry = obj.optJSONObject(cid) ?: continue
                records[cid] = SwarmBannerHideRecord(
                    hiddenAtSeq = entry.optInt("hiddenAtSeq", 0),
                    allowAutoWakeOnActive = entry.optBoolean("allowAutoWakeOnActive", true),
                    updatedAt = entry.optLong("updatedAt", 0L)
                )
            }
        } catch (_: Exception) {
            // Ignore malformed persisted payload
        }
    }

    private fun persistLocked() {
        val obj = JSONObject()
        for ((cid, rec) in records) {
            val entry = JSONObject()
                .put("hiddenAtSeq", rec.hiddenAtSeq)
                .put("allowAutoWakeOnActive", rec.allowAutoWakeOnActive)
                .put("updatedAt", rec.updatedAt)
            obj.put(cid, entry)
        }
        prefs.edit().putString(STORAGE_KEY, obj.toString()).apply()
    }

    fun peekHidden(cascadeId: String, brief: SwarmBrief?): Boolean {
        val key = cascadeId.trim()
        if (key.isEmpty()) return false
        val rec = synchronized(lock) { records[key] }
        return SwarmBannerVisibilityPolicy.isHidden(rec, brief)
    }

    fun clearIfAutoWoken(cascadeId: String, brief: SwarmBrief?): Boolean {
        val key = cascadeId.trim()
        if (key.isEmpty() || brief == null) return false
        synchronized(lock) {
            val rec = records[key] ?: return false
            if (!SwarmBannerVisibilityPolicy.shouldAutoWake(rec, brief)) return false
            records.remove(key)
            persistLocked()
            return true
        }
    }

    fun hide(cascadeId: String, brief: SwarmBrief, nowMs: Long = System.currentTimeMillis()) {
        val key = cascadeId.trim()
        if (key.isEmpty()) return
        synchronized(lock) {
            records[key] = SwarmBannerVisibilityPolicy.makeHideRecord(brief, nowMs)
            val kept = SwarmBannerVisibilityPolicy.pruned(records)
            if (kept.size != records.size) {
                records.clear()
                records.putAll(kept)
            }
            persistLocked()
        }
    }

    fun show(cascadeId: String) {
        val key = cascadeId.trim()
        if (key.isEmpty()) return
        synchronized(lock) {
            if (records.remove(key) != null) {
                persistLocked()
            }
        }
    }

    companion object {
        private const val PREFS_NAME = "multigravity_swarm_banner_vis"
        private const val STORAGE_KEY = "swarm_banner_hide_v1"

        @Volatile
        private var instance: SwarmBannerVisibilityStore? = null

        fun shared(context: Context): SwarmBannerVisibilityStore {
            return instance ?: synchronized(this) {
                instance ?: SwarmBannerVisibilityStore(
                    context.applicationContext.getSharedPreferences(PREFS_NAME, Context.MODE_PRIVATE)
                ).also { instance = it }
            }
        }
    }
}
