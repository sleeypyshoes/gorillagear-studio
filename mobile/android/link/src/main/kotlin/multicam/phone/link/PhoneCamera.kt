package multicam.phone.link

import kotlinx.coroutines.flow.StateFlow

/** What multicam is told about the phone. A change to any of it is sent on at once. */
data class PhoneState(
    val name: String = "Phone",
    val model: String = "Android phone",
    /** The camera is open and pictures are coming. When false, [note] says why. */
    val ready: Boolean = false,
    val note: String? = null,
    val recording: Boolean = false,
    val battery: Int? = null,
    val charging: Boolean? = null,
    val freeBytes: Long? = null,
    val totalBytes: Long? = null,
    /** Megabits a second the phone records at, for the recording time left. */
    val bitrateMbps: Double? = null,
    val width: Int? = null,
    val height: Int? = null,
    val lens: String? = null,
    val lenses: List<String> = emptyList(),
    /** The lenses of that side, if it has more than one. [zoomRests]: they can only be changed between recordings. */
    val zoom: String = USUAL_LENS,
    val zooms: List<String> = emptyList(),
    val zoomRests: Boolean = false,
    val resolution: String? = null,
    val resolutions: List<String> = emptyList(),
    val preview: PreviewPreset = PreviewPreset.Balanced,
)

/**
 * The live picture sent to multicam. It never changes what the phone records. The names are multicam's
 * own, so its "same quality for every camera" switch works on phones too.
 */
enum class PreviewPreset(val half: Boolean, val fps: Int, val jpegQuality: Int) {
    Full(false, 30, 85),
    Balanced(false, 20, 70),
    Light(true, 15, 80),
    Minimal(true, 10, 65);

    companion object {
        fun of(name: String): PreviewPreset =
            entries.firstOrNull { it.name == name } ?: throw PhoneError("$name isn't a preview quality")
    }
}

/** One live picture. [seq] goes up by one each time, so a viewer can tell a new picture from an old one. */
class Frame(val seq: Long, val jpeg: ByteArray)

/** Something went wrong that is worth showing to the person at multicam, in plain words. */
open class PhoneError(message: String) : Exception(message)

/** The phone as the link sees it: the Android app has the real one, the tests a pretend one. */
interface PhoneCamera {
    val state: StateFlow<PhoneState>

    /** The newest picture. A slow viewer misses pictures and never falls behind. */
    val frames: StateFlow<Frame?>

    /** Returns once the recording has really started, or once the file is finished and safe. */
    suspend fun setRecording(on: Boolean)

    /** [key] is one of the KEY_ constants in Messages.kt. May return a short note for the person. */
    suspend fun setSetting(key: String, value: String): String?
}
