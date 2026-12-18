package client_test

import (
	"context"
	"strings"
	"testing"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

func TestRepositoryRoundTrip(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()
	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	repoIDs := fake.InstallGitHub("example/shop")

	created, err := c.CreateRepository(ctx, product.ID, client.RepositoryCreate{FullName: "example/shop", EnvironmentID: product.EnvironmentID})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if created.ID != repoIDs[0] || created.TestPullRequests || !created.PostPRCheck || created.TargetBranchPattern != "" ||
		created.EnvironmentID == nil || *created.EnvironmentID != *product.EnvironmentID {
		t.Fatalf("created = %+v, want the contract's defaults", created)
	}
	updated, err := c.UpdateRepository(ctx, product.ID, created.ID, client.Patch{"test_pull_requests": true})
	if err != nil || !updated.TestPullRequests {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	_, err = c.UpdateRepository(ctx, product.ID, created.ID, client.Patch{"full_name": "example/other"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 422: full_name cannot change") {
		t.Fatalf("update of full_name = %v, want 422", err)
	}
	if err := c.DeleteRepository(ctx, product.ID, created.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := c.GetRepository(ctx, product.ID, created.ID); !client.IsNotFound(err) {
		t.Fatalf("get after delete = %v, want not found", err)
	}
	if _, err := c.GetRepository(ctx, 999, created.ID); !client.IsNotFound(err) {
		t.Fatalf("get under a missing product = %v, want not found", err)
	}
}

func TestSingletons(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()
	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := c.SlackNotifications(product.ID).Get(ctx); !client.IsNotFound(err) {
		t.Fatalf("get of an unset Slack setting = %v, want not found", err)
	}
	_, err = c.SlackNotifications(product.ID).Put(ctx, client.SlackNotificationsPut{ChannelID: "C1"})
	if err == nil || !strings.Contains(err.Error(), "HTTP 409: Connect Slack in Holmes first") {
		t.Fatalf("put without Slack = %v, want 409", err)
	}
	fake.ConnectSlack(fakeapi.SlackChannel{ID: "C1", Name: "qa", Member: true})
	slack, err := c.SlackNotifications(product.ID).Put(ctx, client.SlackNotificationsPut{ChannelID: "C1"})
	if err != nil || slack.ChannelName != "qa" || !slack.NotifyRunComplete || slack.NotifyRunStarted || slack.ProductID != product.ID {
		t.Fatalf("put = %+v, %v", slack, err)
	}
	if err := c.SlackNotifications(product.ID).Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.SlackNotifications(product.ID).Get(ctx); !client.IsNotFound(err) {
		t.Fatalf("get after delete = %v, want not found", err)
	}

	if _, err := c.ProductiveConnection().Get(ctx); !client.IsNotFound(err) {
		t.Fatalf("get of no connection = %v, want not found", err)
	}
	fake.AddProductiveKey("pk-example", fakeapi.ProductiveOrganization{ID: "1001", Name: "Example"})
	connection, err := c.ProductiveConnection().Put(ctx, client.ProductiveConnectionPut{APIKey: "pk-example"})
	if err != nil || connection.OrganizationID != "1001" {
		t.Fatalf("connect = %+v, %v", connection, err)
	}
	if err := c.ProductiveConnection().Delete(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.ProductiveConnection().Delete(ctx); !client.IsNotFound(err) {
		t.Fatalf("second disconnect = %v, want not found", err)
	}
}
