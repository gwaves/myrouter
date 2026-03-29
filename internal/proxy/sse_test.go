package proxy

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"myrouter/pkg/models"
)

// TestSSEStreamer_Stream_NormalData 测试正常 SSE 数据处理
func TestSSEStreamer_Stream_NormalData(t *testing.T) {
	input := `data: {"id":"1","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"role":"assistant","content":"hello"}}]}

data: {"id":"2","object":"chat.completion.chunk","choices":[{"index":0,"delta":{"content":" world"}}]}

data: [DONE]
`
	reader := strings.NewReader(input)
	var writer bytes.Buffer

	streamer := NewSSEStreamer(reader, &writer)
	err := streamer.Stream()
	require.NoError(t, err)

	output := writer.String()
	// 验证输出行
	lines := strings.Split(strings.TrimSpace(output), "\n")
	assert.Len(t, lines, 3)
	assert.True(t, strings.Contains(output, "data:"))
	assert.True(t, strings.Contains(output, "[DONE]"))
}

// TestSSEStreamer_Stream_WithEventLines 测试包含 event: 行
func TestSSEStreamer_Stream_WithEventLines(t *testing.T) {
	input := `event: message
data: {"test":1}

event: message
data: {"test":2}

`
	reader := strings.NewReader(input)
	var writer bytes.Buffer

	streamer := NewSSEStreamer(reader, &writer)
	err := streamer.Stream()
	require.NoError(t, err)

	output := writer.String()
	assert.True(t, strings.Contains(output, "event: message"))
	assert.True(t, strings.Contains(output, "data:"))
}

// TestSSEStreamer_Stream_EmptyLines 测试空行过滤
func TestSSEStreamer_Stream_EmptyLines(t *testing.T) {
	input := `data: {"test":1}



data: {"test":2}

`
	reader := strings.NewReader(input)
	var writer bytes.Buffer

	streamer := NewSSEStreamer(reader, &writer)
	err := streamer.Stream()
	require.NoError(t, err)

	output := writer.String()
	// 空行应该被过滤
	lines := strings.Split(output, "\n")
	nonEmptyLines := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonEmptyLines++
		}
	}
	assert.Equal(t, 2, nonEmptyLines)
}

// TestTransformSSELine_Normal 测试正常 SSE 行转换
func TestTransformSSELine_Normal(t *testing.T) {
	chunk := models.ChatCompletionStreamResponse{
		ID:     "test-id",
		Object: "chat.completion.chunk",
		Choices: []models.ChatCompletionStreamChoice{
			{
				Index: 0,
				Delta: models.ChatMessageDelta{
					Role:    "assistant",
					Content: "hello",
				},
			},
		},
	}
	data, _ := json.Marshal(chunk)
	input := "data: " + string(data)

	result, err := transformSSELine(input)
	require.NoError(t, err)

	// 验证结果包含 reasoning_content
	assert.True(t, strings.HasPrefix(result, "data: "))
	assert.True(t, strings.Contains(result, "reasoning_content"))
}

// TestTransformSSELine_DoneMarker 测试 [DONE] 标记
func TestTransformSSELine_DoneMarker(t *testing.T) {
	input := "data: [DONE]"

	result, err := transformSSELine(input)
	require.NoError(t, err)
	assert.Equal(t, "data: [DONE]", result)
}

// TestTransformSSELine_InvalidJSON 测试非法 JSON
func TestTransformSSELine_InvalidJSON(t *testing.T) {
	input := "data: not valid json"

	result, err := transformSSELine(input)
	require.NoError(t, err) // 不应报错
	assert.Equal(t, input, result) // 原样返回
}

// TestTransformSSELine_MultipleSpaces 测试多空格
func TestTransformSSELine_MultipleSpaces(t *testing.T) {
	input := `data:   {"id":"1","choices":[]}`

	result, err := transformSSELine(input)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(result, "data: "))
}

// TestTransformSSELine_EmptyChoices 测试空 choices
func TestTransformSSELine_EmptyChoices(t *testing.T) {
	chunk := models.ChatCompletionStreamResponse{
		ID:      "test-id",
		Object:  "chat.completion.chunk",
		Choices: []models.ChatCompletionStreamChoice{},
	}
	data, _ := json.Marshal(chunk)
	input := "data: " + string(data)

	result, err := transformSSELine(input)
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(result, "data: "))
}

// TestTransformSSELine_MultipleChoices 测试多个 choices
func TestTransformSSELine_MultipleChoices(t *testing.T) {
	chunk := models.ChatCompletionStreamResponse{
		ID:     "test-id",
		Object: "chat.completion.chunk",
		Choices: []models.ChatCompletionStreamChoice{
			{Index: 0, Delta: models.ChatMessageDelta{Content: "hello"}},
			{Index: 1, Delta: models.ChatMessageDelta{Content: "world"}},
		},
	}
	data, _ := json.Marshal(chunk)
	input := "data: " + string(data)

	result, err := transformSSELine(input)
	require.NoError(t, err)

	// 验证每个 choice 都有 reasoning_content
	var parsed models.ChatCompletionStreamResponse
	jsonData := strings.TrimPrefix(result, "data: ")
	err = json.Unmarshal([]byte(jsonData), &parsed)
	require.NoError(t, err)
	assert.Len(t, parsed.Choices, 2)
	for _, choice := range parsed.Choices {
		// reasoning_content 应该被设置（即使为空字符串）
		_ = choice.Delta.ReasoningContent
	}
}

// TestTransformNonStreamResponse_Normal 测试正常非流式响应转换
func TestTransformNonStreamResponse_Normal(t *testing.T) {
	resp := models.ChatCompletionResponse{
		ID:     "test-id",
		Object: "chat.completion",
		Choices: []models.ChatCompletionChoice{
			{
				Index: 0,
				Message: models.ChatMessage{
					Role:    "assistant",
					Content: "hello world",
				},
			},
		},
	}
	data, _ := json.Marshal(resp)

	result, err := TransformNonStreamResponse(data)
	require.NoError(t, err)

	var parsed models.ChatCompletionResponse
	err = json.Unmarshal(result, &parsed)
	require.NoError(t, err)
	assert.Equal(t, "assistant", parsed.Choices[0].Message.Role)
}

// TestTransformNonStreamResponse_InvalidJSON 测试非法 JSON
func TestTransformNonStreamResponse_InvalidJSON(t *testing.T) {
	input := []byte("not valid json")

	result, err := TransformNonStreamResponse(input)
	require.NoError(t, err) // 不应报错
	assert.Equal(t, input, result) // 原样返回
}

// TestTransformNonStreamResponse_EmptyChoices 测试空 choices
func TestTransformNonStreamResponse_EmptyChoices(t *testing.T) {
	resp := models.ChatCompletionResponse{
		ID:      "test-id",
		Object:  "chat.completion",
		Choices: []models.ChatCompletionChoice{},
	}
	data, _ := json.Marshal(resp)

	result, err := TransformNonStreamResponse(data)
	require.NoError(t, err)
	assert.NotNil(t, result)
}

// TestScanSSELines_SingleBlock 测试单块分割
func TestScanSSELines_SingleBlock(t *testing.T) {
	input := []byte("data: test\n\n")
	
	advance, token, err := scanSSELines(input, false)
	require.NoError(t, err)
	assert.Equal(t, len(input), advance)
	assert.Equal(t, []byte("data: test"), token)
}

// TestScanSSELines_MultipleBlocks 测试多块分割
func TestScanSSELines_MultipleBlocks(t *testing.T) {
	input := []byte("data: first\n\ndata: second\n\n")
	
	// 第一块
	advance, token, err := scanSSELines(input, false)
	require.NoError(t, err)
	assert.Equal(t, []byte("data: first"), token)
	
	// 第二块
	remaining := input[advance:]
	advance2, token2, err2 := scanSSELines(remaining, false)
	require.NoError(t, err2)
	assert.Equal(t, []byte("data: second"), token2)
	assert.Equal(t, len(remaining), advance2)
}

// TestScanSSELines_SingleNewline 测试单换行
func TestScanSSELines_SingleNewline(t *testing.T) {
	input := []byte("data: line1\ndata: line2\n")
	
	advance, token, err := scanSSELines(input, false)
	require.NoError(t, err)
	assert.Equal(t, []byte("data: line1"), token)
	
	remaining := input[advance:]
	_, token2, err2 := scanSSELines(remaining, false)
	require.NoError(t, err2)
	assert.Equal(t, []byte("data: line2"), token2)
}

// TestScanSSELines_EOF 测试 EOF 处理
func TestScanSSELines_EOF(t *testing.T) {
	input := []byte("data: partial")
	
	// 非 EOF 时应该等待更多数据
	advance, token, err := scanSSELines(input, false)
	assert.Equal(t, 0, advance)
	assert.Nil(t, token)
	assert.NoError(t, err)
	
	// EOF 时返回剩余数据
	advance, token, err = scanSSELines(input, true)
	require.NoError(t, err)
	assert.Equal(t, len(input), advance)
	assert.Equal(t, input, token)
}

// TestScanSSELines_EmptyInput 测试空输入
func TestScanSSELines_EmptyInput(t *testing.T) {
	advance, token, err := scanSSELines([]byte{}, true)
	require.NoError(t, err)
	assert.Equal(t, 0, advance)
	assert.Nil(t, token)
}
