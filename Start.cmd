@echo off
rem Starts the companion. If it is already running (or hidden), this shows it.
rem Extra words are passed on, for example:  Start.cmd say "Hello there"
if not exist "%~dp0Companion.exe" (
  echo Companion.exe is missing. Run build.cmd first.
  pause
  exit /b 1
)
start "" "%~dp0Companion.exe" %*
