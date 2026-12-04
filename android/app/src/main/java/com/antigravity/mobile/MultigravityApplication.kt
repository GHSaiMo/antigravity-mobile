package com.antigravity.mobile

import android.app.Application
import com.antigravity.mobile.ui.util.L10n

/**
 * Process-level Application entry point ensuring shared lightweight singletons (such as the
 * lazy asset-backed L10n loader) receive an ApplicationContext before any Activity,
 * FirebaseMessagingService, BroadcastReceiver, or Widget invokes localized strings.
 */
class MultigravityApplication : Application() {
    override fun onCreate() {
        super.onCreate()
        L10n.init(this)
    }
}
