// internal/server/server.go
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/valyala/fasthttp"

	"myrouter/internal/config"
	"myrouter/internal/proxy"
	"myrouter/internal/router"
	"myrouter/pkg/models"
)

// Server HTTP 服务器
type Server struct {
	config      *config.Config
	router      *router.Router
	proxyClient *proxy.Client
	version     string
}

// New 创建服务器
func New(cfg *config.Config) *Server {
	return &Server{
		config:      cfg,
		router:      router.New(cfg),
		proxyClient: proxy.NewClient(),
		version:     "v0.1.0-phase1",
	}
}

// Handler 返回 fasthttp 请求处理器
func (s *Server) Handler(ctx *fasthttp.RequestCtx) {
	path := string(ctx.Path())
	method := string(ctx.Method())

	switch {
	case path == "/health" && method == "GET":
		s.handleHealth(ctx)
	case path == "/v1/chat/completions" && method == "POST":
		s.handleChatCompletions(ctx)
	case path == "/v1/models" && method == "GET":
		s.handleModels(ctx)
	default:
		s.handleNotFound(ctx)
	}
}

// handleHealth 健康检查
func (s *Server) handleHealth(ctx *fasthttp.RequestCtx) {
	resp := models.HealthResponse{
		Status:    "healthy",
		Version:   s.version,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)
	
	data, _ := json.Marshal(resp)
	ctx.Write(data)
}

// handleChatCompletions 聊天补全
func (s *Server) handleChatCompletions(ctx *fasthttp.RequestCtx) {
	// 解析请求
	var req models.ChatCompletionRequest
	if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error", 
			"Failed to parse request body: "+err.Error(), "")
		return
	}

	// 验证必需字段
	if len(req.Messages) == 0 {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error", 
			"messages is required and cannot be empty", "messages")
		return
	}

	// 构建路由上下文
	routerCtx := router.Context{
		RequestID:       fmt.Sprintf("%d", ctx.ID()),
		ForceModel:      router.ParseForceModel(string(ctx.Request.Header.Peek("X-Force-Model"))),
		ReturnRouting:   router.ShouldReturnRouting(string(ctx.Request.Header.Peek("X-Return-Routing"))),
		OriginalRequest: &req,
	}

	// 路由决策
	decision, err := s.router.MakeDecision(routerCtx)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error", err.Error(), "")
		return
	}

	// 日志
	log.Printf("[Request %s] Selected model: %s, reason: %s", 
		routerCtx.RequestID, decision.SelectedModel, decision.Reason)

	// 代理请求
	resp, err := s.proxyClient.ProxyRequest(&req, decision.TargetConfig, req.Stream)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusServiceUnavailable, "model_not_available", 
			"Failed to connect to model: "+err.Error(), "")
		return
	}
	defer resp.Body.Close()

	// 处理响应
	if req.Stream {
		s.handleStreamResponse(ctx, resp, decision, routerCtx.ReturnRouting)
	} else {
		s.handleNonStreamResponse(ctx, resp, decision, routerCtx.ReturnRouting)
	}
}

// handleStreamResponse 处理流式响应
func (s *Server) handleStreamResponse(ctx *fasthttp.RequestCtx, resp *http.Response, 
	decision *router.Decision, returnRouting bool) {
	
	// 设置 SSE 响应头
	ctx.SetContentType("text/event-stream; charset=utf-8")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.SetStatusCode(fasthttp.StatusOK)

	// 可选：在首包中注入路由信息
	if returnRouting {
		routingInfo := models.RoutingInfo{
			SelectedModel:   decision.SelectedModel,
			ComplexityScore: decision.ComplexityScore,
			Reason:          decision.Reason,
			Bypassed:        decision.Bypassed,
		}
		infoData, _ := json.Marshal(routingInfo)
		fmt.Fprintf(ctx, "event: routing_info\ndata: %s\n\n", infoData)
	}

	// 使用 SSE 流处理器
	streamer := proxy.NewSSEStreamer(resp.Body, ctx.Response.BodyWriter())
	if err := streamer.Stream(); err != nil {
		log.Printf("Stream error: %v", err)
		// 只有在不是客户端断开连接的情况下才发送错误事件
		if err != context.Canceled && !strings.Contains(err.Error(), "context canceled") {
			fmt.Fprintf(ctx, "event: error\ndata: {\"message\": \"%s\"}\n\n", err.Error())
		}
	}
}

// handleNonStreamResponse 处理非流式响应
func (s *Server) handleNonStreamResponse(ctx *fasthttp.RequestCtx, resp *http.Response,
	decision *router.Decision, returnRouting bool) {

	// 读取响应体
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusServiceUnavailable, "gateway_error", 
			"Failed to read response: "+err.Error(), "")
		return
	}

	// 转换响应
	transformed, err := proxy.TransformNonStreamResponse(body)
	if err != nil {
		// 转换失败，使用原始响应
		transformed = body
	}

	// 如果需要返回路由信息，注入到响应中
	if returnRouting {
		transformed = injectRoutingInfo(transformed, decision)
	}

	// 复制响应头
	for key, values := range resp.Header {
		for _, value := range values {
			ctx.Response.Header.Set(key, value)
		}
	}

	ctx.SetContentType("application/json")
	ctx.SetStatusCode(resp.StatusCode)
	ctx.Write(transformed)
}

// injectRoutingInfo 注入路由信息到响应
func injectRoutingInfo(data []byte, decision *router.Decision) []byte {
	var resp map[string]interface{}
	if err := json.Unmarshal(data, &resp); err != nil {
		return data
	}

	routingInfo := map[string]interface{}{
		"selected_model":   decision.SelectedModel,
		"complexity_score": decision.ComplexityScore,
		"reason":           decision.Reason,
		"bypassed":         decision.Bypassed,
	}
	resp["routing_info"] = routingInfo

	result, _ := json.Marshal(resp)
	return result
}

// handleModels 模型列表
func (s *Server) handleModels(ctx *fasthttp.RequestCtx) {
	// 返回实际配置的模型列表
	data := []map[string]interface{}{}
	
	if s.config.Models.Fast.APIBase != "" {
		data = append(data, map[string]interface{}{
			"id":        "fast",
			"object":    "model",
			"created":   1704067200,
			"owned_by":  "myrouter",
		})
	}
	if s.config.Models.Small.APIBase != "" {
		data = append(data, map[string]interface{}{
			"id":        "small",
			"object":    "model",
			"created":   1704067200,
			"owned_by":  "myrouter",
		})
	}
	if s.config.Models.Big.APIBase != "" {
		data = append(data, map[string]interface{}{
			"id":        "big",
			"object":    "model",
			"created":   1704067200,
			"owned_by":  "myrouter",
		})
	}

	models := map[string]interface{}{
		"object": "list",
		"data":   data,
	}

	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(fasthttp.StatusOK)
	
	respData, _ := json.Marshal(models)
	ctx.Write(respData)
}

// handleNotFound 404
func (s *Server) handleNotFound(ctx *fasthttp.RequestCtx) {
	s.sendError(ctx, fasthttp.StatusNotFound, "not_found", 
		fmt.Sprintf("The requested endpoint %s was not found", ctx.Path()), "")
}

// sendError 发送错误响应
func (s *Server) sendError(ctx *fasthttp.RequestCtx, statusCode int, errType, message, code string) {
	errResp := models.ErrorResponse{
		Error: models.ErrorDetail{
			Message: message,
			Type:    errType,
			Code:    code,
		},
	}

	ctx.SetContentType("application/json; charset=utf-8")
	ctx.SetStatusCode(statusCode)
	
	data, _ := json.Marshal(errResp)
	ctx.Write(data)
}
