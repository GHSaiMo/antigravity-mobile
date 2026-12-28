package com.antigravity.mobile

import android.app.Application
import android.content.res.Configuration
import com.antigravity.mobile.data.service.AgentTaskForegroundService
import com.antigravity.mobile.data.service.AppUpdateInstaller
import com.antigravity.mobile.data.service.FcmTokenManager
import com.antigravity.mobile.data.service.GatewayVersionGuard
import com.antigravity.mobile.data.service.HomeScreenQuickAction
import com.antigravity.mobile.data.service.PreferencesManager
import com.antigravity.mobile.ui.components.KaTeXRenderEngine
import com.antigravity.mobile.ui.util.L10n
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch

/**
 * Process-level Application entry point ensuring shared lightweight singletons (such as the
 * lazy asset-backed L10n loader) receive an ApplicationContext before any Activity,
 * FirebaseMessagingService, BroadcastReceiver, or Widget invokes localized strings.
 */
class MultigravityApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        L10n.init(this)
        KaTeXRenderEngine.init(this)
        FcmTokenManager.init(this)
        GatewayVersionGuard.init(this)
        AgentTaskForegroundService.init(this)
        AppUpdateInstaller.init(this)
        // Warm EncryptedSharedPreferences (Keystore/Tink AEAD) and cached model catalog off the
        // Main thread so cold-start Activity.onCreate() avoids blocking on TEE IPC / disk JSON decode.
        appScope.launch {
            runCatching { PreferencesManager.shared(this@MultigravityApplication) }
        }
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        L10n.prewarmCurrentLangAsync()
        HomeScreenQuickAction.syncDynamicShortcutsAsync(this)
        com.antigravity.mobile.widget.WidgetUpdater.onAppearanceOrPrefsChanged(this)
    }

    companion object {
        /**
         * Structured process-lifetime coroutine scope for bounded post-dispose cleanup work
         * (e.g., releasing remote browser leases after a Dialog leaves composition) so UI layers
         * never invoke unstructured [kotlinx.coroutines.GlobalScope].
         */
        val appScope: CoroutineScope by lazy {
            CoroutineScope(SupervisorJob() + Dispatchers.IO)
        }
    }
}
