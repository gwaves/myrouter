// internal/logger/logger.go - 日志模块
//
// 该模块提供分级日志和内容日志功能：
// 1. 分级日志：支持 debug/info/warn/error 级别
// 2. 内容日志：记录请求/响应内容到 JSONL 文件

package logger

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"

	"myrouter/internal/config"
)

// LogLevel 日志级别
type LogLevel int

const (
	// LevelDebug 调试级别
	LevelDebug LogLevel = iota
	// LevelInfo 信息级别
	LevelInfo
	// LevelWarn 警告级别
	LevelWarn
	// LevelError 错误级别
	LevelError
)

// Logger 日志管理器
type Logger struct {
	level       LogLevel
	logDir      string
	infoLogger  *log.Logger
	errorLogger *log.Logger
	contentFile *os.File
	contentMu   sync.Mutex
	contentEnc  *json.Encoder
}

var (
	// globalLogger 全局日志实例
	globalLogger *Logger
	// once 确保只初始化一次
	once sync.Once
)

// ContentLogEntry 内容日志条目
type ContentLogEntry struct {
	// Timestamp 日志时间戳
	Timestamp string `json:"timestamp"`
	// RequestID 请求ID
	RequestID string `json:"request_id"`
	// Direction 请求方向: "client_to_gateway", "gateway_to_model", "model_to_gateway", "gateway_to_client"
	Direction string `json:"direction"`
	// Method HTTP 方法
	Method string `json:"method,omitempty"`
	// Path 请求路径
	Path string `json:"path,omitempty"`
	// Model 模型名称
	Model string `json:"model,omitempty"`
	// Headers HTTP 头（可选）
	Headers map[string]string `json:"headers,omitempty"`
	// Body 请求/响应体
	Body interface{} `json:"body,omitempty"`
	// StatusCode HTTP 状态码
	StatusCode int `json:"status_code,omitempty"`
	// DurationMs 处理耗时（毫秒）
	DurationMs int64 `json:"duration_ms,omitempty"`
	// Error 错误信息
	Error string `json:"error,omitempty"`
}

// ParseLogLevel 解析日志级别字符串
func ParseLogLevel(level string) LogLevel {
	switch level {
	case "debug":
		return LevelDebug
	case "info":
		return LevelInfo
	case "warn", "warning":
		return LevelWarn
	case "error":
		return LevelError
	default:
		return LevelInfo
	}
}

// Init 初始化全局日志管理器
func Init(cfg *config.LoggingConfig) error {
	var initErr error
	once.Do(func() {
		initErr = initLogger(cfg)
	})
	return initErr
}

// initLogger 创建日志管理器实例
func initLogger(cfg *config.LoggingConfig) error {
	// 创建日志目录
	if err := os.MkdirAll(cfg.LogDir, 0755); err != nil {
		return fmt.Errorf("failed to create log directory: %w", err)
	}

	// 打开主日志文件
	infoLogPath := filepath.Join(cfg.LogDir, "gateway.log")
	infoFile, err := os.OpenFile(infoLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open info log file: %w", err)
	}

	// 打开错误日志文件
	errorLogPath := filepath.Join(cfg.LogDir, "gateway.error.log")
	errorFile, err := os.OpenFile(errorLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return fmt.Errorf("failed to open error log file: %w", err)
	}

	// 创建多输出器（同时输出到文件和控制台）
	infoWriter := io.MultiWriter(infoFile, os.Stdout)
	errorWriter := io.MultiWriter(errorFile, os.Stderr)

	// 创建日志实例
	l := &Logger{
		level:       ParseLogLevel(cfg.Level),
		logDir:      cfg.LogDir,
		infoLogger:  log.New(infoWriter, "[GATEWAY] ", log.LstdFlags|log.Lmicroseconds),
		errorLogger: log.New(errorWriter, "[GATEWAY] ", log.LstdFlags|log.Lmicroseconds),
	}

	// 如果启用内容日志，创建内容日志文件
	if cfg.ContentLog.Enabled {
		contentLogPath := filepath.Join(cfg.LogDir, cfg.ContentLog.Filename)
		contentFile, err := os.OpenFile(contentLogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return fmt.Errorf("failed to open content log file: %w", err)
		}
		l.contentFile = contentFile
		l.contentEnc = json.NewEncoder(contentFile)
	}

	globalLogger = l
	Info("Logger initialized, level=%s, logDir=%s", cfg.Level, cfg.LogDir)
	if cfg.ContentLog.Enabled {
		Info("Content logging enabled, file=%s", cfg.ContentLog.Filename)
	}

	return nil
}

// GetGlobalLogger 获取全局日志实例
func GetGlobalLogger() *Logger {
	return globalLogger
}

// Close 关闭日志文件
func (l *Logger) Close() error {
	if l.contentFile != nil {
		l.contentFile.Close()
	}
	return nil
}

// ========== 分级日志方法 ==========

// Debug 输出调试日志
func (l *Logger) Debug(format string, v ...interface{}) {
	if l.level <= LevelDebug {
		l.infoLogger.Printf("[DEBUG] "+format, v...)
	}
}

// Info 输出信息日志
func (l *Logger) Info(format string, v ...interface{}) {
	if l.level <= LevelInfo {
		l.infoLogger.Printf("[INFO] "+format, v...)
	}
}

// Warn 输出警告日志
func (l *Logger) Warn(format string, v ...interface{}) {
	if l.level <= LevelWarn {
		l.infoLogger.Printf("[WARN] "+format, v...)
	}
}

// Error 输出错误日志
func (l *Logger) Error(format string, v ...interface{}) {
	if l.level <= LevelError {
		l.errorLogger.Printf("[ERROR] "+format, v...)
	}
}

// ========== 内容日志方法 ==========

// LogContent 记录内容日志（JSONL 格式）
func (l *Logger) LogContent(entry *ContentLogEntry) {
	if l.contentFile == nil {
		return
	}

	// 设置时间戳
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339Nano)
	}

	l.contentMu.Lock()
	defer l.contentMu.Unlock()

	if err := l.contentEnc.Encode(entry); err != nil {
		l.Error("Failed to write content log: %v", err)
	}
}

// LogRequest 记录请求日志
func (l *Logger) LogRequest(requestID, direction, method, path, model string, body interface{}) {
	l.LogContent(&ContentLogEntry{
		RequestID: requestID,
		Direction: direction,
		Method:    method,
		Path:      path,
		Model:     model,
		Body:      body,
	})
}

// LogResponse 记录响应日志
func (l *Logger) LogResponse(requestID, direction string, statusCode int, body interface{}, durationMs int64) {
	l.LogContent(&ContentLogEntry{
		RequestID:  requestID,
		Direction:  direction,
		StatusCode: statusCode,
		Body:       body,
		DurationMs: durationMs,
	})
}

// ========== 全局快捷方法 ==========

// Debug 输出调试日志（全局）
func Debug(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Debug(format, v...)
	}
}

// Info 输出信息日志（全局）
func Info(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Info(format, v...)
	}
}

// Warn 输出警告日志（全局）
func Warn(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Warn(format, v...)
	}
}

// Error 输出错误日志（全局）
func Error(format string, v ...interface{}) {
	if globalLogger != nil {
		globalLogger.Error(format, v...)
	}
}

// LogContent 记录内容日志（全局）
func LogContent(entry *ContentLogEntry) {
	if globalLogger != nil {
		globalLogger.LogContent(entry)
	}
}

// LogRequest 记录请求日志（全局）
func LogRequest(requestID, direction, method, path, model string, body interface{}) {
	if globalLogger != nil {
		globalLogger.LogRequest(requestID, direction, method, path, model, body)
	}
}

// LogResponse 记录响应日志（全局）
func LogResponse(requestID, direction string, statusCode int, body interface{}, durationMs int64) {
	if globalLogger != nil {
		globalLogger.LogResponse(requestID, direction, statusCode, body, durationMs)
	}
}

// Close 关闭日志（全局）
func Close() {
	if globalLogger != nil {
		globalLogger.Close()
	}
}
