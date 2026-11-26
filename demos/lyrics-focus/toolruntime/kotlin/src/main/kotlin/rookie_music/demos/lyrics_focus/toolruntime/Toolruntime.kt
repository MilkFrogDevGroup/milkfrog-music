package rookie_music.demos.lyrics_focus.toolruntime

import dev.mygo.PluginHost
import android.os.Build
import android.os.SystemClock
import android.media.MediaCodec
import android.media.MediaExtractor
import android.media.MediaFormat
import java.io.File
import org.json.JSONObject

fun makeRuntime(): Runtime = AndroidRuntime()
private class AndroidRuntime : Runtime {
    override fun inspectAudio(path: String): String = inspectAudioFile(path)

    override fun environment(): String {
        val c = PluginHost.context
        return JSONObject().put("abi", Build.SUPPORTED_ABIS.first())
            .put("root", java.io.File(c.filesDir, "source-tools").absolutePath)
            .put("native", c.applicationInfo.nativeLibraryDir)
            .put("cache", c.cacheDir.absolutePath).toString()
    }
}

// Decode real samples rather than treating file extensions or metadata as proof.
private fun inspectAudioFile(path: String): String {
    val cache = PluginHost.context.cacheDir.canonicalFile
    val file = File(path).canonicalFile
    require(file.path.startsWith(cache.path + File.separator) && file.isFile) { "Audio must be in private cache" }
    val extractor = MediaExtractor()
    var decoder: MediaCodec? = null
    try {
        extractor.setDataSource(file.path)
        require(extractor.trackCount == 1) { "Expected exactly one audio track (no video)" }
        val format = extractor.getTrackFormat(0)
        val mime = format.getString(MediaFormat.KEY_MIME) ?: error("Missing MIME")
        require(mime.startsWith("audio/")) { "Not an audio-only file" }
        extractor.selectTrack(0)
        val codec = MediaCodec.createDecoderByType(mime)
        decoder = codec
        codec.configure(format, null, null, 0)
        codec.start()
        val info = MediaCodec.BufferInfo()
        val deadline = SystemClock.elapsedRealtime() + 10000
        var inputEnded = false
        var pcmBytes = 0L
        while (pcmBytes < 65536 && SystemClock.elapsedRealtime() < deadline) {
            if (!inputEnded) {
                val index = codec.dequeueInputBuffer(10000)
                if (index >= 0) {
                    val input = codec.getInputBuffer(index) ?: error("Missing codec buffer")
                    input.clear()
                    val size = extractor.readSampleData(input, 0)
                    if (size < 0) {
                        codec.queueInputBuffer(index, 0, 0, 0, MediaCodec.BUFFER_FLAG_END_OF_STREAM)
                        inputEnded = true
                    } else {
                        codec.queueInputBuffer(index, 0, size, extractor.sampleTime, 0)
                        extractor.advance()
                    }
                }
            }
            val index = codec.dequeueOutputBuffer(info, 10000)
            if (index >= 0) {
                if (info.flags and MediaCodec.BUFFER_FLAG_CODEC_CONFIG == 0) pcmBytes += info.size
                codec.releaseOutputBuffer(index, false)
                if (info.flags and MediaCodec.BUFFER_FLAG_END_OF_STREAM != 0) break
            }
        }
        require(pcmBytes > 0) { "Decoder produced no PCM audio" }
        return JSONObject().put("mime", mime).put("audio_tracks", 1).put("video_tracks", 0)
            .put("sample_rate", format.getInteger(MediaFormat.KEY_SAMPLE_RATE))
            .put("channels", format.getInteger(MediaFormat.KEY_CHANNEL_COUNT))
            .put("decoded_pcm_bytes", pcmBytes).toString()
    } finally {
        decoder?.release()
        extractor.release()
    }
}
