package dev.mygo

import android.system.Os
import java.io.File
import org.json.JSONObject

class MilkfrogToolsPlugin : MyGoPlugin {
    init {
        val app = PluginHost.context.applicationInfo
        val bin = app.nativeLibraryDir
        if (listOf("libpython.so", "libpython.zip.so", "libqjs.so").all { File(bin, it).isFile }) {
            Os.setenv("MILKFROG_ANDROID_TOOLS_BIN", bin, true)
            Os.setenv("MILKFROG_ANDROID_TOOLS_APK", app.sourceDir, true)
        }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        reply.failure(PluginFailure("NoMethod", method))
    }
}
