package dashboard

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"time"

	"myrouter/internal/config"
	"myrouter/internal/metrics"
)

// Server Dashboard HTTP Server
type Server struct {
	store  *metrics.Store
	config *config.Config
	server *http.Server
	addr   string
}

// NewServer 创建 Dashboard Server
func NewServer(store *metrics.Store, cfg *config.Config, addr string) *Server {
	s := &Server{
		store:  store,
		config: cfg,
		addr:   addr,
	}

	mux := http.NewServeMux()

	// API 路由
	mux.HandleFunc("/api/v1/snapshot", s.handleSnapshot)
	mux.HandleFunc("/api/v1/metrics/trend", s.handleTrend)
	mux.HandleFunc("/api/v1/requests/recent", s.handleRecentRequests)
	mux.HandleFunc("/api/v1/requests/", s.handleRequestDetail)
	mux.HandleFunc("/api/v1/analytics/models", s.handleModelStats)
	mux.HandleFunc("/api/v1/analytics/routing", s.handleRoutingStats)
	mux.HandleFunc("/api/v1/config/models", s.handleModelConfig)  // 新增
	mux.HandleFunc("/api/v1/health", s.handleHealth)

	// 静态文件 (embed嵌入) - 使用子目录去掉 web/dashboard 前缀
	subFS, err := fs.Sub(webFS, "web/dashboard")
	if err != nil {
		// 如果无法创建子FS，回退到原始方式
		mux.Handle("/", http.FileServer(http.FS(webFS)))
	} else {
		mux.Handle("/", http.FileServer(http.FS(subFS)))
	}

	s.server = &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
	}

	return s
}

// Start 启动服务
func (s *Server) Start() error {
	return s.server.ListenAndServe()
}

// Stop 停止服务
func (s *Server) Stop() error {
	return s.server.Close()
}

// handleSnapshot 实时快照
func (s *Server) handleSnapshot(w http.ResponseWriter, r *http.Request) {
	snapshot := s.store.GetSnapshot()
	respondJSON(w, snapshot)
}

// handleTrend 历史趋势
func (s *Server) handleTrend(w http.ResponseWriter, r *http.Request) {
	rangeParam := r.URL.Query().Get("range")
	if rangeParam == "" {
		rangeParam = "1h"
	}

	// 从 store 获取真实的时序数据
	points := s.store.GetTimeSeries(rangeParam)

	respondJSON(w, map[string]interface{}{
		"range":    rangeParam,
		"interval": "1m",
		"points":   points,
	})
}

// handleRecentRequests 最近请求
func (s *Server) handleRecentRequests(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	limit := 50
	if limitStr != "" {
		if n, err := strconv.Atoi(limitStr); err == nil && n > 0 {
			if n > 500 {
				n = 500
			}
			limit = n
		}
	}

	requests := s.store.GetRecent(limit)

	// 过滤
	modelType := r.URL.Query().Get("model_type")
	if modelType != "" {
		filtered := make([]metrics.RequestMetric, 0)
		for _, req := range requests {
			if req.ModelType == modelType {
				filtered = append(filtered, req)
			}
		}
		requests = filtered
	}

	respondJSON(w, requests)
}

// handleRequestDetail 单请求详情
func (s *Server) handleRequestDetail(w http.ResponseWriter, r *http.Request) {
	// 从路径中提取ID: /api/v1/requests/{id}
	path := strings.TrimPrefix(r.URL.Path, "/api/v1/requests/")
	if path == "" || path == "/" {
		http.Error(w, "missing request id", http.StatusBadRequest)
		return
	}

	req, found := s.store.GetRequestByID(path)
	if !found {
		http.Error(w, "request not found", http.StatusNotFound)
		return
	}

	respondJSON(w, req)
}

// handleModelStats 模型统计
func (s *Server) handleModelStats(w http.ResponseWriter, r *http.Request) {
	stats := s.store.GetModelStats()

	var models []metrics.ModelStats
	for _, v := range stats {
		models = append(models, *v)
	}

	respondJSON(w, map[string]interface{}{
		"models": models,
	})
}

// handleRoutingStats 路由决策分析
func (s *Server) handleRoutingStats(w http.ResponseWriter, r *http.Request) {
	// 简化实现，从store统计数据
	requests := s.store.GetRecent(1000)

	var bigCount, smallCount, bypassCount int64
	var totalComplexity int

	for _, req := range requests {
		if req.ModelType == "big" {
			bigCount++
		} else if req.ModelType == "small" {
			smallCount++
		}
		if req.Complexity == 0 {
			bypassCount++
		}
		totalComplexity += req.Complexity
	}

	avgComplexity := 0.0
	if len(requests) > 0 {
		avgComplexity = float64(totalComplexity) / float64(len(requests))
	}

	respondJSON(w, metrics.RoutingDecisionStats{
		TotalDecisions: int64(len(requests)),
		BigSelected:    bigCount,
		SmallSelected:  smallCount,
		AvgComplexity:  avgComplexity,
		BypassCount:    bypassCount,
	})
}

// handleHealth 健康检查
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, map[string]interface{}{
		"status":    "healthy",
		"version":   "v0.2.0",
		"uptime":    "running",
		"timestamp": time.Now().Format(time.RFC3339),
	})
}

// handleModelConfig 返回配置的模型信息
func (s *Server) handleModelConfig(w http.ResponseWriter, r *http.Request) {
	if s.config == nil {
		respondJSON(w, map[string]interface{}{
			"fast":  map[string]string{"name": "fast", "display": "Fast Model"},
			"small": map[string]string{"name": "small", "display": "Small Model"},
			"big":   map[string]string{"name": "big", "display": "Big Model"},
		})
		return
	}

	respondJSON(w, map[string]interface{}{
		"fast": map[string]string{
			"name":    s.config.Models.Fast.Name,
			"display": "Fast (" + s.config.Models.Fast.Name + ")",
		},
		"small": map[string]string{
			"name":    s.config.Models.Small.Name,
			"display": "Small (" + s.config.Models.Small.Name + ")",
		},
		"big": map[string]string{
			"name":    s.config.Models.Big.Name,
			"display": "Big (" + s.config.Models.Big.Name + ")",
		},
	})
}

// respondJSON 返回JSON响应
func respondJSON(w http.ResponseWriter, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	json.NewEncoder(w).Encode(data)
}
