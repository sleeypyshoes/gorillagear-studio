package gorillagear.tv

import java.net.URI

const val PROMPTER_PORT = 8000

/** Where a PiPrompter is: `http://192.168.1.20:8000`, or its https entrance from the internet. */
data class Address(val scheme: String, val host: String, val port: Int?) {
    val base get() = "$scheme://$host" + (port?.let { ":$it" } ?: "")
    val remote get() = "$base/remote"
    val tv get() = "$base/tv"

    /** As a person would type it. */
    val short get() = host + (port?.takeIf { it != PROMPTER_PORT }?.let { ":$it" } ?: "")

    /** On the Wi-Fi this TV is on, so reached over it even when that Wi-Fi has no internet. */
    val onWifi get() = isHome(host)

    companion object {
        /** What was typed or pasted, or null when it is no address, or is plain http to somewhere on the internet. */
        fun parse(text: String): Address? {
            val typed = text.trim()
            if (typed.isEmpty() || typed.any(Char::isWhitespace)) return null
            val given = typed.substringBefore("://", "").lowercase()
            val uri = try {
                URI(if (given.isEmpty()) "x://$typed" else typed)
            } catch (_: Exception) {
                return null
            }
            val host = uri.host?.lowercase()?.trimEnd('.') ?: return null
            if (host.all { it.isDigit() || it == '.' } && ipv4(host) == null) return null
            val scheme = given.ifEmpty { if (isHome(host) || isTailscale(host)) "http" else "https" }
            val port = uri.port.takeIf { it > 0 }
            return when (scheme) {
                "https" -> Address(scheme, host, port)
                "http" if isHome(host) || isTailscale(host) || host.endsWith(".ts.net") ->
                    Address(scheme, host, port ?: PROMPTER_PORT)
                else -> null
            }
        }

        /** A private address, or a name only a home network knows. */
        fun isHome(host: String): Boolean {
            val ip = ipv4(host) ?: return '.' !in host || host.endsWith(".local") || host.endsWith(".lan") || host.endsWith(".home")
            return ip[0] == 10 || ip[0] == 172 && ip[1] in 16..31 || ip[0] == 192 && ip[1] == 168 || ip[0] == 169 && ip[1] == 254
        }

        /** Tailscale encrypts what goes to these itself. */
        private fun isTailscale(host: String) = ipv4(host)?.let { it[0] == 100 && it[1] in 64..127 } ?: false

        private fun ipv4(host: String): List<Int>? =
            host.split('.').map { it.toIntOrNull()?.takeIf { n -> n in 0..255 } ?: return null }.takeIf { it.size == 4 }
    }
}
