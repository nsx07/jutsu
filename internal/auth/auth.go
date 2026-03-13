package auth

import (
	"net/http"

	"github.com/internal/jutsu/internal/collection"
	"github.com/internal/jutsu/internal/env"
)

// Provider applies authentication to an HTTP request.
type Provider interface {
	Apply(req *http.Request, store *env.Store) error
}

// FromConfig creates the appropriate auth provider from a Postman-style Auth config.
// Returns nil if auth is nil or type is "noauth".
func FromConfig(auth *collection.Auth) Provider {
	if auth == nil || auth.Type == "noauth" {
		return nil
	}
	switch auth.Type {
	case "bearer":
		token := auth.GetBearerToken()
		if token != "" {
			return &BearerProvider{Token: token}
		}
	case "apikey":
		key, value, in := auth.GetAPIKey()
		if key != "" {
			return &APIKeyProvider{Key: key, Value: value, In: in}
		}
	}
	return nil
}

// BearerProvider injects an Authorization: Bearer <token> header.
type BearerProvider struct {
	Token string
}

func (b *BearerProvider) Apply(req *http.Request, store *env.Store) error {
	token := store.Interpolate(b.Token)
	req.Header.Set("Authorization", "Bearer "+token)
	return nil
}

// APIKeyProvider injects an API key in a header or query parameter.
type APIKeyProvider struct {
	Key   string
	Value string
	In    string
}

func (a *APIKeyProvider) Apply(req *http.Request, store *env.Store) error {
	key := store.Interpolate(a.Key)
	value := store.Interpolate(a.Value)

	switch a.In {
	case "query":
		q := req.URL.Query()
		q.Set(key, value)
		req.URL.RawQuery = q.Encode()
	default:
		req.Header.Set(key, value)
	}
	return nil
}
