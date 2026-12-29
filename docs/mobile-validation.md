# 第一批 · Android 和 iOS 原生客户端

本提交可单独合并。共享 Web 歌词渲染保持上游版本。保留上游测试和 CI，原 Gio 移动宿主专用测试随宿主移除，新增 Android、iOS Go 后端测试、Kotlin 歌词测试和播放器桥接测试。

## 从仓库根目录验证

```sh
go build ./...
go test ./...
node --test internal/web/source_selection.test.cjs
cd desktop_app/android
npm install --prefix build/web-test --no-save --ignore-scripts jsdom@26.1.0
node --test src/test/player.test.cjs
bash gradlew -Pabi=arm64-v8a -PwithFFmpeg=true testDebugUnitTest exportDebugApks
cd ../..
```

Windows 可用 `gradlew.bat` 代替 `bash gradlew`。如果项目和临时目录位于不同盘符，在当前 PowerShell 会话执行以下命令后重跑测试，避免跨盘计算相对路径失败。

```powershell
$env:TEMP = (New-Item -Force -ItemType Directory .\desktop_app\android\build\test-tmp).FullName
$env:TMP = $env:TEMP
```

Android 首次配置可执行 `package_app.bat debug arm64-v8a full`。另用 `lite` 检查无 FFmpeg 的导出及提示。安装调试包后测试搜索、播放、切歌、耳机断开、锁屏控制、切后台、恢复队列、共享目录授权与打开目录、系统另存为。正式覆盖安装需相同包名和签名，版本号不得回退。调试包带 .debug 后缀。

## iOS 构建与验收

在有 Xcode、XcodeGen 和 Go 的 macOS 上执行以下命令，或使用 iOS IPA 工作流的 all 模式。

```sh
bash package_ios.sh all
cd desktop_app/apple/build
/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' DerivedData/Build/Products/Release-iphoneos/MusicDL.app/Info.plist
```

默认应为 `com.guohuiyuan.musicdl`。用 `IOS_APP_ID=com.example.musicdl` 前缀重跑构建检查覆盖值。CI 读取同名仓库变量。模拟器验证首次启动、搜索与播放，真机使用原团队和原标识签名后覆盖安装，确认设置、收藏、下载文件和锁屏控制。签名导出见 [iOS 说明](../desktop_app/apple/README.md)。

# 第二批 · 共享歌词同步

在第一批上追加。原生播放器时钟根据实际倍速插值，在暂停、缓冲或跳转时重新校准。浮动歌词和详情歌词按需刷新，页面隐藏时暂停渲染。无需更改歌词文件格式或数据库。

## 构建和自动验证

复用第一批安装的 jsdom。在仓库根目录执行，Windows 跨盘环境沿用前文临时目录设置。

```sh
go build ./...
go test ./...
node --check internal/web/templates/static/js/app.js
node --check internal/web/templates/static/js/videogen.js
node --test internal/web/source_selection.test.cjs
cd desktop_app/android
node --test src/test/player.test.cjs
bash gradlew -Pabi=arm64-v8a -PwithFFmpeg=true testDebugUnitTest exportDebugApks
cd ../..
bash package_ios.sh all
```

最后一行在 macOS 上执行。播放器测试共 8 项，覆盖两端桥接、队列、播放控制、歌词同步、iOS 页面隔离与音量控制。Go 测试包含上游 .elrc 导出和增强歌词回归用例。

## 手动回归

用同一份本地音频和已知时间戳的普通及逐字歌词，在独立 Web、桌面、Android 和 iOS 上分别检查。

1. 在两行中间暂停再播放，切换 0.5、1、2 倍速，确认高亮随播放位置变化，缓冲和暂停时停止。
2. 跨多行前进再回退，检查详情页已唱字、浮动行与进度条同步。切到无歌词歌曲后不残留上一首内容。
3. 隐藏页面再恢复，检查首帧定位。锁屏切歌后回到前台，检查队列与歌词一致。
4. 切换 .elrc 保存选项并导出，核对文件名和内容，确认播放及桌面歌词显示不受影响。
