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
	QPM           float64   `json:"qpm"`                 // 当前QPM (最近1分钟请求数)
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
	Timestamp      int64   `json:"timestamp"`          // Unix毫秒时间戳
	QPS            float64 `json:"qps"`
	TPM            int64   `json:"tpm"`                // Tokens Per Minute (input + output)
	InputTokens    int64   `json:"input_tokens"`       // 输入token数
	OutputTokens   int64   `json:"output_tokens"`      // 输出token数
	Latency        float64 `json:"latency_ms"`
	ErrorRate      float64 `json:"error_rate"`
	BigRatio       float64 `json:"big_ratio"`
	RequestCount   int     `json:"request_count"`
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
