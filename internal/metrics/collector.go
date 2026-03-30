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

// generateID 生成唯一ID
func generateID() string {
	// 简单实现：时间戳 + 随机数
	return time.Now().Format("20060102150405") + "-" + randomString(6)
}

// randomString 生成随机字符串
func randomString(n int) string {
	const letters = "abcdefghijklmnopqrstuvwxyz0123456789"
	b := make([]byte, n)
	for i := range b {
		b[i] = letters[time.Now().UnixNano()%int64(len(letters))]
	}
	return string(b)
}
