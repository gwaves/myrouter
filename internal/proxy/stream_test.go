package proxy

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestStreamForwarder_Forward(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []string
	}{
		{
			name: "basic streaming",
			input: `data: {"id":"1","model":"internal-model","choices":[{"delta":{"content":"Hello"}}]}

data: {"id":"2","model":"internal-model","choices":[{"delta":{"content":" World"}}]}
data: [DONE]
`,
			expected: []string{
				`"model":"my-model"`,
				`"model":"my-model"`,
				`data: [DONE]`,
			},
		},
		{
			name: "without DONE marker",
			input: `data: {"id":"1","model":"gpt-4","choices":[]}
`,
			expected: []string{
				`"model":"my-model"`,
				`data: [DONE]`, // 应该自动添加
			},
		},
		{
			name: "with event lines",
			input: `event: message
data: {"model":"gpt-4"}

data: [DONE]
`,
			expected: []string{
				`event: message`,
				`"model":"my-model"`,
				`data: [DONE]`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 创建上下文
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			
			w := httptest.NewRecorder()
			
			// 创建 forwarder
			forwarder := NewStreamForwarder("my-model")
			
			// 执行转发
			src := strings.NewReader(tt.input)
			err := forwarder.Forward(ctx, src, w)
			
			if err != nil {
				t.Fatalf("Forward() error = %v", err)
			}
			
			// 检查输出
			output := w.Body.String()
			for _, exp := range tt.expected {
				if !strings.Contains(output, exp) {
					t.Errorf("Output missing expected content: %q\nOutput:\n%s", exp, output)
				}
			}
			
			// 确保所有 model 都被替换
			if strings.Contains(output, "internal-model") || strings.Contains(output, "gpt-4") {
				t.Errorf("Output still contains internal model name:\n%s", output)
			}
		})
	}
}

func TestStreamForwarder_ClientDisconnect(t *testing.T) {
	// 简化测试：只验证在 context 取消时 Forward 能正确返回
	// 注意：实际生产环境中，当客户端断开时，scanner 会从连接读取错误并退出
	// 在测试中使用 httptest 很难准确模拟这个场景
	
	ctx, cancel := context.WithCancel(context.Background())
	
	w := httptest.NewRecorder()
	
	// 创建一个会立即返回的 reader
	src := strings.NewReader(`data: {"model":"test"}

data: [DONE]
`)
	
	// 启动转发
	forwarder := NewStreamForwarder("my-model")
	
	// 先完成转发
	errChan := make(chan error, 1)
	go func() {
		errChan <- forwarder.Forward(ctx, src, w)
	}()
	
	// 等待一小段时间确保开始处理
	time.Sleep(10 * time.Millisecond)
	
	// 取消 context
	cancel()
	
	// 等待结果
	select {
	case err := <-errChan:
		// 应该正常完成，因为没有更多数据可读取
		if err != nil {
			t.Errorf("Unexpected error: %v", err)
		}
	case <-time.After(time.Second):
		t.Error("Timeout waiting for Forward to complete")
	}
}

func TestReplaceModelField(t *testing.T) {
	forwarder := NewStreamForwarder("external-model")
	oldModelBytes := []byte(`"model":`)
	
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    `{"id":"1","model":"internal","choices":[]}`,
			expected: `{"id":"1","model":"external-model","choices":[]}`,
		},
		{
			input:    `{"model":"gpt-4"}`,
			expected: `{"model":"external-model"}`,
		},
		{
			input:    `{"id":"1","choices":[]}`,
			expected: `{"id":"1","choices":[]}`, // 没有 model 字段
		},
	}
	
	for _, tt := range tests {
		result := forwarder.replaceModelField([]byte(tt.input), oldModelBytes)
		if string(result) != tt.expected {
			t.Errorf("replaceModelField(%q) = %q, want %q", tt.input, string(result), tt.expected)
		}
	}
}

func BenchmarkStreamForwarder(b *testing.B) {
	input := `data: {"id":"1","model":"internal-model","choices":[{"delta":{"content":"Hello World this is a test message"}}]}
`
	
	for i := 0; i < b.N; i++ {
		ctx := context.Background()
		w := httptest.NewRecorder()
		
		forwarder := NewStreamForwarder("my-model")
		src := strings.NewReader(input)
		
		forwarder.Forward(ctx, src, w)
	}
}
