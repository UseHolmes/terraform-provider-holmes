package provider

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/int64planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

// clientHolder gives every resource the configured API client.
type clientHolder struct {
	client *client.Client
}

func (h *clientHolder) Configure(_ context.Context, req resource.ConfigureRequest, resp *resource.ConfigureResponse) {
	if req.ProviderData == nil {
		return // The provider is not configured yet, as during validation.
	}
	apiClient, ok := req.ProviderData.(*client.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected provider data", fmt.Sprintf("expected *client.Client, got %T", req.ProviderData))
		return
	}
	h.client = apiClient
}

// ImportState takes the numeric id Holmes shows, as in `terraform import holmes_note.x 50`.
func (h *clientHolder) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("expected a numeric Holmes id, got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
}

func idAttribute() schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: "Id Holmes gives this resource, the number Holmes shows.",
		Computed:            true,
		PlanModifiers:       []planmodifier.Int64{int64planmodifier.UseStateForUnknown()},
	}
}

func parentIDAttribute(description string) schema.Int64Attribute {
	return schema.Int64Attribute{
		MarkdownDescription: description + " Changing it replaces the resource.",
		Required:            true,
		PlanModifiers:       []planmodifier.Int64{int64planmodifier.RequiresReplace()},
	}
}

// apiError turns an API error into a diagnostic. For an API answer the
// diagnostic is the server's own detail text, such as why a delete is refused.
func apiError(diags *diag.Diagnostics, action string, err error) {
	var answer *client.APIError
	if errors.As(err, &answer) {
		diags.AddError(fmt.Sprintf("Holmes API: could not %s (HTTP %d)", action, answer.StatusCode), answer.Detail)
		return
	}
	diags.AddError("Holmes API: could not "+action, err.Error())
}

// keepURL answers the known value when the server's URL is only its
// normalised form, so Holmes's URL cleanup does not show as drift.
func keepURL(known types.String, server string) types.String {
	if !known.IsNull() && !known.IsUnknown() && normalURL(known.ValueString()) == normalURL(server) {
		return known
	}
	return types.StringValue(server)
}

// normalURL lowercases scheme and host and drops a trailing slash.
func normalURL(raw string) string {
	trimmed := strings.TrimRight(raw, "/")
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" {
		return trimmed
	}
	parsed.Scheme = strings.ToLower(parsed.Scheme)
	parsed.Host = strings.ToLower(parsed.Host)
	return parsed.String()
}

// readGone handles a read error: a 404 removes the resource from state, so
// Terraform plans to create it again.
func readGone(ctx context.Context, err error, resp *resource.ReadResponse, what string) {
	if client.IsNotFound(err) {
		resp.State.RemoveResource(ctx)
		return
	}
	apiError(&resp.Diagnostics, "read "+what, err)
}

// The change* helpers add a field to a PATCH only when the plan differs from
// the state. An unknown plan value means Terraform leaves it to the server.

func changeString(p client.Patch, key string, plan types.String, state types.String) {
	if plan.IsUnknown() || plan.Equal(state) {
		return
	}
	p[key] = plan.ValueStringPointer()
}

func changeBool(p client.Patch, key string, plan types.Bool, state types.Bool) {
	if plan.IsUnknown() || plan.Equal(state) {
		return
	}
	p[key] = plan.ValueBoolPointer()
}

// optionalString is nil for a null or unknown value, so the field is left out of a create body.
func optionalString(value types.String) *string {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	return value.ValueStringPointer()
}

func optionalBool(value types.Bool) *bool {
	if value.IsNull() || value.IsUnknown() {
		return nil
	}
	return value.ValueBoolPointer()
}

// changeInt64 adds an id to the PATCH when it changed. A null plan sends null, which clears it.
func changeInt64(p client.Patch, key string, plan types.Int64, state types.Int64) {
	if plan.IsUnknown() || plan.Equal(state) {
		return
	}
	p[key] = plan.ValueInt64Pointer()
}

// importProductSetting imports a per-product setting by its product id, as in
// `terraform import holmes_slack_notifications.x 1`. The product id is also the resource id.
func importProductSetting(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	id, err := strconv.ParseInt(req.ID, 10, 64)
	if err != nil {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("expected the numeric Holmes product id, got %q", req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), id)...)
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("product_id"), id)...)
}
