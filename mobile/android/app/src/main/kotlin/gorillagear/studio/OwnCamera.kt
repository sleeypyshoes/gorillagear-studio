package gorillagear.studio

import android.Manifest
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.os.BatteryManager
import android.os.StatFs
import android.util.Log
import android.view.Surface
import androidx.activity.ComponentActivity
import androidx.core.content.edit
import androidx.lifecycle.lifecycleScope
import java.io.File
import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import multicam.phone.CameraXPhone
import multicam.phone.link.PhoneError
import multicam.phone.link.RelayServer

/**
 * This phone's own camera, for the Multicam that runs here too: it answers as a relay box does, to this app alone (Multicam's
 * docs/own-camera.md). The camera is open for as long as Multicam is joined to it, which is while it is turned on there, and
 * only while Studio is on the screen, as Android has it. What it records goes in [clips], for PiPrompter to put with its session.
 */
class OwnCamera(private val screen: ComponentActivity, key: String, private val ask: () -> Unit) {
    private val kept = screen.getSharedPreferences("camera", Context.MODE_PRIVATE)
    private val unfinished = File(screen.filesDir, "recording")
    private val phone: CameraXPhone = CameraXPhone(screen, screen, null, watched = { server.viewers.value > 0 },
        hasMicrophone = { may(Manifest.permission.RECORD_AUDIO) }, grab = { null },
        facing = { screen.display?.rotation ?: Surface.ROTATION_0 }, startWith = kept.getString("lens", null) ?: "Front",
        startAt = kept.getString("resolution", null), name = "This ${device(screen)}", keep = unfinished to ::finished)
    private val server: RelayServer = RelayServer(phone, BuildConfig.VERSION_NAME, PORT, key)
    private val job: Job
    private var asked = false

    private fun may(what: String) = screen.checkSelfPermission(what) == PackageManager.PERMISSION_GRANTED

    init {
        // Studio was ended in the middle of a recording. What there is of it is not ours to throw away
        unfinished.listFiles().orEmpty().forEach { if (it.length() > 100_000) finished(it) else it.delete() }
        job = screen.lifecycleScope.launch {
            for (left in 20 downTo 0) {
                try {
                    server.start()
                    break
                } catch (e: IOException) {      // the camera's own screen, or an earlier one of these, is still letting go of it
                    if (left > 0) delay(500) else Log.e(TAG, "no camera for Multicam", e)
                }
            }
            launch {
                phone.state.map { it.lens to it.resolution }.distinctUntilChanged().collect { (lens, resolution) ->
                    if (lens != null) kept.edit { putString("lens", lens).putString("resolution", resolution) }
                }
            }
            server.viewers.map { it > 0 }.distinctUntilChanged().collectLatest { on ->
                if (on) {
                    open()
                    while (isActive) {
                        readPhone()
                        delay(5000)
                    }
                } else {
                    delay(LINGER)
                    phone.state.first { !it.recording }
                    phone.letGo()
                }
            }
        }
    }

    private suspend fun open() {
        if (!may(Manifest.permission.CAMERA)) {
            phone.state.update { it.copy(ready = false, note = "Studio isn't allowed to use the camera. Allow it in the ${device(screen)}'s settings, under Apps") }
            if (!asked) ask().also { asked = true }
            return
        }
        try {
            phone.open()
        } catch (e: PhoneError) {
            phone.state.update { it.copy(ready = false, note = e.message) }
        }
    }

    /** The person has answered. */
    fun allowed() {
        if (server.viewers.value > 0 && may(Manifest.permission.CAMERA)) screen.lifecycleScope.launch { open() }
    }

    fun turned() = phone.turned()

    /** Whole, so it goes where PiPrompter looks: laid out as a camera's card is, and dated when it ended. */
    private fun finished(clip: File) {
        val to = File(clips(screen), "M4ROOT/CLIP").apply { mkdirs() }
        if (!clip.renameTo(File(to, clip.name))) Log.e(TAG, "${clip.name} stays in $unfinished")
    }

    private fun readPhone() {
        val battery = screen.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val level = battery?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1
        val scale = battery?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1
        val disk = StatFs(screen.filesDir.path)
        val step = 10_000_000L          // or a recording would send Multicam something new each time
        phone.state.update {
            it.copy(battery = if (level >= 0 && scale > 0) level * 100 / scale else null,
                charging = battery?.let { b -> b.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0 },
                freeBytes = disk.availableBytes / step * step, totalBytes = disk.totalBytes)
        }
    }

    fun close() {
        job.cancel()
        phone.close()
        CoroutineScope(Dispatchers.IO).launch { server.stop() }
    }

    companion object {
        const val PORT = 8090
        private const val TAG = "OwnCamera"
        private const val LINGER = 1500L        // Multicam lets go and joins again when something about the camera is changed

        fun clips(context: Context) = File(context.filesDir, "home/Videos/Camera")
    }
}
