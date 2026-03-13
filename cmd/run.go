package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/internal/jutsu/internal/collection"
	"github.com/internal/jutsu/internal/env"
	"github.com/internal/jutsu/internal/logger"
	"github.com/internal/jutsu/internal/report"
	"github.com/internal/jutsu/internal/runner"
	"github.com/spf13/cobra"
)

var (
	envFile     string
	dotenvFile  string
	requestName string
	folderName  string
	outputFmt   string
	timeout     int
	verbose     bool
)

var runCmd = &cobra.Command{
	Use:   "run <collection.json>",
	Short: "Execute requests from a collection",
	Args:  cobra.ExactArgs(1),
	RunE:  runCollection,
}

func init() {
	runCmd.Flags().StringVarP(&envFile, "env", "e", "", "environment file (JSON)")
	runCmd.Flags().StringVar(&dotenvFile, "dotenv", "", ".env file for secrets")
	runCmd.Flags().StringVarP(&requestName, "request", "r", "", "run a single request by name")
	runCmd.Flags().StringVarP(&folderName, "folder", "f", "", "run all requests in a folder")
	runCmd.Flags().StringVarP(&outputFmt, "output", "o", "table", "output format: table or json")
	runCmd.Flags().IntVarP(&timeout, "timeout", "t", 30000, "default timeout in milliseconds")
	runCmd.Flags().BoolVarP(&verbose, "verbose", "v", false, "show full request/response details")
}

func runCollection(cmd *cobra.Command, args []string) error {
	colPath := args[0]

	// Load collection
	col, err := collection.Load(colPath)
	if err != nil {
		return err
	}

	// Build variable store
	store := env.NewStore()

	// 1. Collection-level variables
	for _, v := range col.Variable {
		store.Set(v.Key, v.Value)
	}

	// 2. Environment file (overrides collection vars)
	if envFile != "" {
		envData, err := env.Load(envFile)
		if err != nil {
			return fmt.Errorf("loading environment: %w", err)
		}
		store.Merge(envData.Values)
	}

	// 3. .env file (overrides everything)
	if dotenvFile != "" {
		dotenv, err := env.LoadDotEnv(dotenvFile)
		if err != nil {
			return fmt.Errorf("loading .env file: %w", err)
		}
		store.Merge(dotenv)
	}

	// Determine which items to run
	var items []collection.Item
	switch {
	case requestName != "":
		item := collection.FindItem(col.Item, requestName)
		if item == nil {
			return fmt.Errorf("request %q not found in collection", requestName)
		}
		items = []collection.Item{*item}
	case folderName != "":
		folderItems := collection.FindFolder(col.Item, folderName)
		if folderItems == nil {
			return fmt.Errorf("folder %q not found in collection", folderName)
		}
		items = folderItems
	default:
		items = col.Item
	}

	// Create runner
	cfg := runner.Config{
		Timeout: time.Duration(timeout) * time.Millisecond,
	}
	r := runner.New(cfg, store)

	// Execute
	start := time.Now()
	results := r.RunAll(items, col.Auth)
	totalDuration := time.Since(start)

	// Build report
	rpt := buildReport(results, col, store, totalDuration, verbose)

	// Output
	switch strings.ToLower(outputFmt) {
	case "json":
		if err := report.PrintJSON(os.Stdout, rpt); err != nil {
			return err
		}
	default:
		if verbose {
			report.PrintVerbose(os.Stdout, rpt)
		} else {
			report.PrintTable(os.Stdout, rpt)
		}
	}

	// Write run log next to the collection file
	runLogDir := filepath.Join(filepath.Dir(colPath), "logs")
	logPath, err := writeRunLog(rpt, results, colPath, runLogDir)
	if err != nil {
		sysLog("failed to write run log: %v", err)
	} else {
		fmt.Fprintf(os.Stderr, "Log written to %s\n", logPath)
	}

	// Exit with error code if any failures
	for _, r := range rpt.Results {
		if r.Error != "" || r.StatusCode >= 400 {
			os.Exit(1)
		}
	}

	return nil
}

func writeRunLog(rpt *report.Report, results []runner.Result, colPath, dir string) (string, error) {
	lg, err := logger.New(dir)
	if err != nil {
		return "", err
	}

	runLog := &logger.RunLog{
		Timestamp:   time.Now().Format(time.RFC3339),
		Collection:  filepath.Base(colPath),
		Environment: envFile,
		Duration:    rpt.Summary.DurationMs,
		Summary: logger.RunSummary{
			Total:   rpt.Summary.Total,
			Success: rpt.Summary.Success,
			Failed:  rpt.Summary.Failed,
			Errors:  rpt.Summary.Errors,
		},
	}

	for _, res := range results {
		rl := logger.RequestLog{
			Name:      res.Name,
			Timestamp: time.Now().Format(time.RFC3339),
			Request: logger.RequestDetail{
				Method:  res.ReqMethod,
				URL:     res.ReqURL,
				Headers: res.ReqHeaders,
				Body:    res.ReqBody,
			},
		}
		if res.Error != nil {
			rl.Error = res.Error.Error()
		}
		if res.Response != nil {
			rl.DurationMs = res.Response.ResponseTime.Milliseconds()
			rl.Response = &logger.ResponseDetail{
				StatusCode: res.Response.StatusCode,
				Status:     res.Response.Status,
				Headers:    res.Response.Headers,
				Body:       res.Response.BodyString,
				Size:       res.Response.Size,
			}
		}
		runLog.Requests = append(runLog.Requests, rl)
	}

	return lg.Write(runLog)
}

// sysLog writes a system-level error/warning to the root logs/ directory.
func sysLog(format string, args ...interface{}) {
	dir := "logs"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "Warning: cannot create system log dir: %v\n", err)
		return
	}
	logFile := filepath.Join(dir, "system.log")
	f, err := os.OpenFile(logFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Warning: cannot open system log: %v\n", err)
		return
	}
	defer f.Close()
	msg := fmt.Sprintf(format, args...)
	entry := fmt.Sprintf("[%s] %s\n", time.Now().Format(time.RFC3339), msg)
	f.WriteString(entry)
}

func buildReport(results []runner.Result, _ *collection.Collection, _ *env.Store, totalDuration time.Duration, verbose bool) *report.Report {
	rpt := &report.Report{}

	for _, res := range results {
		rr := report.RequestResult{
			Name:   res.Name,
			Method: res.ReqMethod,
			URL:    res.ReqURL,
		}

		if res.Error != nil {
			rr.Error = res.Error.Error()
			rpt.Summary.Errors++
		} else if res.Response != nil {
			rr.StatusCode = res.Response.StatusCode
			rr.ResponseTime = res.Response.ResponseTime
			rr.ResponseMs = res.Response.ResponseTime.Milliseconds()
			rr.Size = res.Response.Size

			if res.Response.StatusCode >= 400 {
				rpt.Summary.Failed++
			} else {
				rpt.Summary.Success++
			}
		}

		// Populate verbose fields
		if verbose {
			rr.ReqHeaders = res.ReqHeaders
			rr.ReqBody = res.ReqBody
			if res.Response != nil {
				rr.RespHeaders = res.Response.Headers
				rr.RespBody = res.Response.BodyString
			}
		}

		rpt.Results = append(rpt.Results, rr)
	}

	rpt.Summary.Total = len(results)
	rpt.Summary.Duration = totalDuration
	rpt.Summary.DurationMs = totalDuration.Milliseconds()

	return rpt
}
