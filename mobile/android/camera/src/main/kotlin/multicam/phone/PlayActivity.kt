package multicam.phone

import android.graphics.Color
import android.os.Bundle
import android.view.KeyEvent
import android.view.View
import android.widget.MediaController
import android.widget.VideoView
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat

/** Plays one clip. */
class PlayActivity : ComponentActivity() {
    private lateinit var video: VideoView
    private var at = 0
    private var playing = true

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(SystemBarStyle.dark(Color.TRANSPARENT), SystemBarStyle.dark(Color.TRANSPARENT))
        super.onCreate(savedInstanceState)
        setTheme(THEMES[chosenTheme()])
        setContentView(R.layout.cam_play)
        at = savedInstanceState?.getInt("at") ?: 0
        val root = findViewById<View>(R.id.playRoot)
        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            root.setPadding(bars.left, bars.top, bars.right, bars.bottom)
            insets
        }
        findViewById<View>(R.id.back).setOnClickListener { finish() }
        video = findViewById(R.id.video)
        val controls = object : MediaController(this) {
            // Back would only put the controls away, and need pressing again
            override fun dispatchKeyEvent(event: KeyEvent): Boolean {
                if (event.keyCode != KeyEvent.KEYCODE_BACK) return super.dispatchKeyEvent(event)
                if (event.action == KeyEvent.ACTION_UP) finish()
                return true
            }
        }
        video.setMediaController(controls)
        video.setOnPreparedListener { if (playing) controls.show() }
        video.setOnCompletionListener { controls.show() }
        video.setVideoURI(intent.data)
    }

    override fun onStart() {
        super.onStart()
        video.seekTo(at.coerceAtLeast(1))    // 1, or Android shows black until it plays
        if (playing) video.start()
    }

    override fun onPause() {
        playing = video.isPlaying
        at = video.currentPosition
        video.pause()
        super.onPause()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putInt("at", at)
    }
}
