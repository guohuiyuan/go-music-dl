package com.musicdl.app

import android.Manifest.permission.READ_EXTERNAL_STORAGE
import android.Manifest.permission.WRITE_EXTERNAL_STORAGE
import android.app.AlertDialog
import android.app.DownloadManager
import android.content.ActivityNotFoundException
import android.content.Intent
import android.content.pm.PackageManager.PERMISSION_GRANTED
import android.net.Uri
import android.os.Build
import android.os.Environment
import android.provider.Settings
import android.webkit.URLUtil
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import kotlin.concurrent.thread

/** The Go queue writes paths. Browser downloads use the system picker instead. */
internal class Downloads(private val activity: MainActivity) {
    private var pending: File? = null
    private var video: String? = null

    fun sharedAccess() = if (Build.VERSION.SDK_INT >= 30) {
        Environment.isExternalStorageManager()
    } else {
        activity.checkSelfPermission(WRITE_EXTERNAL_STORAGE) == PERMISSION_GRANTED
    }

    fun settings() {
        val installed = listOf("libffmpeg.so", "libffprobe.so").all {
            File(activity.applicationInfo.nativeLibraryDir, it).canExecute()
        }
        val shared = sharedAccess()
        val info = buildString {
            appendLine(if (installed) "FFmpeg / FFprobe：已内置" else "未内置 FFmpeg，元数据写入可能不可用。")
            appendLine("共享目录：" + if (shared) "已授权" else "未授权")
            appendLine()
            appendLine("使用共享目录（如 /sdcard/Music）需要文件访问权限。浏览器下载可直接选择保存位置。")
            append("\n授权后可在网页设置中选择其他共享目录并保存。")
            if (Build.VERSION.SDK_INT >= 30) append("此授权允许访问所有文件。")
        }
        val dialog = AlertDialog.Builder(activity).setTitle("Android 下载设置").setMessage(info)
            .setPositiveButton("完成", null)
            .setNeutralButton(if (shared) "管理权限" else "授权共享目录") { _, _ -> manageStorage() }
        if (!installed && BuildConfig.FULL_APK_URL.isNotEmpty()) {
            dialog.setNegativeButton("下载含 FFmpeg 的完整版") { _, _ -> downloadFullVersion() }
        }
        val shown = dialog.show()
        if (installed) {
            shown.setMessage("正在检测 FFmpeg / FFprobe…\n\n" + info.substringAfter('\n'))
            Backend.checkTools { status ->
                if (shown.isShowing) {
                    val result = when (status) {
                        0 -> "FFmpeg / FFprobe：运行正常"
                        1 -> "FFmpeg 无法运行，请检查设备兼容性。"
                        else -> "FFprobe 无法运行，请检查设备兼容性。"
                    }
                    shown.setMessage(result + "\n" + info.substringAfter('\n'))
                }
            }
        }
    }

    private fun manageStorage() {
        val app = Uri.parse("package:${activity.packageName}")
        if (Build.VERSION.SDK_INT < 30 && !sharedAccess()) {
            activity.requestPermissions(arrayOf(READ_EXTERNAL_STORAGE, WRITE_EXTERNAL_STORAGE), STORAGE)
            return
        }
        try {
            val action = if (Build.VERSION.SDK_INT >= 30) Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION
                else Settings.ACTION_APPLICATION_DETAILS_SETTINGS
            activity.startActivityForResult(Intent(action, app), STORAGE)
        } catch (_: ActivityNotFoundException) {
            activity.toast("请在系统设置中管理 MusicDL 的文件访问权限")
        }
    }

    // Modern Android doesn't allow executing downloaded tools from filesDir. On a lite
    // build, fetch a signed full APK and let the user confirm the update in Android.
    private fun downloadFullVersion() {
        val request = DownloadManager.Request(Uri.parse(BuildConfig.FULL_APK_URL))
            .setTitle("MusicDL 完整版（含 FFmpeg）")
            .setMimeType("application/vnd.android.package-archive")
            .setNotificationVisibility(DownloadManager.Request.VISIBILITY_VISIBLE_NOTIFY_COMPLETED)
            .setDestinationInExternalFilesDir(activity, Environment.DIRECTORY_DOWNLOADS, "MusicDL-${System.currentTimeMillis()}.apk")
        runCatching { activity.getSystemService(DownloadManager::class.java).enqueue(request) }
            .onSuccess { activity.toast("下载完成后，点击系统下载通知确认安装完整版") }
            .onFailure { activity.toast("不能启动系统下载：${it.message}") }
    }

    // Fetch once to the app cache so the picker sees the real filename and audio
    // format from Go, even when the source changes quality or file extension.
    fun save(url: String) {
        val uri = Uri.parse(url)
        val render = uri.lastPathSegment?.takeIf { uri.path?.startsWith("/music/videos/") == true }
        if (pending != null) {
            if (video != render) activity.videoSaved(render, "请先完成当前文件的保存")
            activity.toast("请先完成当前文件的保存")
            return
        }
        val file = runCatching { File.createTempFile("export-", ".tmp", activity.cacheDir) }
            .getOrElse {
                activity.videoSaved(render, "无法创建缓存文件")
                activity.toast("无法创建缓存文件")
                return
            }
        video = render
        pending = file
        activity.toast("正在准备文件…")
        thread(name = "musicdl-export") {
            val result = runCatching {
                val http = URL(url).openConnection() as HttpURLConnection
                try {
                    http.connectTimeout = 10000
                    http.readTimeout = 120000
                    http.instanceFollowRedirects = false
                    check(http.responseCode == 200) { "HTTP ${http.responseCode}" }
                    val mime = http.contentType?.substringBefore(';') ?: "application/octet-stream"
                    val disposition = http.getHeaderField("Content-Disposition").orEmpty()
                    val encoded = disposition.substringAfter("filename*=UTF-8''", "").substringBefore(';')
                    val name = if (encoded.isNotEmpty()) Uri.decode(encoded) else URLUtil.guessFileName(url, disposition, mime)
                    http.inputStream.use { input -> file.outputStream().use { input.copyTo(it) } }
                    if (http.contentLengthLong >= 0) check(file.length() == http.contentLengthLong) { "文件传输不完整" }
                    Intent(Intent.ACTION_CREATE_DOCUMENT).apply {
                        addCategory(Intent.CATEGORY_OPENABLE)
                        type = mime
                        putExtra(Intent.EXTRA_TITLE, File(name).name)
                    }
                } finally {
                    http.disconnect()
                }
            }
            activity.runOnUiThread {
                if (activity.isDestroyed || activity.isFinishing) {
                    cancel()
                } else {
                    result.mapCatching { activity.startActivityForResult(it, SAVE) }.onFailure {
                        cancel(it.message ?: "下载失败")
                        activity.toast("下载失败：${it.message}")
                    }
                }
            }
        }
    }

    fun cancel(message: String = "已取消保存，可重新导出") {
        activity.videoSaved(video, message)
        video = null
        pending?.delete()
        pending = null
    }

    fun saveTo(destination: Uri?) {
        if (destination?.scheme != "content") return cancel()
        val file = pending ?: return
        val render = video
        video = null
        pending = null
        val resolver = activity.contentResolver
        thread(name = "musicdl-save") {
            val result = runCatching {
                file.inputStream().use { input ->
                    requireNotNull(resolver.openOutputStream(destination, "wt")).use { input.copyTo(it) }
                }
            }
            file.delete()
            activity.runOnUiThread {
                activity.videoSaved(render, result.exceptionOrNull()?.let { it.message ?: "保存失败" })
                activity.toast(result.fold({ "已保存文件" }, { "文件保存失败：${it.message}" }))
            }
        }
    }

    companion object {
        const val STORAGE = 2
        const val SAVE = 3
    }
}
