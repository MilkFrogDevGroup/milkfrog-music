package dev.mygo

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.net.Uri
import android.os.Build
import android.provider.Settings
import android.system.Os
import java.io.File
import org.json.JSONObject

private const val toolsPackage = "bond.naiwagroup.music.sourcetools"
private const val toolsVersion = 2L

class MilkfrogToolsPlugin : MyGoPlugin {
    init { publishTools(PluginHost.context) }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val context = PluginHost.context
        when (method) {
            "detect" -> reply.success(publishTools(context))
            "allowInstall" -> {
                if (context.packageManager.canRequestPackageInstalls()) {
                    reply.success(null)
                    return
                }
                try {
                    PluginHost.startForResult(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                        Uri.fromParts("package", context.packageName, null))) { _, _ ->
                        if (context.packageManager.canRequestPackageInstalls()) reply.success(null)
                        else reply.failure(PluginFailure("Permission", "请允许奶蛙音乐安装补源组件后重试"))
                    }
                } catch (_: Exception) {
                    reply.failure(PluginFailure("Permission", "无法打开系统安装权限设置"))
                }
            }
            "verify" -> Thread {
                try {
                    verifiedArchive(context, File(args.optString("path")))
                    reply.success(null)
                } catch (_: Exception) {
                    reply.failure(PluginFailure("Signature", "该镜像的补源组件签名或版本不匹配"))
                }
            }.start()
            "install" -> install(context, File(args.optString("path")), reply)
            "cancel" -> {
                val pending = current
                current = null
                pending?.cancelled = true
                pending?.id?.let { runCatching { context.packageManager.packageInstaller.abandonSession(it) } }
                pending?.reply?.failure(PluginFailure("Cancelled", "已取消安装"))
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    private fun install(context: Context, file: File, reply: PluginReply) {
        if (current != null) {
            reply.failure(PluginFailure("Busy", "系统正在安装补源组件"))
            return
        }
        val pending = Install(reply)
        current = pending
        Thread {
            val installer = context.packageManager.packageInstaller
            var sessionID: Int? = null
            try {
                // Reverify before handing the private file to the system installer.
                verifiedArchive(context, file)
                val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL)
                params.setAppPackageName(toolsPackage)
                params.setSize(file.length())
                if (Build.VERSION.SDK_INT >= 31) params.setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_REQUIRED)
                val id = installer.createSession(params)
                sessionID = id
                pending.id = id
                installer.openSession(id).use { session ->
                    session.openWrite("base.apk", 0, file.length()).use { out ->
                        file.inputStream().use { input ->
                            val buf = ByteArray(128 * 1024)
                            while (true) {
                                if (pending.cancelled) throw PluginFailure("Cancelled", "已取消安装")
                                val count = input.read(buf)
                                if (count < 0) break
                                out.write(buf, 0, count)
                            }
                        }
                        session.fsync(out)
                    }
                    if (pending.cancelled) throw PluginFailure("Cancelled", "已取消安装")
                    val callback = Intent(context, MilkfrogToolsInstallResult::class.java).putExtra("session", id)
                    val flags = if (Build.VERSION.SDK_INT >= 31) PendingIntent.FLAG_MUTABLE else 0
                    session.commit(PendingIntent.getBroadcast(context, id, callback, flags).intentSender)
                }
            } catch (e: Exception) {
                sessionID?.let { runCatching { installer.abandonSession(it) } }
                android.os.Handler(android.os.Looper.getMainLooper()).post {
                    if (current === pending) {
                        current = null
                        reply.failure(e as? PluginFailure ?: PluginFailure("Install", "无法提交补源组件给系统安装"))
                    }
                }
            }
        }.start()
    }

    companion object {
        private class Install(val reply: PluginReply) {
            @Volatile var id: Int? = null
            @Volatile var cancelled = false
        }
        private var current: Install? = null // Activity/main thread only

        internal fun result(context: Context, intent: Intent) {
            val pending = current ?: return
            if (pending.id != intent.getIntExtra("session", -1)) return
            when (intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)) {
                PackageInstaller.STATUS_PENDING_USER_ACTION -> {
                    @Suppress("DEPRECATION")
                    val confirm = intent.getParcelableExtra<Intent>(Intent.EXTRA_INTENT)
                    val activity = PluginHost.activity
                    if (activity != null && confirm != null && runCatching { activity.startActivity(confirm) }.isSuccess) return
                    current = null
                    pending.id?.let { runCatching { context.packageManager.packageInstaller.abandonSession(it) } }
                    pending.reply.failure(PluginFailure("Install", "请保持奶蛙音乐在前台并重试安装"))
                }
                PackageInstaller.STATUS_SUCCESS -> {
                    current = null
                    val tools = publishTools(context)
                    if (tools != null) pending.reply.success(tools)
                    else pending.reply.failure(PluginFailure("Install", "已安装的补源组件不完整或签名不匹配"))
                }
                else -> {
                    current = null
                    pending.reply.failure(PluginFailure("Install", "系统未安装补源组件，请确认安装或检查系统限制"))
                }
            }
        }
    }
}

class MilkfrogToolsInstallResult : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) = MilkfrogToolsPlugin.result(context, intent)
}

@Suppress("DEPRECATION")
private fun signatureFlag() = if (Build.VERSION.SDK_INT >= 28) PackageManager.GET_SIGNING_CERTIFICATES else PackageManager.GET_SIGNATURES

@Suppress("DEPRECATION")
private fun PackageInfo.version() = if (Build.VERSION.SDK_INT >= 28) longVersionCode else versionCode.toLong()

@Suppress("DEPRECATION")
private fun PackageInfo.signers() = if (Build.VERSION.SDK_INT >= 28) signingInfo?.apkContentsSigners else signatures

private fun trusted(context: Context, info: PackageInfo): Boolean {
    if (info.packageName != toolsPackage) return false
    val own = context.packageManager.getPackageInfo(context.packageName, signatureFlag()).signers()
    val their = info.signers()
    return !own.isNullOrEmpty() && !their.isNullOrEmpty() && own.toSet() == their.toSet()
}

private fun verifiedArchive(context: Context, file: File) {
    val archive = context.packageManager.getPackageArchiveInfo(file.path, signatureFlag())
    if (archive == null || archive.version() != toolsVersion || !trusted(context, archive)) {
        throw PluginFailure("Signature", "补源组件的签名或版本不匹配")
    }
}

private fun publishTools(context: Context): JSONObject? {
    val info = runCatching { context.packageManager.getPackageInfo(toolsPackage, signatureFlag()) }.getOrNull()
    if (info == null || info.version() != toolsVersion || !trusted(context, info)) return null
    val app = info.applicationInfo ?: return null
    val bin = app.nativeLibraryDir ?: return null
    if (!File(bin, "libpython.so").isFile) return null
    Os.setenv("MILKFROG_ANDROID_TOOLS_BIN", bin, true)
    return JSONObject().put("bin", bin).put("apk", app.sourceDir)
}
