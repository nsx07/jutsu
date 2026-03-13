package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/internal/jutsu/internal/collection"
	"github.com/internal/jutsu/internal/env"
	"github.com/spf13/cobra"
)

var initCmd = &cobra.Command{
	Use:   "init [name]",
	Short: "Scaffold a new collection and environment files",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runInit,
}

func runInit(cmd *cobra.Command, args []string) error {
	name := "my-api"
	if len(args) > 0 {
		name = args[0]
	}

	dir, _ := os.Getwd()

	// Create collection file (Postman v2.1 compatible)
	col := &collection.Collection{
		Info: collection.Info{
			Name:        name,
			Description: "API collection created by jutsu init",
			Schema:      "https://schema.getpostman.com/json/collection/v2.1.0/collection.json",
		},
		Variable: []collection.KeyVal{
			{Key: "base_url", Value: "https://httpbin.org"},
		},
		Item: []collection.Item{
			{
				Name: "Health Check",
				Request: &collection.Request{
					Method: "GET",
					URL:    collection.URL{Raw: "{{base_url}}/get"},
					Header: []collection.Header{
						{Key: "Accept", Value: "application/json"},
					},
				},
			},
			{
				Name: "Sample POST",
				Request: &collection.Request{
					Method: "POST",
					URL:    collection.URL{Raw: "{{base_url}}/post"},
					Header: []collection.Header{
						{Key: "Content-Type", Value: "application/json"},
					},
					Body: &collection.Body{
						Mode: "raw",
						Raw:  `{"message": "Hello from Jutsu!"}`,
						Options: &collection.BodyOptions{
							Raw: &collection.RawOptions{Language: "json"},
						},
					},
				},
			},
		},
	}

	colPath := filepath.Join(dir, "jutsu-collection.json")
	if err := collection.Save(col, colPath); err != nil {
		return fmt.Errorf("creating collection: %w", err)
	}
	fmt.Printf("Created %s\n", colPath)

	// Create environments directory and files
	envDir := filepath.Join(dir, "environments")
	if err := os.MkdirAll(envDir, 0o755); err != nil {
		return fmt.Errorf("creating environments directory: %w", err)
	}

	devEnv := &env.Environment{
		Name: "dev",
		Values: map[string]string{
			"base_url": "https://httpbin.org",
			"api_key":  "dev-key-placeholder",
		},
	}

	devPath := filepath.Join(envDir, "dev.json")
	if err := env.Save(devEnv, devPath); err != nil {
		return fmt.Errorf("creating dev environment: %w", err)
	}
	fmt.Printf("Created %s\n", devPath)

	stagingEnv := &env.Environment{
		Name: "staging",
		Values: map[string]string{
			"base_url": "https://staging.example.com",
			"api_key":  "staging-key-placeholder",
		},
	}

	stagingPath := filepath.Join(envDir, "staging.json")
	if err := env.Save(stagingEnv, stagingPath); err != nil {
		return fmt.Errorf("creating staging environment: %w", err)
	}
	fmt.Printf("Created %s\n", stagingPath)

	// Create .env example
	dotenvPath := filepath.Join(dir, ".env.example")
	dotenvContent := "# Secrets — copy to .env and fill in real values\n# API_SECRET=your-secret-here\n"
	if err := os.WriteFile(dotenvPath, []byte(dotenvContent), 0o644); err != nil {
		return fmt.Errorf("creating .env.example: %w", err)
	}
	fmt.Printf("Created %s\n", dotenvPath)

	fmt.Println("\nRun your collection:")
	fmt.Printf("  jutsu run %s\n", colPath)
	fmt.Printf("  jutsu run %s --env %s\n", colPath, devPath)

	return nil
}
