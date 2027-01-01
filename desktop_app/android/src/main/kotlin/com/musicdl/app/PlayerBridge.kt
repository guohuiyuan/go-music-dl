package com.musicdl.app

import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.net.Uri
import android.os.IBinder
import android.webkit.WebView
import androidx.webkit.JavaScriptReplyProxy
import androidx.webkit.WebViewCompat
import androidx.webkit.WebViewFeature
import org.json.JSONObject

/** Main-frame-only bridge. A reply proxy is tied to its document, unlike evaluateJavascript. */
internal class PlayerBridge(private val web: WebView) : ServiceConnection {
    private var service: PlaybackService? = null
    private var bound = false
    private var visible = false
    private var channel: JavaScriptReplyProxy? = null
    private var seq = 0
    private var origin = ""
    private val render = Runnable { send() }
    private val changed: () -> Unit = {
        web.removeCallbacks(render)
        if (visible && channel != null) web.post(render)
    }

    fun install(uri: Uri): Boolean {
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) return false
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.DOCUMENT_START_SCRIPT)) return false
        val local = "http://${uri.authority}"
        if (origin == local) return true
        check(origin.isEmpty())
        origin = local
        val script = web.context.assets.open("native-player.js").bufferedReader().use { it.readText() }
        WebViewCompat.addWebMessageListener(web, "MusicDLNative", setOf(local)) { _, message, source, mainFrame, reply ->
            if (!mainFrame || source.scheme != "http" || source.authority != uri.authority) return@addWebMessageListener
            try {
                val data = message.data ?: return@addWebMessageListener
                require(data.length <= 8 * 1024 * 1024)
                val cmd = JSONObject(data)
                if (cmd.optBoolean("ready")) {
                    channel = reply
                    seq = 0
                    if (!bound) {
                        val intent = Intent(web.context, PlaybackService::class.java).setAction(PlaybackService.LOCAL_BIND)
                        bound = web.context.bindService(intent, this, Context.BIND_AUTO_CREATE)
                    }
                    check(bound)
                    if (service != null) send(initial = true)
                } else if (reply === channel) {
                    seq = cmd.getInt("seq")
                    checkNotNull(service).applyCommand(cmd, local)
                    send()
                }
            } catch (_: Exception) {
                reply.postMessage("""{"rejected":true,"seq":$seq}""")
            }
        }
        val mainScript = "if (window.top === window && window.MusicDLNative) { (() => {\n$script\n})(); }"
        WebViewCompat.addDocumentStartJavaScript(web, mainScript, setOf(local))
        return true
    }

    private fun send(initial: Boolean = false) {
        web.removeCallbacks(render)
        val reply = channel ?: return
        if (!WebViewFeature.isFeatureSupported(WebViewFeature.WEB_MESSAGE_LISTENER)) return
        if (initial) service?.restore(origin)
        val state = service?.state(initial) ?: return
        reply.postMessage(state.put("seq", seq).toString())
        if (visible && state.optBoolean("playing")) web.postDelayed(render, 500)
    }

    override fun onServiceConnected(name: ComponentName, binder: IBinder) {
        service = (binder as PlaybackService.LocalBinder).service.also { it.observer = changed }
        send(initial = true)
    }

    override fun onServiceDisconnected(name: ComponentName) { service = null }

    fun visibility(show: Boolean) {
        if (!show) service?.checkpoint()
        visible = show
        changed()
    }

    fun resetPage() {
        channel = null
        web.removeCallbacks(render)
    }

    fun close() {
        resetPage()
        if (service?.observer === changed) service?.observer = null
        if (bound) web.context.unbindService(this)
        bound = false
        service = null
    }
}
