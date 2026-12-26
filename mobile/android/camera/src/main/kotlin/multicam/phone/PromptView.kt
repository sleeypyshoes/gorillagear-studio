package multicam.phone

import android.content.Context
import android.graphics.Canvas
import android.graphics.Typeface
import android.graphics.text.LineBreaker
import android.text.SpannableString
import android.text.Spanned
import android.text.StaticLayout
import android.text.TextPaint
import android.text.style.StyleSpan
import android.util.AttributeSet
import android.view.View
import multicam.phone.link.PromptState
import multicam.phone.link.Script
import kotlin.math.abs
import kotlin.math.exp

private const val WHITE = 0xFFFFFFFF.toInt()
private const val READ = 0xFF7A7A7A.toInt()
private const val NOW = 0xFFFFD54A.toInt()
private const val EASE_MS = 100f      // as the prompter's own screen moves

/**
 * The script, moving so the line being read stays at [eyeLine], close to the front camera. Never mirrored:
 * this is read straight off the phone, not through glass.
 */
class PromptView @JvmOverloads constructor(context: Context, attrs: AttributeSet? = null) : View(context, attrs) {
    /** Where the line being read sits, from the top (0) to the bottom (1). */
    var eyeLine = 0.2f
        set(value) {
            field = value
            aim(snap = true)
        }

    var textSizeSp = 32f
        set(value) {
            field = value
            lay()
        }

    private val paint = TextPaint(TextPaint.ANTI_ALIAS_FLAG)
    private var script = Script.EMPTY
    private var word = 0
    private var layout: StaticLayout? = null
    private var y = 0f
    private var target = 0f
    private var lastFrame = 0L

    fun show(state: PromptState) {
        val other = state.script !== script
        if (!other && state.word == word) return
        script = state.script
        word = state.word
        if (other) lay() else aim(snap = false)
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) = lay()

    private fun lay() {
        val wide = width - paddingLeft - paddingRight
        paint.textSize = textSizeSp * resources.displayMetrics.density    // chosen on screen, so not scaled again
        layout = if (wide <= 0 || script.text.isEmpty()) null else {
            val text = SpannableString(script.text)
            for (h in script.headings) text.setSpan(StyleSpan(Typeface.BOLD), h.start, h.end, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            StaticLayout.Builder.obtain(text, 0, text.length, paint, wide)
                .setLineSpacing(0f, 1.2f)
                .setBreakStrategy(LineBreaker.BREAK_STRATEGY_SIMPLE)
                .build()
        }
        aim(snap = true)
    }

    private fun aim(snap: Boolean) {
        val l = layout
        val at = script.word(word)
        if (l != null && at != null) {
            val line = l.getLineForOffset(at.start)
            target = height * eyeLine - (l.getLineTop(line) + l.getLineBottom(line)) / 2f
            if (snap || abs(target - y) > height * 1.5f) y = target    // a jump, not a race through the script
        }
        lastFrame = 0
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val l = layout ?: return
        val now = System.nanoTime()
        if (y != target) {
            val ms = if (lastFrame == 0L) 16f else ((now - lastFrame) / 1e6f).coerceAtMost(100f)
            y += (target - y) * (1 - exp(-ms / EASE_MS))
            if (abs(target - y) < 0.5f) y = target
            lastFrame = now
            postInvalidateOnAnimation()
        }
        canvas.clipRect(0, 0, width, height)
        canvas.translate(paddingLeft.toFloat(), y)
        val at = script.word(word)
        if (at == null) {
            draw(l, canvas, WHITE, 0f, 0f, l.width.toFloat(), l.height.toFloat())
            return
        }
        // The same text three times, each seen only where its colour belongs: no span moves as the reader does
        val line = l.getLineForOffset(at.start)
        val top = l.getLineTop(line).toFloat()
        val bottom = l.getLineBottom(line).toFloat()
        val from = l.getPrimaryHorizontal(at.start)
        val to = if (l.getLineForOffset(at.end) == line) l.getPrimaryHorizontal(at.end) else l.width.toFloat()
        val wide = l.width.toFloat()
        draw(l, canvas, READ, 0f, 0f, wide, top)
        draw(l, canvas, READ, 0f, top, from, bottom)
        draw(l, canvas, NOW, from, top, to, bottom)
        draw(l, canvas, WHITE, to, top, wide, bottom)
        draw(l, canvas, WHITE, 0f, bottom, wide, l.height.toFloat())
    }

    private fun draw(l: StaticLayout, canvas: Canvas, colour: Int, left: Float, top: Float, right: Float, bottom: Float) {
        val saved = canvas.save()
        if (canvas.clipRect(left, top, right, bottom)) {
            paint.color = colour
            l.draw(canvas)
        }
        canvas.restoreToCount(saved)
    }
}
