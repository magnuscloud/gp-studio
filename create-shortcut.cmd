@echo off
rem Puts a "GP Studio" shortcut on the desktop. Double-click this file once;
rem run it again if you move the folder. It replaces an older shortcut.
rem
rem   create-shortcut.cmd [folder]    put the shortcut in folder instead
setlocal
set "GPSTUDIO_DIR=%~dp0"
set "GPSTUDIO_SHORTCUT_DIR=%~1"

where node >nul 2>nul
if errorlevel 1 (
  echo Node.js was not found. Install it from https://nodejs.org/ and run this again.
  pause
  exit /b 1
)

rem The shortcut starts minimized and closes once the UI runs in the background;
rem "|| pause" keeps the window open only if starting fails.
powershell -NoProfile -Command ^
  "$ErrorActionPreference = 'Stop';" ^
  "$folder = $env:GPSTUDIO_SHORTCUT_DIR;" ^
  "if (-not $folder) { $folder = [Environment]::GetFolderPath('Desktop') };" ^
  "$s = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $folder 'GP Studio.lnk'));" ^
  "$s.TargetPath = $env:ComSpec;" ^
  "$s.Arguments = '/c node gpstudio.cjs ui || pause';" ^
  "$s.WindowStyle = 7;" ^
  "$s.WorkingDirectory = $env:GPSTUDIO_DIR.TrimEnd('\');" ^
  "$s.IconLocation = (Get-Command node -CommandType Application | Select-Object -First 1).Source + ',0';" ^
  "$s.Description = 'Start the GP Studio local UI';" ^
  "$s.Save();" ^
  "Write-Host ('Created ' + $s.FullName)"
if errorlevel 1 (
  echo The shortcut was not created. README.md, "Desktop shortcut", has the steps to make it by hand.
  pause
  exit /b 1
)
echo Double-click GP Studio to start it.
pause
