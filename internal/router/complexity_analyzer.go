package router

import (
	"strings"
	"unicode/utf8"
)

// ComplexityResult 复杂度分析结果
type ComplexityResult struct {
	Score       int    // 1-10 复杂度评分
	Category    string // 简单/中等/复杂
	Reason      string // 判定原因
	Indicators  []string // 触发的指标
}

// SemanticComplexityAnalysis 基于语义特征的复杂度分析
// 专注于用户请求本身的特征，不受 OpenClaw 内部机制干扰
func SemanticComplexityAnalysis(content string) ComplexityResult {
	result := ComplexityResult{
		Score:      5, // 默认中等
		Category:   "中等",
		Reason:     "默认复杂度",
		Indicators: []string{},
	}

	if content == "" {
		result.Score = 1
		result.Category = "简单"
		result.Reason = "空内容"
		return result
	}

	score := 0
	indicators := []string{}

	// 1. 内容长度评分 (max 3 points)
	charCount := utf8.RuneCountInString(content)
	if charCount > 1000 {
		score += 3
		indicators = append(indicators, "长文本(1000+字符)")
	} else if charCount > 300 {
		score += 2
		indicators = append(indicators, "中等文本(300+字符)")
	} else if charCount > 50 {
		score += 1
		indicators = append(indicators, "短文本(50+字符)")
	}

	// 2. 代码特征 (max 2 points)
	if hasCodeBlock(content) {
		score += 2
		indicators = append(indicators, "包含代码块")
	}

	// 3. 任务复杂度关键词 (max 3 points)
	complexScore := countComplexityKeywords(content)
	score += complexScore
	if complexScore > 0 {
		indicators = append(indicators, "复杂任务关键词")
	}

	// 4. 多步骤/结构化请求 (max 2 points)
	if hasMultiStepIndicator(content) {
		score += 2
		indicators = append(indicators, "多步骤/结构化请求")
	}

	// 5. 简单查询减负 (min -2 points)
	simpleScore := countSimpleQueryKeywords(content)
	score -= simpleScore
	if simpleScore > 0 {
		indicators = append(indicators, "简单查询关键词")
	}

	// 最终评分映射
	result.Score = normalizeScore(score)
	result.Category = scoreToCategory(result.Score)
	result.Reason = generateReason(charCount, indicators)
	result.Indicators = indicators

	return result
}

// hasCodeBlock 检查是否包含代码块
func hasCodeBlock(content string) bool {
	markers := []string{"```", "`", "code", "function", "class", "def ", "func "}
	contentLower := strings.ToLower(content)
	for _, marker := range markers {
		if strings.Contains(contentLower, marker) {
			return true
		}
	}
	return false
}

// countComplexityKeywords 统计复杂任务关键词
func countComplexityKeywords(content string) int {
	keywords := []string{
		// 设计/架构
		"设计", "架构", "design", "architecture",
		// 实现/开发
		"实现", "开发", "implement", "develop", "build",
		// 分析/评测
		"分析", "评测", "对比", "analyze", "compare", "evaluate",
		// 优化/重构
		"优化", "重构", "optimize", "refactor", "improve",
		// 问题排查
		"排查", "debug", "troubleshoot", "定位", "解决",
		// 报告/文档
		"报告", "文档", "report", "document", "summary",
		// 创意/生成
		"创作", "生成", "create", "generate", "write",
		// 复杂推理
		"推理", "证明", "推导", "reasoning", "prove",
	}

	contentLower := strings.ToLower(content)
	count := 0
	for _, kw := range keywords {
		if strings.Contains(contentLower, kw) {
			count++
			if count >= 3 { // max 3 points
				return 3
			}
		}
	}
	return count
}

// hasMultiStepIndicator 检查是否为多步骤请求
func hasMultiStepIndicator(content string) bool {
	indicators := []string{
		"步骤", "step", "阶段", "phase",
		"首先", "然后", "接着", "最后",
		"first", "then", "next", "finally",
		"1.", "2.", "3.", "(1)", "(2)", "(3)",
	}

	contentLower := strings.ToLower(content)
	for _, ind := range indicators {
		if strings.Contains(contentLower, ind) {
			return true
		}
	}
	return false
}

// countSimpleQueryKeywords 统计简单查询关键词（用于减分）
func countSimpleQueryKeywords(content string) int {
	keywords := []string{
		"你好", "hello", "hi",
		"天气", "weather",
		"时间", "time", "几点",
		"日期", "date", "今天",
		"谢谢", "thanks", "thank you",
		"再见", "bye",
		"吗", "?", "？", // 疑问词
	}

	contentLower := strings.ToLower(content)
	count := 0
	for _, kw := range keywords {
		if strings.Contains(contentLower, kw) {
			count++
			if count >= 2 { // max -2 points
				return 2
			}
		}
	}
	return count
}

// normalizeScore 将分数归一化到 1-10
func normalizeScore(score int) int {
	// 基础分 5，加上得分
	final := 5 + score
	if final < 1 {
		final = 1
	}
	if final > 10 {
		final = 10
	}
	return final
}

// scoreToCategory 评分转分类
func scoreToCategory(score int) string {
	switch {
	case score <= 3:
		return "简单"
	case score <= 6:
		return "中等"
	default:
		return "复杂"
	}
}

// generateReason 生成判定原因
func generateReason(charCount int, indicators []string) string {
	reason := "文本"
	switch {
	case charCount > 500:
		reason += "较长"
	case charCount > 100:
		reason += "适中"
	default:
		reason += "较短"
	}

	if len(indicators) > 0 {
		reason += "，包含" + strings.Join(indicators[:min(2, len(indicators))], "、")
	}

	return reason
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
