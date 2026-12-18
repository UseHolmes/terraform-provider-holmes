package client

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// Repository is a GitHub repository linked to a product. ID is GitHub's
// numeric repository id, as a string.
type Repository struct {
	ID                  string `json:"id"`
	ProductID           int64  `json:"product_id"`
	FullName            string `json:"full_name"`
	TestPullRequests    bool   `json:"test_pull_requests"`
	EnvironmentID       *int64 `json:"environment_id"` // null when no environment is picked
	TargetBranchPattern string `json:"target_branch_pattern"`
	PostPRCheck         bool   `json:"post_pr_check"`
}

// RepositoryCreate is the body of POST /v1/products/{product_id}/repositories.
type RepositoryCreate struct {
	FullName            string  `json:"full_name"`
	TestPullRequests    *bool   `json:"test_pull_requests,omitempty"`
	EnvironmentID       *int64  `json:"environment_id,omitempty"`
	TargetBranchPattern *string `json:"target_branch_pattern,omitempty"`
	PostPRCheck         *bool   `json:"post_pr_check,omitempty"`
}

// SlackNotifications is where and when a product posts to Slack.
type SlackNotifications struct {
	ProductID                int64  `json:"product_id"`
	ChannelID                string `json:"channel_id"`
	ChannelName              string `json:"channel_name"`
	NotifyRunStarted         bool   `json:"notify_run_started"`
	NotifyRunComplete        bool   `json:"notify_run_complete"`
	NotifyRunFailed          bool   `json:"notify_run_failed"`
	NotifyIssuesFound        bool   `json:"notify_issues_found"`
	NotifyTestsPendingReview bool   `json:"notify_tests_pending_review"`
}

// SlackNotificationsPut is the body of PUT /v1/products/{product_id}/slack.
// A left-out notify_* takes Holmes's default.
type SlackNotificationsPut struct {
	ChannelID                string `json:"channel_id"`
	NotifyRunStarted         *bool  `json:"notify_run_started,omitempty"`
	NotifyRunComplete        *bool  `json:"notify_run_complete,omitempty"`
	NotifyRunFailed          *bool  `json:"notify_run_failed,omitempty"`
	NotifyIssuesFound        *bool  `json:"notify_issues_found,omitempty"`
	NotifyTestsPendingReview *bool  `json:"notify_tests_pending_review,omitempty"`
}

// ProductiveConnection is the organisation's Productive connection. The API
// never answers the API key.
type ProductiveConnection struct {
	OrganizationID   string `json:"organization_id"`
	OrganizationName string `json:"organization_name"`
}

// ProductiveConnectionPut is the body of PUT /v1/productive-connection.
type ProductiveConnectionPut struct {
	APIKey         string  `json:"api_key"`
	OrganizationID *string `json:"organization_id,omitempty"`
}

// ProductiveProject is the Productive project a product picks tickets up from.
type ProductiveProject struct {
	ProductID      int64  `json:"product_id"`
	ProjectID      string `json:"project_id"`
	EnvironmentID  *int64 `json:"environment_id"` // null when the environment is gone
	PickupStatusID string `json:"pickup_status_id"`
	PassedStatusID string `json:"passed_status_id"`
	FailedStatusID string `json:"failed_status_id"`
	PostComment    bool   `json:"post_comment"`
}

// ProductiveProjectPut is the body of PUT /v1/products/{product_id}/productive.
type ProductiveProjectPut struct {
	ProjectID      string `json:"project_id"`
	EnvironmentID  int64  `json:"environment_id"`
	PickupStatusID string `json:"pickup_status_id"`
	PassedStatusID string `json:"passed_status_id"`
	FailedStatusID string `json:"failed_status_id"`
	PostComment    *bool  `json:"post_comment,omitempty"`
}

// Singleton is a setting there is at most one of, read and written at one path.
type Singleton[T any] struct {
	client *Client
	path   string
}

// Get reads the setting. One that is not set up answers an error for which IsNotFound is true.
func (s Singleton[T]) Get(ctx context.Context) (*T, error) {
	var out T
	if err := s.client.do(ctx, http.MethodGet, s.path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Put sets the whole setting and answers it as saved.
func (s Singleton[T]) Put(ctx context.Context, in any) (*T, error) {
	var out T
	if err := s.client.do(ctx, http.MethodPut, s.path, in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Delete turns the setting off.
func (s Singleton[T]) Delete(ctx context.Context) error {
	return s.client.do(ctx, http.MethodDelete, s.path, nil, nil)
}

// SlackNotifications is the product's Slack setting.
func (c *Client) SlackNotifications(productID int64) Singleton[SlackNotifications] {
	return Singleton[SlackNotifications]{c, fmt.Sprintf("/v1/products/%d/slack", productID)}
}

// ProductiveConnection is the organisation's Productive connection.
func (c *Client) ProductiveConnection() Singleton[ProductiveConnection] {
	return Singleton[ProductiveConnection]{c, "/v1/productive-connection"}
}

// ProductiveProject is the product's Productive project.
func (c *Client) ProductiveProject(productID int64) Singleton[ProductiveProject] {
	return Singleton[ProductiveProject]{c, fmt.Sprintf("/v1/products/%d/productive", productID)}
}

func repositoriesPath(productID int64) string {
	return fmt.Sprintf("/v1/products/%d/repositories", productID)
}

func repositoryPath(productID int64, repoID string) string {
	return repositoriesPath(productID) + "/" + url.PathEscape(repoID)
}

// CreateRepository links a repository the organisation's GitHub app can see to a product.
func (c *Client) CreateRepository(ctx context.Context, productID int64, in RepositoryCreate) (*Repository, error) {
	var out Repository
	if err := c.do(ctx, http.MethodPost, repositoriesPath(productID), in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetRepository reads one linked repository.
func (c *Client) GetRepository(ctx context.Context, productID int64, repoID string) (*Repository, error) {
	var out Repository
	if err := c.do(ctx, http.MethodGet, repositoryPath(productID, repoID), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateRepository sends only the changed fields and answers the repository after the change.
func (c *Client) UpdateRepository(ctx context.Context, productID int64, repoID string, fields Patch) (*Repository, error) {
	if len(fields) > 0 {
		if err := c.do(ctx, http.MethodPatch, repositoryPath(productID, repoID), fields, nil); err != nil {
			return nil, err
		}
	}
	return c.GetRepository(ctx, productID, repoID)
}

// DeleteRepository unlinks a repository from a product.
func (c *Client) DeleteRepository(ctx context.Context, productID int64, repoID string) error {
	return c.do(ctx, http.MethodDelete, repositoryPath(productID, repoID), nil, nil)
}
