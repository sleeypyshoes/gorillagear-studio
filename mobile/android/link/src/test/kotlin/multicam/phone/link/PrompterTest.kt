package multicam.phone.link

import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCallPipeline
import io.ktor.server.application.call
import io.ktor.server.application.install
import io.ktor.server.cio.CIO
import io.ktor.server.engine.embeddedServer
import io.ktor.server.request.path
import io.ktor.server.request.receiveText
import io.ktor.server.response.respondText
import io.ktor.server.routing.post
import io.ktor.server.routing.routing
import io.ktor.server.websocket.WebSockets
import io.ktor.server.websocket.webSocket
import io.ktor.websocket.send
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonObject
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class PrompterTest {
    private fun w(i: Int, t: String) = """<span class="word" data-word-index="$i">$t</span>"""
    private val html = "<h1>${w(0, "Welcome")}</h1>\n<p>${w(1, "R&amp;D")} <em>${w(2, "is")}</em> ${w(3, "5&#176;")}<br/>\n${w(4, "now")}</p>\n" +
        "<ul>\n<li>${w(5, "one")}</li>\n<li>${w(6, "two")}</li>\n</ul>"

    private fun PromptState.got(json: String) = after(Json.parseToJsonElement(json).jsonObject)
    private fun Script.said(i: Int) = word(i)?.let { text.substring(it.start, it.end) }

    @Test
    fun `words keep the prompter's numbers`() {
        val s = parseScript(html)
        assertEquals("Welcome\n\nR&D is 5°\nnow\n\none\ntwo", s.text)
        assertEquals(listOf("Welcome", "R&D", "is", "5°", "now", "one", "two"), (0..6).map { s.said(it) })
        assertEquals("Welcome", s.headings.single().let { s.text.substring(it.start, it.end) })
        assertEquals("two", s.said(99))
        assertNull(Script.EMPTY.word(0))
    }

    @Test
    fun `a heading further down is where its words are`() {
        val s = parseScript("<p>${w(0, "First")}</p>\n<h2>${w(1, "Part")} ${w(2, "two")}</h2>")
        assertEquals("Part two", s.headings.single().let { s.text.substring(it.start, it.end) })
    }

    @Test
    fun `follows a read`() {
        val quoted = Json.encodeToString(html)
        var s = PromptState().got("""{"type": "init", "scriptHtml": $quoted, "wordIndex": 2, "prompting": false}""")
        assertTrue(s.connected)
        assertEquals(2, s.word)
        s = s.got("""{"type": "prompting_state", "prompting": true, "paused": false, "wordIndex": 2}""").got("""{"type": "listening"}""")
        assertTrue(s.prompting && s.listening)
        s = s.got("""{"type": "position", "wordIndex": 4}""")
        assertEquals(4, s.word)
        s = s.got("""{"type": "paused", "paused": true}""").got("""{"type": "position", "wordIndex": 5}""")
        assertEquals(4, s.word)
        s = s.got("""{"type": "paused", "paused": false}""").got("""{"type": "script_updated", "scriptHtml": $quoted, "wordIndex": null}""")
        assertEquals(4, s.word)
        s = s.got("""{"type": "prompting_state", "prompting": false, "paused": false}""")
        assertTrue(!s.listening)
        assertEquals(0, s.got("""{"type": "script_updated", "scriptHtml": $quoted}""").word)
        assertEquals(s, s.got("""{"type": "prompting_state", "prompting": true, "freestyle": true}"""))
        assertEquals(s, s.got("""{"type": "battery", "level": 5}"""))
    }

    // ----- being let in ---------------------------------------------------------------------------
    /** A pretend PiPrompter that lets devices in one by one, as in docs/link.md. [answers] are for /phone/join, in turn. */
    private class Gate(private val answers: List<Pair<Int, String>>) : AutoCloseable {
        @Volatile var key: String? = "k2"
        val hellos = CopyOnWriteArrayList<String>()
        val handshakes = CopyOnWriteArrayList<String?>()
        private val server = embeddedServer(CIO, 0, "127.0.0.1") {
            install(WebSockets)
            intercept(ApplicationCallPipeline.Plugins) {
                if (call.request.path() != "/ws") return@intercept
                val shown = call.request.headers["Authorization"]
                handshakes += shown
                if (key != null && shown != "Bearer $key") {
                    call.respondText("{}", status = HttpStatusCode.Unauthorized)
                    finish()
                }
            }
            routing {
                webSocket("/ws") {
                    send("""{"type": "init", "scriptHtml": "Hello", "wordIndex": 0}""")
                    for (frame in incoming) Unit
                }
                post("/phone/join") {
                    hellos += call.receiveText()
                    val (status, body) = answers[minOf(hellos.size, answers.size) - 1]
                    call.respondText(body, status = HttpStatusCode.fromValue(status))
                }
            }
        }.start()
        val address = "127.0.0.1:${runBlocking { server.engine.resolvedConnectors().first().port }}"

        override fun close() = server.stop(0, 0)
    }

    private fun follow(gate: Gate, keys: List<String>, until: (PromptState) -> Boolean): Pair<List<PromptState>, List<String>> = runBlocking {
        val prompter = Prompter("cam1", "Pixel 9", askEveryMs = 20)
        val worked = CopyOnWriteArrayList<String>()
        val seen = ArrayList<PromptState>()
        val work = launch(Dispatchers.Default) { prompter.follow(gate.address, keys) { worked += it } }
        withTimeout(15_000) { prompter.state.onEach { seen += it }.first(until) }
        work.cancelAndJoin()
        seen to worked.distinct()
    }

    @Test
    fun `asks to be let in, and keeps the key`() = Gate(listOf(202 to """{"code": "47", "reading": true}""", 202 to """{"code": "47", "reading": false}""",
        200 to """{"key": "k2"}""")).use { gate ->
        val (seen, worked) = follow(gate, emptyList()) { it.connected }
        assertTrue(seen.any { it.asking?.code == "47" })
        assertNull(seen.last().asking)
        assertEquals(listOf("k2"), worked)
        assertEquals("""{"camera_id":"cam1","name":"Pixel 9"}""", gate.hellos.first())
        assertEquals(listOf(null, "Bearer k2"), gate.handshakes)
    }

    @Test
    fun `goes straight in with any of its keys, or where none is wanted`() = Gate(emptyList()).use { gate ->
        assertEquals(listOf("k2"), follow(gate, listOf("other", "k2")) { it.connected }.second)
        gate.key = null
        follow(gate, emptyList()) { it.connected }
        assertEquals(0, gate.hellos.size)
    }

    @Test
    fun `asks again when it was removed, and stops when turned down`() {
        for (status in listOf(403, 410, 429)) Gate(listOf(202 to """{"code": "47"}""", status to "{}")).use { gate ->
            val (seen, worked) = follow(gate, listOf("old")) { it.refused != null }
            assertEquals(emptyList(), worked)
            assertTrue(!seen.last().connected)
            assertEquals(2, gate.hellos.size)
        }
    }
}
