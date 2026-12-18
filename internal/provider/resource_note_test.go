package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"
)

func TestNoteLifecycle(t *testing.T) {
	h := newHarness(t, newNoteResource)
	product := makeProduct(t, h)
	planned := noteModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Title: types.StringValue("Off limits"),
		Content: types.StringValue("Never place a real order."), Pinned: types.BoolUnknown(),
	}
	state := h.create(planned, planned)
	var created noteModel
	h.get(state, &created)
	if created.Pinned.IsUnknown() || created.Pinned.ValueBool() {
		t.Fatalf("created = %+v, want pinned false from the server", created)
	}

	h.fake.ResetRequests()
	pinned := created
	pinned.Pinned = types.BoolValue(true)
	state = h.update(state, pinned, pinned)
	assertKeys(t, h.lastBody("PATCH"), "pinned")

	var read noteModel
	h.get(h.read(state), &read)
	if !read.Pinned.ValueBool() {
		t.Fatalf("read = %+v", read)
	}
	h.delete(state)
	h.assertGoneAfterRemoval("notes", created.ID.ValueInt64(), state)
}
