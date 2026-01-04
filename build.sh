#!/bin/bash

# VisioBot 多平台构建脚本（包含前端构建与后端打包）
# 用法:
#  1) 构建全部目标（默认）: ./build.sh
#  2) 构建单个目标: ./build.sh darwin amd64 [VERSION]
#  3) 指定版本: VERSION=v0.1.4 ./build.sh darwin amd64
# 示例:
#  ./build.sh darwin amd64 V1.0.0
#  VERSION=v0.1. ./build.sh windows amd64

set -euo pipefail

# 颜色输出
RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
NC='\033[0m' # No Color

# 获取脚本所在目录
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$SCRIPT_DIR"

echo -e "${GREEN}开始构建 VisioBot...${NC}"

# -------------------------
# 1) 构建前端
# -------------------------
echo -e "${YELLOW}步骤 1/3: 构建前端...${NC}"
cd web
if [ ! -d "node_modules" ]; then
    echo -e "${YELLOW}安装前端依赖...${NC}"
    npm install
fi

echo -e "${YELLOW}构建前端资源...${NC}"
npm run build

if [ ! -d "dist" ]; then
    echo -e "${RED}错误: 前端构建失败，dist 目录不存在${NC}"
    exit 1
fi
cd ..

# 复制前端构建文件到 executor/static/dist
echo -e "${YELLOW}步骤 2/3: 复制前端文件到后端...${NC}"
if [ -d "executor/static/dist" ]; then
    rm -rf executor/static/dist
fi
mkdir -p executor/static
cp -r web/dist executor/static/
echo -e "${GREEN}前端文件已复制到 executor/static/dist${NC}"

# -------------------------
# 3) 构建 Go 后端（多平台/架构 + 版本注入）
# -------------------------
echo -e "${YELLOW}步骤 3/3: 构建 Go 后端（多平台/架构 + 版本注入）...${NC}"
cd executor

# Optional args: [GOOS] [GOARCH] [VERSION]
ARG_GOOS=${1:-}
ARG_GOARCH=${2:-}
ARG_VERSION=${3:-}

# Determine version: priority ARG_VERSION > environment VERSION > git tag > default V0.0.0
if [ -n "${ARG_VERSION}" ]; then
    VERSION="${ARG_VERSION}"
elif [ -n "${VERSION:-}" ]; then
    VERSION="${VERSION}"
else
    if git rev-parse --git-dir > /dev/null 2>&1; then
        VERSION=$(git describe --tags --abbrev=0 2>/dev/null || git rev-parse --short HEAD)
    else
        VERSION="V0.0.0"
    fi
fi

# Helper: map GOOS to human-readable OS name for BuildVersion (e.g. darwin -> macOS)
map_display_os() {
    case "$1" in
        darwin) echo "macOS" ;;
        windows) echo "Windows" ;;
        linux) echo "Linux" ;;
        *) printf '%s' "$1" ;;
    esac
}

build_target() {
    local GOOS="$1"
    local GOARCH="$2"
    local displayOS
    displayOS=$(map_display_os "$GOOS")

    local buildVersion
    # BuildVersion and output filename use the format: version-system-architecture
    buildVersion="${VERSION}-${displayOS}-${GOARCH}"

    local outdir="../bin/${VERSION}"
    mkdir -p "${outdir}"

    # Output filename: system-architecture-version (with .exe for Windows)
    local output_name="${displayOS}-${GOARCH}-${VERSION}"
    if [ "${GOOS}" = "windows" ]; then
        output_name="${displayOS}-${GOARCH}-${VERSION}.exe"
    fi

    echo -e "${YELLOW}构建目标: ${GOOS}/${GOARCH}  -> ${outdir}/${output_name}  (BuildVersion=${buildVersion})${NC}"

    # Inject BuildVersion via ldflags. If you want to inject BuildVersionEndTime as well,
    # set environment variable BUILD_ENDTIME or pass as additional -X flags below.
    LDFLAGS="-s -w -X main.BuildVersion=${buildVersion}"

    # Disable CGO to produce static binary where possible
    env CGO_ENABLED=0 GOOS="${GOOS}" GOARCH="${GOARCH}" go build -ldflags="${LDFLAGS}" -o "${outdir}/${output_name}" .

    if [ $? -ne 0 ]; then
        echo -e "${RED}构建失败: ${GOOS}/${GOARCH}${NC}"
        return 1
    fi

    echo -e "${GREEN}构建成功: ${outdir}/${output_name}${NC}"
}

# Verification: list created files for this version
verify_created_files() {
    local version_dir="../bin/${VERSION}"
    echo -e "${YELLOW}已创建以下文件（${version_dir}）:${NC}"
    if [ -d "${version_dir}" ]; then
        ls -la "${version_dir}"
    else
        echo -e "${RED}目录不存在: ${version_dir}${NC}"
    fi
}

# If no specific target passed, build the common desktop targets: darwin/windows for amd64 & arm64
if [ -z "${ARG_GOOS}" ] && [ -z "${ARG_GOARCH}" ]; then
    TARGETS=("darwin amd64" "darwin arm64" "windows amd64" "windows arm64")
    for t in "${TARGETS[@]}"; do
        set -- $t
        build_target "$1" "$2"
    done
else
    GOOS=${ARG_GOOS:-$(go env GOOS)}
    GOARCH=${ARG_GOARCH:-$(go env GOARCH)}
    build_target "${GOOS}" "${GOARCH}"
fi

cd ..
echo -e "${GREEN}全部构建完成${NC}"
echo -e "${GREEN}可执行文件位于 bin/ 目录下${NC}"
 
# After all builds, show created files for version (if any)
cd executor
verify_created_files
cd ..
