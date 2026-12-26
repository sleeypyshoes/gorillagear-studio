package multicam.phone

import android.content.Context

/** In the order of the names in R.array.cam_themes, which are also what is saved. */
val THEMES = listOf(R.style.CamApp_Midnight, R.style.CamApp_Purple, R.style.CamApp_Dark, R.style.CamApp_Blue, R.style.CamApp_Light)

fun Context.settings() = getSharedPreferences("settings", Context.MODE_PRIVATE)!!

/** Which of [THEMES] was chosen. */
fun Context.chosenTheme() = resources.getStringArray(R.array.cam_themes).indexOf(settings().getString("theme", null)).coerceAtLeast(0)
