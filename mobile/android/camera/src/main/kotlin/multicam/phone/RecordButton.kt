package multicam.phone

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.util.AttributeSet
import android.view.View
import android.view.accessibility.AccessibilityNodeInfo
import android.widget.Button

/** A camera's record button: a white ring round a red disc, which becomes a square while recording. */
class RecordButton @JvmOverloads constructor(context: Context, attrs: AttributeSet? = null) : View(context, attrs) {
    var recording = false
        set(value) {
            if (field == value) return
            field = value
            contentDescription = context.getString(if (value) R.string.cam_stop else R.string.cam_record)
            ValueAnimator.ofFloat(square, if (value) 1f else 0f).apply {
                duration = 180
                addUpdateListener { square = it.animatedValue as Float; invalidate() }
            }.start()
        }

    private var square = 0f    // 0 a disc, 1 a square
    private val dp = resources.displayMetrics.density
    private val ring = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE; strokeWidth = 4 * dp }
    private val red = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = context.getColor(R.color.gg_midnight_rec) }

    init {
        isClickable = true
        isFocusable = true
        defaultFocusHighlightEnabled = false    // the ring shows it
    }

    override fun getAccessibilityClassName(): CharSequence = Button::class.java.name

    override fun onInitializeAccessibilityNodeInfo(info: AccessibilityNodeInfo) {
        super.onInitializeAccessibilityNodeInfo(info)
        info.isEnabled = isEnabled
    }

    override fun drawableStateChanged() {
        super.drawableStateChanged()
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        val x = width / 2f
        val y = height / 2f
        ring.color = context.getColor(if (isFocused) R.color.gg_midnight_focus else R.color.gg_midnight_on_rec)
        ring.alpha = if (isEnabled) 255 else 100
        red.alpha = ring.alpha
        canvas.drawCircle(x, y, minOf(x, y) - ring.strokeWidth / 2, ring)
        val half = (31 - 15 * square) * dp * if (isPressed) 0.9f else 1f
        val corner = half * (1 - square / 2)
        canvas.drawRoundRect(x - half, y - half, x + half, y + half, corner, corner, red)
    }
}
