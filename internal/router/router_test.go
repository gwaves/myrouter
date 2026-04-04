package router

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"myrouter/internal/config"
	"myrouter/pkg/models"
)

// 创建测试配置
func createTestConfig(bypass bool, defaultModel string) *config.Config {
	return &config.Config{
		Router: config.RouterConfig{
			ComplexityThreshold: 5,
			BypassFastModel:     bypass,
			DefaultModel:        defaultModel,
		},
		Models: config.ModelsConfig{
			Fast: config.ModelConfig{
				Name:    "fast-model",
				APIBase: "http://localhost:8000",
			},
			Small: config.ModelConfig{
				Name:    "small-model",
				APIBase: "http://localhost:8001",
			},
			Big: config.ModelConfig{
				Name:    "big-model",
				APIBase: "http://localhost:8002",
			},
		},
	}
}

// TestMakeDecision_HeaderForceFast 测试 Header 强制路由到 fast
func TestMakeDecision_HeaderForceFast(t *testing.T) {
	cfg := createTestConfig(false, "big")
	r := New(cfg)

	ctx := Context{
		RequestID:       "req-001",
		ForceModel:      "fast",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "fast", decision.SelectedModel)
	assert.True(t, decision.Bypassed)
	assert.Contains(t, decision.Reason, "X-Force-Model=fast")
	assert.NotNil(t, decision.TargetConfig)
}

// TestMakeDecision_HeaderForceSmall 测试 Header 强制路由到 small
func TestMakeDecision_HeaderForceSmall(t *testing.T) {
	cfg := createTestConfig(false, "big")
	r := New(cfg)

	ctx := Context{
		ForceModel:      "small",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "small", decision.SelectedModel)
	assert.True(t, decision.Bypassed)
}

// TestMakeDecision_HeaderForceBig 测试 Header 强制路由到 big
func TestMakeDecision_HeaderForceBig(t *testing.T) {
	cfg := createTestConfig(false, "small")
	r := New(cfg)

	ctx := Context{
		ForceModel:      "big",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "big", decision.SelectedModel)
	assert.True(t, decision.Bypassed)
}

// TestMakeDecision_HeaderForceModelNotConfigured 测试强制路由到未配置的模型
func TestMakeDecision_HeaderForceModelNotConfigured(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: false,
			DefaultModel:    "big",
		},
		Models: config.ModelsConfig{
			// fast 未配置
			Small: config.ModelConfig{APIBase: "http://localhost:8001"},
			Big:   config.ModelConfig{APIBase: "http://localhost:8002"},
		},
	}
	r := New(cfg)

	ctx := Context{
		ForceModel:      "fast",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	assert.Error(t, err)
	assert.Nil(t, decision)
	assert.Contains(t, err.Error(), "invalid X-Force-Model")
	assert.Contains(t, err.Error(), "model not configured")
}

// TestMakeDecision_HeaderForceModelEmptyBase 测试强制路由到 APIBase 为空的模型
func TestMakeDecision_HeaderForceModelEmptyBase(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: false,
		},
		Models: config.ModelsConfig{
			Fast: config.ModelConfig{
				Name:    "fast",
				APIBase: "", // 空
			},
		},
	}
	r := New(cfg)

	ctx := Context{
		ForceModel:      "fast",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	assert.Error(t, err)
	assert.Nil(t, decision)
}

// TestMakeDecision_ConfigBypassBig 测试 Config Bypass 到 big
func TestMakeDecision_ConfigBypassBig(t *testing.T) {
	cfg := createTestConfig(true, "big")
	r := New(cfg)

	ctx := Context{
		ForceModel:      "", // 空或 default 会触发 bypass
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "big", decision.SelectedModel)
	assert.True(t, decision.Bypassed)
	assert.Contains(t, decision.Reason, "bypass_fast_model=true")
}

// TestMakeDecision_ConfigBypassSmall 测试 Config Bypass 到 small
func TestMakeDecision_ConfigBypassSmall(t *testing.T) {
	cfg := createTestConfig(true, "small")
	r := New(cfg)

	ctx := Context{
		ForceModel:      "default",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "small", decision.SelectedModel)
	assert.True(t, decision.Bypassed)
}

// TestMakeDecision_ConfigBypassDefaultFallback 测试 Bypass 时默认模型未配置的回退
func TestMakeDecision_ConfigBypassDefaultFallback(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: true,
			DefaultModel:    "big", // 默认 big
		},
		Models: config.ModelsConfig{
			// big 未配置
			Small: config.ModelConfig{
				Name:    "small",
				APIBase: "http://localhost:8001",
			},
		},
	}
	r := New(cfg)

	ctx := Context{
		ForceModel:      "",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "small", decision.SelectedModel) // 回退到 small
	assert.True(t, decision.Bypassed)
}

// TestMakeDecision_ConfigBypassNoModels 测试 Bypass 但无可用模型
func TestMakeDecision_ConfigBypassNoModels(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: true,
			DefaultModel:    "big",
		},
		Models: config.ModelsConfig{},
	}
	r := New(cfg)

	ctx := Context{
		ForceModel:      "",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	assert.Error(t, err)
	assert.Nil(t, decision)
	assert.Contains(t, err.Error(), "no available model configured")
}

// TestMakeDecision_Phase1DefaultToSmall 测试 Phase 1 默认路由到 small
// 当 Fast 模型不可用时，回退到语义分析
func TestMakeDecision_Phase1DefaultToSmall(t *testing.T) {
	// 使用没有 Fast 模型的配置，确保使用语义分析
	cfg := &config.Config{
		Router: config.RouterConfig{
			ComplexityThreshold: 5,
			BypassFastModel:     false,
			DefaultModel:        "big",
		},
		Models: config.ModelsConfig{
			// Fast 未配置，将使用语义分析
			Small: config.ModelConfig{
				Name:    "small-model",
				APIBase: "http://localhost:8001",
			},
			Big: config.ModelConfig{
				Name:    "big-model",
				APIBase: "http://localhost:8002",
			},
		},
	}
	r := New(cfg)

	// 简单查询应该路由到 Small
	ctx := Context{
		ForceModel: "default",
		OriginalRequest: &models.ChatCompletionRequest{
			Messages: []models.ChatMessage{
				{Role: "user", Content: "你好"},
			},
		},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "small", decision.SelectedModel)
	assert.False(t, decision.Bypassed)
	assert.Contains(t, decision.Reason, "Small")
}

// TestMakeDecision_Phase1SmallNotConfiguredFallback 测试 small 未配置时回退到 big
func TestMakeDecision_Phase1SmallNotConfiguredFallback(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: false,
		},
		Models: config.ModelsConfig{
			// small 未配置, Fast 未配置
			Big: config.ModelConfig{
				Name:    "big",
				APIBase: "http://localhost:8002",
			},
		},
	}
	r := New(cfg)

	// 使用简单查询
	ctx := Context{
		ForceModel: "",
		OriginalRequest: &models.ChatCompletionRequest{
			Messages: []models.ChatMessage{
				{Role: "user", Content: "你好"},
			},
		},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "big", decision.SelectedModel)
	assert.False(t, decision.Bypassed)
	assert.Contains(t, decision.Reason, "fallback to Big")
}

// TestMakeDecision_Phase1NoModelsConfigured 测试 Phase 1 无任何模型配置
func TestMakeDecision_Phase1NoModelsConfigured(t *testing.T) {
	cfg := &config.Config{
		Router: config.RouterConfig{
			BypassFastModel: false,
		},
		Models: config.ModelsConfig{},
	}
	r := New(cfg)

	ctx := Context{
		ForceModel:      "",
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	assert.Error(t, err)
	assert.Nil(t, decision)
	assert.Contains(t, err.Error(), "no model configured")
}

// TestMakeDecision_HeaderPriorityOverConfig 测试 Header 优先级高于 Config
func TestMakeDecision_HeaderPriorityOverConfig(t *testing.T) {
	cfg := createTestConfig(true, "big") // Config 会 bypass 到 big
	r := New(cfg)

	ctx := Context{
		ForceModel:      "small", // 但 Header 指定 small
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)
	assert.Equal(t, "small", decision.SelectedModel) // Header 优先
	assert.True(t, decision.Bypassed)
}

// TestParseForceModel 测试解析 ForceModel 字符串
func TestParseForceModel(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"fast", "fast"},
		{"FAST", "fast"},
		{"Fast", "fast"},
		{"small", "small"},
		{"SMALL", "small"},
		{"big", "big"},
		{"BIG", "big"},
		{"default", "default"},
		{"DEFAULT", "default"},
		{"invalid", ""},
		{"", ""},
		{" fast ", "fast"}, // 空格会被保留，但测试实际行为
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ParseForceModel(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestShouldReturnRouting 测试解析 ReturnRouting
func TestShouldReturnRouting(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"true", true},
		{"TRUE", true},
		{"True", true},
		{"1", true},
		{"yes", true},
		{"false", false},
		{"FALSE", false},
		{"0", false},
		{"no", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ShouldReturnRouting(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestDecision_FieldsComplete 测试决策结果字段完整性
func TestDecision_FieldsComplete(t *testing.T) {
	cfg := createTestConfig(false, "big")
	r := New(cfg)

	ctx := Context{
		RequestID:       "test-req-id",
		ForceModel:      "small",
		ReturnRouting:   true,
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)

	// 验证所有字段都有值
	assert.NotEmpty(t, decision.SelectedModel)
	assert.NotNil(t, decision.TargetConfig)
	assert.GreaterOrEqual(t, decision.ComplexityScore, 0)
	assert.NotEmpty(t, decision.Reason)
	// Bypassed 根据场景可能是 true 或 false
}

// TestMakeDecision_ComplexityScore 测试复杂度评分
func TestMakeDecision_ComplexityScore(t *testing.T) {
	// 使用没有 Fast 模型的配置，确保使用语义分析
	cfg := &config.Config{
		Router: config.RouterConfig{
			ComplexityThreshold: 5,
			BypassFastModel:     false,
			DefaultModel:        "big",
		},
		Models: config.ModelsConfig{
			// Fast 未配置
			Small: config.ModelConfig{
				Name:    "small-model",
				APIBase: "http://localhost:8001",
			},
			Big: config.ModelConfig{
				Name:    "big-model",
				APIBase: "http://localhost:8002",
			},
		},
	}
	r := New(cfg)

	// 空请求会被语义分析判定为简单
	ctx := Context{
		OriginalRequest: &models.ChatCompletionRequest{},
	}

	decision, err := r.MakeDecision(ctx)
	require.NoError(t, err)

	// 语义分析对空内容返回 1
	assert.Equal(t, 1, decision.ComplexityScore)
}
