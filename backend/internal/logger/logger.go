package logger

import (
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"
)

// LogLevel represents structured log severity.
type LogLevel string

const (
	InfoLevel  LogLevel = "INFO"
	WarnLevel  LogLevel = "WARN"
	ErrorLevel LogLevel = "ERROR"
	DebugLevel LogLevel = "DEBUG"
)

// LogEntry is a structured JSON log record.
type LogEntry struct {
	Timestamp string      `json:"timestamp"`
	Level     LogLevel    `json:"level"`
	RequestID string      `json:"request_id,omitempty"`
	Message   string      `json:"message"`
	Code      string      `json:"code,omitempty"`
	Details   interface{} `json:"details,omitempty"`
}

// HTTPRequestLog holds HTTP access telemetry.
type HTTPRequestLog struct {
	Method     string `json:"method"`
	Path       string `json:"path"`
	IP         string `json:"ip"`
	StatusCode int    `json:"status_code"`
	Duration   string `json:"duration_ms"`
	UserAgent  string `json:"user_agent,omitempty"`
}

var (
	stdLogger     = log.New(os.Stdout, "", 0)
	sensitiveKeys = []string{
		"password",
		"passwd",
		"secret",
		"token",
		"authorization",
		"cookie",
		"hmac",
		"encryption_key",
		"telefono",
		"phone",
	}
)

func logJSON(entry LogEntry) {
	entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	entry.Details = redact(entry.Details)
	data, err := json.Marshal(entry)
	if err != nil {
		return
	}
	stdLogger.Println(string(data))
}

func isSensitiveKey(k string) bool {
	lower := strings.ToLower(k)
	for _, s := range sensitiveKeys {
		if strings.Contains(lower, s) {
			return true
		}
	}
	return false
}

// redact recursively masks sensitive fields in maps before logging.
func redact(v interface{}) interface{} {
	switch val := v.(type) {
	case map[string]interface{}:
		out := make(map[string]interface{}, len(val))
		for k, item := range val {
			if isSensitiveKey(k) {
				out[k] = "[REDACTED]"
			} else {
				out[k] = redact(item)
			}
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(val))
		for i, item := range val {
			out[i] = redact(item)
		}
		return out
	default:
		return v
	}
}

// Info logs an informational structured message.
func Info(message string, details ...interface{}) {
	logJSON(LogEntry{
		Level:   InfoLevel,
		Message: message,
		Details: unwrapDetails(details),
	})
}

// Warn logs a warning structured message.
func Warn(message string, details ...interface{}) {
	logJSON(LogEntry{
		Level:   WarnLevel,
		Message: message,
		Details: unwrapDetails(details),
	})
}

// Error logs an error structured message with an error code.
func Error(message string, code string, details ...interface{}) {
	logJSON(LogEntry{
		Level:   ErrorLevel,
		Message: message,
		Code:    code,
		Details: unwrapDetails(details),
	})
}

// Debug logs debug output only when DEBUG=true.
func Debug(message string, details ...interface{}) {
	if os.Getenv("DEBUG") == "true" {
		logJSON(LogEntry{
			Level:   DebugLevel,
			Message: message,
			Details: unwrapDetails(details),
		})
	}
}

// LogHTTPRequest logs an HTTP request summary including its correlation request ID.
func LogHTTPRequest(requestID, method, path, ip string, statusCode int, duration time.Duration, userAgent string) {
	logJSON(LogEntry{
		Level:     InfoLevel,
		RequestID: requestID,
		Message:   "HTTP Request",
		Details: HTTPRequestLog{
			Method:     method,
			Path:       path,
			IP:         ip,
			StatusCode: statusCode,
			Duration:   duration.String(),
			UserAgent:  userAgent,
		},
	})
}

func unwrapDetails(details []interface{}) interface{} {
	if len(details) == 0 {
		return nil
	}
	if len(details) == 1 {
		return details[0]
	}
	return details
}
