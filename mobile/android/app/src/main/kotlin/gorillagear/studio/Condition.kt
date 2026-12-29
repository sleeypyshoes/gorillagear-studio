package gorillagear.studio

import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import android.os.PowerManager
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import org.json.JSONObject

/** This phone's battery, and whether it is too hot, for Studio: Home shows it, and warns before a take. The web pages can't ask a phone. */
object Condition {
    private fun read(context: Context) = JSONObject().apply {
        val battery = context.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val level = battery?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1
        val scale = battery?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1
        if (level >= 0 && scale > 0) {
            put("battery", level * 100 / scale)
            put("charging", battery!!.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0)
        }
        put("hot", context.getSystemService(PowerManager::class.java).currentThermalStatus >= PowerManager.THERMAL_STATUS_SEVERE)
    }

    /** For the Studio that runs here, which reads it from its own folder (internal/suite/condition.go). */
    fun keep(context: Context, folder: File) {
        val whole = File(folder, "condition.json.new")
        runCatching {
            whole.writeText(read(context).toString())
            whole.renameTo(File(folder, "condition.json"))
        }
    }

    /** For a Studio on another machine that this app has joined. It knows this phone by its cookie, or by [id] where there is no PIN. */
    suspend fun tell(context: Context, base: String, cookie: String?, id: String) = withContext(Dispatchers.IO) {
        runCatching {
            val link = URL("$base/api/condition").openConnection() as HttpURLConnection
            try {
                link.connectTimeout = 4000
                link.readTimeout = 4000
                link.instanceFollowRedirects = false
                link.requestMethod = "POST"
                link.doOutput = true
                link.setRequestProperty("Content-Type", "application/json")
                cookie?.let { link.setRequestProperty("Cookie", it) }
                link.outputStream.use { it.write(read(context).put("id", id).toString().toByteArray()) }
                link.responseCode
            } finally {
                link.disconnect()
            }
        }
    }
}
