package com.antigravity.mobile.data.model

import com.antigravity.mobile.data.service.ConnectionManager
import com.antigravity.mobile.ui.util.loc
import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

@Serializable
data class PairingInfo(
    val host: String,
    val port: Int,
    val code: String,
    val ssl: Boolean = false,
    val lanHost: String? = null,
    val lanPort: Int? = null,
    val ddnsHost: String? = null,
    val relayHost: String? = null,
    val os: String? = null,
    val platform: String? = null,
    val e2eePubKey: String? = null,
    val cfAccessClientId: String? = null,
    val cfAccessClientSecret: String? = null
) {
    val cfAccessOrigin: String?
        get() {
            val cid = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId)
            val csec = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret)
            if (cid == null || csec == null) return null
            return com.antigravity.mobile.data.service.CloudflareAccessAuth.normalizedCustomOrigin(serverBaseUrl)
        }

    fun withCloudflareAccessCredentials(clientId: String?, clientSecret: String?): PairingInfo {
        val cid = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(clientId)
        val csec = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(clientSecret)
        return copy(
            cfAccessClientId = if (cid != null && csec != null) cid else null,
            cfAccessClientSecret = if (cid != null && csec != null) csec else null
        )
    }
    val serverBaseUrl: String
        get() = formatUrl(host, port, ssl)

    val lanBaseUrl: String?
        get() {
            val lan = lanHost?.takeIf { it.isNotBlank() } ?: return null
            val resolvedLanPort = lanPort ?: if (ssl) 58900 else port
            val resolvedLanSsl = if (ssl && ConnectionManager.isLanHost(lan)) false else ssl
            return formatUrl(lan, resolvedLanPort, resolvedLanSsl)
        }

    val ddnsBaseUrl: String?
        get() = ddnsHost?.takeIf { it.isNotBlank() }?.let { formatDdnsUrl(it, port, ssl) }

    val relayBaseUrl: String?
        get() = relayHost?.takeIf { it.isNotBlank() }?.let { formatUrl(it, port, ssl) }

    fun candidateBaseUrls(): List<String> {
        val list = mutableListOf<String>()
        lanBaseUrl?.let { if (!list.contains(it)) list.add(it) }
        val primary = serverBaseUrl
        if (!list.contains(primary)) list.add(primary)
        relayBaseUrl?.let { if (!list.contains(it)) list.add(it) }
        ddnsBaseUrl?.let { if (!list.contains(it)) list.add(it) }
        return list
    }

    companion object {
        fun formatUrl(host: String, port: Int, ssl: Boolean): String {
            val scheme = if (ssl) "https://" else "http://"
            var formattedHost = host.trim()
            if (!formattedHost.startsWith("[") && formattedHost.count { it == ':' } >= 2) {
                formattedHost = "[$formattedHost]"
            }
            if ((ssl && port == 443) || (!ssl && port == 80)) {
                return "$scheme$formattedHost"
            }
            return "$scheme$formattedHost:$port"
        }

        /**
         * Resolves a DDNS / custom domain value (bare host, `host:port`, `[ipv6]:port`, or full URL)
         * into a reachable endpoint URL. Public DDNS domains never fall back to cleartext HTTP on
         * the LAN gateway port (58900), defaulting instead to HTTPS port 443 when no port is given.
         */
        internal fun formatDdnsUrl(rawDdns: String, fallbackPort: Int, fallbackSsl: Boolean): String {
            var working = rawDdns.trim()
            var explicitHttps = false
            var explicitHttp = false
            val lower = working.lowercase()
            when {
                lower.startsWith("https://") -> {
                    explicitHttps = true
                    working = working.substringAfter("://")
                }
                lower.startsWith("http://") -> {
                    explicitHttp = true
                    working = working.substringAfter("://")
                }
            }
            val slashIdx = working.indexOfAny(charArrayOf('/', '?', '#'))
            if (slashIdx >= 0) {
                working = working.substring(0, slashIdx)
            }
            working = working.trim()

            var explicitPort: Int? = null
            if (working.startsWith("[")) {
                val endBracket = working.indexOf(']')
                if (endBracket > 0) {
                    val hostPart = working.substring(1, endBracket).trim()
                    val tail = working.substring(endBracket + 1).trim()
                    if (tail.startsWith(":")) {
                        val parsed = tail.substring(1).toIntOrNull()
                        if (parsed != null && parsed in 1..65535) {
                            explicitPort = parsed
                        }
                    }
                    working = hostPart
                }
            } else if (working.count { it == ':' } == 1) {
                val idx = working.lastIndexOf(':')
                val parsed = working.substring(idx + 1).toIntOrNull()
                if (parsed != null && parsed in 1..65535) {
                    working = working.substring(0, idx).trim()
                    explicitPort = parsed
                }
            }

            val isPrivate = ConnectionManager.isPrivateOrTailscaleHost(working)
            val effectiveSsl = when {
                explicitHttps -> true
                explicitHttp -> false
                !isPrivate -> true
                else -> fallbackSsl
            }
            val effectivePort = when {
                explicitPort != null -> explicitPort
                explicitHttps -> 443
                explicitHttp -> if (isPrivate) fallbackPort else 80
                !isPrivate -> if (fallbackSsl) fallbackPort else 443
                else -> fallbackPort
            }
            return formatUrl(working, effectivePort, effectiveSsl)
        }

        data class PairingCandidatePlan(
            val candidates: List<String>,
            val lanOnlyOnCellular: Boolean = false,
            val skippedLanDisplay: String? = null
        )

        /**
         * Orders and filters pairing candidates for the current network transport:
         * - On pure cellular without Wi-Fi or VPN ([strictlyAvoidLan]), skips unreachable private LAN
         *   candidates when public paths exist (avoiding 10s timeouts and error masking), and signals
         *   [PairingCandidatePlan.lanOnlyOnCellular] when the QR contained only private addresses.
         * - On cellular with an active VPN ([isCellular]), tries public paths before private/Tailscale.
         * - On Wi-Fi / Ethernet, preserves candidate order (LAN first, then public).
         */
        fun selectPairingCandidates(
            rawCandidates: List<String>,
            strictlyAvoidLan: Boolean,
            isCellular: Boolean
        ): PairingCandidatePlan {
            fun isLoopbackUrl(u: String): Boolean {
                val h = ConnectionManager.extractHost(u).lowercase()
                return h == "127.0.0.1" || h == "localhost" || h == "::1"
            }
            val loopbackPaths = rawCandidates.filter { isLoopbackUrl(it) }
            val privatePaths = rawCandidates.filter {
                !isLoopbackUrl(it) && ConnectionManager.isPrivateOrTailscaleHost(ConnectionManager.extractHost(it))
            }
            val publicPaths = rawCandidates.filterNot { it in privatePaths || it in loopbackPaths }
            if (strictlyAvoidLan) {
                val allowed = loopbackPaths + publicPaths
                if (allowed.isNotEmpty()) {
                    return PairingCandidatePlan(candidates = allowed)
                }
                return PairingCandidatePlan(
                    candidates = emptyList(),
                    lanOnlyOnCellular = true,
                    skippedLanDisplay = privatePaths.firstOrNull()
                )
            }
            if (isCellular) {
                return PairingCandidatePlan(candidates = loopbackPaths + publicPaths + privatePaths)
            }
            return PairingCandidatePlan(candidates = rawCandidates)
        }

        private fun isPairingUriChar(ch: Char): Boolean {
            return ch in '0'..'9' ||
                ch in 'A'..'Z' ||
                ch in 'a'..'z' ||
                ch == '-' || ch == '.' || ch == '_' || ch == '~' ||
                ch == '%' || ch == '+' || ch == '&' || ch == '=' ||
                ch == ':' || ch == '/' || ch == '?' ||
                ch == '[' || ch == ']'
        }

        /**
         * Tolerantly extracts the first pairing URI (`agy://pair?...`, `multigravity://pair?...`,
         * or `antigravity://pair?...`) from raw clipboard/terminal text, handling prefixes such as
         * `🔗 配对 URI:` and terminal hard line wraps without absorbing trailing prose.
         */
        fun extractPairingUri(rawText: String): String? {
            val normalized = rawText.replace("\r\n", "\n").replace('\r', '\n')
            val lines = normalized.split('\n')
            val prefixes = listOf("agy://pair?", "multigravity://pair?", "antigravity://pair?")

            var startLineIdx = -1
            var startCol = -1
            for (i in lines.indices) {
                val lower = lines[i].lowercase()
                var earliest = -1
                for (prefix in prefixes) {
                    val idx = lower.indexOf(prefix)
                    if (idx >= 0 && (earliest < 0 || idx < earliest)) {
                        earliest = idx
                    }
                }
                if (earliest >= 0) {
                    startLineIdx = i
                    startCol = earliest
                    break
                }
            }
            if (startLineIdx < 0 || startCol < 0) return null

            val firstLine = lines[startLineIdx]
            var endCol = startCol
            while (endCol < firstLine.length && isPairingUriChar(firstLine[endCol])) {
                endCol++
            }
            val sb = StringBuilder(firstLine.substring(startCol, endCol))
            val remainderAfterUri = firstLine.substring(endCol).trim()

            // Stitch wrapped continuation lines only when the URI reached the end of the line.
            if (remainderAfterUri.isEmpty()) {
                var prevLineLength = firstLine.trim().length
                var nextIdx = startLineIdx + 1
                while (nextIdx < lines.size) {
                    val rawNext = lines[nextIdx].trim()
                    if (rawNext.isEmpty()) break
                    if (!rawNext.all { isPairingUriChar(it) }) break

                    val accLower = sb.toString().lowercase()
                    val missingCoreParam = !accLower.contains("host=") || !accLower.contains("code=")
                    val looksLikeQueryContinuation = rawNext.startsWith("&") || rawNext.contains("=")
                    val likelyTerminalWrap = prevLineLength >= 32
                    if (missingCoreParam || looksLikeQueryContinuation || likelyTerminalWrap) {
                        sb.append(rawNext)
                        prevLineLength = rawNext.length
                        nextIdx++
                    } else {
                        break
                    }
                }
            }

            return sb.toString().takeIf { it.isNotEmpty() }
        }

        private fun isSafePairingHost(raw: String): Boolean {
            if (raw.isEmpty() || raw.length > 255) return false
            for (ch in raw) {
                if (ch.isWhitespace() || ch.code <= 0x1F || ch.code == 0x7F) return false
                if (ch == '@' || ch == '/' || ch == '\\' || ch == '?' || ch == '#') return false
            }
            return true
        }

        fun parseFromUri(uriString: String): PairingInfo? {
            val rawTrimmed = uriString.trim()
            val rawLower = rawTrimmed.lowercase()
            val isDirectSingleLineUri = !rawTrimmed.any { it.isWhitespace() } && (
                rawLower.startsWith("agy://pair?") ||
                    rawLower.startsWith("multigravity://pair?") ||
                    rawLower.startsWith("antigravity://pair?")
                )
            val trimmed = if (isDirectSingleLineUri) rawTrimmed else (extractPairingUri(uriString) ?: rawTrimmed)
            val lower = trimmed.lowercase()
            if (!lower.startsWith("agy://pair") &&
                !lower.startsWith("multigravity://pair") &&
                !lower.startsWith("antigravity://pair")
            ) {
                return null
            }

            val queryPart = trimmed.substringAfter('?', "")
            if (queryPart.isEmpty()) return null

            val params = queryPart.split("&").associate {
                val pair = it.split("=", limit = 2)
                val key = pair[0].lowercase()
                val value = if (pair.size > 1) pair[1] else ""
                val decoded = runCatching { java.net.URLDecoder.decode(value, "UTF-8") }.getOrDefault(value)
                key to decoded
            }

            val rawHost = params["host"]?.trim() ?: return null
            if (!isSafePairingHost(rawHost)) return null

            val port = if (params.containsKey("port")) {
                params["port"]?.trim()?.toIntOrNull()?.takeIf { it in 1..65535 } ?: return null
            } else {
                443
            }

            val rawCode = params["code"] ?: return null
            if (rawCode.any { it.code <= 0x1F || it.code == 0x7F }) return null
            val code = rawCode.trim()
            if (code.isEmpty()) return null

            val rawLan = params["lan"]?.trim()?.takeIf { it.isNotEmpty() }
            val lan = rawLan
                ?.takeIf { isSafePairingHost(it) }
                ?.takeIf {
                    val bare = it.removePrefix("[").removeSuffix("]")
                    ConnectionManager.isPrivateOrTailscaleHost(bare)
                }
            val lanPort = if (lan != null) {
                params["lan_port"]?.trim()?.toIntOrNull()?.takeIf { it in 1..65535 }
            } else {
                null
            }
            val ddns = params["ddns"]?.trim()?.takeIf { it.isNotEmpty() && isSafePairingHost(it) }
            val relay = params["relay"]?.trim()?.takeIf { it.isNotEmpty() && isSafePairingHost(it) }
            val os = params["os"]
            val platform = params["platform"]
            val e2eePubKey = params["pk"]?.trim()?.takeIf { it.isNotEmpty() }

            var host = rawHost
            if (!host.contains(".") && !host.contains(":") && !host.equals("localhost", ignoreCase = true)) {
                host = "$host.jiuge.space"
            }

            val ssl = params["ssl"]?.let { it == "1" || it.equals("true", ignoreCase = true) }
                ?: (port == 443 || !ConnectionManager.isPrivateOrTailscaleHost(host))

            var cleanRelay = relay
            if (cleanRelay != null && !cleanRelay.contains(".") && !cleanRelay.contains(":") && !cleanRelay.equals("localhost", ignoreCase = true)) {
                cleanRelay = "$cleanRelay.jiuge.space"
            }

            return PairingInfo(
                host = host,
                port = port,
                code = code,
                ssl = ssl,
                lanHost = lan,
                lanPort = lanPort,
                ddnsHost = ddns,
                relayHost = cleanRelay,
                os = os,
                platform = platform,
                e2eePubKey = e2eePubKey
            )
        }

        /**
         * Normalizes manual pairing form inputs (host, port, code, ssl) so pasting a full
         * `https://...` URL, `host:port`, or an official managed relay host works seamlessly
         * even if the user left the SSL toggle off or kept the default LAN port 58900.
         */
        fun fromManualInput(
            rawHost: String,
            rawPort: Int,
            rawCode: String,
            ssl: Boolean,
            cfAccessClientId: String? = null,
            cfAccessClientSecret: String? = null
        ): PairingInfo {
            var working = rawHost.trim()
            var effectivePort = rawPort
            var effectiveSsl = ssl
            var hasExplicitSchemeHttps = false
            var hasExplicitUrlPort = false

            val lower = working.lowercase()
            if (lower.startsWith("https://") || lower.startsWith("http://")) {
                hasExplicitSchemeHttps = lower.startsWith("https://")
                if (hasExplicitSchemeHttps) {
                    effectiveSsl = true
                }
                working = working.substringAfter("://")
                val slashIdx = working.indexOfAny(charArrayOf('/', '?', '#'))
                if (slashIdx >= 0) {
                    working = working.substring(0, slashIdx)
                }
            } else {
                val slashIdx = working.indexOfAny(charArrayOf('/', '?', '#'))
                if (slashIdx >= 0) {
                    working = working.substring(0, slashIdx)
                }
            }
            working = working.trim()

            // Extract embedded :port when user enters host:port or [ipv6]:port
            if (working.startsWith("[")) {
                val endBracket = working.indexOf(']')
                if (endBracket > 0) {
                    val hostPart = working.substring(1, endBracket).trim()
                    val tail = working.substring(endBracket + 1).trim()
                    if (tail.startsWith(":")) {
                        val parsed = tail.substring(1).toIntOrNull()
                        if (parsed != null && parsed in 1..65535) {
                            effectivePort = parsed
                            hasExplicitUrlPort = true
                        }
                    }
                    working = hostPart
                }
            } else if (working.count { it == ':' } == 1) {
                val idx = working.lastIndexOf(':')
                val portStr = working.substring(idx + 1)
                val parsed = portStr.toIntOrNull()
                if (parsed != null && parsed in 1..65535) {
                    working = working.substring(0, idx).trim()
                    effectivePort = parsed
                    hasExplicitUrlPort = true
                }
            }

            if (working.isNotEmpty() &&
                !working.contains(".") &&
                !working.contains(":") &&
                !working.equals("localhost", ignoreCase = true)
            ) {
                working = "$working.jiuge.space"
            }

            val isKnownRelay = ConnectionManager.isRelayHost(working)
            if (isKnownRelay) {
                effectiveSsl = true
            }
            if ((hasExplicitSchemeHttps || isKnownRelay) && !hasExplicitUrlPort && effectivePort == 58900) {
                effectivePort = 443
            }
            if (effectivePort == 443 && !ConnectionManager.isPrivateOrTailscaleHost(working)) {
                effectiveSsl = true
            }

            val cleanCfId = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientId)
            val cleanCfSecret = com.antigravity.mobile.data.service.CloudflareAccessAuth.sanitizeHeaderValue(cfAccessClientSecret)
            return PairingInfo(
                host = working,
                port = effectivePort,
                code = rawCode.trim(),
                ssl = effectiveSsl,
                cfAccessClientId = if (cleanCfId != null && cleanCfSecret != null) cleanCfId else null,
                cfAccessClientSecret = if (cleanCfId != null && cleanCfSecret != null) cleanCfSecret else null
            )
        }
    }

    val gatewayDisplayName: String
        get() = when ((platform ?: os)?.lowercase()) {
            "windows", "win" -> "Windows 网关".loc
            "darwin", "macos", "mac" -> "Mac 网关".loc
            "linux" -> "Linux 网关".loc
            else -> "网关".loc
        }
}

@Serializable
data class PairRequest(
    @SerialName("pairing_code") val pairingCode: String,
    @SerialName("device_name") val deviceName: String,
    @SerialName("platform") val platform: String = "android",
    @SerialName("e2ee_pub") val e2eePub: String? = null
)

@Serializable
data class EndpointInfo(
    val type: String,
    val url: String
)

@Serializable
data class PairResponse(
    @SerialName("device_id") val deviceId: String,
    @SerialName("device_token") val deviceToken: String,
    val endpoints: List<EndpointInfo>? = null,
    val os: String? = null,
    val platform: String? = null,
    @SerialName("gateway_id") val gatewayId: String? = null,
    @SerialName("gateway_name") val gatewayName: String? = null,
    @SerialName("e2ee_gateway_pub") val e2eeGatewayPub: String? = null,
    @SerialName("e2ee_salt") val e2eeSalt: String? = null,
    @SerialName("relay_cloud_url") val relayCloudUrl: String? = null,
    @SerialName("can_delegate_pair") val canDelegatePair: Boolean = false
)

@Serializable
data class WsTicketResponse(
    val ticket: String = "",
    @SerialName("expires_in") val expiresIn: Int = 30
)
