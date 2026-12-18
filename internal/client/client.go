// Package client is a small typed client for the Holmes public API (/v1).
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Client talks to the Holmes /v1 API. It signs in with an API client's id
// and secret (OAuth2 client credentials) and sends the access token it gets
// as a bearer. The oauth2 package caches the token and fetches a new one
// when it expires.
type Client struct {
	baseURL     string
	userAgent   string
	httpClient  *http.Client
	tokenSource oauth2.TokenSource
}

// TokenPath is where the API hands out access tokens.
const TokenPath = "/v1/oauth/token"

// New builds a client. baseURL is the API root, such as https://api.useholmes.com.
// base is the HTTP client used for every request, token requests included.
func New(baseURL string, clientID string, clientSecret string, userAgent string, base *http.Client) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return nil, fmt.Errorf("base URL %q is not an absolute URL", baseURL)
	}
	// The client secret and every access token travel to this URL, so plain
	// http is refused except to this machine (local development and tests).
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopback(parsed.Hostname())) {
		return nil, fmt.Errorf("base URL %q must use https", baseURL)
	}
	if clientID == "" || clientSecret == "" {
		return nil, errors.New("client id and client secret are both needed")
	}
	root := strings.TrimRight(baseURL, "/")
	credentials := clientcredentials.Config{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		TokenURL:     root + TokenPath,
		AuthStyle:    oauth2.AuthStyleInParams,
	}
	// The oauth2 package keeps this context for every token request it makes later.
	tokenCtx := context.WithValue(context.Background(), oauth2.HTTPClient, base)
	tokenSource := credentials.TokenSource(tokenCtx)
	httpClient := oauth2.NewClient(tokenCtx, tokenSource)
	httpClient.Timeout = base.Timeout
	return &Client{
		baseURL:     root,
		userAgent:   userAgent,
		httpClient:  httpClient,
		tokenSource: tokenSource,
	}, nil
}

// SignIn fetches an access token now, so wrong credentials fail with a clear
// message before any resource is touched.
func (c *Client) SignIn() error {
	_, err := c.tokenSource.Token()
	return signInError(err)
}

// signInError says plainly why the token endpoint refused, without the secret.
func signInError(err error) error {
	if err == nil {
		return nil
	}
	var retrieve *oauth2.RetrieveError
	if errors.As(err, &retrieve) {
		code := retrieve.ErrorCode
		if code == "" && retrieve.Response != nil {
			code = "HTTP " + strconv.Itoa(retrieve.Response.StatusCode)
		}
		if code == "invalid_client" {
			return errors.New("Holmes refused the client id and secret (invalid_client). Check them, or make a new API client in Holmes under Settings › Organisation › API clients")
		}
		return fmt.Errorf("Holmes could not sign in the API client: %s", code)
	}
	return fmt.Errorf("could not reach the Holmes token endpoint: %w", err)
}

// DefaultHTTPClient is the HTTP client the provider uses.
func DefaultHTTPClient() *http.Client {
	return &http.Client{Timeout: 60 * time.Second}
}

// APIError is a non-2xx answer from the API.
type APIError struct {
	StatusCode int
	Method     string
	Path       string
	Detail     string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("%s %s: HTTP %d: %s", e.Method, e.Path, e.StatusCode, e.Detail)
}

// IsNotFound reports whether err is a 404 from the API. The API also answers
// 404 for another organisation's id, so both mean the resource is gone.
func IsNotFound(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound
}

// Patch holds only the fields to change. A nil value sets the field to null.
type Patch map[string]any

func (c *Client) do(ctx context.Context, method string, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode %s %s body: %w", method, path, err)
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		var retrieve *oauth2.RetrieveError
		if errors.As(err, &retrieve) {
			return signInError(retrieve)
		}
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read %s %s answer: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{StatusCode: resp.StatusCode, Method: method, Path: path, Detail: errorDetail(payload)}
	}
	if out == nil {
		return nil
	}
	if len(payload) == 0 {
		return fmt.Errorf("%s %s: HTTP %d with an empty body, expected JSON", method, path, resp.StatusCode)
	}
	if err := json.Unmarshal(payload, out); err != nil {
		return fmt.Errorf("decode %s %s answer: %w", method, path, err)
	}
	return nil
}

// errorDetail reads {"detail": ...}. FastAPI validation errors put a list in
// detail, so anything but a string is shown as its JSON text.
func errorDetail(payload []byte) string {
	var shape struct {
		Detail json.RawMessage `json:"detail"`
	}
	if json.Unmarshal(payload, &shape) != nil || len(shape.Detail) == 0 {
		text := strings.TrimSpace(string(payload))
		if text == "" {
			return "no details in the answer"
		}
		return text
	}
	var text string
	if json.Unmarshal(shape.Detail, &text) == nil {
		return text
	}
	return string(shape.Detail)
}

// Service holds the item path of one resource kind, such as /v1/apps.
type Service[T any] struct {
	client   *Client
	itemPath string
}

func (s Service[T]) create(ctx context.Context, collectionPath string, in any) (*T, error) {
	var out T
	if err := s.client.do(ctx, http.MethodPost, collectionPath, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Get reads one item. A missing item answers an error for which IsNotFound is true.
func (s Service[T]) Get(ctx context.Context, id int64) (*T, error) {
	var out T
	if err := s.client.do(ctx, http.MethodGet, fmt.Sprintf("%s/%d", s.itemPath, id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Update sends only the changed fields and answers the item as it is after the change.
func (s Service[T]) Update(ctx context.Context, id int64, fields Patch) (*T, error) {
	if len(fields) == 0 {
		return s.Get(ctx, id)
	}
	if err := s.client.do(ctx, http.MethodPatch, fmt.Sprintf("%s/%d", s.itemPath, id), fields, nil); err != nil {
		return nil, err
	}
	return s.Get(ctx, id)
}

// Delete removes one item.
func (s Service[T]) Delete(ctx context.Context, id int64) error {
	return s.client.do(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", s.itemPath, id), nil, nil)
}

func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
