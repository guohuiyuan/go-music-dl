# Windows PowerShell 5.1. package_app.bat validates the build arguments.
param($Task, $Abi, $Full)
$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath "$PSScriptRoot\..\.."
$cache = "$env:LOCALAPPDATA\MusicDL\toolchains"

function Install-ToolZip($name, $url, $hash, $marker) {
    $dest = "$cache\$name"
    if ([IO.File]::Exists("$dest\$marker")) { return $dest }
    if (Test-Path -LiteralPath $dest) { throw "Incomplete cache: rename $dest and retry." }

    Write-Host "[setup] Downloading $name"
    $temp = Join-Path $cache ([guid]::NewGuid().ToString())
    [void][IO.Directory]::CreateDirectory($temp)
    $zip = "$temp\download.zip"
    try {
        $curl = "$env:SystemRoot\System32\curl.exe"
        if ([IO.File]::Exists($curl)) {
            & $curl -q -fsSL --proto '=https' --retry 2 --connect-timeout 20 --max-time 600 -o $zip $url
        }
        if (![IO.File]::Exists($curl) -or $LASTEXITCODE) {
            $ProgressPreference = 'SilentlyContinue'
            [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
            Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $zip -TimeoutSec 600
        }
        $sha = [Security.Cryptography.SHA256]::Create()
        $stream = [IO.File]::OpenRead($zip)
        try { $actual = [BitConverter]::ToString($sha.ComputeHash($stream)).Replace('-', '') }
        finally { $stream.Dispose(); $sha.Dispose() }
        if ($actual -ne $hash) { throw "SHA-256 mismatch for $name" }

        Add-Type -AssemblyName System.IO.Compression.FileSystem
        [IO.Compression.ZipFile]::ExtractToDirectory($zip, "$temp\unpacked")
        if (![IO.File]::Exists("$temp\unpacked\$marker")) { throw "Missing $marker in $name" }
        [IO.Directory]::Move("$temp\unpacked", $dest)
        return $dest
    } finally {
        Remove-Item -LiteralPath $temp -Recurse -Force
    }
}

function Get-ToolRoot($exe) {
    $command = Get-Command $exe -ErrorAction SilentlyContinue
    if ($command) { return (Split-Path (Split-Path $command.Source)) }
}

function Get-VersionValue($text, $key) {
    if ($text -match ('(?m)^\s*' + $key + '\s*(?:=\s*)?"?([\d.]+)')) { return $Matches[1] }
    throw "Missing version: $key"
}

Write-Host '[setup] Checking Android build tools...'
$homes = @($env:JAVA_HOME, "$env:ProgramFiles\Android\Android Studio\jbr", (Get-ToolRoot javac.exe))
$jdk = $homes | Where-Object {
    $_ -and [IO.File]::Exists("$_\bin\javac.exe") -and [IO.File]::Exists("$_\bin\java.exe") -and
    (Select-String -LiteralPath "$_\release" -Pattern '^JAVA_VERSION="21[."]' -Quiet -ErrorAction SilentlyContinue)
} | Select-Object -First 1
if (!$jdk) {
    $dir = Install-ToolZip 'temurin-21.0.13.1-2' 'https://github.com/adoptium/temurin21-binaries/releases/download/jdk-21.0.13.1%2B2/OpenJDK21U-jdk_x64_windows_hotspot_21.0.13.1_2.zip' 'bbebea1469996b276683c9299c227b294f85c847039c82633218186a4ad4fbf2' 'jdk-21.0.13.1+2\bin\javac.exe'
    $jdk = "$dir\jdk-21.0.13.1+2"
}
$env:JAVA_HOME = $jdk
$env:Path = "$jdk\bin;$env:Path"

if (!(Get-Command git.exe -ErrorAction SilentlyContinue)) {
    $dir = Install-ToolZip 'mingit-2.56.1.2' 'https://github.com/git-for-windows/git/releases/download/v2.56.1.windows.2/MinGit-2.56.1.2-64-bit.zip' 'e9a9cad9be796c049d2bf709aadb728d85615011675b8e0c67548bda66f30d28' 'cmd\git.exe'
    $env:Path = "$dir\cmd;$env:Path"
}
$env:GOTOOLCHAIN = 'local'
$minimum = [version](Get-VersionValue (Get-Content go.mod -Raw) 'go')
function Get-GoVersion {
    if ((Get-Command go.exe -ErrorAction SilentlyContinue) -and (go.exe version) -match 'go version go([\d.]+) ') {
        return [version]$Matches[1]
    }
}
if ((Get-GoVersion) -lt $minimum) {
    $dir = Install-ToolZip 'go-1.27.5' 'https://dl.google.com/go/go1.27.5.windows-amd64.zip' 'd32fac0b088b92c35df5c230fd5e8a71f3b68c5196c5c53dd349cbcb989e1847' 'go\bin\go.exe'
    $env:GOROOT = "$dir\go"
    $env:Path = "$env:GOROOT\bin;$env:Path"
    if ((Get-GoVersion) -lt $minimum) { throw "Go $minimum or newer is required." }
}

$paths = @($env:ANDROID_HOME, $env:ANDROID_SDK_ROOT, "$env:LOCALAPPDATA\Android\Sdk", (Get-ToolRoot adb.exe))
$sdk = $paths | Where-Object { $_ -and [IO.Directory]::Exists($_) } | Select-Object -First 1
if (!$sdk) { $sdk = $paths | Where-Object { $_ } | Select-Object -First 1 }
$local = Get-Content "$PSScriptRoot\local.properties" -Raw -Encoding UTF8 -ErrorAction SilentlyContinue
if ($local -match '(?m)^\s*sdk\.dir\s*[:=]\s*(.+?)\s*$') {
    $sdk = $Matches[1].Replace('\:', ':').Replace('\\', '\').Replace('\ ', ' ')
}
$env:ANDROID_HOME = $env:ANDROID_SDK_ROOT = $sdk

$gradle = Get-Content "$PSScriptRoot\build.gradle.kts" -Raw
$platform = Get-VersionValue $gradle 'compileSdk'
$build = Get-VersionValue $gradle 'buildToolsVersion'
$ndk = Get-VersionValue $gradle 'ndkVersion'
$packages = [ordered]@{
    'platform-tools' = 'platform-tools\adb.exe'
    "platforms;android-$platform" = "platforms\android-$platform\android.jar"
    "build-tools;$build" = "build-tools\$build\aapt2.exe", "build-tools\$build\lib\apksigner.jar", "build-tools\$build\zipalign.exe"
    "ndk;$ndk" = "ndk\$ndk\source.properties", "ndk\$ndk\toolchains\llvm\prebuilt\windows-x86_64\bin\clang.exe"
}
function Get-MissingPackages {
    foreach ($key in $packages.Keys) {
        foreach ($file in $packages[$key]) {
            if (![IO.File]::Exists("$sdk\$file")) { $key; break }
        }
    }
}
$missing = @(Get-MissingPackages)
if ($missing.Count) {
    $manager = Get-ChildItem "$sdk\cmdline-tools\*\bin\sdkmanager.bat" -ErrorAction SilentlyContinue |
        Sort-Object LastWriteTime -Descending | Select-Object -First 1 -ExpandProperty FullName
    if (!$manager) {
        $dir = Install-ToolZip 'android-cli-13114758' 'https://dl.google.com/android/repository/commandlinetools-win-13114758_latest.zip' '98b565cb657b012dae6794cefc0f66ae1efb4690c699b78a614b4a6a3505b003' 'cmdline-tools\bin\sdkmanager.bat'
        $manager = "$dir\cmdline-tools\bin\sdkmanager.bat"
    }
    [void][IO.Directory]::CreateDirectory($sdk)
    Write-Host "[setup] Installing $missing. Review licenses if prompted."
    & $manager "--sdk_root=$sdk" --install @missing
    if ($LASTEXITCODE -or (Get-MissingPackages)) { throw "SDK installation incomplete: $missing" }
}

Write-Host "[setup] Building with $sdk (Android $platform, Build Tools $build, NDK $ndk)"
& "$PSScriptRoot\gradlew.bat" -p $PSScriptRoot "-Pabi=$Abi" "-PwithFFmpeg=$Full" $Task
exit $LASTEXITCODE
