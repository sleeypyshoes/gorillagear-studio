package multicam.phone.link

import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking

/** Follows a prompter from a computer and prints what the phone would show (see tools/check_with_prompter.py). */
object FollowPrompter {
    @JvmStatic
    fun main(args: Array<String>): Unit = runBlocking {
        val prompter = Prompter("computer", "Test computer")
        launch { prompter.follow(args[0], args.drop(1)) { System.err.println("key $it") } }
        prompter.state.collect { s ->
            val said = s.script.word(s.word)?.let { s.script.text.substring(it.start, it.end) }
            println(listOf(s.connected, s.prompting, s.listening, s.paused, s.word, said, s.script.text.length, s.asking, s.refused).joinToString("|"))
        }
    }
}
