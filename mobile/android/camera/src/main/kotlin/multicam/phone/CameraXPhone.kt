package multicam.phone

import android.annotation.SuppressLint
import android.content.ContentUris
import android.content.ContentValues
import android.content.Context
import android.graphics.Bitmap
import android.graphics.ImageFormat
import android.graphics.Matrix
import android.graphics.Rect
import android.graphics.YuvImage
import android.net.Uri
import android.os.Build
import android.provider.MediaStore
import android.util.Log
import android.util.Size
import androidx.camera.core.Camera
import androidx.camera.core.CameraSelector
import androidx.camera.core.CameraState
import androidx.camera.core.DynamicRange
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.ImageProxy
import androidx.camera.core.Preview
import androidx.camera.core.resolutionselector.AspectRatioStrategy
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.camera.lifecycle.ProcessCameraProvider
import androidx.camera.lifecycle.awaitInstance
import androidx.camera.video.FileOutputOptions
import androidx.camera.video.MediaStoreOutputOptions
import androidx.camera.video.Quality
import androidx.camera.video.QualitySelector
import androidx.camera.video.Recorder
import androidx.camera.video.Recording
import androidx.camera.video.VideoCapture
import androidx.camera.video.VideoRecordEvent
import androidx.core.content.ContextCompat
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LiveData
import androidx.lifecycle.lifecycleScope
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.delay
import kotlinx.coroutines.TimeoutCancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import multicam.phone.link.Frame
import multicam.phone.link.KEY_LENS
import multicam.phone.link.KEY_PREVIEW
import multicam.phone.link.KEY_RESOLUTION
import multicam.phone.link.KEY_ZOOM
import multicam.phone.link.Lens
import multicam.phone.link.PhoneCamera
import multicam.phone.link.PhoneError
import multicam.phone.link.PhoneState
import multicam.phone.link.Plane
import multicam.phone.link.PreviewPreset
import multicam.phone.link.USUAL_LENS
import multicam.phone.link.toNv21
import java.io.ByteArrayOutputStream
import java.io.File
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale
import java.util.concurrent.Executors

private const val TAG = "CameraXPhone"
private const val ANSWER_MS = 10_000L

/** What can be recorded: the name on screen, CameraX's name, and the bit rate asked for in Mbit/s. */
private enum class Resolution(val label: String, val quality: Quality, val mbps: Int) {
    UHD("4K", Quality.UHD, 50),
    FHD("1080p", Quality.FHD, 20),
    HD("720p", Quality.HD, 10),
}

private val LENSES = mapOf(
    "Back" to CameraSelector.DEFAULT_BACK_CAMERA,
    "Front" to CameraSelector.DEFAULT_FRONT_CAMERA,
)

/**
 * The phone's camera, through CameraX: the picture on the phone's screen, the recording at full quality,
 * and small JPEGs for multicam, all at once. Everything here runs on the main thread, except [sendPicture].
 */
class CameraXPhone(
    private val context: Context,
    private val owner: LifecycleOwner,
    /** Where on the screen its picture is shown, or null if nothing shows it here. */
    private val screen: Preview.SurfaceProvider?,
    /** Pictures are only made while someone is watching. */
    private val watched: () -> Boolean,
    private val hasMicrophone: () -> Boolean,
    /** The camera's picture as it is on the phone's screen now, or null if it isn't there. */
    private val grab: () -> Bitmap?,
    /** Which way up the phone's screen is now (Surface.ROTATION_...). */
    private val facing: () -> Int,
    startWith: String,
    startAt: String?,
    name: String = Build.MODEL,
    /** Where clips are recorded, in place of the phone's own videos, and who takes each once it is whole. */
    private val keep: Pair<File, (File) -> Unit>? = null,
) : PhoneCamera {
    override val state = MutableStateFlow(PhoneState(
        name = name, model = "${Build.MANUFACTURER} ${Build.MODEL}", note = "Opening the camera",
    ))
    override val frames = MutableStateFlow<Frame?>(null)

    private class Take(val recording: Recording, val started: CompletableDeferred<Unit>, val saved: CompletableDeferred<Unit>)

    private val command = Mutex()
    private val pictures = Executors.newSingleThreadExecutor()
    private val sending = pictures.asCoroutineDispatcher()
    private var copying: Job? = null
    private var provider: ProcessCameraProvider? = null
    private var preview: Preview? = null
    private var video: VideoCapture<Recorder>? = null
    private var analysis: ImageAnalysis? = null
    private var opened: LiveData<CameraState>? = null
    private var camera: Camera? = null
    private val glass by lazy { lensesHere(context) }
    private var zoom = USUAL_LENS
    private var take: Take? = null
    /** The last clip that was saved. */
    var lastClip: Uri? = null
        private set
    private var startedAt = 0L
    private var rotation = facing()
    private var lens = startWith
    private var resolution = Resolution.entries.find { it.label == startAt } ?: Resolution.FHD

    // Only touched on the pictures thread
    private var seq = 0L
    private var nextAt = 0L

    // ----- opening the camera --------------------------------------------------------------
    /** Does nothing if it is open already. */
    suspend fun open() = command.withLock {
        if (video != null) return@withLock
        val p = provider ?: ProcessCameraProvider.awaitInstance(context).also { provider = it }
        val there = LENSES.filterValues { p.hasCamera(it) }.keys.toList()
        if (there.isEmpty()) throw PhoneError("This phone has no camera")
        if (lens !in there) lens = there.first()
        state.update { it.copy(lenses = there) }
        bind(lens, zoom, resolution)
    }

    private fun lensOf(side: String, name: String): Lens? = glass[side].orEmpty().let { some -> some.find { it.name == name } ?: some.find { it.name == USUAL_LENS } }

    /** Opens [newLens] (the side) with its lens [newZoom] at [wanted], or the next resolution down that this camera can do with a live picture as well. */
    private fun bind(newLens: String, newZoom: String, wanted: Resolution) {
        val p = provider ?: throw PhoneError("The camera isn't open on the phone")
        val some = glass[newLens].orEmpty()
        val glassWanted = lensOf(newLens, newZoom)
        val usual = lensOf(newLens, USUAL_LENS)
        val selector = if (glassWanted == null || glassWanted.id == usual?.id) LENSES.getValue(newLens) else only(glassWanted.id)
        val can = Recorder.getVideoCapabilities(p.getCameraInfo(selector)).getSupportedQualities(DynamicRange.SDR)
        val offered = Resolution.entries.filter { it.quality in can }
        val order = offered.filter { it >= wanted }.ifEmpty { offered.takeLast(1) }
        // Best: multicam's picture straight from the camera. Else the phone's own screen is copied for it
        for ((copied, r) in listOfNotNull(false, true.takeIf { screen != null }).flatMap { c -> order.map { c to it } }) {
            p.unbindAll()
            copying?.cancel()
            try {
                camera = bindAt(p, selector, r, copied).also(::follow)
            } catch (e: IllegalArgumentException) {   // this phone can't do all three at once at this size
                Log.w(TAG, "$newLens camera at ${r.label}, screen copied: $copied: not possible", e)
                continue
            }
            if (copied) copying = owner.lifecycleScope.launch { copyScreen(mirrored = newLens == "Front") }
            lens = newLens
            resolution = r
            zoom = glassWanted?.name ?: USUAL_LENS
            if (glassWanted != null) camera?.cameraControl?.setZoomRatio(glassWanted.zoom)
            state.update {
                it.copy(lens = newLens, zoom = zoom, zooms = if (some.size > 1) some.map { l -> l.name } else emptyList(),
                    zoomRests = some.distinctBy { l -> l.id }.size > 1, resolution = r.label,
                    resolutions = offered.map { o -> o.label }, bitrateMbps = r.mbps.toDouble())
            }
            return
        }
        video = null
        state.update { it.copy(ready = false, note = "The $newLens camera can't record and send a picture at once") }
        throw PhoneError("The $newLens camera can't record and send a picture at once")
    }

    private fun bindAt(p: ProcessCameraProvider, selector: CameraSelector, r: Resolution, copied: Boolean): Camera {
        // The same shape as the recording: left alone, CameraX prefers 4:3 for these two
        val wide = AspectRatioStrategy.RATIO_16_9_FALLBACK_AUTO_STRATEGY
        val shown = if (screen == null) null else Preview.Builder().setTargetRotation(rotation)
            .setResolutionSelector(ResolutionSelector.Builder().setAspectRatioStrategy(wide).build()).build().also { it.surfaceProvider = screen }
        val recorder = Recorder.Builder()
            .setQualitySelector(QualitySelector.from(r.quality))
            .setTargetVideoEncodingBitRate(r.mbps * 1_000_000)
            .build()
        val v = VideoCapture.Builder(recorder).setTargetRotation(rotation).build()
        preview = shown
        video = v
        analysis = null
        if (copied) return p.bindToLifecycle(owner, selector, *listOfNotNull(shown, v).toTypedArray())
        val a = ImageAnalysis.Builder()
            .setResolutionSelector(ResolutionSelector.Builder().setAspectRatioStrategy(wide).setResolutionStrategy(ResolutionStrategy(
                Size(1280, 720), ResolutionStrategy.FALLBACK_RULE_CLOSEST_LOWER_THEN_HIGHER)).build())
            .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
            .setOutputImageRotationEnabled(true)     // the right way up, however the phone is held
            .setTargetRotation(rotation)
            .build()
        a.setAnalyzer(pictures) { image -> image.use(::sendPicture) }
        analysis = a
        return p.bindToLifecycle(owner, selector, *listOfNotNull(shown, v, a).toTypedArray())
    }

    /** Tells multicam whether the camera is really open: another app may have it, or it may fail. */
    private fun follow(camera: Camera) {
        opened?.removeObservers(owner)
        opened = camera.cameraInfo.cameraState.also { now ->
            now.observe(owner) { c ->
                val open = c.type == CameraState.Type.OPEN
                val why = when (c.error?.code) {
                    null -> "Opening the camera"
                    CameraState.ERROR_CAMERA_IN_USE, CameraState.ERROR_MAX_CAMERAS_IN_USE -> "Another app is using the camera"
                    CameraState.ERROR_CAMERA_DISABLED -> "The camera is turned off in the phone's settings"
                    else -> "The phone's camera had a problem (error ${c.error?.code})"
                }
                state.update { it.copy(ready = open, note = if (open) null else why) }
            }
        }
    }

    /** The phone may have been turned. A recording keeps the way up it started with. */
    fun turned() {
        if (take != null) return
        rotation = facing()
        preview?.targetRotation = rotation
        video?.targetRotation = rotation
        analysis?.targetRotation = rotation
    }

    /** The app left the screen, and Android closes the camera. [follow] says when it's open again. */
    fun offScreen() = state.update { it.copy(ready = false, note = "Multicam Phone isn't open on the phone's screen") }

    /** Lets the camera go, for others to use, until it is opened again. Not while it records. */
    suspend fun letGo() = command.withLock {
        if (take != null || video == null) return@withLock
        opened?.removeObservers(owner)
        copying?.cancel()
        provider?.unbindAll()
        video = null
        frames.value = null
        state.update { it.copy(ready = false, note = "Opening the camera") }
    }

    fun close() {
        copying?.cancel()
        take?.recording?.stop()
        provider?.unbindAll()
        pictures.shutdown()
    }

    // ----- the live picture ------------------------------------------------------------------
    private fun sendPicture(image: ImageProxy) {
        if (!watched()) {
            frames.value = null
            return
        }
        val preset = state.value.preview
        val now = System.nanoTime()
        if (now < nextAt) return
        // From when the last was due, not from now, or the camera's own timing would lower the rate
        val gap = 1_000_000_000L / preset.fps
        nextAt = if (now - nextAt > gap) now + gap / 2 else nextAt + gap

        val (y, u, v) = image.planes.map { Plane(it.buffer, it.rowStride, it.pixelStride) }
        val nv21 = toNv21(y, u, v, image.width, image.height, preset.half)
        val jpeg = ByteArrayOutputStream(128 * 1024)
        YuvImage(nv21.bytes, ImageFormat.NV21, nv21.width, nv21.height, null)
            .compressToJpeg(Rect(0, 0, nv21.width, nv21.height), preset.jpegQuality, jpeg)
        sent(jpeg, nv21.width, nv21.height)
    }

    private fun sent(jpeg: ByteArrayOutputStream, width: Int, height: Int) {
        frames.value = Frame(++seq, jpeg.toByteArray())
        if (state.value.width != width || state.value.height != height) {
            state.update { it.copy(width = width, height = height) }
        }
    }

    /**
     * For a camera that can't give a third picture: copies the one on the phone's screen (only the camera's,
     * not the prompt or buttons over it). The front camera's is mirrored there, so it's turned back.
     */
    private suspend fun copyScreen(mirrored: Boolean) {
        while (true) {
            val preset = state.value.preview
            delay(1000L / preset.fps)
            if (!watched()) {
                frames.value = null
                continue
            }
            val shown = grab() ?: continue
            withContext(sending) {
                val upright = shown.height > shown.width
                val (w, h) = fitted(shown.width, shown.height, if (upright) 9 else 16, if (upright) 16 else 9)
                val scale = (if (preset.half) 640f else 1280f) / maxOf(w, h)
                val turn = Matrix().apply { setScale(if (mirrored) -scale else scale, scale) }
                val picture = Bitmap.createBitmap(shown, (shown.width - w) / 2, (shown.height - h) / 2, w, h, turn, true)
                val jpeg = ByteArrayOutputStream(128 * 1024)
                picture.compress(Bitmap.CompressFormat.JPEG, preset.jpegQuality, jpeg)
                sent(jpeg, picture.width, picture.height)
            }
        }
    }

    // ----- commands, from multicam or the phone's own buttons -------------------------------------
    override suspend fun setRecording(on: Boolean): Unit = withContext(Dispatchers.Main) {
        command.withLock {
            try {
                if (on) startTake() else stopTake()
            } catch (_: TimeoutCancellationException) {
                throw PhoneError(if (on) "The phone didn't start recording" else "The phone is still saving the file")
            }
        }
    }

    @SuppressLint("MissingPermission")   // hasMicrophone() is the check
    private suspend fun startTake() {
        if (take != null) return
        val v = video
        if (v == null || !state.value.ready) throw PhoneError(state.value.note ?: "The camera isn't open on the phone")
        val stamp = SimpleDateFormat("yyyyMMdd-HHmmss", Locale.UK).format(Date())
        val name = state.value.name.replace(Regex("[^\\w-]+"), "-")
        val here = keep?.let { (folder, _) -> folder.mkdirs(); File(folder, "${name}_$stamp.mp4") }
        val file = ContentValues().apply {
            put(MediaStore.MediaColumns.DISPLAY_NAME, "${name}_$stamp.mp4")
            put(MediaStore.MediaColumns.MIME_TYPE, "video/mp4")
            put(MediaStore.MediaColumns.RELATIVE_PATH, CLIPS_FOLDER)
        }
        val to = MediaStoreOutputOptions.Builder(context.contentResolver, MediaStore.Video.Media.EXTERNAL_CONTENT_URI)
            .setContentValues(file).build()
        val started = CompletableDeferred<Unit>()
        val saved = CompletableDeferred<Unit>()
        turned()    // Android may not have said yet that it was
        Log.i(TAG, "Recording with the screen turned ${rotation * 90} degrees")
        val pending = if (here != null) v.output.prepareRecording(context, FileOutputOptions.Builder(here).build()) else v.output.prepareRecording(context, to)
        if (hasMicrophone()) pending.withAudioEnabled()
        val recording = pending.start(ContextCompat.getMainExecutor(context)) { event ->
            when (event) {
                is VideoRecordEvent.Start -> {
                    startedAt = System.currentTimeMillis()
                    state.update { it.copy(recording = true) }
                    started.complete(Unit)
                }
                is VideoRecordEvent.Finalize -> finished(event, here, started, saved)
            }
        }
        take = Take(recording, started, saved)
        try {
            withTimeout(ANSWER_MS) { started.await() }
        } catch (e: TimeoutCancellationException) {
            recording.stop()   // or it could begin later, with nobody expecting it
            throw e
        }
    }

    private fun finished(event: VideoRecordEvent.Finalize, here: File?, started: CompletableDeferred<Unit>, saved: CompletableDeferred<Unit>) {
        take = null
        state.update { it.copy(recording = false) }
        turned()
        if (here != null && here.length() > 0) keep?.second?.invoke(here)
        lastClip = event.outputResults.outputUri.takeIf { it != Uri.EMPTY && here == null }
        lastClip?.let { Outbox.started(context, ContentUris.parseId(it), startedAt) }
        val problem = when (event.error) {
            VideoRecordEvent.Finalize.ERROR_NONE,
            VideoRecordEvent.Finalize.ERROR_SOURCE_INACTIVE -> null    // the app left the screen: the file is fine
            VideoRecordEvent.Finalize.ERROR_INSUFFICIENT_STORAGE -> "The phone's storage is full"
            else -> "The phone's recording failed (error ${event.error})"
        }
        if (problem != null) Log.e(TAG, problem, event.cause)
        started.completeExceptionally(PhoneError(problem ?: "The recording stopped before it began"))
        if (problem == null) saved.complete(Unit) else saved.completeExceptionally(PhoneError(problem))
    }

    private suspend fun stopTake() {
        val t = take ?: return
        t.recording.stop()
        withTimeout(ANSWER_MS) { t.saved.await() }
    }

    override suspend fun setSetting(key: String, value: String): String? = withContext(Dispatchers.Main) {
        if (key == KEY_PREVIEW) {
            val preset = PreviewPreset.of(value)
            state.update { it.copy(preview = preset) }
            return@withContext null
        }
        command.withLock {
            if (key == KEY_ZOOM && !state.value.zoomRests) {        // the same camera, also while it records
                val to = lensOf(lens, value)?.takeIf { it.name == value } ?: throw PhoneError("This camera has no such lens")
                (camera ?: throw PhoneError("The camera isn't open on the phone")).cameraControl.setZoomRatio(to.zoom)
                zoom = value
                state.update { it.copy(zoom = value) }
                return@withLock null
            }
            if (take != null) throw PhoneError("Stop recording first")
            when (key) {
                KEY_LENS -> {
                    if (value !in state.value.lenses) throw PhoneError("This phone has no $value camera")
                    val before = resolution
                    bind(value, USUAL_LENS, before)
                    if (resolution != before) "This camera records up to ${resolution.label}" else null
                }
                KEY_ZOOM -> {
                    if (value !in state.value.zooms) throw PhoneError("This camera has no such lens")
                    val before = resolution
                    bind(lens, value, before)
                    if (resolution != before) "This lens records up to ${resolution.label}" else null
                }
                KEY_RESOLUTION -> {
                    val wanted = Resolution.entries.firstOrNull { it.label == value }
                        ?: throw PhoneError("The phone can't record $value")
                    bind(lens, zoom, wanted)
                    if (resolution != wanted) "This phone can't do $value with a live picture, so it's on ${resolution.label}" else null
                }
                else -> throw PhoneError("The phone has no setting called $key")
            }
        }
    }
}

/** The largest size of shape [across]:[down] inside [width] x [height]: the picture without its black bars. */
private fun fitted(width: Int, height: Int, across: Int, down: Int): Pair<Int, Int> =
    if (width * down > height * across) height * across / down to height else width to width * down / across
