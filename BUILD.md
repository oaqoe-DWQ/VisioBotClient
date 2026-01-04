# VisioBot 构建说明

本项目将前端（Vue 3）和后端（Go）打包在一起，生成一个独立的可执行文件。

## 构建方式

### 方法一：使用构建脚本（推荐）

#### macOS/Linux:
```bash
# 构建当前平台版本
./build.sh

# 构建指定平台版本
./build.sh darwin amd64    # macOS Intel
./build.sh darwin arm64    # macOS Apple Silicon
./build.sh linux amd64     # Linux
./build.sh windows amd64   # Windows
```

#### Windows:
```batch
# 构建当前平台版本
build.bat

# 构建指定平台版本
build.bat windows amd64
build.bat linux amd64
```

构建完成后，可执行文件位于 `bin/` 目录下。

### 方法二：手动构建

1. **构建前端**
   ```bash
   cd web
   npm install
   npm run build
   ```

2. **复制前端文件到后端**
   ```bash
   # macOS/Linux
   cp -r web/dist executor/static/dist
   
   # Windows
   xcopy /E /I /Y web\dist executor\static\dist
   ```

3. **构建 Go 后端**
   ```bash
   cd executor
   go build -o ../bin/visiobot-executor .
   ```

## 工作原理

1. **前端构建**: 使用 Vite 将 Vue 3 项目构建为静态文件，输出到 `web/dist` 目录
2. **文件嵌入**: 将 `web/dist` 目录复制到 `executor/static/dist`，Go 使用 `embed` 功能将静态文件嵌入到二进制文件中
3. **静态文件服务**: Go 后端在提供 API 服务的同时，也提供静态文件服务，支持 SPA 路由

## 运行

构建完成后，直接运行可执行文件：

```bash
./bin/visiobot-executor
```

或者：

```bash
cd bin
./visiobot-executor
```

启动后，访问 `http://localhost:端口号` 即可使用前端界面，API 接口位于 `/api/v1/` 路径下。

### 自动连接功能

**前后端打包在一起后，前端会自动连接到后端执行器，无需手动配置！**

工作原理：
1. 前端启动时，自动从当前页面的 URL 获取端口号
2. 调用 `/api/v1/health` 端点获取执行器的 token
3. 自动设置连接信息并验证连接状态

这意味着：
- ✅ **无需手动输入端口和 token**
- ✅ **打开浏览器即可直接使用**
- ✅ **连接状态会在界面上显示**

如果自动连接失败，你仍然可以在"设置"页面手动配置连接信息。

## 注意事项

1. 构建前确保已安装：
   - Node.js (用于构建前端)
   - Go 1.16+ (用于构建后端)

2. 首次构建需要安装前端依赖，可能需要一些时间

3. 如果修改了前端代码，需要重新运行构建脚本才能生效

4. 静态文件通过 Go 的 `embed` 功能嵌入，因此最终的可执行文件包含了所有前端资源，无需额外的文件部署

