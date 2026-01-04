# FLOW_ANALYSIS.md 功能实现完成报告

## 实现状态

根据 `/Users/taylor/Documents/lingce/VisioBot/executor/uiagent/FLOW_ANALYSIS.md` 文档，**所有功能已实现**！

---

## ✅ 已实现的功能

### 1. 流程1：任务拆分 ✅

**实现位置**：
- `uiagent/agent/agent.go:PlanTask()` - 任务拆分方法
- `uiagent/agent/agent.go:Run()` - 在Run开始时调用PlanTask
- `uiagent/agent/callback_agent.go:Run()` - 在CallbackAgent中集成任务拆分

**功能说明**：
- 在任务执行前，先调用LLM将任务拆分成步骤列表
- 步骤列表保存到`RunLog.Variables["plan_steps"]`中
- 在`composePrompt()`中引用计划步骤，帮助LLM理解当前进度
- 通过WebSocket推送计划步骤到前端

**使用示例**：
```go
// 自动在Run()开始时调用
planSteps, err := agent.PlanTask(ctx, "通过qq给61发送打招呼信息")
// 返回: ["打开qq", "搜索61这个用户", "打开和61的聊天窗口", "生成一个打招呼语句并发送"]
```

---

### 2. 流程2a：已安装应用列表 ✅

**实现位置**：
- `uiagent/platform/android/android.go:GetInstalledApps()` - 获取已安装应用列表
- `uiagent/agent/agent.go:composePrompt()` - 在首次操作时添加应用列表

**功能说明**：
- 通过ADB命令获取已安装的第三方应用列表
- 尝试获取应用标签（display name）
- 合并已知应用映射（从config.AppPackages）
- 在首次操作时，Prompt中包含已安装应用列表

**实现细节**：
```go
// 通过ADB获取应用列表
adb -s {device_id} shell pm list packages -3

// 尝试获取应用标签
adb -s {device_id} shell dumpsys package {package} | grep applicationLabel
```

**Prompt格式**：
```
已安装应用列表：
微信 (com.tencent.mm)
QQ (com.tencent.mobileqq)
淘宝 (com.taobao.taobao)
...
```

---

### 3. 流程2b/2c：截图和页面源 ✅

**状态**：已实现（之前已存在）

**实现位置**：
- `uiagent/platform/android/android.go:CaptureState()` - 每次Step都会获取
- `service/screenshot/screenshot.go:CaptureWithPageSource()` - 实际获取逻辑

---

### 4. 流程3a/3b：坐标和操作类型 ✅

**状态**：已实现（之前已存在）

---

### 5. 流程3c：元素定位支持 ✅

**实现位置**：
- `uiagent/actions/default_handler.go` - 处理selector参数
- `uiagent/runner/hrp_runner.go:buildMobileStep()` - 转换为httprunner的TapBySelector
- `uiagent/config/prompts.go` - 更新Prompt说明支持元素定位

**功能说明**：
- 支持通过selector进行元素定位，而不仅仅是坐标
- 支持的类型：
  - `text`: 通过文本内容定位（如"搜索"）
  - `id/resource-id`: 通过资源ID定位（如"com.tencent.mobileqq:id/search"）
  - `xpath`: 通过XPath定位
  - `description/content-desc`: 通过内容描述定位

**LLM返回格式**：
```json
{
  "name": "Tap",
  "args": {
    "selector": {
      "type": "text",
      "value": "搜索"
    }
  }
}
```

**httprunner转换**：
- `text` → `TapBySelector("搜索")`
- `id` → `TapBySelector("resource-id=com.tencent.mobileqq:id/search")`
- `xpath` → `TapBySelector("//android.widget.TextView[@text='搜索']")`
- `description` → `TapBySelector("content-desc=搜索按钮")`

**回退机制**：
- 如果selector不可用，自动回退到坐标定位

---

## 实现总结

| 功能 | 状态 | 实现文件 |
|------|------|----------|
| 任务拆分 | ✅ 已实现 | `agent/agent.go:PlanTask()` |
| 已安装应用列表 | ✅ 已实现 | `platform/android/android.go:GetInstalledApps()` |
| 截图和页面源 | ✅ 已实现 | `platform/android/android.go:CaptureState()` |
| 坐标定位 | ✅ 已实现 | `runner/hrp_runner.go` |
| 操作类型 | ✅ 已实现 | `runner/hrp_runner.go` |
| 元素定位 | ✅ 已实现 | `actions/default_handler.go`, `runner/hrp_runner.go` |

---

## 使用流程

### 完整执行流程

1. **任务拆分**（自动）
   ```
   用户输入："通过qq给61发送打招呼信息"
   ↓
   PlanTask() 调用LLM
   ↓
   返回步骤列表：["打开qq", "搜索61这个用户", ...]
   ```

2. **首次操作**（自动）
   ```
   Step() 执行
   ↓
   GetInstalledApps() 获取应用列表
   ↓
   composePrompt() 包含应用列表和计划步骤
   ↓
   调用LLM（传递截图、页面源、应用列表、计划步骤）
   ```

3. **后续操作**（自动）
   ```
   每次Step()：
   - 获取截图和页面源
   - composePrompt() 包含当前步骤索引
   - 调用LLM
   - LLM返回动作（支持坐标或selector）
   - 执行动作
   ```

---

## 数据流示例

### 输入
```
"通过qq给61发送打招呼信息"
```

### 任务拆分（PlanTask）
```json
{
  "steps": [
    "打开qq",
    "搜索61这个用户",
    "打开和61的聊天窗口",
    "生成一个打招呼语句并发送"
  ]
}
```

### 首次Step的Prompt
```
系统Prompt...

任务：通过qq给61发送打招呼信息
App: unknown_app

计划步骤：
1. 打开qq
2. 搜索61这个用户
3. 打开和61的聊天窗口
4. 生成一个打招呼语句并发送

当前执行步骤 1/4: 打开qq

已安装应用列表：
微信 (com.tencent.mm)
QQ (com.tencent.mobileqq)
淘宝 (com.taobao.taobao)
...

页面源（XML）：
<node ...>
...
</node>
```

### LLM返回（支持元素定位）
```json
{
  "meta": "do",
  "name": "Tap",
  "args": {
    "selector": {
      "type": "text",
      "value": "QQ"
    }
  }
}
```

或坐标定位：
```json
{
  "meta": "do",
  "name": "Tap",
  "args": {
    "x": 0.5,
    "y": 0.4
  }
}
```

---

## 测试建议

### 1. 测试任务拆分
```bash
# 输入复杂任务
"通过qq给61发送打招呼信息"

# 验证：
# - PlanTask()返回步骤列表
# - 步骤列表通过WebSocket推送到前端
# - 步骤列表保存到数据库
```

### 2. 测试应用列表
```bash
# 输入需要Launch的任务
"打开微信"

# 验证：
# - GetInstalledApps()返回应用列表
# - Prompt中包含应用列表
# - LLM能正确选择应用
```

### 3. 测试元素定位
```bash
# 输入需要点击元素的任务
"点击搜索框"

# 验证：
# - LLM返回selector而不是坐标
# - TapBySelector正确执行
# - 如果selector失败，回退到坐标
```

---

## 注意事项

1. **任务拆分失败处理**：
   - 如果PlanTask失败，使用原始任务作为单步
   - 不影响后续执行

2. **应用列表获取**：
   - 如果ADB命令失败，使用config.AppPackages作为回退
   - 应用标签获取可能失败，使用包名作为回退

3. **元素定位回退**：
   - 优先使用selector
   - 如果selector不可用或类型未知，回退到坐标定位

4. **页面源处理**：
   - 如果页面源超过2000字符，自动截断
   - 避免token限制

---

## 完成状态

✅ **所有FLOW_ANALYSIS.md中列出的功能已实现！**

现在UI-Agent可以：
1. ✅ 自动拆分任务为步骤
2. ✅ 获取并传递已安装应用列表
3. ✅ 每次操作都获取截图和页面源
4. ✅ 支持坐标和元素定位两种方式
5. ✅ 实时推送执行过程到前端
6. ✅ 保存所有数据到数据库

