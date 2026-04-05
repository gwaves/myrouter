# MyRouter - 智能模型路由网关

[![Go Version](https://img.shields.io/badge/go-1.21+-blue.svg)](https://golang.org/)
[![License](https://img.shields.io/badge/license-MIT-green.svg)](LICENSE)
[![FastHTTP](https://img.shields.io/badge/powered%20by-fasthttp-orange.svg)](https://github.com/valyala/fasthttp)

> 🚀 **智能路由，让 AI 更快更省** — 自动在快/慢模型间做决策，简单任务用轻量模型、复杂任务用重载模型，实现速度与质量的最佳平衡。

---

## ✨ 特性

| 特性 | 说明 |
|------|------|
| 🧠 **智能路由** | Fast 模型预判复杂度，自动选择 Small/Big 模型执行 |
| ⚡ **极致性能** | 基于 FastHTTP，零拷贝 SSE 流式传输 |
| 🔄 **Bypass 模式** | 支持 Header 或配置强制指定模型，灵活可控 |
| 🛡️ **降级回退** | Small 模型失败自动重试 Big 模型，保证可用性 |
| 📊 **可观测 Dashboard** | 内置监控面板，实时查看路由决策、延迟、错误率 |
| 📝 **完整日志** | 分级日志 + JSONL 内容日志，便于审计和调试 |
| 🔌 **OpenAI 兼容** | 100% 兼容 OpenAI API 格式，零迁移成本 |

---

## 📦 快速开始

### 1. 下载与构建

```bash
# 克隆仓库
git clone https://github.com/yourusername/myrouter.git
cd myrouter

# 构建（需要 Go 1.21+）
make build

# 或交叉编译到 Linux
GOOS=linux GOARCH=amd64 make build
```

### 2. 配置

复制示例配置并修改：

```bash
cp config.yaml.example config.yaml
```

编辑 `config.yaml`：

```yaml
router:
  bypass_fast_model: true      # Phase 1: 开启 Bypass 模式
  default_model: "big"         # 默认路由到 Big 模型

models:
  fast:                        # 复杂度分析模型
    name: "qwen2.5-7b"
    api_base: "http://localhost:8000/v1"
    api_key: "${FAST_API_KEY}"
    timeout_ms: 5000

  small:                       # 轻量模型（处理简单任务）
    name: "qwen2.5-32b"
    api_base: "http://localhost:8001/v1"
    api_key: "${SMALL_API_KEY}"
    timeout_ms: 30000

  big:                         # 重载模型（处理复杂任务）
    name: "deepseek-v3"
    api_base: "http://localhost:8002/v1"
    api_key: "${BIG_API_KEY}"
    timeout_ms: 120000

logging:
  level: "info"
  log_dir: "logs"
  content_log:
    enabled: true
    filename: "content.log"

observability:
  enabled: true                # 启用 Dashboard
  dashboard_addr: ":8081"      # Dashboard 端口
  db_path: "data/metrics.db"   # 指标存储
  retention: "168h"            # 数据保留 7 天
```

**环境变量支持**：配置中可使用 `${VAR}` 或 `${VAR:default}` 语法。

### 3. 运行

```bash
# 直接运行
./bin/gateway --config config.yaml --port 8080

# 或使用 systemd（生产环境）
systemctl start myrouter
```

### 4. 验证

```bash
# 健康检查
curl http://localhost:8080/health

# 测试聊天补全（Bypass 模式）
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "X-Force-Model: big" \
  -d '{
    "model": "my-model",
    "messages": [{"role": "user", "content": "你好"}]
  }'

# 流式测试
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Accept: text/event-stream" \
  -d '{
    "model": "my-model",
    "messages": [{"role": "user", "content": "你好"}],
    "stream": true
  }'
```

打开 Dashboard 查看实时指标：

```bash
open http://localhost:8081
```

---

## 📖 API 文档

### 端点

| 方法 | 路径 | 描述 |
|------|------|------|
| POST | `/v1/chat/completions` | 聊天补全（流式/非流式） |
| GET | `/v1/models` | 获取可用模型列表 |
| GET | `/health` | 健康检查 |

### 请求头

| Header | 说明 | 示例 |
|--------|------|------|
| `X-Force-Model` | 强制指定模型 | `fast` / `small` / `big` / `default` |
| `X-Return-Routing` | 返回路由决策信息 | `true` / `false` |
| `Authorization` | API Key | `Bearer sk-xxx` |

### 请求示例

```bash
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer your-api-key" \
  -H "X-Force-Model: small" \
  -d '{
    "model": "my-model",
    "messages": [
      {"role": "system", "content": "You are a helpful assistant."},
      {"role": "user", "content": "解释量子计算"}
    ],
    "stream": true
  }'
```

### 响应示例

```json
{
  "id": "chatcmpl-xxx",
  "object": "chat.completion",
  "created": 1712000000,
  "model": "my-model",
  "choices": [
    {
      "index": 0,
      "message": {
        "role": "assistant",
        "content": "量子计算是一种利用量子力学原理进行信息处理的计算方式..."
      },
      "finish_reason": "stop"
    }
  ],
  "usage": {
    "prompt_tokens": 15,
    "completion_tokens": 100,
    "total_tokens": 115
  }
}
```

### 带路由信息的响应

当设置 `X-Return-Routing: true` 时，响应会包含 `_routing` 字段：

```json
{
  "id": "chatcmpl-xxx",
  "model": "my-model",
  "choices": [...],
  "_routing": {
    "complexity_score": 7.5,
    "selected_model": "big",
    "reason": "Tools 数量 60 个，历史 25 轮，内容较长",
    "decision_duration_ms": 45,
    "fallback_triggered": false
  }
}
```

---

## 🏗️ 架构设计

```
┌─────────────────────────────────────────────────────────────────┐
│                        客户端 (OpenClaw/其他)                    │
│                     (OpenAI-compatible API)                     │
└───────────────────────────┬─────────────────────────────────────┘
                            │
                            ▼
┌─────────────────────────────────────────────────────────────────┐
│                    MyRouter 智能路由网关                         │
│  ┌──────────────┐  ┌──────────────┐  ┌──────────────┐          │
│  │  Config      │  │  Router      │  │  Dashboard   │          │
│  │  Manager     │  │  Engine      │  │  Server      │          │
│  └──────────────┘  └──────┬───────┘  └──────────────┘          │
│                           │                                     │
│            ┌──────────────┼──────────────┐                     │
│            ▼              ▼              ▼                     │
│     ┌──────────┐   ┌──────────┐   ┌──────────┐                │
│     │  Fast    │   │  Small   │   │   Big    │                │
│     │  Model   │   │  Model   │   │  Model   │                │
│     │ (7B)     │   │ (32B)    │   │ (671B)   │                │
│     └──────────┘   └──────────┘   └──────────┘                │
│       复杂度预判      简单任务       复杂任务                    │
└─────────────────────────────────────────────────────────────────┘
```

### 路由流程

```
1. 接收请求 (/v1/chat/completions)
   ↓
2. 检查 Bypass 开关
   ├─ Header: X-Force-Model → 直接路由
   └─ Config: bypass_fast_model=true → 直接路由
   ↓
3. Fast 模型分析复杂度 (1-10)
   ├─ Tools 数量权重 40%
   ├─ 历史轮数权重 30%
   └─ 内容长度权重 20%
   ↓
4. 根据阈值选择模型
   ├─ score ≤ 5 → Small 模型
   └─ score > 5 → Big 模型
   ↓
5. 透传请求（SSE 流式）
   ↓
6. 返回结果
   └─ Small 失败 → 自动降级到 Big
```

---

## 📊 Dashboard 监控

MyRouter 内置轻量级监控面板，无需额外依赖：

| 指标 | 说明 |
|------|------|
| **实时 QPS** | 每秒请求数 |
| **延迟分布** | P50 / P90 / P99 |
| **模型路由分布** | Small / Big 选择比例 |
| **Token 吞吐** | TPM（每分钟 Token 数）|
| **错误率** | 4xx / 5xx 占比 |
| **最近请求** | 实时请求列表，含路由决策 |

**访问地址**: `http://localhost:8081`

---

## 🛠️ 开发

### 项目结构

```
myrouter/
├── cmd/gateway/          # 入口
├── internal/
│   ├── config/           # 配置管理
│   ├── router/           # 路由决策引擎
│   ├── proxy/            # HTTP 代理 + SSE
│   ├── server/           # FastHTTP 服务器
│   ├── dashboard/        # 监控面板
│   ├── metrics/          # 指标采集
│   └── logger/           # 日志系统
├── pkg/models/           # 数据模型
├── docs/                 # 文档
├── config.yaml           # 配置文件
├── Makefile              # 构建脚本
└── go.mod
```

### 本地开发

```bash
# 安装依赖
go mod tidy

# 运行测试
go test -v ./...

# 格式化代码
go fmt ./...

# 构建并运行
make run
```

---

## 📋 路线图

- [x] Phase 1: 基础框架 + Bypass 模式 + SSE 透传
- [x] Phase 2: 智能路由 + 复杂度分析
- [ ] Phase 3: 降级回退机制完善
- [x] Phase 4: 可观测性 Dashboard
- [ ] Phase 5: 自适应阈值优化
- [ ] Phase 6: 多级缓存支持

---

## 🤝 贡献

欢迎提交 Issue 和 PR！

1. Fork 本仓库
2. 创建功能分支 (`git checkout -b feature/amazing-feature`)
3. 提交更改 (`git commit -m 'Add amazing feature'`)
4. 推送分支 (`git push origin feature/amazing-feature`)
5. 创建 Pull Request

---

## 📄 许可证

[MIT](LICENSE) © 2024 MyRouter Team

---

## 💬 联系方式

- Issue: [GitHub Issues](https://github.com/yourusername/myrouter/issues)
- 邮件: your-email@example.com

---

> **把产品做明白，把需求讲清楚。** — PM-Lead 📋
