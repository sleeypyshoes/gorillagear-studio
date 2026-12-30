package gorillagear.studio

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import gorillagear.tv.Address
import gorillagear.tv.Finder
import gorillagear.tv.PROMPTER_PORT
import java.net.HttpURLConnection
import java.net.Inet4Address
import java.net.InetSocketAddress
import java.net.Socket
import java.net.URI
import java.net.URL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import org.json.JSONArray
import org.json.JSONObject

data class Found(val name: String, val address: Address)

/** Studios running on other machines: a Raspberry Pi, a computer, or another phone. */
object Studios {
    const val PORT = 8070
    private val many = Dispatchers.IO.limitedParallelism(64)

    /** What was typed, as Studio's address: it is the front door, whichever app's address it was. Null when it is no address. */
    fun parse(text: String): Address? =
        Address.parse(text)?.let { if (it.scheme == "http" && it.port == PROMPTER_PORT) it.copy(port = PORT) else it }

    /** The front door of the machine a page is on: its address without the page. Null for this phone, and for the internet. */
    fun door(page: String): Address? {
        val at = Address.parse(page)?.takeIf { !isSelf(it.host) && (it.scheme == "http" || it.onWifi || it.host.endsWith(".ts.net")) } ?: return null
        return at.copy(port = URI(page).port.takeIf { it > 0 })
    }

    /** Where the Studio of another machine's page may be: at the page's own address, or beside it where the page is one of its apps', such
     *  as its cameras on port 8080. The app then stays the window for all of that machine. */
    fun doors(page: String): List<Address> = door(page)?.let { if (it.scheme == "http" && it.port != PORT) listOf(it, it.copy(port = PORT)) else listOf(it) }.orEmpty()

    fun isSelf(host: String) = host == "localhost" || host.endsWith(".localhost") || host == "0.0.0.0" || host.startsWith("127.") || ':' in host

    /** Studios joined before, the last one first, as they are kept. */
    fun joined(kept: String?): List<Found> = runCatching {
        val all = JSONArray(kept ?: "[]")
        (0 until all.length()).mapNotNull { i ->
            val one = all.getJSONObject(i)
            Address.parse(one.getString("at"))?.let { Found(one.getString("name"), it) }
        }
    }.getOrDefault(emptyList())

    /** A machine keeps its name when its address changes, so the name goes with its newest address. */
    fun remember(kept: String?, one: Found): String {
        val others = joined(kept).filter { it.address != one.address && it.name != one.name }
        return JSONArray((listOf(one) + others).take(6).map { JSONObject().put("name", it.name).put("at", it.address.base) }).toString()
    }

    /** The Studio at an address, or null. */
    suspend fun ask(at: Address, timeoutMs: Int = 4000): Found? = withContext(many) {
        try {
            val link = URL(at.base + "/api/ping").openConnection() as HttpURLConnection
            link.connectTimeout = timeoutMs
            link.readTimeout = timeoutMs
            try {
                nameIn(link.inputStream.reader().use { it.readText() })?.let { Found(it.ifEmpty { at.short }, at) }
            } finally {
                link.disconnect()
            }
        } catch (_: Exception) {
            null
        }
    }

    /** The machine's name in Studio's answer, or null when something else answered. */
    fun nameIn(answer: String): String? =
        runCatching { JSONObject(answer) }.getOrNull()?.takeIf { it.optString("app") == "gorillagear-studio" }?.optString("machine")?.take(40)

    suspend fun find(context: Context): List<Found> = coroutineScope {
        own(context).flatMap(Finder::neighbours).distinct()
            .map { host -> async(many) { if (open(host)) ask(Address("http", host, PORT), 8000) else null } }
            .awaitAll().filterNotNull()
    }

    private fun open(host: String) = try {
        Socket().use { it.connect(InetSocketAddress(host, PORT), 1500) }
        true
    } catch (_: Exception) {
        false
    }

    /** This phone's own home addresses: on Wi-Fi, a cable or its own hotspot, never the mobile network's. */
    private fun own(context: Context): List<Inet4Address> {
        val net = context.getSystemService(ConnectivityManager::class.java)
        @Suppress("DEPRECATION")
        return net.allNetworks.filter { n ->
            net.getNetworkCapabilities(n)?.let {
                it.hasTransport(NetworkCapabilities.TRANSPORT_WIFI) || it.hasTransport(NetworkCapabilities.TRANSPORT_ETHERNET)
            } == true
        }.flatMap { n -> net.getLinkProperties(n)?.linkAddresses.orEmpty().mapNotNull { it.address as? Inet4Address } }
            .filter { Address.isHome(it.hostAddress.orEmpty()) }
    }
}
