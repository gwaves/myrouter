package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestLoad_ValidConfig 测试正常配置加载
func TestLoad_ValidConfig(t *testing.T) {
	// 创建临时配置文件
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	
	configContent := `
router:
  complexity_threshold: 7
  return_routing_reason: true
  bypass_fast_model: true
  default_model: "small"

models:
  small:
    name: "test-small"
    api_base: "http://localhost:8001/v1"
    api_key: "test-key-1"
  big:
    name: "test-big"
    api_base: "http://localhost:8002/v1"
    api_key: "test-key-2"
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	// 加载配置
	cfg, err := Load(configPath)
	require.NoError(t, err)
	require.NotNil(t, cfg)

	// 验证路由配置
	assert.Equal(t, 7, cfg.Router.ComplexityThreshold)
	assert.True(t, cfg.Router.ReturnRoutingReason)
	assert.True(t, cfg.Router.BypassFastModel)
	assert.Equal(t, "small", cfg.Router.DefaultModel)

	// 验证模型配置
	assert.Equal(t, "test-small", cfg.Models.Small.Name)
	assert.Equal(t, "http://localhost:8001/v1", cfg.Models.Small.APIBase)
	assert.Equal(t, "test-key-1", cfg.Models.Small.APIKey)

	assert.Equal(t, "test-big", cfg.Models.Big.Name)
	assert.Equal(t, "http://localhost:8002/v1", cfg.Models.Big.APIBase)
	assert.Equal(t, "test-key-2", cfg.Models.Big.APIKey)
}

// TestLoad_EnvVarSubstitution 测试环境变量替换
func TestLoad_EnvVarSubstitution(t *testing.T) {
	// 设置环境变量
	os.Setenv("TEST_API_KEY", "secret123")
	os.Setenv("TEST_API_BASE", "http://test.example.com")
	defer func() {
		os.Unsetenv("TEST_API_KEY")
		os.Unsetenv("TEST_API_BASE")
	}()

	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	
	configContent := `
router:
  complexity_threshold: 5
  default_model: "small"
  bypass_fast_model: true

models:
  small:
    name: "test"
    api_base: "${TEST_API_BASE}"
    api_key: "${TEST_API_KEY}"
  big:
    name: "test-big"
    api_base: "http://localhost:8002/v1"
    api_key: "${NONEXISTENT:default_value}"
`
	err := os.WriteFile(configPath, []byte(configContent), 0644)
	require.NoError(t, err)

	cfg, err := Load(configPath)
	require.NoError(t, err)

	// 验证环境变量被替换
	assert.Equal(t, "http://test.example.com", cfg.Models.Small.APIBase)
	assert.Equal(t, "secret123", cfg.Models.Small.APIKey)
	// 验证默认值
	assert.Equal(t, "default_value", cfg.Models.Big.APIKey)
}

// TestLoad_FileNotFound 测试配置文件不存在
func TestLoad_FileNotFound(t *testing.T) {
	_, err := Load("/nonexistent/path/config.yaml")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to read config file")
}

// TestLoad_InvalidYAML 测试 YAML 格式错误
func TestLoad_InvalidYAML(t *testing.T) {
	tmpDir := t.TempDir()
	configPath := filepath.Join(tmpDir, "config.yaml")
	
	// 写入非法 YAML
	err := os.WriteFile(configPath, []byte("invalid: yaml: content: ["), 0644)
	require.NoError(t, err)

	_, err = Load(configPath)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "failed to parse config")
}

// TestConfig_Validate_NoModels 测试无模型配置验证
func TestConfig_Validate_NoModels(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 5,
			DefaultModel:        "big",
		},
		Models: ModelsConfig{},
	}

	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "at least one of small or big model must be configured")
}

// TestConfig_Validate_InvalidDefaultModel 测试非法默认模型
func TestConfig_Validate_InvalidDefaultModel(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 5,
			DefaultModel:        "invalid",
		},
		Models: ModelsConfig{
			Small: ModelConfig{APIBase: "http://localhost:8001"},
		},
	}

	err := cfg.Validate()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "default_model must be 'small' or 'big'")
}

// TestConfig_Validate_ComplexityThresholdOutOfRange 测试复杂度阈值越界
func TestConfig_Validate_ComplexityThresholdOutOfRange(t *testing.T) {
	tests := []struct {
		name      string
		threshold int
	}{
		{"too low", 0},
		{"negative", -1},
		{"too high", 11},
		{"way too high", 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := &Config{
				Router: RouterConfig{
					ComplexityThreshold: tt.threshold,
					DefaultModel:        "small",
				},
				Models: ModelsConfig{
					Small: ModelConfig{APIBase: "http://localhost:8001"},
				},
			}

			err := cfg.Validate()
			assert.Error(t, err)
			assert.Contains(t, err.Error(), "complexity_threshold must be between 1 and 10")
		})
	}
}

// TestConfig_Validate_Valid 测试有效配置验证
func TestConfig_Validate_Valid(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 5,
			DefaultModel:        "small",
		},
		Models: ModelsConfig{
			Small: ModelConfig{APIBase: "http://localhost:8001"},
		},
	}

	err := cfg.Validate()
	assert.NoError(t, err)
}

// TestConfig_SetDefaults 测试默认值设置
func TestConfig_SetDefaults(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 0, // 未设置
			DefaultModel:        "",
		},
		Models: ModelsConfig{
			Small: ModelConfig{TimeoutMS: 0},
			Big:   ModelConfig{TimeoutMS: 0},
			Fast:  ModelConfig{TimeoutMS: 0},
		},
	}

	cfg.SetDefaults()

	// 验证默认值
	assert.Equal(t, 5, cfg.Router.ComplexityThreshold)
	assert.Equal(t, "big", cfg.Router.DefaultModel)
	assert.Equal(t, 30000, cfg.Models.Small.TimeoutMS)
	assert.Equal(t, 120000, cfg.Models.Big.TimeoutMS)
	assert.Equal(t, 5000, cfg.Models.Fast.TimeoutMS)
	assert.Equal(t, 0.7, cfg.Models.Small.Parameters.Temperature)
	assert.Equal(t, 0.7, cfg.Models.Big.Parameters.Temperature)
}

// TestConfig_SetDefaults_PreserveExisting 测试保留已有值
func TestConfig_SetDefaults_PreserveExisting(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 8,
			DefaultModel:        "small",
		},
		Models: ModelsConfig{
			Small: ModelConfig{
				TimeoutMS: 60000,
				Parameters: ModelParameters{
					Temperature: 0.5,
				},
			},
		},
	}

	cfg.SetDefaults()

	// 验证已有值被保留
	assert.Equal(t, 8, cfg.Router.ComplexityThreshold)
	assert.Equal(t, "small", cfg.Router.DefaultModel)
	assert.Equal(t, 60000, cfg.Models.Small.TimeoutMS)
	assert.Equal(t, 0.5, cfg.Models.Small.Parameters.Temperature)
}

// TestConfig_GetModelConfig 测试获取模型配置
func TestConfig_GetModelConfig(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{
			Fast:  ModelConfig{Name: "fast-model"},
			Small: ModelConfig{Name: "small-model"},
			Big:   ModelConfig{Name: "big-model"},
		},
	}

	tests := []struct {
		name         string
		modelName    string
		expectedName string
		shouldBeNil  bool
	}{
		{"fast", "fast", "fast-model", false},
		{"small", "small", "small-model", false},
		{"big", "big", "big-model", false},
		{"FAST", "FAST", "fast-model", false}, // 大小写不敏感
		{"invalid", "invalid", "", true},
		{"", "", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := cfg.GetModelConfig(tt.modelName)
			if tt.shouldBeNil {
				assert.Nil(t, result)
			} else {
				assert.NotNil(t, result)
				assert.Equal(t, tt.expectedName, result.Name)
			}
		})
	}
}

// TestConfig_String 测试配置字符串输出（脱敏）
func TestConfig_String(t *testing.T) {
	cfg := &Config{
		Router: RouterConfig{
			ComplexityThreshold: 5,
			BypassFastModel:     true,
			DefaultModel:        "big",
		},
		Models: ModelsConfig{
			Small: ModelConfig{
				Name:    "test-small",
				APIBase: "http://localhost:8001",
				APIKey:  "secret-key-123",
			},
			Big: ModelConfig{
				Name:    "test-big",
				APIBase: "http://localhost:8002",
				APIKey:  "secret-key-456",
			},
		},
	}

	str := cfg.String()

	// 验证包含关键信息
	assert.Contains(t, str, "threshold=5")
	assert.Contains(t, str, "bypass=true")
	assert.Contains(t, str, "default=big")
	assert.Contains(t, str, "test-small")
	assert.Contains(t, str, "test-big")

	// 验证不包含 API Key
	assert.NotContains(t, str, "secret-key")
}

// TestParseBool 测试布尔值解析
func TestParseBool(t *testing.T) {
	tests := []struct {
		input    string
		expected bool
	}{
		{"true", true},
		{"TRUE", true},
		{"True", true},
		{"1", true},
		{"yes", true},
		{"YES", true},
		{"on", true},
		{"ON", true},
		{"false", false},
		{"FALSE", false},
		{"0", false},
		{"no", false},
		{"off", false},
		{"", false},
		{"invalid", false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			result := ParseBool(tt.input)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestParseInt 测试整数解析
func TestParseInt(t *testing.T) {
	tests := []struct {
		name         string
		input        string
		defaultVal   int
		expected     int
	}{
		{"valid number", "123", 0, 123},
		{"empty string", "", 42, 42},
		{"invalid", "abc", 42, 42},
		{"negative", "-10", 0, -10},
		{"zero", "0", 100, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := ParseInt(tt.input, tt.defaultVal)
			assert.Equal(t, tt.expected, result)
		})
	}
}

// TestModelConfig_GetTimeoutDuration 测试获取超时时间
func TestModelConfig_GetTimeoutDuration(t *testing.T) {
	tests := []struct {
		name     string
		timeout  int
		expected int
	}{
		{"positive", 5000, 5000},
		{"zero", 0, 30000},    // 默认值
		{"negative", -1, 30000}, // 默认值
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := ModelConfig{TimeoutMS: tt.timeout}
			result := cfg.GetTimeoutDuration()
			assert.Equal(t, tt.expected, result)
		})
	}
}
