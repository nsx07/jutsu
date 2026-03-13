package env

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// Environment holds key-value pairs for variable interpolation.
type Environment struct {
	Name   string            `json:"name"`
	Values map[string]string `json:"values"`
}

// Load reads an environment JSON file.
func Load(path string) (*Environment, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading environment file: %w", err)
	}

	var e Environment
	if err := json.Unmarshal(data, &e); err != nil {
		return nil, fmt.Errorf("parsing environment JSON: %w", err)
	}

	return &e, nil
}

// Save writes an environment to a JSON file.
func Save(e *Environment, path string) error {
	data, err := json.MarshalIndent(e, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling environment: %w", err)
	}
	return os.WriteFile(path, data, 0o644)
}

// LoadDotEnv reads a .env file and returns its key-value pairs.
func LoadDotEnv(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	result := make(map[string]string)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		// Strip surrounding quotes
		value = strings.Trim(value, `"'`)
		result[key] = value
	}

	return result, scanner.Err()
}

// varPattern matches {{variable_name}} placeholders.
var varPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// Store is a variable store that merges multiple sources and performs interpolation.
type Store struct {
	vars map[string]string
}

// NewStore creates a variable store from collection variables, environment, dotenv, and runtime extractions.
func NewStore() *Store {
	return &Store{vars: make(map[string]string)}
}

// Merge adds values from a map into the store. Later calls override earlier values for the same key.
func (s *Store) Merge(values map[string]string) {
	for k, v := range values {
		s.vars[k] = v
	}
}

// Set sets a single variable.
func (s *Store) Set(key, value string) {
	s.vars[key] = value
}

// Get returns a variable value.
func (s *Store) Get(key string) (string, bool) {
	v, ok := s.vars[key]
	return v, ok
}

// All returns a copy of all variables.
func (s *Store) All() map[string]string {
	cp := make(map[string]string, len(s.vars))
	for k, v := range s.vars {
		cp[k] = v
	}
	return cp
}

// Interpolate replaces all {{variable}} placeholders in the input string.
// Unresolved placeholders are left as-is.
func (s *Store) Interpolate(input string) string {
	return varPattern.ReplaceAllStringFunc(input, func(match string) string {
		key := strings.TrimSpace(match[2 : len(match)-2])
		if val, ok := s.vars[key]; ok {
			return val
		}
		return match // leave unresolved
	})
}
