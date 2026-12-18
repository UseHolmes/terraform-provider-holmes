// Package fakeapi is an in-memory Holmes /v1 API for tests. It follows the
// contract in tasks/2026-12-17-terraform-provider.md: the OAuth2 token
// endpoint, bearer checks, the six resource kinds of round 1 and the
// repository, Slack and Productive settings of round 2 and the previews of round 3.
package fakeapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Request is one call the fake received, after authentication.
type Request struct {
	Method        string
	Path          string
	Authorization string
	Body          map[string]any
}

// Secrets are the write-only values the fake stored for one test account.
type Secrets struct {
	Password  string
	MFASecret string
}

// Server is the fake API.
type Server struct {
	*httptest.Server

	ClientID     string
	ClientSecret string

	mu            sync.Mutex
	tokenTTL      time.Duration
	tokens        map[string]time.Time
	tokenRequests int
	nextID        int64
	items         map[string]map[int64]map[string]any
	secrets       map[int64]Secrets
	requests      []Request
	integrations  integrations
}

// New starts a fake API that accepts the given client id and secret.
func New(clientID string, clientSecret string) *Server {
	s := &Server{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		tokenTTL:     time.Hour,
		tokens:       map[string]time.Time{},
		nextID:       100,
		items:        map[string]map[int64]map[string]any{},
		secrets:      map[int64]Secrets{},
		integrations: newIntegrations(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/oauth/token", s.token)
	mux.Handle("/v1/", s.authenticated(s.routes()))
	s.Server = httptest.NewServer(mux)
	return s
}

// SetTokenTTL sets the expires_in of tokens issued from now on.
func (s *Server) SetTokenTTL(ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenTTL = ttl
}

// TokenRequests counts calls to the token endpoint.
func (s *Server) TokenRequests() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tokenRequests
}

// Requests answers the authenticated calls so far.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Request(nil), s.requests...)
}

// ResetRequests forgets the recorded calls.
func (s *Server) ResetRequests() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.requests = nil
}

// SecretsOf answers the stored password and MFA secret of an account.
func (s *Server) SecretsOf(accountID int64) Secrets {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.secrets[accountID]
}

// Remove deletes an item behind Terraform's back, as a person in the UI would.
func (s *Server) Remove(kind string, id int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.items[kind], id)
}

// Set changes one field of a stored item, as the backend might on its own.
func (s *Server) Set(kind string, id int64, field string, value any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[kind][id][field] = value
}

// Item answers a copy of a stored item, or nil.
func (s *Server) Item(kind string, id int64) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	item, ok := s.items[kind][id]
	if !ok {
		return nil
	}
	copied := map[string]any{}
	for k, v := range item {
		copied[k] = v
	}
	return copied
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokenRequests++
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request"})
		return
	}
	if r.PostForm.Get("grant_type") != "client_credentials" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type"})
		return
	}
	if r.PostForm.Get("client_id") != s.ClientID || r.PostForm.Get("client_secret") != s.ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	token := fmt.Sprintf("tok-%d", s.tokenRequests)
	s.tokens[token] = time.Now().Add(s.tokenTTL)
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   int(s.tokenTTL / time.Second),
	})
}

type bodyKey struct{}

func (s *Server) authenticated(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		token, ok := strings.CutPrefix(header, "Bearer ")
		s.mu.Lock()
		expires, known := s.tokens[token]
		s.mu.Unlock()
		if !ok || !known || time.Now().After(expires) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"detail": "Not authenticated"})
			return
		}
		var body map[string]any
		if r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"detail": "invalid JSON"})
				return
			}
		}
		s.mu.Lock()
		s.requests = append(s.requests, Request{Method: r.Method, Path: r.URL.Path, Authorization: header, Body: body})
		s.mu.Unlock()
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), bodyKey{}, body)))
	})
}

func bodyOf(r *http.Request) map[string]any {
	body, _ := r.Context().Value(bodyKey{}).(map[string]any)
	if body == nil {
		return map[string]any{}
	}
	return body
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func pathID(r *http.Request, name string) int64 {
	id, err := strconv.ParseInt(r.PathValue(name), 10, 64)
	if err != nil {
		return -1
	}
	return id
}
