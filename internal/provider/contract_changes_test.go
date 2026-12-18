package provider

import (
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

func TestNormalURL(t *testing.T) {
	same := [][2]string{
		{"https://Staging.Example.com/", "https://staging.example.com"},
		{"HTTPS://www.example.com/shop/", "https://www.example.com/shop"},
	}
	for _, pair := range same {
		if normalURL(pair[0]) != normalURL(pair[1]) {
			t.Errorf("%q and %q should match", pair[0], pair[1])
		}
	}
	if normalURL("https://www.example.com/Shop") == normalURL("https://www.example.com/shop") {
		t.Error("the path is case sensitive")
	}
}

// Holmes cleans up URLs. The configured spelling stays in state, so plans show no drift.
func TestProductURLNormalisedAndUpdatedInPlace(t *testing.T) {
	h := newHarness(t, newProductResource)
	planned := productModel{
		ID: types.Int64Unknown(), Name: types.StringValue("Shop"), URL: types.StringValue("https://Staging.Example.com/"),
		EnvironmentID: types.Int64Unknown(), AppID: types.Int64Unknown(),
	}
	state := h.create(planned, planned)
	var created productModel
	h.get(state, &created)
	if created.URL.ValueString() != "https://Staging.Example.com/" {
		t.Fatalf("url in state = %q, want the configured spelling", created.URL.ValueString())
	}
	var read productModel
	h.get(h.read(state), &read)
	if read.URL != created.URL {
		t.Fatalf("read url = %q, drifted", read.URL.ValueString())
	}

	h.fake.ResetRequests()
	moved := created
	moved.URL = types.StringValue("https://www.example.com")
	state = h.update(state, moved, moved)
	assertKeys(t, h.lastBody("PATCH"), "url")
	if h.fake.Item("products", created.ID.ValueInt64())["url"] != "https://www.example.com" {
		t.Fatal("url was not changed in place")
	}

	// The server's real change still shows up.
	h.fake.Set("products", created.ID.ValueInt64(), "url", "https://other.example.com")
	h.get(h.read(state), &read)
	if read.URL.ValueString() != "https://other.example.com" {
		t.Fatalf("read url = %q, want the server's new url", read.URL.ValueString())
	}
}

func TestProductReadToleratesNullIDs(t *testing.T) {
	h := newHarness(t, newProductResource)
	product := makeProduct(t, h)
	var model productModel
	model.URL = types.StringNull()
	model.fill(product)
	h.fake.Set("products", product.ID, "environment_id", nil)
	h.fake.Set("products", product.ID, "app_id", nil)
	var read productModel
	h.get(h.read(h.state(&model)), &read)
	if !read.EnvironmentID.IsNull() || !read.AppID.IsNull() {
		t.Fatalf("read = %+v, want null ids", read)
	}
}

func TestEnvironmentBaseURLNormalised(t *testing.T) {
	h := newHarness(t, newEnvironmentResource)
	product := makeProduct(t, h)
	planned := environmentModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Name: types.StringValue("Production"),
		BaseURL: types.StringValue("https://WWW.example.com/"), EnvType: types.StringUnknown(), BrowserTimezone: types.StringUnknown(),
	}
	state := h.create(planned, planned)
	var read environmentModel
	h.get(h.read(state), &read)
	if read.BaseURL.ValueString() != "https://WWW.example.com/" {
		t.Fatalf("base_url = %q, drifted", read.BaseURL.ValueString())
	}
}

func TestAppURLsNormalised(t *testing.T) {
	h := newHarness(t, newAppResource)
	product := makeProduct(t, h)
	configured := urlList(t, *product.EnvironmentID, "https://Admin.example.com/")
	planned := appModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Key: types.StringValue("admin"),
		Name: types.StringValue("Admin"), Description: types.StringNull(), AppType: types.StringUnknown(),
		IsPrimary: types.BoolUnknown(), URLs: configured,
	}
	state := h.create(planned, planned)
	var read appModel
	h.get(h.read(state), &read)
	if !read.URLs.Equal(configured) {
		t.Fatalf("urls = %v, want the configured spelling", read.URLs)
	}
}

func TestTestAccountMovesToAnotherPersona(t *testing.T) {
	h := newHarness(t, newTestAccountResource)
	product := makeProduct(t, h)
	customer, err := h.client.CreatePersona(h.ctx, product.ID, client.PersonaCreate{Handle: "customer", Name: "Customer"})
	if err != nil {
		t.Fatal(err)
	}
	admin, err := h.client.CreatePersona(h.ctx, product.ID, client.PersonaCreate{Handle: "admin", Name: "Admin"})
	if err != nil {
		t.Fatal(err)
	}
	planned := testAccountModel{
		ID: types.Int64Unknown(), PersonaID: types.Int64Value(customer.ID), EnvironmentID: types.Int64Value(*product.EnvironmentID),
		Username: types.StringValue("qa@example.com"), LoginMethod: types.StringUnknown(),
		MFAMethod: types.StringNull(), LoginInstructions: types.StringNull(),
		Password: types.StringNull(), PasswordWOVersion: types.Int64Null(),
		MFASecret: types.StringNull(), MFASecretWOVersion: types.Int64Null(),
		HasPassword: types.BoolUnknown(), HasMFASecret: types.BoolUnknown(),
	}
	state := h.create(planned, planned)
	var created testAccountModel
	h.get(state, &created)

	h.fake.ResetRequests()
	moved := created
	moved.PersonaID = types.Int64Value(admin.ID)
	state = h.update(state, moved, moved)
	assertKeys(t, h.lastBody("PATCH"), "persona_id")
	var read testAccountModel
	h.get(h.read(state), &read)
	if read.PersonaID.ValueInt64() != admin.ID || read.ID != created.ID {
		t.Fatalf("read = %+v, want the same account under persona %d", read, admin.ID)
	}
}

func TestPersonaDeleteConflictShowsDetail(t *testing.T) {
	h := newHarness(t, newPersonaResource)
	product := makeProduct(t, h)
	persona, err := h.client.CreatePersona(h.ctx, product.ID, client.PersonaCreate{Handle: "customer", Name: "Customer"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.client.CreateTestAccount(h.ctx, persona.ID, client.TestAccountCreate{
		EnvironmentID: *product.EnvironmentID, Username: "qa@example.com",
	}); err != nil {
		t.Fatal(err)
	}
	var model personaModel
	model.fill(persona)
	diags := h.tryDelete(h.state(&model))
	if !diags.HasError() {
		t.Fatal("deleting a persona with accounts succeeded")
	}
	got := diags.Errors()[0]
	if !strings.Contains(got.Summary(), "HTTP 409") || got.Detail() != "This persona still has test accounts. Delete or move them first." {
		t.Fatalf("diagnostic = %q: %q", got.Summary(), got.Detail())
	}
}
