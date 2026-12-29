package gorillagear.studio

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.net.wifi.WifiManager
import android.os.IBinder
import android.os.PowerManager
import android.util.Log
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.runInterruptible

/**
 * Runs Studio and its apps for as long as its notification is there: with the screen off too, and while another app is open.
 */
class StudioService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val state get() = (application as App).state
    private lateinit var runtime: Runtime
    private var sound: SoundDoor? = null
    private var awake: PowerManager.WakeLock? = null
    private var wifi: WifiManager.WifiLock? = null
    private val running = mutableListOf<Process>()
    private var begun = false

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == STOP) {
            stopSelf()
            return START_NOT_STICKY
        }
        show()      // again once the microphone is allowed: Android wants to be told what it is for
        if (!begun) {
            begun = true
            scope.launch { run() }
        }
        return START_NOT_STICKY
    }

    private fun show() {
        val notes = getSystemService(NotificationManager::class.java)
        notes.createNotificationChannel(NotificationChannel(CHANNEL, getString(R.string.channel), NotificationManager.IMPORTANCE_LOW))
        val open = PendingIntent.getActivity(this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        val stop = PendingIntent.getService(this, 1, Intent(this, StudioService::class.java).setAction(STOP), PendingIntent.FLAG_IMMUTABLE)
        val note = Notification.Builder(this, CHANNEL)
            .setSmallIcon(R.drawable.icon_note)
            .setContentTitle(getString(R.string.running))
            .setContentText(getString(R.string.running_more))
            .setContentIntent(open)
            .setOngoing(true)
            .addAction(Notification.Action.Builder(null, getString(R.string.stop), stop).build())
            .build()
        val hears = checkSelfPermission(Manifest.permission.RECORD_AUDIO) == PackageManager.PERMISSION_GRANTED
        startForeground(NOTE, note, ServiceInfo.FOREGROUND_SERVICE_TYPE_CONNECTED_DEVICE or
            if (hears) ServiceInfo.FOREGROUND_SERVICE_TYPE_MICROPHONE else 0)
    }

    private suspend fun run() {
        try {
            runtime = Runtime(this, (application as App).key)
            if (!runtime.ready) state.value = State.Unpacking(0)
            runtime.prepare { state.value = State.Unpacking(it) }
            state.value = State.Starting
            runInterruptible { runtime.clearTheWay() }
            sound = SoundDoor(this, runtime.soundDoor).also { it.open() }
            stayAwake()
            for (program in runtime.apps) scope.launch { keep(program) }
            scope.launch {
                while (isActive) {
                    Condition.keep(this@StudioService, runtime.studio)
                    delay(30_000)
                }
            }
            while (scope.isActive && !answers()) delay(300)
            state.value = State.On
        } catch (e: Exception) {
            Log.e(TAG, "didn't start", e)
            state.value = State.Failed(e.message ?: e.javaClass.simpleName)
        }
    }

    /** Runs a program, and starts it again if it stops by itself: at once the first time, then after longer and longer. */
    private suspend fun keep(program: Program) {
        var wait = 1_000L
        while (scope.isActive) {
            val began = System.nanoTime()
            val process = synchronized(running) {
                if (!scope.isActive) return
                runtime.start(program).also { running += it }
            }
            val code = runInterruptible { process.waitFor() }
            synchronized(running) { running -= process }
            Log.w(TAG, "${program.name} stopped ($code): ${runtime.lastWords(program)}")
            if (TimeUnit.NANOSECONDS.toSeconds(System.nanoTime() - began) > 60) wait = 1_000L
            if (program.name == "studio" && state.value !is State.On && wait > 8_000L) {
                state.value = State.Failed(runtime.lastWords(program))
            }
            delay(wait)
            wait = (wait * 2).coerceAtMost(60_000L)
        }
    }

    private fun answers() = try {
        (URL("$ADDRESS/api/ping").openConnection() as HttpURLConnection).run {
            connectTimeout = 1000
            readTimeout = 2000
            responseCode == 200
        }
    } catch (_: java.io.IOException) {
        false
    }

    /** With the screen off, Android slows the processor and the Wi-Fi down. Someone may be prompting from this phone. */
    @Suppress("DEPRECATION", "WakelockTimeout")
    private fun stayAwake() {
        awake = (getSystemService(Context.POWER_SERVICE) as PowerManager).newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "studio:running").apply { acquire() }
        wifi = (applicationContext.getSystemService(Context.WIFI_SERVICE) as WifiManager)
            .createWifiLock(WifiManager.WIFI_MODE_FULL_HIGH_PERF, "studio:running").apply { acquire() }
    }

    override fun onDestroy() {
        scope.cancel()
        sound?.close()
        val left = synchronized(running) { running.toList() }
        left.forEach { it.destroy() }           // asks: a recording is finished properly
        Thread {
            left.forEach { if (!it.waitFor(10, TimeUnit.SECONDS)) it.destroyForcibly() }
            awake?.release()
            wifi?.release()
        }.start()
        state.value = State.Off
        super.onDestroy()
    }

    companion object {
        const val ADDRESS = "http://127.0.0.1:8070"
        private const val TAG = "Studio"
        private const val STOP = "stop"
        private const val CHANNEL = "running"
        private const val NOTE = 1
    }
}
