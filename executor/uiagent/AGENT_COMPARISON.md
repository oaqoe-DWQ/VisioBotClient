# UI Agent vs AutoGLM Phone Agent 对比分析

## 概述

本文档对比了两个项目的agent实现：
- **UI Agent**: `/Users/taylor/Documents/lingce/VisioBot/executor/uiagent` (Go实现)
- **AutoGLM Phone Agent**: `/Users/taylor/Documents/lingce/ui/Open-AutoGLM/phone_agent` (Python实现)

---

## 1. 技术架构对比

### 1.1 编程语言与框架

| 特性 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **语言** | Go | Python |
| **框架** | 自定义架构 | 自定义架构 |
| **依赖管理** | Go modules | Python requirements.txt |
| **类型系统** | 强类型（Go） | 动态类型（Python） |

### 1.2 代码组织

**UI Agent (Go)**:
```
uiagent/
├── agent/          # Agent核心逻辑
├── actions/        # 动作解析和执行
├── model/          # 模型客户端抽象
├── platform/       # 平台抽象（Android等）
├── runner/         # 执行器（HttpRunner集成）
└── config/         # 配置和提示词
```

**AutoGLM Phone Agent (Python)**:
```
phone_agent/
├── agent.py        # Agent主类
├── actions/         # 动作处理
├── adb/            # ADB操作封装
├── model/          # 模型客户端
└── config/         # 配置和提示词
```

---

## 2. 核心功能对比

### 2.1 Agent执行流程

#### AutoGLM Phone Agent
```python
# 简单的think-act循环
def run(self, task: str):
    # 第一步：带任务的用户提示
    result = self._execute_step(task, is_first=True)
    
    # 后续步骤：循环执行直到完成
    while self._step_count < self.agent_config.max_steps:
        result = self._execute_step(is_first=False)
        if result.finished:
            return result.message
```

**特点**：
- ✅ 简单直接的think-act循环
- ✅ 每次步骤都捕获屏幕状态
- ✅ 维护完整的对话上下文
- ❌ 没有任务规划能力
- ❌ 没有步骤级别的拆分

#### UI Agent
```go
// 带任务规划的复杂流程
func (a *DefaultAgent) Run(ctx context.Context, task string) {
    // 1. 任务规划：将任务拆分成步骤
    planResult, err := a.PlanTask(ctx, task)
    
    // 2. 执行步骤循环
    for i := 0; i < maxSteps; i++ {
        stepResult, err := a.Step(ctx, task)
        // ...
    }
}

func (a *DefaultAgent) Step(ctx context.Context, task string) {
    // 1. 捕获状态
    state := a.Platform.CaptureState(ctx)
    
    // 2. 构建消息上下文
    messages := a.buildMessages(ctx, task, state)
    
    // 3. 调用模型
    resp := a.ModelClient.Complete(messages)
    
    // 4. 解析和执行动作
    // ...
}
```

**特点**：
- ✅ **任务规划**：`PlanTask()` 将任务拆分成步骤
- ✅ **步骤规划**：`PlanStepActions()` 将步骤拆分成操作列表
- ✅ **上下文管理**：更精细的上下文构建和管理
- ✅ **操作历史**：记录已完成的操作历史
- ✅ **步骤跟踪**：跟踪当前步骤和剩余步骤
- ✅ **跳过机制**：支持`Skip()`操作跳过已完成的步骤

### 2.2 任务规划能力

| 功能 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **任务拆分** | ✅ `PlanTask()` - 将任务拆分成步骤 | ❌ 无 |
| **步骤拆分** | ✅ `PlanStepActions()` - 将步骤拆分成操作 | ❌ 无 |
| **步骤跟踪** | ✅ 跟踪当前步骤索引和剩余步骤 | ❌ 无 |
| **步骤跳过** | ✅ `Skip()` 操作支持跳过已完成步骤 | ❌ 无 |
| **计划存储** | ✅ 存储在`RunLog.Variables["plan_steps"]` | ❌ 无 |

**UI Agent的规划示例**：
```go
// 任务："通过qq给61发送打招呼信息"
// 规划结果：
planSteps := []string{
    "步骤1：检查当前app，如果不是QQ，执行Launch",
    "步骤2：找到搜索框，执行Tap",
    "步骤3：输入'61'，执行Type",
    // ...
}
```

### 2.3 上下文管理

#### AutoGLM Phone Agent
```python
# 简单的消息上下文
self._context = []

# 第一步：添加系统消息和用户消息
if is_first:
    self._context.append(system_message)
    self._context.append(user_message_with_task)

# 后续步骤：只添加屏幕信息
else:
    screen_info = MessageBuilder.build_screen_info(current_app)
    self._context.append(user_message_with_screen_info)

# 执行后：移除图片，添加助手回复
self._context[-1] = MessageBuilder.remove_images_from_message(...)
self._context.append(assistant_message)
```

**特点**：
- ✅ 维护完整对话历史
- ✅ 自动移除图片节省token
- ✅ 使用`<think>`和`<answer>`格式

#### UI Agent
```go
// 更精细的上下文管理
type DefaultAgent struct {
    messageContext   []model.Message      // 完整消息历史
    operationHistory []OperationHistory   // 已完成操作历史
}

// 构建消息时考虑：
// 1. 系统提示词
// 2. 任务描述和计划步骤
// 3. 当前页面状态（应用、页面源）
// 4. 已完成的操作历史
// 5. 当前步骤和剩余步骤
func (a *DefaultAgent) buildMessages(ctx, task, state) []model.Message {
    // 第一步：系统消息 + 完整任务提示
    // 后续步骤：使用已有上下文 + 新的屏幕信息
}
```

**特点**：
- ✅ **操作历史记录**：记录每个步骤的思考和动作
- ✅ **计划步骤集成**：在提示词中包含计划步骤
- ✅ **步骤状态跟踪**：显示当前步骤和剩余步骤
- ✅ **页面状态描述**：包含页面源（XML）信息
- ✅ **智能上下文构建**：根据步骤索引动态构建提示词

### 2.4 提示词构建

#### AutoGLM Phone Agent
```python
# 简单的屏幕信息构建
def build_screen_info(current_app: str, **extra_info) -> str:
    info = {"current_app": current_app, **extra_info}
    return json.dumps(info, ensure_ascii=False)

# 用户消息格式
# 第一步："{task}\n\n{screen_info}"
# 后续：  "** Screen Info **\n\n{screen_info}"
```

#### UI Agent
```go
// 更详细的提示词构建
func (a *DefaultAgent) composePrompt(task string, state ScreenInfo) string {
    // 1. 系统提示词
    // 2. 任务描述
    // 3. 计划步骤列表
    // 4. 当前页面状态（应用、页面源）
    // 5. 已完成的操作历史
    // 6. 当前步骤和剩余步骤
    // 7. 步骤判断逻辑（是否需要跳过）
    // 8. 已安装应用列表（首次步骤）
}
```

**UI Agent的提示词特点**：
- ✅ **计划步骤展示**：清晰展示所有计划步骤
- ✅ **步骤判断指导**：指导模型判断是否需要执行当前步骤
- ✅ **操作历史回顾**：回顾已完成的操作
- ✅ **页面源信息**：包含XML页面源（截断到2000字符）
- ✅ **应用列表**：首次步骤时提供已安装应用列表

---

## 3. 模型调用对比

### 3.1 模型客户端接口

#### AutoGLM Phone Agent
```python
class ModelClient:
    def request(self, messages: list[dict]) -> ModelResponse:
        # 流式调用
        stream = self.client.chat.completions.create(
            messages=messages,
            model=self.config.model_name,
            stream=True,  # 流式输出
        )
        
        # 实时解析thinking和action
        # 记录性能指标：time_to_first_token, time_to_thinking_end, total_time
```

**特点**：
- ✅ **流式调用**：实时显示thinking过程
- ✅ **性能指标**：记录TTFT、thinking结束时间、总时间
- ✅ **实时解析**：边接收边解析thinking和action标记
- ✅ **打印输出**：实时打印thinking内容

#### UI Agent
```go
type Client interface {
    Complete(ctx context.Context, messages []Message, cfg ModelConfig) (*Response, error)
    CompleteStream(ctx context.Context, messages []Message, cfg ModelConfig, onToken func(token string)) (*Response, error)
}

// 实现包含重试机制
func completeWithRetry(ctx context.Context, client model.Client, messages []model.Message, modelName string, maxRetries int) (*model.Response, error) {
    // 带重试的调用
}
```

**特点**：
- ✅ **重试机制**：`completeWithRetry()` 支持超时重试（最多3次）
- ✅ **流式支持**：`CompleteStream()` 支持流式调用
- ✅ **请求记录**：记录请求数据和响应数据（用于`PlanTask`和`PlanStepActions`）
- ✅ **延迟统计**：记录请求延迟（毫秒）

### 3.2 响应解析

#### AutoGLM Phone Agent
```python
def _parse_response(self, content: str) -> tuple[str, str]:
    # 解析规则：
    # 1. 优先查找 'finish(message='
    # 2. 其次查找 'do(action='
    # 3. 回退到XML标签解析 '<answer>'
    # 4. 否则返回空thinking和完整内容作为action
```

#### UI Agent
```go
// 支持多种解析方式
type Parser interface {
    Parse(raw string) (ParsedAction, error)
}

// JSONParser支持：
// 1. 函数调用格式：do(action="Tap", x=0.5, y=0.4)
// 2. JSON格式：{"meta":"do","name":"Tap","args":{"x":0.5,"y":0.4}}
```

### 3.3 模型配置

| 配置项 | UI Agent | AutoGLM Phone Agent |
|--------|----------|---------------------|
| **Base URL** | ✅ `ModelConfig.BaseURL` | ✅ `ModelConfig.base_url` |
| **API Key** | ✅ `ModelConfig.APIKey` | ✅ `ModelConfig.api_key` |
| **Model Name** | ✅ `ModelConfig.Model` | ✅ `ModelConfig.model_name` |
| **Max Tokens** | ❌ 未显式配置 | ✅ `max_tokens=3000` |
| **Temperature** | ❌ 未显式配置 | ✅ `temperature=0.0` |
| **Top P** | ❌ 未显式配置 | ✅ `top_p=0.85` |
| **Frequency Penalty** | ❌ 未显式配置 | ✅ `frequency_penalty=0.2` |
| **Extra Body** | ❌ 未显式配置 | ✅ `extra_body={}` |

---

## 4. 自动化能力对比

### 4.1 支持的动作类型

#### AutoGLM Phone Agent
```python
支持的动作：
- Launch          # 启动应用
- Tap             # 点击
- Type            # 输入文本
- Type_Name       # 输入人名
- Swipe           # 滑动
- Back            # 返回
- Home            # 回到桌面
- Double Tap      # 双击
- Long Press      # 长按
- Wait            # 等待
- Take_over       # 用户接管
- Note            # 记录内容
- Call_API        # API调用
- Interact        # 交互请求
```

#### UI Agent
```go
支持的动作（通过ActionHandler）：
- Launch          # 启动应用（使用package）
- Tap             # 点击（支持坐标和selector）
- Type            # 输入文本
- Type_Name       # 输入人名
- Swipe           # 滑动
- Back            # 返回
- Home            # 回到桌面
- Double Tap      # 双击
- Long Press      # 长按
- Wait            # 等待（duration_ms）
- Take_over       # 用户接管
- Note            # 记录内容
- Call_API        # API调用
- Interact        # 交互请求
- Skip            # 跳过步骤（新增）
```

**UI Agent的增强**：
- ✅ **Skip操作**：支持跳过已完成的步骤
- ✅ **Tap增强**：支持selector定位（text/id/xpath/description）
- ✅ **坐标系统**：使用0~1相对比例（更灵活）

### 4.2 坐标系统

| 特性 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **坐标格式** | 0~1相对比例（0.5表示中心） | 0~999相对坐标 |
| **Tap坐标** | `x=0.5, y=0.4` | `element=[x,y]` (0-999) |
| **Swipe坐标** | `from_x=0.5, from_y=0.8, to_x=0.5, to_y=0.2` | `start=[x1,y1], end=[x2,y2]` (0-999) |
| **元素定位** | ✅ 支持selector（text/id/xpath） | ❌ 仅支持坐标 |

### 4.3 执行器集成

#### AutoGLM Phone Agent
```python
# 直接使用ADB操作
from phone_agent.adb import tap, swipe, type_text, launch_app, ...

# 动作执行
def execute(self, action, screen_width, screen_height):
    # 直接调用ADB函数
    tap(x, y, self.device_id)
```

#### UI Agent
```go
// 抽象的执行器接口
type UIRunner interface {
    RunStep(ctx context.Context, step ActionStep) (StepExecResult, error)
}

// 集成HttpRunner
type HRPRunner struct {
    // HttpRunner集成，支持更复杂的执行流程
}

// 支持重试
func runStepWithRetry(ctx context.Context, runner UIRunner, step ActionStep, maxRetries int) (StepExecResult, error) {
    // 带重试的执行
}
```

**UI Agent的优势**：
- ✅ **执行器抽象**：`UIRunner`接口支持多种实现
- ✅ **HttpRunner集成**：支持更复杂的测试流程
- ✅ **重试机制**：步骤执行失败时自动重试
- ✅ **平台抽象**：`Platform`接口支持多种平台（Android等）

---

## 5. 错误处理和重试机制

### 5.1 模型调用重试

| 特性 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **模型调用重试** | ✅ `completeWithRetry()` (最多3次) | ❌ 无重试 |
| **超时处理** | ✅ 支持超时重试 | ❌ 无 |
| **步骤执行重试** | ✅ `runStepWithRetry()` (最多3次) | ❌ 无重试 |

### 5.2 错误处理

#### AutoGLM Phone Agent
```python
try:
    response = self.model_client.request(self._context)
except Exception as e:
    return StepResult(
        success=False,
        finished=True,
        message=f"Model error: {e}",
    )

try:
    result = self.action_handler.execute(...)
except Exception as e:
    result = self.action_handler.execute(
        finish(message=str(e)), ...
    )
```

#### UI Agent
```go
// 更详细的错误处理
resp, err := completeWithRetry(ctx, a.ModelClient, messages, a.Config.Model, 3)
if err != nil {
    return nil, fmt.Errorf("model complete: %w", err)
}

execRes, err := runStepWithRetry(ctx, a.Runner, step, 3)
if err != nil {
    return &StepResult{
        Success:  false,
        Finished: false,
        Err:      err,
    }, err
}
```

---

## 6. 日志和追踪

### 6.1 执行日志

#### AutoGLM Phone Agent
```python
# 简单的步骤计数
self._step_count = 0

# 上下文访问
@property
def context(self) -> list[dict]:
    return self._context.copy()

@property
def step_count(self) -> int:
    return self._step_count
```

#### UI Agent
```go
// 详细的执行日志
type RunLog struct {
    Task      string
    DeviceID  string
    Steps     []StepExecution      // 每个步骤的详细记录
    Variables map[string]interface{} // 共享变量（如plan_steps）
}

type StepExecution struct {
    Index  int
    Action ActionStep
    Result StepExecResult
}

type OperationHistory struct {
    StepIndex int
    Thinking  string
    Action    string
}
```

**UI Agent的优势**：
- ✅ **详细日志**：记录每个步骤的动作和结果
- ✅ **操作历史**：记录思考和动作的对应关系
- ✅ **变量存储**：支持在运行过程中存储变量（如计划步骤）
- ✅ **可导出**：`RunLog`可以导出用于回放或分析

### 6.2 性能指标

| 指标 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **请求延迟** | ✅ `LatencyMs` (毫秒) | ✅ `total_time` (秒) |
| **TTFT** | ❌ 未记录 | ✅ `time_to_first_token` |
| **Thinking时间** | ❌ 未记录 | ✅ `time_to_thinking_end` |
| **步骤执行时间** | ✅ `StepExecResult.StartedAt/EndedAt` | ❌ 未记录 |

---

## 7. 配置和提示词

### 7.1 系统提示词

#### AutoGLM Phone Agent
```python
SYSTEM_PROMPT = """
今天的日期是: {date}
你是一个智能体分析专家...
操作指令及其作用如下：
- do(action="Launch", app="xxx")
- do(action="Tap", element=[x,y])
...
"""
```

#### UI Agent
```go
// 更详细的提示词，包含：
// 1. 任务拆分示例
// 2. 输出格式要求（函数调用和JSON）
// 3. 坐标系统说明（0~1相对比例）
// 4. Selector定位说明
// 5. Skip操作说明
```

**UI Agent的提示词增强**：
- ✅ **任务拆分示例**：提供具体的任务拆分示例
- ✅ **输出格式说明**：明确支持函数调用和JSON两种格式
- ✅ **坐标系统说明**：详细说明0~1相对比例系统
- ✅ **Selector说明**：说明如何使用text/id/xpath定位
- ✅ **Skip操作**：说明何时使用Skip跳过步骤

### 7.2 多语言支持

| 特性 | UI Agent | AutoGLM Phone Agent |
|------|----------|---------------------|
| **中文** | ✅ `lang="zh"` | ✅ `lang="cn"` |
| **英文** | ✅ `lang="en"` | ✅ `lang="en"` |
| **日期格式** | ✅ 中文：YYYY年MM月DD日 星期X | ✅ 中文：YYYY年MM月DD日 |
| **提示词本地化** | ✅ 完整的中英文提示词 | ✅ 完整的中英文提示词 |

---

## 8. 总结：主要差异

### 8.1 UI Agent的优势

1. **任务规划能力** ⭐⭐⭐⭐⭐
   - ✅ 任务拆分（PlanTask）
   - ✅ 步骤拆分（PlanStepActions）
   - ✅ 步骤跟踪和跳过

2. **上下文管理** ⭐⭐⭐⭐⭐
   - ✅ 操作历史记录
   - ✅ 计划步骤集成
   - ✅ 智能提示词构建

3. **错误处理** ⭐⭐⭐⭐
   - ✅ 模型调用重试
   - ✅ 步骤执行重试
   - ✅ 详细的错误信息

4. **执行器抽象** ⭐⭐⭐⭐
   - ✅ 平台抽象（Platform接口）
   - ✅ 执行器抽象（UIRunner接口）
   - ✅ HttpRunner集成

5. **日志和追踪** ⭐⭐⭐⭐
   - ✅ 详细的执行日志
   - ✅ 操作历史记录
   - ✅ 可导出的RunLog

### 8.2 AutoGLM Phone Agent的优势

1. **流式调用体验** ⭐⭐⭐⭐⭐
   - ✅ 实时显示thinking过程
   - ✅ 性能指标实时显示
   - ✅ 更好的调试体验

2. **模型配置** ⭐⭐⭐⭐
   - ✅ 完整的模型参数配置
   - ✅ Temperature、Top P等参数

3. **代码简洁性** ⭐⭐⭐⭐
   - ✅ 简单直接的实现
   - ✅ 易于理解和维护
   - ✅ Python生态丰富

4. **性能指标** ⭐⭐⭐⭐
   - ✅ TTFT（Time to First Token）
   - ✅ Thinking结束时间
   - ✅ 总推理时间

### 8.3 功能对比矩阵

| 功能 | UI Agent | AutoGLM Phone Agent | 说明 |
|------|----------|---------------------|------|
| **任务规划** | ✅ | ❌ | UI Agent有任务和步骤规划 |
| **步骤跟踪** | ✅ | ❌ | UI Agent跟踪当前步骤和剩余步骤 |
| **Skip操作** | ✅ | ❌ | UI Agent支持跳过已完成步骤 |
| **Selector定位** | ✅ | ❌ | UI Agent支持text/id/xpath定位 |
| **操作历史** | ✅ | ❌ | UI Agent记录操作历史 |
| **重试机制** | ✅ | ❌ | UI Agent有模型和步骤重试 |
| **流式调用** | ✅ | ✅ | 两者都支持 |
| **性能指标** | ⚠️ | ✅ | AutoGLM有更详细的性能指标 |
| **执行器抽象** | ✅ | ❌ | UI Agent有执行器抽象 |
| **HttpRunner集成** | ✅ | ❌ | UI Agent集成HttpRunner |
| **代码简洁性** | ⚠️ | ✅ | AutoGLM更简洁 |

### 8.4 适用场景

**UI Agent适合**：
- ✅ 需要任务规划的复杂场景
- ✅ 需要步骤跟踪和跳过的场景
- ✅ 需要详细日志和追踪的场景
- ✅ 需要集成测试框架的场景
- ✅ 需要多平台支持的场景

**AutoGLM Phone Agent适合**：
- ✅ 简单的自动化任务
- ✅ 需要实时调试的场景
- ✅ 需要快速原型开发的场景
- ✅ 需要详细性能分析的场景
- ✅ Python生态的项目

---

## 9. 建议改进方向

### 9.1 UI Agent可以借鉴AutoGLM的地方

1. **流式调用体验**
   - 实现实时显示thinking过程
   - 添加性能指标（TTFT、Thinking时间）

2. **模型配置**
   - 添加Temperature、Top P等参数配置
   - 支持extra_body等高级配置

3. **代码简化**
   - 简化部分复杂逻辑
   - 提高代码可读性

### 9.2 AutoGLM可以借鉴UI Agent的地方

1. **任务规划**
   - 添加任务拆分能力
   - 添加步骤跟踪

2. **重试机制**
   - 添加模型调用重试
   - 添加步骤执行重试

3. **执行器抽象**
   - 抽象执行器接口
   - 支持多种执行器实现

4. **日志和追踪**
   - 添加详细的执行日志
   - 添加操作历史记录

---

## 10. 结论

两个agent各有优势：

- **UI Agent**：功能更全面，适合复杂的自动化场景，有任务规划、步骤跟踪、重试机制等高级功能
- **AutoGLM Phone Agent**：实现更简洁，适合快速开发和调试，有更好的流式调用体验和性能指标

建议根据具体需求选择合适的实现，或者将两者的优势结合起来。

