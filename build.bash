#!/bin/bash

echo "Linux/macOS 系统开始为Go项目编译多平台可执行文件..."

PROJECT_NAME="udpPerf"
OUTPUT_DIR="output"

mkdir -p "$OUTPUT_DIR"

# Windows x64
echo "正在编译 Windows x64 版本..."
env GOOS=windows GOARCH=amd64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_windows_x64.exe"

# Windows arm64
echo "正在编译 Windows arm64 版本..."
env GOOS=windows GOARCH=arm64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_windows_arm64.exe"

# Linux x64
echo "正在编译 Linux x64 版本..."
env GOOS=linux GOARCH=amd64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_linux_x64"

# Linux arm64
echo "正在编译 Linux arm64 版本..."
env GOOS=linux GOARCH=arm64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_linux_arm64"

# macOS x64
echo "正在编译 macOS x64 版本..."
env GOOS=darwin GOARCH=amd64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_macos_x64"

# macOS arm64
echo "正在编译 macOS arm64 版本..."
env GOOS=darwin GOARCH=arm64 go build -o "$OUTPUT_DIR/${PROJECT_NAME}_macos_arm64"

echo "编译完成！所有文件已输出到 $OUTPUT_DIR 目录。"
