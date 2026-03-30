// internal/proxy/sse.go - Server-Sent Events 流处理器
//
// 该模块专门处理 SSE（Server-Sent Events）格式的流式响应：
// 1. 解析 SSE 格式（data: ... 行）
// 2. 转换响应内容（如处理 reasoning_content 字段）
// 3. 确保 [DONE] 标记正确发送
// 4. 处理流结束和错误情况
//
// SSE 格式说明:
//   data: {"id":"...","choices":[{"delta":{"content":"Hello"}}]}
//   data: {"id":"...","choices":[{"delta":{"content":" world"}}]}
//   data: [DONE]

package proxy

import (
	"bufio"         // 缓冲读取
	"encoding/json" // JSON 处理
	"fmt"           // 格式化输出
	"io"            // IO 操作
	"strings"       // 字符串处理

	"myrouter/pkg/models" // 响应模型定义
)

// SSEStreamer SSE 流处理器
type SSEStreamer struct {
	// reader 上游响应流（来自模型 API）
	reader io.Reader
	// writer 下游响应流（写给客户端）
	writer io.Writer
	// externalModelName 对外暴露的模型名称
	// 用于替换响应中的内部模型名
	externalModelName string
	// lastDataLine 记录最后一个数据行（用于在 [DONE] 前添加 finish_reason）
	lastDataLine string
}

// NewSSEStreamer 创建新的 SSE 流处理器
//
// 参数:
//   - reader: 上游响应的 Body（通常是 http.Response.Body）
//   - writer: 下游响应的写入器（通常是 http.ResponseWriter）
//   - externalModelName: 对外暴露的模型名称，用于替换响应中的 model 字段
//
// 返回:
//   - *SSEStreamer: 新创建的流处理器
//
// 使用示例:
//   streamer := NewSSEStreamer(resp.Body, w, "my-model")
//   if err := streamer.Stream(); err != nil {
//       log.Printf("Stream error: %v", err)
//   }
func NewSSEStreamer(reader io.Reader, writer io.Writer, externalModelName string) *SSEStreamer {
	return &SSEStreamer{
		reader:            reader,
		writer:            writer,
		externalModelName: externalModelName,
	}
}

// Stream 处理 SSE 流
//
// 核心逻辑:
// 1. 使用缓冲读取器逐行读取
// 2. 处理每行数据（解析、转换、转发）
// 3. 检测流结束标记 [DONE]
// 4. 如果后端未发送 [DONE]，自动添加
//
// 返回:
//   - error: 如果读取或写入过程中出错
func (s *SSEStreamer) Stream() error {
	// 创建缓冲读取器，提高读取性能
	reader := bufio.NewReader(s.reader)

	// 标记是否已收到 [DONE]
	doneSent := false

	// 创建缓冲写入器，减少系统调用
	writer := bufio.NewWriter(s.writer)

	// 主循环：逐行读取和处理
	for {
		// 读取一行（直到换行符 \n）
		line, err := reader.ReadString('\n')
		if err != nil {
			if err == io.EOF {
				// 流结束，处理可能的剩余数据
				if len(line) > 0 {
					s.processLine(writer, line, &doneSent)
				}
				// 刷新缓冲区，确保数据发送
				writer.Flush()
				break
			}
			// 如果已经收到 [DONE]，连接关闭是正常的，忽略错误
			if doneSent {
				writer.Flush()
				break
			}
			// 读取错误，刷新缓冲区后返回
			writer.Flush()
			return err
		}

		// 处理当前行
		s.processLine(writer, line, &doneSent)
	}

	// ========== 确保 [DONE] 标记 ==========
	// 如果后端没有发送 [DONE]，我们自己添加
	// 这是 SSE 协议的标准结束标记
	if !doneSent {
		// 在发送 [DONE] 之前，确保最后一个数据 chunk 有 finish_reason
		if s.lastDataLine != "" {
			s.ensureFinishReason(writer, s.lastDataLine)
		}
		fmt.Fprint(writer, "data: [DONE]\n\n")
		writer.Flush()
	}

	return nil
}

// processLine 处理单行 SSE 数据
//
// 处理逻辑:
//   - 空行: 表示一个 SSE 事件结束，转发空行
//   - [DONE]: 流结束标记，设置 doneSent 标志
//   - data: 开头的行: 解析并转换 JSON 内容（替换 model 字段）
//   - 其他: 原样转发（如 event: 等字段）
//
// 参数:
//   - writer:  缓冲写入器
//   - line:    当前行内容（包含换行符）
//   - doneSent: 标记是否已发送 [DONE] 的指针
func (s *SSEStreamer) processLine(writer *bufio.Writer, line string, doneSent *bool) {
	// 移除行尾的换行符，保留原始格式
	line = strings.TrimRight(line, "\r\n")

	// ========== 情况 1: 空行 ==========
	// SSE 协议中，空行表示一个事件结束
	if line == "" {
		fmt.Fprintln(writer) // 输出空行
		writer.Flush()       // 立即刷新，确保客户端收到
		return
	}

	// ========== 情况 2: [DONE] 标记 ==========
	// 检查行中是否包含 [DONE]（流结束标记）
	if strings.Contains(line, "[DONE]") {
		*doneSent = true
		fmt.Fprintf(writer, "%s\n\n", line)
		writer.Flush()
		return
	}

	// ========== 情况 3: 数据行 ==========
	// 以 "data: " 开头的行包含实际的 JSON 数据
	if strings.HasPrefix(line, "data: ") {
		// 尝试转换数据行，替换 model 字段
		transformed, err := s.transformSSELine(line)
		if err != nil {
			// 转换失败，原样输出
			fmt.Fprintf(writer, "%s\n", line)
			s.lastDataLine = line // 记录原始行
		} else {
			// 输出转换后的数据
			fmt.Fprintf(writer, "%s\n", transformed)
			s.lastDataLine = transformed // 记录转换后的行
		}
	} else {
		// ========== 情况 4: 其他行 ==========
		// 非数据行（如 event:、id:、retry: 等），原样输出
		fmt.Fprintf(writer, "%s\n", line)
	}
}

// transformSSELine 转换 SSE 数据行
//
// 转换逻辑:
// 1. 提取 "data: " 后的 JSON 内容
// 2. 解析为 ChatCompletionStreamResponse
// 3. 将 model 字段替换为 externalModelName（隐藏内部模型）
// 4. 处理 reasoning_content 字段（DeepSeek 等模型）
// 5. 重新序列化为 JSON
//
// 参数:
//   - line: 原始 SSE 数据行
//
// 返回:
//   - 转换后的数据行（包含 "data: " 前缀）
//   - 错误（如果处理失败）
func (s *SSEStreamer) transformSSELine(line string) (string, error) {
	// 提取 "data: " 后的内容
	// 兼容多空格情况：先找到冒号，再取后面的内容
	content := line
	if idx := strings.Index(line, ":"); idx >= 0 {
		// 冒号后的内容，去除前后空格
		content = strings.TrimSpace(line[idx+1:])
	}

	// [DONE] 标记直接返回
	if content == "[DONE]" {
		return line, nil
	}

	// 解析 JSON 响应块
	var chunk models.ChatCompletionStreamResponse
	if err := json.Unmarshal([]byte(content), &chunk); err != nil {
		// JSON 解析失败，原样返回
		return line, nil
	}

	// 替换 model 字段为对外暴露的名称，隐藏内部模型
	chunk.Model = s.externalModelName

	// 处理 reasoning_content 字段
	// 这是为了兼容 DeepSeek 等具有推理能力的模型
	for i := range chunk.Choices {
		if chunk.Choices[i].Delta.ReasoningContent != "" {
			// 保留非空的 reasoning_content
		} else {
			// 清空 reasoning_content，让 omitempty 生效
			// 这样空字符串不会出现在输出中
			chunk.Choices[i].Delta.ReasoningContent = ""
		}
	}

	// 重新编码为 JSON
	// 使用 omitempty 标签，空字段会被省略
	transformed, err := json.Marshal(chunk)
	if err != nil {
		return line, err
	}

	return "data: " + string(transformed), nil
}

// ensureFinishReason 确保最后一个数据 chunk 包含 finish_reason
// 如果后端没有发送 finish_reason，我们自动添加 finish_reason: "stop"
// 这是为了避免 OpenClaw 等客户端因为缺少 finish_reason 而重试
func (s *SSEStreamer) ensureFinishReason(writer *bufio.Writer, dataLine string) {
	// 提取 "data: " 后的内容
	content := dataLine
	if idx := strings.Index(dataLine, ":"); idx >= 0 {
		content = strings.TrimSpace(dataLine[idx+1:])
	}

	// 解析 JSON
	var chunk models.ChatCompletionStreamResponse
	if err := json.Unmarshal([]byte(content), &chunk); err != nil {
		// 解析失败，不处理
		return
	}

	// 检查是否已经有 finish_reason
	hasFinishReason := false
	for _, choice := range chunk.Choices {
		if choice.FinishReason != nil && *choice.FinishReason != "" {
			hasFinishReason = true
			break
		}
	}

	// 如果没有 finish_reason，添加一个
	if !hasFinishReason && len(chunk.Choices) > 0 {
		stopReason := "stop"
		for i := range chunk.Choices {
			chunk.Choices[i].FinishReason = &stopReason
		}

		// 重新编码并输出
		transformed, err := json.Marshal(chunk)
		if err == nil {
			fmt.Fprintf(writer, "data: %s\n\n", string(transformed))
			writer.Flush()
		}
	}
}
