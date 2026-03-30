// internal/server/server.go - HTTP 服务器处理模块
//
// 该模块是网关的核心 HTTP 处理层，负责：
// 1. 路由 HTTP 请求到对应的处理器
// 2. 解析和验证请求
// 3. 调用路由器做决策
// 4. 代理请求到目标模型
// 5. 处理流式和非流式响应
// 6. 错误处理和响应格式化

package server

import (
	"bufio"         // 缓冲读写（用于流式传输）
	"bytes"         // 字节缓冲区
	"context"       // 上下文
	"encoding/json" // JSON 处理
	"fmt"           // 格式化
	"io"            // IO 操作
	"net/http"      // HTTP 相关常量
	"time"          // 时间

	"github.com/valyala/fasthttp" // 高性能 HTTP 框架

	"myrouter/internal/config"  // 配置
	"myrouter/internal/logger"  // 日志模块
	"myrouter/internal/metrics" // 指标模块
	"myrouter/internal/proxy"   // 代理客户端
	"myrouter/internal/router"  // 路由器
	"myrouter/pkg/models"       // 数据模型
)

// ExternalModelName 对外暴露的模型名称
// 客户端应该使用这个名称发送请求，网关内部决定路由到哪个实际模型
const ExternalModelName = "my-model"

// Server HTTP 服务器结构体
type Server struct {
	// config 全局配置引用
	config *config.Config

	// router 路由决策器
	router *router.Router

	// proxyClient HTTP 代理客户端
	proxyClient *proxy.Client

	// version 服务器版本号
	version string

	// collector 指标采集器
	collector *metrics.Collector
}

// New 创建新的服务器实例
//
// 参数:
//   - cfg: 全局配置对象
//   - collector: 指标采集器（可为nil，表示不采集）
//
// 返回:
//   - *Server: 初始化好的服务器实例
func New(cfg *config.Config, collector *metrics.Collector) *Server {
	return &Server{
		config:      cfg,
		router:      router.New(cfg),
		proxyClient: proxy.NewClient(),
		version:     "v0.1.0-phase1",
		collector:   collector,
	}
}

// Handler 返回 fasthttp 请求处理器
//
// 这是处理所有 HTTP 请求的入口点，根据路径和方法分发到对应的处理器：
//   - GET  /health              -> handleHealth
//   - POST /v1/chat/completions -> handleChatCompletions
//   - GET  /v1/models           -> handleModels
//   - 其他                      -> handleNotFound
//
// 参数:
//   - ctx: fasthttp 请求上下文
func (s *Server) Handler(ctx *fasthttp.RequestCtx) {
	// 获取请求路径和方法
	path := string(ctx.Path())
	method := string(ctx.Method())

	// 路由分发
	switch {
	// 健康检查端点
	case path == "/health" && method == "GET":
		s.handleHealth(ctx)

	// OpenAI 兼容的聊天补全端点（核心功能）
	case path == "/v1/chat/completions" && method == "POST":
		s.handleChatCompletions(ctx)

	// 模型列表端点
	case path == "/v1/models" && method == "GET":
		s.handleModels(ctx)

	// 未匹配的端点
	default:
		s.handleNotFound(ctx)
	}
}

// handleHealth 健康检查处理器
//
// 返回服务器状态信息，用于负载均衡和健康监控：
//   - status:    "healthy" 表示正常
//   - version:   服务器版本
//   - timestamp: 当前 UTC 时间
func (s *Server) handleHealth(ctx *fasthttp.RequestCtx) {
	resp := models.HealthResponse{
		Status:    "healthy",
		Version:   s.version,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}

	// 设置响应头
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(fasthttp.StatusOK)

	// 序列化并返回
	data, err := json.Marshal(resp)
	if err != nil {
		logger.Error("Failed to marshal health response: %v", err)
		ctx.SetStatusCode(fasthttp.StatusInternalServerError)
		ctx.WriteString(`{"error":"internal server error"}`)
		return
	}
	ctx.Write(data)
}

// handleChatCompletions 聊天补全处理器（核心接口）
//
// 处理流程:
// 1. 解析请求体
// 2. 验证必需字段
// 3. 构建路由上下文
// 4. 执行路由决策
// 5. 代理请求到目标模型
// 6. 处理响应（流式或非流式）
func (s *Server) handleChatCompletions(ctx *fasthttp.RequestCtx) {
	startTime := time.Now()
	requestID := fmt.Sprintf("%d", ctx.ID())

	// ========== 步骤 1: 解析请求 ==========
	var req models.ChatCompletionRequest
	if err := json.Unmarshal(ctx.PostBody(), &req); err != nil {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error",
			"Failed to parse request body: "+err.Error(), "")
		return
	}

	// 记录客户端到网关的请求日志
	logger.LogRequest(requestID, "client_to_gateway", "POST", "/v1/chat/completions", req.Model, req)

	// ========== 步骤 2: 验证请求 ==========
	// messages 是必需字段，不能为空
	if len(req.Messages) == 0 {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error",
			"messages is required and cannot be empty", "messages")
		return
	}

	// 验证 model 字段必须是 ExternalModelName
	if req.Model != ExternalModelName {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error",
			fmt.Sprintf("Invalid model '%s'. Only '%s' is supported.", req.Model, ExternalModelName), "model")
		return
	}

	// ========== 步骤 2.5: 强制非流式策略 ==========
	// 当请求包含 tools 时，强制使用非流式模式以确保完整的 tool_calls 返回
	// 原因：OpenClaw 的流式解析器无法正确处理 tool_calls 的 delta 分片拼接
	originalStream := req.Stream
	if len(req.Tools) > 0 && req.Stream {
		logger.Info("[Request %s] Force disabling stream mode due to tool_calls presence", requestID)
		req.Stream = false
	}

	// ========== 步骤 3: 构建路由上下文 ==========
	routerCtx := router.Context{
		// 使用 fasthttp 请求 ID 作为追踪标识
		RequestID: fmt.Sprintf("%d", ctx.ID()),

		// 从 X-Force-Model 头获取强制模型
		ForceModel: router.ParseForceModel(string(ctx.Request.Header.Peek("X-Force-Model"))),

		// 从 X-Return-Routing 头判断是否返回路由信息
		ReturnRouting: router.ShouldReturnRouting(string(ctx.Request.Header.Peek("X-Return-Routing"))),

		// 保存原始请求引用
		OriginalRequest: &req,
	}

	// ========== 步骤 4: 路由决策 ==========
	decision, err := s.router.MakeDecision(routerCtx)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusBadRequest, "invalid_request_error", err.Error(), "")
		return
	}

	// 记录路由决策日志
	logger.Info("[Request %s] Selected model: %s, reason: %s",
		routerCtx.RequestID, decision.SelectedModel, decision.Reason)

	// 记录网关到模型的请求日志
	logger.LogRequest(requestID, "gateway_to_model", "POST", decision.TargetConfig.APIBase, decision.TargetConfig.Name, req)

	// ========== 步骤 5: 代理请求 ==========
	resp, err := s.proxyClient.ProxyRequest(&req, decision.TargetConfig, req.Stream)
	if err != nil {
		logger.Error("[Request %s] Failed to proxy request: %v", requestID, err)
		s.sendError(ctx, fasthttp.StatusServiceUnavailable, "model_not_available",
			"Failed to connect to model: "+err.Error(), "")
		return
	}
	// 注意：对于 stream 请求，resp.Body 由 handleStreamResponse 内部关闭
	// 对于非 stream 请求，在各个 handler 中关闭
	logger.Info("[Request %s] ProxyRequest succeeded, status: %d, content-length: %d", requestID, resp.StatusCode, resp.ContentLength)

	duration := time.Since(startTime).Milliseconds()

	// 记录指标
	if s.collector != nil {
		inputTokens := 0
		outputTokens := 0
		// 对于非流式响应，尝试读取token数
		// 流式响应的token数在stream结束时通过其他方式收集
		if !req.Stream && resp.StatusCode == http.StatusOK {
			// 尝试从响应中读取token数
			var respBody map[string]interface{}
			if body, err := io.ReadAll(resp.Body); err == nil {
				json.Unmarshal(body, &respBody)
				if usage, ok := respBody["usage"].(map[string]interface{}); ok {
					if p, ok := usage["prompt_tokens"].(float64); ok {
						inputTokens = int(p)
					}
					if c, ok := usage["completion_tokens"].(float64); ok {
						outputTokens = int(c)
					}
				}
				// 重置Body以便后续读取
				resp.Body = io.NopCloser(bytes.NewReader(body))
			}
		}

		s.collector.RecordRequest(context.Background(), &metrics.RecordRequestInput{
			ModelType:     decision.SelectedModel,
			TargetModel:   decision.TargetConfig.Name,
			Complexity:    decision.ComplexityScore,
			Duration:      time.Duration(duration) * time.Millisecond,
			TTFB:          0, // TTFB需要更精细的测量
			InputTokens:   inputTokens,
			OutputTokens:  outputTokens,
			IsStream:      req.Stream,
			IsToolCall:    len(req.Tools) > 0,
			ToolCount:     len(req.Tools),
			MessageLength: func() int {
				if len(req.Messages) > 0 {
					if content, ok := req.Messages[len(req.Messages)-1].Content.(string); ok {
						return len(content)
					}
				}
				return 0
			}(),
			StatusCode:    resp.StatusCode,
			Error:         "",
			ClientIP:      ctx.RemoteIP().String(),
			UserAgent:     string(ctx.UserAgent()),
		})
	}

	// 记录模型到网关的响应日志（流式响应标记，非流式在 handleNonStreamResponse 中补充）
	if req.Stream {
		logger.LogResponse(requestID, "model_to_gateway", resp.StatusCode, map[string]interface{}{"stream": true}, duration)
	}

	// ========== 步骤 6: 处理响应 ==========
	if req.Stream {
		s.handleStreamResponse(ctx, resp, decision, routerCtx.ReturnRouting, requestID, startTime)
	} else {
		// 如果原始请求是流式但被强制改为非流式（tools 场景），需要将 JSON 包装为 SSE 格式
		if originalStream {
			s.handleForcedNonStreamAsSSE(ctx, resp, decision, routerCtx.ReturnRouting, requestID, startTime)
		} else {
			s.handleNonStreamResponse(ctx, resp, decision, routerCtx.ReturnRouting, requestID, startTime)
		}
	}
}

// handleStreamResponse 处理流式响应（SSE）
//
// 使用 SetBodyStreamWriter 实现真正的流式传输。
// 如果请求了路由信息，会在首包中注入。
// 注意：响应中的 model 字段会被替换为 ExternalModelName。
func (s *Server) handleStreamResponse(ctx *fasthttp.RequestCtx, resp *http.Response,
	decision *router.Decision, returnRouting bool, requestID string, startTime time.Time) {

	// 检查上游响应状态码
	if resp.StatusCode != http.StatusOK {
		logger.Error("[Request %s] Upstream returned non-200 status: %d", requestID, resp.StatusCode)
		ctx.SetStatusCode(fasthttp.StatusOK) // SSE 仍然返回 200
		ctx.SetContentType("text/event-stream; charset=utf-8")
		fmt.Fprintf(ctx, "event: error\ndata: {\"message\": \"upstream returned status %d\"}\n\n", resp.StatusCode)
		return
	}

	// ========== 设置 SSE 响应头 ==========
	ctx.SetContentType("text/event-stream; charset=utf-8")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.SetStatusCode(fasthttp.StatusOK)

	// 注意：不要在 handler 中关闭 resp.Body，让 stream writer 关闭它
	// ========== 使用 BodyStreamWriter 进行流式传输 ==========
	ctx.SetBodyStreamWriter(func(w *bufio.Writer) {
		// 确保在 stream writer 完成时关闭 resp.Body
		defer resp.Body.Close()

		// 注入路由信息（可选）
		if returnRouting {
			routingInfo := models.RoutingInfo{
				SelectedModel:   decision.SelectedModel,
				ComplexityScore: decision.ComplexityScore,
				Reason:          decision.Reason,
				Bypassed:        decision.Bypassed,
			}
			infoData, _ := json.Marshal(routingInfo)
			fmt.Fprintf(w, "event: routing_info\ndata: %s\n\n", infoData)
			w.Flush()
		}

		// 直接转发 SSE 流
		reader := bufio.NewReader(resp.Body)
		writer := bufio.NewWriter(w)
		
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				if err == io.EOF {
					// 流结束，发送 [DONE]
					writer.WriteString("data: [DONE]\n\n")
					writer.Flush()
					break
				}
				// 连接关闭，静默处理
				logger.Error("Stream read error: %v", err)
				break
			}
			
			// 替换 model 字段
			trimmed := bytes.TrimRight(line, "\r\n")
			if bytes.HasPrefix(trimmed, []byte("data:")) {
				content := bytes.TrimSpace(trimmed[5:])
				if !bytes.Equal(content, []byte("[DONE]")) {
					// 替换 model 字段
					line = bytes.Replace(line, []byte(`"model":""`), []byte(`"model":"`+ExternalModelName+`"`), -1)
					line = bytes.Replace(line, []byte(`"model": ""`), []byte(`"model": "`+ExternalModelName+`"`), -1)
				}
			}
			
			writer.Write(line)
			writer.Flush()
			w.Flush()
		}

		// 记录网关到客户端的响应日志
		duration := time.Since(startTime).Milliseconds()
		logger.LogResponse(requestID, "gateway_to_client", fasthttp.StatusOK, map[string]interface{}{"stream": true}, duration)
	})
}

// streamWriter 包装 bufio.Writer 为 http.ResponseWriter
type streamWriter struct {
	writer *bufio.Writer
	header http.Header
}

func (w *streamWriter) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *streamWriter) Write(p []byte) (int, error) {
	return w.writer.Write(p)
}

func (w *streamWriter) WriteHeader(statusCode int) {
	// 忽略，头已经在 SetBodyStreamWriter 外设置
}

// Flush 实现 http.Flusher 接口
func (w *streamWriter) Flush() {
	w.writer.Flush()
}

// handleNonStreamResponse 处理非流式响应
//
// 读取完整响应体，进行转换后返回给客户端。
// 可选注入路由信息到响应中。
// 注意：响应中的 model 字段会被替换为 ExternalModelName，隐藏内部模型。
func (s *Server) handleNonStreamResponse(ctx *fasthttp.RequestCtx, resp *http.Response,
	decision *router.Decision, returnRouting bool, requestID string, startTime time.Time) {

	// 确保关闭响应体
	defer resp.Body.Close()

	// ========== 读取响应体 ==========
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusServiceUnavailable, "gateway_error",
			"Failed to read response: "+err.Error(), "")
		return
	}

	duration := time.Since(startTime).Milliseconds()

	// ========== 记录模型到网关的响应日志（补充 body）==========
	var rawRespBody map[string]interface{}
	if err := json.Unmarshal(body, &rawRespBody); err == nil {
		logger.LogResponse(requestID, "model_to_gateway", resp.StatusCode, rawRespBody, duration)
	} else {
		logger.LogResponse(requestID, "model_to_gateway", resp.StatusCode, map[string]interface{}{"raw": string(body)}, duration)
	}

	// ========== 转换响应（替换 model 字段）==========
	transformed := s.transformResponse(body, decision, returnRouting)

	// ========== 复制响应头（仅白名单）==========
	// 只复制特定的安全头部，避免转发敏感或不必要的头部
	whitelist := []string{"Content-Type", "X-Request-ID"}
	for _, key := range whitelist {
		if value := resp.Header.Get(key); value != "" {
			ctx.Response.Header.Set(key, value)
		}
	}

	// ========== 返回响应 ==========
	ctx.SetContentType("application/json")
	ctx.SetStatusCode(resp.StatusCode)
	ctx.Write(transformed)

	// 记录网关到客户端的响应日志
	duration = time.Since(startTime).Milliseconds()
	var respBody map[string]interface{}
	json.Unmarshal(transformed, &respBody)
	logger.LogResponse(requestID, "gateway_to_client", resp.StatusCode, respBody, duration)
}

// transformResponse 转换响应，替换 model 字段并可选注入路由信息
func (s *Server) transformResponse(data []byte, decision *router.Decision, returnRouting bool) []byte {
	var resp map[string]interface{}
	if err := json.Unmarshal(data, &resp); err != nil {
		// 解析失败，原样返回
		return data
	}

	// 将 model 字段替换为 ExternalModelName，隐藏内部模型
	resp["model"] = ExternalModelName

	// 可选：注入路由信息
	if returnRouting {
		routingInfo := map[string]interface{}{
			"selected_model":   decision.SelectedModel,
			"complexity_score": decision.ComplexityScore,
			"reason":           decision.Reason,
			"bypassed":         decision.Bypassed,
		}
		resp["routing_info"] = routingInfo
	}

	result, _ := json.Marshal(resp)
	return result
}

// handleModels 模型列表处理器
//
// 只对外暴露 ExternalModelName，隐藏内部路由细节。
// 返回格式兼容 OpenAI API：
// {
//   "object": "list",
//   "data": [
//     {"id": "my-model", "object": "model", ...}
//   ]
// }
func (s *Server) handleModels(ctx *fasthttp.RequestCtx) {
	// 只对外暴露 my-model，隐藏内部 fast/small/big 模型
	data := []map[string]interface{}{
		{
			"id":       ExternalModelName,
			"object":   "model",
			"created":  1704067200,
			"owned_by": "myrouter",
		},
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

// handleNotFound 404 处理器
//
// 处理未匹配的路由
func (s *Server) handleNotFound(ctx *fasthttp.RequestCtx) {
	s.sendError(ctx, fasthttp.StatusNotFound, "not_found",
		fmt.Sprintf("The requested endpoint %s was not found", ctx.Path()), "")
}

// sendError 发送错误响应
//
// 参数:
//   - ctx:        请求上下文
//   - statusCode: HTTP 状态码
//   - errType:    错误类型（如 "invalid_request_error"）
//   - message:    错误消息
//   - code:       错误代码（可选）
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

	data, err := json.Marshal(errResp)
	if err != nil {
		logger.Error("Failed to marshal error response: %v", err)
		ctx.WriteString(`{"error":{"message":"internal server error","type":"internal_error"}}`)
		return
	}
	ctx.Write(data)
}

// convertToStreamFormat 将非流式响应转换为流式格式
//
// 非流式格式: {"choices":[{"message":{"content":"...","tool_calls":[...]}}]}
// 流式格式:   {"choices":[{"delta":{"content":"...","tool_calls":[...]}}]}
func (s *Server) convertToStreamFormat(resp map[string]interface{}, decision *router.Decision, returnRouting bool) map[string]interface{} {
	result := make(map[string]interface{})

	// 复制基本字段
	if id, ok := resp["id"]; ok {
		result["id"] = id
	}
	if created, ok := resp["created"]; ok {
		result["created"] = created
	}
	if model, ok := resp["model"]; ok {
		result["model"] = model
	} else {
		result["model"] = ExternalModelName
	}
	if object, ok := resp["object"]; ok {
		result["object"] = object
	}

	// 转换 choices
	if choices, ok := resp["choices"].([]interface{}); ok && len(choices) > 0 {
		newChoices := make([]interface{}, 0, len(choices))
		for _, choice := range choices {
			if choiceMap, ok := choice.(map[string]interface{}); ok {
				newChoice := make(map[string]interface{})

				// 复制 index
				if index, ok := choiceMap["index"]; ok {
					newChoice["index"] = index
				}

				// 复制 finish_reason
				if finishReason, ok := choiceMap["finish_reason"]; ok {
					newChoice["finish_reason"] = finishReason
				}

				// 将 message 转换为 delta
				if message, ok := choiceMap["message"].(map[string]interface{}); ok {
					delta := make(map[string]interface{})
					if role, ok := message["role"]; ok {
						delta["role"] = role
					}
					if content, ok := message["content"]; ok {
						delta["content"] = content
					}
					if toolCalls, ok := message["tool_calls"]; ok {
						delta["tool_calls"] = toolCalls
					}
					newChoice["delta"] = delta
				}

				newChoices = append(newChoices, newChoice)
			}
		}
		result["choices"] = newChoices
	}

	// 可选：注入路由信息
	if returnRouting {
		routingInfo := map[string]interface{}{
			"selected_model":   decision.SelectedModel,
			"complexity_score": decision.ComplexityScore,
			"reason":           decision.Reason,
			"bypassed":         decision.Bypassed,
		}
		result["routing_info"] = routingInfo
	}

	return result
}

// handleForcedNonStreamAsSSE 将非流式响应转换为 SSE 格式返回
//
// 当原始请求是流式但被强制改为非流式时（tools 场景），需要将 JSON 响应
// 包装成 SSE 格式以保持协议一致性，避免客户端解析错误。
func (s *Server) handleForcedNonStreamAsSSE(ctx *fasthttp.RequestCtx, resp *http.Response,
	decision *router.Decision, returnRouting bool, requestID string, startTime time.Time) {

	// 确保关闭响应体
	defer resp.Body.Close()

	// ========== 读取响应体 ==========
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		s.sendError(ctx, fasthttp.StatusServiceUnavailable, "gateway_error",
			"Failed to read response: "+err.Error(), "")
		return
	}

	duration := time.Since(startTime).Milliseconds()

	// ========== 记录模型到网关的响应日志 ==========
	var rawRespBody map[string]interface{}
	if err := json.Unmarshal(body, &rawRespBody); err == nil {
		logger.LogResponse(requestID, "model_to_gateway", resp.StatusCode, rawRespBody, duration)
	} else {
		logger.LogResponse(requestID, "model_to_gateway", resp.StatusCode, map[string]interface{}{"raw": string(body)}, duration)
	}

	// ========== 转换响应为流式格式 ==========
	// 非流式响应使用 "message" 字段，流式格式使用 "delta" 字段
	streamResp := s.convertToStreamFormat(rawRespBody, decision, returnRouting)
	streamData, _ := json.Marshal(streamResp)

	// ========== 设置 SSE 响应头 ==========
	ctx.SetContentType("text/event-stream; charset=utf-8")
	ctx.Response.Header.Set("Cache-Control", "no-cache")
	ctx.Response.Header.Set("Connection", "keep-alive")
	ctx.SetStatusCode(fasthttp.StatusOK)

	// ========== 包装为 SSE 格式 ==========
	// 将流式格式响应包装成 SSE 格式：data: {...}
	fmt.Fprintf(ctx, "data: %s\n\n", streamData)
	fmt.Fprint(ctx, "data: [DONE]\n\n")

	// 记录网关到客户端的响应日志
	duration = time.Since(startTime).Milliseconds()
	logger.LogResponse(requestID, "gateway_to_client", fasthttp.StatusOK, map[string]interface{}{"stream": true, "forced": true}, duration)
}
