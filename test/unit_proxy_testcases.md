# 单元测试用例: proxy 模块

## 测试目标
验证 HTTP 代理请求构造、SSE 流处理、响应转换等功能

## 测试文件
`internal/proxy/proxy_test.go`
`internal/proxy/sse_test.go`

---

## 用例列表 (proxy.go)

### TC-PROXY-001: 构建目标 URL - 完整路径
| 属性 | 内容 |
|------|------|
| 场景 | api_base 已包含完整路径 |
| 前置条件 | apiBase = "http://localhost:8000/v1/chat/completions" |
| 操作步骤 | 1. 调用 buildTargetURL(apiBase) |
| 预期结果 | 返回 "http://localhost:8000/v1/chat/completions" |
| 优先级 | P0 |

### TC-PROXY-002: 构建目标 URL - /v1 结尾
| 属性 | 内容 |
|------|------|
| 场景 | api_base 以 /v1 结尾 |
| 前置条件 | apiBase = "http://localhost:8000/v1" |
| 操作步骤 | 1. 调用 buildTargetURL(apiBase) |
| 预期结果 | 返回 "http://localhost:8000/v1/chat/completions" |
| 优先级 | P0 |

### TC-PROXY-003: 构建目标 URL - 基础路径
| 属性 | 内容 |
|------|------|
| 场景 | api_base 为基础路径 |
| 前置条件 | apiBase = "http://localhost:8000" |
| 操作步骤 | 1. 调用 buildTargetURL(apiBase) |
| 预期结果 | 返回 "http://localhost:8000/v1/chat/completions" |
| 优先级 | P0 |

### TC-PROXY-004: 构建目标 URL - 带尾部斜杠
| 属性 | 内容 |
|------|------|
| 场景 | api_base 以 / 结尾 |
| 前置条件 | apiBase = "http://localhost:8000/" |
| 操作步骤 | 1. 调用 buildTargetURL(apiBase) |
| 预期结果 | 返回 "http://localhost:8000/v1/chat/completions"（正确处理多余斜杠） |
| 优先级 | P1 |

### TC-PROXY-005: ProxyRequest 请求构造 - 非流式
| 属性 | 内容 |
|------|------|
| 场景 | 构造非流式代理请求 |
| 前置条件 | 有效请求体和模型配置 |
| 操作步骤 | 1. 创建 Client<br>2. 调用 ProxyRequest(req, modelCfg, false) |
| 预期结果 | 请求头包含 Content-Type: application/json, Authorization: Bearer {api_key}，无 Accept: text/event-stream |
| 优先级 | P0 |

### TC-PROXY-006: ProxyRequest 请求构造 - 流式
| 属性 | 内容 |
|------|------|
| 场景 | 构造流式代理请求 |
| 前置条件 | stream=true |
| 操作步骤 | 1. 调用 ProxyRequest(req, modelCfg, true) |
| 预期结果 | 请求头包含 Accept: text/event-stream |
| 优先级 | P0 |

### TC-PROXY-007: ProxyRequest 超时设置
| 属性 | 内容 |
|------|------|
| 场景 | 验证请求超时根据模型配置设置 |
| 前置条件 | modelCfg.TimeoutMS = 5000 |
| 操作步骤 | 1. 调用 ProxyRequest |
| 预期结果 | 请求上下文超时时间为 5 秒 |
| 优先级 | P1 |

---

## 用例列表 (sse.go)

### TC-SSE-001: SSE 流处理 - 正常数据行
| 属性 | 内容 |
|------|------|
| 场景 | 处理正常 SSE 数据行 |
| 前置条件 | 输入 "data: {...json...}" |
| 操作步骤 | 1. 创建 SSEStreamer<br>2. 调用 Stream() |
| 预期结果 | 输出转换后的 JSON，包含 reasoning_content 字段 |
| 优先级 | P0 |

### TC-SSE-002: SSE 流处理 - [DONE] 标记
| 属性 | 内容 |
|------|------|
| 场景 | 处理 SSE 结束标记 |
| 前置条件 | 输入 "data: [DONE]" |
| 操作步骤 | 1. 调用 transformSSELine("data: [DONE]") |
| 预期结果 | 原样返回 "data: [DONE]" |
| 优先级 | P0 |

### TC-SSE-003: SSE 流处理 - 空行过滤
| 属性 | 内容 |
|------|------|
| 场景 | 过滤 SSE 流中的空行 |
| 前置条件 | 输入包含空行的 SSE 流 |
| 操作步骤 | 1. 调用 Stream() |
| 预期结果 | 空行被过滤，不输出 |
| 优先级 | P1 |

### TC-SSE-004: SSE 流处理 - 非数据行原样输出
| 属性 | 内容 |
|------|------|
| 场景 | event: 等非 data: 行原样透传 |
| 前置条件 | 输入 "event: message" |
| 操作步骤 | 1. 调用 Stream() |
| 预期结果 | 原样输出 "event: message" |
| 优先级 | P1 |

### TC-SSE-005: SSE 流处理 - JSON 解析失败
| 属性 | 内容 |
|------|------|
| 场景 | 数据行 JSON 格式非法 |
| 前置条件 | 输入 "data: invalid json" |
| 操作步骤 | 1. 调用 transformSSELine |
| 预期结果 | 原样返回输入，不报错 |
| 优先级 | P1 |

### TC-SSE-006: transformSSELine - 添加 reasoning_content
| 属性 | 内容 |
|------|------|
| 场景 | 为响应添加 reasoning_content 字段 |
| 前置条件 | 输入无 reasoning_content 的 SSE 数据 |
| 操作步骤 | 1. 调用 transformSSELine |
| 预期结果 | 输出 JSON 包含 delta.reasoning_content="" |
| 优先级 | P0 |

### TC-SSE-007: TransformNonStreamResponse - 正常响应
| 属性 | 内容 |
|------|------|
| 场景 | 转换非流式响应 |
| 前置条件 | 输入有效 ChatCompletionResponse JSON |
| 操作步骤 | 1. 调用 TransformNonStreamResponse(data) |
| 预期结果 | 返回转换后的 JSON，message.role="assistant" |
| 优先级 | P0 |

### TC-SSE-008: TransformNonStreamResponse - JSON 解析失败
| 属性 | 内容 |
|------|------|
| 场景 | 响应 JSON 格式非法 |
| 前置条件 | 输入非法 JSON |
| 操作步骤 | 1. 调用 TransformNonStreamResponse |
| 预期结果 | 原样返回输入数据 |
| 优先级 | P1 |

### TC-SSE-009: scanSSELines - 多行块分割
| 属性 | 内容 |
|------|------|
| 场景 | 正确处理 \n\n 分隔的 SSE 块 |
| 前置条件 | 输入 "data: line1\n\ndata: line2" |
| 操作步骤 | 1. 使用 scanSSELines 扫描 |
| 预期结果 | 正确分割为两个 token |
| 优先级 | P1 |

### TC-SSE-010: CopyStream - 流复制
| 属性 | 内容 |
|------|------|
| 场景 | 复制响应流到目标 |
| 前置条件 | 有数据的 io.Reader |
| 操作步骤 | 1. 调用 CopyStream(dst, src) |
| 预期结果 | 数据完整复制到 dst，返回字节数正确 |
| 优先级 | P1 |

---

## 覆盖率目标
- 语句覆盖率: >80%
- 分支覆盖率: >75%
