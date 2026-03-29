// internal/proxy/sse.go
package proxy

import (
	"bufio"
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
	reader := bufio.NewReader(s.reader)
	doneSent := false
	writer := bufio.NewWriter(s.writer)
	
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				// 处理剩余数据
				if len(line) > 0 {
					s.processLine(writer, line, &doneSent)
				}
				writer.Flush()
				break
			}
			writer.Flush()
			return err
		}
		
		// 处理行（包括空行）
		s.processLine(writer, line, &doneSent)
	}

	// 如果后端没有发送 [DONE]，则添加结束标记
	if !doneSent {
		fmt.Fprint(writer, "data: [DONE]\n\n")
		writer.Flush()
	}

	return nil
}

// processLine 处理单行
func (s *SSEStreamer) processLine(writer *bufio.Writer, line string, doneSent *bool) {
	line = strings.TrimRight(line, "\r\n")
	
	// 空行表示 SSE 事件结束
	if line == "" {
		fmt.Fprintln(writer)
		writer.Flush()
		return
	}
	
	// 检查是否是 [DONE] 标记
	if strings.Contains(line, "[DONE]") {
		*doneSent = true
		fmt.Fprintf(writer, "%s\n\n", line)
		writer.Flush()
		return
	}

	// 转换数据行
	if strings.HasPrefix(line, "data: ") {
		transformed, err := transformSSELine(line)
		if err != nil {
			fmt.Fprintf(writer, "%s\n", line)
		} else {
			fmt.Fprintf(writer, "%s\n", transformed)
		}
	} else {
		// 非数据行（如 event: 等），原样输出
		fmt.Fprintf(writer, "%s\n", line)
	}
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

	// 只为包含 reasoning_content 的 delta 添加该字段（且不为空时）
	for i := range chunk.Choices {
		if chunk.Choices[i].Delta.ReasoningContent != "" {
			// 保留非空的 reasoning_content
		} else {
			// 清空 reasoning_content，让 omitempty 生效
			chunk.Choices[i].Delta.ReasoningContent = ""
		}
	}

	// 重新编码（使用 omitempty）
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
