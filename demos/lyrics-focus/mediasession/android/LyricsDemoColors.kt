package dev.mygo

import android.os.Build
import android.content.res.Configuration
import org.json.JSONObject

/** Public Android 12+ tonal resources generated from the user's wallpaper. */
object LyricsDemoColors {
    fun read(): JSONObject {
        val context = PluginHost.context
        val dark = context.resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES
        val out = JSONObject().put("available", Build.VERSION.SDK_INT >= 31).put("dark", dark)
        if (Build.VERSION.SDK_INT < 31) return out
        fun put(role: String, resource: Int) { out.put(role, "#%06x".format(context.getColor(resource) and 0xffffff)) }
        if (dark) {
            put("background", android.R.color.system_neutral1_900)
            put("surface", android.R.color.system_neutral1_800)
            put("container", android.R.color.system_accent1_700)
            put("text", android.R.color.system_neutral1_100)
            put("muted", android.R.color.system_neutral2_200)
            put("primary", android.R.color.system_accent1_200)
            put("onPrimary", android.R.color.system_accent1_800)
            put("green", android.R.color.system_accent2_200)
        } else {
            put("background", android.R.color.system_neutral1_10)
            put("surface", android.R.color.system_neutral1_0)
            put("container", android.R.color.system_accent1_100)
            put("text", android.R.color.system_neutral1_900)
            put("muted", android.R.color.system_neutral2_600)
            put("primary", android.R.color.system_accent1_600)
            put("onPrimary", android.R.color.system_accent1_0)
            put("green", android.R.color.system_accent2_600)
        }
        return out
    }
}
