@echo off
chcp 65001 >nul
setlocal EnableDelayedExpansion

:: 设置编译时环境变量
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0

echo 开始构建...

:: 构建命令
go build -ldflags="-s -w" -trimpath -o flatten-comic.exe

if !ERRORLEVEL! EQU 0 (
    echo 构建成功！
    echo 输出文件: flatten-comic.exe
) else (
    echo 构建失败！
)

endlocal
