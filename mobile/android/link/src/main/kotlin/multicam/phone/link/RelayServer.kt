package multicam.phone.link

import io.ktor.http.ContentType
import io.ktor.http.HttpHeaders
import io.ktor.http.HttpStatusCode
import io.ktor.server.application.ApplicationCall
import io.ktor.server.application.ApplicationCallPipeline
import io.ktor.server.application.call
import io.ktor.server.application.install
import io.ktor.server.cio.CIO
import io.ktor.server.engine.EmbeddedServer
import io.ktor.server.engine.embeddedServer
import io.ktor.server.plugins.origin
import io.ktor.server.request.header
import io.ktor.server.request.receiveText
import io.ktor.server.response.cacheControl
import io.ktor.server.response.respondBytes
import io.ktor.server.response.respondBytesWriter
import io.ktor.server.response.respondText
import io.ktor.server.routing.get
import io.ktor.server.routing.post
import io.ktor.server.routing.routing
import io.ktor.server.websocket.WebSockets
import io.ktor.server.websocket.webSocket
import io.ktor.utils.io.writeFully
import io.ktor.utils.io.writeStringUtf8
import io.ktor.websocket.Frame.Text
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.channels.consumeEach
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.booleanOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.put
import java.net.InetAddress
import java.security.MessageDigest

const val DEFAULT_PORT = 8080
private const val DOOR = "X-Gorillagear-Door"        // as in door.py
private const val BOUNDARY = "multicamframe"

/**
 * Serves the phone the way a multicam relay box serves its camera, so multicam 0.13 can use a phone
 * with no change of its own: Cameras > Add > Relay box, and the phone's address.
 *
 * Like a relay box it has no PIN: anyone on the same Wi-Fi can see the picture and press record. Requests
 * from outside the local network, and from web pages, are refused.
 *
 * With a [door] key it is for this phone's own Multicam and nobody else: it answers on the phone's own address only, and there
 * only those who show the key, as every app on the phone can reach it.
 */
class RelayServer(private val phone: PhoneCamera, private val version: String, private val port: Int = DEFAULT_PORT, private val door: String? = null) {
    private val _viewers = MutableStateFlow(0)

    /** How many multicams (or browsers) are connected now. */
    val viewers: StateFlow<Int> = _viewers.asStateFlow()

    private var server: EmbeddedServer<*, *>? = null

    /** Throws if the port is taken. */
    suspend fun start() {
        check(server == null) { "already started" }
        val made = embeddedServer(CIO, port = port, host = if (door == null) "0.0.0.0" else "127.0.0.1") { routes() }
        made.startSuspend(wait = false)
        server = made
    }

    suspend fun stop() {
        server?.stopSuspend(gracePeriodMillis = 100, timeoutMillis = 500)
        server = null
    }

    private fun io.ktor.server.application.Application.routes() {
        install(WebSockets)
        intercept(ApplicationCallPipeline.Plugins) {
            if (!isLocal(call.request.origin.remoteAddress) || call.request.header(HttpHeaders.Origin) != null ||
                door != null && !MessageDigest.isEqual(call.request.header(DOOR).orEmpty().encodeToByteArray(), door.encodeToByteArray())) {
                call.fail("Only multicam on the same network can use this phone", HttpStatusCode.Forbidden)
                finish()
            }
        }
        routing {
            get("/") {
                call.respondText("This is ${phone.state.value.name}, a multicam phone camera. " +
                    "In multicam: Cameras, Add, Relay box, then this address.")
            }
            get("/api/ping") {
                call.json(buildJsonObject {
                    put("app", "multicam-phone")
                    put("version", version)
                })
            }
            get("/api/state") { call.json(snapshotJson(phone.state.value, version)) }
            webSocket("/ws") {
                _viewers.update { it + 1 }
                try {
                    send(Text(snapshotJson(phone.state.value, version).toString()))
                    val changes = launch {
                        phone.state.collect { send(Text(changeJson(it).toString())) }
                    }
                    incoming.consumeEach { }   // multicam sends nothing here; this ends when it leaves
                    changes.cancel()
                } finally {
                    _viewers.update { it - 1 }
                }
            }
            get("/stream/$CAMERA_ID") {
                call.response.cacheControl(io.ktor.http.CacheControl.NoStore(null))
                call.respondBytesWriter(ContentType.parse("multipart/x-mixed-replace; boundary=$BOUNDARY")) {
                    phone.frames.filterNotNull().collect { frame ->
                        writeStringUtf8("--$BOUNDARY\r\nContent-Type: image/jpeg\r\n" +
                            "Content-Length: ${frame.jpeg.size}\r\n\r\n")
                        writeFully(frame.jpeg)
                        writeStringUtf8("\r\n")
                        flush()
                    }
                }
            }
            get("/snapshot/$CAMERA_ID.jpg") {
                val frame = phone.frames.value
                if (frame == null) call.fail("No picture yet", HttpStatusCode.NotFound)
                else call.respondBytes(frame.jpeg, ContentType.Image.JPEG)
            }
            post("/api/cameras/$CAMERA_ID/record") {
                call.answer {
                    val on = (it["on"] as? JsonPrimitive)?.booleanOrNull
                    phone.setRecording(on ?: !phone.state.value.recording)
                    null
                }
            }
            post("/api/cameras/$CAMERA_ID/setting") {
                call.answer {
                    val key = (it["key"] as? JsonPrimitive)?.contentOrNull ?: throw PhoneError("Which setting?")
                    val value = (it["value"] as? JsonPrimitive)?.contentOrNull ?: throw PhoneError("Set $key to what?")
                    phone.setSetting(key, value)
                }
            }
            post("/api/box/update") {
                call.fail("This is a phone, not a relay box. Update the app on the phone itself.")
            }
        }
    }

    /** Runs a command and answers as multicam does: {"ok", "camera", "note"?} or {"ok": false, "error"}. */
    private suspend fun ApplicationCall.answer(run: suspend (JsonObject) -> String?) {
        val body = try {
            Json.parseToJsonElement(receiveText()) as? JsonObject
        } catch (_: kotlinx.serialization.SerializationException) {
            null
        }
        try {
            val note = run(body ?: throw PhoneError("That wasn't a command"))
            json(buildJsonObject {
                put("ok", true)
                put("camera", cameraJson(phone.state.value))
                if (note != null) put("note", note)
            })
        } catch (e: CancellationException) {
            throw e
        } catch (e: PhoneError) {
            fail(e.message ?: "The phone couldn't do that")
        }
    }

    private suspend fun ApplicationCall.json(body: JsonObject, status: HttpStatusCode = HttpStatusCode.OK) =
        respondText(body.toString(), ContentType.Application.Json, status)

    private suspend fun ApplicationCall.fail(why: String, status: HttpStatusCode = HttpStatusCode.BadRequest) =
        json(buildJsonObject {
            put("ok", false)
            put("error", why)
        }, status)
}

/** True for this device and private (home, office, hotspot) addresses. */
internal fun isLocal(address: String): Boolean {
    val bare = address.substringBefore('%').removePrefix("/")
    if (bare == "localhost") return true
    if (!bare.matches(Regex("[0-9a-fA-F:.]+"))) return false   // never look a name up
    val ip = InetAddress.getByName(bare)
    val uniqueLocal = ip.address.size == 16 && (ip.address[0].toInt() and 0xfe) == 0xfc
    return ip.isLoopbackAddress || ip.isSiteLocalAddress || ip.isLinkLocalAddress || uniqueLocal
}
