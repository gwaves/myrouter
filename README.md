# Model Router Gateway

OpenClaw 智能模型路由网关 - Phase 1 实现

## 功能特性

- ✅ **Bypass 开关**: 支持 Header `X-Force-Model` 和 Config 双模式
- ✅ **SSE 流式透传**: 零拷贝流式响应，支持 `reasoning_content` 字段适配
- ✅ **FastHTTP 高性能**: 基于 valyala/fasthttp，性能极致
- ✅ **OpenAI API 兼容**: 完全兼容 `/v1/chat/completions`

## 快速开始

### 1. 配置

复制 `config.yaml` 并根据实际情况修改：

```yaml
router:
  bypass_fast_model: true  # Phase 1 开启 Bypass
  default_model: "big"     # 默认路由到 Big 模型

models:
  small:
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "your-api-key"
  big:
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "your-api-key"
```

支持环境变量替换：`${API_KEY}` 或 `${API_KEY:default_value}`

### 2. 构建

```bash
make build
# 或
go build -o bin/gateway ./cmd/gateway
```

### 3. 运行

```bash
./bin/gateway --config config.yaml --port 8080
```

### 4. 测试

```bash
# 健康检查
curl http://localhost:8080/health

# Bypass Header 测试
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Force-Model: big" \
  -d '{"model": "any", "messages": [{"role": "user", "content": "hello"}]}'

# SSE 流式测试
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Accept: text/event-stream" \
  -d '{"model": "any", "messages": [{"role": "user", "content": "hello"}], "stream": true}'
```

## API 端点

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/v1/chat/completions` | 聊天补全（流式/非流式） |
| GET | `/v1/models` | 模型列表 |
| GET | `/health` | 健康检查 |

## 请求头

| Header | 说明 |
|--------|------|
| `X-Force-Model` | 强制指定模型：`fast`/`small`/`big`/`default` |
| `X-Return-Routing` | 是否返回路由信息：`true`/`false` |

## 项目结构

```
myrouter/
├── cmd/gateway/       # 入口
├── internal/
│   ├── config/        # 配置解析
│   ├── router/        # 路由决策
│   ├── proxy/         # HTTP 代理 + SSE
│   └── server/        # FastHTTP 服务器
├── pkg/models/        # 数据模型
├── config.yaml        # 配置文件
└── go.mod
```

## Phase 1 边界

- ✅ Bypass 开关
- ✅ SSE 流式透传
- ❌ Fast 模型复杂度分析（Phase 2）
- ❌ 降级回退机制（Phase 2）
- ❌ 可观测性埋点（Phase 3）

## License

MIT
