// pkg/models/request.go - 请求数据结构定义
//
// 该文件定义了 OpenAI 兼容的聊天完成 API 的请求格式。
// 所有结构体都使用 JSON 标签来确保正确的序列化和反序列化。

package models

// ChatCompletionRequest OpenAI 兼容的聊天完成请求
//
// 这是发送到 /v1/chat/completions 的请求体格式。
// 参考 OpenAI API: https://platform.openai.com/docs/api-reference/chat/create
//
// 使用示例:
//   {
//     "model": "gpt-4",
//     "messages": [{"role": "user", "content": "Hello!"}],
//     "stream": false,
//     "temperature": 0.7
//   }
type ChatCompletionRequest struct {
	// Model 要使用的模型名称
	// 在代理过程中会被替换为实际的目标模型名称
	Model string `json:"model"`

	// Messages 对话消息列表（必需）
	// 必须包含至少一条消息
	Messages []ChatMessage `json:"messages"`

	// Stream 是否使用流式响应
	// true: 使用 SSE 格式流式返回
	// false: 一次性返回完整响应
	Stream bool `json:"stream,omitempty"`

	// Temperature 采样温度 (0-2)
	// 控制输出的随机性
	// 0: 确定性输出，2: 最大随机性
	Temperature *float64 `json:"temperature,omitempty"`

	// MaxTokens 最大生成的 token 数量
	// 用于限制响应长度和控制成本
	MaxTokens *int `json:"max_tokens,omitempty"`

	// TopP 核采样参数 (0-1)
	// 替代 temperature 的另一种采样方式
	// 推荐不要同时设置 temperature 和 top_p
	TopP *float64 `json:"top_p,omitempty"`

	// FrequencyPenalty 频率惩罚 (-2.0 到 2.0)
	// 降低模型重复相同内容的概率
	FrequencyPenalty *float64 `json:"frequency_penalty,omitempty"`

	// PresencePenalty 存在惩罚 (-2.0 到 2.0)
	// 鼓励模型讨论新话题
	PresencePenalty *float64 `json:"presence_penalty,omitempty"`

	// Stop 停止序列
	// 当模型生成这些字符串之一时停止生成
	Stop []string `json:"stop,omitempty"`

	// Tools 可用的工具定义（函数调用）
	// 让模型可以调用外部工具
	Tools []Tool `json:"tools,omitempty"`

	// ToolChoice 工具选择策略
	// "none": 不调用工具
	// "auto": 模型决定是否调用
	// {"type": "function", "function": {"name": "xxx"}}: 强制调用指定工具
	ToolChoice interface{} `json:"tool_choice,omitempty"`

	// User 最终用户标识
	// 用于 OpenAI 的监控和滥用检测
	User string `json:"user,omitempty"`
}

// ChatMessage 聊天消息
//
// 表示对话中的一条消息，支持多种内容格式。
//
// 简单文本示例:
//   {"role": "user", "content": "Hello!"}
//
// 多模态内容示例:
//   {
//     "role": "user",
//     "content": [
//       {"type": "text", "text": "What's in this image?"},
//       {"type": "image_url", "image_url": {"url": "https://..."}}
//     ]
//   }
//
// 工具调用示例:
//   {"role": "assistant", "tool_calls": [{"id": "call_xxx", "type": "function", ...}]}
//
// 工具响应示例:
//   {"role": "tool", "tool_call_id": "call_xxx", "content": "{\"temperature\": 25}"}
type ChatMessage struct {
	// Role 消息角色
	// 可选值: "system", "user", "assistant", "tool"
	Role string `json:"role"`

	// Content 消息内容
	// 类型: string（简单文本）或 []ContentPart（多模态）
	Content interface{} `json:"content"`

	// Name 发送者名称（可选）
	// 用于区分同一角色的不同参与者
	Name string `json:"name,omitempty"`

	// ToolCalls 工具调用列表（仅 assistant 角色）
	// 模型请求调用的工具
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`

	// ToolCallID 工具调用 ID（仅 tool 角色）
	// 对应 assistant 消息中的 tool_calls[].id
	ToolCallID string `json:"tool_call_id,omitempty"`

	// ReasoningContent 推理内容（DeepSeek 等模型）
	// 包含模型的思考过程，非正式回答内容
	ReasoningContent string `json:"reasoning_content,omitempty"`
}

// ContentPart 多模态内容片段
//
// 用于构造包含多种类型内容的消息（文本、图片等）。
//
// 文本片段示例:
//   {"type": "text", "text": "Hello"}
//
// 图片片段示例:
//   {"type": "image_url", "image_url": {"url": "https://example.com/image.png", "detail": "high"}}
type ContentPart struct {
	// Type 内容类型
	// 可选值: "text", "image_url"
	Type string `json:"type"`

	// Text 文本内容（当 Type="text" 时）
	Text string `json:"text,omitempty"`

	// ImageURL 图片 URL（当 Type="image_url" 时）
	ImageURL *ImageURLContent `json:"image_url,omitempty"`
}

// ImageURLContent 图片 URL 内容
//
// 定义图片的位置和显示选项。
type ImageURLContent struct {
	// URL 图片地址
	// 支持 http(s) URL 或 base64 data URL
	URL string `json:"url"`

	// Detail 细节级别（可选）
	// "low": 低分辨率模式，更快更便宜
	// "high": 高分辨率模式，更详细
	// "auto": 根据图片大小自动选择（默认）
	Detail string `json:"detail,omitempty"`
}

// Tool 工具定义
//
// 定义一个可供模型调用的工具。
//
// 使用示例:
//   {
//     "type": "function",
//     "function": {
//       "name": "get_weather",
//       "description": "Get the current weather",
//       "parameters": {
//         "type": "object",
//         "properties": {
//           "location": {"type": "string"}
//         },
//         "required": ["location"]
//       }
//     }
//   }
type Tool struct {
	// Type 工具类型
	// 当前仅支持 "function"
	Type string `json:"type"`

	// Function 函数定义
	Function Function `json:"function"`
}

// Function 函数定义
//
// 描述一个可调用的函数。
type Function struct {
	// Name 函数名称
	// 必须唯一，使用 a-z, A-Z, 0-9, _, -
	Name string `json:"name"`

	// Description 函数描述
	// 帮助模型理解何时使用该函数
	Description string `json:"description"`

	// Parameters 参数模式（JSON Schema）
	// 定义函数接受的参数结构
	Parameters interface{} `json:"parameters"`

	// Arguments 参数值（仅在工具调用时出现）
	// JSON 格式的参数字符串
	Arguments string `json:"arguments,omitempty"`
}

// ToolCall 工具调用
//
// 表示模型请求调用一个工具。
//
// 示例:
//   {
//     "id": "call_abc123",
//     "type": "function",
//     "function": {
//       "name": "get_weather",
//       "arguments": "{\"location\": \"Beijing\"}"
//     }
//   }
type ToolCall struct {
	// ID 工具调用唯一标识
	// 在后续 tool 消息中用于关联
	ID string `json:"id"`

	// Type 调用类型
	// 当前仅支持 "function"
	Type string `json:"type"`

	// Function 被调用的函数信息
	Function Function `json:"function"`
}
