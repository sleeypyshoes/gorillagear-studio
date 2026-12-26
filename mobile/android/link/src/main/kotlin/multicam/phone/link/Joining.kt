package multicam.phone.link

import io.ktor.client.HttpClient
import io.ktor.client.request.post
import io.ktor.client.request.setBody
import io.ktor.client.statement.HttpResponse
import io.ktor.client.statement.bodyAsText
import io.ktor.http.ContentType
import io.ktor.http.contentType
import kotlinx.coroutines.delay
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.contentOrNull
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull
import kotlinx.serialization.json.put
import kotlin.time.Duration.Companion.milliseconds

/** Waiting for someone to press Allow on the PiPrompter, which shows the same [code]. */
data class Asking(val code: String, /** It only asks once the read that is going on is over. */ val reading: Boolean)

/** The PiPrompter doesn't know this phone, or not any more: it has to ask again. */
class NotJoined : Exception("The PiPrompter doesn't know this phone")

/** Nobody let this phone in. Ask again only when the person wants to. */
class TurnedDown(message: String) : PhoneError(message)

/** Asks the PiPrompter to let this phone in, and waits for the answer. Returns the key to keep. See docs/link.md. */
internal suspend fun HttpClient.askToJoin(at: String, cameraId: String, name: String, everyMs: Long, say: (Asking) -> Unit): String {
    val hello = buildJsonObject {
        put("camera_id", cameraId)
        put("name", name)
    }.toString()
    while (true) {
        val answer = post("http://$at/phone/join") {
            contentType(ContentType.Application.Json)
            setBody(hello)
        }
        val body = answer.json()
        when (answer.status.value) {
            200 -> return body.text("key") ?: throw PhoneError("The PiPrompter gave no key")
            202 -> say(Asking(body.text("code").orEmpty(), body.text("reading") == "true"))
            403 -> throw TurnedDown("The PiPrompter said no to this phone")
            410 -> throw TurnedDown("Nobody pressed Allow on the PiPrompter")
            429 -> throw TurnedDown("Too many devices are asking the PiPrompter")
            404, 405 -> throw PhoneError("This PiPrompter can't take clips from phones yet. Update it first")
            else -> throw PhoneError("The PiPrompter didn't let this phone in (${answer.status.value})")
        }
        delay(everyMs.milliseconds)
    }
}

/** "192.168.1.20", as typed, with the port put in if there was none. */
internal fun prompterAt(address: String): String {
    val host = address.trim().removePrefix("http://").substringBefore('/')
    return if (':' in host) host else "$host:$PROMPTER_PORT"
}

/** Empty if it isn't JSON: an error page, say. */
internal suspend fun HttpResponse.json(): JsonObject = try {
    Json.parseToJsonElement(bodyAsText()) as? JsonObject
} catch (_: SerializationException) {
    null
} ?: JsonObject(emptyMap())

internal fun JsonObject.text(key: String): String? = this[key]?.jsonPrimitive?.contentOrNull
internal fun JsonObject.number(key: String): Long? = this[key]?.jsonPrimitive?.longOrNull
