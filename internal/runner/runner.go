package runner

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/internal/jutsu/internal/auth"
	"github.com/internal/jutsu/internal/collection"
	"github.com/internal/jutsu/internal/env"
)

// DefaultTimeout is the default request timeout when none is specified.
const DefaultTimeout = 30 * time.Second

// Config holds runner configuration.
type Config struct {
	Timeout time.Duration
}

// Runner executes HTTP requests from a collection.
type Runner struct {
	client *http.Client
	config Config
	store  *env.Store
}

// New creates a new Runner with the given config and variable store.
func New(cfg Config, store *env.Store) *Runner {
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	return &Runner{
		client: &http.Client{},
		config: cfg,
		store:  store,
	}
}

// Result captures the outcome of executing one request item.
type Result struct {
	Name       string
	Response   *collection.Response
	Error      error
	ReqMethod  string
	ReqURL     string
	ReqHeaders map[string]string
	ReqBody    string
}

// RunAll executes all request items in order, applying auth.
func (r *Runner) RunAll(items []collection.Item, collectionAuth *collection.Auth) []Result {
	var results []Result
	for _, item := range collection.FlattenRequests(items) {
		result := r.RunItem(item, collectionAuth)
		results = append(results, result)
	}
	return results
}

// RunItem executes a single request item.
func (r *Runner) RunItem(item collection.Item, collectionAuth *collection.Auth) Result {
	if item.Request == nil {
		return Result{Name: item.Name, Error: fmt.Errorf("item has no request")}
	}

	// Resolve auth: request-level > item-level > collection-level
	effectiveAuth := resolveAuth(item.Request.Auth, item.Auth, collectionAuth)

	// Capture request details for verbose/logging
	result := Result{
		Name:      item.Name,
		ReqMethod: strings.ToUpper(item.Request.Method),
		ReqURL:    r.store.Interpolate(item.Request.URL.Raw),
	}
	if item.Request.Body != nil {
		result.ReqBody = r.store.Interpolate(item.Request.Body.Raw)
	}
	result.ReqHeaders = make(map[string]string)
	for _, h := range item.Request.Header {
		if !h.Disabled {
			result.ReqHeaders[h.Key] = r.store.Interpolate(h.Value)
		}
	}

	// Capture auth headers for logging/verbose output
	if effectiveAuth != nil {
		switch effectiveAuth.Type {
		case "bearer":
			if token := effectiveAuth.GetBearerToken(); token != "" {
				result.ReqHeaders["Authorization"] = "Bearer " + r.store.Interpolate(token)
			}
		case "apikey":
			key, value, in := effectiveAuth.GetAPIKey()
			if key != "" && in != "query" {
				result.ReqHeaders[r.store.Interpolate(key)] = r.store.Interpolate(value)
			}
		}
	}

	resp, err := r.Execute(item.Request, effectiveAuth)
	result.Response = resp
	result.Error = err
	return result
}

// Execute performs a single HTTP request and returns the response.
func (r *Runner) Execute(req *collection.Request, authCfg *collection.Auth) (*collection.Response, error) {
	httpReq, err := r.buildRequest(req)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}

	// Apply auth
	if provider := auth.FromConfig(authCfg); provider != nil {
		if err := provider.Apply(httpReq, r.store); err != nil {
			return nil, fmt.Errorf("applying auth: %w", err)
		}
	}

	client := r.clientWithTimeout(req.Timeout)

	start := time.Now()
	httpResp, err := client.Do(httpReq)
	elapsed := time.Since(start)

	if err != nil {
		return nil, fmt.Errorf("executing request: %w", err)
	}
	defer httpResp.Body.Close()

	body, err := io.ReadAll(httpResp.Body)
	if err != nil {
		return nil, fmt.Errorf("reading response body: %w", err)
	}

	headers := make(map[string]string, len(httpResp.Header))
	for k, v := range httpResp.Header {
		headers[k] = strings.Join(v, ", ")
	}

	return &collection.Response{
		StatusCode:   httpResp.StatusCode,
		Status:       httpResp.Status,
		Headers:      headers,
		Body:         body,
		BodyString:   string(body),
		Size:         int64(len(body)),
		ResponseTime: elapsed,
	}, nil
}

func (r *Runner) buildRequest(req *collection.Request) (*http.Request, error) {
	method := strings.ToUpper(req.Method)
	rawURL := r.store.Interpolate(req.URL.Raw)

	// Parse and add query params from the URL object
	parsedURL, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parsing URL %q: %w", rawURL, err)
	}

	q := parsedURL.Query()
	for _, param := range req.URL.Query {
		if param.Disabled {
			continue
		}
		q.Set(r.store.Interpolate(param.Key), r.store.Interpolate(param.Value))
	}
	parsedURL.RawQuery = q.Encode()

	// Build body
	var bodyReader io.Reader
	if req.Body != nil {
		switch req.Body.Mode {
		case "raw", "json":
			bodyReader = bytes.NewBufferString(r.store.Interpolate(req.Body.Raw))
		case "formdata", "urlencoded":
			form := url.Values{}
			for _, kv := range req.Body.FormData {
				if kv.Disabled {
					continue
				}
				form.Set(r.store.Interpolate(kv.Key), r.store.Interpolate(kv.Value))
			}
			bodyReader = strings.NewReader(form.Encode())
		}
	}

	httpReq, err := http.NewRequest(method, parsedURL.String(), bodyReader)
	if err != nil {
		return nil, err
	}

	// Set headers from Postman Header array
	for _, h := range req.Header {
		if h.Disabled {
			continue
		}
		httpReq.Header.Set(r.store.Interpolate(h.Key), r.store.Interpolate(h.Value))
	}

	// Set default User-Agent if not specified (Go's default is often blocked by WAFs)
	if httpReq.Header.Get("User-Agent") == "" {
		httpReq.Header.Set("User-Agent", "PostmanRuntime/7.36.1")
	}
	// Set other default headers that Postman sends (AWS WAFs often require these)
	if httpReq.Header.Get("Accept") == "" {
		httpReq.Header.Set("Accept", "*/*")
	}
	if httpReq.Header.Get("Accept-Encoding") == "" {
		httpReq.Header.Set("Accept-Encoding", "gzip, deflate, br")
	}
	if httpReq.Header.Get("Connection") == "" {
		httpReq.Header.Set("Connection", "keep-alive")
	}

	// Auto-set Content-Type if body present and no Content-Type header
	if req.Body != nil && httpReq.Header.Get("Content-Type") == "" {
		if req.Body.IsJSON() {
			httpReq.Header.Set("Content-Type", "application/json")
		} else if req.Body.Mode == "formdata" || req.Body.Mode == "urlencoded" {
			httpReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
	}

	return httpReq, nil
}

func (r *Runner) clientWithTimeout(requestTimeoutMs int) *http.Client {
	timeout := r.config.Timeout
	if requestTimeoutMs > 0 {
		timeout = time.Duration(requestTimeoutMs) * time.Millisecond
	}
	if timeout == r.config.Timeout {
		r.client.Timeout = timeout
		return r.client
	}
	return &http.Client{Timeout: timeout}
}

// resolveAuth returns the most specific auth: request > item > collection level.
func resolveAuth(requestAuth, itemAuth, collectionAuth *collection.Auth) *collection.Auth {
	if requestAuth != nil {
		return requestAuth
	}
	if itemAuth != nil {
		return itemAuth
	}
	return collectionAuth
}
