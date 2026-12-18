package fakeapi

import (
	"fmt"
	"maps"
	"net/http"
	"strconv"
	"strings"
)

// SlackChannel is a channel of the organisation's Slack workspace.
type SlackChannel struct {
	ID     string
	Name   string
	Member bool // whether the Holmes app is in the channel
}

// ProductiveOrganization is a Productive organisation an API key reads.
type ProductiveOrganization struct {
	ID   string
	Name string
}

// slackDefaults mirrors SLACK_DEFAULTS in the backend.
var slackDefaults = map[string]bool{
	"notify_run_started":          false,
	"notify_run_complete":         true,
	"notify_run_failed":           true,
	"notify_issues_found":         false,
	"notify_tests_pending_review": false,
}

// integrations holds the organisation's connections and the products' settings.
type integrations struct {
	githubInstalled    bool
	githubRepos        map[string]string                   // lowercased full name → repo id
	githubNames        map[string]string                   // repo id → full name as GitHub spells it
	repositories       map[int64]map[string]map[string]any // product id → repo id → repository
	slackConnected     bool
	slackChannels      map[string]SlackChannel             // channel id → channel
	slack              map[int64]map[string]any            // product id → settings, with "enabled"
	productiveKeys     map[string][]ProductiveOrganization // API key → organisations it reads
	productiveKey      string                              // key of the connection, "" when not connected
	productiveOrg      ProductiveOrganization              // organisation of the connection
	productiveProjects map[int64]map[string]any            // product id → settings, with "enabled"
	previews           map[int64]previewSettings           // product id → previews, when not the defaults
	bypassSecrets      map[int64]string                    // product id → Vercel bypass secret of its primary app
}

func newIntegrations() integrations {
	return integrations{
		githubRepos:        map[string]string{},
		githubNames:        map[string]string{},
		repositories:       map[int64]map[string]map[string]any{},
		slackChannels:      map[string]SlackChannel{},
		slack:              map[int64]map[string]any{},
		productiveKeys:     map[string][]ProductiveOrganization{},
		productiveProjects: map[int64]map[string]any{},
		previews:           map[int64]previewSettings{},
		bypassSecrets:      map[int64]string{},
	}
}

const (
	connectSlackFirst      = "Connect Slack in Holmes first: Settings › Integrations"
	connectGitHubFirst     = "Connect GitHub in Holmes first: Settings › Integrations"
	connectProductiveFirst = "Connect Productive in Holmes first: Settings › Integrations"
)

// InstallGitHub installs the Holmes GitHub app on these repositories and
// answers their GitHub ids, in order.
func (s *Server) InstallGitHub(fullNames ...string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.integrations.githubInstalled = true
	ids := make([]string, 0, len(fullNames))
	for _, fullName := range fullNames {
		s.nextID++
		id := strconv.FormatInt(9000+s.nextID, 10)
		s.integrations.githubRepos[strings.ToLower(fullName)] = id
		s.integrations.githubNames[id] = fullName
		ids = append(ids, id)
	}
	return ids
}

// ConnectSlack connects the organisation's Slack workspace with these channels.
func (s *Server) ConnectSlack(channels ...SlackChannel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.integrations.slackConnected = true
	for _, channel := range channels {
		s.integrations.slackChannels[channel.ID] = channel
	}
}

// AddProductiveKey makes Productive accept this API key, which reads these organisations.
func (s *Server) AddProductiveKey(key string, organizations ...ProductiveOrganization) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.integrations.productiveKeys[key] = organizations
}

// ProductiveKey answers the API key of the Productive connection, "" when not connected.
func (s *Server) ProductiveKey() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.integrations.productiveKey
}

// DisconnectProductive ends the Productive connection, as an admin in the UI would.
func (s *Server) DisconnectProductive() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.integrations.productiveKey = ""
}

// UnlinkRepository unlinks a repository behind Terraform's back.
func (s *Server) UnlinkRepository(productID int64, repoID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.integrations.repositories[productID], repoID)
}

// Repository answers a copy of a linked repository, or nil.
func (s *Server) Repository(productID int64, repoID string) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	repository, ok := s.integrations.repositories[productID][repoID]
	if !ok {
		return nil
	}
	return maps.Clone(repository)
}

// Slack answers a copy of a product's Slack settings, "enabled" included, or nil.
func (s *Server) Slack(productID int64) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.integrations.slack[productID])
}

// ProductiveProject answers a copy of a product's Productive settings, "enabled" included, or nil.
func (s *Server) ProductiveProject(productID int64) map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return maps.Clone(s.integrations.productiveProjects[productID])
}

func (s *Server) integrationRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/products/{product}/repositories", s.listRepositories)
	mux.HandleFunc("POST /v1/products/{product}/repositories", s.createRepository)
	mux.HandleFunc("GET /v1/products/{product}/repositories/{repo}", s.getRepository)
	mux.HandleFunc("PATCH /v1/products/{product}/repositories/{repo}", s.patchRepository)
	mux.HandleFunc("DELETE /v1/products/{product}/repositories/{repo}", s.deleteRepository)
	mux.HandleFunc("GET /v1/products/{product}/slack", s.getSettings("slack"))
	mux.HandleFunc("PUT /v1/products/{product}/slack", s.putSlack)
	mux.HandleFunc("DELETE /v1/products/{product}/slack", s.disableSettings("slack"))
	mux.HandleFunc("GET /v1/productive-connection", s.getProductiveConnection)
	mux.HandleFunc("PUT /v1/productive-connection", s.putProductiveConnection)
	mux.HandleFunc("DELETE /v1/productive-connection", s.deleteProductiveConnection)
	mux.HandleFunc("GET /v1/products/{product}/productive", s.getSettings("productive"))
	mux.HandleFunc("PUT /v1/products/{product}/productive", s.putProductiveProject)
	mux.HandleFunc("DELETE /v1/products/{product}/productive", s.disableSettings("productive"))
	mux.HandleFunc("GET /v1/products/{product}/previews", s.getPreviews)
	mux.HandleFunc("PUT /v1/products/{product}/previews", s.putPreviews)
	mux.HandleFunc("DELETE /v1/products/{product}/previews", s.resetPreviews)
}

func detail(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]any{"detail": text})
}

func fieldRequired(w http.ResponseWriter, field string) {
	writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"detail": []any{map[string]any{"loc": []any{"body", field}, "msg": "Field required"}}})
}

// product answers the product id of the path, or false after a 404. Call with s.mu held.
func (s *Server) product(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id := pathID(r, "product")
	if _, ok := s.items["products"][id]; !ok {
		notFound(w)
		return 0, false
	}
	return id, true
}

// environmentOf reports whether value is the id of an environment of the product. Call with s.mu held.
func (s *Server) environmentOf(productID int64, value any) bool {
	environment, ok := s.items["environments"][toInt64(value)]
	return ok && toInt64(environment["product_id"]) == productID
}

func (s *Server) listRepositories(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, ok := s.product(w, r)
	if !ok {
		return
	}
	list := []any{}
	for _, repository := range s.integrations.repositories[productID] {
		list = append(list, repository)
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createRepository(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	fullName, _ := body["full_name"].(string)
	if fullName == "" {
		fieldRequired(w, "full_name")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, ok := s.product(w, r)
	if !ok {
		return
	}
	if !s.integrations.githubInstalled {
		detail(w, http.StatusConflict, connectGitHubFirst)
		return
	}
	repoID, visible := s.integrations.githubRepos[strings.ToLower(fullName)]
	if !visible {
		detail(w, http.StatusUnprocessableEntity, fullName+" isn't in the Holmes GitHub app's repositories")
		return
	}
	if _, linked := s.integrations.repositories[productID][repoID]; linked {
		detail(w, http.StatusConflict, fullName+" is already linked to this product")
		return
	}
	repository := map[string]any{
		"id": repoID, "product_id": productID, "full_name": s.integrations.githubNames[repoID],
		"test_pull_requests": false, "environment_id": nil, "target_branch_pattern": "", "post_pr_check": true,
	}
	changes := maps.Clone(body)
	delete(changes, "full_name")
	saved, problem := s.applyRepository(productID, repository, changes)
	if problem != "" {
		detail(w, http.StatusUnprocessableEntity, problem)
		return
	}
	if s.integrations.repositories[productID] == nil {
		s.integrations.repositories[productID] = map[string]map[string]any{}
	}
	s.integrations.repositories[productID][repoID] = saved
	writeJSON(w, http.StatusCreated, saved)
}

// applyRepository answers the repository with the changes, or why they are refused. Call with s.mu held.
func (s *Server) applyRepository(productID int64, repository map[string]any, changes map[string]any) (map[string]any, string) {
	saved := maps.Clone(repository)
	for field, value := range changes {
		switch field {
		case "test_pull_requests", "post_pr_check", "target_branch_pattern":
			saved[field] = value
		case "environment_id":
			if value != nil && !s.environmentOf(productID, value) {
				return nil, fmt.Sprintf("Environment %v is not in this product", value)
			}
			if value != nil {
				value = toInt64(value)
			}
			saved[field] = value
		default:
			return nil, field + " cannot change"
		}
	}
	if saved["test_pull_requests"] == true && saved["environment_id"] == nil {
		return nil, "Pick the environment Holmes tests pull requests on"
	}
	return saved, ""
}

// linkedRepository answers the product id and repository of the path, or false after a 404. Call with s.mu held.
func (s *Server) linkedRepository(w http.ResponseWriter, r *http.Request) (int64, map[string]any, bool) {
	productID, ok := s.product(w, r)
	if !ok {
		return 0, nil, false
	}
	repository, ok := s.integrations.repositories[productID][r.PathValue("repo")]
	if !ok {
		notFound(w)
		return 0, nil, false
	}
	return productID, repository, true
}

func (s *Server) getRepository(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, repository, ok := s.linkedRepository(w, r); ok {
		writeJSON(w, http.StatusOK, repository)
	}
}

func (s *Server) patchRepository(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, repository, ok := s.linkedRepository(w, r)
	if !ok {
		return
	}
	saved, problem := s.applyRepository(productID, repository, body)
	if problem != "" {
		detail(w, http.StatusUnprocessableEntity, problem)
		return
	}
	s.integrations.repositories[productID][r.PathValue("repo")] = saved
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) deleteRepository(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, _, ok := s.linkedRepository(w, r)
	if !ok {
		return
	}
	delete(s.integrations.repositories[productID], r.PathValue("repo"))
	w.WriteHeader(http.StatusNoContent)
}

// settingsOf answers the per-product settings map of a singleton kind. Call with s.mu held.
func (s *Server) settingsOf(kindName string) map[int64]map[string]any {
	if kindName == "slack" {
		return s.integrations.slack
	}
	return s.integrations.productiveProjects
}

// visible answers the settings as the API shows them, without "enabled".
func visible(productID int64, settings map[string]any) map[string]any {
	out := maps.Clone(settings)
	delete(out, "enabled")
	out["product_id"] = productID
	return out
}

func (s *Server) getSettings(kindName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		productID, ok := s.product(w, r)
		if !ok {
			return
		}
		settings, set := s.settingsOf(kindName)[productID]
		if !set || settings["enabled"] != true {
			notFound(w)
			return
		}
		writeJSON(w, http.StatusOK, visible(productID, settings))
	}
}

// disableSettings turns a product's settings off and keeps them, as the backend does.
func (s *Server) disableSettings(kindName string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		productID, ok := s.product(w, r)
		if !ok {
			return
		}
		if settings, set := s.settingsOf(kindName)[productID]; set {
			settings["enabled"] = false
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *Server) putSlack(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, ok := s.product(w, r)
	if !ok {
		return
	}
	if !s.integrations.slackConnected {
		detail(w, http.StatusConflict, connectSlackFirst)
		return
	}
	channelID, _ := body["channel_id"].(string)
	if channelID == "" {
		fieldRequired(w, "channel_id")
		return
	}
	channel, known := s.integrations.slackChannels[channelID]
	if !known {
		detail(w, http.StatusUnprocessableEntity, "No Slack channel "+channelID)
		return
	}
	if !channel.Member {
		detail(w, http.StatusUnprocessableEntity, "Invite the Holmes app to #"+channel.Name+" first")
		return
	}
	// Merge: keys Terraform does not manage, such as release_channel_id, stay.
	settings := maps.Clone(s.integrations.slack[productID])
	if settings == nil {
		settings = map[string]any{}
	}
	settings["enabled"] = true
	settings["channel_id"] = channelID
	settings["channel_name"] = channel.Name
	for field, fallback := range slackDefaults {
		value, sent := body[field]
		if !sent {
			value = fallback
		}
		settings[field] = value
	}
	s.integrations.slack[productID] = settings
	writeJSON(w, http.StatusOK, visible(productID, settings))
}

func (s *Server) connection() map[string]any {
	return map[string]any{"organization_id": s.integrations.productiveOrg.ID, "organization_name": s.integrations.productiveOrg.Name}
}

func (s *Server) getProductiveConnection(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.integrations.productiveKey == "" {
		notFound(w)
		return
	}
	writeJSON(w, http.StatusOK, s.connection())
}

// putProductiveConnection follows productive_organization in the backend.
func (s *Server) putProductiveConnection(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	key, _ := body["api_key"].(string)
	if key == "" {
		detail(w, http.StatusUnprocessableEntity, "api_key is required")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	organizations, accepted := s.integrations.productiveKeys[key]
	if !accepted {
		detail(w, http.StatusBadRequest, "Productive did not accept this token. Generate a new one in Productive › Settings › API integrations, with Read / Write access.")
		return
	}
	byID := map[string]ProductiveOrganization{}
	for _, organization := range organizations {
		byID[organization.ID] = organization
	}
	var chosen ProductiveOrganization
	chosenID, picked := body["organization_id"].(string)
	switch {
	case len(organizations) == 0:
		detail(w, http.StatusBadRequest, "This token reads no Productive organisation.")
		return
	case s.integrations.productiveKey != "":
		organization, same := byID[s.integrations.productiveOrg.ID]
		if !same {
			detail(w, http.StatusBadRequest, "This token is for another Productive organisation than the connected one. Disconnect that one first.")
			return
		}
		chosen = organization
	case len(organizations) == 1:
		chosen = organizations[0]
	case !picked:
		detail(w, http.StatusBadRequest, fmt.Sprintf("This token reads %d Productive organisations. Send organization_id for the one to connect.", len(organizations)))
		return
	default:
		organization, reads := byID[chosenID]
		if !reads {
			detail(w, http.StatusBadRequest, "This token does not read the chosen Productive organisation.")
			return
		}
		chosen = organization
	}
	s.integrations.productiveKey = key
	s.integrations.productiveOrg = chosen
	writeJSON(w, http.StatusOK, s.connection())
}

func (s *Server) deleteProductiveConnection(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.integrations.productiveKey == "" {
		notFound(w)
		return
	}
	s.integrations.productiveKey = ""
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) putProductiveProject(w http.ResponseWriter, r *http.Request) {
	body := bodyOf(r)
	s.mu.Lock()
	defer s.mu.Unlock()
	productID, ok := s.product(w, r)
	if !ok {
		return
	}
	if s.integrations.productiveKey == "" {
		detail(w, http.StatusConflict, connectProductiveFirst)
		return
	}
	for _, field := range []string{"project_id", "environment_id", "pickup_status_id", "passed_status_id", "failed_status_id"} {
		if body[field] == nil {
			fieldRequired(w, field)
			return
		}
	}
	if !s.environmentOf(productID, body["environment_id"]) {
		detail(w, http.StatusUnprocessableEntity, fmt.Sprintf("Environment %v is not in this product", body["environment_id"]))
		return
	}
	// Merge: keys Terraform does not manage, such as ticketFilterTags, stay.
	settings := maps.Clone(s.integrations.productiveProjects[productID])
	if settings == nil {
		settings = map[string]any{}
	}
	settings["enabled"] = true
	for _, field := range []string{"project_id", "pickup_status_id", "passed_status_id", "failed_status_id"} {
		settings[field] = body[field]
	}
	settings["environment_id"] = toInt64(body["environment_id"])
	settings["post_comment"] = true
	if value, sent := body["post_comment"]; sent {
		settings["post_comment"] = value
	}
	s.integrations.productiveProjects[productID] = settings
	writeJSON(w, http.StatusOK, visible(productID, settings))
}
