package cmd

import (
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "jutsu",
	Short: "Jutsu — CLI-first API testing tool",
	Long: `Jutsu is a fast, file-based API testing tool for enterprise APIs.
Define requests in JSON collections, run them from the CLI, and test with
built-in functional and performance runners.`,
}

// Execute runs the root command.
func Execute() error {
	return rootCmd.Execute()
}

func init() {
	rootCmd.AddCommand(initCmd)
	rootCmd.AddCommand(runCmd)
}
