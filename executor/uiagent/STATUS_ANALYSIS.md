# UI-Agent 实现状态分析与调整建议

## 当前实现状态总结

### ✅ 已完全实现的功能

#### 1. 任务拆分（流程1）
- **实现位置**：`agent/agent.go:PlanTask()`
- **功能**：解析用户需求，将任务拆分成步骤列表
- **示例**：输入"通过qq给61发送打招呼信息" → 输出 `["打开qq", "搜索61这个用户", "打开和61的聊天窗口", "生成一个打招呼语句并发送"]`
- **状态**：✅ 已实现

#### 2. 已安装应用列表（流程2a）
- **实现位置**：`platform/android/android.go:GetInstalledApps()`
- **功能**：获取当前手机安装的软件列表
- **使用时机**：首次操作时自动传递给LLM
- **状态**：✅ 已实现

#### 3. 截图和页面源获取（流程2b/2c）
- **实现位置**：`platform/android/android.go:CaptureState()`
- **功能**：每次Step执行时自动获取截图和页面源
- **数据传递**：
  - 截图：通过`state.ScreenshotBase64`传递给LLM（base64编码）
  - 页面源：通过`state.Extras["page_source"]`在Prompt中传递（XML格式）
- **状态**：✅ 已实现

#### 4. 与大模型交互（流程2）
- **实现位置**：`agent/agent.go:Step()` 和 `agent/callback_agent.go:StepWithCallbacks()`
- **功能**：每次操作都调用大模型，传递截图、页面源、应用列表等信息
- **状态**：✅ 已实现

#### 5. httprunner集成（流程3）
- **实现位置**：`runner/hrp_runner.go:buildMobileStep()`
- **支持的操作类型**：
  - ✅ 坐标定位（x, y）
  - ✅ 操作类型（Tap, Type, Swipe, Launch, Back等）
  - ✅ 元素定位（selector：text, resource-id, xpath, content-desc）
- **状态**：✅ 已实现

#### 6. 实时反馈到前端
- **实现位置**：`agent/callback_agent.go`
- **WebSocket事件类型**：
  - ✅ `task_start`：任务开始（包含计划步骤）
  - ✅ `step_start`：步骤开始
  - ✅ `screenshot`：截图更新（包含base64数据）
  - ✅ `thinking`：AI思考过程
  - ✅ `action`：执行的动作
  - ✅ `step_end`：步骤结束
  - ✅ `task_end`：任务结束
- **状态**：✅ 已实现

#### 7. 数据库保存
- **实现位置**：`agent/callback_agent.go`
- **保存的数据**：
  - ✅ `UIAgentTask`：任务基本信息（包含plan_steps）
  - ✅ `UIAgentStep`：步骤详细信息（包含截图、页面源、思考过程等）
  - ✅ `LLMInteraction`：LLM交互记录（请求、响应、延迟等）
- **状态**：✅ 已实现

---

## ⚠️ 需要调整的地方

### 1. PlanTask的LLM交互记录保存

**问题**：
- `CallbackAgent.Run()` 中调用了 `runWithCallbacks()`，但 `runWithCallbacks()` 没有调用 `PlanTask()`
- 如果使用 `CallbackAgent`，需要在 `Run()` 中先调用 `PlanTask()` 并保存交互记录

**当前状态**：
- `DefaultAgent.Run()` 中会调用 `PlanTask()`，但不会保存交互记录
- `CallbackAgent.Run()` 中需要手动调用 `PlanTask()` 并保存交互记录

**建议调整**：
在 `CallbackAgent.Run()` 中，在调用 `runWithCallbacks()` 之前：
1. 调用 `PlanTask()` 获取步骤列表
2. 保存 PlanTask 的 LLM 交互记录到数据库（step_index = -1）
3. 设置 `planSteps` 供后续使用

### 2. 页面源通过WebSocket推送到前端

**问题**：
- 目前只推送了截图（`screenshot` 事件）
- 页面源（XML）没有单独推送，只在数据库保存

**建议调整**：
在 `StepWithCallbacks()` 中，获取截图后，同时推送页面源：
```go
// Broadcast page source
if pageSource := getPageSource(state); pageSource != "" {
    websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
        Type:      model.EventTypePageSource,
        Timestamp: time.Now(),
        TaskID:    a.taskID,
        Payload: model.PageSourcePayload{
            StepIndex:  stepIndex,
            PageSource: pageSource,
        },
    })
}
```

### 3. 确保CallbackAgent正确调用PlanTask

**问题**：
- `CallbackAgent` 的 `runWithCallbacks()` 没有调用 `PlanTask()`
- 需要在 `Run()` 方法中先调用 `PlanTask()` 并设置 `planSteps`

**建议调整**：
在 `CallbackAgent.Run()` 中，在创建任务记录之前：
```go
// Plan task first
planSteps, err := a.PlanTask(ctx, task)
if err != nil {
    // Log error but continue
    planSteps = []string{task}
}

// Save PlanTask LLM interaction
if global.DB != nil {
    // 需要从PlanTask中获取LLM交互记录并保存
    // 注意：PlanTask内部调用LLM，需要修改PlanTask返回交互记录
}

// Set plan steps
a.SetPlanSteps(planSteps)
```

---

## 具体调整方案

### 调整1：修改PlanTask返回LLM交互记录

**文件**：`agent/agent.go`

**修改**：
```go
// PlanTaskResult contains the plan steps and LLM interaction
type PlanTaskResult struct {
    Steps      []string
    Interaction *model.LLMInteraction // LLM交互记录
}

// PlanTask breaks down a task into steps using LLM
func (a *DefaultAgent) PlanTask(ctx context.Context, task string) (*PlanTaskResult, error) {
    // ... 现有代码 ...
    
    // 记录LLM请求和响应
    requestData := map[string]interface{}{
        "messages": []map[string]interface{}{
            {
                "role":    msg.Role,
                "content": msg.Content,
            },
        },
        "model": a.Config.Model,
    }
    
    resp, err := a.ModelClient.Complete(ctx, []model.Message{msg}, a.Config.Model)
    // ... 解析steps ...
    
    // 构建交互记录
    requestJSON, _ := json.Marshal(requestData)
    responseJSON, _ := json.Marshal(resp)
    interaction := &model.LLMInteraction{
        StepIndex:   -1, // -1表示任务规划
        RequestType: "plan",
        Request:     string(requestJSON),
        Response:    string(responseJSON),
        RawResponse: resp.Raw,
        CreatedAt:   time.Now(),
    }
    
    return &PlanTaskResult{
        Steps:      steps,
        Interaction: interaction,
    }, nil
}
```

### 调整2：在CallbackAgent中保存PlanTask交互记录

**文件**：`agent/callback_agent.go`

**修改**：
```go
// Run executes with callbacks
func (a *CallbackAgent) Run(ctx context.Context, task string) (*uiagent.StepResult, error) {
    // Plan task first
    planResult, err := a.PlanTask(ctx, task)
    if err != nil {
        // Log error but continue
        planResult = &PlanTaskResult{
            Steps: []string{task},
        }
    }
    
    // Save PlanTask LLM interaction
    if global.DB != nil && planResult.Interaction != nil {
        planResult.Interaction.TaskID = a.taskID
        planResult.Interaction.ModelID = a.modelID
        if err := global.DB.Create(planResult.Interaction).Error; err != nil {
            zap.L().Warn("failed to save plan task LLM interaction", zap.Error(err))
        }
    }
    
    // Set plan steps
    a.SetPlanSteps(planResult.Steps)
    
    // Save task to database
    taskRecord := &model.UIAgentTask{
        // ... 现有代码 ...
        PlanSteps: string(planJSON), // 使用planResult.Steps
    }
    // ... 后续代码 ...
}
```

### 调整3：推送页面源到前端

**文件**：`agent/callback_agent.go`

**修改**：
在 `StepWithCallbacks()` 中，在推送截图后添加：
```go
// Broadcast screenshot
websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
    Type:      model.EventTypeScreenshot,
    Timestamp: time.Now(),
    TaskID:    a.taskID,
    Payload: model.ScreenshotPayload{
        StepIndex: stepIndex,
        Base64:    state.ScreenshotBase64,
    },
})

// Broadcast page source
if pageSource := getPageSource(state); pageSource != "" {
    websocket.BroadcastEvent(a.taskID, &model.TaskEvent{
        Type:      model.EventTypePageSource,
        Timestamp: time.Now(),
        TaskID:    a.taskID,
        Payload: model.PageSourcePayload{
            StepIndex:  stepIndex,
            PageSource: pageSource,
        },
    })
}
```

**注意**：需要在 `model` 包中添加 `EventTypePageSource` 和 `PageSourcePayload` 类型。

---

## 总结

### 当前可以做到的程度

1. ✅ **任务拆分**：可以解析用户需求并拆分成步骤
2. ✅ **应用列表**：可以获取并传递已安装应用列表
3. ✅ **截图和页面源**：每次操作都会获取并传递给LLM
4. ✅ **LLM交互**：每次操作都会调用LLM并保存交互记录
5. ✅ **httprunner集成**：支持坐标、操作类型、元素定位
6. ✅ **实时反馈**：步骤、截图、思考过程都会推送到前端
7. ✅ **数据保存**：任务、步骤、LLM交互记录都会保存到数据库

### 需要调整的地方

1. ⚠️ **PlanTask的LLM交互记录**：需要保存到数据库（step_index = -1）
2. ⚠️ **页面源推送**：需要通过WebSocket推送到前端
3. ⚠️ **CallbackAgent的PlanTask调用**：确保正确调用并保存交互记录

### 优先级

1. **高优先级**：调整3（确保CallbackAgent正确调用PlanTask）
2. **中优先级**：调整1和2（PlanTask交互记录保存）
3. **低优先级**：调整3（页面源推送，如果前端需要的话）

---

## 测试建议

### 测试场景：通过qq给61发送打招呼信息

**验证点**：
1. ✅ 任务拆分是否正确（4个步骤）
2. ✅ 应用列表是否传递（包含QQ）
3. ✅ 每次操作是否获取截图和页面源
4. ✅ LLM交互记录是否保存（包括PlanTask和每个Step）
5. ✅ WebSocket事件是否推送（task_start, screenshot, thinking, action, step_end等）
6. ✅ 数据库记录是否完整（UIAgentTask, UIAgentStep, LLMInteraction）

**数据库查询**：
```sql
-- 查询任务记录
SELECT * FROM uiagent_tasks WHERE user_prompt LIKE '%qq%61%';

-- 查询步骤记录
SELECT step_index, action_name, current_app, success 
FROM uiagent_steps 
WHERE task_id = 'xxx' 
ORDER BY step_index;

-- 查询LLM交互记录（包括PlanTask）
SELECT step_index, request_type, latency_ms 
FROM llm_interactions 
WHERE task_id = 'xxx' 
ORDER BY step_index, created_at;
```

