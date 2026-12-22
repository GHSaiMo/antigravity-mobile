package com.antigravity.mobile.data.service

/**
 * Direct-install flavor policy (`com.antigravity.mobile`):
 * Holds `REQUEST_INSTALL_PACKAGES` and may open downloaded `.apk` packages directly via the
 * Android system package installer (`application/vnd.android.package-archive`).
 */
internal object FlavorFileOpenPolicy {
    fun externalOpenMimeType(extension: String, fallbackMime: String): String {
        return if (extension.equals("apk", ignoreCase = true)) {
            "application/vnd.android.package-archive"
        } else {
            fallbackMime
        }
    }

    fun mediaStoreMimeType(extension: String, fallbackMime: String): String {
        return when {
            extension.equals("apk", ignoreCase = true) -> "application/vnd.android.package-archive"
            fallbackMime == "*/*" -> "application/octet-stream"
            else -> fallbackMime
        }
    }
}
