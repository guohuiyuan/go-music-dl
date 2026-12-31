# MusicDL Android（Kotlin + WebView + Go）

## 构建

涉及 Android、Go 核心或 Web 端的 PR 和 main 推送会运行启动与播放同步测试，并构建 ARM64 精简调试包。正式发布仍构建内置 FFmpeg 的多架构安装包。

使用 Android Studio 打开 `desktop_app/android`，或在**仓库根目录**使用下列脚本。Windows 64 位系统可直接运行 `package_app.bat`，脚本会在启动 Gradle 前检查环境并安装缺失的工具。

- 优先使用已安装的 JDK 21、满足 `go.mod` 的 Go 和 Git。缺少时下载 Temurin JDK、Go 或 MinGit，校验 SHA-256 后解压到 `%LOCALAPPDATA%\MusicDL\toolchains`。后续构建复用缓存，不改系统环境变量。
- SDK 优先读取本目录 `local.properties` 的 `sdk.dir`，也可设置 `ANDROID_HOME` 或 `ANDROID_SDK_ROOT`。未找到现有 SDK 时默认安装到 `%LOCALAPPDATA%\Android\Sdk`。脚本按 `build.gradle.kts` 检查 Platform、Build Tools、NDK 和 platform-tools，仅缺少组件时才调用 `sdkmanager`，没有命令行工具时也会自动下载。若出现许可提示，请阅读后自行确认。
- 首次构建需要联网并预留足够磁盘空间。Gradle Wrapper 自动下载 Gradle。正式签名仍需自行提供密钥。直接使用 Android Studio 或 Gradle 时需自行配置 JDK 21、Go、Git 和 Android SDK。

```bat
package_app.bat debug arm64-v8a full
package_app.bat debug x86_64 lite
package_app.bat release all full
```

```bash
bash desktop_app/android/gradlew -p desktop_app/android -Pabi=arm64-v8a -PwithFFmpeg=true exportDebugApks
bash desktop_app/android/gradlew -p desktop_app/android -Pabi=all -PwithFFmpeg=true exportReleaseApks
```

Windows 脚本和 GitHub Actions 使用相同的 Gradle `exportDebugApks` / `exportReleaseApks` 任务。`package_app.bat` 的参数按顺序为：

| 参数 | 可选值 | 默认 |
| --- | --- | --- |
| 类型 | `debug`、`release` | 配置 `ANDROID_KEYSTORE_FILE` 时为 `release`，否则为 `debug` |
| 架构 | `all`、`arm64-v8a`、`x86_64` | `all` |
| 版本 | `full`、`lite` | `full` |

- Android 8.0+。调试包 ID 为 `com.musicdl.app.util.debug`，正式包为 `com.musicdl.app.util`。`all` 导出 `music-dl.apk`（armeabi-v7a、arm64-v8a、x86、x86_64）、`music-dl_arm64-v8a.apk` 和 `music-dl_x86_64.apk`。精简包前缀为 `music-dl-lite`。默认输出到仓库根目录；可设置 `APK_OUTPUT_DIR`，相对路径从仓库根目录计算。
- `APP_VERSION` 默认 `1.0.0`；`BUILD_NUMBER` 或 `-PbuildNumber` 指定正整数版本码，默认取 Git 提交数。`versionName` 为 `APP_VERSION.BUILD_NUMBER`。使用浅克隆时建议显式传入构建号。
- 正式导出需配置 `ANDROID_KEYSTORE_FILE`（绝对路径或仓库根目录相对路径）、`ANDROID_KEYSTORE_PASSWORD`。多别名或独立密码可配置 `ANDROID_KEY_ALIAS`、`ANDROID_KEY_PASSWORD`。密码通过环境变量传给 `apksigner`，不会拼入命令行。直接运行 `assembleRelease` 仍然生成未签名 APK。
- Gradle 按 ABI 交叉编译 Go 后端。完整版使用 `curl` 从 [SourceForge](https://sourceforge.net/projects/xabe-ffmpeg.mirror/files/executables/) 下载 `ffmpeg-android-<架构>.zip`，支持断点续传和重试。校验 SHA-256 后提取 FFmpeg 和 FFprobe，`libc++_shared.so` 来自项目指定的 Android NDK。
- 离线构建前将所需 ZIP 放到 `desktop_app/android/build/ffmpeg/sourceforge/`。ARM64 选择 `arm64`，模拟器选择 `x86_64`，`all` 还需 `arm` 和 `x86`。Gradle 的 `clean` 会清除此缓存。
- `lite` 不下载 FFmpeg。可用 `FULL_APK_URL` 或 `-PfullApkUrl` 指定完整 APK 的 HTTPS 直链，交给系统下载和安装；两者应具有相同包名及签名，且完整版版本号不低于精简版。
- **GitHub Actions**：单独运行 `Android APK` 可选择架构与版本，导出调试包。正式发布由 `release.yml` 调用，使用 `release` 环境的 `ANDROID_KEYSTORE_BASE64`、`ANDROID_KEYSTORE_PASSWORD` 和可选的别名、密钥密码。正式包和调试包都会检查签名、ABI、Go 后端及工具库。 缺少签名文件或密码时，CI 会发布带 `-debug.apk` 后缀的调试包，包名以 `.debug` 结尾，不能覆盖正式版。

只需 Android Studio 默认的 ARM64 调试构建时，可在 `desktop_app/android` 下执行 `gradlew.bat assembleDebug` 或 `bash gradlew assembleDebug`。直接传 Gradle 参数可使用 `-Pabi=x86_64`、`-Pabi=all`、`-PwithFFmpeg=false`。

## 启动与下载

`Backend.kt` 在单独的工作线程上调用 JNI。Go 先将当前工作目录设为 `filesDir`，配置 `MUSIC_DL_CONFIG_DB=<filesDir>/settings.db`、`MUSIC_DL_COOKIE_FILE=<filesDir>/cookies.json` 和缓存目录，再调用 `appshell.StartDesktopServerAndWait`。Cookie 的实际持久化沿用现有 Go 逻辑，未必单独生成 JSON 文件。

默认打开 `http://127.0.0.1:37777/music/`；端口已占用时换用空闲端口。Activity 重建复用进程内 Go 服务，进程终止时服务也终止。

- **保存到本地目录**：使用 Go 下载队列。首次写入共享目录时，若没有权限，应用会提示你进入下载设置，授权后请重试下载。默认映射至共享存储 `Music/MusicDL`，需要文件访问权限。可通过「打开目录」调用系统文件管理器。
- **浏览器下载**：暂存到应用缓存后，使用系统“另存为”选择器导出，不需要所有文件权限。
- **共享目录**：在 Web 设置 → 下载 → Android 存储权限与 FFmpeg 中按需授权，再将本地下载目录改为 `/sdcard/Music` 并保存。Android 11+ 使用特殊的所有文件访问权限，仅供确实需要直接访问共享路径的用户使用。此模式适用于侧载，商店发行前需复核权限策略。
- 打开同一设置页时，Go 在后台分别执行 `ffmpeg -version` 与 `ffprobe -version`。上游 ARM64 工具的 ELF LOAD 对齐为 4 KiB，16 KiB 页设备需实机确认；Go 库使用 16 KiB 对齐。

## 原生播放与后台策略

- 在设置中开启“播放时统一音量”后，ExoPlayer 的 PCM 音频处理器会分析每首歌约 5 秒的非静音音频，用 1 秒平滑调整增益，再保持不变。内存中最多缓存 500 首，命中时直接应用。未提供可处理 PCM 的音源沿用原音量。验证时可保持音量不变，交替播放较响和较轻的曲目，再切回第一首并关闭开关对比。
- `PlaybackService` 使用 Media3 ExoPlayer、MediaSession 和 `mediaPlayback` 类型前台服务。播放队列、进度、循环、随机、倍速与音量由服务管理。音频通过本机 Go 的 `/music/download?…&stream=1` 播放。音频焦点、耳机断开暂停、播放期间的唤醒锁和媒体通知交给 Media3 管理。
- 通知栏、锁屏和蓝牙耳机使用同一媒体会话；可播放、暂停、切换曲目，支持时可拖动进度。点击通知返回页面。无需扫描蓝牙设备或申请悬浮窗权限。
- 在网页设置里开启 **锁屏 / 蓝牙歌词** 并保存（默认关闭，沿用原蓝牙歌词选项）。服务独立读取本地 Go 的行级 LRC，按播放位置更新系统媒体标题。关闭网页悬浮歌词不影响锁屏歌词。无歌词时保留曲名。锁屏展示样式、刷新频率与可见性取决于系统和设备。
- `PlayerBridge` 仅接收当前本地服务源主框架的消息。[Android 播放桥接](src/main/assets/native-player.js) 通过 WebMessageListener 传递命令和状态，将 APlayer 用作界面，避免双重播放。仅页面可见时周期同步进度，重新进入时优先采用服务内的队列。需要支持文档起始脚本与 WebMessageListener 的 Android System WebView，否则提示升级并回退到网页播放。
- 正在播放时退到后台或划掉任务，播放不依赖 Activity 或网页定时器。暂停后由 Media3 管理前台状态；清空队列停止播放。此策略不是全天保活，不保障纯下载任务常驻，也不在强制停止或系统杀进程后偷偷重启。进程重启使用原网页保存的播放清单，需手动继续播放。

## Android TV

手机和电视使用同一个 APK。Android TV 可从电视桌面启动。32 位 ARM 盒子请选择全 ABI 包。启动后用方向键移动焦点、确认键选择，返回键优先关闭页面弹层。媒体键沿用系统媒体会话。

## 真机验收

1. 首次安装后不授予存储权限，确认首页自动加载、刷新及旋转不重复启动后端。
2. 在下载设置里查看两项工具检测结果；测试下载、歌词和封面嵌入。
3. 测试浏览器下载的取消与导出；验证拒绝共享权限不影响文件选择器，并在授权后验证打开共享目录。
4. 重启后检查设置持久化；授权后再测试 `/sdcard/Music` 读写。
5. 选三首歌，测试播放、拖动、倍速、循环和随机；锁屏后用耳机及系统卡片暂停、继续、上下曲，验证断开耳机时暂停。
6. 开关锁屏歌词，测试无歌词曲目、切歌、快进及关闭浮动歌词后的显示。播放中划掉任务，等待自动切歌，点媒体通知返回，对比曲目和进度，确认没有重复播放。
7. 清空队列，检查播放停止。可通过 `adb shell dumpsys media_session` 和 `adb shell dumpsys activity services com.musicdl.app.util.debug` 检查会话和前台状态。
8. 在电视桌面检查 MusicDL 横幅。只用遥控器完成搜索、选曲和播放，检查输入框编辑、弹窗返回、从系统设置返回后的焦点，以及单次媒体按键只切一首歌。
