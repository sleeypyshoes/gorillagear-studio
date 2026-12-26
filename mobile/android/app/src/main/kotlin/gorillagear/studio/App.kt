package gorillagear.studio

import android.app.Application
import java.security.SecureRandom
import kotlinx.coroutines.flow.MutableStateFlow

/** What the service is doing, for the screen to show. */
sealed interface State {
    data object Off : State
    data class Unpacking(val percent: Int) : State
    data object Starting : State
    data object On : State
    data class Failed(val why: String) : State
}

class App : Application() {
    /**
     * What this app's own programs and pages show each other. They answer on this phone's own address, which every app on it can
     * reach, and without the key they answer nobody there. See internal/suite/door.go.
     */
    val key: String = ByteArray(32).also { SecureRandom().nextBytes(it) }.joinToString("") { "%02x".format(it) }

    val state = MutableStateFlow<State>(State.Off)
}
