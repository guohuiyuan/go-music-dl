@echo off
setlocal EnableExtensions DisableDelayedExpansion
cd /d "%~dp0" || exit /b 1
set "APP=desktop_app\android"
set "TASK=exportDebugApks"
if defined ANDROID_KEYSTORE_FILE set "TASK=exportReleaseApks"
if /i "%~1"=="debug" set "TASK=exportDebugApks"
if /i "%~1"=="release" set "TASK=exportReleaseApks"
if not "%~1"=="" if /i not "%~1"=="debug" if /i not "%~1"=="release" goto usage
set "ABI=%~2"
if not defined ABI set "ABI=all"
if not "%ABI%"=="all" if not "%ABI%"=="arm64-v8a" if not "%ABI%"=="x86_64" goto usage
set "FULL=true"
if /i "%~3"=="lite" set "FULL=false"
if not "%~3"=="" if /i not "%~3"=="lite" if /i not "%~3"=="full" goto usage
if not "%~4"=="" goto usage
if "%TASK%"=="exportReleaseApks" (
    if not defined ANDROID_KEYSTORE_FILE goto missingKey
    if not exist "%ANDROID_KEYSTORE_FILE%" goto missingKey
    if not defined ANDROID_KEYSTORE_PASSWORD goto missingKey
)
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%APP%\build-windows.ps1" -Task "%TASK%" -Abi "%ABI%" -Full "%FULL%"
exit /b %ERRORLEVEL%

:usage
echo Usage: package_app.bat [debug^|release] [all^|arm64-v8a^|x86_64] [full^|lite]
exit /b 2

:missingKey
echo ERROR: Set ANDROID_KEYSTORE_FILE and ANDROID_KEYSTORE_PASSWORD for a release build.
exit /b 1
