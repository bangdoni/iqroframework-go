// Package log provides a small levelled logger used by the framework.
package log

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Level is a log severity.
type Level int

const (
	Debug Level = iota
	Info
	Warn
	Error
)

func (l Level) String() string {
	switch l {
	case Debug:
		return "DEBUG"
	case Info:
		return "INFO"
	case Warn:
		return "WARN"
	case Error:
		return "ERROR"
	}
	return "INFO"
}

// ParseLevel parses a configured level name.
func ParseLevel(name string) Level {
	switch strings.ToLower(name) {
	case "debug":
		return Debug
	case "warn", "warning":
		return Warn
	case "error":
		return Error
	}
	return Info
}

// Logger writes structured, line-based logs.
type Logger struct {
	mu    sync.Mutex
	out   io.Writer
	level Level
}

// New creates a logger. An empty path writes to standard output.
func New(level string, path string) *Logger {
	var out io.Writer = os.Stdout
	if path != "" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err == nil {
			if file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				out = file
			}
		}
	}
	return &Logger{out: out, level: ParseLevel(level)}
}

// NewWithWriter creates a logger writing to an explicit writer.
func NewWithWriter(out io.Writer, level Level) *Logger {
	return &Logger{out: out, level: level}
}

func (l *Logger) log(level Level, message string, fields map[string]any) {
	if level < l.level {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	line := fmt.Sprintf("[%s] %s: %s", time.Now().Format("2006-01-02 15:04:05"), level.String(), message)
	for key, value := range fields {
		line += fmt.Sprintf(" %s=%v", key, value)
	}
	_, _ = fmt.Fprintln(l.out, line)
}

func (l *Logger) Debug(message string, fields ...map[string]any) {
	l.log(Debug, message, merge(fields))
}

func (l *Logger) Info(message string, fields ...map[string]any) {
	l.log(Info, message, merge(fields))
}

func (l *Logger) Warn(message string, fields ...map[string]any) {
	l.log(Warn, message, merge(fields))
}

func (l *Logger) Error(message string, fields ...map[string]any) {
	l.log(Error, message, merge(fields))
}

// Errorf logs a formatted error.
func (l *Logger) Errorf(format string, args ...any) {
	l.log(Error, fmt.Sprintf(format, args...), nil)
}

func merge(fields []map[string]any) map[string]any {
	if len(fields) == 0 {
		return nil
	}
	return fields[0]
}
