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
}
