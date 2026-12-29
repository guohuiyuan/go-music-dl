@echo off
setlocal EnableExtensions DisableDelayedExpansion
cd /d "%~dp0" || exit /b 1
if not "%~3"=="" goto usage
set "TARGET=device"
if /i "%~1"=="device" goto targetReady
if /i "%~1"=="simulator" set "TARGET=simulator"
if /i "%~1"=="all" set "TARGET=all"
if not "%~1"=="" if "%TARGET%"=="device" goto usage

:targetReady
where gh.exe >nul 2>&1
if errorlevel 1 (
    echo ERROR: Install GitHub CLI with winget install GitHub.cli, then run gh auth login.
    exit /b 1
)
set "REF=%~2"
if not defined REF for /f "delims=" %%B in ('git branch --show-current') do set "REF=%%B"
if not defined REF (
    echo ERROR: Specify a pushed branch or tag, for example: package_ios.bat device main
    exit /b 1
)
echo Requesting iOS %TARGET% build on GitHub Actions for "%REF%".
echo Only pushed code is built. Local changes are not uploaded.
gh.exe workflow run ios.yml --ref "%REF%" -f target=%TARGET%
if errorlevel 1 (
    echo ERROR: Check gh auth status, Actions permissions and the remote branch or tag.
    echo The ios.yml workflow must also exist on the default branch.
    exit /b 1
)
echo Build requested. Download the music-dl-ios artifact when the run finishes.
echo Open the workflow: gh workflow view ios.yml --web
exit /b 0

:usage
echo Usage: package_ios.bat [device^|simulator^|all] [branch-or-tag]
echo Default: unsigned device IPA from the current remote branch.
exit /b 2
