package gorillagear.studio

import android.Manifest
import android.annotation.SuppressLint
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.view.View
import android.view.WindowManager
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.FrameLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.addCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.core.view.isVisible
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.launch

/** Studio's own pages, served by this phone to itself, full screen. */
class MainActivity : ComponentActivity() {
    private lateinit var root: View
    private lateinit var pageBox: FrameLayout
    private lateinit var start: View
    private lateinit var say: TextView
    private lateinit var busy: ProgressBar
    private lateinit var again: View
    private var page: WebView? = null
    private var loaded = false

    /** The microphone is asked for once, before the service starts: Android says what a service is for only while the app is in front. */
    private val ask = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { begin() }

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setContentView(R.layout.main)
        root = findViewById(R.id.root)
        pageBox = findViewById(R.id.page)
        start = findViewById(R.id.start)
        say = findViewById(R.id.say)
        busy = findViewById(R.id.busy)
        again = findViewById(R.id.again)
        again.setOnClickListener {
            stopService(Intent(this, StudioService::class.java))
            begin()
        }
        fullScreen()
        onBackPressedDispatcher.addCallback(this) { back() }

        val engine = WebView.getCurrentWebViewPackage()?.versionName?.substringBefore('.')?.toIntOrNull()
        if (engine != null && engine < OLDEST_ENGINE) Toast.makeText(this, R.string.old_engine, Toast.LENGTH_LONG).show()

        val wanted = buildList {
            add(Manifest.permission.RECORD_AUDIO)
            if (Build.VERSION.SDK_INT >= 33) add(Manifest.permission.POST_NOTIFICATIONS)
        }.filter { checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
        if (wanted.isEmpty()) begin() else ask.launch(wanted.toTypedArray())

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { (application as App).state.collect(::show) }
        }
    }

    /** For try_it.py: the test version opens the page of ours it is given. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val address = intent.getStringExtra("open") ?: return
        if (BuildConfig.DEBUG && android.net.Uri.parse(address).host in OURS) page?.loadUrl(address)
    }

    private fun begin() {
        startForegroundService(Intent(this, StudioService::class.java))
    }

    private fun show(state: State) {
        again.isVisible = state is State.Failed || state is State.Off && loaded
        busy.isVisible = !again.isVisible
        busy.isIndeterminate = state !is State.Unpacking
        when (state) {
            is State.Unpacking -> { say.setText(R.string.unpacking); busy.progress = state.percent }
            is State.Failed -> say.text = getString(R.string.failed, state.why)
            State.On -> if (!loaded) load()
            else -> say.setText(R.string.starting)
        }
        if (state !is State.On) {
            loaded = false
            start.isVisible = true
        }
    }

    private fun load() {
        loaded = true
        (page ?: newPage().also { page = it; pageBox.addView(it) }).loadUrl(StudioService.ADDRESS + "/")
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun newPage() = WebView(this).apply {
        setBackgroundColor(Color.TRANSPARENT)
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.mediaPlaybackRequiresUserGesture = false
        settings.allowFileAccess = false
        settings.allowContentAccess = false
        // The pages are checked up to this text size; beyond it words outgrow their boxes
        settings.textZoom = settings.textZoom.coerceAtMost(130)
        settings.userAgentString += " GorillaGearStudio/" + BuildConfig.VERSION_NAME
        // PiPrompter shows Multicam's page in a frame, with its own sign-in
        CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
        webChromeClient = WebChromeClient()
        webViewClient = Client()
    }

    private inner class Client : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            if (!request.isForMainFrame || request.url.host in OURS) return false
            if (request.url.scheme == "https" || request.url.scheme == "http") {
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url).addCategory(Intent.CATEGORY_BROWSABLE)) }
            }
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            // One of the apps is still starting, or was started again
            if (request.isForMainFrame) view.postDelayed({ if (view === page) view.loadUrl(request.url.toString()) }, 1500)
        }

        override fun onPageCommitVisible(view: WebView, url: String) {
            if (url.startsWith("http")) start.isVisible = false
        }

        /** Android took the page's memory back, or it crashed: a new one, rather than the app closing. */
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            pageBox.removeView(view)
            view.destroy()
            if (view === page) {
                page = null
                load()
            }
            return true
        }
    }

    private fun back() {
        val showing = page
        if (showing == null || start.isVisible || !showing.canGoBack()) moveTaskToBack(true) else showing.goBack()
    }

    private fun fullScreen() {
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        WindowCompat.setDecorFitsSystemWindows(window, false)
        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            val edges = insets.getInsets(WindowInsetsCompat.Type.ime() or WindowInsetsCompat.Type.displayCutout())
            pageBox.setPadding(edges.left, edges.top, edges.right, edges.bottom)
            WindowInsetsCompat.CONSUMED
        }
        hideBars()
    }

    private fun hideBars() = WindowInsetsControllerCompat(window, root).run {
        systemBarsBehavior = WindowInsetsControllerCompat.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        hide(WindowInsetsCompat.Type.systemBars())
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) hideBars()
    }

    override fun onDestroy() {
        page?.destroy()
        super.onDestroy()
    }

    private companion object {
        /** The pages are drawn with color-mix() and :has(). Older ones show them in a jumble. */
        const val OLDEST_ENGINE = 111
        val OURS = setOf("127.0.0.1", "localhost")
    }
}
