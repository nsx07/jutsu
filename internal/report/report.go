package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"
)

// RequestResult holds the data needed to render one line in the report.
type RequestResult struct {
	Name         string        `json:"name"`
	Method       string        `json:"method"`
	URL          string        `json:"url"`
	StatusCode   int           `json:"statusCode"`
	ResponseTime time.Duration `json:"-"`
	ResponseMs   int64         `json:"responseTimeMs"`
	Size         int64         `json:"size"`
	Error        string        `json:"error,omitempty"`
	// Verbose fields — populated when verbose mode is on
	ReqHeaders  map[string]string `json:"requestHeaders,omitempty"`
	ReqBody     string            `json:"requestBody,omitempty"`
	RespHeaders map[string]string `json:"responseHeaders,omitempty"`
	RespBody    string            `json:"responseBody,omitempty"`
}

// Summary holds aggregate stats for a run.
type Summary struct {
	Total      int           `json:"total"`
	Success    int           `json:"success"`
	Failed     int           `json:"failed"`
	Errors     int           `json:"errors"`
	Duration   time.Duration `json:"-"`
	DurationMs int64         `json:"durationMs"`
}

// Report is the full output of a run.
type Report struct {
	Results []RequestResult `json:"results"`
	Summary Summary         `json:"summary"`
}

// PrintTable writes a formatted table to the writer.
func PrintTable(w io.Writer, report *Report) {
	// Header
	fmt.Fprintf(w, "\n%-30s %-7s %-6s %-12s %-10s %s\n",
		"Name", "Method", "Status", "Time", "Size", "Result")
	fmt.Fprintln(w, strings.Repeat("─", 85))

	for _, r := range report.Results {
		status := fmt.Sprintf("%d", r.StatusCode)
		result := "✓"
		if r.Error != "" {
			status = "ERR"
			result = "✗ " + r.Error
		} else if r.StatusCode >= 400 {
			result = "✗"
		}

		name := r.Name
		if len(name) > 28 {
			name = name[:28] + "…"
		}

		fmt.Fprintf(w, "%-30s %-7s %-6s %-12s %-10s %s\n",
			name,
			r.Method,
			colorStatus(status),
			formatDuration(r.ResponseTime),
			formatSize(r.Size),
			result,
		)
	}

	// Summary
	fmt.Fprintln(w, strings.Repeat("─", 85))
	fmt.Fprintf(w, "Total: %d | Success: %d | Failed: %d | Errors: %d | Duration: %s\n\n",
		report.Summary.Total,
		report.Summary.Success,
		report.Summary.Failed,
		report.Summary.Errors,
		formatDuration(report.Summary.Duration),
	)
}

// PrintVerbose writes the summary table plus detailed request/response info for each result.
func PrintVerbose(w io.Writer, report *Report) {
	PrintTable(w, report)

	for i, r := range report.Results {
		fmt.Fprintf(w, "┌─── %s (%d/%d) ", r.Name, i+1, len(report.Results))
		fmt.Fprintln(w, strings.Repeat("─", max(0, 70-len(r.Name))))

		// Request
		fmt.Fprintf(w, "│ \033[1m▶ REQUEST\033[0m  %s %s\n", r.Method, r.URL)
		if len(r.ReqHeaders) > 0 {
			fmt.Fprintln(w, "│ Headers:")
			for k, v := range r.ReqHeaders {
				fmt.Fprintf(w, "│   %s: %s\n", k, v)
			}
		}
		if r.ReqBody != "" {
			fmt.Fprintln(w, "│ Body:")
			for _, line := range strings.Split(formatBody(r.ReqBody), "\n") {
				fmt.Fprintf(w, "│   %s\n", line)
			}
		}

		// Response
		if r.Error != "" {
			fmt.Fprintf(w, "│ \033[31m✗ ERROR: %s\033[0m\n", r.Error)
		} else {
			fmt.Fprintf(w, "│ \033[1m◀ RESPONSE\033[0m  %s  %s  %s\n",
				colorStatus(fmt.Sprintf("%d", r.StatusCode)),
				formatDuration(r.ResponseTime),
				formatSize(r.Size))
			if len(r.RespHeaders) > 0 {
				fmt.Fprintln(w, "│ Headers:")
				for k, v := range r.RespHeaders {
					fmt.Fprintf(w, "│   %s: %s\n", k, v)
				}
			}
			if r.RespBody != "" {
				fmt.Fprintln(w, "│ Body:")
				body := formatBody(r.RespBody)
				lines := strings.Split(body, "\n")
				for j, line := range lines {
					if j >= 50 {
						fmt.Fprintf(w, "│   ... (%d more lines)\n", len(lines)-50)
						break
					}
					fmt.Fprintf(w, "│   %s\n", line)
				}
			}
		}

		fmt.Fprintf(w, "└%s\n\n", strings.Repeat("─", 84))
	}
}

// formatBody tries to pretty-print JSON, falls back to raw string.
func formatBody(body string) string {
	body = strings.TrimSpace(body)
	if body == "" {
		return ""
	}
	// Try to pretty-print as JSON
	var obj interface{}
	if err := json.Unmarshal([]byte(body), &obj); err == nil {
		pretty, err := json.MarshalIndent(obj, "", "  ")
		if err == nil {
			return string(pretty)
		}
	}
	return body
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// PrintJSON writes the report as formatted JSON.
func PrintJSON(w io.Writer, report *Report) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(report)
}

func colorStatus(status string) string {
	if status == "ERR" {
		return "\033[31m" + status + "\033[0m" // red
	}
	code := 0
	fmt.Sscanf(status, "%d", &code)
	switch {
	case code >= 200 && code < 300:
		return "\033[32m" + status + "\033[0m" // green
	case code >= 300 && code < 400:
		return "\033[33m" + status + "\033[0m" // yellow
	default:
		return "\033[31m" + status + "\033[0m" // red
	}
}

func formatDuration(d time.Duration) string {
	if d < time.Millisecond {
		return fmt.Sprintf("%dµs", d.Microseconds())
	}
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return fmt.Sprintf("%.2fs", d.Seconds())
}

func formatSize(bytes int64) string {
	switch {
	case bytes < 1024:
		return fmt.Sprintf("%dB", bytes)
	case bytes < 1024*1024:
		return fmt.Sprintf("%.1fKB", float64(bytes)/1024)
	default:
		return fmt.Sprintf("%.1fMB", float64(bytes)/(1024*1024))
	}
}
