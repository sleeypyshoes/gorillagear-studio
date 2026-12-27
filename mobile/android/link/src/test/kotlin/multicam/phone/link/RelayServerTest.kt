package multicam.phone.link

import kotlinx.coroutines.runBlocking
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.boolean
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import java.net.ServerSocket
import java.net.URI
import java.net.http.HttpClient
import java.net.http.HttpRequest
import java.net.http.HttpResponse
import kotlin.test.AfterTest
import kotlin.test.BeforeTest
import kotlin.test.Test
import kotlin.test.assertContains
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class RelayServerTest {
    private val port = ServerSocket(0).use { it.localPort }
    private val phone = FakePhone()
    private val server = RelayServer(phone, "0.1.0", port)
    private val http = HttpClient.newHttpClient()

    @BeforeTest
    fun start() = runBlocking { server.start() }

    @AfterTest
    fun stop() = runBlocking { server.stop() }

    private fun ask(path: String, body: String? = null, origin: String? = null): HttpResponse<String> {
        val r = HttpRequest.newBuilder(URI("http://127.0.0.1:$port$path"))
        if (body != null) r.POST(HttpRequest.BodyPublishers.ofString(body))
        if (origin != null) r.header("Origin", origin)
        return http.send(r.build(), HttpResponse.BodyHandlers.ofString())
    }

    private fun json(r: HttpResponse<String>) = Json.parseToJsonElement(r.body()).jsonObject

    @Test
    fun `state is one camera in multicam's shape`() {
        val cam = json(ask("/api/state"))["cameras"]!!.jsonArray.single().jsonObject
        assertEquals("phone", cam["id"]!!.jsonPrimitive.content)
        val state = cam["state"]!!.jsonObject
        assertTrue(state["connected"]!!.jsonPrimitive.boolean)
        assertEquals("426.7", state["storage"]!!.jsonObject["minutes"]!!.jsonPrimitive.content)
    }

    @Test
    fun `record starts and stops`() {
        assertTrue(json(ask("/api/cameras/phone/record", """{"on": true}"""))["ok"]!!.jsonPrimitive.boolean)
        assertTrue(phone.state.value.recording)
        ask("/api/cameras/phone/record", """{"on": false}""")
        assertFalse(phone.state.value.recording)
    }

    @Test
    fun `an error is said in words`() {
        val r = ask("/api/cameras/phone/setting", """{"key": "iso", "value": "800"}""")
        assertEquals(400, r.statusCode())
        assertContains(r.body(), "no setting called iso")
        assertEquals(400, ask("/api/cameras/phone/setting", "nonsense").statusCode())
    }

    @Test
    fun `a web page can't press record`() {
        assertEquals(403, ask("/api/cameras/phone/record", """{"on": true}""", "https://example.com").statusCode())
        assertFalse(phone.state.value.recording)
    }

    @Test
    fun `with a key it answers nobody else on the phone`() = runBlocking {
        val port = ServerSocket(0).use { it.localPort }
        val own = RelayServer(FakePhone(), "1", port, door = "secret")
        own.start()
        try {
            fun ask(key: String?) = HttpClient.newHttpClient().send(HttpRequest.newBuilder(URI("http://127.0.0.1:$port/api/state"))
                .apply { if (key != null) header("X-Gorillagear-Door", key) }.build(), HttpResponse.BodyHandlers.ofString()).statusCode()
            assertEquals(403, ask(null))
            assertEquals(403, ask("guess"))
            assertEquals(200, ask("secret"))
        } finally {
            own.stop()
        }
    }

    @Test
    fun `only local addresses`() {
        listOf("127.0.0.1", "192.168.1.5", "10.43.0.7", "::1", "fe80::1%wlan0", "fd12::3").forEach { assertTrue(isLocal(it), it) }
        listOf("8.8.8.8", "2001:db8::1", "example.com", "").forEach { assertFalse(isLocal(it), it) }
    }
}
