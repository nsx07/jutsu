package logger

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// RunLog represents a complete run execution log.
type RunLog struct {
	Timestamp   string       `json:"timestamp"`
	Collection  string       `json:"collection"`
	Environment string       `json:"environment,omitempty"`
	Duration    int64        `json:"durationMs"`
	Summary     RunSummary   `json:"summary"`
	Requests    []RequestLog `json:"requests"`
}

// RunSummary holds aggregate counts.
type RunSummary struct {
	Total   int `json:"total"`
	Success int `json:"success"`
	Failed  int `json:"failed"`
	Errors  int `json:"errors"`
}

// RequestLog captures full details of one request/response cycle.
type RequestLog struct {
	Name       string          `json:"name"`
	Timestamp  string          `json:"timestamp"`
	Request    RequestDetail   `json:"request"`
	Response   *ResponseDetail `json:"response,omitempty"`
	Error      string          `json:"error,omitempty"`
	DurationMs int64           `json:"durationMs"`
}

// RequestDetail holds the outgoing request info.
type RequestDetail struct {
	Method  string            `json:"method"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    string            `json:"body,omitempty"`
}

// ResponseDetail holds the incoming response info.
type ResponseDetail struct {
	StatusCode int               `json:"statusCode"`
	Status     string            `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	Size       int64             `json:"size"`
}

// Logger writes run logs to a directory.
type Logger struct {
	dir string
}

// New creates a logger that writes to the specified directory.
// Creates the directory if it doesn't exist.
func New(dir string) (*Logger, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("creating log directory: %w", err)
	}
	return &Logger{dir: dir}, nil
}

// Write saves a run log as a JSON file named with the timestamp.
func (l *Logger) Write(log *RunLog) (string, error) {
	ts, _ := time.Parse(time.RFC3339, log.Timestamp)
	filename := fmt.Sprintf("run_%s.json", ts.Format("2006-01-02_15-04-05"))
	path := filepath.Join(l.dir, filename)

	data, err := json.MarshalIndent(log, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshaling log: %w", err)
	}

	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("writing log file: %w", err)
	}

	return path, nil
}
