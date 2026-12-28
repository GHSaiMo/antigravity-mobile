package com.antigravity.mobile.data.service

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class AppUpdateInstallerSecurityTest {

    private val officialCert = "79d815b505c18144ae72e730380243a65bfdc63d5e134e7770eb3d902d355ca9"
    private val legacyCert = "1111111111111111111111111111111111111111111111111111111111111111"
    private val attackerCert = "deadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeefdeadbeef"

    @Test
    fun officialReleaseCertSha256MatchesPinnedAgentsRule2Fingerprint() {
        assertEquals(officialCert, AppUpdateInstaller.OFFICIAL_RELEASE_CERT_SHA256)
    }

    @Test
    fun normalizeValidSha256Hex_failsClosedOnMissingOrMalformedHashes() {
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex(null))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex(""))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex("   "))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex("short"))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex("z".repeat(64)))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex("a".repeat(63)))
        assertNull(AppUpdateInstaller.normalizeValidSha256Hex("a".repeat(65)))

        assertEquals(
            officialCert,
            AppUpdateInstaller.normalizeValidSha256Hex("  ${officialCert.uppercase()}  ")
        )
    }

    @Test
    fun evaluateArchiveSigningCertificates_failsClosedWhenArchiveSignersMissingOrUntrusted() {
        // Empty archive signers must fail closed in both release and debug builds.
        val emptyRelease = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = emptySet(),
            installedDigests = setOf(officialCert),
            isDebugBuild = false
        )
        assertFalse(emptyRelease.isTrusted)
        assertFalse(emptyRelease.signatureDiffersFromInstalled)

        val emptyDebug = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = emptySet(),
            installedDigests = setOf(legacyCert),
            isDebugBuild = true
        )
        assertFalse(emptyDebug.isTrusted)

        // Attacker-signed APK must NEVER be trusted in release builds (even if installed cert differs or matches).
        val attackerRelease = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(attackerCert),
            installedDigests = setOf(officialCert),
            isDebugBuild = false
        )
        assertFalse(attackerRelease.isTrusted)
        assertFalse(attackerRelease.signatureDiffersFromInstalled)

        val attackerMatchingSelfRelease = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(attackerCert),
            installedDigests = setOf(attackerCert),
            isDebugBuild = false
        )
        assertFalse(attackerMatchingSelfRelease.isTrusted)
    }

    @Test
    fun evaluateArchiveSigningCertificates_acceptsPinnedOfficialCertAndSetsLegacyMigrationFlagOnlyWhenVerified() {
        // Normal in-place release upgrade (same pinned official cert).
        val sameOfficial = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(officialCert.uppercase()),
            installedDigests = setOf(officialCert),
            isDebugBuild = false
        )
        assertTrue(sameOfficial.isTrusted)
        assertFalse(sameOfficial.signatureDiffersFromInstalled)

        // Legacy pre-2026-11-23 keystore migration -> verified official cert differing from legacy installed cert.
        val legacyMigration = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(officialCert),
            installedDigests = setOf(legacyCert),
            isDebugBuild = false
        )
        assertTrue(legacyMigration.isTrusted)
        assertTrue(legacyMigration.signatureDiffersFromInstalled)

        // Debug build allows matching local debug cert for local testing, still rejects unrelated attacker cert.
        val debugSelfMatch = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(legacyCert),
            installedDigests = setOf(legacyCert),
            isDebugBuild = true
        )
        assertTrue(debugSelfMatch.isTrusted)
        assertFalse(debugSelfMatch.signatureDiffersFromInstalled)

        val debugUnmatchedAttacker = AppUpdateInstaller.evaluateArchiveSigningCertificates(
            archiveDigests = setOf(attackerCert),
            installedDigests = setOf(legacyCert),
            isDebugBuild = true
        )
        assertFalse(debugUnmatchedAttacker.isTrusted)
    }

    @Test
    fun updaterClientsDisableSslDowngradeRedirectsAndContainApkPathsInsideUpdatesDir() {
        assertFalse(
            "probeClient must forbid HTTPS -> HTTP downgrade redirects",
            AppUpdateInstaller.probeClient.followSslRedirects
        )
        assertFalse(
            "downloadClient must forbid HTTPS -> HTTP downgrade redirects",
            AppUpdateInstaller.downloadClient.followSslRedirects
        )

        val updatesDir = java.io.File(System.getProperty("java.io.tmpdir"), "mgy-updater-sec-test").apply { mkdirs() }
        try {
            assertNull(AppUpdateInstaller.resolveSafeUpdateFile(updatesDir, "../escape.apk"))
            assertNull(AppUpdateInstaller.resolveSafeUpdateFile(updatesDir, "nested/app.apk"))
            assertNull(AppUpdateInstaller.resolveSafeUpdateFile(updatesDir, "nested\\app.apk"))
            assertNull(AppUpdateInstaller.resolveSafeUpdateFile(updatesDir, ".."))
            val safe = AppUpdateInstaller.resolveSafeUpdateFile(updatesDir, "Multigravity-v1.4.0.apk")
            assertTrue(safe != null && safe.canonicalFile.parentFile == updatesDir.canonicalFile)
        } finally {
            updatesDir.deleteRecursively()
        }
    }

    @Test
    fun resolveEffectiveBetaRelease_tracksNewerBetaReturnsToStableAndSurfacesUnverifiedFailures() {
        fun fakeRelease(tag: String, version: String) = AppReleaseInfo(
            tagName = tag,
            versionName = version,
            apkFileName = "Multigravity-v$version.apk",
            directDownloadUrl = "https://github.com/GHSaiMo/antigravity-mobile/releases/download/$tag/Multigravity-v$version.apk",
            mirrorDownloadUrl = "https://ghfast.top/https://github.com/GHSaiMo/antigravity-mobile/releases/download/$tag/Multigravity-v$version.apk",
            expectedSha256 = "5".repeat(64)
        )

        val stable133 = fakeRelease("v1.3.3", "1.3.3")
        val stable134 = fakeRelease("v1.3.4", "1.3.4")
        val beta134b5 = fakeRelease("beta", "1.3.4-beta.5")
        val netErr = java.io.IOException("network down")

        // 1. Installed beta.4 -> detects beta.5 when Stable is still 1.3.3.
        val betaUpgrade = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.4",
            stableResult = Result.success(stable133),
            betaResult = Result.success(beta134b5)
        )
        assertEquals(beta134b5, betaUpgrade.getOrNull())

        // 2. Installed beta.5 -> automatically returns to Stable once 1.3.4 ships.
        val returnToStable = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.5",
            stableResult = Result.success(stable134),
            betaResult = Result.success(beta134b5)
        )
        assertEquals(stable134, returnToStable.getOrNull())

        // 3. Even if Beta channel fails, a newer Stable (1.3.4 > 1.3.4-beta.5) still upgrades cleanly.
        val stableWinsOnBetaFailure = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.5",
            stableResult = Result.success(stable134),
            betaResult = Result.failure(netErr)
        )
        assertEquals(stable134, stableWinsOnBetaFailure.getOrNull())

        // 4. If Beta channel fails while Stable (1.3.3) trails installed beta.4, do NOT falsely report UpToDate.
        val betaFailureSurfaced = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.4",
            stableResult = Result.success(stable133),
            betaResult = Result.failure(netErr)
        )
        assertTrue(betaFailureSurfaced.isFailure)

        // 5. If Stable channel fails while Beta already has a newer build (beta.5 > beta.4), offer Beta.
        val betaWinsOnStableFailure = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.4",
            stableResult = Result.failure(netErr),
            betaResult = Result.success(beta134b5)
        )
        assertEquals(beta134b5, betaWinsOnStableFailure.getOrNull())

        // 6. If Stable fails and Beta is not newer than installed beta.5, do NOT hide a possible 1.3.4 Stable release.
        val stableFailureSurfaced = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.5",
            stableResult = Result.failure(netErr),
            betaResult = Result.success(beta134b5)
        )
        assertTrue(stableFailureSurfaced.isFailure)

        // 7. Both channels fail -> failure.
        val bothFailed = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4-beta.4",
            stableResult = Result.failure(netErr),
            betaResult = Result.failure(netErr)
        )
        assertTrue(bothFailed.isFailure)

        // 8. Stable user (1.3.3) who explicitly opted into Beta -> upgrades directly to beta.5.
        val stableCrossTrackToBeta = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.3",
            stableResult = Result.success(stable133),
            betaResult = Result.success(beta134b5)
        )
        assertEquals(beta134b5, stableCrossTrackToBeta.getOrNull())

        // 9. Stable user (1.3.4) opted into Beta during post-release gap -> never downgrades to older beta.5.
        val postStableGapNoDowngrade = AppUpdateInstaller.resolveEffectiveBetaRelease(
            installedVersion = "1.3.4",
            stableResult = Result.success(stable134),
            betaResult = Result.success(beta134b5)
        )
        assertEquals(stable134, postStableGapNoDowngrade.getOrNull())
        assertFalse(AppUpdateParser.isNewerVersion(postStableGapNoDowngrade.getOrThrow().versionName, "1.3.4"))
    }

    @Test
    fun updaterEnforcesBoundedMetadataAndApkSizeCeilings() {
        assertEquals(256L * 1024L * 1024L, AppUpdateInstaller.MAX_APK_DOWNLOAD_BYTES)
        assertEquals(2 * 1024 * 1024, AppUpdateInstaller.MAX_METADATA_BODY_BYTES)

        val small = "hello-checksum".toByteArray(Charsets.UTF_8)
        assertEquals(
            "hello-checksum",
            AppUpdateInstaller.readBoundedUtf8Body(java.io.ByteArrayInputStream(small), maxBytes = 64)
        )

        val oversized = ByteArray(129) { 'a'.code.toByte() }
        var threw = false
        try {
            AppUpdateInstaller.readBoundedUtf8Body(java.io.ByteArrayInputStream(oversized), maxBytes = 128)
        } catch (_: java.io.IOException) {
            threw = true
        }
        assertTrue("Expected IOException when metadata response exceeds maxBytes", threw)
    }
}
