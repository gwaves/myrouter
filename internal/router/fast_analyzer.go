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
	"myrouter/internal/logger"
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
		historyLen: 3, // 默认使用最近 3 轮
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
	totalStart := time.Now()
	msgCount := len(messages)

	logger.Debug("[FastAnalyzer] Start analysis: messages=%d", msgCount)

	if len(messages) == 0 {
		logger.Debug("[FastAnalyzer] Empty messages, total time=%v", time.Since(totalStart))
		return &FastAnalysisResult{
			IsRelatedToHistory: false,
			CurrentComplexity:  1,
			Reason:             "无消息内容",
		}, nil
	}

	// 提取原始用户内容（用于日志对比）
	stepStart := time.Now()
	rawContent := extractLastUserContentRaw(messages)
	logger.Debug("[FastAnalyzer] Raw user content: len=%d, content=%s", len(rawContent), rawContent)

	// 提取清理后的用户问题（给 Fast 模型）
	currentQuestion := ExtractLastUserContent(messages)
	extractTime := time.Since(stepStart)
	if currentQuestion == "" {
		logger.Warn("[FastAnalyzer] Empty user content after cleaning")
		return &FastAnalysisResult{
			IsRelatedToHistory: false,
			CurrentComplexity:  1,
			Reason:             "当前用户内容为空",
		}, nil
	}
	logger.Debug("[FastAnalyzer] Cleaned user content: len=%d, time=%v", len(currentQuestion), extractTime)

	// 构建历史对话摘要
	stepStart = time.Now()
	historySummary := fa.buildHistorySummary(messages)
	logger.Debug("[FastAnalyzer] Build history summary: len=%d, time=%v", len(historySummary), time.Since(stepStart))

	// 构建分析 Prompt
	stepStart = time.Now()
	prompt := fa.buildAnalysisPrompt(historySummary, currentQuestion)
	logger.Debug("[FastAnalyzer] Build prompt: len=%d, time=%v", len(prompt), time.Since(stepStart))

	// 调用 Fast 模型
	stepStart = time.Now()
	logger.Debug("[FastAnalyzer] Calling Fast model: model=%s, promptLen=%d", fa.modelCfg.Name, len(prompt))
	result, err := fa.callFastModel(ctx, prompt)
	callTime := time.Since(stepStart)
	if err != nil {
		logger.Error("[FastAnalyzer] Fast model call failed: time=%v, error=%v", callTime, err)
		return nil, fmt.Errorf("fast model analysis failed: %w", err)
	}

	logger.Info("[FastAnalyzer] Analysis complete: related=%v, complexity=%d, reason=%s, total=%v",
		result.IsRelatedToHistory, result.CurrentComplexity, result.Reason, time.Since(totalStart))

	return result, nil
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
				// 清理飞书元数据等
				content = cleanMemoryInjection(content)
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
	return fmt.Sprintf(`判断用户当前问题是否需要结合历史对话理解。

历史对话（最近%d轮）：
%s

当前问题：%s

任务：
1. 判断当前问题是否与历史相关（is_related_to_history）
   - true: 追问、澄清、指代、延续前文话题
   - false: 全新独立问题
2. 评估当前问题复杂度（current_complexity，1-10）
   - 1-3: 问候、简单事实查询
   - 4-6: 解释、分析
   - 7-10: 代码生成、系统设计、复杂推理

直接输出JSON，禁止思考：
{"is_related_to_history":true/false,"current_complexity":数字,"reason":"一句话理由"}`,
		fa.historyLen,
		truncate(historySummary, 400),
		truncate(currentQuestion, 200))
}

// callFastModel 调用 Fast 模型进行分析
func (fa *FastAnalyzer) callFastModel(ctx context.Context, prompt string) (*FastAnalysisResult, error) {
	callStart := time.Now()

	// 构建请求
	reqBody := map[string]interface{}{
		"model": fa.modelCfg.Name,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature":     0.1,   // 低温度，结果更稳定
		"max_tokens":      64,    // 严格限制输出长度，强制简短回答
		"enable_thinking": false, // 关闭 thinking/reasoning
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
	req.Header.Set("x-bf-passthrough-extra-params", "true") // 让 Bifrost 透传 enable_thinking 等参数

	// 发送请求
	resp, err := fa.client.Do(req)
	if err != nil {
		logger.Error("[FastAnalyzer] Fast model request failed: error=%v", err)
		return nil, fmt.Errorf("fast model request failed: %w", err)
	}
	defer resp.Body.Close()

	// 读取响应
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		logger.Error("[FastAnalyzer] Fast model returned non-200 status: status=%d, body=%s", resp.StatusCode, string(body))
		return nil, fmt.Errorf("fast model returned non-200 status: %d", resp.StatusCode)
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
	choice := chatResp.Choices[0]
	content := extractContentText(choice.Message.Content)

	// 解析 JSON 结果
	result, err := parseFastAnalysisResult(content)
	if err != nil {
		logger.Error("[FastAnalyzer] Failed to parse analysis result: error=%v, content=%s", err, content)
		return nil, fmt.Errorf("failed to parse analysis result: %w", err)
	}

	logger.Debug("[FastAnalyzer] callFastModel complete: time=%v", time.Since(callStart))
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
