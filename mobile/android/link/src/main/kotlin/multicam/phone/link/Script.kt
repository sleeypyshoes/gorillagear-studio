package multicam.phone.link

/** Where a word is in [Script.text]. */
class Span(val start: Int, val end: Int)

/** The script as the prompter's screens show it: plain text, and where each of its numbered words is. */
class Script(val text: String, val words: List<Span?>, val headings: List<Span>) {
    /** Word [index], or the nearest numbered one before it, or the first: null only for an empty script. */
    fun word(index: Int): Span? =
        words.take(index.coerceAtLeast(0) + 1).lastOrNull { it != null } ?: words.firstOrNull { it != null }

    companion object {
        val EMPTY = Script("", emptyList(), emptyList())
    }
}

private val TOKEN = Regex("<[^>]*>|[^<]+")
private val WORD_INDEX = Regex("data-word-index=\"(\\d+)\"")
private val ENTITY = Regex("&(#x[0-9a-fA-F]+|#\\d+|\\w+);")
private val HEADING = Regex("h[1-6]")
private val BLOCKS = setOf("p", "li", "ul", "ol", "blockquote", "pre", "div", "table", "tr", "hr")
private val ENTITIES = mapOf("amp" to "&", "lt" to "<", "gt" to ">", "quot" to "\"", "apos" to "'", "nbsp" to " ")

/**
 * Reads the prompter's own HTML (`scriptHtml`: its server's render_script_with_word_indices), where every
 * word is in `<span class="word" data-word-index="12">`. The numbers are what its `position` counts in, so
 * they are kept, and nothing is worked out again here.
 */
fun parseScript(html: String): Script {
    val text = StringBuilder()
    val words = ArrayList<Span?>()
    val headings = ArrayList<Span>()
    var index = -1            // of the word being read
    var wordAt = 0
    var headingAt = 0
    var gap = ""              // owed before the next text, so there is none at the very start or end

    fun breakLine(kind: String) {
        if (kind.length > gap.count { it == '\n' }) gap = kind
    }

    for (match in TOKEN.findAll(html)) {
        val token = match.value
        if (token[0] != '<') {
            val said = decode(token)
            if (said.isBlank()) {
                if (gap.isEmpty()) gap = " "
                continue
            }
            if (said[0].isWhitespace() && gap.isEmpty()) gap = " "
            if (text.isNotEmpty()) text.append(gap)
            gap = if (said.last().isWhitespace()) " " else ""
            wordAt = text.length
            text.append(said.trim().replace(Regex("\\s+"), " "))
            if (index >= 0) {
                while (words.size <= index) words.add(null)
                words[index] = Span(wordAt, text.length)
            }
            continue
        }
        val closing = token.startsWith("</")
        val tag = token.trim('<', '>', '/').substringBefore(' ').lowercase()
        when {
            tag == "span" -> index = if (closing) -1 else WORD_INDEX.find(token)?.groupValues?.get(1)?.toInt() ?: -1
            tag == "br" -> breakLine("\n")
            tag.matches(HEADING) -> {
                if (closing) headings.add(Span(headingAt, text.length))
                breakLine("\n\n")
                // Where its first letter will be, past the gap still owed
                if (!closing) headingAt = if (text.isEmpty()) 0 else text.length + gap.length
            }
            tag == "li" -> breakLine("\n")
            tag in BLOCKS -> breakLine("\n\n")
        }
    }
    return Script(text.toString(), words, headings.filter { it.end > it.start })
}

private fun decode(text: String): String = ENTITY.replace(text) { m ->
    val name = m.groupValues[1]
    val code = when {
        name.startsWith("#x") -> name.drop(2).toIntOrNull(16)
        name.startsWith("#") -> name.drop(1).toIntOrNull()
        else -> null
    }
    when {
        code != null && Character.isValidCodePoint(code) -> String(Character.toChars(code))
        else -> ENTITIES[name] ?: m.value
    }
}
