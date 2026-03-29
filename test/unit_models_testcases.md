# 单元测试用例: models 模块

## 测试目标
验证数据模型的 JSON 序列化/反序列化、字段映射正确性

## 测试文件
`pkg/models/models_test.go`

---

## 用例列表

### TC-MODEL-001: ChatCompletionRequest 序列化
| 属性 | 内容 |
|------|------|
| 场景 | 请求对象序列化为 JSON |
| 前置条件 | 构造完整 ChatCompletionRequest |
| 操作步骤 | 1. json.Marshal(req) |
| 预期结果 | JSON 包含所有非空字段，omitempty 字段为空时省略 |
| 优先级 | P0 |

### TC-MODEL-002: ChatCompletionRequest 反序列化
| 属性 | 内容 |
|------|------|
| 场景 | JSON 反序列化为请求对象 |
| 前置条件 | 有效请求 JSON |
| 操作步骤 | 1. json.Unmarshal(data, &req) |
| 预期结果 | 所有字段正确解析，指针字段正确赋值 |
| 优先级 | P0 |

### TC-MODEL-003: ChatMessage 内容字段类型
| 属性 | 内容 |
|------|------|
| 场景 | Content 支持 string 和 []ContentPart |
| 前置条件 | 两种格式的消息 JSON |
| 操作步骤 | 1. 反序列化 string content<br>2. 反序列化多模态 content |
| 预期结果 | interface{} 正确接收两种类型 |
| 优先级 | P1 |

### TC-MODEL-004: ChatMessage reasoning_content 字段
| 属性 | 内容 |
|------|------|
| 场景 | 支持 DeepSeek 等模型的 reasoning_content |
| 前置条件 | 包含 reasoning_content 的消息 JSON |
| 操作步骤 | 1. json.Unmarshal 后序列化 |
| 预期结果 | reasoning_content 字段保留 |
| 优先级 | P0 |

### TC-MODEL-005: Tool/Function 定义序列化
| 属性 | 内容 |
|------|------|
| 场景 | 工具定义正确序列化 |
| 前置条件 | 构造 Tool 和 Function 对象 |
| 操作步骤 | 1. json.Marshal(tool) |
| 预期结果 | JSON 符合 OpenAI Tools 格式 |
| 优先级 | P1 |

### TC-MODEL-006: ToolCall 反序列化
| 属性 | 内容 |
|------|------|
| 场景 | 工具调用响应反序列化 |
| 前置条件 | 包含 tool_calls 的 assistant 消息 JSON |
| 操作步骤 | 1. json.Unmarshal |
| 预期结果 | ToolCalls 数组正确解析 |
| 优先级 | P1 |

### TC-MODEL-007: ChatCompletionResponse 完整性
| 属性 | 内容 |
|------|------|
| 场景 | 非流式响应结构完整 |
| 前置条件 | 构造完整响应对象 |
| 操作步骤 | 1. 序列化后反序列化验证 |
| 预期结果 | 所有字段保持不变 |
| 优先级 | P0 |

### TC-MODEL-008: ChatCompletionStreamResponse 流式响应
| 属性 | 内容 |
|------|------|
| 场景 | 流式响应块结构正确 |
| 前置条件 | 构造流式响应对象 |
| 操作步骤 | 1. json.Marshal |
| 预期结果 | JSON 符合 SSE data 格式要求 |
| 优先级 | P0 |

### TC-MODEL-009: ChatMessageDelta 字段可选性
| 属性 | 内容 |
|------|------|
| 场景 | Delta 字段根据情况存在或省略 |
| 前置条件 | 构造部分字段的 Delta |
| 操作步骤 | 1. 仅设置 Content 字段后序列化<br>2. 仅设置 Role 字段后序列化 |
| 预期结果 | 序列化 JSON 只包含已设置字段（omitempty 生效） |
| 优先级 | P1 |

### TC-MODEL-010: Usage 统计字段
| 属性 | 内容 |
|------|------|
| 场景 | Token 使用统计正确序列化 |
| 前置条件 | 构造 Usage 对象 |
| 操作步骤 | 1. json.Marshal(usage) |
| 预期结果 | 包含 prompt_tokens, completion_tokens, total_tokens |
| 优先级 | P1 |

### TC-MODEL-011: ErrorResponse 格式
| 属性 | 内容 |
|------|------|
| 场景 | 错误响应符合 OpenAI 错误格式 |
| 前置条件 | 构造 ErrorResponse |
| 操作步骤 | 1. json.Marshal(errResp) |
| 预期结果 | JSON 格式：{"error": {"message": "...", "type": "...", ...}} |
| 优先级 | P0 |

### TC-MODEL-012: HealthResponse 格式
| 属性 | 内容 |
|------|------|
| 场景 | 健康检查响应格式正确 |
| 前置条件 | 构造 HealthResponse |
| 操作步骤 | 1. json.Marshal |
| 预期结果 | 包含 status, version, timestamp |
| 优先级 | P1 |

### TC-MODEL-013: RoutingInfo 结构
| 属性 | 内容 |
|------|------|
| 场景 | 路由信息结构正确 |
| 前置条件 | 构造 RoutingInfo |
| 操作步骤 | 1. json.Marshal |
| 预期结果 | 包含 selected_model, complexity_score, reason, bypassed |
| 优先级 | P1 |

### TC-MODEL-014: ImageURLContent 多模态支持
| 属性 | 内容 |
|------|------|
| 场景 | 图片 URL 内容结构正确 |
| 前置条件 | 构造 ImageURLContent |
| 操作步骤 | 1. 包含在 ContentPart 中序列化 |
| 预期结果 | JSON 格式符合 OpenAI Vision API |
| 优先级 | P2 |

---

## 覆盖率目标
- 语句覆盖率: >85%
- 结构体字段覆盖率: 100%
