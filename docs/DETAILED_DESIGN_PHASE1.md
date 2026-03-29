# 详细设计: Model Router Gateway - Phase 1

## 1. 模块职责

### 1.1 总体职责
Model Router Gateway（以下简称"网关"）是 OpenClaw 的智能模型路由代理，Phase 1 阶段实现以下核心职责：

| 模块 | 职责描述 |
|------|----------|
| **HTTP Server** | 提供 OpenAI-compatible REST API 端点，接收 chat completions 请求 |
| **Config Manager** | 加载和管理 YAML/JSON 配置文件，支持三档模型配置（Fast/Small/Big） |
| **Router Engine** | 根据 Bypass 策略或复杂度评分，选择目标模型 |
| **Proxy Handler** | 透传请求至目标模型，支持 SSE 流式响应 |
| **Health Check** | 提供 `/health` 端点用于服务健康检查 |

### 1.2 Phase 1 边界
**Phase 1 包含：**
- ✅ HTTP Server 基础框架（Gin/FastHTTP）
- ✅ 配置文件解析（YAML）
- ✅ Bypass 开关（Header 和 Config 双模式）
- ✅ SSE 流式透传
- ✅ OpenAI Chat Completions API 兼容

**Phase 1 不包含：**
- ❌ Fast 模型复杂度分析
- ❌ 智能路由决策
- ❌ 降级回退机制
- ❌ 可观测性埋点

---

## 2. 数据模型

### 2.1 配置模型

```go
// Config 根配置
type Config struct {
    Router  RouterConfig  `yaml:"router" json:"router"`
    Models  ModelsConfig  `yaml:"models" json:"models"`
}

// RouterConfig 路由配置
type RouterConfig struct {
    ComplexityThreshold int           `yaml:"complexity_threshold" json:"complexity_threshold"`
    ReturnRoutingReason bool          `yaml:"return_routing_reason" json:"return_routing_reason"`
    BypassFastModel     bool          `yaml:"bypass_fast_model" json:"bypass_fast_model"`
    DefaultModel        string        `yaml:"default_model" json:"default_model"` // "small" or "big"
    Fallback            FallbackConfig `yaml:"fallback" json:"fallback"`
}

// FallbackConfig 降级配置（Phase 1 预留）
type FallbackConfig struct {
    Enabled        bool `yaml:"enabled" json:"enabled"`
    RetryOnEmpty   bool `yaml:"retry_on_empty" json:"retry_on_empty"`
    RetryOnError   bool `yaml:"retry_on_error" json:"retry_on_error"`
}

// ModelsConfig 三档模型配置
type ModelsConfig struct {
    Fast  ModelConfig `yaml:"fast" json:"fast"`
    Small ModelConfig `yaml:"small" json:"small"`
    Big   ModelConfig `yaml:"big" json:"big"`
}

// ModelConfig 单个模型配置
type ModelConfig struct {
    Name       string            `yaml:"name" json:"name"`
    APIBase    string            `yaml:"api_base" json:"api_base"`
    APIKey     string            `yaml:"api_key" json:"api_key"`
    TimeoutMS  int               `yaml:"timeout_ms" json:"timeout_ms"`
    Parameters ModelParameters   `yaml:"parameters" json:"parameters"`
}

// ModelParameters 模型专属参数
type ModelParameters struct {
    Temperature float64 `yaml:"temperature" json:"temperature"`  // -1 表示未设置，将使用默认值 0.7
    MaxTokens   int     `yaml:"max_tokens" json:"max_tokens"`
    TopP        float64 `yaml:"top_p,omitempty" json:"top_p,omitempty"`
}
```

### 2.2 请求/响应模型

```go
// ChatCompletionRequest OpenAI 兼容请求
type ChatCompletionRequest struct {
    Model            string          `json:"model"`
    Messages         []ChatMessage   `json:"messages"`
    Stream           bool            `json:"stream,omitempty"`
    Temperature      *float64        `json:"temperature,omitempty"`
    MaxTokens        *int            `json:"max_tokens,omitempty"`
    TopP             *float64        `json:"top_p,omitempty"`
    FrequencyPenalty *float64        `json:"frequency_penalty,omitempty"`
    PresencePenalty  *float64        `json:"presence_penalty,omitempty"`
    Stop             []string        `json:"stop,omitempty"`
    Tools            []Tool          `json:"tools,omitempty"`
    ToolChoice       interface{}     `json:"tool_choice,omitempty"`
    User             string          `json:"user,omitempty"`
}

// ChatMessage 消息结构
type ChatMessage struct {
    Role       string      `json:"role"`
    Content    interface{} `json:"content"` // string or []ContentPart
    Name       string      `json:"name,omitempty"`
    ToolCalls  []ToolCall  `json:"tool_calls,omitempty"`
    ToolCallID string      `json:"tool_call_id,omitempty"`
}

// ChatCompletionResponse 非流式响应
type ChatCompletionResponse struct {
    ID                string                 `json:"id"`
    Object            string                 `json:"object"`
    Created           int64                  `json:"created"`
    Model             string                 `json:"model"`
    Choices           []ChatCompletionChoice `json:"choices"`
    Usage             *Usage                 `json:"usage,omitempty"`
    SystemFingerprint string                 `json:"system_fingerprint,omitempty"`
}

// ChatCompletionStreamResponse 流式响应块
type ChatCompletionStreamResponse struct {
    ID                string                       `json:"id"`
    Object            string                       `json:"object"`
    Created           int64                        `json:"created"`
    Model             string                       `json:"model"`
    Choices           []ChatCompletionStreamChoice `json:"choices"`
    SystemFingerprint string                       `json:"system_fingerprint,omitempty"`
}

// ChatCompletionChoice 非流式选择
type ChatCompletionChoice struct {
    Index        int         `json:"index"`
    Message      ChatMessage `json:"message"`
    FinishReason *string     `json:"finish_reason,omitempty"`
}

// ChatCompletionStreamChoice 流式选择
type ChatCompletionStreamChoice struct {
    Index        int             `json:"index"`
    Delta        ChatMessageDelta `json:"delta"`
    FinishReason *string          `json:"finish_reason,omitempty"`
}

// ChatMessageDelta 流式消息增量
type ChatMessageDelta struct {
    Role             string     `json:"role,omitempty"`
    Content          string     `json:"content,omitempty"`
    ReasoningContent string     `json:"reasoning_content,omitempty"`  // DeepSeek 等模型的推理内容
    ToolCalls        []ToolCall `json:"tool_calls,omitempty"`
}

// Usage Token 使用统计
type Usage struct {
    PromptTokens     int `json:"prompt_tokens"`
    CompletionTokens int `json:"completion_tokens"`
    TotalTokens      int `json:"total_tokens"`
}

// Tool 工具定义
type Tool struct {
    Type     string   `json:"type"`
    Function Function `json:"function"`
}

// Function 函数定义
type Function struct {
    Name        string      `json:"name"`
    Description string      `json:"description"`
    Parameters  interface{} `json:"parameters"`
}

// ToolCall 工具调用
type ToolCall struct {
    ID       string   `json:"id"`
    Type     string   `json:"type"`
    Function Function `json:"function"`
}
```

### 2.3 路由决策模型

```go
// Decision 路由决策结果（Phase 1 简化版）
type Decision struct {
    SelectedModel   string        `json:"selected_model"`   // "fast", "small", "big"
    TargetConfig    *ModelConfig  `json:"-"`                // 目标模型配置（内部使用）
    ComplexityScore int           `json:"complexity_score"` // Phase 1 固定返回 0
    Reason          string        `json:"reason"`           // 路由原因说明
    Bypassed        bool          `json:"bypassed"`         // 是否 Bypass Fast 模型
}

// Context 路由上下文
type Context struct {
    RequestID       string
    ForceModel      string // 来自 Header X-Force-Model
    ReturnRouting   bool   // 来自 Header X-Return-Routing
    OriginalRequest *ChatCompletionRequest
}
```

---

## 3. 接口设计

### 3.1 HTTP API 端点

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/v1/chat/completions` | 聊天补全（流式/非流式），请求中 model 字段必须为 `my-model` |
| GET  | `/health` | 健康检查 |
| GET  | `/v1/models` | 模型列表，只返回 `my-model` |

### 3.2 请求头规范

| Header | 类型 | 必填 | 描述 |
|--------|------|------|------|
| `Authorization` | string | 是 | Bearer Token，网关使用配置的 API Key |
| `Content-Type` | string | 是 | `application/json` |
| `X-Force-Model` | string | 否 | 强制指定模型（内部路由）：`fast`/`small`/`big`/`default` |
| `X-Return-Routing` | string | 否 | 是否返回路由信息：`true`/`false` |
| `Accept` | string | 否 | 流式请求需设置为 `text/event-stream` |

**模型名称规范**：
- 客户端请求中的 `model` 字段必须为 `my-model`
- 网关内部根据路由策略将请求转发至 Fast/Small/Big 模型
- 响应中的 `model` 字段会被替换为 `my-model`，隐藏内部模型细节

### 3.3 响应格式

#### 3.3.1 健康检查响应

```json
{
  "status": "healthy",
  "version": "v0.1.0-phase1",
  "timestamp": "2024-03-29T03:06:36Z"
}
```

#### 3.3.2 路由信息扩展（当 X-Return-Routing: true 时）

Phase 1 在响应根级别注入路由信息：

```json
{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "model": "my-model",
  "choices": [...],
  "routing_info": {
    "selected_model": "big",
    "complexity_score": 0,
    "reason": "Bypass enabled, route to default model (big)",
    "bypassed": true
  }
}
```

流式响应中，路由信息通过 SSE event 发送：

```
event: routing_info
data: {"selected_model":"big","complexity_score":0,"reason":"...","bypassed":true}

data: {"id":"...","choices":[...]}
```
```

> **Phase 2 规划**：通过自定义字段 `routing_info` 注入，或使用单独 Header `X-Routing-Info`

### 3.4 错误响应

遵循 OpenAI 错误格式：

```json
{
  "error": {
    "message": "Invalid model configuration",
    "type": "invalid_request_error",
    "code": "model_not_found"
  }
}
```

错误码定义：

| Code | HTTP Status | 描述 |
|------|-------------|------|
| `invalid_request_error` | 400 | 请求参数错误 |
| `model_not_found` | 400 | 配置的模型不存在 |
| `unauthorized` | 401 | API Key 无效 |
| `model_not_available` | 503 | 目标模型服务不可用 |
| `gateway_error` | 500 | 网关内部错误 |

---

## 4. 核心流程

### 4.1 系统架构图

```
┌─────────────────────────────────────────────────────────────────┐
│                      OpenClaw Agent                             │
│                   (OpenAI-compatible Client)                    │
└──────────────────────┬──────────────────────────────────────────┘
                       │ POST /v1/chat/completions (model: my-model)
                       │ Headers: Authorization, X-Force-Model, etc.
                       ▼
┌─────────────────────────────────────────────────────────────────┐
│                  Model Router Gateway (Phase 1)                 │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │  HTTP Server (fasthttp)                                  │  │
│  │  - Request Validation                                    │  │
│  │  - Header Parsing (X-Force-Model, X-Return-Routing)      │  │
│  │  - Response Formatting (model -> my-model)               │  │
│  └──────────────────────┬───────────────────────────────────┘  │
│                         ▼                                       │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │  Router Engine                                           │  │
│  │  1. Check Bypass Config/Header                           │  │
│  │  2. Phase1: Skip complexity analysis                     │  │
│  │  3. Select target model (small/big/fast)                 │  │
│  │  4. Return Decision                                      │  │
│  └──────────────────────┬───────────────────────────────────┘  │
│                         ▼                                       │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │  Proxy Handler                                           │  │
│  │  - Deep copy request before modification                 │  │
│  │  - Build upstream request                                │  │
│  │  - Support SSE streaming with timeout protection         │  │
│  │  - Transform response (replace model name)               │  │
│  └──────────────────────┬───────────────────────────────────┘  │
│                         ▼                                       │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │  Config Manager (YAML)                                   │  │
│  │  - Load config.yaml                                      │  │
│  │  - Parse model endpoints & API keys                      │  │
│  │  - Environment variable substitution                     │  │
│  │  - Temperature -1 means "use default"                    │  │
│  └──────────────────────────────────────────────────────────┘  │
└─────────────────────────────────────────────────────────────────┘
                       │
       ┌───────────────┼───────────────┐
       ▼               ▼               ▼
┌──────────┐    ┌──────────┐    ┌──────────┐
│  Fast    │    │  Small   │    │   Big    │
│  Model   │    │  Model   │    │  Model   │
│ (Future) │    │          │    │          │
└──────────┘    └──────────┘    └──────────┘
```

### 4.2 请求处理流程

```
┌─────────┐     ┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│ Request │────▶│ Parse       │────▶│ Build Router │────▶│ Make        │
│ Incoming│     │ Headers     │     │ Context      │     │ Decision    │
└─────────┘     └─────────────┘     └──────────────┘     └──────┬──────┘
                                                                │
                                                                ▼
┌─────────┐     ┌─────────────┐     ┌──────────────┐     ┌─────────────┐
│ Return  │◀────│ Format      │◀────│ Transform   │◀────│ Proxy       │
│ Response│     │ Response    │     │ Response     │     │ to Target   │
└─────────┘     └─────────────┘     └──────────────┘     └─────────────┘
```

### 4.3 路由决策流程（Phase 1 简化版）

```go
func (r *Router) MakeDecision(ctx Context) (*Decision, error) {
    // 1. 检查 Header 强制路由
    if ctx.ForceModel != "" && ctx.ForceModel != "default" {
        if modelCfg := r.config.GetModelConfig(ctx.ForceModel); modelCfg != nil {
            return &Decision{
                SelectedModel: ctx.ForceModel,
                TargetConfig:  modelCfg,
                Reason:        fmt.Sprintf("Header X-Force-Model=%s", ctx.ForceModel),
                Bypassed:      true,
            }, nil
        }
        return nil, fmt.Errorf("invalid X-Force-Model: %s", ctx.ForceModel)
    }

    // 2. 检查 Config Bypass
    if r.config.Router.BypassFastModel {
        defaultModel := r.config.Router.DefaultModel
        if defaultModel == "" {
            defaultModel = "big" // 保守策略
        }
        modelCfg := r.config.GetModelConfig(defaultModel)
        // ... 后备逻辑
        return &Decision{
            SelectedModel: defaultModel,
            TargetConfig:  modelCfg,
            Reason:        fmt.Sprintf("Config bypass_fast_model=true, route to %s", defaultModel),
            Bypassed:      true,
        }, nil
    }

    // 3. Phase 1: 默认路由到 Small（后续接入 Fast 模型分析）
    modelCfg := r.config.GetModelConfig(ModelSmall) // 使用常量
    if modelCfg == nil || modelCfg.APIBase == "" {
        // 回退到 Big 模型
        modelCfg = r.config.GetModelConfig(ModelBig)
    }
    return &Decision{
        SelectedModel: ModelSmall,
        TargetConfig:  modelCfg,
        Reason:        "Phase 1 default routing to small model",
        Bypassed:      false,
    }, nil
}
```

**模型名称常量**:
```go
const (
    ModelFast  = "fast"
    ModelSmall = "small"
    ModelBig   = "big"
)
```
```

### 4.4 SSE 流式处理流程

```
┌─────────────────┐
│ Client Request  │
│ stream: true    │
└────────┬────────┘
         │
         ▼
┌─────────────────┐
│ Select Target   │
│ Model           │
└────────┬────────┘
         │
         ▼
┌─────────────────┐     ┌─────────────────┐
│ Open SSE Conn   │────▶│ Stream Chunks   │
│ to Upstream     │     │ to Client       │
└─────────────────┘     └─────────────────┘
                               │
         ◀─────────────────────┘
         │
         ▼
┌─────────────────┐
│ Close on        │
│ [DONE] or Error │
└─────────────────┘
```

关键实现点：
1. 使用 `http.Header.Set("Content-Type", "text/event-stream")`
2. 设置 `Transfer-Encoding: chunked`
3. 使用 `Flush()` 及时推送每个 chunk
4. 保留上游 SSE 格式：`data: {...}\n\n`

### 4.5 响应转换流程

Phase 1 处理 `model` 字段替换和 `reasoning_content` 字段适配：

```go
// transformResponse 转换响应，替换 model 字段并可选注入路由信息
func transformResponse(data []byte, decision *Decision, returnRouting bool) []byte {
    var resp map[string]interface{}
    if err := json.Unmarshal(data, &resp); err != nil {
        return data // 解析失败，原样返回
    }

    // 将 model 字段替换为 ExternalModelName，隐藏内部模型
    resp["model"] = ExternalModelName // "my-model"

    // 可选：注入路由信息
    if returnRouting {
        resp["routing_info"] = map[string]interface{}{
            "selected_model":   decision.SelectedModel,
            "complexity_score": decision.ComplexityScore,
            "reason":           decision.Reason,
            "bypassed":         decision.Bypassed,
        }
    }

    result, _ := json.Marshal(resp)
    return result
}
```

**响应头白名单**：
- 仅复制以下响应头：`Content-Type`, `X-Request-ID`
- 避免透传上游的敏感或内部头信息

---

## 5. 异常处理

### 5.1 错误分类与处理策略

| 错误类型 | 场景 | 处理策略 | 返回码 |
|----------|------|----------|--------|
| 配置错误 | config.yaml 解析失败 | 启动时 panic，输出详细错误 | - |
| 模型配置缺失 | Fast/Small/Big 任一未配置 | 启动时警告，运行时跳过该档位 | 503 |
| 上游连接失败 | 目标模型 API 不可达 | 返回 gateway_error | 503 |
| 上游超时 | 超过 TimeoutMS | 取消请求，返回 timeout | 504 |
| 认证失败 | API Key 无效 | 透传上游 401 | 401 |
| 请求格式错误 | JSON 解析失败 | 返回 invalid_request_error | 400 |
| 流式中断 | SSE 连接中断 | 发送 [DONE] 关闭流 | - |

### 5.2 降级策略（Phase 1 预留接口）

```go
func TryFallback(originalReq ChatCompletionRequest, failedModel string, config Config) (*http.Response, error) {
    if !config.Router.Fallback.Enabled {
        return nil, fmt.Errorf("fallback disabled")
    }
    
    // Phase 2: Small 失败时降级到 Big
    if failedModel == "small" {
        return proxyToModel(originalReq, config.Models.Big)
    }
    
    return nil, fmt.Errorf("no fallback available for %s", failedModel)
}
```

### 5.3 日志规范

```go
// 请求日志
{
    "timestamp": "2024-03-29T03:06:36.123Z",
    "level": "info",
    "request_id": "req_abc123",
    "method": "POST",
    "path": "/v1/chat/completions",
    "model_requested": "gpt-4",
    "model_selected": "big",
    "bypassed": true,
    "duration_ms": 2345,
    "status_code": 200,
    "tokens_in": 150,
    "tokens_out": 320
}

// 错误日志
{
    "timestamp": "2024-03-29T03:06:36.456Z",
    "level": "error",
    "request_id": "req_def456",
    "error_type": "upstream_timeout",
    "model": "small",
    "timeout_ms": 30000,
    "message": "request to small model timed out"
}
```

---

## 6. 性能优化

### 6.1 性能目标

| 指标 | 目标值 | 测试方法 |
|------|--------|----------|
| P99 延迟 overhead | < 10ms | wrk/k6 压测 |
| 并发处理能力 | > 1000 QPS | 100 并发连接 |
| 内存占用 | < 100MB | pprof 监控 |
| 配置加载时间 | < 100ms | 启动日志 |

### 6.2 优化策略

1. **连接池复用**
   ```go
   transport := &http.Transport{
       MaxIdleConns:        100,
       MaxIdleConnsPerHost: 100,
       IdleConnTimeout:     90 * time.Second,
   }
   ```

2. **零拷贝流式传输**
   - 使用 `io.CopyBuffer` 减少内存分配
   - 直接透传 SSE chunks，不做解析
   - 流式请求有 5 分钟超时保护，防止无限挂起

3. **请求深拷贝**
   - ProxyRequest 中深拷贝请求对象，避免修改原始请求
   - `reqCopy := *req` 后再修改 `reqCopy.Model`

4. **配置缓存**
   - 启动时加载配置到内存
   - 包级正则表达式变量，避免重复编译

5. **Goroutine 控制**
   - HTTP 客户端使用连接池而非每个请求新建连接

---

## 7. 测试要点

### 7.1 单元测试

| 测试模块 | 测试场景 | 预期结果 |
|----------|----------|----------|
| Config Parser | 有效 YAML | 正确解析配置 |
| Config Parser | Temperature = -1 | 使用默认值 0.7 |
| Config Parser | 环境变量替换 | `${API_KEY}` 被替换 |
| Router | Bypass Header | 路由到指定模型 |
| Router | Bypass Config | 路由到默认模型 |
| Router | 无效 Force-Model | 返回 400 错误 |
| Router | 模型名称常量 | 使用 `ModelFast`/`ModelSmall`/`ModelBig` |
| Proxy | 非流式请求 | 返回完整响应，model 字段为 `my-model` |
| Proxy | 流式请求 | 返回 SSE 流，5 分钟超时保护 |
| Proxy | 请求深拷贝 | 不修改原始请求对象 |
| Proxy | reasoning_content | 正确透传，空值省略 |
| Server | 模型列表 | 只返回 `my-model` |
| Server | 无效 model 字段 | 返回 400 错误（只接受 `my-model`） |
| Health | GET /health | 返回 healthy |

### 7.2 集成测试

```bash
# 测试模型列表（只返回 my-model）
curl http://localhost:8080/v1/models

# 测试 Bypass Header（使用 my-model）
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Force-Model: big" \
  -d '{"model": "my-model", "messages": [{"role": "user", "content": "hello"}]}'

# 测试无效 model 字段（返回错误）
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "gpt-4", "messages": [{"role": "user", "content": "hello"}]}'

# 测试 SSE 流式
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Accept: text/event-stream" \
  -d '{"model": "my-model", "messages": [{"role": "user", "content": "hello"}], "stream": true}'

# 测试健康检查
curl http://localhost:8080/health
```

### 7.3 配置文件示例

```yaml
# config.yaml - Phase 1 完整配置
router:
  complexity_threshold: 5
  return_routing_reason: false
  bypass_fast_model: true  # Phase 1 开启 Bypass
  default_model: "big"     # Bypass 时默认路由到 Big
  fallback:
    enabled: false         # Phase 1 关闭降级
    retry_on_empty: false
    retry_on_error: false

models:
  fast:
    name: "qwen2.5-7b"
    api_base: "http://localhost:8000/v1"
    api_key: "${FAST_API_KEY}"
    timeout_ms: 5000
    parameters:
      temperature: 0.1
      max_tokens: 256
  
  small:
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "${SMALL_API_KEY}"
    timeout_ms: 30000
    parameters:
      temperature: 0.7
      max_tokens: 4096
  
  big:
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "${BIG_API_KEY}"
    timeout_ms: 120000
    parameters:
      temperature: 0.7
      max_tokens: 8192
```

---

## 8. 项目结构

```
myrouter/
├── cmd/
│   └── gateway/
│       └── main.go              # 入口
├── internal/
│   ├── config/
│   │   ├── config.go            # 配置解析（支持 Temperature = -1 表示默认）
│   │   └── config_test.go
│   ├── router/
│   │   ├── router.go            # 路由决策（含模型名称常量）
│   │   └── router_test.go
│   ├── proxy/
│   │   ├── proxy.go             # HTTP 代理（流式请求 5 分钟超时保护）
│   │   ├── sse.go               # SSE 流式处理
│   │   └── proxy_test.go
│   └── server/
│       └── server.go            # HTTP Server (fasthttp)
├── pkg/
│   └── models/
│       ├── request.go           # 请求结构
│       └── response.go          # 响应结构（含 reasoning_content）
├── config.yaml                  # 配置文件
├── go.mod
├── go.sum
├── Makefile
└── README.md
```

---

## 9. Phase 1 → Phase 2 演进计划

| Phase 1 预留 | Phase 2 实现 |
|--------------|--------------|
| `bypass_fast_model: true` | 支持 `bypass_fast_model: false`，启用 Fast 模型分析 |
| `complexity_score: 0` | 实际计算复杂度评分 (1-10) |
| `fallback.enabled: false` | 启用降级机制，Small 失败自动转 Big |
| 空 `complexity_rules` | 实现 Tools/History/Length 三维度评分 |
| 默认路由到 Small | 基于评分智能路由 Small/Big |

---

**文档版本**: v1.1-Phase1
**最后更新**: 2026-03-29
**作者**: Architect 🏗️
