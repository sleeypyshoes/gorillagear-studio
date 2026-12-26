package gorillagear.tv

import android.annotation.SuppressLint
import android.graphics.Color
import android.net.ConnectivityManager
import android.os.Bundle
import android.view.KeyEvent
import android.view.LayoutInflater
import android.view.View
import android.view.WindowManager
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.webkit.CookieManager
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.Button
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.addCallback
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import java.net.Inet4Address
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * The script and the cameras on a television. What it shows is the page the PiPrompter serves at /tv, so what is new
 * there is here without a new app. This adds what a TV's browser can't: finding the prompter, the whole screen with no
 * pointer, a screen that stays on, and coming back by itself.
 */
class MainActivity : ComponentActivity() {
    private lateinit var pageBox: FrameLayout
    private lateinit var start: View
    private lateinit var say: TextView
    private lateinit var found: LinearLayout
    private lateinit var entry: EditText
    private lateinit var look: Button

    private var page: WebView? = null
    private var pageFailed = false
    private var at: Address? = null     // the prompter being shown or tried
    private var job: Job? = null        // looking for one, or trying one: one at a time
    private val prefs by lazy { getSharedPreferences("tv", MODE_PRIVATE) }

    /** The last prompter that answered. */
    private var saved: Address?
        get() = prefs.getString("address", null)?.let(Address::parse)
        set(value) = prefs.edit().putString("address", value?.base).apply()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        setContentView(R.layout.main)
        pageBox = findViewById(R.id.page)
        start = findViewById(R.id.start)
        say = findViewById(R.id.say)
        found = findViewById(R.id.found)
        entry = findViewById(R.id.entry)
        look = findViewById(R.id.look)
        look.setOnClickListener { search() }
        findViewById<View>(R.id.connect).setOnClickListener { connectTyped() }
        entry.setOnEditorActionListener { _, action, _ -> (action == EditorInfo.IME_ACTION_GO).also { if (it) connectTyped() } }
        // A text box keeps up and down for its own cursor, which leaves a remote stuck in it
        entry.setOnKeyListener { _, code, event ->
            val next = when (code) {
                KeyEvent.KEYCODE_DPAD_UP -> look
                KeyEvent.KEYCODE_DPAD_DOWN -> findViewById(R.id.connect)
                else -> return@setOnKeyListener false
            }
            if (event.action == KeyEvent.ACTION_DOWN) next.requestFocus()
            true
        }
        onBackPressedDispatcher.addCallback(this) { back() }

        saved?.let(::connect) ?: search()
        val engine = WebView.getCurrentWebViewPackage()?.versionName?.substringBefore('.')?.toIntOrNull()
        if (engine != null && engine < OLDEST_ENGINE) Toast.makeText(this, getString(R.string.old_engine, engine), Toast.LENGTH_LONG).show()
    }

    // ------------------------------------------------------------------------------------------------- finding it

    private fun connectTyped() {
        val to = Address.parse(entry.text.toString())
        if (to == null) say.setText(R.string.bad_address) else connect(to)
    }

    private fun ownAddresses(): List<Inet4Address> {
        val network = getSystemService(ConnectivityManager::class.java)
        return network.activeNetwork?.let(network::getLinkProperties)?.linkAddresses.orEmpty().mapNotNull { it.address as? Inet4Address }
    }

    /** Lists the prompters on this network; opens the only one when none was used before. */
    private fun search() {
        val before = saved
        showStart(getString(R.string.looking))
        at = null
        job = lifecycleScope.launch {
            val own = ownAddresses()
            val prompters = Finder.find(own)
            if (prompters.size == 1 && before == null) return@launch connect(prompters.single())
            for (one in prompters) {
                val name = Finder.name(one)
                val button = LayoutInflater.from(this@MainActivity).inflate(R.layout.found, found, false) as Button
                button.text = if (name.isEmpty()) one.short else "$name  (${one.short})"
                button.setOnClickListener { connect(one) }
                found.addView(button)
            }
            say.setText(if (own.isEmpty()) R.string.no_network else if (prompters.isEmpty()) R.string.none_found else R.string.choose)
            if (!entry.hasFocus()) (found.getChildAt(0) ?: look).requestFocus()    // not from under someone typing
        }
    }

    /** Opens the page at this address, trying until it answers or something else is chosen. */
    private fun connect(to: Address) {
        // Some TVs leave the keyboard up over the page
        getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(entry.windowToken, 0)
        showStart(getString(R.string.connecting, to.short))
        entry.setText(to.short)
        at = to
        job = lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                while (true) {
                    when (Finder.ask(to)) {
                        Answer.PROMPTER -> { saved = to; load(to); break }
                        Answer.SOMETHING_ELSE -> { say.text = getString(R.string.not_prompter, to.short); break }
                        Answer.NOTHING -> say.text = getString(R.string.no_answer, to.short)
                    }
                    delay(3000)
                }
                job?.cancel()       // done: coming back to the app must not load it again
            }
        }
    }

    private fun showStart(text: String) {
        job?.cancel()
        found.removeAllViews()
        say.text = text
        start.visibility = View.VISIBLE
        look.requestFocus()
    }

    // -------------------------------------------------------------------------------------------------- the page

    private fun load(to: Address) {
        pageFailed = false
        (page ?: newPage().also { page = it; pageBox.addView(it) }).loadUrl(to.tv)
    }

    @SuppressLint("SetJavaScriptEnabled")
    private fun newPage() = WebView(this).apply {
        setBackgroundColor(Color.TRANSPARENT)
        settings.javaScriptEnabled = true
        settings.domStorageEnabled = true
        settings.allowFileAccess = false
        settings.allowContentAccess = false
        settings.textZoom = 100
        // How the page knows it is in the app: the screen stays on without its help, and Back may close it
        settings.userAgentString += " GorillagearTV/" + BuildConfig.VERSION_NAME
        // The cameras are multicam's page in a frame, with its own sign-in
        CookieManager.getInstance().setAcceptThirdPartyCookies(this, true)
        webViewClient = Client()
    }

    private inner class Client : WebViewClient() {
        /** Nothing on a TV leads away from the prompter. */
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest) =
            request.isForMainFrame && request.url.host != at?.host

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame) failed()
        }

        override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
            if (!request.isForMainFrame) return
            if (response.statusCode >= 500) failed()
            if (response.statusCode == 404) {       // a PiPrompter from before it had this page
                pageFailed = true
                showStart(getString(R.string.too_old, at?.short))
            }
        }

        private fun failed() {
            pageFailed = true
            at?.let(::connect)
        }

        override fun onPageFinished(view: WebView, url: String) {
            if (pageFailed || view !== page) return
            start.visibility = View.GONE
            view.requestFocus()
            CookieManager.getInstance().flush()
        }

        /** Android took the page's memory back, or it crashed: a new one, rather than the app closing. */
        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            pageBox.removeView(view)
            view.destroy()
            if (view === page) {
                page = null
                at?.let(::connect)
            }
            return true
        }
    }

    // ------------------------------------------------------------------------------------------------ the remote

    /** The menu button, where the TV's remote has one: another prompter. */
    override fun onKeyUp(code: Int, event: KeyEvent): Boolean {
        if (code != KeyEvent.KEYCODE_MENU) return super.onKeyUp(code, event)
        search()
        return true
    }

    /** The page has first say: it closes what is open, or shows its own choices. */
    private fun back() {
        val showing = page
        if (showing == null || start.visibility == View.VISIBLE) return finish()
        showing.evaluateJavascript("!!(window.tvBack && window.tvBack())") { if (it != "true") finish() }
    }

    override fun onResume() {
        super.onResume()
        page?.onResume()
    }

    /** Behind another app it is told so: its pictures stop, which are work for the prompter. */
    override fun onPause() {
        page?.onPause()
        super.onPause()
    }

    /** Being let in can come without a new page. Kept at once, or a TV switched off soon after would have to ask again. */
    override fun onStop() {
        CookieManager.getInstance().flush()
        super.onStop()
    }

    override fun onDestroy() {
        page?.destroy()
        super.onDestroy()
    }

    private companion object {
        /** The cameras' page is drawn with color-mix(). */
        const val OLDEST_ENGINE = 111
    }
}
