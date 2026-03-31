package main

import (
	"log"
	"sync"
	"time"
)

// LogEntry represents a single log entry
type LogEntry struct {
	Timestamp string `json:"timestamp"`
	Level     string `json:"level"`
	Message   string `json:"message"`
}

// Logger manages application logs
type Logger struct {
	mu      sync.RWMutex
	entries []LogEntry
	maxSize int
}

// NewLogger creates a new logger
func NewLogger(maxSize int) *Logger {
	return &Logger{
		entries: make([]LogEntry, 0, maxSize),
		maxSize: maxSize,
	}
}

// Add adds a log entry
func (l *Logger) Add(level, message string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	entry := LogEntry{
		Timestamp: time.Now().Format("2006-01-02 15:04:05"),
		Level:     level,
		Message:   message,
	}

	l.entries = append(l.entries, entry)

	// Keep only the last maxSize entries
	if len(l.entries) > l.maxSize {
		l.entries = l.entries[len(l.entries)-l.maxSize:]
	}
}

// GetEntries returns all log entries
func (l *Logger) GetEntries() []LogEntry {
	l.mu.RLock()
	defer l.mu.RUnlock()

	// Return a copy to avoid race conditions
	result := make([]LogEntry, len(l.entries))
	copy(result, l.entries)
	return result
}

// Clear clears all log entries
func (l *Logger) Clear() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = make([]LogEntry, 0, l.maxSize)
}

// Info logs an info message
func (l *Logger) Info(message string) {
	l.Add("INFO", message)
	log.Printf("[INFO] %s", message)
}

// Error logs an error message
func (l *Logger) Error(message string) {
	l.Add("ERROR", message)
	log.Printf("[ERROR] %s", message)
}

// Debug logs a debug message
func (l *Logger) Debug(message string) {
	l.Add("DEBUG", message)
	log.Printf("[DEBUG] %s", message)
}

// Warn logs a warning message
func (l *Logger) Warn(message string) {
	l.Add("WARN", message)
	log.Printf("[WARN] %s", message)
}
