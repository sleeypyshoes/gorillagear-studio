package multicam.phone.link

import com.sun.net.httpserver.HttpExchange
import com.sun.net.httpserver.HttpServer
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.long
import java.io.ByteArrayOutputStream
import java.net.InetSocketAddress
import java.security.MessageDigest
import kotlin.random.Random
import kotlin.test.AfterTest
import kotlin.test.Test
import kotlin.test.assertContentEquals
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

/** A pretend PiPrompter that keeps to docs/link.md, with a few faults to switch on. */
private class FakePrompter : AutoCloseable {
    val got = ByteArrayOutputStream()
    var about = Json.parseToJsonElement("{}").jsonObject
    var state = "partial"
    var asked = 0
    var acceptAfter = 2
    var busyFor = 0
    var loseAnswer = false      // keeps the first piece, but the phone never hears so
    var spoil = false
    var full = false
    val pieces = ArrayList<Int>()
    private val server = HttpServer.create(InetSocketAddress("127.0.0.1", 0), 0).apply {
        createContext("/") { it.use(::answer) }
        start()
    }
    val address = "127.0.0.1:${server.address.port}"

    override fun close() = server.stop(0)

    private fun HttpExchange.say(status: Int, body: String) {
        sendResponseHeaders(status, body.length.toLong())
        responseBody.write(body.toByteArray())
    }

    private fun have() = """{"id": "c1", "have": ${got.size()}, "state": "$state", "piece_max": 1000}"""

    private fun answer(x: HttpExchange) {
        val sent = x.requestBody.readBytes()
        val path = x.requestURI.path
        if (path == "/phone/join") {
            return if (++asked > acceptAfter) x.say(200, """{"key": "k1"}""") else x.say(202, """{"waiting": "accept", "code": "4821"}""")
        }
        if (x.requestHeaders.getFirst("Authorization") != "Bearer k1") return x.say(401, "{}")
        if (busyFor > 0) {
            busyFor--
            x.responseHeaders.add("Retry-After", "1")
            return x.say(503, "{}")
        }
        when {
            path == "/phone/time" -> x.say(200, """{"now": ${System.currentTimeMillis() + 5000}}""")
            path == "/phone/clips" -> {
                if (full) return x.say(507, "{}")
                about = Json.parseToJsonElement(String(sent)).jsonObject
                x.say(200, have())
            }
            x.requestMethod == "PUT" -> {
                if (x.requestURI.query != "at=${got.size()}") return x.say(409, have())
                got.write(sent)
                pieces += sent.size
                if (got.size().toLong() == about["size"]!!.jsonPrimitive.long) state = "checking"
                if (loseAnswer) loseAnswer = false else x.say(200, have())
            }
            else -> {
                if (state == "checking") {
                    val sum = MessageDigest.getInstance("SHA-256").digest(got.toByteArray()).joinToString("") { "%02x".format(it) }
                    state = if (!spoil && sum == about["sha256"]!!.jsonPrimitive.content) "complete" else "failed"
                }
                x.say(200, have())
            }
        }
    }
}

class ClipSenderTest {
    private val prompter = FakePrompter()
    private val sender = ClipSender(prompter.address, "cam1", "Pixel 9", pollMs = 20)
    private val film = Random(1).nextBytes(4500)
    private val clip = ClipToSend("Pixel_1.mp4", film.size.toLong(), 1000, 2000) { at -> film.inputStream().apply { skip(at) } }
    private val said = ArrayList<Sending>()

    @AfterTest
    fun close() {
        sender.close()
        prompter.close()
    }

    private fun send(key: String = "k1") = runBlocking { withTimeout(20_000) { sender.send(clip, key) { said += it } } }

    @Test
    fun `waits to be accepted, and shows the code`() = runBlocking {
        val codes = ArrayList<String?>()
        assertEquals("k1", sender.join { codes += it.code })
        assertEquals(listOf<String?>("4821", "4821"), codes)
    }

    @Test
    fun `sends a clip in the pieces asked for`() {
        send()
        assertContentEquals(film, prompter.got.toByteArray())
        assertEquals(listOf(1000, 1000, 1000, 1000, 500), prompter.pieces)
        assertTrue(Sending.Checking in said)
        val offset = prompter.about["clock_offset_ms"]!!.jsonPrimitive.long
        assertTrue(offset in 4900..5100, "offset $offset")
    }

    @Test
    fun `carries on from what is there`() {
        prompter.got.write(film, 0, 2300)
        send()
        assertContentEquals(film, prompter.got.toByteArray())
        assertEquals(listOf(1000, 1000, 200), prompter.pieces)
    }

    @Test
    fun `a lost answer doesn't put a piece in twice`() {
        prompter.loseAnswer = true
        send()
        assertContentEquals(film, prompter.got.toByteArray())
        assertTrue(Sending.NoLink in said)
    }

    @Test
    fun `waits while the PiPrompter is busy`() {
        prompter.busyFor = 2
        send()
        assertContentEquals(film, prompter.got.toByteArray())
        assertTrue(Sending.NotNow in said)
    }

    @Test
    fun `says when it can't be kept`() {
        assertFailsWith<NotJoined> { send(key = "old") }
        prompter.full = true
        assertEquals("The PiPrompter's drive is full", assertFailsWith<PhoneError> { send() }.message)
        prompter.full = false
        prompter.spoil = true
        assertFailsWith<PhoneError> { send() }
    }
}
