package multicam.phone

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.ContentUris
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.Build
import android.os.IBinder
import android.os.PowerManager
import android.provider.MediaStore.Video
import android.util.Log
import androidx.core.content.ContextCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import multicam.phone.link.ClipSender
import multicam.phone.link.ClipToSend
import multicam.phone.link.NotJoined
import multicam.phone.link.PhoneError
import multicam.phone.link.Sending
import java.io.FileInputStream
import java.io.FileNotFoundException
import java.io.IOException

private const val TAG = "SendService"
private const val CHANNEL = "sending"

/** Sends the clips in the [Outbox] to the PiPrompter, one by one, also with the app closed or the screen off. */
class SendService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var work: Job? = null
    private val awake by lazy {
        getSystemService(PowerManager::class.java).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "multicam-phone:sending")
            .apply { setReferenceCounted(false) }
    }

    companion object {
        /** Only from the screen: Android doesn't let an app begin this while it's out of sight. */
        fun start(c: Context) {
            if (CAN_SEND && Outbox.waiting(c).isNotEmpty()) ContextCompat.startForegroundService(c, Intent(c, SendService::class.java))
        }
    }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        startForeground(1, notice(), ServiceInfo.FOREGROUND_SERVICE_TYPE_DATA_SYNC)
        if (work?.isActive != true) work = scope.launch {
            try {
                awake.acquire(6 * 3_600_000L)
                sendAll()
            } finally {
                Outbox.now.value = null
                Outbox.code.value = null
                awake.release()
                stopSelf()
            }
        }
        return START_NOT_STICKY    // the rest waits for the app to be opened
    }

    /** Android 15 gives this six hours a day. What is left carries on when the app is next opened. */
    override fun onTimeout(startId: Int, fgsType: Int) = stopSelf()

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    private suspend fun sendAll() {
        val address = settings().getString("prompter", "").orEmpty()
        if (address.isEmpty()) return
        ClipSender(address, Outbox.cameraId(this), Build.MODEL) { Outbox.recording.first { !it } }.use { sender ->
            var keys = Outbox.keys(this)
            while (true) {
                val id = Outbox.waiting(this).firstOrNull() ?: return
                try {
                    val clip = withContext(Dispatchers.IO) { clips(this@SendService) }.find { it.id == id }
                        ?: throw FileNotFoundException()
                    sender.send(toSend(clip), keys.firstOrNull() ?: throw NotJoined()) { Outbox.now.value = id to it }
                    Outbox.arrive(this, id)
                } catch (_: NotJoined) {
                    keys = keys.drop(1)
                    if (keys.isEmpty()) keys = listOf(join(sender, address, id) ?: return)
                } catch (e: PhoneError) {
                    giveUp(id, e.message.orEmpty())
                } catch (e: IOException) {
                    Log.w(TAG, "Can't read clip $id", e)
                    giveUp(id, getString(R.string.cam_clip_gone))
                }
            }
        }
    }

    /** Without this phone being let in none of the clips can go, so what is wrong is said on the first of them. */
    private suspend fun join(sender: ClipSender, address: String, first: Long): String? = try {
        sender.join { Outbox.code.value = it.code }.also { Outbox.key(this, it) }
    } catch (e: PhoneError) {
        for (id in Outbox.waiting(this)) giveUp(id, e.message.orEmpty())
        null
    } catch (e: IOException) {
        Log.w(TAG, "Can't reach $address", e)
        for (id in Outbox.waiting(this)) giveUp(id, getString(R.string.cam_send_no_prompter, address))
        null
    } finally {
        Outbox.code.value = null
        Outbox.now.value = first to Sending.Preparing
    }

    private fun giveUp(id: Long, why: String) {
        Outbox.failed.value += id to why
        Outbox.remove(this, id)
    }

    private fun toSend(clip: Clip): ClipToSend {
        val started = Outbox.started(this, clip.id) ?: clip.savedMs
        return ClipToSend(clip.name, clip.bytes, started, started + clip.lengthMs) { at ->
            val file = contentResolver.openFileDescriptor(clip.uri, "r") ?: throw FileNotFoundException(clip.name)
            object : FileInputStream(file.fileDescriptor) {
                override fun close() {
                    super.close()
                    file.close()
                }
            }.apply { channel.position(at) }
        }
    }

    private fun notice(): Notification {
        getSystemService(NotificationManager::class.java).createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.cam_sending_clips), NotificationManager.IMPORTANCE_LOW))
        return Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.cam_ic_send)
            .setContentTitle(getString(R.string.cam_sending_clips))
            .setContentIntent(PendingIntent.getActivity(this, 0, Intent(this, ClipsActivity::class.java), PendingIntent.FLAG_IMMUTABLE))
            .build()
    }
}
