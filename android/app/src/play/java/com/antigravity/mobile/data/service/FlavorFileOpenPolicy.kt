package com.antigravity.mobile.data.service

/**
 * Google Play compliant flavor policy (`com.ghsaimo.multigravity`):
 * Strictly zero `REQUEST_INSTALL_PACKAGES` permission and zero APK package-installer intent
 * invocation. Downloaded `.apk` files are saved to Downloads or shared as generic binary files
 * (`application/octet-stream`) while preserving their original `.apk` filename.
 */
internal object FlavorFileOpenPolicy {
    fun externalOpenMimeType(extension: String, fallbackMime: String): String {
        return if (extension.equals("apk", ignoreCase = true)) {
            "application/octet-stream"
        } else {
            fallbackMime
        }
    }

    fun mediaStoreMimeType(extension: String, fallbackMime: String): String {
        return if (extension.equals("apk", ignoreCase = true) || fallbackMime == "*/*") {
            "application/octet-stream"
        } else {
            fallbackMime
        }
    }
}
