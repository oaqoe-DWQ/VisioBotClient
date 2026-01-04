# UI-Agent 实时反馈与数据持久化实现

## 实现概述

已实现UI-Agent的实时反馈和数据持久化功能，包括：
1. 实时推送执行步骤、截图、思考过程到前端
2. 保存任务、步骤、LLM交互记录到数据库
3. 前端WebSocket连接和实时显示

---

## 数据库模型

### 1. UIAgentTask - 任务记录

存储任务基本信息：
- `task_id`: 唯一任务ID
- `user_prompt`: 用户输入的原始任务描述
- `device_id`: 目标设备
- `model_id`: 使用的LLM模型ID
- `status`: 任务状态（running, completed, failed）
- `plan_steps`: 任务拆分后的步骤列表（JSON格式）
- `started_at`, `completed_at`: 开始和完成时间

### 2. UIAgentStep - 步骤记录

存储每个执行步骤的详细信息：
- `task_id`: 所属任务ID
- `step_index`: 步骤索引
- `action_name`: 动作名称（Tap, Type等）
- `action_params`: 动作参数（JSON格式）
- `thinking`: AI思考过程
- `message`: AI消息/回答
- `current_app`: 当前应用名称
- `screenshot_base64`: 截图base64数据
- `page_source`: 页面源XML
- `success`: 是否成功
- `error`: 错误信息
- `started_at`, `ended_at`, `duration_ms`: 时间信息

### 3. LLMInteraction - LLM交互记录

存储每次与LLM的交互：
- `task_id`: 所属任务ID
- `step_index`: 步骤索引（-1表示任务规划）
- `model_id`: LLM模型ID
- `request_type`: 请求类型（plan, step等）
- `request`: 请求数据（JSON格式）
- `response`: 响应数据（JSON格式）
- `raw_response`: 原始响应
- `tokens_used`: 使用的token数（如果可用）
- `latency_ms`: 请求延迟（毫秒）
- `created_at`: 交互时间

---

## 后端实现

### CallbackAgent包装器

`uiagent/agent/callback_agent.go` 实现了带回调的Agent包装器：

**主要功能**：
1. **任务记录**：在`Run()`开始时创建任务记录
2. **步骤记录**：每次`StepWithCallbacks()`执行时：
   - 获取截图和页面源
   - 调用LLM
   - 保存LLM交互记录
   - 执行动作
   - 保存步骤记录
   - 推送WebSocket事件

**WebSocket事件类型**：
- `task_start`: 任务开始（包含计划步骤）
- `step_start`: 步骤开始
- `screenshot`: 截图更新（包含base64数据）
- `thinking`: AI思考过程
- `action`: 执行的动作
- `step_end`: 步骤结束（包含成功/失败信息）
- `task_end`: 任务结束
- `error`: 错误信息

### 使用方式

```go
// 创建基础Agent
baseAgent := agent.NewDefaultAgent(...)

// 包装为CallbackAgent
callbackAgent := agent.NewCallbackAgent(baseAgent, taskID, modelID)

// 执行任务（自动保存和推送）
result, err := callbackAgent.Run(ctx, task)
```

---

## 前端实现

### WebSocket连接

在`web/src/views/home/index.vue`中实现：

1. **连接WebSocket**：
   ```javascript
   connectWebSocket(taskID)
   ```
   - 连接到 `/ws/v1/tasks/{taskID}/events`
   - 使用token进行认证

2. **事件处理**：
   ```javascript
   handleWebSocketEvent(event)
   ```
   - 根据事件类型更新UI
   - 显示步骤、思考过程、截图等

### 实时显示内容

1. **任务开始**：显示计划步骤列表
2. **步骤执行**：显示步骤索引和状态
3. **截图更新**：实时更新设备屏幕截图
4. **思考过程**：显示AI的思考内容
5. **动作执行**：显示执行的动作和参数
6. **步骤完成**：显示成功/失败和耗时
7. **任务完成**：显示最终结果

---

## 数据流

```
用户输入任务
    ↓
创建任务记录（数据库）
    ↓
启动Agent（后台执行）
    ↓
每次Step执行：
    ↓
1. 获取截图和页面源
    ↓
2. 调用LLM（保存交互记录）
    ↓
3. 推送WebSocket事件（截图、思考、动作）
    ↓
4. 执行动作
    ↓
5. 保存步骤记录（数据库）
    ↓
6. 推送WebSocket事件（步骤完成）
    ↓
任务完成
    ↓
更新任务状态（数据库）
    ↓
推送WebSocket事件（任务完成）
```

---

## 使用示例

### 后端API调用

```bash
POST /api/v1/uiagent/run
{
  "task": "通过qq给61发送打招呼信息",
  "device_id": "device_serial",
  "model_id": 1,
  "max_steps": 50,
  "lang": "zh"
}

# 返回
{
  "task_id": "uuid",
  "message": "Task started, connect to WebSocket for real-time updates"
}
```

### 前端WebSocket连接

```javascript
// 自动连接（在handleCreateTask中）
connectWebSocket(response.task_id)

// WebSocket URL
ws://127.0.0.1:8080/ws/v1/tasks/{task_id}/events?token={token}
```

### 接收的事件示例

```json
// 任务开始
{
  "type": "task_start",
  "task_id": "uuid",
  "payload": {
    "task": "通过qq给61发送打招呼信息",
    "plan_steps": [
      "打开qq",
      "搜索61这个用户",
      "打开和61的聊天窗口",
      "生成一个打招呼语句并发送"
    ]
  }
}

// 截图更新
{
  "type": "screenshot",
  "task_id": "uuid",
  "payload": {
    "step_index": 0,
    "base64": "iVBORw0KGgoAAAANSUhEUgAA..."
  }
}

// 思考过程
{
  "type": "thinking",
  "task_id": "uuid",
  "payload": {
    "step_index": 0,
    "thinking": "我需要先打开QQ应用..."
  }
}

// 执行动作
{
  "type": "action",
  "task_id": "uuid",
  "payload": {
    "step_index": 0,
    "action": "Launch",
    "params": {
      "package": "com.tencent.mobileqq"
    }
  }
}
```

---

## 数据库查询示例

### 查询任务记录

```sql
SELECT * FROM uiagent_tasks WHERE task_id = 'xxx';
```

### 查询步骤记录

```sql
SELECT * FROM uiagent_steps WHERE task_id = 'xxx' ORDER BY step_index;
```

### 查询LLM交互记录

```sql
SELECT * FROM llm_interactions WHERE task_id = 'xxx' ORDER BY step_index, created_at;
```

---

## 注意事项

1. **截图数据大小**：
   - 截图base64数据可能很大（几MB）
   - 数据库存储时注意性能
   - 可以考虑只存储URL，base64数据通过WebSocket推送

2. **WebSocket连接**：
   - 前端需要处理连接断开和重连
   - 任务完成后自动关闭连接

3. **并发任务**：
   - 每个任务有独立的WebSocket连接
   - 前端可以同时监听多个任务

4. **数据清理**：
   - 定期清理旧的截图和交互记录
   - 考虑数据保留策略

---

## 后续优化建议

1. **截图存储优化**：
   - 只保存截图URL到数据库
   - base64数据仅通过WebSocket推送

2. **分页查询**：
   - 步骤记录可能很多，需要分页查询

3. **数据导出**：
   - 支持导出任务执行记录
   - 包含所有步骤和截图

4. **统计分析**：
   - 任务成功率统计
   - LLM响应时间分析
   - 常见错误分析

