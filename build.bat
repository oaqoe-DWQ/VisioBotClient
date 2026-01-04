@echo off
REM VisioBot Windows 构建脚本

setlocal enabledelayedexpansion

echo 开始构建 VisioBot...

REM 1. 构建前端
echo 步骤 1/3: 构建前端...
cd web
if not exist "node_modules" (
    echo 安装前端依赖...
    call npm install
)

echo 构建前端资源...
call npm run build

if not exist "dist" (
    echo 错误: 前端构建失败，dist 目录不存在
    exit /b 1
)

cd ..

REM 2. 复制前端构建文件到 Go 后端
echo 步骤 2/3: 复制前端文件到后端...
if exist "executor\static\dist" (
    rmdir /s /q executor\static\dist
)
mkdir executor\static 2>nul
xcopy /E /I /Y web\dist executor\static\dist

echo 前端文件已复制到 executor\static\dist

REM 3. 构建 Go 后端
echo 步骤 3/3: 构建 Go 后端...
cd executor

set GOOS=%1
set GOARCH=%2
if "%GOOS%"=="" set GOOS=windows
if "%GOARCH%"=="" set GOARCH=amd64

echo 目标平台: %GOOS%/%GOARCH%

set CGO_ENABLED=0
set OUTPUT_NAME=visiobot-executor.exe
if not "%GOOS%"=="windows" set OUTPUT_NAME=visiobot-executor

go build -ldflags="-s -w" -o "..\bin\%OUTPUT_NAME%" .

cd ..

echo 构建完成！
echo 可执行文件位置: bin\%OUTPUT_NAME%

