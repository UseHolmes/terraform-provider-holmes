package client_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

func TestPreviewsRoundTrip(t *testing.T) {
	fake := fakeapi.New(testClientID, testClientSecret)
	defer fake.Close()
	c := newClient(t, fake, testClientSecret)
	ctx := context.Background()
	product, err := c.CreateProduct(ctx, client.ProductCreate{Name: "Shop", URL: "https://staging.example.com"})
	if err != nil {
		t.Fatal(err)
	}
	previews := c.Previews(product.ID)

	got, err := previews.Get(ctx)
	if err != nil || len(got.URLPatterns) != 0 || !got.UseDeployments || got.VercelBypass || got.VercelBypassSecret != nil {
		t.Fatalf("get of a new product = %+v, %v, want the defaults", got, err)
	}

	_, err = previews.Put(ctx, client.PreviewsPut{URLPatterns: []string{"http://{pr_number}.example.com"}, UseDeployments: true})
	if err == nil || !strings.Contains(err.Error(), "HTTP 422: Pattern must start with https://.") {
		t.Fatalf("put of an http pattern = %v, want 422", err)
	}

	on := true
	saved, err := previews.Put(ctx, client.PreviewsPut{
		URLPatterns: []string{"https://{pr_number}.example.com"}, UseDeployments: false, VercelBypass: &on,
	})
	if err != nil || !slices.Equal(saved.URLPatterns, []string{"https://{pr_number}.example.com"}) || saved.UseDeployments ||
		!saved.VercelBypass || saved.VercelBypassSecret == nil || len(*saved.VercelBypassSecret) != 32 {
		t.Fatalf("put = %+v, %v", saved, err)
	}

	if err := previews.Delete(ctx); err != nil {
		t.Fatal(err)
	}
	reset, err := previews.Get(ctx)
	if err != nil || len(reset.URLPatterns) != 0 || !reset.UseDeployments || !reset.VercelBypass ||
		*reset.VercelBypassSecret != *saved.VercelBypassSecret {
		t.Fatalf("get after delete = %+v, %v, want the defaults with the secret kept", reset, err)
	}

	if _, err := c.Previews(999).Get(ctx); !client.IsNotFound(err) {
		t.Fatalf("get of a missing product = %v, want not found", err)
	}
}
