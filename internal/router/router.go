// internal/router/router.go - 路由决策模块
//
// 该模块负责根据请求特征和配置策略，决定使用哪个模型处理请求。
// 支持以下路由策略:
//   1. Header 强制路由: 通过 X-Force-Model 头指定模型
//   2. 配置 Bypass: 直接路由到默认模型（跳过复杂度分析）
//   3. 默认路由: 当前版本默认路由到 Small 模型
//
// 未来版本将添加基于 Fast 模型的智能复杂度分析

package router

import (
	"fmt"     // 格式化错误信息
	"strings" // 字符串处理

	"myrouter/internal/config" // 配置模块
	"myrouter/pkg/models"      // 请求模型定义
)

// ========== 模型名称常量 ==========

// 模型标识常量
// 用于统一标识 Fast（分析）、Small（轻量）、Big（强力）三种模型
const (
	ModelFast  = "fast"  // 快速模型，用于复杂度分析
	ModelSmall = "small" // 小型模型，成本和速度的平衡
	ModelBig   = "big"   // 大型模型，最强能力
)

// ========== 核心数据结构 ==========

// Decision 路由决策结果
// 包含路由器对请求的最终决策信息
type Decision struct {
	// SelectedModel 选中的模型标识
	// 可选值: ModelFast, ModelSmall, ModelBig
	SelectedModel string `json:"selected_model"`

	// TargetConfig 目标模型的详细配置
	// 内部使用，不序列化到 JSON
	TargetConfig *config.ModelConfig `json:"-"`

	// ComplexityScore 复杂度评分 (1-10)
	// 用于说明为什么选择该模型
	ComplexityScore int `json:"complexity_score"`

	// Reason 路由决策的原因说明
	// 用于调试和日志记录
	Reason string `json:"reason"`

	// Bypassed 是否跳过了复杂度分析
	// true 表示直接路由，未经过 Fast 模型分析
	Bypassed bool `json:"bypassed"`
}

// Context 路由上下文
// 包含做出路由决策所需的全部信息
type Context struct {
	// RequestID 请求唯一标识
	// 用于日志追踪和调试
	RequestID string

	// ForceModel 强制指定的模型
	// 来自 HTTP 头 X-Force-Model
	ForceModel string

	// ReturnRouting 是否返回路由信息
	// 来自 HTTP 头 X-Return-Routing
	ReturnRouting bool

	// OriginalRequest 原始聊天完成请求
	// 包含消息内容、参数等信息
	OriginalRequest *models.ChatCompletionRequest
}

// Router 路由器实例
type Router struct {
	// config 全局配置引用
	config *config.Config
}

// ========== 路由器初始化 ==========

// New 创建新的路由器实例
//
// 参数:
//   - cfg: 全局配置对象
//
// 返回:
//   - *Router: 新创建的路由器
//
// 使用示例:
//   router := router.New(cfg)
//   decision, err := router.MakeDecision(ctx)
func New(cfg *config.Config) *Router {
	return &Router{config: cfg}
}

// ========== 核心路由逻辑 ==========

// MakeDecision 做出路由决策
//
// 这是路由器的核心方法，按照以下优先级顺序决策:
// 1. 检查 X-Force-Model 头（强制路由）
// 2. 检查配置 bypass_fast_model（配置绕过）
// 3. 默认路由到 Small 模型
//
// 参数:
//   - ctx: 路由上下文，包含请求信息和配置
//
// 返回:
//   - *Decision: 路由决策结果
//   - error: 如果决策失败返回错误（如指定了未配置的模型）
//
// 决策流程图:
//
//	                    ┌─────────────────┐
//	                    │   收到请求       │
//	                    └────────┬────────┘
//	                             ▼
//	              ┌──────────────────────────────┐
//	         是   │ X-Force-Model 头存在且有效？  │──────▶ 使用该模型（Bypass）
//	              └─────────────┬────────────────┘
//	                            │ 否
//	                            ▼
//	              ┌──────────────────────────────┐
//	         是   │ bypass_fast_model = true?    │──────▶ 使用 DefaultModel（Bypass）
//	              └─────────────┬────────────────┘
//	                            │ 否
//	                            ▼
//	                    ┌───────────────┐
//	                    │ 路由到 Small  │
//	                    │ 模型（Phase 1）│
//	                    └───────────────┘
func (r *Router) MakeDecision(ctx Context) (*Decision, error) {
	// 预先计算复杂度评分（所有路由路径都会使用）
	complexity := CalculateComplexity(ctx)

	// ========== 步骤 1: 检查 Header 强制路由 ==========
	// X-Force-Model 头允许客户端直接指定要使用的模型
	// 这绕过了所有自动路由逻辑
	if ctx.ForceModel != "" && ctx.ForceModel != "default" {
		// 验证请求的模型是否已配置
		modelCfg := r.config.GetModelConfig(ctx.ForceModel)
		if modelCfg == nil || modelCfg.APIBase == "" {
			return nil, fmt.Errorf("invalid X-Force-Model: %s (model not configured)", ctx.ForceModel)
		}

		// 返回强制路由决策
		return &Decision{
			SelectedModel:   ctx.ForceModel,
			TargetConfig:    modelCfg,
			ComplexityScore: complexity,
			Reason:          fmt.Sprintf("Header X-Force-Model=%s", ctx.ForceModel),
			Bypassed:        true,
		}, nil
	}

	// ========== 步骤 2: 检查 Config Bypass ==========
	// 如果配置中设置了 bypass_fast_model = true
	// 直接路由到默认模型，不经过复杂度分析
	if r.config.Router.BypassFastModel {
		// 确定默认模型（配置中指定或使用保守默认值）
		defaultModel := r.config.Router.DefaultModel
		if defaultModel == "" {
			defaultModel = ModelBig // 保守策略：未指定时使用 Big 模型
		}

		// 获取默认模型配置
		modelCfg := r.config.GetModelConfig(defaultModel)
		if modelCfg == nil || modelCfg.APIBase == "" {
			// 如果默认模型未配置，尝试另一个模型作为后备
			if defaultModel == ModelBig {
				defaultModel = ModelSmall
			} else {
				defaultModel = ModelBig
			}
			modelCfg = r.config.GetModelConfig(defaultModel)
			if modelCfg == nil || modelCfg.APIBase == "" {
				return nil, fmt.Errorf("no available model configured")
			}
		}

		// 返回 Bypass 决策
		return &Decision{
			SelectedModel:   defaultModel,
			TargetConfig:    modelCfg,
			ComplexityScore: complexity, // 使用计算的复杂度
			Reason:          fmt.Sprintf("Config bypass_fast_model=true, route to %s", defaultModel),
			Bypassed:        true,
		}, nil
	}

	// ========== 步骤 3: Phase 1 默认路由 ==========
	// Phase 1: 默认路由到 Small 模型
	// Phase 2: 将在此处调用 Fast 模型进行复杂度分析

	// 首先尝试 Small 模型
	modelCfg := r.config.GetModelConfig(ModelSmall)
	if modelCfg == nil || modelCfg.APIBase == "" {
		// Small 未配置，回退到 Big 模型
		modelCfg = r.config.GetModelConfig(ModelBig)
		if modelCfg == nil || modelCfg.APIBase == "" {
			// 没有任何模型可用
			return nil, fmt.Errorf("no model configured")
		}

		// 回退到 Big 模型
		return &Decision{
			SelectedModel:   ModelBig,
			TargetConfig:    modelCfg,
			ComplexityScore: complexity,
			Reason:          "Small model not configured, fallback to Big",
			Bypassed:        false,
		}, nil
	}

	// 默认路由到 Small 模型
	return &Decision{
		SelectedModel:   ModelSmall,
		TargetConfig:    modelCfg,
		ComplexityScore: complexity,
		Reason:          "Phase 1 default routing to small model",
		Bypassed:        false,
	}, nil
}

// ========== 辅助工具函数 ==========

// ParseForceModel 从字符串解析强制模型参数
//
// 参数:
//   - s: 输入字符串（如 "fast", "small", "big", "default"）
//
// 返回:
//   - 标准化后的模型名称
//   - 如果无效返回空字符串
//
// 有效值:
//   - "fast", "small", "big", "default"
//   - 大小写不敏感
func ParseForceModel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case ModelFast, ModelSmall, ModelBig, "default":
		return s
	default:
		return "" // 无效值
	}
}

// ShouldReturnRouting 判断是否应该在响应中返回路由信息
//
// 参数:
//   - s: X-Return-Routing 头的值
//
// 返回:
//   - true: 如果值表示"是"
//   - false: 其他情况
//
// 有效值:
//   - "true", "1", "yes"
//   - 大小写不敏感
func ShouldReturnRouting(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "true" || s == "1" || s == "yes"
}

// CalculateComplexity 计算请求复杂度评分 (1-10)
//
// 基于以下因素计算:
//   - 消息历史长度
//   - 最后一条消息长度
//   - 是否包含代码片段
//   - 是否包含工具调用
//
// 参数:
//   - ctx: 路由上下文
//
// 返回:
//   - 复杂度评分 (1-10)
func CalculateComplexity(ctx Context) int {
	req := ctx.OriginalRequest
	if req == nil {
		return 5 // 默认中等复杂度
	}

	score := 0

	// 1. 消息历史长度评分 (最多3分)
	msgCount := len(req.Messages)
	if msgCount > 10 {
		score += 3
	} else if msgCount > 5 {
		score += 2
	} else if msgCount > 2 {
		score += 1
	}

	// 2. 最后一条消息长度评分 (最多3分)
	if len(req.Messages) > 0 {
		lastMsg := req.Messages[len(req.Messages)-1]
		if content, ok := lastMsg.Content.(string); ok {
			contentLen := len(content)
			if contentLen > 2000 {
				score += 3
			} else if contentLen > 500 {
				score += 2
			} else if contentLen > 100 {
				score += 1
			}
		}
	}

	// 3. 工具调用评分 (最多2分)
	if len(req.Tools) > 0 {
		score += 2
	}

	// 4. 系统提示词复杂度 (最多2分)
	for _, msg := range req.Messages {
		if msg.Role == "system" {
			if content, ok := msg.Content.(string); ok {
				// 检查是否包含复杂指令（代码、分析等关键词）
				lowerContent := strings.ToLower(content)
				if strings.Contains(lowerContent, "code") ||
					strings.Contains(lowerContent, "分析") ||
					strings.Contains(lowerContent, "详细") ||
					strings.Contains(lowerContent, "步骤") {
					score += 2
					break
				}
			}
		}
	}

	// 确保评分在 1-10 范围内
	if score < 1 {
		score = 1
	}
	if score > 10 {
		score = 10
	}

	return score
}
