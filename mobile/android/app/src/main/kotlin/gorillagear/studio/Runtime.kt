package gorillagear.studio

import android.content.Context
import android.os.Build
import android.system.Os
import java.io.File
import java.io.IOException
import java.net.InetSocketAddress
import java.net.ServerSocket
import java.util.zip.ZipInputStream
import multicam.phone.lensesHere
import org.json.JSONArray
import org.json.JSONObject

/**
 * Where everything Studio runs is on this phone, and how each program is started. build_runtime.py makes what is unpacked here.
 *
 * Android runs only programs that came inside the app, from the folder it keeps libraries in, where each is called
 * lib<name>_run.so. `bin` holds links to them under their usual names, so that an app that looks for ffmpeg finds it.
 */
class Runtime(private val context: Context, private val key: String) {
    private val libs = context.applicationInfo.nativeLibraryDir
    private val version = context.assets.open("runtime.version").reader().use { it.readText().trim() }
    private val home = File(context.filesDir, "home")
    private val root = File(context.filesDir, "runtime-$version")
    private val bin = File(context.filesDir, "bin")
    private val studio = File(home, ".local/share/gorillagear/studio")

    /** Only this app can use it: the kernel says who is at the other end (SoundDoor.kt). */
    val soundDoor = "${context.packageName}.sound"

    /** What came with the app, for Studio to say so: then none of it offers to update itself. */
    private val parts = File(context.filesDir, "parts")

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
        tellAboutApps()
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

    /**
     * The notes Studio goes by. PiPrompter and Multicam are kept running, so there is nothing for it to start. AnySync isn't:
     * Studio and PiPrompter start it for a shoot, and Studio for its section.
     */
    private fun tellAboutApps() {
        note("piprompter/autocue/suite-app.json", emptyList())
        note("multicam/multicam/suite-app.json", emptyList())
        note("anysync/suite-app.json", listOf(File(bin, "node").path, File(root, "anysync/src/cli.js").path))
    }

    private fun note(from: String, launch: List<String>) {
        val manifest = JSONObject(File(root, from).readText())
        manifest.put("runs_on", JSONArray(listOf("android")))
        manifest.put("installed_at", java.time.OffsetDateTime.now().toString())
        manifest.put("launch", JSONArray(launch))
        for (folder in listOf(File(studio, "apps"), parts)) {
            folder.mkdirs()
            val note = File(folder, "${manifest.getString("id")}.json")
            val part = File(note.path + ".new")
            part.writeText(manifest.toString(2))
            part.renameTo(note)
        }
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
        "GORILLAGEAR_PARTS" to parts.path,
        "GORILLAGEAR_LIBS" to libs,
        "GORILLAGEAR_VOSK" to "$libs/libvosk.so",
        "GORILLAGEAR_SOUND" to soundDoor,
        "GORILLAGEAR_PHONE" to listOf(Build.MANUFACTURER, Build.MODEL).joinToString(" "),
        "GORILLAGEAR_DOOR_KEY" to key,
        "GORILLAGEAR_DEVICE" to device(context),
        "GORILLAGEAR_OWN_CAMERA" to "127.0.0.1:${OwnCamera.PORT}",
        "GORILLAGEAR_OWN_LENSES" to JSONObject(lensesHere(context).mapValues { (_, some) -> JSONArray(some.map { it.name }.takeIf { it.size > 1 }.orEmpty()) }).toString(),
        "GORILLAGEAR_OWN_CLIPS" to OwnCamera.clips(context).path,
        "NODE_OPTIONS" to "--require=${File(root, "door.js")}",
        "AUTOCUE_MODELS" to File(root, "models").path,
        "PIPROMPTER_HOME" to File(home, "PiPrompter").path,
    )

    /**
     * Waits until the addresses Studio uses are free, so that its pages and its key never go to another app that got there first.
     * What is left of an earlier Studio, if Android ended the app but not its programs, is ended after a while.
     */
    fun clearTheWay() {
        fun taken() = PORTS.firstOrNull { port ->
            runCatching { ServerSocket().use { it.reuseAddress = true; it.bind(InetSocketAddress("127.0.0.1", port)) } }.isFailure
        }
        for (second in 1..20) {
            if (taken() == null) return
            Thread.sleep(1000)
            if (second == 12) leftovers().forEach { android.os.Process.killProcess(it) }
        }
        taken()?.let { throw IOException(context.getString(R.string.taken, it)) }
    }

    /** This app's own programs that are running. Android shows an app no others. */
    private fun leftovers() = File("/proc").listFiles().orEmpty().mapNotNull { it.name.toIntOrNull() }.filter { pid ->
        runCatching { Os.readlink("/proc/$pid/exe") }.getOrDefault("").let { it.startsWith("$libs/") && it.endsWith("_run.so") }
    }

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
        /** Studio, PiPrompter, Multicam, and AnySync's page. */
        val PORTS = listOf(8070, 8000, 8080, 8060)
        const val LOG_MOST = 5_000_000L
        val PROGRAMS = mapOf("gorillagear-studio" to "studio", "python3" to "python", "node" to "node", "ffmpeg" to "ffmpeg", "ffprobe" to "ffprobe")
    }
}

/** What to call it: "This phone". */
fun device(context: Context) = if (context.resources.configuration.smallestScreenWidthDp >= 600) "tablet" else "phone"

data class Program(val name: String, val command: List<String>, val folder: File)
