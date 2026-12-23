package dev.mygo

import android.app.Activity
import android.content.ActivityNotFoundException
import android.content.ContentValues
import android.content.Intent
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.OpenableColumns
import android.provider.DocumentsContract as Docs
import android.provider.MediaStore
import android.provider.MediaStore.MediaColumns as Col
import org.json.JSONArray
import org.json.JSONObject
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream

class MilkfrogDownloadsPlugin : MyGoPlugin {
    private var askedToReadMusic = false
    private val resolver get() = PluginHost.context.contentResolver
    private val relative = Environment.DIRECTORY_MUSIC + "/"
    private val flags = Intent.FLAG_GRANT_READ_URI_PERMISSION or Intent.FLAG_GRANT_WRITE_URI_PERMISSION
    private val maxSkinBytes = 256 * 1024

    private fun work(reply: PluginReply, action: () -> Any?) {
        Thread {
            try { reply.success(action()) }
            catch (e: Exception) { reply.failure(PluginFailure("Storage", e.localizedMessage ?: "下载目录不可用")) }
        }.start()
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val dir = args.optString("dir")
        val name = args.optString("name")
        val path = args.optString("uri")
        val uri = Uri.parse(path)
        if (method == "openDownloadDirectory") {
            val folder = if (dir.isEmpty()) {
                Docs.buildDocumentUri("com.android.externalstorage.documents", "primary:${Environment.DIRECTORY_MUSIC}")
            } else {
                val tree = Uri.parse(dir)
                if (resolver.persistedUriPermissions.none { it.uri == tree && it.isReadPermission })
                    throw PluginFailure("Permission", "目录授权已失效，请在设置中重新选择下载目录")
                Docs.buildDocumentUriUsingTree(tree, Docs.getTreeDocumentId(tree))
            }
            val activity = PluginHost.activity ?: throw PluginFailure("Storage", "当前没有可用窗口")
            openFolder(activity, folder, dir.isNotEmpty())
            reply.success(null)
            return
        }
        if (method == "scanMusic") {
            // The media library is always read; the chosen document trees add
            // to it, with their own persisted grants.
            val roots = args.optString("roots")
            val permission = if (Build.VERSION.SDK_INT >= 33) "android.permission.READ_MEDIA_AUDIO" else android.Manifest.permission.READ_EXTERNAL_STORAGE
            if (askedToReadMusic && PluginHost.context.checkSelfPermission(permission) != android.content.pm.PackageManager.PERMISSION_GRANTED) {
                reply.failure(PluginFailure("Permission", "请在系统设置中允许读取音乐，返回后会自动扫描"))
                return
            }
            askedToReadMusic = true
            PluginHost.requestPermissions(arrayOf(permission)) { ok ->
                if (ok) work(reply) { scanMusic(roots) }
                else reply.failure(PluginFailure("Permission", "请在系统设置中允许读取音乐后重试"))
            }
            return
        }
        if (method == "pick") {
            val intent = Intent(Intent.ACTION_OPEN_DOCUMENT_TREE).addFlags(flags or Intent.FLAG_GRANT_PERSISTABLE_URI_PERMISSION)
            PluginHost.startForResult(intent) { code, data -> work(reply) {
                val tree = data?.data
                if (code != Activity.RESULT_OK || tree == null) "" else {
                    resolver.takePersistableUriPermission(tree, flags)
                    tree.toString()
                }
            } }
            return
        }
        if (method == "pickSkin") {
            // TOML has no reliable MIME type across Android file providers,
            // so show every file and let the extension and parser check it.
            val intent = Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE).setType("*/*")
            PluginHost.startForResult(intent) { code, data ->
                val chosen = data?.data
                if (code != Activity.RESULT_OK || chosen == null) {
                    reply.success(JSONObject())
                    return@startForResult
                }
                work(reply) {
                    val name = resolver.query(chosen, arrayOf(OpenableColumns.DISPLAY_NAME), null, null, null)?.use { c ->
                        if (c.moveToFirst()) c.getString(0) else null
                    } ?: chosen.lastPathSegment ?: ""
                    val stream = resolver.openInputStream(chosen) ?: throw PluginFailure("Import", "无法读取所选文件")
                    val bytes = stream.use { readLimited(it, maxSkinBytes + 1) }
                    if (bytes.size > maxSkinBytes) throw PluginFailure("Import", "皮肤文件太大（最多 256 KB）")
                    JSONObject().put("name", name).put("content", String(bytes, Charsets.UTF_8))
                }
            }
            return
        }
        if (method == "create" && dir.isEmpty() && Build.VERSION.SDK_INT < 29) {
            PluginHost.requestPermissions(arrayOf(android.Manifest.permission.WRITE_EXTERNAL_STORAGE)) { ok ->
                if (ok) work(reply) { createFile(dir,name) }
                else reply.failure(PluginFailure("Permission", "请允许写入下载目录，或选择其他目录"))
            }
            return
        }
        work(reply) { when (method) {
            "create" -> createFile(dir,name)
            "open" -> requireNotNull(resolver.openFileDescriptor(uri,args.getString("mode"))).detachFd()
            "publish" -> if (Docs.isDocumentUri(PluginHost.context, uri)) {
                requireNotNull(Docs.renameDocument(resolver,uri,name)).toString()
            } else {
                check(Build.VERSION.SDK_INT >= 29 && uri.authority == MediaStore.AUTHORITY)
                check(resolver.update(uri,ContentValues().apply { put(Col.DISPLAY_NAME,name); put(Col.IS_PENDING,0) },null,null)==1)
                path
            }
            "delete" -> { remove(uri); null }
            "recover" -> { recover(dir,name,path); null }
            else -> error("Unknown storage operation")
        } }
    }

    private fun readLimited(input: InputStream, limit: Int): ByteArray {
        val out = ByteArrayOutputStream()
        val buf = ByteArray(8192)
        while (out.size() < limit) {
            val n = input.read(buf, 0, minOf(buf.size, limit - out.size()))
            if (n < 0) break
            out.write(buf, 0, n)
        }
        return out.toByteArray()
    }

    private fun openFolder(activity: Activity, folder: Uri, hasTreeGrant: Boolean) {
        // Generic ACTION_VIEW handlers (e.g. MT's OpenFileActivity) can accept
        // every MIME type and return immediately for a directory. Ask the system
        // Files browser directly, without changing the user's file associations.
        for (pkg in listOf("com.android.documentsui", "com.google.android.documentsui")) {
            val view = Intent(Intent.ACTION_VIEW).setPackage(pkg)
                .setDataAndType(folder, Docs.Document.MIME_TYPE_DIR)
            if (hasTreeGrant) view.addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
            try {
                activity.startActivity(view)
                return
            } catch (_: ActivityNotFoundException) {
                // Some builds ship only the system picker, not the Files launcher.
            } catch (_: SecurityException) {
                // OEM builds can restrict the standalone Files activity.
            }
        }
        // Browse from the same folder on picker-only ROMs. This is not the
        // settings tree picker: returning never changes the configured directory.
        val browse = Intent(Intent.ACTION_OPEN_DOCUMENT).addCategory(Intent.CATEGORY_OPENABLE)
            .setType("*/*").putExtra(Docs.EXTRA_INITIAL_URI, folder)
        try {
            activity.startActivity(browse)
        } catch (_: ActivityNotFoundException) {
            throw PluginFailure("Storage", "无法打开下载目录：系统文件浏览器不可用")
        }
    }

    // The system's media library, then the document trees the listener chose
    // in the settings, with the tree each file came from as its folder. A file
    // found twice, by name and size, is one file.
    private fun scanMusic(roots: String): org.json.JSONArray {
        val rows = JSONArray()
        val seen = mutableSetOf<String>()
        for (root in roots.split('\n').filter { it.isNotBlank() }) {
            val tree = Uri.parse(root)
            val doc = Docs.buildDocumentUriUsingTree(tree, Docs.getTreeDocumentId(tree))
            walkTree(tree, doc, root, rows, seen)
        }
        appendSystemMusic(rows, seen)
        return rows
    }

    private fun musicKey(name: String, size: Long) = "$name\u0000$size"

    private fun walkTree(tree: Uri, dir: Uri, root: String, rows: JSONArray, seen: MutableSet<String>) {
        val kids = Docs.buildChildDocumentsUriUsingTree(tree, Docs.getDocumentId(dir)) ?: return
        val cols = arrayOf(Docs.Document.COLUMN_DOCUMENT_ID, Docs.Document.COLUMN_DISPLAY_NAME, Docs.Document.COLUMN_MIME_TYPE,
            Docs.Document.COLUMN_SIZE, Docs.Document.COLUMN_LAST_MODIFIED)
        resolver.query(kids, cols, null, null, null)?.use { c ->
            while (c.moveToNext()) {
                val id = c.getString(0) ?: continue
                val name = c.getString(1) ?: continue
                val child = Docs.buildDocumentUriUsingTree(tree, id)
                if (c.getString(2) == Docs.Document.MIME_TYPE_DIR) {
                    walkTree(tree, child, root, rows, seen)
                    continue
                }
                if (name.substringAfterLast('.').lowercase() !in setOf("mp3", "flac", "m4a")) continue
                seen.add(musicKey(name, c.getLong(3)))
                // Tags and length are read from the file itself back in Go.
                rows.put(JSONObject().put("Location", child.toString()).put("Dir", root)
                    .put("Filename", name).put("Title", "").put("Artist", "").put("Album", "")
                    .put("Duration", 0).put("Size", c.getLong(3)).put("Modified", c.getLong(4)))
            }
        }
    }

    private fun appendSystemMusic(rows: JSONArray, seen: MutableSet<String>) {
        val collection = MediaStore.Audio.Media.EXTERNAL_CONTENT_URI
        val cols = arrayOf(android.provider.BaseColumns._ID, Col.DISPLAY_NAME, MediaStore.Audio.Media.TITLE, MediaStore.Audio.Media.ARTIST,
            MediaStore.Audio.Media.ALBUM, MediaStore.Audio.Media.DURATION, Col.SIZE, Col.DATE_MODIFIED)
        val modern = Build.VERSION.SDK_INT >= 29
        val columns = if (modern) cols + Col.VOLUME_NAME + Col.RELATIVE_PATH else cols + Col.DATA
        val where = if (modern) "${Col.RELATIVE_PATH} LIKE ? AND ${Col.IS_PENDING}=0" else "${Col.DATA} LIKE ?"
        val root = if (modern) Environment.DIRECTORY_MUSIC else Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_MUSIC).absolutePath
        requireNotNull(resolver.query(collection, columns, where, arrayOf("$root/%"), null)).use { c ->
            while (c.moveToNext()) {
                val name = c.getString(1) ?: continue
                if (name.substringAfterLast('.').lowercase() !in setOf("mp3", "flac", "m4a")) continue
                fun text(i:Int) = c.getString(i)?.takeUnless { it == "<unknown>" } ?: ""
                val location = if (modern) android.content.ContentUris.withAppendedId(
                    MediaStore.Audio.Media.getContentUri(c.getString(cols.size)), c.getLong(0)).toString() else c.getString(cols.size)
                // The folder a song shows under: its relative path in the
                // media library, kept as a folder of its own.
                val size = c.getLong(6)
                if (!seen.add(musicKey(name, size))) continue
                val dir = if (modern) c.getString(cols.size + 1)?.trimEnd('/') ?: ""
                    else c.getString(cols.size)?.let { File(it).parent } ?: ""
                rows.put(JSONObject().put("Dir", dir).put("Location", location)
                    .put("Filename", name).put("Title", text(2)).put("Artist", text(3)).put("Album", text(4))
                    .put("Duration", c.getLong(5)).put("Size", size).put("Modified", c.getLong(7)))
            }
        }
    }

    private fun publicFile(name: String, old: Boolean = false) = if (old)
        File(File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_DOWNLOADS), "MilkFrog Music"), name)
    else File(Environment.getExternalStoragePublicDirectory(Environment.DIRECTORY_MUSIC), name)
    private fun createFile(dir:String,name:String):String {
        require(name.isNotBlank() && File(name).name == name)
        val mime = when(name.substringAfterLast('.')) { "m4a" -> "audio/mp4"; "flac" -> "audio/flac"; else -> "audio/mpeg" }
        if (dir.isNotEmpty()) {
            val tree=Uri.parse(dir)
            val parent=Docs.buildDocumentUriUsingTree(tree,Docs.getTreeDocumentId(tree))
            return requireNotNull(Docs.createDocument(resolver,parent,mime,name+".part")).toString()
        }
        if (Build.VERSION.SDK_INT >= 29) {
            val values=ContentValues().apply {
                put(Col.DISPLAY_NAME,name); put(Col.MIME_TYPE,mime)
                put(Col.RELATIVE_PATH,relative); put(Col.IS_PENDING,1)
            }
            return requireNotNull(resolver.insert(MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY),values)).toString()
        }
        val f=publicFile(name)
        f.parentFile!!.mkdirs()
        check(!f.exists() && File(f.path+".part").createNewFile())
        return f.path
    }

    private fun remove(uri:Uri) {
        if (Docs.isDocumentUri(PluginHost.context,uri)) check(Docs.deleteDocument(resolver,uri))
        else check(resolver.delete(uri,null,null)>0)
    }
    // A rename can change a SAF URI. The random name is persisted before create,
    // and the final URI after publish. Never search by the user-visible final name.
    private fun recover(dir:String,name:String,path:String) {
        require(name.isNotBlank() && File(name).name==name)
        val old = dir == "legacy-downloads"
        if (dir.isNotEmpty() && !old) {
            val tree=Uri.parse(dir)
            val kids=Docs.buildChildDocumentsUriUsingTree(tree,Docs.getTreeDocumentId(tree))
            val columns=arrayOf(Docs.Document.COLUMN_DOCUMENT_ID,Docs.Document.COLUMN_DISPLAY_NAME)
            val owned=mutableListOf<Uri>()
            requireNotNull(resolver.query(kids,columns,null,null,null)).use { c -> while (c.moveToNext()) {
                val child=Docs.buildDocumentUriUsingTree(tree,c.getString(0))
                if (c.getString(1)==name || c.getString(1)==name+".part" || child.toString()==path) owned.add(child)
            } }
            owned.forEach { remove(it) }; return
        }
        if (Build.VERSION.SDK_INT>=29 && (path.isEmpty() || path.startsWith("content://"))) {
            if (path.isNotEmpty()) resolver.delete(Uri.parse(path),null,null)
            else {
                val collection = if (old) MediaStore.Downloads.EXTERNAL_CONTENT_URI else MediaStore.Audio.Media.getContentUri(MediaStore.VOLUME_EXTERNAL_PRIMARY)
                val folder = if (old) Environment.DIRECTORY_DOWNLOADS + "/MilkFrog Music/" else relative
                resolver.delete(collection,"${Col.DISPLAY_NAME}=? AND ${Col.RELATIVE_PATH}=? AND ${Col.IS_PENDING}=1",arrayOf(name,folder))
            }
            return
        }
        val f=publicFile(name,old); val part=File(f.path+".part")
        if (part.exists()) check(part.delete()) else if (path==f.path && f.exists()) check(f.delete())
    }
}
