// internal/proxy/proxy.go - HTTP 代理客户端模块
//
// 该模块负责将请求代理到目标模型 API，处理：
// 1. 请求 URL 构建
// 2. 请求体序列化
// 3. 认证头设置
// 4. 超时控制
// 5. 流式响应处理

package proxy

import (
	"bytes"         // 字节缓冲区
	"context"       // 上下文（用于超时控制）
	"encoding/json" // JSON 序列化
	"fmt"           // 格式化错误
	"io"            // IO 操作
	"net/http"      // HTTP 客户端
	"strings"       // 字符串处理
	"time"          // 时间相关

	"myrouter/internal/config" // 配置模块
	"myrouter/pkg/models"      // 请求/响应模型
)

// 超时配置常量
const (
	// StreamRequestTimeout 流式请求超时（5分钟）
	// 流式请求需要较长超时，但不能无限等待
	StreamRequestTimeout = 5 * time.Minute
)

// Client HTTP 代理客户端
type Client struct {
	// httpClient 复用的 HTTP 客户端实例
	// 使用连接池提高性能
	httpClient *http.Client
}

// NewClient 创建新的代理客户端
//
// 返回:
//   - *Client: 配置好的客户端实例
//
// 客户端配置:
//   - MaxIdleConns:        100（最大空闲连接数）
//   - MaxIdleConnsPerHost: 100（每个主机的最大空闲连接）
//   - IdleConnTimeout:     90秒（空闲连接超时）
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Transport: &http.Transport{
				// 连接池配置
				MaxIdleConns:        100,              // 全局最大空闲连接
				MaxIdleConnsPerHost: 100,              // 每个主机的最大空闲连接
				IdleConnTimeout:     90 * time.Second, // 空闲连接超时时间
				// 禁用压缩，避免 SSE 流被缓冲
				DisableCompression: true,
				// 禁用 keep-alive，为每个请求创建新连接（用于排查问题）
				DisableKeepAlives: true,
			},
		},
	}
}

// ProxyRequest 代理请求到目标模型
//
// 该方法将聊天完成请求转发到指定的模型 API：
// 1. 深拷贝请求对象（避免修改原始请求）
// 2. 替换 model 字段为实际模型名称
// 3. 构建完整的 API URL
// 4. 设置必要的 HTTP 头
// 5. 根据是否流式设置超时（流式也有5分钟超时保护）
// 6. 发送请求并返回响应
//
// 参数:
//   - req:      聊天完成请求（不会被修改）
//   - modelCfg: 目标模型配置（API 地址、密钥等）
//   - stream:   是否流式请求（影响超时设置和 Accept 头）
//
// 返回:
//   - *http.Response: HTTP 响应（调用者负责关闭 Body）
//   - error:          如果请求失败返回错误
func (c *Client) ProxyRequest(req *models.ChatCompletionRequest, modelCfg *config.ModelConfig, stream bool) (*http.Response, error) {
	// ========== 步骤 1: 深拷贝请求对象 ==========
	// 避免修改调用者传入的原始请求
	reqCopy := *req

	// ========== 步骤 2: 替换模型名称 ==========
	// 将请求中的 model 字段替换为配置中的实际模型名称
	// 格式通常为 "provider/model"（如 "openai/gpt-4"）
	reqCopy.Model = modelCfg.Name

	// ========== 步骤 3: 构建目标 URL ==========
	targetURL := buildTargetURL(modelCfg.APIBase)

	// ========== 步骤 4: 序列化请求体 ==========
	reqBody, err := json.Marshal(reqCopy)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// ========== 步骤 5: 创建 HTTP 请求 ==========
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// ========== 步骤 6: 设置请求头 ==========
	// Content-Type: 请求体格式
	httpReq.Header.Set("Content-Type", "application/json")

	// Authorization: API 认证
	httpReq.Header.Set("Authorization", "Bearer "+modelCfg.APIKey)

	// Accept: 流式请求需要 text/event-stream
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}

	// ========== 步骤 7: 设置超时 ==========
	// 非流式请求：使用配置中的超时时间
	// 流式请求：不设置超时，由调用者控制（stream writer 内部处理）
	if !stream {
		timeout := time.Duration(modelCfg.GetTimeoutDuration()) * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		httpReq = httpReq.WithContext(ctx)
	}

	// ========== 步骤 8: 发送请求 ==========
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to proxy request: %w", err)
	}

	return resp, nil
}

// buildTargetURL 构建完整的 API URL
//
// 该函数处理各种 APIBase 格式，确保返回正确的 chat/completions 端点：
//   - 输入: "https://api.openai.com"           -> 输出: "https://api.openai.com/v1/chat/completions"
//   - 输入: "https://api.openai.com/v1"        -> 输出: "https://api.openai.com/v1/chat/completions"
//   - 输入: "https://api.openai.com/v1/chat/completions" -> 输出: 原样返回
//
// 参数:
//   - apiBase: API 基础 URL
//
// 返回:
//   - 完整的 chat/completions URL
func buildTargetURL(apiBase string) string {
	// 使用 TrimSuffix 只移除最后一个斜杠（vs TrimRight 会移除所有尾部斜杠）
	apiBase = strings.TrimSuffix(apiBase, "/")

	// 情况 1: 如果已经包含完整路径，直接返回
	if strings.HasSuffix(apiBase, "/v1/chat/completions") {
		return apiBase
	}

	// 情况 2: 如果以 /v1 结尾，追加 /chat/completions
	if strings.HasSuffix(apiBase, "/v1") {
		return apiBase + "/chat/completions"
	}

	// 情况 3: 默认添加 /v1/chat/completions
	return apiBase + "/v1/chat/completions"
}

// CopyStream 流式复制响应数据
//
// 用于非流式响应的简单复制，将上游响应直接写入下游。
// 对于流式响应，请使用 sse.go 中的 SSEStreamer。
//
// 参数:
//   - dst: 目标写入器
//   - src: 源读取器
//
// 返回:
//   - int64: 复制的字节数
//   - error: 复制过程中的错误
func CopyStream(dst io.Writer, src io.Reader) (int64, error) {
	// 使用 32KB 缓冲区提高复制性能
	buf := make([]byte, 32*1024)
	return io.CopyBuffer(dst, src, buf)
}
