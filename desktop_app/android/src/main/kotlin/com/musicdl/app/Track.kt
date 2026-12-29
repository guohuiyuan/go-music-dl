package com.musicdl.app

import android.net.Uri
import androidx.media3.common.MediaItem
import androidx.media3.common.MediaMetadata
import org.json.JSONObject

/** Only the Go server may resolve audio sources. Never accept a JS-supplied file or data URI. */
internal class Track(val entry: JSONObject, private val origin: String) {
    private fun endpoint(raw: String, path: String): Uri? {
        val url = if (raw.startsWith('/')) origin + raw else raw
        return Uri.parse(url).takeIf { url.startsWith("$origin/music/$path?") && it.encodedPath == "/music/$path" }
    }

    val stream = requireNotNull(endpoint(entry.getString("url"), "download"))
        .also { require(it.getQueryParameter("stream") == "1") }
    // The Web UI omits LRC URLs when floating lyrics are disabled. This setting
    // is independent of the system player, so rebuild the request if necessary.
    val lyrics by lazy(LazyThreadSafetyMode.NONE) {
        endpoint(entry.optString("lrc"), "lyric") ?: stream.buildUpon()
            .path("/music/lyric").appendQueryParameter("format", "line")
            .appendQueryParameter("duration", entry.optString("duration", "0")).build()
    }
    private val name = entry.optString("name").ifBlank { "MusicDL" }
    private val artist = entry.optString("artist")
    private val cover = entry.optString("cover").let { raw ->
        endpoint(raw, "local_music/cover") ?: endpoint(raw, "cover_proxy") ?: when (Uri.parse(raw).scheme) {
            "http", "https" -> Uri.parse("$origin/music/cover_proxy").buildUpon()
                .appendQueryParameter("url", raw).appendQueryParameter("source", entry.optString("source")).build()
            else -> null
        }
    }

    fun item(line: String = ""): MediaItem {
        val title = line.ifBlank { name }
        val subtitle = if (line.isBlank()) artist else listOf(name, artist).filter { it.isNotBlank() }.joinToString(" - ")
        val metadata = MediaMetadata.Builder().setTitle(title).setDisplayTitle(title)
            .setArtist(subtitle).setAlbumTitle(entry.optString("album")).setArtworkUri(cover).build()
        return MediaItem.Builder().setMediaId(entry.optString("source") + ":" + entry.optString("custom_id"))
            .setUri(stream).setMediaMetadata(metadata).build()
    }
}
