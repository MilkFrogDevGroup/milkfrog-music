package dev.mygo

import android.system.Os
import org.json.JSONObject

class MilkfrogToolsPlugin : MyGoPlugin {
    init {
        // MyGo registers plugins before handing off the host environment to Go.
        Os.setenv("MILKFROG_ANDROID_TOOLS_BIN", PluginHost.context.applicationInfo.nativeLibraryDir, true)
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        reply.failure(PluginFailure("NoMethod", method))
    }
}
