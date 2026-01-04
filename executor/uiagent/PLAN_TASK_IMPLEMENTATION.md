# PlanTask LLM交互记录保存实现

## 实现概述

已实现PlanTask的LLM交互记录保存功能，确保任务拆分的LLM交互记录能够正确保存到数据库中。

---

## 实现内容

### 1. 修改PlanTask方法返回LLM交互记录

**文件**：`agent/agent.go`

**修改内容**：
- 新增 `PlanTaskResult` 结构体，包含：
  - `Steps`: 步骤列表
  - `Request`: LLM请求数据
  - `Response`: LLM响应数据
  - `LatencyMs`: 请求延迟（毫秒）

- 修改 `PlanTask()` 方法：
  - 返回 `*PlanTaskResult` 而不是 `[]string`
  - 记录LLM请求和响应数据
  - 记录请求延迟时间

**代码示例**：
```go
type PlanTaskResult struct {
    Steps      []string
    Request    map[string]interface{} // LLM request data
    Response   *model.Response         // LLM response
    LatencyMs  int64                   // Request latency in milliseconds
}

func (a *DefaultAgent) PlanTask(ctx context.Context, task string) (*PlanTaskResult, error) {
    // ... 构建请求 ...
    requestStart := time.Now()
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
    latency := time.Since(requestStart).Milliseconds()
    
    // ... 解析步骤 ...
    
    return &PlanTaskResult{
        Steps:     steps,
        Request:   requestData,
        Response:  resp,
        LatencyMs: latency,
    }, nil
}
```

### 2. 修改CallbackAgent.Run方法调用PlanTask并保存交互记录

**文件**：`agent/callback_agent.go`

**修改内容**：
- 在 `Run()` 方法开始处调用 `PlanTask()`
- 保存PlanTask的LLM交互记录到数据库（step_index = -1）
- 设置计划步骤供后续使用

**代码示例**：
```go
func (a *CallbackAgent) Run(ctx context.Context, task string) (*uiagent.StepResult, error) {
    // Plan task first
    planResult, err := a.PlanTask(ctx, task)
    if err != nil {
        // Log error but continue without plan
        zap.L().Warn("plan task failed", zap.Error(err))
        planResult = &PlanTaskResult{
            Steps: []string{task},
        }
    }

    // Save PlanTask LLM interaction to database
    if global.DB != nil && planResult != nil && planResult.Response != nil {
        requestJSON, _ := json.Marshal(planResult.Request)
        responseJSON, _ := json.Marshal(planResult.Response)
        interaction := &model.LLMInteraction{
            TaskID:      a.taskID,
            StepIndex:   -1, // -1 indicates task planning
            ModelID:     a.modelID,
            RequestType: "plan",
            Request:     string(requestJSON),
            Response:    string(responseJSON),
            RawResponse: planResult.Response.Raw,
            LatencyMs:   planResult.LatencyMs,
            CreatedAt:   time.Now(),
        }
        if err := global.DB.Create(interaction).Error; err != nil {
            zap.L().Warn("failed to save plan task LLM interaction", zap.Error(err))
        }
    }

    // Set plan steps
    a.SetPlanSteps(planResult.Steps)
    
    // ... 后续代码 ...
}
```

---

## 数据库记录

### LLMInteraction表结构

PlanTask的LLM交互记录保存到 `llm_interactions` 表，关键字段：

- `task_id`: 任务ID
- `step_index`: **-1**（表示任务规划）
- `request_type`: **"plan"**（表示任务规划请求）
- `request`: LLM请求数据（JSON格式）
- `response`: LLM响应数据（JSON格式）
- `raw_response`: 原始LLM响应
- `latency_ms`: 请求延迟（毫秒）
- `created_at`: 交互时间

### 查询示例

```sql
-- 查询任务的所有LLM交互记录（包括PlanTask）
SELECT 
    step_index,
    request_type,
    latency_ms,
    created_at
FROM llm_interactions 
WHERE task_id = 'xxx' 
ORDER BY step_index, created_at;

-- 只查询PlanTask的交互记录
SELECT * FROM llm_interactions 
WHERE task_id = 'xxx' AND step_index = -1;
```

---

## 数据流

```
用户输入任务
    ↓
CallbackAgent.Run()
    ↓
PlanTask() - 调用LLM拆分任务
    ↓
保存PlanTask LLM交互记录到数据库（step_index = -1）
    ↓
设置计划步骤
    ↓
保存任务记录到数据库（包含plan_steps）
    ↓
推送WebSocket事件（task_start，包含plan_steps）
    ↓
执行步骤循环...
```

---

## 测试验证

### 验证点

1. ✅ PlanTask被正确调用
2. ✅ PlanTask的LLM交互记录保存到数据库（step_index = -1）
3. ✅ 计划步骤正确设置到任务记录中
4. ✅ WebSocket事件包含计划步骤

### 测试查询

```sql
-- 验证PlanTask交互记录
SELECT 
    task_id,
    step_index,
    request_type,
    latency_ms,
    LENGTH(request) as request_size,
    LENGTH(response) as response_size
FROM llm_interactions 
WHERE step_index = -1 
ORDER BY created_at DESC 
LIMIT 10;

-- 验证任务记录包含计划步骤
SELECT 
    task_id,
    user_prompt,
    LENGTH(plan_steps) as plan_steps_size,
    status
FROM uiagent_tasks 
WHERE plan_steps IS NOT NULL AND plan_steps != ''
ORDER BY started_at DESC 
LIMIT 10;
```

---

## 注意事项

1. **错误处理**：
   - 如果PlanTask失败，使用原始任务作为单步
   - 不会因为PlanTask失败而中断任务执行

2. **数据完整性**：
   - 只有在 `planResult.Response != nil` 时才保存交互记录
   - 避免保存不完整的数据

3. **性能考虑**：
   - PlanTask的LLM调用会增加任务启动时间
   - 建议监控PlanTask的延迟时间

---

## 后续优化建议

1. **缓存机制**：
   - 对于相似的任务，可以缓存PlanTask的结果
   - 减少重复的LLM调用

2. **异步处理**：
   - 可以考虑异步执行PlanTask
   - 不阻塞任务启动

3. **重试机制**：
   - PlanTask失败时可以重试
   - 提高任务拆分的成功率

