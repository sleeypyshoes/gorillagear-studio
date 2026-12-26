package multicam.phone

import android.Manifest
import android.app.AlertDialog
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ActivityInfo
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.graphics.Color
import android.hardware.display.DisplayManager
import android.net.Uri
import android.net.wifi.WifiManager
import android.os.BatteryManager
import android.os.Build
import android.os.Bundle
import android.os.Environment
import android.os.Handler
import android.os.Looper
import android.os.StatFs
import android.os.SystemClock
import android.provider.Settings
import android.util.Size
import android.view.Display
import android.view.Surface
import android.view.View
import android.view.WindowManager
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageButton
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.TextView
import android.widget.Toast
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.enableEdgeToEdge
import androidx.activity.result.contract.ActivityResultContracts
import androidx.camera.view.PreviewView
import androidx.core.content.edit
import androidx.core.graphics.Insets
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import androidx.core.view.children
import androidx.core.view.isVisible
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import multicam.phone.link.KEY_LENS
import multicam.phone.link.KEY_RESOLUTION
import multicam.phone.link.PhoneError
import multicam.phone.link.PhoneState
import multicam.phone.link.PromptState
import multicam.phone.link.Prompter
import multicam.phone.link.RelayServer
import java.io.IOException
import java.net.Inet4Address
import java.net.NetworkInterface
import java.util.Locale

/** Not 8080: on this phone that is Multicam itself. */
private const val PORT = 8090

/** This phone as one of Multicam's cameras. Studio opens it, and going back returns there. */
class CameraActivity : ComponentActivity(), DisplayManager.DisplayListener {
    private lateinit var phone: CameraXPhone
    private lateinit var server: RelayServer
    private var portTaken = false
    private var address: String? = null
    private var recordingSince = 0L
    private var cardHidden = false
    private var bars = Insets.NONE
    private val prompter by lazy { Prompter(Outbox.cameraId(this), Build.MODEL) }
    /** Goes up when the person asks for the prompt. Only then is a PiPrompter that turned this phone down asked again. */
    private val tries = MutableStateFlow(0)
    private var refusedTry = -1
    private val settings by lazy { settings() }
    private val promptOn by lazy { MutableStateFlow(settings.getBoolean("prompt", false)) }
    private val prompterAt by lazy { MutableStateFlow(settings.getString("prompter", "").orEmpty()) }
    private val wifi by lazy {
        applicationContext.getSystemService(WifiManager::class.java)
            .createWifiLock(WifiManager.WIFI_MODE_FULL_LOW_LATENCY, "multicam-phone")
            .apply { setReferenceCounted(false) }
    }

    private val ask = registerForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) {
        show()   // onResume opens the camera
    }

    private fun allowed(permission: String) = checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    override fun onCreate(savedInstanceState: Bundle?) {
        enableEdgeToEdge(SystemBarStyle.dark(Color.TRANSPARENT), SystemBarStyle.dark(Color.TRANSPARENT))
        super.onCreate(savedInstanceState)
        setTheme(THEMES[chosenTheme()])
        window.setBackgroundDrawableResource(R.color.gg_picture)    // the start screen has done its work
        setContentView(R.layout.cam_main)
        window.addFlags(WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON)
        val root = findViewById<View>(R.id.root)
        ViewCompat.setOnApplyWindowInsetsListener(root) { _, insets ->
            bars = insets.getInsets(WindowInsetsCompat.Type.systemBars() or WindowInsetsCompat.Type.displayCutout())
            root.post(::place)
            insets
        }
        root.addOnLayoutChangeListener { _, left, top, right, bottom, oldLeft, oldTop, oldRight, oldBottom ->
            if (right - left != oldRight - oldLeft || bottom - top != oldBottom - oldTop) root.post(::place)
        }
        val picture = findViewById<PreviewView>(R.id.picture)
        picture.implementationMode = PreviewView.ImplementationMode.COMPATIBLE   // or its picture can't be copied
        picture.scaleType = PreviewView.ScaleType.FIT_CENTER   // all of what is recorded, nothing cut off
        phone = CameraXPhone(this, this, picture.surfaceProvider,
            watched = { server.viewers.value > 0 }, hasMicrophone = { allowed(Manifest.permission.RECORD_AUDIO) },
            grab = { picture.bitmap }, facing = ::facing,
            startWith = savedInstanceState?.getString("lens") ?: if (promptOn.value) "Front" else "Back",
            startAt = savedInstanceState?.getString("resolution"))
        server = RelayServer(phone, packageManager.getPackageInfo(packageName, 0).versionName.orEmpty(), PORT)
        lifecycleScope.launch {
            // After a change of theme, the last screen's link may take a moment to let go of the port
            for (left in 10 downTo 0) {
                try {
                    server.start()
                    break
                } catch (_: IOException) {
                    if (left > 0) delay(300) else portTaken = true
                }
            }
            show()
        }

        findViewById<View>(R.id.record).setOnClickListener {
            command {
                val on = !phone.state.value.recording
                phone.setRecording(on)
                if (!on) toast(getString(R.string.cam_saved))
            }
        }
        findViewById<View>(R.id.flip).setOnClickListener { command { next(KEY_LENS, phone.state.value.lens, phone.state.value.lenses) } }
        // The address card is in the way of the picture, so it can be put away and brought back
        findViewById<View>(R.id.link).setOnClickListener { cardHidden = !cardHidden; show() }
        findViewById<View>(R.id.details).setOnClickListener { chooseTheme() }
        findViewById<View>(R.id.clips).apply {
            clipToOutline = true    // the picture gets the button's round corners
            setOnClickListener { startActivity(Intent(this@CameraActivity, ClipsActivity::class.java)) }
        }
        findViewById<View>(R.id.join).setOnClickListener { cardHidden = true; show() }
        findViewById<View>(R.id.warning).setOnClickListener { askAgain() }
        setUpPrompt()

        getSystemService(DisplayManager::class.java).registerDisplayListener(this, Handler(Looper.getMainLooper()))
        onDisplayChanged(Display.DEFAULT_DISPLAY)
        lifecycleScope.launch {
            phone.state.map { it.recording }.distinctUntilChanged().collect {
                recordingChanged(it)
                if (!it) showLastClip()
            }
        }
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch { combine(phone.state, server.viewers) { _, _ -> }.collect { show() } }
                while (true) {
                    readPhone()
                    show()
                    delay(1000)
                }
            }
        }
        if (!allowed(Manifest.permission.CAMERA)) ask.launch(arrayOf(Manifest.permission.CAMERA, Manifest.permission.RECORD_AUDIO))
    }

    override fun onStart() {
        super.onStart()
        wifi.acquire()
    }

    override fun onStop() {
        phone.offScreen()
        wifi.release()
        super.onStop()
    }

    override fun onDestroy() {
        getSystemService(DisplayManager::class.java).unregisterDisplayListener(this)
        phone.close()
        CoroutineScope(Dispatchers.IO).launch { server.stop() }   // lifecycleScope has already ended
        super.onDestroy()
    }

    private fun openCamera() = command { phone.open() }

    private fun command(run: suspend () -> Unit) = lifecycleScope.launch {
        try {
            run()
        } catch (e: PhoneError) {
            toast(e.message)
        }
    }

    private suspend fun next(key: String, now: String?, all: List<String>) {
        if (all.size < 2) return
        phone.setSetting(key, all[(all.indexOf(now) + 1) % all.size])?.let(::toast)
    }

    private fun toast(text: String?) { if (text != null) Toast.makeText(this, text, Toast.LENGTH_LONG).show() }

    /** Android stops showing its question after two refusals: then only the app's settings page can allow it. */
    private fun askAgain() {
        val missing = listOf(Manifest.permission.CAMERA, Manifest.permission.RECORD_AUDIO).filterNot(::allowed)
        if (missing.any(::shouldShowRequestPermissionRationale)) ask.launch(missing.toTypedArray())
        else if (missing.isNotEmpty()) {
            startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))
        }
    }

    override fun onResume() {
        super.onResume()
        if (allowed(Manifest.permission.CAMERA)) openCamera()   // also when it was just allowed in the settings
        SendService.start(this)    // what was left to send when the app closed
        lifecycleScope.launch { showLastClip() }    // it may have been deleted
    }

    // ----- the phone being turned ---------------------------------------------------------------
    @Suppress("DEPRECATION")   // Activity.getDisplay needs Android 11
    private fun facing(): Int = windowManager.defaultDisplay.rotation

    // Either of these can come first, and the first may still give the old way up. Only the display's comes
    // when the phone goes from one side straight to the other
    override fun onDisplayChanged(displayId: Int) {
        if (displayId == Display.DEFAULT_DISPLAY) place()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        place()
    }

    override fun onDisplayAdded(displayId: Int) = Unit
    override fun onDisplayRemoved(displayId: Int) = Unit

    // ----- the prompt -----------------------------------------------------------------------------
    private fun setUpPrompt() {
        val script = findViewById<PromptView>(R.id.script)
        fun size(to: Float) {
            script.textSizeSp = to.coerceIn(18f, 72f)
            settings.edit { putFloat("prompt_size", script.textSizeSp) }
        }
        size(settings.getFloat("prompt_size", 32f))
        findViewById<View>(R.id.smaller).setOnClickListener { size(script.textSizeSp - 4) }
        findViewById<View>(R.id.larger).setOnClickListener { size(script.textSizeSp + 4) }
        findViewById<View>(R.id.promptStatus).setOnClickListener {
            if (prompter.state.value.refused != null) tries.value++ else askForPrompter()
        }
        findViewById<View>(R.id.promptButton).setOnClickListener {
            if (promptOn.value) showPrompt(false)
            else if (prompterAt.value.isEmpty()) askForPrompter()
            else showPrompt(true)
        }
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) {
                launch { prompter.state.collect(::promptChanged) }
                combine(promptOn, prompterAt, tries) { on, at, n -> at.takeIf { on && it.isNotEmpty() } to n }
                    .distinctUntilChanged().collectLatest { (at, n) ->
                        if (at == null || n == refusedTry) return@collectLatest
                        prompter.follow(at, Outbox.keys(this@CameraActivity)) { Outbox.key(this@CameraActivity, it) }
                        refusedTry = n    // it only returns when turned down
                    }
            }
        }
        showPrompt(promptOn.value)
    }

    private fun showPrompt(on: Boolean) {
        val turnedOn = on && !promptOn.value
        if (turnedOn) tries.value++
        promptOn.value = on
        settings.edit { putBoolean("prompt", on) }
        findViewById<View>(R.id.prompt).visibility = if (on) View.VISIBLE else View.GONE
        findViewById<View>(R.id.promptButton).apply {
            isActivated = on
            contentDescription = getString(if (on) R.string.cam_hide_prompt else R.string.cam_show_prompt)
        }
        show()
        // The prompt is read looking at the front camera. Flip still goes back, for a phone that only prompts
        val s = phone.state.value
        if (turnedOn && !s.recording && s.lens == "Back" && "Front" in s.lenses) command { phone.setSetting(KEY_LENS, "Front") }
    }

    private fun askForPrompter() = askPrompter(this) {
        prompterAt.value = it
        tries.value++
        showPrompt(it.isNotEmpty())
    }

    private fun promptChanged(s: PromptState) {
        findViewById<PromptView>(R.id.script).show(s)
        findViewById<TextView>(R.id.promptStatus).text = when {
            s.refused != null -> getString(R.string.cam_prompt_refused, s.refused)
            s.asking != null -> getString(if (s.asking!!.reading) R.string.cam_prompt_allow_later else R.string.cam_prompt_allow, s.asking!!.code)
            !s.connected -> getString(R.string.cam_prompt_no_link, prompterAt.value)
            s.script.text.isEmpty() -> getString(R.string.cam_prompt_no_script)
            s.paused -> getString(R.string.cam_prompt_paused)
            s.listening -> getString(R.string.cam_prompt_listening)
            s.prompting -> getString(R.string.cam_prompt_starting)
            else -> getString(R.string.cam_prompt_ready)
        }
    }

    // ----- the screen -----------------------------------------------------------------------------
    private fun chooseTheme() {
        if (phone.state.value.recording) return toast(getString(R.string.cam_theme_recording))    // it opens the camera again
        val names = resources.getStringArray(R.array.cam_themes)
        AlertDialog.Builder(this)
            .setTitle(R.string.cam_theme)
            .setSingleChoiceItems(names, chosenTheme()) { dialog, i ->
                dialog.dismiss()
                if (i != chosenTheme() && !phone.state.value.recording) {
                    settings.edit { putString("theme", names[i]) }
                    recreate()
                }
            }
            .show()
    }

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putString("lens", phone.state.value.lens)
        outState.putString("resolution", phone.state.value.resolution)
    }

    /**
     * As in a camera app: the picture starts at the front camera's end of the phone, and the buttons are in the
     * black strip left at the other end, under the thumb whichever way the phone is held. The prompt is at the
     * camera's end too, so the reader looks into it. Along = from the camera's end to the other end.
     */
    private fun place() {
        phone.turned()
        val root = findViewById<View>(R.id.root)
        if (root.width == 0) return
        val dp = resources.displayMetrics.density
        val sideways = root.width > root.height
        val fromRight = sideways && facing() == Surface.ROTATION_270
        val along = if (sideways) root.width else root.height
        val first = if (!sideways) bars.top else if (fromRight) bars.right else bars.left
        val last = if (!sideways) bars.bottom else if (fromRight) bars.left else bars.right

        val across = minOf(root.width, root.height).coerceAtMost(along * 9 / 16)
        val long = across * 16 / 9
        val strip = (104 * dp).toInt()
        val start = (along - long - strip - last).coerceIn(0, first)
        val buttons = (start + long).coerceAtMost(along - last - strip)    // over the picture on a short phone

        fun put(id: Int, from: Int, to: Int, wide: Int) {
            val size = to - from
            val margin = ((if (sideways) root.height else root.width) - wide) / 2
            findViewById<View>(id).layoutParams =
                if (!sideways) FrameLayout.LayoutParams(wide, size).apply { topMargin = from; leftMargin = margin }
                else FrameLayout.LayoutParams(size, wide).apply { leftMargin = if (fromRight) along - to else from; topMargin = margin }
        }
        put(R.id.picture, start, start + long, across)
        put(R.id.over, start, buttons, across)
        put(R.id.controls, buttons, along - last, across)
        put(R.id.prompt, 0, start + long * (if (sideways) 62 else 57) / 100, if (sideways) root.height else root.width)

        val edge = (14 * dp).toInt()
        val covered = (first - start).coerceAtLeast(0)    // by the status bar or the camera's hole
        findViewById<View>(R.id.over).setPadding(
            edge + if (sideways && !fromRight) covered else 0, edge / 2 + if (sideways) bars.top else covered,
            edge + if (fromRight) covered else 0, edge + if (sideways) bars.bottom else 0)
        findViewById<View>(R.id.prompt).setPadding(
            if (sideways && !fromRight) first else 0, bars.top, if (fromRight) first else 0, if (sideways) bars.bottom else 0)
        findViewById<PromptView>(R.id.script).eyeLine = if (sideways) 0.6f else 0.2f    // level with the camera

        val gap = ((if (sideways) 20 else 40) * dp).toInt()
        findViewById<LinearLayout>(R.id.controls).apply {
            orientation = if (sideways) LinearLayout.VERTICAL else LinearLayout.HORIZONTAL
            val cells = listOf(R.id.promptButtonCell, R.id.record, R.id.flipCell).map { findViewById<View>(it) }
            val order = if (sideways && !fromRight) cells.reversed() else cells    // each stays at its own edge
            if (order.withIndex().any { (i, v) -> getChildAt(i) !== v }) {
                removeAllViews()
                order.forEach(::addView)
            }
            findViewById<View>(R.id.record).layoutParams = LinearLayout.LayoutParams((80 * dp).toInt(), (80 * dp).toInt()).apply {
                if (sideways) setMargins(0, gap, 0, gap) else setMargins(gap, 0, gap, 0)
            }
        }
    }

    private fun recordingChanged(on: Boolean) {
        recordingSince = SystemClock.elapsedRealtime()
        Outbox.recording.value = on    // sending waits for it
        // How the phone is held decides the shape of the clip, so the phone's own auto-rotate switch is not asked
        requestedOrientation =
            if (on) ActivityInfo.SCREEN_ORIENTATION_LOCKED else ActivityInfo.SCREEN_ORIENTATION_FULL_SENSOR
        findViewById<RecordButton>(R.id.record).recording = on
    }

    private fun readPhone() {
        address = lanAddress()
        val battery = registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val level = battery?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1
        val scale = battery?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1
        val disk = StatFs(Environment.getExternalStorageDirectory().path)
        // In whole 10 MB, or a recording would send multicam a new state every second
        val step = 10_000_000L
        phone.state.update {
            it.copy(battery = if (level >= 0 && scale > 0) level * 100 / scale else null,
                charging = battery?.let { b -> b.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) != 0 },
                freeBytes = disk.availableBytes / step * step, totalBytes = disk.totalBytes)
        }
    }

    private fun show() {
        val s = phone.state.value
        val prompting = promptOn.value
        val joined = server.viewers.value > 0
        if (joined) cardHidden = false    // so that it's back if the link goes
        findViewById<TextView>(R.id.link).apply {
            setText(if (joined) R.string.cam_joined else if (address == null && !portTaken) R.string.cam_no_wifi else R.string.cam_not_joined)
            setCompoundDrawablesRelativeWithIntrinsicBounds(if (joined) R.drawable.cam_dot_ok else R.drawable.cam_dot_warn, 0, 0, 0)
            isClickable = !joined
            isVisible = !prompting
        }
        findViewById<View>(R.id.details).isVisible = !prompting
        findViewById<TextView>(R.id.battery).text = s.battery?.let { "$it%" }.orEmpty()
        findViewById<TextView>(R.id.space).text = spaceLeft(s)

        findViewById<View>(R.id.join).isVisible = !joined && !prompting && !s.recording && !cardHidden
        val (title, help) = when {
            portTaken -> R.string.cam_port_title to getString(R.string.cam_port_taken, PORT)
            address == null -> R.string.cam_no_wifi_title to getString(R.string.cam_no_wifi_help)
            else -> R.string.cam_join_title to getString(R.string.cam_join)
        }
        findViewById<TextView>(R.id.joinTitle).setText(title)
        findViewById<TextView>(R.id.joinHelp).text = help
        findViewById<TextView>(R.id.joinAddress).apply {
            text = getString(R.string.cam_address, address, PORT)
            isVisible = address != null && !portTaken
        }

        showSizes(s)
        findViewById<TextView>(R.id.time).apply {
            isVisible = s.recording
            text = clock(SystemClock.elapsedRealtime() - recordingSince)
        }
        findViewById<View>(R.id.clips).isVisible = !s.recording    // looking at them closes the camera
        findViewById<View>(R.id.record).isEnabled = s.ready || s.recording
        findViewById<View>(R.id.flip).isEnabled = !s.recording && s.lenses.size > 1
        findViewById<View>(R.id.flipCell).alpha = if (s.recording || s.lenses.size < 2) 0.4f else 1f
        findViewById<TextView>(R.id.warning).apply {
            val warning = when {
                !allowed(Manifest.permission.CAMERA) -> R.string.cam_need_camera
                !allowed(Manifest.permission.RECORD_AUDIO) -> R.string.cam_no_microphone
                else -> null
            }
            visibility = if (warning == null) View.GONE else View.VISIBLE
            if (warning != null) setText(warning)
        }
    }

    /** The way to the clips is a small picture of the newest one. */
    private suspend fun showLastClip() {
        val picture = withContext(Dispatchers.IO) {
            try {
                clips(this@CameraActivity).firstOrNull()?.let { contentResolver.loadThumbnail(it.uri, Size(192, 192), null) }
            } catch (_: IOException) {
                null
            }
        }
        findViewById<ImageButton>(R.id.clips).apply {
            if (picture == null) setImageResource(R.drawable.cam_ic_clips) else setImageBitmap(picture)
            scaleType = if (picture == null) ImageView.ScaleType.CENTER else ImageView.ScaleType.CENTER_CROP
        }
    }

    private fun showSizes(s: PhoneState) {
        val sizes = findViewById<LinearLayout>(R.id.sizes)
        // Before the sizes are known their room is kept, or the card above would cover the way to the clips
        sizes.visibility = if (s.recording) View.GONE else if (s.resolutions.isEmpty()) View.INVISIBLE else View.VISIBLE
        if (sizes.children.map { it.tag }.toList() != s.resolutions) {
            sizes.removeAllViews()
            for (size in s.resolutions) sizes.addView(Button(this, null, 0, R.style.CamSize).apply {
                tag = size
                text = size
                setOnClickListener { command { phone.setSetting(KEY_RESOLUTION, size)?.let(::toast) } }
            }, LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.MATCH_PARENT)
        }
        for (b in sizes.children) {
            b.isActivated = b.tag == s.resolution
            b.isSelected = b.isActivated    // read out as chosen
        }
    }

    /** Recording time where it's known, else the room on the phone. */
    private fun spaceLeft(s: PhoneState): String {
        val free = s.freeBytes ?: return ""
        val minutes = s.bitrateMbps?.let { (free * 8 / (it * 1e6) / 60).toInt() }
        return if (minutes != null) "${minutes / 60}h ${minutes % 60}m" else "%.0f GB".format(Locale.UK, free / 1e9)
    }

    private fun clock(ms: Long): String = "%02d:%02d".format(Locale.UK, ms / 60_000, ms / 1000 % 60)
}

/** This phone's address on the Wi-Fi (or on its own hotspot), as multicam needs it typed in. */
private fun lanAddress(): String? = NetworkInterface.getNetworkInterfaces().asSequence()
    .filter { it.isUp && !it.isLoopback }
    .flatMap { nic -> nic.inetAddresses.asSequence().map { nic.name to it } }
    .filter { (_, a) -> a is Inet4Address && a.isSiteLocalAddress }
    .sortedByDescending { (nic, _) -> nic.startsWith("wlan") || nic.startsWith("ap") || nic.startsWith("swlan") }
    .firstOrNull { (nic, _) -> !nic.startsWith("rmnet") }   // mobile data
    ?.second?.hostAddress
