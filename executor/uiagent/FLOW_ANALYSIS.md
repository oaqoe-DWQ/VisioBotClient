# UI-Agent 流程分析与实现状态

## 用户需求的三个流程

### 流程1：解析用户需求，拆分成步骤

**需求**：
- 输入："通过qq给61发送打招呼信息"
- 大模型解析成：
  1. 打开qq
  2. 搜索61这个用户
  3. 打开和61的聊天窗口
  4. 生成一个打招呼语句并发送

**当前实现状态**：❌ **未实现**

**当前流程**：
- 每次`Step()`都会调用LLM，根据当前截图和任务描述决定下一步操作
- 没有预先的任务拆分步骤
- LLM需要自己记住任务进度，容易出错

**需要调整**：
1. 在`Run()`开始时，先调用LLM进行任务拆分
2. 将拆分后的步骤列表保存到`RunLog`中
3. 每次`Step()`时，可以引用步骤列表，帮助LLM理解当前进度

**实现建议**：
```go
// 在Run()开始时添加任务拆分
func (a *DefaultAgent) PlanTask(ctx context.Context, task string) ([]string, error) {
    // 调用LLM进行任务拆分
    // 返回步骤列表
}
```

---

### 流程2：执行每个操作时调用大模型

#### 2a. 打开qq，需要传递当前手机安装的软件列表

**需求**：Launch操作时，需要传递已安装应用列表，帮助LLM选择正确的应用

**当前实现状态**：❌ **未实现**

**当前流程**：
- Launch操作只传递应用名称或包名
- 没有获取和传递已安装应用列表

**需要调整**：
1. 在`Platform`接口中添加`GetInstalledApps()`方法
2. 在`composePrompt()`中，如果是Launch操作或首次操作，添加已安装应用列表
3. 应用列表格式：`["微信", "QQ", "淘宝", ...]` 或 `{"微信": "com.tencent.mm", "QQ": "com.tencent.mobileqq", ...}`

**实现建议**：
```go
// 在android.go中添加
func (p *AndroidPlatform) GetInstalledApps(ctx context.Context) (map[string]string, error) {
    // 通过ADB获取已安装应用列表
    // 返回 应用名称 -> 包名 的映射
}

// 在composePrompt中
if isLaunchOperation || isFirstStep {
    apps, _ := platform.GetInstalledApps(ctx)
    prompt += fmt.Sprintf("\n已安装应用列表: %v", apps)
}
```

#### 2b. 搜索时，要对当前页面进行截图并且获取页面源，调用大模型来获取

**当前实现状态**：✅ **已实现**

**实现位置**：
- `platform/android/android.go:CaptureState()` - 获取截图和页面源
- `service/screenshot/screenshot.go:CaptureWithPageSource()` - 实际获取逻辑
- `agent/agent.go:Step()` - 每次Step都会调用`CaptureState()`

**当前流程**：
```go
// Step() 流程
1. CaptureState() -> 获取截图和页面源
2. composePrompt() -> 构建Prompt（包含任务、当前App、页面源在Extras中）
3. ModelClient.Complete() -> 调用LLM（传递截图base64和Prompt）
```

**数据传递**：
- ✅ 截图：通过`state.ScreenshotBase64`传递给LLM（base64编码）
- ✅ 页面源：通过`state.Extras["page_source"]`在Prompt中传递（XML格式）

**需要调整**：
- ⚠️ 页面源目前是在Prompt的文本中传递，可能太长
- 建议：如果页面源太长，可以只传递摘要或关键信息

#### 2c. 打开聊天窗口，要对当前页面进行截图并且获取页面源，调用大模型来获取

**当前实现状态**：✅ **已实现**

**说明**：与2b相同，每次`Step()`都会自动获取截图和页面源，无需特殊处理。

---

### 流程3：规定大模型返回的格式可以直接获取后调用到httprunner

**需求**：大模型返回的格式需要包含：
- a. 坐标
- b. 操作类型
- c. 元素定位信息（如UIA2 selector）

**当前实现状态**：⚠️ **部分实现**

#### 3a. 坐标 ✅ 已实现

**当前实现**：
- LLM返回格式：`{"meta":"do","name":"Tap","args":{"x":0.5,"y":0.4}}`
- 通过`actions/default_handler.go`转换为`ActionStep`
- 通过`runner/hrp_runner.go:buildMobileStep()`转换为httprunner格式

**httprunner格式**：
```go
mobile.TapXY(x, y, opts...)
```

#### 3b. 操作类型 ✅ 已实现

**当前实现**：
- LLM返回格式：`{"name":"Tap"}` 或 `{"name":"Type"}` 等
- 支持的操作类型：
  - Tap, DoubleTap, LongPress
  - Swipe
  - Type/Input
  - Launch
  - Back, Home
  - Wait
  - Screenshot

**httprunner映射**：
```go
switch step.Name {
case "tap": mobile.TapXY(...)
case "type": mobile.Input(...)
case "swipe": mobile.Swipe(...)
// ...
}
```

#### 3c. 元素定位信息 ⚠️ **部分实现**

**当前实现**：
- ❌ 只支持坐标定位（x, y）
- ❌ 不支持UIA2元素定位（如`text="搜索"`, `resource-id="com.tencent.mobileqq:id/search"`等）

**httprunner支持的元素定位方式**：
1. 坐标定位：`TapXY(x, y)`
2. 文本定位：`TapByText("搜索")`
3. Resource ID定位：`TapByID("com.tencent.mobileqq:id/search")`
4. XPath定位：`TapByXPath("//android.widget.TextView[@text='搜索']")`
5. 描述定位：`TapByDescription("搜索按钮")`

**需要调整**：
1. 扩展`ParsedAction.Args`支持元素定位信息
2. 在`default_handler.go`中处理元素定位
3. 在`hrp_runner.go`中转换为httprunner的元素定位方法

**实现建议**：
```go
// LLM返回格式扩展
{
  "name": "Tap",
  "args": {
    "selector": {
      "type": "text",  // text, id, xpath, description
      "value": "搜索"
    }
    // 或者仍然支持坐标
    // "x": 0.5, "y": 0.4
  }
}

// 在hrp_runner.go中
if selector, ok := step.Params["selector"].(map[string]interface{}); ok {
    switch selector["type"] {
    case "text":
        mobile.TapByText(selector["value"].(string), opts...)
    case "id":
        mobile.TapByID(selector["value"].(string), opts...)
    // ...
    }
} else {
    // 回退到坐标定位
    mobile.TapXY(x, y, opts...)
}
```

---

## 总结：当前实现状态

| 流程 | 子项 | 状态 | 说明 |
|------|------|------|------|
| **流程1** | 任务拆分 | ❌ 未实现 | 需要添加任务规划功能 |
| **流程2a** | 已安装应用列表 | ❌ 未实现 | Launch时需要传递应用列表 |
| **流程2b** | 截图和页面源 | ✅ 已实现 | 每次Step都会获取 |
| **流程2c** | 截图和页面源 | ✅ 已实现 | 每次Step都会获取 |
| **流程3a** | 坐标 | ✅ 已实现 | 支持相对坐标（0~1） |
| **流程3b** | 操作类型 | ✅ 已实现 | 支持所有基本操作 |
| **流程3c** | 元素定位 | ⚠️ 部分实现 | 只支持坐标，不支持UIA2定位 |

---

## 需要调整的优先级

### 优先级1（重要）：任务拆分

**影响**：对复杂任务的成功率有重大影响

**实现步骤**：
1. 添加`PlanTask()`方法
2. 在`Run()`开始时调用
3. 将步骤列表保存到`RunLog.Variables`中
4. 在`composePrompt()`中引用当前步骤

### 优先级2（重要）：已安装应用列表

**影响**：Launch操作时，LLM需要知道有哪些应用可用

**实现步骤**：
1. 在`Platform`接口添加`GetInstalledApps()`
2. 在Android平台实现
3. 在`composePrompt()`中，首次操作或Launch操作时添加应用列表

### 优先级3（增强）：元素定位信息

**影响**：提高元素识别的准确性，减少坐标定位的误差

**实现步骤**：
1. 扩展`ParsedAction.Args`支持selector
2. 更新Prompt，说明支持元素定位
3. 在`default_handler.go`中处理selector
4. 在`hrp_runner.go`中转换为httprunner方法

### 优先级4（优化）：页面源处理

**影响**：如果页面源太长，可能影响LLM性能

**实现步骤**：
1. 如果页面源超过一定长度，进行摘要或过滤
2. 只传递关键元素信息

---

## 实现建议

### 1. 任务拆分实现

```go
// 在agent.go中添加
func (a *DefaultAgent) PlanTask(ctx context.Context, task string) ([]string, error) {
    planPrompt := fmt.Sprintf(`请将以下任务拆分成具体的执行步骤：
任务：%s

要求：
1. 每个步骤应该是可执行的具体操作
2. 步骤之间要有逻辑顺序
3. 输出JSON格式：{"steps": ["步骤1", "步骤2", ...]}

请输出步骤列表：`, task)
    
    msg := model.Message{
        Role:    "user",
        Content: planPrompt,
    }
    
    resp, err := a.ModelClient.Complete(ctx, []model.Message{msg}, a.Config.Model)
    if err != nil {
        return nil, err
    }
    
    // 解析步骤列表
    // ...
    return steps, nil
}
```

### 2. 已安装应用列表实现

```go
// 在platform/android/android.go中添加
func (p *AndroidPlatform) GetInstalledApps(ctx context.Context) (map[string]string, error) {
    if p.driver == nil {
        return nil, fmt.Errorf("driver not set")
    }
    
    // 通过ADB获取已安装应用
    // adb shell pm list packages -3  # 第三方应用
    // 然后获取应用名称
    // ...
}
```

### 3. 元素定位实现

```go
// 在default_handler.go中扩展
case "tap", "click":
    // 优先使用selector
    if selector, ok := action.Args["selector"].(map[string]interface{}); ok {
        step.Params["selector"] = selector
    } else {
        // 回退到坐标
        x, y, err := getXY(action.Args)
        // ...
    }
```

---

## 测试建议

1. **测试任务拆分**：
   - 输入："通过qq给61发送打招呼信息"
   - 验证是否能正确拆分成4个步骤

2. **测试应用列表**：
   - 输入："打开微信"
   - 验证LLM是否能从应用列表中选择正确的应用

3. **测试元素定位**：
   - 输入："点击搜索框"
   - 验证LLM是否能返回元素定位信息（text或id），而不是坐标

