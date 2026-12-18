package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestPersonaLifecycle(t *testing.T) {
	h := newHarness(t, newPersonaResource)
	product := makeProduct(t, h)
	planned := personaModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Handle: types.StringValue("customer"),
		Name: types.StringValue("Customer"), Description: types.StringValue("Signs up, orders and pays."),
		IsDefault: types.BoolValue(true),
	}
	state := h.create(planned, planned)
	var created personaModel
	h.get(state, &created)
	if !created.IsDefault.ValueBool() || created.Description.ValueString() != "Signs up, orders and pays." {
		t.Fatalf("created = %+v", created)
	}

	h.fake.ResetRequests()
	changed := created
	changed.Name = types.StringValue("Shopper")
	changed.IsDefault = types.BoolValue(false)
	state = h.update(state, changed, changed)
	assertKeys(t, h.lastBody("PATCH"), "name", "is_default")

	h.fake.ResetRequests()
	same := h.update(state, changed, changed)
	for _, req := range h.fake.Requests() {
		if req.Method == "PATCH" {
			t.Fatalf("an update with nothing changed sent PATCH %v", req.Body)
		}
	}
	var read personaModel
	h.get(h.read(same), &read)
	if read.Name.ValueString() != "Shopper" || read.IsDefault.ValueBool() {
		t.Fatalf("read = %+v", read)
	}
	h.delete(state)
	h.assertGoneAfterRemoval("personas", created.ID.ValueInt64(), state)
}
