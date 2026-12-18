package fakeapi

import (
	"fmt"
	"net/http"
	"strings"
)

// previewSettings is a product's previews; the zero value is not the default, see defaultPreviews.
type previewSettings struct {
	URLPatterns    []string
	UseDeployments bool
}

func defaultPreviews() previewSettings {
	return previewSettings{URLPatterns: []string{}, UseDeployments: true}
}

// previewTokens are the tokens a preview URL pattern may use, as in app/deployments/patterns.py.
var previewTokens = []string{"{ticket", "{pr_number", "{branch_slug", "{head_sha"}

// patternProblem follows the first checks of pattern_problem in the backend.
func patternProblem(pattern string) string {
	if !strings.HasPrefix(pattern, "https://") {
		return "Pattern must start with https://."
	}
	for _, token := range previewTokens {
		if strings.Contains(pattern, token) {
			return ""
		}
	}
	return "Pattern must contain {ticket}, {pr_number}, {branch_slug} or {head_sha}, or every run would test the same URL."
}

// bypassSecretFor is the fixed 32-character secret the fake makes for a product.
func bypassSecretFor(productID int64) string {
	return fmt.Sprintf("vercelbypass%020d", productID)
}

// SetBypassSecret gives a product's primary app a Vercel bypass secret, as a person in Holmes would.
func (s *Server) SetBypassSecret(productID int64, secret string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.integrations.bypassSecrets[productID] = secret
}

// previewsOf answers the previews as the API shows them. Call with s.mu held.
func (s *Server) previewsOf(productID int64) map[string]any {
	settings, set := s.integrations.previews[productID]
	if !set {
		settings = defaultPreviews()
	}
	out := map[string]any{
		"product_id": productID, "url_patterns": settings.URLPatterns, "use_deployments": settings.UseDeployments,
		"vercel_bypass": false, "vercel_bypass_secret": nil,
	}
	if secret, ok := s.integrations.bypassSecrets[productID]; ok {
		out["vercel_bypass"] = true
		out["vercel_bypass_secret"] = secret
	}
	return out
}

// hasWebApp reports whether the product has a web app. Call with s.mu held.
func (s *Server) hasWebApp(productID int64) bool {
	for _, app := range s.items["apps"] {
		if toInt64(app["product_id"]) == productID && app["app_type"] == "web" {
			return true
		}
	}
	return false
}

func (s *Server) getPreviews(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if productID, ok := s.product(w, r); ok {
		writeJSON(w, http.StatusOK, s.previewsOf(productID))
	}
}

// putPreviews reads the body as the backend's model does: defaults for left-out fields, no other fields.
func (s *Server) putPreviews(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	settings := defaultPreviews()
	bypass := false
	for field, value := range body {
		switch field {
		case "url_patterns":
			list, ok := value.([]any)
			if !ok {
				detail(w, http.StatusUnprocessableEntity, "url_patterns must be a list of strings")
				return
			}
			for _, item := range list {
				pattern, ok := item.(string)
				if !ok {
					detail(w, http.StatusUnprocessableEntity, "url_patterns must be a list of strings")
					return
				}
				settings.URLPatterns = append(settings.URLPatterns, strings.TrimSpace(pattern))
			}
		case "use_deployments", "vercel_bypass":
			flag, ok := value.(bool)
			if !ok {
				detail(w, http.StatusUnprocessableEntity, field+" must be true or false")
				return
			}
			if field == "use_deployments" {
				settings.UseDeployments = flag
			} else {
				bypass = flag
			}
		default:
			detail(w, http.StatusUnprocessableEntity, "Extra inputs are not permitted: "+field)
			return
		}
	}
	for _, pattern := range settings.URLPatterns {
		if problem := patternProblem(pattern); problem != "" {
			detail(w, http.StatusUnprocessableEntity, problem)
			return
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, ok := s.product(w, r)
	if !ok {
		return
	}
	if bypass && !s.hasWebApp(productID) {
		detail(w, http.StatusBadRequest, "Vercel protection bypass is for web apps. This product has no web app.")
		return
	}
	s.integrations.previews[productID] = settings
	// false leaves an existing secret alone, as the backend does.
	if _, has := s.integrations.bypassSecrets[productID]; bypass && !has {
		s.integrations.bypassSecrets[productID] = bypassSecretFor(productID)
	}
	writeJSON(w, http.StatusOK, s.previewsOf(productID))
}

// resetPreviews puts the defaults back and keeps the secret.
func (s *Server) resetPreviews(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if productID, ok := s.product(w, r); ok {
		delete(s.integrations.previews, productID)
		w.WriteHeader(http.StatusNoContent)
	}
}
