// internal/config/config.go - 配置管理模块
//
// 该模块负责配置文件的加载、解析、验证和默认值设置。
// 支持 YAML 格式的配置文件，以及环境变量替换。
//
// 环境变量语法:
//   - ${VAR}         : 使用 VAR 环境变量的值
//   - ${VAR:default} : 如果 VAR 未设置，使用默认值
//
// 示例配置:
//   api_key: ${API_KEY:sk-default}
//   api_base: ${API_BASE:https://api.openai.com}

package config

import (
	"fmt"       // 格式化错误信息
	"os"        // 读取环境变量和文件
	"regexp"    // 正则表达式匹配环境变量
	"strings"   // 字符串操作

	"gopkg.in/yaml.v3" // YAML 解析库
)

// envVarRegex 匹配 ${VAR} 或 ${VAR:default} 格式的环境变量
// 使用包级变量避免每次调用时重复编译正则表达式
var envVarRegex = regexp.MustCompile(`\$\{(\w+)(?::([^}]*))?\}`)

// ========== 配置结构体定义 ==========

// Config 根配置结构体
// 对应配置文件的最顶层，包含所有配置项
type Config struct {
	// Router 路由相关配置
	Router RouterConfig `yaml:"router" json:"router"`
	// Models 三档模型配置（Fast/Small/Big）
	Models ModelsConfig `yaml:"models" json:"models"`
	// Logging 日志配置
	Logging LoggingConfig `yaml:"logging" json:"logging"`
	// Observability 可观测性配置
	Observability ObservabilityConfig `yaml:"observability" json:"observability"`
}

// RouterConfig 路由配置
// 控制请求如何被路由到不同的模型
type RouterConfig struct {
	// ComplexityThreshold 复杂度阈值 (1-10)
	// 用于判断请求应该使用 Small 还是 Big 模型
	// 值越高，越倾向于使用 Big 模型
	ComplexityThreshold int `yaml:"complexity_threshold" json:"complexity_threshold"`

	// ReturnRoutingReason 是否返回路由原因
	// 如果为 true，响应中会包含路由决策的详细信息
	ReturnRoutingReason bool `yaml:"return_routing_reason" json:"return_routing_reason"`

	// BypassFastModel 是否跳过 Fast 模型
	// 如果为 true，直接路由到 DefaultModel，不经过复杂度分析
	BypassFastModel bool `yaml:"bypass_fast_model" json:"bypass_fast_model"`

	// DefaultModel 默认模型选择
	// 可选值: "small" 或 "big"
	// 用于 Bypass 模式或作为后备方案
	DefaultModel string `yaml:"default_model" json:"default_model"`

	// Fallback 降级配置
	// 当主模型失败时的重试策略
	Fallback FallbackConfig `yaml:"fallback" json:"fallback"`
}

// FallbackConfig 降级/重试配置
// 定义当请求失败时的处理策略
type FallbackConfig struct {
	// Enabled 是否启用降级机制
	Enabled bool `yaml:"enabled" json:"enabled"`

	// RetryOnEmpty 当返回空响应时是否重试
	RetryOnEmpty bool `yaml:"retry_on_empty" json:"retry_on_empty"`

	// RetryOnError 当发生错误时是否重试
	RetryOnError bool `yaml:"retry_on_error" json:"retry_on_error"`
}

// ModelsConfig 三档模型配置
// 定义 Fast（分析）、Small（轻量）、Big（强力）三种模型的配置
type ModelsConfig struct {
	// Fast 快速模型，用于复杂度分析
	// 需要支持快速响应，适合简单的分类/判断任务
	Fast ModelConfig `yaml:"fast" json:"fast"`

	// Small 小型模型，处理一般复杂度的请求
	// 成本和速度的平衡点
	Small ModelConfig `yaml:"small" json:"small"`

	// Big 大型模型，处理复杂请求
	// 最强能力但成本最高
	Big ModelConfig `yaml:"big" json:"big"`
}

// ModelConfig 单个模型的详细配置
type ModelConfig struct {
	// Name 模型名称
	// 格式: provider/model（如 openai/gpt-4）
	Name string `yaml:"name" json:"name"`

	// APIBase  API 基础 URL
	// 如: https://api.openai.com/v1
	APIBase string `yaml:"api_base" json:"api_base"`

	// APIKey  API 认证密钥
	// 支持环境变量: ${API_KEY}
	APIKey string `yaml:"api_key" json:"api_key"`

	// TimeoutMS  请求超时时间（毫秒）
	// 流式请求通常需要更长的超时
	TimeoutMS int `yaml:"timeout_ms" json:"timeout_ms"`

	// Parameters 模型专属参数
	// 如 temperature, max_tokens 等
	Parameters ModelParameters `yaml:"parameters" json:"parameters"`
}

// ModelParameters 模型推理参数
type ModelParameters struct {
	// Temperature 温度参数 (0-2)
	// 控制输出的随机性，越低越确定
	// 使用 -1 作为未设置的标记（因为 0 是有效值）
	Temperature float64 `yaml:"temperature" json:"temperature"`

	// MaxTokens 最大生成 token 数
	// 限制模型输出的长度
	MaxTokens int `yaml:"max_tokens" json:"max_tokens"`

	// TopP 核采样参数 (0-1)
	// 控制输出的多样性
	TopP float64 `yaml:"top_p,omitempty" json:"top_p,omitempty"`
}

// LoggingConfig 日志配置
type LoggingConfig struct {
	// Level 日志级别
	// 可选值: "debug", "info", "warn", "error"
	// 默认: "info"
	Level string `yaml:"level" json:"level"`

	// LogDir 日志文件存放目录
	// 默认: "logs"
	LogDir string `yaml:"log_dir" json:"log_dir"`

	// ContentLog 内容日志配置
	ContentLog ContentLogConfig `yaml:"content_log" json:"content_log"`
}

// ContentLogConfig 内容日志配置
type ContentLogConfig struct {
	// Enabled 是否启用内容日志
	// 默认: false
	Enabled bool `yaml:"enabled" json:"enabled"`

	// Filename 内容日志文件名
	// 默认: "content.log"
	Filename string `yaml:"filename" json:"filename"`
}

// ObservabilityConfig 可观测性配置
type ObservabilityConfig struct {
	// Enabled 是否启用可观测性
	Enabled bool `yaml:"enabled" json:"enabled"`
	// DashboardAddr Dashboard监听地址
	DashboardAddr string `yaml:"dashboard_addr" json:"dashboard_addr"`
	// DBPath SQLite数据库路径
	DBPath string `yaml:"db_path" json:"db_path"`
	// Retention 原始数据保留时长
	Retention string `yaml:"retention" json:"retention"`
	// MaxRequests 内存保留请求数（已废弃，保留兼容）
	MaxRequests int `yaml:"max_requests" json:"max_requests"`
	// SnapshotInterval 快照更新间隔
	SnapshotInterval string `yaml:"snapshot_interval" json:"snapshot_interval"`
}

// ========== 配置加载函数 ==========

// Load 从文件加载配置
//
// 参数:
//   - path: 配置文件路径
//
// 返回:
//   - *Config: 解析后的配置对象
//   - error: 如果加载失败返回错误
//
// 处理流程:
// 1. 读取文件内容
// 2. 替换环境变量
// 3. 解析 YAML
// 4. 验证配置
// 5. 设置默认值
func Load(path string) (*Config, error) {
	// 步骤 1: 读取配置文件
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	// 步骤 2: 替换环境变量
	// 支持 ${VAR} 和 ${VAR:default} 语法
	expanded := expandEnvVars(string(data))

	// 步骤 3: 解析 YAML
	var cfg Config
	if err := yaml.Unmarshal([]byte(expanded), &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// 步骤 4: 验证配置有效性
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("config validation failed: %w", err)
	}

	// 步骤 5: 设置默认值
	cfg.SetDefaults()

	return &cfg, nil
}

// expandEnvVars 替换字符串中的环境变量
//
// 支持的语法:
//   - ${VAR}         : 替换为环境变量 VAR 的值，未设置则替换为空字符串
//   - ${VAR:default} : 替换为环境变量 VAR 的值，未设置则使用 default
//
// 使用包级变量 envVarRegex 避免重复编译正则表达式
func expandEnvVars(input string) string {
	return envVarRegex.ReplaceAllStringFunc(input, func(match string) string {
		// 提取子匹配组
		submatches := envVarRegex.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match // 匹配失败，原样返回
		}

		// submatches[1] 是变量名
		varName := submatches[1]

		// submatches[2] 是默认值（可能为空）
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

// ========== 配置验证和默认值 ==========

// Validate 验证配置的有效性
//
// 检查项:
//   - 至少配置了一个模型（Small 或 Big）
//   - DefaultModel 必须是 "small" 或 "big"
//   - ComplexityThreshold 必须在 1-10 范围内
//
// 返回错误如果验证失败
func (c *Config) Validate() error {
	// 验证至少有一个模型配置
	// Fast 模型是可选的（用于复杂度分析）
	if c.Models.Small.APIBase == "" && c.Models.Big.APIBase == "" {
		return fmt.Errorf("at least one of small or big model must be configured")
	}

	// 验证默认模型设置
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

// SetDefaults 为未设置的配置项设置默认值
//
// 默认规则:
//   - ComplexityThreshold: 5（中等阈值）
//   - DefaultModel: "big"（保守策略）
//   - Small Timeout: 30秒
//   - Big Timeout: 120秒
//   - Fast Timeout: 5秒
//   - Temperature: 0.7
//   - LogLevel: "info"
//   - LogDir: "logs"
//   - ContentLogFilename: "content.log"
func (c *Config) SetDefaults() {
	// 路由配置默认值
	if c.Router.ComplexityThreshold == 0 {
		c.Router.ComplexityThreshold = 5
	}
	if c.Router.DefaultModel == "" {
		// 保守策略：默认使用 Big 模型
		c.Router.DefaultModel = "big"
	}

	// 模型超时默认值
	if c.Models.Small.TimeoutMS == 0 {
		c.Models.Small.TimeoutMS = 30000 // 30秒
	}
	if c.Models.Big.TimeoutMS == 0 {
		c.Models.Big.TimeoutMS = 120000 // 120秒
	}
	if c.Models.Fast.TimeoutMS == 0 {
		c.Models.Fast.TimeoutMS = 5000 // 5秒
	}

	// 模型参数默认值
	if c.Models.Small.Parameters.Temperature == -1 {
		c.Models.Small.Parameters.Temperature = 0.7
	}
	if c.Models.Big.Parameters.Temperature == -1 {
		c.Models.Big.Parameters.Temperature = 0.7
	}

	// 可观测性配置默认值
	if !c.Observability.Enabled {
		c.Observability.Enabled = true
	}
	if c.Observability.DashboardAddr == "" {
		c.Observability.DashboardAddr = ":8081"
	}
	if c.Observability.MaxRequests == 0 {
		c.Observability.MaxRequests = 1000
	}

	// 日志配置默认值
	if c.Logging.Level == "" {
		c.Logging.Level = "info"
	}
	if c.Logging.LogDir == "" {
		c.Logging.LogDir = "logs"
	}
	if c.Logging.ContentLog.Filename == "" {
		c.Logging.ContentLog.Filename = "content.log"
	}
}

// ========== 辅助方法 ==========

// GetModelConfig 获取指定模型的配置
//
// 参数:
//   - name: 模型名称（"fast", "small", "big"）
//
// 返回:
//   - *ModelConfig: 模型配置指针
//   - nil: 如果模型名称无效
func (c *Config) GetModelConfig(name string) *ModelConfig {
	// 统一转小写进行比较
	switch strings.ToLower(name) {
	case "fast":
		return &c.Models.Fast
	case "small":
		return &c.Models.Small
	case "big":
		return &c.Models.Big
	default:
		return nil // 无效的模型名称
	}
}

// String 返回配置的字符串表示（用于日志输出）
//
// 注意: API Key 会被脱敏，不会直接输出
//
// 返回:
//   - 格式化的配置摘要字符串
func (c *Config) String() string {
	var sb strings.Builder

	// 输出路由配置
	sb.WriteString(fmt.Sprintf("Router: threshold=%d, bypass=%v, default=%s\n",
		c.Router.ComplexityThreshold, c.Router.BypassFastModel, c.Router.DefaultModel))

	// 输出各模型配置（只显示名称和基础 URL）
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

// GetTimeoutDuration 获取超时时间（毫秒）
//
// 返回:
//   - 配置的超时时间（毫秒）
//   - 如果未设置，返回默认值 30000（30秒）
//
// 使用场景:
//   - 创建 HTTP 客户端时设置超时
func (m *ModelConfig) GetTimeoutDuration() int {
	if m.TimeoutMS <= 0 {
		return 30000 // 默认 30 秒
	}
	return m.TimeoutMS
}
