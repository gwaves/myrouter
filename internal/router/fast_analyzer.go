package router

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

// FastAnalysisResult Fast 模型分析结果
type FastAnalysisResult struct {
	IsRelatedToHistory bool   `json:"is_related_to_history"` // 是否与历史对话相关
	CurrentComplexity  int    `json:"current_complexity"`    // 当前问题复杂度 1-10
	Reason             string `json:"reason"`                // 分析理由
}

// FastAnalyzer Fast 模型分析器
type FastAnalyzer struct {
	client     *http.Client
	modelCfg   *config.ModelConfig
	historyLen int // 使用多少轮历史对话
	cache      *FastAnalysisCache
}

// NewFastAnalyzer 创建新的 Fast 分析器
func NewFastAnalyzer(modelCfg *config.ModelConfig) *FastAnalyzer {
	// 使用配置中的超时时间，默认 5 秒
	timeout := time.Duration(modelCfg.GetTimeoutDuration()) * time.Millisecond
	if timeout <= 0 {
		timeout = 5 * time.Second
	}

	return &FastAnalyzer{
		client: &http.Client{
			Timeout: timeout,
		},
		modelCfg:   modelCfg,
		historyLen: 3,                                           // 默认使用最近 3 轮
		cache:      NewFastAnalysisCache(1000, 5*time.Minute), // 缓存 1000 条，5分钟过期
	}
}

// SetHistoryLen 设置历史对话轮数
func (fa *FastAnalyzer) SetHistoryLen(n int) {
	if n > 0 {
		fa.historyLen = n
	}
}

// Analyze 调用 Fast 模型分析请求复杂度
// 判断当前问题与历史对话的关联性以及当前问题的复杂度
func (fa *FastAnalyzer) Analyze(ctx context.Context, messages []models.ChatMessage) (*FastAnalysisResult, error) {
	if len(messages) == 0 {
		return &FastAnalysisResult{
			IsRelatedToHistory: false,
			CurrentComplexity:  1,
			Reason:             "无消息内容",
		}, nil
	}

	// 提取当前用户问题
	currentQuestion := ExtractLastUserContent(messages)
	if currentQuestion == "" {
		return &FastAnalysisResult{
			IsRelatedToHistory: false,
			CurrentComplexity:  1,
			Reason:             "当前用户内容为空",
		}, nil
	}

	// 计算历史轮数（用于缓存键）
	historyTurns := countUserTurns(messages)

	// 生成缓存键
	cacheKey := HashMessages(currentQuestion, historyTurns)

	// 尝试从缓存获取
	if result, ok := fa.cache.Get(cacheKey); ok {
		return result, nil
	}

	// 构建历史对话摘要
	historySummary := fa.buildHistorySummary(messages)

	// 构建分析 Prompt
	prompt := fa.buildAnalysisPrompt(historySummary, currentQuestion)

	// 调用 Fast 模型
	result, err := fa.callFastModel(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("fast model analysis failed: %w", err)
	}

	// 写入缓存
	fa.cache.Set(cacheKey, result)

	return result, nil
}

// countUserTurns 计算用户对话轮数
func countUserTurns(messages []models.ChatMessage) int {
	count := 0
	for _, msg := range messages {
		if msg.Role == "user" {
			count++
		}
	}
	return count
}

// GetCacheStats 获取缓存统计
func (fa *FastAnalyzer) GetCacheStats() (hits, misses uint64, size int) {
	return fa.cache.Stats()
}

// buildHistorySummary 构建历史对话摘要
func (fa *FastAnalyzer) buildHistorySummary(messages []models.ChatMessage) string {
	// 找到最后一轮 user 消息的位置
	lastUserIdx := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" {
			lastUserIdx = i
			break
		}
	}

	if lastUserIdx < 0 {
		return ""
	}

	// 提取 lastUserIdx 之前的 historyLen 轮对话
	var history []string
	turns := 0
	for i := lastUserIdx - 1; i >= 0 && turns < fa.historyLen; i-- {
		msg := messages[i]
		if msg.Role == "user" || msg.Role == "assistant" {
			content := extractContentText(msg.Content)
			if content != "" {
				// 截断过长的内容
				content = truncate(content, 200)
				history = append([]string{fmt.Sprintf("%s: %s", msg.Role, content)}, history...)
				if msg.Role == "user" {
					turns++
				}
			}
		}
	}

	return strings.Join(history, "\n")
}

// buildAnalysisPrompt 构建分析 Prompt
func (fa *FastAnalyzer) buildAnalysisPrompt(historySummary, currentQuestion string) string {
	return fmt.Sprintf(`你是一个请求复杂度分析器。请分析当前用户问题与历史对话的关系，以及当前问题的复杂度。

历史对话摘要：
%s

当前用户问题：
%s

请按以下维度分析：

1. 上下文关联性（is_related_to_history）：
   - true: 当前问题是对历史对话的延续、追问、澄清或引用
   - false: 当前问题是全新独立的问题，与历史无关

2. 当前问题复杂度（current_complexity，1-10分）：
   - 1-3分: 简单问候、事实查询、简单翻译等（如"你好"、"今天几号"）
   - 4-6分: 概念解释、简单分析、代码审查等
   - 7-10分: 系统设计、代码生成、复杂调试、创意写作等

输出格式（仅JSON，不要有任何其他内容）：
{
  "is_related_to_history": true或false,
  "current_complexity": 整数1-10,
  "reason": "简短分析理由，说明判断依据"
}`,
		historySummary,
		currentQuestion)
}

// callFastModel 调用 Fast 模型进行分析
func (fa *FastAnalyzer) callFastModel(ctx context.Context, prompt string) (*FastAnalysisResult, error) {
	// 构建请求
	reqBody := map[string]interface{}{
		"model": fa.modelCfg.Name,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0.1, // 低温度，结果更稳定
		"max_tokens":  256,
	}

	jsonBody, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// 构建 URL
	targetURL := buildFastModelURL(fa.modelCfg.APIBase)

	// 创建请求
	req, err := http.NewRequestWithContext(ctx, "POST", targetURL, bytes.NewReader(jsonBody))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+fa.modelCfg.APIKey)

	// 发送请求
	resp, err := fa.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fast model request failed: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fast model returned non-200 status: %d, body: %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var chatResp models.ChatCompletionResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}

	if len(chatResp.Choices) == 0 {
		return nil, fmt.Errorf("fast model returned no choices")
	}

	// 提取内容
	content := ""
	if choice := chatResp.Choices[0]; choice.Message.Content != nil {
		content = extractContentText(choice.Message.Content)
	}

	// 解析 JSON 结果
	result, err := parseFastAnalysisResult(content)
	if err != nil {
		return nil, fmt.Errorf("failed to parse analysis result: %w", err)
	}

	return result, nil
}

// parseFastAnalysisResult 解析 Fast 模型返回的 JSON
func parseFastAnalysisResult(content string) (*FastAnalysisResult, error) {
	// 尝试提取 JSON（模型可能会返回 markdown 代码块）
	jsonStr := extractJSON(content)

	var result FastAnalysisResult
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("invalid JSON format: %w", err)
	}

	// 验证范围
	if result.CurrentComplexity < 1 {
		result.CurrentComplexity = 1
	}
	if result.CurrentComplexity > 10 {
		result.CurrentComplexity = 10
	}

	return &result, nil
}

// extractJSON 从可能包含 markdown 的文本中提取 JSON
func extractJSON(content string) string {
	// 尝试提取 ```json ... ``` 代码块
	if idx := strings.Index(content, "```json"); idx != -1 {
		start := idx + 7
		if end := strings.Index(content[start:], "```"); end != -1 {
			return strings.TrimSpace(content[start : start+end])
		}
	}

	// 尝试提取 ``` ... ``` 代码块
	if idx := strings.Index(content, "```"); idx != -1 {
		start := idx + 3
		if end := strings.Index(content[start:], "```"); end != -1 {
			return strings.TrimSpace(content[start : start+end])
		}
	}

	// 直接返回，尝试找到 JSON 的开始
	content = strings.TrimSpace(content)
	if idx := strings.Index(content, "{"); idx != -1 {
		return content[idx:]
	}

	return content
}

// buildFastModelURL 构建 Fast 模型 API URL
func buildFastModelURL(apiBase string) string {
	apiBase = strings.TrimSuffix(apiBase, "/")

	if strings.HasSuffix(apiBase, "/v1/chat/completions") {
		return apiBase
	}
	if strings.HasSuffix(apiBase, "/v1") {
		return apiBase + "/chat/completions"
	}
	return apiBase + "/v1/chat/completions"
}
