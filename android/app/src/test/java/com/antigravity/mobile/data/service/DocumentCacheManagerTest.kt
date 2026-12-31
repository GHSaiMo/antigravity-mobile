package com.antigravity.mobile.data.service

import com.antigravity.mobile.ui.components.DownloadSaveTarget
import com.antigravity.mobile.ui.components.isInlinePreviewableExtension
import com.antigravity.mobile.ui.components.resolveDownloadSaveTarget
import com.antigravity.mobile.ui.components.resolveExportFileName
import com.antigravity.mobile.ui.components.resolveShareMimeType
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import java.io.File
import org.junit.Test

class DocumentCacheManagerTest {

    @Test
    fun parenthesizedLinkTitleDoesNotCorruptHtmlExtension() {
        val uri = "file:///Users/hal9000/.gemini/antigravity/brain/88bda5f3-3db3-4565-a88a-01870a1e76a4/relay_pool_dashboard.html"
        val linkLabel = "打开 Multigravity 全球中继节点总体面板 (relay_pool_dashboard.html)"

        val cachedName = DocumentCacheManager.buildCacheFileName(uri, linkLabel, "88bda5f3-3db3-4565-a88a-01870a1e76a4")
        assertTrue("Expected .html extension, got: $cachedName", cachedName.endsWith(".html"))
        assertFalse("Must not end with .html)", cachedName.endsWith(".html)"))
        assertEquals("html", File(cachedName).extension.lowercase())
        assertTrue("Expected real base name from URI, got: $cachedName", cachedName.startsWith("relay_pool_dashboard_"))
    }

    @Test
    fun fullWidthParenthesizedOrDottedTitlesPreserveRealDocumentExtension() {
        val pdfUri = "file:///tmp/macro_report.pdf"
        val pdfName = DocumentCacheManager.buildCacheFileName(pdfUri, "2026.11.26 宏观报告（macro_report.pdf）")
        assertEquals("pdf", File(pdfName).extension.lowercase())

        val htmlUri = "https://gw.example.com/api/v1/files/raw?uri=%2FUsers%2Ftest%2Fdashboard.html&cascade_id=abc"
        val htmlName = DocumentCacheManager.buildCacheFileName(htmlUri, "v1.7 实时看板", "abc")
        assertEquals("html", File(htmlName).extension.lowercase())
        assertTrue(htmlName.startsWith("dashboard_"))
    }

    @Test
    fun fallsBackToFileNameExtensionWhenUriHasNoExtension() {
        val uri = "https://example.com/download?id=42"
        val name = DocumentCacheManager.buildCacheFileName(uri, "quarterly_report.pdf")
        assertEquals("pdf", File(name).extension.lowercase())
        assertTrue(name.startsWith("quarterly_report_"))
    }

    @Test
    fun fileIconResolverUnwrapsGatewayRawUriAndValidatesExtensions() {
        val rawUrl = "https://gw.example.com/api/v1/files/raw?uri=%2FUsers%2Ftest%2Frelay_pool_dashboard.html&cascade_id=abc"
        assertEquals("relay_pool_dashboard.html", FileIconResolver.extractFileNameFromUri(rawUrl))
        assertEquals("html", FileIconResolver.extractSafeExtension(rawUrl))
        assertTrue(FileIconResolver.isPreviewableDocument(rawUrl))
        assertTrue(FileIconResolver.isAccessibleDocument(rawUrl))

        assertEquals("", FileIconResolver.extractSafeExtension("打开面板 (relay_pool_dashboard.html)"))
        assertEquals("", FileIconResolver.extractSafeExtension("2026.11.26 报告"))
        assertEquals("html", FileIconResolver.extractSafeExtension("file:///tmp/c++.html#top"))
        assertEquals("c++.html", FileIconResolver.extractFileNameFromUri("file:///tmp/c++.html#top"))
    }

    @Test
    fun resolveExportFileNamePreservesRealExtensionForDescriptiveTitles() {
        val cached = File("/tmp/relay_pool_dashboard_b3eb8699.html")
        val exported = resolveExportFileName("打开 Multigravity 全球中继节点总体面板 (relay_pool_dashboard.html)", cached)
        assertTrue("Expected exported filename to end with .html, got: $exported", exported.endsWith(".html"))

        val plain = resolveExportFileName("relay_pool_dashboard.html", cached)
        assertEquals("relay_pool_dashboard.html", plain)

        val confUri = "file:///Users/rewarding/Downloads/claude_shadowrocket_v2.conf"
        val cachedConfName = DocumentCacheManager.buildCacheFileName(confUri, "claude_shadowrocket_v2.conf", "casc-1")
        assertTrue("Expected .conf extension, got: $cachedConfName", cachedConfName.endsWith(".conf"))
        assertEquals("conf", File(cachedConfName).extension.lowercase())
        assertEquals(
            "claude_shadowrocket_v2.conf",
            resolveExportFileName("claude_shadowrocket_v2.conf", File("/tmp/$cachedConfName"))
        )
        assertEquals(
            "Shadowrocket 配置.conf",
            resolveExportFileName("Shadowrocket 配置", File("/tmp/$cachedConfName"))
        )
    }

    @Test
    fun sameFilenameInDifferentDirectoriesProducesDistinctCacheNames() {
        val dir1 = DocumentCacheManager.buildCacheFileName(
            "file:///Users/ak/ep1_v1/pasteplus-autocam.mp4",
            "pasteplus-autocam.mp4",
            "casc-1"
        )
        val dir2 = DocumentCacheManager.buildCacheFileName(
            "file:///Users/ak/ep1_v2/pasteplus-autocam.mp4",
            "pasteplus-autocam.mp4",
            "casc-1"
        )
        assertFalse("Different directories must not collide: $dir1 vs $dir2", dir1 == dir2)
        assertTrue(dir1.endsWith(".mp4"))
        assertTrue(dir2.endsWith(".mp4"))
    }

    @Test
    fun relativePathsStayIsolatedAcrossConversationsAndExplicitAbsoluteClassificationMatches() {
        val c1 = DocumentCacheManager.buildCacheFileName("out/pasteplus-autocam.mp4", "pasteplus-autocam.mp4", "casc-a")
        val c2 = DocumentCacheManager.buildCacheFileName("out/pasteplus-autocam.mp4", "pasteplus-autocam.mp4", "casc-b")
        assertFalse("Relative path must not collide across conversations", c1 == c2)

        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("file:///Users/ak/dir/video.mp4"))
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("/Users/ak/dir/video.mp4"))
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("~/Desktop/video.mp4"))
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("file:///C:/Users/ak/video.mp4"))
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("https://example.com/video.mp4"))
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri("https://gw.example.com/api/v1/files/raw?uri=%2FUsers%2Fak%2Fvideo.mp4"))

        assertFalse(DocumentCacheManager.isExplicitAbsoluteFileUri("pasteplus-autocam.mp4"))
        assertFalse(DocumentCacheManager.isExplicitAbsoluteFileUri("output/pasteplus-autocam.mp4"))
        assertFalse(DocumentCacheManager.isExplicitAbsoluteFileUri("/AGENTS.md"))
        assertFalse(DocumentCacheManager.isExplicitAbsoluteFileUri("file:///AGENTS.md"))
        assertFalse(DocumentCacheManager.isExplicitAbsoluteFileUri("https://gw.example.com/api/v1/files/raw?uri=output%2Fvideo.mp4"))
    }

    @Test
    fun etagSidecarRoundtripAndClear() {
        val dir = kotlin.io.path.createTempDirectory("doc-cache-etag-test").toFile()
        try {
            val cached = File(dir, "pasteplus-autocam_deadbeef.mp4")
            cached.writeBytes(byteArrayOf(1, 2, 3, 4))
            assertEquals(null, DocumentCacheManager.readETagFromSidecar(cached))

            DocumentCacheManager.writeETagToSidecar(cached, "\"abc123-4\"")
            assertEquals("\"abc123-4\"", DocumentCacheManager.readETagFromSidecar(cached))

            DocumentCacheManager.writeETagToSidecar(cached, "\"def456-8\"")
            assertEquals("\"def456-8\"", DocumentCacheManager.readETagFromSidecar(cached))

            DocumentCacheManager.writeETagToSidecar(cached, null)
            assertEquals(null, DocumentCacheManager.readETagFromSidecar(cached))
        } finally {
            dir.deleteRecursively()
        }
    }

    @Test
    fun literalHashDwgPreservesExtensionAndSanitizesCacheName() {
        val uri = "file:///Users/alice/结构CAD/1#厂房/祁东经典科技1#厂房-基础及地梁部分结构图.dwg"
        assertTrue(DocumentCacheManager.isExplicitAbsoluteFileUri(uri))
        assertEquals("祁东经典科技1#厂房-基础及地梁部分结构图.dwg", FileIconResolver.extractFileNameFromUri(uri))
        assertEquals("dwg", FileIconResolver.extractSafeExtension(uri))

        val cachedName = DocumentCacheManager.buildCacheFileName(uri, "祁东经典科技1#厂房-基础及地梁部分结构图.dwg", "casc-1")
        assertTrue("Expected .dwg cache extension, got: $cachedName", cachedName.endsWith(".dwg"))
        assertFalse("Internal cache filename must not keep raw #: $cachedName", cachedName.contains("#"))
        assertEquals(
            "祁东经典科技1#厂房-基础及地梁部分结构图.dwg",
            resolveExportFileName("祁东经典科技1#厂房-基础及地梁部分结构图.dwg", File("/tmp/$cachedName"))
        )
    }

    @Test
    fun cadIconsAndCompactDeliverySheetClassification() {
        assertEquals(
            "file_icon_cad_dwg",
            FileIconResolver.resolveIcon("file:///Users/alice/结构CAD/1#厂房/祁东经典科技1#厂房-基础及地梁部分结构图.dwg")
        )
        assertEquals(
            "file_icon_cad_dxf",
            FileIconResolver.resolveIcon("祁东经典科技1#厂房-总平面布置.dxf")
        )
        assertEquals("AutoCAD DWG", FileIconResolver.resolve("厂房.dwg").displayName)
        assertEquals("AutoCAD DXF", FileIconResolver.resolve("平面.dxf").displayName)

        // All unpreviewable formats (CAD, non-WeChat archives, installers, disk images, Office docs, design/3D binaries)
        // must route into the compact half-screen delivery sheet.
        for (ext in listOf("dwg", "dxf", "zip", "rar", "7z", "tar", "gz", "zst", "apk", "dmg", "pkg", "exe", "msi", "ipa", "deb", "iso", "img", "jar", "war", "vsix", "docx", "xlsx", "epub", "psd", "step", "stl", "parquet", "bin")) {
            assertFalse("Expected .$ext to use compact delivery sheet", isInlinePreviewableExtension(ext))
        }
        // Formats with native inline Android renderers remain full-height sheets.
        for (ext in listOf("pdf", "pptx", "png", "jpg", "svg", "mp4", "html", "md", "json", "txt")) {
            assertTrue("Expected .$ext to remain inline previewable", isInlinePreviewableExtension(ext))
        }

        // Unified 64x64 full-bleed vector icons for common downloadable formats
        val expectedIcons = mapOf(
            "pinduoduo.apk" to "file_icon_pkg_apk",
            "app.ipa" to "file_icon_pkg_ipa",
            "setup.dmg" to "file_icon_pkg_mac",
            "installer.exe" to "file_icon_pkg_win",
            "pkg.deb" to "file_icon_pkg_linux",
            "server.jar" to "file_icon_pkg_java",
            "ext.vsix" to "file_icon_pkg_plugin",
            "ubuntu.iso" to "file_icon_disk_iso",
            "sdcard.img" to "file_icon_disk_iso",
            "backup.7z" to "file_icon_archive",
            "bundle.zip" to "file_icon_archive",
            "report.pdf" to "file_icon_doc_pdf",
            "doc.docx" to "file_icon_office_word",
            "sheet.xlsx" to "file_icon_office_excel",
            "deck.pptx" to "file_icon_office_ppt",
            "book.epub" to "file_icon_ebook",
            "part.stl" to "file_icon_model_3d",
            "hero.fig" to "file_icon_design",
            "cap.pcapng" to "file_icon_net_capture",
            "ca.crt" to "file_icon_cert_pub",
            "analytics.parquet" to "file_icon_data_db",
            "Inter.woff2" to "file_icon_media_font",
            "plan.dwg" to "file_icon_cad_dwg",
            "plan.dxf" to "file_icon_cad_dxf"
        )
        for ((name, expectedIcon) in expectedIcons) {
            val resolved = FileIconResolver.resolveIcon(name)
            assertEquals("Expected unified icon for $name", expectedIcon, resolved)
            assertFalse("Style C outline icon $expectedIcon should render inside tinted tile, not full-bleed", FileIconResolver.isFullBleedSquareIcon(resolved))
        }
        assertTrue("WeChat archive icon remains full-bleed square", FileIconResolver.isFullBleedSquareIcon("file_icon_wechat"))
    }

    @Test
    fun cadAndNonRasterFilesShareAndSaveAsFilesNotImages() {
        // 1. Share MIME type: CAD (.dwg/.dxf), vector (.svg), design (.psd), and unknown binaries must NEVER
        //    report `image/*` so WeChat's ACTION_SEND routes them as file attachments rather than broken images.
        for (name in listOf(
            "光伏钢结构工程量清单-01.dwg",
            "光伏钢结构工程量清单-01.dxf",
            "diagram.svg",
            "mockup.psd",
            "archive.unknownext"
        )) {
            val mime = resolveShareMimeType(File("/tmp/$name"))
            assertEquals("Expected octet-stream share MIME for $name", "application/octet-stream", mime)
            assertFalse("Share MIME for $name must not start with image/", mime.startsWith("image/"))
        }

        // Standard raster images retain their concrete image/* MIME type for direct WeChat image sharing.
        assertEquals("image/png", resolveShareMimeType(File("/tmp/preview_cad_light.png")))
        assertEquals("image/jpeg", resolveShareMimeType(File("/tmp/photo.jpg")))
        assertEquals("image/webp", resolveShareMimeType(File("/tmp/banner.webp")))
        assertEquals("image/gif", resolveShareMimeType(File("/tmp/anim.gif")))
        assertEquals("image/heic", resolveShareMimeType(File("/tmp/shot.heic")))
        assertEquals("application/pdf", resolveShareMimeType(File("/tmp/spec.pdf")))
        assertEquals("application/zip", resolveShareMimeType(File("/tmp/bundle.zip")))

        // 2. FileProvider.getType normalization: even when AOSP MimeTypeMap resolves .dwg/.dxf/.svg/.psd
        //    to `image/*`, MultigravityFileProvider must normalize them to `application/octet-stream`.
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/vnd.dwg", "光伏钢结构工程量清单-01.dwg")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/vnd.dxf", "plan.dxf")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/svg+xml", "diagram.svg")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/vnd.adobe.photoshop", "design.psd")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/tiff", "scan.tiff")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("image/vnd.dwg", "12345")
        )
        assertEquals(
            "image/png",
            MultigravityFileProvider.normalizeServedMimeType("image/png", "preview_cad_light.png")
        )
        assertEquals(
            "image/jpeg",
            MultigravityFileProvider.normalizeServedMimeType("image/jpeg", "12345")
        )
        assertEquals(
            "application/pdf",
            MultigravityFileProvider.normalizeServedMimeType("application/pdf", "spec.pdf")
        )
        assertEquals(
            "application/octet-stream",
            MultigravityFileProvider.normalizeServedMimeType("*/*", "blob.bin")
        )

        // 3. Save-to-Downloads target: CAD & SVG must save to Downloads, NOT Pictures/Gallery.
        assertEquals(
            DownloadSaveTarget.DOWNLOADS,
            resolveDownloadSaveTarget(File("/tmp/光伏钢结构工程量清单-01.dwg"), "image/vnd.dwg")
        )
        assertEquals(
            DownloadSaveTarget.DOWNLOADS,
            resolveDownloadSaveTarget(File("/tmp/plan.dxf"), "image/vnd.dxf")
        )
        assertEquals(
            DownloadSaveTarget.DOWNLOADS,
            resolveDownloadSaveTarget(File("/tmp/diagram.svg"), "image/svg+xml")
        )
        assertEquals(
            DownloadSaveTarget.DOWNLOADS,
            resolveDownloadSaveTarget(File("/tmp/design.psd"), "image/vnd.adobe.photoshop")
        )
        assertEquals(
            DownloadSaveTarget.IMAGES,
            resolveDownloadSaveTarget(File("/tmp/preview_cad_light.png"), "image/png")
        )
        assertEquals(
            DownloadSaveTarget.VIDEO,
            resolveDownloadSaveTarget(File("/tmp/demo.mp4"), "video/mp4")
        )

        // 4. Intake / ShareInbox / picker raster image classification.
        assertFalse(AttachmentRules.isRasterImage("image/vnd.dwg", "光伏钢结构工程量清单-01.dwg"))
        assertFalse(AttachmentRules.isRasterImage("image/vnd.dxf", "plan.dxf"))
        assertFalse(AttachmentRules.isRasterImage("image/svg+xml", "icon.svg"))
        assertFalse(AttachmentRules.isRasterImage("image/vnd.adobe.photoshop", "mockup.psd"))
        assertFalse(AttachmentRules.isRasterImage("image/jpeg", "plan.dwg"))
        assertFalse(AttachmentRules.isRasterImage("image/vnd.dwg", "msf:12345"))
        assertTrue(AttachmentRules.isRasterImage("image/png", "preview_cad_light.png"))
        assertTrue(AttachmentRules.isRasterImage("image/png", "Screenshot_2026.12.31"))
        assertTrue(AttachmentRules.isRasterImage("image/jpeg", "image:12345"))
        assertTrue(AttachmentRules.isRasterImage(null, "photo.heic"))
    }
}
