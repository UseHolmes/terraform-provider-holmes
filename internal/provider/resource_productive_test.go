package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
	"github.com/UseHolmes/terraform-provider-holmes/internal/fakeapi"
)

const (
	productiveKey    = "pk-example-first"
	productiveKeyTwo = "pk-example-second"
)

var exampleOrganization = fakeapi.ProductiveOrganization{ID: "1001", Name: "Example"}

func plannedConnection(version int64) productiveConnectionModel {
	return productiveConnectionModel{
		ID: types.StringUnknown(), APIKey: types.StringNull(), APIKeyWOVersion: types.Int64Value(version),
		OrganizationID: types.StringUnknown(), OrganizationName: types.StringUnknown(),
	}
}

func withKey(model productiveConnectionModel, key string) productiveConnectionModel {
	model.APIKey = types.StringValue(key)
	return model
}

func TestProductiveConnectionKeyIsWriteOnly(t *testing.T) {
	h := newHarness(t, newProductiveConnectionResource)
	h.fake.AddProductiveKey(productiveKey, exampleOrganization)
	h.fake.AddProductiveKey(productiveKeyTwo, exampleOrganization)

	planned := plannedConnection(1)
	state := h.create(planned, withKey(planned, productiveKey))
	if h.fake.ProductiveKey() != productiveKey {
		t.Fatal("fake did not store the key")
	}
	var created productiveConnectionModel
	h.get(state, &created)
	if !created.APIKey.IsNull() || created.ID.ValueString() != "productive" ||
		created.OrganizationID.ValueString() != "1001" || created.OrganizationName.ValueString() != "Example" {
		t.Fatalf("created = %+v, want no key in state", created)
	}

	// An update that leaves api_key_wo_version alone sends nothing.
	h.fake.ResetRequests()
	state = h.update(state, created, withKey(created, productiveKeyTwo))
	for _, req := range h.fake.Requests() {
		if req.Method != "GET" {
			t.Fatalf("update without a version bump sent %s %s", req.Method, req.Path)
		}
	}
	if h.fake.ProductiveKey() != productiveKey {
		t.Fatal("key changed without a version bump")
	}

	// Bumping the version sends the new key.
	rotated := created
	rotated.APIKeyWOVersion = types.Int64Value(2)
	state = h.update(state, rotated, withKey(rotated, productiveKeyTwo))
	if h.fake.ProductiveKey() != productiveKeyTwo {
		t.Fatal("key was not rotated")
	}
	var after productiveConnectionModel
	h.get(state, &after)
	if !after.APIKey.IsNull() || after.APIKeyWOVersion.ValueInt64() != 2 {
		t.Fatalf("after rotation = %+v", after)
	}

	h.delete(state)
	if h.fake.ProductiveKey() != "" {
		t.Fatal("delete did not disconnect")
	}
	if gone := h.read(state); !gone.Raw.IsNull() {
		t.Fatalf("read after disconnect kept the connection in state: %v", gone.Raw)
	}
}

func TestProductiveConnectionChoosesOrganization(t *testing.T) {
	h := newHarness(t, newProductiveConnectionResource)
	h.fake.AddProductiveKey(productiveKey, exampleOrganization, fakeapi.ProductiveOrganization{ID: "1002", Name: "Example Two"})

	planned := plannedConnection(1)
	_, diags := h.tryCreate(planned, withKey(planned, productiveKey))
	assertRefused(t, diags, "400", "This token reads 2 Productive organisations. Send organization_id for the one to connect.")

	planned.OrganizationID = types.StringValue("1002")
	state := h.create(planned, withKey(planned, productiveKey))
	var created productiveConnectionModel
	h.get(state, &created)
	if created.OrganizationName.ValueString() != "Example Two" {
		t.Fatalf("created = %+v", created)
	}

	_, diags = h.tryCreate(planned, withKey(planned, "pk-wrong"))
	assertRefused(t, diags, "400", "Productive did not accept this token. Generate a new one in Productive › Settings › API integrations, with Read / Write access.")
}

func TestProductiveConnectionImport(t *testing.T) {
	h := newHarness(t, newProductiveConnectionResource)
	h.fake.AddProductiveKey(productiveKey, exampleOrganization)
	planned := plannedConnection(1)
	h.create(planned, withKey(planned, productiveKey))

	imported, ok := h.importID("productive")
	if !ok {
		t.Fatal("import of productive failed")
	}
	var read productiveConnectionModel
	h.get(h.read(imported), &read)
	if read.OrganizationID.ValueString() != "1001" || !read.APIKey.IsNull() {
		t.Fatalf("imported = %+v", read)
	}
	if _, ok := h.importID("1"); ok {
		t.Fatal("import of 1 succeeded")
	}
}

func plannedProject(productID int64, environmentID int64) productiveProjectModel {
	return productiveProjectModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(productID), ProjectID: types.StringValue("501"),
		EnvironmentID: types.Int64Value(environmentID), PickupStatusID: types.StringValue("11"),
		PassedStatusID: types.StringValue("12"), FailedStatusID: types.StringValue("13"), PostComment: types.BoolValue(true),
	}
}

func TestProductiveProjectLifecycle(t *testing.T) {
	h := newHarness(t, newProductiveProjectResource)
	product := makeProduct(t, h)
	planned := plannedProject(product.ID, *product.EnvironmentID)

	_, diags := h.tryCreate(planned, planned)
	assertRefused(t, diags, "409", "Connect Productive in Holmes first: Settings › Integrations")

	if _, err := h.client.ProductiveConnection().Put(h.ctx, client.ProductiveConnectionPut{APIKey: productiveKey}); err == nil {
		t.Fatal("connect with a key Productive does not know succeeded")
	}
	h.fake.AddProductiveKey(productiveKey, exampleOrganization)
	if _, err := h.client.ProductiveConnection().Put(h.ctx, client.ProductiveConnectionPut{APIKey: productiveKey}); err != nil {
		t.Fatal(err)
	}

	other := makeProduct(t, h)
	elsewhere := plannedProject(product.ID, *other.EnvironmentID)
	_, diags = h.tryCreate(elsewhere, elsewhere)
	assertRefused(t, diags, "422", "Environment "+itoa(*other.EnvironmentID)+" is not in this product")

	state := h.create(planned, planned)
	var created productiveProjectModel
	h.get(state, &created)
	if created.ID.ValueInt64() != product.ID || !created.PostComment.ValueBool() || created.ProjectID.ValueString() != "501" {
		t.Fatalf("created = %+v", created)
	}

	quiet := created
	quiet.PostComment = types.BoolValue(false)
	quiet.FailedStatusID = types.StringValue("14")
	state = h.update(state, quiet, quiet)
	if saved := h.fake.ProductiveProject(product.ID); saved["post_comment"] != false || saved["failed_status_id"] != "14" {
		t.Fatalf("saved = %v", saved)
	}
	var read productiveProjectModel
	h.get(h.read(state), &read)
	if read != quiet {
		t.Fatalf("read = %+v, want %+v", read, quiet)
	}

	h.delete(state)
	if h.fake.ProductiveProject(product.ID)["enabled"] != false {
		t.Fatal("delete did not turn the project off")
	}
	if gone := h.read(state); !gone.Raw.IsNull() {
		t.Fatalf("read of a disabled project kept it in state: %v", gone.Raw)
	}
}
