package provider

import (
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func urlList(t *testing.T, environmentID int64, url string) types.List {
	t.Helper()
	element, diags := types.ObjectValue(appURLType.AttrTypes, map[string]attr.Value{
		"environment_id": types.Int64Value(environmentID),
		"url":            types.StringValue(url),
	})
	if diags.HasError() {
		t.Fatal(diags)
	}
	list, diags := types.ListValue(appURLType, []attr.Value{element})
	if diags.HasError() {
		t.Fatal(diags)
	}
	return list
}

func TestAppLifecycle(t *testing.T) {
	h := newHarness(t, newAppResource)
	product := makeProduct(t, h)
	planned := appModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(product.ID), Key: types.StringValue("admin"),
		Name: types.StringValue("Admin"), Description: types.StringNull(), AppType: types.StringUnknown(),
		IsPrimary: types.BoolUnknown(), URLs: urlList(t, *product.EnvironmentID, "https://admin.staging.example.com"),
	}
	state := h.create(planned, planned)
	body := h.lastBody("POST")
	if urls, _ := body["urls"].([]any); len(urls) != 1 {
		t.Fatalf("create body urls = %v", body["urls"])
	}
	var created appModel
	h.get(state, &created)
	if created.AppType.ValueString() != "web" || created.IsPrimary.ValueBool() || !created.URLs.Equal(planned.URLs) {
		t.Fatalf("created = %+v", created)
	}

	h.fake.ResetRequests()
	changed := created
	changed.Description = types.StringValue("Back office")
	changed.URLs = urlList(t, *product.EnvironmentID, "https://admin2.staging.example.com")
	state = h.update(state, changed, changed)
	assertKeys(t, h.lastBody("PATCH"), "description", "urls")

	var read appModel
	h.get(h.read(state), &read)
	if !read.URLs.Equal(changed.URLs) || read.Description.ValueString() != "Back office" {
		t.Fatalf("read = %+v", read)
	}

	h.fake.ResetRequests()
	cleared := read
	cleared.Description = types.StringNull()
	state = h.update(state, cleared, cleared)
	body = h.lastBody("PATCH")
	if value, ok := body["description"]; !ok || value != nil || len(body) != 1 {
		t.Fatalf("clearing description sent %v, want {description: null}", body)
	}

	h.delete(state)
	h.assertGoneAfterRemoval("apps", created.ID.ValueInt64(), state)
}

func TestImportPrimaryApp(t *testing.T) {
	h := newHarness(t, newAppResource)
	product := makeProduct(t, h)
	state, ok := h.importID(itoa(*product.AppID))
	if !ok {
		t.Fatal("import failed")
	}
	var read appModel
	h.get(h.read(state), &read)
	if !read.IsPrimary.ValueBool() || read.Key.ValueString() != "web" {
		t.Fatalf("imported app = %+v", read)
	}
}
