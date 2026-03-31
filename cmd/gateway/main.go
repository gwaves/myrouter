// cmd/gateway/main.go - 网关服务入口点
//
// 该文件是整个 Model Router Gateway 应用程序的入口，负责：
// 1. 解析命令行参数
// 2. 加载配置文件
// 3. 创建并启动 HTTP 服务器
// 4. 处理优雅关闭（Graceful Shutdown）
//
// 使用方法:
//   ./gateway -config=config.yaml -port=8080 -host=0.0.0.0
//
// 支持的信号:
//   - SIGINT  (Ctrl+C)
//   - SIGTERM (系统终止信号)

package main

import (
	"flag"      // 命令行参数解析
	"fmt"       // 格式化输出
	"log"       // 标准日志输出（仅用于启动前）
	"os"        // 操作系统功能
	"os/signal" // 信号处理
	"syscall"   // 系统调用常量
	"time"      // 时间处理

	"github.com/valyala/fasthttp" // 高性能 HTTP 服务器库

	"myrouter/internal/config" // 配置管理模块
	"myrouter/internal/dashboard" // Dashboard模块
	"myrouter/internal/logger" // 日志模块
	"myrouter/internal/metrics" // 指标模块
	"myrouter/internal/server" // HTTP 服务器模块
)

// 命令行参数定义
// 使用 flag 包定义可在运行时指定的参数
var (
	// configPath 配置文件路径
	// 默认值: "config.yaml"
	// 说明: 指定 YAML 格式的配置文件位置
	configPath = flag.String("config", "config.yaml", "Path to config file")

	// port 服务器监听端口
	// 默认值: 8080
	// 说明: HTTP 服务器绑定的端口号
	port = flag.Int("port", 8080, "Server port")

	// host 服务器监听地址
	// 默认值: "0.0.0.0" (监听所有网络接口)
	// 说明: 可以设置为 "127.0.0.1" 仅允许本地访问
	host = flag.String("host", "0.0.0.0", "Server host")
)

// main 函数 - 应用程序入口点
//
// 执行流程:
// 1. 解析命令行参数
// 2. 加载并验证配置
// 3. 创建服务器实例
// 4. 配置 fasthttp 服务器
// 5. 设置信号监听
// 6. 启动服务器
// 7. 等待关闭信号
// 8. 优雅关闭服务器
func main() {
	// 解析命令行参数
	// 必须在任何参数访问之前调用
	flag.Parse()

	// ========== 阶段 1: 加载配置 ==========
	log.Printf("Loading config from %s", *configPath)

	// 调用 config 包的 Load 函数读取配置文件
	// 支持环境变量替换（${VAR} 或 ${VAR:default} 格式）
	cfg, err := config.Load(*configPath)
	if err != nil {
		// 配置加载失败是致命错误，记录日志并退出
		log.Fatalf("Failed to load config: %v", err)
	}

	// ========== 阶段 1.5: 初始化日志模块 ==========
	if err := logger.Init(&cfg.Logging); err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}
	defer logger.Close()

	// 输出配置摘要信息（注意：API Key 会被脱敏）
	logger.Info("Config loaded successfully from %s", *configPath)
	logger.Info("Router: bypass=%v, default=%s, threshold=%d",
		cfg.Router.BypassFastModel, cfg.Router.DefaultModel, cfg.Router.ComplexityThreshold)
	logger.Info("Models: Fast=%s, Small=%s, Big=%s",
		cfg.Models.Fast.Name, cfg.Models.Small.Name, cfg.Models.Big.Name)

	// ========== 阶段 2: 创建服务器 ==========
	// 创建指标存储和采集器
	var metricsStore *metrics.Store
	var collector *metrics.Collector
	if cfg.Observability.Enabled {
		// 使用 SQLite 持久化，默认路径为数据目录
		dbPath := cfg.Observability.DBPath
		if dbPath == "" {
			dbPath = "data/metrics.db"
		}
		// 确保目录存在
		if err := os.MkdirAll("data", 0755); err != nil {
			logger.Error("Failed to create data dir: %v", err)
		}
		metricsStore = metrics.NewStore(dbPath)
		
		// 设置保留时间
		if cfg.Observability.Retention != "" {
			if d, err := time.ParseDuration(cfg.Observability.Retention); err == nil {
				metricsStore.SetRetention(d)
			}
		}
		
		collector = metrics.NewCollector(metricsStore)
	}

	// 使用加载的配置创建服务器实例
	srv := server.New(cfg, collector)

	// ========== 阶段 2.5: 启动 Dashboard ==========
	var dashboardSrv *dashboard.Server
	if cfg.Observability.Enabled && metricsStore != nil {
		dashboardSrv = dashboard.NewServer(metricsStore, cfg, cfg.Observability.DashboardAddr)
		go func() {
			logger.Info("Starting Dashboard on %s", cfg.Observability.DashboardAddr)
			if err := dashboardSrv.Start(); err != nil {
				logger.Error("Dashboard error: %v", err)
			}
		}()
	}

	// ========== 阶段 3: 配置 HTTP 服务器 ==========
	// 使用 fasthttp 创建高性能 HTTP 服务器
	fastServer := &fasthttp.Server{
		// Handler: 请求处理器，由 server 包提供
		Handler: srv.Handler,

		// ReadTimeout: 读取请求的超时时间
		// 设置为 0 表示不限制，由请求级别的 timeout 控制
		ReadTimeout: 0,

		// WriteTimeout: 写入响应的超时时间
		// 设置为 0 表示不限制，流式响应需要长时间连接
		WriteTimeout: 0,

		// MaxRequestBodySize: 最大请求体大小
		// 设置为 10MB，防止过大的请求耗尽内存
		MaxRequestBodySize: 10 * 1024 * 1024, // 10MB

		// Concurrency: 最大并发连接数
		// 设置为 10000，支持高并发场景
		Concurrency: 10000,
	}

	// ========== 阶段 4: 设置优雅关闭 ==========
	// 创建信号通道，用于接收操作系统信号
	// 缓冲区大小为 1，防止信号丢失
	sigChan := make(chan os.Signal, 1)

	// 通知系统我们希望接收以下信号:
	// - SIGINT:  用户按下 Ctrl+C
	// - SIGTERM: 系统请求终止进程（如 Docker stop）
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// ========== 阶段 5: 启动服务器 ==========
	// 构建监听地址（如 "0.0.0.0:8080"）
	addr := fmt.Sprintf("%s:%d", *host, *port)

	// 输出启动信息
	logger.Info("Starting Model Router Gateway on %s", addr)
	logger.Info("Endpoints:")
	logger.Info("  - POST /v1/chat/completions") // OpenAI 兼容的聊天补全接口
	logger.Info("  - GET  /v1/models")           // 获取可用模型列表
	logger.Info("  - GET  /health")              // 健康检查接口

	// 在后台 goroutine 中启动服务器
	// 这样主 goroutine 可以继续执行，监听关闭信号
	go func() {
		// ListenAndServe 会阻塞，直到服务器关闭或出错
		if err := fastServer.ListenAndServe(addr); err != nil {
			// 服务器错误是致命的（如端口被占用）
			logger.Error("Server error: %v", err)
			os.Exit(1)
		}
	}()

	// ========== 阶段 6: 等待关闭信号 ==========
	// 阻塞等待信号通道
	// 接收到信号后，开始关闭流程
	<-sigChan
	logger.Info("Shutting down server...")

	// ========== 阶段 7: 优雅关闭 ==========
	// Shutdown 会:
	// 1. 停止接受新连接
	// 2. 等待现有连接处理完成（或超时）
	// 3. 关闭所有资源
	if err := fastServer.Shutdown(); err != nil {
		logger.Error("Shutdown error: %v", err)
	}

	logger.Info("Server stopped")
}
