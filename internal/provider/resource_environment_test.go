package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestEnvironmentLifecycle(t *testing.T) {
	h := newHarness(t, newEnvironmentResource)
	product := makeProduct(t, h)
	planned := environmentModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Name: types.StringValue("Production"),
		BaseURL: types.StringValue("https://www.example.com"), EnvType: types.StringValue("production"),
		BrowserTimezone: types.StringUnknown(),
	}
	state := h.create(planned, planned)
	if body := h.lastBody("POST"); body["browser_timezone"] != nil {
		t.Fatalf("create sent an unknown value: %v", body)
	}
	var created environmentModel
	h.get(state, &created)
	if created.BrowserTimezone.ValueString() != "UTC" || created.EnvType.ValueString() != "production" {
		t.Fatalf("created = %+v", created)
	}

	h.fake.ResetRequests()
	moved := created
	moved.BaseURL = types.StringValue("https://prod.example.com")
	state = h.update(state, moved, moved)
	assertKeys(t, h.lastBody("PATCH"), "base_url")

	var read environmentModel
	h.get(h.read(state), &read)
	if read.BaseURL.ValueString() != "https://prod.example.com" {
		t.Fatalf("read = %+v", read)
	}
	h.delete(state)
	h.assertGoneAfterRemoval("environments", created.ID.ValueInt64(), state)
}
