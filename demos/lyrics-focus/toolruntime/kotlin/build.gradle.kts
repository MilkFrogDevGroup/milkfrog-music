import java.io.File
import java.net.URI
import java.security.MessageDigest
import java.util.zip.ZipFile

plugins {
    id("com.android.library")
    id("org.jetbrains.kotlin.android")
}

// Bootstraps are extracted by Android through android.extractNativeLibs.
val bootstraps = layout.buildDirectory.dir("tool-bootstrap")
val prepareToolBootstraps by tasks.registering {
    inputs.property("toolBundle", "python-audio-2026.11.24")
    outputs.dir(bootstraps)
    doLast {
        // Remove obsolete FFmpeg bootstraps from earlier incremental builds.
        bootstraps.get().asFile.deleteRecursively()
        val cache = File(gradle.gradleUserHomeDir, "milkfroge-tools").apply { mkdirs() }
        val artifacts = listOf(
            Triple("library", "579b5fb480892b1abc2b218c2089699d52759cc8d7ba256bf876453f0365faef", listOf("libpython.so", "libqjs.so"))
        )
        for ((name, digest, binaries) in artifacts) {
            val aar = File(cache, "$name-0.18.1.aar")
            fun hash(): String = MessageDigest.getInstance("SHA-256").let { md ->
                aar.inputStream().use { stream -> val bytes = ByteArray(65536); while(true) { val n = stream.read(bytes); if(n < 0) break; md.update(bytes, 0, n) } }
                md.digest().joinToString("") { "%02x".format(it) }
            }
            if (!aar.exists() || hash() != digest) {
                aar.delete()
                val url = URI("https://maven.aliyun.com/repository/central/io/github/junkfood02/youtubedl-android/$name/0.18.1/$name-0.18.1.aar").toURL()
                url.openConnection().apply { connectTimeout = 30000; readTimeout = 30000 }.getInputStream().use { input -> aar.outputStream().use { input.copyTo(it) } }
            }
            check(hash() == digest) { "Invalid $name SHA-256" }
            ZipFile(aar).use { zip ->
                for (binary in binaries) {
                    val entry = zip.getEntry("jni/arm64-v8a/$binary") ?: error("Missing $binary")
                    val target = bootstraps.get().file("arm64-v8a/$binary").asFile
                    target.parentFile.mkdirs()
                    zip.getInputStream(entry).use { input -> target.outputStream().use { input.copyTo(it) } }
                }
            }
        }
    }
}
android {
    namespace = "rookie_music.demos.lyrics_focus.toolruntime"
    sourceSets["main"].jniLibs.srcDir(bootstraps)
}
tasks.named("preBuild").configure { dependsOn(prepareToolBootstraps) }
