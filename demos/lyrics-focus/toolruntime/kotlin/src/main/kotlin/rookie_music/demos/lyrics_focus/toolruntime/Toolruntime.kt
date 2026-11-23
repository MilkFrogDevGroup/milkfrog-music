package rookie_music.demos.lyrics_focus.toolruntime

import dev.mygo.PluginHost
import android.os.Build
import org.json.JSONObject

fun makeRuntime(): Runtime = AndroidRuntime()
private class AndroidRuntime : Runtime {
    override fun environment(): String {
        val c = PluginHost.context
        return JSONObject().put("abi", Build.SUPPORTED_ABIS.first())
            .put("root", java.io.File(c.filesDir, "source-tools").absolutePath)
            .put("native", c.applicationInfo.nativeLibraryDir)
            .put("cache", c.cacheDir.absolutePath).toString()
    }
}
