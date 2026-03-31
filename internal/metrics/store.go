package metrics

import (
	"database/sql"
	"fmt"
	"log"
	"sort"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

// Store 指标存储（SQLite 持久化）
type Store struct {
	db         *sql.DB
	dbPath     string
	retention  time.Duration // 数据保留时间

	// 内存缓存（用于快速查询）
	mu         sync.RWMutex
	snapshot   Snapshot
	snapshotMu sync.RWMutex

	// 停止信号
	stopCh     chan struct{}
}

// NewStore 创建存储实例
func NewStore(dbPath string) *Store {
	s := &Store{
		dbPath:    dbPath,
		retention: 7 * 24 * time.Hour, // 默认保留7天
		stopCh:    make(chan struct{}),
	}

	// 初始化数据库
	if err := s.initDB(); err != nil {
		log.Printf("[Metrics] Failed to init SQLite: %v, using memory-only mode", err)
		// 失败时使用内存模式（测试用）
		s.db = nil
	}

	// 启动后台任务
	go s.snapshotUpdater()
	go s.cleanupTask()

	return s
}

// initDB 初始化数据库
func (s *Store) initDB() error {
	db, err := sql.Open("sqlite", s.dbPath)
	if err != nil {
		return fmt.Errorf("open sqlite: %w", err)
	}

	// 启用 WAL 模式提高并发性能
	if _, err := db.Exec("PRAGMA journal_mode=WAL"); err != nil {
		return fmt.Errorf("enable WAL: %w", err)
	}

	// 创建表
	schema := `
	CREATE TABLE IF NOT EXISTS requests (
		id TEXT PRIMARY KEY,
		timestamp INTEGER NOT NULL,
		model_type TEXT,
		target_model TEXT,
		complexity INTEGER,
		duration_ms INTEGER,
		ttfb_ms INTEGER,
		input_tokens INTEGER,
		output_tokens INTEGER,
		is_stream BOOLEAN,
		is_tool_call BOOLEAN,
		tool_count INTEGER,
		message_length INTEGER,
		status_code INTEGER,
		error TEXT,
		client_ip TEXT,
		user_agent TEXT
	);

	CREATE INDEX IF NOT EXISTS idx_timestamp ON requests(timestamp);
	CREATE INDEX IF NOT EXISTS idx_model_type ON requests(model_type);
	CREATE INDEX IF NOT EXISTS idx_target_model ON requests(target_model);

	CREATE TABLE IF NOT EXISTS metrics_1min (
		timestamp INTEGER PRIMARY KEY,
		request_count INTEGER,
		avg_latency REAL,
		error_count INTEGER,
		big_count INTEGER,
		small_count INTEGER,
		fast_count INTEGER,
		total_input_tokens INTEGER,
		total_output_tokens INTEGER
	);
	`

	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("create tables: %w", err)
	}

	s.db = db
	log.Printf("[Metrics] SQLite initialized: %s", s.dbPath)
	return nil
}

// Stop 停止存储
func (s *Store) Stop() {
	close(s.stopCh)
	if s.db != nil {
		s.db.Close()
	}
}

// Record 记录单次请求
func (s *Store) Record(m RequestMetric) {
	if s.db == nil {
		return
	}

	// 写入 SQLite
	_, err := s.db.Exec(`
		INSERT INTO requests (
			id, timestamp, model_type, target_model, complexity, duration_ms, ttfb_ms,
			input_tokens, output_tokens, is_stream, is_tool_call, tool_count,
			message_length, status_code, error, client_ip, user_agent
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, m.ID, m.Timestamp.UnixMilli(), m.ModelType, m.TargetModel, m.Complexity,
		m.Duration, m.TTFB, m.InputTokens, m.OutputTokens, m.IsStream, m.IsToolCall,
		m.ToolCount, m.MessageLength, m.StatusCode, m.Error, m.ClientIP, m.UserAgent)

	if err != nil {
		log.Printf("[Metrics] Failed to record request: %v", err)
	}
}

// GetRecent 获取最近N条请求
func (s *Store) GetRecent(n int) []RequestMetric {
	if s.db == nil {
		return nil
	}

	rows, err := s.db.Query(`
		SELECT * FROM requests
		ORDER BY timestamp DESC
		LIMIT ?
	`, n)
	if err != nil {
		log.Printf("[Metrics] Failed to get recent: %v", err)
		return nil
	}
	defer rows.Close()

	return s.scanRequests(rows)
}

// GetSnapshot 获取实时快照
func (s *Store) GetSnapshot() Snapshot {
	s.snapshotMu.RLock()
	defer s.snapshotMu.RUnlock()
	return s.snapshot
}

// GetModelStats 获取模型统计
func (s *Store) GetModelStats() map[string]*ModelStats {
	if s.db == nil {
		return nil
	}

	rows, err := s.db.Query(`
		SELECT 
			target_model,
			COUNT(*) as request_count,
			AVG(duration_ms) as avg_latency,
			SUM(CASE WHEN status_code >= 400 OR error != '' THEN 1 ELSE 0 END) as error_count
		FROM requests
		WHERE timestamp > ?
		GROUP BY target_model
	`, time.Now().Add(-24*time.Hour).UnixMilli())
	if err != nil {
		log.Printf("[Metrics] Failed to get model stats: %v", err)
		return nil
	}
	defer rows.Close()

	result := make(map[string]*ModelStats)
	for rows.Next() {
		var modelName string
		var count int64
		var avgLatency float64
		var errorCount int64

		if err := rows.Scan(&modelName, &count, &avgLatency, &errorCount); err != nil {
			continue
		}

		result[modelName] = &ModelStats{
			ModelName:    modelName,
			RequestCount: count,
			AvgLatency:   avgLatency,
			ErrorRate:    float64(errorCount) / float64(count),
		}
	}

	return result
}

// GetRequestByID 根据ID获取请求
func (s *Store) GetRequestByID(id string) (*RequestMetric, bool) {
	if s.db == nil {
		return nil, false
	}

	row := s.db.QueryRow(`
		SELECT * FROM requests WHERE id = ?
	`, id)

	var m RequestMetric
	var ts int64
	err := row.Scan(
		&m.ID, &ts, &m.ModelType, &m.TargetModel, &m.Complexity,
		&m.Duration, &m.TTFB, &m.InputTokens, &m.OutputTokens,
		&m.IsStream, &m.IsToolCall, &m.ToolCount, &m.MessageLength,
		&m.StatusCode, &m.Error, &m.ClientIP, &m.UserAgent,
	)
	if err != nil {
		return nil, false
	}

	m.Timestamp = time.UnixMilli(ts)
	return &m, true
}

// GetTimeSeries 获取时序数据
func (s *Store) GetTimeSeries(rangeParam string) []TimePoint {
	if s.db == nil {
		return nil
	}

	// 根据range确定时间范围
	duration := time.Hour
	switch rangeParam {
	case "6h":
		duration = 6 * time.Hour
	case "24h":
		duration = 24 * time.Hour
	case "7d":
		duration = 7 * 24 * time.Hour
	}

	cutoff := time.Now().Add(-duration).UnixMilli()

	rows, err := s.db.Query(`
		SELECT 
			(timestamp / 60000) * 60000 as minute_ts,
			COUNT(*) as count,
			AVG(duration_ms) as avg_latency,
			SUM(CASE WHEN status_code >= 400 OR error != '' THEN 1 ELSE 0 END) as errors,
			SUM(CASE WHEN model_type = 'big' THEN 1 ELSE 0 END) as big_count,
			SUM(input_tokens) as total_input_tokens,
			SUM(output_tokens) as total_output_tokens
		FROM requests
		WHERE timestamp > ?
		GROUP BY minute_ts
		ORDER BY minute_ts
	`, cutoff)
	if err != nil {
		log.Printf("[Metrics] Failed to get time series: %v", err)
		return nil
	}
	defer rows.Close()

	var points []TimePoint
	for rows.Next() {
		var ts int64
		var count int
		var avgLatency float64
		var errors, bigCount int
		var inputTokens, outputTokens int64

		if err := rows.Scan(&ts, &count, &avgLatency, &errors, &bigCount, &inputTokens, &outputTokens); err != nil {
			continue
		}

		errorRate := float64(0)
		if count > 0 {
			errorRate = float64(errors) / float64(count)
		}
		bigRatio := float64(0)
		if count > 0 {
			bigRatio = float64(bigCount) / float64(count)
		}

		points = append(points, TimePoint{
			Timestamp:     ts,
			QPS:           float64(count), // 直接显示每分钟请求数
			TPM:           inputTokens + outputTokens,
			InputTokens:   inputTokens,
			OutputTokens:  outputTokens,
			Latency:       avgLatency,
			ErrorRate:     errorRate,
			BigRatio:      bigRatio,
			RequestCount:  count,
		})
	}

	return points
}

// scanRequests 扫描请求行
func (s *Store) scanRequests(rows *sql.Rows) []RequestMetric {
	var results []RequestMetric
	for rows.Next() {
		var m RequestMetric
		var ts int64
		err := rows.Scan(
			&m.ID, &ts, &m.ModelType, &m.TargetModel, &m.Complexity,
			&m.Duration, &m.TTFB, &m.InputTokens, &m.OutputTokens,
			&m.IsStream, &m.IsToolCall, &m.ToolCount, &m.MessageLength,
			&m.StatusCode, &m.Error, &m.ClientIP, &m.UserAgent,
		)
		if err != nil {
			continue
		}
		m.Timestamp = time.UnixMilli(ts)
		results = append(results, m)
	}
	return results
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
	if s.db == nil {
		return
	}

	// 从 SQLite 查询最近1分钟的数据
	oneMinuteAgo := time.Now().Add(-time.Minute).UnixMilli()
	
	var qpm float64
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM requests WHERE timestamp > ?
	`, oneMinuteAgo).Scan(&qpm)
	if err != nil {
		return
	}

	// 查询总体统计（最近1000条）
	rows, err := s.db.Query(`
		SELECT 
			COUNT(*) as total,
			AVG(duration_ms) as avg_latency,
			SUM(CASE WHEN status_code >= 400 OR error != '' THEN 1 ELSE 0 END) as errors,
			SUM(CASE WHEN model_type = 'big' THEN 1 ELSE 0 END) as big_count,
			SUM(CASE WHEN model_type = 'small' THEN 1 ELSE 0 END) as small_count,
			SUM(CASE WHEN model_type = 'fast' THEN 1 ELSE 0 END) as fast_count,
			SUM(input_tokens) as total_input,
			SUM(output_tokens) as total_output
		FROM (
			SELECT * FROM requests ORDER BY timestamp DESC LIMIT 1000
		)
	`)
	if err != nil {
		return
	}
	defer rows.Close()

	var snapshot Snapshot
	snapshot.Timestamp = time.Now()
	snapshot.QPM = qpm

	if rows.Next() {
		var total int64
		var errors, bigCount, smallCount, fastCount int64
		var totalInput, totalOutput int64

		err := rows.Scan(&total, &snapshot.AvgLatency, &errors, 
			&bigCount, &smallCount, &fastCount, &totalInput, &totalOutput)
		if err == nil && total > 0 {
			snapshot.TotalRequests = total
			snapshot.ErrorRate = float64(errors) / float64(total)
			snapshot.ErrorCount = errors
			snapshot.BigRatio = float64(bigCount) / float64(total)
			snapshot.SmallRatio = float64(smallCount) / float64(total)
			snapshot.FastRatio = float64(fastCount) / float64(total)
			snapshot.TotalInputTokens = totalInput
			snapshot.TotalOutputTokens = totalOutput
		}
	}

	// 计算分位数（简化版，取最近100条）
	p50, p90, p99 := s.getPercentiles(100)
	snapshot.P50Latency = float64(p50)
	snapshot.P90Latency = float64(p90)
	snapshot.P99Latency = float64(p99)

	s.snapshotMu.Lock()
	s.snapshot = snapshot
	s.snapshotMu.Unlock()
}

// getPercentiles 计算分位数
func (s *Store) getPercentiles(limit int) (int64, int64, int64) {
	if s.db == nil {
		return 0, 0, 0
	}

	rows, err := s.db.Query(`
		SELECT duration_ms FROM requests
		ORDER BY timestamp DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return 0, 0, 0
	}
	defer rows.Close()

	var latencies []int64
	for rows.Next() {
		var d int64
		if err := rows.Scan(&d); err == nil {
			latencies = append(latencies, d)
		}
	}

	if len(latencies) == 0 {
		return 0, 0, 0
	}

	sort.Slice(latencies, func(i, j int) bool { return latencies[i] < latencies[j] })
	
	p50 := percentile(latencies, 50)
	p90 := percentile(latencies, 90)
	p99 := percentile(latencies, 99)
	
	return p50, p90, p99
}

// cleanupTask 数据清理任务（每小时）
func (s *Store) cleanupTask() {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()

	// 立即执行一次
	s.cleanup()

	for {
		select {
		case <-ticker.C:
			s.cleanup()
		case <-s.stopCh:
			return
		}
	}
}

// cleanup 清理过期数据
func (s *Store) cleanup() {
	if s.db == nil {
		return
	}

	cutoff := time.Now().Add(-s.retention).UnixMilli()
	
	result, err := s.db.Exec(`
		DELETE FROM requests WHERE timestamp < ?
	`, cutoff)
	if err != nil {
		log.Printf("[Metrics] Cleanup failed: %v", err)
		return
	}

	if rows, _ := result.RowsAffected(); rows > 0 {
		log.Printf("[Metrics] Cleaned up %d old records", rows)
	}

	// VACUUM 释放空间（低峰期执行）
	if _, err := s.db.Exec("VACUUM"); err != nil {
		log.Printf("[Metrics] Vacuum failed: %v", err)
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

// SetRetention 设置数据保留时间
func (s *Store) SetRetention(d time.Duration) {
	s.retention = d
}
