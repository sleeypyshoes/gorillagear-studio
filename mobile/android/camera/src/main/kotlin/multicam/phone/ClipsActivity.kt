package multicam.phone

import android.app.AlertDialog
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.Color
import android.os.Bundle
import android.os.Environment
import android.os.StatFs
import android.text.format.DateUtils
import android.util.LruCache
import android.util.Size
import android.util.TypedValue
import android.view.View
import android.view.ViewGroup
import android.widget.BaseAdapter
import android.widget.Button
import android.widget.ImageView
import android.widget.ListView
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.updatePadding
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import multicam.phone.link.Sending
import java.io.IOException

/** The clips recorded on this phone: play, share or delete them. */
class ClipsActivity : ComponentActivity() {
    private var all = emptyList<Clip>()
    private val pictures = LruCache<String, Bitmap>(60)

    override fun onCreate(savedInstanceState: Bundle?) {
        val light = THEMES[chosenTheme()] == R.style.CamApp_Light
        val bars = if (light) SystemBarStyle.light(Color.TRANSPARENT, Color.TRANSPARENT) else SystemBarStyle.dark(Color.TRANSPARENT)
        enableEdgeToEdge(bars, bars)
        super.onCreate(savedInstanceState)
        setTheme(THEMES[chosenTheme()])
        setContentView(R.layout.cam_clips)
        val list = findViewById<ListView>(R.id.clips)
        ViewCompat.setOnApplyWindowInsetsListener(findViewById(R.id.clipsRoot)) { root, insets ->
            val edge = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            root.updatePadding(left = edge.left, top = edge.top, right = edge.right)
            list.updatePadding(bottom = edge.bottom)    // the last clip scrolls clear of the bar
            insets
        }
        findViewById<View>(R.id.back).setOnClickListener { finish() }
        list.adapter = rows
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                combine(Outbox.now, Outbox.code, Outbox.failed, Outbox.changes) { _, _, _, _ -> }.collect { showSending() }
            }
        }
        list.setOnItemClickListener { _, _, i, _ ->
            startActivity(Intent(this, PlayActivity::class.java).setData(all[i].uri))
        }
    }

    override fun onResume() {
        super.onResume()
        SendService.start(this)
        load()    // one may have been deleted in another app
    }

    /** What sending has to say about a clip, and whether that is good news (true), bad news (false) or neither. */
    private fun sentSays(clip: Clip): Pair<String, Boolean?>? {
        val now = Outbox.now.value
        Outbox.failed.value[clip.id]?.let { return it to false }
        if (Outbox.arrived(this, clip.id)) return getString(R.string.cam_sent) to true
        if (clip.id !in Outbox.waiting(this)) return null
        if (now?.first != clip.id) return getString(R.string.cam_send_waiting) to null
        return when (val s = now.second) {
            Sending.Preparing -> getString(R.string.cam_send_preparing)
            is Sending.Sent -> getString(R.string.cam_send_part, s.bytes * 100 / s.of)
            Sending.Checking -> getString(R.string.cam_send_checking)
            Sending.NotNow -> getString(R.string.cam_send_not_now)
            Sending.NoLink -> getString(R.string.cam_send_no_link)
        } to null
    }

    private fun send(clips: List<Clip>) {
        val ids = clips.map { it.id }
        if (settings().getString("prompter", "").isNullOrEmpty()) askPrompter(this) { if (it.isNotEmpty()) Outbox.add(this, ids) }
        else Outbox.add(this, ids)
    }

    private fun showSending() {
        val waiting = Outbox.waiting(this)
        val unsent = all.filter { !Outbox.arrived(this, it.id) }
        findViewById<Button>(R.id.sendAll).apply {
            visibility = if (!CAN_SEND || waiting.isEmpty() && unsent.isEmpty()) View.GONE else View.VISIBLE
            setText(if (waiting.isEmpty()) R.string.cam_send_all else R.string.cam_stop_sending)
            setOnClickListener {
                if (waiting.isEmpty()) send(unsent.reversed())    // the oldest first
                else {
                    stopService(Intent(this@ClipsActivity, SendService::class.java))
                    waiting.forEach { Outbox.remove(this@ClipsActivity, it) }
                }
            }
        }
        val code = Outbox.code.value
        findViewById<View>(R.id.accept).visibility = if (code == null) View.GONE else View.VISIBLE
        findViewById<TextView>(R.id.code).text = code?.ifEmpty { getString(R.string.cam_accept_wait) }
        rows.notifyDataSetChanged()
    }

    private fun load() = lifecycleScope.launch {
        all = withContext(Dispatchers.IO) { clips(this@ClipsActivity) }
        showSending()
        val free = size(StatFs(Environment.getExternalStorageDirectory().path).availableBytes)
        findViewById<TextView>(R.id.total).text =
            if (all.isEmpty()) getString(R.string.cam_clips_free, free)
            else resources.getQuantityString(R.plurals.cam_clips_total, all.size, all.size, size(all.sumOf { it.bytes }), free)
        findViewById<View>(R.id.none).visibility = if (all.isEmpty()) View.VISIBLE else View.GONE
    }

    private val rows = object : BaseAdapter() {
        override fun getCount() = all.size
        override fun getItem(i: Int) = all[i]
        override fun getItemId(i: Int) = i.toLong()

        override fun getView(i: Int, old: View?, parent: ViewGroup): View {
            val row = old ?: layoutInflater.inflate(R.layout.cam_clip, parent, false)
            row.findViewById<View>(R.id.picture).clipToOutline = true
            val clip = all[i]
            val whenSaved = DateUtils.formatDateTime(this@ClipsActivity, clip.savedMs,
                DateUtils.FORMAT_SHOW_TIME or DateUtils.FORMAT_SHOW_DATE or DateUtils.FORMAT_SHOW_WEEKDAY or DateUtils.FORMAT_ABBREV_ALL)
            row.findViewById<TextView>(R.id.saved).text = whenSaved
            row.findViewById<TextView>(R.id.about).text = listOfNotNull(length(clip.lengthMs), size(clip.bytes),
                if (clip.lines >= 2160) "4K" else if (clip.lines > 0) "${clip.lines}p" else null).joinToString("  ")
            row.findViewById<View>(R.id.share).apply {
                contentDescription = getString(R.string.cam_share_clip, whenSaved)
                setOnClickListener { share(clip) }
            }
            row.findViewById<View>(R.id.delete).apply {
                contentDescription = getString(R.string.cam_delete_clip, whenSaved)
                setOnClickListener { askDelete(clip, whenSaved) }
            }
            val said = sentSays(clip)
            row.findViewById<TextView>(R.id.sent).apply {
                visibility = if (said == null) View.GONE else View.VISIBLE
                text = said?.first
                setTextColor(colour(when (said?.second) {
                    true -> R.attr.ggOk
                    false -> R.attr.ggWarn
                    null -> R.attr.ggMuted
                }))
            }
            row.findViewById<View>(R.id.send).apply {
                contentDescription = getString(R.string.cam_send_clip, whenSaved)
                visibility = when {
                    !CAN_SEND -> View.GONE
                    Outbox.arrived(context, clip.id) || clip.id in Outbox.waiting(context) -> View.INVISIBLE
                    else -> View.VISIBLE
                }
                setOnClickListener { send(listOf(clip)) }
            }
            showPicture(row.findViewById(R.id.picture), clip)
            return row
        }
    }

    private fun colour(attr: Int) = TypedValue().also { theme.resolveAttribute(attr, it, true) }.data

    /** Rows are used again for other clips, so a picture that comes late for the last one is dropped. */
    private fun showPicture(view: ImageView, clip: Clip) {
        (view.tag as? Job)?.cancel()
        val key = clip.uri.toString()
        view.setImageBitmap(pictures[key])
        if (pictures[key] != null) return
        view.tag = lifecycleScope.launch {
            val picture = withContext(Dispatchers.IO) {
                try {
                    contentResolver.loadThumbnail(clip.uri, Size(384, 384), null)
                } catch (_: IOException) {
                    null
                }
            } ?: return@launch
            pictures.put(key, picture)
            view.setImageBitmap(picture)
        }
    }

    private fun share(clip: Clip) = startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("video/mp4")
        .putExtra(Intent.EXTRA_STREAM, clip.uri).addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION), null))

    private fun askDelete(clip: Clip, whenSaved: String) {
        AlertDialog.Builder(this).setTitle(getString(R.string.cam_delete_question, whenSaved))
            .setMessage(getString(when {
                !CAN_SEND -> R.string.cam_delete_help
                Outbox.arrived(this, clip.id) -> R.string.cam_delete_sent
                else -> R.string.cam_delete_not_sent
            }, size(clip.bytes)))
            .setPositiveButton(R.string.cam_delete) { _, _ -> delete(clip) }
            .setNegativeButton(android.R.string.cancel, null)
            .show()
    }

    private fun delete(clip: Clip) = lifecycleScope.launch {
        val gone = withContext(Dispatchers.IO) {
            try {
                contentResolver.delete(clip.uri, null, null) > 0
            } catch (_: SecurityException) {
                false
            }
        }
        if (gone) Outbox.remove(this@ClipsActivity, clip.id)
        else Toast.makeText(this@ClipsActivity, R.string.cam_delete_failed, Toast.LENGTH_LONG).show()
        load()
    }
}
