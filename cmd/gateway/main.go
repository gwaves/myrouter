// cmd/gateway/main.go
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/valyala/fasthttp"

	"myrouter/internal/config"
	"myrouter/internal/server"
)

var (
	configPath = flag.String("config", "config.yaml", "Path to config file")
	port       = flag.Int("port", 8080, "Server port")
	host       = flag.String("host", "0.0.0.0", "Server host")
)

func main() {
	flag.Parse()

	// 加载配置
	log.Printf("Loading config from %s", *configPath)
	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("Failed to load config: %v", err)
	}

	log.Printf("Config loaded successfully")
	log.Printf("Router: bypass=%v, default=%s, threshold=%d", 
		cfg.Router.BypassFastModel, cfg.Router.DefaultModel, cfg.Router.ComplexityThreshold)
	log.Printf("Models: Fast=%s, Small=%s, Big=%s",
		cfg.Models.Fast.Name, cfg.Models.Small.Name, cfg.Models.Big.Name)

	// 创建服务器
	srv := server.New(cfg)

	// 创建 fasthttp 服务器
	fastServer := &fasthttp.Server{
		Handler:            srv.Handler,
		ReadTimeout:        0, // 由请求级别的 timeout 控制
		WriteTimeout:       0,
		MaxRequestBodySize: 10 * 1024 * 1024, // 10MB
		Concurrency:        10000,
	}

	// 设置优雅关闭
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	// 启动服务器
	addr := fmt.Sprintf("%s:%d", *host, *port)
	log.Printf("Starting Model Router Gateway on %s", addr)
	log.Printf("Endpoints:")
	log.Printf("  - POST /v1/chat/completions")
	log.Printf("  - GET  /v1/models")
	log.Printf("  - GET  /health")

	go func() {
		if err := fastServer.ListenAndServe(addr); err != nil {
			log.Fatalf("Server error: %v", err)
		}
	}()

	// 等待信号
	<-sigChan
	log.Println("Shutting down server...")

	if err := fastServer.Shutdown(); err != nil {
		log.Printf("Shutdown error: %v", err)
	}

	log.Println("Server stopped")
}
