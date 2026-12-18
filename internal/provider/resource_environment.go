package provider

import (
	"context"

	"github.com/hashicorp/terraform-plugin-framework/resource"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/planmodifier"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema/stringplanmodifier"
	"github.com/hashicorp/terraform-plugin-framework/types"

	"github.com/UseHolmes/terraform-provider-holmes/internal/client"
)

var (
	_ resource.ResourceWithConfigure   = (*environmentResource)(nil)
	_ resource.ResourceWithImportState = (*environmentResource)(nil)
)

type environmentResource struct{ clientHolder }

func newEnvironmentResource() resource.Resource { return &environmentResource{} }

type environmentModel struct {
	ID              types.Int64  `tfsdk:"id"`
	ProductID       types.Int64  `tfsdk:"product_id"`
	Name            types.String `tfsdk:"name"`
	EnvType         types.String `tfsdk:"env_type"`
	BaseURL         types.String `tfsdk:"base_url"`
	BrowserTimezone types.String `tfsdk:"browser_timezone"`
}

func (m *environmentModel) fill(e *client.Environment) {
	m.ID = types.Int64Value(e.ID)
	m.ProductID = types.Int64Value(e.ProductID)
	m.Name = types.StringValue(e.Name)
	m.EnvType = types.StringValue(e.EnvType)
	m.BaseURL = keepURL(m.BaseURL, e.BaseURL)
	m.BrowserTimezone = types.StringValue(e.BrowserTimezone)
}

func (r *environmentResource) Metadata(_ context.Context, req resource.MetadataRequest, resp *resource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_environment"
}

func (r *environmentResource) Schema(_ context.Context, _ resource.SchemaRequest, resp *resource.SchemaResponse) {
	keep := []planmodifier.String{stringplanmodifier.UseStateForUnknown()}
	resp.Schema = schema.Schema{
		MarkdownDescription: "An environment of a product, such as staging or production.",
		Attributes: map[string]schema.Attribute{
			"id":         idAttribute(),
			"product_id": parentIDAttribute("Id of the product."),
			"name":       schema.StringAttribute{MarkdownDescription: "Environment name.", Required: true},
			"base_url":   schema.StringAttribute{MarkdownDescription: "URL Holmes opens for this environment.", Required: true},
			"env_type": schema.StringAttribute{
				MarkdownDescription: "Kind of environment, such as `staging` or `production`. Holmes picks one when left out.",
				Optional:            true, Computed: true, PlanModifiers: keep,
			},
			"browser_timezone": schema.StringAttribute{
				MarkdownDescription: "Time zone of the test browser, such as `UTC` or `Europe/Brussels`. Holmes picks one when left out.",
				Optional:            true, Computed: true, PlanModifiers: keep,
			},
		},
	}
}

func (r *environmentResource) Create(ctx context.Context, req resource.CreateRequest, resp *resource.CreateResponse) {
	var plan environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	if resp.Diagnostics.HasError() {
		return
	}
	created, err := r.client.CreateEnvironment(ctx, plan.ProductID.ValueInt64(), client.EnvironmentCreate{
		Name:            plan.Name.ValueString(),
		BaseURL:         plan.BaseURL.ValueString(),
		EnvType:         optionalString(plan.EnvType),
		BrowserTimezone: optionalString(plan.BrowserTimezone),
	})
	if err != nil {
		apiError(&resp.Diagnostics, "create environment", err)
		return
	}
	plan.fill(created)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *environmentResource) Read(ctx context.Context, req resource.ReadRequest, resp *resource.ReadResponse) {
	var state environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	found, err := r.client.Environments().Get(ctx, state.ID.ValueInt64())
	if err != nil {
		readGone(ctx, err, resp, "environment")
		return
	}
	state.fill(found)
	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}

func (r *environmentResource) Update(ctx context.Context, req resource.UpdateRequest, resp *resource.UpdateResponse) {
	var plan, state environmentModel
	resp.Diagnostics.Append(req.Plan.Get(ctx, &plan)...)
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	fields := client.Patch{}
	changeString(fields, "name", plan.Name, state.Name)
	changeString(fields, "base_url", plan.BaseURL, state.BaseURL)
	changeString(fields, "env_type", plan.EnvType, state.EnvType)
	changeString(fields, "browser_timezone", plan.BrowserTimezone, state.BrowserTimezone)
	updated, err := r.client.Environments().Update(ctx, state.ID.ValueInt64(), fields)
	if err != nil {
		apiError(&resp.Diagnostics, "update environment", err)
		return
	}
	plan.fill(updated)
	resp.Diagnostics.Append(resp.State.Set(ctx, &plan)...)
}

func (r *environmentResource) Delete(ctx context.Context, req resource.DeleteRequest, resp *resource.DeleteResponse) {
	var state environmentModel
	resp.Diagnostics.Append(req.State.Get(ctx, &state)...)
	if resp.Diagnostics.HasError() {
		return
	}
	if err := r.client.Environments().Delete(ctx, state.ID.ValueInt64()); err != nil && !client.IsNotFound(err) {
		apiError(&resp.Diagnostics, "delete environment", err)
	}
}
