# VisioBot Executor 调用链文档

## 概述

本文档详细描述了VisioBot Executor项目的完整调用链，从API请求到LLM调用，再到UI操作执行的完整流程。

## 1. 系统架构概览

```
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   HTTP API      │ -> │   Service       │ -> │   Agent         │ -> │   LLM           │
│   (Gin Router)  │    │   Layer         │    │   Layer         │    │   Layer         │
└─────────────────┘    └─────────────────┘    └─────────────────┘    └─────────────────┘
                                                            │
                                                            v
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Tools         │ -> │   Runner        │ -> │   Platform      │
│   Layer         │    │   Layer         │    │   Layer         │
└─────────────────┘    └─────────────────┘    └─────────────────┘
                                                            │
                                                            v
┌─────────────────┐    ┌─────────────────┐    ┌─────────────────┐
│   Device        │    │   ADB           │    │   UI            │
│   Manager       │    │   Commands      │    │   Operations    │
└─────────────────┘    └─────────────────┘    └─────────────────┘
```

## 2. 主要组件说明

### 2.1 HTTP API 层
- **位置**: `/executor/router/uiagent/uiagent.go`
- **功能**: 提供REST API接口
- **主要路由**:
  - `POST /api/v1/uiagent/run` - 运行UI Agent
  - `POST /api/v1/uiagent/step` - 单步执行
  - `GET /api/v1/uiagent/tasks` - 任务列表
  - `GET /api/v1/uiagent/tasks/:id` - 任务详情
  - `POST /api/v1/uiagent/tasks/:id/stop` - 停止任务

### 2.2 服务层 (Service Layer)
- **位置**: `/executor/service/uiagent/uiagent.go`
- **主要类**: `UIAgentService`
- **功能**: 业务逻辑处理，参数验证，任务管理

### 2.3 Agent层 (Agent Layer)
- **位置**: `/executor/llm/agent.go` 和 `/executor/uiagent/agent/agent.go`
- **主要类**: `LangChainAgent` 和 `DefaultAgent`
- **功能**: LLM交互，任务规划，步骤执行

### 2.4 LLM层 (LLM Layer)
- **位置**: `/executor/llm/client.go`
- **功能**: LLM API调用封装

### 2.5 工具层 (Tools Layer)
- **位置**: `/executor/llm/tools/`
- **功能**: UI操作工具定义和实现

### 2.6 运行器层 (Runner Layer)
- **位置**: `/executor/uiagent/runner/`
- **功能**: 实际执行UI操作

### 2.7 平台层 (Platform Layer)
- **位置**: `/executor/uiagent/platform/`
- **功能**: 设备平台抽象

## 3. 完整调用链

### 3.1 任务执行调用链 (RunUIAgent)

```
1. HTTP请求 → Gin Router
2. router.uiagent → service.UIAgentService.RunUIAgent()
3. service.RunUIAgent() → 验证参数，加载模型
4. service.createAgent() → 创建LangChainAgent
5. agent.Run() → 开始任务执行
6. agent.PlanTask() → 任务规划阶段
7. llm.GenerateContent() → LLM调用 (任务规划)
8. 循环执行每个步骤:
   a. agent.StepWithPlan() → 步骤执行
   b. agent.initExecutor() → 初始化LangChain Executor
   c. executor.Call() → LLM调用 (步骤执行)
   d. 解析LLM响应，提取工具调用
   e. tools执行UI操作
   f. platform.CaptureState() → 获取屏幕状态
9. 返回结果
```

### 3.2 单步执行调用链 (StepUIAgent)

```
1. HTTP请求 → Gin Router
2. router.uiagent → service.UIAgentService.StepUIAgent()
3. service.StepUIAgent() → 验证参数，加载模型
4. service.createAgent() → 创建LangChainAgent
5. agent.Step() → 单步执行
6. agent.initExecutor() → 初始化LangChain Executor
7. executor.Call() → LLM调用
8. 解析LLM响应，提取工具调用
9. tools执行UI操作
10. 返回结果
```

## 4. 关键方法调用序列

### 4.1 LangChainAgent.Run() 方法

```go
func (a *LangChainAgent) Run(ctx context.Context, task string) (*StepResult, error) {
    // 步骤1: 任务规划
    planResult, err := a.PlanTask(ctx, task)
    if err != nil {
        return nil, err
    }

    // 步骤2: 执行每个规划步骤
    for stepIndex, step := range planResult.Steps {
        result, err := a.StepWithPlan(ctx, step, stepIndex)
        if err != nil {
            return result, err
        }
        if result.Finished {
            return result, nil
        }
    }

    return lastResult, nil
}
```

### 4.2 LangChainAgent.PlanTask() 方法

```go
func (a *LangChainAgent) PlanTask(ctx context.Context, task string) (*PlanTaskResult, error) {
    // 构建任务规划提示词
    prompt := a.buildTaskPlanningPrompt(task)
    systemPrompt := a.getTaskPlanningSystemPrompt()

    // LLM调用
    messages := []llms.MessageContent{
        llms.TextParts(llms.ChatMessageTypeSystem, systemPrompt),
        llms.TextParts(llms.ChatMessageTypeHuman, prompt),
    }
    llmResult, err := a.llm.GenerateContent(ctx, messages)

    // 解析响应
    steps, err := a.parseTaskPlanningResponse(response)
    if err != nil {
        steps = []string{task} // 降级处理
    }

    return &PlanTaskResult{Steps: steps}, nil
}
```

### 4.3 LangChainAgent.StepWithPlan() 方法

```go
func (a *LangChainAgent) StepWithPlan(ctx context.Context, step string, stepIndex int) (*StepResult, error) {
    // 初始化executor
    if a.executor == nil {
        a.initExecutor(ctx, step)
    }

    // 获取屏幕状态
    state, err := a.platform.CaptureState(ctx)

    // 构建输入
    input := a.buildStepInputWithPlan(step, stepIndex, state)

    // LLM调用
    result, err := a.executor.Call(ctx, map[string]any{"input": input})

    // 解析输出
    output := result["output"].(string)
    action := a.parseAction(output)

    // 如果是工具调用，执行工具
    if len(result["intermediateSteps"].([]schema.AgentStep)) > 0 {
        // 执行工具...
    }

    return &StepResult{Action: action, Finished: finished}, nil
}
```

## 5. 工具调用流程

### 5.1 UI工具执行流程

```
1. LLM返回工具调用 → parseAction() 解析
2. 识别工具名称和参数 → TapTool.Call()
3. 工具调用Runner → RunnerAdapter.Tap()
4. Runner调用实际执行器 → ADBRunner.RunStep()
5. 执行ADB命令或HTTP请求
6. 返回执行结果
```

### 5.2 工具类型

#### UI操作工具
- TapTool → Runner.Tap() → 点击操作
- SwipeTool → Runner.Swipe() → 滑动操作
- TypeTool → Runner.Type() → 输入文本
- LaunchTool → Runner.Launch() → 启动应用
- BackTool → Runner.Back() → 返回操作
- HomeTool → Runner.Home() → 主屏幕
- WaitTool → Runner.Wait() → 等待操作
- LongPressTool → Runner.LongPress() → 长按操作
- DoubleTapTool → Runner.DoubleTap() → 双击操作

#### 任务控制工具
- FinishTool → 标记任务完成
- SkipTool → 跳过当前步骤

## 6. 数据流向

### 6.1 请求数据流

```
HTTP Request
    ↓
Gin Router (绑定参数)
    ↓
UIAgentService (业务验证)
    ↓
Agent (任务规划/执行)
    ↓
LLM Client (API调用)
    ↓
LLM Service (推理)
    ↓
LLM Response
```

### 6.2 执行数据流

```
LLM Response (工具调用)
    ↓
Action Parser (解析意图)
    ↓
Tool Selection (选择工具)
    ↓
Tool Execution (执行工具)
    ↓
Runner (调用执行器)
    ↓
Platform (设备交互)
    ↓
Device (实际操作)
```

### 6.3 状态数据流

```
Platform.CaptureState()
    ↓
Screenshot + Page Source
    ↓
Screen State (状态信息)
    ↓
LLM Input (上下文)
    ↓
LLM Reasoning (推理)
    ↓
Action Planning (动作规划)
```

## 7. 错误处理链

### 7.1 异常处理层次

```
1. HTTP层错误 (400/500)
   - 参数验证失败
   - 设备未连接
   - 模型未找到

2. 服务层错误
   - Agent创建失败
   - 数据库操作失败

3. Agent层错误
   - LLM调用失败
   - 响应解析失败
   - 工具执行失败

4. 工具层错误
   - 设备通信失败
   - 操作执行失败
```

### 7.2 降级策略

```
LLM调用失败 → 返回错误结果
任务规划失败 → 降级为单步执行
步骤规划失败 → 使用原始步骤
工具执行失败 → 记录错误，继续执行
设备连接失败 → 任务失败
```

## 8. 异步处理机制

### 8.1 任务执行异步化

```go
// 启动异步任务
go func() {
    defer cleanup()
    result, err := agent.Run(ctx, task)
    // 处理结果，更新数据库，发送事件
}()
```

### 8.2 事件广播机制

```go
// WebSocket事件广播
websocket.BroadcastEvent(taskID, &model.TaskEvent{
    Type:      model.EventTypeTaskStart,
    Timestamp: time.Now(),
    TaskID:    taskID,
    Payload:   payload,
})
```

## 9. 数据库交互

### 9.1 任务记录

```sql
-- 任务表 (UIAgentTask)
CREATE TABLE ui_agent_tasks (
    task_id VARCHAR PRIMARY KEY,
    device_id VARCHAR,
    model_id BIGINT,
    user_prompt TEXT,
    status VARCHAR,
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    error TEXT,
    plan_steps JSON,
    created_at TIMESTAMP,
    updated_at TIMESTAMP
);
```

### 9.2 LLM交互记录

```sql
-- LLM交互表 (LLMInteraction)
CREATE TABLE llm_interactions (
    id BIGINT PRIMARY KEY,
    task_id VARCHAR,
    step_index INT,
    model_id BIGINT,
    request_type VARCHAR,
    request TEXT,
    response TEXT,
    raw_response TEXT,
    tokens_used INT,
    latency_ms BIGINT,
    created_at TIMESTAMP
);
```

## 10. 配置和依赖

### 10.1 环境配置

- **EXECUTOR_PORT**: 服务端口
- **EXECUTOR_TOKEN**: 认证令牌
- **DEBUG_MODE**: 调试模式

### 10.2 模型配置

- **BaseURL**: LLM API地址
- **APIKey**: API密钥
- **Model**: 模型名称
- **ReasoningEffort**: 推理强度

### 10.3 设备配置

- **DeviceID**: 设备标识符
- **RunnerType**: 运行器类型 (adb/httprunner)
- **Platform**: 平台类型 (android)

## 11. 总结

VisioBot Executor的调用链采用了分层架构设计：

1. **表现层**: HTTP API提供外部接口
2. **业务层**: 服务层处理业务逻辑和任务管理
3. **智能层**: Agent层与LLM交互，实现任务规划和执行
4. **工具层**: Tools层定义和实现UI操作工具
5. **执行层**: Runner和Platform层实现具体的设备操作

这种设计确保了系统的可扩展性、可维护性和可靠性，同时支持复杂的UI自动化任务执行。
