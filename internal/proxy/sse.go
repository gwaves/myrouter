// internal/proxy/sse.go
package proxy

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"myrouter/pkg/models"
)

// SSEStreamer SSE 流处理器
type SSEStreamer struct {
	reader io.Reader
	writer io.Writer
}

// NewSSEStreamer 创建 SSE 流处理器
func NewSSEStreamer(reader io.Reader, writer io.Writer) *SSEStreamer {
	return &SSEStreamer{
		reader: reader,
		writer: writer,
	}
}

// Stream 处理 SSE 流
func (s *SSEStreamer) Stream() error {
	scanner := bufio.NewScanner(s.reader)
	scanner.Split(scanSSELines)

	for scanner.Scan() {
		line := scanner.Text()
		
		// 处理空行
		if line == "" {
			continue
		}

		// 转换数据行
		if strings.HasPrefix(line, "data: ") {
			transformed, err := transformSSELine(line)
			if err != nil {
				// 转换失败，原样输出
				fmt.Fprintln(s.writer, line)
			} else {
				fmt.Fprintln(s.writer, transformed)
			}
		} else {
			// 非数据行（如 event: 等），原样输出
			fmt.Fprintln(s.writer, line)
		}
	}

	return scanner.Err()
}

// scanSSELines 扫描 SSE 行（保留换行符）
func scanSSELines(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}

	// 查找 \n\n（SSE 块结束标记）
	if i := bytes.Index(data, []byte("\n\n")); i >= 0 {
		return i + 2, data[:i], nil
	}

	// 查找单个 \n
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		return i + 1, data[:i], nil
	}

	if atEOF {
		return len(data), data, nil
	}

	return 0, nil, nil
}

// transformSSELine 转换 SSE 数据行
func transformSSELine(line string) (string, error) {
	// 提取 data: 后的内容（兼容多空格情况）
	content := line
	if idx := strings.Index(line, ":"); idx >= 0 {
		content = strings.TrimSpace(line[idx+1:])
	}

	// [DONE] 标记直接返回
	if content == "[DONE]" {
		return line, nil
	}

	// 解析 JSON
	var chunk models.ChatCompletionStreamResponse
	if err := json.Unmarshal([]byte(content), &chunk); err != nil {
		// 解析失败，原样返回
		return line, nil
	}

	// 为每个 choice 的 delta 添加 reasoning_content
	for i := range chunk.Choices {
		if chunk.Choices[i].Delta.ReasoningContent == "" {
			// 显式设置为空字符串（确保字段存在）
			chunk.Choices[i].Delta.ReasoningContent = ""
		}
	}

	// 重新编码
	transformed, err := json.Marshal(chunk)
	if err != nil {
		return line, err
	}

	return "data: " + string(transformed), nil
}

// TransformNonStreamResponse 转换非流式响应
func TransformNonStreamResponse(data []byte) ([]byte, error) {
	var resp models.ChatCompletionResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		// 解析失败，原样返回
		return data, nil
	}

	// 为每个 choice 的 message 添加 reasoning_content 字段（确保与流式响应一致）
	for i := range resp.Choices {
		if resp.Choices[i].Message.Role == "" {
			resp.Choices[i].Message.Role = "assistant"
		}
		// 确保 message 结构包含 reasoning_content（通过自定义序列化在 ChatMessage 中实现）
		_ = i
	}

	return json.Marshal(resp)
}
