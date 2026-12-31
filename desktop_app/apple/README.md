# MusicDL for iOS / iPadOS

只生成 iPhone 和 iPad 应用（iOS 16+）。SwiftUI 管理应用生命周期，WKWebView 显示 Go 内嵌页面，AVPlayer 独立维护队列和系统媒体状态。无 macOS 客户端目标，不依赖 Android SDK。

## 构建与验证

推送到 main 或提交 PR 涉及 iOS、Go 核心或网页代码时，CI 自动运行后端、监听恢复、目录、网页设置和音频路由测试，再通过根目录脚本生成未签名 IPA。打包时检查归档完整性、应用标识、版本、后台音频、文件共享、可执行文件和网页桥接资源，并校验根目录 IPA 的 SHA-256。

真机验证时用相同签名团队和应用标识覆盖安装，确认设置、Cookie 和收藏仍可用。播放时锁屏再返回，检查进度、队列和页面是否保留。若网页进程被回收，应先重载上次页面，失败后回首页。在设置和本地歌曲列表分别打开文件位置，确认系统选择器进入对应目录。

## Windows 远程构建

在 GitHub Actions 的 **iOS IPA** 工作流中选择分支和构建目标，完成后下载 `music-dl-ios` 产物。也可执行 `gh workflow run ios.yml --ref main -f target=all`。

## Mac 本地构建

默认应用标识为 `com.guohuiyuan.musicdl`。本地通过环境变量 `IOS_APP_ID` 覆盖，GitHub Actions 读取同名仓库变量。覆盖安装时请沿用原标识及签名团队。

需要 macOS、完整 Xcode（已选择开发者目录和 iOS SDK）、Go（见仓库 `go.mod`）、Git 和 Homebrew。首次运行 `bash package_ios.sh` 会自动安装缺少的构建工具（含 XcodeGen）并打包真机版。从**仓库根目录**执行：

```bash
bash package_ios.sh                 # 检查并补齐工具，然后执行 device
bash package_ios.sh simulator       # 模拟器 arm64 + x86_64
bash package_ios.sh all             # 两类产物
bash package_ios.sh generate        # 生成全架构 XCFramework 和 Xcode 工程，不打包
open desktop_app/apple/MusicDL.xcodeproj
```

构建后会在仓库根目录额外保存一份真机 IPA 和校验文件、模拟器 ZIP 或签名导出的 IPA。同名副本会被覆盖。

- `device` → `desktop_app/apple/build/music-dl-ios-unsigned.ipa`。同目录生成对应的 `.ipa.sha256` 校验文件。这是未签名真机包，**不能直接安装**。
- `simulator` → `desktop_app/apple/build/music-dl-ios-simulator.zip`。解压后将 `MusicDL.app` 拖入已启动的模拟器，不能装在真机上。
- `generate` 后在 Xcode 选择 `MusicDL-iOS` scheme。若上次只构建了单一平台，切换真机/模拟器前重新执行 `generate`。修改 Go 包或内嵌网页后也要重新生成。Xcode 工程和中间文件不入库，持久工程设置修改 `project.yml`。
- 优先使用 `APP_VERSION`，未指定时从 GitHub Actions 的 `v1.2.3` 格式标签读取版本号，其余情况读取 `core/version.go` 的 `AppVersion`，`BUILD_NUMBER` 默认 Git 提交数。例：`APP_VERSION=1.2.0 BUILD_NUMBER=500 bash package_ios.sh device`。

### 本地签名与导出

使用自己的证书、团队、Bundle ID 和与分发渠道匹配的 ExportOptions.plist。先在 Xcode 登录对应开发账号，再执行：

```bash
TEAM_ID=YOUR_TEAM_ID IOS_APP_ID=com.example.musicdl \
EXPORT_OPTIONS="$HOME/private/ExportOptions.plist" \
bash package_ios.sh archive
```

输出 `build/MusicDL.xcarchive` 和 `build/export/`。脚本开启自动签名，允许 Xcode 更新对应的描述文件。GitHub Actions 的 **iOS IPA** 工作流仅提供未签名真机包或模拟器包，无需 Apple 证书，不执行模拟器测试、签名或上传 TestFlight。推送 `v*` 标签时，由 `release.yml` 调用真机打包并将未签名 IPA 附加到对应 Release。

## 运行方式与限制

- `Scripts/build-core.sh` 按目标 SDK 构建 Go `c-archive`。只有模拟器的两种架构会用 `lipo` 合并，再由 Xcode 生成静态 `MusicDLCore.xcframework`。`Scripts/build-ios.sh` 生成 Xcode 工程并打包。[iOS 播放桥接](iOS/ios-bridge.js) 通过 WKWebView 传递播放命令并按页面标识接收状态，由 APlayer 显示播放状态。
- Go 进程内服务优先绑定 `127.0.0.1:37777`，冲突时切换空闲端口。健康检查通过后加载 `/music/`，除健康检查外需会话 Cookie，不开启局域网监听。沿用上游 `Library/Application Support/` 下的 `settings.db`、`cookies.json` 和 `favorites.db`。
- 在设置中开启“播放时统一音量”后，AVPlayer 的音轨处理回调会分析每首歌约 5 秒的非静音音频，用 1 秒平滑调整增益，再保持不变。内存中最多缓存 500 首，命中时直接应用。未提供可处理 PCM 的音源沿用原音量。验证时可保持音量不变，交替播放较响和较轻的曲目，再切回第一首并关闭开关对比。
- 播放时支持后台音频、系统媒体键、蓝牙、控制中心和锁屏。开启“锁屏 / 蓝牙歌词”后，以 AVPlayer 时间同步 LRC，当前行显示为媒体标题。暂停、应用挂起或被终止后不保证下载继续执行。
- 默认下载到 `Documents/Downloads`，可设置其他相对目录。“打开已保存的下载目录”和本地歌曲定位使用系统文件选择器，无法弹出时显示文件路径。支持原始音频、独立 LRC 和封面；通过内置 FFmpegKitNext 处理元数据、媒体探测和视频导出。

在下载设置中可以选择内嵌封面和歌词。开启视频导出后，从歌曲详情发起渲染，完成后点击下载保存 MP4。导出页在应用内打开，返回播放器会保留原队列。

## FFmpegKitNext

固定使用 v9.1.0（6eb6061ca3b4c7b1d20402709f58a65679b0925a）。在仓库根目录执行以下命令。

```bash
bash package_ios.sh help             # 列出命令
bash package_ios.sh ffmpeg tools     # 首次安装 Homebrew 构建依赖和 XcodeGen
bash package_ios.sh ffmpeg download  # 仅下载并校验上游仓库版本
bash package_ios.sh ffmpeg build     # 自动下载并编译本地 Swift 包
bash package_ios.sh ffmpeg package   # 自动构建并导出依赖 ZIP，不生成 IPA
bash package_ios.sh device           # 自动准备依赖并生成未签名 IPA
```

无参数运行会检查工具，已安装的会跳过。显式指定 device 等目标时沿用原来的打包流程。首次编译需要联网获取 FFmpeg 等源码。所有模式共用一份真机 arm64 和模拟器 arm64、x86_64 的本地包，启用 VideoToolbox、AudioToolbox 和 zlib。

本地包在 `desktop_app/apple/build/ffmpeg-kit`，单独导出的文件为同目录上一级的 `ffmpeg-kit-next-v9.1.0-ios.zip`。构建脚本、工具链或主机架构变化会触发重编。更新版本时同时修改 `Scripts/ffmpeg-ios.sh` 的 tag 和 revision。发布流程复用 ios.yml 的缓存与构建步骤。
