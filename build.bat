@echo off
setlocal

echo Windows udp-perf build start...

set "PROJECT_NAME=udpPerf"
set "OUTPUT_DIR=output"

if not exist "%OUTPUT_DIR%" mkdir "%OUTPUT_DIR%"

:: Windows x64
echo compiling Windows x64 version...
set GOOS=windows
set GOARCH=amd64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_windows_x64.exe"

:: Windows arm64
echo compiling Windows arm64 version...
set GOOS=windows
set GOARCH=arm64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_windows_arm64.exe"

:: Linux x64
echo compiling Linux x64 version...
set GOOS=linux
set GOARCH=amd64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_linux_x64"

:: Linux arm64
echo compiling Linux arm64 version...
set GOOS=linux
set GOARCH=arm64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_linux_arm64"

:: macOS x64
echo compiling macOS x64 version...
set GOOS=darwin
set GOARCH=amd64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_macos_x64"

:: macOS arm64
echo compiling macOS arm64 version...
set GOOS=darwin
set GOARCH=arm64
go build -o "%OUTPUT_DIR%\%PROJECT_NAME%_macos_arm64"

echo compile finished, output files are in %OUTPUT_DIR% directory.

endlocal
