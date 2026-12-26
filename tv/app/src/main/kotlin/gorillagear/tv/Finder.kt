package gorillagear.tv

import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import org.json.JSONObject

enum class Answer { PROMPTER, SOMETHING_ELSE, NOTHING }

/** Finds PiPrompters on the Wi-Fi, and says whether one is at an address. */
object Finder {
    /** The name the prompter's own machine goes by on the network. */
    private const val USUAL_NAME = "autocue.local"
    private val many = Dispatchers.IO.limitedParallelism(64)

    suspend fun ask(at: Address, timeoutMs: Int = 4000): Answer = withContext(many) {
        try {
            val link = URL(at.remote).openConnection() as HttpURLConnection
            link.connectTimeout = timeoutMs
            link.readTimeout = timeoutMs
            try {
                val code = link.responseCode
                if (code >= 500) return@withContext Answer.NOTHING      // the internet entrance answers for a prompter that is off
                // Refused is an answer too: the page where a new phone asks to be let in
                val page = (if (code < 400) link.inputStream else link.errorStream)
                    ?.reader()?.use { r -> CharArray(4096).let { String(it, 0, fill(r, it)) } }
                if (page != null && isPrompter(page)) Answer.PROMPTER else Answer.SOMETHING_ELSE
            } finally {
                link.disconnect()
            }
        } catch (_: Exception) {
            Answer.NOTHING
        }
    }

    /** What the machine there calls itself, for a list of more than one; "" when it doesn't say. */
    suspend fun name(at: Address): String = withContext(many) {
        try {
            val link = URL(at.base + "/api/ping").openConnection() as HttpURLConnection
            link.connectTimeout = 3000
            link.readTimeout = 3000
            try {
                JSONObject(link.inputStream.reader().use { it.readText() }).optString("machine").take(40)
            } finally {
                link.disconnect()
            }
        } catch (_: Exception) {
            ""
        }
    }

    /** The prompters among this TV's neighbours. Takes about six seconds, and three times that when there are none. */
    suspend fun find(own: List<Inet4Address>): List<Address> {
        val near = own.flatMap(::neighbours).distinct()
        return among(near, 1500)
            .ifEmpty { listOfNotNull(Address("http", USUAL_NAME, PROMPTER_PORT).takeIf { ask(it) == Answer.PROMPTER }) }
            .ifEmpty { among(near, 3000) }      // a slow TV or a weak signal
    }

    private suspend fun among(hosts: List<String>, timeoutMs: Int): List<Address> = coroutineScope {
        hosts.map { host ->
            async(many) {
                Address("http", host, PROMPTER_PORT).takeIf { open(host, timeoutMs) && ask(it, 8000) == Answer.PROMPTER }
            }
        }.awaitAll().filterNotNull()
    }

    /** The other 253 addresses a home router hands out beside this one. */
    fun neighbours(own: Inet4Address): List<String> {
        val ip = own.address.map { it.toInt() and 0xff }
        return (1..254).filter { it != ip[3] }.map { "${ip[0]}.${ip[1]}.${ip[2]}.$it" }
    }

    /** The remote's page, its PIN page from the internet, or the one where a new phone asks to be let in: all carry the name in their title. */
    fun isPrompter(page: String) = Regex("<title>[^<]*PiPrompter").containsMatchIn(page)

    private fun open(host: String, timeoutMs: Int) = try {
        Socket().use { it.connect(InetSocketAddress(host, PROMPTER_PORT), timeoutMs) }
        true
    } catch (_: Exception) {
        false
    }

    private fun fill(from: java.io.Reader, into: CharArray): Int {
        var n = 0
        while (n < into.size) {
            val more = from.read(into, n, into.size - n)
            if (more < 0) break
            n += more
        }
        return n
    }
}
