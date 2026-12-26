package gorillagear.studio

import android.content.Context
import android.os.Build
import android.system.Os
import java.io.File
import java.io.IOException
import java.util.zip.ZipInputStream
import org.json.JSONArray
import org.json.JSONObject

/**
 * Where everything Studio runs is on this phone, and how each program is started. build_runtime.py makes what is unpacked here.
 *
 * Android runs only programs that came inside the app, from the folder it keeps libraries in, where each is called
 * lib<name>_run.so. `bin` holds links to them under their usual names, so that an app that looks for ffmpeg finds it.
 */
class Runtime(private val context: Context) {
    private val libs = context.applicationInfo.nativeLibraryDir
    private val version = context.assets.open("runtime.version").reader().use { it.readText().trim() }
    private val home = File(context.filesDir, "home")
    private val root = File(context.filesDir, "runtime-$version")
    private val bin = File(context.filesDir, "bin")
    private val studio = File(home, ".local/share/gorillagear/studio")

    /** Only this app can use it: the kernel says who is at the other end (SoundDoor.kt). */
    val soundDoor = "${context.packageName}.sound"

    val ready get() = File(root, ".done").exists()

    /** Unpacks it, once for each version. The person's own things are in `home`, and are never touched. */
    fun prepare(progress: (Int) -> Unit = {}) {
        if (!ready) unpack(progress)
        context.filesDir.listFiles { f -> f.name.startsWith("runtime-") && f != root }?.forEach { it.deleteRecursively() }
        bin.mkdirs()
        for ((name, file) in PROGRAMS) {
            // Made again each time: an update moves the libraries' folder
            val link = File(bin, name)
            link.delete()
            Os.symlink("$libs/lib${file}_run.so", link.path)
        }
        for (folder in listOf("tmp", "Videos/Shoots")) File(home, folder).mkdirs()
        tellAboutAnySync()
    }

    private fun unpack(progress: (Int) -> Unit) {
        val part = File(context.filesDir, "unpacking").apply { deleteRecursively(); mkdirs() }
        val inside = part.canonicalPath + File.separator
        val size = context.assets.openFd("runtime.zip").use { it.length }
        var done = 0L
        ZipInputStream(context.assets.open("runtime.zip").buffered(1 shl 16)).use { zip ->
            while (true) {
                val entry = zip.nextEntry ?: break
                val to = File(part, entry.name)
                if (!to.canonicalPath.startsWith(inside)) throw IOException("${entry.name} is outside its folder")
                to.parentFile?.mkdirs()
                to.outputStream().use { zip.copyTo(it) }
                zip.closeEntry()
                done += entry.compressedSize.coerceAtLeast(0)
                progress((done * 100 / size).toInt().coerceAtMost(100))
            }
        }
        File(part, ".done").createNewFile()
        root.deleteRecursively()
        if (!part.renameTo(root)) throw IOException("There is no room to unpack Studio")
    }

    /** AnySync has no window here, so nothing opens it: Studio and PiPrompter start it for a shoot. This is how they find it. */
    private fun tellAboutAnySync() {
        val manifest = JSONObject(File(root, "anysync/suite-app.json").readText())
        manifest.put("runs_on", JSONArray(listOf("android")))
        manifest.put("version", JSONObject(File(root, "anysync/package.json").readText()).getString("version"))
        manifest.put("installed_at", java.time.OffsetDateTime.now().toString())
        manifest.put("launch", JSONArray(listOf(File(bin, "node").path, File(root, "anysync/src/cli.js").path)))
        manifest.remove("window")
        val note = File(studio, "apps/anysync.json")
        note.parentFile?.mkdirs()
        val part = File(note.path + ".new")
        part.writeText(manifest.toString(2))
        part.renameTo(note)
    }

    private fun environment() = mapOf(
        "HOME" to home.path,
        "TMPDIR" to File(home, "tmp").path,
        "PATH" to "${bin.path}:/system/bin",
        "LD_LIBRARY_PATH" to libs,
        "LANG" to "en_GB.UTF-8",
        "PYTHONHOME" to File(root, "python").path,
        "PYTHONUNBUFFERED" to "1",
        "GORILLAGEAR_STUDIO_DIR" to studio.path,
        "GORILLAGEAR_LIBS" to libs,
        "GORILLAGEAR_VOSK" to "$libs/libvosk.so",
        "GORILLAGEAR_SOUND" to soundDoor,
        "GORILLAGEAR_PHONE" to listOf(Build.MANUFACTURER, Build.MODEL).joinToString(" "),
        "AUTOCUE_MODELS" to File(root, "models").path,
        "PIPROMPTER_HOME" to File(home, "PiPrompter").path,
    )

    /** The apps Studio is made of, in the order they start. */
    val apps: List<Program>
        get() {
            val python = File(bin, "python3").path
            val name = Build.MODEL.lowercase().replace(Regex("[^a-z0-9]+"), "-").trim('-').ifEmpty { "phone" }
            return listOf(
                Program("studio", listOf(File(bin, "gorillagear-studio").path, "-service", "-installed", "-kind", "android", "-machine", name), home),
                Program("piprompter", listOf(python, File(root, "python/lib/python3.14/site-packages/phone.py").path, "piprompter", File(root, "piprompter").path), home),
                Program("multicam", listOf(python, File(root, "python/lib/python3.14/site-packages/phone.py").path, "multicam", File(root, "multicam").path), home),
            )
        }

    fun start(program: Program): Process {
        val log = File(home, "logs/${program.name}.log")
        log.parentFile?.mkdirs()
        if (log.length() > LOG_MOST) log.renameTo(File(log.path + ".before"))
        return ProcessBuilder(program.command).directory(program.folder).redirectErrorStream(true)
            .redirectOutput(ProcessBuilder.Redirect.appendTo(log))
            .apply { environment().run { clear(); putAll(System.getenv().filterKeys { it.startsWith("ANDROID_") }); putAll(this@Runtime.environment()) } }
            .start()
    }

    /** The last thing a program said, for when it stops. */
    fun lastWords(program: Program) =
        runCatching { File(home, "logs/${program.name}.log").readLines().lastOrNull { it.isNotBlank() } }.getOrNull().orEmpty()

    private companion object {
        const val LOG_MOST = 5_000_000L
        val PROGRAMS = mapOf("gorillagear-studio" to "studio", "python3" to "python", "node" to "node", "ffmpeg" to "ffmpeg", "ffprobe" to "ffprobe")
    }
}

data class Program(val name: String, val command: List<String>, val folder: File)
