package multicam.phone

import android.content.ContentUris
import android.content.Context
import android.net.Uri
import android.provider.MediaStore.MediaColumns
import android.provider.MediaStore.Video
import java.util.Locale

/** Where recordings are saved, on the phone's own storage. */
const val CLIPS_FOLDER = "Movies/Multicam"

class Clip(val id: Long, val uri: Uri, val name: String, val savedMs: Long, val lengthMs: Long, val bytes: Long, val lines: Int)

/**
 * The clips this app has recorded, newest first, without the one being recorded. Without permission to see all of the
 * phone's videos, Android leaves out those from before the app was last uninstalled.
 */
fun clips(context: Context): List<Clip> {
    val all = Video.Media.EXTERNAL_CONTENT_URI
    val columns = arrayOf(MediaColumns._ID, MediaColumns.DISPLAY_NAME, MediaColumns.DATE_ADDED, MediaColumns.DURATION,
        MediaColumns.SIZE, MediaColumns.WIDTH, MediaColumns.HEIGHT)
    return context.contentResolver.query(all, columns, "${MediaColumns.RELATIVE_PATH} = ?", arrayOf("$CLIPS_FOLDER/"),
        "${MediaColumns.DATE_ADDED} DESC, ${MediaColumns._ID} DESC")?.use { c ->
        List(c.count) {
            c.moveToPosition(it)
            Clip(c.getLong(0), ContentUris.withAppendedId(all, c.getLong(0)), c.getString(1).orEmpty(), c.getLong(2) * 1000, c.getLong(3),
                c.getLong(4), minOf(c.getInt(5), c.getInt(6)))
        }
    }.orEmpty()
}

fun size(bytes: Long): String =
    if (bytes >= 1_000_000_000) "%.1f GB".format(Locale.UK, bytes / 1e9) else "%.0f MB".format(Locale.UK, bytes / 1e6)

fun length(ms: Long): String {
    val s = (ms + 500) / 1000
    return if (s >= 3600) "%d:%02d:%02d".format(Locale.UK, s / 3600, s / 60 % 60, s % 60) else "%d:%02d".format(Locale.UK, s / 60, s % 60)
}
