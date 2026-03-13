package collection

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Load reads and parses a collection JSON file (Postman v2.1 compatible).
func Load(path string) (*Collection, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading collection file: %w", err)
	}

	var col Collection
	if err := json.Unmarshal(data, &col); err != nil {
		return nil, fmt.Errorf("parsing collection JSON: %w", err)
	}

	if err := validate(&col); err != nil {
		return nil, fmt.Errorf("invalid collection: %w", err)
	}

	return &col, nil
}

// Save writes a collection to a JSON file.
func Save(col *Collection, path string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating directory: %w", err)
	}

	data, err := json.MarshalIndent(col, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling collection: %w", err)
	}

	return os.WriteFile(path, data, 0o644)
}

// validate checks the collection for structural correctness.
func validate(col *Collection) error {
	if col.Info.Name == "" {
		return fmt.Errorf("collection info.name is required")
	}

	if len(col.Item) == 0 {
		return fmt.Errorf("collection must have at least one item")
	}

	for i, item := range col.Item {
		if err := validateItem(item, fmt.Sprintf("item[%d]", i)); err != nil {
			return err
		}
	}

	return nil
}

func validateItem(item Item, path string) error {
	if item.Name == "" {
		return fmt.Errorf("%s: name is required", path)
	}

	if item.IsFolder() {
		for i, sub := range item.Item {
			if err := validateItem(sub, fmt.Sprintf("%s.item[%d]", path, i)); err != nil {
				return err
			}
		}
		return nil
	}

	if item.Request == nil {
		return fmt.Errorf("%s: item must have either a request or sub-items", path)
	}

	return validateRequest(item.Request, path+".request")
}

var validMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true,
	"DELETE": true, "OPTIONS": true, "HEAD": true,
}

func validateRequest(req *Request, path string) error {
	method := strings.ToUpper(req.Method)
	if !validMethods[method] {
		return fmt.Errorf("%s: invalid method %q", path, req.Method)
	}

	if req.URL.Raw == "" {
		return fmt.Errorf("%s: url is required", path)
	}

	return nil
}

// FindItem searches the collection tree for an item by name (case-insensitive).
func FindItem(items []Item, name string) *Item {
	target := strings.ToLower(name)
	for i := range items {
		if strings.ToLower(items[i].Name) == target {
			return &items[i]
		}
		if items[i].IsFolder() {
			if found := FindItem(items[i].Item, name); found != nil {
				return found
			}
		}
	}
	return nil
}

// FlattenRequests returns all request items from the collection tree in order.
func FlattenRequests(items []Item) []Item {
	var result []Item
	for _, item := range items {
		if item.IsFolder() {
			result = append(result, FlattenRequests(item.Item)...)
		} else if item.Request != nil {
			result = append(result, item)
		}
	}
	return result
}

// FindFolder returns the items inside a named folder.
func FindFolder(items []Item, name string) []Item {
	target := strings.ToLower(name)
	for _, item := range items {
		if item.IsFolder() && strings.ToLower(item.Name) == target {
			return item.Item
		}
		if item.IsFolder() {
			if found := FindFolder(item.Item, name); found != nil {
				return found
			}
		}
	}
	return nil
}
