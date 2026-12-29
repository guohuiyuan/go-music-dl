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
