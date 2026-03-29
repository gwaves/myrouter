// internal/proxy/proxy.go
package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"myrouter/internal/config"
	"myrouter/pkg/models"
)

// Client HTTP 客户端
type Client struct {
	httpClient *http.Client
}

// NewClient 创建代理客户端
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Transport: &http.Transport{
				MaxIdleConns:        100,
				MaxIdleConnsPerHost: 100,
				IdleConnTimeout:     90 * time.Second,
			},
		},
	}
}

// ProxyRequest 代理请求到目标模型
func (c *Client) ProxyRequest(req *models.ChatCompletionRequest, modelCfg *config.ModelConfig, stream bool) (*http.Response, error) {
	// 构建目标 URL
	targetURL := buildTargetURL(modelCfg.APIBase)

	// 替换 model 字段为实际模型名称（bifrost 需要 provider/model 格式）
	req.Model = modelCfg.Name

	// 准备请求体
	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 创建 HTTP 请求
	httpReq, err := http.NewRequest("POST", targetURL, bytes.NewReader(reqBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// 设置请求头
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+modelCfg.APIKey)
	if stream {
		httpReq.Header.Set("Accept", "text/event-stream")
	}

	// 设置超时（流式请求使用更长的超时或不超时）
	if !stream {
		timeout := time.Duration(modelCfg.GetTimeoutDuration()) * time.Millisecond
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		httpReq = httpReq.WithContext(ctx)
	}

	// 发送请求
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("failed to proxy request: %w", err)
	}

	return resp, nil
}

// buildTargetURL 构建目标 URL
func buildTargetURL(apiBase string) string {
	// 移除末尾的斜杠
	apiBase = strings.TrimRight(apiBase, "/")
	
	// 如果已经包含完整路径，直接返回
	if strings.HasSuffix(apiBase, "/v1/chat/completions") {
		return apiBase
	}
	
	// 如果以 /v1 结尾，追加 /chat/completions
	if strings.HasSuffix(apiBase, "/v1") {
		return apiBase + "/chat/completions"
	}
	
	// 默认添加 /v1/chat/completions
	return apiBase + "/v1/chat/completions"
}

// CopyStream 流式复制响应
func CopyStream(dst io.Writer, src io.Reader) (int64, error) {
	buf := make([]byte, 32*1024) // 32KB 缓冲区
	return io.CopyBuffer(dst, src, buf)
}
