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

	streamer := NewSSEStreamer(reader, &writer, "my-model")
	err := streamer.Stream()
	require.NoError(t, err)

	output := writer.String()
	// 验证输出行 (SSE 格式包含空行作为事件分隔符)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	// 应该有 5 行: data + 空行 + data + 空行 + [DONE]
	assert.Len(t, lines, 5)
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

	streamer := NewSSEStreamer(reader, &writer, "my-model")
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

	streamer := NewSSEStreamer(reader, &writer, "my-model")
	err := streamer.Stream()
	require.NoError(t, err)

	output := writer.String()
	// SSE 格式包含空行作为事件分隔符
	// 注意：Stream() 会自动添加 data: [DONE] 标记
	lines := strings.Split(output, "\n")
	nonEmptyLines := 0
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			nonEmptyLines++
		}
	}
	// 2 个 data: 行 + 自动添加的 [DONE] 行 = 3
	assert.Equal(t, 3, nonEmptyLines)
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

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
	require.NoError(t, err)

	// 验证结果
	assert.True(t, strings.HasPrefix(result, "data: "))
	assert.True(t, strings.Contains(result, "my-model"))
}

// TestTransformSSELine_DoneMarker 测试 [DONE] 标记
func TestTransformSSELine_DoneMarker(t *testing.T) {
	input := "data: [DONE]"

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
	require.NoError(t, err)
	assert.Equal(t, "data: [DONE]", result)
}

// TestTransformSSELine_InvalidJSON 测试非法 JSON
func TestTransformSSELine_InvalidJSON(t *testing.T) {
	input := "data: not valid json"

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
	require.NoError(t, err) // 不应报错
	assert.Equal(t, input, result) // 原样返回
}

// TestTransformSSELine_MultipleSpaces 测试多空格
func TestTransformSSELine_MultipleSpaces(t *testing.T) {
	input := `data:   {"id":"1","choices":[]}`

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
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

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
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

	streamer := NewSSEStreamer(strings.NewReader(""), &bytes.Buffer{}, "my-model")
	result, err := streamer.transformSSELine(input)
	require.NoError(t, err)

	// 验证每个 choice
	var parsed models.ChatCompletionStreamResponse
	jsonData := strings.TrimPrefix(result, "data: ")
	err = json.Unmarshal([]byte(jsonData), &parsed)
	require.NoError(t, err)
	assert.Len(t, parsed.Choices, 2)
}
