# 截图功能实现说明

## 功能概述

已实现完整的截图和页面源功能，包括：
1. ✅ 截图捕获
2. ✅ 页面源（Page Source）获取
3. ✅ 上传到七牛云（截图和页面源）
4. ✅ 数据存储到 SQLite
5. ✅ 前端七牛云配置界面
6. ✅ 资源过期时间设置（按天数）

## 实现细节

### 1. 数据库模型

**文件**: `model/screenshot.go`

创建了 `Screenshot` 模型，包含以下字段：
- `DeviceID`: 设备序列号
- `TaskID`: 关联任务ID（可选）
- `StepIndex`: 步骤索引（可选）
- `QiniuKey`: 七牛云文件key（截图）
- `QiniuURL`: 七牛云访问URL（截图）
- `PageSourceKey`: 七牛云文件key（页面源txt）
- `PageSourceURL`: 七牛云访问URL（页面源txt）
- `Base64Data`: base64编码的截图数据（不返回JSON）
- `PageSourceData`: 页面源原始数据（不返回JSON）
- `Width/Height`: 图片尺寸
- `FileSize`: 截图文件大小
- `PageSourceSize`: 页面源文件大小
- `ExpiresAt`: 过期时间（可选）
- `IsSensitive`: 是否敏感页面

### 2. 配置结构

**文件**: `config/config.go`

添加了 `Qiniu` 配置结构：
```go
type Qiniu struct {
    Zone          string // 存储区域
    Bucket        string // 空间名称
    ImgPath       string // CDN加速域名
    AccessKey     string // 秘钥AK
    SecretKey     string // 秘钥SK
    UseHTTPS      bool   // 是否使用https
    UseCdnDomains bool   // 上传是否使用CDN上传加速
    Folder        string // 文件夹名称（可选）
    ExpireDays    int    // 资源过期天数（0表示不过期）
}
```

### 3. 七牛云上传工具

**文件**: `utils/qiniu.go`

实现了：
- `QiniuUploader`: 七牛云上传器
- `UploadBytes`: 上传字节数据
- `DeleteFile`: 删除文件
- `UploadScreenshot`: 便捷函数，自动生成截图文件路径
- `UploadPageSource`: 便捷函数，自动生成页面源文件路径

文件路径格式：
- 截图：`screenshots/{device_id}/{task_id}_{step_index}_{timestamp}.png`
- 页面源：`pagesources/{device_id}/{task_id}_{step_index}_{timestamp}.txt`

### 4. 截图服务

**文件**: `service/screenshot/screenshot.go`

实现了：
- `CaptureAndSave`: 截图+页面源、上传、保存到数据库
- `CaptureBase64Only`: 仅截图返回base64（不上传）
- `CaptureWithPageSource`: 截图+页面源，返回两者（不上传）
- `GetCurrentApp`: 获取当前应用名称

**页面源获取**：
- 使用 `driver.Source()` 方法获取页面源
- ADB驱动：使用 `uiautomator dump` 命令获取XML格式
- UIA2驱动：通过Appium接口获取XML格式
- 如果获取失败，会记录警告但不会中断流程（页面源是可选的）

### 5. Android Platform 更新

**文件**: `uiagent/platform/android/android.go`

更新了 `CaptureState` 方法：
- 自动获取 driver（如果未设置）
- 调用截图服务获取截图和当前应用
- 返回完整的 `ScreenInfo`

### 6. 数据库迁移

**文件**: `initialize/database.go`

已添加 `Screenshot` 模型到自动迁移列表。

### 7. 前端配置界面

**文件**: `web/src/views/settings/index.vue`

添加了七牛云配置卡片，包含：
- 存储区域选择（华东/华北/华南/北美/新加坡）
- 空间名称
- CDN加速域名
- Access Key / Secret Key
- 文件夹名称（可选）
- 过期天数设置（0表示不过期）
- 使用HTTPS选项
- 使用CDN上传加速选项

**文件**: `web/src/stores/settings.js`

添加了七牛云配置的 store 管理。

**文件**: `web/src/locales/zh-CN.js` 和 `en.js`

添加了国际化文本。

## 配置示例

### YAML 配置

```yaml
qiniu:
  zone: ZoneHuadong
  bucket: "your-bucket-name"
  img_path: "https://your-cdn-domain.com"
  use_https: true
  access_key: "your-access-key"
  secret_key: "your-secret-key"
  use_cdn_domains: true
  folder: "screenshots"  # 可选，文件夹名称
  expire_days: 30        # 可选，30天后过期，0表示不过期
```

### 环境变量

也可以通过环境变量配置（前缀 `EXECUTOR_`）：
```bash
EXECUTOR_QINIU_BUCKET=your-bucket-name
EXECUTOR_QINIU_ACCESS_KEY=your-access-key
EXECUTOR_QINIU_SECRET_KEY=your-secret-key
EXECUTOR_QINIU_FOLDER=screenshots
EXECUTOR_QINIU_EXPIRE_DAYS=30
```

## 使用说明

### 1. 配置七牛云

在前端设置页面配置七牛云参数，或直接编辑配置文件。

### 2. 文件夹设置

- 如果配置了 `folder`，上传的文件会放在该文件夹下
- 文件路径格式：`{folder}/screenshots/{device_id}/{task_id}_{step_index}_{timestamp}.png`
- 如果不配置 `folder`，文件直接放在 bucket 根目录

### 3. 过期时间

- `expire_days = 0`: 资源永不过期
- `expire_days > 0`: 资源在指定天数后过期
- 过期时间会保存到数据库的 `expires_at` 字段

### 4. 截图和页面源流程

当 UI-Agent 执行时：
1. `AndroidPlatform.CaptureState()` 被调用
2. 自动获取 device driver
3. 调用 `screenshot.CaptureWithPageSource()` 获取截图和页面源
4. 如果配置了七牛云，会自动上传截图和页面源（如果获取成功）
5. 截图和页面源信息保存到数据库的同一行记录

**页面源获取方式**：
- **ADB驱动**：使用 `adb shell uiautomator dump` 命令，将XML保存到 `/sdcard/window_dump.xml`，然后读取
- **UIA2驱动**：通过Appium的 `/session/:sessionId/source` 接口获取
- **Composite驱动**：优先使用UIA2，失败时回退到ADB

**注意事项**：
- 某些Android高版本可能报错 "ERROR: null root node returned by UiTestAutomationBridge"
- 如果页面源获取失败，不会影响截图流程，只是页面源字段为空

## 注意事项

1. **七牛云配置**: 需要先在七牛云创建空间（bucket），获取 Access Key 和 Secret Key
2. **文件夹**: 文件夹名称在配置中设置，不需要在七牛云手动创建
3. **CDN域名**: 如果使用CDN，需要配置 `img_path` 为CDN域名
4. **过期时间**: 七牛云的上传token会设置过期时间，但实际文件过期需要配置bucket的生命周期规则

## 数据库查询示例

```sql
-- 查询所有截图和页面源
SELECT * FROM screenshots;

-- 查询特定设备的截图和页面源
SELECT * FROM screenshots WHERE device_id = 'device_serial';

-- 查询已过期的截图
SELECT * FROM screenshots WHERE expires_at < datetime('now');

-- 查询特定任务的截图和页面源
SELECT * FROM screenshots WHERE task_id = 'task_id' ORDER BY step_index;

-- 查询有页面源的记录
SELECT * FROM screenshots WHERE page_source_key != '';

-- 查询截图和页面源的URL
SELECT qiniu_url, page_source_url FROM screenshots WHERE task_id = 'task_id';
```

## 页面源格式说明

页面源（Page Source）是当前屏幕所有UI组件的结构化描述：

**Android格式**：XML格式，包含：
- 元素层次结构
- 元素属性（text, resource-id, bounds, clickable等）
- 元素坐标信息

**示例XML结构**：
```xml
<hierarchy>
  <node index="0" text="按钮文本" resource-id="com.example:id/button" 
        bounds="[100,200][300,250]" clickable="true" />
  ...
</hierarchy>
```

**用途**：
- UI元素定位和分析
- 自动化测试脚本生成
- 界面结构分析
- 与截图配合进行UI分析

## 后续优化建议

1. 添加截图清理任务（定期删除过期截图和页面源）
2. 添加截图预览功能
3. 添加截图压缩选项
4. 支持其他云存储（OSS、COS等）
5. 页面源解析和可视化工具
6. 页面源对比功能（检测UI变化）

