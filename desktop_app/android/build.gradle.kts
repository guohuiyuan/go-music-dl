import java.nio.file.Files
import java.nio.file.StandardCopyOption.REPLACE_EXISTING
import java.security.MessageDigest
import java.util.zip.ZipFile

plugins {
    id("com.android.application") version "9.1.0"
}

dependencies {
    val media3 = "1.7.1"
    implementation("androidx.media3:media3-exoplayer:$media3")
    implementation("androidx.media3:media3-session:$media3")
    implementation("androidx.webkit:webkit:1.12.1")
}

val abi = providers.gradleProperty("abi").getOrElse("arm64-v8a")
val targets = mapOf(
    "arm64-v8a" to ("arm64" to "aarch64-linux-android"),
    "x86_64" to ("amd64" to "x86_64-linux-android"),
    "armeabi-v7a" to ("arm" to "armv7a-linux-androideabi"),
    "x86" to ("386" to "i686-linux-android")
)
require(abi in setOf("arm64-v8a", "x86_64", "all")) { "Use -Pabi=arm64-v8a, x86_64 or all" }
val abis = if (abi == "all") targets.keys else setOf(abi)
val withFFmpeg = providers.gradleProperty("withFFmpeg").getOrElse("true").toBooleanStrict()
val fullApk = providers.gradleProperty("fullApkUrl").orElse(providers.environmentVariable("FULL_APK_URL")).orNull.orEmpty()
require(fullApk.isEmpty() || fullApk.matches(Regex("https://[a-zA-Z0-9./_~-]+"))) { "Use an HTTPS fullApkUrl" }
val appVersion = providers.environmentVariable("APP_VERSION").getOrElse("1.0.0")
require(appVersion.matches(Regex("[0-9]+([.][0-9]+){0,2}"))) { "Invalid APP_VERSION: $appVersion" }
val gitCount = providers.exec {
    commandLine("git", "rev-list", "--count", "HEAD")
    isIgnoreExitValue = true
}.standardOutput.asText.map { it.trim().ifEmpty { "1" } }
val buildNumber = providers.gradleProperty("buildNumber")
    .orElse(providers.environmentVariable("BUILD_NUMBER")).orElse(gitCount).get().toInt()
require(buildNumber in 1..2100000000) { "Invalid Android buildNumber: $buildNumber" }
val api = 26
val generated = layout.buildDirectory.dir("generated")
val repo = file("../..")

android {
    namespace = "com.musicdl.app"
    compileSdk = 35
    buildToolsVersion = "36.0.0"
    ndkVersion = "28.2.13676358"
    defaultConfig {
        applicationId = "com.musicdl.app.util"
        minSdk = api
        targetSdk = 35
        versionCode = buildNumber
        versionName = "$appVersion.$buildNumber"
        if (abi != "all") ndk { abiFilters += abis }
        buildConfigField("String", "FULL_APK_URL", "\"$fullApk\"")
    }
    if (abi == "all") splits.abi {
        isEnable = true
        reset()
        include(*abis.toTypedArray())
        isUniversalApk = true
    }
    // A developer-signed build should not require uninstalling a production app.
    buildTypes.named("debug") { applicationIdSuffix = ".debug" }
    buildFeatures { buildConfig = true }
    sourceSets["main"].apply {
        res.directories.add(generated.get().dir("icons").asFile.absolutePath)
        jniLibs.directories.add(generated.get().dir("goLibs/$abi").asFile.absolutePath)
        if (withFFmpeg) jniLibs.directories.add(generated.get().dir("ffmpegLibs/$abi").asFile.absolutePath)
    }
    // FFmpeg is launched by os/exec and must be extracted into nativeLibraryDir.
    packaging.jniLibs {
        useLegacyPackaging = true
        keepDebugSymbols += "**/*.so"
    }
}

val host = when {
    System.getProperty("os.name").startsWith("Windows") -> "windows-x86_64"
    System.getProperty("os.name").startsWith("Mac") -> "darwin-x86_64"
    else -> "linux-x86_64"
}
val sdk = androidComponents.sdkComponents.sdkDirectory.get().asFile
val ndk = sdk.resolve("ndk/${android.ndkVersion}")
val suffix = if (host.startsWith("windows")) ".cmd" else ""
val buildBackend = abis.map { target ->
    val (arch, triple) = targets.getValue(target)
    val clang = ndk.resolve("toolchains/llvm/prebuilt/$host/bin/$triple$api-clang$suffix")
    tasks.register<Exec>("buildBackend_$arch") {
        val output = generated.get().file("goLibs/$abi/$target/libmusicdl.so").asFile
        doFirst {
            check(clang.isFile) { "Missing Android NDK compiler: $clang" }
            output.parentFile.mkdirs()
        }
        // Let Go's build cache track transitive imports, embedded Web assets and compiler flags.
        environment("GOWORK", "off")
        environment("GOOS", "android")
        environment("GOARCH", arch)
        if (arch == "arm") environment("GOARM", "7")
        environment("CGO_ENABLED", "1")
        environment("CC", "\"${clang.absolutePath}\"")
        commandLine("go", "build", "-p", "4", "-mod=readonly", "-buildmode=c-shared", "-trimpath",
            "-ldflags=-s -w -extldflags=-Wl,-z,max-page-size=16384", "-o", output, "./backend")
    }
}

val prepareIcon = tasks.register<Sync>("prepareIcon") {
    from(repo.resolve("winres/icon_256x256.png"))
    into(generated.map { it.dir("icons/drawable-nodpi") })
}

// SourceForge Xabe.FFmpeg archives contain the two executables at the ZIP root.
val prepareFFmpeg = tasks.register("prepareFFmpeg") {
    val archives = mapOf(
        "arm64-v8a" to ("arm64" to "e56c3f0ef7bf77be771ad23a4dbc10b3de6cebf8af77d9fc818488cdb6a57ec7"),
        "armeabi-v7a" to ("arm" to "22df3849470d4e682f556aa51d535b580f7de8fca5ddaac63de69b2f5d1c2b0c"),
        "x86" to ("x86" to "53c4dc05c68e6d5d90abfaef69c6ef2d7dc5902642db046cd46db86ee6159463"),
        "x86_64" to ("x86_64" to "d8c92bf3cdf067c259756bc289d5ceb11fb33cec21d690a010a44eb03505a955")
    )
    val cache = layout.buildDirectory.dir("ffmpeg/sourceforge").get().asFile
    val output = generated.get().dir("ffmpegLibs/$abi").asFile
    val offline = gradle.startParameter.isOffline
    val cxxLibs = abis.associateWith { target ->
        val triple = if (target == "armeabi-v7a") "arm-linux-androideabi" else targets.getValue(target).second
        ndk.resolve("toolchains/llvm/prebuilt/$host/sysroot/usr/lib/$triple/libc++_shared.so")
    }
    inputs.files(cxxLibs.values)
    inputs.property("checksums", abis.map { archives.getValue(it).second })
    outputs.dir(output)
    doLast {
        fun verified(file: File, digest: String): Boolean {
            if (!file.isFile) return false
            val hash = MessageDigest.getInstance("SHA-256")
            file.inputStream().use { input ->
                val buffer = ByteArray(65536)
                while (true) {
                    val n = input.read(buffer)
                    if (n < 0) break
                    hash.update(buffer, 0, n)
                }
            }
            return hash.digest().joinToString("") { "%02x".format(it) } == digest
        }

        fun download(archive: File, digest: String) {
            val url = "https://sourceforge.net/projects/xabe-ffmpeg.mirror/files/executables/${archive.name}/download"
            val part = cache.resolve("${archive.name}.part")
            for (attempt in 1..6) {
                logger.lifecycle("Downloading ${archive.name} from SourceForge ($attempt/6)")
                val status = ProcessBuilder(
                    "curl", "-q", "-fsSL", "--connect-timeout", "30", "--max-time", "900",
                    "--speed-limit", "1024", "--speed-time", "60", "--continue-at", "-",
                    "--output", part.absolutePath, url
                ).inheritIO().start().waitFor()
                if (verified(part, digest)) {
                    Files.move(part.toPath(), archive.toPath(), REPLACE_EXISTING)
                    return
                }
                // A bad full response or a rejected byte range needs a fresh download.
                if (status == 0 || status == 33 || status == 22) part.delete()
                if (attempt < 6) Thread.sleep(2000L * attempt)
            }
            error("SourceForge download or SHA-256 verification failed: ${archive.name}")
        }

        cache.mkdirs()
        for (target in abis) {
            val (arch, digest) = archives.getValue(target)
            val archive = cache.resolve("ffmpeg-android-$arch.zip")
            if (!verified(archive, digest)) {
                check(!offline) { "Missing verified FFmpeg cache: $archive (SHA-256 $digest)" }
                download(archive, digest)
            }
            val dir = output.resolve(target)
            dir.mkdirs()
            ZipFile(archive).use { zip ->
                for (tool in listOf("ffmpeg", "ffprobe")) {
                    val entry = requireNotNull(zip.getEntry(tool)) { "Missing $tool in $archive" }
                    zip.getInputStream(entry).use { input ->
                        dir.resolve("lib$tool.so").outputStream().use { input.copyTo(it) }
                    }
                }
            }
            cxxLibs.getValue(target).copyTo(dir.resolve("libc++_shared.so"), overwrite = true)
        }
    }
}

tasks.named("preBuild") {
    dependsOn(buildBackend, prepareIcon)
    if (withFFmpeg) dependsOn(prepareFFmpeg)
}

// The same export path is used by Windows, Unix and Actions. Keep assembleRelease
// unsigned for Android Studio; only an explicit exportReleaseApks signs anything.
val apkSigner = sdk.resolve("build-tools/${android.buildToolsVersion}/lib/apksigner.jar")
val outputDir = repo.resolve(providers.environmentVariable("APK_OUTPUT_DIR").getOrElse("."))
val exports = if (abi == "all") listOf("universal", "arm64-v8a", "x86_64") else listOf(abi)

fun runSigner(vararg args: String) {
    check(apkSigner.isFile) { "Missing Android build tools: $apkSigner" }
    val javaBin = File(System.getProperty("java.home"), "bin/java" + if (host.startsWith("windows")) ".exe" else "")
    val result = ProcessBuilder(javaBin.path, "-jar", apkSigner.path, *args).inheritIO().start().waitFor()
    check(result == 0) { "apksigner ${args.first()} failed (exit $result)" }
}

fun verifyPackage(apk: File, expected: Set<String>) {
    ZipFile(apk).use { zip ->
        val paths = zip.entries().asSequence().map { it.name }.toList()
        val packaged = paths.filter { it.startsWith("lib/") && it.endsWith(".so") }.map { it.split('/')[1] }.toSet()
        check(packaged == expected) { "Unexpected native architectures in ${apk.name}: $packaged, expected $expected" }
        check(paths.none { it.startsWith("assets/ffmpeg/") }) { "Tools must be extracted under lib/<abi>" }
        for (arch in expected) {
            val prefix = "lib/$arch/"
            check((zip.getEntry(prefix + "libmusicdl.so")?.size ?: 0) > 0) { "Missing Go backend for $arch" }
            for (tool in listOf("libffmpeg.so", "libffprobe.so", "libc++_shared.so")) {
                val entry = zip.getEntry(prefix + tool)
                if (withFFmpeg) check(entry != null && entry.size >= 1048576) { "Missing or truncated $prefix$tool" }
                else check(entry == null) { "Unexpected $prefix$tool in lite APK" }
            }
        }
    }
    runSigner("verify", apk.path)
}

for (variant in listOf("Debug", "Release")) {
    val release = variant == "Release"
    val type = variant.lowercase()
    val inputDir = layout.buildDirectory.dir("outputs/apk/$type")
    // Incremental APK updates can leave large gaps when native libraries grow.
    // Recreate only the APK containers on export, before Gradle checks package outputs.
    val resetApks = tasks.register<Delete>("reset${variant}ApkContainers") {
        delete(inputDir.map { it.asFileTree.matching { include("MusicDL-*.apk", "MusicDL-*.apk.idsig") } })
    }
    tasks.matching { it.name == "package$variant" }.configureEach {
        mustRunAfter(resetApks)
    }
    tasks.register("export${variant}Apks") {
        dependsOn(resetApks)
        group = "distribution"
        dependsOn("assemble$variant")
        doLast {
            val signing = mutableListOf<String>()
            if (release) {
                val key = System.getenv("ANDROID_KEYSTORE_FILE")?.takeIf { it.isNotBlank() }?.let { repo.resolve(it) }
                check(key != null && key.isFile && !System.getenv("ANDROID_KEYSTORE_PASSWORD").isNullOrEmpty()) {
                    "Release requires ANDROID_KEYSTORE_FILE and ANDROID_KEYSTORE_PASSWORD"
                }
                signing += listOf("sign", "--ks", key.absolutePath, "--ks-pass", "env:ANDROID_KEYSTORE_PASSWORD")
                System.getenv("ANDROID_KEY_ALIAS")?.takeIf { it.isNotBlank() }?.let { signing += listOf("--ks-key-alias", it) }
                val pass = if (System.getenv("ANDROID_KEY_PASSWORD").isNullOrEmpty()) "ANDROID_KEYSTORE_PASSWORD" else "ANDROID_KEY_PASSWORD"
                signing += listOf("--key-pass", "env:$pass", "--v4-signing-enabled", "false")
            }
            val staged = exports.map { arch ->
                val split = if (abi == "all") "-$arch" else ""
                val suffix = if (release) "release-unsigned" else "debug"
                val input = inputDir.get().file("MusicDL$split-$suffix.apk").asFile
                check(input.isFile) { "Expected Gradle output not found: $input" }
                val label = if (arch == "universal") "" else "_$arch"
                val name = if (withFFmpeg) "music-dl$label.apk" else "music-dl-lite$label.apk"
                val apk = temporaryDir.resolve(name)
                if (release) runSigner(*signing.toTypedArray(), "--out", apk.path, input.path)
                else input.copyTo(apk, overwrite = true)
                verifyPackage(apk, if (arch == "universal") targets.keys else setOf(arch))
                apk
            }
            outputDir.mkdirs()
            for (apk in staged) {
                val destination = outputDir.resolve(apk.name)
                Files.copy(apk.toPath(), destination.toPath(), REPLACE_EXISTING)
                logger.lifecycle("Exported $type v$buildNumber: $destination")
            }
        }
    }
}
