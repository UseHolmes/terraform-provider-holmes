package client_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

const (
	testClientID     = "hlmc_test"
	testClientSecret = "hlms_very_secret"
)

func newClient(t *testing.T, fake *fakeapi.Server, secret string) *client.Client {
	t.Helper()
	c, err := client.New(fake.URL+"/", testClientID, secret, "test", &http.Client{Timeout: 5 * time.Second})
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	return c
}

func TestNewRejectsBadSettings(t *testing.T) {
	if _, err := client.New("not a url", "id", "secret", "test", http.DefaultClient); err == nil {
		t.Fatal("expected an error for a relative base URL")
	}
	if _, err := client.New("https://api.example.com", "id", "", "test", http.DefaultClient); err == nil {
		t.Fatal("expected an error for an empty secret")
	}
}

func TestNewRefusesPlainHTTPExceptToThisMachine(t *testing.T) {
	if _, err := client.New("http://api.example.com", "id", "secret", "test", http.DefaultClient); err == nil {
		t.Fatal("expected plain http to another host to be refused")
	}
	for _, local := range []string{"http://localhost:8000", "http://127.0.0.1:8000", "http://[::1]:8000"} {
		if _, err := client.New(local, "id", "secret", "test", http.DefaultClient); err != nil {
			t.Fatalf("expected %s to be allowed: %v", local, err)
		}
	}
}

func TestSignInAndBearer(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()

	if err := c.SignIn(); err != nil {
		t.Fatalf("sign in: %v", err)
	}
	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	if product.EnvironmentID == nil || product.AppID == nil {
		t.Fatalf("product misses its first environment or app: %+v", product)
	}
	if _, err := c.Products().Get(ctx, product.ID); err != nil {
		t.Fatalf("get product: %v", err)
	}
	for _, req := range fake.Requests() {
		if req.Authorization != "Bearer tok-1" {
			t.Fatalf("%s %s sent Authorization %q, want the cached token", req.Method, req.Path, req.Authorization)
		}
	}
	if got := fake.TokenRequests(); got != 1 {
		t.Fatalf("token requests = %d, want 1 (cached)", got)
	}
}

func TestBadCredentials(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, "wrong")

	err := c.SignIn()
	if err == nil || !strings.Contains(err.Error(), "invalid_client") {
		t.Fatalf("sign in error = %v, want invalid_client", err)
	}
	if strings.Contains(err.Error(), "wrong") {
		t.Fatalf("error repeats the secret: %v", err)
	}
	_, err = c.Products().Get(context.Background(), 1)
	if err == nil || !strings.Contains(err.Error(), "invalid_client") {
		t.Fatalf("API call error = %v, want invalid_client", err)
	}
}

func TestTokenRefreshAfterExpiry(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	// oauth2 counts a token as expired 10 seconds early, so a 1-second token is
	// stale at once and every call must fetch a new one.
	fake.SetTokenTTL(time.Second)
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()

	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatalf("create product: %v", err)
	}
	if _, err := c.Products().Get(ctx, product.ID); err != nil {
		t.Fatalf("get product: %v", err)
	}
	if got := fake.TokenRequests(); got != 2 {
		t.Fatalf("token requests = %d, want 2", got)
	}
	requests := fake.Requests()
	if requests[0].Authorization == requests[1].Authorization {
		t.Fatalf("second call reused the expired token %q", requests[1].Authorization)
	}
}

func TestNotFoundAndErrorDetail(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()

	_, err := c.Notes().Get(ctx, 999)
	if !client.IsNotFound(err) {
		t.Fatalf("error = %v, want not found", err)
	}
	_, err = c.CreateNote(ctx, 999, client.NoteCreate{Title: "t", Content: "c"})
	if !client.IsNotFound(err) {
		t.Fatalf("create under a missing product: %v, want not found", err)
	}

	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = c.Products().Update(ctx, product.ID, client.Patch{"app_id": 5})
	if err == nil || client.IsNotFound(err) || !strings.Contains(err.Error(), "HTTP 422: app_id cannot change") {
		t.Fatalf("update error = %v, want the API detail", err)
	}
}

func TestDeleteAndPatch(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()

	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	updated, err := c.Products().Update(ctx, product.ID, client.Patch{"name": "Shop 2"})
	if err != nil || updated.Name != "Shop 2" {
		t.Fatalf("update = %+v, %v", updated, err)
	}
	if err := c.Products().Delete(ctx, product.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, err := c.Products().Get(ctx, product.ID); !client.IsNotFound(err) {
		t.Fatalf("get after delete = %v, want not found", err)
	}
}
