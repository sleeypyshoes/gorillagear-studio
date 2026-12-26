package gorillagear.studio

import android.app.Application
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
    val state = MutableStateFlow<State>(State.Off)
}
