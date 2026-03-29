# 系统测试用例: Model Router Gateway

## 测试环境
- **目标地址**: `192.168.88.100:8080` (myrouter 网关)
- **后端模型服务**: `192.168.88.174:8080` (bifrost)
- **测试工具**: curl, go test (e2e)

## 模型配置 (Provider: bifrost)

```yaml
provider: bifrost
baseUrl: http://192.168.88.174:8080/v1
apiKey: sk-bf-6c2366b7-753f-4d66-913f-553490524c7e
api: openai-completions

models:
  - id: starflow/kimi-k2.5
    name: kimi-k2.5 (starflow)
    reasoning: true
    input: [text, image]
    contextWindow: 256000
    maxTokens: 8192

  - id: kimi-code/kimi-code
    name: kimi-code (kimi-code)
    reasoning: true
    input: [text, image]
    contextWindow: 256000
    maxTokens: 32768
```

## 网关测试配置

部署在 **192.168.88.100** 的 `config.yaml`:

```yaml
router:
  bypass_fast_model: true
  default_model: "big"

models:
  small:
    name: "starflow/kimi-k2.5"
    api_base: "http://192.168.88.174:8080/v1"  # bifrost 后端
    api_key: "sk-bf-6c2366b7-753f-4d66-913f-553490524c7e"
    timeout_ms: 60000
  
  big:
    name: "kimi-code/kimi-code"
    api_base: "http://192.168.88.174:8080/v1"  # bifrost 后端
    api_key: "sk-bf-6c2366b7-753f-4d66-913f-553490524c7e"
    timeout_ms: 120000
```

---

## API 测试用例

### TC-E2E-001: 健康检查
| 属性 | 内容 |
|------|------|
| 场景 | GET /health 返回服务状态 |
| 前置条件 | 网关服务已启动 |
| 操作步骤 | `curl http://192.168.88.100:8080/health` |
| 预期结果 | HTTP 200, JSON 包含 status="healthy", version, timestamp |
| 优先级 | P0 |

### TC-E2E-002: 模型列表
| 属性 | 内容 |
|------|------|
| 场景 | GET /v1/models 返回可用模型 |
| 前置条件 | 网关已配置模型 |
| 操作步骤 | `curl http://192.168.88.100:8080/v1/models` |
| 预期结果 | HTTP 200, 返回配置的模型列表 (fast/small/big) |
| 优先级 | P0 |

### TC-E2E-003: 非流式聊天补全 - Bypass Header
| 属性 | 内容 |
|------|------|
| 场景 | 使用 X-Force-Model 强制路由 |
| 前置条件 | bifrost 后端可用 |
| 操作步骤 | ```curl -X POST http://192.168.88.100:8080/v1/chat/completions -H "Content-Type: application/json" -H "X-Force-Model: big" -d '{"model":"any","messages":[{"role":"user","content":"hello"}]}'``` |
| 预期结果 | HTTP 200, 返回完整响应，路由到 kimi-code |
| 优先级 | P0 |

### TC-E2E-004: 流式聊天补全 - SSE
| 属性 | 内容 |
|------|------|
| 场景 | stream=true 时返回 SSE 流 |
| 前置条件 | bifrost 后端可用 |
| 操作步骤 | ```curl -X POST http://192.168.88.100:8080/v1/chat/completions -H "Content-Type: application/json" -H "Accept: text/event-stream" -d '{"model":"any","messages":[{"role":"user","content":"hello"}],"stream":true}'``` |
| 预期结果 | HTTP 200, Content-Type: text/event-stream, 返回 data: 开头的 SSE 流 |
| 优先级 | P0 |

### TC-E2E-005: SSE 包含 reasoning_content
| 属性 | 内容 |
|------|------|
| 场景 | SSE 流包含 reasoning_content 字段 |
| 前置条件 | 使用支持 reasoning 的模型 (kimi-code) |
| 操作步骤 | 流式请求，检查响应数据 |
| 预期结果 | 每个 delta 包含 reasoning_content 字段 |
| 优先级 | P1 |

### TC-E2E-006: 返回路由信息
| 属性 | 内容 |
|------|------|
| 场景 | X-Return-Routing: true 时返回决策信息 |
| 前置条件 | bypass_fast_model=true |
| 操作步骤 | ```curl -X POST ... -H "X-Return-Routing: true" ...``` |
| 预期结果 | 响应 JSON 包含 routing_info 字段 |
| 优先级 | P1 |

---

## 路由决策测试用例

### TC-E2E-007: Bypass Header 优先级
| 属性 | 内容 |
|------|------|
| 场景 | X-Force-Model 覆盖 Config Bypass |
| 前置条件 | bypass_fast_model=true (默认 big) |
| 操作步骤 | 设置 X-Force-Model: small 和 X-Return-Routing: true |
| 预期结果 | 实际路由到 small，reason 包含 "X-Force-Model=small" |
| 优先级 | P0 |

### TC-E2E-008: Config Bypass 默认路由
| 属性 | 内容 |
|------|------|
| 场景 | 无 Header 时按 Config Bypass 路由 |
| 前置条件 | bypass_fast_model=true, default_model=big |
| 操作步骤 | 普通请求，不带 X-Force-Model |
| 预期结果 | 路由到 big 模型 (kimi-code) |
| 优先级 | P0 |

### TC-E2E-009: Phase 1 默认路由
| 属性 | 内容 |
|------|------|
| 场景 | bypass=false 时路由到 small |
| 前置条件 | bypass_fast_model=false |
| 操作步骤 | 普通请求 |
| 预期结果 | 路由到 small (kimi-k2.5) |
| 优先级 | P0 |

---

## 错误处理测试用例

### TC-E2E-010: 无效模型名称
| 属性 | 内容 |
|------|------|
| 场景 | X-Force-Model 指定未配置的模型 |
| 前置条件 | fast 模型未配置 |
| 操作步骤 | `curl ... -H "X-Force-Model: fast" ...` |
| 预期结果 | HTTP 400, 错误信息包含 "invalid X-Force-Model" |
| 优先级 | P1 |

### TC-E2E-011: 空消息列表
| 属性 | 内容 |
|------|------|
| 场景 | messages 为空数组 |
| 前置条件 | 无 |
| 操作步骤 | `curl ... -d '{"model":"any","messages":[]}'` |
| 预期结果 | HTTP 400, 错误信息 "messages is required and cannot be empty" |
| 优先级 | P1 |

### TC-E2E-012: 非法 JSON 请求体
| 属性 | 内容 |
|------|------|
| 场景 | 请求体不是合法 JSON |
| 前置条件 | 无 |
| 操作步骤 | `curl ... -d 'invalid json'` |
| 预期结果 | HTTP 400, 错误信息包含 "Failed to parse request body" |
| 优先级 | P1 |

### TC-E2E-013: 后端模型不可用
| 属性 | 内容 |
|------|------|
| 场景 | 目标模型服务不可达 |
| 前置条件 | 192.168.88.174 不可达 |
| 操作步骤 | 发送有效请求 |
| 预期结果 | HTTP 503, 错误信息包含 "Failed to connect to model" |
| 优先级 | P1 |

### TC-E2E-014: 404 未知端点
| 属性 | 内容 |
|------|------|
| 场景 | 访问不存在的 API 路径 |
| 前置条件 | 无 |
| 操作步骤 | `curl http://192.168.88.100:8080/unknown` |
| 预期结果 | HTTP 404, JSON 错误响应 |
| 优先级 | P2 |

---

## 压力/并发测试用例

### TC-E2E-015: 并发 SSE 请求
| 属性 | 内容 |
|------|------|
| 场景 | 同时发起多个流式请求 |
| 前置条件 | 网关正常运行 |
| 操作步骤 | 使用 go test 并发发起 10 个 SSE 请求 |
| 预期结果 | 所有请求正常返回，无数据错乱 |
| 优先级 | P2 |

### TC-E2E-016: 大请求体处理
| 属性 | 内容 |
|------|------|
| 场景 | 处理包含长消息的请求 |
| 前置条件 | 消息内容 >10KB |
| 操作步骤 | 发送包含长文本的消息 |
| 预期结果 | 正常处理，无截断 |
| 优先级 | P2 |

---

## 测试执行检查表

| 用例 | 状态 | 执行时间 | 备注 |
|------|------|----------|------|
| TC-E2E-001 | ⬜ | | |
| TC-E2E-002 | ⬜ | | |
| TC-E2E-003 | ⬜ | | |
| TC-E2E-004 | ⬜ | | |
| TC-E2E-005 | ⬜ | | |
| TC-E2E-006 | ⬜ | | |
| TC-E2E-007 | ⬜ | | |
| TC-E2E-008 | ⬜ | | |
| TC-E2E-009 | ⬜ | | |
| TC-E2E-010 | ⬜ | | |
| TC-E2E-011 | ⬜ | | |
| TC-E2E-012 | ⬜ | | |
| TC-E2E-013 | ⬜ | | |
| TC-E2E-014 | ⬜ | | |
| TC-E2E-015 | ⬜ | | |
| TC-E2E-016 | ⬜ | | |
