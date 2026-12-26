package gorillagear.studio

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.pm.PackageManager
import android.media.AudioAttributes
import android.media.AudioDeviceInfo
import android.media.AudioFormat
import android.media.AudioManager
import android.media.AudioRecord
import android.media.AudioTrack
import android.media.MediaRecorder
import android.net.LocalServerSocket
import android.net.LocalSocket
import android.os.Process
import java.io.IOException
import java.io.InputStream
import org.json.JSONArray
import org.json.JSONObject

/**
 * The microphones and the speaker, for PiPrompter: Android gives them to the app itself and to no program it starts. The other end
 * is runtime/sounddevice.py, which says how they talk. A caller that isn't this app is hung up on.
 */
class SoundDoor(private val context: Context, private val name: String) {
    private val audio = context.getSystemService(AudioManager::class.java)
    private var door: LocalServerSocket? = null

    fun open() {
        val door = LocalServerSocket(name).also { door = it }
        Thread({
            try {
                while (true) {
                    val caller = door.accept()
                    if (caller.peerCredentials.uid != Process.myUid()) caller.close()
                    else Thread({ caller.use(::answer) }, "sound").start()
                }
            } catch (_: IOException) {
                // closed
            }
        }, "sound door").start()
    }

    fun close() {
        // Closing alone leaves accept() waiting
        runCatching { door?.fileDescriptor?.let { android.system.Os.shutdown(it, android.system.OsConstants.SHUT_RDWR) } }
        runCatching { door?.close() }
    }

    private fun answer(caller: LocalSocket) {
        try {
            val asked = JSONObject(line(caller.inputStream))
            when (asked.getString("do")) {
                "list" -> say(caller, JSONObject().put("devices", devices()))
                "listen" -> listen(caller, asked)
                "play" -> play(caller, asked)
            }
        } catch (e: IOException) {
            // The app at the other end has gone
        } catch (e: Exception) {
            runCatching { say(caller, JSONObject().put("error", e.message ?: "The phone's sound can't be used")) }
        }
    }

    private fun line(from: InputStream): String {
        val text = StringBuilder()
        while (text.length < 4096) {
            val c = from.read()
            if (c < 0) throw IOException("gone")
            if (c == '\n'.code) break
            text.append(c.toChar())
        }
        return text.toString()
    }

    private fun say(to: LocalSocket, what: JSONObject) = to.outputStream.run { write((what.toString() + "\n").toByteArray()); flush() }

    // ------------------------------------------------------------------------------------------------- what there is

    private val microphones
        get() = audio.getDevices(AudioManager.GET_DEVICES_INPUTS).filter { it.type in KINDS }
            .distinctBy { it.type to it.productName }
            .sortedByDescending { it.type != AudioDeviceInfo.TYPE_BUILTIN_MIC }     // one that was plugged in is meant to be used

    private fun title(d: AudioDeviceInfo) = when (d.type) {
        AudioDeviceInfo.TYPE_BUILTIN_MIC -> "This phone's microphone"
        AudioDeviceInfo.TYPE_WIRED_HEADSET -> "Headset microphone"
        else -> d.productName.toString().ifBlank { "Microphone" }
    }

    private fun devices(): JSONArray {
        val list = JSONArray()
        for (d in microphones) {
            val channels = d.channelCounts.maxOrNull()?.coerceIn(1, 2) ?: 1
            list.put(JSONObject().put("name", title(d)).put("id", d.id).put("in", channels).put("out", 0).put("rate", 48000))
        }
        return list.put(JSONObject().put("name", "Speaker or headphones").put("id", 0).put("in", 0).put("out", 2).put("rate", 48000))
    }

    // ------------------------------------------------------------------------------------------------------ listening

    @SuppressLint("MissingPermission")
    private fun listen(caller: LocalSocket, asked: JSONObject) {
        if (context.checkSelfPermission(Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
            throw IllegalStateException("Studio isn't allowed to use the microphone. Allow it in the phone's settings, under Apps")
        }
        val rate = asked.getInt("rate")
        val channels = asked.getInt("channels")
        val block = asked.getInt("block") * channels * 2
        val shape = AudioFormat.Builder().setEncoding(AudioFormat.ENCODING_PCM_16BIT).setSampleRate(rate)
            .setChannelMask(if (channels == 2) AudioFormat.CHANNEL_IN_STEREO else AudioFormat.CHANNEL_IN_MONO).build()
        val least = AudioRecord.getMinBufferSize(rate, shape.channelMask, shape.encoding)
        if (least <= 0) throw IllegalArgumentException("Invalid sample rate")
        // VOICE_RECOGNITION: the sound as it is, without the phone's own noise reduction and level control
        val recorder = AudioRecord.Builder().setAudioSource(MediaRecorder.AudioSource.VOICE_RECOGNITION).setAudioFormat(shape)
            .setBufferSizeInBytes(maxOf(least * 2, block * 4)).build()
        try {
            if (recorder.state != AudioRecord.STATE_INITIALIZED) throw IllegalStateException("The microphone couldn't be opened")
            microphones.firstOrNull { it.id == asked.optInt("device") }?.let(recorder::setPreferredDevice)
            say(caller, JSONObject().put("ok", true).put("latency", least / 2.0 / channels / rate))
            line(caller.inputStream)        // "go"
            recorder.startRecording()
            if (recorder.recordingState != AudioRecord.RECORDSTATE_RECORDING) return
            val out = caller.outputStream
            val piece = ByteArray(minOf(block, rate / 50 * channels * 2))     // 20 ms at most, so nothing waits long
            while (true) {
                val got = recorder.read(piece, 0, piece.size)
                if (got <= 0) return
                out.write(piece, 0, got)
            }
        } finally {
            recorder.release()
        }
    }

    // -------------------------------------------------------------------------------------------------------- playing

    private fun play(caller: LocalSocket, asked: JSONObject) {
        val rate = asked.getInt("rate")
        val channels = asked.getInt("channels")
        val shape = AudioFormat.Builder().setEncoding(AudioFormat.ENCODING_PCM_16BIT).setSampleRate(rate)
            .setChannelMask(if (channels == 2) AudioFormat.CHANNEL_OUT_STEREO else AudioFormat.CHANNEL_OUT_MONO).build()
        val frame = channels * 2
        val least = AudioTrack.getMinBufferSize(rate, shape.channelMask, shape.encoding)
        val track = AudioTrack.Builder().setAudioFormat(shape)
            .setAudioAttributes(AudioAttributes.Builder().setUsage(AudioAttributes.USAGE_MEDIA).setContentType(AudioAttributes.CONTENT_TYPE_SPEECH).build())
            .setBufferSizeInBytes(maxOf(least, (rate * asked.optDouble("latency", 0.1)).toInt() * frame)).build()
        try {
            say(caller, JSONObject().put("ok", true))
            val from = caller.inputStream
            val piece = ByteArray(rate / 50 * frame)
            var kept = 0            // part of a sample, waiting for the rest
            var frames = 0L
            track.play()
            while (true) {
                val got = from.read(piece, kept, piece.size - kept)
                if (got < 0) break
                val whole = (kept + got) / frame * frame
                track.write(piece, 0, whole)
                frames += whole / frame
                kept += got - whole
                piece.copyInto(piece, 0, whole, whole + kept)
            }
            track.stop()            // plays what it still has
            val until = System.nanoTime() + 3_000_000_000
            while (track.playbackHeadPosition < frames && System.nanoTime() < until) Thread.sleep(10)
        } finally {
            track.release()
        }
    }

    private companion object {
        val KINDS = setOf(
            AudioDeviceInfo.TYPE_BUILTIN_MIC, AudioDeviceInfo.TYPE_WIRED_HEADSET, AudioDeviceInfo.TYPE_USB_DEVICE,
            AudioDeviceInfo.TYPE_USB_HEADSET, AudioDeviceInfo.TYPE_USB_ACCESSORY, AudioDeviceInfo.TYPE_LINE_ANALOG,
        )
    }
}
