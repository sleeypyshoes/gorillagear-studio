package multicam.phone

import android.content.Context
import android.hardware.camera2.CameraCharacteristics as Has
import android.hardware.camera2.CameraManager
import android.os.Build
import android.util.Log
import androidx.annotation.OptIn
import androidx.camera.camera2.interop.Camera2CameraInfo
import androidx.camera.camera2.interop.ExperimentalCamera2Interop
import androidx.camera.core.CameraSelector
import kotlin.math.hypot
import multicam.phone.link.Glass
import multicam.phone.link.Lens
import multicam.phone.link.lensesOf

/** This phone's lenses, by side, as Android lists its cameras. Needs no permission. */
fun lensesHere(context: Context): Map<String, List<Lens>> {
    val manager = context.getSystemService(CameraManager::class.java)
    fun glass(id: String, whole: Boolean): Glass? {
        val it = manager.getCameraCharacteristics(id)
        val size = it.get(Has.SENSOR_INFO_PHYSICAL_SIZE) ?: return null
        val focal = it.get(Has.LENS_INFO_AVAILABLE_FOCAL_LENGTHS)?.firstOrNull() ?: return null
        val zooms = if (Build.VERSION.SDK_INT >= 30) it.get(Has.CONTROL_ZOOM_RATIO_RANGE) else null
        val parts = if (whole && Build.VERSION.SDK_INT >= 28) it.physicalCameraIds.mapNotNull { part -> runCatching { glass(part, false) }.getOrNull() } else emptyList()
        return Glass(id, focal, hypot(size.width, size.height), zooms?.lower ?: 1f, zooms?.upper ?: 1f, parts)
    }
    /** Not the small extra ones, for depth and close-ups, that some phones list as well. */
    fun films(id: String): Boolean {
        val pixels = manager.getCameraCharacteristics(id).get(Has.SENSOR_INFO_PIXEL_ARRAY_SIZE)
        return pixels != null && pixels.width.toLong() * pixels.height >= 5_000_000
    }
    return try {
        mapOf("Back" to Has.LENS_FACING_BACK, "Front" to Has.LENS_FACING_FRONT).mapValues { (_, facing) ->
            val ids = manager.cameraIdList.filter { manager.getCameraCharacteristics(it).get(Has.LENS_FACING) == facing }
            lensesOf(ids.filterIndexed { i, id -> i == 0 || films(id) }.mapNotNull { glass(it, true) })
        }.filterValues { it.isNotEmpty() }
    } catch (e: Exception) {        // what a phone says of itself isn't always whole. Its usual cameras still work
        Log.w("Glasses", "This phone doesn't say what lenses it has", e)
        emptyMap()
    }
}

/** The camera with this id and no other. */
@OptIn(ExperimentalCamera2Interop::class)
internal fun only(id: String): CameraSelector =
    CameraSelector.Builder().addCameraFilter { all -> all.filter { Camera2CameraInfo.from(it).cameraId == id } }.build()
