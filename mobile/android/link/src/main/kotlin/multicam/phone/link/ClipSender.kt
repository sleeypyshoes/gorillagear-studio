package multicam.phone.link

import io.ktor.client.HttpClient
import io.ktor.client.engine.cio.CIO
import io.ktor.client.plugins.HttpTimeout
import io.ktor.client.request.HttpRequestBuilder
import io.ktor.client.request.header
import io.ktor.client.request.request
import io.ktor.client.request.setBody
import io.ktor.client.request.url
import io.ktor.client.statement.HttpResponse
import io.ktor.http.ContentType
import io.ktor.http.HttpMethod
import io.ktor.http.contentType
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.withContext
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import java.io.InputStream
import java.security.MessageDigest
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds

private const val PIECE_MAX = 8L * 1024 * 1024

/** A recording to send. The times are the phone's own clock, in ms since 1970. [open] starts reading at a byte. */
class ClipToSend(val file: String, val size: Long, val startedTs: Long, val endedTs: Long, val open: (at: Long) -> InputStream)

sealed interface Sending {
    /** Reading the clip through first, for its SHA-256. */
    data object Preparing : Sending
    data class Sent(val bytes: Long, val of: Long) : Sending
    /** All sent. The PiPrompter is reading its copy back from the drive. */
    data object Checking : Sending
    /** The PiPrompter is reading or recording. */
    data object NotNow : Sending
    data object NoLink : Sending
}

/**
 * Sends clips to a PiPrompter, as agreed in docs/link.md. A clip carries on from where it stopped, however long ago
 * that was. [hold] is called before each piece, and waits for as long as the phone has something better to do.
 */
class ClipSender(address: String, private val cameraId: String, private val cameraName: String,
    private val pollMs: Long = 5000, private val hold: suspend () -> Unit = {}) : AutoCloseable {
    private val at = prompterAt(address)
    private val client = HttpClient(CIO) {
        install(HttpTimeout) {
            connectTimeoutMillis = 4000
            requestTimeoutMillis = 60_000    // for a whole piece, over slow Wi-Fi
            socketTimeoutMillis = 30_000
        }
    }

    override fun close() = client.close()

    /** Asks to be let in, and waits until someone presses Allow on the PiPrompter. Returns the key to keep. */
    suspend fun join(say: (Asking) -> Unit): String = client.askToJoin(at, cameraId, cameraName, minOf(pollMs, 2000), say)

    /** Returns once the PiPrompter has a whole copy that it has checked. */
    suspend fun send(clip: ClipToSend, key: String, say: (Sending) -> Unit) {
        say(Sending.Preparing)
        val sha256 = sha256(clip)
        val offset = again(say) { clockOffset(key) }
        val about = buildJsonObject {
            put("camera_id", cameraId)
            put("camera_name", cameraName)
            put("file", clip.file)
            put("size", clip.size)
            put("sha256", sha256)
            put("take_id", JsonNull)    // multicam doesn't tell the phone
            put("started_ts", clip.startedTs)
            put("ended_ts", clip.endedTs)
            put("clock_offset_ms", offset)
        }
        var known = again(say) { ok(ask(HttpMethod.Post, "/phone/clips", key) { json(about) }) }
        val id = known.text("id") ?: throw PhoneError("The PiPrompter's answer made no sense")
        val piece = (known.number("piece_max") ?: PIECE_MAX).coerceIn(1, PIECE_MAX).toInt()
        while (true) {
            when (known.text("state")) {
                "complete" -> return
                "failed" -> throw PhoneError(known.text("reason") ?: "The PiPrompter couldn't keep the clip")
                "checking" -> {
                    say(Sending.Checking)
                    delay(pollMs.milliseconds)
                    known = again(say) { ok(ask(HttpMethod.Get, "/phone/clips/$id", key)) }
                    continue
                }
            }
            val have = known.number("have") ?: throw PhoneError("The PiPrompter's answer made no sense")
            if (have >= clip.size) {    // all there, but the state in this answer is from before
                known = again(say) { ok(ask(HttpMethod.Get, "/phone/clips/$id", key)) }
                if (known.text("state") == "partial") delay(pollMs.milliseconds)
                continue
            }
            say(Sending.Sent(have, clip.size))
            hold()
            val bytes = withContext(Dispatchers.IO) { clip.open(have).use { it.upTo(minOf(piece.toLong(), clip.size - have).toInt()) } }
            if (bytes.isEmpty()) throw PhoneError("The clip on the phone has changed")
            known = again(say) {
                val answer = ask(HttpMethod.Put, "/phone/clips/$id?at=$have", key) {
                    contentType(ContentType.Application.OctetStream)
                    setBody(bytes)
                }
                // Some of it is there already, from a try whose answer got lost: carry on from what it has
                if (answer.first == 409 && answer.second.number("have") != null) answer.second else ok(answer)
            }
        }
    }

    /** What to add to the phone's clock for the PiPrompter's, from the quickest of a few tries. */
    private suspend fun clockOffset(key: String): Long = List(5) {
        val before = System.currentTimeMillis()
        val started = System.nanoTime()
        val now = ok(ask(HttpMethod.Get, "/phone/time", key)).number("now") ?: throw PhoneError("The PiPrompter's answer made no sense")
        val took = (System.nanoTime() - started) / 1_000_000
        took to now - (before + took / 2)
    }.minBy { it.first }.second

    private suspend fun sha256(clip: ClipToSend): String = withContext(Dispatchers.IO) {
        val sum = MessageDigest.getInstance("SHA-256")
        clip.open(0).use { from ->
            val part = ByteArray(1 shl 20)
            while (true) {
                hold()
                val n = from.read(part)
                if (n < 0) break
                sum.update(part, 0, n)
            }
        }
        sum.digest().joinToString("") { "%02x".format(it) }
    }

    /** Tries until it gets through: the Wi-Fi may be gone, or the PiPrompter busy, for hours. */
    private suspend fun <T> again(say: (Sending) -> Unit, run: suspend () -> T): T {
        var wait = 1L
        while (true) {
            try {
                return run()
            } catch (e: Busy) {
                say(Sending.NotNow)
                delay(e.seconds.seconds)
            } catch (e: PhoneError) {
                throw e
            } catch (e: NotJoined) {
                throw e
            } catch (e: Exception) {
                if (e is CancellationException && !currentCoroutineContext().isActive) throw e
                say(Sending.NoLink)
                delay(wait.seconds)
                wait = minOf(wait * 2, 30)
            }
        }
    }

    private class Busy(val seconds: Long) : Exception()

    private fun ok(answer: Pair<Int, JsonObject>): JsonObject =
        if (answer.first in 200..299) answer.second else throw refusal(answer.first, answer.second)

    private fun refusal(status: Int, body: JsonObject): Exception = when (status) {
        401 -> NotJoined()
        404, 405 -> PhoneError("This PiPrompter can't take clips from phones yet. Update it first")
        503 -> Busy(body.number("retry_after") ?: 15)
        507 -> PhoneError("The PiPrompter's drive is full")
        else -> PhoneError(body.text("error") ?: "The PiPrompter refused the clip ($status)")
    }

    private fun HttpRequestBuilder.json(body: JsonObject) {
        contentType(ContentType.Application.Json)
        setBody(body.toString())
    }

    private suspend fun ask(how: HttpMethod, path: String, key: String? = null, more: HttpRequestBuilder.() -> Unit = {}): Pair<Int, JsonObject> {
        val answer: HttpResponse = client.request {
            method = how
            url("http://$at$path")
            if (key != null) header("Authorization", "Bearer $key")
            more()
        }
        val body = answer.json()
        val after = answer.headers["Retry-After"]?.toLongOrNull()?.coerceIn(1, 300) ?: return answer.status.value to body
        return answer.status.value to JsonObject(body + buildJsonObject { put("retry_after", after) })
    }
}

/** The next [count] bytes, or fewer at the end. InputStream has its own for this only from Android 13. */
private fun InputStream.upTo(count: Int): ByteArray {
    val all = ByteArray(count)
    var n = 0
    while (n < count) {
        val more = read(all, n, count - n)
        if (more < 0) return all.copyOf(n)
        n += more
    }
    return all
}
