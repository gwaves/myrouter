// pkg/models/response.go - 响应数据结构定义
//
// 该文件定义了 OpenAI 兼容的聊天完成 API 的响应格式。
// 包括流式和非流式响应，以及错误响应格式。

package models

// ChatCompletionResponse 非流式响应
//
// 当 stream=false 时返回的完整响应。
//
// 使用示例:
//   {
//     "id": "chatcmpl-xxx",
//     "object": "chat.completion",
//     "created": 1677652288,
//     "model": "gpt-4",
//     "choices": [{
//       "index": 0,
//       "message": {"role": "assistant", "content": "Hello!"},
//       "finish_reason": "stop"
//     }],
//     "usage": {
//       "prompt_tokens": 9,
//       "completion_tokens": 5,
//       "total_tokens": 14
//     }
//   }
type ChatCompletionResponse struct {
	// ID 响应唯一标识
	ID string `json:"id"`

	// Object 对象类型
	// 固定值: "chat.completion"
	Object string `json:"object"`

	// Created 创建时间戳（Unix 时间）
	Created int64 `json:"created"`

	// Model 实际使用的模型名称
	Model string `json:"model"`

	// Choices 生成结果列表
	// 通常包含一个结果，除非设置了 n > 1
	Choices []ChatCompletionChoice `json:"choices"`

	// Usage Token 使用统计
	Usage *Usage `json:"usage,omitempty"`

	// SystemFingerprint 系统指纹
	// 标识模型运行的后端配置
	SystemFingerprint string `json:"system_fingerprint,omitempty"`
}

// ChatCompletionChoice 非流式选择结果
//
// 包含单次生成的完整消息。
type ChatCompletionChoice struct {
	// Index 结果序号
	// 当 n > 1 时用于区分不同结果
	Index int `json:"index"`

	// Message 生成的消息
	Message ChatMessage `json:"message"`

	// FinishReason 生成停止原因
	// "stop": 遇到停止序列或自然结束
	// "length": 达到 max_tokens 限制
	// "tool_calls": 调用了工具
	// "content_filter": 内容被过滤
	FinishReason *string `json:"finish_reason,omitempty"`

	// LogProbs 词元的对数概率（可选）
	LogProbs interface{} `json:"logprobs,omitempty"`
}

// ChatCompletionStreamResponse 流式响应块
//
// 当 stream=true 时，通过 SSE 发送的每个数据块。
// 最后一个块之后会发送 data: [DONE]。
//
// 使用示例:
//   data: {"id":"...","object":"chat.completion.chunk","choices":[{"delta":{"content":"Hello"}}]}
//   data: {"id":"...","object":"chat.completion.chunk","choices":[{"delta":{"content":"!"}}]}
//   data: [DONE]
type ChatCompletionStreamResponse struct {
	// ID 响应唯一标识
	ID string `json:"id"`

	// Object 对象类型
	// 固定值: "chat.completion.chunk"
	Object string `json:"object"`

	// Created 创建时间戳
	Created int64 `json:"created"`

	// Model 实际使用的模型名称
	Model string `json:"model"`

	// Choices 增量内容列表
	Choices []ChatCompletionStreamChoice `json:"choices"`

	// Usage Token 使用统计（通常只在最后一块）
	Usage *Usage `json:"usage,omitempty"`

	// SystemFingerprint 系统指纹
	SystemFingerprint string `json:"system_fingerprint,omitempty"`
}

// ChatCompletionStreamChoice 流式选择结果
//
// 包含消息增量（delta），而非完整消息。
type ChatCompletionStreamChoice struct {
	// Index 结果序号
	Index int `json:"index"`

	// Delta 消息增量
	// 可能只包含 role、content、reasoning_content 等字段的子集
	Delta ChatMessageDelta `json:"delta"`

	// FinishReason 生成停止原因
	FinishReason *string `json:"finish_reason,omitempty"`

	// LogProbs 对数概率
	LogProbs interface{} `json:"logprobs,omitempty"`
}

// ChatMessageDelta 流式消息增量
//
// 与 ChatMessage 不同，Delta 只包含变化的部分。
// 第一个 delta 通常只包含 role，后续 delta 包含 content 片段。
//
// 示例序列:
//   {"role": "assistant"}
//   {"content": "Hello"}
//   {"content": " world"}
//   {"content": "!"}
type ChatMessageDelta struct {
	// Role 消息角色（通常只在第一个 delta）
	Role string `json:"role,omitempty"`

	// Content 内容片段
	Content string `json:"content,omitempty"`

	// ReasoningContent 推理内容（DeepSeek 等模型）
	// 使用 omitempty，空字符串时不序列化
	ReasoningContent string `json:"reasoning_content,omitempty"`

	// ToolCalls 工具调用增量
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
}

// Usage Token 使用统计
//
// 记录请求和响应的 token 数量。
type Usage struct {
	// PromptTokens 输入 token 数量
	PromptTokens int `json:"prompt_tokens"`

	// CompletionTokens 生成 token 数量
	CompletionTokens int `json:"completion_tokens"`

	// TotalTokens 总 token 数量
	TotalTokens int `json:"total_tokens"`

	// PromptTokensDetails 输入 token 详情
	PromptTokensDetails *PromptTokensDetails `json:"prompt_tokens_details,omitempty"`

	// CompletionTokensDetails 生成 token 详情
	CompletionTokensDetails *CompletionTokensDetails `json:"completion_tokens_details,omitempty"`
}

// PromptTokensDetails 输入 token 详情
//
// 细粒度的输入 token 统计。
type PromptTokensDetails struct {
	// CachedTokens 缓存命中 token 数
	// 使用缓存可以降低成本和延迟
	CachedTokens int `json:"cached_tokens,omitempty"`
}

// CompletionTokensDetails 生成 token 详情
//
// 细粒度的生成 token 统计。
type CompletionTokensDetails struct {
	// ReasoningTokens 推理 token 数量（DeepSeek 等）
	ReasoningTokens int `json:"reasoning_tokens,omitempty"`

	// AcceptedPredictionTokens 接受的预测 token
	AcceptedPredictionTokens int `json:"accepted_prediction_tokens,omitempty"`

	// RejectedPredictionTokens 拒绝的预测 token
	RejectedPredictionTokens int `json:"rejected_prediction_tokens,omitempty"`
}

// ErrorResponse 错误响应
//
// API 错误的标准格式。
//
// 使用示例:
//   {
//     "error": {
//       "message": "Invalid API key",
//       "type": "authentication_error",
//       "code": "invalid_api_key"
//     }
//   }
type ErrorResponse struct {
	// Error 错误详情
	Error ErrorDetail `json:"error"`
}

// ErrorDetail 错误详情
//
// 包含具体的错误信息。
type ErrorDetail struct {
	// Message 人类可读的错误描述
	Message string `json:"message"`

	// Type 错误类型
	// 如: "invalid_request_error", "authentication_error"
	Type string `json:"type"`

	// Code 错误代码
	// 如: "context_length_exceeded", "rate_limit_exceeded"
	Code string `json:"code"`

	// Param 相关参数（可选）
	// 指出哪个参数导致了错误
	Param *string `json:"param,omitempty"`
}

// HealthResponse 健康检查响应
//
// /health 端点返回的状态信息。
//
// 使用示例:
//   {
//     "status": "healthy",
//     "version": "v0.1.0",
//     "timestamp": "2024-01-01T00:00:00Z"
//   }
type HealthResponse struct {
	// Status 健康状态
	// 值: "healthy" 或 "unhealthy"
	Status string `json:"status"`

	// Version 服务器版本
	Version string `json:"version"`

	// Timestamp 响应时间戳（ISO 8601 格式）
	Timestamp string `json:"timestamp"`
}

// RoutingInfo 路由信息
//
// 当 X-Return-Routing: true 时，响应中包含的路由决策信息。
// 用于调试和监控路由行为。
//
// 使用示例:
//   {
//     "selected_model": "small",
//     "complexity_score": 3,
//     "reason": "Header X-Force-Model=small",
//     "bypassed": true
//   }
type RoutingInfo struct {
	// SelectedModel 选中的模型
	// 可选值: "fast", "small", "big"
	SelectedModel string `json:"selected_model"`

	// ComplexityScore 复杂度评分 (1-10)
	ComplexityScore int `json:"complexity_score"`

	// Reason 路由决策原因
	Reason string `json:"reason"`

	// Bypassed 是否跳过了复杂度分析
	Bypassed bool `json:"bypassed"`
}
