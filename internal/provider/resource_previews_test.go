package provider

import (
	"slices"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/tfsdk"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func stringList(values ...string) types.List {
	elements := make([]attr.Value, 0, len(values))
	for _, value := range values {
		elements = append(elements, types.StringValue(value))
	}
	return types.ListValueMust(types.StringType, elements)
}

// plannedPreviews is the plan of a fresh config with these patterns; vercel_bypass is left to the config.
func plannedPreviews(productID int64, bypass types.Bool, patterns ...string) (previewsModel, previewsModel) {
	plan := previewsModel{
		ID: types.Int64Unknown(), ProductID: types.Int64Value(productID), URLPatterns: stringList(patterns...),
		UseDeployments: types.BoolValue(true), VercelBypass: bypass, VercelBypassSecret: types.StringUnknown(),
	}
	if bypass.IsNull() {
		plan.VercelBypass = types.BoolUnknown()
	}
	config := plan
	config.ID = types.Int64Null()
	config.VercelBypass = bypass
	config.VercelBypassSecret = types.StringNull()
	return plan, config
}

func patternsOf(t *testing.T, h *harness, m previewsModel) []string {
	t.Helper()
	var patterns []string
	if diags := m.URLPatterns.ElementsAs(h.ctx, &patterns, false); diags.HasError() {
		t.Fatal(diags)
	}
	return patterns
}

// planSecret runs the secret's plan modifiers as Terraform does when nothing configures it.
func planSecret(t *testing.T, h *harness, prior tfsdk.State) types.String {
	t.Helper()
	var model previewsModel
	h.get(prior, &model)
	req := planmodifier.StringRequest{State: prior, StateValue: model.VercelBypassSecret, PlanValue: types.StringUnknown(), ConfigValue: types.StringNull()}
	resp := planmodifier.StringResponse{PlanValue: req.PlanValue}
	for _, m := range h.schema.Attributes["vercel_bypass_secret"].(schema.StringAttribute).PlanModifiers {
		m.PlanModifyString(h.ctx, req, &resp)
	}
	return resp.PlanValue
}

func TestPreviewsLifecycle(t *testing.T) {
	h := newHarness(t, newPreviewsResource)
	product := makeProduct(t, h)

	plan, config := plannedPreviews(product.ID, types.BoolNull())
	state := h.create(plan, config)
	assertKeys(t, h.lastBody("PUT"), "url_patterns", "use_deployments")
	var created previewsModel
	h.get(state, &created)
	if created.ID.ValueInt64() != product.ID || len(patternsOf(t, h, created)) != 0 || !created.UseDeployments.ValueBool() ||
		created.VercelBypass.ValueBool() || !created.VercelBypassSecret.IsNull() {
		t.Fatalf("created = %+v, want the defaults", created)
	}
	// With no secret yet, the secret stays unknown in the next plan, so turning bypass on can set it.
	if planned := planSecret(t, h, state); !planned.IsUnknown() {
		t.Fatalf("planned secret with none in state = %v, want unknown", planned)
	}

	// Update the patterns.
	plan, config = plannedPreviews(product.ID, types.BoolNull(), "https://{pr_number}.preview.example.com")
	plan.ID, plan.VercelBypass, plan.VercelBypassSecret = created.ID, created.VercelBypass, created.VercelBypassSecret
	state = h.update(state, plan, config)
	var patterned previewsModel
	h.get(state, &patterned)
	if got := patternsOf(t, h, patterned); !slices.Equal(got, []string{"https://{pr_number}.preview.example.com"}) {
		t.Fatalf("patterns = %v", got)
	}

	// Turn the bypass on: Holmes makes a secret.
	plan, config = plannedPreviews(product.ID, types.BoolValue(true), "https://{pr_number}.preview.example.com")
	plan.ID = patterned.ID
	state = h.update(state, plan, config)
	if body := h.lastBody("PUT"); body["vercel_bypass"] != true {
		t.Fatalf("PUT body = %v, want vercel_bypass true", body)
	}
	var bypassed previewsModel
	h.get(state, &bypassed)
	secret := bypassed.VercelBypassSecret.ValueString()
	if !bypassed.VercelBypass.ValueBool() || len(secret) != 32 {
		t.Fatalf("after bypass on = %+v", bypassed)
	}
	if !h.schema.Attributes["vercel_bypass_secret"].IsSensitive() {
		t.Fatal("vercel_bypass_secret is not sensitive")
	}

	// The secret is stable: the next plan keeps it, and a later change and a read leave it alone.
	if planned := planSecret(t, h, state); planned.ValueString() != secret {
		t.Fatalf("planned secret = %v, want the one in state", planned)
	}
	plan, config = plannedPreviews(product.ID, types.BoolValue(true))
	plan.ID, plan.VercelBypassSecret = bypassed.ID, bypassed.VercelBypassSecret
	plan.UseDeployments, config.UseDeployments = types.BoolValue(false), types.BoolValue(false)
	state = h.update(state, plan, config)
	var read previewsModel
	h.get(h.read(state), &read)
	if read.VercelBypassSecret.ValueString() != secret || read.UseDeployments.ValueBool() || len(patternsOf(t, h, read)) != 0 {
		t.Fatalf("read = %+v, want the same secret", read)
	}

	// Destroy puts the defaults back and keeps the secret.
	h.delete(state)
	after, err := h.client.Previews(product.ID).Get(h.ctx)
	if err != nil || len(after.URLPatterns) != 0 || !after.UseDeployments || after.VercelBypassSecret == nil || *after.VercelBypassSecret != secret {
		t.Fatalf("after destroy = %+v, %v", after, err)
	}

	// A product that is gone drops the setting from state.
	h.assertGoneAfterRemoval("products", product.ID, state)
}

func TestPreviewsImport(t *testing.T) {
	h := newHarness(t, newPreviewsResource)
	product := makeProduct(t, h)
	h.fake.SetBypassSecret(product.ID, "existingsecretexistingsecret0001")

	imported, ok := h.importID(itoa(product.ID))
	if !ok {
		t.Fatal("import failed")
	}
	var read previewsModel
	h.get(h.read(imported), &read)
	if read.ProductID.ValueInt64() != product.ID || !read.UseDeployments.ValueBool() || len(patternsOf(t, h, read)) != 0 ||
		!read.VercelBypass.ValueBool() || read.VercelBypassSecret.ValueString() != "existingsecretexistingsecret0001" {
		t.Fatalf("imported = %+v", read)
	}
}

func TestPreviewsBypassFalseKeepsSecret(t *testing.T) {
	h := newHarness(t, newPreviewsResource)
	product := makeProduct(t, h)
	h.fake.SetBypassSecret(product.ID, "existingsecretexistingsecret0001")

	plan, config := plannedPreviews(product.ID, types.BoolValue(false))
	resp := resource.CreateResponse{State: h.emptyState()}
	h.resource.Create(h.ctx, resource.CreateRequest{Plan: h.plan(plan), Config: h.config(config)}, &resp)
	if resp.Diagnostics.HasError() || resp.Diagnostics.WarningsCount() != 1 {
		t.Fatalf("diagnostics = %v, want one warning", resp.Diagnostics)
	}
	var created previewsModel
	h.get(resp.State, &created)
	if created.VercelBypass.ValueBool() || created.VercelBypassSecret.ValueString() != "existingsecretexistingsecret0001" {
		t.Fatalf("created = %+v, want the configured false and the kept secret", created)
	}
}

func TestPreviewsRefusals(t *testing.T) {
	h := newHarness(t, newPreviewsResource)
	product := makeProduct(t, h)

	plan, config := plannedPreviews(product.ID, types.BoolNull(), "http://{pr_number}.preview.example.com")
	_, diags := h.tryCreate(plan, config)
	assertRefused(t, diags, "422", "Pattern must start with https://.")

	plan, config = plannedPreviews(product.ID, types.BoolNull(), "https://preview.example.com")
	_, diags = h.tryCreate(plan, config)
	assertRefused(t, diags, "422", "Pattern must contain {ticket}, {pr_number}, {branch_slug} or {head_sha}, or every run would test the same URL.")
}
