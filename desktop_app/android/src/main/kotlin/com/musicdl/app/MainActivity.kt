package com.musicdl.app

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.view.Gravity
import android.view.KeyEvent
import android.view.View
import android.view.WindowInsets
import android.webkit.*
import android.widget.FrameLayout
import android.widget.ProgressBar
import android.widget.Toast
import android.window.OnBackInvokedDispatcher

class MainActivity : Activity() {
    private lateinit var web: WebView
    private lateinit var progress: ProgressBar
    private var origin: Uri? = null
    private var chooser: ValueCallback<Array<Uri>>? = null
    private val isTV by lazy {
        (resources.configuration.uiMode and Configuration.UI_MODE_TYPE_MASK) == Configuration.UI_MODE_TYPE_TELEVISION ||
            packageManager.hasSystemFeature(PackageManager.FEATURE_LEANBACK) ||
            intent.hasCategory(Intent.CATEGORY_LEANBACK_LAUNCHER)
    }
    private val androidUI by lazy {
        assets.open("android-ui.js").bufferedReader().use { it.readText() }
    }
    private val bridge by lazy { PlayerBridge(web) }
    private val downloads by lazy { Downloads(this) }

    @SuppressLint("SetJavaScriptEnabled")
    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val root = FrameLayout(this)
        if (Build.VERSION.SDK_INT >= 30) {
            if (Build.VERSION.SDK_INT < 35) window.setDecorFitsSystemWindows(false)
            root.setOnApplyWindowInsetsListener { view, insets ->
                val edges = insets.getInsets(WindowInsets.Type.systemBars() or
                    WindowInsets.Type.displayCutout() or WindowInsets.Type.ime())
                view.setPadding(edges.left, edges.top, edges.right, edges.bottom)
                WindowInsets.CONSUMED
            }
        }
        web = WebView(this).apply {
            if (isTV) {
                // Keep the existing Web TV layout and keyboard handlers on every navigation.
                settings.userAgentString = settings.userAgentString + " Android TV"
                isFocusable = true
                isFocusableInTouchMode = true
            }
            settings.javaScriptEnabled = true
            settings.domStorageEnabled = true
            settings.mediaPlaybackRequiresUserGesture = false
            settings.allowFileAccess = false
            settings.allowContentAccess = false
            webViewClient = PageClient()
            webChromeClient = ChromeClient()
            setDownloadListener { url, _, _, _, _ ->
                if (local(Uri.parse(url))) downloads.save(url)
            }
        }
        progress = ProgressBar(this)
        root.addView(web, FrameLayout.LayoutParams(-1, -1))
        root.addView(progress, FrameLayout.LayoutParams(-2, -2, Gravity.CENTER))
        setContentView(root)
        if (Build.VERSION.SDK_INT >= 33) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT) { back() }
        }
        startServer()
    }

    private var rendererGone = false

    private fun startServer() {
        progress.visibility = View.VISIBLE
        Backend.start(this) { result ->
            if (isFinishing || isDestroyed) return@start
            result.onSuccess { url ->
                val uri = Uri.parse(url)
                origin = uri.takeIf { it.scheme == "http" && it.host == "127.0.0.1" && it.port > 0 }
                if (origin != null && !bridge.install(uri)) {
                    toast("请更新 Android System WebView 以启用原生后台播放，目前使用网页播放器")
                }
                web.loadUrl(url) // Includes the Go startup diagnostic page on timeout.
            }.onFailure { showError(it.message ?: "无法加载本地服务") }
        }
    }

    private fun local(uri: Uri) = origin?.let { uri.scheme == it.scheme && uri.authority == it.authority } == true

    private fun showError(message: String) {
        progress.visibility = View.GONE
        AlertDialog.Builder(this).setTitle("MusicDL 启动失败").setMessage(message)
            .setPositiveButton("重试") { _, _ -> startServer() }
            .setNegativeButton("关闭") { _, _ -> finish() }.show()
    }

    private inner class PageClient : WebViewClient() {
        override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
            val uri = request.url
            if (local(uri)) {
                // Catch explicit exports before WebView requests the file, otherwise
                // DownloadListener would fetch and process the same song a second time.
                if (uri.path?.startsWith("/music/videos/render_") == true && uri.path?.endsWith(".mp4") == true) {
                    downloads.save(uri.toString())
                    return true
                }
                if (uri.lastPathSegment in setOf("download", "download_lrc", "download_cover") &&
                    uri.getQueryParameter("stream") != "1" && uri.getQueryParameter("save_local") != "1") {
                    downloads.save(uri.toString())
                    return true
                }
                return false
            }
            if (!request.isForMainFrame) return true
            if (origin == null) {
                startServer() // Retry link on appshell.StartupErrorDataURL.
            } else if (uri.toString() == "musicdl://downloads" && request.hasGesture() && local(Uri.parse(view.url.orEmpty()))) {
                downloads.settings()
            } else if (uri.scheme in listOf("https", "http") && request.hasGesture()) {
                try {
                    startActivity(Intent(Intent.ACTION_VIEW, uri))
                } catch (_: ActivityNotFoundException) {
                    toast("没有可用的浏览器")
                }
            }
            return true
        }

        override fun onPageStarted(view: WebView, url: String, favicon: android.graphics.Bitmap?) {
            bridge.resetPage()
        }

        override fun onPageFinished(view: WebView, url: String) {
            progress.visibility = View.GONE
            if (!local(Uri.parse(url))) return
            restoreTVFocus()
            view.evaluateJavascript("window.musicDlSharedStorageGranted = ${downloads.sharedAccess()};\n$androidUI", null)
        }

        override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
            rendererGone = true
            (view.parent as? FrameLayout)?.removeView(view)
            if (!isFinishing && !isDestroyed) recreate()
            return true
        }

        override fun onReceivedHttpError(view: WebView, request: WebResourceRequest, response: WebResourceResponse) {
            if (request.isForMainFrame && local(request.url)) showError("本地页面加载失败，HTTP ${response.statusCode}")
        }

        override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
            if (request.isForMainFrame && local(request.url)) showError(error.description.toString())
        }
    }

    private inner class ChromeClient : WebChromeClient() {
        override fun onShowFileChooser(view: WebView, callback: ValueCallback<Array<Uri>>, params: FileChooserParams): Boolean {
            if (!local(Uri.parse(view.url.orEmpty()))) return false
            chooser?.onReceiveValue(null)
            chooser = callback
            try {
                startActivityForResult(params.createIntent(), PICK_FILES)
            } catch (_: ActivityNotFoundException) {
                chooser = null
                callback.onReceiveValue(null)
                toast("没有可用的文件选择器")
            }
            return true
        }
    }

    override fun onActivityResult(code: Int, result: Int, data: Intent?) {
        super.onActivityResult(code, result, data)
        when (code) {
            PICK_FILES -> {
                val files = WebChromeClient.FileChooserParams.parseResult(result, data)
                chooser?.onReceiveValue(files?.filter { it.scheme == "content" }?.toTypedArray())
                chooser = null
            }
            Downloads.STORAGE -> downloads.settings()
            Downloads.SAVE -> downloads.saveTo(if (result == RESULT_OK) data?.data else null)
        }
    }

    override fun onRequestPermissionsResult(code: Int, permissions: Array<out String>, results: IntArray) {
        super.onRequestPermissionsResult(code, permissions, results)
        if (code == Downloads.STORAGE) {
            refreshStorageAccess()
            downloads.settings()
        }
    }

    internal fun videoSaved(name: String?, error: String?) {
        if (name == null || rendererGone || isDestroyed || isFinishing || !local(Uri.parse(web.url.orEmpty()))) return
        val file = org.json.JSONObject.quote(name)
        val message = org.json.JSONObject.quote(error.orEmpty())
        web.evaluateJavascript("window.VideoQueue?.saved($file, $message)", null)
    }

    internal fun toast(text: String) = Toast.makeText(this, text, Toast.LENGTH_LONG).show()

    private fun restoreTVFocus() {
        if (isTV && web.hasWindowFocus() && !web.hasFocus()) web.requestFocus()
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus && ::web.isInitialized) {
            restoreTVFocus()
        }
    }

    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        if (!isTV || !::web.isInitialized) return super.dispatchKeyEvent(event)
        // Forward a single real key event. WebView handles text editing and the page
        // handles TV focus. Media keys stay on the normal Android media-session path.
        val key = when (event.keyCode) {
            KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_BUTTON_A -> KeyEvent.KEYCODE_ENTER
            KeyEvent.KEYCODE_DPAD_UP, KeyEvent.KEYCODE_DPAD_DOWN,
            KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_DPAD_RIGHT,
            KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER -> event.keyCode
            else -> return super.dispatchKeyEvent(event)
        }
        restoreTVFocus()
        if (event.repeatCount > 0 && (key == KeyEvent.KEYCODE_ENTER || key == KeyEvent.KEYCODE_NUMPAD_ENTER)) return true
        if (key == event.keyCode) return super.dispatchKeyEvent(event)
        return super.dispatchKeyEvent(KeyEvent(event.downTime, event.eventTime, event.action, key,
            event.repeatCount, event.metaState, event.deviceId, event.scanCode, event.flags, event.source))
    }

    private fun back() {
        val page = web.url
        if (page == null || !local(Uri.parse(page))) return navigateBack()
        web.evaluateJavascript("window.__musicDlHandleBack ? window.__musicDlHandleBack() : false") { handled ->
            if (!isDestroyed && !isFinishing && web.url == page && handled != "true") navigateBack()
        }
    }

    private fun navigateBack() {
        if (web.canGoBack()) web.goBack() else finish()
    }

    @Deprecated("Used on Android 12 and below")
    override fun onBackPressed() = back()

    override fun onResume() {
        super.onResume()
        // Re-check when the user returns from Android's special access screen.
        refreshStorageAccess()
        val page = web.url ?: return
        if (rendererGone || !local(Uri.parse(page))) return
        web.evaluateJavascript("!!document.body?.childElementCount") { alive ->
            if (!isDestroyed && !isFinishing && !rendererGone && web.url == page &&
                web.progress == 100 && alive == "false") startServer()
        }
    }

    private fun refreshStorageAccess() {
        if (local(Uri.parse(web.url.orEmpty()))) {
            web.evaluateJavascript("window.musicDlSharedStorageGranted = ${downloads.sharedAccess()};", null)
        }
    }

    override fun onStart() {
        super.onStart()
        bridge.visibility(true)
    }

    override fun onStop() {
        bridge.visibility(false)
        super.onStop()
    }

    override fun onDestroy() {
        bridge.close()
        chooser?.onReceiveValue(null)
        downloads.cancel()
        if (!rendererGone) web.stopLoading()
        (web.parent as? FrameLayout)?.removeView(web)
        web.destroy()
        super.onDestroy()
    }

    private companion object { const val PICK_FILES = 1 }
}
