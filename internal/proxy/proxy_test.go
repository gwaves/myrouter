package proxy

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"myrouter/internal/config"
	"myrouter/pkg/models"
)

// TestBuildTargetURL_FullPath 测试已包含完整路径
func TestBuildTargetURL_FullPath(t *testing.T) {
	apiBase := "http://localhost:8000/v1/chat/completions"
	result := buildTargetURL(apiBase)
	assert.Equal(t, "http://localhost:8000/v1/chat/completions", result)
}

// TestBuildTargetURL_WithV1Suffix 测试 /v1 结尾
func TestBuildTargetURL_WithV1Suffix(t *testing.T) {
	apiBase := "http://localhost:8000/v1"
	result := buildTargetURL(apiBase)
	assert.Equal(t, "http://localhost:8000/v1/chat/completions", result)
}

// TestBuildTargetURL_BasePath 测试基础路径
func TestBuildTargetURL_BasePath(t *testing.T) {
	apiBase := "http://localhost:8000"
	result := buildTargetURL(apiBase)
	assert.Equal(t, "http://localhost:8000/v1/chat/completions", result)
}

// TestBuildTargetURL_WithTrailingSlash 测试带尾部斜杠
func TestBuildTargetURL_WithTrailingSlash(t *testing.T) {
	apiBase := "http://localhost:8000/"
	result := buildTargetURL(apiBase)
	assert.Equal(t, "http://localhost:8000/v1/chat/completions", result)
}

// TestBuildTargetURL_MultipleSlashes 测试多个斜杠
func TestBuildTargetURL_MultipleSlashes(t *testing.T) {
	apiBase := "http://localhost:8000//"
	result := buildTargetURL(apiBase)
	// 注意：实际情况可能不会完全去重所有斜杠，但至少不会崩溃
	assert.Contains(t, result, "http://localhost:8000")
	assert.Contains(t, result, "chat/completions")
}

// TestClient_ProxyRequest_NonStream 测试非流式代理请求
func TestClient_ProxyRequest_NonStream(t *testing.T) {
	// 创建 mock 服务器
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证请求头
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		assert.Equal(t, "Bearer test-api-key", r.Header.Get("Authorization"))
		assert.NotEqual(t, "text/event-stream", r.Header.Get("Accept"))

		// 验证请求体
		body, _ := io.ReadAll(r.Body)
		var req models.ChatCompletionRequest
		err := json.Unmarshal(body, &req)
		require.NoError(t, err)
		assert.Equal(t, "test-model", req.Model)
		assert.Len(t, req.Messages, 1)
		assert.Equal(t, "hello", req.Messages[0].Content)

		// 返回响应
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(models.ChatCompletionResponse{
			ID:   "test-id",
			Object: "chat.completion",
		})
	}))
	defer mockServer.Close()

	client := NewClient()
	req := &models.ChatCompletionRequest{
		Model:    "test-model",
		Messages: []models.ChatMessage{{Role: "user", Content: "hello"}},
	}
	modelCfg := &config.ModelConfig{
		Name:      "test-model",
		APIBase:   mockServer.URL,
		APIKey:    "test-api-key",
		TimeoutMS: 30000,
	}

	resp, err := client.ProxyRequest(req, modelCfg, false)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestClient_ProxyRequest_Stream 测试流式代理请求
func TestClient_ProxyRequest_Stream(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 验证 Accept 头
		assert.Equal(t, "text/event-stream", r.Header.Get("Accept"))

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("data: test\n\n"))
	}))
	defer mockServer.Close()

	client := NewClient()
	req := &models.ChatCompletionRequest{
		Model:    "test-model",
		Messages: []models.ChatMessage{{Role: "user", Content: "hello"}},
		Stream:   true,
	}
	modelCfg := &config.ModelConfig{
		Name:      "test-model",
		APIBase:   mockServer.URL,
		APIKey:    "test-api-key",
		TimeoutMS: 30000,
	}

	resp, err := client.ProxyRequest(req, modelCfg, true)
	require.NoError(t, err)
	defer resp.Body.Close()

	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// TestClient_ProxyRequest_Timeout 测试超时设置
func TestClient_ProxyRequest_Timeout(t *testing.T) {
	mockServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond) // 模拟慢响应
		w.WriteHeader(http.StatusOK)
	}))
	defer mockServer.Close()

	client := NewClient()
	req := &models.ChatCompletionRequest{
		Model:    "test",
		Messages: []models.ChatMessage{{Role: "user", Content: "hello"}},
	}
	modelCfg := &config.ModelConfig{
		APIBase:   mockServer.URL,
		APIKey:    "test-key",
		TimeoutMS: 100, // 100ms 超时
	}

	resp, err := client.ProxyRequest(req, modelCfg, false)
	assert.Error(t, err)
	assert.Nil(t, resp)
	assert.Contains(t, err.Error(), "context deadline exceeded")
}

// TestCopyStream 测试流复制
func TestCopyStream(t *testing.T) {
	src := bytes.NewReader([]byte("hello world"))
	var dst bytes.Buffer

	n, err := CopyStream(&dst, src)
	require.NoError(t, err)
	assert.Equal(t, int64(11), n)
	assert.Equal(t, "hello world", dst.String())
}

// TestCopyStream_LargeData 测试大流量复制
func TestCopyStream_LargeData(t *testing.T) {
	data := make([]byte, 1024*1024) // 1MB
	for i := range data {
		data[i] = byte(i % 256)
	}

	src := bytes.NewReader(data)
	var dst bytes.Buffer

	n, err := CopyStream(&dst, src)
	require.NoError(t, err)
	assert.Equal(t, int64(len(data)), n)
	assert.Equal(t, data, dst.Bytes())
}
