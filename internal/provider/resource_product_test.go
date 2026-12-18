package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestProductLifecycle(t *testing.T) {
	h := newHarness(t, newProductResource)
	planned := productModel{
		ID: types.Int64Unknown(), Name: types.StringValue("Shop"), URL: types.StringValue("https://staging.example.com"),
		EnvironmentID: types.Int64Unknown(), AppID: types.Int64Unknown(),
	}
	state := h.create(planned, planned)
	var created productModel
	h.get(state, &created)
	if created.ID.IsUnknown() || created.EnvironmentID.ValueInt64() == 0 || created.AppID.ValueInt64() == 0 {
		t.Fatalf("created = %+v, want id, environment_id and app_id", created)
	}

	h.fake.ResetRequests()
	renamed := created
	renamed.Name = types.StringValue("Shop 2")
	state = h.update(state, renamed, renamed)
	assertKeys(t, h.lastBody("PATCH"), "name")

	var read productModel
	h.get(h.read(state), &read)
	if read.Name.ValueString() != "Shop 2" || read.EnvironmentID != created.EnvironmentID {
		t.Fatalf("read = %+v", read)
	}

	h.delete(state)
	if h.fake.Item("products", created.ID.ValueInt64()) != nil {
		t.Fatal("product still exists after delete")
	}
	h.delete(state) // A second delete of a gone product is not an error.
}

func TestProductReadRemovesMissing(t *testing.T) {
	h := newHarness(t, newProductResource)
	product := makeProduct(t, h)
	var model productModel
	model.fill(product)
	h.assertGoneAfterRemoval("products", product.ID, h.state(&model))
}
