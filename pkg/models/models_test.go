package models

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestChatCompletionRequest_Serialization 测试请求序列化
func TestChatCompletionRequest_Serialization(t *testing.T) {
	temp := 0.7
	maxTokens := 100

	req := ChatCompletionRequest{
		Model:    "gpt-4",
		Messages: []ChatMessage{{Role: "user", Content: "hello"}},
		Stream:   false,
		Temperature: &temp,
		MaxTokens:   &maxTokens,
	}

	data, err := json.Marshal(req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "gpt-4", parsed["model"])
	// Stream 为 false 时会被 omitempty 省略
	_, hasStream := parsed["stream"]
	assert.False(t, hasStream)
	assert.Equal(t, 0.7, parsed["temperature"])
	assert.Equal(t, float64(100), parsed["max_tokens"])
}

// TestChatCompletionRequest_Deserialization 测试请求反序列化
func TestChatCompletionRequest_Deserialization(t *testing.T) {
	jsonData := `{
		"model": "gpt-4",
		"messages": [{"role": "user", "content": "hello"}],
		"stream": true,
		"temperature": 0.5,
		"max_tokens": 200,
		"top_p": 0.9
	}`

	var req ChatCompletionRequest
	err := json.Unmarshal([]byte(jsonData), &req)
	require.NoError(t, err)

	assert.Equal(t, "gpt-4", req.Model)
	assert.True(t, req.Stream)
	assert.Len(t, req.Messages, 1)
	assert.Equal(t, "user", req.Messages[0].Role)
	require.NotNil(t, req.Temperature)
	assert.Equal(t, 0.5, *req.Temperature)
	require.NotNil(t, req.MaxTokens)
	assert.Equal(t, 200, *req.MaxTokens)
}

// TestChatCompletionRequest_OmitEmpty 测试 omitempty
func TestChatCompletionRequest_OmitEmpty(t *testing.T) {
	req := ChatCompletionRequest{
		Model:    "gpt-4",
		Messages: []ChatMessage{{Role: "user", Content: "hello"}},
		// Stream 为 false，其他指针字段为空
	}

	data, err := json.Marshal(req)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	// Stream 为 false 应该被省略
	_, hasStream := parsed["stream"]
	assert.False(t, hasStream)
	// 空指针字段应该被省略
	_, hasTemp := parsed["temperature"]
	assert.False(t, hasTemp)
}

// TestChatMessage_StringContent 测试字符串内容
func TestChatMessage_StringContent(t *testing.T) {
	msg := ChatMessage{
		Role:    "user",
		Content: "hello world",
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "user", parsed["role"])
	assert.Equal(t, "hello world", parsed["content"])
}

// TestChatMessage_ReasoningContent 测试 reasoning_content
func TestChatMessage_ReasoningContent(t *testing.T) {
	msg := ChatMessage{
		Role:             "assistant",
		Content:          "The answer is 42",
		ReasoningContent: "Let me think...",
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "assistant", parsed["role"])
	assert.Equal(t, "The answer is 42", parsed["content"])
	assert.Equal(t, "Let me think...", parsed["reasoning_content"])
}

// TestChatMessage_WithToolCalls 测试带工具调用的消息
func TestChatMessage_WithToolCalls(t *testing.T) {
	msg := ChatMessage{
		Role: "assistant",
		ToolCalls: []ToolCall{
			{
				ID:   "call_123",
				Type: "function",
				Function: Function{
					Name:      "get_weather",
					Arguments: `{"location": "Beijing"}`,
				},
			},
		},
	}

	data, err := json.Marshal(msg)
	require.NoError(t, err)

	var parsed ChatMessage
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Len(t, parsed.ToolCalls, 1)
	assert.Equal(t, "call_123", parsed.ToolCalls[0].ID)
	assert.Equal(t, "get_weather", parsed.ToolCalls[0].Function.Name)
}

// TestTool_Serialization 测试工具定义序列化
func TestTool_Serialization(t *testing.T) {
	tool := Tool{
		Type: "function",
		Function: Function{
			Name:        "get_weather",
			Description: "Get weather information",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"location": map[string]string{
						"type": "string",
					},
				},
			},
		},
	}

	data, err := json.Marshal(tool)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "function", parsed["type"])
	function := parsed["function"].(map[string]interface{})
	assert.Equal(t, "get_weather", function["name"])
	assert.Equal(t, "Get weather information", function["description"])
}

// TestChatCompletionResponse_Serialization 测试非流式响应序列化
func TestChatCompletionResponse_Serialization(t *testing.T) {
	resp := ChatCompletionResponse{
		ID:      "chatcmpl-123",
		Object:  "chat.completion",
		Created: 1700000000,
		Model:   "gpt-4",
		Choices: []ChatCompletionChoice{
			{
				Index: 0,
				Message: ChatMessage{
					Role:    "assistant",
					Content: "Hello!",
				},
				FinishReason: strPtr("stop"),
			},
		},
		Usage: &Usage{
			PromptTokens:     10,
			CompletionTokens: 5,
			TotalTokens:      15,
		},
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "chatcmpl-123", parsed["id"])
	assert.Equal(t, "chat.completion", parsed["object"])
	assert.Equal(t, float64(1700000000), parsed["created"])
}

// TestChatCompletionStreamResponse_Serialization 测试流式响应序列化
func TestChatCompletionStreamResponse_Serialization(t *testing.T) {
	resp := ChatCompletionStreamResponse{
		ID:      "chatcmpl-123",
		Object:  "chat.completion.chunk",
		Created: 1700000000,
		Model:   "gpt-4",
		Choices: []ChatCompletionStreamChoice{
			{
				Index: 0,
				Delta: ChatMessageDelta{
					Role:    "assistant",
					Content: "Hello",
				},
			},
		},
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "chat.completion.chunk", parsed["object"])
}

// TestChatMessageDelta_OmitEmpty 测试 Delta 字段 omitempty
func TestChatMessageDelta_OmitEmpty(t *testing.T) {
	// 只设置 Content
	delta := ChatMessageDelta{
		Content: "hello",
	}

	data, err := json.Marshal(delta)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "hello", parsed["content"])
	_, hasRole := parsed["role"]
	assert.False(t, hasRole)
	// reasoning_content 应该被 omitempty 省略（空字符串时）
	_, hasReasoning := parsed["reasoning_content"]
	assert.False(t, hasReasoning)
}

// TestUsage_Serialization 测试 Usage 序列化
func TestUsage_Serialization(t *testing.T) {
	usage := Usage{
		PromptTokens:     100,
		CompletionTokens: 50,
		TotalTokens:      150,
		PromptTokensDetails: &PromptTokensDetails{
			CachedTokens: 20,
		},
	}

	data, err := json.Marshal(usage)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, float64(100), parsed["prompt_tokens"])
	assert.Equal(t, float64(50), parsed["completion_tokens"])
	assert.Equal(t, float64(150), parsed["total_tokens"])
}

// TestErrorResponse_Serialization 测试错误响应序列化
func TestErrorResponse_Serialization(t *testing.T) {
	resp := ErrorResponse{
		Error: ErrorDetail{
			Message: "Invalid API key",
			Type:    "authentication_error",
			Code:    "invalid_api_key",
		},
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	errorObj := parsed["error"].(map[string]interface{})
	assert.Equal(t, "Invalid API key", errorObj["message"])
	assert.Equal(t, "authentication_error", errorObj["type"])
	assert.Equal(t, "invalid_api_key", errorObj["code"])
}

// TestHealthResponse_Serialization 测试健康响应序列化
func TestHealthResponse_Serialization(t *testing.T) {
	resp := HealthResponse{
		Status:    "healthy",
		Version:   "v0.1.0",
		Timestamp: "2024-01-01T00:00:00Z",
	}

	data, err := json.Marshal(resp)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "healthy", parsed["status"])
	assert.Equal(t, "v0.1.0", parsed["version"])
}

// TestRoutingInfo_Serialization 测试路由信息序列化
func TestRoutingInfo_Serialization(t *testing.T) {
	info := RoutingInfo{
		SelectedModel:   "big",
		ComplexityScore: 8,
		Reason:          "Complex task",
		Bypassed:        false,
	}

	data, err := json.Marshal(info)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "big", parsed["selected_model"])
	assert.Equal(t, float64(8), parsed["complexity_score"])
	assert.Equal(t, "Complex task", parsed["reason"])
	assert.Equal(t, false, parsed["bypassed"])
}

// TestContentPart_ImageURL 测试图片 URL 内容
func TestContentPart_ImageURL(t *testing.T) {
	part := ContentPart{
		Type: "image_url",
		ImageURL: &ImageURLContent{
			URL:    "https://example.com/image.png",
			Detail: "high",
		},
	}

	data, err := json.Marshal(part)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, "image_url", parsed["type"])
	imageURL := parsed["image_url"].(map[string]interface{})
	assert.Equal(t, "https://example.com/image.png", imageURL["url"])
	assert.Equal(t, "high", imageURL["detail"])
}

// TestCompletionTokensDetails_Serialization 测试 completion tokens details
func TestCompletionTokensDetails_Serialization(t *testing.T) {
	details := CompletionTokensDetails{
		ReasoningTokens:          100,
		AcceptedPredictionTokens: 50,
		RejectedPredictionTokens: 10,
	}

	data, err := json.Marshal(details)
	require.NoError(t, err)

	var parsed map[string]interface{}
	err = json.Unmarshal(data, &parsed)
	require.NoError(t, err)

	assert.Equal(t, float64(100), parsed["reasoning_tokens"])
}

// 辅助函数
func strPtr(s string) *string {
	return &s
}
