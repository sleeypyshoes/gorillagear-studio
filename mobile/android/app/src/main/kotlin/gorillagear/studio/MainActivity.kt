package gorillagear.studio

import android.Manifest
import android.annotation.SuppressLint
import android.content.ContentValues
import android.content.Intent
import android.content.pm.PackageManager
import android.graphics.Bitmap
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.provider.MediaStore
import android.view.View
import android.view.WindowManager
import android.view.inputmethod.InputMethodManager
import android.webkit.CookieManager
import android.webkit.PermissionRequest
import android.webkit.RenderProcessGoneDetail
import android.webkit.URLUtil
import android.webkit.ValueCallback
import android.webkit.WebChromeClient
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ProgressBar
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.addCallback
import androidx.activity.result.contract.ActivityResultContracts
import androidx.core.content.edit
import androidx.core.view.ViewCompat
import androidx.core.view.WindowCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.WindowInsetsControllerCompat
import androidx.core.view.isVisible
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import java.io.IOException
import java.net.HttpURLConnection
import java.net.URL
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import multicam.phone.CameraActivity

/**
 * Studio's own pages, full screen: served by this phone to itself, or by a Raspberry Pi or computer it has joined. Which one is
 * asked the first time, and again when someone goes back from Studio's first page.
 */
class MainActivity : ComponentActivity() {
    private lateinit var root: View
    private lateinit var pageBox: FrameLayout
    private lateinit var start: View
    private lateinit var say: TextView
    private lateinit var busy: ProgressBar
    private lateinit var again: View
    private lateinit var choose: View
    private lateinit var joining: View
    private lateinit var found: LinearLayout
    private lateinit var address: EditText
    private val kept by lazy { getSharedPreferences("studio", MODE_PRIVATE) }
    private var page: WebView? = null
    private var loaded = false
    private var search: Job? = null

    /** HERE, another Studio's address, or "" while it is being chosen. */
    private var where = ""

    /** This phone's own camera, for the Multicam that runs here. */
    private var camera: OwnCamera? = null
    private val askCamera = registerForActivityResult(ActivityResultContracts.RequestPermission()) { camera?.allowed() }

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
        choose = findViewById(R.id.choose)
        joining = findViewById(R.id.joining)
        found = findViewById(R.id.found)
        address = findViewById(R.id.address)
        again.setOnClickListener {
            stopService(Intent(this, StudioService::class.java))
            begin()
        }
        fullScreen()
        onBackPressedDispatcher.addCallback(this) { back() }

        val engine = WebView.getCurrentWebViewPackage()?.versionName?.substringBefore('.')?.toIntOrNull()
        if (engine != null && engine < OLDEST_ENGINE) Toast.makeText(this, R.string.old_engine, Toast.LENGTH_LONG).show()

        findViewById<View>(R.id.here).setOnClickListener { go(HERE) }
        findViewById<View>(R.id.join).setOnClickListener { look() }
        findViewById<View>(R.id.camera).setOnClickListener { startActivity(Intent(this, CameraActivity::class.java)) }
        findViewById<View>(R.id.go).setOnClickListener { typed() }
        address.setOnEditorActionListener { _, _, _ -> typed(); true }

        val last = intent.getStringExtra("where").takeIf { BuildConfig.DEBUG } ?: kept.getString("where", "").orEmpty()
        if (last.isEmpty()) offer() else go(last)

        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { (application as App).state.collect(::show) }
        }
    }

    /** For try_it.py: the test version opens the page of ours it is given. */
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        val address = intent.getStringExtra("open") ?: return
        if (BuildConfig.DEBUG && Uri.parse(address).host in OURS) page?.loadUrl(address)
    }

    // ------------------------------------------------------------------------------------------------- which Studio

    private fun offer() {
        where = ""
        loaded = false
        ownCamera(false)
        search?.cancel()
        start.isVisible = true
        choose.isVisible = true
        for (v in listOf(joining, busy, say, again)) v.isVisible = false
    }

    /** Looks round the Wi-Fi for Studios already running. */
    private fun look() {
        choose.isVisible = false
        joining.isVisible = true
        say.isVisible = true
        busy.isVisible = true
        busy.isIndeterminate = true
        say.setText(R.string.looking)
        found.removeAllViews()
        search?.cancel()
        search = lifecycleScope.launch {
            val all = Studios.find(this@MainActivity)
            busy.isVisible = false
            say.setText(if (all.isEmpty()) R.string.none_found else R.string.pick)
            for (one in all) {
                val button = Button(this@MainActivity, null, 0, R.style.Button)
                button.text = getString(R.string.found, one.name, one.address.short)
                button.setOnClickListener { go(one.address.base) }
                found.addView(button, LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT)
            }
        }
    }

    private fun typed() {
        val at = Studios.parse(address.text.toString())
        if (at == null) {
            say.setText(R.string.not_address)
            return
        }
        search?.cancel()
        busy.isVisible = true
        search = lifecycleScope.launch {
            val there = Studios.ask(at)
            busy.isVisible = false
            if (there != null) go(at.base) else say.text = getString(R.string.not_studio, at.short)
        }
    }

    private fun go(to: String) {
        search?.cancel()
        where = to
        loaded = false
        ownCamera(to == HERE)
        kept.edit { putString("where", to) }
        getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(root.windowToken, 0)
        choose.isVisible = false
        joining.isVisible = false
        say.isVisible = true
        if (to != HERE) {
            say.text = getString(R.string.lost, Uri.parse(to).host)
            busy.isVisible = true
            busy.isIndeterminate = true
            again.isVisible = false
            start.isVisible = true
            load()
            return
        }
        show((application as App).state.value)
        val wanted = buildList {
            add(Manifest.permission.RECORD_AUDIO)
            if (Build.VERSION.SDK_INT >= 33) add(Manifest.permission.POST_NOTIFICATIONS)
        }.filter { checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
        if (wanted.isEmpty()) begin() else ask.launch(wanted.toTypedArray())
    }

    // ------------------------------------------------------------------------------------------------- this phone's own

    private fun ownCamera(wanted: Boolean) {
        if (!wanted) camera?.close().also { camera = null }
        else if (camera == null) camera = OwnCamera(this, (application as App).key) { askCamera.launch(Manifest.permission.CAMERA) }
    }

    private fun begin() {
        startForegroundService(Intent(this, StudioService::class.java))
    }

    private fun show(state: State) {
        if (where != HERE) return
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
        clearBefore = true
        for (host in OURS) {
            CookieManager.getInstance().setCookie("http://$host", "gg_door=${(application as App).key}; Path=/; HttpOnly; SameSite=Strict")
        }
        (page ?: newPage().also { page = it; pageBox.addView(it) }).loadUrl((if (where == HERE) StudioService.ADDRESS else where) + "/")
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
        settings.javaScriptCanOpenWindowsAutomatically = true       // the pages are our own, and "a window" is another app
        webChromeClient = Around()
        webViewClient = Client()
        setDownloadListener { url, _, said, type, _ -> keep(url, said, type) }
    }

    // ------------------------------------------------------------------------------------------------- what a browser would do for the pages

    private var picking: ValueCallback<Array<Uri>>? = null
    private val pick = registerForActivityResult(ActivityResultContracts.StartActivityForResult()) {
        picking?.onReceiveValue(WebChromeClient.FileChooserParams.parseResult(it.resultCode, it.data))
        picking = null
    }

    private var wanted: PermissionRequest? = null
    private val allow = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { grant() }

    /** A page gets what the person lets the app have. */
    private fun grant() {
        val may = wanted?.resources.orEmpty().filter { r -> USES[r]?.let { checkSelfPermission(it) == PackageManager.PERMISSION_GRANTED } == true }
        if (may.isEmpty()) wanted?.deny() else wanted?.grant(may.toTypedArray())
        wanted = null
    }

    private inner class Around : WebChromeClient() {
        /** The call screen of an interview uses the camera and the microphone. */
        override fun onPermissionRequest(request: PermissionRequest) {
            if (request.origin.host !in OURS && request.origin.host != Uri.parse(where).host) return request.deny()
            wanted?.deny()
            wanted = request
            val missing = request.resources.mapNotNull { USES[it] }.filter { checkSelfPermission(it) != PackageManager.PERMISSION_GRANTED }
            if (missing.isEmpty()) grant() else allow.launch(missing.toTypedArray())
        }

        override fun onPermissionRequestCanceled(request: PermissionRequest) {
            if (wanted == request) wanted = null
        }

        override fun onShowFileChooser(view: WebView, answer: ValueCallback<Array<Uri>>, how: FileChooserParams): Boolean {
            picking?.onReceiveValue(null)
            picking = answer
            // Not createIntent(): the files a camera's look comes in have no type Android knows
            val ask = Intent(Intent.ACTION_GET_CONTENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
                .putExtra(Intent.EXTRA_ALLOW_MULTIPLE, how.mode == FileChooserParams.MODE_OPEN_MULTIPLE)
            if (runCatching { pick.launch(ask) }.isSuccess) return true
            picking = null
            return false
        }

        private var full: View? = null
        private var after: CustomViewCallback? = null

        override fun onShowCustomView(view: View, callback: CustomViewCallback) {
            if (full != null) return callback.onCustomViewHidden()
            full = view
            after = callback
            pageBox.addView(view)
            page?.visibility = View.INVISIBLE
        }

        override fun onHideCustomView() {
            pageBox.removeView(full ?: return)
            page?.visibility = View.VISIBLE
            after?.onCustomViewHidden()
            full = null
            after = null
        }
    }

    /** A file a page gives, such as a cut list, goes in the phone's Downloads. */
    private fun keep(url: String, said: String?, type: String?) {
        val name = URLUtil.guessFileName(url, said, type)
        val cookies = CookieManager.getInstance().getCookie(url)
        lifecycleScope.launch {
            val good = withContext(Dispatchers.IO) {
                runCatching {
                    val from = URL(url).openConnection() as HttpURLConnection
                    cookies?.let { from.setRequestProperty("Cookie", it) }
                    if (from.responseCode != 200) throw IOException("${from.responseCode}")
                    val about = ContentValues().apply { put(MediaStore.Downloads.DISPLAY_NAME, name); type?.let { put(MediaStore.Downloads.MIME_TYPE, it.substringBefore(';')) } }
                    val to = contentResolver.insert(MediaStore.Downloads.EXTERNAL_CONTENT_URI, about) ?: throw IOException("no room")
                    try {
                        from.inputStream.use { i -> contentResolver.openOutputStream(to)!!.use { i.copyTo(it) } }
                    } catch (e: IOException) {
                        contentResolver.delete(to, null, null)
                        throw e
                    }
                }.isSuccess
            }
            Toast.makeText(this@MainActivity, getString(if (good) R.string.kept else R.string.not_kept, name), Toast.LENGTH_LONG).show()
        }
    }

    /** Pages from before a change of Studio aren't gone back to. */
    private var clearBefore = false

    private inner class Client : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            if (!request.isForMainFrame || request.url.host in OURS || request.url.host == Uri.parse(where).host) return false
            if (request.url.scheme == "https" || request.url.scheme == "http") {
                runCatching { startActivity(Intent(Intent.ACTION_VIEW, request.url).addCategory(Intent.CATEGORY_BROWSABLE)) }
            }
            return true
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            // One of the apps is still starting, or was started again, or the Pi is off or out of reach
            if (!request.isForMainFrame || where.isEmpty()) return
            unreached = true
            if (where != HERE) start.isVisible = true
            view.postDelayed({ if (view === page && where.isNotEmpty()) view.loadUrl(request.url.toString()) }, 1500)
        }

        /** The page that didn't load is "visible" too, as the browser's own error page. */
        private var unreached = false

        override fun onPageStarted(view: WebView, url: String, favicon: Bitmap?) {
            unreached = false
        }

        override fun onPageCommitVisible(view: WebView, url: String) {
            if (unreached || !url.startsWith("http") || where.isEmpty()) return
            if (clearBefore) view.clearHistory()
            clearBefore = false
            start.isVisible = false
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
        when {
            joining.isVisible -> offer()
            choose.isVisible -> moveTaskToBack(true)
            start.isVisible -> if (where == HERE) moveTaskToBack(true) else offer()
            showing != null && showing.canGoBack() -> showing.goBack()
            else -> offer()
        }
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

    override fun onConfigurationChanged(now: android.content.res.Configuration) {
        super.onConfigurationChanged(now)
        camera?.turned()
    }

    override fun onDestroy() {
        camera?.close()
        page?.destroy()
        super.onDestroy()
    }

    private companion object {
        /** The pages are drawn with color-mix() and :has(). Older ones show them in a jumble. */
        const val OLDEST_ENGINE = 111
        const val HERE = "here"
        val USES = mapOf(PermissionRequest.RESOURCE_AUDIO_CAPTURE to Manifest.permission.RECORD_AUDIO, PermissionRequest.RESOURCE_VIDEO_CAPTURE to Manifest.permission.CAMERA)
        val OURS = setOf("127.0.0.1", "localhost")
    }
}
