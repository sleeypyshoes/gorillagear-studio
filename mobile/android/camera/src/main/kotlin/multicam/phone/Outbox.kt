package multicam.phone

import android.app.AlertDialog
import android.content.Context
import android.text.InputType
import android.widget.EditText
import android.widget.FrameLayout
import androidx.core.content.edit
import kotlinx.coroutines.flow.MutableStateFlow
import multicam.phone.link.Sending
import java.util.UUID

/** Not in the version people install until a PiPrompter that takes clips is out. */
val CAN_SEND = BuildConfig.DEBUG

/** Clips on their way to the PiPrompter. What is waiting, and what arrived, is kept when the app closes. */
object Outbox {
    /** The clip being sent and how it's getting on, or null when nothing is. */
    val now = MutableStateFlow<Pair<Long, Sending>?>(null)
    /** The code to accept on the PiPrompter, while it hasn't let this phone in yet. Empty until it gives one. */
    val code = MutableStateFlow<String?>(null)
    /** Why a clip couldn't be sent. */
    val failed = MutableStateFlow(emptyMap<Long, String>())
    /** The camera is recording, which comes first. */
    val recording = MutableStateFlow(false)
    /** Goes up whenever [waiting] or [arrived] changes. */
    val changes = MutableStateFlow(0)

    private fun Context.kept() = getSharedPreferences("outbox", Context.MODE_PRIVATE)!!

    /** Oldest first, in the order they were asked for. */
    fun waiting(c: Context): List<Long> = c.kept().getString("waiting", "").orEmpty().split(' ').mapNotNull { it.toLongOrNull() }

    fun arrived(c: Context, clip: Long) = c.kept().getBoolean("arrived $clip", false)

    fun add(c: Context, clips: List<Long>) {
        failed.value -= clips.toSet()
        keep(c, (waiting(c) + clips).distinct())
        SendService.start(c)
    }

    /** Also for a clip that was deleted. */
    fun remove(c: Context, clip: Long) = keep(c, waiting(c) - clip)

    fun arrive(c: Context, clip: Long) {
        c.kept().edit { putBoolean("arrived $clip", true) }
        remove(c, clip)
    }

    private fun keep(c: Context, waiting: List<Long>) {
        c.kept().edit { putString("waiting", waiting.joinToString(" ")) }
        changes.value++
    }

    /** To the millisecond: the file only knows the second. */
    fun started(c: Context, clip: Long): Long? = c.kept().getLong("started $clip", 0).takeIf { it > 0 }
    fun started(c: Context, clip: Long, at: Long) = c.kept().edit { putLong("started $clip", at) }

    /** Tells this phone from others, for good. */
    fun cameraId(c: Context): String = c.kept().getString("camera_id", null)
        ?: UUID.randomUUID().toString().also { c.kept().edit { putString("camera_id", it) } }

    /** The keys PiPrompters gave this phone, the last used first. One that was removed only costs a try. */
    fun keys(c: Context): List<String> = c.kept().getString("keys", "").orEmpty().split(' ').filter { it.isNotEmpty() }

    /** This one was just given, or let the phone in. */
    fun key(c: Context, key: String) = c.kept().edit { putString("keys", (listOf(key) + (keys(c) - key)).take(5).joinToString(" ")) }
}

/** Asks for the PiPrompter's address and keeps it. [then] is given it, or "" if it was cleared. */
fun askPrompter(c: Context, then: (String) -> Unit) {
    val box = EditText(c).apply {
        setText(c.settings().getString("prompter", ""))
        setHint(R.string.cam_prompter_hint)
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI
        setSingleLine()
    }
    AlertDialog.Builder(c)
        .setTitle(R.string.cam_prompter_address)
        .setMessage(R.string.cam_prompter_help)
        .setView(FrameLayout(c).apply {   // in line with the words above it
            val side = (20 * resources.displayMetrics.density).toInt()
            setPadding(side, 0, side, 0)
            addView(box)
        })
        .setPositiveButton(R.string.cam_use) { _, _ ->
            val address = box.text.toString().trim()
            c.settings().edit { putString("prompter", address) }
            then(address)
        }
        .setNegativeButton(android.R.string.cancel, null)
        .show()
}
