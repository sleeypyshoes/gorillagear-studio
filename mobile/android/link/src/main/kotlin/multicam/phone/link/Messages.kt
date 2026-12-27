package multicam.phone.link

import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.add
import kotlinx.serialization.json.addJsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray
import kotlinx.serialization.json.putJsonObject
import kotlin.math.round

/** The phone is always the one camera behind its own address. */
const val CAMERA_ID = "phone"

const val KEY_RESOLUTION = "resolution"
const val KEY_LENS = "lens"
const val KEY_ZOOM = "lens_zoom"
const val KEY_PREVIEW = "preview_quality"

private fun oneDecimal(v: Double) = round(v * 10) / 10

/** The state in the shape multicam uses for every camera (multicam/cameras/base.py, CameraState). */
fun cameraJson(s: PhoneState): JsonObject = buildJsonObject {
    put("id", CAMERA_ID)
    put("name", s.name)
    put("driver", "phone")
    put("driver_label", "Android phone")
    putJsonObject("state") {
        put("connected", s.ready)
        put("connecting", !s.ready)
        put("error", JsonNull)
        put("note", s.note)
        put("model", s.model)
        put("recording", s.recording)
        put("battery", s.battery)
        put("charging", s.charging)
        put("storage", storageJson(s) ?: JsonNull)
        put("width", s.width)
        put("height", s.height)
        putJsonObject("settings") { s.resolution?.let { put(KEY_RESOLUTION, it) } }
        putJsonObject("options") {
            putJsonArray(KEY_RESOLUTION) { s.resolutions.forEach { add(it) } }
        }
        putJsonArray("extra") {
            if (s.lens != null) addJsonObject {
                choice(KEY_LENS, "Camera", "Image", s.lens, s.lenses,
                    readonly = s.recording, hint = if (s.recording) "Stop recording to change camera" else null)
            }
            if (s.zooms.size > 1) addJsonObject {
                val rests = s.recording && s.zoomRests
                choice(KEY_ZOOM, "Lens", "Image", s.zoom, s.zooms, readonly = rests, hint = if (rests) "Stop recording to change lens" else null)
            }
            addJsonObject {
                choice(KEY_PREVIEW, "Preview quality", "Preview", s.preview.name, PreviewPreset.entries.map { it.name },
                    hint = "Only the live picture. The phone always records at full quality.")
            }
        }
    }
}

private fun kotlinx.serialization.json.JsonObjectBuilder.choice(
    key: String, label: String, group: String, value: String, options: List<String>,
    readonly: Boolean = false, hint: String? = null,
) {
    put("key", key)
    put("label", label)
    put("group", group)
    put("type", "choice")
    put("value", value)
    putJsonArray("options") { options.forEach { add(it) } }
    put("min", JsonNull)
    put("max", JsonNull)
    put("step", JsonNull)
    put("readonly", readonly)
    put("hint", hint)
}

/** As multicam's runtime.storage_info: recording time left, from the free space and the bit rate. */
private fun storageJson(s: PhoneState): JsonObject? {
    val free = s.freeBytes ?: return null
    val rate = s.bitrateMbps?.takeIf { it > 0 }
    val minutes = rate?.let { free * 8 / (it * 1e6) / 60 }
    return buildJsonObject {
        put("minutes", minutes?.let(::oneDecimal))
        put("free_gb", oneDecimal(free / 1e9))
        put("total_gb", s.totalBytes?.let { oneDecimal(it / 1e9) })
        put("approx", true)
        put("bitrate_mbps", rate)
        put("shots", JsonNull)
        put("status", JsonNull)
        put("slot", JsonNull)
        put("note", JsonNull)
        put("level", when {
            minutes == null -> JsonNull
            minutes < 3 -> JsonPrimitive("critical")
            minutes < 10 -> JsonPrimitive("low")
            else -> JsonPrimitive("ok")
        })
    }
}

fun snapshotJson(s: PhoneState, version: String): JsonObject = buildJsonObject {
    put("type", "snapshot")
    put("version", version)
    putJsonArray("cameras") { add(cameraJson(s)) }
}

fun changeJson(s: PhoneState): JsonObject = buildJsonObject {
    put("type", "camera")
    put("camera", cameraJson(s))
}
