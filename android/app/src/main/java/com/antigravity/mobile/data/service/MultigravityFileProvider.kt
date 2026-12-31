package com.antigravity.mobile.data.service

import android.net.Uri
import androidx.core.content.FileProvider

/**
 * Thin [FileProvider] subclass that prevents non-raster formats whose AOSP/IANA MIME type starts
 * with `image/` (e.g. `.dwg` -> `image/vnd.dwg`, `.dxf` -> `image/vnd.dxf`, `.svg` -> `image/svg+xml`,
 * `.psd` -> `image/vnd.adobe.photoshop`) from being reported as an `image/` MIME type when receivers
 * such as WeChat (`ShareImgUI`) query `ContentResolver.getType(uri)`.
 */
class MultigravityFileProvider : FileProvider() {
    override fun getType(uri: Uri): String {
        val resolved = super.getType(uri)
        return normalizeServedMimeType(resolved, uri.lastPathSegment)
    }

    companion object {
        internal fun normalizeServedMimeType(resolvedMime: String?, fileName: String?): String {
            val trimmed = resolvedMime?.trim().orEmpty()
            val baseMime = AttachmentRules.normalizeBaseMime(trimmed)
            if (baseMime.isEmpty() || baseMime == "*/*") {
                return "application/octet-stream"
            }
            if (AttachmentRules.isNonRasterImageMime(baseMime, fileName)) {
                return "application/octet-stream"
            }
            return trimmed
        }
    }
}
