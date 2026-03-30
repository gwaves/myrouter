// internal/proxy/stream.go - 流式响应处理器
//
// 基于调研报告的最佳实践重新实现：
// 1. 使用 bufio.Scanner 简化读取逻辑
// 2. 只做必要的字段替换（字符串替换，非JSON解析）
// 3. 及时 Flush，确保低延迟
// 4. 正确处理 [DONE] 标记，避免重复
// 5. 支持客户端断开检测

package proxy

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
)

// StreamForwarder 流式响应转发器
type StreamForwarder struct {
	// 配置
	externalModelName string
	
	// 状态
	doneSent bool
}

// NewStreamForwarder 创建新的流式转发器
func NewStreamForwarder(externalModelName string) *StreamForwarder {
	return &StreamForwarder{
		externalModelName: externalModelName,
	}
}

// Forward 转发流式响应
// 
// 参数:
//   - ctx: 用于检测客户端断开
//   - src: 上游响应 Body
//   - dst: 下游 ResponseWriter
//
// 返回:
//   - error: 只有在非客户端断开情况下才返回错误
func (f *StreamForwarder) Forward(ctx context.Context, src io.Reader, dst http.ResponseWriter) error {
	// 创建缓冲 reader 和 writer
	reader := bufio.NewReader(src)
	writer := bufio.NewWriter(dst)
	
	// 用于替换 model 字段的缓存
	oldModelBytes := []byte(`"model":`)
	
	// 逐行读取并转发
	for {
		// 检测客户端是否断开
		select {
		case <-ctx.Done():
			return nil // 客户端断开，正常结束
		default:
		}

		// 读取一行
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				// 确保发送 [DONE]
				if !f.doneSent {
					writer.WriteString("data: [DONE]\n\n")
					writer.Flush()
				}
				return nil
			}
			// 如果已经发送了 [DONE]，忽略错误
			if f.doneSent {
				return nil
			}
			// 检查是否是连接关闭错误
			if isClientDisconnected(err) {
				return nil
			}
			// 记录详细错误信息
			fmt.Fprintf(writer, "event: error\ndata: {\"message\": \"read error: %s\"}\n\n", err.Error())
			writer.Flush()
			return err
		}

		// 处理当前行
		if err := f.processLineBytes(writer, line, oldModelBytes); err != nil {
			return err
		}
		writer.Flush()
	}
}

// processLineBytes 处理单行数据（使用 bufio.Writer）
func (f *StreamForwarder) processLineBytes(w *bufio.Writer, line []byte, oldModelBytes []byte) error {
	// 移除行尾换行符用于检查
	trimmed := bytes.TrimRight(line, "\r\n")
	
	// 空行：直接转发（表示 SSE 事件结束）
	if len(trimmed) == 0 {
		w.WriteByte('\n')
		return nil
	}

	// 检查是否是 data: 行
	if !bytes.HasPrefix(trimmed, []byte("data:")) {
		// 非数据行，直接转发
		w.Write(line)
		return nil
	}

	// 提取 data: 后的内容
	content := bytes.TrimSpace(trimmed[5:])

	// 检查是否是 [DONE]
	if bytes.Equal(content, []byte("[DONE]")) {
		f.doneSent = true
		w.Write(trimmed)
		w.WriteString("\n\n")
		return nil
	}

	// 替换 model 字段
	transformed := f.replaceModelField(trimmed, oldModelBytes)
	w.Write(transformed)
	w.WriteByte('\n')
	
	return nil
}

// processLine 处理单行数据
func (f *StreamForwarder) processLine(w http.ResponseWriter, flusher http.Flusher, line []byte, oldModelBytes []byte) error {
	// 空行：直接转发（表示 SSE 事件结束）
	if len(line) == 0 {
		w.Write([]byte("\n"))
		flusher.Flush()
		return nil
	}
	
	// 检查是否是 data: 行
	if !bytes.HasPrefix(line, []byte("data:")) {
		// 非数据行，直接转发（event:, id:, retry: 等）
		w.Write(line)
		w.Write([]byte("\n"))
		flusher.Flush()
		return nil
	}
	
	// 提取 data: 后的内容
	content := bytes.TrimSpace(line[5:])
	
	// 检查是否是 [DONE]
	if bytes.Equal(content, []byte("[DONE]")) {
		f.doneSent = true
		w.Write(line)
		w.Write([]byte("\n\n"))
		flusher.Flush()
		return nil
	}
	
	// 替换 model 字段（字符串替换，避免完整的 JSON 解析）
	transformed := f.replaceModelField(line, oldModelBytes)
	
	w.Write(transformed)
	w.Write([]byte("\n"))
	flusher.Flush()
	
	return nil
}

// replaceModelField 替换 model 字段的值
// 使用字符串替换而不是 JSON 解析，性能更好
func (f *StreamForwarder) replaceModelField(line []byte, oldModelBytes []byte) []byte {
	// 查找 "model": 的位置
	idx := bytes.Index(line, oldModelBytes)
	if idx == -1 {
		return line
	}
	
	// 查找 model 值的开始位置（冒号后的引号）
	valueStart := idx + len(oldModelBytes)
	if valueStart >= len(line) {
		return line
	}
	
	// 跳过空白字符
	for valueStart < len(line) && (line[valueStart] == ' ' || line[valueStart] == '\t') {
		valueStart++
	}
	
	if valueStart >= len(line) || line[valueStart] != '"' {
		return line
	}
	
	// 查找值的结束位置（下一个引号）
	valueStart++ // 跳过开始的引号
	valueEnd := bytes.IndexByte(line[valueStart:], '"')
	if valueEnd == -1 {
		return line
	}
	valueEnd += valueStart
	
	// 构建新行：前缀 + 新 model 值 + 后缀
	var result bytes.Buffer
	result.Write(line[:valueStart])
	result.WriteString(f.externalModelName)
	result.Write(line[valueEnd:])
	
	return result.Bytes()
}

// isClientDisconnected 检查错误是否是客户端断开连接
func isClientDisconnected(err error) bool {
	if err == nil {
		return false
	}
	errStr := err.Error()
	return strings.Contains(errStr, "broken pipe") ||
		strings.Contains(errStr, "connection reset by peer") ||
		strings.Contains(errStr, "client disconnected") ||
		strings.Contains(errStr, "context canceled") ||
		strings.Contains(errStr, "use of closed network connection")
}

// ErrStreamingNotSupported 返回当 ResponseWriter 不支持 http.Flusher 时
var ErrStreamingNotSupported = &StreamError{Message: "streaming not supported by ResponseWriter"}

// StreamError 流式处理错误
type StreamError struct {
	Message string
}

func (e *StreamError) Error() string {
	return e.Message
}

// StreamPool 用于复用 StreamForwarder 对象
type StreamPool struct {
	pool sync.Pool
}

// NewStreamPool 创建新的 StreamForwarder 对象池
func NewStreamPool(externalModelName string) *StreamPool {
	return &StreamPool{
		pool: sync.Pool{
			New: func() interface{} {
				return NewStreamForwarder(externalModelName)
			},
		},
	}
}

// Get 从池中获取 StreamForwarder
func (p *StreamPool) Get() *StreamForwarder {
	return p.pool.Get().(*StreamForwarder)
}

// Put 将 StreamForwarder 放回池中
func (p *StreamPool) Put(f *StreamForwarder) {
	f.doneSent = false
	p.pool.Put(f)
}

// ========== 兼容旧接口的包装 ==========

// SSEStreamer 保持旧接口兼容
type SSEStreamer struct {
	reader            io.Reader
	writer            io.Writer
	externalModelName string
}

// NewSSEStreamer 创建新的 SSE 流处理器（兼容旧接口）
func NewSSEStreamer(reader io.Reader, writer io.Writer, externalModelName string) *SSEStreamer {
	return &SSEStreamer{
		reader:            reader,
		writer:            writer,
		externalModelName: externalModelName,
	}
}

// Stream 处理 SSE 流（兼容旧接口）
func (s *SSEStreamer) Stream() error {
	// 使用新的实现
	forwarder := NewStreamForwarder(s.externalModelName)
	
	// 将 writer 包装为 ResponseWriter
	rw := &responseWriterWrapper{writer: s.writer}
	
	return forwarder.Forward(context.Background(), s.reader, rw)
}

// responseWriterWrapper 将 io.Writer 包装为 http.ResponseWriter
type responseWriterWrapper struct {
	writer io.Writer
	header http.Header
}

func (w *responseWriterWrapper) Header() http.Header {
	if w.header == nil {
		w.header = make(http.Header)
	}
	return w.header
}

func (w *responseWriterWrapper) Write(p []byte) (int, error) {
	return w.writer.Write(p)
}

func (w *responseWriterWrapper) WriteHeader(statusCode int) {
	// 忽略
}

// Flush 实现 http.Flusher 接口，确保 SSE 流能及时推送
func (w *responseWriterWrapper) Flush() {
	// 如果 writer 实现了 Flusher，调用它
	if flusher, ok := w.writer.(http.Flusher); ok {
		flusher.Flush()
	}
}
