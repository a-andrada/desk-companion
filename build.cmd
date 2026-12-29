@echo off
rem Builds Companion.exe. Needs Go: https://go.dev/dl/
where go >nul 2>nul || (echo Go is not installed. Get it from https://go.dev/dl/ & pause & exit /b 1)
pushd "%~dp0companion"
go build -ldflags "-H windowsgui -s -w" -o "%~dp0Companion.exe" .
if errorlevel 1 (popd & pause & exit /b 1)
popd
echo Done. Double-click Start.cmd to begin.
