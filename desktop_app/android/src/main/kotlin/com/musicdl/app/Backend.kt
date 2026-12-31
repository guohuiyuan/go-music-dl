package com.musicdl.app

import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Environment
import android.provider.DocumentsContract
import android.provider.Settings
import androidx.core.content.FileProvider
import java.io.File
import android.os.Handler
import android.os.Looper
import java.util.concurrent.Executors

/** One Go runtime per app process. Loading Go and polling /healthz must not block the UI. */
internal object Backend {
    @Volatile private lateinit var application: Context

    @androidx.annotation.Keep
    private fun openDirectory(path: String): Int {
        val root = Environment.getExternalStorageDirectory().canonicalPath + "/"
        val dir = File(path).canonicalPath
        if (!dir.startsWith(root)) return -1
        val uri = DocumentsContract.buildDocumentUri(
            "com.android.externalstorage.documents", "primary:" + dir.removePrefix(root))
        application.startActivity(Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, DocumentsContract.Document.MIME_TYPE_DIR)
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION))
        return 1
    }

    // Called by the Go updater after it verifies the release asset.
    @androidx.annotation.Keep
    private fun installUpdate(name: String): Int {
        val app = application
        if (name !in setOf("music-dl.apk", "music-dl_arm64-v8a.apk", "music-dl_x86_64.apk")) return -1
        val apk = File(app.filesDir, "updates/$name")
        if (!apk.isFile) return -1
        if (!app.packageManager.canRequestPackageInstalls()) {
            app.startActivity(Intent(Settings.ACTION_MANAGE_UNKNOWN_APP_SOURCES,
                Uri.parse("package:${app.packageName}")).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
            return 0
        }
        val uri = FileProvider.getUriForFile(app, "${app.packageName}.updates", apk)
        app.startActivity(Intent(Intent.ACTION_VIEW)
            .setDataAndType(uri, "application/vnd.android.package-archive")
            .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_GRANT_READ_URI_PERMISSION))
        return 1
    }

    private val worker = Executors.newSingleThreadExecutor()
    private val main = Handler(Looper.getMainLooper())
    private external fun startNative(files: String, cache: String, libs: String): String

    private external fun checkToolsNative(): Int

    fun checkTools(complete: (Int) -> Unit) {
        worker.execute {
            val result = checkToolsNative()
            main.post { complete(result) }
        }
    }

    fun start(context: Context, ready: (Result<String>) -> Unit) {
        val app = context.applicationContext
        application = app
        worker.execute {
            val result = runCatching {
                System.loadLibrary("musicdl")
                startNative(app.filesDir.absolutePath, app.cacheDir.absolutePath, app.applicationInfo.nativeLibraryDir)
            }
            main.post { ready(result) }
        }
    }
}
