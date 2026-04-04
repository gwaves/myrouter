package router

import (
	"encoding/json"
	"regexp"
	"strings"

	"myrouter/pkg/models"
)

// ExtractLastUserContent 提取最后一轮用户的真实发言（清理后）
// 过滤掉：
// - memory 注入内容
// - tool_result 工具返回
// - system 提示词
// - 飞书元数据
// - 历史对话
// 只保留最后一轮 role=user 的纯文本内容
func ExtractLastUserContent(messages []models.ChatMessage) string {
	if len(messages) == 0 {
		return ""
	}

	// 从后往前找最后一个 role=user 的消息
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != "user" {
			continue
		}

		content := extractContentText(msg.Content)
		if content != "" {
			// 清理可能的记忆注入标记
			content = cleanMemoryInjection(content)
			return strings.TrimSpace(content)
		}
	}

	return ""
}

// extractLastUserContentRaw 提取原始用户内容（不做清理，仅用于日志对比）
func extractLastUserContentRaw(messages []models.ChatMessage) string {
	if len(messages) == 0 {
		return ""
	}

	// 从后往前找最后一个 role=user 的消息
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg.Role != "user" {
			continue
		}

		content := extractContentText(msg.Content)
		if content != "" {
			return strings.TrimSpace(content)
		}
	}

	return ""
}

// extractContentText 从 Content 字段提取纯文本
func extractContentText(content any) string {
	if content == nil {
		return ""
	}

	// 情况1: 纯字符串
	if text, ok := content.(string); ok {
		return text
	}

	// 情况2: JSON 数组格式 (OpenAI vision 格式)
	contentBytes, err := json.Marshal(content)
	if err != nil {
		return ""
	}

	var parts []models.ContentPart
	if err := json.Unmarshal(contentBytes, &parts); err != nil {
		// 尝试作为单个对象解析
		var singlePart models.ContentPart
		if err := json.Unmarshal(contentBytes, &singlePart); err == nil {
			if singlePart.Type == "text" {
				return singlePart.Text
			}
		}
		return ""
	}

	// 只提取 type=text 的内容，过滤 tool_result/image 等
	var texts []string
	for _, part := range parts {
		if part.Type == "text" && part.Text != "" {
			texts = append(texts, part.Text)
		}
	}

	return strings.Join(texts, " ")
}

// cleanMemoryInjection 清理记忆注入标记和飞书元数据
func cleanMemoryInjection(content string) string {
	// 先清理飞书 channel 的元数据
	content = cleanFeishuMetadata(content)

	// OpenClaw 常见的 memory 注入格式：
	// [Memory: ...] 或 <context> ... </context>
	// 这里做简单的启发式清理

	lines := strings.Split(content, "\n")
	var result []string

	for _, line := range lines {
		line = strings.TrimSpace(line)
		// 跳过明显的系统/记忆行
		if isSystemOrMemoryLine(line) {
			continue
		}
		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

// cleanFeishuMetadata 清理飞书 channel 的元数据
func cleanFeishuMetadata(content string) string {
	// 飞书格式：
	// Conversation info (untrusted metadata):\n```json\n{...}\n```
	// Sender (untrusted metadata):\n```json\n{...}\n```
	// [message_id: xxx]\n用户名: 真实内容

	// 使用正则表达式移除 Conversation info 块
	// 匹配 "Conversation info (untrusted metadata):" 到下一个 "```" 之间的内容
	re1 := regexp.MustCompile(`(?s)Conversation info \(untrusted metadata\):\s*\n?\s*\x60\x60\x60[\w]*\n.*?\x60\x60\x60\s*\n?`)
	content = re1.ReplaceAllString(content, "")

	// 使用正则表达式移除 Sender 信息块
	re2 := regexp.MustCompile(`(?s)Sender \(untrusted metadata\):\s*\n?\s*\x60\x60\x60[\w]*\n.*?\x60\x60\x60\s*\n?`)
	content = re2.ReplaceAllString(content, "")

	// 移除 [message_id: xxx] 行和用户名前缀
	lines := strings.Split(content, "\n")
	var result []string
	skipNext := false
	for i, line := range lines {
		if skipNext {
			skipNext = false
			continue
		}
		line = strings.TrimSpace(line)

		// 跳过 message_id 行
		if strings.HasPrefix(line, "[message_id:") {
			// 下一行是 "用户名: 内容"，提取内容部分
			if i+1 < len(lines) {
				nextLine := lines[i+1]
				if idx := strings.Index(nextLine, ": "); idx != -1 {
					result = append(result, strings.TrimSpace(nextLine[idx+2:]))
					skipNext = true
					continue
				}
			}
			continue
		}

		// 跳过空行
		if line == "" {
			continue
		}

		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

// isSystemOrMemoryLine 判断是否为系统或记忆行
func isSystemOrMemoryLine(line string) bool {
	if line == "" {
		return true
	}

	// 常见的注入标记
	markers := []string{
		"[Memory:",
		"<context>",
		"</context>",
		"[System Context]",
		"---",
		"Note:",
		"Context:",
	}

	lowerLine := strings.ToLower(line)
	for _, marker := range markers {
		if strings.HasPrefix(lowerLine, strings.ToLower(marker)) {
			return true
		}
	}

	return false
}
