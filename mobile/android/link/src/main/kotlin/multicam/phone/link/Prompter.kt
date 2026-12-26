package multicam.phone.link

import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO
import io.ktor.client.plugins.HttpResponseValidator
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.plugins.websocket.WebSockets
import io.ktor.client.plugins.websocket.webSocket
import io.ktor.client.request.header
import io.ktor.websocket.Frame
import io.ktor.websocket.readText
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.intOrNull
import kotlin.time.Duration.Companion.seconds

const val PROMPTER_PORT = 8000

/** What the PiPrompter's screens are showing now. */
data class PromptState(
    val connected: Boolean = false,
    val script: Script = Script.EMPTY,
    /** The word the reader is at. */
    val word: Int = 0,
    val prompting: Boolean = false,
    /** The prompter hears the reader: it takes a moment after Start. */
    val listening: Boolean = false,
    val paused: Boolean = false,
    /** The PiPrompter hasn't let this phone in yet. */
    val asking: Asking? = null,
    /** It won't, and why. Nothing more is tried until [Prompter.follow] is called again. */
    val refused: String? = null,
)

/** The state after one message from the prompter. Follows what its own page does (static/index.html). */
fun PromptState.after(message: JsonObject): PromptState {
    fun flag(key: String) = (message[key] as? JsonPrimitive)?.booleanOrNull
    val at = (message["wordIndex"] as? JsonPrimitive)?.intOrNull
    val html = message["scriptHtml"].text()
    return when (message["type"].text()) {
        "init" -> PromptState(true, parseScript(html.orEmpty()), at ?: 0, flag("prompting") == true,
            flag("listening") == true, flag("paused") == true)
        // Without a word it is another script, unless a read is going on
        "script_updated" -> copy(script = parseScript(html.orEmpty()), word = at ?: if (prompting) word else 0)
        "position" -> if (paused || at == null) this else copy(word = at)
        "jump_to" -> copy(word = at ?: word)
        "reset" -> copy(word = 0)
        "paused" -> copy(paused = flag("paused") == true)
        "listening" -> copy(listening = true)
        // A freestyle shoot has no script to read
        "prompting_state" -> if (message["freestyle"].isTrue()) this else copy(
            prompting = flag("prompting") == true, paused = flag("paused") == true, word = at ?: word,
            listening = listening && flag("prompting") == true)
        else -> this
    }
}

private fun JsonElement?.text() = (this as? JsonPrimitive)?.contentOrNull

/** As the page's own test: anything but false, null, 0 and "". */
private fun JsonElement?.isTrue() = when (this) {
    null -> false
    is JsonPrimitive -> booleanOrNull ?: contentOrNull.let { !it.isNullOrEmpty() && it != "0" }
    else -> true
}

/**
 * Follows a PiPrompter as one more of its screens. It only listens: nothing is ever sent, so the phone
 * can't start, stop or move the read. A PiPrompter that lets devices in one by one is asked first.
 */
class Prompter(private val cameraId: String, private val name: String, private val askEveryMs: Long = 2000) {
    private val _state = MutableStateFlow(PromptState())
    val state: StateFlow<PromptState> = _state.asStateFlow()

    /**
     * Stays connected to [address] ("192.168.1.20", with ":port" if it isn't 8000) until cancelled, or until the
     * PiPrompter refuses this phone. [keys] are those it has from PiPrompters, the likeliest first: one PiPrompter has
     * another address on each network, so all are tried before it asks to be let in. [works] is given the one that did.
     */
    suspend fun follow(address: String, keys: List<String>, works: (String) -> Unit) {
        val at = prompterAt(address)
        var left = keys.ifEmpty { listOf(null) }    // an older PiPrompter wants none
        val client = HttpClient(CIO) {
            install(WebSockets) { pingIntervalMillis = 5000 }    // notices when the Wi-Fi has gone
            install(HttpTimeout) { connectTimeoutMillis = 4000 }
            HttpResponseValidator { validateResponse { if (it.status.value == 401) throw NotJoined() } }
        }
        try {
            while (true) {
                try {
                    if (left.isEmpty()) {
                        left = listOf(client.askToJoin(at, cameraId, name, askEveryMs) { asking -> _state.update { it.copy(asking = asking) } }
                            .also(works))
                        _state.update { it.copy(asking = null) }
                    }
                    val key = left.first()
                    client.webSocket("ws://$at/ws", { if (key != null) header("Authorization", "Bearer $key") }) {
                        if (key != null) works(key)
                        for (frame in incoming) if (frame is Frame.Text) read(frame.readText())
                    }
                } catch (_: NotJoined) {
                    left = left.drop(1)
                    if (left.isNotEmpty()) continue
                } catch (e: PhoneError) {
                    _state.update { it.copy(connected = false, refused = e.message) }
                    return
                } catch (e: CancellationException) {
                    // The ping giving up ends the socket this way too; only our own cancelling ends the loop
                    if (!currentCoroutineContext().isActive) throw e
                } catch (_: Exception) {
                    // Not there, or gone: said by connected = false, and tried again
                }
                // The words stay up: a reader mid-sentence still has them
                _state.update { it.copy(connected = false, asking = null) }
                delay(1.seconds)
            }
        } finally {
            _state.update { it.copy(connected = false, asking = null) }
            client.close()
        }
    }

    private fun read(text: String) {
        val message = try {
            Json.parseToJsonElement(text) as? JsonObject
        } catch (_: SerializationException) {
            null
        } ?: return
        _state.update { it.after(message) }
    }
}
