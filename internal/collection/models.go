package collection

import (
	"encoding/json"
	"time"
)

// Collection is the root container, compatible with Postman v2.1 format.
type Collection struct {
	Info     Info     `json:"info"`
	Auth     *Auth    `json:"auth,omitempty"`
	Item     []Item   `json:"item"` // Postman uses "item" (singular)
	Variable []KeyVal `json:"variable,omitempty"`
	Event    []Event  `json:"event,omitempty"` // collection-level pre-request/test scripts
}

// Info holds metadata about the collection.
type Info struct {
	PostmanID      string `json:"_postman_id,omitempty"`
	Name           string `json:"name"`
	Description    string `json:"description,omitempty"`
	Schema         string `json:"schema,omitempty"`
	Version        string `json:"version,omitempty"`
	ExporterID     string `json:"_exporter_id,omitempty"`
	CollectionLink string `json:"_collection_link,omitempty"`
}

// Item is either a request or a folder containing sub-items.
type Item struct {
	Name     string   `json:"name"`
	Request  *Request `json:"request,omitempty"`
	Response []any    `json:"response,omitempty"`
	Item     []Item   `json:"item,omitempty"` // sub-items (folder)
	Auth     *Auth    `json:"auth,omitempty"`
	Event    []Event  `json:"event,omitempty"` // pre-request and test scripts
}

// IsFolder returns true when the item is a folder (has sub-items, no request).
func (i Item) IsFolder() bool {
	return i.Request == nil && len(i.Item) > 0
}

// GetPreRequestScript returns the concatenated pre-request script, or empty string.
func (i Item) GetPreRequestScript() string {
	return getScriptByListen(i.Event, "prerequest")
}

// GetTestScript returns the concatenated test script, or empty string.
func (i Item) GetTestScript() string {
	return getScriptByListen(i.Event, "test")
}

// Event represents a Postman event (pre-request or test script).
type Event struct {
	Listen string `json:"listen"` // "prerequest" or "test"
	Script Script `json:"script"`
}

// Script holds the executable code for an event.
type Script struct {
	Type     string          `json:"type,omitempty"` // "text/javascript"
	Exec     []string        `json:"exec"`           // lines of code
	Packages json.RawMessage `json:"packages,omitempty"`
	Requests json.RawMessage `json:"requests,omitempty"`
}

// Request describes an HTTP request. Compatible with Postman v2.1 format.
type Request struct {
	Method      string   `json:"method"`
	URL         URL      `json:"url"`
	Header      []Header `json:"header,omitempty"`
	Body        *Body    `json:"body,omitempty"`
	Description string   `json:"description,omitempty"`
	Auth        *Auth    `json:"auth,omitempty"` // request-level auth override
	Timeout     int      `json:"timeout,omitempty"`
}

// URL supports both a plain string and Postman's structured URL object.
type URL struct {
	Raw      string   `json:"raw,omitempty"`
	Protocol string   `json:"protocol,omitempty"`
	Host     []string `json:"host,omitempty"`
	Path     []string `json:"path,omitempty"`
	Query    []KeyVal `json:"query,omitempty"`
}

// String returns the raw URL string.
func (u URL) String() string { return u.Raw }

// UnmarshalJSON handles URL as either a plain string or a structured object.
func (u *URL) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err == nil {
		u.Raw = s
		return nil
	}
	type urlAlias URL
	var obj urlAlias
	if err := json.Unmarshal(data, &obj); err != nil {
		return err
	}
	*u = URL(obj)
	return nil
}

// MarshalJSON outputs the URL. If only Raw is set, outputs as plain string.
func (u URL) MarshalJSON() ([]byte, error) {
	if u.Protocol == "" && len(u.Host) == 0 && len(u.Path) == 0 && len(u.Query) == 0 {
		return json.Marshal(u.Raw)
	}
	type urlAlias URL
	return json.Marshal(urlAlias(u))
}

// Header represents an HTTP header. Compatible with Postman format.
type Header struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
}

// Body holds request body data. Compatible with Postman format.
type Body struct {
	Mode     string       `json:"mode"` // "raw", "formdata", "urlencoded", "file", "graphql"
	Raw      string       `json:"raw,omitempty"`
	Options  *BodyOptions `json:"options,omitempty"`
	FormData []KeyVal     `json:"formdata,omitempty"`
}

// BodyOptions holds content type hints (Postman format).
type BodyOptions struct {
	Raw *RawOptions `json:"raw,omitempty"`
}

// RawOptions specifies the language of a raw body.
type RawOptions struct {
	Language string `json:"language,omitempty"` // "json", "text", "xml", "html"
}

// IsJSON returns true if the body is raw JSON.
func (b *Body) IsJSON() bool {
	if b == nil {
		return false
	}
	if b.Options != nil && b.Options.Raw != nil && b.Options.Raw.Language == "json" {
		return true
	}
	return b.Mode == "json"
}

// Auth defines authentication. Compatible with Postman v2.1 array-of-params format.
type Auth struct {
	Type   string      `json:"type"` // "bearer", "apikey", "basic", "noauth"
	Bearer []AuthParam `json:"bearer,omitempty"`
	APIKey []AuthParam `json:"apikey,omitempty"`
}

// AuthParam is a key-value-type triplet used in Postman's auth format.
type AuthParam struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Type  string `json:"type,omitempty"`
}

// GetBearerToken extracts the token value from the bearer auth params.
func (a *Auth) GetBearerToken() string {
	if a == nil {
		return ""
	}
	for _, p := range a.Bearer {
		if p.Key == "token" {
			return p.Value
		}
	}
	return ""
}

// GetAPIKey returns the key name, value, and location ("header" or "query").
func (a *Auth) GetAPIKey() (key, value, in string) {
	if a == nil {
		return
	}
	for _, p := range a.APIKey {
		switch p.Key {
		case "key":
			key = p.Value
		case "value":
			value = p.Value
		case "in":
			in = p.Value
		}
	}
	if in == "" {
		in = "header"
	}
	return
}

// KeyVal is a generic key-value pair used for query params, form data, variables.
type KeyVal struct {
	Key      string `json:"key"`
	Value    string `json:"value"`
	Type     string `json:"type,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Response captures the result of executing a request.
type Response struct {
	StatusCode   int               `json:"statusCode"`
	Status       string            `json:"status"`
	Headers      map[string]string `json:"headers"`
	Body         []byte            `json:"-"`
	BodyString   string            `json:"body"`
	Size         int64             `json:"size"`
	ResponseTime time.Duration     `json:"responseTime"`
}

// getScriptByListen extracts and joins script lines for a given event type.
func getScriptByListen(events []Event, listen string) string {
	for _, e := range events {
		if e.Listen == listen {
			result := ""
			for i, line := range e.Script.Exec {
				if i > 0 {
					result += "\n"
				}
				result += line
			}
			return result
		}
	}
	return ""
}
