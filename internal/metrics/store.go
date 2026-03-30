package metrics

import (
	"sort"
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

	// 停止信号
	stopCh     chan struct{}
}

// NewStore 创建存储实例
func NewStore(capacity int) *Store {
	s := &Store{
		requests:   make([]RequestMetric, 0, capacity),
		capacity:   capacity,
		timeSeries: make(map[string][]TimePoint),
		modelStats: make(map[string]*ModelStats),
		stopCh:     make(chan struct{}),
	}

	// 启动后台快照更新
	go s.snapshotUpdater()

	return s
}

// Stop 停止存储
func (s *Store) Stop() {
	close(s.stopCh)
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
	s.updateModelStatsLocked(m)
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

// GetModelStats 获取模型统计
func (s *Store) GetModelStats() map[string]*ModelStats {
	s.mu.RLock()
	defer s.mu.RUnlock()

	// 深拷贝
	result := make(map[string]*ModelStats)
	for k, v := range s.modelStats {
		result[k] = &ModelStats{
			ModelName:     v.ModelName,
			RequestCount:  v.RequestCount,
			AvgLatency:    v.AvgLatency,
			P99Latency:    v.P99Latency,
			ErrorRate:     v.ErrorRate,
			TokenRate:     v.TokenRate,
			BigSelectRate: v.BigSelectRate,
		}
	}
	return result
}

// GetRequestByID 根据ID获取请求
func (s *Store) GetRequestByID(id string) (*RequestMetric, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, req := range s.requests {
		if req.ID == id {
			return &req, true
		}
	}
	return nil, false
}

// snapshotUpdater 后台更新快照 (每5秒)
func (s *Store) snapshotUpdater() {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-ticker.C:
			s.updateSnapshot()
		case <-s.stopCh:
			return
		}
	}
}

// updateSnapshot 计算快照
func (s *Store) updateSnapshot() {
	s.mu.RLock()
	requests := make([]RequestMetric, len(s.requests))
	copy(requests, s.requests)
	s.mu.RUnlock()

	if len(requests) == 0 {
		return
	}

	snapshot := calculateSnapshot(requests)

	s.snapshotMu.Lock()
	s.snapshot = snapshot
	s.snapshotMu.Unlock()
}

// updateModelStatsLocked 更新模型统计 (调用时需持有锁)
func (s *Store) updateModelStatsLocked(m RequestMetric) {
	stats, exists := s.modelStats[m.TargetModel]
	if !exists {
		stats = &ModelStats{ModelName: m.TargetModel}
		s.modelStats[m.TargetModel] = stats
	}

	// 更新统计
	stats.RequestCount++
	
	// 计算平均延迟
	delta := float64(m.Duration) - stats.AvgLatency
	stats.AvgLatency += delta / float64(stats.RequestCount)

	// 计算Token速率
	if m.Duration > 0 && m.OutputTokens > 0 {
		tokenRate := float64(m.OutputTokens) / (float64(m.Duration) / 1000)
		deltaRate := tokenRate - stats.TokenRate
		stats.TokenRate += deltaRate / float64(stats.RequestCount)
	}

	// 计算错误率
	if m.StatusCode >= 400 || m.Error != "" {
		errorCount := int64(stats.ErrorRate * float64(stats.RequestCount-1))
		errorCount++
		stats.ErrorRate = float64(errorCount) / float64(stats.RequestCount)
	}
}

// calculateSnapshot 计算快照
func calculateSnapshot(requests []RequestMetric) Snapshot {
	if len(requests) == 0 {
		return Snapshot{Timestamp: time.Now()}
	}

	var (
		totalLatency int64
		totalTTFB    int64
		totalInput   int64
		totalOutput  int64
		errorCount   int64
		bigCount     int64
		smallCount   int64
		fastCount    int64
	)

	latencies := make([]int64, len(requests))

	for i, req := range requests {
		totalLatency += req.Duration
		totalTTFB += req.TTFB
		totalInput += int64(req.InputTokens)
		totalOutput += int64(req.OutputTokens)
		latencies[i] = req.Duration

		if req.StatusCode >= 400 || req.Error != "" {
			errorCount++
		}

		switch req.ModelType {
		case "big":
			bigCount++
		case "small":
			smallCount++
		case "fast":
			fastCount++
		}
	}

	n := int64(len(requests))

	// 计算分位数
	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	p50 := percentile(latencies, 50)
	p90 := percentile(latencies, 90)
	p99 := percentile(latencies, 99)

	// 计算QPS (基于最近1分钟)
	now := time.Now()
	oneMinuteAgo := now.Add(-time.Minute)
	recentCount := 0
	for _, req := range requests {
		if req.Timestamp.After(oneMinuteAgo) {
			recentCount++
		}
	}
	qps := float64(recentCount) / 60.0

	return Snapshot{
		Timestamp:         now,
		QPS:               qps,
		TotalRequests:     n,
		AvgLatency:        float64(totalLatency) / float64(n),
		P50Latency:        float64(p50),
		P90Latency:        float64(p90),
		P99Latency:        float64(p99),
		AvgTTFB:           float64(totalTTFB) / float64(n),
		ErrorRate:         float64(errorCount) / float64(n),
		ErrorCount:        errorCount,
		BigRatio:          float64(bigCount) / float64(n),
		SmallRatio:        float64(smallCount) / float64(n),
		FastRatio:         float64(fastCount) / float64(n),
		TotalInputTokens:  totalInput,
		TotalOutputTokens: totalOutput,
		ActiveConns:       0, // 需要单独统计
	}
}

// percentile 计算分位数
func percentile(sorted []int64, p float64) int64 {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * p / 100.0)
	if index < 0 {
		index = 0
	}
	if index >= len(sorted) {
		index = len(sorted) - 1
	}
	return sorted[index]
}
