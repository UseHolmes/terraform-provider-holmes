package fakeapi

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// kind describes one resource kind of the contract.
type kind struct {
	name       string   // items key and item path, such as "apps" for /v1/apps/{id}
	parentKind string   // kind of the parent in the create path
	parentKey  string   // field that holds the parent id, such as product_id
	required   []string // fields a create must have
	patchable  []string // fields a PATCH may change
	defaults   map[string]any
}

var (
	environments = kind{
		name: "environments", parentKind: "products", parentKey: "product_id",
		required:  []string{"name", "base_url"},
		patchable: []string{"name", "base_url", "env_type", "browser_timezone"},
		defaults:  map[string]any{"env_type": "staging", "browser_timezone": "UTC"},
	}
	apps = kind{
		name: "apps", parentKind: "products", parentKey: "product_id",
		required:  []string{"key", "name"},
		patchable: []string{"name", "description", "app_type", "urls"},
		defaults:  map[string]any{"description": nil, "app_type": "web", "is_primary": false, "urls": []any{}},
	}
	personas = kind{
		name: "personas", parentKind: "products", parentKey: "product_id",
		required:  []string{"handle", "name"},
		patchable: []string{"handle", "name", "description", "is_default"},
		defaults:  map[string]any{"description": nil, "is_default": false},
	}
	notes = kind{
		name: "notes", parentKind: "products", parentKey: "product_id",
		required:  []string{"title", "content"},
		patchable: []string{"title", "content", "pinned"},
		defaults:  map[string]any{"pinned": false},
	}
	accounts = kind{
		name: "accounts", parentKind: "personas", parentKey: "persona_id",
		required:  []string{"environment_id", "username"},
		patchable: []string{"persona_id", "username", "login_method", "mfa_method", "login_instructions", "password", "mfa_secret"},
		defaults: map[string]any{
			"login_method": "credentials", "mfa_method": nil, "login_instructions": nil,
			"has_password": false, "has_mfa_secret": false,
		},
	}
	products = kind{name: "products", patchable: []string{"name", "url"}}
)

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/products", s.createProduct)
	for _, k := range []kind{products, environments, apps, personas, notes, accounts} {
		mux.HandleFunc("GET /v1/"+k.name+"/{id}", s.get(k))
		mux.HandleFunc("PATCH /v1/"+k.name+"/{id}", s.patch(k))
		mux.HandleFunc("DELETE /v1/"+k.name+"/{id}", s.remove(k))
	}
	mux.HandleFunc("POST /v1/products/{parent}/environments", s.create(environments))
	mux.HandleFunc("POST /v1/products/{parent}/apps", s.create(apps))
	mux.HandleFunc("POST /v1/products/{parent}/personas", s.create(personas))
	mux.HandleFunc("POST /v1/products/{parent}/notes", s.create(notes))
	mux.HandleFunc("POST /v1/personas/{parent}/accounts", s.create(accounts))
	s.integrationRoutes(mux)
	return mux
}

func notFound(w http.ResponseWriter) {
	writeJSON(w, http.StatusNotFound, map[string]any{"detail": "Not found"})
}

// store adds an item and answers it. Call with s.mu held.
func (s *Server) store(kindName string, item map[string]any) map[string]any {
	s.nextID++
	item["id"] = s.nextID
	if s.items[kindName] == nil {
		s.items[kindName] = map[int64]map[string]any{}
	}
	s.items[kindName][s.nextID] = item
	return item
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	name, _ := body["name"].(string)
	url := normalize(body["url"])
	if name == "" || url == "" {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": "name and url are required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	product := s.store("products", map[string]any{"name": name, "url": url})
	productID := product["id"]
	environment := s.store("environments", map[string]any{
		"product_id": productID, "name": "Staging", "env_type": "staging", "base_url": url, "browser_timezone": "UTC",
	})
	app := s.store("apps", map[string]any{
		"product_id": productID, "key": "web", "name": "Website", "description": nil, "app_type": "web",
		"is_primary": true, "urls": []any{map[string]any{"environment_id": environment["id"], "url": url}},
	})
	product["environment_id"] = environment["id"]
	product["app_id"] = app["id"]
	writeJSON(w, http.StatusCreated, product)
}

func (s *Server) create(k kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := bodyOf(r)
		for _, field := range k.required {
			if body[field] == nil {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": []any{map[string]any{"loc": []any{"body", field}, "msg": "Field required"}}})
				return
			}
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		parentID := pathID(r, "parent")
		if _, ok := s.items[k.parentKind][parentID]; !ok {
			notFound(w)
			return
		}
		item := map[string]any{k.parentKey: parentID}
		for field, value := range k.defaults {
			item[field] = value
		}
		var secrets Secrets
		for field, value := range body {
			switch field {
			case "password":
				secrets.Password, _ = value.(string)
				item["has_password"] = secrets.Password != ""
			case "mfa_secret":
				secrets.MFASecret, _ = value.(string)
				item["has_mfa_secret"] = secrets.MFASecret != ""
			default:
				item[field] = normalizeField(field, value)
			}
		}
		stored := s.store(k.name, item)
		if k.name == "accounts" {
			s.secrets[stored["id"].(int64)] = secrets
		}
		writeJSON(w, http.StatusCreated, stored)
	}
}

func (s *Server) get(k kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		item, ok := s.items[k.name][pathID(r, "id")]
		if !ok {
			notFound(w)
			return
		}
		writeJSON(w, http.StatusOK, item)
	}
}

func (s *Server) patch(k kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body := bodyOf(r)
		s.mu.Lock()
		defer s.mu.Unlock()
		id := pathID(r, "id")
		item, ok := s.items[k.name][id]
		if !ok {
			notFound(w)
			return
		}
		for field := range body {
			if !slices.Contains(k.patchable, field) {
				writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": field + " cannot change"})
				return
			}
		}
		if target, moving := body["persona_id"]; moving {
			if _, ok := s.items["personas"][toInt64(target)]; !ok {
				notFound(w)
				return
			}
			body["persona_id"] = toInt64(target)
		}
		for field, value := range body {
			switch field {
			case "password":
				secrets := s.secrets[id]
				secrets.Password, _ = value.(string)
				s.secrets[id] = secrets
				item["has_password"] = secrets.Password != ""
			case "mfa_secret":
				secrets := s.secrets[id]
				secrets.MFASecret, _ = value.(string)
				s.secrets[id] = secrets
				item["has_mfa_secret"] = secrets.MFASecret != ""
			default:
				item[field] = normalizeField(field, value)
			}
		}
		writeJSON(w, http.StatusOK, item)
	}
}

func (s *Server) remove(k kind) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		id := pathID(r, "id")
		if _, ok := s.items[k.name][id]; !ok {
			notFound(w)
			return
		}
		if k.name == "personas" {
			for _, account := range s.items["accounts"] {
				if toInt64(account["persona_id"]) == id {
					writeJSON(w, http.StatusConflict, map[string]any{"detail": "This persona still has test accounts. Delete or move them first."})
					return
				}
			}
		}
		delete(s.items[k.name], id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// normalize mimics the backend's URL cleanup: lowercase scheme and host, no trailing slash.
func normalize(value any) string {
	raw, _ := value.(string)
	trimmed := strings.TrimRight(raw, "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return trimmed
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	return parsed.String()
}

func normalizeField(field string, value any) any {
	switch field {
	case "url", "base_url":
		return normalize(value)
	case "urls":
		list, _ := value.([]any)
		cleaned := make([]any, 0, len(list))
		for _, element := range list {
			entry, _ := element.(map[string]any)
			cleaned = append(cleaned, map[string]any{"environment_id": entry["environment_id"], "url": normalize(entry["url"])})
		}
		return cleaned
	}
	return value
}

func toInt64(value any) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case float64:
		return int64(v)
	}
	return -1
}
