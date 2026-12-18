package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/booldefault"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*productiveProjectResource)(nil)
	_ resource.ResourceWithImportState = (*productiveProjectResource)(nil)
)

type productiveProjectResource struct{ clientHolder }

func newProductiveProjectResource() resource.Resource { return &productiveProjectResource{} }

type productiveProjectModel struct {
	ID             types.Int64  `tfsdk:"id"`
	ProductID      types.Int64  `tfsdk:"product_id"`
	ProjectID      types.String `tfsdk:"project_id"`
	EnvironmentID  types.Int64  `tfsdk:"environment_id"`
	PickupStatusID types.String `tfsdk:"pickup_status_id"`
	PassedStatusID types.String `tfsdk:"passed_status_id"`
	FailedStatusID types.String `tfsdk:"failed_status_id"`
	PostComment    types.Bool   `tfsdk:"post_comment"`
}

func (m *productiveProjectModel) fill(p *client.ProductiveProject) {
	m.ID = types.Int64Value(p.ProductID)
	m.ProductID = types.Int64Value(p.ProductID)
	m.ProjectID = types.StringValue(p.ProjectID)
	m.EnvironmentID = types.Int64PointerValue(p.EnvironmentID)
	m.PickupStatusID = types.StringValue(p.PickupStatusID)
	m.PassedStatusID = types.StringValue(p.PassedStatusID)
	m.FailedStatusID = types.StringValue(p.FailedStatusID)
	m.PostComment = types.BoolValue(p.PostComment)
}

func (r *productiveProjectResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_productive_project"
}

func (r *productiveProjectResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	resp.Schema = schema.Schema{
		MarkdownDescription: "The Productive project a product tests tickets from, and the statuses Holmes moves them through. " +
			"Needs the organisation's Productive connection (`holmes_productive_connection`). Destroying it turns Productive off for the product.",
		Attributes: map[string]schema.Attribute{
			"id":               idAttribute(),
			"product_id":       parentIDAttribute("Id of the product. It is also this resource's id."),
			"project_id":       schema.StringAttribute{MarkdownDescription: "Productive project id.", Required: true},
			"environment_id":   schema.Int64Attribute{MarkdownDescription: "Id of the environment Holmes tests tickets on.", Required: true},
			"pickup_status_id": schema.StringAttribute{MarkdownDescription: "Productive status that hands a ticket to Holmes.", Required: true},
			"passed_status_id": schema.StringAttribute{MarkdownDescription: "Productive status Holmes moves a ticket to when it passes.", Required: true},
			"failed_status_id": schema.StringAttribute{MarkdownDescription: "Productive status Holmes moves a ticket to when it fails.", Required: true},
			"post_comment": schema.BoolAttribute{
				MarkdownDescription: "Whether Holmes comments its result on the ticket. Default `true`.",
				Optional:            true,
				Computed:            true,
				Default:             booldefault.StaticBool(true),
			},
		},
	}
}

func (r *productiveProjectResource) put(ctx context.Context, plan *productiveProjectModel) error {
	saved, err := r.client.ProductiveProject(plan.ProductID.ValueInt64()).Put(ctx, client.ProductiveProjectPut{
		ProjectID:      plan.ProjectID.ValueString(),
		EnvironmentID:  plan.EnvironmentID.ValueInt64(),
		PickupStatusID: plan.PickupStatusID.ValueString(),
		PassedStatusID: plan.PassedStatusID.ValueString(),
		FailedStatusID: plan.FailedStatusID.ValueString(),
		PostComment:    optionalBool(plan.PostComment),
	})
	if err != nil {
		return err
	}
	plan.fill(saved)
	return nil
}

func (r *productiveProjectResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan productiveProjectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &plan); err != nil {
		apiError(&resp.Diagnostics, "set up the Productive project", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productiveProjectResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state productiveProjectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.ProductiveProject(state.ProductID.ValueInt64()).Get(ctx)
	if err != nil {
		readGone(ctx, err, resp, "Productive project")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *productiveProjectResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan productiveProjectModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.put(ctx, &plan); err != nil {
		apiError(&resp.Diagnostics, "update the Productive project", err)
		return
	}
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *productiveProjectResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state productiveProjectModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.ProductiveProject(state.ProductID.ValueInt64()).Delete(ctx); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "turn off the Productive project", err)
	}
}

// ImportState takes the product id, as in `terraform import holmes_productive_project.x 1`.
func (r *productiveProjectResource) ImportState(ctx context.Context, req resource.ImportStateRequest, resp *resource.ImportStateResponse) {
	importProductSetting(ctx, req, resp)
}
