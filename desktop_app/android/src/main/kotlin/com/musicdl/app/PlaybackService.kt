package com.musicdl.app

import android.app.PendingIntent
import android.content.Intent
import android.content.Context
import androidx.media3.common.MediaItem
import androidx.media3.exoplayer.DefaultRenderersFactory
import androidx.media3.exoplayer.audio.DefaultAudioSink
import android.os.Binder
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import androidx.media3.common.AudioAttributes
import androidx.media3.common.C
import androidx.media3.common.Player
import androidx.media3.common.util.UnstableApi
import androidx.media3.exoplayer.ExoPlayer
import androidx.media3.session.MediaSession
import androidx.media3.session.MediaSessionService
import org.json.JSONArray
import org.json.JSONObject
import java.net.HttpURLConnection
import java.net.URL
import java.util.concurrent.Executors
import java.util.concurrent.Future

/** One player per process. Media3 owns the foreground notification, media buttons and task removal. */
@androidx.annotation.OptIn(UnstableApi::class)
class PlaybackService : MediaSessionService(), Player.Listener {
    private val normalizer = VolumeNormalizer()
    private lateinit var player: ExoPlayer
    private lateinit var session: MediaSession
    private val saved by lazy { getSharedPreferences("playback", MODE_PRIVATE) }
    private val cursor by lazy { getSharedPreferences("playback-cursor", MODE_PRIVATE) }
    private var restored = false
    private var restoring = false
    private val tick = object : Runnable {
        override fun run() {
            checkpoint()
            if (player.isPlaying) main.postDelayed(this, 5000)
        }
    }

    internal fun restore(origin: String) {
        if (restored) return
        restored = true
        val raw = saved.getString("queue", null) ?: return
        restoring = true
        try {
            val entries = JSONArray(raw)
            val tracks = List(entries.length()) { index ->
                val entry = entries.getJSONObject(index)
                for (key in listOf("url", "lrc", "cover")) {
                    val uri = android.net.Uri.parse(entry.optString(key))
                    if (uri.host == "127.0.0.1" && uri.encodedPath?.startsWith("/music/") == true) {
                        entry.put(key, uri.buildUpon().scheme(null).authority(null).build().toString())
                    }
                }
                Track(entry, origin)
            }
            if (tracks.isEmpty()) return
            queue = tracks
            player.setMediaItems(tracks.map { it.item() }, cursor.getInt("index", 0).coerceIn(tracks.indices),
                cursor.getLong("position", 0).coerceAtLeast(0))
        } catch (error: Exception) {
            queue = emptyList()
            saved.edit().clear().apply()
            android.util.Log.w("MusicDL", "Cannot restore playback queue", error)
        } finally { restoring = false }
    }

    internal fun checkpoint(includeQueue: Boolean = false) {
        if (!restored || restoring) return
        if (queue.isEmpty()) {
            if (includeQueue) {
                saved.edit().clear().apply()
                cursor.edit().clear().apply()
            }
            return
        }
        val edit = cursor.edit().putInt("index", player.currentMediaItemIndex)
            .putLong("position", player.currentPosition)
        if (includeQueue) saved.edit().putString("queue", JSONArray(queue.map { it.entry }).toString()).apply()
        edit.apply()
    }

    private var queue = emptyList<Track>()
    private val main = Handler(Looper.getMainLooper())
    private val lyricWorker = Executors.newFixedThreadPool(2)
    private var lyricJob: Future<*>? = null
    private var lyricGeneration = 0
    private var lyricsEnabled = false
    private var lyricSource: String? = null
    private var lyrics: Lyrics? = null
    private var lyricIndex = C.INDEX_UNSET
    private val updateTitle = Runnable { syncTitle() }
    internal var observer: (() -> Unit)? = null

    internal inner class LocalBinder : Binder() { val service get() = this@PlaybackService }
    override fun onBind(intent: Intent?): IBinder? =
        if (intent?.action == LOCAL_BIND) LocalBinder() else super.onBind(intent)

    override fun onCreate() {
        super.onCreate()
        val renderers = object : DefaultRenderersFactory(this) {
            override fun buildAudioSink(context: Context, enableFloatOutput: Boolean, enableAudioTrackPlaybackParams: Boolean) =
                DefaultAudioSink.Builder(context)
                    .setAudioProcessors(arrayOf(normalizer))
                    .setEnableAudioTrackPlaybackParams(enableAudioTrackPlaybackParams)
                    .build()
        }
        player = ExoPlayer.Builder(this, renderers)
            .setAudioAttributes(AudioAttributes.Builder().setUsage(C.USAGE_MEDIA)
                .setContentType(C.AUDIO_CONTENT_TYPE_MUSIC).build(), true)
            .setHandleAudioBecomingNoisy(true)
            .setMaxSeekToPreviousPositionMs(0)
            .setWakeMode(C.WAKE_MODE_NETWORK)
            .build()
        player.repeatMode = Player.REPEAT_MODE_ALL
        player.addListener(this)
        val open = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP)
        val activity = PendingIntent.getActivity(this, 0, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
        session = MediaSession.Builder(this, player).setSessionActivity(activity).build()
        addSession(session)
    }

    override fun onGetSession(controllerInfo: MediaSession.ControllerInfo) = session

    // Received on the main looper. The page sends a single delta for a whole APlayer operation
    // (clear/add/switch/play), not four separate transport commands.
    internal fun applyCommand(command: JSONObject, origin: String) {
        val entries = command.optJSONArray("queue")
        val next = if (entries != null) List(entries.length()) { Track(entries.getJSONObject(it), origin) } else queue
        val index = command.optInt("index", player.currentMediaItemIndex)
        require(next.isEmpty() || index in next.indices)
        val seek = command.optLong("position", -1)
        if (command.has("normalize")) normalizer.enabled = command.getBoolean("normalize")
        if (command.has("lyrics")) lyricsEnabled = command.getBoolean("lyrics")
        if (command.has("volume")) player.volume = command.getDouble("volume").toFloat().coerceIn(0f, 1f)
        if (command.has("speed")) player.setPlaybackSpeed(command.getDouble("speed").toFloat().coerceIn(0.5f, 3f))
        if (command.has("mode")) {
            val mode = command.getInt("mode")
            player.shuffleModeEnabled = mode == 1
            player.repeatMode = if (mode == 2) Player.REPEAT_MODE_ONE else Player.REPEAT_MODE_ALL
        }
        if (next.isEmpty()) {
            if (queue.isNotEmpty()) {
                queue = emptyList()
                player.pause()
                player.stop()
                player.clearMediaItems()
                checkpoint(true)
                stopSelf()
            }
            return
        }
        if (command.has("play") && !command.getBoolean("play")) player.pause()
        if (entries != null) {
            val old = queue
            queue = next
            // Keep the active decoder and buffer intact for in-place edits and pagination.
            if (!command.has("index") && old.size == next.size && seek < 0) {
                for (i in next.indices) {
                    if (old[i].stream != next[i].stream) player.replaceMediaItem(i, next[i].item())
                }
            } else if (old.isNotEmpty() && next.size >= old.size && old.indices.all { old[it].stream == next[it].stream }) {
                if (next.size > old.size) player.addMediaItems(next.drop(old.size).map { it.item() })
                // Background pagination may have an out-of-date WebView index after a media key.
                if (seek >= 0) player.seekTo(index, seek)
            } else {
                val same = old.getOrNull(player.currentMediaItemIndex)?.stream == next[index].stream
                val position = if (seek >= 0) seek else if (same) player.currentPosition else 0
                player.setMediaItems(next.map { it.item() }, index, position)
            }
        } else if (seek >= 0 || index != player.currentMediaItemIndex) {
            player.seekTo(index, seek.coerceAtLeast(0))
        }
        if (entries != null) checkpoint(true)
        if (command.optBoolean("play")) {
            if (player.playbackState == Player.STATE_IDLE) player.prepare()
            if (player.playbackState == Player.STATE_ENDED) player.seekToDefaultPosition()
            player.play()
        }
        scheduleTitle()
    }

    internal fun state(includeQueue: Boolean): JSONObject = JSONObject().apply {
        if (includeQueue) put("queue", JSONArray(queue.map { it.entry }))
        put("index", player.currentMediaItemIndex)
        put("position", player.currentPosition.coerceAtLeast(0))
        put("duration", player.duration.coerceAtLeast(0))
        put("play", player.playWhenReady && player.playbackState != Player.STATE_ENDED && player.playerError == null)
        put("playing", player.isPlaying)
        put("speed", player.playbackParameters.speed.toDouble())
        put("buffered", player.bufferedPosition.coerceAtLeast(0))
        put("error", player.playerError?.let { error ->
            val hint = when (error.errorCode) {
                1004 -> "播放器状态异常，请重试"
                2001, 2002 -> "网络连接失败或超时"
                2004 -> "音源服务器返回错误"
                2005 -> "找不到音频文件"
                in 3000..3999 -> "无法解析音频格式"
                in 4000..4999 -> "音频解码失败"
                in 5000..5999 -> "音频输出失败"
                else -> "无法播放该音源"
            }
            "$hint (${error.errorCodeName})"
        }.orEmpty())
    }

    override fun onMediaItemTransition(mediaItem: MediaItem?, reason: Int) {
        normalizer.track = mediaItem?.localConfiguration?.uri?.toString()
    }

    override fun onEvents(player: Player, events: Player.Events) {
        if (events.contains(Player.EVENT_PLAYER_ERROR)) player.playerError?.let {
            android.util.Log.e("MusicDL", it.errorCodeName, it)
            player.pause()
        }
        if (events.containsAny(Player.EVENT_IS_PLAYING_CHANGED, Player.EVENT_POSITION_DISCONTINUITY,
                Player.EVENT_MEDIA_ITEM_TRANSITION)) {
            main.removeCallbacks(tick)
            tick.run()
        }
        scheduleTitle()
        observer?.invoke()
    }

    private fun scheduleTitle() {
        // Defer metadata changes until the entire playlist mutation has completed.
        main.removeCallbacks(updateTitle)
        main.post(updateTitle)
    }

    private fun syncTitle() {
        val index = player.currentMediaItemIndex
        val track = queue.getOrNull(index)
        if (lyricIndex != index && lyricIndex in queue.indices) {
            val original = queue[lyricIndex].item()
            if (player.getMediaItemAt(lyricIndex).mediaMetadata != original.mediaMetadata) {
                player.replaceMediaItem(lyricIndex, original)
            }
        }
        lyricIndex = index
        val source = if (lyricsEnabled && player.playbackState != Player.STATE_IDLE) track?.lyrics?.toString() else null
        if (source != lyricSource) {
            lyrics = null
            lyricSource = source
            val generation = ++lyricGeneration
            lyricJob?.cancel(true)
            if (source != null) lyricJob = lyricWorker.submit {
                val result = runCatching { readLyrics(source) }.getOrNull()
                main.post {
                    if (generation == lyricGeneration) {
                        lyrics = result
                        scheduleTitle()
                    }
                }
            }
        }
        if (track == null) return
        val position = player.currentPosition
        val item = track.item(lyrics?.text(position).orEmpty())
        // Same URI and mediaId: ExoPlayer can update metadata without re-preparing the stream.
        if (item.mediaMetadata != player.currentMediaItem?.mediaMetadata) player.replaceMediaItem(index, item)
        main.removeCallbacks(updateTitle)
        if (player.isPlaying) lyrics?.next(position)?.let { next ->
            val delay = ((next - position) / player.playbackParameters.speed).toLong()
            main.postDelayed(updateTitle, delay.coerceAtLeast(100))
        }
    }

    private fun readLyrics(source: String): Lyrics {
        val http = URL(source).openConnection() as HttpURLConnection
        try {
            http.instanceFollowRedirects = false
            http.connectTimeout = 4000
            http.readTimeout = 12000
            require(http.responseCode == 200)
            val text = http.inputStream.bufferedReader().use { reader ->
                val buffer = CharArray(4096)
                buildString {
                    while (true) {
                        val n = reader.read(buffer)
                        if (n < 0) break
                        require(length + n <= 512 * 1024)
                        append(buffer, 0, n)
                    }
                }
            }
            return Lyrics.parse(text)
        } finally { http.disconnect() }
    }

    override fun onDestroy() {
        checkpoint()
        observer = null
        ++lyricGeneration
        lyricWorker.shutdownNow()
        main.removeCallbacksAndMessages(null)
        player.removeListener(this)
        player.release()
        session.release()
        super.onDestroy()
    }

    companion object { internal const val LOCAL_BIND = "com.musicdl.app.BIND_PLAYBACK" }
}
