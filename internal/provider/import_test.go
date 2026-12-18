package provider

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
)

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

// idResources import by a numeric id: their own, or the product's for a per-product setting.
var idResources = map[string]func() resource.Resource{
	"product":             newProductResource,
	"environment":         newEnvironmentResource,
	"app":                 newAppResource,
	"persona":             newPersonaResource,
	"test_account":        newTestAccountResource,
	"note":                newNoteResource,
	"slack_notifications": newSlackNotificationsResource,
	"productive_project":  newProductiveProjectResource,
	"previews":            newPreviewsResource,
}

// allResources is every resource; the last two import by other ids (see their tests).
var allResources = func() map[string]func() resource.Resource {
	all := map[string]func() resource.Resource{
		"repository":            newRepositoryResource,
		"productive_connection": newProductiveConnectionResource,
	}
	for name, newResource := range idResources {
		all[name] = newResource
	}
	return all
}()

func TestImportByID(t *testing.T) {
	for name, newResource := range idResources {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t, newResource)
			state, ok := h.importID("42")
			if !ok {
				t.Fatal("import of 42 failed")
			}
			var id types.Int64
			if diags := state.GetAttribute(h.ctx, path.Root("id"), &id); diags.HasError() || id.ValueInt64() != 42 {
				t.Fatalf("id = %v, %v", id, diags)
			}
			if _, ok := h.importID("abc"); ok {
				t.Fatal("import of a non-numeric id succeeded")
			}
		})
	}
}

// Attributes Holmes cannot change in place must plan a replacement.
func TestImmutableAttributesRequireReplace(t *testing.T) {
	immutable := map[string][]string{
		"environment":  {"product_id"},
		"app":          {"product_id", "key"},
		"persona":      {"product_id"},
		"test_account": {"environment_id"},
		"note":         {"product_id"},
		"repository":   {"product_id", "full_name"},
		// A per-product setting is the product's: another product is another setting.
		"slack_notifications":   {"product_id"},
		"productive_project":    {"product_id"},
		"previews":              {"product_id"},
		"productive_connection": {"organization_id"},
	}
	for name, attributes := range immutable {
		h := newHarness(t, allResources[name])
		for _, attribute := range attributes {
			if !requiresReplace(h, attribute) {
				t.Errorf("%s.%s does not require replacement", name, attribute)
			}
		}
	}
}

func requiresReplace(h *harness, attribute string) bool {
	type described interface {
		Description(ctx context.Context) string
	}
	var modifiers []described
	switch a := h.schema.Attributes[attribute].(type) {
	case schema.StringAttribute:
		for _, m := range a.PlanModifiers {
			modifiers = append(modifiers, m)
		}
	case schema.Int64Attribute:
		for _, m := range a.PlanModifiers {
			modifiers = append(modifiers, m)
		}
	}
	for _, m := range modifiers {
		if strings.Contains(m.Description(h.ctx), "destroy and recreate") {
			return true
		}
	}
	return false
}

// Attributes Holmes can change in place must not plan a replacement.
func TestMovableAttributesUpdateInPlace(t *testing.T) {
	if requiresReplace(newHarness(t, newProductResource), "url") {
		t.Error("holmes_product.url requires replacement")
	}
	if requiresReplace(newHarness(t, newTestAccountResource), "persona_id") {
		t.Error("holmes_test_account.persona_id requires replacement")
	}
}

// A per-product setting imported by product id knows its product.
func TestImportProductSettingSetsProductID(t *testing.T) {
	for _, name := range []string{"slack_notifications", "productive_project", "previews"} {
		h := newHarness(t, idResources[name])
		state, ok := h.importID("7")
		if !ok {
			t.Fatalf("%s: import of 7 failed", name)
		}
		var productID types.Int64
		if diags := state.GetAttribute(h.ctx, path.Root("product_id"), &productID); diags.HasError() || productID.ValueInt64() != 7 {
			t.Fatalf("%s: product_id = %v, %v", name, productID, diags)
		}
	}
}
