# 详细设计: MyRouter Observability Dashboard - Phase 2

## 1. 设计目标

为 myrouter 构建轻量级可观测性 Web Dashboard，实现实时监控和可视化展示模型路由网关的运行状态。

### 1.1 核心目标
- **实时可见**: 提供秒级刷新的实时指标
- **轻量部署**: 零外部依赖，嵌入式架构
- **关键指标**: 覆盖性能、质量、成本、健康四维指标
- **易用界面**: 开箱即用，无需配置

### 1.2 设计约束
- 无外部存储依赖（不使用 Prometheus/Grafana/InfluxDB）
- 单进程部署，Dashboard 作为 myrouter 子模块
- 内存数据保留 1 小时，支持配置
- 前端无构建步骤，原生 HTML/JS

---

## 2. 系统架构

### 2.1 整体架构

```
┌─────────────────────────────────────────────────────────────────┐
│                      MyRouter Gateway                           │
│                                                                 │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                   HTTP Proxy Server (:8080)              │  │
│  │              (OpenAI-compatible API)                     │  │
│  └──────────────────────────────────────────────────────────┘  │
│                              │                                  │
│                              ▼                                  │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                   Metrics Collector                      │  │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐  │  │
│  │  │  Request    │  │  Latency    │  │  Token Counter  │  │  │
│  │  │  Counter    │  │  Histogram  │  │                 │  │  │
│  │  └─────────────┘  └─────────────┘  └─────────────────┘  │  │
│  └──────────────────────────┬───────────────────────────────┘  │
│                             │                                   │
│                             ▼                                   │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                   Metrics Store (Memory)                 │  │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐  │  │
│  │  │  Ring       │  │  Time       │  │  Snapshot       │  │  │
│  │  │  Buffer     │  │  Series     │  │  Cache          │  │  │
│  │  │  (1000)     │  │  (1h)       │  │  (5s)           │  │  │
│  │  └─────────────┘  └─────────────┘  └─────────────────┘  │  │
│  └──────────────────────────┬───────────────────────────────┘  │
│                             │                                   │
│                             ▼                                   │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                   Dashboard Server (:8081)               │  │
│  │  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐  │  │
│  │  │  REST API   │  │  Static     │  │  WebSocket      │  │  │
│  │  │  /api/v1/*  │  │  Files      │  │  /ws (可选)     │  │  │
│  │  └─────────────┘  └─────────────┘  └─────────────────┘  │  │
│  └──────────────────────────────────────────────────────────┘  │
│                              │                                  │
└──────────────────────────────┼──────────────────────────────────┘
                               │
                               ▼
                      ┌─────────────────┐
                      │   Browser       │
                      │  (Dashboard UI) │
                      └─────────────────┘
```

### 2.2 数据流

```
Request In ──► Collector ──► Store ──► API ──► Dashboard
                  │             │
                  ▼             ▼
            Raw Metrics    Aggregated
            (per req)      (time series)
```

---

## 3. 数据模型

### 3.1 核心数据结构

```go
// internal/metrics/types.go

package metrics

import "time"

// RequestMetric 单次请求完整记录
type RequestMetric struct {
    // 基础信息
    ID            string    `json:"id"`              // 唯一请求ID (uuid)
    Timestamp     time.Time `json:"timestamp"`       // 请求时间
    
    // 路由信息
    ModelType     string    `json:"model_type"`      // "fast" | "small" | "big"
    TargetModel   string    `json:"target_model"`    // 实际调用的模型名
    Complexity    int       `json:"complexity"`      // 复杂度评分 (0-10)
    
    // 性能指标
    Duration      int64     `json:"duration_ms"`     // 总耗时 (ms)
    TTFB          int64     `json:"ttfb_ms"`         // Time To First Byte (ms)
    
    // Token统计
    InputTokens   int       `json:"input_tokens"`    // 输入token数
    OutputTokens  int       `json:"output_tokens"`   // 输出token数
    
    // 请求特征
    IsStream      bool      `json:"is_stream"`       // 是否流式请求
    IsToolCall    bool      `json:"is_tool_call"`    // 是否包含工具调用
    ToolCount     int       `json:"tool_count"`      // 工具数量
    MessageLength int       `json:"message_length"`  // 消息长度
    
    // 结果
    StatusCode    int       `json:"status_code"`     // HTTP状态码
    Error         string    `json:"error,omitempty"` // 错误信息
    
    // 来源
    ClientIP      string    `json:"client_ip"`       // 客户端IP
    UserAgent     string    `json:"user_agent"`      // User-Agent
}

// Snapshot 实时统计快照 (5秒更新)
type Snapshot struct {
    // 时间戳
    Timestamp     time.Time `json:"timestamp"`
    
    // 吞吐量
    QPS           float64   `json:"qps"`                 // 当前QPS (最近1分钟)
    TotalRequests int64     `json:"total_requests"`      // 总请求数
    
    // 延迟
    AvgLatency    float64   `json:"avg_latency_ms"`      // 平均延迟
    P50Latency    float64   `json:"p50_latency_ms"`      // P50延迟
    P90Latency    float64   `json:"p90_latency_ms"`      // P90延迟
    P99Latency    float64   `json:"p99_latency_ms"`      // P99延迟
    AvgTTFB       float64   `json:"avg_ttfb_ms"`         // 平均首Token延迟
    
    // 错误
    ErrorRate     float64   `json:"error_rate"`          // 错误率 (0-1)
    ErrorCount    int64     `json:"error_count"`         // 错误总数
    
    // 路由分布
    BigRatio      float64   `json:"big_ratio"`           // Big模型占比
    SmallRatio    float64   `json:"small_ratio"`         // Small模型占比
    FastRatio     float64   `json:"fast_ratio"`          // Fast模型占比
    
    // Token统计
    TotalInputTokens  int64 `json:"total_input_tokens"`  // 总输入token
    TotalOutputTokens int64 `json:"total_output_tokens"` // 总输出token
    
    // 连接
    ActiveConns   int       `json:"active_conns"`        // 活跃连接数
}

// TimePoint 单时间点指标 (用于时序图)
type TimePoint struct {
    Timestamp     int64   `json:"timestamp"`         // Unix毫秒时间戳
    QPS           float64 `json:"qps"`
    Latency       float64 `json:"latency_ms"`
    ErrorRate     float64 `json:"error_rate"`
    BigRatio      float64 `json:"big_ratio"`
    RequestCount  int     `json:"request_count"`
}

// TimeSeries 时序数据
type TimeSeries struct {
    MetricName string      `json:"metric_name"`
    Interval   string      `json:"interval"`      // "1m", "5m", "1h"
    Points     []TimePoint `json:"points"`
}

// ModelStats 单个模型统计
type ModelStats struct {
    ModelName     string  `json:"model_name"`
    RequestCount  int64   `json:"request_count"`
    AvgLatency    float64 `json:"avg_latency_ms"`
    P99Latency    float64 `json:"p99_latency_ms"`
    ErrorRate     float64 `json:"error_rate"`
    TokenRate     float64 `json:"tokens_per_sec"`  // 平均token生成速率
    BigSelectRate float64 `json:"big_select_rate"` // 被选为Big的比例
}

// RoutingDecisionStats 路由决策统计
type RoutingDecisionStats struct {
    TotalDecisions int64   `json:"total_decisions"`
    BigSelected    int64   `json:"big_selected"`
    SmallSelected  int64   `json:"small_selected"`
    AvgComplexity  float64 `json:"avg_complexity"`
    BypassCount    int64   `json:"bypass_count"`
}
```

### 3.2 存储设计

```go
// internal/metrics/store.go

package metrics

import (
    "sync"
    "time"
)

// Store 内存指标存储
type Store struct {
    // 原始请求记录 (环形缓冲区)
    requests   []RequestMetric
    index      int           // 当前写入位置
    capacity   int           // 容量
    
    // 时序数据 (最近1小时，1分钟粒度)
    timeSeries map[string][]TimePoint  // metric_name -> points
    
    // 实时快照
    snapshot   Snapshot
    snapshotMu sync.RWMutex
    
    // 模型统计
    modelStats map[string]*ModelStats  // model_name -> stats
    
    // 保护锁
    mu         sync.RWMutex
}

// NewStore 创建存储实例
func NewStore(capacity int, retention time.Duration) *Store {
    return &Store{
        requests:   make([]RequestMetric, 0, capacity),
        capacity:   capacity,
        timeSeries: make(map[string][]TimePoint),
        modelStats: make(map[string]*ModelStats),
    }
}

// Record 记录单次请求
func (s *Store) Record(m RequestMetric) {
    s.mu.Lock()
    defer s.mu.Unlock()
    
    // 环形缓冲区写入
    if len(s.requests) < s.capacity {
        s.requests = append(s.requests, m)
    } else {
        s.requests[s.index] = m
    }
    s.index = (s.index + 1) % s.capacity
    
    // 更新模型统计
    s.updateModelStats(m)
}

// GetRecent 获取最近N条请求
func (s *Store) GetRecent(n int) []RequestMetric {
    s.mu.RLock()
    defer s.mu.RUnlock()
    
    if n > len(s.requests) {
        n = len(s.requests)
    }
    
    // 从最新的开始返回
    result := make([]RequestMetric, n)
    for i := 0; i < n; i++ {
        idx := (s.index - 1 - i + s.capacity) % s.capacity
        if idx < len(s.requests) {
            result[i] = s.requests[idx]
        }
    }
    return result
}

// GetSnapshot 获取实时快照
func (s *Store) GetSnapshot() Snapshot {
    s.snapshotMu.RLock()
    defer s.snapshotMu.RUnlock()
    return s.snapshot
}

// updateSnapshot 后台更新快照 (每5秒)
func (s *Store) updateSnapshot() {
    s.mu.RLock()
    requests := make([]RequestMetric, len(s.requests))
    copy(requests, s.requests)
    s.mu.RUnlock()
    
    // 计算指标
    snapshot := calculateSnapshot(requests)
    
    s.snapshotMu.Lock()
    s.snapshot = snapshot
    s.snapshotMu.Unlock()
}
```

---

## 4. API 接口设计

### 4.1 REST API 规范

```yaml
# Dashboard API (监听 :8081)

# 1. 实时快照
GET /api/v1/snapshot
Response:
  {
    "timestamp": "2024-03-30T10:30:00Z",
    "qps": 12.5,
    "total_requests": 1523,
    "avg_latency_ms": 234.5,
    "p50_latency_ms": 180.0,
    "p90_latency_ms": 450.0,
    "p99_latency_ms": 890.0,
    "avg_ttfb_ms": 45.2,
    "error_rate": 0.02,
    "error_count": 30,
    "big_ratio": 0.35,
    "small_ratio": 0.60,
    "fast_ratio": 0.05,
    "total_input_tokens": 456000,
    "total_output_tokens": 1234000,
    "active_conns": 15
  }

# 2. 历史趋势
GET /api/v1/metrics/trend?range=1h&interval=1m
Parameters:
  - range: 时间范围 (1h, 6h, 24h, 7d)
  - interval: 聚合粒度 (1m, 5m, 1h)
Response:
  {
    "range": "1h",
    "interval": "1m",
    "points": [
      {
        "timestamp": 1711800000000,
        "qps": 10.5,
        "latency_ms": 220.0,
        "error_rate": 0.01,
        "big_ratio": 0.30,
        "request_count": 105
      }
    ]
  }

# 3. 最近请求
GET /api/v1/requests/recent?limit=50&model_type=&status=
Parameters:
  - limit: 返回条数 (默认50, 最大500)
  - model_type: 过滤模型类型 (fast/small/big)
  - status: 过滤状态码 (200/500等)
Response:
  [
    {
      "id": "req_abc123",
      "timestamp": "2024-03-30T10:29:55Z",
      "model_type": "big",
      "target_model": "deepseek-v3",
      "complexity": 8,
      "duration_ms": 2345,
      "ttfb_ms": 45,
      "input_tokens": 150,
      "output_tokens": 320,
      "is_stream": true,
      "is_tool_call": false,
      "status_code": 200
    }
  ]

# 4. 单请求详情
GET /api/v1/requests/{id}
Response: RequestMetric

# 5. 模型统计
GET /api/v1/analytics/models?range=24h
Response:
  {
    "models": [
      {
        "model_name": "deepseek-v3",
        "request_count": 523,
        "avg_latency_ms": 2500.0,
        "p99_latency_ms": 5000.0,
        "error_rate": 0.01,
        "tokens_per_sec": 45.5,
        "big_select_rate": 1.0
      }
    ]
  }

# 6. 路由决策分析
GET /api/v1/analytics/routing?range=24h
Response:
  {
    "total_decisions": 1523,
    "big_selected": 533,
    "small_selected": 914,
    "avg_complexity": 5.2,
    "bypass_count": 76
  }

# 7. 健康检查
GET /api/v1/health
Response:
  {
    "status": "healthy",
    "version": "v0.2.0",
    "uptime": "72h30m",
    "timestamp": "2024-03-30T10:30:00Z"
  }
```

### 4.2 WebSocket (可选，Phase 2.1)

```yaml
# 实时推送 (比轮询更高效)
WS /ws/metrics

# 连接后自动推送:
# 1. 快照更新 (每5秒)
{"type": "snapshot", "data": {...}}

# 2. 新请求事件 (实时)
{"type": "request", "data": {...}}
```

---

## 5. Dashboard 前端设计

### 5.1 页面结构

```
/dashboard/                 # 入口页面
├── index.html             # 主页面
├── static/
│   ├── css/
│   │   └── dashboard.css  # 样式 (无框架)
│   └── js/
│       ├── app.js         # 主应用逻辑
│       ├── api.js         # API封装
│       ├── charts.js      # 图表渲染 (ECharts Lite)
│       └── utils.js       # 工具函数
└── embed.go               //go:embed 嵌入指令
```

### 5.2 UI 布局

```html
<!-- Dashboard 页面布局 -->
<div class="dashboard">
  <!-- 顶部导航 -->
  <header class="header">
    <h1>MyRouter Dashboard</h1>
    <div class="status">
      <span class="indicator healthy"></span>
      <span>运行正常</span>
      <span class="version">v0.2.0</span>
    </div>
  </header>

  <!-- 实时概览卡片 -->
  <section class="snapshot-cards">
    <div class="card primary">
      <div class="value" id="qps">--</div>
      <div class="label">QPS</div>
      <div class="trend up">+12%</div>
    </div>
    <div class="card">
      <div class="value" id="avg-latency">--</div>
      <div class="label">平均延迟</div>
      <div class="unit">ms</div>
    </div>
    <div class="card">
      <div class="value" id="p99-latency">--</div>
      <div class="label">P99延迟</div>
      <div class="unit">ms</div>
    </div>
    <div class="card warning">
      <div class="value" id="error-rate">--</div>
      <div class="label">错误率</div>
      <div class="unit">%</div>
    </div>
    <div class="card info">
      <div class="value" id="big-ratio">--</div>
      <div class="label">Big模型占比</div>
      <div class="unit">%</div>
    </div>
    <div class="card success">
      <div class="value" id="total-req">--</div>
      <div class="label">总请求</div>
    </div>
  </section>

  <!-- 主图表区 -->
  <section class="charts-grid">
    <div class="chart-container large">
      <h3>QPS 趋势</h3>
      <div id="qps-chart"></div>
    </div>
    <div class="chart-container">
      <h3>延迟分布</h3>
      <div id="latency-chart"></div>
    </div>
    <div class="chart-container">
      <h3>路由分布</h3>
      <div id="routing-pie"></div>
    </div>
    <div class="chart-container large">
      <h3>模型延迟对比</h3>
      <div id="model-compare"></div>
    </div>
  </section>

  <!-- 实时请求流 -->
  <section class="request-stream">
    <h3>实时请求
      <span class="live-indicator"></span>
    </h3>
    <table class="request-table">
      <thead>
        <tr>
          <th>时间</th>
          <th>模型</th>
          <th>复杂度</th>
          <th>延迟</th>
          <th>TTFB</th>
          <th>Token</th>
          <th>状态</th>
        </tr>
      </thead>
      <tbody id="request-list">
        <!-- 动态填充 -->
      </tbody>
    </table>
  </section>
</div>
```

### 5.3 技术选型

| 组件 | 选择 | 理由 |
|------|------|------|
| 图表库 | ECharts 5 (CDN) | 功能丰富，无需构建 |
| 样式 | 原生 CSS Grid/Flex | 无框架依赖，轻量 |
| 数据获取 | Fetch API + 轮询 | 简单易实现 |
| 实时更新 | 5秒轮询 (SSE备选) | 轻量级首选 |

### 5.4 关键交互

```javascript
// 核心刷新逻辑
class Dashboard {
  constructor() {
    this.refreshInterval = 5000; // 5秒
    this.init();
  }

  async init() {
    await this.loadSnapshot();
    await this.loadTrends();
    this.startPolling();
  }

  async loadSnapshot() {
    const data = await API.get('/api/v1/snapshot');
    this.updateCards(data);
  }

  async loadTrends() {
    const data = await API.get('/api/v1/metrics/trend?range=1h&interval=1m');
    this.updateCharts(data);
  }

  async loadRecentRequests() {
    const data = await API.get('/api/v1/requests/recent?limit=20');
    this.updateRequestTable(data);
  }

  startPolling() {
    setInterval(() => {
      this.loadSnapshot();
      this.loadRecentRequests();
    }, this.refreshInterval);
    
    // 趋势图每分钟更新
    setInterval(() => {
      this.loadTrends();
    }, 60000);
  }
}
```

---

## 6. 模块设计

### 6.1 模块结构

```
internal/
├── metrics/
│   ├── types.go           # 数据模型定义
│   ├── store.go           # 内存存储实现
│   ├── collector.go       # 指标采集器
│   └── calculator.go      # 指标计算 (P50/P99等)
├── dashboard/
│   ├── server.go          # Dashboard HTTP Server
│   ├── api.go             # REST API handlers
│   ├── websocket.go       # WebSocket (可选)
│   └── embed.go           //go:embed 静态文件
└── web/
    └── dashboard/         # 前端文件
        ├── index.html
        └── static/
            ├── css/
            └── js/
```

### 6.2 Collector 实现

```go
// internal/metrics/collector.go

package metrics

import (
    "context"
    "time"
)

// Collector 指标采集器
type Collector struct {
    store *Store
}

// NewCollector 创建采集器
func NewCollector(store *Store) *Collector {
    return &Collector{store: store}
}

// RecordRequest 记录请求指标
func (c *Collector) RecordRequest(ctx context.Context, req *RecordRequestInput) {
    metric := RequestMetric{
        ID:            generateID(),
        Timestamp:     time.Now(),
        ModelType:     req.ModelType,
        TargetModel:   req.TargetModel,
        Complexity:    req.Complexity,
        Duration:      req.Duration.Milliseconds(),
        TTFB:          req.TTFB.Milliseconds(),
        InputTokens:   req.InputTokens,
        OutputTokens:  req.OutputTokens,
        IsStream:      req.IsStream,
        IsToolCall:    req.IsToolCall,
        ToolCount:     req.ToolCount,
        MessageLength: req.MessageLength,
        StatusCode:    req.StatusCode,
        Error:         req.Error,
        ClientIP:      req.ClientIP,
        UserAgent:     req.UserAgent,
    }
    
    c.store.Record(metric)
}

// RecordRequestInput 采集输入参数
type RecordRequestInput struct {
    ModelType     string
    TargetModel   string
    Complexity    int
    Duration      time.Duration
    TTFB          time.Duration
    InputTokens   int
    OutputTokens  int
    IsStream      bool
    IsToolCall    bool
    ToolCount     int
    MessageLength int
    StatusCode    int
    Error         string
    ClientIP      string
    UserAgent     string
}
```

### 6.3 Dashboard Server 实现

```go
// internal/dashboard/server.go

package dashboard

import (
    "embed"
    "net/http"
    
    "myrouter/internal/metrics"
)

//go:embed web/dashboard/*
var webFS embed.FS

// Server Dashboard HTTP Server
type Server struct {
    store  *metrics.Store
    server *http.Server
    addr   string
}

// NewServer 创建 Dashboard Server
func NewServer(store *metrics.Store, addr string) *Server {
    s := &Server{
        store: store,
        addr:  addr,
    }
    
    mux := http.NewServeMux()
    
    // API 路由
    mux.HandleFunc("/api/v1/snapshot", s.handleSnapshot)
    mux.HandleFunc("/api/v1/metrics/trend", s.handleTrend)
    mux.HandleFunc("/api/v1/requests/recent", s.handleRecentRequests)
    mux.HandleFunc("/api/v1/requests/", s.handleRequestDetail)
    mux.HandleFunc("/api/v1/analytics/models", s.handleModelStats)
    mux.HandleFunc("/api/v1/analytics/routing", s.handleRoutingStats)
    mux.HandleFunc("/api/v1/health", s.handleHealth)
    
    // 静态文件 (embed嵌入)
    mux.Handle("/", http.FileServer(http.FS(webFS)))
    
    s.server = &http.Server{
        Addr:    addr,
        Handler: mux,
    }
    
    return s
}

// Start 启动服务
func (s *Server) Start() error {
    return s.server.ListenAndServe()
}

// handleSnapshot 实时快照
func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
    snapshot := s.store.GetSnapshot()
    respondJSON(w, snapshot)
}

// ... 其他 handlers
```

### 6.4 与 Proxy 集成

```go
// internal/proxy/proxy.go (修改)

func (p *Proxy) HandleRequest(w http.ResponseWriter, r *http.Request) {
    start := time.Now()
    
    // 1. 解析请求
    req, err := p.parseRequest(r)
    if err != nil {
        http.Error(w, err.Error(), http.StatusBadRequest)
        return
    }
    
    // 2. 路由决策
    decision := p.router.Decide(req)
    
    // 3. 执行代理 (记录TTFB)
    ttfbStart := time.Now()
    resp, err := p.proxyToModel(w, r, req, decision)
    ttfb := time.Since(ttfbStart)
    
    duration := time.Since(start)
    
    // 4. 记录指标
    p.collector.RecordRequest(r.Context(), &metrics.RecordRequestInput{
        ModelType:     decision.SelectedModel,
        TargetModel:   decision.TargetConfig.Name,
        Complexity:    decision.ComplexityScore,
        Duration:      duration,
        TTFB:          ttfb,
        InputTokens:   req.usage.InputTokens,
        OutputTokens:  req.usage.OutputTokens,
        IsStream:      req.Stream,
        IsToolCall:    len(req.Tools) > 0,
        ToolCount:     len(req.Tools),
        MessageLength: len(req.Messages[len(req.Messages)-1].Content.(string)),
        StatusCode:    resp.StatusCode,
        Error:         getErrorMessage(err),
        ClientIP:      getClientIP(r),
        UserAgent:     r.UserAgent(),
    })
}
```

---

## 7. 配置集成

### 7.1 配置扩展

```yaml
# config.yaml 新增 observability 配置

router:
  # ... 原有配置

observability:
  enabled: true                   # 启用可观测性
  dashboard_addr: ":8081"        # Dashboard 监听地址
  
  # 存储配置
  retention: "1h"                 # 原始数据保留时长
  max_requests: 1000              # 内存保留请求数
  
  # 计算配置
  snapshot_interval: "5s"         # 快照更新间隔
  time_series_interval: "1m"      # 时序数据粒度
  
  # 展示配置
  default_timerange: "1h"         # 默认时间范围
  refresh_interval: "5s"          # 前端刷新间隔
  
  # 功能开关
  enable_websocket: false         # 是否启用 WebSocket (Phase 2.1)
  enable_request_log: true        # 是否记录详细请求
```

### 7.2 配置模型

```go
// internal/config/config.go (扩展)

type Config struct {
    Router         RouterConfig         `yaml:"router"`
    Models         ModelsConfig         `yaml:"models"`
    Observability  ObservabilityConfig  `yaml:"observability"`
}

type ObservabilityConfig struct {
    Enabled              bool          `yaml:"enabled"`
    DashboardAddr        string        `yaml:"dashboard_addr"`
    Retention            time.Duration `yaml:"retention"`
    MaxRequests          int           `yaml:"max_requests"`
    SnapshotInterval     time.Duration `yaml:"snapshot_interval"`
    TimeSeriesInterval   time.Duration `yaml:"time_series_interval"`
    DefaultTimeRange     string        `yaml:"default_timerange"`
    RefreshInterval      time.Duration `yaml:"refresh_interval"`
    EnableWebSocket      bool          `yaml:"enable_websocket"`
    EnableRequestLog     bool          `yaml:"enable_request_log"`
}
```

---

## 8. 性能考量

### 8.1 性能目标

| 指标 | 目标 | 说明 |
|------|------|------|
| Dashboard API P99 | < 10ms | 快照查询延迟 |
| 内存占用 | < 200MB | 1000请求 + 1小时时序 |
| 采集开销 | < 1% | 对主业务影响 |
| 前端渲染 | < 100ms | 首屏加载 |

### 8.2 优化策略

1. **无锁读取**: 快照使用 RWMutex，读多写少场景无锁
2. **预计算**: 快照后台计算，API直接返回缓存
3. **环形缓冲**: 固定容量，避免GC压力
4. **增量更新**: 时序数据增量聚合，非全量计算
5. **压缩传输**: API响应启用 gzip

---

## 9. 测试要点

### 9.1 单元测试

| 模块 | 测试点 | 预期 |
|------|--------|------|
| Store | 环形缓冲区 | 固定容量，覆盖写入 |
| Store | 并发安全 | 读写无数据竞争 |
| Calculator | P99计算 | 正确计算分位值 |
| API | 快照接口 | 返回正确格式 |

### 9.2 集成测试

```bash
# 启动 Dashboard
curl http://localhost:8081/api/v1/health

# 发送测试请求
curl -X POST http://localhost:8080/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "my-model", "messages": [{"role": "user", "content": "test"}]}'

# 检查指标已记录
curl http://localhost:8081/api/v1/snapshot
curl http://localhost:8081/api/v1/requests/recent

# 打开 Dashboard 页面
open http://localhost:8081/
```

---

## 10. 演进路线

### Phase 2.0 (当前)
- ✅ 基础指标采集
- ✅ 内存存储
- ✅ REST API
- ✅ 基础 Dashboard UI
- ✅ 轮询刷新

### Phase 2.1 (未来)
- WebSocket 实时推送
- 告警规则配置
- 导出 CSV/JSON
- 自定义 Dashboard 布局

### Phase 2.2 (未来)
- 对接外部 Prometheus
- 分布式部署支持
- 历史数据持久化

---

**文档版本**: v1.0-Phase2  
**最后更新**: 2026-03-30  
**作者**: Architect 🏗️