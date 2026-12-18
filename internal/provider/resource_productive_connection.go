package provider

import (
	"context"
	"fmt"

	"github.com/hashicorp/terraform-plugin-framework/path"
	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*productiveConnectionResource)(nil)
	_ resource.ResourceWithImportState = (*productiveConnectionResource)(nil)
)

// productiveConnectionID is the id of the organisation's one Productive connection.
const productiveConnectionID = "productive"

type productiveConnectionResource struct{ clientHolder }

func newProductiveConnectionResource() resource.Resource { return &productiveConnectionResource{} }

// api_key is write-only (Terraform 1.11+): Holmes never returns it, and write-only keeps it out of state and plan files too.
type productiveConnectionModel struct {
	ID               types.String `tfsdk:"id"`
	APIKey           types.String `tfsdk:"api_key"`
	APIKeyWOVersion  types.Int64  `tfsdk:"api_key_wo_version"`
	OrganizationID   types.String `tfsdk:"organization_id"`
	OrganizationName types.String `tfsdk:"organization_name"`
}

func (m *productiveConnectionModel) fill(c *client.ProductiveConnection) {
	m.ID = types.StringValue(productiveConnectionID)
	m.APIKey = types.StringNull()
	m.OrganizationID = types.StringValue(c.OrganizationID)
	m.OrganizationName = types.StringValue(c.OrganizationName)
}

func (r *productiveConnectionResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_productive_connection"
}

func (r *productiveConnectionResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "Your organisation's Productive account. There is one per organisation, and only an organisation owner or admin's API client can set it. A product's `holmes_productive_project` needs it. Destroying it disconnects Productive.",
		Attributes: map[string]schema.Attribute{
			"id": schema.StringAttribute{
				MarkdownDescription: "Always `productive`, the id to import with.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
			"api_key": schema.StringAttribute{
				MarkdownDescription: "Productive personal API token with read and write access. Write-only and sensitive: it never lands in Terraform state or plan files. " +
					"Sent on create and when `api_key_wo_version` changes. Needs Terraform 1.11 or newer.",
				Required:  true,
				Sensitive: true,
				WriteOnly: true,
			},
			"api_key_wo_version": schema.Int64Attribute{
				MarkdownDescription: "Change this number to send a new `api_key`. Terraform can't see when a write-only value changed.",
				Optional:            true,
			},
			"organization_id": schema.StringAttribute{
				MarkdownDescription: "Productive organisation to connect. Needed only when the token reads several. " +
					"Changing it replaces the resource, since Holmes keeps one Productive organisation at a time.",
				Optional: true,
				Computed: true,
				PlanModifiers: []planmodifier.String{
					stringplanmodifier.UseStateForUnknown(),
					stringplanmodifier.RequiresReplaceIfConfigured(),
				},
			},
			"organization_name": schema.StringAttribute{
				MarkdownDescription: "Name of the connected Productive organisation.",
				Computed:            true,
				PlanModifiers:       []planmodifier.String{stringplanmodifier.UseStateForUnknown()},
			},
		},
	}
}

func (r *productiveConnectionResource) put(ctx context.Context, plan *productiveConnectionModel, apiKey types.String) error {
	saved, err := r.client.ProductiveConnection().Put(ctx, client.ProductiveConnectionPut{
		APIKey:         apiKey.ValueString(),
		OrganizationID: optionalString(plan.OrganizationID),
	})
	if err != nil {
		return err
	}
	plan.fill(saved)
	return nil
}

func (r *productiveConnectionResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan productiveConnectionModel
	var apiKey types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("api_key"), &apiKey)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &plan, apiKey); err != nil {
		apiError(&resp.Diagnostics, "connect Productive", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productiveConnectionResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state productiveConnectionModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.ProductiveConnection().Get(ctx)
	if err != nil {
		readGone(ctx, err, resp, "Productive connection")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

// Update sends the API key again only when api_key_wo_version changes; nothing else can change in place.
func (r *productiveConnectionResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state productiveConnectionModel
	var apiKey types.String
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	resp.Diagnostics.Append(req.Config.GetAttribute(ctx, path.Root("api_key"), &apiKey)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if plan.APIKeyWOVersion.Equal(state.APIKeyWOVersion) {
		found, err := r.client.ProductiveConnection().Get(ctx)
		if err != nil {
			apiError(&resp.Diagnostics, "read Productive connection", err)
			return
		}
		plan.fill(found)
	} else if err := r.put(ctx, &plan, apiKey); err != nil {
		apiError(&resp.Diagnostics, "send the new Productive API key", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productiveConnectionResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	if err := r.client.ProductiveConnection().Delete(ctx); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "disconnect Productive", err)
	}
}

// ImportState takes "productive", as in `terraform import holmes_productive_connection.x productive`.
func (r *productiveConnectionResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	if req.ID != productiveConnectionID {
		resp.Diagnostics.AddError("Invalid import id", fmt.Sprintf("expected %q, got %q", productiveConnectionID, req.ID))
		return
	}
	resp.Diagnostics.Append(resp.State.SetAttribute(ctx, path.Root("id"), productiveConnectionID)...)
}
