// internal/router/router.go
package router

import (
	"fmt"
	"strings"

	"myrouter/internal/config"
	"myrouter/pkg/models"
)

// Decision 路由决策结果
type Decision struct {
	SelectedModel   string              `json:"selected_model"`   // "fast", "small", "big"
	TargetConfig    *config.ModelConfig `json:"-"`                // 目标模型配置（内部使用）
	ComplexityScore int                 `json:"complexity_score"` // 复杂度评分
	Reason          string              `json:"reason"`           // 路由原因
	Bypassed        bool                `json:"bypassed"`        // 是否 Bypass
}

// Context 路由上下文
type Context struct {
	RequestID       string
	ForceModel      string // 来自 Header X-Force-Model
	ReturnRouting   bool   // 来自 Header X-Return-Routing
	OriginalRequest *models.ChatCompletionRequest
}

// Router 路由器
type Router struct {
	config *config.Config
}

// New 创建路由器
func New(cfg *config.Config) *Router {
	return &Router{config: cfg}
}

// MakeDecision 做出路由决策
func (r *Router) MakeDecision(ctx Context) (*Decision, error) {
	// 1. 检查 Header 强制路由
	if ctx.ForceModel != "" && ctx.ForceModel != "default" {
		modelCfg := r.config.GetModelConfig(ctx.ForceModel)
		if modelCfg == nil || modelCfg.APIBase == "" {
			return nil, fmt.Errorf("invalid X-Force-Model: %s (model not configured)", ctx.ForceModel)
		}
		
		return &Decision{
			SelectedModel:   ctx.ForceModel,
			TargetConfig:    modelCfg,
			ComplexityScore: 0,
			Reason:          fmt.Sprintf("Header X-Force-Model=%s", ctx.ForceModel),
			Bypassed:        true,
		}, nil
	}
	
	// 2. 检查 Config Bypass
	if r.config.Router.BypassFastModel {
		defaultModel := r.config.Router.DefaultModel
		if defaultModel == "" {
			defaultModel = "big" // 保守策略
		}
		
		modelCfg := r.config.GetModelConfig(defaultModel)
		if modelCfg == nil || modelCfg.APIBase == "" {
			// 如果默认模型未配置，尝试另一个
			if defaultModel == "big" {
				defaultModel = "small"
			} else {
				defaultModel = "big"
			}
			modelCfg = r.config.GetModelConfig(defaultModel)
			if modelCfg == nil || modelCfg.APIBase == "" {
				return nil, fmt.Errorf("no available model configured")
			}
		}
		
		return &Decision{
			SelectedModel:   defaultModel,
			TargetConfig:    modelCfg,
			ComplexityScore: 0,
			Reason:          fmt.Sprintf("Config bypass_fast_model=true, route to %s", defaultModel),
			Bypassed:        true,
		}, nil
	}
	
	// 3. Phase 1: 默认路由到 Small（后续接入 Fast 模型分析）
	// Phase 2: 此处调用 Fast 模型进行复杂度分析
	modelCfg := r.config.GetModelConfig("small")
	if modelCfg == nil || modelCfg.APIBase == "" {
		// Small 未配置，回退到 Big
		modelCfg = r.config.GetModelConfig("big")
		if modelCfg == nil || modelCfg.APIBase == "" {
			return nil, fmt.Errorf("no model configured")
		}
		return &Decision{
			SelectedModel:   "big",
			TargetConfig:    modelCfg,
			ComplexityScore: 0,
			Reason:          "Small model not configured, fallback to Big",
			Bypassed:        false,
		}, nil
	}
	
	return &Decision{
		SelectedModel:   "small",
		TargetConfig:    modelCfg,
		ComplexityScore: 0,
		Reason:          "Phase 1 default routing to small model",
		Bypassed:        false,
	}, nil
}

// ParseForceModel 从字符串解析强制模型
func ParseForceModel(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "fast", "small", "big", "default":
		return s
	default:
		return ""
	}
}

// ShouldReturnRouting 判断是否返回路由信息
func ShouldReturnRouting(s string) bool {
	s = strings.ToLower(strings.TrimSpace(s))
	return s == "true" || s == "1" || s == "yes"
}
