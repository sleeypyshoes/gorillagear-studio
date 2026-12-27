package multicam.phone.link

import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import java.awt.Color
import java.awt.Font
import java.awt.image.BufferedImage
import java.io.ByteArrayOutputStream
import javax.imageio.ImageIO

/** A pretend phone with a test picture, for trying multicam and the link with no phone at hand. */
class FakePhone(name: String = "Pretend phone") : PhoneCamera {
    override val state = MutableStateFlow(PhoneState(
        name = name, model = "Pretend phone", ready = true, battery = 81, charging = false,
        freeBytes = 64_000_000_000, totalBytes = 128_000_000_000, bitrateMbps = 20.0, width = 1280, height = 720,
        lens = "Back", lenses = listOf("Back", "Front"), zooms = listOf("0.5×", "1×", "3×"), resolution = "1080p", resolutions = listOf("4K", "1080p", "720p"),
    ))
    override val frames = MutableStateFlow<Frame?>(null)
    private var seq = 0L

    override suspend fun setRecording(on: Boolean) {
        if (!state.value.ready) throw PhoneError("The camera isn't open on the phone")
        delay(150)   // about what a real phone takes
        state.update { it.copy(recording = on) }
    }

    override suspend fun setSetting(key: String, value: String): String? {
        when (key) {
            KEY_PREVIEW -> PreviewPreset.of(value).let { p -> state.update { it.copy(preview = p) } }
            KEY_LENS -> state.update { it.copy(lens = value, zoom = USUAL_LENS, zooms = if (value == "Back") listOf("0.5×", "1×", "3×") else emptyList()) }
            KEY_ZOOM -> state.update { it.copy(zoom = value) }
            KEY_RESOLUTION -> {
                if (state.value.recording) throw PhoneError("Stop recording to change the resolution")
                state.update { it.copy(resolution = value) }
            }
            else -> throw PhoneError("The phone has no setting called $key")
        }
        return null
    }

    fun nextPicture() {
        val preset = state.value.preview
        val (w, h) = if (preset.half) 640 to 360 else 1280 to 720
        val image = BufferedImage(w, h, BufferedImage.TYPE_INT_RGB)
        with(image.createGraphics()) {
            color = Color(0x20, 0x50, 0x70)
            fillRect(0, 0, w, h)
            color = Color.ORANGE
            fillRect((seq * 8 % w).toInt(), h / 2, w / 10, h / 10)
            color = Color.WHITE
            font = Font(Font.SANS_SERIF, Font.BOLD, h / 10)
            drawString("${state.value.lens} $seq", w / 20, h / 5)
            dispose()
        }
        val out = ByteArrayOutputStream()
        ImageIO.write(image, "jpg", out)
        frames.value = Frame(++seq, out.toByteArray())
    }
}

fun main(args: Array<String>) = runBlocking {
    val port = args.firstOrNull()?.toInt() ?: DEFAULT_PORT
    val phone = FakePhone()
    RelayServer(phone, "0.1.0", port).start()
    println("Pretend phone on port $port")
    launch {
        while (true) {
            phone.nextPicture()
            delay(1000L / phone.state.value.preview.fps)
        }
    }
    Unit
}
