// internal/config/config.go
package config

import (
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Config 根配置
type Config struct {
	Router  RouterConfig `yaml:"router" json:"router"`
	Models  ModelsConfig `yaml:"models" json:"models"`
}

// RouterConfig 路由配置
type RouterConfig struct {
	ComplexityThreshold int            `yaml:"complexity_threshold" json:"complexity_threshold"`
	ReturnRoutingReason bool           `yaml:"return_routing_reason" json:"return_routing_reason"`
	BypassFastModel     bool           `yaml:"bypass_fast_model" json:"bypass_fast_model"`
	DefaultModel        string         `yaml:"default_model" json:"default_model"`
	Fallback            FallbackConfig `yaml:"fallback" json:"fallback"`
}

// FallbackConfig 降级配置
type FallbackConfig struct {
	Enabled      bool `yaml:"enabled" json:"enabled"`
	RetryOnEmpty bool `yaml:"retry_on_empty" json:"retry_on_empty"`
	RetryOnError bool `yaml:"retry_on_error" json:"retry_on_error"`
}

// ModelsConfig 三档模型配置
type ModelsConfig struct {
	Fast  ModelConfig `yaml:"fast" json:"fast"`
	Small ModelConfig `yaml:"small" json:"small"`
	Big   ModelConfig `yaml:"big" json:"big"`
}

// ModelConfig 单个模型配置
type ModelConfig struct {
	Name       string          `yaml:"name" json:"name"`
	APIBase    string          `yaml:"api_base" json:"api_base"`
	APIKey     string          `yaml:"api_key" json:"api_key"`
	TimeoutMS  int             `yaml:"timeout_ms" json:"timeout_ms"`
	Parameters ModelParameters `yaml:"parameters" json:"parameters"`
}

// ModelParameters 模型专属参数
type ModelParameters struct {
	Temperature float64 `yaml:"temperature" json:"temperature"`
	MaxTokens   int     `yaml:"max_tokens" json:"max_tokens"`
	TopP        float64 `yaml:"top_p,omitempty" json:"top_p,omitempty"`
}

// Load 从文件加载配置
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// 替换环境变量
	expanded := expandEnvVars(string(data))

	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// 验证配置
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// 设置默认值
	cfg.SetDefaults()

	return &cfg, nil
}

// expandEnvVars 替换 ${VAR} 或 ${VAR:default} 格式的环境变量
func expandEnvVars(input string) string {
	// 匹配 ${VAR} 或 ${VAR:default}
	re := regexp.MustCompile(`\$\{(\w+)(?::([^}]*))?\}`)
	
	return re.ReplaceAllStringFunc(input, func(match string) string {
		// 提取变量名和默认值
		submatches := re.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}
		
		varName := submatches[1]
		defaultValue := ""
		if len(submatches) >= 3 {
			defaultValue = submatches[2]
		}
		
		// 获取环境变量值
		value := os.Getenv(varName)
		if value == "" {
			value = defaultValue
		}
		
		return value
	})
}

// Validate 验证配置有效性
func (c *Config) Validate() error {
	// 验证至少有一个模型配置
	if c.Models.Small.APIBase == "" && c.Models.Big.APIBase == "" {
		return fmt.Errorf("at least one of small or big model must be configured")
	}

	// 验证默认模型
	if c.Router.DefaultModel != "" {
		if c.Router.DefaultModel != "small" && c.Router.DefaultModel != "big" {
			return fmt.Errorf("default_model must be 'small' or 'big', got '%s'", c.Router.DefaultModel)
		}
	}

	// 验证复杂度阈值范围
	if c.Router.ComplexityThreshold < 1 || c.Router.ComplexityThreshold > 10 {
		return fmt.Errorf("complexity_threshold must be between 1 and 10, got %d", c.Router.ComplexityThreshold)
	}

	return nil
}

// SetDefaults 设置默认值
func (c *Config) SetDefaults() {
	if c.Router.ComplexityThreshold == 0 {
		c.Router.ComplexityThreshold = 5
	}
	if c.Router.DefaultModel == "" {
		c.Router.DefaultModel = "big" // 保守策略，默认 Big 模型
	}
	if c.Models.Small.TimeoutMS == 0 {
		c.Models.Small.TimeoutMS = 30000
	}
	if c.Models.Big.TimeoutMS == 0 {
		c.Models.Big.TimeoutMS = 120000
	}
	if c.Models.Fast.TimeoutMS == 0 {
		c.Models.Fast.TimeoutMS = 5000
	}
	// 默认参数
	if c.Models.Small.Parameters.Temperature == 0 {
		c.Models.Small.Parameters.Temperature = 0.7
	}
	if c.Models.Big.Parameters.Temperature == 0 {
		c.Models.Big.Parameters.Temperature = 0.7
	}
}

// GetModelConfig 获取指定模型的配置
func (c *Config) GetModelConfig(name string) *ModelConfig {
	switch strings.ToLower(name) {
	case "fast":
		return &c.Models.Fast
	case "small":
		return &c.Models.Small
	case "big":
		return &c.Models.Big
	default:
		return nil
	}
}

// String 返回配置字符串（用于日志，脱敏 API Key）
func (c *Config) String() string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Router: threshold=%d, bypass=%v, default=%s\n",
		c.Router.ComplexityThreshold, c.Router.BypassFastModel, c.Router.DefaultModel))
	
	if c.Models.Fast.APIBase != "" {
		sb.WriteString(fmt.Sprintf("Fast: %s @ %s\n", c.Models.Fast.Name, c.Models.Fast.APIBase))
	}
	if c.Models.Small.APIBase != "" {
		sb.WriteString(fmt.Sprintf("Small: %s @ %s\n", c.Models.Small.Name, c.Models.Small.APIBase))
	}
	if c.Models.Big.APIBase != "" {
		sb.WriteString(fmt.Sprintf("Big: %s @ %s\n", c.Models.Big.Name, c.Models.Big.APIBase))
	}
	
	return sb.String()
}

// GetTimeoutDuration 获取超时时间（毫秒转 Duration）
func (m *ModelConfig) GetTimeoutDuration() int {
	if m.TimeoutMS <= 0 {
		return 30000 // 默认 30 秒
	}
	return m.TimeoutMS
}

// ParseBool 解析布尔值（支持字符串）
func ParseBool(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "true" || s == "1" || s == "yes" || s == "on"
}

// ParseInt 解析整数（带默认值）
func ParseInt(s string, defaultVal int) int {
	if s == "" {
		return defaultVal
	}
	val, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return val
}
